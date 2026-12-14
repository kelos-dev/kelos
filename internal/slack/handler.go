package slack

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	stdlog "log"
	"os"
	"strings"
	"time"

	"github.com/go-logr/logr"
	goslack "github.com/slack-go/slack"
	"github.com/slack-go/slack/slackevents"
	"github.com/slack-go/slack/socketmode"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	kelos "github.com/kelos-dev/kelos/api/v1alpha2"
	"github.com/kelos-dev/kelos/internal/reporting"
	"github.com/kelos-dev/kelos/internal/taskbuilder"
)

const (
	enrichCallTimeout  = 5 * time.Second
	postMessageTimeout = 5 * time.Second
)

// SlackHandler handles Slack messages via Socket Mode and routes them to
// matching TaskSpawners. It is the centralized equivalent of the per-TaskSpawner
// SlackSource that previously ran in each spawner pod.
type SlackHandler struct {
	client                   client.Client
	log                      logr.Logger
	taskBuilder              *taskbuilder.TaskBuilder
	api                      *goslack.Client
	sm                       *socketmode.Client
	botUserID                string
	botID                    string
	joinMessage              string
	denySlackConnectChannels bool
	cancel                   context.CancelFunc
}

// NewSlackHandler creates a new handler. Call Start to begin listening.
// If joinMessageFile is non-empty, the bot posts its contents when added to a channel.
// If denySlackConnectChannels is true, the bot denies service to Slack Connect
// (externally shared) channels, leaving on invite and failing closed on lookup errors.
func NewSlackHandler(ctx context.Context, cl client.Client, botToken, appToken, joinMessageFile string, denySlackConnectChannels bool, log logr.Logger) (*SlackHandler, error) {
	api := goslack.New(botToken, goslack.OptionAppLevelToken(appToken))

	authResp, err := api.AuthTestContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("Slack auth test failed: %w", err)
	}

	tb, err := taskbuilder.NewTaskBuilder(cl)
	if err != nil {
		return nil, fmt.Errorf("Creating task builder: %w", err)
	}

	log.Info("Authenticated with Slack", "botUserID", authResp.UserID, "botID", authResp.BotID)

	var joinMessage string
	if joinMessageFile != "" {
		data, err := os.ReadFile(joinMessageFile)
		if err != nil {
			return nil, fmt.Errorf("reading join message file %s: %w", joinMessageFile, err)
		}
		joinMessage = strings.TrimSpace(string(data))
		if joinMessage != "" {
			log.Info("Join channel message enabled", "file", joinMessageFile)
		}
	}

	return &SlackHandler{
		client:                   cl,
		log:                      log,
		taskBuilder:              tb,
		api:                      api,
		sm:                       newSocketModeClient(api),
		botUserID:                authResp.UserID,
		botID:                    authResp.BotID,
		joinMessage:              joinMessage,
		denySlackConnectChannels: denySlackConnectChannels,
	}, nil
}

// Start connects to Slack via Socket Mode and begins listening for events.
// It blocks until the context is cancelled.
func (h *SlackHandler) Start(ctx context.Context) error {
	bgCtx, cancel := context.WithCancel(ctx)
	h.cancel = cancel

	go func() {
		if err := h.sm.RunContext(bgCtx); err != nil {
			h.log.Error(err, "Socket Mode connection closed with error")
		} else {
			h.log.Info("Socket Mode connection closed cleanly")
		}
	}()

	for {
		select {
		case <-bgCtx.Done():
			return bgCtx.Err()
		case evt, ok := <-h.sm.Events:
			if !ok {
				h.log.Info("Socket Mode events channel closed, exiting listener")
				return fmt.Errorf("Socket Mode events channel closed unexpectedly")
			}
			switch evt.Type {
			case socketmode.EventTypeEventsAPI:
				h.handleEventsAPI(bgCtx, evt)
			case socketmode.EventTypeSlashCommand:
				h.handleSlashCommand(bgCtx, evt)
			default:
				h.log.V(1).Info("Unhandled Socket Mode event type", "type", evt.Type)
			}
		}
	}
}

// Stop shuts down the Socket Mode listener.
func (h *SlackHandler) Stop() {
	if h.cancel != nil {
		h.cancel()
	}
}

func (h *SlackHandler) handleEventsAPI(ctx context.Context, evt socketmode.Event) {
	eventsAPIEvent, ok := evt.Data.(slackevents.EventsAPIEvent)
	if !ok {
		h.sm.Ack(*evt.Request)
		return
	}
	h.sm.Ack(*evt.Request)

	switch inner := eventsAPIEvent.InnerEvent.Data.(type) {
	case *slackevents.MemberJoinedChannelEvent:
		h.handleMemberJoinedChannel(ctx, inner)
	case *slackevents.MessageEvent:
		h.handleMessageEvent(ctx, inner)
	case *slackevents.ReactionAddedEvent:
		h.handleReactionAdded(ctx, inner)
	default:
		return
	}
}

// handleMemberJoinedChannel is called when any user joins a channel. When the
// bot itself is added, it denies Slack Connect channels if configured (leaving
// and skipping the join message). Otherwise it posts the configured welcome message.
func (h *SlackHandler) handleMemberJoinedChannel(ctx context.Context, evt *slackevents.MemberJoinedChannelEvent) {
	if evt.User != h.botUserID {
		return
	}

	if h.denySlackConnectChannels {
		if h.shouldDenySlackConnect(ctx, evt.Channel) {
			return
		}
	}

	if h.joinMessage == "" {
		return
	}

	h.log.Info("Bot added to channel, posting join message", "channel", evt.Channel)

	postCtx, cancel := context.WithTimeout(ctx, postMessageTimeout)
	defer cancel()
	if _, _, err := h.api.PostMessageContext(postCtx, evt.Channel, goslack.MsgOptionText(h.joinMessage, false)); err != nil {
		h.log.Error(err, "Failed to post join message", "channel", evt.Channel)
	}
}

// shouldDenySlackConnect checks if a channel is externally shared (Slack Connect)
// and leaves it if so. Returns true if the channel is denied — either because it
// was confirmed external and left, or because the status could not be determined
// (fail closed).
func (h *SlackHandler) shouldDenySlackConnect(ctx context.Context, channelID string) bool {
	infoCtx, cancel := context.WithTimeout(ctx, enrichCallTimeout)
	defer cancel()

	info, err := h.api.GetConversationInfoContext(infoCtx, &goslack.GetConversationInfoInput{
		ChannelID: channelID,
	})
	if err != nil {
		h.log.Error(err, "Failed to get channel info, denying channel (fail closed)", "channel", channelID)
		return true
	}

	if !info.IsExtShared && !info.IsPendingExtShared {
		return false
	}

	h.log.Info("Denying Slack Connect channel, leaving", "channel", channelID,
		"isExtShared", info.IsExtShared, "isPendingExtShared", info.IsPendingExtShared)

	leaveCtx, leaveCancel := context.WithTimeout(ctx, postMessageTimeout)
	defer leaveCancel()

	notInChannel, err := h.api.LeaveConversationContext(leaveCtx, channelID)
	if err != nil {
		h.log.Error(err, "Failed to leave denied Slack Connect channel", "channel", channelID)
	} else if notInChannel {
		h.log.Info("Bot was already not in channel", "channel", channelID)
	}

	return true
}

func (h *SlackHandler) handleMessageEvent(ctx context.Context, innerEvent *slackevents.MessageEvent) {
	hasContent := innerEvent.Text != "" ||
		(innerEvent.Message != nil && len(innerEvent.Message.Attachments) > 0)
	if !shouldProcess(innerEvent.SubType, hasContent) {
		h.log.V(1).Info("Message filtered by shouldProcess",
			"user", innerEvent.User, "subtype", innerEvent.SubType, "channel", innerEvent.Channel)
		return
	}

	// Enrich message with user info, permalink, channel name
	msg := h.enrichMessage(ctx, innerEvent)

	// Mark bot-originated messages so spawner-level filtering can decide.
	// Bot posts via PostMessageContext arrive as subtype "bot_message" with
	// BotID set and an empty User field, so we must check both identifiers.
	if innerEvent.SubType == "bot_message" || innerEvent.BotID != "" || innerEvent.User == h.botUserID {
		msg.IsBotMessage = true
	}
	if innerEvent.User == h.botUserID || (h.botID != "" && innerEvent.BotID == h.botID) {
		msg.IsSelfMessage = true
	}

	// For thread replies, fetch full thread context so the agent sees
	// the entire conversation. Spawner filters (mention + triggers)
	// decide whether to process the message.
	if innerEvent.ThreadTimeStamp != "" {
		body, err := FetchThreadContext(ctx, h.api, innerEvent.Channel, innerEvent.ThreadTimeStamp, h.botUserID)
		if err != nil {
			h.log.Error(err, "Failed to fetch thread context, falling back to message text",
				"channel", innerEvent.Channel, "threadTS", innerEvent.ThreadTimeStamp)
		} else {
			msg.Body = body
			msg.HasThreadContext = true
		}
	}

	h.routeMessage(ctx, msg)
}

// handleReactionAdded creates a Task for every TaskSpawner whose reaction
// trigger matches the added emoji and, if set, its message pattern. The event
// carries only the reacted-to message's channel and timestamp, so the message is fetched from
// Slack before matching.
func (h *SlackHandler) handleReactionAdded(ctx context.Context, evt *slackevents.ReactionAddedEvent) {
	if evt.Item.Type != "message" {
		h.log.V(1).Info("Ignoring reaction on a non-message item", "itemType", evt.Item.Type, "reaction", evt.Reaction)
		return
	}
	if evt.User == "" || evt.User == h.botUserID {
		return
	}

	reaction := reactionName(evt.Reaction)
	spawners, err := h.getMatchingSpawners(ctx)
	if err != nil {
		h.log.Error(err, "Failed to get matching spawners")
		return
	}
	if !wantsReaction(spawners, reaction, evt.Item.Channel) {
		h.log.V(1).Info("No TaskSpawner lists reaction", "reaction", reaction, "channel", evt.Item.Channel)
		return
	}

	message, err := fetchMessage(ctx, h.api, evt.Item.Channel, evt.Item.Timestamp)
	if err != nil {
		h.log.Error(err, "Failed to fetch reacted-to message, dropping reaction",
			"channel", evt.Item.Channel, "ts", evt.Item.Timestamp, "reaction", reaction)
		return
	}

	threadTS := message.ThreadTimestamp
	if threadTS == message.Timestamp {
		// A thread parent carries its own ts as thread_ts; only replies have a
		// distinct parent.
		threadTS = ""
	}
	msg := h.enrichMessage(ctx, &slackevents.MessageEvent{
		User:            message.User,
		BotID:           message.BotID,
		Channel:         evt.Item.Channel,
		Text:            reactedText(message),
		TimeStamp:       message.Timestamp,
		ThreadTimeStamp: threadTS,
		Message:         &goslack.Msg{Attachments: message.Attachments},
	})
	msg.Reaction = reaction
	msg.ReactionUserID = evt.User

	h.log.Info("Routing Slack reaction", "reaction", reaction, "channel", msg.ChannelID, "ts", msg.Timestamp, "user", evt.User)
	h.routeMessage(ctx, msg)
}

// reactedText is the text a reaction routes on. Slack can return a bot reply's
// text field as one line with its newlines collapsed, and the Kelos reporter
// can truncate it, while the reply's blocks keep the full text with its newlines,
// so a bot message routes on the blocks' text. A bot message without blocks,
// or with a block type blocksText cannot read, routes on its text field. A
// person's message keeps its text, whose rich_text blocks would drop mentions.
func reactedText(message *goslack.Message) string {
	if message.BotID == "" {
		return message.Text
	}
	text, ok := blocksText(message.Blocks.BlockSet)
	if !ok || text == "" {
		return message.Text
	}
	return text
}

func (h *SlackHandler) handleSlashCommand(ctx context.Context, evt socketmode.Event) {
	cmd, ok := evt.Data.(goslack.SlashCommand)
	if !ok {
		h.sm.Ack(*evt.Request)
		return
	}
	h.sm.Ack(*evt.Request)

	if cmd.UserID == h.botUserID {
		return
	}

	body := strings.TrimSpace(cmd.Text)
	if body == "" {
		return
	}

	msg := &SlackMessageData{
		UserID:         cmd.UserID,
		ChannelID:      cmd.ChannelID,
		UserName:       cmd.UserName,
		Text:           cmd.Text,
		Body:           body,
		IsSlashCommand: true,
		SlashCommandID: fmt.Sprintf("%s:%s:%s", cmd.ChannelID, cmd.Command, cmd.TriggerID),
	}

	h.routeMessage(ctx, msg)
}

// routeMessage finds all matching TaskSpawners and creates tasks for each.
func (h *SlackHandler) routeMessage(ctx context.Context, msg *SlackMessageData) {
	spawners, err := h.getMatchingSpawners(ctx)
	if err != nil {
		h.log.Error(err, "Failed to get matching spawners")
		return
	}

	if len(spawners) == 0 {
		h.log.V(1).Info("No matching TaskSpawners for Slack message", "channel", msg.ChannelID)
		return
	}

	for _, spawner := range spawners {
		spawnerLog := h.log.WithValues("spawner", spawner.Name, "namespace", spawner.Namespace)

		// Check if suspended
		if spawner.Spec.Suspend != nil && *spawner.Spec.Suspend {
			spawnerLog.V(1).Info("Skipping suspended TaskSpawner")
			continue
		}

		// Check max concurrency
		if spawner.Spec.MaxConcurrency != nil && *spawner.Spec.MaxConcurrency > 0 {
			if int32(spawner.Status.ActiveTasks) >= *spawner.Spec.MaxConcurrency {
				spawnerLog.Info("Max concurrency reached, dropping message",
					"activeTasks", spawner.Status.ActiveTasks,
					"maxConcurrency", *spawner.Spec.MaxConcurrency)
				continue
			}
		}

		slackCfg := spawner.Spec.When.Slack

		// Check channel, mention, and trigger filters
		if !MatchesSpawner(slackCfg, msg, h.botUserID) {
			spawnerLog.V(1).Info("Message did not match spawner filters",
				"channel", msg.ChannelID, "triggerCount", len(slackCfg.Triggers))
			continue
		}

		taskMsg := *msg

		spawnerLog.Info("Message matches TaskSpawner — creating task", "channel", msg.ChannelID, "user", msg.UserID)

		if err := h.createTask(ctx, spawner, &taskMsg); err != nil {
			spawnerLog.Error(err, "Failed to create task")
			continue
		}
	}
}

// getMatchingSpawners returns all TaskSpawners that have a Slack source configured.
func (h *SlackHandler) getMatchingSpawners(ctx context.Context) ([]*kelos.TaskSpawner, error) {
	var spawnerList kelos.TaskSpawnerList
	if err := h.client.List(ctx, &spawnerList, &client.ListOptions{}); err != nil {
		return nil, err
	}

	var matching []*kelos.TaskSpawner
	for i := range spawnerList.Items {
		spawner := &spawnerList.Items[i]
		if spawner.Spec.When.Slack != nil {
			matching = append(matching, spawner)
		}
	}

	return matching, nil
}

// createTask creates a Task for the given TaskSpawner from a Slack message.
func (h *SlackHandler) createTask(ctx context.Context, spawner *kelos.TaskSpawner, msg *SlackMessageData) error {
	templateVars := ExtractSlackWorkItem(msg)

	// Build unique task name using a hash of the message identifier
	hashInput := fmt.Sprintf("%s-%s", msg.ChannelID, msg.Timestamp)
	if msg.IsSlashCommand {
		hashInput = msg.SlashCommandID
	} else if msg.Reaction != "" {
		// One Task per message and emoji: the same emoji added again by another
		// user resolves to the same name and is treated as already processed.
		hashInput = fmt.Sprintf("%s-%s-reaction-%s", msg.ChannelID, msg.Timestamp, msg.Reaction)
	}
	sum := sha256.Sum256([]byte(hashInput))
	shortHash := hex.EncodeToString(sum[:])[:12]
	// Truncate spawner name to leave room for "-slack-" (7) + hash (12) = 19 chars
	name := spawner.Name
	const maxPrefix = 63 - 7 - 12 // 44
	if len([]rune(name)) > maxPrefix {
		name = strings.TrimRight(string([]rune(name)[:maxPrefix]), "-.")
	}
	taskName := fmt.Sprintf("%s-slack-%s", name, shortHash)

	// Resolve GVK for owner reference
	gvks, _, err := h.client.Scheme().ObjectKinds(spawner)
	if err != nil || len(gvks) == 0 {
		return fmt.Errorf("Failed to get GVK for TaskSpawner: %w", err)
	}
	gvk := gvks[0]

	spawnerRef := &taskbuilder.SpawnerRef{
		Name:       spawner.Name,
		UID:        string(spawner.UID),
		APIVersion: gvk.GroupVersion().String(),
		Kind:       gvk.Kind,
	}
	if spawner.Spec.PipelineTemplate != nil {
		return h.createTaskPipeline(ctx, spawner, msg, taskName, templateVars, spawnerRef)
	}

	task, err := h.taskBuilder.BuildTask(
		taskName,
		spawner.Namespace,
		&spawner.Spec.TaskTemplate,
		templateVars,
		spawnerRef,
	)
	if err != nil {
		return fmt.Errorf("Building task: %w", err)
	}
	if err := h.taskBuilder.AssignSpawnerCredential(spawner, task); err != nil {
		return fmt.Errorf("Assigning TaskSpawner credential: %w", err)
	}

	setSlackReporting(task, msg)

	if err := h.client.Create(ctx, task); err != nil {
		// A configured nameTemplate can render a deterministic name; a collision
		// is deduplication only when the existing Task belongs to this spawner.
		// A clash with an unrelated Task must surface as an error rather than
		// silently dropping the Slack message.
		if apierrors.IsAlreadyExists(err) {
			existing := &kelos.Task{}
			if getErr := h.client.Get(ctx, client.ObjectKey{Namespace: task.Namespace, Name: task.Name}, existing); getErr != nil {
				return fmt.Errorf("reading existing Task %s after create conflict: %w", task.Name, getErr)
			}
			if taskbuilder.TaskBelongsToSpawner(existing, spawner.Name, spawner.UID) {
				h.log.Info("Task already exists for spawner, skipping", "task", task.Name)
				return nil
			}
			return fmt.Errorf("task %s name collides with an existing Task not owned by spawner %s", task.Name, spawner.Name)
		}
		return fmt.Errorf("Creating task: %w", err)
	}

	h.log.Info("Created task from Slack message", "task", task.Name, "spawner", spawner.Name)
	return nil
}

// createTaskPipeline creates a TaskPipeline for a TaskSpawner with a
// pipelineTemplate. The pipeline carries the same Slack reporting metadata a
// Task would, and a name collision is deduplication only when the existing
// TaskPipeline belongs to this spawner.
func (h *SlackHandler) createTaskPipeline(
	ctx context.Context,
	spawner *kelos.TaskSpawner,
	msg *SlackMessageData,
	name string,
	templateVars map[string]interface{},
	spawnerRef *taskbuilder.SpawnerRef,
) error {
	pipeline := h.taskBuilder.BuildTaskPipeline(name, spawner.Namespace, spawner.Spec.PipelineTemplate, templateVars, spawnerRef)
	setSlackReporting(pipeline, msg)

	if err := h.client.Create(ctx, pipeline); err != nil {
		if apierrors.IsAlreadyExists(err) {
			existing := &kelos.TaskPipeline{}
			if getErr := h.client.Get(ctx, client.ObjectKey{Namespace: pipeline.Namespace, Name: pipeline.Name}, existing); getErr != nil {
				return fmt.Errorf("reading existing TaskPipeline %s after create conflict: %w", pipeline.Name, getErr)
			}
			if taskbuilder.ObjectBelongsToSpawner(existing, spawner.Name, spawner.UID) {
				h.log.Info("TaskPipeline already exists for spawner, skipping", "taskPipeline", pipeline.Name)
				return nil
			}
			return fmt.Errorf("TaskPipeline %s name collides with an existing TaskPipeline not owned by spawner %s", pipeline.Name, spawner.Name)
		}
		return fmt.Errorf("Creating TaskPipeline %s: %w", pipeline.Name, err)
	}

	h.log.Info("Created task pipeline from Slack message", "taskPipeline", pipeline.Name, "spawner", spawner.Name)
	return nil
}

// setSlackReporting records where results for obj should be reported in Slack.
func setSlackReporting(obj metav1.Object, msg *SlackMessageData) {
	annotations := obj.GetAnnotations()
	if annotations == nil {
		annotations = make(map[string]string)
	}
	annotations[reporting.AnnotationSlackReporting] = "enabled"
	annotations[reporting.AnnotationSlackChannel] = msg.ChannelID
	requester := msg.UserID
	if msg.ReactionUserID != "" {
		requester = msg.ReactionUserID
	}
	annotations[reporting.AnnotationSlackUserID] = requester

	// Only enable Slack reporting label and thread_ts for real message
	// timestamps. Slash commands have no thread to reply to, so skip the
	// label to avoid the reporter listing them every cycle.
	if !msg.IsSlashCommand {
		labels := obj.GetLabels()
		if labels == nil {
			labels = make(map[string]string)
		}
		labels[reporting.LabelSlackReporting] = "enabled"
		obj.SetLabels(labels)

		threadTS := msg.Timestamp
		if msg.ThreadTS != "" {
			threadTS = msg.ThreadTS
		}
		annotations[reporting.AnnotationSlackThreadTS] = threadTS
	}
	obj.SetAnnotations(annotations)
}

// enrichMessage builds a SlackMessageData from a raw Slack message event,
// enriching it with user info and permalink.
func (h *SlackHandler) enrichMessage(ctx context.Context, event *slackevents.MessageEvent) *SlackMessageData {
	userName := event.User
	userCtx, userCancel := context.WithTimeout(ctx, enrichCallTimeout)
	defer userCancel()
	if info, err := h.api.GetUserInfoContext(userCtx, event.User); err == nil {
		userName = info.RealName
		if userName == "" {
			userName = info.Name
		}
	}

	permalink := ""
	linkCtx, linkCancel := context.WithTimeout(ctx, enrichCallTimeout)
	defer linkCancel()
	if link, err := h.api.GetPermalinkContext(linkCtx, &goslack.PermalinkParameters{
		Channel: event.Channel,
		Ts:      event.TimeStamp,
	}); err == nil {
		permalink = link
	}

	body := event.Text
	// Message is always non-nil after UnmarshalJSON (see MessageEvent docs).
	if event.Message != nil && len(event.Message.Attachments) > 0 {
		if attachText := formatAttachments(event.Message.Attachments); attachText != "" {
			if body != "" {
				body = body + "\n" + attachText
			} else {
				body = attachText
			}
		}
	}

	return &SlackMessageData{
		UserID:    event.User,
		ChannelID: event.Channel,
		UserName:  userName,
		Text:      event.Text,
		Body:      body,
		ThreadTS:  event.ThreadTimeStamp,
		Timestamp: event.TimeStamp,
		Permalink: permalink,
	}
}

// newSocketModeClient creates a Socket Mode client with an stderr logger.
// Set SLACK_SOCKET_DEBUG=1 to enable verbose WebSocket frame logging.
func newSocketModeClient(api *goslack.Client) *socketmode.Client {
	opts := []socketmode.Option{
		socketmode.OptionLog(stdlog.New(os.Stderr, "socketmode: ", stdlog.LstdFlags|stdlog.Lshortfile)),
	}
	if os.Getenv("SLACK_SOCKET_DEBUG") == "1" {
		opts = append(opts, socketmode.OptionDebug(true))
	}
	return socketmode.New(api, opts...)
}

// shouldProcess decides whether a Slack message should be processed.
// It filters out message subtypes that represent edits/deletes rather than
// new content. Bot and self-message filtering is deferred to per-spawner
// configuration (BotMessages field).
func shouldProcess(subtype string, hasContent bool) bool {
	switch subtype {
	case "message_changed", "message_deleted", "message_replied":
		return false
	}
	return hasContent
}

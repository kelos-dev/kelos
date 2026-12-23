package sessionruntime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type codexResponse struct {
	Result json.RawMessage `json:"result"`
	Error  *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

type codexTurnResult struct {
	id     string
	status string
	error  string
}

type codexInteractionKind string

const (
	codexInteractionMessage codexInteractionKind = "message"
	codexInteractionGoal    codexInteractionKind = "goal"
)

type codexGoalResponse struct {
	Goal *Goal `json:"goal"`
}

type codexGoalClearResponse struct {
	Cleared bool `json:"cleared"`
}

type codexToolResult struct {
	Content []json.RawMessage `json:"content"`
}

type codexToolContentItem struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type codexToolError struct {
	Message string `json:"message"`
}

type codexRequestError struct {
	method  string
	code    int
	message string
}

func (e *codexRequestError) Error() string {
	return fmt.Sprintf("Codex request %s failed (%d): %s", e.method, e.code, e.message)
}

// CodexProvider owns one Codex app-server thread.
type CodexProvider struct {
	config ProviderConfig
	ctx    context.Context
	cancel context.CancelFunc
	cmd    *exec.Cmd
	stdin  io.WriteCloser

	writeMu   sync.Mutex
	nextID    atomic.Int64
	pendingMu sync.Mutex
	pending   map[string]chan codexResponse

	outputMu       sync.Mutex
	commandOutputs map[string]*boundedToolOutput

	activeMu          sync.Mutex
	eventSink         EventSink
	activeTurn        string
	activeReady       chan struct{}
	interactionKind   codexInteractionKind
	interactionCtx    context.Context
	interactionCancel context.CancelFunc
	goalCommandMu     sync.Mutex
	goalMu            sync.Mutex
	goal              *Goal

	statusMu      sync.Mutex
	loopSkillPath string
	model         string
	effort        string
	usage         *RuntimeUsage
	weeklyLimit   *RuntimeRateLimit

	threadID string
	done     chan struct{}
	readErr  error
}

// NewCodexProvider starts Codex app-server and opens one resumable thread.
func NewCodexProvider(ctx context.Context, config ProviderConfig) (*CodexProvider, error) {
	providerCtx, cancel := context.WithCancel(ctx)
	command := exec.CommandContext(providerCtx, "codex", "app-server", "--stdio")
	command.Dir = config.WorkingDir
	stdin, err := command.StdinPipe()
	if err != nil {
		cancel()
		return nil, fmt.Errorf("opening Codex app-server input: %w", err)
	}
	stdout, err := command.StdoutPipe()
	if err != nil {
		cancel()
		return nil, fmt.Errorf("opening Codex app-server output: %w", err)
	}
	command.Stderr = os.Stderr
	if err := command.Start(); err != nil {
		cancel()
		return nil, fmt.Errorf("starting Codex app-server: %w", err)
	}

	provider := &CodexProvider{
		config:    config,
		eventSink: config.EventSink,
		ctx:       providerCtx,
		cancel:    cancel,
		cmd:       command,
		stdin:     stdin,
		pending:   map[string]chan codexResponse{},
		done:      make(chan struct{}),
	}
	go provider.readLoop(stdout)

	initCtx, initCancel := context.WithTimeout(ctx, 30*time.Second)
	defer initCancel()
	if _, err := provider.request(initCtx, "initialize", map[string]any{
		"clientInfo": map[string]string{"name": "kelos-session", "version": "1"},
		"capabilities": map[string]any{
			"experimentalApi":                true,
			"mcpServerOpenaiFormElicitation": false,
			"requestAttestation":             false,
		},
	}); err != nil {
		provider.Close()
		return nil, fmt.Errorf("initializing Codex app-server: %w", err)
	}
	if err := provider.write(map[string]any{"method": "initialized"}); err != nil {
		provider.Close()
		return nil, fmt.Errorf("confirming Codex app-server initialization: %w", err)
	}
	if err := provider.openThread(initCtx); err != nil {
		provider.Close()
		return nil, err
	}
	if err := provider.loadLoopSkill(initCtx); err != nil {
		provider.Close()
		return nil, err
	}
	if err := provider.loadGoal(initCtx); err != nil {
		provider.Close()
		return nil, err
	}
	rateLimitCtx, rateLimitCancel := context.WithTimeout(ctx, 5*time.Second)
	if result, err := provider.request(rateLimitCtx, "account/rateLimits/read", nil); err == nil {
		if limit := codexWeeklyRateLimit(result); limit != nil {
			provider.statusMu.Lock()
			provider.weeklyLimit = limit
			provider.statusMu.Unlock()
		}
	}
	rateLimitCancel()
	return provider, nil
}

func (p *CodexProvider) loadLoopSkill(ctx context.Context) error {
	result, err := p.request(ctx, "skills/list", map[string]any{"cwds": []string{p.config.WorkingDir}, "forceReload": true})
	if err != nil {
		return fmt.Errorf("discovering Codex loop skill: %w", err)
	}
	var response struct {
		Data []struct {
			Skills []struct {
				Name    string `json:"name"`
				Path    string `json:"path"`
				Enabled bool   `json:"enabled"`
			} `json:"skills"`
		} `json:"data"`
	}
	if err := json.Unmarshal(result, &response); err != nil {
		return fmt.Errorf("decoding Codex skills: %w", err)
	}
	path := ""
	for _, entry := range response.Data {
		for _, skill := range entry.Skills {
			if skill.Name == "loop" && skill.Enabled && skill.Path != "" {
				path = skill.Path
				break
			}
		}
	}
	p.statusMu.Lock()
	p.loopSkillPath = path
	p.statusMu.Unlock()
	return nil
}

func (p *CodexProvider) loadGoal(ctx context.Context) error {
	result, err := p.request(ctx, "thread/goal/get", map[string]string{"threadId": p.threadID})
	if err != nil {
		return fmt.Errorf("reading Codex goal: %w", err)
	}
	goal, err := decodeCodexGoal(result)
	if err != nil {
		return fmt.Errorf("reading Codex goal: %w", err)
	}
	p.setGoal(goal)
	return nil
}

func (p *CodexProvider) openThread(ctx context.Context) error {
	statePath := filepath.Join(p.config.StateDir, "codex-thread-id")
	if data, err := os.ReadFile(statePath); err == nil {
		threadID := strings.TrimSpace(string(data))
		if threadID != "" {
			result, err := p.request(ctx, "thread/resume", p.threadParams(map[string]any{
				"threadId":     threadID,
				"excludeTurns": true,
			}))
			if err != nil {
				if isMissingCodexRollout(err, threadID) {
					log.Printf("Codex thread rollout missing, starting replacement thread threadID=%s", threadID)
					return p.startThread(ctx, statePath)
				}
				return fmt.Errorf("resuming Codex thread %q: %w", threadID, err)
			}
			id := codexThreadID(result)
			if id == "" {
				return fmt.Errorf("resuming Codex thread %q: response did not include a thread ID", threadID)
			}
			p.activeMu.Lock()
			p.threadID = id
			p.activeMu.Unlock()
			p.statusMu.Lock()
			p.model = codexThreadModel(result)
			p.effort = codexThreadEffort(result)
			p.statusMu.Unlock()
			return nil
		}
		return errors.New("resuming Codex thread: saved thread ID is empty")
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("reading saved Codex thread ID: %w", err)
	}
	return p.startThread(ctx, statePath)
}

func (p *CodexProvider) startThread(ctx context.Context, statePath string) error {
	result, err := p.request(ctx, "thread/start", p.threadParams(map[string]any{}))
	if err != nil {
		return fmt.Errorf("starting Codex thread: %w", err)
	}
	p.activeMu.Lock()
	p.threadID = codexThreadID(result)
	p.activeMu.Unlock()
	if p.threadID == "" {
		return errors.New("starting Codex thread: response did not include a thread ID")
	}
	p.statusMu.Lock()
	p.model = codexThreadModel(result)
	p.effort = codexThreadEffort(result)
	p.usage = &RuntimeUsage{}
	p.statusMu.Unlock()
	if err := os.WriteFile(statePath, []byte(p.threadID+"\n"), 0600); err != nil {
		return fmt.Errorf("saving Codex thread ID: %w", err)
	}
	return nil
}

func isMissingCodexRollout(err error, threadID string) bool {
	var requestErr *codexRequestError
	return errors.As(err, &requestErr) &&
		requestErr.method == "thread/resume" &&
		(requestErr.message == "no rollout found" ||
			requestErr.message == "no rollout found for thread id "+threadID)
}

func (p *CodexProvider) threadParams(params map[string]any) map[string]any {
	params["cwd"] = p.config.WorkingDir
	params["approvalPolicy"] = "never"
	params["sandbox"] = "danger-full-access"
	if p.config.Model != "" {
		params["model"] = p.config.Model
	}
	return params
}

func codexThreadID(result json.RawMessage) string {
	var response struct {
		Thread struct {
			ID string `json:"id"`
		} `json:"thread"`
	}
	if json.Unmarshal(result, &response) != nil {
		return ""
	}
	return response.Thread.ID
}

func codexThreadModel(result json.RawMessage) string {
	var response struct {
		Model string `json:"model"`
	}
	if json.Unmarshal(result, &response) != nil {
		return ""
	}
	return response.Model
}

func codexThreadEffort(result json.RawMessage) string {
	var response struct {
		Effort string `json:"reasoningEffort"`
	}
	if json.Unmarshal(result, &response) != nil {
		return ""
	}
	return response.Effort
}

func codexTurnID(result json.RawMessage) string {
	var response struct {
		Turn struct {
			ID string `json:"id"`
		} `json:"turn"`
	}
	if json.Unmarshal(result, &response) != nil {
		return ""
	}
	return response.Turn.ID
}

// StartTurn submits one Codex turn to the session event stream.
func (p *CodexProvider) StartTurn(ctx context.Context, input TurnInput) error {
	return p.startTurn(ctx, codexTurnInputItems(input))
}

func (p *CodexProvider) steer(ctx context.Context, input TurnInput) error {
	p.activeMu.Lock()
	turnID := p.activeTurn
	p.activeMu.Unlock()
	if turnID == "" {
		return ErrNoActiveTurn
	}
	_, err := p.request(ctx, "turn/steer", map[string]any{
		"threadId":       p.threadID,
		"expectedTurnId": turnID,
		"input":          codexTurnInputItems(input),
	})
	var rejection *codexRequestError
	if errors.As(err, &rejection) && rejection.code == -32600 {
		switch {
		case rejection.message == "no active turn to steer",
			strings.HasPrefix(rejection.message, "expected active turn id `"),
			rejection.message == "cannot steer a review turn", rejection.message == "cannot steer a compact turn":
			return ErrNoActiveTurn
		}
	}
	return err
}

// StartLoop invokes the enabled loop skill through Codex's native skill input.
func (p *CodexProvider) StartLoop(ctx context.Context, text string) error {
	p.statusMu.Lock()
	path := p.loopSkillPath
	p.statusMu.Unlock()
	if path == "" {
		return errors.New("Codex has no enabled loop skill")
	}
	input := codexTurnInputItems(TurnInput{Text: "$loop" + strings.TrimPrefix(text, "/loop")})
	input = append(input, map[string]any{"type": "skill", "name": "loop", "path": path})
	return p.startTurn(ctx, input)
}

func (p *CodexProvider) startTurn(ctx context.Context, input []map[string]any) error {
	return p.startInteraction(ctx, codexInteractionMessage, func(ready chan struct{}) (bool, error) {
		params := map[string]any{
			"threadId": p.threadID,
			"input":    input,
		}
		if p.config.Model != "" {
			params["model"] = p.config.Model
		}
		if p.config.Effort != "" {
			params["effort"] = p.config.Effort
		}
		result, err := p.request(ctx, "turn/start", params)
		if err != nil {
			return false, fmt.Errorf("starting Codex turn: %w", err)
		}
		turnID := codexTurnID(result)
		if turnID == "" {
			return false, errors.New("starting Codex turn: response did not include a turn ID")
		}
		p.setActiveTurn(turnID, ready)
		return true, nil
	})
}

func (p *CodexProvider) suggestPrompt(turnID string) string {
	ctx, cancel := context.WithTimeout(p.ctx, 30*time.Second)
	defer cancel()
	result, err := p.request(ctx, "thread/sample", map[string]any{
		"threadId":       p.threadID,
		"expectedTurnId": turnID,
		"prompt":         promptSuggestionInstruction,
		"effort":         "low",
		"disableMcp":     true,
	})
	if err != nil {
		if p.ctx.Err() == nil {
			log.Printf("Codex prompt suggestion failed threadID=%s turnID=%s error=%v", p.threadID, turnID, err)
		}
		return ""
	}
	var sample struct {
		SourceTurnID string `json:"sourceTurnId"`
		Text         string `json:"text"`
	}
	if json.Unmarshal(result, &sample) != nil || sample.SourceTurnID != turnID {
		return ""
	}
	return usablePromptSuggestion(sample.Text)
}

func (p *CodexProvider) recordShellCommand(ctx context.Context, record shellCommandRecord) error {
	item := map[string]any{
		"type": "message",
		"role": "user",
		"content": []map[string]string{{
			"type": "input_text",
			"text": formatShellCommandRecord(record),
		}},
	}
	_, err := p.request(ctx, "thread/inject_items", map[string]any{
		"threadId": p.threadID,
		"items":    []any{item},
	})
	if err != nil {
		return fmt.Errorf("recording shell command in Codex context: %w", err)
	}
	return nil
}

func (p *CodexProvider) StartGoal(ctx context.Context, command goalCommand) error {
	p.activeMu.Lock()
	sink := p.eventSink
	p.activeMu.Unlock()
	return p.startInteraction(ctx, codexInteractionGoal, func(chan struct{}) (bool, error) {
		if err := p.applyGoalCommand(ctx, command, sink); err != nil {
			return false, err
		}
		return command.action != goalCommandShow && p.goalIsActive(), nil
	})
}

func (p *CodexProvider) ControlGoal(ctx context.Context, command goalCommand, sink EventSink) error {
	return p.applyGoalCommand(ctx, command, sink)
}

func (p *CodexProvider) ActiveGoal() *Goal {
	p.goalMu.Lock()
	defer p.goalMu.Unlock()
	if p.goal == nil || p.goal.Status != "active" {
		return nil
	}
	return cloneGoal(p.goal)
}

func (p *CodexProvider) SetEventSink(sink EventSink) {
	p.activeMu.Lock()
	p.eventSink = sink
	p.activeMu.Unlock()
}

func (p *CodexProvider) startInteraction(ctx context.Context, kind codexInteractionKind, start func(chan struct{}) (bool, error)) error {
	p.activeMu.Lock()
	ready := make(chan struct{})
	p.activeReady = ready
	p.interactionKind = kind
	p.interactionCtx, p.interactionCancel = context.WithCancel(ctx)
	if p.activeTurn != "" {
		close(p.activeReady)
	}
	sink := p.eventSink
	p.activeMu.Unlock()
	if sink != nil {
		p.emitRuntimeStatus(sink)
	}
	running, err := start(ready)
	if err != nil {
		p.completeInteraction(ready, codexTurnResult{status: "failed", error: err.Error()})
	} else if !running {
		p.completeInteraction(ready, codexTurnResult{status: "completed"})
	}
	return err
}

func (p *CodexProvider) completeInteraction(ready chan struct{}, result codexTurnResult) {
	p.activeMu.Lock()
	if p.activeReady != ready || p.interactionKind == "" {
		p.activeMu.Unlock()
		return
	}
	sink := p.eventSink
	p.activeTurn = ""
	p.interactionKind = ""
	if ready != nil {
		select {
		case <-ready:
		default:
			close(ready)
		}
	}
	p.activeReady = nil
	if p.interactionCancel != nil {
		p.interactionCancel()
	}
	p.interactionCtx, p.interactionCancel = nil, nil
	p.activeMu.Unlock()
	if sink != nil {
		sink.Emit(Event{Type: EventTurnCompleted, Status: result.status, Text: result.error, suggestionContextID: result.id})
	}
}

func (p *CodexProvider) setActiveTurn(turnID string, ready chan struct{}) {
	p.activeMu.Lock()
	defer p.activeMu.Unlock()
	if p.interactionKind == "" || (ready != nil && p.activeReady != ready) {
		return
	}
	p.activeTurn = turnID
	if p.activeReady != nil {
		select {
		case <-p.activeReady:
		default:
			close(p.activeReady)
		}
	}
}

func codexTurnInputItems(input TurnInput) []map[string]any {
	items := []map[string]any{{
		"type": "text",
		"text": attachmentPrompt(input),
	}}
	for _, attachment := range input.Attachments {
		if nativeImageAttachment(attachment.MediaType) {
			items = append(items, map[string]any{"type": "localImage", "path": attachment.Path})
		}
	}
	return items
}

func (p *CodexProvider) applyGoalCommand(ctx context.Context, command goalCommand, sink EventSink) error {
	p.goalCommandMu.Lock()
	defer p.goalCommandMu.Unlock()

	existing, err := p.readGoal(ctx)
	if err != nil {
		return err
	}
	switch command.action {
	case goalCommandShow:
		p.emitGoal(sink, existing, goalEventStatus(existing, "empty"))
		return nil
	case goalCommandCreate:
		if existing != nil && existing.Status != "complete" {
			return errors.New("a goal is already set; use /goal edit <objective> or /goal clear")
		}
		return p.setCodexGoal(ctx, sink, map[string]any{
			"threadId":  p.threadID,
			"objective": command.objective,
			"status":    "active",
		})
	case goalCommandEdit:
		if existing == nil {
			return errors.New("no goal is currently set")
		}
		return p.setCodexGoal(ctx, sink, map[string]any{
			"threadId":  p.threadID,
			"objective": command.objective,
		})
	case goalCommandPause:
		if existing == nil {
			return errors.New("no goal is currently set")
		}
		return p.setCodexGoal(ctx, sink, map[string]any{
			"threadId": p.threadID,
			"status":   "paused",
		})
	case goalCommandResume:
		if existing == nil {
			return errors.New("no goal is currently set")
		}
		return p.setCodexGoal(ctx, sink, map[string]any{
			"threadId": p.threadID,
			"status":   "active",
		})
	case goalCommandClear:
		result, err := p.request(ctx, "thread/goal/clear", map[string]string{"threadId": p.threadID})
		if err != nil {
			return fmt.Errorf("clearing Codex goal: %w", err)
		}
		var response codexGoalClearResponse
		if err := json.Unmarshal(result, &response); err != nil {
			return fmt.Errorf("decoding cleared Codex goal: %w", err)
		}
		p.setGoal(nil)
		if response.Cleared {
			p.emitGoal(sink, nil, "cleared")
		} else {
			p.emitGoal(sink, nil, "empty")
		}
		p.finishInteractionIfGoalStopped()
		return nil
	default:
		return errors.New(goalUsage)
	}
}

func (p *CodexProvider) readGoal(ctx context.Context) (*Goal, error) {
	result, err := p.request(ctx, "thread/goal/get", map[string]string{"threadId": p.threadID})
	if err != nil {
		return nil, fmt.Errorf("reading Codex goal: %w", err)
	}
	goal, err := decodeCodexGoal(result)
	if err != nil {
		return nil, fmt.Errorf("decoding Codex goal: %w", err)
	}
	p.setGoal(goal)
	return goal, nil
}

func (p *CodexProvider) setCodexGoal(ctx context.Context, sink EventSink, params map[string]any) error {
	result, err := p.request(ctx, "thread/goal/set", params)
	if err != nil {
		return fmt.Errorf("updating Codex goal: %w", err)
	}
	goal, err := decodeCodexGoal(result)
	if err != nil {
		return fmt.Errorf("decoding updated Codex goal: %w", err)
	}
	if goal == nil {
		return errors.New("updating Codex goal: response did not include a goal")
	}
	p.setGoal(goal)
	p.emitGoal(sink, goal, goal.Status)
	p.finishInteractionIfGoalStopped()
	return nil
}

func decodeCodexGoal(data json.RawMessage) (*Goal, error) {
	var response codexGoalResponse
	if err := json.Unmarshal(data, &response); err != nil {
		return nil, err
	}
	return cloneGoal(response.Goal), nil
}

func cloneGoal(goal *Goal) *Goal {
	if goal == nil {
		return nil
	}
	cloned := *goal
	if goal.TokenBudget != nil {
		budget := *goal.TokenBudget
		cloned.TokenBudget = &budget
	}
	return &cloned
}

func (p *CodexProvider) setGoal(goal *Goal) bool {
	p.goalMu.Lock()
	changed := !goalsEqual(p.goal, goal)
	p.goal = cloneGoal(goal)
	p.goalMu.Unlock()
	return changed
}

func goalsEqual(left, right *Goal) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	if left.Objective != right.Objective || left.Status != right.Status || left.TokensUsed != right.TokensUsed || left.TimeUsedSeconds != right.TimeUsedSeconds {
		return false
	}
	if left.TokenBudget == nil || right.TokenBudget == nil {
		return left.TokenBudget == nil && right.TokenBudget == nil
	}
	return *left.TokenBudget == *right.TokenBudget
}

func (p *CodexProvider) goalIsActive() bool {
	p.goalMu.Lock()
	defer p.goalMu.Unlock()
	return p.goal != nil && p.goal.Status == "active"
}

func (p *CodexProvider) emitGoal(sink EventSink, goal *Goal, status string) {
	if sink == nil {
		return
	}
	sink.Emit(Event{Type: EventGoalUpdated, Goal: cloneGoal(goal), Status: status})
}

func goalEventStatus(goal *Goal, empty string) string {
	if goal == nil {
		return empty
	}
	return goal.Status
}

// Interrupt stops the active Codex turn without closing its thread.
func (p *CodexProvider) Interrupt(ctx context.Context) error {
	p.activeMu.Lock()
	turnID := p.activeTurn
	ready := p.activeReady
	kind := p.interactionKind
	sink := p.eventSink
	p.activeMu.Unlock()
	if kind == "" || ready == nil {
		return ErrNoActiveTurn
	}
	goalPaused := false
	pauseGoal := func() error {
		if kind != codexInteractionGoal || !p.goalIsActive() {
			return nil
		}
		if err := p.applyGoalCommand(ctx, goalCommand{action: goalCommandPause}, sink); err != nil {
			return fmt.Errorf("pausing Codex goal: %w", err)
		}
		goalPaused = true
		return nil
	}
	if err := pauseGoal(); err != nil {
		return err
	}
	if turnID == "" {
		select {
		case <-ready:
		case <-ctx.Done():
			return ctx.Err()
		case <-p.done:
			return errors.New("Codex app-server stopped")
		}
		p.activeMu.Lock()
		turnID = p.activeTurn
		p.activeMu.Unlock()
		if !goalPaused {
			if err := pauseGoal(); err != nil {
				return err
			}
		}
		if turnID == "" {
			if goalPaused {
				return nil
			}
			return ErrNoActiveTurn
		}
	}
	_, err := p.request(ctx, "turn/interrupt", map[string]string{
		"threadId": p.threadID,
		"turnId":   turnID,
	})
	if err != nil {
		return fmt.Errorf("interrupting Codex turn: %w", err)
	}
	p.activeMu.Lock()
	cancel := p.interactionCancel
	p.activeMu.Unlock()
	if cancel != nil {
		cancel()
	}
	return nil
}

func (p *CodexProvider) request(ctx context.Context, method string, params any) (json.RawMessage, error) {
	id := p.nextID.Add(1)
	key := strconv.FormatInt(id, 10)
	response := make(chan codexResponse, 1)
	p.pendingMu.Lock()
	p.pending[key] = response
	p.pendingMu.Unlock()
	defer func() {
		p.pendingMu.Lock()
		delete(p.pending, key)
		p.pendingMu.Unlock()
	}()

	message := map[string]any{"id": id, "method": method}
	if params != nil {
		message["params"] = params
	}
	if err := p.write(message); err != nil {
		return nil, err
	}
	select {
	case value := <-response:
		if value.Error != nil {
			return nil, &codexRequestError{method: method, code: value.Error.Code, message: value.Error.Message}
		}
		return value.Result, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-p.done:
		if p.readErr != nil {
			return nil, p.readErr
		}
		return nil, errors.New("Codex app-server stopped")
	}
}

func (p *CodexProvider) write(value any) error {
	p.writeMu.Lock()
	defer p.writeMu.Unlock()
	data, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("encoding Codex message: %w", err)
	}
	data = append(data, '\n')
	if _, err := p.stdin.Write(data); err != nil {
		return fmt.Errorf("writing Codex message: %w", err)
	}
	return nil
}

func (p *CodexProvider) readLoop(reader io.Reader) {
	defer close(p.done)
	decoder := json.NewDecoder(reader)
	for {
		var envelope struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
			Result json.RawMessage `json:"result"`
			Error  *struct {
				Code    int    `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		}
		if err := decoder.Decode(&envelope); err != nil {
			if errors.Is(err, io.EOF) {
				return
			}
			p.readErr = fmt.Errorf("decoding Codex app-server message: %w", err)
			return
		}
		if envelope.Method != "" {
			if len(envelope.ID) > 0 {
				go p.handleServerRequest(envelope.ID, envelope.Method, envelope.Params)
			} else {
				p.handleNotification(envelope.Method, envelope.Params)
			}
			continue
		}
		if len(envelope.ID) > 0 {
			key := strings.Trim(string(envelope.ID), "\"")
			p.pendingMu.Lock()
			response := p.pending[key]
			p.pendingMu.Unlock()
			if response != nil {
				response <- codexResponse{Result: envelope.Result, Error: envelope.Error}
			}
		}
	}
}

func (p *CodexProvider) handleNotification(method string, params json.RawMessage) {
	var identity struct {
		ThreadID string `json:"threadId"`
		TurnID   string `json:"turnId"`
	}
	_ = json.Unmarshal(params, &identity)
	p.activeMu.Lock()
	threadID := p.threadID
	p.activeMu.Unlock()
	if identity.ThreadID != "" && threadID != "" && identity.ThreadID != threadID {
		return
	}
	p.activeMu.Lock()
	sink := p.eventSink
	kind := p.interactionKind
	ready := p.activeReady
	activeTurn := p.activeTurn
	p.activeMu.Unlock()

	switch method {
	case "skills/changed":
		go func() {
			ctx, cancel := context.WithTimeout(p.ctx, 30*time.Second)
			defer cancel()
			if err := p.loadLoopSkill(ctx); err != nil {
				if sink != nil {
					sink.Emit(Event{Type: EventError, Text: err.Error()})
				}
				return
			}
			if sink != nil {
				p.emitRuntimeStatus(sink)
			}
		}()
		return
	case "thread/goal/updated":
		goal, err := decodeCodexGoal(params)
		if err == nil && goal != nil {
			changed := p.setGoal(goal)
			if changed && sink != nil {
				p.emitGoal(sink, goal, goal.Status)
			}
			p.finishInteractionIfGoalStopped()
		}
		return
	case "thread/goal/cleared":
		changed := p.setGoal(nil)
		if changed && sink != nil {
			p.emitGoal(sink, nil, "cleared")
		}
		p.finishInteractionIfGoalStopped()
		return
	case "thread/tokenUsage/updated":
		if usage := codexRuntimeUsage(params); usage != nil {
			usage.sourceID = threadID
			if usage.sourceID == "" {
				usage.sourceID = identity.ThreadID
			}
			p.statusMu.Lock()
			p.usage = usage
			p.statusMu.Unlock()
			if sink != nil {
				sink.Emit(Event{Type: EventRuntimeStatus, Runtime: &RuntimeStatus{Usage: usage}})
			}
		}
		return
	case "account/rateLimits/updated":
		if limit := codexWeeklyRateLimit(params); limit != nil {
			p.statusMu.Lock()
			p.weeklyLimit = limit
			p.statusMu.Unlock()
			if sink != nil {
				sink.Emit(Event{Type: EventRuntimeStatus, Runtime: &RuntimeStatus{WeeklyLimit: limit}})
			}
		}
		return
	}
	if method == "turn/started" {
		if turnID := codexNotificationTurnID(params); turnID != "" {
			p.activeMu.Lock()
			if p.interactionKind == "" {
				p.interactionKind = codexInteractionMessage
				p.activeReady = make(chan struct{})
				p.interactionCtx, p.interactionCancel = context.WithCancel(p.ctx)
			}
			p.activeMu.Unlock()
			p.setActiveTurn(turnID, nil)
			if sink != nil {
				sink.Emit(Event{Type: EventTurnStarted, Status: "running", Goal: p.ActiveGoal()})
			}
		}
		return
	}
	if method == "turn/completed" {
		var value struct {
			Turn struct {
				ID     string          `json:"id"`
				Status string          `json:"status"`
				Error  json.RawMessage `json:"error"`
			} `json:"turn"`
		}
		if json.Unmarshal(params, &value) == nil {
			result := codexTurnResult{id: value.Turn.ID, status: value.Turn.Status}
			if len(value.Turn.Error) > 0 && string(value.Turn.Error) != "null" {
				result.error = string(value.Turn.Error)
			}
			if result.status == "failed" && result.error == "" {
				result.error = "Codex turn failed"
			}
			p.activeMu.Lock()
			if value.Turn.ID != "" && p.activeTurn != "" && value.Turn.ID != p.activeTurn {
				p.activeMu.Unlock()
				return
			}
			p.activeTurn = ""
			p.activeMu.Unlock()
			if result.status == "failed" || result.status == "interrupted" || kind != codexInteractionGoal || !p.goalIsActive() {
				p.completeInteraction(ready, result)
			} else if sink != nil {
				sink.Emit(Event{Type: EventTurnProgress, Status: "completed"})
			}
		}
		p.clearCodexCommandOutputs()
		return
	}
	if sink == nil {
		return
	}

	switch method {
	case "turn/plan/updated":
		var value struct {
			Plan []struct {
				Step   string `json:"step"`
				Status string `json:"status"`
			} `json:"plan"`
		}
		if identity.TurnID == "" || identity.TurnID != activeTurn || json.Unmarshal(params, &value) != nil {
			return
		}
		var step string
		for _, item := range value.Plan {
			if item.Status == "inProgress" {
				step = progressExcerpt(item.Step)
				break
			}
		}
		sink.Emit(Event{Type: EventTurnProgress, activity: step})
	case "item/agentMessage/delta":
		var value struct {
			Delta string `json:"delta"`
		}
		if json.Unmarshal(params, &value) == nil && value.Delta != "" {
			sink.Emit(Event{Type: EventAssistantDelta, Text: value.Delta})
		}
	case "item/commandExecution/outputDelta":
		var value struct {
			ItemID string `json:"itemId"`
			Delta  string `json:"delta"`
		}
		if json.Unmarshal(params, &value) == nil && value.ItemID != "" && value.Delta != "" {
			p.appendCodexCommandOutput(value.ItemID, value.Delta)
		}
	case "item/started", "item/completed":
		p.emitCodexItem(method, params, sink)
	case "turn/diff/updated":
		var value struct {
			Diff string `json:"diff"`
		}
		if json.Unmarshal(params, &value) == nil && value.Diff != "" {
			sink.Emit(Event{Type: EventFileDiff, Diff: value.Diff})
		}
	case "error":
		sink.Emit(Event{Type: EventError, Text: string(params)})
	}
}

func codexNotificationTurnID(params json.RawMessage) string {
	var value struct {
		Turn struct {
			ID string `json:"id"`
		} `json:"turn"`
	}
	if json.Unmarshal(params, &value) != nil {
		return ""
	}
	return value.Turn.ID
}

func (p *CodexProvider) finishInteractionIfGoalStopped() {
	if p.goalIsActive() {
		return
	}
	p.activeMu.Lock()
	turnID := p.activeTurn
	kind := p.interactionKind
	ready := p.activeReady
	p.activeMu.Unlock()
	if turnID != "" || kind != codexInteractionGoal {
		return
	}
	p.completeInteraction(ready, codexTurnResult{status: "completed"})
}

func (p *CodexProvider) emitRuntimeStatus(sink EventSink) {
	status := p.runtimeStatusSnapshot()
	if !status.empty() {
		sink.Emit(Event{Type: EventRuntimeStatus, Runtime: &status})
	}
}

func (p *CodexProvider) runtimeStatusSnapshot() RuntimeStatus {
	p.statusMu.Lock()
	defer p.statusMu.Unlock()
	status := RuntimeStatus{Commands: []string{"shell", "goal"}}
	if p.loopSkillPath != "" {
		status.Commands = append(status.Commands, "loop")
	}
	status.Model = p.model
	status.Effort = p.effort
	if status.Effort == "" {
		status.Effort = p.config.Effort
	}
	if p.usage != nil {
		usage := *p.usage
		status.Usage = &usage
	}
	if p.weeklyLimit != nil {
		limit := *p.weeklyLimit
		status.WeeklyLimit = &limit
	}
	return status
}

func codexRuntimeUsage(params json.RawMessage) *RuntimeUsage {
	var value struct {
		TokenUsage *struct {
			Total struct {
				InputTokens  int64 `json:"inputTokens"`
				OutputTokens int64 `json:"outputTokens"`
				TotalTokens  int64 `json:"totalTokens"`
			} `json:"total"`
			Last struct {
				TotalTokens int64 `json:"totalTokens"`
			} `json:"last"`
			ModelContextWindow *int64 `json:"modelContextWindow"`
		} `json:"tokenUsage"`
	}
	if json.Unmarshal(params, &value) != nil || value.TokenUsage == nil {
		return nil
	}
	usage := &RuntimeUsage{
		InputTokens:   value.TokenUsage.Total.InputTokens,
		OutputTokens:  value.TokenUsage.Total.OutputTokens,
		TotalTokens:   value.TokenUsage.Total.TotalTokens,
		ContextTokens: value.TokenUsage.Last.TotalTokens,
	}
	if value.TokenUsage.ModelContextWindow != nil {
		usage.ContextWindow = *value.TokenUsage.ModelContextWindow
	}
	return usage
}

func codexWeeklyRateLimit(params json.RawMessage) *RuntimeRateLimit {
	type rateLimitWindow struct {
		UsedPercent       int    `json:"usedPercent"`
		WindowDurationMin *int64 `json:"windowDurationMins"`
	}
	var value struct {
		RateLimits *struct {
			Primary   *rateLimitWindow `json:"primary"`
			Secondary *rateLimitWindow `json:"secondary"`
		} `json:"rateLimits"`
	}
	if json.Unmarshal(params, &value) != nil || value.RateLimits == nil {
		return nil
	}
	const (
		sixDaysMinutes   = 6 * 24 * 60
		eightDaysMinutes = 8 * 24 * 60
	)
	for _, window := range []*rateLimitWindow{value.RateLimits.Secondary, value.RateLimits.Primary} {
		if window == nil || window.WindowDurationMin == nil {
			continue
		}
		if *window.WindowDurationMin < sixDaysMinutes || *window.WindowDurationMin > eightDaysMinutes {
			continue
		}
		return &RuntimeRateLimit{UsedPercent: min(100, max(0, window.UsedPercent))}
	}
	if value.RateLimits.Secondary != nil {
		return &RuntimeRateLimit{UsedPercent: min(100, max(0, value.RateLimits.Secondary.UsedPercent))}
	}
	return nil
}

func (p *CodexProvider) emitCodexItem(method string, params json.RawMessage, sink EventSink) {
	var value struct {
		Item struct {
			Type         string                 `json:"type"`
			ID           string                 `json:"id"`
			Text         string                 `json:"text"`
			Phase        string                 `json:"phase"`
			Command      string                 `json:"command"`
			Tool         string                 `json:"tool"`
			Server       string                 `json:"server"`
			Query        string                 `json:"query"`
			Status       string                 `json:"status"`
			Output       string                 `json:"aggregatedOutput"`
			Result       *codexToolResult       `json:"result"`
			ContentItems []codexToolContentItem `json:"contentItems"`
			Error        *codexToolError        `json:"error"`
		} `json:"item"`
	}
	if json.Unmarshal(params, &value) != nil {
		return
	}
	item := value.Item
	if item.Type == "agentMessage" && method == "item/completed" {
		event := Event{Type: EventAssistantMessage, Text: item.Text}
		if item.Phase == "commentary" {
			event.activity = progressExcerpt(item.Text)
		}
		sink.Emit(event)
		return
	}
	if item.Type == "commandExecution" && method == "item/started" {
		p.takeCodexCommandOutput(item.ID)
	}

	activity := "Using a tool"
	name := item.Type
	switch item.Type {
	case "commandExecution":
		name = item.Command
		activity = "Running a command"
	case "mcpToolCall":
		name = item.Server + "/" + item.Tool
	case "dynamicToolCall", "collabAgentToolCall":
		name = item.Tool
	case "webSearch":
		name = "Web search: " + item.Query
		activity = "Searching the web"
	case "fileChange":
		name = "File changes"
		activity = "Editing files"
	default:
		return
	}
	eventType := EventToolStarted
	status := "running"
	if method == "item/completed" {
		eventType = EventToolCompleted
		status = item.Status
		if status == "" {
			status = "completed"
		}
	}
	output := ""
	if method == "item/completed" {
		output = codexToolOutput(item.Type, item.Output, item.Result, item.ContentItems, item.Error)
		if item.Type == "commandExecution" {
			streamed := p.takeCodexCommandOutput(item.ID)
			if output == "" {
				output = streamed
			}
		}
	}
	sink.Emit(Event{Type: eventType, activity: activity, ToolID: item.ID, ToolName: name, Output: output, Status: status})
}

func (p *CodexProvider) appendCodexCommandOutput(itemID, delta string) {
	p.outputMu.Lock()
	defer p.outputMu.Unlock()
	if p.commandOutputs == nil {
		p.commandOutputs = make(map[string]*boundedToolOutput)
	}
	output := p.commandOutputs[itemID]
	if output == nil {
		output = newBoundedToolOutput(maxToolOutputBytes)
		p.commandOutputs[itemID] = output
	}
	output.WriteString(delta)
}

func (p *CodexProvider) takeCodexCommandOutput(itemID string) string {
	p.outputMu.Lock()
	defer p.outputMu.Unlock()
	output := p.commandOutputs[itemID]
	delete(p.commandOutputs, itemID)
	if output == nil {
		return ""
	}
	return output.String()
}

func (p *CodexProvider) clearCodexCommandOutputs() {
	p.outputMu.Lock()
	defer p.outputMu.Unlock()
	p.commandOutputs = nil
}

func codexToolOutput(
	itemType, aggregatedOutput string,
	result *codexToolResult,
	contentItems []codexToolContentItem,
	toolError *codexToolError,
) string {
	if aggregatedOutput != "" {
		return truncateToolOutput(aggregatedOutput)
	}
	output := newBoundedToolOutput(maxToolOutputBytes)
	wroteOutput := false
	appendOutput := func(text string) {
		if text == "" {
			return
		}
		if wroteOutput {
			output.WriteString("\n")
		}
		output.WriteString(text)
		wroteOutput = true
	}
	switch itemType {
	case "mcpToolCall":
		if result != nil {
			for _, raw := range result.Content {
				var content struct {
					Type string `json:"type"`
					Text string `json:"text"`
				}
				if json.Unmarshal(raw, &content) == nil && content.Type == "text" {
					appendOutput(content.Text)
				}
			}
		}
	case "dynamicToolCall":
		for _, content := range contentItems {
			if content.Type == "inputText" {
				appendOutput(content.Text)
			}
		}
	}
	if !wroteOutput && toolError != nil {
		appendOutput(toolError.Message)
	}
	return output.String()
}

func (p *CodexProvider) handleServerRequest(id json.RawMessage, method string, params json.RawMessage) {
	switch method {
	case "currentTime/read":
		_ = p.writeCodexResponse(id, map[string]any{"currentTimeAt": time.Now().Unix()})
		return
	case "mcpServer/elicitation/request":
		p.emitUnsupportedRequest(method)
		_ = p.writeCodexResponse(id, map[string]any{"action": "decline"})
		return
	case "item/tool/call":
		p.emitUnsupportedRequest(method)
		_ = p.writeCodexResponse(id, map[string]any{
			"success": false,
			"contentItems": []map[string]string{{
				"type": "inputText",
				"text": "Kelos Session does not provide client-side dynamic tools",
			}},
		})
		return
	case "item/tool/requestUserInput":
		p.handleCodexInputRequest(id, params)
		return
	default:
		p.rejectUnsupportedRequest(id, method)
		return
	}
}

func (p *CodexProvider) handleCodexInputRequest(id json.RawMessage, params json.RawMessage) {
	var value struct {
		Questions []struct {
			ID       string `json:"id"`
			Header   string `json:"header"`
			Question string `json:"question"`
			IsSecret bool   `json:"isSecret"`
			Options  []struct {
				Label       string `json:"label"`
				Description string `json:"description"`
			} `json:"options"`
		} `json:"questions"`
	}
	if err := json.Unmarshal(params, &value); err != nil || len(value.Questions) == 0 {
		_ = p.writeCodexError(id, -32602, "Codex user input request did not include valid questions")
		return
	}
	questions := make([]InputQuestion, 0, len(value.Questions))
	for _, question := range value.Questions {
		if question.ID == "" || question.Question == "" {
			_ = p.writeCodexError(id, -32602, "Codex user input question is missing an ID or question")
			return
		}
		options := make([]InputOption, 0, len(question.Options))
		for _, option := range question.Options {
			options = append(options, InputOption{Label: option.Label, Description: option.Description})
		}
		questions = append(questions, InputQuestion{
			ID:       question.ID,
			Header:   question.Header,
			Question: question.Question,
			Options:  options,
			Secret:   question.IsSecret,
		})
	}

	p.activeMu.Lock()
	sink := p.eventSink
	interactionCtx := p.interactionCtx
	p.activeMu.Unlock()
	if interactionCtx == nil {
		interactionCtx = p.ctx
	}
	if interactionCtx == nil {
		interactionCtx = context.Background()
	}
	answers := map[string][]string{}
	if sink != nil {
		resolved, err := sink.RequestInput(interactionCtx, InputRequest{
			ID:        "codex-" + strings.Trim(string(id), "\""),
			Questions: questions,
		})
		if err == nil {
			answers = resolved
		}
	}
	type answer struct {
		Answers []string `json:"answers"`
	}
	response := make(map[string]answer, len(answers))
	for questionID, values := range answers {
		response[questionID] = answer{Answers: values}
	}
	_ = p.writeCodexResponse(id, map[string]any{"answers": response})
}

func (p *CodexProvider) rejectUnsupportedRequest(id json.RawMessage, method string) {
	p.emitUnsupportedRequest(method)
	_ = p.writeCodexError(id, -32601, fmt.Sprintf("Codex server request %q is not supported by Kelos Session", method))
}

func (p *CodexProvider) emitUnsupportedRequest(method string) {
	p.activeMu.Lock()
	sink := p.eventSink
	p.activeMu.Unlock()
	if sink != nil {
		sink.Emit(Event{
			Type:   EventError,
			Text:   fmt.Sprintf("Codex server request %q is not supported", method),
			Status: "rejected",
		})
	}
}

func (p *CodexProvider) writeCodexResponse(id json.RawMessage, result any) error {
	return p.write(struct {
		ID     json.RawMessage `json:"id"`
		Result any             `json:"result"`
	}{ID: id, Result: result})
}

func (p *CodexProvider) writeCodexError(id json.RawMessage, code int, message string) error {
	return p.write(map[string]any{
		"id": id,
		"error": map[string]any{
			"code":    code,
			"message": message,
		},
	})
}

// Done closes when Codex app-server can no longer serve turns.
func (p *CodexProvider) Done() <-chan struct{} {
	return p.done
}

func (p *CodexProvider) providerError() error {
	return p.readErr
}

// Close stops Codex app-server.
func (p *CodexProvider) Close() error {
	p.cancel()
	_ = p.stdin.Close()
	select {
	case <-p.done:
	case <-time.After(5 * time.Second):
		if p.cmd.Process != nil {
			_ = p.cmd.Process.Kill()
		}
	}
	if err := p.cmd.Wait(); err != nil && !errors.Is(err, context.Canceled) {
		var exitError *exec.ExitError
		if !errors.As(err, &exitError) {
			return err
		}
	}
	return nil
}

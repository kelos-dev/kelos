package sessionruntime

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestCodexSessionSteersActiveTurn(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	stdin := &channelWriteCloser{writes: make(chan []byte, 1)}
	provider := &CodexProvider{ctx: ctx, stdin: stdin, pending: map[string]chan codexResponse{}, threadID: "thread", done: make(chan struct{})}
	journal := NewJournal()
	defer journal.Close()
	server := NewServer(Config{AgentType: "codex", StateDir: t.TempDir()}, journal, provider)
	workerDone := make(chan struct{})
	go func() { defer close(workerDone); server.runTurns(ctx) }()
	defer func() { cancel(); <-workerDone }()

	if err := server.submitClientMessage(ctx, "start", "first"); err != nil {
		t.Fatal(err)
	}
	replyToCodexRequest(t, provider, stdin, "turn/start", `{"turn":{"id":"native"}}`)
	if err := server.submitClientMessage(ctx, "/queue later", "queue"); err != nil {
		t.Fatal(err)
	}
	file, err := server.attachmentStore.Put("screen.png", strings.NewReader("\x89PNG\r\n\x1a\n"))
	if err != nil {
		t.Fatal(err)
	}
	steered := make(chan error, 1)
	go func() { steered <- server.submitClientMessage(ctx, "use this image", "follow-up", file.ID) }()
	params := replyToCodexRequest(t, provider, stdin, "turn/steer", `{"turnId":"native"}`)
	if err := <-steered; err != nil {
		t.Fatal(err)
	}
	attachments, err := server.resolveAttachmentIDs([]string{file.ID})
	if err != nil {
		t.Fatal(err)
	}
	wantInput := []any{
		map[string]any{"type": "text", "text": attachmentPrompt(TurnInput{Text: "use this image", Attachments: attachments})},
		map[string]any{"type": "localImage", "path": attachments[0].Path},
	}
	if params["threadId"] != "thread" || params["expectedTurnId"] != "native" || !reflect.DeepEqual(params["input"], wantInput) {
		t.Fatalf("turn/steer params = %#v", params)
	}
	events := journal.Snapshot()
	items, state, _ := projectHistory(events)
	if state.ActiveTurnID != "turn-1" || state.PendingTurn == nil || state.PendingTurn.Text != "later" {
		t.Fatalf("History state = %#v", state)
	}
	if len(items) != 2 || items[0].events[0].Text != "start" || items[1].events[0].Type != EventUserSteer || !reflect.DeepEqual(items[1].events[0].Attachments, []Attachment{file}) {
		t.Fatalf("Transcript = %#v", items)
	}
	if prompts := promptHistoryItems(events); len(prompts) != 3 || prompts[2].events[0].Text != "use this image" || prompts[2].events[0].TurnID != "turn-1" {
		t.Fatalf("Prompt history = %#v", prompts)
	}
	provider.handleNotification("turn/completed", json.RawMessage(`{"threadId":"thread","turn":{"id":"native","status":"completed"}}`))
	next := replyToCodexRequest(t, provider, stdin, "turn/start", `{"turn":{"id":"next"}}`)
	if !reflect.DeepEqual(next["input"], []any{map[string]any{"type": "text", "text": "later"}}) {
		t.Fatalf("Queued turn input = %#v", next)
	}
}

func TestClaudeStreamingSteer(t *testing.T) {
	for _, tt := range []struct {
		name, intermediate, final, wantStatus string
	}{
		{"queued continuation", `{"type":"result","subtype":"success","queued_turn_count":1}`, `{"type":"result","subtype":"success"}`, "completed"},
		{"interrupted stream", `{"type":"result","subtype":"success","terminal_reason":"aborted_streaming","queued_turn_count":0}`, `{"type":"result","subtype":"success","terminal_reason":"completed"}`, "completed"},
		{"interrupted tools", `{"type":"result","subtype":"success","terminal_reason":"aborted_tools","stop_reason":"tool_use"}`, `{"type":"result","subtype":"success"}`, "completed"},
		{"abort after delivery", `{"type":"result","subtype":"success","terminal_reason":"aborted_streaming"}`, `{"type":"result","subtype":"success","terminal_reason":"aborted_tools"}`, "failed"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			stdin := &channelWriteCloser{writes: make(chan []byte, 2)}
			provider := &ClaudeProvider{ctx: t.Context(), config: ProviderConfig{StateDir: t.TempDir()}, stdin: stdin, sessionID: "session-1", done: make(chan struct{})}
			sink := newProviderTestSink(nil)
			sink.completed = make(chan Event, 2)
			provider.SetEventSink(sink)
			if err := provider.StartTurn(t.Context(), TurnInput{Text: "start"}); err != nil {
				t.Fatal(err)
			}
			<-stdin.writes
			if err := provider.steer(t.Context(), TurnInput{Text: "adjust"}); err != nil {
				t.Fatal(err)
			}
			var message struct {
				UUID      string
				Type      string
				Priority  string
				SessionID string `json:"session_id"`
				Message   struct {
					Role    string
					Content []map[string]string
				}
			}
			raw := <-stdin.writes
			if err := json.Unmarshal(raw, &message); err != nil {
				t.Fatal(err)
			}
			if message.UUID == "" || message.SessionID != "session-1" || message.Type != "user" || message.Priority != "now" || message.Message.Role != "user" || !reflect.DeepEqual(message.Message.Content, []map[string]string{{"type": "text", "text": "adjust"}}) {
				t.Fatalf("Claude input = %s", raw)
			}
			provider.readLoop(strings.NewReader(fmt.Sprintf(`%s
{"type":"user","isReplay":true,"uuid":%q,"message":{"role":"user","content":"adjust"}}
{"type":"assistant","message":{"content":[{"type":"text","text":"adjusted answer"}]}}
%s
`, tt.intermediate, message.UUID, tt.final)))
			var lifecycle []string
			for _, event := range sink.snapshot() {
				switch event.Type {
				case EventTurnCompleted:
					lifecycle = append(lifecycle, event.Type+" "+event.Status)
				case EventTurnStarted, EventAssistantMessage:
					lifecycle = append(lifecycle, event.Type+" "+event.Text)
				}
			}
			if !reflect.DeepEqual(lifecycle, []string{EventTurnStarted + " ", EventAssistantMessage + " adjusted answer", EventTurnCompleted + " " + tt.wantStatus}) {
				t.Fatalf("Steered Claude turn = %v", lifecycle)
			}
		})
	}
}

func TestOpenCodeSessionInterruptsBeforeFollowUp(t *testing.T) {
	fake := newFakeOpenCodeServer(t)
	provider := newTestOpenCodeProvider(t, fake, ProviderConfig{WorkingDir: t.TempDir(), StateDir: t.TempDir()})
	journal := NewJournal()
	defer journal.Close()
	server := NewServer(Config{AgentType: "opencode"}, journal, provider)
	server.readWorkspaceDiff = func(context.Context, string) string { return "" }
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { defer close(done); server.runTurns(ctx) }()
	defer func() { cancel(); <-done }()
	if err := server.submitClientMessage(ctx, "start", "first"); err != nil {
		t.Fatal(err)
	}
	receiveOpenCodePrompt(t, fake.prompts)
	submitted := make(chan error, 1)
	go func() { submitted <- server.submitClientMessage(ctx, "adjust", "follow-up") }()
	select {
	case <-fake.aborts:
	case <-time.After(5 * time.Second):
		t.Fatal("OpenCode did not receive an abort")
	}
	_, state, _ := projectHistory(journal.Snapshot())
	if state.PendingTurn == nil || state.PendingTurn.Text != "adjust" {
		t.Fatalf("Pending follow-up = %#v", state.PendingTurn)
	}
	fake.emit("session.idle", map[string]string{"sessionID": fake.sessionID})
	if err := <-submitted; err != nil {
		t.Fatal(err)
	}
	got := receiveOpenCodePrompt(t, fake.prompts)
	if !reflect.DeepEqual(got["parts"], []any{map[string]any{"type": "text", "text": "adjust"}}) {
		t.Fatalf("OpenCode follow-up = %#v", got)
	}
	waitForSessionEvent(t, journal, func(e Event) bool {
		return e.Type == EventTurnCompleted && e.TurnID == "turn-1" && e.Status == "interrupted"
	})
}

func TestCodexSteerRejection(t *testing.T) {
	for _, test := range []struct {
		message string
		queue   bool
	}{
		{"no active turn to steer", true},
		{"cannot steer a compact turn", true},
		{"invalid input", false},
	} {
		t.Run(test.message, func(t *testing.T) {
			stdin := &channelWriteCloser{writes: make(chan []byte, 1)}
			provider := &CodexProvider{ctx: t.Context(), stdin: stdin, pending: map[string]chan codexResponse{}, threadID: "thread", done: make(chan struct{})}
			journal := NewJournal()
			defer journal.Close()
			server := NewServer(Config{AgentType: "codex"}, journal, provider)
			provider.handleNotification("turn/started", json.RawMessage(`{"threadId":"thread","turn":{"id":"native"}}`))
			submission := make(chan error, 1)
			go func() { submission <- server.submitClientMessage(t.Context(), "follow-up", "request") }()
			var response codexResponse
			if err := json.Unmarshal([]byte(`{"error":{"code":-32600,"message":"`+test.message+`"}}`), &response); err != nil {
				t.Fatal(err)
			}
			respondToCodexRequest(t, provider, stdin, "turn/steer", response)
			err := <-submission
			if test.queue {
				if err != nil || server.pendingTurn == nil || server.pendingTurn.text != "follow-up" {
					t.Fatalf("Queued turn = %#v, error = %v", server.pendingTurn, err)
				}
			} else if err == nil || !strings.Contains(err.Error(), test.message) || server.pendingTurn != nil {
				t.Fatalf("Rejected submission = %v, pending = %#v", err, server.pendingTurn)
			}
			for _, event := range journal.Snapshot() {
				if event.Type == EventUserSteer {
					t.Fatalf("Rejected steer recorded as accepted: %#v", event)
				}
			}
			provider.handleNotification("turn/completed", json.RawMessage(`{"threadId":"thread","turn":{"id":"native","status":"completed"}}`))
		})
	}
}

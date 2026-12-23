package sessionruntime

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestCodexTurnProgress(t *testing.T) {
	journal := NewJournal()
	defer journal.Close()
	provider := &CodexProvider{ctx: t.Context(), threadID: "root"}
	server := NewServer(Config{AgentType: "codex"}, journal, provider)
	defer server.events.close()
	const task = "Fix session reconnect #123"
	server.events.begin(t.Context(), turnRequest{id: "one", text: task})
	send := func(method, params string) { provider.handleNotification(method, json.RawMessage(params)) }
	check := func(activity string) {
		t.Helper()
		events := journal.Snapshot()
		want := TurnProgress{Task: task, Activity: activity}
		var live *TurnProgress
		for _, event := range events {
			if event.Progress != nil {
				live = event.Progress
			}
		}
		if live == nil || *live != want {
			t.Fatalf("Live progress = %+v, want %+v", live, want)
		}
		items, state, _ := projectHistory(events)
		if state.Progress == nil || *state.Progress != want {
			t.Fatalf("History progress = %+v, want %+v", state.Progress, want)
		}
		for _, item := range items {
			for _, event := range item.events {
				if event.Progress != nil || event.Type == EventTurnProgress {
					t.Fatalf("Unexpected progress in transcript item %d", event.ID)
				}
			}
		}
	}
	send("turn/started", `{"turn":{"id":"native"}}`)
	send("item/agentMessage/delta", `{"delta":"Draft text"}`)
	send("item/completed", `{"item":{"type":"reasoning","text":"Private analysis"}}`)
	send("item/completed", `{"item":{"type":"agentMessage","text":"Unknown message phase"}}`)
	check("")
	send("item/completed", `{"item":{"type":"agentMessage","phase":"commentary","text":"Checking the history"}}`)
	check("Last update · Checking the history")
	send("item/started", `{"item":{"type":"commandExecution","id":"a","command":"echo hidden"}}`)
	check("Running a command")
	send("item/started", `{"item":{"type":"webSearch","id":"b","query":"hidden"}}`)
	check("Searching the web")
	send("turn/plan/updated", `{"turnId":"native","plan":[{"step":"Prepare","status":"completed"},{"step":"Check the retry logic","status":"inProgress"}]}`)
	send("turn/plan/updated", `{"turnId":"other","plan":[]}`)
	send("turn/plan/updated", `{"threadId":"child","turnId":"native","plan":[]}`)
	send("item/completed", `{"item":{"type":"webSearch","id":"b"}}`)
	if err := journal.Append(Event{Type: EventUserMessage, Text: "Queued request", TurnID: "two"}); err != nil {
		t.Fatal(err)
	}
	check("Check the retry logic")
	send("turn/plan/updated", `{"turnId":"native","plan":[{"step":"Future step","status":"pending"}]}`)
	check("Running a command")
	send("item/completed", `{"item":{"type":"commandExecution","id":"a","aggregatedOutput":"hidden"}}`)
	check("Last update · Checking the history")
	send("item/started", `{"item":{"type":"mcpToolCall","id":"c","server":"private","tool":"hidden"}}`)
	check("Using a tool")
	send("item/completed", `{"item":{"type":"mcpToolCall","id":"c"}}`)
	send("item/completed", `{"item":{"type":"agentMessage","phase":"final_answer","text":"Final answer"}}`)
	check("")
	send("turn/completed", `{"turn":{"id":"native","status":"completed"}}`)
	_, state, _ := projectHistory(journal.Snapshot())
	if state.Progress != nil || state.ActiveTurnID != "" {
		t.Fatalf("Completed turn retained progress: %+v", state)
	}
}

func TestCodexGoalProgress(t *testing.T) {
	journal := NewJournal()
	defer journal.Close()
	stdin := &channelWriteCloser{writes: make(chan []byte, 1)}
	provider := &CodexProvider{ctx: t.Context(), interactionKind: codexInteractionGoal, activeTurn: "native", stdin: stdin, pending: map[string]chan codexResponse{}}
	server := NewServer(Config{AgentType: "codex"}, journal, provider)
	defer server.events.close()
	server.events.begin(t.Context(), turnRequest{id: "one", text: "/goal resume", command: sessionCommand{kind: sessionCommandGoal}})
	provider.handleNotification("thread/goal/updated", json.RawMessage(`{"goal":{"objective":"Improve coverage","status":"active"}}`))
	provider.handleNotification("item/started", json.RawMessage(`{"item":{"type":"fileChange","id":"a"}}`))
	_, state, _ := projectHistory(journal.Snapshot())
	if state.Progress == nil || *state.Progress != (TurnProgress{Task: "Improve coverage", Activity: "Editing files"}) {
		t.Fatalf("Active goal progress = %+v", state.Progress)
	}
	edited := make(chan error, 1)
	go func() {
		edited <- server.submitClientMessage(t.Context(), ClientRequest{Text: "/goal edit Improve history"})
	}()
	replyToCodexRequest(t, provider, stdin, "thread/goal/get", `{"goal":{"objective":"Improve coverage","status":"active"}}`)
	replyToCodexRequest(t, provider, stdin, "thread/goal/set", `{"goal":{"objective":"Improve history","status":"active"}}`)
	if err := <-edited; err != nil {
		t.Fatal(err)
	}
	_, state, _ = projectHistory(journal.Snapshot())
	if state.Progress == nil || *state.Progress != (TurnProgress{Task: "Improve history", Activity: "Editing files"}) {
		t.Fatalf("Edited goal progress = %+v", state.Progress)
	}
	provider.handleNotification("turn/completed", json.RawMessage(`{"turn":{"id":"native","status":"completed"}}`))
	_, state, _ = projectHistory(journal.Snapshot())
	if state.Progress == nil || *state.Progress != (TurnProgress{Task: "Improve history"}) {
		t.Fatalf("Between-turn goal progress = %+v", state.Progress)
	}
}

func TestCodexAutonomousGoalProgress(t *testing.T) {
	journal := newJournal(2)
	defer journal.Close()
	provider := &CodexProvider{ctx: t.Context()}
	server := NewServer(Config{AgentType: "codex"}, journal, provider)
	defer server.events.close()
	provider.setGoal(&Goal{Objective: "Improve coverage", Status: "active"})
	provider.handleNotification("turn/started", json.RawMessage(`{"turn":{"id":"native"}}`))
	_, state, _ := projectHistory(journal.Snapshot())
	if state.Progress == nil || state.Progress.Task != "Improve coverage" {
		t.Fatalf("Autonomous goal progress = %+v", state.Progress)
	}
	started := state.ActiveTurnStarted
	provider.handleNotification("thread/goal/updated", json.RawMessage(`{"goal":{"objective":"Improve history","status":"active"}}`))
	provider.handleNotification("turn/plan/updated", json.RawMessage(`{"turnId":"native","plan":[{"status":"inProgress","step":"Check history"}]}`))
	for range 3 {
		provider.handleNotification("item/agentMessage/delta", json.RawMessage(`{"delta":"text"}`))
	}
	_, state, _ = projectHistory(journal.Snapshot())
	server.events.restoreProgress(&state)
	if state.Progress == nil || *state.Progress != (TurnProgress{Task: "Improve history", Activity: "Check history"}) || !state.ActiveTurnStarted.Equal(*started) {
		t.Fatalf("Autonomous goal after history rollover = %+v", state)
	}
}

func TestProgressExcerpt(t *testing.T) {
	for _, text := range []string{
		"Make the composer sticky on mobile", "Add CSV export to the report page",
		"Fix the task-list rendering", "Fix 3 failing tests", "Update docs: session progress",
		"Check the CI/CD workflow (phase 2)",
	} {
		if got := progressExcerpt(text); got != text {
			t.Errorf("Excerpt = %q, want %q", got, text)
		}
	}
	for _, text := range []string{
		"!run tests", "git status", "Running make test", "Run: git status", "Use sk-abc", "Review `make test`", "<agora-message from=\"agent\">message</agora-message>",
		"Open https://example.org", "Use password hunter", "Bearer abc", "Check sk-abcdefghijk1234",
		strings.Repeat("Read more ", 12) + "token",
	} {
		if got := progressExcerpt(text); got != "" {
			t.Errorf("Unexpected progress excerpt %q", got)
		}
	}
	if got := progressExcerpt("  Check   history\nOther details"); got != "Check history" {
		t.Errorf("First line = %q", got)
	}
	if got := progressExcerpt(strings.Repeat("検", 81)); got != strings.Repeat("検", 79)+"…" {
		t.Errorf("Truncated excerpt = %q", got)
	}
}

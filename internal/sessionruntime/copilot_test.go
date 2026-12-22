package sessionruntime

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func copilotTestConfig(t *testing.T) ProviderConfig {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	const agent = `#!/usr/bin/env node
const assert = require('node:assert/strict');
const lines = require('node:readline').createInterface({input: process.stdin});
assert.deepEqual(process.argv.slice(2), ['--acp', '--allow-all', '--no-auto-update', '--model', 'test', '--reasoning-effort', 'high']);
const send = message => console.log(JSON.stringify({jsonrpc:'2.0', ...message}));
const sessionId = 'session-1';
const update = update => send({method:'session/update', params:{sessionId, update}});
let promptID;
lines.on('line', line => {
  const {method, id, params, result} = JSON.parse(line);
  switch (method) {
  case 'initialize':
    assert.equal(params.protocolVersion, 1);
    assert.deepEqual(params.clientCapabilities.elicitation.form, {});
    return send({id, result:{protocolVersion:1}});
  case 'session/new':
    assert.equal(params.cwd, process.cwd());
    return send({id, result:{sessionId, models:{currentModelId:'selected'}}});
  case 'session/load':
    if (params.sessionId !== sessionId) return send({id, error:{code:-1, message:'unknown session'}});
    update({sessionUpdate:'agent_message_chunk', content:{type:'text', text:'history'}});
    return send({id, result:{}});
  case 'session/prompt':
    assert.equal(params.sessionId, sessionId);
    promptID = id;
    if (params.prompt[0].text === 'wait') return;
    if (params.prompt[0].text === 'resume') return send({id, result:{stopReason:'end_turn'}});
    if (params.prompt[0].text === 'fail') return send({id, error:{code:-1, message:'prompt failed'}});
    assert.match(params.prompt[0].text, /<user_shell_command>.*pwd.*\/workspace/s);
    assert.match(params.prompt[1].text, /inspect.*\/files\/info.txt/s);
    update({sessionUpdate:'tool_call', toolCallId:'tool', title:'Read file', status:'pending'});
    update({sessionUpdate:'tool_call_update', toolCallId:'tool', status:'completed', rawOutput:{content:'data'}});
    return send({method:'elicitation/create', id:0, params:{sessionId, mode:'form', message:'Pick a color',
      requestedSchema:{type:'object', properties:{
        answer:{type:'string', title:'Color', enum:['red','blue']},
        save:{type:'boolean', title:'Save choice'},
        tags:{type:'array', items:{anyOf:[{const:'a',title:'Alpha'},{const:'b',title:'Beta'}]}},
      }}}});
  case undefined:
    assert.equal(id, 0);
    assert.deepEqual(result, {action:'accept', content:{answer:'red', save:true, tags:['a','b']}});
    update({sessionUpdate:'agent_message_chunk', content:{type:'text', text:'Red it is'}});
    update({sessionUpdate:'usage_update', used:64, size:128000});
    return send({id:promptID, result:{stopReason:'end_turn', usage:{inputTokens:6,outputTokens:2,totalTokens:8}}});
  case '_session/steering':
    assert.equal(params.sessionId, sessionId);
    assert.deepEqual(params.prompt, [{type:'text',text:'redirect'}]);
    return send({id, result:{outcome:'injected'}});
  case 'session/cancel':
    assert.equal(params.sessionId, sessionId);
    return send({id:promptID, result:{stopReason:'cancelled'}});
  default:
    assert.fail(method);
  }
});
`
	if err := os.WriteFile(filepath.Join(dir, "copilot"), []byte(agent), 0700); err != nil {
		t.Fatal(err)
	}
	return ProviderConfig{
		AgentType: "copilot", WorkingDir: dir, StateDir: dir, Model: "test", Effort: "high",
		Environment: []string{"HOME=" + dir, "PATH=" + os.Getenv("PATH")},
	}
}

func startTestCopilot(t *testing.T, config ProviderConfig, sink EventSink) *CopilotProvider {
	t.Helper()
	config.EventSink = sink
	provider, err := NewProvider(t.Context(), config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = provider.Close() })
	return provider.(*CopilotProvider)
}

func TestCopilotSession(t *testing.T) {
	config := copilotTestConfig(t)
	sink := newProviderTestSink(map[string][]string{"answer": {"red"}, "save": {"true"}, "tags": {"a", "b"}})
	p := startTestCopilot(t, config, sink)
	if _, err := os.Stat(p.statePath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("empty session should have no saved ID, got %v", err)
	}
	if err := p.recordShellCommand(t.Context(), shellCommandRecord{command: "pwd", output: "/workspace"}); err != nil {
		t.Fatal(err)
	}
	input := TurnInput{Text: "inspect", Attachments: []ResolvedAttachment{{
		Attachment: Attachment{Name: "info.txt", MediaType: "text/plain"}, Path: "/files/info.txt",
	}}}
	if err := p.StartTurn(t.Context(), input); err != nil {
		t.Fatal(err)
	}
	sink.waitForCompletion(t, "completed")
	select {
	case req := <-sink.inputs:
		if len(req.Questions) != 3 {
			t.Fatalf("questions = %#v", req.Questions)
		}
		q := req.Questions[0]
		if q.ID != "answer" || q.Question != "Pick a color" || q.Header != "Color" || !slices.Equal(q.Options, []InputOption{{Label: "red"}, {Label: "blue"}}) {
			t.Fatalf("question = %#v", q)
		}
		tags := req.Questions[2]
		if !tags.MultiSelect || !slices.Equal(tags.Options, []InputOption{{Label: "a", Description: "Alpha"}, {Label: "b", Description: "Beta"}}) {
			t.Fatalf("multi-select question = %#v", tags)
		}
	default:
		t.Fatal("missing input request")
	}
	events := sink.snapshot()
	if len(events) < 3 || events[0].Type != EventToolStarted || events[0].ToolID != "tool" ||
		events[1].Type != EventToolCompleted || events[1].ToolName != "Read file" || events[1].Output != "data" ||
		events[2].Type != EventAssistantDelta || events[2].Text != "Red it is" {
		t.Fatalf("events = %#v", events)
	}
	status := p.runtimeStatusSnapshot()
	want := RuntimeUsage{sourceID: "session-1", InputTokens: 6, OutputTokens: 2, TotalTokens: 8, ContextTokens: 64, ContextWindow: 128000}
	if status.Model != "selected" || status.Effort != "high" || status.Usage == nil || *status.Usage != want || !slices.Equal(status.Commands, []string{"shell"}) {
		t.Fatalf("status = %+v, usage = %+v", status, status.Usage)
	}
	_ = p.Close()
	assertProviderTestFile(t, p.statePath, "session-1\n")
	config.previousUsage = conversationUsage{SourceID: "session-1", InputTokens: 6, OutputTokens: 2}
	resumed := newProviderTestSink(nil)
	p = startTestCopilot(t, config, resumed)
	if usage := p.runtimeStatusSnapshot().Usage; usage == nil || usage.InputTokens != 6 || usage.OutputTokens != 2 {
		t.Fatalf("resumed usage = %+v", usage)
	}
	if !p.saved || len(resumed.snapshot()) != 0 {
		t.Fatalf("expected a resumed session without replayed events, got %#v", resumed.snapshot())
	}
}

func TestCopilotSteeringAndInterrupt(t *testing.T) {
	config := copilotTestConfig(t)
	sink := newProviderTestSink(nil)
	p := startTestCopilot(t, config, sink)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if err := p.StartTurn(ctx, TurnInput{Text: "wait"}); err != nil {
		t.Fatal(err)
	}
	if err := p.steer(ctx, TurnInput{Text: "redirect"}); err != nil {
		t.Fatal(err)
	}
	if err := p.Interrupt(ctx); err != nil {
		t.Fatal(err)
	}
	sink.waitForCompletion(t, "interrupted")
	if err := p.steer(ctx, TurnInput{Text: "idle"}); !errors.Is(err, ErrNoActiveTurn) {
		t.Fatalf("idle steer error = %v", err)
	}
	if err := p.StartTurn(ctx, TurnInput{Text: "fail"}); err != nil {
		t.Fatal(err)
	}
	select {
	case event := <-sink.completed:
		if event.Status != "failed" || event.Text != "prompt failed" {
			t.Fatalf("failure = %#v", event)
		}
	case <-ctx.Done():
		t.Fatal("missing failure event")
	}
}

func TestCopilotSessionFollowUps(t *testing.T) {
	p := startTestCopilot(t, copilotTestConfig(t), nil)
	journal := NewJournal()
	defer journal.Close()
	server := NewServer(Config{AgentType: "copilot"}, journal, p)
	server.readWorkspaceDiff = func(context.Context, string) string { return "" }
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { defer close(done); server.runTurns(ctx) }()
	defer func() { cancel(); <-done }()

	if err := server.submitClientMessage(ctx, ClientRequest{Text: "wait"}); err != nil {
		t.Fatal(err)
	}
	waitForSessionEvent(t, journal, func(e Event) bool { return e.Type == EventTurnStarted })
	if err := server.submitClientMessage(ctx, ClientRequest{Text: "redirect"}); err != nil {
		t.Fatal(err)
	}
	waitForSessionEvent(t, journal, func(e Event) bool {
		return e.Type == EventUserSteer && e.TurnID == "turn-1" && e.Text == "redirect"
	})
	if err := server.submitClientMessage(ctx, ClientRequest{Text: "resume", Immediate: true}); err != nil {
		t.Fatal(err)
	}
	waitForSessionEvent(t, journal, func(e Event) bool {
		return e.Type == EventTurnCompleted && e.TurnID == "turn-1" && e.Status == "interrupted"
	})
	waitForSessionEvent(t, journal, func(e Event) bool {
		return e.Type == EventTurnCompleted && e.TurnID == "turn-2" && e.Status == "completed"
	})
}

func TestCopilotRejectsMissingConversation(t *testing.T) {
	config := copilotTestConfig(t)
	writeProviderTestFile(t, filepath.Join(config.StateDir, "copilot-session-id"), "unknown")
	if p, err := NewProvider(t.Context(), config); err == nil {
		_ = p.Close()
		t.Fatal("expected load failure")
	} else if !strings.Contains(err.Error(), "unknown session") {
		t.Fatal(err)
	}
}

func TestCopilotCumulativeUSDCost(t *testing.T) {
	g := testSubsessionGroup(t, subsessionStateDir(t))
	p := &CopilotProvider{sessionID: "one", sink: g.root.events, turn: t.Context(), stopInput: func() {}}
	p.update([]byte(`{"sessionId":"one","update":{"sessionUpdate":"usage_update","cost":{"currency":"credits","amount":4}}}`))
	if g.usage.Total != nil {
		t.Fatalf("credits were counted as USD: %+v", g.usage.Total)
	}
	p.update([]byte(`{"sessionId":"one","update":{"sessionUpdate":"usage_update","cost":{"currency":"USD","amount":0.15}}}`))
	p.update([]byte(`{"sessionId":"one","update":{"sessionUpdate":"usage_update","cost":{"currency":"USD","amount":0.25}}}`))
	p.complete(copilotMessage{Result: []byte(`{"stopReason":"end_turn","usage":{"inputTokens":30,"outputTokens":4}}`)})
	assertSessionUsage(t, g.usage.Total, 30, 4, "0.25")
}

package sessionruntime

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"k8s.io/apimachinery/pkg/api/resource"
)

// CopilotProvider owns a single Agent Client Protocol conversation over stdio.
type CopilotProvider struct {
	cancel  context.CancelFunc
	done    chan struct{}
	readErr error
	writeMu sync.Mutex
	encoder *json.Encoder

	mu        sync.Mutex
	nextID    int
	pending   map[string]chan copilotMessage
	sink      EventSink
	sessionID string
	statePath string
	saved     bool
	turn      context.Context
	stopInput context.CancelFunc
	shell     []shellCommandRecord
	status    RuntimeStatus
	tools     map[string]string
}

type copilotMessage struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
	Result json.RawMessage `json:"result"`
	Error  *struct {
		Message string `json:"message"`
	} `json:"error"`
}

// NewCopilotProvider negotiates ACP and opens or resumes the retained conversation.
func NewCopilotProvider(ctx context.Context, config ProviderConfig) (*CopilotProvider, error) {
	args := []string{"--acp", "--allow-all", "--no-auto-update"}
	if config.Model != "" {
		args = append(args, "--model", config.Model)
	}
	if config.Effort != "" {
		args = append(args, "--reasoning-effort", config.Effort)
	}
	lifetime, cancel := context.WithCancel(ctx)
	cmd := exec.CommandContext(lifetime, "copilot", args...)
	cmd.Dir, cmd.Env, cmd.Stderr = config.WorkingDir, config.Environment, os.Stderr
	// The npm launcher can spawn the native CLI with the same stdio pipes.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	stdin, err := cmd.StdinPipe()
	if err != nil {
		cancel()
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		cancel()
		return nil, fmt.Errorf("starting Copilot ACP server: %w", err)
	}
	p := &CopilotProvider{
		cancel:    cancel,
		done:      make(chan struct{}),
		encoder:   json.NewEncoder(stdin),
		pending:   make(map[string]chan copilotMessage),
		sink:      config.EventSink,
		statePath: filepath.Join(config.StateDir, "copilot-session-id"),
		status:    RuntimeStatus{Commands: []string{"shell"}, Model: config.Model, Effort: config.Effort},
	}
	go func() {
		p.readErr = p.readLoop(stdout)
		cancel()
		p.mu.Lock()
		if p.stopInput != nil {
			p.stopInput()
		}
		p.mu.Unlock()
		_ = cmd.Wait()
		close(p.done)
	}()
	startup, stop := context.WithTimeout(ctx, time.Minute)
	defer stop()
	if err := p.open(startup, config.WorkingDir, config.previousUsage); err != nil {
		_ = p.Close()
		return nil, err
	}
	return p, nil
}

func (p *CopilotProvider) open(ctx context.Context, cwd string, previous conversationUsage) error {
	var version struct {
		ProtocolVersion int `json:"protocolVersion"`
	}
	if err := p.call(ctx, "initialize", map[string]any{
		"protocolVersion": 1,
		"clientCapabilities": map[string]any{
			"elicitation": map[string]any{"form": struct{}{}},
			"_meta":       map[string]any{"github.com/copilot": map[string]bool{"interactive": true}},
		},
	}, &version); err != nil {
		return err
	}
	if version.ProtocolVersion != 1 {
		return fmt.Errorf("unsupported Copilot ACP version %d", version.ProtocolVersion)
	}
	method := "session/new"
	params := map[string]any{"cwd": cwd, "mcpServers": []any{}}
	data, err := os.ReadFile(p.statePath)
	id := strings.TrimSpace(string(data))
	if err == nil {
		if id == "" {
			return errors.New("saved Copilot session ID is empty")
		}
		method = "session/load"
		params["sessionId"] = id
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("reading Copilot session ID: %w", err)
	}
	var result struct {
		SessionID string `json:"sessionId"`
		Models    struct {
			CurrentModelID string `json:"currentModelId"`
		} `json:"models"`
	}
	if err := p.call(ctx, method, params, &result); err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if method == "session/load" {
		p.sessionID = id
		p.status.Usage = previous.resume(id)
		p.saved = true
	} else {
		p.sessionID = result.SessionID
		if p.sessionID == "" {
			return errors.New("Copilot did not return a session ID")
		}
	}
	if result.Models.CurrentModelID != "" {
		p.status.Model = result.Models.CurrentModelID
	}
	return nil
}

func (p *CopilotProvider) SetEventSink(sink EventSink) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.sink = sink
}

func (p *CopilotProvider) runtimeStatusSnapshot() RuntimeStatus {
	p.mu.Lock()
	defer p.mu.Unlock()
	return cloneRuntimeStatus(p.status)
}

func (p *CopilotProvider) recordShellCommand(_ context.Context, record shellCommandRecord) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.shell = append(p.shell, record)
	return nil
}

func (p *CopilotProvider) prompt(input TurnInput, shell []shellCommandRecord) map[string]any {
	blocks := make([]map[string]string, 0, len(shell)+1)
	for _, record := range shell {
		blocks = append(blocks, map[string]string{"type": "text", "text": formatShellCommandRecord(record)})
	}
	blocks = append(blocks, map[string]string{"type": "text", "text": attachmentPrompt(input)})
	return map[string]any{"sessionId": p.sessionID, "prompt": blocks}
}

func (p *CopilotProvider) StartTurn(ctx context.Context, input TurnInput) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.turn != nil {
		return errors.New("Copilot already has an active turn")
	}
	// An empty conversation cannot be loaded until Copilot receives a prompt.
	if !p.saved {
		if err := os.WriteFile(p.statePath, []byte(p.sessionID+"\n"), 0600); err != nil {
			return fmt.Errorf("saving Copilot session ID: %w", err)
		}
		p.saved = true
	}
	if err := p.write(map[string]any{"jsonrpc": "2.0", "method": "session/prompt", "id": "prompt", "params": p.prompt(input, p.shell)}); err != nil {
		return err
	}
	p.shell = nil
	p.turn, p.stopInput = context.WithCancel(ctx)
	p.tools = make(map[string]string)
	return nil
}

func (p *CopilotProvider) steer(ctx context.Context, input TurnInput) error {
	p.mu.Lock()
	active := p.turn != nil && p.turn.Err() == nil
	p.mu.Unlock()
	if !active {
		return ErrNoActiveTurn
	}
	var result struct {
		Outcome string `json:"outcome"`
	}
	if err := p.call(ctx, "_session/steering", p.prompt(input, nil), &result); err != nil {
		return err
	}
	switch result.Outcome {
	case "injected":
		return nil
	case "promptRequired":
		return ErrNoActiveTurn
	default:
		return fmt.Errorf("unexpected Copilot steering outcome %q", result.Outcome)
	}
}

func (p *CopilotProvider) Interrupt(_ context.Context) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.turn == nil {
		return ErrNoActiveTurn
	}
	p.stopInput()
	return p.write(map[string]any{"jsonrpc": "2.0", "method": "session/cancel", "params": map[string]string{"sessionId": p.sessionID}})
}

func (p *CopilotProvider) write(message any) error {
	p.writeMu.Lock()
	defer p.writeMu.Unlock()
	if err := p.encoder.Encode(message); err != nil {
		return fmt.Errorf("writing Copilot ACP message: %w", err)
	}
	return nil
}

func (p *CopilotProvider) call(ctx context.Context, method string, params, result any) error {
	response := make(chan copilotMessage, 1)
	p.mu.Lock()
	p.nextID++
	id := p.nextID
	key := strconv.Itoa(id)
	p.pending[key] = response
	p.mu.Unlock()
	defer func() {
		p.mu.Lock()
		delete(p.pending, key)
		p.mu.Unlock()
	}()
	if err := p.write(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params}); err != nil {
		return err
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-p.done:
		return providerStopError(p)
	case msg := <-response:
		if msg.Error != nil {
			return fmt.Errorf("Copilot %s: %s", method, msg.Error.Message)
		}
		if err := json.Unmarshal(msg.Result, result); err != nil {
			return fmt.Errorf("decoding Copilot %s: %w", method, err)
		}
		return nil
	}
}

func (p *CopilotProvider) readLoop(stdout io.Reader) error {
	decoder := json.NewDecoder(stdout)
	for {
		var msg copilotMessage
		if err := decoder.Decode(&msg); err != nil {
			return fmt.Errorf("reading Copilot ACP message: %w", err)
		}
		switch {
		case msg.Method == "session/update":
			p.update(msg.Params)
		case msg.Method != "" && msg.ID != nil:
			p.handleRequest(msg)
		case msg.Method != "":
			continue
		case string(msg.ID) == `"prompt"`:
			p.complete(msg)
		default:
			p.mu.Lock()
			reply := p.pending[string(msg.ID)]
			p.mu.Unlock()
			if reply != nil {
				reply <- msg
			}
		}
	}
}

func (p *CopilotProvider) complete(msg copilotMessage) {
	var result struct {
		StopReason string        `json:"stopReason"`
		Usage      *RuntimeUsage `json:"usage"`
	}
	err := json.Unmarshal(msg.Result, &result)
	p.mu.Lock()
	if p.turn == nil {
		p.mu.Unlock()
		return
	}
	event := Event{Type: EventTurnCompleted, Status: "completed"}
	switch {
	case p.turn.Err() != nil || result.StopReason == "cancelled":
		event.Status = "interrupted"
	case msg.Error != nil:
		event.Status, event.Text = "failed", msg.Error.Message
	case err != nil:
		event.Status, event.Text = "failed", err.Error()
	case result.StopReason != "end_turn":
		event.Status, event.Text = "failed", "Copilot stopped: "+result.StopReason
	}
	p.stopInput()
	p.turn, p.stopInput, p.tools = nil, nil, nil
	sink := p.sink
	if usage := result.Usage; usage != nil {
		if p.status.Usage == nil {
			p.status.Usage = &RuntimeUsage{sourceID: p.sessionID}
		}
		p.status.Usage.InputTokens += usage.InputTokens
		p.status.Usage.OutputTokens += usage.OutputTokens
		p.status.Usage.TotalTokens += usage.TotalTokens
	}
	p.mu.Unlock()
	if result.Usage != nil {
		status := p.runtimeStatusSnapshot()
		sink.Emit(Event{Type: EventRuntimeStatus, Runtime: &status})
	}
	sink.Emit(event)
}

func (p *CopilotProvider) update(raw json.RawMessage) {
	var params struct {
		SessionID string `json:"sessionId"`
		Update    struct {
			Kind      string          `json:"sessionUpdate"`
			Content   json.RawMessage `json:"content"`
			ToolID    string          `json:"toolCallId"`
			Title     string          `json:"title"`
			Status    string          `json:"status"`
			RawOutput json.RawMessage `json:"rawOutput"`
			Used      int64           `json:"used"`
			Size      int64           `json:"size"`
			Cost      *struct {
				Amount   *resource.Quantity `json:"amount"`
				Currency string             `json:"currency"`
			} `json:"cost"`
		} `json:"update"`
	}
	if json.Unmarshal(raw, &params) != nil {
		return
	}
	p.mu.Lock()
	// session/load replays messages already held in the Kelos journal.
	if p.turn == nil || params.SessionID != p.sessionID {
		p.mu.Unlock()
		return
	}
	sink := p.sink
	update := params.Update
	var event Event
	switch update.Kind {
	case "agent_message_chunk":
		var content struct {
			Text string `json:"text"`
		}
		if json.Unmarshal(update.Content, &content) == nil && content.Text != "" {
			event = Event{Type: EventAssistantDelta, Text: content.Text}
		}
	case "tool_call":
		p.tools[update.ToolID] = update.Title
		event = Event{Type: EventToolStarted, ToolID: update.ToolID, ToolName: update.Title, Status: "running"}
	case "tool_call_update":
		if update.Status == "completed" || update.Status == "failed" {
			var output struct {
				Content string `json:"content"`
				Message string `json:"message"`
			}
			_ = json.Unmarshal(update.RawOutput, &output)
			event = Event{
				Type: EventToolCompleted, ToolID: update.ToolID, Status: update.Status,
				ToolName: cmp.Or(update.Title, p.tools[update.ToolID]),
				Output:   truncateToolOutput(cmp.Or(output.Content, output.Message)),
			}
			delete(p.tools, update.ToolID)
		}
	case "usage_update":
		if p.status.Usage == nil {
			p.status.Usage = &RuntimeUsage{sourceID: p.sessionID}
		}
		p.status.Usage.ContextTokens, p.status.Usage.ContextWindow = update.Used, update.Size
		if cost := update.Cost; cost != nil && cost.Currency == "USD" && cost.Amount != nil && cost.Amount.Sign() >= 0 {
			p.status.Usage.CostUSD = cost.Amount
		}
		status := cloneRuntimeStatus(p.status)
		event = Event{Type: EventRuntimeStatus, Runtime: &status}
	}
	p.mu.Unlock()
	if event.Type != "" {
		sink.Emit(event)
	}
}

func (p *CopilotProvider) Done() <-chan struct{} { return p.done }

func (p *CopilotProvider) providerError() error { return p.readErr }

func (p *CopilotProvider) Close() error {
	p.cancel()
	<-p.done
	return nil
}

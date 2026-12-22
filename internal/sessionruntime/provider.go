package sessionruntime

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"
)

var (
	// ErrNoActiveTurn means the provider has no turn that can be interrupted.
	ErrNoActiveTurn = errors.New("Session has no active turn")
	// ErrTurnInterrupted means a client stopped the active provider turn.
	ErrTurnInterrupted = errors.New("Session turn was interrupted")
	// ErrInputCancelled means a client cancelled a provider input request.
	ErrInputCancelled = errors.New("Session input request was cancelled")
)

// ProviderConfig contains runtime configuration injected by the Session Pod.
type ProviderConfig struct {
	AgentType         string
	WorkingDir        string
	StateDir          string
	Model             string
	Effort            string
	PluginDir         string
	PromptSuggestions bool
	Environment       []string
	EventSink         EventSink

	previousUsage conversationUsage
}

// Provider owns a conversation whose events can arrive independently of prompts.
type Provider interface {
	// SetEventSink attaches the consumer for submitted and autonomous turns.
	SetEventSink(EventSink)
	// StartTurn submits a prompt. Turn completion is delivered to the event sink.
	StartTurn(ctx context.Context, input TurnInput) error
	Interrupt(ctx context.Context) error
	Done() <-chan struct{}
	Close() error
}

// A steer delivers additional input to the current provider interaction.
// ErrNoActiveTurn means no input was delivered and a new turn can be queued.
type steeringProvider interface {
	steer(context.Context, TurnInput) error
}

type immediateSteeringProvider interface {
	steerNow(context.Context, TurnInput) error
}

// A nil handler tells the server to save the message and interrupt the turn.
func followUpHandler(provider Provider, immediate bool) func(context.Context, TurnInput) error {
	if immediate {
		if p, ok := provider.(immediateSteeringProvider); ok {
			return p.steerNow
		}
	} else if p, ok := provider.(steeringProvider); ok {
		return p.steer
	}
	return nil
}

type conversationDeletionProvider interface {
	deleteConversation(context.Context) error
}

// providerStopError reads terminal diagnostics after the provider's Done closes.
func providerStopError(provider Provider) error {
	if source, ok := provider.(interface{ providerError() error }); ok {
		if err := source.providerError(); err != nil {
			return fmt.Errorf("Session provider stopped: %w", err)
		}
	}
	return errors.New("Session provider stopped")
}

type shellCommandRecord struct {
	command  string
	exitCode int
	duration time.Duration
	output   string
}

type shellCommandContextProvider interface {
	recordShellCommand(context.Context, shellCommandRecord) error
}

var (
	_ shellCommandContextProvider = (*ClaudeProvider)(nil)
	_ shellCommandContextProvider = (*CodexProvider)(nil)
	_ shellCommandContextProvider = (*CopilotProvider)(nil)
	_ shellCommandContextProvider = (*OpenCodeProvider)(nil)
)

func formatShellCommandRecord(record shellCommandRecord) string {
	return fmt.Sprintf(
		"<user_shell_command>\n<command>\n%s\n</command>\n<result>\nExit code: %d\nDuration: %.4f seconds\nOutput:\n%s\n</result>\n</user_shell_command>",
		record.command,
		record.exitCode,
		record.duration.Seconds(),
		record.output,
	)
}

type goalProvider interface {
	StartGoal(context.Context, goalCommand) error
}

type goalControlProvider interface {
	ControlGoal(context.Context, goalCommand, EventSink) error
	ActiveGoal() *Goal
}

type loopProvider interface {
	StartLoop(context.Context, string) error
}

func providerSupportsCommand(provider Provider, command sessionCommandKind) bool {
	if status, ok := provider.(runtimeStatusProvider); ok {
		if commands := status.runtimeStatusSnapshot().Commands; commands != nil {
			return slices.Contains(commands, string(command))
		}
	}
	switch command {
	case sessionCommandGoal:
		_, ok := provider.(goalProvider)
		return ok
	case sessionCommandLoop:
		_, ok := provider.(loopProvider)
		return ok
	default:
		return true
	}
}

// NewProvider creates the configured conversation adapter.
func NewProvider(ctx context.Context, config ProviderConfig) (Provider, error) {
	switch config.AgentType {
	case "claude-code":
		return NewClaudeProvider(ctx, config)
	case "codex":
		return NewCodexProvider(ctx, config)
	case "copilot":
		return NewCopilotProvider(ctx, config)
	case "opencode":
		return NewOpenCodeProvider(ctx, config)
	default:
		return nil, fmt.Errorf("unsupported Session agent type %q", config.AgentType)
	}
}

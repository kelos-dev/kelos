package sessionruntime

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
)

// sessionEvents routes provider activity for the lifetime of the conversation.
// A provider may start another turn without a user submission.
type sessionEvents struct {
	mu               sync.Mutex
	server           *Server
	ctx              context.Context
	turn             *sessionTurn
	deferred         []Event
	suggestionTurnID string
	closed           bool
}

type sessionTurn struct {
	sink                *turnSink
	ctx                 context.Context
	cancel              context.CancelCauseFunc
	done                chan struct{}
	ready               chan struct{}
	kind                sessionCommandKind
	progress            *codexProgress
	startedAt           *time.Time
	completion          *Event
	stopCancellation    func() bool
	suggestionContextID string
}

func (t *sessionTurn) waitReady(ctx context.Context) error {
	select {
	case <-t.ready:
		return nil
	case <-t.done:
		return ErrNoActiveTurn
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *sessionEvents) begin(ctx context.Context, request turnRequest) (*sessionTurn, turnRequest) {
	for {
		s.server.interruptMu.Lock()
		s.mu.Lock()
		if s.closed || ctx.Err() != nil || s.server.providerStopping.Load() {
			s.mu.Unlock()
			s.server.interruptMu.Unlock()
			return nil, request
		}
		var wait <-chan struct{}
		if s.turn != nil {
			wait = s.turn.done
		} else {
			unlock := s.server.lockSubmissions()
			wait = s.server.rootServer().resumeTurns
			if wait == nil {
				turn, request := s.beginSubmittedLocked(ctx, request)
				unlock()
				s.mu.Unlock()
				s.server.interruptMu.Unlock()
				return turn, request
			}
			unlock()
		}
		s.mu.Unlock()
		s.server.interruptMu.Unlock()
		select {
		case <-wait:
		case <-ctx.Done():
			return nil, request
		case <-s.server.providerStop:
			return nil, request
		}
	}
}

func (s *sessionEvents) beginSubmittedLocked(ctx context.Context, request turnRequest) (*sessionTurn, turnRequest) {
	if request.accepted != nil {
		var exists bool
		request, exists = s.server.takePendingTurnLocked(request)
		if !exists {
			return nil, request
		}
	} else if s.server.recoveredGoalTurn != nil {
		s.server.recoveredGoalTurn = nil
		// An ephemeral workspace must finish queued user work locally, but
		// automatic goal recovery must not restart work during an update.
		if s.server.rootServer().updateRequest != nil {
			s.server.outstanding--
			return nil, request
		}
	}
	if request.command.kind == "" {
		request.command = sessionCommand{kind: sessionCommandMessage, text: request.text}
	}
	return s.beginLocked(ctx, request, false), request
}

func (s *sessionEvents) beginLocked(ctx context.Context, request turnRequest, autonomous bool) *sessionTurn {
	ctx, cancel := context.WithCancelCause(ctx)
	turn := &sessionTurn{sink: &turnSink{server: s.server, turnID: request.id}, ctx: ctx, cancel: cancel, done: make(chan struct{}), ready: make(chan struct{}), kind: request.command.kind}
	s.turn = turn
	s.suggestionTurnID = ""
	if turn.kind == sessionCommandShell || (autonomous && s.server.provider != nil) {
		close(turn.ready)
	}
	if autonomous {
		turn.stopCancellation = context.AfterFunc(ctx, func() { s.finish(turn, context.Cause(ctx)) })
	}
	s.server.activeMu.Lock()
	s.server.activeTurn = request.id
	s.server.activeKind = request.command.kind
	s.server.activeTurnCancel = cancel
	s.server.activeTurnDone = turn.done
	s.server.activeMu.Unlock()
	s.server.requestSessionStatusPublish()
	started := Event{Type: EventTurnStarted, Status: "running"}
	if s.server.config.AgentType == "codex" {
		now := time.Now().UTC()
		turn.startedAt = &now
		started.Timestamp = turn.startedAt
		turn.progress = &codexProgress{tracksGoal: autonomous || turn.kind == sessionCommandGoal}
		if turn.kind == sessionCommandMessage {
			turn.progress.task = progressExcerpt(request.text)
		}
		if turn.progress.task != "" {
			started.Progress = &TurnProgress{Task: turn.progress.task}
		}
	}
	turn.sink.Emit(started)
	return turn
}

// The journal can evict the start or last progress update of a long turn.
func (s *sessionEvents) restoreProgress(state *HistoryState) {
	s.mu.Lock()
	defer s.mu.Unlock()
	turn := s.turn
	if turn == nil || turn.progress == nil || turn.sink.turnID != state.ActiveTurnID {
		return
	}
	state.ActiveTurnStarted = turn.startedAt
	if state.Progress == nil {
		progress := turn.progress.snapshot()
		state.Progress = &progress
	}
}

func (s *sessionEvents) Emit(event Event) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.emitLocked(event)
}

func (s *sessionEvents) emitLocked(event Event) {
	if s.closed {
		return
	}
	if event.Type == EventRuntimeStatus && event.Runtime != nil {
		s.server.updateProviderRuntimeStatus(*event.Runtime)
		return
	}
	// Keep provider activity in order while a local command or the current
	// turn's final workspace snapshot still occupies the client's active turn.
	if s.turn != nil && (s.turn.kind == sessionCommandShell || s.turn.completion != nil) {
		s.deferred = append(s.deferred, event)
		return
	}
	if event.Type == EventPromptSuggestion {
		if s.server.suggestionsEnabled() && s.turn == nil && s.suggestionTurnID != "" {
			event.TurnID = s.suggestionTurnID
			_ = s.server.journal.Append(event)
		}
		return
	}
	if event.Type == EventTurnStarted {
		if s.turn == nil {
			unlock := s.server.lockSubmissions()
			defer unlock()
			s.server.outstanding++
			request := turnRequest{id: fmt.Sprintf("turn-%d", s.server.nextTurnID.Add(1)), command: sessionCommand{kind: sessionCommandMessage}}
			if event.Goal != nil {
				request.text = event.Goal.Objective
			}
			s.beginLocked(s.ctx, request, true)
			s.server.interruptActiveForUpdateLocked()
		}
		return
	}
	if event.Type == EventTurnCompleted {
		if s.turn != nil {
			s.turn.suggestionContextID = event.suggestionContextID
			s.finishLocked(s.turn, event.Status, event.Text)
		}
		return
	}
	if s.turn != nil {
		if s.turn.progress != nil {
			s.turn.progress.update(&event)
			if event.Type == EventTurnProgress && event.Progress == nil {
				return
			}
		}
		s.turn.sink.Emit(event)
	} else if event.Type == EventGoalUpdated {
		_ = s.server.journal.Append(event)
	}
}

const promptSuggestionInstruction = "Predict one short follow-up message the user is likely to type next, based on the conversation that just finished. Use the user's language and refer to the specific task. Output only the message on one line. If there is no clear next step, output NONE. Do not use tools or suggest slash or shell commands."

func usablePromptSuggestion(text string) string {
	text = strings.TrimSpace(text)
	if text == "NONE" || strings.ContainsAny(text, "\r\n") || strings.HasPrefix(text, "/") || strings.HasPrefix(text, "!") {
		return ""
	}
	return text
}

type promptSuggestionProvider interface {
	suggestPrompt(contextID string) string
}

func (s *sessionEvents) suggestPrompt(provider promptSuggestionProvider, contextID, turnID string) {
	text := provider.suggestPrompt(contextID)
	if text == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.closed && s.server.suggestionsEnabled() && s.suggestionTurnID == turnID {
		_ = s.server.journal.Append(Event{Type: EventPromptSuggestion, TurnID: turnID, Text: text})
	}
}

func (s *sessionEvents) clearPromptSuggestion() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.suggestionTurnID = ""
	_ = s.server.journal.Append(Event{Type: EventPromptSuggestion})
}

func (s *sessionEvents) finish(turn *sessionTurn, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.turn != turn {
		return
	}
	status, message := "completed", ""
	if errors.Is(err, ErrTurnInterrupted) || errors.Is(context.Cause(turn.ctx), ErrTurnInterrupted) {
		status = "interrupted"
	} else if err != nil {
		status, message = "failed", err.Error()
	}
	s.finishLocked(turn, status, message)
}

func (s *sessionEvents) finishLocked(turn *sessionTurn, status, message string) {
	agent := s.server.config.AgentType
	if turn.completion == nil && turn.ctx.Err() == nil && turn.kind != sessionCommandShell &&
		(agent == "claude-code" || agent == "opencode" || agent == "copilot") {
		turn.completion = &Event{Type: EventTurnCompleted, Status: status, Text: message}
		go func() {
			diff := s.server.readWorkspaceDiff(turn.ctx, s.server.config.WorkingDir)
			s.mu.Lock()
			defer s.mu.Unlock()
			if s.turn != turn {
				return
			}
			if diff != "" && turn.ctx.Err() == nil {
				turn.sink.Emit(Event{Type: EventFileDiff, Diff: diff})
			}
			s.completeLocked(turn, status, message)
		}()
		return
	}
	s.completeLocked(turn, status, message)
}

func (s *sessionEvents) completeLocked(turn *sessionTurn, status, message string) {
	interrupted := errors.Is(context.Cause(turn.ctx), ErrTurnInterrupted)
	if interrupted {
		status, message = "interrupted", ""
	}
	if turn.ctx.Err() == nil || interrupted {
		if message != "" {
			turn.sink.Emit(Event{Type: EventError, Text: message, Status: "failed"})
		}
		turn.sink.Emit(Event{Type: EventTurnCompleted, Status: status})
		if status == "completed" && turn.kind != sessionCommandShell {
			s.suggestionTurnID = turn.sink.turnID
			if turn.suggestionContextID != "" && s.server.suggestionsEnabled() {
				if provider, ok := s.server.provider.(promptSuggestionProvider); ok {
					go s.suggestPrompt(provider, turn.suggestionContextID, turn.sink.turnID)
				}
			}
		}
	}
	turn.sink.stop()
	if turn.stopCancellation != nil {
		turn.stopCancellation()
	}
	turn.cancel(nil)
	s.turn = nil
	s.server.activeMu.Lock()
	s.server.activeTurn = ""
	s.server.activeKind = ""
	s.server.activeTurnCancel = nil
	s.server.activeTurnDone = nil
	s.server.activeMu.Unlock()
	s.server.markTurnCompleted(turn.sink.turnID)
	s.server.requestSessionStatusPublish()
	s.server.requestWorkspaceStatusRefresh(true)
	deferred := s.deferred
	s.deferred = nil
	for _, event := range deferred {
		s.emitLocked(event)
	}
	s.server.finishTurn()
	close(turn.done)
}

func (s *sessionEvents) RequestInput(ctx context.Context, request InputRequest) (map[string][]string, error) {
	var turn *sessionTurn
	for {
		s.mu.Lock()
		turn = s.turn
		waiting := turn != nil && (turn.kind == sessionCommandShell || turn.completion != nil)
		s.mu.Unlock()
		if turn == nil {
			return nil, ErrInputCancelled
		}
		if !waiting {
			break
		}
		select {
		case <-turn.done:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	inputCtx, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(turn.ctx, cancel)
	defer stop()
	defer cancel()
	return turn.sink.RequestInput(inputCtx, request)
}

func (s *sessionEvents) close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for s.turn != nil {
		s.completeLocked(s.turn, "interrupted", "")
	}
	s.closed = true
}

func (s *sessionEvents) fail(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	failedTurn := false
	for s.turn != nil {
		turn := s.turn
		if turn.completion != nil {
			s.completeLocked(turn, turn.completion.Status, turn.completion.Text)
		} else {
			s.completeLocked(turn, "failed", err.Error())
			failedTurn = true
		}
	}
	if !failedTurn {
		_ = s.server.journal.Append(Event{Type: EventError, Text: err.Error(), Status: "failed"})
	}
}

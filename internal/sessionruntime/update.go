package sessionruntime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"maps"
	"reflect"
	"slices"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/fields"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/watch"
	"k8s.io/utils/ptr"

	kelos "github.com/kelos-dev/kelos/api/v1alpha2"
	"github.com/kelos-dev/kelos/internal/sessionupdate"
)

const sessionUpdateRetryInterval = 2 * time.Second

var errReloadClaudeSuggestions = errors.New("reloading Claude Code prompt suggestions")

func (s *Server) suggestionsEnabled() bool {
	if s.subsessions != nil {
		return s.subsessions.root.promptSuggestions.Load()
	}
	return s.promptSuggestions.Load()
}

func (s *Server) initializeSessionUpdate(ctx context.Context) error {
	if s.config.SessionClient != nil {
		session, err := s.config.SessionClient.Get(ctx, s.config.SessionName, metav1.GetOptions{})
		if err != nil {
			return fmt.Errorf("getting Session %q update request: %w", s.config.SessionName, err)
		}
		if err := s.observeSessionUpdate(session); err != nil {
			return err
		}
	}
	// Restoring a child starts its turn worker. Install the update gate first,
	// then include every restored conversation in the initial report.
	if g := s.subsessions; g != nil && g.root == s {
		if err := g.restore(); err != nil {
			return err
		}
	}
	if s.config.SessionClient == nil {
		return nil
	}
	if err := s.reportSessionUpdate(ctx); err != nil {
		return fmt.Errorf("reporting Session %q runtime update state: %w", s.config.SessionName, err)
	}
	return nil
}

func (s *Server) runSessionUpdateWatch(ctx context.Context) {
	for ctx.Err() == nil {
		if err := s.watchSessionUpdates(ctx); err != nil && ctx.Err() == nil {
			log.Printf("Watching Session runtime update request failed error=%v", err)
		}
		if !waitForSessionUpdateRetry(ctx) {
			return
		}
	}
}

func (s *Server) watchSessionUpdates(ctx context.Context) error {
	session, err := s.config.SessionClient.Get(ctx, s.config.SessionName, metav1.GetOptions{})
	if err != nil {
		return fmt.Errorf("getting Session %q: %w", s.config.SessionName, err)
	}
	if err := s.observeSessionUpdate(session); err != nil {
		return err
	}
	watcher, err := s.config.SessionClient.Watch(ctx, metav1.ListOptions{
		FieldSelector:   fields.OneTermEqualSelector("metadata.name", s.config.SessionName).String(),
		ResourceVersion: session.ResourceVersion,
	})
	if err != nil {
		return fmt.Errorf("watching Session %q: %w", s.config.SessionName, err)
	}
	defer watcher.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case event, ok := <-watcher.ResultChan():
			if !ok {
				return nil
			}
			if event.Type == watch.Error {
				return fmt.Errorf("watching Session %q returned an error event", s.config.SessionName)
			}
			updated, ok := event.Object.(*kelos.Session)
			if !ok {
				continue
			}
			if err := s.observeSessionUpdate(updated); err != nil {
				return err
			}
		}
	}
}

func (s *Server) observeSessionUpdate(session *kelos.Session) error {
	request, err := s.requestForPod(session, sessionupdate.RequestAnnotation)
	if err != nil {
		return fmt.Errorf("reading Session %q runtime update request: %w", session.Name, err)
	}
	idleDrain, err := s.requestForPod(session, sessionupdate.IdleDrainRequestAnnotation)
	if err != nil {
		return fmt.Errorf("reading Session %q idle drain request: %w", session.Name, err)
	}

	s.submitMu.Lock()
	enabled := ptr.Deref(session.Spec.PromptSuggestions, false)
	suggestionsChanged := s.promptSuggestions.Swap(enabled) != enabled
	updateChanged := !reflect.DeepEqual(s.updateRequest, request)
	changed := updateChanged || !reflect.DeepEqual(s.idleDrainRequest, idleDrain)
	s.idleDrainRequest = idleDrain
	if updateChanged {
		s.setRuntimeUpdateLocked(request, session.Spec.VolumeClaimTemplate != nil)
	}
	s.submitMu.Unlock()
	if changed {
		s.signalSessionUpdateReport()
	}
	if suggestionsChanged && !enabled {
		s.events.clearPromptSuggestion()
		if g := s.subsessions; g != nil {
			g.mu.Lock()
			children := slices.Collect(maps.Values(g.children))
			g.mu.Unlock()
			for _, child := range children {
				child.events.clearPromptSuggestion()
			}
		}
	}
	if suggestionsChanged && s.config.AgentType == "claude-code" {
		s.reevaluateSessionUpdate()
	}
	return nil
}

func (s *Server) setRuntimeUpdateLocked(request *sessionupdate.Request, persistent bool) {
	s.updateRequest = request
	if request == nil {
		if s.resumeTurns != nil {
			close(s.resumeTurns)
			s.resumeTurns = nil
		}
		return
	}

	// Only a persistent workspace can carry unstarted turns to the next Pod.
	if persistent && s.resumeTurns == nil {
		s.resumeTurns = make(chan struct{})
	}
	s.interruptActiveForUpdateLocked()
	if g := s.subsessions; g != nil {
		g.mu.Lock()
		defer g.mu.Unlock()
		for _, child := range g.children {
			child.interruptActiveForUpdateLocked()
		}
	}
}

// Capture the target before releasing the root's submission lock. Count the
// handoff until the provider call returns even if the turn finishes first.
func (s *Server) interruptActiveForUpdateLocked() {
	root := s.rootServer()
	request := root.updateRequest
	if request == nil {
		return
	}
	s.activeMu.Lock()
	turnID := s.activeTurn
	s.activeMu.Unlock()
	if turnID != "" {
		root.outstanding++
		go func() {
			defer root.finishTurn()
			s.interruptForUpdate(request, turnID)
		}()
	}
}

func (s *Server) interruptForUpdate(request *sessionupdate.Request, turnID string) {
	s.events.mu.Lock()
	target, ctx := s.events.turn, s.events.ctx
	active := target != nil && target.sink.turnID == turnID && target.completion == nil
	s.events.mu.Unlock()
	if !active || target.waitReady(ctx) != nil {
		return
	}

	s.interruptMu.Lock()
	defer s.interruptMu.Unlock()
	root := s.rootServer()
	root.submitMu.Lock()
	current := root.updateRequest == request
	root.submitMu.Unlock()
	if !current || ctx.Err() != nil {
		return
	}
	if err := s.interruptTurnLocked(ctx, "", turnID); err != nil && ctx.Err() == nil {
		log.Printf("Interrupting Session turn for runtime update failed turnID=%s error=%v", turnID, err)
	}
}

// requestForPod decodes the drain request stored in annotation, returning it
// only when it targets this Pod.
func (s *Server) requestForPod(session *kelos.Session, annotation string) (*sessionupdate.Request, error) {
	value := session.Annotations[annotation]
	if value == "" {
		return nil, nil
	}
	parsed, err := sessionupdate.Decode(value)
	if err != nil {
		return nil, err
	}
	if parsed.PodUID != s.config.PodUID {
		return nil, nil
	}
	return &parsed, nil
}

func (s *Server) finishTurn() {
	s.submitMu.Lock()
	if s.outstanding > 0 {
		s.outstanding--
	}
	s.submitMu.Unlock()
	s.reevaluateSessionUpdate()
}

func (s *Server) signalSessionUpdateReport() {
	select {
	case s.updateReport <- struct{}{}:
	default:
	}
}

func (s *Server) runSessionUpdateReporter(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-s.updateReport:
		}
		for {
			if err := s.reportSessionUpdate(ctx); err == nil {
				break
			} else if ctx.Err() == nil {
				log.Printf("Reporting Session runtime update state failed error=%v", err)
			}
			if !waitForSessionUpdateRetry(ctx) {
				return
			}
		}
	}
}

func (s *Server) reportSessionUpdate(ctx context.Context) error {
	updateReport, idleDrainReport := s.sessionDrainReports()
	updateValue, err := encodeDrainReport(updateReport)
	if err != nil {
		return err
	}
	idleDrainValue, err := encodeDrainReport(idleDrainReport)
	if err != nil {
		return err
	}
	patch, err := json.Marshal(map[string]any{
		"metadata": map[string]any{
			"annotations": map[string]any{
				sessionupdate.ReportAnnotation:          updateValue,
				sessionupdate.IdleDrainReportAnnotation: idleDrainValue,
			},
		},
	})
	if err != nil {
		return fmt.Errorf("encoding runtime drain report patch: %w", err)
	}
	_, err = s.config.SessionClient.Patch(ctx, s.config.SessionName, types.MergePatchType, patch, metav1.PatchOptions{})
	return err
}

func encodeDrainReport(report *sessionupdate.Report) (any, error) {
	if report == nil {
		return nil, nil
	}
	encoded, err := sessionupdate.EncodeReport(*report)
	if err != nil {
		return nil, err
	}
	return encoded, nil
}

// sessionDrainReports returns the acknowledgement for each pending drain request
// (runtime update and idle drain), or nil for a request that is not pending.
//
// A runtime update can leave unstarted work in a persistent journal.
//
// An idle-drain report additionally requires reported background tasks to finish
// and every queued activity status update to be durably published, because a
// Drained idle report leads to suspension or deletion.
// Gating idle drain on publication closes the window where a turn accepted just
// before the drain finishes and reports Drained while its Active=True/Active=False
// status updates are still retrying, which would let the controller delete the
// Session against a stale Active=False state instead of resetting its idle period.
func (s *Server) sessionDrainReports() (updateReport, idleDrainReport *sessionupdate.Report) {
	s.submitMu.Lock()
	defer s.submitMu.Unlock()
	updatesDrained := s.updateDrainedLocked()
	if s.subsessions != nil {
		updatesDrained = updatesDrained && s.subsessions.childrenDrained(false)
	}
	return s.drainReportLocked(s.updateRequest, updatesDrained), s.drainReportLocked(s.idleDrainRequest, s.idleDrainedLocked())
}

func (s *Server) updateDrainedLocked() bool {
	remaining := s.outstanding
	if s.rootServer().resumeTurns != nil && s.pendingTurn != nil {
		remaining--
	}
	if s.recoveredGoalTurn != nil {
		remaining--
	}
	return remaining == 0
}

func (s *Server) idleDrainedLocked() bool {
	return s.outstanding == 0 && !s.backgroundActive.Load() && !s.hasPendingStatusPublishes() &&
		(s.subsessions == nil || s.subsessions.childrenDrained(true))
}

func (s *Server) reevaluateSessionUpdate() {
	if root := s.rootServer(); root != s {
		root.reevaluateSessionUpdate()
		return
	}
	s.submitMu.Lock()
	defer s.submitMu.Unlock()
	if s.updateRequest != nil || s.idleDrainRequest != nil {
		s.signalSessionUpdateReport()
	}
	// Claude reads its generation flag on startup. Resume its conversations
	// inside the same Pod once the root and all subsessions are idle.
	if s.config.AgentType == "claude-code" && s.subsessions != nil &&
		s.config.PromptSuggestions != s.promptSuggestions.Load() && s.idleDrainedLocked() {
		s.providerStopping.Store(true)
		s.subsessions.cancel(errReloadClaudeSuggestions)
	}
}

// hasPendingStatusPublishes reports whether any observed activity status update
// is still queued for publication. An unconfigured publisher has no pending updates.
func (s *Server) hasPendingStatusPublishes() bool {
	if s.publishSessionStatus == nil {
		return false
	}
	s.sessionStatusMu.Lock()
	defer s.sessionStatusMu.Unlock()
	return len(s.sessionStatusPublishQueue) > 0
}

func (s *Server) drainReportLocked(request *sessionupdate.Request, drained bool) *sessionupdate.Report {
	if request == nil {
		return nil
	}
	phase := sessionupdate.PhaseDraining
	if drained {
		phase = sessionupdate.PhaseDrained
	}
	return &sessionupdate.Report{RequestID: request.ID, PodUID: s.config.PodUID, Phase: phase}
}

func waitForSessionUpdateRetry(ctx context.Context) bool {
	timer := time.NewTimer(sessionUpdateRetryInterval)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

package sessionruntime

import (
	"context"
	"reflect"
	"testing"
	"testing/synctest"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	kelos "github.com/kelos-dev/kelos/api/v1alpha2"
	"github.com/kelos-dev/kelos/internal/sessionupdate"
)

func runtimeUpdateSession(t *testing.T, persistent bool) *kelos.Session {
	t.Helper()
	encoded, err := sessionupdate.Encode(sessionupdate.NewRequest("pod", "revision"))
	if err != nil {
		t.Fatal(err)
	}
	session := &kelos.Session{ObjectMeta: metav1.ObjectMeta{Annotations: map[string]string{sessionupdate.RequestAnnotation: encoded}}}
	if persistent {
		session.Spec.VolumeClaimTemplate = &corev1.PersistentVolumeClaimSpec{}
	}
	return session
}

func TestRuntimeUpdateHandsOffPendingConversations(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		group := newSubsessionGroup(ctx, nil)
		root := NewServer(Config{PodUID: "pod"}, NewJournal(), &interruptProvider{
			started: make(chan struct{}), interrupted: make(chan struct{}), done: make(chan struct{}),
		})
		child := NewServer(Config{}, NewJournal(), &interruptProvider{
			started: make(chan struct{}), interrupted: make(chan struct{}), done: make(chan struct{}),
		})
		group.root = root
		group.children["child"] = &subsessionRuntime{Server: child}
		for _, server := range []*Server{root, child} {
			server.subsessions = group
			go server.runTurns(ctx)
			if err := server.submitMessage("active", "first"); err != nil {
				t.Fatal(err)
			}
			<-server.provider.(*interruptProvider).started
			for _, text := range []string{"next", "last"} {
				if err := server.submitMessage(text, text); err != nil {
					t.Fatal(err)
				}
			}
		}
		session := runtimeUpdateSession(t, true)
		session.Annotations[sessionupdate.IdleDrainRequestAnnotation] = session.Annotations[sessionupdate.RequestAnnotation]
		if err := root.observeSessionUpdate(session); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		update, idle := root.sessionDrainReports()
		if update.Phase != sessionupdate.PhaseDrained || idle.Phase != sessionupdate.PhaseDraining {
			t.Fatalf("update = %v, idle = %v", update, idle)
		}
		for _, server := range []*Server{root, child} {
			events := server.journal.Snapshot()
			var types []string
			for _, event := range events {
				types = append(types, event.Type)
			}
			if !reflect.DeepEqual(types, []string{EventUserMessage, EventTurnStarted, EventUserMessage, EventUserMessageUpdated, EventTurnInterrupting, EventTurnCompleted}) ||
				events[len(events)-1].Status != "interrupted" {
				t.Fatalf("unexpected handoff events: %#v", events)
			}
			select {
			case <-server.provider.Done():
				t.Fatal("graceful interruption closed the provider")
			default:
			}
			recovery, err := recoverJournal(server.journal, "codex")
			if err != nil {
				t.Fatal(err)
			}
			if pending := recovery.pendingTurn; pending == nil || pending.id != "turn-2" || pending.text != "next\n\nlast" {
				t.Fatalf("recovered pending turn = %#v", pending)
			}
		}
	})
}

func TestRuntimeUpdateWaitsForStartupAndIgnoresCancelledRequest(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		provider := &interruptProvider{interrupted: make(chan struct{}), done: make(chan struct{})}
		server := NewServer(Config{PodUID: "pod"}, NewJournal(), provider)
		if err := server.submitMessage("work", "first"); err != nil {
			t.Fatal(err)
		}
		turn, _ := server.events.begin(t.Context(), <-server.turns)
		session := runtimeUpdateSession(t, true)
		if err := server.observeSessionUpdate(session); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if err := server.observeSessionUpdate(&kelos.Session{}); err != nil {
			t.Fatal(err)
		}
		close(turn.ready)
		synctest.Wait()
		select {
		case <-provider.interrupted:
			t.Fatal("interrupted before startup or after the update was cancelled")
		default:
		}
		if err := server.observeSessionUpdate(session); err != nil {
			t.Fatal(err)
		}
		<-provider.interrupted
		server.events.finish(turn, ErrTurnInterrupted)
		synctest.Wait()
		if report, _ := server.sessionDrainReports(); report.Phase != sessionupdate.PhaseDrained {
			t.Fatalf("runtime update report = %#v", report)
		}
	})
}

func TestRuntimeUpdatePreservesEphemeralQueueAcrossDuplicateSignals(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		provider := &turnCompletionRaceProvider{
			firstStarted: make(chan struct{}), secondStarted: make(chan struct{}), finishFirst: make(chan struct{}),
			interruptCalled: make(chan struct{}), finishInterrupt: make(chan struct{}), done: make(chan struct{}),
		}
		server := NewServer(Config{PodUID: "pod"}, NewJournal(), provider)
		go server.runTurns(ctx)
		if err := server.submitMessage("first", "first"); err != nil {
			t.Fatal(err)
		}
		<-provider.firstStarted
		if err := server.submitMessage("second", "second"); err != nil {
			t.Fatal(err)
		}
		session := runtimeUpdateSession(t, false)
		if err := server.observeSessionUpdate(session); err != nil {
			t.Fatal(err)
		}
		<-provider.interruptCalled
		server.activeMu.Lock()
		firstDone := server.activeTurnDone
		server.activeMu.Unlock()
		close(provider.finishFirst)
		<-firstDone
		select {
		case <-provider.secondStarted:
			t.Fatal("queued turn started before interruption settled")
		default:
		}
		close(provider.finishInterrupt)
		<-provider.secondStarted
		if err := server.observeSessionUpdate(session); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		for _, event := range server.journal.Snapshot() {
			if event.Type == EventTurnInterrupting && event.TurnID != "turn-1" {
				t.Fatalf("interrupted the queued turn: %#v", event)
			}
		}
		if report, _ := server.sessionDrainReports(); report.Phase != sessionupdate.PhaseDraining {
			t.Fatalf("runtime update report = %#v", report)
		}
	})
}

func TestRuntimeUpdateInterruptsRestoredChildAfterProviderStartup(t *testing.T) {
	dir := subsessionStateDir(t)
	group := testSubsessionGroup(t, dir)
	if _, err := group.create("Review", ""); err != nil {
		t.Fatal(err)
	}
	group.close()
	group.root.journal.Close()

	restarted := testSubsessionGroup(t, dir)
	restarted.root.config.PodUID = "pod"
	if err := restarted.root.observeSessionUpdate(runtimeUpdateSession(t, true)); err != nil {
		t.Fatal(err)
	}
	provider := &interruptProvider{interrupted: make(chan struct{}), done: make(chan struct{})}
	restarted.newProvider = func(_ context.Context, config ProviderConfig) (Provider, error) {
		provider.SetEventSink(config.EventSink)
		config.EventSink.Emit(Event{Type: EventTurnStarted})
		select {
		case <-config.EventSink.(*sessionEvents).turn.ready:
			t.Fatal("autonomous turn ready before provider construction finished")
		default:
		}
		return provider, nil
	}
	if err := restarted.restore(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-provider.interrupted:
	case <-time.After(5 * time.Second):
		t.Fatal("restored child was not interrupted")
	}
	provider.sink.Emit(Event{Type: EventTurnCompleted, Status: "interrupted"})
	deadline := time.After(5 * time.Second)
	for {
		select {
		case <-restarted.root.updateReport:
			if report, _ := restarted.root.sessionDrainReports(); report.Phase == sessionupdate.PhaseDrained {
				return
			}
		case <-deadline:
			t.Fatal("child interruption did not release the update")
		}
	}
}

func TestRuntimeUpdateDefersGoalRecoveryWithoutLosingPendingWork(t *testing.T) {
	for _, tc := range []struct {
		name       string
		persistent bool
	}{{"persistent", true}, {"ephemeral", false}} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				provider := &fakeGoalProvider{goalCommands: make(chan goalCommand, 1)}
				server := NewServer(Config{PodUID: "pod"}, NewJournal(), provider)
				if err := server.submitMessage("pending work", "queued"); err != nil {
					t.Fatal(err)
				}
				server.recoveredGoalTurn = &turnRequest{id: "turn-2", command: sessionCommand{kind: sessionCommandGoal, goal: goalCommand{action: goalCommandResume}}}
				server.outstanding++
				if err := server.observeSessionUpdate(runtimeUpdateSession(t, tc.persistent)); err != nil {
					t.Fatal(err)
				}
				go server.runTurns(ctx)
				synctest.Wait()
				if report, _ := server.sessionDrainReports(); report.Phase != sessionupdate.PhaseDrained || len(provider.goalCommands) != 0 {
					t.Fatalf("report = %#v, goal commands = %d", report, len(provider.goalCommands))
				}
				if tc.persistent {
					if len(provider.prompts) != 0 {
						t.Fatal("ran queued work before the update was cancelled")
					}
					if err := server.observeSessionUpdate(&kelos.Session{}); err != nil {
						t.Fatal(err)
					}
					synctest.Wait()
					if len(provider.goalCommands) != 1 || (<-provider.goalCommands).action != goalCommandResume {
						t.Fatal("did not resume the goal after cancellation")
					}
				}
				if !reflect.DeepEqual(provider.prompts, []string{"pending work"}) {
					t.Fatalf("provider prompts = %v", provider.prompts)
				}
			})
		})
	}
}

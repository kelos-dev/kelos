package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/kelos-dev/agora"
	kelos "github.com/kelos-dev/kelos/api/v1alpha2"
	"github.com/kelos-dev/kelos/internal/source"
)

func agoraSpawner() *kelos.TaskSpawner {
	ts := newTaskSpawner("reviewer", "default", int32Ptr(1))
	ts.Spec.When = kelos.When{Agora: &kelos.Agora{
		SecretRef: kelos.SecretReference{Name: "mailbox"}, AllowedSenders: []string{"aloop"}, PollInterval: "10s",
	}}
	ts.Spec.TaskTemplate.PromptTemplate = "{{.ID}} {{.MessageID}} {{.ConversationID}} {{.Sender}} {{.Participants}} {{.Body}}"
	return ts
}

func agoraConfig(t *testing.T, handler http.Handler) spawnerRuntimeConfig {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer mailbox-token" {
			t.Error("missing mailbox authorization")
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		handler.ServeHTTP(w, r)
	}))
	t.Cleanup(server.Close)
	c, err := agora.NewClient(server.URL, "mailbox-token", server.Client())
	if err != nil {
		t.Fatal(err)
	}
	return spawnerRuntimeConfig{Agora: c, AgoraSecretName: "mailbox"}
}

func TestAgoraDeliveryAcrossAckRetry(t *testing.T) {
	ts := agoraSpawner()
	cl, key := setupTest(t, ts)
	delivery := agora.Delivery{ID: "d_123", Message: agora.Message{
		ID: "msg_1", ConversationID: "c_1", Sender: "aloop", Participants: []string{"aloop", "reviewer"}, Body: "check {{.ID}}",
	}}
	var claims, acks atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/inbox", func(w http.ResponseWriter, r *http.Request) {
		later := delivery
		later.ID = "d_456"
		later.Message.ID = "msg_2"
		json.NewEncoder(w).Encode([]agora.Delivery{delivery, later})
	})
	mux.HandleFunc("POST /v1/deliveries/receive", func(w http.ResponseWriter, r *http.Request) {
		var req agora.ReceiveRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.DeliveryID != delivery.ID {
			t.Errorf("unexpected claim, including work over the concurrency limit: %+v", req)
		}
		token := "private-lease"
		if claims.Add(1) > 1 {
			token = "fresh-lease"
		}
		json.NewEncoder(w).Encode(agora.Lease{Delivery: delivery, Token: token})
	})
	mux.HandleFunc("POST /v1/deliveries/d_123/ack", func(w http.ResponseWriter, r *http.Request) {
		var task kelos.Task
		if err := cl.Get(r.Context(), client.ObjectKey{Namespace: key.Namespace, Name: "reviewer-d-123"}, &task); err != nil ||
			task.Annotations[agoraDeliveryAnnotation] != delivery.ID {
			t.Errorf("acknowledgement before Task persistence: %v", err)
		}
		var ack agora.Acknowledgement
		if err := json.NewDecoder(r.Body).Decode(&ack); err != nil {
			t.Error(err)
		}
		if acks.Add(1) == 1 {
			if ack.Token != "private-lease" {
				t.Error("wrong initial lease")
			}
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		if ack.Token != "fresh-lease" {
			t.Error("wrong retry lease")
		}
		w.WriteHeader(http.StatusNoContent)
	})
	cfg := agoraConfig(t, mux)
	if _, err := runOnce(t.Context(), cl, key, cfg); err == nil || !strings.Contains(err.Error(), "503") {
		t.Fatalf("expected acknowledgement failure, got %v", err)
	}
	interval, err := runOnce(t.Context(), cl, key, cfg)
	if err != nil || interval != 10*time.Second || claims.Load() != 2 || acks.Load() != 2 {
		t.Fatalf("retry: interval=%v claims=%d acks=%d err=%v", interval, claims.Load(), acks.Load(), err)
	}
	var tasks kelos.TaskList
	if err := cl.List(t.Context(), &tasks); err != nil || len(tasks.Items) != 1 {
		t.Fatalf("expected one task, got %d: %v", len(tasks.Items), err)
	}
	task := tasks.Items[0]
	if task.Spec.Prompt != "d_123 msg_1 c_1 aloop aloop, reviewer check {{.ID}}" {
		t.Fatalf("unexpected prompt: %q", task.Spec.Prompt)
	}
	data, err := json.Marshal(task)
	if err != nil || strings.Contains(string(data), "lease") || strings.Contains(string(data), "mailbox") {
		t.Fatalf("unexpected mailbox or lease data in Task: %v", err)
	}
}

func TestAgoraRequiresDurableAcceptance(t *testing.T) {
	for _, scenario := range []string{"denied sender", "busy lease", "lost claim", "create failed", "name collision", "secret changed"} {
		t.Run(scenario, func(t *testing.T) {
			ts := agoraSpawner()
			msg := agora.Delivery{ID: "d_abc", Message: agora.Message{ID: "msg_abc", Sender: "aloop", Body: "hello"}}
			var existing []kelos.Task
			switch scenario {
			case "denied sender":
				msg.Message.Sender = "other"
			case "busy lease":
				until := time.Now().Add(time.Minute)
				msg.LeaseExpiresAt = &until
			case "name collision":
				ts.Spec.TaskTemplate.NameTemplate = "fixed"
				existing = append(existing, newTask("fixed", ts.Namespace, ts.Name, kelos.TaskPhaseSucceeded))
			case "secret changed":
				ts.Spec.When.Agora.SecretRef.Name = "another-mailbox"
			}
			cl, key := setupTest(t, ts, existing...)
			var claimed atomic.Bool
			mux := http.NewServeMux()
			mux.HandleFunc("GET /v1/inbox", func(w http.ResponseWriter, r *http.Request) {
				if scenario == "secret changed" {
					t.Error("read the wrong mailbox")
				}
				json.NewEncoder(w).Encode([]agora.Delivery{msg})
			})
			mux.HandleFunc("POST /v1/deliveries/receive", func(w http.ResponseWriter, r *http.Request) {
				claimed.Store(true)
				if scenario == "lost claim" {
					w.WriteHeader(http.StatusNoContent)
					return
				}
				json.NewEncoder(w).Encode(agora.Lease{Delivery: msg, Token: "lease"})
			})
			mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) { t.Errorf("unexpected request: %s", r.URL.Path) })
			var created bool
			blocked := interceptor.NewClient(cl.(client.WithWatch), interceptor.Funcs{
				Create: func(context.Context, client.WithWatch, client.Object, ...client.CreateOption) error {
					created = true
					return errors.New("cannot store task")
				},
			})
			_, err := runOnce(t.Context(), blocked, key, agoraConfig(t, mux))
			wantErr := scenario == "create failed" || scenario == "name collision" || scenario == "secret changed"
			if (err != nil) != wantErr || created != (scenario == "create failed") || claimed.Load() != (scenario == "lost claim" || scenario == "create failed") {
				t.Fatalf("created=%t claimed=%t err=%v", created, claimed.Load(), err)
			}
		})
	}
}

func TestAgoraTaskNamePreservesDeliveryID(t *testing.T) {
	id := "d_" + strings.Repeat("a", 32)
	spawner := strings.Repeat("x", 27) + "-long-reviewer"
	got := taskNameForWorkItem(spawner, source.WorkItem{ID: id, Agora: &source.AgoraDelivery{}})
	if want := strings.Repeat("x", 27) + "-d-" + strings.Repeat("a", 32); got != want {
		t.Fatalf("Task name %q, want %q", got, want)
	}
}

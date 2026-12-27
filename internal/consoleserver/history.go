package consoleserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	corev1 "k8s.io/api/core/v1"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/tools/remotecommand"

	kelos "github.com/kelos-dev/kelos/api/v1alpha2"
	"github.com/kelos-dev/kelos/internal/sessionruntime"
)

// A display item can contain two events. Pending inputs and state are
// additional to the runtime's page budget.
const (
	maxHistoryEvents = 64
	maxHistoryBytes  = 1024 * 1024
)

type sessionHistory struct {
	Events       []sessionruntime.Event       `json:"events"`
	Limited      bool                         `json:"limited"`
	HistoryState *sessionruntime.HistoryState `json:"historyState"`
}

func (s *Server) getSessionHistory(w http.ResponseWriter, r *http.Request, namespace, name string) {
	if !s.requireAccess(w, r, access("get", "sessions", namespace, name), access("create", "sessions/connect", namespace, name)) {
		return
	}
	if r.URL.RawQuery != "" || r.ContentLength != 0 || r.Header.Get("Upgrade") != "" {
		writeError(w, http.StatusBadRequest, "Session history does not accept parameters, a body or an upgrade")
		return
	}
	session, ok := s.runningSession(w, r, namespace, name)
	if !ok {
		return
	}
	history, err := s.fetchSessionHistory(r.Context(), namespace, session.Status.PodName)
	if err != nil {
		writeError(w, http.StatusBadGateway, fmt.Sprintf("History for Session %q is unavailable", name))
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	writeJSON(w, http.StatusOK, history)
}

func (s *Server) fetchSessionHistory(ctx context.Context, namespace, pod string) (*sessionHistory, error) {
	exec := s.clientset.CoreV1().RESTClient().Post().Resource("pods").Namespace(namespace).Name(pod).SubResource("exec")
	exec.VersionedParams(&corev1.PodExecOptions{
		Container: kelos.AgentContainerName,
		Command:   []string{sessionRuntimeClient, "client"},
		Stdin:     true,
		Stdout:    true,
		Stderr:    true,
	}, clientgoscheme.ParameterCodec)
	executor, err := s.podExecutor(s.restConfig, http.MethodPost, exec.URL())
	if err != nil {
		return nil, err
	}

	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	// The runtime client exits on stdin EOF. Keep it open until history.end
	// without ever connecting the HTTP request body to the runtime.
	stdin, input := io.Pipe()
	defer input.Close()
	output, stdout := io.Pipe()
	defer output.Close()
	// The SPDY upgrade can stall before the executor starts reading stdin
	// or observing cancellation. Unblock both sides of the exchange directly.
	stop := context.AfterFunc(ctx, func() {
		_ = stdin.CloseWithError(ctx.Err())
		_ = stdout.CloseWithError(ctx.Err())
	})
	defer stop()
	go func() {
		defer stdin.Close()
		err := executor.StreamWithContext(ctx, remotecommand.StreamOptions{
			Stdin: stdin, Stdout: stdout, Stderr: io.Discard,
		})
		_ = stdout.CloseWithError(err)
	}()
	if err := json.NewEncoder(input).Encode(sessionruntime.ClientRequest{
		Type:          "subscribe",
		HistoryBounds: true,
		HistoryItems:  sessionruntime.DefaultHistoryItemLimit,
		HistoryBytes:  sessionruntime.DefaultHistoryByteLimit,
	}); err != nil {
		return nil, err
	}
	return decodeSessionHistory(output)
}

func decodeSessionHistory(output io.Reader) (*sessionHistory, error) {
	decoder := json.NewDecoder(io.LimitReader(output, maxHistoryBytes))
	var start sessionruntime.Event
	if err := decoder.Decode(&start); err != nil {
		return nil, err
	}
	if start.Type != sessionruntime.EventHistoryStart || start.HistoryPage {
		return nil, errors.New("expected initial Session history")
	}
	history := &sessionHistory{Events: []sessionruntime.Event{}, Limited: start.HistoryLimited}
	for {
		var event sessionruntime.Event
		if err := decoder.Decode(&event); err != nil {
			return nil, err
		}
		switch event.Type {
		case "", sessionruntime.EventHistoryStart:
			return nil, errors.New("invalid Session history event")
		case sessionruntime.EventRuntimeStatus:
			continue
		case sessionruntime.EventHistoryEnd:
			if event.HistoryState == nil || event.HistoryPage {
				return nil, errors.New("missing projected Session history state")
			}
			history.HistoryState = event.HistoryState
			return history, nil
		default:
			if len(history.Events) >= maxHistoryEvents {
				return nil, errors.New("too many Session history events")
			}
			history.Events = append(history.Events, event)
		}
	}
}

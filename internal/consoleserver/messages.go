package consoleserver

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/util/uuid"
	"k8s.io/apimachinery/pkg/util/validation"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/tools/remotecommand"

	kelos "github.com/kelos-dev/kelos/api/v1alpha2"
	"github.com/kelos-dev/kelos/internal/sessionruntime"
)

// MessageSender grants one bearer token permission to send to a single Session.
type MessageSender struct {
	Name      string `json:"name"`
	Token     string `json:"token"`
	Namespace string `json:"namespace"`
	Session   string `json:"session"`
}

// ParseMessageSenders decodes the Console's send-only credentials.
func ParseMessageSenders(data []byte) ([]MessageSender, error) {
	var senders []MessageSender
	if err := decodeJSON(bytes.NewReader(data), &senders); err != nil || len(senders) == 0 {
		return nil, errors.New("expected a nonempty JSON array of message senders")
	}
	return senders, nil
}

func validateMessageSenders(config Config) error {
	if config.MessageSenders == nil {
		return nil
	}
	if len(config.MessageSenders) == 0 || config.ProxyAuth != nil {
		return errors.New("message senders require a nonempty list and static token authentication")
	}
	seen := map[string]bool{config.Token: true}
	if config.MessageCounts != nil {
		seen[config.MessageCounts.Token] = true
	}
	for i, sender := range config.MessageSenders {
		if len(validation.IsDNS1123Subdomain(sender.Name)) != 0 || len(validation.IsDNS1123Label(sender.Namespace)) != 0 ||
			len(validation.IsDNS1123Subdomain(sender.Session)) != 0 || !config.WatchNamespaces.Allows(sender.Namespace) {
			return fmt.Errorf("message sender %d has an invalid name or target", i)
		}
		if sender.Token == "" || strings.IndexFunc(sender.Token, func(r rune) bool { return r < 33 || r > 126 }) >= 0 || seen[sender.Token] {
			return fmt.Errorf("message sender %d requires a unique token of printable ASCII characters without spaces", i)
		}
		seen[sender.Token] = true
	}
	return nil
}

func (s *Server) messageHandler() http.Handler {
	regular := s.requireAuth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sender := "console"
		if identity, ok := r.Context().Value(principalKey{}).(principal); ok {
			sender = identity.username
		}
		s.sendSessionMessage(w, r, sender)
	}))
	// Restrict sender credentials to this route. They must never grant console access.
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer "); ok {
			for _, sender := range s.messageSenders {
				if subtle.ConstantTimeCompare([]byte(token), []byte(sender.Token)) != 1 {
					continue
				}
				if sender.Namespace != r.PathValue("namespace") || sender.Session != r.PathValue("name") {
					writeError(w, http.StatusForbidden, "access denied")
					return
				}
				s.sendSessionMessage(w, r, "agent:"+sender.Name)
				return
			}
		}
		regular.ServeHTTP(w, r)
	})
}

func (s *Server) sendSessionMessage(w http.ResponseWriter, r *http.Request, sender string) {
	namespace, name := r.PathValue("namespace"), r.PathValue("name")
	if len(validation.IsDNS1123Label(namespace)) != 0 || len(validation.IsDNS1123Subdomain(name)) != 0 {
		writeError(w, http.StatusBadRequest, "invalid Session target")
		return
	}
	if !s.requireAccess(w, r, access("create", "sessions/messages", namespace, name)) {
		return
	}
	var body struct {
		Text      string `json:"text"`
		Immediate bool   `json:"immediate"`
	}
	if err := decodeJSON(r.Body, &body); err != nil || strings.TrimSpace(body.Text) == "" {
		writeError(w, http.StatusBadRequest, "expected a message with nonempty text and optional immediate flag")
		return
	}
	session, ok := s.runningSession(w, r, namespace, name)
	if !ok {
		return
	}
	request := sessionruntime.ClientRequest{
		RequestID: string(uuid.NewUUID()),
		Text:      fmt.Sprintf("[Message from %s]\n%s", sender, body.Text),
		Immediate: body.Immediate,
	}
	ctx, cancel := context.WithTimeout(r.Context(), 35*time.Second)
	defer cancel()
	if err := s.deliverMessage(ctx, namespace, session.Status.PodName, request); err != nil {
		writeError(w, http.StatusBadGateway, fmt.Sprintf("Session %q did not acknowledge the message", name))
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"requestId": request.RequestID, "status": "accepted"})
}

func (s *Server) deliverMessage(ctx context.Context, namespace, pod string, request sessionruntime.ClientRequest) error {
	var input bytes.Buffer
	if err := json.NewEncoder(&input).Encode(request); err != nil {
		return err
	}
	exec := s.clientset.CoreV1().RESTClient().Post().Resource("pods").Namespace(namespace).Name(pod).SubResource("exec")
	exec.VersionedParams(&corev1.PodExecOptions{
		Container: kelos.AgentContainerName,
		Command:   []string{sessionRuntimeClient, "send"},
		Stdin:     true,
		Stdout:    true,
		Stderr:    true,
	}, clientgoscheme.ParameterCodec)
	executor, err := s.podExecutor(s.restConfig, http.MethodPost, exec.URL())
	if err != nil {
		return err
	}
	var receipt bytes.Buffer
	if err := executor.StreamWithContext(ctx, remotecommand.StreamOptions{Stdin: &input, Stdout: &receipt, Stderr: io.Discard}); err != nil {
		return err
	}
	// A closed exec stream alone cannot confirm that the runtime accepted this request.
	if receipt.String() != request.RequestID+"\n" {
		return errors.New("missing or mismatched Session message receipt")
	}
	return nil
}

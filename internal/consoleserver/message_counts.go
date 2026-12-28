package consoleserver

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/validation"
	"sigs.k8s.io/controller-runtime/pkg/client"
	kjson "sigs.k8s.io/json"

	kelos "github.com/kelos-dev/kelos/api/v1alpha2"
)

const (
	maxCountSessions = 200
	// Agora can return one pair per direction for every two 128-byte UIDs.
	maxCountsBytes = 13 << 20
)

var countSessionUID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{0,127}$`)

// MessageCountsConfig enables private delivery counts for one namespace.
type MessageCountsConfig struct {
	URL       string
	Namespace string
	Token     string
	CA        []byte
	Logger    *slog.Logger
}

type messageCountsClient struct {
	endpoint  string
	namespace string
	token     string
	logger    *slog.Logger
	client    http.Client
	mu        sync.Mutex
	next      time.Time
}

type messageCounts struct {
	UIDs  []string       `json:"uids"`
	Pairs []messageCount `json:"pairs"`
}

type messageCount struct {
	Sender    string `json:"sender"`
	Recipient string `json:"recipient"`
	Count     int64  `json:"count"`
}

type countsHTTPError int

func (status countsHTTPError) Error() string {
	return http.StatusText(int(status))
}

func newMessageCountsClient(config MessageCountsConfig) (*messageCountsClient, error) {
	if config.Logger == nil {
		return nil, errors.New("Agora message counts require a logger")
	}
	if len(validation.IsDNS1123Label(config.Namespace)) != 0 {
		return nil, errors.New("a valid Agora message counts namespace is required")
	}
	if config.Token == "" || strings.IndexFunc(config.Token, func(r rune) bool { return r < '!' || r > '~' }) >= 0 {
		return nil, errors.New("a dedicated Agora message counts token without whitespace is required")
	}
	u, err := url.Parse(config.URL)
	if err != nil || u.Hostname() == "" || u.User != nil || strings.ContainsAny(config.URL, "?#$ ") || strings.HasSuffix(u.Host, ":") ||
		(u.Scheme != "https" && !(u.Scheme == "http" && net.ParseIP(u.Hostname()).IsLoopback())) {
		return nil, errors.New("Agora message counts require an HTTPS or loopback HTTP base URL without credentials, query or fragment")
	}
	if u.Port() != "" {
		if port, err := strconv.ParseUint(u.Port(), 10, 16); err != nil || port == 0 {
			return nil, errors.New("invalid Agora message counts port")
		}
	}
	transport := &http.Transport{DisableCompression: true, DisableKeepAlives: true, MaxResponseHeaderBytes: 16 << 10}
	if config.CA != nil {
		pool := x509.NewCertPool()
		if u.Scheme != "https" || !pool.AppendCertsFromPEM(config.CA) {
			return nil, errors.New("Agora message counts CA requires HTTPS and a valid PEM certificate bundle")
		}
		transport.TLSClientConfig = &tls.Config{RootCAs: pool}
	}
	return &messageCountsClient{
		endpoint:  strings.TrimRight(config.URL, "/") + "/v1/kelos/message-counts",
		namespace: config.Namespace,
		token:     config.Token,
		logger:    config.Logger,
		client: http.Client{
			Transport:     transport,
			Timeout:       7 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}, nil
}

func (s *Server) sessionMessageCounts(w http.ResponseWriter, r *http.Request, namespace string) {
	w.Header().Set("Cache-Control", "private, no-store")
	counts := s.messageCounts
	if counts == nil || counts.namespace != namespace {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	if r.URL.RawQuery != "" || r.ContentLength != 0 {
		writeError(w, http.StatusBadRequest, "message counts accept no parameters or body")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	r = r.WithContext(ctx)
	if !s.requireAccess(w, r, access("list", "sessions", namespace, "")) {
		return
	}

	result, status := s.messageCountsSnapshot(r)
	if status != http.StatusOK {
		writeError(w, status, "Agora message counts unavailable")
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) messageCountsSnapshot(r *http.Request) (*messageCounts, int) {
	// Limit named reviews and database reads without waiting for slow browsers.
	counts := s.messageCounts
	if !counts.mu.TryLock() {
		return nil, http.StatusTooManyRequests
	}
	defer counts.mu.Unlock()
	if time.Now().Before(counts.next) {
		return nil, http.StatusTooManyRequests
	}
	counts.next = time.Now().Add(10 * time.Second)

	uids, err := s.authorizedCountUIDs(r, counts.namespace)
	if err != nil {
		if r.Context().Err() != nil {
			err = r.Context().Err()
		}
		counts.logger.ErrorContext(r.Context(), "Session selection for Agora message counts failed", "namespace", counts.namespace, "error", err)
		return nil, http.StatusServiceUnavailable
	}
	if len(uids) == 0 {
		return &messageCounts{UIDs: []string{}, Pairs: []messageCount{}}, http.StatusOK
	}
	result, err := counts.read(r.Context(), uids)
	if err != nil {
		if status, ok := err.(countsHTTPError); ok {
			counts.logger.ErrorContext(r.Context(), "Agora message counts request rejected", "namespace", counts.namespace, "statusCode", int(status))
		} else {
			counts.logger.ErrorContext(r.Context(), "Agora message counts request failed", "namespace", counts.namespace, "error", err)
		}
		return nil, http.StatusBadGateway
	}
	return result, http.StatusOK
}

func (s *Server) authorizedCountUIDs(r *http.Request, namespace string) ([]string, error) {
	var sessions metav1.PartialObjectMetadataList
	sessions.SetGroupVersionKind(kelos.GroupVersion.WithKind("SessionList"))
	if err := s.client.List(r.Context(), &sessions, client.InNamespace(namespace), client.Limit(maxCountSessions+1)); err != nil {
		return nil, errors.New("Session metadata list failed")
	}
	if sessions.Continue != "" || len(sessions.Items) > maxCountSessions {
		return nil, errors.New("too many Sessions for Agora message counts")
	}
	var uids []string
	for i := range sessions.Items {
		session := &sessions.Items[i]
		if session.DeletionTimestamp != nil {
			continue
		}
		uid := string(session.UID)
		if session.Namespace != namespace || session.Name == "" || !countSessionUID.MatchString(uid) {
			return nil, errors.New("invalid Session metadata")
		}
		get, err := s.allowed(r, access("get", "sessions", namespace, session.Name))
		if err != nil {
			return nil, errors.New("Session get authorization failed")
		}
		if !get {
			continue
		}
		connect, err := s.allowed(r, access("create", "sessions/connect", namespace, session.Name))
		if err != nil {
			return nil, errors.New("Session chat authorization failed")
		}
		if connect {
			uids = append(uids, uid)
		}
	}
	return uids, nil
}

func (c *messageCountsClient) read(ctx context.Context, uids []string) (*messageCounts, error) {
	body, err := json.Marshal(struct {
		Namespace string   `json:"namespace"`
		UIDs      []string `json:"uids"`
	}{c.namespace, uids})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.client.Do(req)
	if err != nil {
		// Transport errors can contain arbitrary text from the remote server.
		var certError *tls.CertificateVerificationError
		switch {
		case errors.As(err, &certError):
			return nil, errors.New("Agora TLS certificate verification failed")
		case errors.Is(err, context.DeadlineExceeded):
			return nil, context.DeadlineExceeded
		default:
			return nil, errors.New("Agora connection failed")
		}
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, countsHTTPError(resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxCountsBytes+1))
	if err != nil || len(data) > maxCountsBytes {
		return nil, errors.New("could not read Agora message counts")
	}
	var result messageCounts
	if strict, err := kjson.UnmarshalStrict(data, &result); err != nil || len(strict) != 0 || !result.valid(uids) {
		return nil, errors.New("invalid Agora message counts")
	}
	return &result, nil
}

func (m *messageCounts) valid(requested []string) bool {
	n := len(m.UIDs)
	if m.UIDs == nil || m.Pairs == nil || n > len(requested) || len(m.Pairs) > n*(n-1) {
		return false
	}
	allowed := make(map[string]bool, len(requested))
	for _, uid := range requested {
		allowed[uid] = true
	}
	covered := make(map[string]bool, len(m.UIDs))
	for _, uid := range m.UIDs {
		if !allowed[uid] || covered[uid] {
			return false
		}
		covered[uid] = true
	}
	seen := make(map[[2]string]bool, len(m.Pairs))
	for _, p := range m.Pairs {
		key := [2]string{p.Sender, p.Recipient}
		if !covered[p.Sender] || !covered[p.Recipient] || p.Sender == p.Recipient || p.Count <= 0 || seen[key] {
			return false
		}
		seen[key] = true
	}
	return true
}

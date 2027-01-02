package results

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

const (
	KeyName              = "results-key"
	WorkerSecretPrefix   = "kelos-worker-results-"
	WorkerEnv            = "KELOS_RESULTS_WORKER"
	SecretVolume         = "kelos-results-credentials"
	WorkerLabel          = "kelos.dev/results-worker"
	MountPath            = "/var/run/kelos-results"
	CredentialsFile      = "credentials.json"
	DirectoryEnv         = "KELOS_RESULTS_DIR"
	ReceiptEnv           = "KELOS_RESULTS_RECEIPT"
	TaskUIDEnv           = "KELOS_RESULTS_TASK_UID"
	ReceiptAnnotation    = "kelos.dev/results-receipt"
	AssignmentAnnotation = "kelos.dev/results-task-uid"
	Instructions         = "\n\nSave output files to $KELOS_RESULTS_DIR. Files written there are automatically persisted.\n\nA results key identifies a collection of files produced by another agent. When given a results key, use kelos-results list <key> to list its files and kelos-results read <key> <filename> to read them."
)

// Credentials is projected atomically by Kubernetes and reread for each request.
type Credentials struct {
	Bucket string
	Key    string
	Tokens []Token
}

type Token struct {
	Prefixes    []string
	AccessToken string
	Expiry      time.Time
}

// MatchesTask accepts either a standalone key or a pipeline child key.
func (c Credentials) MatchesTask(uid string) bool {
	return uid != "" && (c.Key == uid || strings.HasSuffix(c.Key, "/"+uid))
}

// HasTaskToken checks for a live token covering the Task's own manifest.
func (c Credentials) HasTaskToken() bool {
	return c.accessToken(c.Key+"/manifest.json") != ""
}

func ReadCredentials() (Credentials, error) {
	data, err := os.ReadFile(MountPath + "/" + CredentialsFile)
	if err != nil {
		return Credentials{}, err
	}
	var c Credentials
	if err = json.Unmarshal(data, &c); err != nil || !ValidKey(c.Key) || c.Bucket == "" || len(c.Tokens) == 0 {
		return Credentials{}, errors.New("invalid results credentials")
	}
	return c, nil
}

// GCS uses the JSON API's media upload/download methods. No bucket listing,
// application default credentials or provider CLI is required in agent images.
type GCS struct {
	client      *http.Client
	credentials func() (Credentials, error)
	key         string
}

func NewGCS() (*GCS, string, error) {
	c, err := ReadCredentials()
	if err != nil {
		return nil, "", err
	}
	if !c.MatchesTask(os.Getenv(TaskUIDEnv)) {
		return nil, "", errors.New("results credentials do not match this Task")
	}
	return &GCS{client: &http.Client{Timeout: 30 * time.Minute}, credentials: ReadCredentials, key: c.Key}, c.Key, nil
}

func (c Credentials) accessToken(name string) string {
	for _, token := range c.Tokens {
		if token.AccessToken == "" || !time.Now().Before(token.Expiry) {
			continue
		}

		for _, prefix := range token.Prefixes {
			if strings.HasPrefix(name, prefix+"/") {
				return token.AccessToken
			}
		}
	}

	return ""
}

func (g *GCS) request(ctx context.Context, name, generation string, body io.ReadSeeker) (io.ReadCloser, error) {
	c, err := g.credentials()
	if err != nil {
		return nil, err
	}
	if c.Key != g.key {
		return nil, errors.New("results assignment changed")
	}

	token := c.accessToken(name)
	if token == "" {
		return nil, errors.New("no valid credentials for requested results")
	}

	base := "/storage/v1/b/" + url.PathEscape(c.Bucket) + "/o"
	method, endpoint := http.MethodGet, base+"/"+url.PathEscape(name)+"?alt=media"
	if generation != "" {
		endpoint += "&generation=" + url.QueryEscape(generation)
	}
	if body != nil {
		method = http.MethodPost
		endpoint = "/upload" + base + "?uploadType=media&ifGenerationMatch=0&name=" + url.QueryEscape(name)
	}

	req, err := http.NewRequestWithContext(ctx, method, "https://storage.googleapis.com"+endpoint, nil)
	if err != nil {
		return nil, err
	}
	if body != nil {
		size, err := body.Seek(0, io.SeekEnd)
		if err != nil {
			return nil, err
		}
		if _, err = body.Seek(0, io.SeekStart); err != nil {
			return nil, err
		}
		if size > 0 {
			req.Body = io.NopCloser(body)
			req.ContentLength = size
		}
		req.Header.Set("Content-Type", "application/octet-stream")
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept-Encoding", "identity")

	resp, err := g.client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == http.StatusOK {
		return resp.Body, nil
	}
	resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound && body == nil {
		return nil, fs.ErrNotExist
	}
	return nil, fmt.Errorf("GCS %s %q: %s", method, name, resp.Status)
}

func (g *GCS) Open(ctx context.Context, name, generation string) (io.ReadCloser, error) {
	return g.request(ctx, name, generation, nil)
}

func (g *GCS) Create(ctx context.Context, name string, body io.ReadSeeker) (string, error) {
	var err error
	for attempt := range 3 {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return "", ctx.Err()
			case <-time.After(time.Duration(attempt) * time.Second):
			}
		}

		var response io.ReadCloser
		response, err = g.request(ctx, name, "", body)
		if err != nil {
			continue
		}

		var object struct {
			Generation string `json:"generation"`
		}
		err = json.NewDecoder(response).Decode(&object)
		response.Close()
		if err == nil && object.Generation != "" {
			return object.Generation, nil
		}
		err = errors.New("missing GCS object generation")
	}
	return "", err
}

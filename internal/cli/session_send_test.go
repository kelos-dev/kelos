package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSessionSendCommand(t *testing.T) {
	tokenFile := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(tokenFile, []byte("private-token\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name      string
		immediate bool
		status    int
		response  string
		wantError bool
	}{
		{"follow-up", false, 202, `{"status":"accepted","requestId":"id-1"}`, false},
		{"send now", true, 202, `{"status":"accepted","requestId":"id-1"}`, false},
		{"missing receipt", false, 202, `{}`, true},
		{"forbidden", false, 403, `private error`, true},
		{"redirect", false, 307, "", true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != "POST" || r.URL.Path != "/api/sessions/team-a/reviewer/messages" || r.Header.Get("Authorization") != "Bearer private-token" || r.Header.Get("Content-Type") != "application/json" {
					t.Errorf("unexpected request %s %s", r.Method, r.URL)
					w.WriteHeader(400)
					return
				}
				var body map[string]any
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body) != 2 || body["text"] != "Ready for review" || body["immediate"] != tt.immediate {
					t.Errorf("body = %#v, error = %v", body, err)
				}
				w.Header().Set("Location", "/redirected")
				w.WriteHeader(tt.status)
				io.WriteString(w, tt.response)
			}))
			defer server.Close()
			cmd := newSessionCommand(&ClientConfig{Namespace: "team-a"})
			var output bytes.Buffer
			cmd.SetOut(&output)
			cmd.SetErr(io.Discard)
			args := []string{"send", "reviewer", "Ready for review", "--console-url", server.URL, "--token-file", tokenFile}
			if tt.immediate {
				args = append(args, "--immediate")
			}
			cmd.SetArgs(args)
			err := cmd.Execute()
			if tt.wantError {
				if err == nil || !strings.Contains(err.Error(), "reviewer") || strings.Contains(err.Error(), "private") {
					t.Fatalf("error = %v", err)
				}
			} else if err != nil || output.String() != "Session \"reviewer\" accepted message id-1\n" {
				t.Fatalf("output = %q, error = %v", output.String(), err)
			}
		})
	}
}

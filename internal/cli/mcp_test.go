package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseMCPFlag(t *testing.T) {
	tests := []struct {
		name       string
		input      string
		wantName   string
		wantType   string
		wantURL    string
		wantCmd    string
		wantErr    bool
		wantErrStr string
	}{
		{
			name:     "http server",
			input:    `github={"type":"http","url":"https://api.githubcopilot.com/mcp/"}`,
			wantName: "github",
			wantType: "http",
			wantURL:  "https://api.githubcopilot.com/mcp/",
		},
		{
			name:     "stdio server",
			input:    `db={"type":"stdio","command":"npx","args":["-y","@bytebase/dbhub"]}`,
			wantName: "db",
			wantType: "stdio",
			wantCmd:  "npx",
		},
		{
			name:     "sse server",
			input:    `asana={"type":"sse","url":"https://mcp.asana.com/sse"}`,
			wantName: "asana",
			wantType: "sse",
			wantURL:  "https://mcp.asana.com/sse",
		},
		{
			name:       "missing type field",
			input:      `test={"url":"https://example.com"}`,
			wantErr:    true,
			wantErrStr: `"type" field is required`,
		},
		{
			name:       "invalid JSON",
			input:      `test=not-json`,
			wantErr:    true,
			wantErrStr: "invalid --mcp",
		},
		{
			name:       "missing name",
			input:      `={"type":"http"}`,
			wantErr:    true,
			wantErrStr: "invalid --mcp value",
		},
		{
			name:       "no equals sign",
			input:      `just-a-name`,
			wantErr:    true,
			wantErrStr: "invalid --mcp value",
		},
		{
			name:       "empty string",
			input:      ``,
			wantErr:    true,
			wantErrStr: "invalid --mcp value",
		},
		{
			name:       "unsupported type",
			input:      `test={"type":"websocket","url":"https://example.com"}`,
			wantErr:    true,
			wantErrStr: "unsupported type",
		},
		{
			name:       "stdio without command",
			input:      `db={"type":"stdio"}`,
			wantErr:    true,
			wantErrStr: `"command" is required when type is stdio`,
		},
		{
			name:       "http without url",
			input:      `gh={"type":"http"}`,
			wantErr:    true,
			wantErrStr: `"url" is required when type is http`,
		},
		{
			name:       "sse without url",
			input:      `s={"type":"sse"}`,
			wantErr:    true,
			wantErrStr: `"url" is required when type is sse`,
		},
		{
			name:       "missing header secret name",
			input:      `agora={"type":"http","url":"https://example.com/mcp","headersFrom":{"secretRef":{}}}`,
			wantErr:    true,
			wantErrStr: `--mcp "agora": headersFrom.secretRef.name is required`,
		},
		{
			name:       "header secret on stdio",
			input:      `local={"type":"stdio","command":"dbhub","headersFrom":{"secretRef":{"name":"headers"}}}`,
			wantErr:    true,
			wantErrStr: `--mcp "local": headersFrom requires type http or sse`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			spec, err := parseMCPFlag(tt.input)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("Expected error containing %q, got nil", tt.wantErrStr)
				}
				if tt.wantErrStr != "" && !strings.Contains(err.Error(), tt.wantErrStr) {
					t.Errorf("Expected error containing %q, got: %v", tt.wantErrStr, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("Unexpected error: %v", err)
			}
			if spec.Name != tt.wantName {
				t.Errorf("Name = %q, want %q", spec.Name, tt.wantName)
			}
			if spec.Type != tt.wantType {
				t.Errorf("Type = %q, want %q", spec.Type, tt.wantType)
			}
			if tt.wantURL != "" && spec.URL != tt.wantURL {
				t.Errorf("URL = %q, want %q", spec.URL, tt.wantURL)
			}
			if tt.wantCmd != "" && spec.Command != tt.wantCmd {
				t.Errorf("Command = %q, want %q", spec.Command, tt.wantCmd)
			}
		})
	}
}

func TestParseMCPEnv(t *testing.T) {
	t.Run("map shorthand is sorted by name", func(t *testing.T) {
		env, err := parseMCPEnv("srv", []byte(`{"C":"3","A":"1","B":"2"}`))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		got := make([]string, len(env))
		for i, e := range env {
			got[i] = e.Name + "=" + e.Value
		}
		want := []string{"A=1", "B=2", "C=3"}
		if strings.Join(got, ",") != strings.Join(want, ",") {
			t.Errorf("env = %v, want sorted %v", got, want)
		}
	})

	t.Run("empty and null env are nil", func(t *testing.T) {
		for _, raw := range []string{``, `null`, `{}`} {
			env, err := parseMCPEnv("srv", []byte(raw))
			if err != nil {
				t.Fatalf("raw %q: unexpected error: %v", raw, err)
			}
			if env != nil {
				t.Errorf("raw %q: env = %v, want nil", raw, env)
			}
		}
	})

	t.Run("scalar env is rejected", func(t *testing.T) {
		_, err := parseMCPEnv("srv", []byte(`"FOO=bar"`))
		if err == nil || !strings.Contains(err.Error(), "must be an array or object") {
			t.Errorf("err = %v, want array-or-object error", err)
		}
	})
}

func TestParseMCPFlag_FileRef(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "mcp.json")
	if err := os.WriteFile(f, []byte(`{"type":"http","url":"https://example.com/mcp","headersFrom":{"secretRef":{"name":"agora-headers"}}}`), 0o644); err != nil {
		t.Fatal(err)
	}

	spec, err := parseMCPFlag("test=@" + f)
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}
	if spec.Name != "test" {
		t.Errorf("Name = %q, want %q", spec.Name, "test")
	}
	if spec.Type != "http" {
		t.Errorf("Type = %q, want %q", spec.Type, "http")
	}
	if spec.URL != "https://example.com/mcp" {
		t.Errorf("URL = %q, want %q", spec.URL, "https://example.com/mcp")
	}
	if spec.HeadersFrom == nil || spec.HeadersFrom.SecretRef.Name != "agora-headers" {
		t.Errorf("HeadersFrom = %+v, want Secret agora-headers", spec.HeadersFrom)
	}
}

func TestParseMCPFlag_HeadersAndEnvMapShorthand(t *testing.T) {
	input := `secure={"type":"http","url":"https://mcp.example.com","headers":{"Authorization":"Bearer tok"},"env":{"KEY":"val"}}`
	spec, err := parseMCPFlag(input)
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}
	if spec.Headers["Authorization"] != "Bearer tok" {
		t.Errorf("Headers = %v, want Authorization header", spec.Headers)
	}
	if len(spec.Env) != 1 || spec.Env[0].Name != "KEY" || spec.Env[0].Value != "val" {
		t.Errorf("Env = %+v, want [{KEY=val}]", spec.Env)
	}
}

func TestParseMCPFlag_EnvAsEnvVarList(t *testing.T) {
	input := `local={"type":"stdio","command":"dbhub","env":[` +
		`{"name":"DSN","value":"postgres://localhost/db"},` +
		`{"name":"DB_PASSWORD","valueFrom":{"secretKeyRef":{"name":"mcp-secret","key":"password"}}}` +
		`]}`
	spec, err := parseMCPFlag(input)
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}
	if len(spec.Env) != 2 {
		t.Fatalf("Env length = %d, want 2", len(spec.Env))
	}
	if spec.Env[0].Name != "DSN" || spec.Env[0].Value != "postgres://localhost/db" {
		t.Errorf("Env[0] = %+v, want DSN=postgres://localhost/db", spec.Env[0])
	}
	if spec.Env[1].Name != "DB_PASSWORD" || spec.Env[1].ValueFrom == nil ||
		spec.Env[1].ValueFrom.SecretKeyRef == nil ||
		spec.Env[1].ValueFrom.SecretKeyRef.Name != "mcp-secret" ||
		spec.Env[1].ValueFrom.SecretKeyRef.Key != "password" {
		t.Errorf("Env[1] = %+v, want DB_PASSWORD valueFrom secretKeyRef", spec.Env[1])
	}
}

func TestParseMCPFlag_EnvInvalidShape(t *testing.T) {
	input := `bad={"type":"stdio","command":"x","env":"notanobject"}`
	if _, err := parseMCPFlag(input); err == nil {
		t.Fatal("expected error for non-object env, got nil")
	}
}

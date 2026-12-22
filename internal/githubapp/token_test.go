/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package githubapp

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func generateTestKey(t *testing.T) (*rsa.PrivateKey, []byte) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generating test key: %v", err)
	}
	keyPEM := pem.EncodeToMemory(&pem.Block{
		Type:  "RSA PRIVATE KEY",
		Bytes: x509.MarshalPKCS1PrivateKey(key),
	})
	return key, keyPEM
}

func generateTestKeyPKCS8(t *testing.T) (*rsa.PrivateKey, []byte) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generating test key: %v", err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatalf("marshaling PKCS8 key: %v", err)
	}
	keyPEM := pem.EncodeToMemory(&pem.Block{
		Type:  "PRIVATE KEY",
		Bytes: der,
	})
	return key, keyPEM
}

func TestIsGitHubApp(t *testing.T) {
	tests := []struct {
		name string
		data map[string][]byte
		want bool
	}{
		{
			name: "PAT secret",
			data: map[string][]byte{"GITHUB_TOKEN": []byte("ghp_xxx")},
			want: false,
		},
		{
			name: "GitHub App secret",
			data: map[string][]byte{
				"appID":          []byte("12345"),
				"installationID": []byte("67890"),
				"privateKey":     []byte("fake-key"),
			},
			want: true,
		},
		{
			name: "Missing installationID",
			data: map[string][]byte{
				"appID":      []byte("12345"),
				"privateKey": []byte("fake-key"),
			},
			want: false,
		},
		{
			name: "Empty secret",
			data: map[string][]byte{},
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := IsGitHubApp(tt.data)
			if got != tt.want {
				t.Errorf("IsGitHubApp() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestParseCredentials(t *testing.T) {
	_, keyPEM := generateTestKey(t)
	_, keyPKCS8PEM := generateTestKeyPKCS8(t)

	tests := []struct {
		name    string
		data    map[string][]byte
		wantErr bool
	}{
		{
			name: "Valid PKCS1 key",
			data: map[string][]byte{
				"appID":          []byte("12345"),
				"installationID": []byte("67890"),
				"privateKey":     keyPEM,
			},
		},
		{
			name: "Valid PKCS8 key",
			data: map[string][]byte{
				"appID":          []byte("12345"),
				"installationID": []byte("67890"),
				"privateKey":     keyPKCS8PEM,
			},
		},
		{
			name: "Missing appID",
			data: map[string][]byte{
				"installationID": []byte("67890"),
				"privateKey":     keyPEM,
			},
			wantErr: true,
		},
		{
			name: "Missing installationID",
			data: map[string][]byte{
				"appID":      []byte("12345"),
				"privateKey": keyPEM,
			},
			wantErr: true,
		},
		{
			name: "Missing privateKey",
			data: map[string][]byte{
				"appID":          []byte("12345"),
				"installationID": []byte("67890"),
			},
			wantErr: true,
		},
		{
			name: "Invalid PEM",
			data: map[string][]byte{
				"appID":          []byte("12345"),
				"installationID": []byte("67890"),
				"privateKey":     []byte("not-a-pem"),
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			creds, err := ParseCredentials(tt.data)
			if tt.wantErr {
				if err == nil {
					t.Errorf("ParseCredentials() expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseCredentials() unexpected error: %v", err)
			}
			if creds.AppID != "12345" {
				t.Errorf("AppID = %q, want %q", creds.AppID, "12345")
			}
			if creds.InstallationID != "67890" {
				t.Errorf("InstallationID = %q, want %q", creds.InstallationID, "67890")
			}
			if creds.PrivateKey == nil {
				t.Error("PrivateKey is nil")
			}
		})
	}
}

func TestGenerateInstallationToken(t *testing.T) {
	_, keyPEM := generateTestKey(t)

	expiresAt := time.Now().Add(1 * time.Hour).UTC().Truncate(time.Second)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("unexpected method: %s", r.Method)
		}
		if r.URL.Path != "/app/installations/67890/access_tokens" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		if body, err := io.ReadAll(r.Body); err != nil || len(body) != 0 || r.Header.Get("Content-Type") != "" {
			t.Errorf("expected a bodyless request without Content-Type, got %q, %v", body, err)
		}

		auth := r.Header.Get("Authorization")
		if auth == "" || len(auth) < 8 {
			t.Error("missing or invalid Authorization header")
		}

		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"token":      "ghs_test_token_123",
			"expires_at": expiresAt.Format(time.RFC3339),
		})
	}))
	defer server.Close()

	creds, err := ParseCredentials(map[string][]byte{
		"appID":          []byte("12345"),
		"installationID": []byte("67890"),
		"privateKey":     keyPEM,
	})
	if err != nil {
		t.Fatalf("ParseCredentials: %v", err)
	}

	tc := &TokenClient{
		BaseURL: server.URL,
		Client:  server.Client(),
	}

	resp, err := tc.GenerateInstallationToken(context.Background(), creds, TokenOptions{})
	if err != nil {
		t.Fatalf("GenerateInstallationToken: %v", err)
	}

	if resp.Token != "ghs_test_token_123" {
		t.Errorf("Token = %q, want %q", resp.Token, "ghs_test_token_123")
	}
	if !resp.ExpiresAt.Equal(expiresAt) {
		t.Errorf("ExpiresAt = %v, want %v", resp.ExpiresAt, expiresAt)
	}
}

func TestGenerateReadOnlyInstallationToken(t *testing.T) {
	key, _ := generateTestKey(t)
	creds := &Credentials{AppID: "12345", InstallationID: "67890", PrivateKey: key}
	expiresAt := time.Now().Add(time.Hour).UTC().Truncate(time.Second)
	grants := map[string]string{"contents": "read", "pull_requests": "read", "metadata": "read"}

	for _, tt := range []struct {
		name     string
		status   int
		response map[string]any
		wantErr  string
	}{
		{"read only", http.StatusCreated, map[string]any{"token": "restricted", "expires_at": expiresAt, "permissions": grants}, ""},
		{"missing grant", http.StatusUnprocessableEntity, map[string]any{"message": "permission denied"}, "status 422"},
		{"unexpected write", http.StatusCreated, map[string]any{
			"token":       "broad",
			"expires_at":  expiresAt,
			"permissions": map[string]string{"contents": "read", "pull_requests": "read", "issues": "write"},
		}, `non-read permission for "issues"`},
		{"missing pull requests", http.StatusCreated, map[string]any{
			"token":       "partial",
			"expires_at":  expiresAt,
			"permissions": map[string]string{"contents": "read"},
		}, "requires read access"},
		{"missing permissions", http.StatusCreated, map[string]any{"token": "unknown", "expires_at": expiresAt}, "requires read access"},
		{"missing token", http.StatusCreated, map[string]any{"expires_at": expiresAt, "permissions": grants}, "empty installation token"},
		{"empty token", http.StatusCreated, map[string]any{"token": "", "expires_at": expiresAt, "permissions": grants}, "empty installation token"},
		{"blank token", http.StatusCreated, map[string]any{"token": " \t\n", "expires_at": expiresAt, "permissions": grants}, "empty installation token"},
		{"missing expiry", http.StatusCreated, map[string]any{"token": "restricted", "permissions": grants}, "future expires_at"},
		{"expired token", http.StatusCreated, map[string]any{
			"token":       "restricted",
			"expires_at":  time.Now().Add(-time.Minute),
			"permissions": grants,
		}, "future expires_at"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				if got := r.Header.Get("Content-Type"); got != "application/json" {
					t.Errorf("Content-Type = %q", got)
				}
				body, err := io.ReadAll(r.Body)
				if err != nil || string(body) != `{"permissions":{"contents":"read","pull_requests":"read"}}` {
					t.Errorf("unexpected token request: %s, %v", body, err)
				}
				w.WriteHeader(tt.status)
				json.NewEncoder(w).Encode(tt.response)
			}))
			defer server.Close()

			tc := &TokenClient{BaseURL: server.URL, Client: server.Client()}
			token, err := tc.GenerateInstallationToken(context.Background(), creds, TokenOptions{ReadOnly: true})

			if calls := calls.Load(); calls != 1 {
				t.Fatalf("requests = %d, want 1", calls)
			}
			if tt.wantErr != "" {
				if token != nil || err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("expected no token and error containing %q, got err = %v", tt.wantErr, err)
				}
				return
			}

			if err != nil {
				t.Fatalf("GenerateInstallationToken: %v", err)
			}
			if token == nil || token.Token != "restricted" || !token.ExpiresAt.Equal(expiresAt) {
				t.Error("did not return the restricted token and its expiry")
			}
		})
	}
}

func TestTokenProvider_CachesToken(t *testing.T) {
	_, keyPEM := generateTestKey(t)

	callCount := 0
	expiresAt := time.Now().Add(1 * time.Hour).UTC().Truncate(time.Second)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callCount++
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"token":      "ghs_cached_token",
			"expires_at": expiresAt.Format(time.RFC3339),
		})
	}))
	defer server.Close()

	creds, err := ParseCredentials(map[string][]byte{
		"appID":          []byte("12345"),
		"installationID": []byte("67890"),
		"privateKey":     keyPEM,
	})
	if err != nil {
		t.Fatalf("ParseCredentials: %v", err)
	}

	tc := &TokenClient{BaseURL: server.URL, Client: server.Client()}
	provider := NewTokenProvider(tc, creds)

	token1, err := provider.Token(context.Background())
	if err != nil {
		t.Fatalf("First Token() call: %v", err)
	}
	if token1 != "ghs_cached_token" {
		t.Errorf("Token = %q, want %q", token1, "ghs_cached_token")
	}

	token2, err := provider.Token(context.Background())
	if err != nil {
		t.Fatalf("Second Token() call: %v", err)
	}
	if token2 != "ghs_cached_token" {
		t.Errorf("Token = %q, want %q", token2, "ghs_cached_token")
	}

	if callCount != 1 {
		t.Errorf("Expected 1 API call (cached), got %d", callCount)
	}
}

func TestTokenProvider_RefreshesExpiredToken(t *testing.T) {
	_, keyPEM := generateTestKey(t)

	callCount := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callCount++
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"token":      fmt.Sprintf("ghs_token_%d", callCount),
			"expires_at": time.Now().Add(1 * time.Minute).UTC().Format(time.RFC3339),
		})
	}))
	defer server.Close()

	creds, err := ParseCredentials(map[string][]byte{
		"appID":          []byte("12345"),
		"installationID": []byte("67890"),
		"privateKey":     keyPEM,
	})
	if err != nil {
		t.Fatalf("ParseCredentials: %v", err)
	}

	tc := &TokenClient{BaseURL: server.URL, Client: server.Client()}
	provider := NewTokenProvider(tc, creds)

	// First call generates a token that expires in 1 minute (within the
	// 5-minute safety margin), so the next call must refresh.
	token1, err := provider.Token(context.Background())
	if err != nil {
		t.Fatalf("First Token() call: %v", err)
	}
	if token1 != "ghs_token_1" {
		t.Errorf("Token = %q, want %q", token1, "ghs_token_1")
	}

	token2, err := provider.Token(context.Background())
	if err != nil {
		t.Fatalf("Second Token() call: %v", err)
	}
	if token2 != "ghs_token_2" {
		t.Errorf("Token = %q, want %q", token2, "ghs_token_2")
	}

	if callCount != 2 {
		t.Errorf("Expected 2 API calls (expired token refreshed), got %d", callCount)
	}
}

func TestTokenProvider_FallsBackOnRefreshError(t *testing.T) {
	_, keyPEM := generateTestKey(t)

	callCount := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callCount++
		if callCount == 1 {
			// First call succeeds with a token expiring in 3 minutes
			// (within the 5-minute margin, so next call will try to refresh)
			w.WriteHeader(http.StatusCreated)
			json.NewEncoder(w).Encode(map[string]interface{}{
				"token":      "ghs_still_valid",
				"expires_at": time.Now().Add(3 * time.Minute).UTC().Format(time.RFC3339),
			})
			return
		}
		// Second call fails (simulating transient outage)
		w.WriteHeader(http.StatusServiceUnavailable)
		w.Write([]byte(`{"message":"Service temporarily unavailable"}`))
	}))
	defer server.Close()

	creds, err := ParseCredentials(map[string][]byte{
		"appID":          []byte("12345"),
		"installationID": []byte("67890"),
		"privateKey":     keyPEM,
	})
	if err != nil {
		t.Fatalf("ParseCredentials: %v", err)
	}

	tc := &TokenClient{BaseURL: server.URL, Client: server.Client()}
	provider := NewTokenProvider(tc, creds)

	// First call: get a token that's within the expiry margin but not yet expired
	token1, err := provider.Token(context.Background())
	if err != nil {
		t.Fatalf("First Token() call: %v", err)
	}
	if token1 != "ghs_still_valid" {
		t.Errorf("Token = %q, want %q", token1, "ghs_still_valid")
	}

	// Second call: refresh fails, but token hasn't actually expired so it's returned
	token2, err := provider.Token(context.Background())
	if err != nil {
		t.Fatalf("Second Token() call should fall back, got error: %v", err)
	}
	if token2 != "ghs_still_valid" {
		t.Errorf("Token = %q, want %q (fallback to cached)", token2, "ghs_still_valid")
	}
}

func TestGenerateInstallationToken_Error(t *testing.T) {
	_, keyPEM := generateTestKey(t)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		w.Write([]byte(`{"message":"Bad credentials"}`))
	}))
	defer server.Close()

	creds, err := ParseCredentials(map[string][]byte{
		"appID":          []byte("12345"),
		"installationID": []byte("67890"),
		"privateKey":     keyPEM,
	})
	if err != nil {
		t.Fatalf("ParseCredentials: %v", err)
	}

	tc := &TokenClient{
		BaseURL: server.URL,
		Client:  server.Client(),
	}

	_, err = tc.GenerateInstallationToken(context.Background(), creds, TokenOptions{})
	if err == nil {
		t.Error("expected error for 401 response")
	}
}

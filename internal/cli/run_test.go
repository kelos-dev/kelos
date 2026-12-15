package cli

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	kelos "github.com/kelos-dev/kelos/api/v1alpha2"
)

func TestWatchTask_SucceededReturnsNil(t *testing.T) {
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "task-ok",
			Namespace: "default",
		},
		Status: kelos.TaskStatus{
			Phase: kelos.TaskPhaseSucceeded,
		},
	}

	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(task).WithStatusSubresource(task).Build()
	var out, errOut bytes.Buffer

	if err := watchTask(context.Background(), cl, "task-ok", "default", &out, &errOut); err != nil {
		t.Fatalf("watchTask returned error on Succeeded: %v", err)
	}

	if got := out.String(); !strings.Contains(got, "task/task-ok Succeeded") {
		t.Errorf("stdout = %q, want it to contain phase line", got)
	}
	if got := errOut.String(); got != "" {
		t.Errorf("stderr = %q, want empty on Succeeded", got)
	}
}

func TestWatchTask_FailedReturnsError(t *testing.T) {
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "task-bad",
			Namespace: "default",
		},
		Status: kelos.TaskStatus{
			Phase: kelos.TaskPhaseFailed,
		},
	}

	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(task).WithStatusSubresource(task).Build()
	var out, errOut bytes.Buffer

	err := watchTask(context.Background(), cl, "task-bad", "default", &out, &errOut)
	if err == nil {
		t.Fatal("watchTask returned nil on Failed, want non-nil error")
	}
	if !strings.Contains(err.Error(), "task task-bad failed") {
		t.Errorf("error = %v, want it to contain 'task task-bad failed'", err)
	}

	if got := out.String(); !strings.Contains(got, "task/task-bad Failed") {
		t.Errorf("stdout = %q, want it to contain phase line", got)
	}
	hint := errOut.String()
	if !strings.Contains(hint, "kelos logs task-bad") {
		t.Errorf("stderr = %q, want it to suggest 'kelos logs task-bad'", hint)
	}
	if !strings.Contains(hint, "kelos get tasks task-bad -d") {
		t.Errorf("stderr = %q, want it to suggest 'kelos get tasks task-bad -d'", hint)
	}
}

// TestEnsureGitHubAppSecret_ExpandsTildeInPrivateKeyPath verifies that a
// leading "~" in privateKeyPath is expanded to the user's home directory
// before the file is read. Regression test for issue #1134, where a
// tilde-prefixed path documented in the README and reference docs was
// passed verbatim to os.ReadFile, producing a misleading "no such file"
// error.
func TestEnsureGitHubAppSecret_ExpandsTildeInPrivateKeyPath(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)

	appCfg := &GitHubAppConfig{
		AppID:          "12345",
		InstallationID: "67890",
		PrivateKeyPath: "~/missing.pem",
	}

	err := ensureGitHubAppSecret(&ClientConfig{}, "test-secret", appCfg, true)
	if err == nil {
		t.Fatal("expected error for missing private key file, got nil")
	}

	expanded := filepath.Join(dir, "missing.pem")
	if !strings.Contains(err.Error(), expanded) {
		t.Errorf("expected error to reference expanded path %q (tilde must be expanded before os.ReadFile), got: %v", expanded, err)
	}
}

func TestCopilotSecretKey(t *testing.T) {
	const want = "COPILOT_GITHUB_TOKEN"
	if got := apiKeySecretKey("copilot"); got != want {
		t.Errorf("apiKeySecretKey = %q, want %q", got, want)
	}
	if got := oauthSecretKey("copilot"); got != want {
		t.Errorf("oauthSecretKey = %q, want %q", got, want)
	}
}

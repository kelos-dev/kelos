package examples

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/serializer"
	yamlutil "k8s.io/apimachinery/pkg/util/yaml"

	kelos "github.com/kelos-dev/kelos/api/v1alpha2"
	"github.com/kelos-dev/kelos/internal/sessionbuilder"
	"github.com/kelos-dev/kelos/internal/webhook"
)

func TestSelfDevelopmentManifests(t *testing.T) {
	t.Parallel()

	root := filepath.Join("..", "..", "self-development")
	manifests := make(map[string][]runtime.Object)
	if err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		ext := filepath.Ext(path)
		if d.IsDir() || (ext != ".yaml" && ext != ".yml") {
			return nil
		}

		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		manifests[rel] = readManifest(t, path)
		return nil
	}); err != nil {
		t.Fatalf("walking self-development YAML files: %v", err)
	}
	assertManifestReferences(t, manifests)
}

func assertManifestReferences(t *testing.T, manifests map[string][]runtime.Object) {
	t.Helper()

	// Projects share AgentConfigs and Workspaces, but each receives webhooks through its own gateway.
	type gateway struct{ dir, name string }
	gateways := make(map[gateway]bool)
	configs := make(map[string]bool)
	workspaces := make(map[string]bool)
	for path, objects := range manifests {
		for _, obj := range objects {
			switch obj := obj.(type) {
			case *kelos.WebhookGateway:
				gateways[gateway{filepath.Dir(path), obj.Name}] = obj.Spec.GitHub != nil
			case *kelos.AgentConfig:
				configs[obj.Name] = true
			case *kelos.Workspace:
				workspaces[obj.Name] = true
			}
		}
	}

	repositories := make(map[gateway]string)
	for path, objects := range manifests {
		for _, obj := range objects {
			var hook *kelos.GitHubWebhook
			var worker *kelos.WorkerSpec
			switch obj := obj.(type) {
			case *kelos.Task:
				worker = obj.Spec.Worker
			case *kelos.TaskSpawner:
				worker = obj.Spec.TaskTemplate.Worker
				hook = obj.Spec.When.GitHubWebhook
			case *kelos.SessionSpawner:
				hook = obj.Spec.When.GitHubWebhook
			}
			// A Task waits indefinitely for missing inputs without reporting them in its status.
			if worker != nil {
				if ref := worker.WorkspaceRef; ref != nil && !workspaces[ref.Name] {
					t.Errorf("%s: missing Workspace %q", path, ref.Name)
				}
				for _, ref := range worker.AgentConfigRefs {
					if !configs[ref.Name] {
						t.Errorf("%s: missing AgentConfig %q", path, ref.Name)
					}
				}
			}
			if hook == nil {
				continue
			}
			if hook.GatewayRef == nil {
				t.Errorf("%s: missing GitHub gateway reference", path)
				continue
			}
			key := gateway{filepath.Dir(path), hook.GatewayRef.Name}
			if !gateways[key] {
				t.Errorf("%s: missing GitHub gateway %q", path, key.name)
			}
			if repo, ok := repositories[key]; ok && repo != hook.Repository {
				t.Errorf("%s: spawners on gateway %q disagree on repository: %q and %q", path, key.name, repo, hook.Repository)
			}
			repositories[key] = hook.Repository
		}
	}
}

func TestDevelopmentSessionSpawnersMatchPickUpOnly(t *testing.T) {
	t.Parallel()

	spawners := []struct {
		dir  string
		file string
	}{
		{dir: "self-development", file: "kelos-workers.yaml"},
		{dir: "self-development/agora", file: "agora-workers.yaml"},
		{dir: "self-development/kanon", file: "kanon-workers.yaml"},
		{dir: "self-development/aloop", file: "aloop-workers.yaml"},
		{dir: "self-development/open-actions", file: "open-actions-workers.yaml"},
	}

	for _, tt := range spawners {
		tt := tt
		t.Run(tt.dir+"/"+tt.file, func(t *testing.T) {
			t.Parallel()

			sessionSpawner := readSessionSpawnerFromDir(t, tt.dir, tt.file)
			spawner := sessionSpawner.Spec.When.GitHubWebhook
			assertCommentTarget(t, spawner, "/kelos pick-up", kelos.CommentOnIssue)
			assertWebhookMatch(t, spawner, kelos.GitHubWebhookFilter{Event: "issue_comment"}, "Please investigate this", false)
		})
	}
}

func TestDevelopmentSessionSpawnersUseIssueBranches(t *testing.T) {
	t.Parallel()

	tests := []struct {
		dir  string
		file string
		want string
	}{
		{dir: "self-development", file: "kelos-workers.yaml", want: "kelos-task-42"},
		{dir: "self-development/agora", file: "agora-workers.yaml", want: "agora-task-42"},
		{dir: "self-development/kanon", file: "kanon-workers.yaml", want: "kanon-task-42"},
		{dir: "self-development/aloop", file: "aloop-workers.yaml", want: "aloop-task-42"},
		{dir: "self-development/open-actions", file: "open-actions-workers.yaml", want: "open-actions-task-42"},
	}
	for _, tt := range tests {
		tt := tt
		t.Run(tt.dir+"/"+tt.file, func(t *testing.T) {
			t.Parallel()

			spawner := readSessionSpawnerFromDir(t, tt.dir, tt.file)

			got, err := sessionbuilder.Render("initialBranch", spawner.Spec.SessionTemplate.InitialBranch, map[string]interface{}{
				"Number": 42,
			})
			if err != nil {
				t.Fatalf("Render() error = %v", err)
			}
			if got != tt.want {
				t.Fatalf("initialBranch = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestDevelopmentPRResponderSessionSpawnersMatchPickUpOnPullRequests(t *testing.T) {
	t.Parallel()

	tests := []struct {
		dir  string
		file string
	}{
		{dir: "self-development", file: "kelos-pr-responder.yaml"},
		{dir: "self-development/agora", file: "agora-pr-responder.yaml"},
		{dir: "self-development/kanon", file: "kanon-pr-responder.yaml"},
		{dir: "self-development/aloop", file: "aloop-pr-responder.yaml"},
		{dir: "self-development/open-actions", file: "open-actions-pr-responder.yaml"},
	}
	for _, tt := range tests {
		tt := tt
		t.Run(tt.dir+"/"+tt.file, func(t *testing.T) {
			t.Parallel()

			sessionSpawner := readSessionSpawnerFromDir(t, tt.dir, tt.file)
			spawner := sessionSpawner.Spec.When.GitHubWebhook
			assertCommentTarget(t, spawner, "/kelos pick-up", kelos.CommentOnPullRequest)
			review := kelos.GitHubWebhookFilter{Event: "pull_request_review", Action: "submitted"}
			assertCommandTrigger(t, spawner, review, "/kelos pick-up")
			review.Draft = new(true)
			assertWebhookMatch(t, spawner, review, "/kelos pick-up", false)

			got, err := sessionbuilder.Render("initialBranch", sessionSpawner.Spec.SessionTemplate.InitialBranch, map[string]interface{}{
				"Branch": "feature-branch",
			})
			if err != nil {
				t.Fatalf("Render() error = %v", err)
			}
			if want := "feature-branch"; got != want {
				t.Fatalf("initialBranch = %q, want %q", got, want)
			}
		})
	}
}

func TestKelosPRSession(t *testing.T) {
	t.Parallel()

	spawner := readSessionSpawnerFromDir(t, "self-development", "kelos-pr-session.yaml")
	assertCommentTarget(t, spawner.Spec.When.GitHubWebhook, "/kelos session", kelos.CommentOnPullRequest)

	session, err := sessionbuilder.Build("pr-session", "default", &spawner.Spec.SessionTemplate,
		map[string]interface{}{"Branch": "feature-branch"}, sessionbuilder.SpawnerRef{Name: spawner.Name})
	if err != nil {
		t.Fatal(err)
	}
	if session.Spec.InitialBranch != "feature-branch" || session.Spec.InitialPrompt != "" {
		t.Fatalf("initialBranch = %q, initialPrompt = %q", session.Spec.InitialBranch, session.Spec.InitialPrompt)
	}
}

func TestDevelopmentCommandPatternsMatchCommandLines(t *testing.T) {
	t.Parallel()

	tests := []struct {
		dir     string
		file    string
		command string
	}{
		{dir: "self-development", file: "kelos-workers.yaml", command: "/kelos pick-up"},
		{dir: "self-development", file: "kelos-planner.yaml", command: "/kelos plan"},
		{dir: "self-development", file: "kelos-reviewer.yaml", command: "/kelos review"},
		{dir: "self-development", file: "kelos-api-reviewer.yaml", command: "/kelos api-review"},
		{dir: "self-development", file: "kelos-pr-responder.yaml", command: "/kelos pick-up"},
		{dir: "self-development", file: "kelos-pr-session.yaml", command: "/kelos session"},
		{dir: "self-development", file: "kelos-squash-commits.yaml", command: "/kelos squash-commits"},
		{dir: "self-development/agora", file: "agora-workers.yaml", command: "/kelos pick-up"},
		{dir: "self-development/agora", file: "agora-pr-responder.yaml", command: "/kelos pick-up"},
		{dir: "self-development/kanon", file: "kanon-workers.yaml", command: "/kelos pick-up"},
		{dir: "self-development/kanon", file: "kanon-planner.yaml", command: "/kelos plan"},
		{dir: "self-development/kanon", file: "kanon-reviewer.yaml", command: "/kelos review"},
		{dir: "self-development/kanon", file: "kanon-pr-responder.yaml", command: "/kelos pick-up"},
		{dir: "self-development/kanon", file: "kanon-squash-commits.yaml", command: "/kelos squash-commits"},
		{dir: "self-development/aloop", file: "aloop-workers.yaml", command: "/kelos pick-up"},
		{dir: "self-development/aloop", file: "aloop-planner.yaml", command: "/kelos plan"},
		{dir: "self-development/aloop", file: "aloop-reviewer.yaml", command: "/kelos review"},
		{dir: "self-development/aloop", file: "aloop-pr-responder.yaml", command: "/kelos pick-up"},
		{dir: "self-development/aloop", file: "aloop-squash-commits.yaml", command: "/kelos squash-commits"},
		{dir: "self-development/open-actions", file: "open-actions-workers.yaml", command: "/kelos pick-up"},
		{dir: "self-development/open-actions", file: "open-actions-planner.yaml", command: "/kelos plan"},
		{dir: "self-development/open-actions", file: "open-actions-reviewer.yaml", command: "/kelos review"},
		{dir: "self-development/open-actions", file: "open-actions-api-reviewer.yaml", command: "/kelos api-review"},
		{dir: "self-development/open-actions", file: "open-actions-pr-responder.yaml", command: "/kelos pick-up"},
		{dir: "self-development/open-actions", file: "open-actions-squash-commits.yaml", command: "/kelos squash-commits"},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.dir+"/"+tt.file, func(t *testing.T) {
			t.Parallel()

			spawner := readGitHubWebhookFromDir(t, tt.dir, tt.file)
			if spawner == nil {
				t.Fatalf("expected %s/%s to use githubWebhook", tt.dir, tt.file)
			}

			foundBodyPattern := false
			for _, filter := range spawner.Filters {
				filter := filter
				if filter.BodyPattern == "" {
					continue
				}
				foundBodyPattern = true
				t.Run(filter.Event+"/"+filter.Author, func(t *testing.T) {
					bodyTests := []struct {
						name string
						body string
						want bool
					}{
						{name: "exact command", body: tt.command, want: true},
						{name: "blank line and trailing whitespace", body: "\n" + tt.command + " \n", want: true},
						{name: "leading whitespace before command", body: "\t " + tt.command, want: false},
						{name: "embedded in sentence", body: "Please run " + tt.command, want: false},
						{name: "trailing text", body: tt.command + " after CI passes", want: false},
						{name: "following line prose", body: tt.command + "\nRebase on origin/main", want: true},
						{name: "following line prose with CRLF", body: tt.command + "\r\nRebase on origin/main", want: true},
						{name: "quoted markdown", body: "> " + tt.command, want: false},
						{name: "inline code", body: "`" + tt.command + "`", want: false},
						{name: "command line after prose", body: "Please run:\n" + tt.command, want: true},
					}

					for _, bodyTest := range bodyTests {
						bodyTest := bodyTest
						t.Run(bodyTest.name, func(t *testing.T) {
							assertWebhookMatch(t, spawner, filter, bodyTest.body, bodyTest.want)
						})
					}
				})
			}
			if !foundBodyPattern {
				t.Fatalf("expected %s/%s to define a bodyPattern filter", tt.dir, tt.file)
			}
		})
	}
}

func TestForcePushVerifiesPRHead(t *testing.T) {
	const commands = `
git() {
  case "$*" in
    "rev-parse HEAD") echo intended ;;
    "$EXPECTED_PUSH") test "$PUSH" = allowed ;;
    *) return 1 ;;
  esac
}
sleep() {
  if test "$REMOTE" = delayed && test "$1" != 0; then REMOTE=intended; fi
}
gh() {
  test "$*" = "pr view 42 --json headRefOid --jq .headRefOid" && echo "$REMOTE"
}
`
	for _, file := range []string{
		"kelos-squash-commits.yaml", "agora/agora-squash-commits.yaml", "aloop/aloop-squash-commits.yaml",
		"kanon/kanon-squash-commits.yaml", "open-actions/open-actions-squash-commits.yaml", "kelos-image-update.yaml",
	} {
		t.Run(file, func(t *testing.T) {
			prompt := readTaskSpawnerFromDir(t, "self-development", file).Spec.TaskTemplate.PromptTemplate
			push := "push --force-with-lease origin HEAD"
			if file == "kelos-image-update.yaml" {
				push = "push --force-with-lease=refs/heads/image:original origin HEAD:refs/heads/image"
			}
			start := strings.Index(prompt, "intended=$(git rev-parse HEAD)")
			if start < 0 {
				t.Fatal("missing push verification script")
			}
			script, _, ok := strings.Cut(prompt[start:], "```")
			if !ok {
				t.Fatal("missing end of push verification")
			}
			script = strings.NewReplacer("{{.Number}}", "42", "<pr-number>", "42", "<existing-branch>", "image", "<headRefOid>", "original").Replace(script)
			for _, tt := range []struct {
				push, remote string
				wantSuccess  bool
			}{
				{"allowed", "intended", true},
				{"allowed", "delayed", true},
				{"allowed", "different", false},
				{"denied", "intended", false},
			} {
				cmd := exec.Command("bash", "-c", commands+script)
				cmd.Env = []string{"PATH=/nonexistent", "EXPECTED_PUSH=" + push, "PUSH=" + tt.push, "REMOTE=" + tt.remote}
				if output, err := cmd.CombinedOutput(); (err == nil) != tt.wantSuccess {
					t.Fatalf("push %s, remote %s: err = %v, output = %s", tt.push, tt.remote, err, output)
				}
			}
		})
	}
}

// TestKelosReviewerTriggerableByBot verifies the kelos-reviewer spawner accepts
// a `/kelos review` request posted by the Kelos bot itself, not only by human
// maintainers. Workers post `/kelos review` after pushing their changes, so the
// reviewer must not exclude `kelos-bot[bot]`.
func TestKelosReviewerTriggerableByBot(t *testing.T) {
	t.Parallel()
	assertReviewerTriggerableByBot(t, "self-development", "kelos-reviewer.yaml", "/kelos review")
}

// TestKelosAPIReviewerTriggerableByBot verifies the kelos-api-reviewer spawner
// accepts a `/kelos api-review` request posted by the Kelos bot itself, not only
// by human maintainers. Workers post `/kelos api-review` after pushing API
// changes, so the reviewer must not exclude `kelos-bot[bot]`.
func TestKelosAPIReviewerTriggerableByBot(t *testing.T) {
	t.Parallel()
	assertReviewerTriggerableByBot(t, "self-development", "kelos-api-reviewer.yaml", "/kelos api-review")
}

func TestKanonReviewerTriggerableByBot(t *testing.T) {
	t.Parallel()
	assertReviewerTriggerableByBot(t, "self-development/kanon", "kanon-reviewer.yaml", "/kelos review")
}

func TestAloopReviewerTriggerableByBot(t *testing.T) {
	t.Parallel()
	assertReviewerTriggerableByBot(t, "self-development/aloop", "aloop-reviewer.yaml", "/kelos review")
}

func TestAgoraReviewerTriggerableByBot(t *testing.T) {
	t.Parallel()
	assertReviewerTriggerableByBot(t, "self-development/agora", "agora-reviewer.yaml", "/kelos review")
}

func TestOpenActionsReviewerTriggerableByBot(t *testing.T) {
	t.Parallel()
	assertReviewerTriggerableByBot(t, "self-development/open-actions", "open-actions-reviewer.yaml", "/kelos review")
}

func TestOpenActionsAPIReviewerTriggerableByBot(t *testing.T) {
	t.Parallel()
	assertReviewerTriggerableByBot(t, "self-development/open-actions", "open-actions-api-reviewer.yaml", "/kelos api-review")
}

func TestInteractiveDevelopmentSessionWorker(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name             string
		args             []string
		contextNamespace string
		wantNamespace    string
	}{
		{
			name:          "implicit default",
			args:          []string{"dev"},
			wantNamespace: "default",
		},
		{
			name:             "explicit default",
			args:             []string{"dev"},
			contextNamespace: "default",
			wantNamespace:    "default",
		},
		{
			name:             "independent namespace",
			args:             []string{"dev"},
			contextNamespace: "sandbox",
			wantNamespace:    "sandbox",
		},
		{
			name:             "aloop flag targets default",
			args:             []string{"--aloop", "dev"},
			contextNamespace: "sandbox",
			wantNamespace:    "default",
		},
		{
			name:             "aloop flag in default",
			args:             []string{"--aloop", "dev"},
			contextNamespace: "default",
			wantNamespace:    "default",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			manifest := filepath.Join(dir, "session.yaml")
			const kubectl = `#!/bin/sh
if [ "$*" = 'config view --minify -o jsonpath={.contexts[0].context.namespace}' ]; then
  printf '%s' "$CONTEXT_NAMESPACE"
  exit 0
fi
[ "$*" = "-n $EXPECTED_NAMESPACE create -f -" ] || exit 1
/bin/cat > "$MANIFEST"
`
			if err := os.WriteFile(filepath.Join(dir, "kubectl"), []byte(kubectl), 0o755); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command("bash", append([]string{"../../self-development/cs"}, tt.args...)...)
			cmd.Env = []string{
				"PATH=" + dir,
				"CONTEXT_NAMESPACE=" + tt.contextNamespace,
				"EXPECTED_NAMESPACE=" + tt.wantNamespace,
				"MANIFEST=" + manifest,
			}
			output, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("cs failed: %v\n%s", err, output)
			}
			connect := "Connect with: kelos -n " + tt.wantNamespace + " session connect dev"
			if got := strings.TrimSpace(string(output)); got != connect {
				t.Fatalf("cs printed %q, want %q", got, connect)
			}
			objects := readManifest(t, manifest)
			if len(objects) != 1 {
				t.Fatalf("cs created %d objects, want one Session", len(objects))
			}
			session, ok := objects[0].(*kelos.Session)
			if !ok || session.Name != "dev" {
				t.Fatal("cs did not create the requested Session dev")
			}
			hasAloop := slices.Contains(session.Spec.Worker.AgentConfigRefs, kelos.AgentConfigReference{Name: "aloop-session"})
			if hasAloop != (tt.wantNamespace == "default") {
				t.Errorf("aloop-session enabled = %t in namespace %q", hasAloop, tt.wantNamespace)
			}
		})
	}
}

func TestAgoraPlannerOnlyTriggersForIssues(t *testing.T) {
	t.Parallel()

	ts := readTaskSpawnerFromDir(t, "self-development/agora", "agora-planner.yaml")
	assertCommentTarget(t, ts.Spec.When.GitHubWebhook, "/kelos plan", kelos.CommentOnIssue)
}

func assertReviewerTriggerableByBot(t *testing.T, dir, file, command string) {
	t.Helper()

	ts := readTaskSpawnerFromDir(t, dir, file)
	tests := []struct {
		name   string
		author string
		want   bool
	}{
		{name: "kelos bot triggers review", author: "kelos-bot[bot]", want: true},
		{name: "maintainer triggers review", author: "gjkim42", want: true},
		{name: "unauthorized user does not trigger review", author: "mallory", want: false},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			comment := kelos.GitHubWebhookFilter{Event: "issue_comment", CommentOn: kelos.CommentOnPullRequest, Author: tt.author}
			assertWebhookMatch(t, ts.Spec.When.GitHubWebhook, comment, command, tt.want)
		})
	}
}

func readManifest(t *testing.T, path string) []runtime.Object {
	t.Helper()

	scheme := runtime.NewScheme()
	if err := kelos.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	decoder := serializer.NewCodecFactory(scheme, serializer.EnableStrict).UniversalDeserializer()

	file, err := os.Open(path)
	if err != nil {
		t.Fatalf("reading %s: %v", path, err)
	}
	defer file.Close()

	var objects []runtime.Object
	reader := yamlutil.NewYAMLReader(bufio.NewReader(file))
	for n := 1; ; n++ {
		doc, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("reading YAML document from %s: %v", path, err)
		}

		doc = bytes.TrimSpace(doc)
		if len(doc) == 0 {
			continue
		}

		obj, _, err := decoder.Decode(doc, nil, nil)
		if err != nil {
			t.Fatalf("decoding %s document %d: %v", path, n, err)
		}
		objects = append(objects, obj)
	}
	if len(objects) == 0 {
		t.Fatalf("no manifests found in %s", path)
	}
	return objects
}

func readTaskSpawnerFromDir(t *testing.T, dir, file string) *kelos.TaskSpawner {
	t.Helper()

	taskSpawner, _ := readSpawnerFromDir(t, dir, file)
	if taskSpawner == nil {
		t.Fatalf("no TaskSpawner found in %s", filepath.Join("..", "..", dir, file))
	}
	return taskSpawner
}

func readSessionSpawnerFromDir(t *testing.T, dir, file string) *kelos.SessionSpawner {
	t.Helper()

	_, sessionSpawner := readSpawnerFromDir(t, dir, file)
	if sessionSpawner == nil {
		t.Fatalf("no SessionSpawner found in %s", filepath.Join("..", "..", dir, file))
	}
	return sessionSpawner
}

func readGitHubWebhookFromDir(t *testing.T, dir, file string) *kelos.GitHubWebhook {
	t.Helper()

	taskSpawner, sessionSpawner := readSpawnerFromDir(t, dir, file)
	if taskSpawner != nil {
		return taskSpawner.Spec.When.GitHubWebhook
	}
	return sessionSpawner.Spec.When.GitHubWebhook
}

func readSpawnerFromDir(t *testing.T, dir, file string) (*kelos.TaskSpawner, *kelos.SessionSpawner) {
	t.Helper()

	path := filepath.Join("..", "..", dir, file)
	for _, obj := range readManifest(t, path) {
		switch spawner := obj.(type) {
		case *kelos.TaskSpawner:
			return spawner, nil
		case *kelos.SessionSpawner:
			return nil, spawner
		}
	}
	t.Fatalf("no TaskSpawner or SessionSpawner found in %s", path)
	return nil, nil
}

func assertCommentTarget(t *testing.T, spawner *kelos.GitHubWebhook, command, target string) {
	t.Helper()

	comment := kelos.GitHubWebhookFilter{Event: "issue_comment", CommentOn: target}
	assertCommandTrigger(t, spawner, comment, command)
	if target == kelos.CommentOnIssue {
		comment.CommentOn = kelos.CommentOnPullRequest
	} else {
		comment.CommentOn = kelos.CommentOnIssue
	}
	assertWebhookMatch(t, spawner, comment, command, false)
}

func assertCommandTrigger(t *testing.T, spawner *kelos.GitHubWebhook, event kelos.GitHubWebhookFilter, command string) {
	t.Helper()

	assertWebhookMatch(t, spawner, event, command, true)
	closed := event
	closed.State = "closed"
	assertWebhookMatch(t, spawner, closed, command, false)
	unauthorized := event
	unauthorized.Author = "octocat"
	assertWebhookMatch(t, spawner, unauthorized, command, false)
	edited := event
	edited.Action = "edited"
	assertWebhookMatch(t, spawner, edited, command, false)
}

func assertWebhookMatch(t *testing.T, spawner *kelos.GitHubWebhook, event kelos.GitHubWebhookFilter, body string, want bool) {
	t.Helper()

	if spawner == nil {
		t.Fatal("expected a GitHub webhook")
	}
	payload := developmentWebhookPayload(t, spawner.Repository, event, body)
	data, err := webhook.ParseGitHubWebhook(event.Event, payload)
	if err != nil {
		t.Fatalf("ParseGitHubWebhook() error = %v", err)
	}
	got, err := webhook.MatchesGitHubEvent(spawner, event.Event, data)
	if err != nil {
		t.Fatalf("MatchesGitHubEvent() error = %v", err)
	}
	if got != want {
		t.Fatalf("MatchesGitHubEvent(%s) = %v, want %v", payload, got, want)
	}
}

func developmentWebhookPayload(t *testing.T, repository string, filter kelos.GitHubWebhookFilter, body string) []byte {
	t.Helper()

	owner, name, ok := strings.Cut(repository, "/")
	if !ok {
		t.Fatalf("repository %q is not owner/name", repository)
	}

	author := filter.Author
	if author == "" {
		author = "gjkim42"
	}
	action := filter.Action
	if action == "" {
		action = "created"
	}
	state := filter.State
	if state == "" {
		state = "open"
	}

	repositoryPayload := map[string]any{
		"full_name": repository,
		"name":      name,
		"owner": map[string]any{
			"login": owner,
		},
	}

	var payload map[string]any
	switch filter.Event {
	case "issue_comment":
		issueURL := "https://github.com/" + repository + "/issues/1"
		issue := map[string]any{
			"number":   1,
			"title":    "Test issue",
			"state":    state,
			"html_url": issueURL,
		}
		if filter.CommentOn == kelos.CommentOnPullRequest {
			issue["html_url"] = "https://github.com/" + repository + "/pull/1"
			issue["pull_request"] = map[string]any{
				"url":      "https://api.github.com/repos/" + repository + "/pulls/1",
				"html_url": "https://github.com/" + repository + "/pull/1",
			}
		}

		payload = map[string]any{
			"action":     action,
			"sender":     map[string]any{"login": author},
			"repository": repositoryPayload,
			"issue":      issue,
			"comment":    map[string]any{"body": body},
		}
	case "pull_request_review":
		payload = map[string]any{
			"action":     action,
			"sender":     map[string]any{"login": author},
			"repository": repositoryPayload,
			"pull_request": map[string]any{
				"number":   1,
				"title":    "Test PR",
				"body":     "Test PR body",
				"html_url": "https://github.com/" + repository + "/pull/1",
				"state":    state,
				"draft":    filter.Draft != nil && *filter.Draft,
				"head":     map[string]any{"ref": "feature-branch"},
			},
			"review": map[string]any{"body": body},
		}
	default:
		t.Fatalf("unsupported event %q", filter.Event)
	}

	data, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}
	return data
}

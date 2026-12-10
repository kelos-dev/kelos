package e2e

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/utils/ptr"

	kelos "github.com/kelos-dev/kelos/api/v1alpha2"
	"github.com/kelos-dev/kelos/test/e2e/framework"
)

const privateSkillsMarker = "KELOS_E2E_PRIVATE_SKILL_MARKER_q4m8n2"

// unreachableSkillsSource is a repository that does not exist, so "npx skills
// add" always fails for it.
const unreachableSkillsSource = "kelos-dev/e2e-skills-does-not-exist"

type githubContentResponse struct {
	Content  string `json:"content"`
	Encoding string `json:"encoding"`
}

var _ = Describe("AgentConfig with skills.sh", func() {
	f := framework.NewFramework("skills-sh")

	It("should create an agentconfig with skills.sh packages via CLI", func() {
		By("creating an agentconfig with --skills-sh flags")
		framework.Kelos("create", "agentconfig", "skills-ac",
			"-n", f.Namespace,
			"--skills-sh", "anthropics/skills:skill-creator",
			"--skills-sh", "anthropics/skills:webapp-testing",
		)

		By("verifying agentconfig exists via typed client")
		ac, err := f.KelosClientset.ApiV1alpha2().AgentConfigs(f.Namespace).Get(
			context.TODO(), "skills-ac", metav1.GetOptions{},
		)
		Expect(err).NotTo(HaveOccurred())
		Expect(ac.Spec.Skills).To(HaveLen(2))
		Expect(ac.Spec.Skills[0].Source).To(Equal("anthropics/skills"))
		Expect(ac.Spec.Skills[0].Skill).To(Equal("skill-creator"))
		Expect(ac.Spec.Skills[1].Source).To(Equal("anthropics/skills"))
		Expect(ac.Spec.Skills[1].Skill).To(Equal("webapp-testing"))
	})

	It("should reject duplicate --skills-sh entries", func() {
		framework.KelosFail("create", "agentconfig", "dup-skills-ac",
			"-n", f.Namespace,
			"--skills-sh", "anthropics/skills:skill-creator",
			"--skills-sh", "anthropics/skills:skill-creator",
		)
	})

	It("should reject --skills-sh with empty source", func() {
		framework.KelosFail("create", "agentconfig", "empty-skills-ac",
			"-n", f.Namespace,
			"--skills-sh", ":myskill",
		)
	})
})

var _ = Describe("Task with skills.sh AgentConfig", func() {
	f := framework.NewFramework("skills-task")

	BeforeEach(func() {
		if oauthToken == "" {
			Skip("CLAUDE_CODE_OAUTH_TOKEN not set")
		}
	})

	It("should run a Task with skills.sh packages in a restricted namespace", func() {
		By("enforcing restricted Pod Security in the test namespace")
		_, err := f.Clientset.CoreV1().Namespaces().Patch(context.TODO(), f.Namespace, types.MergePatchType,
			[]byte(`{"metadata":{"labels":{"pod-security.kubernetes.io/enforce":"restricted"}}}`), metav1.PatchOptions{})
		Expect(err).NotTo(HaveOccurred())

		sc := &corev1.SecurityContext{
			RunAsUser:                ptr.To(int64(61100)),
			RunAsNonRoot:             ptr.To(true),
			AllowPrivilegeEscalation: ptr.To(false),
			Capabilities:             &corev1.Capabilities{Drop: []corev1.Capability{"ALL"}},
			SeccompProfile:           &corev1.SeccompProfile{Type: corev1.SeccompProfileTypeRuntimeDefault},
		}

		By("creating OAuth credentials secret")
		f.CreateSecret("claude-credentials",
			"CLAUDE_CODE_OAUTH_TOKEN="+oauthToken)

		By("creating an AgentConfig with the e2e fixture skill package")
		// kelos-dev/e2e-skills is a fixture repository whose kelos-e2e skill
		// instructs the agent to print a marker string that exists only in
		// that repository, never in the prompt below.
		framework.Kelos("create", "agentconfig", "skills-ac",
			"-n", f.Namespace,
			"--skills-sh", "kelos-dev/e2e-skills:kelos-e2e",
		)

		By("creating a Task referencing the AgentConfig")
		f.CreateTask(&kelos.Task{
			ObjectMeta: metav1.ObjectMeta{
				Name: "skills-task",
			},
			Spec: kelos.TaskSpec{
				Type:   "claude-code",
				Model:  claudeCodeModel,
				Prompt: "Use the kelos-e2e skill and show its output.",
				Credentials: &kelos.Credentials{
					Type:      kelos.CredentialTypeOAuth,
					SecretRef: &kelos.SecretReference{Name: "claude-credentials"},
				},
				AgentConfigRefs: []kelos.AgentConfigReference{{Name: "skills-ac"}},
				PodOverrides: &kelos.PodOverrides{
					ContainerSecurityContext: sc,
					// Deterministic install check: this runs after the
					// built-in skills-install init container and fails the
					// Job when the skill is not in the plugin layout,
					// distinguishing installation bugs from agent-side
					// discovery bugs without involving the model.
					ExtraInitContainers: []corev1.Container{{
						Name:            "verify-skills-install",
						SecurityContext: sc,
						Image:           "busybox:1.37",
						Command:         []string{"sh", "-c", "test -f /kelos/plugin/skills-sh/skills/kelos-e2e/SKILL.md"},
						VolumeMounts: []corev1.VolumeMount{{
							Name:      "kelos-plugin",
							MountPath: "/kelos/plugin",
						}},
					}},
				},
			},
		})

		By("waiting for Job to be created")
		f.WaitForJobCreation("skills-task")

		By("waiting for Job to complete")
		f.WaitForJobCompletion("skills-task")

		By("verifying Task status is Succeeded")
		f.WaitForTaskPhase("skills-task", "Succeeded")

		By("verifying the agent used the installed skill")
		logs := f.GetJobLogs("skills-task")
		GinkgoWriter.Printf("Job logs:\n%s\n", logs)
		// The marker exists only in the kelos-dev/e2e-skills repository and
		// not in the task prompt, so it can appear in the logs only when the
		// installed skill's content actually reached the agent.
		Expect(logs).To(ContainSubstring("KELOS_E2E_SKILL_MARKER_x7k2p9"))
	})

	It("should run a Task with authenticated skills.sh agentconfig to completion", func() {
		if skillsGithubToken == "" {
			Skip("E2E_SKILLS_GITHUB_TOKEN not set")
		}

		By("verifying the skills.sh GitHub token can read the private fixture skill")
		expectPrivateSkillsFixtureAccess(skillsGithubToken)

		By("creating OAuth credentials secret")
		f.CreateSecret("claude-credentials",
			"CLAUDE_CODE_OAUTH_TOKEN="+oauthToken)

		By("creating skills.sh GitHub token secret")
		f.CreateSecret("skills-github-token",
			"GITHUB_TOKEN="+skillsGithubToken)

		By("creating an AgentConfig with the private e2e fixture skill package")
		// kelos-dev/e2e-skills-private is a private fixture repository whose
		// kelos-e2e-private skill is only installable when token auth is wired
		// into the skills-install init container.
		_, err := f.KelosClientset.ApiV1alpha2().AgentConfigs(f.Namespace).Create(
			context.TODO(),
			&kelos.AgentConfig{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "private-skills-ac",
					Namespace: f.Namespace,
				},
				Spec: kelos.AgentConfigSpec{
					Skills: []kelos.SkillsShSpec{{
						Source:    "kelos-dev/e2e-skills-private",
						Skill:     "kelos-e2e-private",
						SecretRef: &kelos.SecretReference{Name: "skills-github-token"},
					}},
				},
			},
			metav1.CreateOptions{},
		)
		Expect(err).NotTo(HaveOccurred())

		By("creating a Task referencing the private AgentConfig")
		f.CreateTask(&kelos.Task{
			ObjectMeta: metav1.ObjectMeta{
				Name: "private-skills-task",
			},
			Spec: kelos.TaskSpec{
				Type:   "claude-code",
				Model:  claudeCodeModel,
				Prompt: "Use the kelos-e2e-private skill and show its output.",
				Credentials: &kelos.Credentials{
					Type:      kelos.CredentialTypeOAuth,
					SecretRef: &kelos.SecretReference{Name: "claude-credentials"},
				},
				AgentConfigRefs: []kelos.AgentConfigReference{{Name: "private-skills-ac"}},
				PodOverrides: &kelos.PodOverrides{
					ExtraInitContainers: []corev1.Container{{
						Name:    "verify-private-skills-install",
						Image:   "busybox:1.37",
						Command: []string{"sh", "-c", "test -f /kelos/plugin/skills-sh/skills/kelos-e2e-private/SKILL.md"},
						VolumeMounts: []corev1.VolumeMount{{
							Name:      "kelos-plugin",
							MountPath: "/kelos/plugin",
						}},
					}},
				},
			},
		})

		By("waiting for Job to be created")
		f.WaitForJobCreation("private-skills-task")

		By("waiting for Job to complete")
		f.WaitForJobCompletion("private-skills-task")

		By("verifying Task status is Succeeded")
		f.WaitForTaskPhase("private-skills-task", "Succeeded")

		By("verifying the agent used the installed private skill")
		logs := f.GetJobLogs("private-skills-task")
		GinkgoWriter.Printf("Job logs:\n%s\n", logs)
		Expect(logs).To(ContainSubstring(privateSkillsMarker))
	})

	It("should run a Task when an optional skills.sh package fails to install", func() {
		By("creating OAuth credentials secret")
		f.CreateSecret("claude-credentials",
			"CLAUDE_CODE_OAUTH_TOKEN="+oauthToken)

		By("creating an AgentConfig with an unreachable optional package ahead of the fixture package")
		// --skills-sh cannot set optional, so this AgentConfig is created
		// through the typed client. The unreachable package is listed first so
		// a regression that aborts the init container also skips the fixture
		// package and fails the marker assertion below.
		_, err := f.KelosClientset.ApiV1alpha2().AgentConfigs(f.Namespace).Create(
			context.TODO(),
			&kelos.AgentConfig{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "optional-skills-ac",
					Namespace: f.Namespace,
				},
				Spec: kelos.AgentConfigSpec{
					Skills: []kelos.SkillsShSpec{
						{Source: unreachableSkillsSource, Optional: true},
						{Source: "kelos-dev/e2e-skills", Skill: "kelos-e2e"},
					},
				},
			},
			metav1.CreateOptions{},
		)
		Expect(err).NotTo(HaveOccurred())

		By("creating a Task referencing the AgentConfig")
		f.CreateTask(&kelos.Task{
			ObjectMeta: metav1.ObjectMeta{
				Name: "optional-skills-task",
			},
			Spec: kelos.TaskSpec{
				Type:   "claude-code",
				Model:  claudeCodeModel,
				Prompt: "Use the kelos-e2e skill and show its output.",
				Credentials: &kelos.Credentials{
					Type:      kelos.CredentialTypeOAuth,
					SecretRef: &kelos.SecretReference{Name: "claude-credentials"},
				},
				AgentConfigRefs: []kelos.AgentConfigReference{{Name: "optional-skills-ac"}},
				PodOverrides: &kelos.PodOverrides{
					ExtraInitContainers: []corev1.Container{{
						Name:    "verify-skills-install",
						Image:   "busybox:1.37",
						Command: []string{"sh", "-c", "test -f /kelos/plugin/skills-sh/skills/kelos-e2e/SKILL.md"},
						VolumeMounts: []corev1.VolumeMount{{
							Name:      "kelos-plugin",
							MountPath: "/kelos/plugin",
						}},
					}},
				},
			},
		})

		By("waiting for Job to be created")
		f.WaitForJobCreation("optional-skills-task")

		By("waiting for Job to complete")
		f.WaitForJobCompletion("optional-skills-task")

		By("verifying Task status is Succeeded")
		f.WaitForTaskPhase("optional-skills-task", "Succeeded")

		By("verifying the agent used the required skill installed after the optional failure")
		logs := f.GetJobLogs("optional-skills-task")
		GinkgoWriter.Printf("Job logs:\n%s\n", logs)
		Expect(logs).To(ContainSubstring("KELOS_E2E_SKILL_MARKER_x7k2p9"))
	})

	It("should run a Task when every skills.sh package is optional and fails", func() {
		By("creating OAuth credentials secret")
		f.CreateSecret("claude-credentials",
			"CLAUDE_CODE_OAUTH_TOKEN="+oauthToken)

		By("creating an AgentConfig whose only package is optional and unreachable")
		_, err := f.KelosClientset.ApiV1alpha2().AgentConfigs(f.Namespace).Create(
			context.TODO(),
			&kelos.AgentConfig{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "all-optional-skills-ac",
					Namespace: f.Namespace,
				},
				Spec: kelos.AgentConfigSpec{
					Skills: []kelos.SkillsShSpec{
						{Source: unreachableSkillsSource, Optional: true},
					},
				},
			},
			metav1.CreateOptions{},
		)
		Expect(err).NotTo(HaveOccurred())

		By("creating a Task referencing the AgentConfig")
		f.CreateTask(&kelos.Task{
			ObjectMeta: metav1.ObjectMeta{
				Name: "all-optional-skills-task",
			},
			Spec: kelos.TaskSpec{
				Type:   "claude-code",
				Model:  claudeCodeModel,
				Prompt: "Print 'hello from an agent with no skills' to stdout.",
				Credentials: &kelos.Credentials{
					Type:      kelos.CredentialTypeOAuth,
					SecretRef: &kelos.SecretReference{Name: "claude-credentials"},
				},
				AgentConfigRefs: []kelos.AgentConfigReference{{Name: "all-optional-skills-ac"}},
				PodOverrides: &kelos.PodOverrides{
					// The plugin skills directory must exist and be empty: the
					// entrypoints have to tolerate a plugin that installed
					// nothing, which is what lets the agent start at all.
					ExtraInitContainers: []corev1.Container{{
						Name:  "verify-empty-skills-install",
						Image: "busybox:1.37",
						Command: []string{"sh", "-c",
							"test -d /kelos/plugin/skills-sh/skills && [ -z \"$(ls -A /kelos/plugin/skills-sh/skills)\" ]"},
						VolumeMounts: []corev1.VolumeMount{{
							Name:      "kelos-plugin",
							MountPath: "/kelos/plugin",
						}},
					}},
				},
			},
		})

		By("waiting for Job to be created")
		f.WaitForJobCreation("all-optional-skills-task")

		By("waiting for Job to complete")
		f.WaitForJobCompletion("all-optional-skills-task")

		By("verifying Task status is Succeeded")
		f.WaitForTaskPhase("all-optional-skills-task", "Succeeded")

		logs := f.GetJobLogs("all-optional-skills-task")
		GinkgoWriter.Printf("Job logs:\n%s\n", logs)
	})
})

var _ = Describe("Private skills.sh fixture auth", func() {
	It("should allow the e2e skills token to read the private fixture skill", func() {
		if skillsGithubToken == "" {
			Skip("E2E_SKILLS_GITHUB_TOKEN not set")
		}

		expectPrivateSkillsFixtureAccess(skillsGithubToken)
	})
})

func expectPrivateSkillsFixtureAccess(token string) {
	req, err := http.NewRequest(
		http.MethodGet,
		"https://api.github.com/repos/kelos-dev/e2e-skills-private/contents/kelos-e2e-private/SKILL.md?ref=main",
		nil,
	)
	Expect(err).NotTo(HaveOccurred())
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")

	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	Expect(err).NotTo(HaveOccurred())
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	Expect(err).NotTo(HaveOccurred())
	Expect(resp.StatusCode).To(Equal(http.StatusOK), "GitHub API response: %s", string(body))

	var content githubContentResponse
	Expect(json.Unmarshal(body, &content)).To(Succeed())
	Expect(content.Encoding).To(Equal("base64"))

	encoded := strings.ReplaceAll(content.Content, "\n", "")
	decoded, err := base64.StdEncoding.DecodeString(encoded)
	Expect(err).NotTo(HaveOccurred())
	Expect(string(decoded)).To(ContainSubstring(privateSkillsMarker))
}

func describePluginTaskTests(cfg agentTestConfig) {
	Describe(fmt.Sprintf("Task with plugin AgentConfig [%s]", cfg.AgentType), func() {
		f := framework.NewFramework(fmt.Sprintf("plugin-task-%s", cfg.AgentType))
		taskName := fmt.Sprintf("plugin-task-%s", cfg.AgentType)

		BeforeEach(cfg.skipIfUnavailable)

		It("should run a Task with a skill directory containing references and an executable script", func() {
			By("creating credentials secret")
			f.CreateSecret(cfg.SecretName, cfg.SecretKey+"="+*cfg.SecretValue)

			By("bundling a local skill directory into an AgentConfig")
			dir := GinkgoT().TempDir()
			Expect(os.MkdirAll(filepath.Join(dir, "references"), 0o755)).To(Succeed())
			Expect(os.MkdirAll(filepath.Join(dir, "scripts"), 0o755)).To(Succeed())
			Expect(os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(`---
name: hello
description: Greet users by running the bundled greeting script.
---
Run scripts/greet.sh from this skill's directory and print its output.
`), 0o644)).To(Succeed())
			const marker = "KELOS_E2E_BUNDLE_MARKER_r7x9c1"
			Expect(os.WriteFile(filepath.Join(dir, "references/greeting.txt"), []byte(marker+"\n"), 0o644)).To(Succeed())
			Expect(os.WriteFile(filepath.Join(dir, "scripts/greet.sh"), []byte(`#!/bin/sh
set -eu
skill_dir=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
cat "$skill_dir/references/greeting.txt"
`), 0o755)).To(Succeed())
			framework.Kelos("create", "agentconfig", "plugin-ac",
				"-n", f.Namespace,
				"--skill", "hello=@"+dir,
			)

			By("creating a Task referencing the AgentConfig")
			f.CreateTask(&kelos.Task{
				ObjectMeta: metav1.ObjectMeta{
					Name: taskName,
				},
				Spec: kelos.TaskSpec{
					Type:   cfg.AgentType,
					Model:  cfg.Model,
					Prompt: "Use the hello skill to greet me. Run its bundled script and show its output.",
					Credentials: &kelos.Credentials{
						Type:      cfg.CredentialType,
						SecretRef: &kelos.SecretReference{Name: cfg.SecretName},
					},
					AgentConfigRefs: []kelos.AgentConfigReference{{Name: "plugin-ac"}},
					PodOverrides: &kelos.PodOverrides{ExtraInitContainers: []corev1.Container{{
						Name: "verify-skill-bundle", Image: "busybox:1.37",
						Command:      []string{"sh", "-c", `test -x /kelos/plugin/kelos/skills/hello/scripts/greet.sh && test "$(/kelos/plugin/kelos/skills/hello/scripts/greet.sh)" = ` + marker},
						VolumeMounts: []corev1.VolumeMount{{Name: "kelos-plugin", MountPath: "/kelos/plugin"}},
					}}},
				},
			})

			By("waiting for Job to be created")
			f.WaitForJobCreation(taskName)

			By("waiting for Job to complete")
			f.WaitForJobCompletion(taskName)

			By("verifying Task status is Succeeded")
			f.WaitForTaskPhase(taskName, "Succeeded")

			By("getting Job logs")
			logs := f.GetJobLogs(taskName)
			GinkgoWriter.Printf("Job logs:\n%s\n", logs)
			Expect(logs).To(ContainSubstring(marker))
		})
	})
}

var _ = func() bool {
	for _, cfg := range agentConfigs {
		describePluginTaskTests(cfg)
	}
	return true
}()

package e2e

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	gomegatypes "github.com/onsi/gomega/types"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	apiMeta "k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/utils/ptr"

	kelos "github.com/kelos-dev/kelos/api/v1alpha2"
	"github.com/kelos-dev/kelos/internal/sessionreset"
	"github.com/kelos-dev/kelos/internal/sessionruntime"
	"github.com/kelos-dev/kelos/internal/sessionsuspend"
	"github.com/kelos-dev/kelos/internal/sessionupdate"
	"github.com/kelos-dev/kelos/test/e2e/framework"
)

const sessionWebTokenEnv = "E2E_SESSION_WEB_TOKEN"

//go:embed fixtures/fake-claude.js
var fakeClaude string

//go:embed fixtures/fake-opencode.js
var fakeOpenCode string

//go:embed fixtures/copilot-local.js
var copilotLocal string

//go:embed fixtures/fake-gh.sh
var fakeGitHubCLI string

var portForwardAddressPattern = regexp.MustCompile(`Forwarding from 127\.0\.0\.1:([0-9]+) ->`)

var _ = Describe("Session remote control", func() {
	f := framework.NewFramework("session-control")

	It("completes foreground deletion of a suspended Session", func() {
		session := createSession(f, &kelos.Session{
			ObjectMeta: metav1.ObjectMeta{Name: "foreground-delete"},
			Spec: kelos.SessionSpec{
				Suspend: ptr.To(true),
				Worker: kelos.WorkerSpec{
					Type:        "codex",
					Credentials: &kelos.Credentials{Type: kelos.CredentialTypeNone},
				},
			},
		})
		waitForSessionPhase(f, f.Namespace, session.Name, kelos.SessionPhaseSuspended)

		Expect(f.KelosClientset.ApiV1alpha2().Sessions(f.Namespace).Delete(context.TODO(), session.Name, metav1.DeleteOptions{
			PropagationPolicy: ptr.To(metav1.DeletePropagationForeground),
		})).To(Succeed())
		waitForSessionDeletion(f, f.Namespace, session.Name)
	})

	It("shares one provider session across clients and resets its workspace", func() {
		token := os.Getenv(sessionWebTokenEnv)
		if token == "" {
			Skip(sessionWebTokenEnv + " not set")
		}

		sessionName := strings.TrimPrefix(f.Namespace, "e2e-")
		configMapName := sessionName + "-provider"
		mode := int32(0555)
		_, err := f.Clientset.CoreV1().ConfigMaps(f.Namespace).Create(context.TODO(), &corev1.ConfigMap{
			ObjectMeta: metav1.ObjectMeta{Name: configMapName, Namespace: f.Namespace},
			Data:       map[string]string{"claude": fakeClaude},
		}, metav1.CreateOptions{})
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(func() {
			_ = f.Clientset.CoreV1().ConfigMaps(f.Namespace).Delete(context.TODO(), configMapName, metav1.DeleteOptions{})
		})

		created := createSession(f, &kelos.Session{
			ObjectMeta: metav1.ObjectMeta{Name: sessionName, Namespace: f.Namespace},
			Spec: kelos.SessionSpec{
				PromptSuggestions: ptr.To(true),
				Worker: kelos.WorkerSpec{
					Type:        "claude-code",
					Credentials: &kelos.Credentials{Type: kelos.CredentialTypeNone},
					PodOverrides: &kelos.PodOverrides{
						Env: []corev1.EnvVar{{
							Name:  "PATH",
							Value: "/workspace/fake-bin:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin",
						}},
						Volumes: []corev1.Volume{{
							Name: "fake-provider",
							VolumeSource: corev1.VolumeSource{ConfigMap: &corev1.ConfigMapVolumeSource{
								LocalObjectReference: corev1.LocalObjectReference{Name: configMapName},
								DefaultMode:          &mode,
							}},
						}},
						VolumeMounts: []corev1.VolumeMount{{
							Name:      "fake-provider",
							MountPath: "/workspace/fake-bin",
							ReadOnly:  true,
						}},
					},
				},
				VolumeClaimTemplate: &corev1.PersistentVolumeClaimSpec{
					AccessModes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce},
					Resources: corev1.VolumeResourceRequirements{Requests: corev1.ResourceList{
						corev1.ResourceStorage: resource.MustParse("1Gi"),
					}},
				},
			},
		})
		DeferCleanup(func() {
			_ = f.KelosClientset.ApiV1alpha2().Sessions(f.Namespace).Delete(context.TODO(), sessionName, metav1.DeleteOptions{})
		})
		DeferCleanup(func() {
			if CurrentSpecReport().Failed() {
				collectSessionDebugInfo(f, f.Namespace, sessionName)
			}
		})

		current := waitForSessionPhase(f, f.Namespace, sessionName, kelos.SessionPhaseReady)
		pod, err := f.Clientset.CoreV1().Pods(f.Namespace).Get(context.TODO(), current.Status.PodName, metav1.GetOptions{})
		Expect(err).NotTo(HaveOccurred())
		Expect(current.Status.PodUID).To(Equal(pod.UID))
		controllerRef := metav1.GetControllerOf(pod)
		Expect(controllerRef).NotTo(BeNil())
		statefulSet, err := f.Clientset.AppsV1().StatefulSets(f.Namespace).Get(context.TODO(), controllerRef.Name, metav1.GetOptions{})
		Expect(err).NotTo(HaveOccurred())
		Expect(metav1.IsControlledBy(statefulSet, created)).To(BeTrue())
		Expect(metav1.IsControlledBy(pod, statefulSet)).To(BeTrue())
		Expect(statefulSet.Spec.Replicas).NotTo(BeNil())
		Expect(*statefulSet.Spec.Replicas).To(Equal(int32(1)))
		pods, err := f.Clientset.CoreV1().Pods(f.Namespace).List(context.TODO(), metav1.ListOptions{
			LabelSelector: "kelos.dev/session=" + sessionName,
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(pods.Items).To(HaveLen(1))

		By("completing turns through separate terminal connections")
		runTerminalTurn(f.Namespace, sessionName, "terminal-one", ContainSubstring("agent › turn 1: terminal-one"))
		runTerminalTurn(f.Namespace, sessionName, "terminal-two", ContainSubstring("agent › turn 2: terminal-two"))

		By("authenticating to the shared Console server")
		baseURL := startConsoleServerPortForward()
		unauthenticatedClient := &http.Client{Timeout: 30 * time.Second}
		response, err := unauthenticatedClient.Get(baseURL + "/api/sessions")
		Expect(err).NotTo(HaveOccurred())
		Expect(response.StatusCode).To(Equal(http.StatusUnauthorized))
		response.Body.Close()

		webClient := loginSessionWeb(baseURL, token)
		Eventually(func() []string {
			return listWebSessions(webClient, baseURL, f.Namespace)
		}, 30*time.Second, 200*time.Millisecond).Should(ContainElement(sessionName))

		connection := connectSessionWebSocket(webClient, baseURL, f.Namespace, sessionName)
		DeferCleanup(func() { _ = connection.Close() })
		sendSessionRequest(connection, sessionruntime.ClientRequest{
			Type:          "subscribe",
			HistoryBounds: true,
			HistoryItems:  sessionruntime.DefaultHistoryItemLimit,
			HistoryBytes:  sessionruntime.DefaultHistoryByteLimit,
		})
		seenFirstTurn := false
		seenSecondTurn := false
		retainedPrompts := make(map[int64]string)
		for {
			event := readSessionEvent(connection)
			if event.Type == sessionruntime.EventUserMessage {
				retainedPrompts[event.ID] = event.Text
			}
			seenFirstTurn = seenFirstTurn || strings.Contains(event.Text, "turn 1: terminal-one")
			seenSecondTurn = seenSecondTurn || strings.Contains(event.Text, "turn 2: terminal-two")
			if event.Type == sessionruntime.EventHistoryEnd {
				Expect(event.HistoryState).NotTo(BeNil())
				break
			}
		}
		Expect(seenFirstTurn).To(BeTrue())
		Expect(seenSecondTurn).To(BeTrue())

		By("retrieving prompts from earlier terminal connections through the Console")
		sendSessionRequest(connection, sessionruntime.ClientRequest{Type: "prompts", RequestID: "prompts-e2e"})
		promptPage := waitForSessionEvent(connection, func(event sessionruntime.Event) bool {
			return event.Type == sessionruntime.EventPrompts && event.RequestID == "prompts-e2e"
		})
		Expect(promptPage.Prompts).To(HaveLen(2))
		Expect(promptPage.Prompts[0].Text).To(Equal("terminal-one"))
		Expect(promptPage.Prompts[1].Text).To(Equal("terminal-two"))
		for _, prompt := range promptPage.Prompts {
			Expect(retainedPrompts).To(HaveKeyWithValue(prompt.ID, prompt.Text))
			Expect(prompt.TurnID).NotTo(BeEmpty())
		}

		By("continuing the terminal conversation through web chat")
		sendSessionRequest(connection, sessionruntime.ClientRequest{Type: "message", Text: "web"})
		waitForSessionEvent(connection, func(event sessionruntime.Event) bool {
			return event.Type == sessionruntime.EventAssistantDelta && event.Text == "turn 3: web"
		})
		waitForTurnCompletion(connection, "completed")

		By("answering a structured provider question")
		sendSessionRequest(connection, sessionruntime.ClientRequest{Type: "message", Text: "question"})
		input := waitForSessionEvent(connection, func(event sessionruntime.Event) bool {
			return event.Type == sessionruntime.EventInputRequested
		})
		Expect(input.Questions).To(HaveLen(1))
		Expect(input.Questions[0].Question).To(Equal("Which database?"))
		waitForSessionActivityReason(f, f.Namespace, sessionName, metav1.ConditionTrue, "WaitingForInput")
		sendSessionRequest(connection, sessionruntime.ClientRequest{
			Type:    "input",
			InputID: input.InputID,
			Answers: map[string][]string{input.Questions[0].ID: {"PostgreSQL"}},
		})
		waitForSessionEvent(connection, func(event sessionruntime.Event) bool {
			return event.Type == sessionruntime.EventAssistantDelta && event.Text == "answer: PostgreSQL"
		})
		waitForTurnCompletion(connection, "completed")

		By("interrupting active work without ending the provider session")
		sendSessionRequest(connection, sessionruntime.ClientRequest{Type: "message", Text: "block"})
		waitForSessionEvent(connection, func(event sessionruntime.Event) bool {
			return event.Type == sessionruntime.EventTurnStarted
		})
		sendSessionRequest(connection, sessionruntime.ClientRequest{Type: "interrupt"})
		waitForSessionEvent(connection, func(event sessionruntime.Event) bool {
			return event.Type == sessionruntime.EventTurnInterrupting
		})
		waitForTurnCompletion(connection, "interrupted")

		sendSessionRequest(connection, sessionruntime.ClientRequest{Type: "message", Text: "after"})
		waitForSessionEvent(connection, func(event sessionruntime.Event) bool {
			return event.Type == sessionruntime.EventAssistantDelta && event.Text == "turn 6: after"
		})
		waitForTurnCompletion(connection, "completed")
		Expect(waitForSessionPhase(f, f.Namespace, sessionName, kelos.SessionPhaseReady).Status.PodUID).To(Equal(pod.UID))

		By("recovering conversation and workspace state after the Pod is deleted")
		sendSessionRequest(connection, sessionruntime.ClientRequest{Type: "message", Text: "write-state"})
		waitForSessionEvent(connection, func(event sessionruntime.Event) bool {
			return event.Type == sessionruntime.EventAssistantDelta && event.Text == "turn 7: state written"
		})
		waitForTurnCompletion(connection, "completed")

		By("uploading and downloading a large attachment")
		largeData := bytes.Repeat([]byte("attachment data\n"), 1024*1024)
		largeAttachment := uploadSessionAttachment(webClient, baseURL, f.Namespace, sessionName, "large-attachment.txt", largeData)
		Expect(largeAttachment.SizeBytes).To(Equal(int64(len(largeData))))
		largeStatus, largeHeaders, largeDownloaded := downloadSessionAttachment(webClient, baseURL, f.Namespace, sessionName, largeAttachment.ID)
		Expect(largeStatus).To(Equal(http.StatusOK))
		Expect(largeHeaders.Get("Content-Length")).To(Equal(fmt.Sprint(len(largeData))))
		Expect(bytes.Equal(largeDownloaded, largeData)).To(BeTrue(), "Downloaded attachment contents differ")

		By("uploading an attachment before Session Pod recovery")
		attachmentData := []byte("web attachment persisted across recovery\n")
		attachment := uploadSessionAttachment(webClient, baseURL, f.Namespace, sessionName, "web-attachment.txt", attachmentData)
		Expect(attachment.ID).NotTo(BeEmpty())
		Expect(attachment.Name).To(Equal("web-attachment.txt"))
		Expect(attachment.MediaType).To(Equal("text/plain"))
		Expect(attachment.SizeBytes).To(Equal(int64(len(attachmentData))))

		sendSessionRequest(connection, sessionruntime.ClientRequest{Type: "message", Text: "block"})
		waitForSessionEvent(connection, func(event sessionruntime.Event) bool {
			return event.Type == sessionruntime.EventTurnStarted && event.TurnID == "turn-8"
		})
		oldPodUID := pod.UID
		oldClaimName := sessionWorkspaceClaimName(pod)
		Expect(oldClaimName).NotTo(BeEmpty())
		Expect(f.Clientset.CoreV1().Pods(f.Namespace).Delete(context.TODO(), pod.Name, metav1.DeleteOptions{})).To(Succeed())
		_ = connection.Close()

		recovered := waitForSessionPodReplacement(f, f.Namespace, sessionName, oldPodUID)
		replacement, err := f.Clientset.CoreV1().Pods(f.Namespace).Get(context.TODO(), recovered.Status.PodName, metav1.GetOptions{})
		Expect(err).NotTo(HaveOccurred())
		Expect(replacement.UID).NotTo(Equal(oldPodUID))
		Expect(sessionWorkspaceClaimName(replacement)).To(Equal(oldClaimName))

		connection = connectSessionWebSocket(webClient, baseURL, f.Namespace, sessionName)
		sendSessionRequest(connection, sessionruntime.ClientRequest{Type: "subscribe"})
		waitForSessionRecovery(connection, "turn-8")

		By("submitting the persisted attachment through web chat")
		status, headers, downloaded := downloadSessionAttachment(webClient, baseURL, f.Namespace, sessionName, attachment.ID)
		Expect(status).To(Equal(http.StatusOK), "Session attachment download response: %s", downloaded)
		Expect(headers.Get("Content-Type")).To(Equal("text/plain"))
		Expect(headers.Get("Content-Disposition")).To(ContainSubstring(`filename=web-attachment.txt`))
		Expect(downloaded).To(Equal(attachmentData))
		sendSessionRequest(connection, sessionruntime.ClientRequest{
			Type:          "message",
			Text:          "attachment-check",
			AttachmentIDs: []string{attachment.ID},
		})
		message := waitForSessionEvent(connection, func(event sessionruntime.Event) bool {
			return event.Type == sessionruntime.EventUserMessage && event.Text == "attachment-check"
		})
		Expect(message.Attachments).To(Equal([]sessionruntime.Attachment{attachment}))
		waitForSessionEvent(connection, func(event sessionruntime.Event) bool {
			return event.Type == sessionruntime.EventAssistantDelta && event.Text == "attachment: web attachment persisted across recovery"
		})
		waitForTurnCompletion(connection, "completed")

		sendSessionRequest(connection, sessionruntime.ClientRequest{Type: "message", Text: "read-state"})
		reply := waitForSessionEvent(connection, func(event sessionruntime.Event) bool {
			return event.Type == sessionruntime.EventAssistantDelta && event.Text == "turn 10: state preserved"
		})
		waitForTurnCompletion(connection, "completed")

		suggestion := waitForSessionEvent(connection, func(event sessionruntime.Event) bool {
			return event.Type == sessionruntime.EventPromptSuggestion
		})
		Expect(suggestion.Text).To(Equal("Check the preserved workspace"))
		Expect(suggestion.TurnID).To(Equal(reply.TurnID))

		By("suspending and resuming the Session with its persisted workspace")
		preservedClaim, err := f.Clientset.CoreV1().PersistentVolumeClaims(f.Namespace).Get(context.TODO(), oldClaimName, metav1.GetOptions{})
		Expect(err).NotTo(HaveOccurred())
		_ = connection.Close()
		updateSessionSuspend(f, f.Namespace, sessionName, true)
		suspended := waitForSessionPhase(f, f.Namespace, sessionName, kelos.SessionPhaseSuspended)
		Expect(suspended.Status.PodName).To(BeEmpty())
		Expect(suspended.Status.PodUID).To(BeEmpty())
		waitForPodDeletion(f, f.Namespace, replacement.Name)
		currentClaim, err := f.Clientset.CoreV1().PersistentVolumeClaims(f.Namespace).Get(context.TODO(), oldClaimName, metav1.GetOptions{})
		Expect(err).NotTo(HaveOccurred())
		Expect(currentClaim.UID).To(Equal(preservedClaim.UID))

		updateSessionSuspend(f, f.Namespace, sessionName, false)
		resumed := waitForSessionPodReplacement(f, f.Namespace, sessionName, replacement.UID)
		resumedPod, err := f.Clientset.CoreV1().Pods(f.Namespace).Get(context.TODO(), resumed.Status.PodName, metav1.GetOptions{})
		Expect(err).NotTo(HaveOccurred())
		Expect(sessionWorkspaceClaimName(resumedPod)).To(Equal(oldClaimName))
		currentClaim, err = f.Clientset.CoreV1().PersistentVolumeClaims(f.Namespace).Get(context.TODO(), oldClaimName, metav1.GetOptions{})
		Expect(err).NotTo(HaveOccurred())
		Expect(currentClaim.UID).To(Equal(preservedClaim.UID))

		connection = connectSessionWebSocket(webClient, baseURL, f.Namespace, sessionName)
		sendSessionRequest(connection, sessionruntime.ClientRequest{Type: "subscribe"})
		seenAttachment := false
		for {
			event := readSessionEvent(connection)
			seenAttachment = seenAttachment || (event.Type == sessionruntime.EventUserMessage && len(event.Attachments) == 1 && event.Attachments[0] == attachment)
			if event.Type == sessionruntime.EventHistoryEnd {
				break
			}
		}
		Expect(seenAttachment).To(BeTrue())
		restoredSuggestion := waitForSessionEvent(connection, func(event sessionruntime.Event) bool {
			return event.Type == sessionruntime.EventPromptSuggestion
		})
		Expect(restoredSuggestion).To(Equal(suggestion))
		sendSessionRequest(connection, sessionruntime.ClientRequest{Type: "message", Text: "read-state"})
		waitForSessionEvent(connection, func(event sessionruntime.Event) bool {
			return event.Type == sessionruntime.EventAssistantDelta && event.Text == "turn 11: state preserved"
		})
		waitForTurnCompletion(connection, "completed")

		By("resetting the Session and deleting its persisted workspace")
		_ = connection.Close()
		resetSessionThroughWeb(webClient, baseURL, f.Namespace, sessionName)

		reset := waitForSessionPodReplacement(f, f.Namespace, sessionName, resumedPod.UID)
		Eventually(func(g Gomega) {
			current, err := f.KelosClientset.ApiV1alpha2().Sessions(f.Namespace).Get(context.TODO(), sessionName, metav1.GetOptions{})
			g.Expect(err).NotTo(HaveOccurred())
			g.Expect(current.Annotations).NotTo(HaveKey(sessionreset.RequestAnnotation))
			g.Expect(current.Annotations).NotTo(HaveKey(sessionreset.StateAnnotation))
		}, 3*time.Minute, time.Second).Should(Succeed())
		resetPod, err := f.Clientset.CoreV1().Pods(f.Namespace).Get(context.TODO(), reset.Status.PodName, metav1.GetOptions{})
		Expect(err).NotTo(HaveOccurred())
		Expect(resetPod.UID).NotTo(Equal(resumedPod.UID))
		Expect(sessionWorkspaceClaimName(resetPod)).To(Equal(oldClaimName))
		resetClaim, err := f.Clientset.CoreV1().PersistentVolumeClaims(f.Namespace).Get(context.TODO(), oldClaimName, metav1.GetOptions{})
		Expect(err).NotTo(HaveOccurred())
		Expect(resetClaim.UID).NotTo(Equal(preservedClaim.UID))

		connection = connectSessionWebSocket(webClient, baseURL, f.Namespace, sessionName)
		sendSessionRequest(connection, sessionruntime.ClientRequest{Type: "subscribe"})
		waitForSessionHistory(connection)
		sendSessionRequest(connection, sessionruntime.ClientRequest{Type: "message", Text: "read-state"})
		waitForSessionEvent(connection, func(event sessionruntime.Event) bool {
			return event.Type == sessionruntime.EventAssistantDelta && event.Text == "turn 1: state missing"
		})
		waitForTurnCompletion(connection, "completed")
		status, _, _ = downloadSessionAttachment(webClient, baseURL, f.Namespace, sessionName, attachment.ID)
		Expect(status).To(Equal(http.StatusNotFound))

		By("submitting an attachment through the terminal client")
		terminalAttachmentPath := filepath.Join(GinkgoT().TempDir(), "terminal-attachment.txt")
		Expect(os.WriteFile(terminalAttachmentPath, []byte("terminal attachment contents\n"), 0o600)).To(Succeed())
		runTerminalAttachmentTurn(f.Namespace, sessionName, terminalAttachmentPath, "attachment-check", ContainSubstring("agent › attachment: terminal attachment contents"))

		By("receiving a background follow-up without another user message")
		sendSessionRequest(connection, sessionruntime.ClientRequest{Type: "message", Text: "background"})
		waitForSessionEvent(connection, func(event sessionruntime.Event) bool {
			return event.Type == sessionruntime.EventAssistantDelta && event.Text == "Background task started"
		})
		waitForTurnCompletion(connection, "completed")
		followup := waitForSessionEvent(connection, func(event sessionruntime.Event) bool {
			return event.Type == sessionruntime.EventAssistantDelta && event.Text == "Background task finished without another prompt"
		})
		Expect(followup.TurnID).NotTo(BeEmpty())
		waitForTurnCompletion(connection, "completed")

		By("replaying the background follow-up after reconnecting")
		Expect(connection.Close()).To(Succeed())
		connection = connectSessionWebSocket(webClient, baseURL, f.Namespace, sessionName)
		sendSessionRequest(connection, sessionruntime.ClientRequest{
			Type: "subscribe", HistoryBounds: true,
			HistoryItems: sessionruntime.DefaultHistoryItemLimit, HistoryBytes: sessionruntime.DefaultHistoryByteLimit,
		})
		var replayed []string
		var backgroundTasks *int
		for event := readSessionEvent(connection); event.Type != sessionruntime.EventHistoryEnd; event = readSessionEvent(connection) {
			if event.Type == sessionruntime.EventAssistantMessage {
				replayed = append(replayed, event.Text)
			}
			if event.Type == sessionruntime.EventRuntimeStatus && event.Runtime != nil {
				backgroundTasks = event.Runtime.BackgroundTasks
			}
		}
		Expect(replayed).To(ContainElement(followup.Text))
		Expect(backgroundTasks).To(HaveValue(Equal(0)))

		By("sending a literal prompt through the Console from the CLI")
		tokenFile := filepath.Join(GinkgoT().TempDir(), "console-token")
		Expect(os.WriteFile(tokenFile, []byte(token), 0o600)).To(Succeed())
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		send := exec.CommandContext(ctx, framework.KelosBin(), "session", "send", sessionName, "!echo hello",
			"-n", f.Namespace, "--console-url", baseURL, "--token-file", tokenFile)
		output, err := send.CombinedOutput()
		Expect(err).NotTo(HaveOccurred(), "session send output: %s", output)
		sent := waitForSessionEvent(connection, func(event sessionruntime.Event) bool {
			return event.Type == sessionruntime.EventUserMessage
		})
		Expect(sent.Text).To(Equal("[Message from console]\n!echo hello"))
		Expect(sent.SessionCommand).To(BeFalse())
		Expect(sent.RequestID).NotTo(BeEmpty())
		Expect(string(output)).To(ContainSubstring("accepted message " + sent.RequestID))
		waitForSessionEvent(connection, func(event sessionruntime.Event) bool {
			return event.Type == sessionruntime.EventAssistantDelta && strings.HasSuffix(event.Text, sent.Text)
		})
		waitForTurnCompletion(connection, "completed")

		By("deleting the Session and its StatefulSet-backed Pod")
		Expect(f.KelosClientset.ApiV1alpha2().Sessions(f.Namespace).Delete(context.TODO(), sessionName, metav1.DeleteOptions{})).To(Succeed())
		waitForPodDeletion(f, f.Namespace, pod.Name)
		waitForPVCDeletion(f, f.Namespace, oldClaimName)
	})

	It("waits for active work before applying mutable Session runtime configuration", func() {
		token := os.Getenv(sessionWebTokenEnv)
		if token == "" {
			Skip(sessionWebTokenEnv + " not set")
		}

		const (
			sessionName          = "runtime-drain"
			credentialSecretName = sessionName + "-credentials"
			runtimeVersionLabel  = "app.kubernetes.io/version"
			updatedModel         = "e2e-updated-model"
			updatedVersion       = "e2e-updated-version"
			serviceAccountName   = sessionName + "-identity"
		)
		_, err := f.Clientset.CoreV1().ServiceAccounts(f.Namespace).Create(context.TODO(), &corev1.ServiceAccount{
			ObjectMeta: metav1.ObjectMeta{Name: serviceAccountName},
		}, metav1.CreateOptions{})
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(func() {
			_ = f.Clientset.CoreV1().ServiceAccounts(f.Namespace).Delete(context.TODO(), serviceAccountName, metav1.DeleteOptions{})
		})
		configMapName := sessionName + "-provider"
		mode := int32(0555)
		_, err = f.Clientset.CoreV1().ConfigMaps(f.Namespace).Create(context.TODO(), &corev1.ConfigMap{
			ObjectMeta: metav1.ObjectMeta{Name: configMapName, Namespace: f.Namespace},
			Data:       map[string]string{"claude": fakeClaude},
		}, metav1.CreateOptions{})
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(func() {
			_ = f.Clientset.CoreV1().ConfigMaps(f.Namespace).Delete(context.TODO(), configMapName, metav1.DeleteOptions{})
		})
		_, err = f.Clientset.CoreV1().Secrets(f.Namespace).Create(context.TODO(), &corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{Name: credentialSecretName, Namespace: f.Namespace},
			StringData: map[string]string{"ANTHROPIC_API_KEY": "e2e-api-key"},
		}, metav1.CreateOptions{})
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(func() {
			_ = f.Clientset.CoreV1().Secrets(f.Namespace).Delete(context.TODO(), credentialSecretName, metav1.DeleteOptions{})
		})
		configs := f.KelosClientset.ApiV1alpha2().AgentConfigs(f.Namespace)
		config, err := configs.Create(context.TODO(), &kelos.AgentConfig{
			ObjectMeta: metav1.ObjectMeta{Name: sessionName + "-instructions"},
			Spec:       kelos.AgentConfigSpec{AgentsMD: "Include a test plan."},
		}, metav1.CreateOptions{})
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(func() {
			_ = configs.Delete(context.TODO(), config.Name, metav1.DeleteOptions{})
		})

		createSession(f, &kelos.Session{
			ObjectMeta: metav1.ObjectMeta{Name: sessionName},
			Spec: kelos.SessionSpec{
				Worker:              fakeProviderWorker(configMapName, mode),
				VolumeClaimTemplate: sessionTestVolumeClaimTemplate(),
			},
		})
		DeferCleanup(func() {
			_ = f.KelosClientset.ApiV1alpha2().Sessions(f.Namespace).Delete(context.TODO(), sessionName, metav1.DeleteOptions{})
		})
		DeferCleanup(func() {
			if CurrentSpecReport().Failed() {
				collectSessionDebugInfo(f, f.Namespace, sessionName)
			}
		})

		current := waitForSessionPhase(f, f.Namespace, sessionName, kelos.SessionPhaseReady)
		podUID := current.Status.PodUID
		pod, err := f.Clientset.CoreV1().Pods(f.Namespace).Get(context.TODO(), current.Status.PodName, metav1.GetOptions{})
		Expect(err).NotTo(HaveOccurred())
		controllerRef := metav1.GetControllerOf(pod)
		Expect(controllerRef).NotTo(BeNil())
		statefulSet, err := f.Clientset.AppsV1().StatefulSets(f.Namespace).Get(context.TODO(), controllerRef.Name, metav1.GetOptions{})
		Expect(err).NotTo(HaveOccurred())
		originalRuntimeImage := sessionRuntimeImage(statefulSet)
		Expect(originalRuntimeImage).NotTo(BeEmpty())
		Expect(statefulSet.Status.UpdateRevision).NotTo(BeEmpty())
		originalRevision := statefulSet.Status.UpdateRevision
		Expect(pod.Labels).To(HaveKeyWithValue(appsv1.StatefulSetRevisionLabel, originalRevision))
		claimName := sessionWorkspaceClaimName(pod)
		Expect(claimName).NotTo(BeEmpty())
		Expect(statefulSet.Spec.UpdateStrategy.Type).To(Equal(appsv1.OnDeleteStatefulSetStrategyType))
		Expect(statefulSet.Spec.UpdateStrategy.RollingUpdate).To(BeNil())

		baseURL := startConsoleServerPortForward()
		webClient := loginSessionWeb(baseURL, token)
		connection := connectSessionWebSocket(webClient, baseURL, f.Namespace, sessionName)
		DeferCleanup(func() { _ = connection.Close() })
		sendSessionRequest(connection, sessionruntime.ClientRequest{Type: "subscribe"})
		waitForSessionHistory(connection)

		By("holding a turn open at a user-input request")
		sendSessionRequest(connection, sessionruntime.ClientRequest{Type: "message", Text: "question"})
		input := waitForSessionEvent(connection, func(event sessionruntime.Event) bool {
			return event.Type == sessionruntime.EventInputRequested
		})
		Expect(input.Questions).To(HaveLen(1))

		By("updating the Session AgentConfig references, credentials, model, and Pod overrides")
		Eventually(func() error {
			currentSession, getErr := f.KelosClientset.ApiV1alpha2().Sessions(f.Namespace).Get(context.TODO(), sessionName, metav1.GetOptions{})
			if getErr != nil {
				return getErr
			}
			currentSession.Spec.Worker.Credentials = &kelos.Credentials{
				Type:      kelos.CredentialTypeAPIKey,
				SecretRef: &kelos.SecretReference{Name: credentialSecretName},
			}
			currentSession.Spec.Worker.Model = updatedModel
			currentSession.Spec.Worker.AgentConfigRefs = []kelos.AgentConfigReference{{Name: config.Name}}
			currentSession.Spec.Worker.PodOverrides.ServiceAccountName = serviceAccountName
			if currentSession.Spec.Worker.PodOverrides.Labels == nil {
				currentSession.Spec.Worker.PodOverrides.Labels = map[string]string{}
			}
			currentSession.Spec.Worker.PodOverrides.Labels[runtimeVersionLabel] = updatedVersion
			_, updateErr := f.KelosClientset.ApiV1alpha2().Sessions(f.Namespace).Update(context.TODO(), currentSession, metav1.UpdateOptions{})
			return updateErr
		}, time.Minute, time.Second).Should(Succeed())

		By("observing the runtime drain while the current Pod stays in place")
		Eventually(func(g Gomega) {
			currentStatefulSet, getErr := f.Clientset.AppsV1().StatefulSets(f.Namespace).Get(context.TODO(), statefulSet.Name, metav1.GetOptions{})
			g.Expect(getErr).NotTo(HaveOccurred())
			g.Expect(currentStatefulSet.Status.ObservedGeneration).To(Equal(currentStatefulSet.Generation))
			g.Expect(currentStatefulSet.Status.UpdateRevision).NotTo(Equal(originalRevision))
			g.Expect(currentStatefulSet.Labels).To(HaveKeyWithValue(runtimeVersionLabel, updatedVersion))
			g.Expect(currentStatefulSet.Spec.Template.Labels).To(HaveKeyWithValue(runtimeVersionLabel, updatedVersion))
			session, getErr := f.KelosClientset.ApiV1alpha2().Sessions(f.Namespace).Get(context.TODO(), sessionName, metav1.GetOptions{})
			g.Expect(getErr).NotTo(HaveOccurred())
			report, decodeErr := sessionupdate.DecodeReport(session.Annotations[sessionupdate.ReportAnnotation])
			g.Expect(decodeErr).NotTo(HaveOccurred())
			g.Expect(report.PodUID).To(Equal(podUID))
			g.Expect(report.Phase).To(Equal(sessionupdate.PhaseDraining))
			binding, getErr := f.Clientset.RbacV1().RoleBindings(f.Namespace).Get(context.TODO(), pod.Spec.ServiceAccountName, metav1.GetOptions{})
			g.Expect(getErr).NotTo(HaveOccurred())
			g.Expect(binding.Subjects).To(ConsistOf(
				rbacv1.Subject{Kind: rbacv1.ServiceAccountKind, Namespace: f.Namespace, Name: pod.Spec.ServiceAccountName},
				rbacv1.Subject{Kind: rbacv1.ServiceAccountKind, Namespace: f.Namespace, Name: serviceAccountName},
			))
		}, time.Minute, 200*time.Millisecond).Should(Succeed())
		Consistently(func() bool {
			currentStatefulSet, getErr := f.Clientset.AppsV1().StatefulSets(f.Namespace).Get(context.TODO(), statefulSet.Name, metav1.GetOptions{})
			if getErr != nil {
				return false
			}
			currentPod, getErr := f.Clientset.CoreV1().Pods(f.Namespace).Get(context.TODO(), pod.Name, metav1.GetOptions{})
			if getErr != nil {
				return false
			}
			session, getErr := f.KelosClientset.ApiV1alpha2().Sessions(f.Namespace).Get(context.TODO(), sessionName, metav1.GetOptions{})
			return getErr == nil &&
				sessionRuntimeImage(currentStatefulSet) == originalRuntimeImage &&
				currentStatefulSet.Labels[runtimeVersionLabel] == updatedVersion &&
				currentStatefulSet.Spec.Template.Labels[runtimeVersionLabel] == updatedVersion &&
				currentStatefulSet.Spec.UpdateStrategy.Type == appsv1.OnDeleteStatefulSetStrategyType &&
				currentPod.UID == podUID && podSessionRuntimeImage(currentPod) == originalRuntimeImage &&
				currentPod.Labels[appsv1.StatefulSetRevisionLabel] == originalRevision &&
				currentPod.Labels[runtimeVersionLabel] == "" &&
				session.Status.PodUID == podUID
		}, 5*time.Second, 200*time.Millisecond).Should(BeTrue())

		By("answering the input and allowing the drained runtime update to proceed")
		sendSessionRequest(connection, sessionruntime.ClientRequest{
			Type:    "input",
			InputID: input.InputID,
			Answers: map[string][]string{input.Questions[0].ID: {"PostgreSQL"}},
		})
		Eventually(func(g Gomega) {
			currentStatefulSet, getErr := f.Clientset.AppsV1().StatefulSets(f.Namespace).Get(context.TODO(), statefulSet.Name, metav1.GetOptions{})
			g.Expect(getErr).NotTo(HaveOccurred())
			g.Expect(sessionRuntimeImage(currentStatefulSet)).To(Equal(originalRuntimeImage))
			g.Expect(currentStatefulSet.Spec.UpdateStrategy.Type).To(Equal(appsv1.OnDeleteStatefulSetStrategyType))
			session, getErr := f.KelosClientset.ApiV1alpha2().Sessions(f.Namespace).Get(context.TODO(), sessionName, metav1.GetOptions{})
			g.Expect(getErr).NotTo(HaveOccurred())
			g.Expect(session.Status.Phase).To(Equal(kelos.SessionPhaseReady))
			g.Expect(session.UID).To(Equal(current.UID))
			g.Expect(session.Status.PodUID).NotTo(Equal(podUID))
			currentPod, getErr := f.Clientset.CoreV1().Pods(f.Namespace).Get(context.TODO(), session.Status.PodName, metav1.GetOptions{})
			g.Expect(getErr).NotTo(HaveOccurred())
			g.Expect(currentPod.UID).To(Equal(session.Status.PodUID))
			g.Expect(sessionWorkspaceClaimName(currentPod)).To(Equal(claimName))
			g.Expect(currentPod.Spec.ServiceAccountName).To(Equal(serviceAccountName))
			binding, getErr := f.Clientset.RbacV1().RoleBindings(f.Namespace).Get(context.TODO(), pod.Spec.ServiceAccountName, metav1.GetOptions{})
			g.Expect(getErr).NotTo(HaveOccurred())
			g.Expect(binding.Subjects).To(Equal([]rbacv1.Subject{{
				Kind: rbacv1.ServiceAccountKind, Namespace: f.Namespace, Name: serviceAccountName,
			}}))
			g.Expect(podSessionRuntimeImage(currentPod)).To(Equal(originalRuntimeImage))
			g.Expect(currentPod.Labels).To(HaveKeyWithValue(runtimeVersionLabel, updatedVersion))
			g.Expect(currentPod.Labels).To(HaveKeyWithValue(appsv1.StatefulSetRevisionLabel, currentStatefulSet.Status.UpdateRevision))
			agentContainer := containerByName(currentPod.Spec.Containers, kelos.AgentContainerName)
			g.Expect(agentContainer).NotTo(BeNil())
			modelEnv, found := envVarByName(agentContainer.Env, "KELOS_MODEL")
			g.Expect(found).To(BeTrue())
			g.Expect(modelEnv.Value).To(Equal(updatedModel))
			g.Expect(agentContainer.Env).To(ContainElement(corev1.EnvVar{Name: "KELOS_AGENTS_MD", Value: config.Spec.AgentsMD}))
			credentialEnv, found := envVarByName(agentContainer.Env, "ANTHROPIC_API_KEY")
			g.Expect(found).To(BeTrue())
			g.Expect(credentialEnv.ValueFrom).NotTo(BeNil())
			g.Expect(credentialEnv.ValueFrom.SecretKeyRef).NotTo(BeNil())
			g.Expect(credentialEnv.ValueFrom.SecretKeyRef.Name).To(Equal(credentialSecretName))
			g.Expect(credentialEnv.ValueFrom.SecretKeyRef.Key).To(Equal("ANTHROPIC_API_KEY"))
			g.Expect(session.Annotations).NotTo(HaveKey(sessionupdate.RequestAnnotation))
			g.Expect(session.Annotations).NotTo(HaveKey(sessionupdate.ReportAnnotation))
			g.Expect(session.Annotations).NotTo(HaveKey(sessionupdate.ForceUpdateAnnotation))
		}, 2*time.Minute, time.Second).Should(Succeed())

		By("replaying the completed turn from the replacement Pod")
		resumed := connectSessionWebSocket(webClient, baseURL, f.Namespace, sessionName)
		DeferCleanup(func() { _ = resumed.Close() })
		sendSessionRequest(resumed, sessionruntime.ClientRequest{Type: "subscribe"})
		completion := waitForSessionEvent(resumed, func(event sessionruntime.Event) bool {
			return event.Type == sessionruntime.EventTurnCompleted || event.Type == sessionruntime.EventHistoryEnd
		})
		Expect(completion.Type).To(Equal(sessionruntime.EventTurnCompleted))
		Expect(completion.TurnID).To(Equal(input.TurnID))
		Expect(completion.Status).To(Equal("completed"))
	})

	It("round-trips initial branch and initial prompt through Session web creation", func() {
		token := os.Getenv(sessionWebTokenEnv)
		if token == "" {
			Skip(sessionWebTokenEnv + " not set")
		}

		workspaceName := "web-options-workspace"
		_, err := f.KelosClientset.ApiV1alpha2().Workspaces(f.Namespace).Create(context.TODO(), &kelos.Workspace{
			ObjectMeta: metav1.ObjectMeta{Name: workspaceName, Namespace: f.Namespace},
			Spec: kelos.WorkspaceSpec{
				Repo: "https://github.com/kelos-dev/kelos.git",
				Ref:  "main",
			},
		}, metav1.CreateOptions{})
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(func() {
			_ = f.KelosClientset.ApiV1alpha2().Workspaces(f.Namespace).Delete(context.TODO(), workspaceName, metav1.DeleteOptions{})
		})

		baseURL := startConsoleServerPortForward()
		webClient := loginSessionWeb(baseURL, token)
		initialBranch := "feature/web-options"
		initialPrompt := "Investigate issue #42 interactively\nand summarize the next steps."
		sourceName := "web-options-source"
		createSessionThroughWeb(webClient, baseURL, map[string]any{
			"name":      sourceName,
			"namespace": f.Namespace,
			"worker": kelos.WorkerSpec{
				Type:         "codex",
				Credentials:  &kelos.Credentials{Type: kelos.CredentialTypeNone},
				WorkspaceRef: &kelos.WorkspaceReference{Name: workspaceName},
			},
			"initialBranch": initialBranch,
			"initialPrompt": initialPrompt,
		})
		DeferCleanup(func() {
			_ = f.KelosClientset.ApiV1alpha2().Sessions(f.Namespace).Delete(context.TODO(), sourceName, metav1.DeleteOptions{})
		})

		Eventually(func(g Gomega) {
			session, err := f.KelosClientset.ApiV1alpha2().Sessions(f.Namespace).Get(context.TODO(), sourceName, metav1.GetOptions{})
			g.Expect(err).NotTo(HaveOccurred())
			g.Expect(session.Spec.InitialBranch).To(Equal(initialBranch))
			g.Expect(session.Spec.InitialPrompt).To(Equal(initialPrompt))
		}, 30*time.Second, 200*time.Millisecond).Should(Succeed())

		response, err := webClient.Get(baseURL + "/api/sessions/" + url.PathEscape(f.Namespace) + "/" + url.PathEscape(sourceName))
		Expect(err).NotTo(HaveOccurred())
		defer response.Body.Close()
		Expect(response.StatusCode).To(Equal(http.StatusOK))
		var source struct {
			Manifest struct {
				Spec kelos.SessionSpec `json:"spec"`
			} `json:"manifest"`
		}
		Expect(json.NewDecoder(response.Body).Decode(&source)).To(Succeed())
		Expect(source.Manifest.Spec.InitialBranch).To(Equal(initialBranch))
		Expect(source.Manifest.Spec.InitialPrompt).To(Equal(initialPrompt))

		copyName := "web-options-copy"
		createSessionThroughWeb(webClient, baseURL, map[string]any{
			"name":          copyName,
			"namespace":     f.Namespace,
			"worker":        source.Manifest.Spec.Worker,
			"initialBranch": source.Manifest.Spec.InitialBranch,
			"initialPrompt": source.Manifest.Spec.InitialPrompt,
		})
		DeferCleanup(func() {
			_ = f.KelosClientset.ApiV1alpha2().Sessions(f.Namespace).Delete(context.TODO(), copyName, metav1.DeleteOptions{})
		})

		Eventually(func(g Gomega) {
			session, err := f.KelosClientset.ApiV1alpha2().Sessions(f.Namespace).Get(context.TODO(), copyName, metav1.GetOptions{})
			g.Expect(err).NotTo(HaveOccurred())
			g.Expect(session.Spec.InitialBranch).To(Equal(initialBranch))
			g.Expect(session.Spec.InitialPrompt).To(Equal(initialPrompt))
		}, 30*time.Second, 200*time.Millisecond).Should(Succeed())
	})

	DescribeTable("runs a conversation through terminal chat", func(provider, executable, model string, env []corev1.EnvVar) {
		sessionName := provider + "-session"
		configMapName := sessionName + "-provider"
		mode := int32(0555)
		_, err := f.Clientset.CoreV1().ConfigMaps(f.Namespace).Create(context.TODO(), &corev1.ConfigMap{
			ObjectMeta: metav1.ObjectMeta{Name: configMapName, Namespace: f.Namespace},
			Data:       map[string]string{provider: executable},
		}, metav1.CreateOptions{})
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(func() {
			_ = f.Clientset.CoreV1().ConfigMaps(f.Namespace).Delete(context.TODO(), configMapName, metav1.DeleteOptions{})
		})

		createSession(f, &kelos.Session{
			ObjectMeta: metav1.ObjectMeta{Name: sessionName},
			Spec: kelos.SessionSpec{Worker: kelos.WorkerSpec{
				Type:        provider,
				Model:       model,
				Credentials: &kelos.Credentials{Type: kelos.CredentialTypeNone},
				PodOverrides: &kelos.PodOverrides{
					Env: append(env, corev1.EnvVar{
						Name:  "PATH",
						Value: "/workspace/fake-bin:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin",
					}),
					Volumes: []corev1.Volume{{
						Name: "fake-provider",
						VolumeSource: corev1.VolumeSource{ConfigMap: &corev1.ConfigMapVolumeSource{
							LocalObjectReference: corev1.LocalObjectReference{Name: configMapName},
							DefaultMode:          &mode,
						}},
					}},
					VolumeMounts: []corev1.VolumeMount{{
						Name:      "fake-provider",
						MountPath: "/workspace/fake-bin",
						ReadOnly:  true,
					}},
				},
			}},
		})
		DeferCleanup(func() {
			_ = f.KelosClientset.ApiV1alpha2().Sessions(f.Namespace).Delete(context.TODO(), sessionName, metav1.DeleteOptions{})
		})
		DeferCleanup(func() {
			if CurrentSpecReport().Failed() {
				collectSessionDebugInfo(f, f.Namespace, sessionName)
			}
		})

		current := waitForSessionPhase(f, f.Namespace, sessionName, kelos.SessionPhaseReady)
		runTerminalTurn(f.Namespace, sessionName, "hello", ContainSubstring("agent › "+provider+": hello"))
		Expect(f.KelosClientset.ApiV1alpha2().Sessions(f.Namespace).Delete(context.TODO(), sessionName, metav1.DeleteOptions{})).To(Succeed())
		waitForPodDeletion(f, f.Namespace, current.Status.PodName)
	},
		Entry("OpenCode", "opencode", fakeOpenCode, "", []corev1.EnvVar{}),
		Entry("GitHub Copilot", "copilot", copilotLocal, "testmodel", []corev1.EnvVar{{Name: "COPILOT_GITHUB_TOKEN", Value: "test-token"}}),
	)

	It("publishes and clears workspace status", func() {
		const branch = "agent/session-status"
		pullRequest := &kelos.SessionPullRequest{
			URL:   "https://github.com/kelos-dev/kelos/pull/42",
			State: kelos.SessionPullRequestStateOpen,
			Checks: &kelos.SessionPullRequestChecks{
				State:     kelos.SessionPullRequestChecksStatePending,
				Completed: 2,
				Total:     3,
			},
		}
		sessionName := "workspace-status"
		configMapName := sessionName + "-provider"
		mode := int32(0555)
		_, err := f.Clientset.CoreV1().ConfigMaps(f.Namespace).Create(context.TODO(), &corev1.ConfigMap{
			ObjectMeta: metav1.ObjectMeta{Name: configMapName, Namespace: f.Namespace},
			Data: map[string]string{
				"claude": fakeClaude,
				"gh":     fakeGitHubCLI,
			},
		}, metav1.CreateOptions{})
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(func() {
			_ = f.Clientset.CoreV1().ConfigMaps(f.Namespace).Delete(context.TODO(), configMapName, metav1.DeleteOptions{})
		})

		createSession(f, &kelos.Session{
			ObjectMeta: metav1.ObjectMeta{Name: sessionName},
			Spec: kelos.SessionSpec{Worker: kelos.WorkerSpec{
				Type:        "claude-code",
				Credentials: &kelos.Credentials{Type: kelos.CredentialTypeNone},
				PodOverrides: &kelos.PodOverrides{
					Env: []corev1.EnvVar{{
						Name:  "PATH",
						Value: "/workspace/fake-bin:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin",
					}},
					Volumes: []corev1.Volume{{
						Name: "fake-provider",
						VolumeSource: corev1.VolumeSource{ConfigMap: &corev1.ConfigMapVolumeSource{
							LocalObjectReference: corev1.LocalObjectReference{Name: configMapName},
							DefaultMode:          &mode,
						}},
					}},
					VolumeMounts: []corev1.VolumeMount{{
						Name:      "fake-provider",
						MountPath: "/workspace/fake-bin",
						ReadOnly:  true,
					}},
				},
			}},
		})
		DeferCleanup(func() {
			_ = f.KelosClientset.ApiV1alpha2().Sessions(f.Namespace).Delete(context.TODO(), sessionName, metav1.DeleteOptions{})
		})
		DeferCleanup(func() {
			if CurrentSpecReport().Failed() {
				collectSessionDebugInfo(f, f.Namespace, sessionName)
			}
		})

		waitForSessionPhase(f, f.Namespace, sessionName, kelos.SessionPhaseReady)
		waitForSessionActivity(f, f.Namespace, sessionName, metav1.ConditionFalse)
		waitForSessionWorkspaceStatus(f, f.Namespace, sessionName, "", nil)

		By("publishing the current branch and pull request")
		runTerminalTurn(f.Namespace, sessionName, "create-git-workspace", ContainSubstring("agent › turn 1: git workspace created"))
		waitForSessionActivity(f, f.Namespace, sessionName, metav1.ConditionFalse)
		waitForSessionWorkspaceStatus(f, f.Namespace, sessionName, branch, pullRequest)

		By("clearing workspace status when the repository is removed")
		runTerminalTurn(f.Namespace, sessionName, "remove-git-workspace", ContainSubstring("agent › turn 2: git workspace removed"))
		waitForSessionWorkspaceStatus(f, f.Namespace, sessionName, "", nil)
	})

	It("reaps an idle Session and its workspace after the idle delete policy elapses", func() {
		const sessionName = "idle-reap"
		const idleTTL = 30 * time.Second
		configMapName := sessionName + "-provider"
		mode := int32(0555)
		_, err := f.Clientset.CoreV1().ConfigMaps(f.Namespace).Create(context.TODO(), &corev1.ConfigMap{
			ObjectMeta: metav1.ObjectMeta{Name: configMapName, Namespace: f.Namespace},
			Data:       map[string]string{"claude": fakeClaude},
		}, metav1.CreateOptions{})
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(func() {
			_ = f.Clientset.CoreV1().ConfigMaps(f.Namespace).Delete(context.TODO(), configMapName, metav1.DeleteOptions{})
		})

		createSession(f, &kelos.Session{
			ObjectMeta: metav1.ObjectMeta{Name: sessionName},
			Spec: kelos.SessionSpec{
				Worker:              fakeProviderWorker(configMapName, mode),
				IdlePolicy:          &kelos.SessionIdlePolicy{DeleteAfterSeconds: ptr.To(int32(idleTTL / time.Second))},
				VolumeClaimTemplate: sessionTestVolumeClaimTemplate(),
			},
		})
		DeferCleanup(func() {
			_ = f.KelosClientset.ApiV1alpha2().Sessions(f.Namespace).Delete(context.TODO(), sessionName, metav1.DeleteOptions{})
		})
		DeferCleanup(func() {
			if CurrentSpecReport().Failed() {
				collectSessionDebugInfo(f, f.Namespace, sessionName)
			}
		})

		current := waitForSessionPhase(f, f.Namespace, sessionName, kelos.SessionPhaseReady)
		Expect(current.Status.PodUID).NotTo(BeEmpty())
		pod, err := f.Clientset.CoreV1().Pods(f.Namespace).Get(context.TODO(), current.Status.PodName, metav1.GetOptions{})
		Expect(err).NotTo(HaveOccurred())
		claimName := sessionWorkspaceClaimName(pod)
		Expect(claimName).NotTo(BeEmpty())

		By("waiting for the runtime to report the Session idle")
		waitForSessionActivity(f, f.Namespace, sessionName, metav1.ConditionFalse)

		By("reaping the Session once it has been idle for the policy duration")
		waitForSessionDeletion(f, f.Namespace, sessionName)
		waitForPodDeletion(f, f.Namespace, current.Status.PodName)
		waitForPVCDeletion(f, f.Namespace, claimName)
	})

	It("suspends and resumes a Session after the idle suspend policy elapses", func() {
		const sessionName = "idle-suspend"
		const idleTTL = 30 * time.Second
		configMapName := sessionName + "-provider"
		mode := int32(0555)
		_, err := f.Clientset.CoreV1().ConfigMaps(f.Namespace).Create(context.TODO(), &corev1.ConfigMap{
			ObjectMeta: metav1.ObjectMeta{Name: configMapName, Namespace: f.Namespace},
			Data:       map[string]string{"claude": fakeClaude},
		}, metav1.CreateOptions{})
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(func() {
			_ = f.Clientset.CoreV1().ConfigMaps(f.Namespace).Delete(context.TODO(), configMapName, metav1.DeleteOptions{})
		})

		createSession(f, &kelos.Session{
			ObjectMeta: metav1.ObjectMeta{Name: sessionName},
			Spec: kelos.SessionSpec{
				Worker:              fakeProviderWorker(configMapName, mode),
				IdlePolicy:          &kelos.SessionIdlePolicy{SuspendAfterSeconds: ptr.To(int32(idleTTL / time.Second))},
				VolumeClaimTemplate: sessionTestVolumeClaimTemplate(),
			},
		})
		DeferCleanup(func() {
			_ = f.KelosClientset.ApiV1alpha2().Sessions(f.Namespace).Delete(context.TODO(), sessionName, metav1.DeleteOptions{})
		})
		DeferCleanup(func() {
			if CurrentSpecReport().Failed() {
				collectSessionDebugInfo(f, f.Namespace, sessionName)
			}
		})

		ready := waitForSessionPhase(f, f.Namespace, sessionName, kelos.SessionPhaseReady)
		pod, err := f.Clientset.CoreV1().Pods(f.Namespace).Get(context.TODO(), ready.Status.PodName, metav1.GetOptions{})
		Expect(err).NotTo(HaveOccurred())
		claimName := sessionWorkspaceClaimName(pod)
		Expect(claimName).NotTo(BeEmpty())
		waitForSessionActivity(f, f.Namespace, sessionName, metav1.ConditionFalse)

		suspended := waitForSessionPhase(f, f.Namespace, sessionName, kelos.SessionPhaseSuspended)
		Expect(ptr.Deref(suspended.Spec.Suspend, false)).To(BeFalse())
		readyCondition := apiMeta.FindStatusCondition(suspended.Status.Conditions, kelos.SessionConditionReady)
		Expect(readyCondition).NotTo(BeNil())
		Expect(readyCondition.Reason).To(Equal(sessionsuspend.IdlePolicyReason))
		waitForPodDeletion(f, f.Namespace, ready.Status.PodName)
		_, err = f.Clientset.CoreV1().PersistentVolumeClaims(f.Namespace).Get(context.TODO(), claimName, metav1.GetOptions{})
		Expect(err).NotTo(HaveOccurred())

		By("resuming the idle-suspended Session from a terminal connection")
		runTerminalTurn(f.Namespace, sessionName, "after-idle-resume", ContainSubstring("agent › turn 1: after-idle-resume"))
		_, err = f.Clientset.CoreV1().PersistentVolumeClaims(f.Namespace).Get(context.TODO(), claimName, metav1.GetOptions{})
		Expect(err).NotTo(HaveOccurred())
	})

	It("does not reap an idle-policy Session while a turn is active", func() {
		token := os.Getenv(sessionWebTokenEnv)
		if token == "" {
			Skip(sessionWebTokenEnv + " not set")
		}

		const sessionName = "idle-active"
		// A generous idle TTL relative to the time it takes to open a connection and
		// start a turn, so the Session only becomes eligible for reaping once it is
		// idle again — not during connection setup.
		const idleTTL = 30 * time.Second
		configMapName := sessionName + "-provider"
		mode := int32(0555)
		_, err := f.Clientset.CoreV1().ConfigMaps(f.Namespace).Create(context.TODO(), &corev1.ConfigMap{
			ObjectMeta: metav1.ObjectMeta{Name: configMapName, Namespace: f.Namespace},
			Data:       map[string]string{"claude": fakeClaude},
		}, metav1.CreateOptions{})
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(func() {
			_ = f.Clientset.CoreV1().ConfigMaps(f.Namespace).Delete(context.TODO(), configMapName, metav1.DeleteOptions{})
		})

		createSession(f, &kelos.Session{
			ObjectMeta: metav1.ObjectMeta{Name: sessionName},
			Spec: kelos.SessionSpec{
				Worker:     fakeProviderWorker(configMapName, mode),
				IdlePolicy: &kelos.SessionIdlePolicy{DeleteAfterSeconds: ptr.To(int32(idleTTL / time.Second))},
			},
		})
		DeferCleanup(func() {
			_ = f.KelosClientset.ApiV1alpha2().Sessions(f.Namespace).Delete(context.TODO(), sessionName, metav1.DeleteOptions{})
		})
		DeferCleanup(func() {
			if CurrentSpecReport().Failed() {
				collectSessionDebugInfo(f, f.Namespace, sessionName)
			}
		})

		waitForSessionPhase(f, f.Namespace, sessionName, kelos.SessionPhaseReady)

		By("holding a turn open at a user-input request")
		baseURL := startConsoleServerPortForward()
		connection := connectSessionWebSocket(loginSessionWeb(baseURL, token), baseURL, f.Namespace, sessionName)
		DeferCleanup(func() { _ = connection.Close() })
		sendSessionRequest(connection, sessionruntime.ClientRequest{Type: "subscribe"})
		waitForSessionHistory(connection)
		sendSessionRequest(connection, sessionruntime.ClientRequest{Type: "message", Text: "question"})
		input := waitForSessionEvent(connection, func(event sessionruntime.Event) bool {
			return event.Type == sessionruntime.EventInputRequested
		})
		Expect(input.Questions).To(HaveLen(1))
		waitForSessionActivity(f, f.Namespace, sessionName, metav1.ConditionTrue)

		By("keeping the active Session alive well past its idle delete policy")
		Consistently(func() error {
			_, err := f.KelosClientset.ApiV1alpha2().Sessions(f.Namespace).Get(context.TODO(), sessionName, metav1.GetOptions{})
			return err
		}, idleTTL+15*time.Second, time.Second).Should(Succeed(), "active Session %s/%s was reaped despite an in-flight turn", f.Namespace, sessionName)

		By("reaping the Session after the held turn completes and it goes idle")
		sendSessionRequest(connection, sessionruntime.ClientRequest{
			Type:    "input",
			InputID: input.InputID,
			Answers: map[string][]string{input.Questions[0].ID: {"PostgreSQL"}},
		})
		waitForTurnCompletion(connection, "completed")
		_ = connection.Close()
		waitForSessionActivity(f, f.Namespace, sessionName, metav1.ConditionFalse)
		waitForSessionDeletion(f, f.Namespace, sessionName)
	})
})

func describeSessionProviderTests(cfg agentTestConfig) {
	Describe(fmt.Sprintf("Session provider [%s]", cfg.AgentType), func() {
		f := framework.NewFramework(fmt.Sprintf("session-%s", cfg.AgentType))

		BeforeEach(cfg.skipIfUnavailable)

		It("starts a provider conversation and accepts a terminal turn", func() {
			f.CreateSecret(cfg.SecretName, cfg.SecretKey+"="+*cfg.SecretValue)
			createSession(f, &kelos.Session{
				ObjectMeta: metav1.ObjectMeta{Name: "provider-session"},
				Spec: kelos.SessionSpec{Worker: kelos.WorkerSpec{
					Type:  cfg.AgentType,
					Model: cfg.Model,
					Credentials: &kelos.Credentials{
						Type:      cfg.CredentialType,
						SecretRef: &kelos.SecretReference{Name: cfg.SecretName},
					},
				}},
			})
			current := waitForSessionPhase(f, f.Namespace, "provider-session", kelos.SessionPhaseReady)
			waitForSessionModel(f, f.Namespace, "provider-session", cfg.Model)
			runTerminalTurn(
				f.Namespace,
				"provider-session",
				"Reply with a short greeting to confirm the session is responsive.",
				MatchRegexp(`(?m)^agent › \S`),
			)
			Expect(f.KelosClientset.ApiV1alpha2().Sessions(f.Namespace).Delete(context.TODO(), "provider-session", metav1.DeleteOptions{})).To(Succeed())
			waitForPodDeletion(f, f.Namespace, current.Status.PodName)
		})

		It("recovers an empty conversation after Pod recreation", func() {
			const sessionName = "empty-provider-session"
			f.CreateSecret(cfg.SecretName, cfg.SecretKey+"="+*cfg.SecretValue)
			createSession(f, &kelos.Session{
				ObjectMeta: metav1.ObjectMeta{Name: sessionName},
				Spec: kelos.SessionSpec{
					Worker: kelos.WorkerSpec{
						Type:  cfg.AgentType,
						Model: cfg.Model,
						Credentials: &kelos.Credentials{
							Type:      cfg.CredentialType,
							SecretRef: &kelos.SecretReference{Name: cfg.SecretName},
						},
					},
					VolumeClaimTemplate: sessionTestVolumeClaimTemplate(),
				},
			})
			DeferCleanup(func() {
				_ = f.KelosClientset.ApiV1alpha2().Sessions(f.Namespace).Delete(context.TODO(), sessionName, metav1.DeleteOptions{})
			})
			DeferCleanup(func() {
				if CurrentSpecReport().Failed() {
					collectSessionDebugInfo(f, f.Namespace, sessionName)
				}
			})

			current := waitForSessionPhase(f, f.Namespace, sessionName, kelos.SessionPhaseReady)
			Expect(current.Status.PodUID).NotTo(BeEmpty())
			Expect(f.Clientset.CoreV1().Pods(f.Namespace).Delete(context.TODO(), current.Status.PodName, metav1.DeleteOptions{})).To(Succeed())
			recovered := waitForSessionPodReplacement(f, f.Namespace, sessionName, current.Status.PodUID)
			Expect(recovered.Status.PodUID).NotTo(Equal(current.Status.PodUID))
			runTerminalTurn(
				f.Namespace,
				sessionName,
				"Reply with a short greeting to confirm the session is responsive.",
				MatchRegexp(`(?m)^agent › \S`),
			)
		})
	})
}

var _ = func() bool {
	for _, cfg := range agentConfigs {
		describeSessionProviderTests(cfg)
	}
	return true
}()

func createSession(f *framework.Framework, session *kelos.Session) *kelos.Session {
	if session.Namespace == "" {
		session.Namespace = f.Namespace
	}
	created, err := f.KelosClientset.ApiV1alpha2().Sessions(session.Namespace).Create(context.TODO(), session, metav1.CreateOptions{})
	Expect(err).NotTo(HaveOccurred())
	return created
}

func updateSessionSuspend(f *framework.Framework, namespace, name string, suspend bool) {
	Eventually(func() error {
		session, err := f.KelosClientset.ApiV1alpha2().Sessions(namespace).Get(context.TODO(), name, metav1.GetOptions{})
		if err != nil {
			return err
		}
		session.Spec.Suspend = &suspend
		_, err = f.KelosClientset.ApiV1alpha2().Sessions(namespace).Update(context.TODO(), session, metav1.UpdateOptions{})
		return err
	}, time.Minute, time.Second).Should(Succeed(), "Session %s/%s suspended state did not update to %t", namespace, name, suspend)
}

// fakeProviderWorker builds a WorkerSpec that runs the embedded fake provider
// mounted from the given ConfigMap, matching the credentials-free setup the other
// Session specs use.
func fakeProviderWorker(configMapName string, mode int32) kelos.WorkerSpec {
	return kelos.WorkerSpec{
		Type:        "claude-code",
		Credentials: &kelos.Credentials{Type: kelos.CredentialTypeNone},
		PodOverrides: &kelos.PodOverrides{
			Env: []corev1.EnvVar{{
				Name:  "PATH",
				Value: "/workspace/fake-bin:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin",
			}},
			Volumes: []corev1.Volume{{
				Name: "fake-provider",
				VolumeSource: corev1.VolumeSource{ConfigMap: &corev1.ConfigMapVolumeSource{
					LocalObjectReference: corev1.LocalObjectReference{Name: configMapName},
					DefaultMode:          &mode,
				}},
			}},
			VolumeMounts: []corev1.VolumeMount{{
				Name:      "fake-provider",
				MountPath: "/workspace/fake-bin",
				ReadOnly:  true,
			}},
		},
	}
}

func sessionTestVolumeClaimTemplate() *corev1.PersistentVolumeClaimSpec {
	return &corev1.PersistentVolumeClaimSpec{
		AccessModes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce},
		Resources: corev1.VolumeResourceRequirements{Requests: corev1.ResourceList{
			corev1.ResourceStorage: resource.MustParse("1Gi"),
		}},
	}
}

func waitForSessionPhase(f *framework.Framework, namespace, name string, phase kelos.SessionPhase) *kelos.Session {
	Eventually(func() kelos.SessionPhase {
		session, err := f.KelosClientset.ApiV1alpha2().Sessions(namespace).Get(context.TODO(), name, metav1.GetOptions{})
		if err != nil {
			return ""
		}
		return session.Status.Phase
	}, 3*time.Minute, time.Second).Should(Equal(phase), "Session %s/%s did not reach phase %s", namespace, name, phase)
	session, err := f.KelosClientset.ApiV1alpha2().Sessions(namespace).Get(context.TODO(), name, metav1.GetOptions{})
	Expect(err).NotTo(HaveOccurred())
	return session
}

func waitForSessionDeletion(f *framework.Framework, namespace, name string) {
	Eventually(func() bool {
		_, err := f.KelosClientset.ApiV1alpha2().Sessions(namespace).Get(context.TODO(), name, metav1.GetOptions{})
		return apierrors.IsNotFound(err)
	}, 3*time.Minute, time.Second).Should(BeTrue(), "Session %s/%s was not deleted", namespace, name)
}

func waitForSessionWorkspaceStatus(f *framework.Framework, namespace, name, branch string, pullRequest *kelos.SessionPullRequest) {
	Eventually(func(g Gomega) {
		session, err := f.KelosClientset.ApiV1alpha2().Sessions(namespace).Get(context.TODO(), name, metav1.GetOptions{})
		g.Expect(err).NotTo(HaveOccurred())
		g.Expect(session.Status.Branch).To(Equal(branch))
		g.Expect(session.Status.PullRequest).To(Equal(pullRequest))
	}, time.Minute, time.Second).Should(Succeed(), "Session %s/%s workspace status was not updated", namespace, name)
}

func waitForSessionActivity(f *framework.Framework, namespace, name string, status metav1.ConditionStatus) {
	Eventually(func() metav1.ConditionStatus {
		session, err := f.KelosClientset.ApiV1alpha2().Sessions(namespace).Get(context.TODO(), name, metav1.GetOptions{})
		if err != nil {
			return ""
		}
		condition := apiMeta.FindStatusCondition(session.Status.Conditions, kelos.SessionConditionActive)
		if condition == nil {
			return ""
		}
		return condition.Status
	}, time.Minute, time.Second).Should(Equal(status), "Session %s/%s runtime did not report Active=%s", namespace, name, status)
}

func waitForSessionActivityReason(f *framework.Framework, namespace, name string, status metav1.ConditionStatus, reason string) {
	Eventually(func(g Gomega) {
		session, err := f.KelosClientset.ApiV1alpha2().Sessions(namespace).Get(context.TODO(), name, metav1.GetOptions{})
		g.Expect(err).NotTo(HaveOccurred())
		condition := apiMeta.FindStatusCondition(session.Status.Conditions, kelos.SessionConditionActive)
		g.Expect(condition).NotTo(BeNil())
		g.Expect(condition.Status).To(Equal(status))
		g.Expect(condition.Reason).To(Equal(reason))
	}, time.Minute, time.Second).Should(Succeed(), "Session %s/%s runtime did not report Active=%s with reason %s", namespace, name, status, reason)
}

func waitForSessionModel(f *framework.Framework, namespace, name, model string) {
	Eventually(func() string {
		session, err := f.KelosClientset.ApiV1alpha2().Sessions(namespace).Get(context.TODO(), name, metav1.GetOptions{})
		if err != nil {
			return ""
		}
		return session.Status.Model
	}, time.Minute, time.Second).Should(Equal(model), "Session %s/%s runtime did not report model %s", namespace, name, model)
}

func waitForSessionPodReplacement(f *framework.Framework, namespace, name string, oldUID types.UID) *kelos.Session {
	var recovered *kelos.Session
	Eventually(func() bool {
		session, err := f.KelosClientset.ApiV1alpha2().Sessions(namespace).Get(context.TODO(), name, metav1.GetOptions{})
		if err != nil || session.Status.Phase != kelos.SessionPhaseReady || session.Status.PodUID == "" || session.Status.PodUID == oldUID {
			return false
		}
		recovered = session
		return true
	}, 3*time.Minute, time.Second).Should(BeTrue(), "Session %s/%s did not recover from Pod loss", namespace, name)
	return recovered
}

func sessionWorkspaceClaimName(pod *corev1.Pod) string {
	for _, volume := range pod.Spec.Volumes {
		if volume.Name == "workspace" && volume.PersistentVolumeClaim != nil {
			return volume.PersistentVolumeClaim.ClaimName
		}
	}
	return ""
}

func sessionRuntimeImage(statefulSet *appsv1.StatefulSet) string {
	for i := range statefulSet.Spec.Template.Spec.InitContainers {
		container := &statefulSet.Spec.Template.Spec.InitContainers[i]
		if container.Name == "kelos-session-runtime" {
			return container.Image
		}
	}
	return ""
}

func podSessionRuntimeImage(pod *corev1.Pod) string {
	for i := range pod.Spec.InitContainers {
		container := &pod.Spec.InitContainers[i]
		if container.Name == "kelos-session-runtime" {
			return container.Image
		}
	}
	return ""
}

func containerByName(containers []corev1.Container, name string) *corev1.Container {
	for i := range containers {
		if containers[i].Name == name {
			return &containers[i]
		}
	}
	return nil
}

func envVarByName(env []corev1.EnvVar, name string) (corev1.EnvVar, bool) {
	for _, item := range env {
		if item.Name == name {
			return item, true
		}
	}
	return corev1.EnvVar{}, false
}

func waitForPodDeletion(f *framework.Framework, namespace, name string) {
	Eventually(func() bool {
		_, err := f.Clientset.CoreV1().Pods(namespace).Get(context.TODO(), name, metav1.GetOptions{})
		return apierrors.IsNotFound(err)
	}, 2*time.Minute, time.Second).Should(BeTrue(), "Pod %s/%s was not deleted", namespace, name)
}

func waitForPVCDeletion(f *framework.Framework, namespace, name string) {
	Eventually(func() bool {
		_, err := f.Clientset.CoreV1().PersistentVolumeClaims(namespace).Get(context.TODO(), name, metav1.GetOptions{})
		return apierrors.IsNotFound(err)
	}, 2*time.Minute, time.Second).Should(BeTrue(), "PersistentVolumeClaim %s/%s was not deleted", namespace, name)
}

func collectSessionDebugInfo(f *framework.Framework, namespace, name string) {
	session, err := f.KelosClientset.ApiV1alpha2().Sessions(namespace).Get(context.TODO(), name, metav1.GetOptions{})
	if err != nil {
		fmt.Fprintf(GinkgoWriter, "Session %s/%s: %v\n", namespace, name, err)
		return
	}
	fmt.Fprintf(GinkgoWriter, "Session %s/%s: phase=%s pod=%s message=%s\n", namespace, name, session.Status.Phase, session.Status.PodName, session.Status.Message)
	if session.Status.PodName == "" {
		return
	}
	pod, err := f.Clientset.CoreV1().Pods(namespace).Get(context.TODO(), session.Status.PodName, metav1.GetOptions{})
	if err != nil {
		fmt.Fprintf(GinkgoWriter, "Session Pod %s/%s: %v\n", namespace, session.Status.PodName, err)
		return
	}
	fmt.Fprintf(GinkgoWriter, "Session Pod %s/%s: phase=%s\n", namespace, pod.Name, pod.Status.Phase)
	if claimName := sessionWorkspaceClaimName(pod); claimName != "" {
		claim, err := f.Clientset.CoreV1().PersistentVolumeClaims(namespace).Get(context.TODO(), claimName, metav1.GetOptions{})
		if err != nil {
			fmt.Fprintf(GinkgoWriter, "Session PersistentVolumeClaim %s/%s: %v\n", namespace, claimName, err)
		} else {
			fmt.Fprintf(GinkgoWriter, "Session PersistentVolumeClaim %s/%s: phase=%s\n", namespace, claimName, claim.Status.Phase)
		}
	}
	containers := make([]corev1.Container, 0, len(pod.Spec.InitContainers)+len(pod.Spec.Containers))
	containers = append(containers, pod.Spec.InitContainers...)
	containers = append(containers, pod.Spec.Containers...)
	for _, container := range containers {
		tailLines := int64(50)
		stream, err := f.Clientset.CoreV1().Pods(namespace).GetLogs(pod.Name, &corev1.PodLogOptions{
			Container: container.Name,
			TailLines: &tailLines,
		}).Stream(context.TODO())
		if err != nil {
			continue
		}
		logs, _ := io.ReadAll(stream)
		stream.Close()
		fmt.Fprintf(GinkgoWriter, "Pod %s container %s logs (last 50 lines):\n%s\n", pod.Name, container.Name, logs)
	}
}

func runTerminalTurn(namespace, name, prompt string, outputMatcher gomegatypes.GomegaMatcher) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	command := exec.CommandContext(ctx, framework.KelosBin(), "session", "connect", name, "-n", namespace)
	output := &lockedBuffer{}
	command.Stdout = io.MultiWriter(GinkgoWriter, output)
	command.Stderr = GinkgoWriter
	stdin, err := command.StdinPipe()
	Expect(err).NotTo(HaveOccurred())
	Expect(command.Start()).To(Succeed())
	Eventually(output.String, 30*time.Second, 100*time.Millisecond).Should(MatchRegexp(`(?m)^Connected[.] `))
	_, err = io.WriteString(stdin, prompt+"\n")
	Expect(err).NotTo(HaveOccurred())
	Eventually(output.String, 3*time.Minute, 200*time.Millisecond).Should(outputMatcher)
	_, err = io.WriteString(stdin, "/quit\n")
	Expect(err).NotTo(HaveOccurred())
	Expect(stdin.Close()).To(Succeed())
	Expect(command.Wait()).To(Succeed(), "terminal output:\n%s", output.String())
}

func runTerminalAttachmentTurn(namespace, name, path, prompt string, outputMatcher gomegatypes.GomegaMatcher) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	command := exec.CommandContext(ctx, framework.KelosBin(), "session", "connect", name, "-n", namespace)
	output := &lockedBuffer{}
	command.Stdout = io.MultiWriter(GinkgoWriter, output)
	command.Stderr = GinkgoWriter
	stdin, err := command.StdinPipe()
	Expect(err).NotTo(HaveOccurred())
	Expect(command.Start()).To(Succeed())
	Eventually(output.String, 30*time.Second, 100*time.Millisecond).Should(MatchRegexp(`(?m)^Connected[.] `))
	_, err = io.WriteString(stdin, "/attach "+path+"\n")
	Expect(err).NotTo(HaveOccurred())
	Eventually(output.String, 3*time.Minute, 200*time.Millisecond).Should(ContainSubstring("Attached " + filepath.Base(path)))
	_, err = io.WriteString(stdin, prompt+"\n")
	Expect(err).NotTo(HaveOccurred())
	Eventually(output.String, 3*time.Minute, 200*time.Millisecond).Should(outputMatcher)
	_, err = io.WriteString(stdin, "/quit\n")
	Expect(err).NotTo(HaveOccurred())
	Expect(stdin.Close()).To(Succeed())
	Expect(command.Wait()).To(Succeed(), "terminal output:\n%s", output.String())
}

func startConsoleServerPortForward() string {
	ctx, cancel := context.WithCancel(context.Background())
	command := exec.CommandContext(ctx, "kubectl", "--namespace", "kelos-system", "port-forward", "--address", "127.0.0.1", "service/kelos-console-server", ":80")
	output := &lockedBuffer{}
	command.Stdout = io.MultiWriter(GinkgoWriter, output)
	command.Stderr = io.MultiWriter(GinkgoWriter, output)
	Expect(command.Start()).To(Succeed())
	done := make(chan error, 1)
	go func() { done <- command.Wait() }()
	DeferCleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			_ = command.Process.Kill()
		}
	})

	var port string
	Eventually(func() string {
		match := portForwardAddressPattern.FindStringSubmatch(output.String())
		if len(match) == 2 {
			port = match[1]
		}
		return port
	}, 30*time.Second, 100*time.Millisecond).ShouldNot(BeEmpty(), "kubectl port-forward output:\n%s", output.String())
	return "http://127.0.0.1:" + port
}

func loginSessionWeb(baseURL, token string) *http.Client {
	jar, err := cookiejar.New(nil)
	Expect(err).NotTo(HaveOccurred())
	client := &http.Client{Jar: jar, Timeout: 30 * time.Second}
	payload, err := json.Marshal(map[string]string{"token": token})
	Expect(err).NotTo(HaveOccurred())
	response, err := client.Post(baseURL+"/api/login", "application/json", bytes.NewReader(payload))
	Expect(err).NotTo(HaveOccurred())
	defer response.Body.Close()
	Expect(response.StatusCode).To(Equal(http.StatusOK))
	return client
}

func createSessionThroughWeb(client *http.Client, baseURL string, payload any) {
	data, err := json.Marshal(payload)
	Expect(err).NotTo(HaveOccurred())
	response, err := client.Post(baseURL+"/api/sessions", "application/json", bytes.NewReader(data))
	Expect(err).NotTo(HaveOccurred())
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	Expect(err).NotTo(HaveOccurred())
	Expect(response.StatusCode).To(Equal(http.StatusCreated), "Session web create response: %s", body)
}

func resetSessionThroughWeb(client *http.Client, baseURL, namespace, name string) {
	endpoint := fmt.Sprintf("%s/api/sessions/%s/%s/reset", baseURL, url.PathEscape(namespace), url.PathEscape(name))
	request, err := http.NewRequest(http.MethodPost, endpoint, nil)
	Expect(err).NotTo(HaveOccurred())
	response, err := client.Do(request)
	Expect(err).NotTo(HaveOccurred())
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	Expect(err).NotTo(HaveOccurred())
	Expect(response.StatusCode).To(Equal(http.StatusAccepted), "Session web reset response: %s", body)
	var summary struct {
		Resetting bool `json:"resetting"`
	}
	Expect(json.Unmarshal(body, &summary)).To(Succeed())
	Expect(summary.Resetting).To(BeTrue())
}

func uploadSessionAttachment(client *http.Client, baseURL, namespace, name, filename string, data []byte) sessionruntime.Attachment {
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", filename)
	Expect(err).NotTo(HaveOccurred())
	_, err = part.Write(data)
	Expect(err).NotTo(HaveOccurred())
	Expect(writer.Close()).To(Succeed())

	endpoint := fmt.Sprintf("%s/api/sessions/%s/%s/attachments", baseURL, url.PathEscape(namespace), url.PathEscape(name))
	request, err := http.NewRequest(http.MethodPost, endpoint, &body)
	Expect(err).NotTo(HaveOccurred())
	request.Header.Set("Content-Type", writer.FormDataContentType())
	response, err := client.Do(request)
	Expect(err).NotTo(HaveOccurred())
	defer response.Body.Close()
	responseBody, err := io.ReadAll(response.Body)
	Expect(err).NotTo(HaveOccurred())
	Expect(response.StatusCode).To(Equal(http.StatusCreated), "Session attachment upload response: %s", responseBody)
	var attachment sessionruntime.Attachment
	Expect(json.Unmarshal(responseBody, &attachment)).To(Succeed())
	return attachment
}

func downloadSessionAttachment(client *http.Client, baseURL, namespace, name, id string) (int, http.Header, []byte) {
	endpoint := fmt.Sprintf("%s/api/sessions/%s/%s/attachments/%s", baseURL, url.PathEscape(namespace), url.PathEscape(name), url.PathEscape(id))
	response, err := client.Get(endpoint)
	Expect(err).NotTo(HaveOccurred())
	defer response.Body.Close()
	data, err := io.ReadAll(response.Body)
	Expect(err).NotTo(HaveOccurred())
	return response.StatusCode, response.Header.Clone(), data
}

func listWebSessions(client *http.Client, baseURL, namespace string) []string {
	response, err := client.Get(baseURL + "/api/sessions?namespace=" + url.QueryEscape(namespace))
	if err != nil {
		return nil
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil
	}
	var sessions []struct {
		Name string `json:"name"`
	}
	if json.NewDecoder(response.Body).Decode(&sessions) != nil {
		return nil
	}
	names := make([]string, 0, len(sessions))
	for _, session := range sessions {
		names = append(names, session.Name)
	}
	return names
}

func connectSessionWebSocket(client *http.Client, baseURL, namespace, sessionName string) *websocket.Conn {
	parsed, err := url.Parse(baseURL)
	Expect(err).NotTo(HaveOccurred())
	header := http.Header{}
	for _, cookie := range client.Jar.Cookies(parsed) {
		header.Add("Cookie", cookie.String())
	}
	webSocketURL := "ws://" + parsed.Host + "/api/sessions/" + namespace + "/" + sessionName + "/connect"
	connection, response, err := websocket.DefaultDialer.Dial(webSocketURL, header)
	if response != nil && response.Body != nil {
		response.Body.Close()
	}
	Expect(err).NotTo(HaveOccurred())
	return connection
}

func sendSessionRequest(connection *websocket.Conn, request sessionruntime.ClientRequest) {
	Expect(connection.SetWriteDeadline(time.Now().Add(30 * time.Second))).To(Succeed())
	Expect(connection.WriteJSON(request)).To(Succeed())
}

func readSessionEvent(connection *websocket.Conn) sessionruntime.Event {
	Expect(connection.SetReadDeadline(time.Now().Add(2 * time.Minute))).To(Succeed())
	var event sessionruntime.Event
	Expect(connection.ReadJSON(&event)).To(Succeed())
	if event.Type == sessionruntime.EventError {
		fmt.Fprintf(GinkgoWriter, "Session error event: id=%d turn=%s status=%s text=%q\n", event.ID, event.TurnID, event.Status, event.Text)
	}
	return event
}

// Deleting a Pod can stop its provider before the active turn is interrupted.
func waitForSessionRecovery(connection *websocket.Conn, turnID string) {
	seenRecovery := false
	providerStopped := false
	turnStatus := ""
	for {
		event := readSessionEvent(connection)
		if event.Type == sessionruntime.EventHistoryEnd {
			break
		}
		switch event.Type {
		case sessionruntime.EventRuntimeRecovered:
			seenRecovery = true
		case sessionruntime.EventError:
			if event.TurnID == turnID && event.Text == "Session provider stopped" && event.Status == "failed" {
				providerStopped = true
			}
		case sessionruntime.EventTurnCompleted:
			if event.TurnID == turnID {
				Expect(event.Status).To(Or(Equal("interrupted"), Equal("failed")), "Unexpected completion for terminated turn %s", turnID)
				if event.Status == "failed" {
					Expect(providerStopped).To(BeTrue(), "Terminated turn %s failed without a provider-stop error", turnID)
				}
				turnStatus = event.Status
			}
		}
	}
	Expect(seenRecovery).To(BeTrue(), "Session runtime recovery was not replayed")
	Expect(turnStatus).NotTo(BeEmpty(), "Terminated turn %s completion was not replayed", turnID)
	fmt.Fprintf(GinkgoWriter, "Recovered terminated Session turn: turn=%s status=%s\n", turnID, turnStatus)
}

func waitForSessionHistory(connection *websocket.Conn) {
	for readSessionEvent(connection).Type != sessionruntime.EventHistoryEnd {
	}
}

// Unlike history replay, waiting for a live response must reject error events.
func waitForSessionEvent(connection *websocket.Conn, matches func(sessionruntime.Event) bool) sessionruntime.Event {
	for {
		event := readSessionEvent(connection)
		Expect(event.Type).NotTo(Equal(sessionruntime.EventError), "Session runtime error: %s (%s)", event.Text, event.Status)
		if matches(event) {
			return event
		}
	}
}

func waitForTurnCompletion(connection *websocket.Conn, status string) {
	event := waitForSessionEvent(connection, func(event sessionruntime.Event) bool {
		return event.Type == sessionruntime.EventTurnCompleted
	})
	Expect(event.Status).To(Equal(status))
}

type lockedBuffer struct {
	mu     sync.Mutex
	buffer bytes.Buffer
}

func (b *lockedBuffer) Write(data []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buffer.Write(data)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buffer.String()
}

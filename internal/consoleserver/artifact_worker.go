package consoleserver

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/sets"
	"k8s.io/apimachinery/pkg/util/validation"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/tools/remotecommand"
	"k8s.io/client-go/util/retry"
	"sigs.k8s.io/controller-runtime/pkg/client"

	kelos "github.com/kelos-dev/kelos/api/v1alpha2"
	"github.com/kelos-dev/kelos/internal/sessionartifact"
	"github.com/kelos-dev/kelos/internal/sessionreset"
)

// RunArtifacts picks up explicit requests even when no browser is connected.
func (s *Server) RunArtifacts(ctx context.Context) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	var nextCleanup time.Time
	for {
		if time.Now().After(nextCleanup) {
			if err := s.cleanArtifacts(ctx); err != nil {
				s.proxyAuth.Logger.ErrorContext(ctx, "Artifact cleanup failed", "error", err)
			}
			nextCleanup = time.Now().Add(time.Minute)
		}
		var pending kelos.SessionList
		err := s.client.List(ctx, &pending, client.InNamespace(s.artifacts.Namespace), client.HasLabels{sessionartifact.RequestLabel})
		if err != nil {
			s.proxyAuth.Logger.ErrorContext(ctx, "Listing artifact requests failed", "error", err)
		}
		for i := range pending.Items {
			session := &pending.Items[i]
			if err := s.publishArtifact(ctx, session); err != nil {
				s.proxyAuth.Logger.ErrorContext(ctx, "Artifact publication failed", "namespace", session.Namespace, "session", session.Name, "error", err)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (s *Server) cleanArtifacts(ctx context.Context) error {
	store := s.artifacts
	// Snapshot filenames first so Sessions created after the list cannot
	// have their new records mistaken for deleted ones.
	entries, err := os.ReadDir(store.Directory)
	if err != nil || len(entries) == 0 {
		return err
	}
	var sessions metav1.PartialObjectMetadataList
	sessions.SetGroupVersionKind(kelos.GroupVersion.WithKind("SessionList"))
	if err := s.client.List(ctx, &sessions, client.InNamespace(store.Namespace)); err != nil {
		return fmt.Errorf("listing Session metadata: %w", err)
	}
	if sessions.Continue != "" {
		return errors.New("incomplete Session list")
	}
	live := sets.New[types.UID]()
	for i := range sessions.Items {
		if sessions.Items[i].DeletionTimestamp == nil {
			live.Insert(sessions.Items[i].UID)
		}
	}
	var failures []error
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := store.cleanArtifact(entry.Name(), live); err != nil && !errors.Is(err, os.ErrNotExist) {
			failures = append(failures, fmt.Errorf("cleaning %s: %w", entry.Name(), err))
		}
	}
	return errors.Join(failures...)
}

func (store *artifactStore) cleanArtifact(name string, live sets.Set[types.UID]) error {
	if strings.HasPrefix(name, ".write-") {
		store.mu.Lock()
		defer store.mu.Unlock()
		return os.Remove(filepath.Join(store.Directory, name))
	}
	uid := artifactFileUID(name)
	if uid == "" || live.Has(uid) {
		return nil
	}
	record, err := store.load(uid, "")
	if err != nil || record.Namespace != store.Namespace {
		return err
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	return store.remove(record.artifactOwner)
}

// Session status is writable by the agent. Resolve both Kubernetes controller
// references from live objects before executing anything and again before commit.
func (s *Server) artifactPod(ctx context.Context, expected *kelos.Session) error {
	var session kelos.Session
	if err := s.client.Get(ctx, client.ObjectKeyFromObject(expected), &session); err != nil {
		return err
	}
	if session.Namespace != s.artifacts.Namespace || session.UID == "" || session.UID != expected.UID || session.DeletionTimestamp != nil ||
		session.Status.Phase != kelos.SessionPhaseReady || session.Status.PodUID == "" || session.Status.PodUID != expected.Status.PodUID || session.Status.PodName != expected.Status.PodName ||
		session.Spec.Suspend != nil && *session.Spec.Suspend || session.Annotations[sessionreset.RequestAnnotation] != "" ||
		session.Labels[sessionartifact.RequestLabel] != expected.Labels[sessionartifact.RequestLabel] || session.Annotations[sessionartifact.GrantAnnotation] != expected.Annotations[sessionartifact.GrantAnnotation] {
		return errors.New("Session is stopping or publication changed")
	}
	workload, ok := strings.CutSuffix(session.Status.PodName, "-0")
	if !ok || len(validation.IsDNS1123Subdomain(workload)) != 0 {
		return errors.New("invalid Session Pod name")
	}
	var sts appsv1.StatefulSet
	if err := s.client.Get(ctx, client.ObjectKey{Namespace: session.Namespace, Name: workload}, &sts); err != nil {
		return err
	}
	if !metav1.IsControlledBy(&sts, &session) || sts.DeletionTimestamp != nil || sts.Spec.Replicas == nil || *sts.Spec.Replicas != 1 {
		return errors.New("inactive or unrelated Session StatefulSet")
	}
	var pod corev1.Pod
	if err := s.client.Get(ctx, client.ObjectKey{Namespace: session.Namespace, Name: session.Status.PodName}, &pod); err != nil {
		return err
	}
	if !metav1.IsControlledBy(&pod, &sts) || pod.UID != session.Status.PodUID || pod.DeletionTimestamp != nil || pod.Status.Phase != corev1.PodRunning {
		return errors.New("inactive or unrelated Session Pod")
	}
	return nil
}

func (s *Server) publishArtifact(ctx context.Context, session *kelos.Session) error {
	request := session.Labels[sessionartifact.RequestLabel]
	id, publishErr := s.pullArtifact(ctx, session, request)
	ackErr := retry.RetryOnConflict(retry.DefaultRetry, func() error {
		var live kelos.Session
		if err := s.client.Get(ctx, client.ObjectKeyFromObject(session), &live); err != nil {
			return err
		}
		if live.UID != session.UID || live.Labels[sessionartifact.RequestLabel] != request || live.DeletionTimestamp != nil {
			return nil
		}
		before := live.DeepCopy()
		delete(live.Labels, sessionartifact.RequestLabel)
		if live.Annotations[sessionartifact.GrantAnnotation] == session.Annotations[sessionartifact.GrantAnnotation] {
			switch {
			case publishErr == nil:
				live.Annotations[sessionartifact.ReceiptAnnotation] = request + "." + id
			case errors.Is(publishErr, sessionartifact.ErrFull):
				live.Annotations[sessionartifact.ReceiptAnnotation] = request + ".full"
			}
		}
		return s.client.Patch(ctx, &live, client.MergeFromWithOptions(before, client.MergeFromWithOptimisticLock{}))
	})
	return errors.Join(publishErr, ackErr)
}

type artifactBuffer struct {
	data   bytes.Buffer
	cancel context.CancelFunc
}

func (b *artifactBuffer) Write(data []byte) (int, error) {
	if b.data.Len()+len(data) > 2*sessionartifact.MaxBytes {
		b.cancel()
		return 0, errors.New("artifact stream too large")
	}
	return b.data.Write(data)
}

func (s *Server) pullArtifact(ctx context.Context, session *kelos.Session, request string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	store := s.artifacts
	grant, _, _ := strings.Cut(request, ".")
	if !sessionartifact.ValidRequest(request) || session.Annotations[sessionartifact.GrantAnnotation] != grant {
		return "", errors.New("invalid artifact request")
	}
	record, err := store.read(session, "")
	if err != nil {
		return "", fmt.Errorf("reading artifact grant: %w", err)
	}
	if grant != record.Grant {
		return "", errors.New("publishing is disabled")
	}
	if err := s.artifactPod(ctx, session); err != nil {
		return "", err
	}
	exec := s.clientset.CoreV1().RESTClient().Post().Resource("pods").Namespace(session.Namespace).Name(session.Status.PodName).SubResource("exec")
	exec.VersionedParams(&corev1.PodExecOptions{
		Container: kelos.AgentContainerName,
		Command:   []string{sessionRuntimeClient, "artifact", "export", request},
		Stdout:    true, Stderr: true,
	}, clientgoscheme.ParameterCodec)
	executor, err := s.podExecutor(s.restConfig, http.MethodPost, exec.URL())
	if err != nil {
		return "", fmt.Errorf("preparing artifact transfer: %w", err)
	}
	output := &artifactBuffer{cancel: cancel}
	// The agent controls stderr. Keep its content out of Console logs.
	if err := executor.StreamWithContext(ctx, remotecommand.StreamOptions{Stdout: output, Stderr: io.Discard}); err != nil {
		return "", fmt.Errorf("transferring artifact: %w", err)
	}
	var snapshot sessionartifact.Snapshot
	if json.Unmarshal(output.data.Bytes(), &snapshot) != nil || snapshot.SessionUID != session.UID || snapshot.PodUID != session.Status.PodUID || snapshot.Request != request ||
		!sessionartifact.ValidName(snapshot.Name) || len(snapshot.HTML) == 0 || len(snapshot.HTML) > sessionartifact.MaxBytes || !utf8.Valid(snapshot.HTML) {
		return "", errors.New("invalid or incomplete artifact transfer")
	}

	store.mu.Lock()
	defer store.mu.Unlock()
	record, err = store.read(session, allArtifactPages)
	if err != nil {
		return "", fmt.Errorf("rechecking artifact grant: %w", err)
	}
	if grant != record.Grant {
		return "", errors.New("publishing grant revoked")
	}
	if err := s.artifactPod(ctx, session); err != nil {
		return "", err
	}
	page, exists := record.Pages[snapshot.Name]
	if !exists {
		if len(record.Pages) >= sessionartifact.MaxArtifacts {
			return "", sessionartifact.ErrFull
		}
		page.ID = rand.Text()
		if _, collision := store.owners.Load(page.ID); collision {
			return "", errors.New("artifact ID already in use")
		}
	}
	page.HTML = snapshot.HTML
	record.Pages[snapshot.Name] = page
	if err := store.save(record); err != nil {
		return "", err
	}
	return page.ID, nil
}

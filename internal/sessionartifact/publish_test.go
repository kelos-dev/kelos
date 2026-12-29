package sessionartifact

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	ktesting "k8s.io/client-go/testing"

	kelos "github.com/kelos-dev/kelos/api/v1alpha2"
	clientfake "github.com/kelos-dev/kelos/pkg/generated/clientset/versioned/fake"
)

func TestArtifactPublish(t *testing.T) {
	session := &kelos.Session{
		ObjectMeta: metav1.ObjectMeta{Name: "chat", Namespace: "team", UID: "session", ResourceVersion: "1", Annotations: map[string]string{GrantAnnotation: rand.Text()}},
		Status:     kelos.SessionStatus{PodUID: "pod", Phase: kelos.SessionPhaseReady},
	}
	set := clientfake.NewSimpleClientset(session)
	client := set.ApiV1alpha2().Sessions("team")
	path := filepath.Join(t.TempDir(), "index.html")
	page := []byte("<p>hello</p>")
	if err := os.WriteFile(path, page, 0600); err != nil {
		t.Fatal(err)
	}
	// The first read can race Console discovering a newly started Session.
	first := true
	set.PrependReactor("get", "sessions", func(ktesting.Action) (bool, runtime.Object, error) {
		if first {
			first = false
			pending := session.DeepCopy()
			pending.Annotations = nil
			return true, pending, nil
		}
		return false, nil, nil
	})
	var request string
	id := rand.Text()
	set.PrependReactor("patch", "sessions", func(action ktesting.Action) (bool, runtime.Object, error) {
		patch := action.(ktesting.PatchAction).GetPatch()
		var meta kelos.Session
		if json.Unmarshal(patch, &meta) != nil || meta.ResourceVersion != "1" || bytes.Contains(patch, page) {
			t.Fatalf("unexpected patch %s", patch)
		}
		request = meta.Labels[RequestLabel]
		var data bytes.Buffer
		if err := Export(request, &data); err != nil {
			t.Fatal(err)
		}
		var snapshot Snapshot
		if json.Unmarshal(data.Bytes(), &snapshot) != nil || snapshot.Name != "design" || snapshot.SessionUID != "session" || snapshot.PodUID != "pod" || snapshot.Request != request || !bytes.Equal(snapshot.HTML, page) {
			t.Fatalf("unexpected snapshot %+v", snapshot)
		}
		session.Annotations[ReceiptAnnotation] = request + "." + id
		return true, session, set.Tracker().Update(kelos.GroupVersion.WithResource("sessions"), session, "team")
	})
	url, err := Publish(t.Context(), client, "chat", "pod", "design", path)
	if err != nil || url != "/artifacts/"+id+"/" {
		t.Fatalf("publish = %q, %v", url, err)
	}
	if err := Export(request, &bytes.Buffer{}); err == nil {
		t.Fatal("staged page still readable")
	}
	if _, err := Publish(t.Context(), client, "chat", "other", "design", path); err == nil {
		t.Fatal("wrong Pod accepted")
	}
	id = "full"
	if _, err := Publish(t.Context(), client, "chat", "pod", "design", path); !errors.Is(err, ErrFull) {
		t.Fatalf("capacity error = %v", err)
	}
	id = "../../other"
	if path, err := Publish(t.Context(), client, "chat", "pod", "design", path); err == nil || path != "" {
		t.Fatal("invalid artifact ID in receipt accepted")
	}
}

func TestArtifactFileLimits(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "page")
	for _, data := range [][]byte{nil, {0xff}, make([]byte, MaxBytes+1)} {
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := readFile(path, MaxBytes); err == nil {
			t.Fatalf("accepted invalid %d-byte page", len(data))
		}
	}
	if err := os.WriteFile(path, []byte("ok"), 0600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	for _, invalid := range []string{dir, link} {
		if _, err := readFile(invalid, MaxBytes); err == nil {
			t.Fatalf("accepted %s", invalid)
		}
	}
	if err := Export("../../page", &bytes.Buffer{}); err == nil {
		t.Fatal("accepted arbitrary path")
	}
}

func TestArtifactNames(t *testing.T) {
	for _, key := range []string{"a", "status-2", strings.Repeat("a", 32)} {
		if !ValidName(key) {
			t.Fatalf("rejected %q", key)
		}
	}
	for _, key := range []string{"", "Design", "a b", "-a", "b-", "../x", "a/b", strings.Repeat("a", 33)} {
		if _, err := Publish(t.Context(), nil, "chat", "pod", key, "page.html"); !errors.Is(err, ErrInvalidName) {
			t.Fatalf("name %q: %v", key, err)
		}
	}
}

func TestArtifactConcurrentPublish(t *testing.T) {
	session := &kelos.Session{
		ObjectMeta: metav1.ObjectMeta{Name: "chat", Namespace: "team", UID: "session", ResourceVersion: "1", Annotations: map[string]string{GrantAnnotation: rand.Text()}},
		Status:     kelos.SessionStatus{PodUID: "pod", Phase: kelos.SessionPhaseReady},
	}
	set := clientfake.NewSimpleClientset(session)
	client := set.ApiV1alpha2().Sessions("team")
	path := filepath.Join(t.TempDir(), "index.html")
	if err := os.WriteFile(path, []byte("same input"), 0600); err != nil {
		t.Fatal(err)
	}
	ids := map[string]string{"design": rand.Text(), "status": rand.Text()}
	set.PrependReactor("patch", "sessions", func(action ktesting.Action) (bool, runtime.Object, error) {
		var meta kelos.Session
		if err := json.Unmarshal(action.(ktesting.PatchAction).GetPatch(), &meta); err != nil {
			return true, nil, err
		}
		request := meta.Labels[RequestLabel]
		var data bytes.Buffer
		if err := Export(request, &data); err != nil {
			return true, nil, err
		}
		var snapshot Snapshot
		if err := json.Unmarshal(data.Bytes(), &snapshot); err != nil {
			return true, nil, err
		}
		session.Annotations[ReceiptAnnotation] = request + "." + ids[snapshot.Name]
		return true, session, set.Tracker().Update(kelos.GroupVersion.WithResource("sessions"), session, "team")
	})
	type result struct {
		name, path string
		err        error
	}
	results := make(chan result, len(ids))
	for name := range ids {
		go func() {
			url, err := Publish(t.Context(), client, "chat", "pod", name, path)
			results <- result{name, url, err}
		}()
	}
	for range ids {
		r := <-results
		if r.err != nil || r.path != "/artifacts/"+ids[r.name]+"/" {
			t.Errorf("publish %s: %s, %v", r.name, r.path, r.err)
		}
	}
}

func TestArtifactConflictDoesNotRetryAcrossRemoval(t *testing.T) {
	session := &kelos.Session{
		ObjectMeta: metav1.ObjectMeta{Name: "chat", Namespace: "team", UID: "session", ResourceVersion: "1", Annotations: map[string]string{GrantAnnotation: rand.Text()}},
		Status:     kelos.SessionStatus{PodUID: "pod", Phase: kelos.SessionPhaseReady},
	}
	set := clientfake.NewSimpleClientset(session)
	client := set.ApiV1alpha2().Sessions("team")
	path := filepath.Join(t.TempDir(), "page.html")
	if err := os.WriteFile(path, []byte("stale"), 0600); err != nil {
		t.Fatal(err)
	}
	patches := 0
	set.PrependReactor("patch", "sessions", func(ktesting.Action) (bool, runtime.Object, error) {
		patches++
		session.Annotations[GrantAnnotation] = rand.Text()
		resource := kelos.GroupVersion.WithResource("sessions")
		if err := set.Tracker().Update(resource, session, "team"); err != nil {
			t.Fatal(err)
		}
		return true, nil, apierrors.NewConflict(resource.GroupResource(), session.Name, errors.New("removed"))
	})
	_, err := Publish(t.Context(), client, "chat", "pod", "design", path)
	if patches != 1 || err == nil || !strings.Contains(err.Error(), "publishing grant changed") {
		t.Fatalf("patches = %d, error = %v", patches, err)
	}
}

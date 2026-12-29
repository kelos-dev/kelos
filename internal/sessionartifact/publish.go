// Package sessionartifact stages a single explicit publication in the Session Pod.
package sessionartifact

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/sys/unix"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/wait"
	"k8s.io/client-go/util/retry"

	kelos "github.com/kelos-dev/kelos/api/v1alpha2"
	clientv1alpha2 "github.com/kelos-dev/kelos/pkg/generated/clientset/versioned/typed/api/v1alpha2"
)

const (
	MaxBytes          = 1 << 20
	MaxArtifacts      = 8
	GrantAnnotation   = "kelos.dev/artifact-grant"
	RequestLabel      = "kelos.dev/artifact-request"
	ReceiptAnnotation = "kelos.dev/artifact-receipt"
)

var (
	ErrFull        = fmt.Errorf("Session limit of %d artifacts reached, update an existing name or remove one first", MaxArtifacts)
	ErrInvalidName = errors.New("use 1–32 lowercase letters, digits or internal hyphens for the artifact name")
	namePattern    = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,30}[a-z0-9])?$`)
	idPattern      = regexp.MustCompile(`^[A-Z2-7]{26}$`)
	requestPattern = regexp.MustCompile(`^[A-Z2-7]{26}\.[A-Z2-7]{26}$`)
)

// Snapshot binds the framed bytes to the specific request and originating Pod.
type Snapshot struct {
	Name       string
	Request    string
	SessionUID types.UID
	PodUID     types.UID
	HTML       []byte
}

func ValidName(name string) bool {
	return namePattern.MatchString(name)
}

func ValidRequest(request string) bool {
	return requestPattern.MatchString(request)
}

func ValidID(id string) bool {
	return idPattern.MatchString(id)
}

func readFile(path string, limit int64) ([]byte, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() == 0 || info.Size() > limit {
		return nil, fmt.Errorf("expected a non-empty regular file up to %d bytes", limit)
	}
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || int64(len(data)) != info.Size() || !utf8.Valid(data) {
		return nil, errors.New("cannot read a complete UTF-8 file")
	}
	return data, nil
}

func stagingPath(request string) string {
	return "/tmp/kelos-artifact-" + request
}

// Export writes only a pending snapshot. Console never supplies a workspace path.
func Export(request string, w io.Writer) error {
	if !ValidRequest(request) {
		return errors.New("invalid artifact request")
	}
	data, err := readFile(stagingPath(request), 2*MaxBytes)
	if err != nil {
		return err
	}
	_, err = w.Write(data)
	return err
}

// Each Pod has one request label and one receipt. Serialize local commands
// through acknowledgement so simultaneous publishes cannot overwrite either.
func lockPublisher(ctx context.Context) (*os.File, error) {
	file, err := os.OpenFile("/tmp/kelos-artifact-publish.lock", os.O_CREATE|os.O_RDWR|unix.O_NOFOLLOW, 0600)
	if err != nil {
		return nil, err
	}
	err = wait.PollUntilContextTimeout(ctx, 200*time.Millisecond, 45*time.Second, true, func(context.Context) (bool, error) {
		err := unix.Flock(int(file.Fd()), unix.LOCK_EX|unix.LOCK_NB)
		if errors.Is(err, unix.EWOULDBLOCK) {
			return false, nil
		}
		return err == nil, err
	})
	if err != nil {
		file.Close()
		return nil, fmt.Errorf("waiting for another artifact publication: %w", err)
	}
	return file, nil
}

// Publish waits for Console to accept the named snapshot before reporting its URL.
func Publish(ctx context.Context, client clientv1alpha2.SessionInterface, name string, podUID types.UID, key, path string) (string, error) {
	if !ValidName(key) {
		return "", ErrInvalidName
	}
	session, err := client.Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return "", err
	}
	if session.UID == "" || podUID == "" || session.Status.PodUID != podUID || session.Status.Phase != kelos.SessionPhaseReady || session.DeletionTimestamp != nil {
		return "", errors.New("this Pod is not the ready Session Pod")
	}
	// Console may still be preparing the namespace after an upgrade.
	if session.Annotations[GrantAnnotation] == "" {
		err = wait.PollUntilContextTimeout(ctx, time.Second, 45*time.Second, false, func(ctx context.Context) (bool, error) {
			current, err := client.Get(ctx, name, metav1.GetOptions{})
			if err != nil {
				return false, err
			}
			if current.UID != session.UID || current.DeletionTimestamp != nil || current.Status.PodUID != podUID || current.Status.Phase != kelos.SessionPhaseReady {
				return false, errors.New("Session or ready Pod changed")
			}
			session = current
			return current.Annotations[GrantAnnotation] != "", nil
		})
		if err != nil {
			return "", fmt.Errorf("waiting for Console artifact setup in this namespace: %w", err)
		}
	}
	request := session.Annotations[GrantAnnotation] + "." + rand.Text()
	if !ValidRequest(request) {
		return "", errors.New("invalid artifact publishing configuration")
	}
	html, err := readFile(path, MaxBytes)
	if err != nil {
		return "", err
	}
	lock, err := lockPublisher(ctx)
	if err != nil {
		return "", err
	}
	defer lock.Close()
	file, err := os.OpenFile(stagingPath(request), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return "", err
	}
	defer os.Remove(file.Name())
	err = json.NewEncoder(file).Encode(Snapshot{Name: key, Request: request, SessionUID: session.UID, PodUID: podUID, HTML: html})
	closeErr := file.Close()
	if err != nil || closeErr != nil {
		return "", errors.New("staging artifact failed")
	}

	// Pin the grant from before the wait. A removal invalidates queued work
	// even if the same name has already been published again.
	currentSession := func(ctx context.Context) (*kelos.Session, error) {
		current, err := client.Get(ctx, name, metav1.GetOptions{})
		if err != nil {
			return nil, err
		}
		if current.UID != session.UID || current.DeletionTimestamp != nil || current.Status.PodUID != podUID || current.Annotations[GrantAnnotation] != session.Annotations[GrantAnnotation] {
			return nil, errors.New("Session, Pod or publishing grant changed")
		}
		return current, nil
	}
	err = retry.RetryOnConflict(retry.DefaultRetry, func() error {
		current, err := currentSession(ctx)
		if err != nil {
			return err
		}
		patch, _ := json.Marshal(map[string]any{"metadata": map[string]any{
			"resourceVersion": current.ResourceVersion, "labels": map[string]string{RequestLabel: request},
		}})
		_, err = client.Patch(ctx, name, types.MergePatchType, patch, metav1.PatchOptions{})
		return err
	})
	if err != nil {
		return "", err
	}
	var viewerPath string
	err = wait.PollUntilContextTimeout(ctx, time.Second, 45*time.Second, true, func(ctx context.Context) (bool, error) {
		current, err := currentSession(ctx)
		if err != nil {
			return false, err
		}
		if id, ok := strings.CutPrefix(current.Annotations[ReceiptAnnotation], request+"."); ok {
			if id == "full" {
				return false, ErrFull
			}
			if !ValidID(id) {
				return false, errors.New("invalid artifact ID in publication receipt")
			}
			viewerPath = "/artifacts/" + id + "/"
			return true, nil
		}
		if current.Labels[RequestLabel] != request {
			return false, errors.New("artifact request was rejected or superseded")
		}
		return false, nil
	})
	if err != nil {
		return "", err
	}
	return viewerPath, nil
}

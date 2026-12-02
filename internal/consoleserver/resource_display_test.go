package consoleserver

import (
	"testing"
	"time"

	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"sigs.k8s.io/controller-runtime/pkg/client"

	kelos "github.com/kelos-dev/kelos/api/v1alpha2"
)

func TestConsoleResourceDisplayTaskRecord(t *testing.T) {
	started := metav1.NewTime(time.Date(2026, 12, 1, 17, 41, 57, 0, time.UTC))
	completed := metav1.NewTime(started.Add(1*time.Minute + 53*time.Second))
	cost := resource.MustParse("166262001n")

	record := &kelos.TaskRecord{
		ObjectMeta: metav1.ObjectMeta{
			Name:   "96bfd2b8-fd7b-4786-9aea-1d25d75f4b58",
			Labels: map[string]string{"kelos.dev/taskspawner": "aidlc-review"},
		},
		Spec: kelos.TaskRecordSpec{
			TaskRef:        kelos.TaskReference{Name: "aidlc-review-25"},
			StartTime:      &started,
			CompletionTime: &completed,
			Usage:          &kelos.TaskUsage{CostUSD: &cost},
		},
	}

	title, detail := consoleResourceDisplay(record)
	if title != "aidlc-review-25" {
		t.Errorf("title = %q, want the Task name", title)
	}
	if want := "aidlc-review · 1m 53s · $0.17"; detail != want {
		t.Errorf("detail = %q, want %q", detail, want)
	}
}

func TestConsoleResourceDisplayOmitsMissingParts(t *testing.T) {
	record := &kelos.TaskRecord{
		Spec: kelos.TaskRecordSpec{TaskRef: kelos.TaskReference{Name: "hello"}},
	}
	title, detail := consoleResourceDisplay(record)
	if title != "hello" || detail != "" {
		t.Errorf("got title %q detail %q, want title %q and empty detail", title, detail, "hello")
	}
}

func TestConsoleResourceDisplayTaskAnnotations(t *testing.T) {
	task := &kelos.Task{ObjectMeta: metav1.ObjectMeta{
		Name: "aidlc-25",
		Annotations: map[string]string{
			"console.kelos.dev/title":  "#25 per-tenant API usage metering",
			"console.kelos.dev/detail": "AI-DLC author",
		},
	}}
	title, detail := consoleResourceDisplay(task)
	if title != "#25 per-tenant API usage metering" || detail != "AI-DLC author" {
		t.Errorf("got title %q detail %q, want the annotation values", title, detail)
	}
}

func TestConsoleResourceDisplayIgnoresUnannotatedTasksAndOtherKinds(t *testing.T) {
	for _, object := range []client.Object{
		&kelos.Task{ObjectMeta: metav1.ObjectMeta{Name: "fix-console"}},
		&kelos.Workspace{ObjectMeta: metav1.ObjectMeta{Name: "repo", Annotations: map[string]string{"console.kelos.dev/title": "ignored"}}},
	} {
		if title, detail := consoleResourceDisplay(object); title != "" || detail != "" {
			t.Errorf("%T: got title %q detail %q, want both empty", object, title, detail)
		}
	}
}

func TestFormatConsoleDuration(t *testing.T) {
	for _, test := range []struct {
		in   time.Duration
		want string
	}{
		{45 * time.Second, "45s"},
		{3*time.Minute + 5*time.Second, "3m 05s"},
		{2*time.Hour + 7*time.Minute, "2h 07m"},
	} {
		if got := formatConsoleDuration(test.in); got != test.want {
			t.Errorf("formatConsoleDuration(%v) = %q, want %q", test.in, got, test.want)
		}
	}
}

package sessionruntime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/utils/ptr"

	kelos "github.com/kelos-dev/kelos/api/v1alpha2"
	clientfake "github.com/kelos-dev/kelos/pkg/generated/clientset/versioned/fake"
)

func assertSessionUsage(t *testing.T, got *kelos.TaskUsage, input, output int64, cost string) {
	t.Helper()
	if got == nil || ptr.Deref(got.InputTokens, -1) != input || ptr.Deref(got.OutputTokens, -1) != output {
		t.Fatalf("usage = %+v, want %d input and %d output tokens", got, input, output)
	}
	if cost == "" {
		if got.CostUSD != nil {
			t.Fatalf("unexpected cost %s", got.CostUSD)
		}
	} else if got.CostUSD == nil || !got.CostUSD.Equal(resource.MustParse(cost)) {
		t.Fatalf("cost = %v, want %s USD", got.CostUSD, cost)
	}
}

func TestSessionUsagePublishRetryAndWorkspaceReset(t *testing.T) {
	ctx := t.Context()
	client := clientfake.NewSimpleClientset(&kelos.Session{
		ObjectMeta: metav1.ObjectMeta{Name: "chat", Namespace: "default"},
		Status:     kelos.SessionStatus{Phase: kelos.SessionPhaseReady, PodUID: "pod"},
	}).ApiV1alpha2().Sessions("default")
	publish, err := NewSessionStatusPublisher(client, "chat", "pod")
	if err != nil {
		t.Fatal(err)
	}
	g := testSubsessionGroup(t, subsessionStateDir(t))
	g.root.updateProviderRuntimeStatus(RuntimeStatus{Usage: &RuntimeUsage{
		InputTokens: 100, OutputTokens: 12, CostUSD: ptr.To(resource.MustParse("0.125")),
	}})
	lostResponse := errors.New("lost patch response")
	g.publish = func(ctx context.Context, status ObservedSessionStatus) error {
		if err := publish(ctx, status); err != nil {
			return err
		}
		return lostResponse
	}
	parent := g.publisher("")
	if err := parent(ctx, ObservedSessionStatus{}); !errors.Is(err, lostResponse) {
		t.Fatalf("first publish = %v", err)
	}
	g.publish = publish
	if err := parent(ctx, ObservedSessionStatus{}); err != nil {
		t.Fatal(err)
	}
	session, err := client.Get(ctx, "chat", metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	assertSessionUsage(t, session.Status.Usage, 100, 12, "0.125")

	// A reset leaves only the totals on the Session resource.
	reset := sessionUsage{Total: session.Status.Usage}
	if err := reset.restore(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	reset.observe("", &RuntimeUsage{InputTokens: 5, OutputTokens: 1, CostUSD: ptr.To(resource.MustParse("25m"))})
	assertSessionUsage(t, reset.Total, 105, 13, "0.15")
}

func TestSessionUsageCheckpointRetry(t *testing.T) {
	dir := t.TempDir()
	var usage sessionUsage
	if err := usage.restore(dir); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "usage.json")
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	step := &RuntimeUsage{InputTokens: 3, OutputTokens: 1, CostUSD: ptr.To(resource.MustParse("0"))}
	usage.observe("", step)
	if _, err := usage.checkpoint(); err == nil {
		t.Fatal("checkpoint succeeded over a directory")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	usage.observe("", step)
	if _, err := usage.checkpoint(); err != nil {
		t.Fatal(err)
	}
	var resumed sessionUsage
	if err := resumed.restore(dir); err != nil {
		t.Fatal(err)
	}
	assertSessionUsage(t, resumed.Total, 3, 1, "0")
	// OpenCode accumulates steps within a process, even on a retained workspace.
	resumed.observe("", step)
	assertSessionUsage(t, resumed.Total, 6, 2, "0")
}

func TestCodexSessionUsageAcrossSuspension(t *testing.T) {
	dir := subsessionStateDir(t)
	report := func(g *subsessionGroup, thread string, input, output int) {
		provider := &CodexProvider{threadID: thread, eventSink: g.root.events}
		provider.handleNotification("thread/tokenUsage/updated", json.RawMessage(fmt.Sprintf(
			`{"threadId":%q,"tokenUsage":{"total":{"inputTokens":%d,"outputTokens":%d},"last":{"totalTokens":2}}}`, thread, input, output)))
	}
	g := testSubsessionGroup(t, dir)
	report(g, "thread-1", 50, 8)
	report(g, "thread-1", 100, 10)
	g.close()
	g.root.journal.Close()

	resumed := testSubsessionGroup(t, dir)
	report(resumed, "thread-1", 100, 10)
	report(resumed, "thread-1", 60, 7)
	report(resumed, "thread-1", 120, 15)
	assertSessionUsage(t, resumed.usage.Total, 120, 15, "")
	report(resumed, "thread-2", 8, 2)
	assertSessionUsage(t, resumed.usage.Total, 128, 17, "")
}

func TestSessionUsageIncludesDeletedSubsessions(t *testing.T) {
	dir := subsessionStateDir(t)
	g := testSubsessionGroup(t, dir)
	g.root.updateProviderRuntimeStatus(RuntimeStatus{Usage: &RuntimeUsage{
		InputTokens: 20, OutputTokens: 8, CostUSD: ptr.To(resource.MustParse("0.4")),
	}})
	child, err := g.create("Review", "")
	if err != nil {
		t.Fatal(err)
	}
	server, err := g.get(child.ID)
	if err != nil {
		t.Fatal(err)
	}
	server.updateProviderRuntimeStatus(RuntimeStatus{Usage: &RuntimeUsage{
		sourceID: "child-thread", InputTokens: 10, OutputTokens: 2, CostUSD: ptr.To(resource.MustParse("0.05")),
	}})
	if err := g.remove(child.ID); err != nil {
		t.Fatal(err)
	}
	g.close()
	g.root.journal.Close()

	resumed := testSubsessionGroup(t, dir)
	assertSessionUsage(t, resumed.usage.Total, 30, 10, "0.45")
	if _, ok := resumed.usage.Conversations[child.ID]; ok {
		t.Fatal("deleted subsession still has a usage checkpoint")
	}
}

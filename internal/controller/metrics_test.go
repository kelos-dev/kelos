package controller

import (
	"context"
	"strings"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/cache"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	kelos "github.com/kelos-dev/kelos/api/v1alpha2"
)

func TestMetricsRegistered(t *testing.T) {
	// Verify all metrics are registered by checking they can be described
	tests := []struct {
		name      string
		collector prometheus.Collector
	}{
		{"taskCreatedTotal", taskCreatedTotal},
		{"taskCompletedTotal", taskCompletedTotal},
		{"taskDurationSeconds", taskDurationSeconds},
		{"reconcileErrorsTotal", reconcileErrorsTotal},
		{"taskCostUSD", taskCostUSD},
		{"taskInputTokens", taskInputTokens},
		{"taskOutputTokens", taskOutputTokens},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ch := make(chan *prometheus.Desc, 10)
			tt.collector.Describe(ch)
			close(ch)
			if len(ch) == 0 {
				t.Errorf("expected at least one descriptor for %s", tt.name)
			}
		})
	}
}

func TestTaskCreatedTotalCounter(t *testing.T) {
	taskCreatedTotal.WithLabelValues("default", "claude-code", "slack-general").Add(0)
	before := testutil.ToFloat64(taskCreatedTotal.WithLabelValues("default", "claude-code", "slack-general"))

	taskCreatedTotal.WithLabelValues("default", "claude-code", "slack-general").Inc()

	after := testutil.ToFloat64(taskCreatedTotal.WithLabelValues("default", "claude-code", "slack-general"))
	if after != before+1 {
		t.Errorf("expected taskCreatedTotal to increment by 1, got delta %f", after-before)
	}
}

func TestTaskCompletedTotalCounter(t *testing.T) {
	taskCompletedTotal.WithLabelValues("default", "claude-code", "slack-general", "Succeeded").Add(0)
	before := testutil.ToFloat64(taskCompletedTotal.WithLabelValues("default", "claude-code", "slack-general", "Succeeded"))

	taskCompletedTotal.WithLabelValues("default", "claude-code", "slack-general", "Succeeded").Inc()

	after := testutil.ToFloat64(taskCompletedTotal.WithLabelValues("default", "claude-code", "slack-general", "Succeeded"))
	if after != before+1 {
		t.Errorf("expected taskCompletedTotal to increment by 1, got delta %f", after-before)
	}
}

func TestTaskDurationSecondsHistogram(t *testing.T) {
	taskDurationSeconds.WithLabelValues("test-ns", "claude-code", "slack-general", "Succeeded").Observe(120.5)

	// Verify the histogram was observed by checking the underlying collector
	count := testutil.CollectAndCount(taskDurationSeconds)
	if count == 0 {
		t.Error("expected taskDurationSeconds to have collected metrics")
	}
}

func TestReconcileErrorsTotalCounter(t *testing.T) {
	reconcileErrorsTotal.WithLabelValues("task").Add(0)
	before := testutil.ToFloat64(reconcileErrorsTotal.WithLabelValues("task"))

	reconcileErrorsTotal.WithLabelValues("task").Inc()

	after := testutil.ToFloat64(reconcileErrorsTotal.WithLabelValues("task"))
	if after != before+1 {
		t.Errorf("expected reconcileErrorsTotal to increment by 1, got delta %f", after-before)
	}
}

func TestTaskCostUSDCounter(t *testing.T) {
	labels := []string{"cost-ns", "claude-code", "my-spawner", "opus"}
	taskCostUSD.WithLabelValues(labels...).Add(0)
	before := testutil.ToFloat64(taskCostUSD.WithLabelValues(labels...))

	taskCostUSD.WithLabelValues(labels...).Add(1.5)

	after := testutil.ToFloat64(taskCostUSD.WithLabelValues(labels...))
	if after != before+1.5 {
		t.Errorf("expected taskCostUSD to increase by 1.5, got delta %f", after-before)
	}
}

func TestTaskInputTokensCounter(t *testing.T) {
	labels := []string{"token-ns", "claude-code", "my-spawner", "opus"}
	taskInputTokens.WithLabelValues(labels...).Add(0)
	before := testutil.ToFloat64(taskInputTokens.WithLabelValues(labels...))

	taskInputTokens.WithLabelValues(labels...).Add(1000)

	after := testutil.ToFloat64(taskInputTokens.WithLabelValues(labels...))
	if after != before+1000 {
		t.Errorf("expected taskInputTokens to increase by 1000, got delta %f", after-before)
	}
}

func TestTaskOutputTokensCounter(t *testing.T) {
	labels := []string{"token-ns", "claude-code", "my-spawner", "opus"}
	taskOutputTokens.WithLabelValues(labels...).Add(0)
	before := testutil.ToFloat64(taskOutputTokens.WithLabelValues(labels...))

	taskOutputTokens.WithLabelValues(labels...).Add(500)

	after := testutil.ToFloat64(taskOutputTokens.WithLabelValues(labels...))
	if after != before+500 {
		t.Errorf("expected taskOutputTokens to increase by 500, got delta %f", after-before)
	}
}

func TestRecordCostTokenMetrics(t *testing.T) {
	tests := []struct {
		name       string
		task       *kelos.Task
		results    map[string]string
		wantCost   float64
		wantInput  float64
		wantOutput float64
	}{
		{
			name: "All metrics present",
			task: &kelos.Task{
				ObjectMeta: metav1.ObjectMeta{
					Namespace: "record-ns-1",
					Labels:    map[string]string{"kelos.dev/taskspawner": "spawner-1"},
				},
				Spec: kelos.TaskSpec{
					Type:  "claude-code",
					Model: "opus",
				},
			},
			results: map[string]string{
				"cost-usd":      "2.35",
				"input-tokens":  "15000",
				"output-tokens": "3000",
			},
			wantCost:   2.35,
			wantInput:  15000,
			wantOutput: 3000,
		},
		{
			name: "Only cost present",
			task: &kelos.Task{
				ObjectMeta: metav1.ObjectMeta{
					Namespace: "record-ns-2",
					Labels:    map[string]string{"kelos.dev/taskspawner": "spawner-2"},
				},
				Spec: kelos.TaskSpec{
					Type:  "claude-code",
					Model: "sonnet",
				},
			},
			results: map[string]string{
				"cost-usd": "0.50",
			},
			wantCost: 0.50,
		},
		{
			name: "No spawner label or model",
			task: &kelos.Task{
				ObjectMeta: metav1.ObjectMeta{
					Namespace: "record-ns-3",
				},
				Spec: kelos.TaskSpec{
					Type: "codex",
				},
			},
			results: map[string]string{
				"cost-usd":      "1.00",
				"input-tokens":  "5000",
				"output-tokens": "1000",
			},
			wantCost:   1.00,
			wantInput:  5000,
			wantOutput: 1000,
		},
		{
			name: "Invalid cost value is ignored",
			task: &kelos.Task{
				ObjectMeta: metav1.ObjectMeta{
					Namespace: "record-ns-4",
					Labels:    map[string]string{"kelos.dev/taskspawner": "spawner-4"},
				},
				Spec: kelos.TaskSpec{
					Type:  "claude-code",
					Model: "opus",
				},
			},
			results: map[string]string{
				"cost-usd":     "not-a-number",
				"input-tokens": "1000",
			},
			wantInput: 1000,
		},
		{
			name: "Negative values are ignored",
			task: &kelos.Task{
				ObjectMeta: metav1.ObjectMeta{
					Namespace: "record-ns-5",
					Labels:    map[string]string{"kelos.dev/taskspawner": "spawner-5"},
				},
				Spec: kelos.TaskSpec{
					Type:  "claude-code",
					Model: "opus",
				},
			},
			results: map[string]string{
				"cost-usd":      "-1.00",
				"input-tokens":  "-500",
				"output-tokens": "-200",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			spawner := tt.task.Labels["kelos.dev/taskspawner"]
			model := tt.task.Spec.Model
			labels := []string{tt.task.Namespace, tt.task.Spec.Type, spawner, model}

			// Record baseline
			costBefore := testutil.ToFloat64(taskCostUSD.WithLabelValues(labels...))
			inputBefore := testutil.ToFloat64(taskInputTokens.WithLabelValues(labels...))
			outputBefore := testutil.ToFloat64(taskOutputTokens.WithLabelValues(labels...))

			RecordCostTokenMetrics(tt.task, tt.results)

			costAfter := testutil.ToFloat64(taskCostUSD.WithLabelValues(labels...))
			inputAfter := testutil.ToFloat64(taskInputTokens.WithLabelValues(labels...))
			outputAfter := testutil.ToFloat64(taskOutputTokens.WithLabelValues(labels...))

			if delta := costAfter - costBefore; delta != tt.wantCost {
				t.Errorf("cost delta = %f, want %f", delta, tt.wantCost)
			}
			if delta := inputAfter - inputBefore; delta != tt.wantInput {
				t.Errorf("input tokens delta = %f, want %f", delta, tt.wantInput)
			}
			if delta := outputAfter - outputBefore; delta != tt.wantOutput {
				t.Errorf("output tokens delta = %f, want %f", delta, tt.wantOutput)
			}
		})
	}
}

func TestSessionUsageCollector(t *testing.T) {
	session := func(name, agent string, usage *kelos.TaskUsage) *kelos.Session {
		return &kelos.Session{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "dev"},
			Spec:       kelos.SessionSpec{Worker: kelos.WorkerSpec{Type: agent}},
			Status:     kelos.SessionStatus{Usage: usage},
		}
	}
	first := session("first", "claude-code", &kelos.TaskUsage{CostUSD: ptr.To(resource.MustParse("250m")), InputTokens: ptr.To[int64](20)})
	free := session("free", "claude-code", &kelos.TaskUsage{CostUSD: ptr.To(resource.MustParse("0"))})
	free.Namespace = "staging"
	free.Status.Phase = kelos.SessionPhaseSuspended
	cl := fake.NewClientBuilder().WithScheme(newTestScheme()).WithObjects(
		first, free,
		session("second", "claude-code", &kelos.TaskUsage{CostUSD: ptr.To(resource.MustParse("0.5")), InputTokens: ptr.To[int64](10), OutputTokens: ptr.To[int64](4)}),
		session("third", "codex", &kelos.TaskUsage{InputTokens: ptr.To[int64](13)}),
		session("waiting", "opencode", nil),
	).Build()
	collector := NewSessionUsageCollector(cl)
	const want = `# HELP kelos_session_cost_usd Reported cost in USD of existing Sessions
# TYPE kelos_session_cost_usd gauge
kelos_session_cost_usd{namespace="dev",type="claude-code"} 0.75
kelos_session_cost_usd{namespace="staging",type="claude-code"} 0
# HELP kelos_session_input_tokens Input tokens consumed by existing Sessions
# TYPE kelos_session_input_tokens gauge
kelos_session_input_tokens{namespace="dev",type="claude-code"} 30
kelos_session_input_tokens{namespace="dev",type="codex"} 13
# HELP kelos_session_output_tokens Output tokens produced by existing Sessions
# TYPE kelos_session_output_tokens gauge
kelos_session_output_tokens{namespace="dev",type="claude-code"} 4
`
	for range 2 {
		if err := testutil.CollectAndCompare(collector, strings.NewReader(want)); err != nil {
			t.Fatal(err)
		}
	}
	if err := cl.Delete(t.Context(), first); err != nil {
		t.Fatal(err)
	}
	if err := testutil.CollectAndCompare(collector, strings.NewReader(`# HELP kelos_session_cost_usd Reported cost in USD of existing Sessions
# TYPE kelos_session_cost_usd gauge
kelos_session_cost_usd{namespace="dev",type="claude-code"} 0.5
kelos_session_cost_usd{namespace="staging",type="claude-code"} 0
`), "kelos_session_cost_usd"); err != nil {
		t.Fatal(err)
	}
}

func TestSessionUsageCollectorBeforeCacheStart(t *testing.T) {
	cl := fake.NewClientBuilder().WithScheme(newTestScheme()).WithInterceptorFuncs(interceptor.Funcs{
		List: func(context.Context, client.WithWatch, client.ObjectList, ...client.ListOption) error {
			return &cache.ErrCacheNotStarted{}
		},
	}).Build()
	registry := prometheus.NewRegistry()
	registry.MustRegister(NewSessionUsageCollector(cl), prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "other_metric", Help: "Unrelated controller metric",
	}))
	if err := testutil.GatherAndCompare(registry, strings.NewReader(`# HELP other_metric Unrelated controller metric
# TYPE other_metric gauge
other_metric 0
`)); err != nil {
		t.Fatal(err)
	}
}

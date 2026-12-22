package controller

import (
	"context"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/metrics"

	kelos "github.com/kelos-dev/kelos/api/v1alpha2"
)

var (
	// taskCreatedTotal counts the total number of Tasks for which a Job was created.
	taskCreatedTotal = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "kelos_task_created_total",
			Help: "Total number of Tasks for which a Job was created",
		},
		[]string{"namespace", "type", "spawner"},
	)

	// taskCompletedTotal counts the total number of Tasks that reached a terminal phase.
	taskCompletedTotal = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "kelos_task_completed_total",
			Help: "Total number of Tasks that reached a terminal phase",
		},
		[]string{"namespace", "type", "spawner", "phase"},
	)

	// taskDurationSeconds records the duration of Task execution.
	taskDurationSeconds = prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "kelos_task_duration_seconds",
			Help:    "Duration of Task execution from start to completion",
			Buckets: []float64{30, 60, 120, 300, 600, 1200, 1800, 3600},
		},
		[]string{"namespace", "type", "spawner", "phase"},
	)

	// reconcileErrorsTotal counts the total number of reconciliation errors.
	reconcileErrorsTotal = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "kelos_reconcile_errors_total",
			Help: "Total number of reconciliation errors",
		},
		[]string{"controller"},
	)

	// taskCostUSD records the cost in USD of completed Tasks.
	taskCostUSD = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "kelos_task_cost_usd_total",
			Help: "Total cost in USD of completed Tasks",
		},
		[]string{"namespace", "type", "spawner", "model"},
	)

	// taskInputTokens records the total input tokens consumed by completed Tasks.
	taskInputTokens = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "kelos_task_input_tokens_total",
			Help: "Total input tokens consumed by completed Tasks",
		},
		[]string{"namespace", "type", "spawner", "model"},
	)

	// taskOutputTokens records the total output tokens consumed by completed Tasks.
	taskOutputTokens = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "kelos_task_output_tokens_total",
			Help: "Total output tokens consumed by completed Tasks",
		},
		[]string{"namespace", "type", "spawner", "model"},
	)
)

// recordTaskCompleted increments taskCompletedTotal for a Task that has just
// reached a terminal phase. Callers are responsible for the transition guard;
// this only owns the label tuple.
//
// taskCompletedTotal and taskDurationSeconds use positional label values, so a
// reordering of their label slices above would silently mislabel every series
// if the tuple were respelled at each call site. Both are built here instead.
func recordTaskCompleted(task *kelos.Task, phase kelos.TaskPhase) {
	taskCompletedTotal.WithLabelValues(task.Namespace, resolveTaskType(task), resolveTaskSpawner(task), string(phase)).Inc()
}

// observeTaskDuration records the execution duration of a Task that reached the
// given terminal phase.
func observeTaskDuration(task *kelos.Task, phase kelos.TaskPhase, seconds float64) {
	taskDurationSeconds.WithLabelValues(task.Namespace, resolveTaskType(task), resolveTaskSpawner(task), string(phase)).Observe(seconds)
}

func init() {
	metrics.Registry.MustRegister(
		taskCreatedTotal,
		taskCompletedTotal,
		taskDurationSeconds,
		reconcileErrorsTotal,
		taskCostUSD,
		taskInputTokens,
		taskOutputTokens,
	)
}

type sessionUsageCollector struct {
	reader              client.Reader
	cost, input, output *prometheus.Desc
}

// NewSessionUsageCollector sums the current Session statuses at each scrape.
// Gauges drop when Sessions are deleted and survive controller restarts.
func NewSessionUsageCollector(reader client.Reader) prometheus.Collector {
	labels := []string{"namespace", "type"}
	return &sessionUsageCollector{
		reader: reader,
		cost:   prometheus.NewDesc("kelos_session_cost_usd", "Reported cost in USD of existing Sessions", labels, nil),
		input:  prometheus.NewDesc("kelos_session_input_tokens", "Input tokens consumed by existing Sessions", labels, nil),
		output: prometheus.NewDesc("kelos_session_output_tokens", "Output tokens produced by existing Sessions", labels, nil),
	}
}

func (c *sessionUsageCollector) Describe(ch chan<- *prometheus.Desc) {
	ch <- c.cost
	ch <- c.input
	ch <- c.output
}

func (c *sessionUsageCollector) Collect(ch chan<- prometheus.Metric) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var sessions kelos.SessionList
	if err := c.reader.List(ctx, &sessions); err != nil {
		// A cold Session cache must not prevent scraping the other controller metrics.
		log.Log.Error(err, "Unable to collect Session usage metrics")
		return
	}
	type series struct {
		metric           *prometheus.Desc
		namespace, agent string
	}
	totals := map[series]float64{}
	for i := range sessions.Items {
		session := &sessions.Items[i]
		usage := session.Status.Usage
		if usage == nil {
			continue
		}
		namespace, agent := session.Namespace, session.Spec.Worker.Type
		if usage.CostUSD != nil {
			totals[series{c.cost, namespace, agent}] += usage.CostUSD.AsApproximateFloat64()
		}
		if usage.InputTokens != nil {
			totals[series{c.input, namespace, agent}] += float64(*usage.InputTokens)
		}
		if usage.OutputTokens != nil {
			totals[series{c.output, namespace, agent}] += float64(*usage.OutputTokens)
		}
	}
	for key, total := range totals {
		ch <- prometheus.MustNewConstMetric(key.metric, prometheus.GaugeValue, total, key.namespace, key.agent)
	}
}

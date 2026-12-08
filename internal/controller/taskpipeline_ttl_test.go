package controller

import (
	"context"
	"testing"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	kelos "github.com/kelos-dev/kelos/api/v1alpha2"
	"github.com/kelos-dev/kelos/internal/taskbuilder"
)

// finishedTaskPipeline returns a pipeline whose Succeeded condition turned
// True at finishedAt.
func finishedTaskPipeline(name string, ttl *int32, finishedAt time.Time) *kelos.TaskPipeline {
	pipeline := testTaskPipeline(name, []kelos.PipelineStage{
		{Name: "work", TaskTemplate: testPipelineTaskTemplate("Do the work")},
	})
	pipeline.Spec.TTLSecondsAfterFinished = ttl
	pipeline.Status.Phase = kelos.TaskPipelinePhaseSucceeded
	pipeline.Status.Conditions = []metav1.Condition{{
		Type:               kelos.TaskPipelineConditionSucceeded,
		Status:             metav1.ConditionTrue,
		Reason:             "Succeeded",
		Message:            "All pipeline stages succeeded",
		LastTransitionTime: metav1.NewTime(finishedAt),
	}}
	return pipeline
}

func TestTaskPipelineTTLExpired(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		name        string
		pipeline    *kelos.TaskPipeline
		wantExpired bool
		wantRequeue time.Duration
	}{
		{"no TTL", finishedTaskPipeline("no-ttl", nil, now.Add(-time.Hour)), false, 0},
		{"expired", finishedTaskPipeline("expired", int32Ptr(60), now.Add(-2*time.Minute)), true, 0},
		{"zero TTL", finishedTaskPipeline("zero", int32Ptr(0), now), true, 0},
		{"not yet expired", finishedTaskPipeline("waiting", int32Ptr(300), now.Add(-time.Minute)), false, 4 * time.Minute},
		{"running", func() *kelos.TaskPipeline {
			pipeline := finishedTaskPipeline("running", int32Ptr(0), now)
			pipeline.Status.Phase = kelos.TaskPipelinePhaseRunning
			return pipeline
		}(), false, 0},
		{"terminal without condition", func() *kelos.TaskPipeline {
			pipeline := finishedTaskPipeline("no-condition", int32Ptr(0), now)
			pipeline.Status.Conditions = nil
			return pipeline
		}(), false, 5 * time.Second},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			expired, requeue := taskPipelineTTLExpired(tt.pipeline, now)
			if expired != tt.wantExpired || requeue != tt.wantRequeue {
				t.Fatalf("taskPipelineTTLExpired() = (%v, %v), want (%v, %v)", expired, requeue, tt.wantExpired, tt.wantRequeue)
			}
		})
	}
}

func TestTaskPipelineReconcileDeletesExpiredPipeline(t *testing.T) {
	pipeline := finishedTaskPipeline("expired", int32Ptr(60), time.Now().Add(-2*time.Minute))
	reconciler, k8sClient := testTaskPipelineReconciler(t, pipeline)
	reconcileTaskPipeline(t, reconciler, pipeline)

	err := k8sClient.Get(context.Background(), client.ObjectKeyFromObject(pipeline), &kelos.TaskPipeline{})
	if !apierrors.IsNotFound(err) {
		t.Fatalf("Get() error = %v, want the expired TaskPipeline deleted", err)
	}
}

func TestTaskPipelineReconcileRequeuesUntilTTLExpires(t *testing.T) {
	pipeline := finishedTaskPipeline("waiting", int32Ptr(3600), time.Now())
	reconciler, k8sClient := testTaskPipelineReconciler(t, pipeline)
	result, err := reconciler.Reconcile(context.Background(), ctrl.Request{NamespacedName: client.ObjectKeyFromObject(pipeline)})
	if err != nil {
		t.Fatal(err)
	}
	if result.RequeueAfter <= 59*time.Minute || result.RequeueAfter > time.Hour {
		t.Fatalf("RequeueAfter = %v, want about one hour", result.RequeueAfter)
	}
	getTaskPipeline(t, k8sClient, pipeline.Name)
}

func TestTaskPipelineReconcileKeepsFinishedPipelineWithoutTTL(t *testing.T) {
	pipeline := finishedTaskPipeline("kept", nil, time.Now().Add(-24*time.Hour))
	reconciler, k8sClient := testTaskPipelineReconciler(t, pipeline)
	reconcileTaskPipeline(t, reconciler, pipeline)
	getTaskPipeline(t, k8sClient, pipeline.Name)
}

func TestTaskPipelineReconcileDeletesPipelineWithZeroTTLWhenItFinishes(t *testing.T) {
	pipeline := testTaskPipeline("zero-ttl", []kelos.PipelineStage{
		{Name: "work", TaskTemplate: testPipelineTaskTemplate("Do the work")},
	})
	pipeline.Spec.TTLSecondsAfterFinished = int32Ptr(0)
	reconciler, k8sClient := testTaskPipelineReconciler(t, pipeline)
	reconcileTaskPipeline(t, reconciler, pipeline)

	task := completePipelineStageTask(t, k8sClient, pipeline, "work", map[string]string{"summary": "done"})
	if owner := metav1.GetControllerOf(task); owner == nil || owner.Kind != "TaskPipeline" || owner.UID != pipeline.UID {
		t.Fatalf("child Task controller = %#v, want the TaskPipeline so deletion removes it", owner)
	}
	reconcileTaskPipeline(t, reconciler, pipeline)

	err := k8sClient.Get(context.Background(), client.ObjectKeyFromObject(pipeline), &kelos.TaskPipeline{})
	if !apierrors.IsNotFound(err) {
		t.Fatalf("Get() error = %v, want the TaskPipeline deleted once it succeeded", err)
	}
}

func TestTaskPipelineChildTasksCarryPipelineSpawnerLabel(t *testing.T) {
	spawned := testTaskPipeline("spawned", []kelos.PipelineStage{
		{Name: "work", TaskTemplate: testPipelineTaskTemplate("Do the work")},
	})
	spawned.Labels = map[string]string{taskbuilder.SpawnerLabel: "call-review"}
	manual := testTaskPipeline("manual", []kelos.PipelineStage{
		{Name: "solo", TaskTemplate: testPipelineTaskTemplate("Do the work")},
	})
	reconciler, k8sClient := testTaskPipelineReconciler(t, spawned, manual)
	reconcileTaskPipeline(t, reconciler, spawned)
	reconcileTaskPipeline(t, reconciler, manual)

	task := pipelineStageTask(t, k8sClient, spawned, "work")
	if task == nil {
		t.Fatal("work Task was not created")
	}
	if got := task.Labels[taskbuilder.PipelineSpawnerLabel]; got != "call-review" {
		t.Errorf("%s label = %q, want call-review", taskbuilder.PipelineSpawnerLabel, got)
	}
	if _, ok := task.Labels[taskbuilder.SpawnerLabel]; ok {
		t.Errorf("child Task has the %s label, which would count it as the spawner's own Task", taskbuilder.SpawnerLabel)
	}

	solo := pipelineStageTask(t, k8sClient, manual, "solo")
	if solo == nil {
		t.Fatal("solo Task was not created")
	}
	if _, ok := solo.Labels[taskbuilder.PipelineSpawnerLabel]; ok {
		t.Errorf("child Task of a pipeline without a spawner has the %s label", taskbuilder.PipelineSpawnerLabel)
	}
}

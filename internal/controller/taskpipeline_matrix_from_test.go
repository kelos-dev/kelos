package controller

import (
	"context"
	"encoding/base64"
	"sort"
	"strings"
	"testing"

	apiMeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	kelos "github.com/kelos-dev/kelos/api/v1alpha2"
)

const listItemsFrom = `{{index .Stages "list" 0 "Results" "response" | b64dec}}`

// dynamicMatrixPipeline lists items as JSON, fans out over them, then
// summarizes the fan-out's matrix values.
func dynamicMatrixPipeline(name string) *kelos.TaskPipeline {
	return testTaskPipeline(name, []kelos.PipelineStage{
		{Name: "list", TaskTemplate: testPipelineTaskTemplate("List the services as JSON")},
		{
			Name:         "review",
			Matrix:       &kelos.PipelineMatrix{ItemsFrom: listItemsFrom},
			TaskTemplate: testPipelineTaskTemplate("Review {{.Matrix.service}} ({{.Matrix.owner}})"),
		},
		{
			Name:         "summary",
			TaskTemplate: testPipelineTaskTemplate(`{{range .Stages.review}}{{.Matrix.service}} {{end}}`),
		},
	})
}

func encodedResponse(text string) map[string]string {
	return map[string]string{"response": base64.StdEncoding.EncodeToString([]byte(text))}
}

func pipelineStageTasks(t *testing.T, k8sClient client.Client, pipeline *kelos.TaskPipeline, stage string) []kelos.Task {
	t.Helper()
	var tasks kelos.TaskList
	if err := k8sClient.List(context.Background(), &tasks,
		client.InNamespace(pipeline.Namespace),
		client.MatchingLabels{taskPipelineStageLabel: stage},
	); err != nil {
		t.Fatal(err)
	}
	sort.Slice(tasks.Items, func(i, j int) bool {
		return pipelineTaskIndex(&tasks.Items[i]) < pipelineTaskIndex(&tasks.Items[j])
	})
	return tasks.Items
}

func pipelineStageStatus(pipeline *kelos.TaskPipeline, stage string) kelos.PipelineStageStatus {
	for _, status := range pipeline.Status.StageStatuses {
		if status.Name == stage {
			return status
		}
	}
	return kelos.PipelineStageStatus{}
}

func TestTaskPipelineReconcileExpandsMatrixItemsFrom(t *testing.T) {
	pipeline := dynamicMatrixPipeline("dynamic")
	reconciler, k8sClient := testTaskPipelineReconciler(t, pipeline)
	reconcileTaskPipeline(t, reconciler, pipeline)

	pending := getTaskPipeline(t, k8sClient, pipeline.Name)
	if status := pipelineStageStatus(pending, "review"); status.Total != 0 || status.Phase != kelos.TaskPhaseWaiting {
		t.Fatalf("unresolved review status = %#v, want Total 0 and Waiting", status)
	}

	completePipelineStageTask(t, k8sClient, pipeline, "list", encodedResponse(`
		[{"service": "api", "owner": "team-a"}, {"service": "web", "owner": "team-b"}]
	`))
	reconcileTaskPipeline(t, reconciler, pipeline)

	reviews := pipelineStageTasks(t, k8sClient, pipeline, "review")
	if len(reviews) != 2 {
		t.Fatalf("review Tasks = %d, want one per rendered item", len(reviews))
	}
	wantPrompts := []string{"Review api (team-a)", "Review web (team-b)"}
	for i, task := range reviews {
		if task.Spec.Prompt != wantPrompts[i] {
			t.Errorf("review Task %d prompt = %q, want %q", i, task.Spec.Prompt, wantPrompts[i])
		}
	}
	running := getTaskPipeline(t, k8sClient, pipeline.Name)
	if status := pipelineStageStatus(running, "review"); status.Total != 2 || status.Active != 2 {
		t.Fatalf("review status = %#v, want Total 2 and Active 2", status)
	}

	// A later reconcile re-renders the same items, so no Task is added or renamed.
	reconcileTaskPipeline(t, reconciler, pipeline)
	if again := pipelineStageTasks(t, k8sClient, pipeline, "review"); len(again) != 2 || again[0].Name != reviews[0].Name {
		t.Fatalf("review Tasks after a repeat reconcile = %#v, want the same two Tasks", again)
	}

	for i := range reviews {
		task := &reviews[i]
		now := metav1.Now()
		task.Status.Phase = kelos.TaskPhaseSucceeded
		task.Status.CompletionTime = &now
		task.Status.Results = map[string]string{"summary": "ok"}
		if err := k8sClient.Status().Update(context.Background(), task); err != nil {
			t.Fatal(err)
		}
	}
	reconcileTaskPipeline(t, reconciler, pipeline)

	summary := pipelineStageTask(t, k8sClient, pipeline, "summary")
	if summary == nil || summary.Spec.Prompt != "api web " {
		t.Fatalf("summary Task = %#v, want .Stages.review[].Matrix from the rendered items", summary)
	}
}

func TestTaskPipelineReconcileSkipsEmptyMatrixItemsFrom(t *testing.T) {
	pipeline := dynamicMatrixPipeline("dynamic-empty")
	reconciler, k8sClient := testTaskPipelineReconciler(t, pipeline)
	reconcileTaskPipeline(t, reconciler, pipeline)

	completePipelineStageTask(t, k8sClient, pipeline, "list", encodedResponse(" [] \n"))
	reconcileTaskPipeline(t, reconciler, pipeline)

	if tasks := pipelineStageTasks(t, k8sClient, pipeline, "review"); len(tasks) != 0 {
		t.Fatalf("review Tasks = %d, want none for an empty list", len(tasks))
	}
	summary := pipelineStageTask(t, k8sClient, pipeline, "summary")
	if summary == nil || summary.Spec.Prompt != "" {
		t.Fatalf("summary Task = %#v, want it created with an empty review list", summary)
	}
	updated := getTaskPipeline(t, k8sClient, pipeline.Name)
	if status := pipelineStageStatus(updated, "review"); status.Phase != kelos.PipelineStagePhaseSkipped || status.Total != 0 {
		t.Fatalf("review status = %#v, want Skipped with Total 0", status)
	}
}

func TestTaskPipelineReconcileFailsInvalidMatrixItemsFrom(t *testing.T) {
	tooMany := "[" + strings.Repeat(`{"service": "x"},`, maxPipelineStageTasks) + `{"service": "x"}]`
	tooManyKeys := `[{`
	for i := 0; i <= maxPipelineMatrixItemKeys; i++ {
		if i > 0 {
			tooManyKeys += ","
		}
		tooManyKeys += `"k` + strings.Repeat("x", i) + `": "v"`
	}
	tooManyKeys += `}]`
	tests := []struct {
		name     string
		response string
		want     string
	}{
		{"invalid JSON", `services: api, web`, "matrix itemsFrom did not render valid JSON"},
		{"object", `{"service": "api"}`, "matrix itemsFrom must render a JSON array of objects"},
		{"null", `null`, "matrix itemsFrom must render a JSON array of objects"},
		{"non-object item", `["api"]`, "matrix itemsFrom item 0 is not a JSON object"},
		{"non-string value", `[{"service": "api", "replicas": 3}]`, `matrix itemsFrom item 0 value "replicas" is not a string`},
		{"empty item", `[{}]`, "matrix item 0 must not be empty"},
		{"mismatched keys", `[{"service": "api"}, {"name": "web"}]`, "matrix item 1 must define the same keys as item 0"},
		{"too many items", tooMany, "matrix contains more than the maximum of 256 items"},
		{"too many keys", tooManyKeys, "matrix item 0 has more than the maximum of 16 keys"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pipeline := dynamicMatrixPipeline("dynamic-invalid")
			reconciler, k8sClient := testTaskPipelineReconciler(t, pipeline)
			reconcileTaskPipeline(t, reconciler, pipeline)

			completePipelineStageTask(t, k8sClient, pipeline, "list", encodedResponse(tt.response))
			reconcileTaskPipeline(t, reconciler, pipeline)

			if tasks := pipelineStageTasks(t, k8sClient, pipeline, "review"); len(tasks) != 0 {
				t.Fatalf("review Tasks = %d, want none for an invalid list", len(tasks))
			}
			updated := getTaskPipeline(t, k8sClient, pipeline.Name)
			if updated.Status.Phase != kelos.TaskPipelinePhaseFailed {
				t.Fatalf("pipeline phase = %q, want Failed", updated.Status.Phase)
			}
			succeeded := apiMeta.FindStatusCondition(updated.Status.Conditions, kelos.TaskPipelineConditionSucceeded)
			if succeeded == nil || !strings.Contains(succeeded.Message, `Stage "review" failed: `) || !strings.Contains(succeeded.Message, tt.want) {
				t.Fatalf("Succeeded condition = %#v, want a review stage failure containing %q", succeeded, tt.want)
			}
		})
	}
}

func TestTaskPipelineReconcileFailsMatrixItemsFromRenderError(t *testing.T) {
	pipeline := dynamicMatrixPipeline("dynamic-render")
	reconciler, k8sClient := testTaskPipelineReconciler(t, pipeline)
	reconcileTaskPipeline(t, reconciler, pipeline)

	completePipelineStageTask(t, k8sClient, pipeline, "list", map[string]string{"summary": "no response key"})
	reconcileTaskPipeline(t, reconciler, pipeline)

	updated := getTaskPipeline(t, k8sClient, pipeline.Name)
	succeeded := apiMeta.FindStatusCondition(updated.Status.Conditions, kelos.TaskPipelineConditionSucceeded)
	if updated.Status.Phase != kelos.TaskPipelinePhaseFailed || succeeded == nil ||
		!strings.Contains(succeeded.Message, "rendering matrix itemsFrom") {
		t.Fatalf("pipeline = %q with condition %#v, want Failed on the itemsFrom render error", updated.Status.Phase, succeeded)
	}
}

func TestTaskPipelineReconcileEvaluatesWhenBeforeItemsFrom(t *testing.T) {
	pipeline := dynamicMatrixPipeline("dynamic-when")
	pipeline.Spec.Stages[1].When = []kelos.PipelineWhenExpression{{
		Input:    "skip",
		Operator: kelos.PipelineWhenOperatorIn,
		Values:   []string{"run"},
	}}
	reconciler, k8sClient := testTaskPipelineReconciler(t, pipeline)
	reconcileTaskPipeline(t, reconciler, pipeline)

	// The list is invalid, but the stage is skipped before itemsFrom renders.
	completePipelineStageTask(t, k8sClient, pipeline, "list", encodedResponse("not JSON"))
	reconcileTaskPipeline(t, reconciler, pipeline)

	updated := getTaskPipeline(t, k8sClient, pipeline.Name)
	if status := pipelineStageStatus(updated, "review"); status.Phase != kelos.PipelineStagePhaseSkipped {
		t.Fatalf("review status = %#v, want Skipped by its when expression", status)
	}
	if pipelineStageTask(t, k8sClient, pipeline, "summary") == nil {
		t.Fatal("summary Task was not created after the skipped stage")
	}
}

func TestValidateTaskPipelineMatrixItemsFrom(t *testing.T) {
	badTemplate := dynamicMatrixPipeline("bad-items-from")
	badTemplate.Spec.Stages[1].Matrix.ItemsFrom = "{{.Stages"
	if err := validateTaskPipeline(badTemplate); err == nil || !strings.Contains(err.Error(), `stage "review" matrix itemsFrom`) {
		t.Fatalf("validateTaskPipeline() error = %v, want an itemsFrom template error", err)
	}

	both := dynamicMatrixPipeline("both-items")
	both.Spec.Stages[1].Matrix.Items = []map[string]string{{"service": "api"}}
	if err := validateTaskPipeline(both); err == nil || !strings.Contains(err.Error(), "exactly one of items or itemsFrom") {
		t.Fatalf("validateTaskPipeline() error = %v, want an items/itemsFrom conflict", err)
	}

	if err := validateTaskPipeline(dynamicMatrixPipeline("valid")); err != nil {
		t.Fatalf("validateTaskPipeline() error = %v, want nil", err)
	}
}

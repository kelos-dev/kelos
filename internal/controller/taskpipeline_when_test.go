package controller

import (
	"context"
	"encoding/base64"
	"strings"
	"testing"
	"time"

	apiMeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	kelos "github.com/kelos-dev/kelos/api/v1alpha2"
)

const routeWhenInput = `{{index .Stages "route" 0 "Results" "response" | b64dec}}`

// routedPipeline returns a pipeline whose route stage selects one of two
// branches, with a fallback stage for any other answer.
func routedPipeline(name string) *kelos.TaskPipeline {
	return testTaskPipeline(name, []kelos.PipelineStage{
		{Name: "route", TaskTemplate: testPipelineTaskTemplate("Answer docs, incident, or none")},
		{
			Name: "docs",
			When: []kelos.PipelineWhenExpression{{
				Input:    routeWhenInput,
				Operator: kelos.PipelineWhenOperatorIn,
				Values:   []string{"docs"},
			}},
			TaskTemplate: testPipelineTaskTemplate(`Handle the docs request routed as {{index .Stages "route" 0 "Results" "response" | b64dec}}`),
		},
		{
			Name: "incident",
			When: []kelos.PipelineWhenExpression{{
				Input:    routeWhenInput,
				Operator: kelos.PipelineWhenOperatorIn,
				Values:   []string{"incident"},
			}},
			TaskTemplate: testPipelineTaskTemplate("Handle the incident"),
		},
		{
			Name: "fallback",
			When: []kelos.PipelineWhenExpression{{
				Input:    routeWhenInput,
				Operator: kelos.PipelineWhenOperatorNotIn,
				Values:   []string{"docs", "incident"},
			}},
			TaskTemplate: testPipelineTaskTemplate("Explain that no team handles this"),
		},
	})
}

func TestTaskPipelineReconcileRunsOnlyMatchingConditionalStage(t *testing.T) {
	pipeline := routedPipeline("routed")
	reconciler, k8sClient := testTaskPipelineReconciler(t, pipeline)
	reconcileTaskPipeline(t, reconciler, pipeline)

	completePipelineStageTask(t, k8sClient, pipeline, "route", map[string]string{
		"response": base64.StdEncoding.EncodeToString([]byte("docs\n")),
	})
	reconcileTaskPipeline(t, reconciler, pipeline)

	docs := pipelineStageTask(t, k8sClient, pipeline, "docs")
	if docs == nil {
		t.Fatal("docs Task was not created")
	}
	if docs.Spec.Prompt != "Handle the docs request routed as docs\n" {
		t.Fatalf("docs prompt = %q", docs.Spec.Prompt)
	}
	if pipelineStageTask(t, k8sClient, pipeline, "incident") != nil {
		t.Fatal("incident Task was created before the docs stage finished")
	}

	completePipelineStageTask(t, k8sClient, pipeline, "docs", map[string]string{"summary": "done"})
	reconcileTaskPipeline(t, reconciler, pipeline)

	for _, stage := range []string{"incident", "fallback"} {
		if pipelineStageTask(t, k8sClient, pipeline, stage) != nil {
			t.Errorf("%s Task was created, want the stage skipped", stage)
		}
	}
	updated := getTaskPipeline(t, k8sClient, pipeline.Name)
	if updated.Status.Phase != kelos.TaskPipelinePhaseSucceeded {
		t.Fatalf("pipeline phase = %q, want %q", updated.Status.Phase, kelos.TaskPipelinePhaseSucceeded)
	}
	wantPhases := map[string]kelos.TaskPhase{
		"route":    kelos.TaskPhaseSucceeded,
		"docs":     kelos.TaskPhaseSucceeded,
		"incident": kelos.PipelineStagePhaseSkipped,
		"fallback": kelos.PipelineStagePhaseSkipped,
	}
	for _, status := range updated.Status.StageStatuses {
		if status.Phase != wantPhases[status.Name] {
			t.Errorf("stage %q phase = %q, want %q", status.Name, status.Phase, wantPhases[status.Name])
		}
		if status.Phase == kelos.PipelineStagePhaseSkipped && status.Total != 0 {
			t.Errorf("skipped stage %q total = %d, want 0", status.Name, status.Total)
		}
	}
	succeeded := apiMeta.FindStatusCondition(updated.Status.Conditions, kelos.TaskPipelineConditionSucceeded)
	if succeeded == nil || succeeded.Status != metav1.ConditionTrue || succeeded.Message != "All pipeline stages succeeded or were skipped" {
		t.Fatalf("Succeeded condition = %#v, want True with skipped stages reported", succeeded)
	}
}

func TestTaskPipelineReconcileRunsNotInFallbackForUnknownAnswer(t *testing.T) {
	pipeline := routedPipeline("fallback")
	reconciler, k8sClient := testTaskPipelineReconciler(t, pipeline)
	reconcileTaskPipeline(t, reconciler, pipeline)

	completePipelineStageTask(t, k8sClient, pipeline, "route", map[string]string{
		"response": base64.StdEncoding.EncodeToString([]byte("billing")),
	})
	reconcileTaskPipeline(t, reconciler, pipeline)

	for _, stage := range []string{"docs", "incident"} {
		if pipelineStageTask(t, k8sClient, pipeline, stage) != nil {
			t.Errorf("%s Task was created for an unknown answer", stage)
		}
	}
	if pipelineStageTask(t, k8sClient, pipeline, "fallback") == nil {
		t.Fatal("fallback Task was not created")
	}
	updated := getTaskPipeline(t, k8sClient, pipeline.Name)
	if updated.Status.Phase != kelos.TaskPipelinePhaseRunning {
		t.Fatalf("pipeline phase = %q, want %q", updated.Status.Phase, kelos.TaskPipelinePhaseRunning)
	}
}

func TestTaskPipelineReconcileRequiresEveryWhenExpression(t *testing.T) {
	tests := []struct {
		name    string
		results map[string]string
	}{
		{name: "first-unmet", results: map[string]string{"tests": "failed", "risk": "low"}},
		{name: "second-unmet", results: map[string]string{"tests": "passed", "risk": "high"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pipeline := testTaskPipeline("all-when-"+tt.name, []kelos.PipelineStage{
				{Name: "check", TaskTemplate: testPipelineTaskTemplate("Check the change")},
				{
					Name: "deploy",
					When: []kelos.PipelineWhenExpression{
						{
							Input:    `{{index .Stages "check" 0 "Results" "tests"}}`,
							Operator: kelos.PipelineWhenOperatorIn,
							Values:   []string{"passed"},
						},
						{
							Input:    `{{index .Stages "check" 0 "Results" "risk"}}`,
							Operator: kelos.PipelineWhenOperatorNotIn,
							Values:   []string{"high"},
						},
					},
					TaskTemplate: testPipelineTaskTemplate("Deploy the change"),
				},
			})
			reconciler, k8sClient := testTaskPipelineReconciler(t, pipeline)
			reconcileTaskPipeline(t, reconciler, pipeline)

			completePipelineStageTask(t, k8sClient, pipeline, "check", tt.results)
			reconcileTaskPipeline(t, reconciler, pipeline)

			if pipelineStageTask(t, k8sClient, pipeline, "deploy") != nil {
				t.Fatal("deploy Task was created although one when expression was not met")
			}
			updated := getTaskPipeline(t, k8sClient, pipeline.Name)
			if updated.Status.Phase != kelos.TaskPipelinePhaseSucceeded {
				t.Fatalf("pipeline phase = %q, want %q", updated.Status.Phase, kelos.TaskPipelinePhaseSucceeded)
			}
			if updated.Status.StageStatuses[1].Phase != kelos.PipelineStagePhaseSkipped {
				t.Fatalf("deploy stage phase = %q, want %q", updated.Status.StageStatuses[1].Phase, kelos.PipelineStagePhaseSkipped)
			}
		})
	}
}

func TestTaskPipelineReconcileKeepsSkipDecision(t *testing.T) {
	pipeline := testTaskPipeline("sticky-skip", []kelos.PipelineStage{
		{Name: "route", TaskTemplate: testPipelineTaskTemplate("Pick a route")},
		{
			Name: "optional",
			When: []kelos.PipelineWhenExpression{{
				Input:    `{{index .Stages "route" 0 "Results" "route"}}`,
				Operator: kelos.PipelineWhenOperatorIn,
				Values:   []string{"optional"},
			}},
			TaskTemplate: testPipelineTaskTemplate("Run the optional work"),
		},
		{Name: "finish", TaskTemplate: testPipelineTaskTemplate("Finish")},
	})
	reconciler, k8sClient := testTaskPipelineReconciler(t, pipeline)
	reconcileTaskPipeline(t, reconciler, pipeline)

	route := completePipelineStageTask(t, k8sClient, pipeline, "route", map[string]string{"route": "other"})
	reconcileTaskPipeline(t, reconciler, pipeline)
	if pipelineStageTask(t, k8sClient, pipeline, "finish") == nil {
		t.Fatal("finish Task was not created after the optional stage was skipped")
	}

	route.Status.Results = map[string]string{"route": "optional"}
	if err := k8sClient.Status().Update(context.Background(), route); err != nil {
		t.Fatal(err)
	}
	reconcileTaskPipeline(t, reconciler, pipeline)

	if pipelineStageTask(t, k8sClient, pipeline, "optional") != nil {
		t.Fatal("optional Task was created after its skip was recorded")
	}
	updated := getTaskPipeline(t, k8sClient, pipeline.Name)
	if updated.Status.StageStatuses[1].Phase != kelos.PipelineStagePhaseSkipped {
		t.Fatalf("optional stage phase = %q, want %q", updated.Status.StageStatuses[1].Phase, kelos.PipelineStagePhaseSkipped)
	}
}

func TestTaskPipelineReconcileFailsOnWhenRenderError(t *testing.T) {
	pipeline := testTaskPipeline("when-error", []kelos.PipelineStage{
		{Name: "route", TaskTemplate: testPipelineTaskTemplate("Pick a route")},
		{
			Name: "docs",
			When: []kelos.PipelineWhenExpression{{
				Input:    `{{index .Stages "route" 0 "Results" "route"}}`,
				Operator: kelos.PipelineWhenOperatorIn,
				Values:   []string{"docs"},
			}},
			TaskTemplate: testPipelineTaskTemplate("Handle docs"),
		},
	})
	reconciler, k8sClient := testTaskPipelineReconciler(t, pipeline)
	reconcileTaskPipeline(t, reconciler, pipeline)

	// Without results the missing key is retryable until the output capture
	// grace period has passed, so move completion outside that window.
	route := completePipelineStageTask(t, k8sClient, pipeline, "route", nil)
	completionTime := metav1.NewTime(time.Now().Add(-outputRetryWindow - time.Second))
	route.Status.CompletionTime = &completionTime
	if err := k8sClient.Status().Update(context.Background(), route); err != nil {
		t.Fatal(err)
	}
	reconcileTaskPipeline(t, reconciler, pipeline)

	if pipelineStageTask(t, k8sClient, pipeline, "docs") != nil {
		t.Fatal("docs Task was created although its when expression could not be rendered")
	}
	updated := getTaskPipeline(t, k8sClient, pipeline.Name)
	if updated.Status.Phase != kelos.TaskPipelinePhaseFailed {
		t.Fatalf("pipeline phase = %q, want %q", updated.Status.Phase, kelos.TaskPipelinePhaseFailed)
	}
	if updated.Status.StageStatuses[1].Phase != kelos.TaskPhaseFailed {
		t.Fatalf("docs stage phase = %q, want %q", updated.Status.StageStatuses[1].Phase, kelos.TaskPhaseFailed)
	}
	succeeded := apiMeta.FindStatusCondition(updated.Status.Conditions, kelos.TaskPipelineConditionSucceeded)
	if succeeded == nil || !strings.Contains(succeeded.Message, `key "route" is not present`) {
		t.Fatalf("Succeeded condition = %#v", succeeded)
	}
}

func TestTaskPipelineReconcileSkipsLeadingStageWithConstantWhen(t *testing.T) {
	pipeline := testTaskPipeline("disabled-first-stage", []kelos.PipelineStage{
		{
			Name: "disabled",
			When: []kelos.PipelineWhenExpression{{
				Input:    "off",
				Operator: kelos.PipelineWhenOperatorIn,
				Values:   []string{"on"},
			}},
			TaskTemplate: testPipelineTaskTemplate("Never runs"),
		},
		{Name: "work", TaskTemplate: testPipelineTaskTemplate("Do the work")},
	})
	reconciler, k8sClient := testTaskPipelineReconciler(t, pipeline)
	reconcileTaskPipeline(t, reconciler, pipeline)

	if pipelineStageTask(t, k8sClient, pipeline, "disabled") != nil {
		t.Fatal("disabled Task was created")
	}
	if pipelineStageTask(t, k8sClient, pipeline, "work") == nil {
		t.Fatal("work Task was not created after the leading stage was skipped")
	}
}

func TestValidateTaskPipelineRejectsInvalidWhenTemplate(t *testing.T) {
	pipeline := testTaskPipeline("bad-when", []kelos.PipelineStage{{
		Name: "work",
		When: []kelos.PipelineWhenExpression{{
			Input:    "{{.Stages",
			Operator: kelos.PipelineWhenOperatorIn,
			Values:   []string{"x"},
		}},
		TaskTemplate: testPipelineTaskTemplate("Do the work"),
	}})
	err := validateTaskPipeline(pipeline)
	if err == nil || !strings.Contains(err.Error(), `stage "work" when expression 0 input`) {
		t.Fatalf("validateTaskPipeline() error = %v, want a when expression input error", err)
	}
}

func TestBase64DecodeTemplateValueRejectsInvalidInput(t *testing.T) {
	if _, err := base64DecodeTemplateValue("not base64!"); err == nil {
		t.Fatal("base64DecodeTemplateValue() error = nil, want an error")
	}
}

// completePipelineStageTask marks the single Task of a stage as succeeded with
// the given results and returns the updated Task.
func completePipelineStageTask(
	t *testing.T,
	k8sClient client.Client,
	pipeline *kelos.TaskPipeline,
	stage string,
	results map[string]string,
) *kelos.Task {
	t.Helper()
	task := pipelineStageTask(t, k8sClient, pipeline, stage)
	if task == nil {
		t.Fatalf("stage %q has no Task", stage)
	}
	now := metav1.Now()
	task.Status.Phase = kelos.TaskPhaseSucceeded
	task.Status.CompletionTime = &now
	task.Status.Results = results
	if err := k8sClient.Status().Update(context.Background(), task); err != nil {
		t.Fatal(err)
	}
	return task
}

func pipelineStageTask(t *testing.T, k8sClient client.Client, pipeline *kelos.TaskPipeline, stage string) *kelos.Task {
	t.Helper()
	var tasks kelos.TaskList
	if err := k8sClient.List(context.Background(), &tasks,
		client.InNamespace(pipeline.Namespace),
		client.MatchingLabels{taskPipelineStageLabel: stage},
	); err != nil {
		t.Fatal(err)
	}
	if len(tasks.Items) == 0 {
		return nil
	}
	return &tasks.Items[0]
}

func TestTaskPipelineReconcileRendersParams(t *testing.T) {
	pipeline := testTaskPipeline("params", []kelos.PipelineStage{
		{Name: "route", TaskTemplate: testPipelineTaskTemplate("Route: {{.Params.Body}}")},
		{
			Name: "docs",
			When: []kelos.PipelineWhenExpression{{
				Input:    `{{.Params.Kind}}`,
				Operator: kelos.PipelineWhenOperatorIn,
				Values:   []string{"SlackMessage"},
			}},
			TaskTemplate: testPipelineTaskTemplate("Answer {{.Params.Body}}"),
		},
	})
	pipeline.Spec.Params = map[string]string{"Body": "How do I rotate keys?", "Kind": "SlackMessage"}
	reconciler, k8sClient := testTaskPipelineReconciler(t, pipeline)
	reconcileTaskPipeline(t, reconciler, pipeline)

	route := pipelineStageTask(t, k8sClient, pipeline, "route")
	if route == nil || route.Spec.Prompt != "Route: How do I rotate keys?" {
		t.Fatalf("route Task = %#v, want the prompt rendered with params", route)
	}
	completePipelineStageTask(t, k8sClient, pipeline, "route", map[string]string{"summary": "routed"})
	reconcileTaskPipeline(t, reconciler, pipeline)

	docs := pipelineStageTask(t, k8sClient, pipeline, "docs")
	if docs == nil || docs.Spec.Prompt != "Answer How do I rotate keys?" {
		t.Fatalf("docs Task = %#v, want the when expression met and the prompt rendered with params", docs)
	}
}

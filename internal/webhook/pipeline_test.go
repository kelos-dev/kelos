package webhook

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	kelos "github.com/kelos-dev/kelos/api/v1alpha2"
	"github.com/kelos-dev/kelos/internal/taskbuilder"
)

const genericPipelineDeliveryID = "generic-notion-page-abc-123"

func genericPipelineSpawner() *kelos.TaskSpawner {
	return &kelos.TaskSpawner{
		ObjectMeta: metav1.ObjectMeta{Name: "notion-pipeline", Namespace: "default", UID: "pipeline-uid"},
		Spec: kelos.TaskSpawnerSpec{
			When: kelos.When{GenericWebhook: &kelos.GenericWebhook{
				Source: "notion",
				FieldMapping: map[string]string{
					"id":    "$.data.id",
					"title": "$.data.properties.Name.title[0].plain_text",
				},
			}},
			PipelineTemplate: &kelos.TaskSpawnerPipelineTemplate{Stages: []kelos.PipelineStage{{
				Name: "triage",
				TaskTemplate: kelos.PipelineTaskTemplate{
					WorkerPoolRef: &kelos.WorkerPoolReference{Name: "triage"},
					Prompt:        "Triage {{.Params.title}}",
				},
			}}},
		},
	}
}

func listTaskPipelines(t *testing.T, handler *WebhookHandler) []kelos.TaskPipeline {
	t.Helper()
	var pipelines kelos.TaskPipelineList
	if err := handler.client.List(context.Background(), &pipelines); err != nil {
		t.Fatal(err)
	}
	return pipelines.Items
}

func TestGenericServeHTTP_CreatesTaskPipelineForPipelineTemplate(t *testing.T) {
	spawner := genericPipelineSpawner()
	handler := newGenericTestHandler(t, spawner)

	req := httptest.NewRequest(http.MethodPost, "/webhook/notion", bytes.NewReader([]byte(genericNotionPayload)))
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rr.Code, http.StatusOK)
	}

	var tasks kelos.TaskList
	if err := handler.client.List(context.Background(), &tasks); err != nil {
		t.Fatal(err)
	}
	if len(tasks.Items) != 0 {
		t.Fatalf("created %d Tasks, want none for a pipelineTemplate spawner", len(tasks.Items))
	}
	pipelines := listTaskPipelines(t, handler)
	if len(pipelines) != 1 {
		t.Fatalf("created %d TaskPipelines, want 1", len(pipelines))
	}
	pipeline := pipelines[0]
	if want := webhookSpawnName(spawner.Name, "notion", genericPipelineDeliveryID); pipeline.Name != want {
		t.Errorf("TaskPipeline name = %q, want the default webhook spawn name %q", pipeline.Name, want)
	}
	wantParams := map[string]string{
		"id": "page-abc-123", "ID": "page-abc-123",
		"title": "Fix login bug", "Title": "Fix login bug",
		"Body": "", "URL": "", "Kind": "GenericWebhook",
	}
	if len(pipeline.Spec.Params) != len(wantParams) {
		t.Errorf("params = %#v, want %#v", pipeline.Spec.Params, wantParams)
	}
	for key, value := range wantParams {
		if got, ok := pipeline.Spec.Params[key]; !ok || got != value {
			t.Errorf("params[%q] = %q (present %v), want %q", key, got, ok, value)
		}
	}
	if len(pipeline.Spec.Stages) != 1 || pipeline.Spec.Stages[0].Name != "triage" {
		t.Errorf("stages = %#v, want the template stages", pipeline.Spec.Stages)
	}
	if pipeline.Labels[taskbuilder.SpawnerLabel] != spawner.Name {
		t.Errorf("spawner label = %q, want %q", pipeline.Labels[taskbuilder.SpawnerLabel], spawner.Name)
	}
	owner := metav1.GetControllerOf(&pipeline)
	if owner == nil || owner.UID != spawner.UID || owner.Kind != "TaskSpawner" {
		t.Errorf("controller owner = %#v, want TaskSpawner %s", owner, spawner.UID)
	}
}

func TestGenericProcessWebhook_DeduplicatesOwnedTaskPipeline(t *testing.T) {
	handler := newGenericTestHandler(t, genericPipelineSpawner())
	ctx := context.Background()

	created, err := handler.processWebhook(ctx, "notion", []byte(genericNotionPayload), genericPipelineDeliveryID, nil, nil)
	if err != nil || !created {
		t.Fatalf("first delivery = (%v, %v), want a created TaskPipeline", created, err)
	}
	created, err = handler.processWebhook(ctx, "notion", []byte(genericNotionPayload), genericPipelineDeliveryID, nil, nil)
	if err != nil || created {
		t.Fatalf("repeated delivery = (%v, %v), want deduplication with no error", created, err)
	}
	if pipelines := listTaskPipelines(t, handler); len(pipelines) != 1 {
		t.Fatalf("TaskPipelines = %d, want 1 after a repeated delivery", len(pipelines))
	}
}

func TestGenericProcessWebhook_TaskPipelineNameCollisionErrors(t *testing.T) {
	spawner := genericPipelineSpawner()
	name := webhookSpawnName(spawner.Name, "notion", genericPipelineDeliveryID)
	unrelated := &kelos.TaskPipeline{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
		Spec: kelos.TaskPipelineSpec{Stages: []kelos.PipelineStage{{
			Name:         "other",
			TaskTemplate: kelos.PipelineTaskTemplate{WorkerPoolRef: &kelos.WorkerPoolReference{Name: "other"}, Prompt: "other"},
		}}},
	}
	handler := newGenericTestHandler(t, spawner, unrelated)

	_, err := handler.processWebhook(context.Background(), "notion", []byte(genericNotionPayload), genericPipelineDeliveryID, nil, nil)
	if err == nil || !strings.Contains(err.Error(), "TaskPipeline "+name+" name collides") {
		t.Fatalf("processWebhook() error = %v, want a collision error naming TaskPipeline %s", err, name)
	}
}

func TestGenericServeHTTP_MaxConcurrencyDropsPipelineEvent(t *testing.T) {
	spawner := genericPipelineSpawner()
	maxConcurrency := int32(1)
	spawner.Spec.MaxConcurrency = &maxConcurrency
	spawner.Status.ActiveTasks = 1
	handler := newGenericTestHandler(t, spawner)

	req := httptest.NewRequest(http.MethodPost, "/webhook/notion", bytes.NewReader([]byte(genericNotionPayload)))
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rr.Code, http.StatusOK)
	}
	if pipelines := listTaskPipelines(t, handler); len(pipelines) != 0 {
		t.Fatalf("created %d TaskPipelines at max concurrency, want none", len(pipelines))
	}
}

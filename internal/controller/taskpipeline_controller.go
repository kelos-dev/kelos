package controller

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"text/template"
	"time"
	"unicode/utf8"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	apiMeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/util/validation"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/log"

	kelos "github.com/kelos-dev/kelos/api/v1alpha2"
	"github.com/kelos-dev/kelos/internal/taskbuilder"
)

const (
	taskPipelineLabel      = "kelos.dev/taskpipeline"
	taskPipelineStageLabel = "kelos.dev/taskpipeline-stage"
	taskPipelineIndexLabel = "kelos.dev/taskpipeline-index"
	maxPipelineStageTasks  = 256
	// maxPipelineMatrixItemKeys matches PipelineMatrix.items' MaxProperties.
	maxPipelineMatrixItemKeys = 16
	pipelineCollisionWait     = 2 * time.Second

	// Slack reporting keys a TaskPipeline passes to its stage Tasks so the
	// Slack reporter answers in the thread that started the pipeline. They
	// mirror the constants in internal/reporting.
	pipelineSlackReportingKey = "kelos.dev/slack-reporting"
	pipelineSlackChannelKey   = "kelos.dev/slack-channel"
	pipelineSlackThreadTSKey  = "kelos.dev/slack-thread-ts"
	pipelineSlackUserIDKey    = "kelos.dev/slack-user-id"
)

// pipelineInheritedAnnotations are copied from a TaskPipeline to each stage Task.
var pipelineInheritedAnnotations = []string{
	pipelineSlackReportingKey,
	pipelineSlackChannelKey,
	pipelineSlackThreadTSKey,
	pipelineSlackUserIDKey,
}

// pipelineInheritedLabels are copied from a TaskPipeline to each stage Task.
var pipelineInheritedLabels = []string{
	pipelineSlackReportingKey,
}

// TaskPipelineReconciler creates and observes the Tasks in a TaskPipeline.
type TaskPipelineReconciler struct {
	client.Client
	Scheme *runtime.Scheme
}

// +kubebuilder:rbac:groups=kelos.dev,resources=taskpipelines,verbs=get;list;watch;delete
// +kubebuilder:rbac:groups=kelos.dev,resources=taskpipelines/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=kelos.dev,resources=tasks,verbs=create;get;list;watch

// Reconcile creates the next pipeline stage and aggregates child Task status.
func (r *TaskPipelineReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	logger := log.FromContext(ctx)

	var pipeline kelos.TaskPipeline
	if err := r.Get(ctx, req.NamespacedName, &pipeline); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	if err := validateTaskPipeline(&pipeline); err != nil {
		if err := r.failInvalidPipeline(ctx, &pipeline, err); err != nil {
			return ctrl.Result{}, err
		}
		return r.applyTaskPipelineTTL(ctx, &pipeline, ctrl.Result{})
	}

	tasksByStage, err := r.listPipelineTasks(ctx, &pipeline)
	if err != nil {
		return ctrl.Result{}, err
	}
	if isTerminalTaskPipelinePhase(pipeline.Status.Phase) {
		return r.applyTaskPipelineTTL(ctx, &pipeline, ctrl.Result{})
	}

	skipped := skippedPipelineStages(&pipeline)
	stageItems, stageErrors := startedPipelineStageItems(&pipeline, tasksByStage)
	stageStatuses := summarizePipelineStages(&pipeline, tasksByStage, stageItems, skipped, stageErrors)
	hasFailure := firstPipelineFailure(stageStatuses, tasksByStage, stageErrors) != ""
	var requeueAfter time.Duration

	if !hasFailure {
		for i := range pipeline.Spec.Stages {
			stage := &pipeline.Spec.Stages[i]
			if i > 0 {
				previous := pipeline.Spec.Stages[i-1].Name
				if !skipped[previous] && stageStatuses[i-1].Phase != kelos.TaskPhaseSucceeded {
					break
				}
			}
			if skipped[stage.Name] {
				continue
			}
			if len(stage.When) > 0 && len(tasksByStage[stage.Name]) == 0 {
				met, whenErr := pipelineStageWhenMet(&pipeline, stage, tasksByStage, stageItems)
				if whenErr != nil {
					if wait := pipelineResultRetryAfter(&pipeline, i, tasksByStage, time.Now()); wait > 0 {
						requeueAfter = minimumPositiveDuration(requeueAfter, wait)
						break
					}
					stageErrors[stage.Name] = whenErr.Error()
					break
				}
				if !met {
					logger.Info("Skipped pipeline stage", "taskPipeline", pipeline.Name, "stage", stage.Name)
					skipped[stage.Name] = true
					continue
				}
			}

			matrixItems, resolved := stageItems[stage.Name]
			if !resolved {
				items, itemsErr := resolvePipelineMatrixItemsFrom(&pipeline, stage, tasksByStage, stageItems)
				if itemsErr != nil {
					if wait := pipelineResultRetryAfter(&pipeline, i, tasksByStage, time.Now()); wait > 0 {
						requeueAfter = minimumPositiveDuration(requeueAfter, wait)
						break
					}
					stageErrors[stage.Name] = itemsErr.Error()
					break
				}
				if len(items) == 0 {
					logger.Info("Skipped pipeline stage with an empty matrix", "taskPipeline", pipeline.Name, "stage", stage.Name)
					skipped[stage.Name] = true
					continue
				}
				stageItems[stage.Name] = items
				matrixItems = items
			}
			existing := pipelineTasksByIndex(tasksByStage[stage.Name])
			for index, matrix := range matrixItems {
				if _, ok := existing[index]; ok {
					continue
				}

				task, buildErr := buildPipelineTask(&pipeline, stage, index, len(matrixItems), matrix, tasksByStage, stageItems)
				if buildErr != nil {
					if wait := pipelineResultRetryAfter(&pipeline, i, tasksByStage, time.Now()); wait > 0 {
						requeueAfter = minimumPositiveDuration(requeueAfter, wait)
						break
					}
					stageErrors[stage.Name] = buildErr.Error()
					break
				}
				if err := controllerutil.SetControllerReference(&pipeline, task, r.Scheme); err != nil {
					return ctrl.Result{}, fmt.Errorf("setting TaskPipeline %q owner on Task %q: %w", pipeline.Name, task.Name, err)
				}

				if err := r.Create(ctx, task); err != nil {
					if apierrors.IsAlreadyExists(err) {
						var existingTask kelos.Task
						getErr := r.Get(ctx, client.ObjectKeyFromObject(task), &existingTask)
						switch {
						case apierrors.IsNotFound(getErr):
							requeueAfter = minimumPositiveDuration(requeueAfter, pipelineCollisionWait)
						case getErr != nil:
							return ctrl.Result{}, fmt.Errorf("getting existing Task %q for TaskPipeline %q: %w", task.Name, pipeline.Name, getErr)
						case metav1.IsControlledBy(&existingTask, &pipeline) &&
							existingTask.Labels[taskPipelineStageLabel] == stage.Name &&
							existingTask.Labels[taskPipelineIndexLabel] == strconv.Itoa(index):
							tasksByStage[stage.Name] = append(tasksByStage[stage.Name], &existingTask)
							existing[index] = &existingTask
						case taskOwnedByEarlierPipeline(&existingTask, &pipeline):
							requeueAfter = minimumPositiveDuration(requeueAfter, pipelineCollisionWait)
						default:
							stageErrors[stage.Name] = fmt.Sprintf("Task name %q is already in use", task.Name)
						}
						if _, ok := existing[index]; !ok {
							break
						}
						continue
					}
					return ctrl.Result{}, fmt.Errorf("creating Task %q for TaskPipeline %q: %w", task.Name, pipeline.Name, err)
				}

				logger.Info("Created pipeline Task", "taskPipeline", pipeline.Name, "stage", stage.Name, "task", task.Name)
				tasksByStage[stage.Name] = append(tasksByStage[stage.Name], task)
			}
			if len(stageErrors) > 0 {
				break
			}
		}
	}

	stageStatuses = summarizePipelineStages(&pipeline, tasksByStage, stageItems, skipped, stageErrors)
	failure := firstPipelineFailure(stageStatuses, tasksByStage, stageErrors)
	if err := r.updateTaskPipelineStatus(ctx, &pipeline, stageStatuses, failure); err != nil {
		return ctrl.Result{}, err
	}
	return r.applyTaskPipelineTTL(ctx, &pipeline, ctrl.Result{RequeueAfter: requeueAfter})
}

// applyTaskPipelineTTL deletes a finished TaskPipeline whose
// ttlSecondsAfterFinished has passed, or requeues until it does. Child Tasks
// are deleted with it through their controller owner reference.
func (r *TaskPipelineReconciler) applyTaskPipelineTTL(ctx context.Context, pipeline *kelos.TaskPipeline, result ctrl.Result) (ctrl.Result, error) {
	expired, requeueAfter := taskPipelineTTLExpired(pipeline, time.Now())
	if expired {
		log.FromContext(ctx).Info("Deleting TaskPipeline due to TTL expiration", "taskPipeline", pipeline.Name)
		if err := r.Delete(ctx, pipeline, client.PropagationPolicy(metav1.DeletePropagationBackground)); err != nil {
			if apierrors.IsNotFound(err) {
				return ctrl.Result{}, nil
			}
			return ctrl.Result{}, fmt.Errorf("deleting expired TaskPipeline %q: %w", pipeline.Name, err)
		}
		return ctrl.Result{}, nil
	}
	if requeueAfter > 0 {
		result.RequeueAfter = minimumPositiveDuration(result.RequeueAfter, requeueAfter)
	}
	return result, nil
}

// taskPipelineTTLExpired reports whether a finished TaskPipeline has outlived
// its TTL. It returns (true, 0) when the pipeline should be deleted now, or
// (false, d) when it should be checked again after d. The pipeline finished
// when its Succeeded condition last changed to True or False.
func taskPipelineTTLExpired(pipeline *kelos.TaskPipeline, now time.Time) (bool, time.Duration) {
	if pipeline.Spec.TTLSecondsAfterFinished == nil || !isTerminalTaskPipelinePhase(pipeline.Status.Phase) {
		return false, 0
	}
	succeeded := apiMeta.FindStatusCondition(pipeline.Status.Conditions, kelos.TaskPipelineConditionSucceeded)
	if succeeded == nil || succeeded.Status == metav1.ConditionUnknown || succeeded.LastTransitionTime.IsZero() {
		// The terminal condition has not been recorded yet; check again soon.
		return false, 5 * time.Second
	}
	ttl := time.Duration(*pipeline.Spec.TTLSecondsAfterFinished) * time.Second
	remaining := succeeded.LastTransitionTime.Add(ttl).Sub(now)
	if remaining <= 0 {
		return true, 0
	}
	return false, remaining
}

func (r *TaskPipelineReconciler) failInvalidPipeline(ctx context.Context, pipeline *kelos.TaskPipeline, validationErr error) error {
	original := pipeline.DeepCopy()
	pipeline.Status.ObservedGeneration = pipeline.Generation
	pipeline.Status.Phase = kelos.TaskPipelinePhaseFailed
	setTaskPipelineSucceededCondition(pipeline, metav1.ConditionFalse, "InvalidPipeline", validationErr.Error())
	if reflect.DeepEqual(original.Status, pipeline.Status) {
		return nil
	}
	if err := r.Status().Patch(ctx, pipeline, client.MergeFrom(original)); err != nil {
		return fmt.Errorf("updating invalid TaskPipeline %q status: %w", pipeline.Name, err)
	}
	return nil
}

func (r *TaskPipelineReconciler) listPipelineTasks(ctx context.Context, pipeline *kelos.TaskPipeline) (map[string][]*kelos.Task, error) {
	var taskList kelos.TaskList
	if err := r.List(ctx, &taskList,
		client.InNamespace(pipeline.Namespace),
		client.MatchingLabels{taskPipelineLabel: pipelineLabelValue(pipeline.Name)},
	); err != nil {
		return nil, fmt.Errorf("listing Tasks for TaskPipeline %q: %w", pipeline.Name, err)
	}

	tasksByStage := make(map[string][]*kelos.Task, len(pipeline.Spec.Stages))
	for i := range taskList.Items {
		task := &taskList.Items[i]
		if !metav1.IsControlledBy(task, pipeline) {
			continue
		}
		stageName := task.Labels[taskPipelineStageLabel]
		if stageName == "" {
			return nil, fmt.Errorf("Task %q owned by TaskPipeline %q has no %s label", task.Name, pipeline.Name, taskPipelineStageLabel)
		}
		tasksByStage[stageName] = append(tasksByStage[stageName], task)
	}
	for stageName := range tasksByStage {
		sort.Slice(tasksByStage[stageName], func(i, j int) bool {
			return pipelineTaskIndex(tasksByStage[stageName][i]) < pipelineTaskIndex(tasksByStage[stageName][j])
		})
	}
	return tasksByStage, nil
}

func validateTaskPipeline(pipeline *kelos.TaskPipeline) error {
	if len(pipeline.Spec.Stages) == 0 {
		return errors.New("pipeline must contain at least one stage")
	}

	stageNames := make(map[string]struct{}, len(pipeline.Spec.Stages))
	for i := range pipeline.Spec.Stages {
		stage := &pipeline.Spec.Stages[i]
		if errs := validation.IsDNS1123Label(stage.Name); len(errs) > 0 {
			return fmt.Errorf("stage name %q is invalid: %s", stage.Name, strings.Join(errs, "; "))
		}
		if _, exists := stageNames[stage.Name]; exists {
			return fmt.Errorf("stage name %q is duplicated", stage.Name)
		}
		stageNames[stage.Name] = struct{}{}

		if pipelineMatrixIsDynamic(stage.Matrix) {
			if len(stage.Matrix.Items) > 0 {
				return fmt.Errorf("stage %q: matrix must set exactly one of items or itemsFrom", stage.Name)
			}
			if err := parsePipelineTemplate(stage.Name+" matrix itemsFrom", stage.Matrix.ItemsFrom); err != nil {
				return fmt.Errorf("stage %q matrix itemsFrom: %w", stage.Name, err)
			}
		} else if _, err := pipelineMatrixItems(stage.Matrix); err != nil {
			return fmt.Errorf("stage %q: %w", stage.Name, err)
		}
		for j := range stage.When {
			if err := parsePipelineTemplate(stage.Name+" when expression", stage.When[j].Input); err != nil {
				return fmt.Errorf("stage %q when expression %d input: %w", stage.Name, j, err)
			}
		}
		if err := parsePipelineTemplate(stage.Name+" prompt", stage.TaskTemplate.Prompt); err != nil {
			return fmt.Errorf("stage %q prompt: %w", stage.Name, err)
		}
		if stage.TaskTemplate.Branch != "" {
			if err := parsePipelineTemplate(stage.Name+" branch", stage.TaskTemplate.Branch); err != nil {
				return fmt.Errorf("stage %q branch: %w", stage.Name, err)
			}
		}
		if stage.TaskTemplate.Concurrency != nil {
			if err := parsePipelineTemplate(stage.Name+" concurrency group", stage.TaskTemplate.Concurrency.Group); err != nil {
				return fmt.Errorf("stage %q concurrency group: %w", stage.Name, err)
			}
		}
	}
	return nil
}

// pipelineMatrixItems returns the items of a stage without a matrix, which
// creates one Task, or with static matrix items.
func pipelineMatrixItems(matrix *kelos.PipelineMatrix) ([]map[string]string, error) {
	if matrix == nil {
		return []map[string]string{{}}, nil
	}
	if err := validatePipelineMatrixItems(matrix.Items); err != nil {
		return nil, err
	}
	return matrix.Items, nil
}

func validatePipelineMatrixItems(items []map[string]string) error {
	if len(items) == 0 {
		return errors.New("matrix must contain at least one item")
	}
	if len(items) > maxPipelineStageTasks {
		return fmt.Errorf("matrix contains more than the maximum of %d items", maxPipelineStageTasks)
	}

	keys := items[0]
	for index, item := range items {
		if len(item) == 0 {
			return fmt.Errorf("matrix item %d must not be empty", index)
		}
		if len(item) > maxPipelineMatrixItemKeys {
			return fmt.Errorf("matrix item %d has more than the maximum of %d keys", index, maxPipelineMatrixItemKeys)
		}
		if len(item) != len(keys) {
			return fmt.Errorf("matrix item %d must define the same keys as item 0", index)
		}
		for key := range keys {
			if _, ok := item[key]; !ok {
				return fmt.Errorf("matrix item %d must define the same keys as item 0", index)
			}
		}
	}
	return nil
}

func pipelineMatrixIsDynamic(matrix *kelos.PipelineMatrix) bool {
	return matrix != nil && matrix.ItemsFrom != ""
}

// startedPipelineStageItems returns the matrix items of every stage whose
// items are already known: stages without a matrix, stages with static items,
// and itemsFrom stages that have created Tasks. An itemsFrom stage renders
// from earlier stages' results, which are final once it starts, so rendering
// it again yields the items it started with. A started itemsFrom stage that
// no longer renders valid items is reported in the returned stage errors.
func startedPipelineStageItems(
	pipeline *kelos.TaskPipeline,
	tasksByStage map[string][]*kelos.Task,
) (map[string][]map[string]string, map[string]string) {
	stageItems := make(map[string][]map[string]string, len(pipeline.Spec.Stages))
	stageErrors := make(map[string]string)
	for i := range pipeline.Spec.Stages {
		stage := &pipeline.Spec.Stages[i]
		if !pipelineMatrixIsDynamic(stage.Matrix) {
			stageItems[stage.Name], _ = pipelineMatrixItems(stage.Matrix)
			continue
		}
		if len(tasksByStage[stage.Name]) == 0 {
			continue
		}
		items, err := resolvePipelineMatrixItemsFrom(pipeline, stage, tasksByStage, stageItems)
		if err == nil && len(items) == 0 {
			err = errors.New("matrix itemsFrom rendered no items after the stage started")
		}
		if err != nil {
			stageErrors[stage.Name] = err.Error()
			continue
		}
		stageItems[stage.Name] = items
	}
	return stageItems, stageErrors
}

// resolvePipelineMatrixItemsFrom renders a stage's matrix itemsFrom template
// with the pipeline's params and earlier stages' results and parses the
// result. An empty list means the stage has nothing to run.
func resolvePipelineMatrixItemsFrom(
	pipeline *kelos.TaskPipeline,
	stage *kelos.PipelineStage,
	tasksByStage map[string][]*kelos.Task,
	stageItems map[string][]map[string]string,
) ([]map[string]string, error) {
	templateData := map[string]interface{}{
		"Params": pipeline.Spec.Params,
		"Stages": pipelineStageTemplateData(pipeline, stage, tasksByStage, stageItems),
	}
	rendered, err := renderPipelineTemplate(stage.Name+" matrix itemsFrom", stage.Matrix.ItemsFrom, templateData)
	if err != nil {
		return nil, fmt.Errorf("rendering matrix itemsFrom: %w", err)
	}
	return parsePipelineMatrixItemsJSON(rendered)
}

// parsePipelineMatrixItemsJSON parses rendered itemsFrom text: a JSON array of
// objects with string values, held to the same limits as static items.
func parsePipelineMatrixItemsJSON(rendered string) ([]map[string]string, error) {
	var decoded interface{}
	if err := json.Unmarshal([]byte(strings.TrimSpace(rendered)), &decoded); err != nil {
		return nil, fmt.Errorf("matrix itemsFrom did not render valid JSON: %w", err)
	}
	list, ok := decoded.([]interface{})
	if !ok {
		return nil, errors.New("matrix itemsFrom must render a JSON array of objects")
	}
	items := make([]map[string]string, 0, len(list))
	for index, entry := range list {
		object, ok := entry.(map[string]interface{})
		if !ok {
			return nil, fmt.Errorf("matrix itemsFrom item %d is not a JSON object", index)
		}
		keys := make([]string, 0, len(object))
		for key := range object {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		item := make(map[string]string, len(object))
		for _, key := range keys {
			value, ok := object[key].(string)
			if !ok {
				return nil, fmt.Errorf("matrix itemsFrom item %d value %q is not a string", index, key)
			}
			item[key] = value
		}
		items = append(items, item)
	}
	if len(items) == 0 {
		return items, nil
	}
	if err := validatePipelineMatrixItems(items); err != nil {
		return nil, fmt.Errorf("matrix itemsFrom: %w", err)
	}
	return items, nil
}

func parsePipelineTemplate(name, source string) error {
	_, err := template.New(name).
		Funcs(pipelineTemplateFuncs).
		Option("missingkey=error").
		Parse(source)
	return err
}

// pipelineTemplateFuncs are the functions available to pipeline templates.
// b64dec decodes Task results such as response, which are stored as base64.
var pipelineTemplateFuncs = template.FuncMap{
	"index":  strictTemplateIndex,
	"b64dec": base64DecodeTemplateValue,
}

func base64DecodeTemplateValue(value string) (string, error) {
	decoded, err := base64.StdEncoding.DecodeString(value)
	if err != nil {
		return "", fmt.Errorf("decoding base64 value: %w", err)
	}
	return string(decoded), nil
}

// pipelineStageWhenMet reports whether every when expression on stage is met,
// rendering each input with the results of completed earlier stages.
func pipelineStageWhenMet(
	pipeline *kelos.TaskPipeline,
	stage *kelos.PipelineStage,
	tasksByStage map[string][]*kelos.Task,
	stageItems map[string][]map[string]string,
) (bool, error) {
	templateData := map[string]interface{}{
		"Params": pipeline.Spec.Params,
		"Stages": pipelineStageTemplateData(pipeline, stage, tasksByStage, stageItems),
	}
	for i := range stage.When {
		expression := &stage.When[i]
		rendered, err := renderPipelineTemplate(stage.Name+" when expression", expression.Input, templateData)
		if err != nil {
			return false, fmt.Errorf("rendering when expression %d input: %w", i, err)
		}
		rendered = strings.TrimSpace(rendered)
		matched := false
		for _, value := range expression.Values {
			if rendered == value {
				matched = true
				break
			}
		}
		switch expression.Operator {
		case kelos.PipelineWhenOperatorIn:
			if !matched {
				return false, nil
			}
		case kelos.PipelineWhenOperatorNotIn:
			if matched {
				return false, nil
			}
		default:
			return false, fmt.Errorf("when expression %d has unsupported operator %q", i, expression.Operator)
		}
	}
	return true, nil
}

// skippedPipelineStages returns the stages already recorded as Skipped. A skip
// is final: when expressions are not re-evaluated once the decision is recorded.
func skippedPipelineStages(pipeline *kelos.TaskPipeline) map[string]bool {
	skipped := make(map[string]bool)
	for _, status := range pipeline.Status.StageStatuses {
		if status.Phase == kelos.PipelineStagePhaseSkipped {
			skipped[status.Name] = true
		}
	}
	return skipped
}

// pipelineStageDone reports whether a stage phase lets later stages start.
func pipelineStageDone(phase kelos.TaskPhase) bool {
	return phase == kelos.TaskPhaseSucceeded || phase == kelos.PipelineStagePhaseSkipped
}

func renderPipelineTemplate(name, source string, data map[string]interface{}) (string, error) {
	tmpl, err := template.New(name).
		Funcs(pipelineTemplateFuncs).
		Option("missingkey=error").
		Parse(source)
	if err != nil {
		return "", err
	}
	var rendered strings.Builder
	if err := tmpl.Execute(&rendered, data); err != nil {
		return "", err
	}
	return rendered.String(), nil
}

func strictTemplateIndex(item interface{}, indices ...interface{}) (interface{}, error) {
	value := reflect.ValueOf(item)
	for _, index := range indices {
		for value.IsValid() && (value.Kind() == reflect.Interface || value.Kind() == reflect.Pointer) {
			if value.IsNil() {
				return nil, errors.New("cannot index a nil value")
			}
			value = value.Elem()
		}
		if !value.IsValid() {
			return nil, errors.New("cannot index an invalid value")
		}

		switch value.Kind() {
		case reflect.Array, reflect.Slice, reflect.String:
			position, ok := templateIndexInteger(index)
			if !ok {
				return nil, fmt.Errorf("index %v is not an integer", index)
			}
			if position < 0 || position >= value.Len() {
				return nil, fmt.Errorf("index %d is out of range", position)
			}
			value = value.Index(position)
		case reflect.Map:
			key := reflect.ValueOf(index)
			if !key.IsValid() {
				return nil, errors.New("map index is nil")
			}
			if !key.Type().AssignableTo(value.Type().Key()) {
				if !key.Type().ConvertibleTo(value.Type().Key()) {
					return nil, fmt.Errorf("index %v has type %s, want %s", index, key.Type(), value.Type().Key())
				}
				key = key.Convert(value.Type().Key())
			}
			value = value.MapIndex(key)
			if !value.IsValid() {
				return nil, fmt.Errorf("key %q is not present", index)
			}
		default:
			return nil, fmt.Errorf("value of type %s cannot be indexed", value.Type())
		}
	}
	for value.IsValid() && (value.Kind() == reflect.Interface || value.Kind() == reflect.Pointer) {
		if value.IsNil() {
			return nil, nil
		}
		value = value.Elem()
	}
	if !value.IsValid() {
		return nil, nil
	}
	return value.Interface(), nil
}

func templateIndexInteger(value interface{}) (int, bool) {
	integer := reflect.ValueOf(value)
	if !integer.IsValid() {
		return 0, false
	}
	switch integer.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return int(integer.Int()), true
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return int(integer.Uint()), true
	default:
		return 0, false
	}
}

func buildPipelineTask(
	pipeline *kelos.TaskPipeline,
	stage *kelos.PipelineStage,
	index, total int,
	matrix map[string]string,
	tasksByStage map[string][]*kelos.Task,
	stageItems map[string][]map[string]string,
) (*kelos.Task, error) {
	templateData := map[string]interface{}{
		"Matrix": matrix,
		"Params": pipeline.Spec.Params,
		"Stages": pipelineStageTemplateData(pipeline, stage, tasksByStage, stageItems),
	}
	prompt, err := renderPipelineTemplate(stage.Name+" prompt", stage.TaskTemplate.Prompt, templateData)
	if err != nil {
		return nil, fmt.Errorf("rendering prompt: %w", err)
	}
	branch := stage.TaskTemplate.Branch
	if branch != "" {
		branch, err = renderPipelineTemplate(stage.Name+" branch", branch, templateData)
		if err != nil {
			return nil, fmt.Errorf("rendering branch: %w", err)
		}
	}
	var concurrency *kelos.TaskConcurrency
	if stage.TaskTemplate.Concurrency != nil {
		group, err := renderPipelineTemplate(stage.Name+" concurrency group", stage.TaskTemplate.Concurrency.Group, templateData)
		if err != nil {
			return nil, fmt.Errorf("rendering concurrency group: %w", err)
		}
		if group == "" {
			return nil, fmt.Errorf("concurrency group template %q rendered empty", stage.TaskTemplate.Concurrency.Group)
		}
		if utf8.RuneCountInString(group) > kelos.TaskConcurrencyGroupMaxLength {
			return nil, fmt.Errorf("concurrency group template %q rendered %d characters, more than the maximum of %d",
				stage.TaskTemplate.Concurrency.Group, utf8.RuneCountInString(group), kelos.TaskConcurrencyGroupMaxLength)
		}
		concurrency = &kelos.TaskConcurrency{Group: group}
	}

	name := pipelineChildTaskName(pipeline.Name, stage.Name, index, total)
	task := &kelos.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name:      name,
			Namespace: pipeline.Namespace,
			Labels: map[string]string{
				taskPipelineLabel:      pipelineLabelValue(pipeline.Name),
				taskPipelineStageLabel: stage.Name,
				taskPipelineIndexLabel: strconv.Itoa(index),
			},
		},
		Spec: kelos.TaskSpec{
			Prompt:      prompt,
			Branch:      branch,
			Concurrency: concurrency,
		},
	}
	for _, key := range pipelineInheritedLabels {
		if value, ok := pipeline.Labels[key]; ok {
			task.Labels[key] = value
		}
	}
	// Name the spawner that created the pipeline under a separate key, so a
	// TaskBudget can select the children without them counting as the
	// spawner's own Tasks.
	if spawner, ok := pipeline.Labels[taskbuilder.SpawnerLabel]; ok {
		task.Labels[taskbuilder.PipelineSpawnerLabel] = spawner
	}
	for _, key := range pipelineInheritedAnnotations {
		if value, ok := pipeline.Annotations[key]; ok {
			if task.Annotations == nil {
				task.Annotations = make(map[string]string)
			}
			task.Annotations[key] = value
		}
	}
	if stage.TaskTemplate.Worker != nil {
		task.Spec.Worker = stage.TaskTemplate.Worker.DeepCopy()
	}
	if stage.TaskTemplate.WorkerPoolRef != nil {
		task.Spec.WorkerPoolRef = stage.TaskTemplate.WorkerPoolRef.DeepCopy()
	}
	return task, nil
}

// pipelineResultRetryAfter keeps a missing template value retryable while a
// completed earlier stage is still within the Task controller's output capture window.
func pipelineResultRetryAfter(
	pipeline *kelos.TaskPipeline,
	stageIndex int,
	tasksByStage map[string][]*kelos.Task,
	now time.Time,
) time.Duration {
	var retryAfter time.Duration
	for i := 0; i < stageIndex; i++ {
		for _, task := range tasksByStage[pipeline.Spec.Stages[i].Name] {
			if task.Status.Phase != kelos.TaskPhaseSucceeded || task.Status.CompletionTime == nil {
				continue
			}
			if len(task.Status.Outputs) > 0 || len(task.Status.Results) > 0 {
				continue
			}
			remaining := task.Status.CompletionTime.Add(outputRetryWindow).Sub(now)
			if remaining > retryAfter {
				retryAfter = remaining
			}
		}
	}
	return retryAfter
}

func minimumPositiveDuration(current, candidate time.Duration) time.Duration {
	if current <= 0 || candidate < current {
		return candidate
	}
	return current
}

func pipelineStageTemplateData(
	pipeline *kelos.TaskPipeline,
	stage *kelos.PipelineStage,
	tasksByStage map[string][]*kelos.Task,
	stageItems map[string][]map[string]string,
) map[string]interface{} {
	data := make(map[string]interface{})
	for i := range pipeline.Spec.Stages {
		completedStage := &pipeline.Spec.Stages[i]
		if completedStage.Name == stage.Name {
			break
		}
		tasks := append([]*kelos.Task(nil), tasksByStage[completedStage.Name]...)
		matrixItems := stageItems[completedStage.Name]
		sort.Slice(tasks, func(i, j int) bool {
			return pipelineTaskIndex(tasks[i]) < pipelineTaskIndex(tasks[j])
		})
		results := make([]interface{}, 0, len(tasks))
		for _, task := range tasks {
			index := pipelineTaskIndex(task)
			var matrix map[string]string
			if index >= 0 && index < len(matrixItems) {
				matrix = matrixItems[index]
			}
			results = append(results, map[string]interface{}{
				"Name":    task.Name,
				"Matrix":  matrix,
				"Outputs": task.Status.Outputs,
				"Results": task.Status.Results,
			})
		}
		data[completedStage.Name] = results
	}
	return data
}

func pipelineChildTaskName(pipelineName, stageName string, index, total int) string {
	name := pipelineName + "-" + stageName
	if total > 1 {
		name += "-" + strconv.Itoa(index)
	}
	const maxTaskNameLength = 63
	if len(name) <= maxTaskNameLength {
		return name
	}
	hash := fmt.Sprintf("%x", sha256.Sum256([]byte(name)))[:8]
	prefixLength := maxTaskNameLength - len(hash) - 1
	prefix := strings.TrimRight(name[:prefixLength], "-.")
	return prefix + "-" + hash
}

func pipelineLabelValue(pipelineName string) string {
	const maxLabelValueLength = 63
	if len(pipelineName) <= maxLabelValueLength {
		return pipelineName
	}
	hash := fmt.Sprintf("%x", sha256.Sum256([]byte(pipelineName)))[:8]
	prefixLength := maxLabelValueLength - len(hash) - 1
	prefix := strings.TrimRight(pipelineName[:prefixLength], "-._")
	return prefix + "-" + hash
}

func pipelineTasksByIndex(tasks []*kelos.Task) map[int]*kelos.Task {
	indexed := make(map[int]*kelos.Task, len(tasks))
	for _, task := range tasks {
		indexed[pipelineTaskIndex(task)] = task
	}
	return indexed
}

func taskOwnedByEarlierPipeline(task *kelos.Task, pipeline *kelos.TaskPipeline) bool {
	for _, owner := range task.OwnerReferences {
		if owner.Kind == "TaskPipeline" && owner.Name == pipeline.Name && owner.UID != pipeline.UID {
			return true
		}
	}
	return false
}

func pipelineTaskIndex(task *kelos.Task) int {
	index, err := strconv.Atoi(task.Labels[taskPipelineIndexLabel])
	if err != nil {
		return -1
	}
	return index
}

func summarizePipelineStages(
	pipeline *kelos.TaskPipeline,
	tasksByStage map[string][]*kelos.Task,
	stageItems map[string][]map[string]string,
	skipped map[string]bool,
	stageErrors map[string]string,
) []kelos.PipelineStageStatus {
	statuses := make([]kelos.PipelineStageStatus, 0, len(pipeline.Spec.Stages))
	for i := range pipeline.Spec.Stages {
		stage := &pipeline.Spec.Stages[i]
		// An itemsFrom stage reports Total 0 until its items are resolved.
		matrixItems, resolved := stageItems[stage.Name]
		tasks := append([]*kelos.Task(nil), tasksByStage[stage.Name]...)
		sort.Slice(tasks, func(i, j int) bool {
			return pipelineTaskIndex(tasks[i]) < pipelineTaskIndex(tasks[j])
		})

		status := kelos.PipelineStageStatus{Name: stage.Name, Total: int32(len(matrixItems))}
		if skipped[stage.Name] && len(tasks) == 0 {
			status.Total = 0
			status.Phase = kelos.PipelineStagePhaseSkipped
			statuses = append(statuses, status)
			continue
		}
		for _, task := range tasks {
			switch task.Status.Phase {
			case kelos.TaskPhaseSucceeded:
				status.Succeeded++
			case kelos.TaskPhaseFailed:
				status.Failed++
			default:
				status.Active++
			}
		}

		switch {
		case stageErrors[stage.Name] != "":
			status.Phase = kelos.TaskPhaseFailed
		case status.Failed > 0:
			status.Phase = kelos.TaskPhaseFailed
		case resolved && status.Succeeded == status.Total && int32(len(tasks)) == status.Total:
			status.Phase = kelos.TaskPhaseSucceeded
		case len(tasks) > 0:
			status.Phase = kelos.TaskPhaseRunning
		case i > 0 && !pipelineStageDone(statuses[i-1].Phase):
			status.Phase = kelos.TaskPhaseWaiting
		default:
			status.Phase = kelos.TaskPhasePending
		}
		statuses = append(statuses, status)
	}
	return statuses
}

func firstPipelineFailure(
	statuses []kelos.PipelineStageStatus,
	tasksByStage map[string][]*kelos.Task,
	stageErrors map[string]string,
) string {
	for _, status := range statuses {
		if status.Phase == kelos.TaskPhaseFailed {
			if stageErrors[status.Name] != "" {
				return fmt.Sprintf("Stage %q failed: %s", status.Name, stageErrors[status.Name])
			}
			for _, task := range tasksByStage[status.Name] {
				if task.Status.Phase != kelos.TaskPhaseFailed {
					continue
				}
				message := fmt.Sprintf("Stage %q failed because Task %q failed", status.Name, task.Name)
				if task.Status.Message != "" {
					message += ": " + task.Status.Message
				}
				return message
			}
			return fmt.Sprintf("Stage %q failed", status.Name)
		}
	}
	return ""
}

func (r *TaskPipelineReconciler) updateTaskPipelineStatus(
	ctx context.Context,
	pipeline *kelos.TaskPipeline,
	stageStatuses []kelos.PipelineStageStatus,
	failure string,
) error {
	original := pipeline.DeepCopy()
	pipeline.Status.ObservedGeneration = pipeline.Generation
	pipeline.Status.StageStatuses = stageStatuses

	var active int32
	var observed int32
	allSucceeded := len(stageStatuses) > 0
	anySkipped := false
	for _, status := range stageStatuses {
		active += status.Active
		observed += status.Active + status.Succeeded + status.Failed
		if !pipelineStageDone(status.Phase) {
			allSucceeded = false
		}
		if status.Phase == kelos.PipelineStagePhaseSkipped {
			anySkipped = true
		}
	}
	switch {
	case allSucceeded:
		pipeline.Status.Phase = kelos.TaskPipelinePhaseSucceeded
		message := "All pipeline stages succeeded"
		if anySkipped {
			message = "All pipeline stages succeeded or were skipped"
		}
		setTaskPipelineSucceededCondition(pipeline, metav1.ConditionTrue, "Succeeded", message)
	case failure != "" && active == 0:
		pipeline.Status.Phase = kelos.TaskPipelinePhaseFailed
		setTaskPipelineSucceededCondition(pipeline, metav1.ConditionFalse, "Failed", failure)
	case observed > 0:
		pipeline.Status.Phase = kelos.TaskPipelinePhaseRunning
		message := "Pipeline is running"
		if failure != "" {
			message = failure
		}
		setTaskPipelineSucceededCondition(pipeline, metav1.ConditionUnknown, "Running", message)
	default:
		pipeline.Status.Phase = kelos.TaskPipelinePhasePending
		setTaskPipelineSucceededCondition(pipeline, metav1.ConditionUnknown, "Pending", "Pipeline has not started")
	}

	if reflect.DeepEqual(original.Status, pipeline.Status) {
		return nil
	}
	if err := r.Status().Patch(ctx, pipeline, client.MergeFrom(original)); err != nil {
		return fmt.Errorf("updating TaskPipeline %q status: %w", pipeline.Name, err)
	}
	return nil
}

func isTerminalTaskPipelinePhase(phase kelos.TaskPipelinePhase) bool {
	return phase == kelos.TaskPipelinePhaseSucceeded || phase == kelos.TaskPipelinePhaseFailed
}

func setTaskPipelineSucceededCondition(
	pipeline *kelos.TaskPipeline,
	status metav1.ConditionStatus,
	reason string,
	message string,
) {
	apiMeta.SetStatusCondition(&pipeline.Status.Conditions, metav1.Condition{
		Type:               kelos.TaskPipelineConditionSucceeded,
		Status:             status,
		ObservedGeneration: pipeline.Generation,
		Reason:             reason,
		Message:            message,
	})
}

// SetupWithManager sets up the TaskPipeline controller with the Manager.
func (r *TaskPipelineReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&kelos.TaskPipeline{}).
		Owns(&kelos.Task{}).
		Complete(r)
}

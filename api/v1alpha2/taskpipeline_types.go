package v1alpha2

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// TaskPipelinePhase represents the current phase of a TaskPipeline.
type TaskPipelinePhase string

const (
	// TaskPipelinePhasePending means the pipeline has not started any Tasks.
	TaskPipelinePhasePending TaskPipelinePhase = "Pending"
	// TaskPipelinePhaseRunning means at least one pipeline Task has started.
	TaskPipelinePhaseRunning TaskPipelinePhase = "Running"
	// TaskPipelinePhaseSucceeded means every stage completed successfully or was skipped.
	TaskPipelinePhaseSucceeded TaskPipelinePhase = "Succeeded"
	// TaskPipelinePhaseFailed means the pipeline cannot complete successfully.
	TaskPipelinePhaseFailed TaskPipelinePhase = "Failed"
)

const (
	// TaskPipelineConditionSucceeded reports whether every pipeline stage
	// succeeded or was skipped.
	TaskPipelineConditionSucceeded = "Succeeded"
)

// PipelineStagePhaseSkipped means the stage's when expressions were not met, so the
// stage created no Tasks. It appears only in PipelineStageStatus.
const PipelineStagePhaseSkipped TaskPhase = "Skipped"

// PipelineWhenOperator compares a rendered when expression input against a set of values.
// +kubebuilder:validation:Enum=In;NotIn
type PipelineWhenOperator string

const (
	// PipelineWhenOperatorIn is met when the input equals one of the values.
	PipelineWhenOperatorIn PipelineWhenOperator = "In"
	// PipelineWhenOperatorNotIn is met when the input equals none of the values.
	PipelineWhenOperatorNotIn PipelineWhenOperator = "NotIn"
)

// PipelineWhenExpression gates a stage on a value rendered from earlier stages.
type PipelineWhenExpression struct {
	// Input is a Go template rendered with .Params and .Stages, the results of
	// completed earlier stages. Leading and trailing whitespace is trimmed from the
	// rendered value before it is compared.
	// +kubebuilder:validation:MinLength=1
	Input string `json:"input"`

	// Operator compares the rendered input against values.
	Operator PipelineWhenOperator `json:"operator"`

	// Values is the set the rendered input is compared against. Comparison is
	// exact and case-sensitive. Values must not have leading or trailing
	// whitespace, because the rendered input is trimmed and could never match.
	// +kubebuilder:validation:MinItems=1
	// +kubebuilder:validation:MaxItems=32
	// +kubebuilder:validation:items:Pattern=`^([^\s\v\x{85}\p{Z}]([\s\S]*[^\s\v\x{85}\p{Z}])?)?$`
	// +listType=atomic
	Values []string `json:"values"`
}

// PipelineMatrix defines an ordered set of values used to create stage Tasks.
// Exactly one of items or itemsFrom is required.
//
// +kubebuilder:validation:XValidation:rule="has(self.items) != has(self.itemsFrom)",message="exactly one of items or itemsFrom is required"
type PipelineMatrix struct {
	// Items contains the values exposed under .Matrix for each Task. Each item
	// creates one Task, and item order determines child Task indexes.
	// +optional
	// +kubebuilder:validation:MinItems=1
	// +kubebuilder:validation:MaxItems=256
	// +kubebuilder:validation:items:MinProperties=1
	// +kubebuilder:validation:items:MaxProperties=16
	// +kubebuilder:validation:XValidation:rule="self.all(item, size(item) == size(self[0]) && item.all(key, key in self[0]))",message="matrix items must define the same keys"
	// +listType=atomic
	Items []map[string]string `json:"items,omitempty"`

	// ItemsFrom is a Go template rendered with .Params and .Stages when the
	// stage would start, after its when expressions are met. The rendered text,
	// with surrounding whitespace trimmed, must be a JSON array of objects whose
	// values are all strings, with the same limits as items. An empty array
	// skips the stage; any other invalid result fails it.
	// +optional
	// +kubebuilder:validation:MinLength=1
	ItemsFrom string `json:"itemsFrom,omitempty"`
}

// PipelineTaskTemplate defines Tasks created for a pipeline stage.
// Prompt and branch support Go text/template expressions. The pipeline's params
// are available as .Params, and the current matrix values as .Matrix. Results from completed stages are available
// as .Stages, keyed by stage name. Each value lists that stage's Task results
// in index order, with Name, Matrix, Results, and Outputs fields.
//
// +kubebuilder:validation:XValidation:rule="has(self.workerPoolRef) || (has(self.worker) && has(self.worker.type) && size(self.worker.type) > 0)",message="either workerPoolRef or worker with type is required"
// +kubebuilder:validation:XValidation:rule="!has(self.workerPoolRef) || !has(self.worker)",message="workerPoolRef is mutually exclusive with worker"
// +kubebuilder:validation:XValidation:rule="!has(self.worker) || has(self.worker.credentials)",message="worker.credentials is required for inline execution"
// +kubebuilder:validation:XValidation:rule="!has(self.workerPoolRef) || !has(self.branch) || size(self.branch) == 0",message="branch is not supported with workerPoolRef"
// +kubebuilder:validation:XValidation:rule="!has(self.workerPoolRef) || !has(self.concurrency)",message="concurrency is not supported with workerPoolRef"
type PipelineTaskTemplate struct {
	// Worker defines the execution environment for inline Task execution.
	// +optional
	Worker *WorkerSpec `json:"worker,omitempty"`

	// WorkerPoolRef dispatches Tasks to a pre-warmed WorkerPool.
	// +optional
	WorkerPoolRef *WorkerPoolReference `json:"workerPoolRef,omitempty"`

	// Prompt is the template rendered into the child Task prompt.
	// +kubebuilder:validation:MinLength=1
	Prompt string `json:"prompt"`

	// Branch is the optional template rendered into the child Task branch.
	// +optional
	Branch string `json:"branch,omitempty"`

	// Concurrency is copied to child Tasks as Task.spec.concurrency.
	// Group is a Go template rendered with the same data as Branch. A group
	// that renders empty or longer than 256 characters fails the stage. Omit
	// to use the default group described on Task.spec.concurrency.
	// +optional
	Concurrency *TaskConcurrency `json:"concurrency,omitempty"`
}

// PipelineStage defines one step in a TaskPipeline.
type PipelineStage struct {
	// Name identifies this stage within the pipeline.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=63
	// +kubebuilder:validation:Pattern=`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`
	Name string `json:"name"`

	// TaskTemplate defines the Tasks created for this stage. Prompt and branch
	// templates receive .Matrix and .Stages. Each .Stages value lists that
	// stage's Task results in index order, with Name, Matrix, Results, and Outputs fields.
	TaskTemplate PipelineTaskTemplate `json:"taskTemplate"`

	// Matrix expands the stage into parallel Tasks.
	// +optional
	Matrix *PipelineMatrix `json:"matrix,omitempty"`

	// When lists expressions that must all be met for the stage to run. They
	// are evaluated when the stage would otherwise start. A stage whose
	// expressions are not met is Skipped: it creates no Tasks, and later stages
	// proceed as if it succeeded.
	// +optional
	// +kubebuilder:validation:MaxItems=8
	// +listType=atomic
	When []PipelineWhenExpression `json:"when,omitempty"`
}

// TaskPipelineSpec defines an ordered sequence of stages.
//
// +kubebuilder:validation:XValidation:rule="self.stages.all(stage, self.stages.exists_one(candidate, candidate.name == stage.name))",message="stage names must be unique"
// +kubebuilder:validation:XValidation:rule="self.stages == oldSelf.stages",message="TaskPipeline stages are immutable after creation"
// +kubebuilder:validation:XValidation:rule="has(self.params) == has(oldSelf.params) && (!has(self.params) || self.params == oldSelf.params)",message="TaskPipeline params are immutable after creation"
type TaskPipelineSpec struct {
	// Stages execute in order. Tasks within a matrix stage execute in parallel.
	// +kubebuilder:validation:MinItems=1
	// +kubebuilder:validation:MaxItems=64
	// +listType=atomic
	Stages []PipelineStage `json:"stages"`

	// Params are string values exposed to stage prompt, branch, and when expression
	// templates as .Params. A TaskSpawner with pipelineTemplate sets them from
	// the work item's template variables.
	// +optional
	// +kubebuilder:validation:MaxProperties=64
	Params map[string]string `json:"params,omitempty"`

	// TTLSecondsAfterFinished limits the lifetime of a TaskPipeline that has
	// finished (either Succeeded or Failed). If set, the TaskPipeline and its
	// child Tasks are deleted the given number of seconds after it reaches a
	// terminal phase. If unset, the TaskPipeline is not deleted automatically.
	// If set to zero, it is eligible for deletion as soon as it finishes.
	// +optional
	// +kubebuilder:validation:Minimum=0
	TTLSecondsAfterFinished *int32 `json:"ttlSecondsAfterFinished,omitempty"`
}

// PipelineStageStatus summarizes the Tasks created for one pipeline stage.
type PipelineStageStatus struct {
	// Name identifies the pipeline stage.
	Name string `json:"name"`

	// Phase uses the Task phase vocabulary to summarize this stage's Tasks,
	// plus Skipped when the stage's when expressions were not met.
	// +optional
	Phase TaskPhase `json:"phase,omitempty"`

	// Total is the number of Tasks expected for this stage.
	Total int32 `json:"total"`

	// Succeeded is the number of successful Tasks.
	Succeeded int32 `json:"succeeded"`

	// Failed is the number of failed Tasks.
	Failed int32 `json:"failed"`

	// Active is the number of Tasks that have not reached a terminal phase.
	Active int32 `json:"active"`
}

// TaskPipelineStatus defines the observed state of a TaskPipeline.
type TaskPipelineStatus struct {
	// ObservedGeneration is the most recent generation processed by the controller.
	// +optional
	ObservedGeneration int64 `json:"observedGeneration,omitempty"`

	// Phase represents the current phase of the pipeline.
	// +optional
	Phase TaskPipelinePhase `json:"phase,omitempty"`

	// StageStatuses contains aggregate status for every pipeline stage.
	// +optional
	// +listType=map
	// +listMapKey=name
	StageStatuses []PipelineStageStatus `json:"stageStatuses,omitempty"`

	// Conditions provides detailed status information.
	// +optional
	// +listType=map
	// +listMapKey=type
	// +patchMergeKey=type
	// +patchStrategy=merge
	Conditions []metav1.Condition `json:"conditions,omitempty" patchStrategy:"merge" patchMergeKey:"type"`
}

// +genclient
// +kubebuilder:object:root=true
// +kubebuilder:storageversion
// +kubebuilder:subresource:status
// +kubebuilder:resource:shortName=tp
// +kubebuilder:printcolumn:name="Phase",type=string,JSONPath=`.status.phase`
// +kubebuilder:printcolumn:name="Age",type=date,JSONPath=`.metadata.creationTimestamp`

// TaskPipeline orchestrates an ordered sequence of Task stages as one managed resource.
type TaskPipeline struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +kubebuilder:validation:Required
	Spec   TaskPipelineSpec   `json:"spec"`
	Status TaskPipelineStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// TaskPipelineList contains a list of TaskPipeline resources.
type TaskPipelineList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []TaskPipeline `json:"items"`
}

func init() {
	SchemeBuilder.Register(&TaskPipeline{}, &TaskPipelineList{})
}

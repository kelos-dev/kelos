package v1alpha2

import (
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// CredentialType defines the type of credentials used for authentication.
type CredentialType string

const (
	// CredentialTypeAPIKey uses an API key for authentication.
	CredentialTypeAPIKey CredentialType = "api-key"
	// CredentialTypeOAuth uses OAuth for authentication.
	CredentialTypeOAuth CredentialType = "oauth"
	// CredentialTypeNone disables built-in credential injection.
	// Users supply their own credentials via PodOverrides.Env.
	CredentialTypeNone CredentialType = "none"
)

// AgentContainerName is the stable name of the agent (main) container in
// task pods. It carries the reserved kelos- prefix so the name no longer
// varies per agent type and so user-supplied containers
// (PodOverrides.ExtraContainers / ExtraInitContainers) cannot collide with
// it. Consumers that read the agent container's logs (controller, CLI,
// reporting) reference this constant rather than task.Spec.Type.
const AgentContainerName = "kelos-agent"

// ReservedContainerNamePrefix is reserved for Kelos-internal container names
// (e.g. AgentContainerName). User-supplied containers
// (PodOverrides.ExtraContainers / ExtraInitContainers) must not use it, so
// future Kelos-internal containers can adopt the prefix without colliding.
const ReservedContainerNamePrefix = "kelos-"

// ReservedVolumeNamePrefix is reserved for Kelos-internal volume names
// (e.g. kelos-plugin). User-supplied PodOverrides.Volumes entries must
// not use it, so future Kelos-internal volumes can adopt the prefix
// without colliding.
const ReservedVolumeNamePrefix = ReservedContainerNamePrefix

// TaskPhase represents the current phase of a Task.
type TaskPhase string

const (
	// TaskPhasePending means the Task has been accepted but not yet started.
	TaskPhasePending TaskPhase = "Pending"
	// TaskPhaseRunning means the Task is currently running.
	TaskPhaseRunning TaskPhase = "Running"
	// TaskPhaseSucceeded means the Task has completed successfully.
	TaskPhaseSucceeded TaskPhase = "Succeeded"
	// TaskPhaseFailed means the Task has failed.
	TaskPhaseFailed TaskPhase = "Failed"
	// TaskPhaseWaiting means the Task is waiting for dependencies, its concurrency group,
	// or budget admission.
	TaskPhaseWaiting TaskPhase = "Waiting"
)

// TaskConcurrencyGroupMaxLength bounds TaskConcurrency.Group, in runes. It
// mirrors the MaxLength marker on Group; this package's tests assert they match.
const TaskConcurrencyGroupMaxLength = 256

// TaskConcurrency controls which Tasks run one at a time.
type TaskConcurrency struct {
	// Group names the concurrency group. At most one Task per group runs
	// at a time within a namespace; other Tasks in the group wait in
	// creation order.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=256
	Group string `json:"group"`
}

// SecretReference refers to a Secret containing credentials.
type SecretReference struct {
	// Name is the name of the secret.
	// +kubebuilder:validation:MinLength=1
	Name string `json:"name"`
}

// Credentials defines how to authenticate with the AI agent.
type Credentials struct {
	// Type specifies the credential type.
	// +kubebuilder:validation:Enum=api-key;oauth;none
	Type CredentialType `json:"type"`

	// SecretRef references the Secret containing credentials.
	// Required for api-key and oauth types. Not used with none.
	// +optional
	SecretRef *SecretReference `json:"secretRef,omitempty"`
}

// PodOverrides defines optional overrides for the agent pod.
type PodOverrides struct {
	// Labels specifies additional labels to apply to the Job and its Pod.
	// These are merged with the built-in labels. If a user-specified label
	// conflicts with a built-in one, the built-in takes precedence.
	// +optional
	Labels map[string]string `json:"labels,omitempty"`

	// Resources defines resource limits and requests for the agent container.
	// Applies only to the agent container; configure additional containers
	// directly via ExtraContainers or ExtraInitContainers.
	// +optional
	Resources *corev1.ResourceRequirements `json:"resources,omitempty"`

	// ActiveDeadlineSeconds specifies the maximum duration in seconds
	// that the agent pod can run before being terminated.
	// This is set on the backing Job for Tasks and on the Pod for Sessions.
	// +optional
	// +kubebuilder:validation:Minimum=1
	ActiveDeadlineSeconds *int64 `json:"activeDeadlineSeconds,omitempty"`

	// Env specifies additional environment variables for the agent container.
	// These are appended after the built-in env vars (credentials, model, GitHub token).
	// If a user-specified env var conflicts with a built-in one, the built-in takes precedence.
	// Applies only to the agent container; configure additional containers
	// directly via ExtraContainers or ExtraInitContainers.
	// +optional
	Env []corev1.EnvVar `json:"env,omitempty"`

	// NodeSelector constrains agent pods to nodes matching the given labels.
	// +optional
	NodeSelector map[string]string `json:"nodeSelector,omitempty"`

	// Tolerations allows agent pods to be scheduled on nodes with matching
	// taints. Use with NodeSelector or Affinity to target dedicated node
	// pools (e.g., GPU nodes, AI-agent pools).
	// +optional
	Tolerations []corev1.Toleration `json:"tolerations,omitempty"`

	// Affinity specifies node, pod, and pod-anti affinity rules for the
	// agent pod. Useful for spreading agents across nodes (anti-affinity)
	// or expressing scheduling preferences beyond simple NodeSelector.
	// +optional
	Affinity *corev1.Affinity `json:"affinity,omitempty"`

	// ImagePullSecrets specifies secrets used to pull container images
	// from private registries. Required when the agent image (or any
	// init container image) lives in a private registry.
	// +optional
	ImagePullSecrets []corev1.LocalObjectReference `json:"imagePullSecrets,omitempty"`

	// RuntimeClassName selects the RuntimeClass for the agent pod, such as
	// a gVisor or Kata Containers sandbox. The RuntimeClass must exist in
	// the cluster, or the pod is rejected at admission.
	// +optional
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=253
	// +kubebuilder:validation:Pattern=`^[a-z0-9]([-a-z0-9]*[a-z0-9])?(\.[a-z0-9]([-a-z0-9]*[a-z0-9])?)*$`
	RuntimeClassName *string `json:"runtimeClassName,omitempty"`

	// ServiceAccountName sets the pod's service account.
	// Use with workload identity systems such as IRSA on EKS, GKE
	// Workload Identity, or Azure Workload Identity.
	// +optional
	ServiceAccountName string `json:"serviceAccountName,omitempty"`

	// Volumes is a list of additional volumes to attach to the agent pod.
	// User-supplied volume names must not collide with Kelos-reserved
	// names ("workspace", "kelos-plugin", "kelos-github-token").
	// +optional
	Volumes []corev1.Volume `json:"volumes,omitempty"`

	// VolumeMounts is a list of additional volume mounts to add to the
	// agent container. Names must reference either a user-supplied volume
	// from Volumes or a Kelos-managed volume ("workspace", "kelos-plugin",
	// "kelos-github-token").
	// Applies only to the agent container; configure additional containers
	// directly via ExtraContainers or ExtraInitContainers.
	// +optional
	VolumeMounts []corev1.VolumeMount `json:"volumeMounts,omitempty"`

	// PodSecurityContext is applied to the agent pod. Fields set here
	// override Kelos defaults; fields left unset retain Kelos defaults
	// (in particular, FSGroup is retained when a workspace is mounted so
	// the agent user keeps read/write access to the workspace volume).
	// +optional
	PodSecurityContext *corev1.PodSecurityContext `json:"podSecurityContext,omitempty"`

	// ContainerSecurityContext is applied to the agent container. Use
	// this to declare allowPrivilegeEscalation=false, capabilities.drop=[ALL],
	// readOnlyRootFilesystem=true, etc., so the spawned pod can land in a
	// PSS restricted namespace. Applies only to the agent container;
	// configure additional containers directly via ExtraContainers or
	// ExtraInitContainers.
	// +optional
	ContainerSecurityContext *corev1.SecurityContext `json:"containerSecurityContext,omitempty"`

	// ExtraContainers is a list of additional containers to run alongside
	// the agent container in the same pod. These share the pod's network
	// namespace (accessible via localhost) and can mount user-supplied
	// volumes from the Volumes field.
	// Applies only to extra containers; to configure the agent container
	// itself, use the Resources, Env, VolumeMounts, and
	// ContainerSecurityContext fields.
	// Container names must not use the Kelos-reserved "kelos-" prefix or
	// collide with a built-in init container name: git-clone, remote-setup,
	// branch-setup, workspace-files, plugin-setup, skills-install.
	// +optional
	// +kubebuilder:validation:MaxItems=8
	// +listType=map
	// +listMapKey=name
	// +kubebuilder:validation:XValidation:rule="self.all(c, c.name != '')",message="extraContainers[].name must not be empty"
	// +kubebuilder:validation:XValidation:rule="self.all(c, !c.name.startsWith('kelos-') && !(c.name in ['git-clone', 'remote-setup', 'branch-setup', 'workspace-files', 'plugin-setup', 'skills-install']))",message="extraContainers[].name must not use the reserved 'kelos-' prefix or a built-in init container name"
	ExtraContainers []corev1.Container `json:"extraContainers,omitempty"`

	// ExtraInitContainers is a list of additional init containers to run
	// in the agent pod. They are placed after all Kelos built-in init
	// containers (git-clone, remote-setup, branch-setup, workspace-files,
	// plugin-setup, skills-install), ensuring the workspace is ready
	// before they start. Set restartPolicy: Always for sidecar semantics
	// (long-running services like databases) or leave it unset for
	// one-shot init tasks.
	// Containers can mount user-supplied volumes from the Volumes field
	// as well as Kelos-managed volumes (workspace, kelos-plugin,
	// kelos-github-token). Note that the workspace volume uses FSGroup-based
	// permissions; containers running as a UID outside the pod's FSGroup
	// will not have write access to the workspace.
	// Container names must not use the Kelos-reserved "kelos-" prefix or
	// collide with a built-in init container name: git-clone, remote-setup,
	// branch-setup, workspace-files, plugin-setup, skills-install.
	// +optional
	// +kubebuilder:validation:MaxItems=8
	// +listType=map
	// +listMapKey=name
	// +kubebuilder:validation:XValidation:rule="self.all(c, c.name != '')",message="extraInitContainers[].name must not be empty"
	// +kubebuilder:validation:XValidation:rule="self.all(c, !c.name.startsWith('kelos-') && !(c.name in ['git-clone', 'remote-setup', 'branch-setup', 'workspace-files', 'plugin-setup', 'skills-install']))",message="extraInitContainers[].name must not use the reserved 'kelos-' prefix or a built-in init container name"
	ExtraInitContainers []corev1.Container `json:"extraInitContainers,omitempty"`
}

// WorkerSpec groups execution environment fields shared by Task, Session,
// TaskTemplate, and WorkerPool. When workerPoolRef is set on a Task or
// TaskTemplate, these fields are optional and default to the pool's
// configuration.
//
// +kubebuilder:validation:XValidation:rule="!has(self.credentials) || self.credentials.type == 'none' || has(self.credentials.secretRef)",message="credentials.secretRef is required for api-key and oauth credential types"
type WorkerSpec struct {
	// Type specifies the agent type (e.g., claude-code).
	// +optional
	// +kubebuilder:validation:Enum=claude-code;codex;gemini;opencode;cursor;copilot;""
	Type string `json:"type,omitempty"`

	// Credentials specifies how to authenticate with the agent.
	// +optional
	Credentials *Credentials `json:"credentials,omitempty"`

	// Model optionally overrides the default model.
	// +optional
	Model string `json:"model,omitempty"`

	// Effort optionally controls how much reasoning effort the agent should use.
	// +optional
	Effort string `json:"effort,omitempty"`

	// Image optionally overrides the default agent container image.
	// +optional
	Image string `json:"image,omitempty"`

	// WorkspaceRef references a Workspace resource for the agent to work in.
	// +optional
	WorkspaceRef *WorkspaceReference `json:"workspaceRef,omitempty"`

	// AgentConfigRefs references an ordered list of AgentConfig resources.
	// +optional
	// +kubebuilder:validation:MinItems=1
	AgentConfigRefs []AgentConfigReference `json:"agentConfigRefs,omitempty"`

	// PodOverrides allows customizing the agent pod configuration.
	// +optional
	PodOverrides *PodOverrides `json:"podOverrides,omitempty"`
}

// TaskSpec defines the desired state of Task.
//
// Execution source (exactly one required):
//   - worker (inline): creates a Job using worker.type and worker.credentials.
//   - workerPoolRef: dispatches to a pre-warmed pool.
//   - type + credentials (legacy): equivalent to inline worker, kept for backward compatibility.
//
// +kubebuilder:validation:XValidation:rule="has(self.workerPoolRef) || (has(self.worker) && has(self.worker.type) && size(self.worker.type) > 0) || (has(self.type) && size(self.type) > 0 && has(self.credentials) && size(self.credentials.type) > 0)",message="either workerPoolRef, worker with type, or type with credentials is required"
// +kubebuilder:validation:XValidation:rule="has(self.workerPoolRef) || !has(self.worker) || has(self.worker.credentials)",message="worker.credentials is required for inline execution"
// +kubebuilder:validation:XValidation:rule="!has(self.workerPoolRef) || (!has(self.type) && !has(self.credentials))",message="workerPoolRef is mutually exclusive with inline type/credentials"
// +kubebuilder:validation:XValidation:rule="!has(self.workerPoolRef) || !has(self.worker)",message="workerPoolRef is mutually exclusive with inline worker (per-task overrides not yet supported)"
// +kubebuilder:validation:XValidation:rule="!has(self.worker) || (!has(self.type) && !has(self.credentials))",message="worker is mutually exclusive with legacy type/credentials fields"
// +kubebuilder:validation:XValidation:rule="!has(self.workerPoolRef) || !has(self.image) || size(self.image) == 0",message="image is not supported with workerPoolRef"
// +kubebuilder:validation:XValidation:rule="!has(self.workerPoolRef) || !has(self.workspaceRef)",message="workspaceRef is not supported with workerPoolRef"
// +kubebuilder:validation:XValidation:rule="!has(self.workerPoolRef) || !has(self.agentConfigRefs) || size(self.agentConfigRefs) == 0",message="agentConfigRefs is not supported with workerPoolRef"
// +kubebuilder:validation:XValidation:rule="!has(self.workerPoolRef) || !has(self.dependsOn) || size(self.dependsOn) == 0",message="dependsOn is not supported with workerPoolRef"
// +kubebuilder:validation:XValidation:rule="!has(self.workerPoolRef) || !has(self.branch) || size(self.branch) == 0",message="branch is not supported with workerPoolRef"
// +kubebuilder:validation:XValidation:rule="!has(self.workerPoolRef) || !has(self.concurrency)",message="concurrency is not supported with workerPoolRef"
// +kubebuilder:validation:XValidation:rule="!has(self.workerPoolRef) || !has(self.ttlSecondsAfterFinished)",message="ttlSecondsAfterFinished is not supported with workerPoolRef"
// +kubebuilder:validation:XValidation:rule="!has(self.workerPoolRef) || !has(self.podFailurePolicy)",message="podFailurePolicy is not supported with workerPoolRef"
// +kubebuilder:validation:XValidation:rule="!has(self.workerPoolRef) || !has(self.podOverrides)",message="podOverrides is not supported with workerPoolRef"
type TaskSpec struct {
	// ResultsStorageRef selects a named external backend. Omit to keep results in Task status.
	// +optional
	ResultsStorageRef *ResultsStorageReference `json:"resultsStorageRef,omitempty"`

	// Worker defines the execution environment for this Task.
	// Mutually exclusive with workerPoolRef.
	// +optional
	Worker *WorkerSpec `json:"worker,omitempty"`

	// WorkerPoolRef references a WorkerPool resource for persistent execution.
	// When set, the Task is dispatched to a pre-warmed worker pod instead of
	// creating a one-shot Job. Mutually exclusive with worker, type/credentials,
	// image, workspaceRef, agentConfigRefs, branch, concurrency, dependsOn,
	// ttlSecondsAfterFinished, podFailurePolicy, and podOverrides.
	// +optional
	WorkerPoolRef *WorkerPoolReference `json:"workerPoolRef,omitempty"`

	// Type specifies the agent type (e.g., claude-code).
	//
	// Deprecated: use spec.worker.type instead.
	// +optional
	// +kubebuilder:validation:Enum=claude-code;codex;gemini;opencode;cursor;copilot;""
	Type string `json:"type,omitempty"`

	// Prompt is the task prompt to send to the agent.
	// +kubebuilder:validation:Required
	Prompt string `json:"prompt"`

	// Credentials specifies how to authenticate with the agent.
	//
	// Deprecated: use spec.worker.credentials instead.
	// +optional
	// +kubebuilder:validation:XValidation:rule="size(self.type) == 0 || self.type == 'none' || has(self.secretRef)",message="secretRef is required for api-key and oauth credential types"
	Credentials *Credentials `json:"credentials,omitempty"`

	// Model optionally overrides the default model.
	//
	// Deprecated: use spec.worker.model instead.
	// +optional
	Model string `json:"model,omitempty"`

	// Effort optionally controls how much reasoning effort the agent should use.
	// Values are agent-specific and passed through without validation.
	//
	// Deprecated: use spec.worker.effort instead.
	// +optional
	Effort string `json:"effort,omitempty"`

	// Image optionally overrides the default agent container image.
	// Custom images must implement the agent image interface
	// (see docs/agent-image-interface.md).
	//
	// Deprecated: use spec.worker.image instead.
	// +optional
	Image string `json:"image,omitempty"`

	// WorkspaceRef optionally references a Workspace resource for the agent to work in.
	//
	// Deprecated: use spec.worker.workspaceRef instead.
	// +optional
	WorkspaceRef *WorkspaceReference `json:"workspaceRef,omitempty"`

	// AgentConfigRefs references an ordered list of AgentConfig resources.
	// Configs are merged in order: agentsMD is concatenated, plugins/skills
	// are appended, mcpServers are appended with later entries winning on
	// name collision.
	//
	// Deprecated: use spec.worker.agentConfigRefs instead.
	// +optional
	// +kubebuilder:validation:MinItems=1
	AgentConfigRefs []AgentConfigReference `json:"agentConfigRefs,omitempty"`

	// DependsOn lists Task names that must succeed before this Task starts.
	// +optional
	DependsOn []string `json:"dependsOn,omitempty"`

	// Branch is the git branch this Task works on. When set, an init
	// container checks out this branch before the agent starts. Unless
	// Concurrency is set, the Task joins the concurrency group
	// "<workspace>:<branch>", so only one such Task runs at a time for the
	// same workspace and Branch.
	// +optional
	Branch string `json:"branch,omitempty"`

	// Concurrency puts this Task in a concurrency group. At most one Task
	// per group runs at a time within a namespace; the others wait in
	// creation order. Omit to use the default group "<workspace>:<branch>"
	// when Branch is set, or no group when it is not. Setting a group
	// replaces the default, so a Task that only reads the branch can use a
	// group of its own to neither wait for nor block Tasks that push to it.
	// An explicit group equal to a default group, such as
	// "my-workspace:main", shares that branch's lock.
	// +optional
	Concurrency *TaskConcurrency `json:"concurrency,omitempty"`

	// UpstreamRepo is the upstream repository in "owner/repo" format.
	// When set, the KELOS_UPSTREAM_REPO environment variable is injected
	// into the agent container so that post-run PR capture and gh CLI
	// operations target the correct repository in fork workflows.
	// +optional
	UpstreamRepo string `json:"upstreamRepo,omitempty"`

	// TTLSecondsAfterFinished limits the lifetime of a Task that has finished
	// execution (either Succeeded or Failed). If set, the Task will be
	// automatically deleted after the given number of seconds once it reaches
	// a terminal phase, allowing TaskSpawner to create a new Task.
	// If this field is unset, the Task will not be automatically deleted.
	// If this field is set to zero, the Task will be eligible to be deleted
	// immediately after it finishes.
	// +optional
	// +kubebuilder:validation:Minimum=0
	TTLSecondsAfterFinished *int32 `json:"ttlSecondsAfterFinished,omitempty"`

	// PodFailurePolicy specifies how failed pods affect the backing Job's
	// retry accounting. If unset, Kelos leaves Job.spec.podFailurePolicy unset
	// and Kubernetes default Job handling applies.
	// +optional
	// +kubebuilder:validation:XValidation:rule="self.rules.all(r, r.action != 'FailIndex')",message="podFailurePolicy.rules[].action FailIndex is not supported for Task Jobs"
	PodFailurePolicy *batchv1.PodFailurePolicy `json:"podFailurePolicy,omitempty"`

	// PodOverrides allows customizing the agent pod configuration.
	//
	// Deprecated: use spec.worker.podOverrides instead.
	// +optional
	PodOverrides *PodOverrides `json:"podOverrides,omitempty"`
}

// ResultsStorageReference identifies an operator-configured results backend.
type ResultsStorageReference struct {
	// +kubebuilder:validation:MinLength=1
	Name string `json:"name"`
}

// ResultsStorage is the resolved location of a collection of result files.
type ResultsStorage struct {
	// +kubebuilder:validation:Enum=gcs
	Type string            `json:"type"`
	GCS  GCSResultsStorage `json:"gcs"`
}

// GCSResultsStorage locates results in Google Cloud Storage.
type GCSResultsStorage struct {
	// +kubebuilder:validation:MinLength=1
	Bucket string `json:"bucket"`
}

// TaskStatus defines the observed state of Task.
// +kubebuilder:validation:XValidation:rule="!has(oldSelf.resultsStorage) || (has(self.resultsStorage) && self.resultsStorage == oldSelf.resultsStorage)",message="Resolved results storage is immutable"
type TaskStatus struct {
	// ResultsStorage is the pinned location of external results. It contains no credentials.
	// +optional
	ResultsStorage *ResultsStorage `json:"resultsStorage,omitempty"`

	// Phase represents the current phase of the Task.
	// +optional
	Phase TaskPhase `json:"phase,omitempty"`

	// JobName is the name of the Job created for this Task.
	// +optional
	JobName string `json:"jobName,omitempty"`

	// PodName is the name of the Pod running the Task.
	// +optional
	PodName string `json:"podName,omitempty"`

	// StartTime is when the Task started running.
	// +optional
	StartTime *metav1.Time `json:"startTime,omitempty"`

	// CompletionTime is when the Task completed.
	// +optional
	CompletionTime *metav1.Time `json:"completionTime,omitempty"`

	// Message provides additional information about the current status.
	// +optional
	Message string `json:"message,omitempty"`

	// Outputs contains URLs and references produced by the agent
	// (e.g. branch names, PR URLs).
	// +optional
	Outputs []string `json:"outputs,omitempty"`

	// Results contains structured key-value outputs produced by the agent.
	// +optional
	Results map[string]string `json:"results,omitempty"`

	// Usage contains structured cost and token usage populated from results
	// when the Task reaches a terminal phase.
	// +optional
	Usage *TaskUsage `json:"usage,omitempty"`

	// Conditions provides detailed status information.
	// +optional
	// +listType=map
	// +listMapKey=type
	// +patchMergeKey=type
	// +patchStrategy=merge
	Conditions []metav1.Condition `json:"conditions,omitempty" patchStrategy:"merge" patchMergeKey:"type"`
}

// TaskUsage contains structured cost and token usage reported by the agent.
type TaskUsage struct {
	// CostUSD is the reported agent cost in USD.
	// +optional
	// +kubebuilder:validation:XValidation:rule="type(self) == int ? self >= 0 : !quantity(self).isLessThan(quantity('0'))",message="costUSD must be non-negative"
	CostUSD *resource.Quantity `json:"costUSD,omitempty"`

	// InputTokens is the number of input tokens consumed.
	// +optional
	// +kubebuilder:validation:Minimum=0
	InputTokens *int64 `json:"inputTokens,omitempty"`

	// OutputTokens is the number of output tokens produced.
	// +optional
	// +kubebuilder:validation:Minimum=0
	OutputTokens *int64 `json:"outputTokens,omitempty"`
}

// +genclient
// +kubebuilder:object:root=true
// +kubebuilder:storageversion
// +kubebuilder:subresource:status
// +kubebuilder:printcolumn:name="Type",type=string,JSONPath=`.spec.type`
// +kubebuilder:printcolumn:name="Phase",type=string,JSONPath=`.status.phase`
// +kubebuilder:printcolumn:name="Worker Type",type=string,JSONPath=`.spec.worker.type`,priority=1
// +kubebuilder:printcolumn:name="Pool",type=string,JSONPath=`.spec.workerPoolRef.name`,priority=1
// +kubebuilder:printcolumn:name="Branch",type=string,JSONPath=`.spec.branch`,priority=1
// +kubebuilder:printcolumn:name="Depends On",type=string,JSONPath=`.spec.dependsOn`,priority=1
// +kubebuilder:printcolumn:name="Age",type=date,JSONPath=`.metadata.creationTimestamp`

// Task is the Schema for the tasks API.
type Task struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="Task spec is immutable after creation"
	Spec   TaskSpec   `json:"spec,omitempty"`
	Status TaskStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// TaskList contains a list of Task.
type TaskList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []Task `json:"items"`
}

func init() {
	SchemeBuilder.Register(&Task{}, &TaskList{})
}

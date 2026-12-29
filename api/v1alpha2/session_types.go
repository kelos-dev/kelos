package v1alpha2

import (
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
)

// SessionPhase represents the infrastructure lifecycle of a Session.
type SessionPhase string

const (
	// SessionPhasePending means the Session Pod is being prepared.
	SessionPhasePending SessionPhase = "Pending"
	// SessionPhaseReady means the Session runtime is ready for clients.
	SessionPhaseReady SessionPhase = "Ready"
	// SessionPhaseSuspended means the Session runtime is suspended.
	SessionPhaseSuspended SessionPhase = "Suspended"
	// SessionPhaseFailed means the Session cannot accept clients.
	SessionPhaseFailed SessionPhase = "Failed"
)

const (
	// SessionConditionReady indicates whether the Session infrastructure is ready for clients.
	SessionConditionReady = "Ready"
	// SessionConditionActive indicates whether the Session runtime has an unfinished turn.
	SessionConditionActive = "Active"
	// SessionReasonIdlePolicyTriggered identifies a Session suspended by its idle policy.
	SessionReasonIdlePolicyTriggered = "IdlePolicyTriggered"
)

// SessionPullRequestState represents the observed state of a Session pull request.
type SessionPullRequestState string

const (
	// SessionPullRequestStateDraft means the pull request is open as a draft.
	SessionPullRequestStateDraft SessionPullRequestState = "Draft"
	// SessionPullRequestStateOpen means the pull request is open for review.
	SessionPullRequestStateOpen SessionPullRequestState = "Open"
	// SessionPullRequestStateQueued means the pull request is in a merge queue.
	SessionPullRequestStateQueued SessionPullRequestState = "Queued"
	// SessionPullRequestStateMerged means the pull request has been merged.
	SessionPullRequestStateMerged SessionPullRequestState = "Merged"
	// SessionPullRequestStateClosed means the pull request was closed without merging.
	SessionPullRequestStateClosed SessionPullRequestState = "Closed"
)

// SessionPullRequestChecksState summarizes the GitHub checks for a Session pull request.
type SessionPullRequestChecksState string

const (
	// SessionPullRequestChecksStatePending means at least one check has not completed.
	SessionPullRequestChecksStatePending SessionPullRequestChecksState = "Pending"
	// SessionPullRequestChecksStateSuccess means all checks completed without a failure.
	SessionPullRequestChecksStateSuccess SessionPullRequestChecksState = "Success"
	// SessionPullRequestChecksStateFailure means at least one check failed or was cancelled.
	SessionPullRequestChecksStateFailure SessionPullRequestChecksState = "Failure"
)

// SessionPullRequestChecks summarizes the GitHub checks for a pull request.
type SessionPullRequestChecks struct {
	// State is the aggregate state of the checks.
	// +kubebuilder:validation:Enum=Pending;Success;Failure
	State SessionPullRequestChecksState `json:"state"`

	// Completed is the number of checks that have completed.
	// +kubebuilder:validation:Minimum=0
	Completed int32 `json:"completed"`

	// Total is the total number of checks.
	// +kubebuilder:validation:Minimum=1
	Total int32 `json:"total"`
}

// SessionPullRequest describes the pull request associated with a Session branch.
type SessionPullRequest struct {
	// URL is the pull request web URL.
	URL string `json:"url"`

	// State is the observed pull request state.
	// +kubebuilder:validation:Enum=Draft;Open;Queued;Merged;Closed
	State SessionPullRequestState `json:"state"`

	// Checks summarizes the GitHub checks for the pull request or its merge queue entry.
	// +optional
	Checks *SessionPullRequestChecks `json:"checks,omitempty"`
}

// SessionSpec defines the desired state of a Session.
//
// +kubebuilder:validation:XValidation:rule="has(self.worker.type) && self.worker.type in ['claude-code', 'codex', 'opencode', 'copilot']",message="worker.type must be claude-code, codex, opencode, or copilot"
// +kubebuilder:validation:XValidation:rule="!has(self.initialBranch) || size(self.initialBranch) == 0 || has(self.worker.workspaceRef)",message="worker.workspaceRef is required when initialBranch is set"
type SessionSpec struct {
	// Worker defines the agent and execution environment for this Session.
	Worker WorkerSpec `json:"worker"`

	// Agora adds messaging tools and instructions. Incoming mail from other
	// Agora users can start turns in the main conversation while the Pod runs.
	// Enabling requires controller provisioning.
	// Set to an empty object ({}) to enable. Omitted or null disables it.
	// Changing this field on a running Session replaces the Pod, can interrupt
	// active turns and discards an emptyDir workspace. Disabling retains the
	// mailbox and credential. Session deletion still waits for retirement.
	// +optional
	Agora *SessionAgora `json:"agora,omitempty"`

	// PromptSuggestions enables suggested follow-up prompts in Session
	// conversations, including subsessions. Defaults to false. Generating suggestions
	// uses additional model requests. Codex and OpenCode apply changes to subsequent requests.
	// Claude Code resumes its agent processes in the same Pod with the updated setting
	// once the Session and its subsessions are idle. Copilot ignores this setting.
	// +optional
	// +kubebuilder:default=false
	PromptSuggestions *bool `json:"promptSuggestions,omitempty"`

	// Suspend stops the Session runtime without deleting the Session.
	// Set this field back to false to resume the runtime. Defaults to false.
	// +optional
	// +kubebuilder:default=false
	Suspend *bool `json:"suspend,omitempty"`

	// InitialBranch is the git branch to check out when initializing the Session
	// workspace. If the branch exists on the origin remote, the Session checks
	// it out; otherwise, it creates the branch from the Workspace ref.
	// Requires worker.workspaceRef.
	// +optional
	InitialBranch string `json:"initialBranch,omitempty"`

	// InitialPrompt is submitted automatically when the Session starts without
	// retained conversation history. Persistent workspace history prevents it
	// from being submitted again after Pod replacement. An emptyDir workspace
	// loses that history and may submit the prompt again after Pod replacement.
	// +optional
	InitialPrompt string `json:"initialPrompt,omitempty"`

	// VolumeClaimTemplate defines persistent storage for the Session workspace.
	// Persistent storage is recommended for Sessions that must retain conversation
	// history and avoid replaying the initial prompt after Pod replacement. Omit
	// this field to use an ephemeral emptyDir workspace, primarily for development.
	// +optional
	VolumeClaimTemplate *corev1.PersistentVolumeClaimSpec `json:"volumeClaimTemplate,omitempty"`

	// IdlePolicy configures automatic lifecycle actions taken after a Session has
	// been continuously idle. A Session is idle when it has no active turn and
	// reports no activity; idleness is measured from the later of the last
	// reported activity time and the Session creation time, and renewed activity
	// resets the idle period.
	// +optional
	IdlePolicy *SessionIdlePolicy `json:"idlePolicy,omitempty"`
}

// SessionAgora requests a controller-provisioned Agora mailbox.
type SessionAgora struct{}

// SessionIdlePolicy configures automatic lifecycle actions for an idle Session.
// +kubebuilder:validation:XValidation:rule="!has(self.suspendAfterSeconds) || !has(self.deleteAfterSeconds) || self.suspendAfterSeconds < self.deleteAfterSeconds",message="suspendAfterSeconds must be less than deleteAfterSeconds when both are set"
type SessionIdlePolicy struct {
	// SuspendAfterSeconds stops the Session runtime once it has been continuously
	// idle for the given number of seconds without changing Session.spec.suspend.
	// Selecting the Session in the web interface or starting a terminal connection
	// resumes it. If this field is unset, the Session is never suspended for
	// idleness. If it is set to zero, the Session is eligible for suspension as
	// soon as it goes idle. When DeleteAfterSeconds is also set,
	// SuspendAfterSeconds must be less than DeleteAfterSeconds.
	// +optional
	// +kubebuilder:validation:Minimum=0
	SuspendAfterSeconds *int32 `json:"suspendAfterSeconds,omitempty"`

	// DeleteAfterSeconds deletes the Session once it has been continuously idle
	// for the given number of seconds. Deleting the Session removes its workspace
	// storage, so any uncommitted workspace changes are lost. If this field is
	// unset, the Session is never deleted for idleness. If it is set to zero, the
	// Session is eligible for deletion as soon as it goes idle.
	// +optional
	// +kubebuilder:validation:Minimum=0
	DeleteAfterSeconds *int32 `json:"deleteAfterSeconds,omitempty"`
}

// SessionStatus defines the observed state of a Session.
type SessionStatus struct {
	// ObservedGeneration is the most recent generation observed by the controller.
	// +optional
	ObservedGeneration int64 `json:"observedGeneration,omitempty"`

	// Phase represents the current infrastructure phase of the Session.
	// +optional
	Phase SessionPhase `json:"phase,omitempty"`

	// AgoraHandle identifies this Session UID's mailbox while Agora is enabled.
	// The runtime can patch status. Verify identity in the Agora directory.
	// +optional
	AgoraHandle string `json:"agoraHandle,omitempty"`

	// PodName is the name of the Pod that hosts the Session runtime.
	// +optional
	PodName string `json:"podName,omitempty"`

	// PodUID identifies the Pod that owns the live conversation process.
	// +optional
	PodUID types.UID `json:"podUID,omitempty"`

	// Message provides additional information about the current phase.
	// +optional
	Message string `json:"message,omitempty"`

	// LastActivityTime is when the runtime activity was first reported or last changed.
	// Pod replacement does not change this timestamp.
	// +optional
	LastActivityTime *metav1.Time `json:"lastActivityTime,omitempty"`

	// LastNotification describes the latest input request or turn outcome needing attention.
	// Answered or cancelled requests are excluded without restoring older outcomes.
	// If no pending request or later outcome remains, the field is cleared.
	// Interrupted turns and removal of the event from retained history also clear it.
	// +optional
	LastNotification *SessionNotification `json:"lastNotification,omitempty"`

	// Model is the model reported by the Session runtime.
	// +optional
	Model string `json:"model,omitempty"`

	// Usage is cumulative observed agent usage across the main conversation and subsessions.
	// +optional
	Usage *TaskUsage `json:"usage,omitempty"`

	// Branch is the currently checked-out git branch in the Session workspace.
	// +optional
	Branch string `json:"branch,omitempty"`

	// PullRequest describes the pull request associated with Branch, when one exists.
	// +optional
	PullRequest *SessionPullRequest `json:"pullRequest,omitempty"`

	// Conditions provides detailed status information.
	// +optional
	// +listType=map
	// +listMapKey=type
	// +patchMergeKey=type
	// +patchStrategy=merge
	Conditions []metav1.Condition `json:"conditions,omitempty" patchStrategy:"merge" patchMergeKey:"type"`
}

// SessionNotificationType identifies why a Session needs attention.
type SessionNotificationType string

const (
	// SessionNotificationTypeInputRequested means the Session needs an answer.
	SessionNotificationTypeInputRequested SessionNotificationType = "InputRequested"
	// SessionNotificationTypeTurnCompleted means the Session finished its work.
	SessionNotificationTypeTurnCompleted SessionNotificationType = "TurnCompleted"
	// SessionNotificationTypeTurnFailed means the Session's work failed.
	SessionNotificationTypeTurnFailed SessionNotificationType = "TurnFailed"
)

// SessionNotification describes an event that may need a user's attention.
type SessionNotification struct {
	// ID is an opaque event identity, stable across runtime restarts.
	// Clients should compare IDs only for equality.
	// +kubebuilder:validation:MinLength=1
	ID string `json:"id"`

	// Type identifies the reason for the notification.
	// +kubebuilder:validation:Enum=InputRequested;TurnCompleted;TurnFailed
	Type SessionNotificationType `json:"type"`

	// EventTime is when the event occurred.
	EventTime metav1.Time `json:"eventTime"`
}

// +genclient
// +kubebuilder:object:root=true
// +kubebuilder:storageversion
// +kubebuilder:subresource:status
// +kubebuilder:resource:shortName=sess
// +kubebuilder:printcolumn:name="Type",type=string,JSONPath=`.spec.worker.type`
// +kubebuilder:printcolumn:name="Phase",type=string,JSONPath=`.status.phase`
// +kubebuilder:printcolumn:name="Pod",type=string,JSONPath=`.status.podName`
// +kubebuilder:printcolumn:name="Age",type=date,JSONPath=`.metadata.creationTimestamp`

// Session is the Schema for the sessions API.
type Session struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +kubebuilder:validation:Required
	// +kubebuilder:validation:XValidation:rule="has(self.worker.credentials)",message="worker.credentials is required"
	// +kubebuilder:validation:XValidation:rule="has(self.worker.type) == has(oldSelf.worker.type) && (!has(self.worker.type) || self.worker.type == oldSelf.worker.type)",message="worker.type is immutable"
	// +kubebuilder:validation:XValidation:rule="(!has(self.worker.effort) ? '' : self.worker.effort) == (!has(oldSelf.worker.effort) ? '' : oldSelf.worker.effort)",message="worker.effort is immutable"
	// +kubebuilder:validation:XValidation:rule="(!has(self.worker.image) ? '' : self.worker.image) == (!has(oldSelf.worker.image) ? '' : oldSelf.worker.image)",message="worker.image is immutable"
	// +kubebuilder:validation:XValidation:rule="has(self.worker.workspaceRef) == has(oldSelf.worker.workspaceRef) && (!has(self.worker.workspaceRef) || self.worker.workspaceRef == oldSelf.worker.workspaceRef)",message="worker.workspaceRef is immutable"
	// +kubebuilder:validation:XValidation:rule="(!has(self.initialBranch) ? '' : self.initialBranch) == (!has(oldSelf.initialBranch) ? '' : oldSelf.initialBranch)",message="initialBranch is immutable"
	// +kubebuilder:validation:XValidation:rule="(!has(self.initialPrompt) ? '' : self.initialPrompt) == (!has(oldSelf.initialPrompt) ? '' : oldSelf.initialPrompt)",message="initialPrompt is immutable"
	// +kubebuilder:validation:XValidation:rule="has(self.volumeClaimTemplate) == has(oldSelf.volumeClaimTemplate) && (!has(self.volumeClaimTemplate) || self.volumeClaimTemplate == oldSelf.volumeClaimTemplate)",message="volumeClaimTemplate is immutable"
	Spec   SessionSpec   `json:"spec"`
	Status SessionStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// SessionList contains a list of Session.
type SessionList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []Session `json:"items"`
}

func init() {
	SchemeBuilder.Register(&Session{}, &SessionList{})
}

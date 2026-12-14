package v1alpha2

import (
	batchv1 "k8s.io/api/batch/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// TaskSpawnerPhase represents the current phase of a TaskSpawner.
type TaskSpawnerPhase string

const (
	// TaskSpawnerPhasePending means the TaskSpawner has been accepted but the spawner is not yet running.
	TaskSpawnerPhasePending TaskSpawnerPhase = "Pending"
	// TaskSpawnerPhaseRunning means the spawner is actively polling and creating tasks.
	TaskSpawnerPhaseRunning TaskSpawnerPhase = "Running"
	// TaskSpawnerPhaseFailed means the spawner has failed.
	TaskSpawnerPhaseFailed TaskSpawnerPhase = "Failed"
	// TaskSpawnerPhaseSuspended means the spawner is paused by the user.
	TaskSpawnerPhaseSuspended TaskSpawnerPhase = "Suspended"
)

// When defines the conditions that trigger task spawning.
// Exactly one field must be set.
type When struct {
	// GitHubIssues discovers issues from a GitHub repository.
	// +optional
	GitHubIssues *GitHubIssues `json:"githubIssues,omitempty"`

	// GitHubPullRequests discovers pull requests from a GitHub repository.
	// +optional
	GitHubPullRequests *GitHubPullRequests `json:"githubPullRequests,omitempty"`

	// Cron triggers task spawning on a cron schedule.
	// +optional
	Cron *Cron `json:"cron,omitempty"`

	// Jira discovers issues from a Jira project.
	// +optional
	Jira *Jira `json:"jira,omitempty"`

	// GitHubWebhook triggers task spawning on GitHub webhook events.
	// +optional
	GitHubWebhook *GitHubWebhook `json:"githubWebhook,omitempty"`

	// LinearWebhook triggers task spawning on Linear webhook events.
	// +optional
	LinearWebhook *LinearWebhook `json:"linearWebhook,omitempty"`

	// GenericWebhook triggers task spawning from arbitrary HTTP POST payloads.
	// Any system that can send an HTTP POST with a JSON body can trigger
	// tasks through this source. On the per-source server the URL path is
	// /webhook/<source>; deliveries are not signature-verified, so restrict
	// access at the network layer. Set gatewayRef to route through a
	// WebhookGateway instead.
	// +optional
	GenericWebhook *GenericWebhook `json:"webhook,omitempty"`

	// Slack discovers work items from Slack messages via Socket Mode.
	// The centralized kelos-slack-server connects to Slack via an outbound
	// WebSocket (no ingress required) and routes messages to matching agents.
	// +optional
	Slack *Slack `json:"slack,omitempty"`
}

// Cron triggers task spawning on a cron schedule.
type Cron struct {
	// Schedule is a cron expression (e.g., "0 9 * * 1" for every Monday at 9am).
	// +kubebuilder:validation:Required
	Schedule string `json:"schedule"`
}

// GitHubReporting configures status reporting back to GitHub.
// All GitHub sources (issues, pull requests, webhooks) support comment
// reporting. The Checks field is supported for githubPullRequests and for
// githubWebhook sources that include at least one pull-request event type or
// only match issue_comment events on pull requests; other sources reject it
// via CEL validation.
type GitHubReporting struct {
	// Enabled posts standard status comments back to the originating GitHub issue or PR.
	//
	// Deprecated: use Comments instead.
	// +optional
	Enabled bool `json:"enabled,omitempty"`

	// Comments configures task status comments on the originating GitHub issue
	// or pull request. When nil, no comments are posted unless the deprecated
	// Enabled field is true.
	// +optional
	Comments *GitHubCommentsReporting `json:"comments,omitempty"`

	// Checks creates GitHub Check Runs for pull request tasks. When nil,
	// no Check Runs are created. Supported for githubPullRequests and
	// githubWebhook sources with pull-request event types or PR-scoped
	// issue_comment filters.
	// +optional
	Checks *GitHubChecksReporting `json:"checks,omitempty"`
}

// GitHubCommentMode controls how task status comments are reused.
type GitHubCommentMode string

const (
	// GitHubCommentModePerTask creates one status comment for each Task and
	// updates it as that Task's phase changes.
	GitHubCommentModePerTask GitHubCommentMode = "PerTask"

	// GitHubCommentModeSticky maintains one status comment per TaskSpawner and
	// originating issue or pull request, updating it across Tasks.
	GitHubCommentModeSticky GitHubCommentMode = "Sticky"
)

// GitHubCommentsReporting configures GitHub task status comment reporting.
type GitHubCommentsReporting struct {
	// Mode controls whether comments are created per Task or reused across
	// Tasks from the same TaskSpawner and originating issue or pull request.
	// Defaults to PerTask.
	// +optional
	// +kubebuilder:default=PerTask
	// +kubebuilder:validation:Enum=PerTask;Sticky
	Mode GitHubCommentMode `json:"mode,omitempty"`
}

// GitHubChecksReporting configures GitHub Check Run reporting for pull
// request tasks, enabling branch protection and merge queue integration.
// When present, the spawner creates a Check Run when a task starts (status:
// in_progress) and updates it when the task completes (conclusion:
// success/failure). The check name appears in the Check Run title, while
// the task name appears in the summary.
// Requires the GitHub token to have checks:write permission.
type GitHubChecksReporting struct {
	// Name overrides the default Check Run name ("Kelos: <taskspawner-name>").
	// This name appears in branch protection rule configuration and the PR
	// Checks tab. The default is stable across releases; note that renaming
	// the TaskSpawner changes the default and may require updating any branch
	// protection rules that reference it.
	// +optional
	// +kubebuilder:validation:MaxLength=100
	Name string `json:"name,omitempty"`
}

// GitHubTeamRef identifies a GitHub team in org/team-slug format.
// +kubebuilder:validation:Pattern=`^[^/]+/[^/]+$`
type GitHubTeamRef string

// GitHubCommentPolicy configures comment-based workflow control on GitHub items.
// A matching command is honored if the actor matches any configured user,
// team, or minimum permission rule.
type GitHubCommentPolicy struct {
	// TriggerComment requires a matching command for the item to be included.
	// When set alone, only items with a matching command are discovered.
	// +optional
	TriggerComment string `json:"triggerComment,omitempty"`

	// ExcludeComments blocks items whose most recent matching command is an
	// exclude command. When combined with TriggerComment, the most recent
	// matching command wins.
	// +optional
	ExcludeComments []string `json:"excludeComments,omitempty"`

	// AllowedUsers restricts comment control to specific GitHub usernames.
	// +optional
	AllowedUsers []string `json:"allowedUsers,omitempty"`

	// AllowedTeams restricts comment control to specific GitHub teams in
	// org/team-slug format.
	// +optional
	AllowedTeams []GitHubTeamRef `json:"allowedTeams,omitempty"`

	// MinimumPermission restricts comment control to users with at least the
	// given repository permission.
	// +kubebuilder:validation:Enum=read;triage;write;maintain;admin
	// +optional
	MinimumPermission string `json:"minimumPermission,omitempty"`
}

// GitHubIssues discovers issues from a GitHub repository.
// By default the repository owner and name are derived from the workspace's
// repo URL specified in taskTemplate.workspaceRef. Set the Repo field to
// override this — useful for fork workflows where the workspace points to a
// fork but issues should be discovered from the upstream repository.
// If the workspace has a secretRef, it is used for GitHub API authentication.
// +kubebuilder:validation:XValidation:rule="!has(self.reporting) || !has(self.reporting.checks)",message="checks reporting is not supported for githubIssues source"
type GitHubIssues struct {
	// Repo optionally overrides the repository to poll for issues, in
	// "owner/repo" format or as a full URL. When empty, the repository
	// is derived from the workspace repo URL in taskTemplate.workspaceRef.
	// Use this for fork workflows where the workspace points to a fork
	// but issues should be discovered from the upstream repository.
	// +optional
	Repo string `json:"repo,omitempty"`

	// Types specifies which item types to discover: "issues", "pulls", or both.
	// +kubebuilder:validation:Items:Enum=issues;pulls
	// +kubebuilder:default={"issues"}
	// +optional
	Types []string `json:"types,omitempty"`

	// Labels filters issues by labels.
	// +optional
	Labels []string `json:"labels,omitempty"`

	// ExcludeLabels filters out issues that have any of these labels (client-side).
	// +optional
	ExcludeLabels []string `json:"excludeLabels,omitempty"`

	// State filters issues by state (open, closed, all). Defaults to open.
	// +kubebuilder:validation:Enum=open;closed;all
	// +kubebuilder:default=open
	// +optional
	State string `json:"state,omitempty"`

	// CommentPolicy configures comment-based workflow control and authorization.
	// +optional
	CommentPolicy *GitHubCommentPolicy `json:"commentPolicy,omitempty"`

	// Assignee filters issues by assignee username. Use "*" for issues with
	// any assignee, or "none" for issues with no assignee. When empty, no
	// assignee filtering is applied (server-side via GitHub API).
	// +optional
	Assignee string `json:"assignee,omitempty"`

	// Author filters issues by the username of the user who created them
	// (server-side via GitHub API's "creator" parameter). When empty, no
	// author filtering is applied.
	// +optional
	Author string `json:"author,omitempty"`

	// ExcludeAuthors filters out issues created by any of these usernames
	// (client-side). When empty, no author exclusion is applied.
	// +optional
	ExcludeAuthors []string `json:"excludeAuthors,omitempty"`

	// PriorityLabels defines a label-based priority order for discovered items.
	// When maxConcurrency limits how many tasks are created per cycle,
	// items are sorted by the first matching label before task creation.
	// Index 0 is the highest priority. Items without a matching label
	// are scheduled last. When empty, items are processed in discovery order.
	// +optional
	PriorityLabels []string `json:"priorityLabels,omitempty"`

	// Reporting configures status reporting back to the originating GitHub issue.
	// +optional
	Reporting *GitHubReporting `json:"reporting,omitempty"`

	// PollInterval is how often this source is polled (e.g., "30s", "5m").
	// When empty, a default of 5m is used.
	// +optional
	PollInterval string `json:"pollInterval,omitempty"`
}

// GitHubPullRequests discovers pull requests from a GitHub repository.
// By default the repository owner and name are derived from the workspace's
// repo URL specified in taskTemplate.workspaceRef. Set the Repo field to
// override this — useful for fork workflows where the workspace points to a
// fork but pull requests should be discovered from the upstream repository.
// If the workspace has a secretRef, it is used for GitHub API authentication.
type GitHubPullRequests struct {
	// Repo optionally overrides the repository to poll for pull requests, in
	// "owner/repo" format or as a full URL. When empty, the repository
	// is derived from the workspace repo URL in taskTemplate.workspaceRef.
	// Use this for fork workflows where the workspace points to a fork
	// but pull requests should be discovered from the upstream repository.
	// +optional
	Repo string `json:"repo,omitempty"`

	// Labels filters pull requests by labels.
	// +optional
	Labels []string `json:"labels,omitempty"`

	// ExcludeLabels filters out pull requests that have any of these labels (client-side).
	// +optional
	ExcludeLabels []string `json:"excludeLabels,omitempty"`

	// State filters pull requests by state (open, closed, all). Defaults to open.
	// +kubebuilder:validation:Enum=open;closed;all
	// +kubebuilder:default=open
	// +optional
	State string `json:"state,omitempty"`

	// ReviewState filters pull requests by aggregated review state. The most
	// recent APPROVED or CHANGES_REQUESTED review from each reviewer on the
	// current head SHA is considered. When set to "any", review state does not
	// gate discovery.
	// +kubebuilder:validation:Enum=approved;changes_requested;any
	// +kubebuilder:default=any
	// +optional
	ReviewState string `json:"reviewState,omitempty"`

	// CommentPolicy configures comment-based workflow control and authorization.
	// +optional
	CommentPolicy *GitHubCommentPolicy `json:"commentPolicy,omitempty"`

	// Author filters pull requests by the username of the user who opened them.
	// When empty, no author filtering is applied.
	// +optional
	Author string `json:"author,omitempty"`

	// ExcludeAuthors filters out pull requests opened by any of these usernames
	// (client-side). When empty, no author exclusion is applied.
	// +optional
	ExcludeAuthors []string `json:"excludeAuthors,omitempty"`

	// Draft filters pull requests by draft state. When unset, both draft and
	// ready-for-review pull requests are included.
	// +optional
	Draft *bool `json:"draft,omitempty"`

	// PriorityLabels defines a label-based priority order for discovered items.
	// When maxConcurrency limits how many tasks are created per cycle,
	// items are sorted by the first matching label before task creation.
	// Index 0 is the highest priority. Items without a matching label
	// are scheduled last. When empty, items are processed in discovery order.
	// +optional
	PriorityLabels []string `json:"priorityLabels,omitempty"`

	// Reporting configures status reporting back to the originating GitHub pull request.
	// +optional
	Reporting *GitHubReporting `json:"reporting,omitempty"`

	// FilePatterns filters pull requests by changed file paths.
	// Files matching Exclude are removed first; the PR passes when at least
	// one remaining file matches Include (or Include is empty and files remain).
	// Patterns use doublestar syntax (e.g., "*.go", "internal/**", "docs/**/*.md").
	// When empty, no file-based filtering is applied.
	// +optional
	FilePatterns *FilePatterns `json:"filePatterns,omitempty"`

	// PollInterval is how often this source is polled (e.g., "30s", "5m").
	// When empty, a default of 5m is used.
	// +optional
	PollInterval string `json:"pollInterval,omitempty"`
}

// FilePatterns filters items by changed file paths using doublestar glob patterns.
// Semantics: files matching any Exclude pattern are removed first, then the item
// passes when at least one remaining file matches any Include pattern (or Include
// is empty and at least one file remains after exclusion).
type FilePatterns struct {
	// Include requires at least one file (after Exclude removal) to match any of
	// these glob patterns. When empty, the item passes as long as at least one
	// file remains after Exclude filtering.
	// +optional
	Include []string `json:"include,omitempty"`

	// Exclude removes matching files from consideration before Include runs.
	// An item whose changed files all match Exclude is rejected.
	// +optional
	Exclude []string `json:"exclude,omitempty"`
}

// Jira discovers issues from a Jira project.
// Authentication is provided via a Secret referenced in the TaskSpawner's
// namespace. The secret must contain a "JIRA_TOKEN" key. For Jira Cloud,
// include a "JIRA_USER" key with the email address to use Basic auth
// (email + API token). For Jira Data Center/Server, omit "JIRA_USER" to
// use Bearer token auth with a personal access token (PAT).
type Jira struct {
	// BaseURL is the Jira instance URL (e.g., "https://mycompany.atlassian.net").
	// +kubebuilder:validation:Required
	// +kubebuilder:validation:Pattern="^https?://.+"
	BaseURL string `json:"baseUrl"`

	// Project is the Jira project key (e.g., "PROJ").
	// +kubebuilder:validation:Required
	Project string `json:"project"`

	// JQL is an optional JQL filter appended to the default query.
	// When set, the full query is: "project = <project> AND (<jql>)".
	// When empty, all issues in the project are discovered.
	// +optional
	JQL string `json:"jql,omitempty"`

	// SecretRef references a Secret containing a "JIRA_TOKEN" key (required)
	// and an optional "JIRA_USER" key. When "JIRA_USER" is present, Basic
	// auth is used (Jira Cloud). When absent, Bearer token auth is used
	// (Jira Data Center/Server PAT).
	// +kubebuilder:validation:Required
	SecretRef SecretReference `json:"secretRef"`

	// PollInterval is how often this source is polled (e.g., "30s", "5m").
	// When empty, a default of 5m is used.
	// +optional
	PollInterval string `json:"pollInterval,omitempty"`
}

// GitHubWebhook configures matching for GitHub webhook events.
// +kubebuilder:validation:XValidation:rule="!has(self.excludeFilters) || self.excludeFilters.all(f, (has(f.action) && size(f.action) > 0) || (has(f.author) && size(f.author) > 0) || (has(f.pullRequestAuthor) && size(f.pullRequestAuthor) > 0) || (has(f.requestedReviewer) && size(f.requestedReviewer) > 0) || (has(f.requestedTeam) && size(f.requestedTeam) > 0) || (has(f.branch) && size(f.branch) > 0) || (has(f.tag) && size(f.tag) > 0) || (has(f.state) && size(f.state) > 0) || (has(f.commentOn) && size(f.commentOn) > 0) || (has(f.conclusion) && size(f.conclusion) > 0) || (has(f.checkName) && size(f.checkName) > 0) || (has(f.bodyPattern) && size(f.bodyPattern) > 0) || (has(f.labels) && size(f.labels) > 0) || has(f.draft))",message="excludeFilters[] must set at least one non-empty matching criterion besides event"
// +kubebuilder:validation:XValidation:rule="!has(self.excludeFilters) || self.excludeFilters.all(f, !has(f.filePatterns) && !has(f.bodyContains) && !has(f.excludeAuthors) && !has(f.excludeLabels) && !has(f.excludeBodyPatterns))",message="excludeFilters[] cannot use filePatterns, bodyContains, or the exclude* criteria"
// +kubebuilder:validation:XValidation:rule="!has(self.excludeFilters) || self.excludeFilters.all(f, (has(f.event) && size(f.event) > 0) || (!has(f.labels) && !has(f.state) && !has(f.draft) && !has(f.commentOn) && !has(f.bodyPattern) && !has(f.conclusion) && !has(f.checkName)))",message="excludeFilters[] must set event when using a criterion that only applies to certain event types"
// +kubebuilder:validation:XValidation:rule="!has(self.filters) || self.filters.all(f, has(f.event) && size(f.event) > 0)",message="filters[].event is required"
// +kubebuilder:validation:XValidation:rule="!has(self.reporting) || !has(self.reporting.checks) || self.events.exists(e, e in ['pull_request', 'pull_request_review', 'pull_request_review_comment', 'pull_request_target']) || (self.events.exists(e, e == 'issue_comment') && has(self.filters) && self.filters.exists(f, f.event == 'issue_comment') && self.filters.all(f, f.event != 'issue_comment' || (has(f.commentOn) && f.commentOn == 'PullRequest')))",message="checks reporting requires a pull-request event type or PR-scoped issue_comment filters"
type GitHubWebhook struct {
	// Events is the list of GitHub event types to listen for.
	// e.g., "issue_comment", "pull_request_review", "push", "issues"
	// +kubebuilder:validation:Required
	// +kubebuilder:validation:MinItems=1
	// +kubebuilder:validation:MaxItems=20
	Events []string `json:"events"`

	// GatewayRef binds this source to a WebhookGateway in the same namespace whose
	// spec.github field is set. The per-source webhook server ignores this spawner.
	// +optional
	GatewayRef *GatewayReference `json:"gatewayRef,omitempty"`

	// Repository restricts webhooks to a specific repository (owner/repo format).
	// If empty, webhooks from any repository are accepted.
	// +optional
	Repository string `json:"repository,omitempty"`

	// ExcludeAuthors excludes webhook events sent by any of these usernames.
	// This is applied before filter evaluation and takes precedence over
	// filter-level Author matches.
	// +optional
	ExcludeAuthors []string `json:"excludeAuthors,omitempty"`

	// Filters refine which events match. If multiple filters apply to the same
	// event type, any matching filter accepts the event (OR semantics).
	// If empty, all events in the Events list match. Each entry must set Event.
	// +optional
	// +kubebuilder:validation:MaxItems=50
	Filters []GitHubWebhookFilter `json:"filters,omitempty"`

	// ExcludeFilters reject an event when ANY entry matches (OR semantics across
	// entries, AND semantics for the criteria within one entry). They are
	// evaluated outside the accepting Filters list, so a matching exclusion
	// rejects the event regardless of which Filters entry would have accepted
	// it. Unlike Filters, an entry here may omit Event, in which case it applies
	// to every subscribed event type.
	//
	// Only Action, Author, PullRequestAuthor, RequestedReviewer, RequestedTeam, Branch, and Tag
	// are safe to use in a rule that omits Event: a value the event does not carry never
	// matches, so the rule does not reject the event. An event carrying no pull
	// request author, such as push or check_run, is therefore never rejected by
	// a PullRequestAuthor rule. The remaining criteria are evaluated only for
	// the event types that carry them and are skipped — and so treated as
	// satisfied — for any other event type, which would make an unscoped rule
	// reject everything; a rule using one of them must set Event. Note that
	// scoping to an event type that still does not carry the criterion leaves it
	// satisfied, so Draft on an Event of issue_comment rejects every comment.
	//
	// FilePatterns, the deprecated BodyContains, and the ExcludeAuthors,
	// ExcludeLabels, and ExcludeBodyPatterns criteria are rejected here:
	// FilePatterns would need a changed-files fetch the exclusion path does not
	// perform, and a negative criterion inverts inside an exclusion rule, so a
	// rule built from one rejects every event that does not match it.
	// +optional
	// +kubebuilder:validation:MaxItems=20
	ExcludeFilters []GitHubWebhookFilter `json:"excludeFilters,omitempty"`

	// Reporting configures status reporting back to the originating GitHub issue or PR.
	// +optional
	Reporting *GitHubReporting `json:"reporting,omitempty"`
}

// CommentOn values scope issue_comment-event filters to a specific subject.
const (
	// CommentOnIssue matches issue_comment events posted on plain issues.
	CommentOnIssue = "Issue"
	// CommentOnPullRequest matches issue_comment events posted on pull requests.
	CommentOnPullRequest = "PullRequest"
)

// GitHubWebhookFilter defines filtering criteria for GitHub webhook events.
// The same type serves the accepting Filters list and the rejecting
// ExcludeFilters list, so both paths share one set of criteria and one matcher.
type GitHubWebhookFilter struct {
	// Event is the GitHub event type this filter applies to. It is required for
	// an entry in Filters, enforced by validation on the parent GitHubWebhook.
	// An entry in ExcludeFilters may omit it to apply the rule across every
	// event type in Events.
	// +optional
	Event string `json:"event,omitempty"`

	// Action filters by webhook action (e.g., "created", "opened", "submitted").
	// +optional
	Action string `json:"action,omitempty"`

	// BodyContains filters by case-sensitive substring match on the
	// comment/review body. When both BodyContains and BodyPattern are set,
	// the body must contain the substring AND match the pattern.
	// Deprecated: use BodyPattern instead, which supports regex. This field
	// is retained because v1alpha1 allows it alongside BodyPattern with AND
	// semantics that a single regex cannot express; it cannot be removed
	// until that combination is disallowed.
	// +optional
	// +kubebuilder:validation:MaxLength=1024
	BodyContains string `json:"bodyContains,omitempty"`

	// BodyPattern requires the comment/review body to match the given
	// regular expression. The pattern is matched against the full body
	// using Go regexp syntax (re2).
	// When both BodyPattern and ExcludeBodyPatterns are set, the body must
	// match BodyPattern AND must not match any ExcludeBodyPatterns entry.
	// +optional
	// +kubebuilder:validation:MaxLength=1024
	BodyPattern string `json:"bodyPattern,omitempty"`

	// ExcludeBodyPatterns excludes events whose comment/review body matches
	// any of the given regular expressions. Each entry is checked
	// independently — the event is excluded if the body matches ANY entry.
	// Patterns use Go regexp syntax (re2).
	// +optional
	// +kubebuilder:validation:MaxItems=10
	// +kubebuilder:validation:items:MinLength=1
	// +kubebuilder:validation:items:MaxLength=1024
	ExcludeBodyPatterns []string `json:"excludeBodyPatterns,omitempty"`

	// Labels requires the issue/PR to have all of these labels.
	// +optional
	Labels []string `json:"labels,omitempty"`

	// ExcludeLabels excludes issues/PRs with any of these labels.
	// +optional
	ExcludeLabels []string `json:"excludeLabels,omitempty"`

	// State filters by issue/PR state ("open", "closed").
	// +optional
	State string `json:"state,omitempty"`

	// Branch filters push events by branch name (exact match or glob).
	// +optional
	Branch string `json:"branch,omitempty"`

	// Tag filters create (ref_type=tag) and release events by tag name (exact match or glob).
	// +optional
	Tag string `json:"tag,omitempty"`

	// Draft filters PRs by draft status. nil = don't filter.
	// +optional
	Draft *bool `json:"draft,omitempty"`

	// CommentOn scopes issue_comment-event filters to comments posted on a
	// specific subject. GitHub fires issue_comment for both plain issues
	// and pull requests; "Issue" matches only the former, "PullRequest"
	// only the latter. Empty matches both. Ignored for other events.
	// +optional
	// +kubebuilder:validation:Enum=Issue;PullRequest;""
	CommentOn string `json:"commentOn,omitempty"`

	// Author filters by the event sender's username.
	// +optional
	Author string `json:"author,omitempty"`

	// PullRequestAuthor filters by the username that opened the pull request the
	// event is about. That is a different subject from Author, which matches
	// only the sender: a human acting on a bot's pull request is a human sender.
	// Available for pull-request-bearing events, including pull_request,
	// pull_request_target, pull_request_review, pull_request_review_comment,
	// pull_request_review_thread, and issue_comment posted on a pull request.
	// An event carrying no pull request author (push, issues, create, release,
	// check_run) never matches this criterion. Matching is exact and
	// case-sensitive.
	// +optional
	// +kubebuilder:validation:MaxLength=64
	PullRequestAuthor string `json:"pullRequestAuthor,omitempty"`

	// RequestedReviewer filters by requested_reviewer.login in the webhook
	// payload. Matching is exact and case-sensitive. Events without a requested
	// reviewer, including team review requests, never match this criterion.
	// Available on pull_request and pull_request_target events with action
	// review_requested or review_request_removed. Set Action to review_requested
	// to match only new review requests.
	// +optional
	// +kubebuilder:validation:MaxLength=64
	RequestedReviewer string `json:"requestedReviewer,omitempty"`

	// RequestedTeam matches the top-level requested_team.slug exactly and
	// case-sensitively on pull_request and pull_request_target events.
	// Set Action to review_requested to match only new team review requests.
	// +optional
	// +kubebuilder:validation:MaxLength=255
	RequestedTeam string `json:"requestedTeam,omitempty"`

	// ExcludeAuthors excludes events sent by any of these usernames.
	// +optional
	ExcludeAuthors []string `json:"excludeAuthors,omitempty"`

	// FilePatterns filters events by changed file paths.
	// For push events, file paths are extracted directly from the payload.
	// For pull_request events, the file list is fetched from the GitHub API.
	// Authentication is resolved in order: workspace secretRef (PAT via
	// GITHUB_TOKEN key, or GitHub App via appID/installationID/privateKey
	// keys), then the webhook server's global GitHub token resolver.
	// +optional
	FilePatterns *FilePatterns `json:"filePatterns,omitempty"`

	// Conclusion filters check_run events by the check run's conclusion.
	// Ignored for other event types.
	// +optional
	// +kubebuilder:validation:Enum=success;failure;cancelled;timed_out;action_required;neutral;skipped;stale
	Conclusion string `json:"conclusion,omitempty"`

	// CheckName filters check_run events by the check run's name (exact match
	// or glob, e.g. "lint", "unit-tests", "build-*"). Ignored for other event
	// types.
	// +optional
	CheckName string `json:"checkName,omitempty"`
}

// LinearWebhook configures webhook-driven task spawning from Linear events.
type LinearWebhook struct {
	// Types is the list of Linear resource types to listen for.
	// e.g., "Issue", "Comment", "Project"
	// +kubebuilder:validation:Required
	// +kubebuilder:validation:MinItems=1
	Types []string `json:"types"`

	// GatewayRef binds this source to a WebhookGateway in the same namespace whose
	// spec.linear field is set. The per-source webhook server ignores this spawner.
	// +optional
	GatewayRef *GatewayReference `json:"gatewayRef,omitempty"`

	// Filters refine which events trigger tasks (OR semantics within same type).
	// If empty, all events in the Types list trigger tasks.
	// +optional
	Filters []LinearWebhookFilter `json:"filters,omitempty"`
}

// LinearWebhookFilter defines filtering criteria for Linear webhook events.
// When Type is set, the filter only applies to events of that resource type.
// When Type is empty, the filter applies to all resource types in the parent
// LinearWebhook.Types list.
type LinearWebhookFilter struct {
	// Type scopes this filter to a specific Linear resource type (e.g., "Issue",
	// "Comment"). When empty, the filter applies to all types in the parent Types list.
	// +optional
	Type string `json:"type,omitempty"`

	// Action filters by webhook action ("create", "update", "remove").
	// +optional
	// +kubebuilder:validation:Enum=create;update;remove;""
	Action string `json:"action,omitempty"`

	// States filters by Linear workflow state names (e.g., "Todo", "In Progress").
	// +optional
	States []string `json:"states,omitempty"`

	// Labels requires the issue to have all of these labels.
	// +optional
	Labels []string `json:"labels,omitempty"`

	// ExcludeLabels excludes issues with any of these labels.
	// +optional
	ExcludeLabels []string `json:"excludeLabels,omitempty"`
}

// GenericWebhook configures webhook-driven task spawning from arbitrary HTTP
// POST payloads with JSON bodies. Any system that can send an HTTP POST can
// trigger tasks through this source. On the per-source server the URL path is
// /webhook/<source> and deliveries are not signature-verified, so restrict
// access at the network layer. Set gatewayRef to route through a
// WebhookGateway instead.
// +kubebuilder:validation:XValidation:rule="'id' in self.fieldMapping",message="fieldMapping must include an 'id' key for deduplication and task naming"
type GenericWebhook struct {
	// Source is a short identifier for this webhook source (e.g., "notion",
	// "sentry", "drata"). On the per-source server it determines the URL path:
	// /webhook/<source>. Must be lowercase alphanumeric with optional hyphens.
	// Ignored for routing when gatewayRef is set.
	// +kubebuilder:validation:Required
	// +kubebuilder:validation:Pattern=`^[a-z0-9]([a-z0-9-]*[a-z0-9])?$`
	Source string `json:"source"`

	// GatewayRef binds this source to a WebhookGateway in the same namespace whose
	// spec.generic field is set. The per-source webhook server ignores this spawner.
	// +optional
	GatewayRef *GatewayReference `json:"gatewayRef,omitempty"`

	// FieldMapping maps JSONPath expressions to WorkItem template variables.
	// Each key is a template variable name (available as {{.Key}} in
	// promptTemplate and branch), and each value is a JSONPath expression
	// evaluated against the request body.
	// The "id" key is required — it provides the unique identifier used for
	// deduplication and task naming.
	// +kubebuilder:validation:Required
	FieldMapping map[string]string `json:"fieldMapping"`

	// Filters define conditions that must ALL match for a webhook delivery
	// to trigger a task (AND semantics across filters). Each filter extracts
	// a field via JSONPath and matches it against an exact value or regex
	// pattern. If empty, all deliveries trigger tasks.
	// +optional
	Filters []GenericWebhookFilter `json:"filters,omitempty"`

	// ExcludeFilters reject a webhook delivery when ANY of them matches (OR
	// semantics across exclude filters). They are evaluated after Filters, so
	// a delivery triggers a task only when it matches every entry in Filters
	// and no entry here. A filter whose field is absent from the payload does
	// not match and therefore does not exclude the delivery.
	// +optional
	ExcludeFilters []GenericWebhookFilter `json:"excludeFilters,omitempty"`
}

// GenericWebhookFilter defines a condition for filtering generic webhook payloads.
// Exactly one of Value or Pattern must be set.
// +kubebuilder:validation:XValidation:rule="has(self.value) != (has(self.pattern) && size(self.pattern) > 0)",message="exactly one of value or pattern must be set"
type GenericWebhookFilter struct {
	// Field is a JSONPath expression selecting the payload field to match.
	// +kubebuilder:validation:Required
	Field string `json:"field"`

	// Value requires an exact string match against the extracted field value.
	// Mutually exclusive with Pattern.
	// +optional
	Value *string `json:"value,omitempty"`

	// Pattern requires a regex match against the extracted field value.
	// Mutually exclusive with Value.
	// +optional
	Pattern string `json:"pattern,omitempty"`
}

// Slack triggers task spawning from Slack messages and emoji reactions via the centralized
// kelos-slack-server. The server connects to Slack via Socket Mode (outbound
// WebSocket — no ingress required) and routes messages to matching
// TaskSpawners. Authentication tokens (SLACK_BOT_TOKEN, SLACK_APP_TOKEN)
// are configured on the server, not per-TaskSpawner.
//
// The bot must be invited to each channel it should listen in; the Channels
// and ExcludeFilters fields are post-delivery filters, not a privacy scope.
// The server has already received the message — and, for a thread reply, has
// already fetched the thread history — before either field is consulted, and
// the bot stays in an excluded channel and still greets it on join. Remove the
// bot from a channel to stop delivery itself.
//
// Bot mention (@bot) is implicitly required by default. The handler knows its
// own bot user ID from the Slack auth response. When Triggers are configured,
// each pattern trigger's regex is AND'd with the implicit mention requirement
// (unless MentionOptional is set). Multiple triggers use OR semantics.
// Empty triggers = every bot mention fires. A trigger with Reaction fires on an
// emoji reaction instead of a message and needs no mention; a spawner whose
// triggers are all reaction triggers fires only on reactions.
type Slack struct {
	// Channels optionally restricts which Slack channels the bot listens in.
	// Values are channel IDs (e.g., "C0123456789"). When empty, the bot
	// listens in every channel it has been invited to.
	// +optional
	// +kubebuilder:validation:MaxItems=64
	// +kubebuilder:validation:items:Pattern=`^[CG][A-Z0-9]{8,}$`
	Channels []string `json:"channels,omitempty"`

	// ExcludeFilters reject a Slack event when ANY entry matches (OR semantics
	// across entries, AND semantics for the criteria within one entry). They are
	// an additional gate on the existing matching, evaluated before everything
	// else, so a matching Trigger cannot override an exclusion and — unlike
	// ExcludePatterns — the exclusion also covers slash commands. A criterion
	// the event does not carry never matches, so it does not reject the event.
	//
	// The rules are only guaranteed while the object is managed through
	// v1alpha2. This field does not exist in v1alpha1; it survives a v1alpha1
	// round-trip through a preservation annotation, so a v1alpha1 client that
	// drops unknown annotations drops the exclusions with them.
	// +optional
	// +kubebuilder:validation:MaxItems=20
	ExcludeFilters []SlackFilter `json:"excludeFilters,omitempty"`

	// BotMessages controls whether bot-originated messages can trigger this
	// spawner. Accepting bot messages carries loop risk — especially "All"
	// which includes the bot's own output. Use ExcludePatterns or Triggers
	// to guard against runaway self-triggering.
	// +optional
	// +kubebuilder:validation:Enum=None;All;OthersOnly
	BotMessagePolicy BotMessagePolicy `json:"botMessagePolicy,omitempty"`

	// Triggers define what fires the spawner: a regex Pattern that must match
	// the message text, or a Reaction added to a message. Bot mention is
	// implicitly required for a pattern trigger unless MentionOptional is set.
	// Multiple triggers use OR semantics. When empty, every bot mention fires.
	//
	// When every trigger is a reaction trigger, the spawner fires only on
	// reactions: bot mentions and slash commands do not fire it. Adding any
	// non-reaction trigger also makes the spawner fire on slash commands again.
	// To fire on reactions and on every bot mention, add an empty trigger ({})
	// beside the reaction triggers.
	// +optional
	// +kubebuilder:validation:MaxItems=8
	Triggers []SlackTrigger `json:"triggers,omitempty"`

	// ExcludePatterns rejects messages whose text matches any of the given
	// regular expressions. Each entry is checked independently — the message
	// is excluded if the text matches ANY entry. Patterns use Go regexp
	// syntax (RE2, unanchored). Leading @-mentions are stripped before
	// matching so patterns target semantic content. For a reaction trigger,
	// the text is the reacted-to message's (for a reaction on a bot message
	// with Block Kit blocks, the blocks' text). Does NOT apply to slash
	// commands.
	// +optional
	// +kubebuilder:validation:MaxItems=10
	// +kubebuilder:validation:items:MinLength=1
	// +kubebuilder:validation:items:MaxLength=256
	ExcludePatterns []string `json:"excludePatterns,omitempty"`
}

// +kubebuilder:validation:XValidation:rule="has(self.channels) && size(self.channels) > 0",message="a Slack filter must set at least one non-empty matching criterion"
// SlackFilter is a set of matching criteria for a Slack event. Every criterion
// that is set must match; a criterion the event does not carry never matches.
// The criteria serve both inclusion and exclusion, so one definition and one
// matcher back either direction.
type SlackFilter struct {
	// Channels matches events posted in any of the given channel IDs (OR
	// semantics within the list). Values are channel IDs (e.g. "C0123456789").
	// Direct-message IDs ("D0123456789") are accepted here even though
	// Slack.Channels does not accept them, so a spawner that listens in every
	// channel can still be kept out of DMs.
	// +optional
	// +listType=set
	// +kubebuilder:validation:MaxItems=64
	// +kubebuilder:validation:items:Pattern=`^[CGD][A-Z0-9]{8,}$`
	Channels []string `json:"channels,omitempty"`
}

// +kubebuilder:validation:XValidation:rule="!has(self.reaction) || (!has(self.pattern) && !has(self.mentionOptional))",message="a reaction trigger cannot set pattern or mentionOptional; set reaction.messagePattern to match the reacted-to message's text"
// SlackTrigger defines what fires a Slack TaskSpawner: a regex pattern matched
// against message text, or an emoji reaction added to a message.
type SlackTrigger struct {
	// Pattern is a Go RE2 regex matched against message text (unanchored).
	// Leading @-mentions are stripped before matching so patterns target
	// semantic content.
	// +optional
	// +kubebuilder:validation:MaxLength=256
	Pattern string `json:"pattern,omitempty"`

	// MentionOptional, when true, fires the trigger on pattern match alone
	// without requiring a bot @-mention.
	// +optional
	MentionOptional *bool `json:"mentionOptional,omitempty"`

	// Reaction fires the trigger when someone adds an emoji reaction to a
	// message, instead of on a posted message. Pattern and MentionOptional
	// cannot be set with Reaction.
	//
	// Channels and ExcludeFilters apply as they do to messages, and
	// Reaction.MessagePattern and ExcludePatterns are matched against the
	// reacted-to message's text.
	// BotMessagePolicy does not apply: reactions added by other bots fire the
	// trigger, and only a reaction the bot adds itself never fires. The Slack
	// app must subscribe to the reaction_added bot event, which needs the
	// reactions:read scope.
	// +optional
	Reaction *SlackReactionTrigger `json:"reaction,omitempty"`
}

// SlackReactionTrigger fires a Slack TaskSpawner when someone adds an emoji
// reaction to a message.
type SlackReactionTrigger struct {
	// Name is the emoji's canonical Slack name, lowercase and without colons
	// (e.g. "gear", or "+1" rather than its alias "thumbsup"). Slack reports
	// reactions by canonical name, so an alias never matches. A skin-tone
	// variant such as "+1::skin-tone-2" matches its base name.
	// +kubebuilder:validation:Required
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=100
	// +kubebuilder:validation:Pattern=`^[^:\sA-Z]+$`
	Name string `json:"name"`

	// MessagePattern is a Go RE2 regex (unanchored) that the reacted-to
	// message's text must match for the reaction to fire the trigger. For a
	// bot message with Block Kit blocks, the text is the blocks' text. Leading
	// @-mentions are stripped before matching. When omitted, a reaction on any
	// message fires the trigger. A pattern that fails to compile never matches.
	// +optional
	// +kubebuilder:validation:MaxLength=256
	MessagePattern string `json:"messagePattern,omitempty"`
}

// BotMessagePolicy controls whether bot-originated messages can trigger a spawner.
type BotMessagePolicy string

const (
	// BotMessagePolicyNone rejects all bot messages including self (default).
	BotMessagePolicyNone BotMessagePolicy = "None"
	// BotMessagePolicyAll allows all bot messages including the bot's own output.
	BotMessagePolicyAll BotMessagePolicy = "All"
	// BotMessagePolicyOthersOnly allows messages from other bots but rejects
	// the bot's own messages to prevent self-trigger loops.
	BotMessagePolicyOthersOnly BotMessagePolicy = "OthersOnly"
)

// ContextSourceFailurePolicy determines behavior when a context source fails.
type ContextSourceFailurePolicy string

const (
	// ContextSourceFailurePolicyFail skips task creation when the source fails.
	ContextSourceFailurePolicyFail ContextSourceFailurePolicy = "Fail"
	// ContextSourceFailurePolicyIgnore uses an empty string and continues.
	ContextSourceFailurePolicyIgnore ContextSourceFailurePolicy = "Ignore"
)

// ResponseFilterType specifies the filter language for response extraction.
type ResponseFilterType string

const (
	// ResponseFilterTypeJSONPath uses JSONPath expressions (e.g., "$.data.value").
	ResponseFilterTypeJSONPath ResponseFilterType = "JSONPath"
)

// ResponseFilter defines how to extract data from an HTTP response.
type ResponseFilter struct {
	// Type is the filter language.
	// +kubebuilder:validation:Required
	// +kubebuilder:validation:Enum=JSONPath
	Type ResponseFilterType `json:"type"`

	// Expression is the filter expression in the specified language.
	// For JSONPath, use expressions like "$.data.value".
	// +kubebuilder:validation:Required
	// +kubebuilder:validation:MinLength=1
	Expression string `json:"expression"`
}

// HTTPHeaderSource defines an HTTP header whose value comes from a Secret key.
type HTTPHeaderSource struct {
	// Header is the HTTP header name (e.g., "Authorization").
	// +kubebuilder:validation:Required
	// +kubebuilder:validation:MinLength=1
	Header string `json:"header"`

	// SecretName is the name of the Secret in the same namespace as the TaskSpawner.
	// +kubebuilder:validation:Required
	// +kubebuilder:validation:MinLength=1
	SecretName string `json:"secretName"`

	// SecretKey is the key within the Secret's data whose value is used
	// as the header value.
	// +kubebuilder:validation:Required
	// +kubebuilder:validation:MinLength=1
	SecretKey string `json:"secretKey"`
}

// HTTPContextSource fetches context data from an HTTP(S) endpoint.
type HTTPContextSource struct {
	// URL is the HTTP(S) endpoint to fetch. Supports Go text/template
	// variables from the work item (e.g., "https://api.example.com/items/{{.Number}}").
	// HTTPS is required unless AllowInsecure is set.
	// +kubebuilder:validation:Required
	// +kubebuilder:validation:MinLength=1
	URL string `json:"url"`

	// Method is the HTTP method to use. Defaults to GET.
	// +kubebuilder:validation:Enum=GET;POST
	// +kubebuilder:default=GET
	// +optional
	Method string `json:"method,omitempty"`

	// Headers are static HTTP headers to include in the request.
	// Values support Go text/template variables from the work item.
	// +optional
	Headers map[string]string `json:"headers,omitempty"`

	// HeadersFrom sources HTTP header values from Kubernetes Secrets.
	// These are merged with inline Headers; HeadersFrom values take
	// precedence on conflict.
	// +optional
	// +kubebuilder:validation:MaxItems=16
	HeadersFrom []HTTPHeaderSource `json:"headersFrom,omitempty"`

	// GitHubAppAuth authenticates the request with a GitHub App installation
	// token minted from credentials in a Secret. When set, an
	// "Authorization: token <installation-token>" header is added to the
	// request. An explicit Authorization header supplied via Headers or
	// HeadersFrom takes precedence and disables GitHub App auth for that
	// request.
	// +optional
	GitHubAppAuth *GitHubAppContextAuth `json:"githubAppAuth,omitempty"`

	// Body is a Go text/template for POST request bodies.
	// +optional
	Body string `json:"body,omitempty"`

	// ResponseFilter optionally extracts a subset of the response body.
	// When set, only the extracted value is stored as the context variable.
	// When absent, the entire response body is stored as a string.
	// +optional
	ResponseFilter *ResponseFilter `json:"responseFilter,omitempty"`

	// AllowInsecure permits plain HTTP (non-TLS) URLs. Defaults to false.
	// +optional
	AllowInsecure bool `json:"allowInsecure,omitempty"`

	// TimeoutSeconds is the per-request timeout. Defaults to 10.
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=60
	// +kubebuilder:default=10
	// +optional
	TimeoutSeconds *int32 `json:"timeoutSeconds,omitempty"`

	// MaxResponseBytes limits the response body size read from the
	// endpoint. Prevents oversized responses from inflating prompts.
	// Defaults to 32768 (32 KiB).
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=131072
	// +kubebuilder:default=32768
	// +optional
	MaxResponseBytes *int32 `json:"maxResponseBytes,omitempty"`
}

// GitHubAppContextAuth configures GitHub App installation-token
// authentication for an HTTP context source.
type GitHubAppContextAuth struct {
	// SecretRef references a Secret in the same namespace as the TaskSpawner
	// holding GitHub App credentials. The Secret must contain appID,
	// installationID, and privateKey keys.
	// +kubebuilder:validation:Required
	SecretRef SecretReference `json:"secretRef"`

	// APIBaseURL overrides the GitHub API base URL used to mint installation
	// tokens. Defaults to https://api.github.com. Must be an HTTPS URL, since
	// the signed GitHub App JWT is sent to this endpoint. Set this for GitHub
	// Enterprise Server (e.g., "https://github.example.com/api/v3").
	// May be at most 2048 characters.
	// +kubebuilder:validation:Pattern=`^https://[^/]`
	// +kubebuilder:validation:MaxLength=2048
	// +optional
	APIBaseURL string `json:"apiBaseURL,omitempty"`
}

// ContextSource declares an external data source whose fetched value is
// available as .Context.NAME in promptTemplate, branch, and metadata
// templates. The name must be a valid Go template identifier since it is
// used as a key under the .Context template variable. Exactly one source
// kind must be set.
//
// +kubebuilder:validation:XValidation:rule="has(self.http)",message="exactly one source kind must be set (currently only http is supported)"
type ContextSource struct {
	// Name identifies this context source. The fetched value is available
	// as .Context.NAME in promptTemplate, branch, and metadata templates.
	// +kubebuilder:validation:Required
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=64
	// +kubebuilder:validation:Pattern=`^[a-zA-Z][a-zA-Z0-9_]*$`
	Name string `json:"name"`

	// HTTP fetches context from an HTTP(S) endpoint.
	// +optional
	HTTP *HTTPContextSource `json:"http,omitempty"`

	// FailurePolicy determines behavior when this source fails to fetch.
	// Fail skips task creation for this work item; Ignore uses an empty
	// string for the context variable and logs a warning. Defaults to Fail.
	// +kubebuilder:validation:Enum=Fail;Ignore
	// +kubebuilder:default=Fail
	// +optional
	FailurePolicy ContextSourceFailurePolicy `json:"failurePolicy,omitempty"`
}

// TaskTemplateMetadata holds optional labels and annotations for spawned Tasks.
type TaskTemplateMetadata struct {
	// Labels are merged into the spawned Task's labels. Values support Go
	// text/template with the same variables as branch and promptTemplate.
	// The kelos.dev/taskspawner label is always set to the TaskSpawner name
	// and overrides any user value for that key. When TaskSpawner.spec.credentials
	// is configured, kelos.dev/spawner-credential is also reserved and overrides
	// any user value with the selected credential name.
	// +optional
	Labels map[string]string `json:"labels,omitempty"`

	// Annotations are merged into the spawned Task's annotations. Values
	// support Go text/template with the same variables as branch and
	// promptTemplate. Values from the GitHub source (e.g. kelos.dev/source-kind)
	// are applied after rendering and override reserved keys on conflict.
	// +optional
	Annotations map[string]string `json:"annotations,omitempty"`
}

// TaskTemplate defines the template for spawned Tasks.
//
// Execution source (exactly one required):
//   - worker (inline): creates a Job using worker.type and credentials from
//     worker.credentials or TaskSpawner.spec.credentials.
//   - workerPoolRef: dispatches to a pre-warmed pool.
//   - type (legacy): equivalent to inline worker, with credentials from
//     credentials or TaskSpawner.spec.credentials; kept for backward compatibility.
//
// +kubebuilder:validation:XValidation:rule="has(self.workerPoolRef) || (has(self.worker) && has(self.worker.type) && size(self.worker.type) > 0) || (has(self.type) && size(self.type) > 0)",message="either workerPoolRef, worker with type, or type is required"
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
// +kubebuilder:validation:XValidation:rule="!has(self.workerPoolRef) || !has(self.podOverrides)",message="podOverrides is not supported with workerPoolRef"
// +kubebuilder:validation:XValidation:rule="!has(self.workerPoolRef) || !has(self.podFailurePolicy)",message="podFailurePolicy is not supported with workerPoolRef"
type TaskTemplate struct {
	// Worker defines the execution environment for spawned Tasks.
	// Mutually exclusive with workerPoolRef.
	// +optional
	Worker *WorkerSpec `json:"worker,omitempty"`

	// WorkerPoolRef references a WorkerPool for persistent execution.
	// When set, spawned Tasks execute on pre-warmed workers instead of
	// creating per-task Jobs. Mutually exclusive with inline type/credentials,
	// image, workspaceRef, agentConfigRefs, branch, concurrency, dependsOn,
	// ttlSecondsAfterFinished, podOverrides, and podFailurePolicy.
	// +optional
	WorkerPoolRef *WorkerPoolReference `json:"workerPoolRef,omitempty"`

	// Type specifies the agent type (e.g., claude-code).
	//
	// Deprecated: use taskTemplate.worker.type instead.
	// +optional
	// +kubebuilder:validation:Enum=claude-code;codex;gemini;opencode;cursor;""
	Type string `json:"type,omitempty"`

	// Credentials specifies how to authenticate with the agent.
	//
	// Deprecated: use taskTemplate.worker.credentials instead.
	// +optional
	// +kubebuilder:validation:XValidation:rule="size(self.type) == 0 || self.type == 'none' || has(self.secretRef)",message="secretRef is required for api-key and oauth credential types"
	Credentials *Credentials `json:"credentials,omitempty"`

	// Model optionally overrides the default model.
	//
	// Deprecated: use taskTemplate.worker.model instead.
	// +optional
	Model string `json:"model,omitempty"`

	// Effort optionally controls how much reasoning effort spawned agents should use.
	// Values are agent-specific and passed through without validation.
	//
	// Deprecated: use taskTemplate.worker.effort instead.
	// +optional
	Effort string `json:"effort,omitempty"`

	// Image optionally overrides the default agent container image.
	// Custom images must implement the agent image interface
	// (see docs/agent-image-interface.md).
	//
	// Deprecated: use taskTemplate.worker.image instead.
	// +optional
	Image string `json:"image,omitempty"`

	// WorkspaceRef references the Workspace that defines the repository.
	// Required when using githubIssues or githubPullRequests source; optional
	// for other sources.
	// When set, spawned Tasks inherit this workspace reference.
	//
	// Deprecated: use taskTemplate.worker.workspaceRef instead.
	// +optional
	WorkspaceRef *WorkspaceReference `json:"workspaceRef,omitempty"`

	// AgentConfigRefs references an ordered list of AgentConfig resources.
	// Configs are merged in order: agentsMD is concatenated, plugins/skills
	// are appended, mcpServers are appended with later entries winning on
	// name collision.
	// When set, spawned Tasks inherit this agent config reference list.
	//
	// Deprecated: use taskTemplate.worker.agentConfigRefs instead.
	// +optional
	// +kubebuilder:validation:MinItems=1
	AgentConfigRefs []AgentConfigReference `json:"agentConfigRefs,omitempty"`

	// DependsOn lists Task names that spawned Tasks depend on.
	// +optional
	DependsOn []string `json:"dependsOn,omitempty"`

	// Branch is the git branch spawned Tasks should work on.
	// Supports Go text/template variables from the work item, e.g. "kelos-task-{{.Number}}".
	// Available variables (all sources): {{.ID}}, {{.Title}}, {{.Kind}}
	// GitHub issue/Jira sources: {{.Number}}, {{.Body}}, {{.URL}}, {{.Labels}}, {{.Comments}}
	// GitHub pull request sources additionally expose: {{.Branch}}, {{.ReviewState}}, {{.ReviewComments}}
	// GitHub webhook sources: {{.Event}}, {{.Action}}, {{.Sender}}, {{.Ref}}, {{.Repository}}, {{.Payload}} (full payload access); issue and pull request events also expose {{.Number}}, {{.Title}}, {{.Body}}, {{.URL}} (plus {{.Branch}} for pull requests)
	// Linear webhook sources: {{.Type}}, {{.Action}}, {{.State}}, {{.Labels}}, {{.IssueID}}, {{.Payload}}
	// Cron sources: {{.Time}}, {{.Schedule}}
	// When contextSources are configured: .Context.NAME for each source
	// +optional
	Branch string `json:"branch,omitempty"`

	// Concurrency is copied to spawned Tasks as Task.spec.concurrency.
	// Group is a Go text/template rendered with the same variables as
	// Branch, for example "pr-{{.Number}}-review". A group that renders
	// empty or longer than 256 characters fails Task creation. Omit to use
	// the default group described on Task.spec.concurrency.
	// +optional
	Concurrency *TaskConcurrency `json:"concurrency,omitempty"`

	// PromptTemplate is a Go text/template for rendering the task prompt.
	// Available variables (all sources): {{.ID}}, {{.Title}}, {{.Kind}}
	// GitHub issue/Jira sources: {{.Number}}, {{.Body}}, {{.URL}}, {{.Labels}}, {{.Comments}}
	// GitHub pull request sources additionally expose: {{.Branch}}, {{.ReviewState}}, {{.ReviewComments}}
	// GitHub webhook sources: {{.Event}}, {{.Action}}, {{.Sender}}, {{.Ref}}, {{.Repository}}, {{.Payload}} (full payload access); issue and pull request events also expose {{.Number}}, {{.Title}}, {{.Body}}, {{.URL}} (plus {{.Branch}} for pull requests)
	// Linear webhook sources: {{.Type}}, {{.Action}}, {{.State}}, {{.Labels}}, {{.IssueID}}, {{.Payload}}
	// Cron sources: {{.Time}}, {{.Schedule}}
	// When contextSources are configured: .Context.NAME for each source
	// +optional
	PromptTemplate string `json:"promptTemplate,omitempty"`

	// NameTemplate is a Go text/template for rendering the spawned Task's name.
	// The rendered value is lowercased and sanitized into a valid Kubernetes
	// resource name (invalid characters replaced with "-") and truncated to 63
	// characters. When unset, the spawner falls back to its default naming.
	// Use a deterministic template (e.g. "{{.Number}}") to deduplicate Tasks:
	// events that render to the same name reuse the existing Task instead of
	// creating a duplicate, but only when that Task is owned by this TaskSpawner.
	// This is the recommended way to avoid duplicate Tasks from multiple GitHub
	// webhook deliveries for the same pull request.
	// Task names are unique across the whole namespace, so the rendered name must
	// be namespace-unique: a collision with a Task owned by a different
	// TaskSpawner (or any unrelated Task) is an error, not deduplication. Include
	// a TaskSpawner-specific prefix, and — because a webhook endpoint may receive
	// events from multiple repositories where a bare number collides across
	// repos — a repository identifier (e.g. {{.Repository}}) or a scoped source
	// (when.githubWebhook.repository).
	// Because the name is truncated to 63 characters, keep the identifying part
	// of the template (e.g. the number) within the first 63 characters: names
	// that differ only past that point collapse to the same value and would
	// reuse a single Task for distinct work items.
	// Available variables (all sources): {{.ID}}, {{.Title}}, {{.Kind}}
	// GitHub issue/Jira sources: {{.Number}}, {{.Body}}, {{.URL}}, {{.Labels}}, {{.Comments}}
	// GitHub pull request sources additionally expose: {{.Branch}}, {{.ReviewState}}, {{.ReviewComments}}
	// GitHub webhook sources: {{.Event}}, {{.Action}}, {{.Sender}}, {{.Ref}}, {{.Repository}}, {{.Payload}} (full payload access); issue and pull request events also expose {{.Number}}, {{.Title}}, {{.Body}}, {{.URL}} (plus {{.Branch}} for pull requests)
	// Linear webhook sources: {{.Type}}, {{.Action}}, {{.State}}, {{.Labels}}, {{.IssueID}}, {{.Payload}}
	// Cron sources: {{.Time}}, {{.Schedule}}
	// Context sources (.Context.NAME) are not available to nameTemplate on any
	// source: a Task's identity must not depend on mutable external data, so
	// context is excluded from name rendering and a nameTemplate that references
	// .Context fails to render.
	// +optional
	NameTemplate string `json:"nameTemplate,omitempty"`

	// TTLSecondsAfterFinished limits the lifetime of a Task that has finished
	// execution (either Succeeded or Failed). If set, spawned Tasks will be
	// automatically deleted after the given number of seconds once they reach
	// a terminal phase, allowing TaskSpawner to create a new Task.
	// If this field is unset, spawned Tasks will not be automatically deleted.
	// If this field is set to zero, spawned Tasks will be eligible to be deleted
	// immediately after they finish.
	// +optional
	// +kubebuilder:validation:Minimum=0
	TTLSecondsAfterFinished *int32 `json:"ttlSecondsAfterFinished,omitempty"`

	// PodOverrides allows customizing the agent pod configuration for spawned Tasks.
	//
	// Deprecated: use taskTemplate.worker.podOverrides instead.
	// +optional
	PodOverrides *PodOverrides `json:"podOverrides,omitempty"`

	// PodFailurePolicy specifies how failed pods affect spawned Tasks' backing
	// Job retry accounting. If unset, spawned Tasks leave
	// Job.spec.podFailurePolicy unset and Kubernetes default Job handling applies.
	// +optional
	// +kubebuilder:validation:XValidation:rule="self.rules.all(r, r.action != 'FailIndex')",message="podFailurePolicy.rules[].action FailIndex is not supported for Task Jobs"
	PodFailurePolicy *batchv1.PodFailurePolicy `json:"podFailurePolicy,omitempty"`

	// Metadata holds optional labels and annotations for spawned Tasks.
	// +optional
	Metadata *TaskTemplateMetadata `json:"metadata,omitempty"`

	// ContextSources declares external data sources to query before task
	// creation. Each source's response is available as .Context.NAME
	// in promptTemplate, branch, and metadata templates (but not in
	// nameTemplate, whose output must not depend on mutable data). Sources are
	// fetched in parallel during the discovery cycle.
	// +optional
	// +kubebuilder:validation:MaxItems=8
	// +kubebuilder:validation:XValidation:rule="self.map(s, s.name).size() == self.size()",message="contextSources names must be unique"
	ContextSources []ContextSource `json:"contextSources,omitempty"`

	// UpstreamRepo is the upstream repository in "owner/repo" format.
	// When set, spawned Tasks inherit this value and inject
	// KELOS_UPSTREAM_REPO into the agent container. This is typically
	// derived automatically from githubIssues.repo or
	// githubPullRequests.repo by the spawner, but can be set explicitly.
	// +optional
	UpstreamRepo string `json:"upstreamRepo,omitempty"`
}

// TaskSpawnerPipelineTemplate defines the TaskPipeline created for each work item.
//
// +kubebuilder:validation:XValidation:rule="self.stages.all(stage, self.stages.exists_one(candidate, candidate.name == stage.name))",message="stage names must be unique"
type TaskSpawnerPipelineTemplate struct {
	// Stages are copied into each created TaskPipeline. The work item's
	// template variables are set as the TaskPipeline's params, so stage
	// prompt, branch, and when expression templates read them as .Params, for
	// example .Params.Body.
	// +kubebuilder:validation:MinItems=1
	// +kubebuilder:validation:MaxItems=64
	// +listType=atomic
	Stages []PipelineStage `json:"stages"`

	// TTLSecondsAfterFinished is copied to each created TaskPipeline's
	// spec.ttlSecondsAfterFinished, so finished TaskPipelines and their child
	// Tasks are deleted after the given number of seconds.
	// +optional
	// +kubebuilder:validation:Minimum=0
	TTLSecondsAfterFinished *int32 `json:"ttlSecondsAfterFinished,omitempty"`
}

// TaskSpawnerSpec defines the desired state of TaskSpawner.
// +kubebuilder:validation:XValidation:rule="!has(self.taskTemplate) || !(has(self.when.githubIssues) || has(self.when.githubPullRequests) || has(self.when.githubWebhook) || has(self.when.linearWebhook)) || has(self.taskTemplate.workspaceRef) || (has(self.taskTemplate.worker) && has(self.taskTemplate.worker.workspaceRef)) || has(self.taskTemplate.workerPoolRef)",message="a workspace source is required when using githubIssues, githubPullRequests, githubWebhook, or linearWebhook source (set taskTemplate.workspaceRef, taskTemplate.worker.workspaceRef, or taskTemplate.workerPoolRef — a pool satisfies this because it carries its own workspace)"
// +kubebuilder:validation:XValidation:rule="!has(self.taskTemplate) || has(self.taskTemplate.workerPoolRef) || (has(self.taskTemplate.worker) && (has(self.taskTemplate.worker.credentials) || has(self.credentials))) || (has(self.taskTemplate.type) && (has(self.taskTemplate.credentials) || has(self.credentials)))",message="inline task templates require taskTemplate credentials or spec.credentials"
// +kubebuilder:validation:XValidation:rule="!has(self.credentials) || !has(self.taskTemplate) || (!has(self.taskTemplate.workerPoolRef) && !has(self.taskTemplate.credentials) && (!has(self.taskTemplate.worker) || !has(self.taskTemplate.worker.credentials)))",message="spec.credentials is mutually exclusive with taskTemplate credentials and workerPoolRef"
// +kubebuilder:validation:XValidation:rule="has(self.taskTemplate) != has(self.pipelineTemplate)",message="exactly one of taskTemplate or pipelineTemplate is required"
// +kubebuilder:validation:XValidation:rule="!has(self.pipelineTemplate) || ((has(self.when.slack) || has(self.when.webhook)) && !has(self.when.githubIssues) && !has(self.when.githubPullRequests) && !has(self.when.cron) && !has(self.when.jira) && !has(self.when.githubWebhook) && !has(self.when.linearWebhook))",message="pipelineTemplate is supported only with the slack or webhook source"
// +kubebuilder:validation:XValidation:rule="!has(self.pipelineTemplate) || !has(self.credentials)",message="spec.credentials is not supported with pipelineTemplate"
type TaskSpawnerSpec struct {
	// When defines the conditions that trigger task spawning.
	// +kubebuilder:validation:Required
	When When `json:"when"`

	// TaskTemplate defines the template for spawned Tasks. Inline worker and
	// legacy type templates may use TaskSpawner.spec.credentials instead of
	// credentials nested in the template. Exactly one of taskTemplate or
	// pipelineTemplate is required.
	// +optional
	TaskTemplate TaskTemplate `json:"taskTemplate,omitzero"`

	// PipelineTemplate creates a TaskPipeline for each work item instead of a
	// single Task. Supported only with the slack and webhook sources, and
	// mutually exclusive with taskTemplate and spec.credentials.
	// +optional
	PipelineTemplate *TaskSpawnerPipelineTemplate `json:"pipelineTemplate,omitempty"`

	// Credentials lists named credentials available to generated Tasks. The
	// spawner selects one credential at random and copies it to the generated
	// Task. Mutually exclusive with credentials configured in taskTemplate and
	// with taskTemplate.workerPoolRef.
	// +optional
	// +kubebuilder:validation:MinItems=1
	// +listType=map
	// +listMapKey=name
	Credentials []SpawnerCredential `json:"credentials,omitempty"`

	// MaxConcurrency limits the number of concurrently running (non-terminal) Tasks.
	// When the limit is reached, the spawner skips creating new Tasks until
	// existing ones complete. If unset or zero, there is no concurrency limit.
	// +optional
	// +kubebuilder:validation:Minimum=0
	MaxConcurrency *int32 `json:"maxConcurrency,omitempty"`

	// Suspend tells the spawner to stop polling and creating tasks.
	// Existing running Tasks are not affected (they continue to completion).
	// When set back to false, the spawner resumes from where it left off.
	// Defaults to false.
	// +optional
	// +kubebuilder:default=false
	Suspend *bool `json:"suspend,omitempty"`

	// MaxTotalTasks limits the total number of Tasks this spawner will create
	// over its lifetime. Once reached, the spawner stops creating new Tasks
	// (but continues polling to update status). If unset or zero, there is
	// no limit. This counter persists across spawner restarts via
	// status.totalTasksCreated.
	// +optional
	// +kubebuilder:validation:Minimum=0
	MaxTotalTasks *int32 `json:"maxTotalTasks,omitempty"`
}

// TaskSpawnerStatus defines the observed state of TaskSpawner.
type TaskSpawnerStatus struct {
	// Phase represents the current phase of the TaskSpawner.
	// +optional
	Phase TaskSpawnerPhase `json:"phase,omitempty"`

	// DeploymentName is the name of the Deployment running the spawner.
	// Set for polling-based sources (GitHub Issues, Jira).
	// +optional
	DeploymentName string `json:"deploymentName,omitempty"`

	// CronJobName is the name of the CronJob running the spawner.
	// Set for cron-based sources.
	// +optional
	CronJobName string `json:"cronJobName,omitempty"`

	// TotalDiscovered is the total number of work items discovered.
	// +optional
	TotalDiscovered int `json:"totalDiscovered,omitempty"`

	// TotalTasksCreated is the total number of Tasks created.
	// +optional
	TotalTasksCreated int `json:"totalTasksCreated,omitempty"`

	// ActiveTasks is the number of currently active (non-terminal) Tasks.
	// +optional
	ActiveTasks int `json:"activeTasks,omitempty"`

	// LastDiscoveryTime is the last time the source was polled.
	// +optional
	LastDiscoveryTime *metav1.Time `json:"lastDiscoveryTime,omitempty"`

	// Message provides additional information about the current status.
	// +optional
	Message string `json:"message,omitempty"`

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
// +kubebuilder:printcolumn:name="Workspace",type=string,JSONPath=`.spec.taskTemplate.workspaceRef.name`
// +kubebuilder:printcolumn:name="Suspend",type=boolean,JSONPath=`.spec.suspend`
// +kubebuilder:printcolumn:name="Phase",type=string,JSONPath=`.status.phase`
// +kubebuilder:printcolumn:name="Active",type=integer,JSONPath=`.status.activeTasks`
// +kubebuilder:printcolumn:name="Discovered",type=integer,JSONPath=`.status.totalDiscovered`
// +kubebuilder:printcolumn:name="Tasks",type=integer,JSONPath=`.status.totalTasksCreated`
// +kubebuilder:printcolumn:name="Age",type=date,JSONPath=`.metadata.creationTimestamp`

// TaskSpawner is the Schema for the taskspawners API.
type TaskSpawner struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   TaskSpawnerSpec   `json:"spec,omitempty"`
	Status TaskSpawnerStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// TaskSpawnerList contains a list of TaskSpawner.
type TaskSpawnerList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []TaskSpawner `json:"items"`
}

func init() {
	SchemeBuilder.Register(&TaskSpawner{}, &TaskSpawnerList{})
}

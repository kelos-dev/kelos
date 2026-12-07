package webhook

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/google/go-github/v66/github"
	ctrl "sigs.k8s.io/controller-runtime"

	kelos "github.com/kelos-dev/kelos/api/v1alpha2"
	"github.com/kelos-dev/kelos/internal/source"
)

var filterLog = ctrl.Log.WithName("webhook-filter")

// GitHubEventData holds parsed GitHub event information for template rendering.
type GitHubEventData struct {
	// Event type (e.g., "issues", "pull_request", "push")
	Event string
	// Action (e.g., "opened", "created", "submitted")
	Action string
	// Sender username
	Sender string
	// Git ref for push events
	Ref string
	// Repository information
	Repository      string // Full repository name (owner/repo)
	RepositoryOwner string // Repository owner
	RepositoryName  string // Repository name only
	// Raw parsed event payload for template access
	RawEvent interface{}
	// Standard template variables for compatibility
	ID     string
	Title  string
	Number int
	Body   string
	URL    string
	Branch string
	// Comment-specific fields for issue_comment, pull_request_review,
	// and pull_request_review_comment events.
	CommentBody string
	CommentURL  string
	// ChangedFiles lists file paths modified by the event.
	// For push events, populated from the payload. For PR events, lazily
	// fetched from the GitHub API when a webhook filter uses FilePatterns.
	// Exposed to prompt templates as {{.ChangedFiles}} via ExtractGitHubWorkItem.
	// Because PR fetching is gated on FilePatterns, {{.ChangedFiles}} is only
	// populated for PR events when a filter's filePatterns forced the fetch.
	ChangedFiles []string
	// Tag is the tag name for create (ref_type=tag) and release events.
	Tag string
	// RefType is the ref type for create events ("branch", "tag", or "repository").
	RefType string
	// HeadSHA is the commit SHA of the pull request head for PR-related events.
	// Used by checks reporting to associate Check Runs with the correct commit.
	HeadSHA string
	// PullRequestAPIURL is the GitHub API URL for the pull request associated
	// with an issue_comment event. It is extracted from issue.pull_request.url
	// and used to lazily fetch the PR's head branch when needed.
	PullRequestAPIURL string
	// PullRequestAuthor is the login of the user who opened the pull request the
	// event is about, which is not the same as Sender: a human can act on a
	// bot-authored PR. Populated for pull-request-bearing events, including
	// pull_request, pull_request_target, pull_request_review,
	// pull_request_review_comment, pull_request_review_thread, and issue_comment
	// events on a pull request. Empty for every other event, including issues,
	// push, create, release, and check_run (GitHub's check_run.pull_requests
	// entries carry no user). Used by pullRequestAuthor filter matching.
	PullRequestAuthor string
	// RequestedReviewer is requested_reviewer.login from the webhook payload.
	// It is empty for events without an individual review request.
	RequestedReviewer string
	// RequestedTeam is the team slug targeted by this review request or removal.
	RequestedTeam string
}

// ParseGitHubWebhook parses a GitHub webhook payload using the go-github SDK.
func ParseGitHubWebhook(eventType string, payload []byte) (*GitHubEventData, error) {
	event, err := github.ParseWebHook(eventType, payload)
	if err != nil {
		return nil, fmt.Errorf("failed to parse GitHub webhook: %w", err)
	}

	data := &GitHubEventData{
		Event:    eventType,
		RawEvent: event,
	}

	// Extract repository information from any event that has it
	switch e := event.(type) {
	case *github.IssuesEvent:
		if repo := e.GetRepo(); repo != nil {
			data.Repository = repo.GetFullName()
			data.RepositoryOwner = repo.GetOwner().GetLogin()
			data.RepositoryName = repo.GetName()
		}
	case *github.PullRequestEvent:
		if repo := e.GetRepo(); repo != nil {
			data.Repository = repo.GetFullName()
			data.RepositoryOwner = repo.GetOwner().GetLogin()
			data.RepositoryName = repo.GetName()
		}
	case *github.IssueCommentEvent:
		if repo := e.GetRepo(); repo != nil {
			data.Repository = repo.GetFullName()
			data.RepositoryOwner = repo.GetOwner().GetLogin()
			data.RepositoryName = repo.GetName()
		}
	case *github.PullRequestReviewEvent:
		if repo := e.GetRepo(); repo != nil {
			data.Repository = repo.GetFullName()
			data.RepositoryOwner = repo.GetOwner().GetLogin()
			data.RepositoryName = repo.GetName()
		}
	case *github.PullRequestReviewCommentEvent:
		if repo := e.GetRepo(); repo != nil {
			data.Repository = repo.GetFullName()
			data.RepositoryOwner = repo.GetOwner().GetLogin()
			data.RepositoryName = repo.GetName()
		}
	case *github.PushEvent:
		if pushRepo := e.GetRepo(); pushRepo != nil {
			data.Repository = pushRepo.GetFullName()
			if owner := pushRepo.GetOwner(); owner != nil {
				data.RepositoryOwner = owner.GetLogin()
			}
			data.RepositoryName = pushRepo.GetName()
		}
	case *github.CreateEvent:
		if repo := e.GetRepo(); repo != nil {
			data.Repository = repo.GetFullName()
			data.RepositoryOwner = repo.GetOwner().GetLogin()
			data.RepositoryName = repo.GetName()
		}
	case *github.ReleaseEvent:
		if repo := e.GetRepo(); repo != nil {
			data.Repository = repo.GetFullName()
			data.RepositoryOwner = repo.GetOwner().GetLogin()
			data.RepositoryName = repo.GetName()
		}
	case *github.CheckRunEvent:
		if repo := e.GetRepo(); repo != nil {
			data.Repository = repo.GetFullName()
			data.RepositoryOwner = repo.GetOwner().GetLogin()
			data.RepositoryName = repo.GetName()
		}
	}

	// Extract common fields based on event type
	switch e := event.(type) {
	case *github.IssuesEvent:
		data.Action = e.GetAction()
		data.Sender = e.GetSender().GetLogin()
		if issue := e.GetIssue(); issue != nil {
			data.ID = fmt.Sprintf("%d", issue.GetNumber())
			data.Title = issue.GetTitle()
			data.Number = issue.GetNumber()
			data.Body = issue.GetBody()
			data.URL = issue.GetHTMLURL()
		}

	case *github.PullRequestEvent:
		data.Action = e.GetAction()
		data.Sender = e.GetSender().GetLogin()
		data.RequestedReviewer = e.GetRequestedReviewer().GetLogin()
		data.RequestedTeam = e.GetRequestedTeam().GetSlug()
		if pr := e.GetPullRequest(); pr != nil {
			data.ID = fmt.Sprintf("%d", pr.GetNumber())
			data.Title = pr.GetTitle()
			data.Number = pr.GetNumber()
			data.Body = pr.GetBody()
			data.URL = pr.GetHTMLURL()
			data.PullRequestAuthor = pr.GetUser().GetLogin()
			if head := pr.GetHead(); head != nil {
				data.Branch = head.GetRef()
				data.HeadSHA = head.GetSHA()
			}
		}

	case *github.IssueCommentEvent:
		data.Action = e.GetAction()
		data.Sender = e.GetSender().GetLogin()
		if comment := e.GetComment(); comment != nil {
			data.CommentBody = comment.GetBody()
			data.CommentURL = comment.GetHTMLURL()
		}
		if issue := e.GetIssue(); issue != nil {
			data.ID = fmt.Sprintf("%d", issue.GetNumber())
			data.Title = issue.GetTitle()
			data.Number = issue.GetNumber()
			data.Body = issue.GetBody()
			data.URL = issue.GetHTMLURL()
			// When the comment is on a pull request, store the API URL so the
			// handler can lazily fetch the PR's head branch.
			if issue.IsPullRequest() {
				if links := issue.GetPullRequestLinks(); links != nil {
					data.PullRequestAPIURL = links.GetURL()
				}
				// For a comment on a PR, the issue author is the PR author.
				data.PullRequestAuthor = issue.GetUser().GetLogin()
			}
		}

	case *github.PullRequestReviewEvent:
		data.Action = e.GetAction()
		data.Sender = e.GetSender().GetLogin()
		if review := e.GetReview(); review != nil {
			data.CommentBody = review.GetBody()
			data.CommentURL = review.GetHTMLURL()
		}
		if pr := e.GetPullRequest(); pr != nil {
			data.ID = fmt.Sprintf("%d", pr.GetNumber())
			data.Title = pr.GetTitle()
			data.Number = pr.GetNumber()
			data.Body = pr.GetBody()
			data.URL = pr.GetHTMLURL()
			data.PullRequestAuthor = pr.GetUser().GetLogin()
			if head := pr.GetHead(); head != nil {
				data.Branch = head.GetRef()
				data.HeadSHA = head.GetSHA()
			}
		}

	case *github.PullRequestReviewCommentEvent:
		data.Action = e.GetAction()
		data.Sender = e.GetSender().GetLogin()
		if comment := e.GetComment(); comment != nil {
			data.CommentBody = comment.GetBody()
			data.CommentURL = comment.GetHTMLURL()
		}
		if pr := e.GetPullRequest(); pr != nil {
			data.ID = fmt.Sprintf("%d", pr.GetNumber())
			data.Title = pr.GetTitle()
			data.Number = pr.GetNumber()
			data.Body = pr.GetBody()
			data.URL = pr.GetHTMLURL()
			data.PullRequestAuthor = pr.GetUser().GetLogin()
			if head := pr.GetHead(); head != nil {
				data.Branch = head.GetRef()
				data.HeadSHA = head.GetSHA()
			}
		}

	case *github.PushEvent:
		data.Sender = e.GetSender().GetLogin()
		data.Ref = e.GetRef()
		// Extract branch name from refs/heads/branch-name
		if strings.HasPrefix(data.Ref, "refs/heads/") {
			data.Branch = strings.TrimPrefix(data.Ref, "refs/heads/")
		}
		if hc := e.GetHeadCommit(); hc != nil {
			data.ID = hc.GetID()
		}
		data.Title = fmt.Sprintf("Push to %s", data.Branch)
		data.ChangedFiles = extractPushEventFiles(e)

	case *github.CreateEvent:
		data.Sender = e.GetSender().GetLogin()
		data.Ref = e.GetRef()
		data.RefType = e.GetRefType()
		if data.RefType == "tag" {
			data.Tag = e.GetRef()
			data.Title = fmt.Sprintf("Tag created: %s", data.Tag)
		} else if data.RefType == "branch" {
			data.Branch = e.GetRef()
			data.Title = fmt.Sprintf("Branch created: %s", data.Branch)
		}
		data.ID = e.GetRef()

	case *github.ReleaseEvent:
		data.Action = e.GetAction()
		data.Sender = e.GetSender().GetLogin()
		if release := e.GetRelease(); release != nil {
			data.Tag = release.GetTagName()
			data.Title = release.GetName()
			data.Body = release.GetBody()
			data.URL = release.GetHTMLURL()
			data.ID = fmt.Sprintf("%d", release.GetID())
		}

	case *github.CheckRunEvent:
		data.Action = e.GetAction()
		data.Sender = e.GetSender().GetLogin()
		if cr := e.GetCheckRun(); cr != nil {
			data.ID = fmt.Sprintf("%d", cr.GetID())
			data.Title = cr.GetName()
			data.URL = cr.GetHTMLURL()
			// The check run's head SHA identifies the commit under test.
			data.HeadSHA = cr.GetHeadSHA()
			// A check run may be associated with one or more pull requests.
			// Use the first to expose the PR branch and number to templates.
			for _, pr := range cr.PullRequests {
				if head := pr.GetHead(); head != nil {
					data.Branch = head.GetRef()
					data.Number = pr.GetNumber()
					break
				}
			}
		}

	default:
		// For other event types, try to extract sender from raw JSON
		var raw map[string]interface{}
		if err := json.Unmarshal(payload, &raw); err == nil {
			if sender, ok := raw["sender"].(map[string]interface{}); ok {
				if login, ok := sender["login"].(string); ok {
					data.Sender = login
				}
			}
			if action, ok := raw["action"].(string); ok {
				data.Action = action
			}
			if reviewer, ok := raw["requested_reviewer"].(map[string]interface{}); ok {
				data.RequestedReviewer, _ = reviewer["login"].(string)
			}
			if team, ok := raw["requested_team"].(map[string]interface{}); ok {
				data.RequestedTeam, _ = team["slug"].(string)
			}
			// Recover the pull request author so pullRequestAuthor matching
			// works here too. Of the event types that carry a top-level
			// pull_request object, pull_request_target and
			// pull_request_review_thread have no case arm above and land here.
			// The extraction stays keyed on the payload rather than on an event
			// allowlist so a PR-bearing event GitHub adds later is covered
			// without a code change; pull_request.user is the PR author
			// throughout GitHub's webhook schema.
			if pr, ok := raw["pull_request"].(map[string]interface{}); ok {
				if user, ok := pr["user"].(map[string]interface{}); ok {
					if login, ok := user["login"].(string); ok {
						data.PullRequestAuthor = login
					}
				}
			}
		}
	}

	return data, nil
}

// MatchesGitHubEvent evaluates whether a GitHub webhook event matches the spawner's filters.
// It accepts pre-parsed event data to avoid redundant parsing.
func MatchesGitHubEvent(spawner *kelos.GitHubWebhook, eventType string, eventData *GitHubEventData) (bool, error) {
	if !githubWebhookAllowsEvent(spawner, eventType, eventData) {
		return false, nil
	}

	// Exclusions sit outside the OR-based accepting-filter list: a matching
	// exclusion rejects the event whichever accepting filter would have taken
	// it, so it is evaluated before them.
	if matchesAnyGitHubExcludeFilter(spawner.ExcludeFilters, eventType, eventData) {
		return false, nil
	}

	// If no filters, all events of the allowed types match
	if len(spawner.Filters) == 0 {
		return true, nil
	}

	// Apply filters with OR semantics for the same event type
	for _, filter := range spawner.Filters {
		if filter.Event != eventType {
			continue
		}

		if matchesFilter(filter, eventData) {
			return true, nil
		}
	}

	return false, nil
}

// matchesAnyGitHubExcludeFilter reports whether any exclusion rule matches the
// event (OR semantics across rules). A rule that omits Event applies to every
// subscribed event type. FilePatterns is rejected by validation on exclusion
// rules, so the changed-file list is never consulted here and the exclusion path
// can never trigger a GitHub API fetch.
func matchesAnyGitHubExcludeFilter(filters []kelos.GitHubWebhookFilter, eventType string, eventData *GitHubEventData) bool {
	for _, filter := range filters {
		if filter.Event != "" && filter.Event != eventType {
			continue
		}
		if matchesFilterWithoutFilePatterns(filter, eventData) {
			return true
		}
	}
	return false
}

func githubWebhookAllowsEvent(spawner *kelos.GitHubWebhook, eventType string, eventData *GitHubEventData) bool {
	if spawner == nil || eventData == nil {
		return false
	}

	eventAllowed := false
	for _, allowedEvent := range spawner.Events {
		if allowedEvent == eventType {
			eventAllowed = true
			break
		}
	}
	if !eventAllowed {
		return false
	}

	if len(spawner.ExcludeAuthors) > 0 && eventData.Sender != "" {
		for _, excluded := range spawner.ExcludeAuthors {
			if excluded == eventData.Sender {
				return false
			}
		}
	}

	return true
}

// githubWebhookNeedsChangedFiles reports whether a filter that could otherwise
// match the event needs changed-file data to finish evaluation.
func githubWebhookNeedsChangedFiles(spawner *kelos.GitHubWebhook, eventType string, eventData *GitHubEventData) bool {
	if !githubWebhookAllowsEvent(spawner, eventType, eventData) {
		return false
	}

	// An excluded event can never match, so it must not pay for the fetch.
	if matchesAnyGitHubExcludeFilter(spawner.ExcludeFilters, eventType, eventData) {
		return false
	}

	for _, filter := range spawner.Filters {
		if filter.Event == eventType && filter.FilePatterns != nil && matchesFilterWithoutFilePatterns(filter, eventData) {
			return true
		}
	}

	return false
}

// changedFilesForSpawner returns the changed-file list to expose to a spawner's
// prompt template as {{.ChangedFiles}}. The list lives on eventData as a
// delivery-scoped fetch cache shared across every spawner, so it must only be
// surfaced to a spawner that actually relies on it: a push event (files come
// from the payload) or a spawner whose matching filter declares filePatterns.
// Returning it unconditionally would leak a list fetched for one spawner into
// another spawner's prompt depending on iteration order. Returns nil otherwise.
func changedFilesForSpawner(spawner *kelos.GitHubWebhook, eventType string, eventData *GitHubEventData) []string {
	if eventData == nil {
		return nil
	}
	if eventType == "push" || githubWebhookNeedsChangedFiles(spawner, eventType, eventData) {
		return eventData.ChangedFiles
	}
	return nil
}

// matchesFilter checks if event data matches a specific filter.
func matchesFilter(filter kelos.GitHubWebhookFilter, eventData *GitHubEventData) bool {
	if !matchesFilterWithoutFilePatterns(filter, eventData) {
		return false
	}
	return filter.FilePatterns == nil || matchesWebhookFilePatterns(eventData.ChangedFiles, filter.FilePatterns)
}

func matchesFilterWithoutFilePatterns(filter kelos.GitHubWebhookFilter, eventData *GitHubEventData) bool {
	// Action filter
	if filter.Action != "" && filter.Action != eventData.Action {
		return false
	}

	// Author filter
	if filter.Author != "" && filter.Author != eventData.Sender {
		return false
	}

	// PullRequestAuthor filter. Matches the author of the pull request the event
	// is about rather than the sender. An event with no pull request author
	// never matches, so a push or check_run delivery is unaffected by it.
	if filter.PullRequestAuthor != "" && filter.PullRequestAuthor != eventData.PullRequestAuthor {
		return false
	}

	if filter.RequestedReviewer != "" && filter.RequestedReviewer != eventData.RequestedReviewer {
		return false
	}

	if filter.RequestedTeam != "" && filter.RequestedTeam != eventData.RequestedTeam {
		return false
	}

	// ExcludeAuthors filter
	if len(filter.ExcludeAuthors) > 0 && eventData.Sender != "" {
		for _, excluded := range filter.ExcludeAuthors {
			if excluded == eventData.Sender {
				return false
			}
		}
	}

	// Branch filter (for push and create events)
	if filter.Branch != "" {
		if eventData.Branch == "" {
			return false
		}
		matched, err := filepath.Match(filter.Branch, eventData.Branch)
		if err != nil {
			filterLog.Error(err, "Invalid branch glob pattern, rejecting event", "pattern", filter.Branch)
			return false
		}
		if !matched {
			return false
		}
	}

	// Tag filter (for create and release events)
	if filter.Tag != "" {
		if eventData.Tag == "" {
			return false
		}
		matched, err := filepath.Match(filter.Tag, eventData.Tag)
		if err != nil {
			filterLog.Error(err, "Invalid tag glob pattern, rejecting event", "pattern", filter.Tag)
			return false
		}
		if !matched {
			return false
		}
	}

	// Event-specific filters
	switch e := eventData.RawEvent.(type) {
	case *github.IssuesEvent, *github.IssueCommentEvent:
		var issue *github.Issue
		if issueEvent, ok := e.(*github.IssuesEvent); ok {
			issue = issueEvent.GetIssue()
		} else if commentEvent, ok := e.(*github.IssueCommentEvent); ok {
			issue = commentEvent.GetIssue()
		}

		// CommentOn filter scopes issue_comment events to issues vs PRs.
		// GitHub fires issue_comment for both; the issue payload's
		// pull_request field is non-nil only when the comment is on a PR.
		if filter.CommentOn != "" {
			if _, ok := e.(*github.IssueCommentEvent); ok && issue != nil {
				isPR := issue.IsPullRequest()
				switch filter.CommentOn {
				case kelos.CommentOnIssue:
					if isPR {
						return false
					}
				case kelos.CommentOnPullRequest:
					if !isPR {
						return false
					}
				}
			}
		}

		if issue != nil {
			// State filter
			if filter.State != "" && filter.State != issue.GetState() {
				return false
			}

			// Labels filter (all required labels must be present)
			if len(filter.Labels) > 0 {
				issueLabels := make(map[string]bool)
				for _, label := range issue.Labels {
					issueLabels[label.GetName()] = true
				}
				for _, requiredLabel := range filter.Labels {
					if !issueLabels[requiredLabel] {
						return false
					}
				}
			}

			// ExcludeLabels filter (issue must NOT have any of these labels)
			if len(filter.ExcludeLabels) > 0 {
				issueLabels := make(map[string]bool)
				for _, label := range issue.Labels {
					issueLabels[label.GetName()] = true
				}
				for _, excludeLabel := range filter.ExcludeLabels {
					if issueLabels[excludeLabel] {
						return false
					}
				}
			}
		}

		// BodyContains filter
		if filter.BodyContains != "" {
			if issueEvent, ok := e.(*github.IssuesEvent); ok {
				if issue := issueEvent.GetIssue(); issue != nil {
					if !strings.Contains(issue.GetBody(), filter.BodyContains) {
						return false
					}
				}
			} else if commentEvent, ok := e.(*github.IssueCommentEvent); ok {
				if comment := commentEvent.GetComment(); comment != nil {
					if !strings.Contains(comment.GetBody(), filter.BodyContains) {
						return false
					}
				}
			}
		}

		// BodyPattern filter
		if filter.BodyPattern != "" {
			var body string
			if issueEvent, ok := e.(*github.IssuesEvent); ok {
				if issue := issueEvent.GetIssue(); issue != nil {
					body = issue.GetBody()
				}
			} else if commentEvent, ok := e.(*github.IssueCommentEvent); ok {
				if comment := commentEvent.GetComment(); comment != nil {
					body = comment.GetBody()
				}
			}
			matched, err := matchesPattern(body, filter.BodyPattern)
			if err != nil {
				filterLog.Error(err, "Invalid bodyPattern regex, rejecting event", "pattern", filter.BodyPattern)
				return false
			}
			if !matched {
				return false
			}
		}

		// ExcludeBodyPatterns filter (body must not match any pattern)
		if len(filter.ExcludeBodyPatterns) > 0 {
			var body string
			if issueEvent, ok := e.(*github.IssuesEvent); ok {
				if issue := issueEvent.GetIssue(); issue != nil {
					body = issue.GetBody()
				}
			} else if commentEvent, ok := e.(*github.IssueCommentEvent); ok {
				if comment := commentEvent.GetComment(); comment != nil {
					body = comment.GetBody()
				}
			}
			matched, err := matchesAnyPattern(body, filter.ExcludeBodyPatterns)
			if err != nil {
				filterLog.Error(err, "Invalid excludeBodyPatterns regex, rejecting event")
				return false
			}
			if matched {
				return false
			}
		}

	case *github.PullRequestEvent, *github.PullRequestReviewEvent, *github.PullRequestReviewCommentEvent:
		var pr *github.PullRequest
		switch event := e.(type) {
		case *github.PullRequestEvent:
			pr = event.GetPullRequest()
		case *github.PullRequestReviewEvent:
			pr = event.GetPullRequest()
		case *github.PullRequestReviewCommentEvent:
			pr = event.GetPullRequest()
		}

		if pr != nil {
			// State filter
			if filter.State != "" && filter.State != pr.GetState() {
				return false
			}

			// Draft filter
			if filter.Draft != nil && *filter.Draft != pr.GetDraft() {
				return false
			}

			// Labels filter (all required labels must be present)
			if len(filter.Labels) > 0 {
				prLabels := make(map[string]bool)
				for _, label := range pr.Labels {
					prLabels[label.GetName()] = true
				}
				for _, requiredLabel := range filter.Labels {
					if !prLabels[requiredLabel] {
						return false
					}
				}
			}

			// ExcludeLabels filter (PR must NOT have any of these labels)
			if len(filter.ExcludeLabels) > 0 {
				prLabels := make(map[string]bool)
				for _, label := range pr.Labels {
					prLabels[label.GetName()] = true
				}
				for _, excludeLabel := range filter.ExcludeLabels {
					if prLabels[excludeLabel] {
						return false
					}
				}
			}

			// BodyContains filter for PRs and reviews
			if filter.BodyContains != "" {
				if _, ok := e.(*github.PullRequestEvent); ok {
					if !strings.Contains(pr.GetBody(), filter.BodyContains) {
						return false
					}
				} else if reviewEvent, ok := e.(*github.PullRequestReviewEvent); ok {
					if review := reviewEvent.GetReview(); review != nil {
						if !strings.Contains(review.GetBody(), filter.BodyContains) {
							return false
						}
					}
				} else if commentEvent, ok := e.(*github.PullRequestReviewCommentEvent); ok {
					if comment := commentEvent.GetComment(); comment != nil {
						if !strings.Contains(comment.GetBody(), filter.BodyContains) {
							return false
						}
					}
				}
			}

			// BodyPattern filter for PRs and reviews
			if filter.BodyPattern != "" {
				var body string
				if _, ok := e.(*github.PullRequestEvent); ok {
					body = pr.GetBody()
				} else if reviewEvent, ok := e.(*github.PullRequestReviewEvent); ok {
					if review := reviewEvent.GetReview(); review != nil {
						body = review.GetBody()
					}
				} else if commentEvent, ok := e.(*github.PullRequestReviewCommentEvent); ok {
					if comment := commentEvent.GetComment(); comment != nil {
						body = comment.GetBody()
					}
				}
				matched, err := matchesPattern(body, filter.BodyPattern)
				if err != nil {
					filterLog.Error(err, "Invalid bodyPattern regex, rejecting event", "pattern", filter.BodyPattern)
					return false
				}
				if !matched {
					return false
				}
			}

			// ExcludeBodyPatterns filter for PRs and reviews
			if len(filter.ExcludeBodyPatterns) > 0 {
				var body string
				if _, ok := e.(*github.PullRequestEvent); ok {
					body = pr.GetBody()
				} else if reviewEvent, ok := e.(*github.PullRequestReviewEvent); ok {
					if review := reviewEvent.GetReview(); review != nil {
						body = review.GetBody()
					}
				} else if commentEvent, ok := e.(*github.PullRequestReviewCommentEvent); ok {
					if comment := commentEvent.GetComment(); comment != nil {
						body = comment.GetBody()
					}
				}
				matched, err := matchesAnyPattern(body, filter.ExcludeBodyPatterns)
				if err != nil {
					filterLog.Error(err, "Invalid excludeBodyPatterns regex, rejecting event")
					return false
				}
				if matched {
					return false
				}
			}
		}

	case *github.CheckRunEvent:
		if cr := e.GetCheckRun(); cr != nil {
			// Conclusion filter (exact match).
			if filter.Conclusion != "" && filter.Conclusion != cr.GetConclusion() {
				return false
			}

			// CheckName filter (exact match or glob).
			if filter.CheckName != "" {
				matched, err := filepath.Match(filter.CheckName, cr.GetName())
				if err != nil {
					filterLog.Error(err, "Invalid checkName glob pattern, rejecting event", "pattern", filter.CheckName)
					return false
				}
				if !matched {
					return false
				}
			}
		}
	}

	return true
}

// matchesPattern returns true if body matches the given regular expression.
func matchesPattern(body string, pattern string) (bool, error) {
	re, err := regexp.Compile(pattern)
	if err != nil {
		return false, fmt.Errorf("Invalid body pattern %q: %w", pattern, err)
	}
	return re.MatchString(body), nil
}

// matchesAnyPattern returns true if body matches at least one of the regular expressions.
func matchesAnyPattern(body string, patterns []string) (bool, error) {
	for _, p := range patterns {
		re, err := regexp.Compile(p)
		if err != nil {
			return false, fmt.Errorf("Invalid body pattern %q: %w", p, err)
		}
		if re.MatchString(body) {
			return true, nil
		}
	}
	return false, nil
}

// needsBranchEnrichment returns true if the event is an issue_comment on a pull
// request and the Branch field has not been populated yet.
func needsBranchEnrichment(eventData *GitHubEventData) bool {
	return eventData.Branch == "" && eventData.PullRequestAPIURL != ""
}

// ExtractGitHubWorkItem extracts template variables from GitHub webhook events
// for task creation. changedFiles is the changed-file list to surface as
// {{.ChangedFiles}}; callers pass it explicitly (rather than reading
// eventData.ChangedFiles) because that field is a delivery-scoped fetch cache
// shared across spawners and must only be surfaced to a spawner that relies on
// it — see changedFilesForSpawner.
func ExtractGitHubWorkItem(eventData *GitHubEventData, changedFiles []string) map[string]interface{} {
	vars := map[string]interface{}{
		"Event":           eventData.Event,
		"Action":          eventData.Action,
		"Sender":          eventData.Sender,
		"Ref":             eventData.Ref,
		"Repository":      eventData.Repository,
		"RepositoryOwner": eventData.RepositoryOwner,
		"RepositoryName":  eventData.RepositoryName,
		"Payload":         eventData.RawEvent,
		// Standard variables for compatibility
		"ID":    eventData.ID,
		"Title": eventData.Title,
		"Kind":  "webhook",
		// ChangedFiles is the list of changed file paths. It is always present
		// (so {{.ChangedFiles}} never trips missingkey=error) but is only
		// populated when this spawner relies on changed files (a push event, or
		// a matching filter that declares filePatterns); otherwise it is empty.
		"ChangedFiles": changedFiles,
	}

	// Add number, body, URL if available
	if eventData.Number > 0 {
		vars["Number"] = eventData.Number
	}
	if eventData.Body != "" {
		vars["Body"] = eventData.Body
	}
	if eventData.URL != "" {
		vars["URL"] = eventData.URL
	}
	if eventData.Branch != "" {
		vars["Branch"] = eventData.Branch
	}
	if eventData.CommentBody != "" {
		vars["CommentBody"] = eventData.CommentBody
	}
	if eventData.CommentURL != "" {
		vars["CommentURL"] = eventData.CommentURL
	}
	if eventData.Tag != "" {
		vars["Tag"] = eventData.Tag
	}
	if eventData.RefType != "" {
		vars["RefType"] = eventData.RefType
	}

	// For check_run events, add CI-specific variables so remediation task
	// templates can reference the failed check, its logs, and the commit.
	if crEvent, ok := eventData.RawEvent.(*github.CheckRunEvent); ok {
		if cr := crEvent.GetCheckRun(); cr != nil {
			if name := cr.GetName(); name != "" {
				vars["CheckName"] = name
			}
			if conclusion := cr.GetConclusion(); conclusion != "" {
				vars["Conclusion"] = conclusion
			}
			if url := cr.GetHTMLURL(); url != "" {
				vars["CheckRunURL"] = url
			}
			if sha := cr.GetHeadSHA(); sha != "" {
				vars["HeadSHA"] = sha
			}
			if app := cr.GetApp(); app != nil && app.GetName() != "" {
				vars["CheckApp"] = app.GetName()
			}
		}
	}

	return vars
}

// extractPushEventFiles collects all changed file paths from a push event's commits.
func extractPushEventFiles(e *github.PushEvent) []string {
	seen := make(map[string]struct{})
	var files []string
	for _, commit := range e.Commits {
		for _, batch := range [][]string{commit.Added, commit.Removed, commit.Modified} {
			for _, f := range batch {
				if _, ok := seen[f]; !ok {
					seen[f] = struct{}{}
					files = append(files, f)
				}
			}
		}
	}
	return files
}

// matchesWebhookFilePatterns checks whether the given changed files match the
// filter's FilePatterns using the shared source.MatchesFilePaths logic.
func matchesWebhookFilePatterns(files []string, patterns *kelos.FilePatterns) bool {
	if patterns == nil {
		return true
	}
	return source.MatchesFilePaths(files, patterns.Include, patterns.Exclude)
}

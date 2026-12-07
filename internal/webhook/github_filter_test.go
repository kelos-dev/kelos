package webhook

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"reflect"
	"strings"
	"testing"

	kelos "github.com/kelos-dev/kelos/api/v1alpha2"
)

// parseAndMatch is a test helper that parses a payload and calls MatchesGitHubEvent.
func parseAndMatch(t *testing.T, spawner *kelos.GitHubWebhook, eventType string, payload []byte) (bool, error) {
	t.Helper()
	eventData, err := ParseGitHubWebhook(eventType, payload)
	if err != nil {
		return false, err
	}
	return MatchesGitHubEvent(spawner, eventType, eventData)
}

func TestMatchesGitHubEvent_EventTypeFilter(t *testing.T) {
	spawner := &kelos.GitHubWebhook{
		Events: []string{"issues", "pull_request"},
	}

	tests := []struct {
		name      string
		eventType string
		want      bool
		wantErr   bool
	}{
		{
			name:      "allowed event type",
			eventType: "issues",
			want:      true,
		},
		{
			name:      "another allowed event type",
			eventType: "pull_request",
			want:      true,
		},
		{
			name:      "disallowed event type",
			eventType: "push",
			want:      false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			payload := []byte(`{"action":"opened","sender":{"login":"user"}}`)
			got, err := parseAndMatch(t, spawner, tt.eventType, payload)
			if (err != nil) != tt.wantErr {
				t.Errorf("MatchesGitHubEvent() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if got != tt.want {
				t.Errorf("MatchesGitHubEvent() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestMatchesGitHubEvent_ActionFilter(t *testing.T) {
	spawner := &kelos.GitHubWebhook{
		Events: []string{"issues"},
		Filters: []kelos.GitHubWebhookFilter{
			{
				Event:  "issues",
				Action: "opened",
			},
		},
	}

	tests := []struct {
		name    string
		payload string
		want    bool
	}{
		{
			name:    "matching action",
			payload: `{"action":"opened","sender":{"login":"user"}}`,
			want:    true,
		},
		{
			name:    "non-matching action",
			payload: `{"action":"closed","sender":{"login":"user"}}`,
			want:    false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseAndMatch(t, spawner, "issues", []byte(tt.payload))
			if err != nil {
				t.Errorf("MatchesGitHubEvent() error = %v", err)
				return
			}
			if got != tt.want {
				t.Errorf("MatchesGitHubEvent() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestMatchesGitHubEvent_AuthorFilter(t *testing.T) {
	spawner := &kelos.GitHubWebhook{
		Events: []string{"issues"},
		Filters: []kelos.GitHubWebhookFilter{
			{
				Event:  "issues",
				Author: "specific-user",
			},
		},
	}

	tests := []struct {
		name    string
		payload string
		want    bool
	}{
		{
			name:    "matching author",
			payload: `{"action":"opened","sender":{"login":"specific-user"}}`,
			want:    true,
		},
		{
			name:    "non-matching author",
			payload: `{"action":"opened","sender":{"login":"other-user"}}`,
			want:    false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseAndMatch(t, spawner, "issues", []byte(tt.payload))
			if err != nil {
				t.Errorf("MatchesGitHubEvent() error = %v", err)
				return
			}
			if got != tt.want {
				t.Errorf("MatchesGitHubEvent() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestMatchesGitHubEvent_ExcludeAuthorsTopLevel(t *testing.T) {
	spawner := &kelos.GitHubWebhook{
		Events:         []string{"issues"},
		ExcludeAuthors: []string{"bot-user", "dependabot[bot]"},
	}

	tests := []struct {
		name    string
		payload string
		want    bool
	}{
		{
			name:    "excluded author is rejected",
			payload: `{"action":"opened","sender":{"login":"bot-user"}}`,
			want:    false,
		},
		{
			name:    "another excluded author is rejected",
			payload: `{"action":"opened","sender":{"login":"dependabot[bot]"}}`,
			want:    false,
		},
		{
			name:    "non-excluded author is accepted",
			payload: `{"action":"opened","sender":{"login":"human-user"}}`,
			want:    true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseAndMatch(t, spawner, "issues", []byte(tt.payload))
			if err != nil {
				t.Errorf("MatchesGitHubEvent() error = %v", err)
				return
			}
			if got != tt.want {
				t.Errorf("MatchesGitHubEvent() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestMatchesGitHubEvent_ExcludeAuthorsPerFilter(t *testing.T) {
	spawner := &kelos.GitHubWebhook{
		Events: []string{"issues"},
		Filters: []kelos.GitHubWebhookFilter{
			{
				Event:          "issues",
				Action:         "opened",
				ExcludeAuthors: []string{"bot-user"},
			},
		},
	}

	tests := []struct {
		name    string
		payload string
		want    bool
	}{
		{
			name:    "excluded author in filter is rejected",
			payload: `{"action":"opened","sender":{"login":"bot-user"}}`,
			want:    false,
		},
		{
			name:    "non-excluded author in filter is accepted",
			payload: `{"action":"opened","sender":{"login":"human-user"}}`,
			want:    true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseAndMatch(t, spawner, "issues", []byte(tt.payload))
			if err != nil {
				t.Errorf("MatchesGitHubEvent() error = %v", err)
				return
			}
			if got != tt.want {
				t.Errorf("MatchesGitHubEvent() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestMatchesGitHubEvent_ExcludeAuthorsTopLevelOverridesFilter(t *testing.T) {
	// Top-level ExcludeAuthors should reject even if a filter's Author field matches
	spawner := &kelos.GitHubWebhook{
		Events:         []string{"issues"},
		ExcludeAuthors: []string{"bot-user"},
		Filters: []kelos.GitHubWebhookFilter{
			{
				Event:  "issues",
				Author: "bot-user",
			},
		},
	}

	got, err := parseAndMatch(t, spawner, "issues", []byte(`{"action":"opened","sender":{"login":"bot-user"}}`))
	if err != nil {
		t.Fatalf("MatchesGitHubEvent() error = %v", err)
	}
	if got {
		t.Error("Expected top-level ExcludeAuthors to take precedence over filter Author match")
	}
}

func TestMatchesGitHubEvent_LabelsFilter(t *testing.T) {
	spawner := &kelos.GitHubWebhook{
		Events: []string{"issues"},
		Filters: []kelos.GitHubWebhookFilter{
			{
				Event:  "issues",
				Labels: []string{"bug", "priority:high"},
			},
		},
	}

	tests := []struct {
		name    string
		payload string
		want    bool
	}{
		{
			name: "has all required labels",
			payload: `{
				"action":"opened",
				"sender":{"login":"user"},
				"issue":{
					"number":1,
					"title":"Test issue",
					"body":"Test body",
					"html_url":"https://github.com/owner/repo/issues/1",
					"state":"open",
					"labels":[
						{"name":"bug"},
						{"name":"priority:high"},
						{"name":"frontend"}
					]
				}
			}`,
			want: true,
		},
		{
			name: "missing required label",
			payload: `{
				"action":"opened",
				"sender":{"login":"user"},
				"issue":{
					"number":1,
					"title":"Test issue",
					"body":"Test body",
					"html_url":"https://github.com/owner/repo/issues/1",
					"state":"open",
					"labels":[
						{"name":"bug"},
						{"name":"frontend"}
					]
				}
			}`,
			want: false,
		},
		{
			name: "no labels",
			payload: `{
				"action":"opened",
				"sender":{"login":"user"},
				"issue":{
					"number":1,
					"title":"Test issue",
					"body":"Test body",
					"html_url":"https://github.com/owner/repo/issues/1",
					"state":"open",
					"labels":[]
				}
			}`,
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseAndMatch(t, spawner, "issues", []byte(tt.payload))
			if err != nil {
				t.Errorf("MatchesGitHubEvent() error = %v", err)
				return
			}
			if got != tt.want {
				t.Errorf("MatchesGitHubEvent() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestMatchesGitHubEvent_ExcludeLabelsFilter(t *testing.T) {
	tests := []struct {
		name      string
		eventType string
		spawner   *kelos.GitHubWebhook
		payload   string
		want      bool
	}{
		{
			name:      "issue - no excluded labels",
			eventType: "issues",
			spawner: &kelos.GitHubWebhook{
				Events: []string{"issues"},
				Filters: []kelos.GitHubWebhookFilter{
					{
						Event:         "issues",
						ExcludeLabels: []string{"wontfix", "duplicate"},
					},
				},
			},
			payload: `{
				"action": "opened",
				"issue": {
					"number": 1,
					"title": "Test issue",
					"labels": [
						{"name": "bug"},
						{"name": "frontend"}
					]
				}
			}`,
			want: true,
		},
		{
			name:      "issue - has excluded label",
			eventType: "issues",
			spawner: &kelos.GitHubWebhook{
				Events: []string{"issues"},
				Filters: []kelos.GitHubWebhookFilter{
					{
						Event:         "issues",
						ExcludeLabels: []string{"wontfix", "duplicate"},
					},
				},
			},
			payload: `{
				"action": "opened",
				"issue": {
					"number": 1,
					"title": "Test issue",
					"labels": [
						{"name": "bug"},
						{"name": "wontfix"}
					]
				}
			}`,
			want: false,
		},
		{
			name:      "PR - no excluded labels",
			eventType: "pull_request",
			spawner: &kelos.GitHubWebhook{
				Events: []string{"pull_request"},
				Filters: []kelos.GitHubWebhookFilter{
					{
						Event:         "pull_request",
						ExcludeLabels: []string{"do-not-merge", "draft"},
					},
				},
			},
			payload: `{
				"action": "opened",
				"pull_request": {
					"number": 1,
					"title": "Test PR",
					"labels": [
						{"name": "feature"},
						{"name": "ready-for-review"}
					]
				}
			}`,
			want: true,
		},
		{
			name:      "PR - has excluded label",
			eventType: "pull_request",
			spawner: &kelos.GitHubWebhook{
				Events: []string{"pull_request"},
				Filters: []kelos.GitHubWebhookFilter{
					{
						Event:         "pull_request",
						ExcludeLabels: []string{"do-not-merge", "draft"},
					},
				},
			},
			payload: `{
				"action": "opened",
				"pull_request": {
					"number": 1,
					"title": "Test PR",
					"labels": [
						{"name": "feature"},
						{"name": "do-not-merge"}
					]
				}
			}`,
			want: false,
		},
		{
			name:      "empty labels - should match",
			eventType: "issues",
			spawner: &kelos.GitHubWebhook{
				Events: []string{"issues"},
				Filters: []kelos.GitHubWebhookFilter{
					{
						Event:         "issues",
						ExcludeLabels: []string{"wontfix"},
					},
				},
			},
			payload: `{
				"action": "opened",
				"issue": {
					"number": 1,
					"title": "Test issue",
					"labels": []
				}
			}`,
			want: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseAndMatch(t, tt.spawner, tt.eventType, []byte(tt.payload))
			if err != nil {
				t.Errorf("MatchesGitHubEvent() error = %v", err)
				return
			}
			if got != tt.want {
				t.Errorf("MatchesGitHubEvent() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestMatchesGitHubEvent_PullRequestDraftFilter(t *testing.T) {
	spawner := &kelos.GitHubWebhook{
		Events: []string{"pull_request"},
		Filters: []kelos.GitHubWebhookFilter{
			{
				Event: "pull_request",
				Draft: func() *bool { b := false; return &b }(), // Only ready PRs
			},
		},
	}

	tests := []struct {
		name    string
		payload string
		want    bool
	}{
		{
			name: "ready PR",
			payload: `{
				"action":"opened",
				"sender":{"login":"user"},
				"pull_request":{
					"number":1,
					"title":"Test PR",
					"body":"Test body",
					"html_url":"https://github.com/owner/repo/pull/1",
					"state":"open",
					"draft":false,
					"head":{"ref":"feature-branch"}
				}
			}`,
			want: true,
		},
		{
			name: "draft PR",
			payload: `{
				"action":"opened",
				"sender":{"login":"user"},
				"pull_request":{
					"number":1,
					"title":"Test PR",
					"body":"Test body",
					"html_url":"https://github.com/owner/repo/pull/1",
					"state":"open",
					"draft":true,
					"head":{"ref":"feature-branch"}
				}
			}`,
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseAndMatch(t, spawner, "pull_request", []byte(tt.payload))
			if err != nil {
				t.Errorf("MatchesGitHubEvent() error = %v", err)
				return
			}
			if got != tt.want {
				t.Errorf("MatchesGitHubEvent() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestMatchesGitHubEvent_IssueCommentCommentOnFilter(t *testing.T) {
	prCommentPayload := `{
		"action": "created",
		"sender": {"login": "user"},
		"issue": {
			"number": 1,
			"title": "Test PR",
			"state": "open",
			"html_url": "https://github.com/owner/repo/pull/1",
			"pull_request": {
				"url": "https://api.github.com/repos/owner/repo/pulls/1",
				"html_url": "https://github.com/owner/repo/pull/1"
			}
		},
		"comment": {"body": "/kelos pick-up"}
	}`
	issueCommentPayload := `{
		"action": "created",
		"sender": {"login": "user"},
		"issue": {
			"number": 2,
			"title": "Test Issue",
			"state": "open",
			"html_url": "https://github.com/owner/repo/issues/2"
		},
		"comment": {"body": "/kelos pick-up"}
	}`

	tests := []struct {
		name      string
		commentOn string
		payload   string
		want      bool
	}{
		{
			name:      "Issue scope matches plain issue comment",
			commentOn: kelos.CommentOnIssue,
			payload:   issueCommentPayload,
			want:      true,
		},
		{
			name:      "Issue scope rejects PR comment",
			commentOn: kelos.CommentOnIssue,
			payload:   prCommentPayload,
			want:      false,
		},
		{
			name:      "PullRequest scope matches PR comment",
			commentOn: kelos.CommentOnPullRequest,
			payload:   prCommentPayload,
			want:      true,
		},
		{
			name:      "PullRequest scope rejects plain issue comment",
			commentOn: kelos.CommentOnPullRequest,
			payload:   issueCommentPayload,
			want:      false,
		},
		{
			name:      "Empty CommentOn matches plain issue comment",
			commentOn: "",
			payload:   issueCommentPayload,
			want:      true,
		},
		{
			name:      "Empty CommentOn matches PR comment",
			commentOn: "",
			payload:   prCommentPayload,
			want:      true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			spawner := &kelos.GitHubWebhook{
				Events: []string{"issue_comment"},
				Filters: []kelos.GitHubWebhookFilter{
					{
						Event:     "issue_comment",
						CommentOn: tt.commentOn,
					},
				},
			}
			got, err := parseAndMatch(t, spawner, "issue_comment", []byte(tt.payload))
			if err != nil {
				t.Fatalf("MatchesGitHubEvent() error = %v", err)
			}
			if got != tt.want {
				t.Errorf("MatchesGitHubEvent() = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestMatchesGitHubEvent_CommentOnIgnoredOnIssuesEvent verifies that the
// CommentOn filter is silently ignored on non-issue_comment events. The
// filter is meaningful only for issue_comment, which is ambiguous between
// issues and PRs; other events are already unambiguous.
func TestMatchesGitHubEvent_CommentOnIgnoredOnIssuesEvent(t *testing.T) {
	spawner := &kelos.GitHubWebhook{
		Events: []string{"issues"},
		Filters: []kelos.GitHubWebhookFilter{
			{
				Event:     "issues",
				CommentOn: kelos.CommentOnPullRequest,
			},
		},
	}
	payload := `{
		"action": "opened",
		"sender": {"login": "user"},
		"issue": {
			"number": 7,
			"title": "Test issue",
			"state": "open",
			"html_url": "https://github.com/owner/repo/issues/7"
		}
	}`
	got, err := parseAndMatch(t, spawner, "issues", []byte(payload))
	if err != nil {
		t.Fatalf("MatchesGitHubEvent() error = %v", err)
	}
	if !got {
		t.Errorf("CommentOn should be ignored on issues events, but filter rejected the event")
	}
}

func TestMatchesGitHubEvent_BodyContainsPullRequest(t *testing.T) {
	spawner := &kelos.GitHubWebhook{
		Events: []string{"pull_request"},
		Filters: []kelos.GitHubWebhookFilter{
			{
				Event:        "pull_request",
				BodyContains: "/deploy",
			},
		},
	}

	tests := []struct {
		name    string
		payload string
		want    bool
	}{
		{
			name: "PR body contains keyword",
			payload: `{
				"action":"opened",
				"sender":{"login":"user"},
				"pull_request":{
					"number":1,
					"title":"Test PR",
					"body":"Please /deploy this to staging",
					"html_url":"https://github.com/owner/repo/pull/1",
					"state":"open",
					"head":{"ref":"feature-branch"}
				}
			}`,
			want: true,
		},
		{
			name: "PR body does not contain keyword",
			payload: `{
				"action":"opened",
				"sender":{"login":"user"},
				"pull_request":{
					"number":1,
					"title":"Test PR",
					"body":"Just a regular PR",
					"html_url":"https://github.com/owner/repo/pull/1",
					"state":"open",
					"head":{"ref":"feature-branch"}
				}
			}`,
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseAndMatch(t, spawner, "pull_request", []byte(tt.payload))
			if err != nil {
				t.Errorf("MatchesGitHubEvent() error = %v", err)
				return
			}
			if got != tt.want {
				t.Errorf("MatchesGitHubEvent() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestMatchesGitHubEvent_ExcludeBodyPatternsIssueComment(t *testing.T) {
	spawner := &kelos.GitHubWebhook{
		Events: []string{"issue_comment"},
		Filters: []kelos.GitHubWebhookFilter{
			{
				Event:               "issue_comment",
				Action:              "created",
				ExcludeBodyPatterns: []string{`\[bot\]`},
			},
		},
	}

	tests := []struct {
		name    string
		payload string
		want    bool
	}{
		{
			name: "comment body does not match excluded pattern",
			payload: `{
				"action":"created",
				"sender":{"login":"user"},
				"issue":{"number":1,"title":"Test","state":"open"},
				"comment":{"body":"Please review this PR"}
			}`,
			want: true,
		},
		{
			name: "comment body matches excluded pattern",
			payload: `{
				"action":"created",
				"sender":{"login":"user"},
				"issue":{"number":1,"title":"Test","state":"open"},
				"comment":{"body":"Auto-generated by [bot] system"}
			}`,
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseAndMatch(t, spawner, "issue_comment", []byte(tt.payload))
			if err != nil {
				t.Errorf("MatchesGitHubEvent() error = %v", err)
				return
			}
			if got != tt.want {
				t.Errorf("MatchesGitHubEvent() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestMatchesGitHubEvent_ExcludeBodyPatternsPullRequest(t *testing.T) {
	spawner := &kelos.GitHubWebhook{
		Events: []string{"pull_request"},
		Filters: []kelos.GitHubWebhookFilter{
			{
				Event:               "pull_request",
				ExcludeBodyPatterns: []string{`DO\s+NOT\s+MERGE`},
			},
		},
	}

	tests := []struct {
		name    string
		payload string
		want    bool
	}{
		{
			name: "PR body does not match excluded pattern",
			payload: `{
				"action":"opened",
				"sender":{"login":"user"},
				"pull_request":{
					"number":1,
					"title":"Test PR",
					"body":"Ready for review",
					"html_url":"https://github.com/owner/repo/pull/1",
					"state":"open",
					"head":{"ref":"feature-branch"}
				}
			}`,
			want: true,
		},
		{
			name: "PR body matches excluded pattern",
			payload: `{
				"action":"opened",
				"sender":{"login":"user"},
				"pull_request":{
					"number":1,
					"title":"Test PR",
					"body":"DO NOT MERGE - still in progress",
					"html_url":"https://github.com/owner/repo/pull/1",
					"state":"open",
					"head":{"ref":"feature-branch"}
				}
			}`,
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseAndMatch(t, spawner, "pull_request", []byte(tt.payload))
			if err != nil {
				t.Errorf("MatchesGitHubEvent() error = %v", err)
				return
			}
			if got != tt.want {
				t.Errorf("MatchesGitHubEvent() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestMatchesGitHubEvent_ExcludeBodyPatternsPullRequestReview(t *testing.T) {
	spawner := &kelos.GitHubWebhook{
		Events: []string{"pull_request_review"},
		Filters: []kelos.GitHubWebhookFilter{
			{
				Event:               "pull_request_review",
				Action:              "submitted",
				ExcludeBodyPatterns: []string{`(?i)lgtm`},
			},
		},
	}

	tests := []struct {
		name    string
		payload string
		want    bool
	}{
		{
			name: "review body does not match excluded pattern",
			payload: `{
				"action":"submitted",
				"sender":{"login":"user"},
				"pull_request":{
					"number":1,
					"title":"Test PR",
					"body":"Some PR body",
					"html_url":"https://github.com/owner/repo/pull/1",
					"state":"open",
					"head":{"ref":"feature-branch"}
				},
				"review":{"body":"Needs a few changes before merging"}
			}`,
			want: true,
		},
		{
			name: "review body matches excluded pattern",
			payload: `{
				"action":"submitted",
				"sender":{"login":"user"},
				"pull_request":{
					"number":1,
					"title":"Test PR",
					"body":"Some PR body",
					"html_url":"https://github.com/owner/repo/pull/1",
					"state":"open",
					"head":{"ref":"feature-branch"}
				},
				"review":{"body":"LGTM, ship it!"}
			}`,
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseAndMatch(t, spawner, "pull_request_review", []byte(tt.payload))
			if err != nil {
				t.Errorf("MatchesGitHubEvent() error = %v", err)
				return
			}
			if got != tt.want {
				t.Errorf("MatchesGitHubEvent() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestMatchesGitHubEvent_ExcludeBodyPatternsPullRequestReviewComment(t *testing.T) {
	spawner := &kelos.GitHubWebhook{
		Events: []string{"pull_request_review_comment"},
		Filters: []kelos.GitHubWebhookFilter{
			{
				Event:               "pull_request_review_comment",
				Action:              "created",
				ExcludeBodyPatterns: []string{`^nit:`},
			},
		},
	}

	tests := []struct {
		name    string
		payload string
		want    bool
	}{
		{
			name: "review comment body does not match excluded pattern",
			payload: `{
				"action":"created",
				"sender":{"login":"user"},
				"pull_request":{
					"number":1,
					"title":"Test PR",
					"body":"Some PR body",
					"html_url":"https://github.com/owner/repo/pull/1",
					"state":"open",
					"head":{"ref":"feature-branch"}
				},
				"comment":{"body":"This logic looks correct"}
			}`,
			want: true,
		},
		{
			name: "review comment body matches excluded pattern",
			payload: `{
				"action":"created",
				"sender":{"login":"user"},
				"pull_request":{
					"number":1,
					"title":"Test PR",
					"body":"Some PR body",
					"html_url":"https://github.com/owner/repo/pull/1",
					"state":"open",
					"head":{"ref":"feature-branch"}
				},
				"comment":{"body":"nit: rename this variable for clarity"}
			}`,
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseAndMatch(t, spawner, "pull_request_review_comment", []byte(tt.payload))
			if err != nil {
				t.Errorf("MatchesGitHubEvent() error = %v", err)
				return
			}
			if got != tt.want {
				t.Errorf("MatchesGitHubEvent() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestMatchesGitHubEvent_BodyPatternAndExcludeBodyPatternsCombined(t *testing.T) {
	spawner := &kelos.GitHubWebhook{
		Events: []string{"issue_comment"},
		Filters: []kelos.GitHubWebhookFilter{
			{
				Event:               "issue_comment",
				Action:              "created",
				BodyPattern:         `/deploy`,
				ExcludeBodyPatterns: []string{`--dry-run`},
			},
		},
	}

	tests := []struct {
		name    string
		payload string
		want    bool
	}{
		{
			name: "matches bodyPattern and not excludeBodyPatterns",
			payload: `{
				"action":"created",
				"sender":{"login":"user"},
				"issue":{"number":1,"title":"Test","state":"open"},
				"comment":{"body":"/deploy to production"}
			}`,
			want: true,
		},
		{
			name: "matches bodyPattern but also matches excludeBodyPatterns",
			payload: `{
				"action":"created",
				"sender":{"login":"user"},
				"issue":{"number":1,"title":"Test","state":"open"},
				"comment":{"body":"/deploy --dry-run to staging"}
			}`,
			want: false,
		},
		{
			name: "does not match bodyPattern",
			payload: `{
				"action":"created",
				"sender":{"login":"user"},
				"issue":{"number":1,"title":"Test","state":"open"},
				"comment":{"body":"just a comment"}
			}`,
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseAndMatch(t, spawner, "issue_comment", []byte(tt.payload))
			if err != nil {
				t.Errorf("MatchesGitHubEvent() error = %v", err)
				return
			}
			if got != tt.want {
				t.Errorf("MatchesGitHubEvent() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestMatchesGitHubEvent_ExcludeBodyPatternsMultiple(t *testing.T) {
	spawner := &kelos.GitHubWebhook{
		Events: []string{"issue_comment"},
		Filters: []kelos.GitHubWebhookFilter{
			{
				Event:               "issue_comment",
				Action:              "created",
				ExcludeBodyPatterns: []string{`\[bot\]`, `auto-generated`},
			},
		},
	}

	tests := []struct {
		name    string
		payload string
		want    bool
	}{
		{
			name: "body matches neither excluded pattern",
			payload: `{
				"action":"created",
				"sender":{"login":"user"},
				"issue":{"number":1,"title":"Test","state":"open"},
				"comment":{"body":"Please review this PR"}
			}`,
			want: true,
		},
		{
			name: "body matches first excluded pattern",
			payload: `{
				"action":"created",
				"sender":{"login":"user"},
				"issue":{"number":1,"title":"Test","state":"open"},
				"comment":{"body":"Posted by [bot] system"}
			}`,
			want: false,
		},
		{
			name: "body matches second excluded pattern",
			payload: `{
				"action":"created",
				"sender":{"login":"user"},
				"issue":{"number":1,"title":"Test","state":"open"},
				"comment":{"body":"This is auto-generated content"}
			}`,
			want: false,
		},
		{
			name: "body matches both excluded patterns",
			payload: `{
				"action":"created",
				"sender":{"login":"user"},
				"issue":{"number":1,"title":"Test","state":"open"},
				"comment":{"body":"auto-generated by [bot]"}
			}`,
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseAndMatch(t, spawner, "issue_comment", []byte(tt.payload))
			if err != nil {
				t.Errorf("MatchesGitHubEvent() error = %v", err)
				return
			}
			if got != tt.want {
				t.Errorf("MatchesGitHubEvent() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestMatchesGitHubEvent_ExcludeBodyPatternsIssue(t *testing.T) {
	spawner := &kelos.GitHubWebhook{
		Events: []string{"issues"},
		Filters: []kelos.GitHubWebhookFilter{
			{
				Event:               "issues",
				Action:              "opened",
				ExcludeBodyPatterns: []string{`(?i)ignore`},
			},
		},
	}

	tests := []struct {
		name    string
		payload string
		want    bool
	}{
		{
			name: "issue body does not match excluded pattern",
			payload: `{
				"action":"opened",
				"sender":{"login":"user"},
				"issue":{
					"number":1,
					"title":"Test issue",
					"body":"Please fix this bug",
					"html_url":"https://github.com/owner/repo/issues/1",
					"state":"open"
				}
			}`,
			want: true,
		},
		{
			name: "issue body matches excluded pattern case-insensitively",
			payload: `{
				"action":"opened",
				"sender":{"login":"user"},
				"issue":{
					"number":1,
					"title":"Test issue",
					"body":"Ignore this issue for now",
					"html_url":"https://github.com/owner/repo/issues/1",
					"state":"open"
				}
			}`,
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseAndMatch(t, spawner, "issues", []byte(tt.payload))
			if err != nil {
				t.Errorf("MatchesGitHubEvent() error = %v", err)
				return
			}
			if got != tt.want {
				t.Errorf("MatchesGitHubEvent() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestMatchesGitHubEvent_BodyPatternRegex(t *testing.T) {
	spawner := &kelos.GitHubWebhook{
		Events: []string{"issue_comment"},
		Filters: []kelos.GitHubWebhookFilter{
			{
				Event:       "issue_comment",
				Action:      "created",
				BodyPattern: `/deploy\s+(staging|production)`,
			},
		},
	}

	tests := []struct {
		name    string
		payload string
		want    bool
	}{
		{
			name: "body matches regex with staging",
			payload: `{
				"action":"created",
				"sender":{"login":"user"},
				"issue":{"number":1,"title":"Test","state":"open"},
				"comment":{"body":"/deploy staging"}
			}`,
			want: true,
		},
		{
			name: "body matches regex with production",
			payload: `{
				"action":"created",
				"sender":{"login":"user"},
				"issue":{"number":1,"title":"Test","state":"open"},
				"comment":{"body":"/deploy production"}
			}`,
			want: true,
		},
		{
			name: "body does not match regex - wrong target",
			payload: `{
				"action":"created",
				"sender":{"login":"user"},
				"issue":{"number":1,"title":"Test","state":"open"},
				"comment":{"body":"/deploy dev"}
			}`,
			want: false,
		},
		{
			name: "body does not match regex - no command",
			payload: `{
				"action":"created",
				"sender":{"login":"user"},
				"issue":{"number":1,"title":"Test","state":"open"},
				"comment":{"body":"just a comment"}
			}`,
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseAndMatch(t, spawner, "issue_comment", []byte(tt.payload))
			if err != nil {
				t.Errorf("MatchesGitHubEvent() error = %v", err)
				return
			}
			if got != tt.want {
				t.Errorf("MatchesGitHubEvent() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestMatchesGitHubEvent_BranchFilter(t *testing.T) {
	spawner := &kelos.GitHubWebhook{
		Events: []string{"push"},
		Filters: []kelos.GitHubWebhookFilter{
			{
				Event:  "push",
				Branch: "main",
			},
		},
	}

	tests := []struct {
		name    string
		payload string
		want    bool
	}{
		{
			name: "matching branch",
			payload: `{
				"ref":"refs/heads/main",
				"sender":{"login":"user"},
				"head_commit":{"id":"abc123"}
			}`,
			want: true,
		},
		{
			name: "non-matching branch",
			payload: `{
				"ref":"refs/heads/feature",
				"sender":{"login":"user"},
				"head_commit":{"id":"abc123"}
			}`,
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseAndMatch(t, spawner, "push", []byte(tt.payload))
			if err != nil {
				t.Errorf("MatchesGitHubEvent() error = %v", err)
				return
			}
			if got != tt.want {
				t.Errorf("MatchesGitHubEvent() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestMatchesGitHubEvent_ORSemantics(t *testing.T) {
	// Multiple filters for the same event type should use OR semantics
	spawner := &kelos.GitHubWebhook{
		Events: []string{"issues"},
		Filters: []kelos.GitHubWebhookFilter{
			{
				Event:  "issues",
				Action: "opened",
			},
			{
				Event:  "issues",
				Action: "closed",
			},
		},
	}

	tests := []struct {
		name    string
		payload string
		want    bool
	}{
		{
			name:    "matches first filter",
			payload: `{"action":"opened","sender":{"login":"user"}}`,
			want:    true,
		},
		{
			name:    "matches second filter",
			payload: `{"action":"closed","sender":{"login":"user"}}`,
			want:    true,
		},
		{
			name:    "matches neither filter",
			payload: `{"action":"edited","sender":{"login":"user"}}`,
			want:    false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseAndMatch(t, spawner, "issues", []byte(tt.payload))
			if err != nil {
				t.Errorf("MatchesGitHubEvent() error = %v", err)
				return
			}
			if got != tt.want {
				t.Errorf("MatchesGitHubEvent() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestParseGitHubWebhook(t *testing.T) {
	tests := []struct {
		name      string
		eventType string
		payload   string
		wantEvent string
		wantTitle string
		wantErr   bool
	}{
		{
			name:      "issues event",
			eventType: "issues",
			payload: `{
				"action":"opened",
				"sender":{"login":"testuser"},
				"issue":{
					"number":42,
					"title":"Test Issue",
					"body":"This is a test issue",
					"html_url":"https://github.com/owner/repo/issues/42",
					"state":"open"
				}
			}`,
			wantEvent: "issues",
			wantTitle: "Test Issue",
			wantErr:   false,
		},
		{
			name:      "pull request event",
			eventType: "pull_request",
			payload: `{
				"action":"opened",
				"sender":{"login":"testuser"},
				"pull_request":{
					"number":123,
					"title":"Test PR",
					"body":"This is a test PR",
					"html_url":"https://github.com/owner/repo/pull/123",
					"state":"open",
					"head":{"ref":"feature-branch"}
				}
			}`,
			wantEvent: "pull_request",
			wantTitle: "Test PR",
			wantErr:   false,
		},
		{
			name:      "invalid JSON",
			eventType: "issues",
			payload:   `{invalid json}`,
			wantErr:   true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseGitHubWebhook(tt.eventType, []byte(tt.payload))
			if (err != nil) != tt.wantErr {
				t.Errorf("ParseGitHubWebhook() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if !tt.wantErr {
				if got.Event != tt.wantEvent {
					t.Errorf("ParseGitHubWebhook() Event = %v, want %v", got.Event, tt.wantEvent)
				}
				if got.Title != tt.wantTitle {
					t.Errorf("ParseGitHubWebhook() Title = %v, want %v", got.Title, tt.wantTitle)
				}
			}
		})
	}
}

// buildTaskName mirrors the task name generation logic from handler.go.
func buildTaskName(spawnerName, eventType, deliveryID string) string {
	sanitizedEventType := strings.ReplaceAll(eventType, "_", "-")
	sum := sha256.Sum256([]byte(deliveryID))
	shortHash := hex.EncodeToString(sum[:])[:12]
	taskName := fmt.Sprintf("%s-%s-%s", spawnerName, sanitizedEventType, shortHash)
	if len(taskName) > 63 {
		taskName = strings.TrimRight(taskName[:63], "-.")
	}
	return taskName
}

func TestTaskNameSanitization(t *testing.T) {
	tests := []struct {
		name        string
		spawnerName string
		eventType   string
		deliveryID  string
	}{
		{
			name:        "pull_request event with delivery ID",
			spawnerName: "dep-review",
			eventType:   "pull_request",
			deliveryID:  "a1b2c3d4-e5f6-7890-abcd-ef1234567890",
		},
		{
			name:        "issue_comment event with delivery ID",
			spawnerName: "comment-handler",
			eventType:   "issue_comment",
			deliveryID:  "deadbeef-1234-5678-9abc-def012345678",
		},
		{
			name:        "push event with short delivery ID",
			spawnerName: "push-handler",
			eventType:   "push",
			deliveryID:  "abc123",
		},
		{
			name:        "long task name truncated correctly",
			spawnerName: "very-long-spawner-name-that-exceeds-kubernetes-limits",
			eventType:   "pull_request_review_comment",
			deliveryID:  "a1b2c3d4-e5f6-7890-abcd-ef1234567890",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			taskName := buildTaskName(tt.spawnerName, tt.eventType, tt.deliveryID)

			// Verify the task name is valid for Kubernetes
			if strings.Contains(taskName, "_") {
				t.Errorf("Task name contains underscores which are invalid for Kubernetes: %v", taskName)
			}
			if len(taskName) > 63 {
				t.Errorf("Task name exceeds 63 character limit: %v (length: %d)", taskName, len(taskName))
			}
			if strings.HasSuffix(taskName, "-") || strings.HasSuffix(taskName, ".") {
				t.Errorf("Task name ends with invalid character: %v", taskName)
			}
		})
	}
}

func TestTaskNameUniqueness(t *testing.T) {
	// Different delivery IDs must produce different task names
	nameA := buildTaskName("spawner", "issues", "delivery-a")
	nameB := buildTaskName("spawner", "issues", "delivery-b")
	if nameA == nameB {
		t.Errorf("Different delivery IDs produced identical task names: %s", nameA)
	}

	// Same delivery ID must produce the same task name (deterministic)
	name1 := buildTaskName("spawner", "issues", "same-delivery")
	name2 := buildTaskName("spawner", "issues", "same-delivery")
	if name1 != name2 {
		t.Errorf("Same delivery ID produced different task names: %s vs %s", name1, name2)
	}
}

func TestParseGitHubWebhook_RepositoryExtraction(t *testing.T) {
	tests := []struct {
		name          string
		eventType     string
		payload       string
		wantRepo      string
		wantRepoOwner string
		wantRepoName  string
	}{
		{
			name:      "issues event with repository",
			eventType: "issues",
			payload: `{
				"action":"opened",
				"sender":{"login":"testuser"},
				"repository":{"full_name":"myorg/myrepo","name":"myrepo","owner":{"login":"myorg"}},
				"issue":{"number":42,"title":"Test","state":"open"}
			}`,
			wantRepo:      "myorg/myrepo",
			wantRepoOwner: "myorg",
			wantRepoName:  "myrepo",
		},
		{
			name:      "pull_request event with repository",
			eventType: "pull_request",
			payload: `{
				"action":"opened",
				"sender":{"login":"testuser"},
				"repository":{"full_name":"owner/repo","name":"repo","owner":{"login":"owner"}},
				"pull_request":{"number":10,"title":"PR","state":"open","head":{"ref":"main"}}
			}`,
			wantRepo:      "owner/repo",
			wantRepoOwner: "owner",
			wantRepoName:  "repo",
		},
		{
			name:      "issue_comment event with repository",
			eventType: "issue_comment",
			payload: `{
				"action":"created",
				"sender":{"login":"testuser"},
				"repository":{"full_name":"org/project","name":"project","owner":{"login":"org"}},
				"issue":{"number":5,"title":"Issue","state":"open"},
				"comment":{"body":"hello"}
			}`,
			wantRepo:      "org/project",
			wantRepoOwner: "org",
			wantRepoName:  "project",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseGitHubWebhook(tt.eventType, []byte(tt.payload))
			if err != nil {
				t.Fatalf("ParseGitHubWebhook() error = %v", err)
			}
			if got.Repository != tt.wantRepo {
				t.Errorf("Repository = %v, want %v", got.Repository, tt.wantRepo)
			}
			if got.RepositoryOwner != tt.wantRepoOwner {
				t.Errorf("RepositoryOwner = %v, want %v", got.RepositoryOwner, tt.wantRepoOwner)
			}
			if got.RepositoryName != tt.wantRepoName {
				t.Errorf("RepositoryName = %v, want %v", got.RepositoryName, tt.wantRepoName)
			}
		})
	}
}

func TestMatchesGitHubEvent_RepositoryFiltering(t *testing.T) {
	payloadRepoA := `{
		"action":"opened",
		"sender":{"login":"testuser"},
		"repository":{"full_name":"org/repo-a","name":"repo-a","owner":{"login":"org"}},
		"issue":{"number":1,"title":"Issue in A","state":"open"}
	}`

	payloadRepoB := `{
		"action":"opened",
		"sender":{"login":"testuser"},
		"repository":{"full_name":"org/repo-b","name":"repo-b","owner":{"login":"org"}},
		"issue":{"number":1,"title":"Issue in B","state":"open"}
	}`

	spawnerRepoA := &kelos.GitHubWebhook{
		Events:     []string{"issues"},
		Repository: "org/repo-a",
	}

	spawnerNoRepo := &kelos.GitHubWebhook{
		Events: []string{"issues"},
	}

	tests := []struct {
		name    string
		spawner *kelos.GitHubWebhook
		payload string
		want    bool
	}{
		{
			name:    "spawner with repo filter matches correct repo",
			spawner: spawnerRepoA,
			payload: payloadRepoA,
			want:    true,
		},
		{
			name:    "spawner with repo filter rejects wrong repo",
			spawner: spawnerRepoA,
			payload: payloadRepoB,
			want:    false,
		},
		{
			name:    "spawner without repo filter accepts any repo",
			spawner: spawnerNoRepo,
			payload: payloadRepoA,
			want:    true,
		},
		{
			name:    "spawner without repo filter accepts other repo",
			spawner: spawnerNoRepo,
			payload: payloadRepoB,
			want:    true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			eventData, err := ParseGitHubWebhook("issues", []byte(tt.payload))
			if err != nil {
				t.Fatalf("ParseGitHubWebhook() error = %v", err)
			}

			// First check repository filter (simulating matchesSpawner logic)
			got := true
			if tt.spawner.Repository != "" {
				if eventData.Repository != tt.spawner.Repository {
					got = false
				}
			}

			// Then check event/action filters
			if got {
				matched, err := MatchesGitHubEvent(tt.spawner, "issues", eventData)
				if err != nil {
					t.Fatalf("MatchesGitHubEvent() error = %v", err)
				}
				got = matched
			}

			if got != tt.want {
				t.Errorf("Repository filtering = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestExtractPushEventFiles(t *testing.T) {
	payload := `{
		"ref": "refs/heads/main",
		"head_commit": {"id": "abc123"},
		"sender": {"login": "user1"},
		"commits": [
			{
				"id": "commit1",
				"added": ["new_file.go"],
				"removed": ["old_file.go"],
				"modified": ["changed.go"]
			},
			{
				"id": "commit2",
				"added": ["another.go"],
				"removed": [],
				"modified": ["changed.go"]
			}
		],
		"repository": {
			"full_name": "owner/repo",
			"name": "repo",
			"owner": {"login": "owner"}
		}
	}`

	eventData, err := ParseGitHubWebhook("push", []byte(payload))
	if err != nil {
		t.Fatalf("ParseGitHubWebhook() error = %v", err)
	}

	if len(eventData.ChangedFiles) == 0 {
		t.Fatal("expected ChangedFiles to be populated for push events")
	}

	// changed.go should only appear once (deduplication)
	count := 0
	for _, f := range eventData.ChangedFiles {
		if f == "changed.go" {
			count++
		}
	}
	if count != 1 {
		t.Errorf("expected changed.go once, got %d times in %v", count, eventData.ChangedFiles)
	}

	want := map[string]bool{
		"new_file.go": false,
		"old_file.go": false,
		"changed.go":  false,
		"another.go":  false,
	}
	for _, f := range eventData.ChangedFiles {
		want[f] = true
	}
	for f, found := range want {
		if !found {
			t.Errorf("expected %q in ChangedFiles", f)
		}
	}
}

func TestMatchesGitHubEvent_FilePatterns(t *testing.T) {
	pushPayload := `{
		"ref": "refs/heads/main",
		"head_commit": {"id": "abc123"},
		"sender": {"login": "user1"},
		"commits": [
			{
				"id": "commit1",
				"added": ["internal/handler.go"],
				"removed": [],
				"modified": ["docs/guide.md"]
			}
		],
		"repository": {
			"full_name": "owner/repo",
			"name": "repo",
			"owner": {"login": "owner"}
		}
	}`

	tests := []struct {
		name    string
		spawner *kelos.GitHubWebhook
		want    bool
	}{
		{
			name: "include matches go file",
			spawner: &kelos.GitHubWebhook{
				Events: []string{"push"},
				Filters: []kelos.GitHubWebhookFilter{
					{
						Event: "push",
						FilePatterns: &kelos.FilePatterns{
							Include: []string{"internal/**"},
						},
					},
				},
			},
			want: true,
		},
		{
			name: "include does not match",
			spawner: &kelos.GitHubWebhook{
				Events: []string{"push"},
				Filters: []kelos.GitHubWebhookFilter{
					{
						Event: "push",
						FilePatterns: &kelos.FilePatterns{
							Include: []string{"cmd/**"},
						},
					},
				},
			},
			want: false,
		},
		{
			name: "exclude removes docs then internal file remains",
			spawner: &kelos.GitHubWebhook{
				Events: []string{"push"},
				Filters: []kelos.GitHubWebhookFilter{
					{
						Event: "push",
						FilePatterns: &kelos.FilePatterns{
							Exclude: []string{"docs/**"},
						},
					},
				},
			},
			want: true,
		},
		{
			name: "no filePatterns matches all",
			spawner: &kelos.GitHubWebhook{
				Events: []string{"push"},
				Filters: []kelos.GitHubWebhookFilter{
					{Event: "push"},
				},
			},
			want: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseAndMatch(t, tt.spawner, "push", []byte(pushPayload))
			if err != nil {
				t.Fatalf("parseAndMatch() error = %v", err)
			}
			if got != tt.want {
				t.Errorf("MatchesGitHubEvent() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestExtractGitHubWorkItemChangedFilesEmpty(t *testing.T) {
	eventData := &GitHubEventData{
		Event: "issues",
	}

	// ChangedFiles is always present so {{.ChangedFiles}} never trips
	// missingkey=error, but it is empty when the caller passes no files.
	vars := ExtractGitHubWorkItem(eventData, nil)
	files, ok := vars["ChangedFiles"]
	if !ok {
		t.Fatal("ChangedFiles should always be present in template vars")
	}
	if got := files.([]string); len(got) != 0 {
		t.Errorf("ChangedFiles = %v, want empty", got)
	}
}

func TestExtractGitHubWorkItemChangedFilesPopulated(t *testing.T) {
	eventData := &GitHubEventData{
		Event: "pull_request",
	}

	vars := ExtractGitHubWorkItem(eventData, []string{"main.go", "docs/guide.md"})
	files, ok := vars["ChangedFiles"].([]string)
	if !ok {
		t.Fatal("ChangedFiles should be a []string in template vars")
	}
	if len(files) != 2 || files[0] != "main.go" || files[1] != "docs/guide.md" {
		t.Errorf("ChangedFiles = %v, want [main.go docs/guide.md]", files)
	}
}

// TestChangedFilesForSpawner locks in the order-independence contract: the
// changed-file list on eventData is a delivery-scoped cache shared across
// spawners, and must only be surfaced to a spawner that relies on it.
func TestChangedFilesForSpawner(t *testing.T) {
	// A populated cache simulates a list already fetched for an earlier spawner.
	prEvent := &GitHubEventData{
		Event:        "pull_request",
		Action:       "opened",
		ChangedFiles: []string{"main.go", "docs/guide.md"},
	}
	pushEvent := &GitHubEventData{
		Event:        "push",
		ChangedFiles: []string{"main.go"},
	}

	withFilePatterns := &kelos.GitHubWebhook{
		Events: []string{"pull_request"},
		Filters: []kelos.GitHubWebhookFilter{
			{Event: "pull_request", FilePatterns: &kelos.FilePatterns{Include: []string{"**/*.go"}}},
		},
	}
	withoutFilePatterns := &kelos.GitHubWebhook{
		Events: []string{"pull_request"},
		Filters: []kelos.GitHubWebhookFilter{
			{Event: "pull_request", Action: "opened"},
		},
	}
	pushSpawner := &kelos.GitHubWebhook{
		Events:  []string{"push"},
		Filters: []kelos.GitHubWebhookFilter{{Event: "push"}},
	}

	tests := []struct {
		name      string
		spawner   *kelos.GitHubWebhook
		eventType string
		eventData *GitHubEventData
		want      []string
	}{
		{
			name:      "PR spawner with filePatterns receives the files",
			spawner:   withFilePatterns,
			eventType: "pull_request",
			eventData: prEvent,
			want:      []string{"main.go", "docs/guide.md"},
		},
		{
			name:      "PR spawner without filePatterns does not receive the leaked cache",
			spawner:   withoutFilePatterns,
			eventType: "pull_request",
			eventData: prEvent,
			want:      nil,
		},
		{
			name:      "push spawner receives payload files regardless of filePatterns",
			spawner:   pushSpawner,
			eventType: "push",
			eventData: pushEvent,
			want:      []string{"main.go"},
		},
		{
			name:      "nil spawner on a non-push event receives nothing",
			spawner:   nil,
			eventType: "pull_request",
			eventData: prEvent,
			want:      nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := changedFilesForSpawner(tt.spawner, tt.eventType, tt.eventData)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("changedFilesForSpawner() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestMatchesWebhookFilePatterns(t *testing.T) {
	tests := []struct {
		name     string
		files    []string
		patterns *kelos.FilePatterns
		want     bool
	}{
		{
			name:     "nil patterns matches all",
			files:    []string{"any.go"},
			patterns: nil,
			want:     true,
		},
		{
			name:  "exclude removes all files rejects",
			files: []string{"docs/guide.md", "README.md"},
			patterns: &kelos.FilePatterns{
				Exclude: []string{"docs/**", "*.md"},
			},
			want: false,
		},
		{
			name:  "exclude does not remove all passes",
			files: []string{"docs/guide.md", "main.go"},
			patterns: &kelos.FilePatterns{
				Exclude: []string{"docs/**"},
			},
			want: true,
		},
		{
			name:  "include with exclude - vendor excluded then include matches",
			files: []string{"vendor/x.go", "main.go"},
			patterns: &kelos.FilePatterns{
				Include: []string{"**/*.go"},
				Exclude: []string{"vendor/**"},
			},
			want: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := matchesWebhookFilePatterns(tt.files, tt.patterns)
			if got != tt.want {
				t.Errorf("matchesWebhookFilePatterns() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestParseGitHubWebhook_IssueCommentOnPR_ExtractsPullRequestAPIURL(t *testing.T) {
	payload := `{
		"action": "created",
		"sender": {"login": "testuser"},
		"repository": {"full_name": "org/repo", "name": "repo", "owner": {"login": "org"}},
		"issue": {
			"number": 42,
			"title": "Test PR",
			"body": "PR body",
			"html_url": "https://github.com/org/repo/pull/42",
			"state": "open",
			"pull_request": {
				"url": "https://api.github.com/repos/org/repo/pulls/42",
				"html_url": "https://github.com/org/repo/pull/42"
			}
		},
		"comment": {"body": "/review"}
	}`

	got, err := ParseGitHubWebhook("issue_comment", []byte(payload))
	if err != nil {
		t.Fatalf("ParseGitHubWebhook() error = %v", err)
	}

	if got.PullRequestAPIURL != "https://api.github.com/repos/org/repo/pulls/42" {
		t.Errorf("PullRequestAPIURL = %q, want %q", got.PullRequestAPIURL, "https://api.github.com/repos/org/repo/pulls/42")
	}
	if got.Number != 42 {
		t.Errorf("Number = %d, want 42", got.Number)
	}
	// Branch should be empty at parse time (enriched lazily)
	if got.Branch != "" {
		t.Errorf("Branch should be empty at parse time, got %q", got.Branch)
	}
}

func TestParseGitHubWebhook_IssueComment_ExtractsCommentFields(t *testing.T) {
	payload := `{
		"action": "created",
		"sender": {"login": "testuser"},
		"repository": {"full_name": "org/repo", "name": "repo", "owner": {"login": "org"}},
		"issue": {
			"number": 42,
			"title": "Test PR",
			"body": "PR body",
			"html_url": "https://github.com/org/repo/pull/42",
			"state": "open"
		},
		"comment": {
			"body": "/review please",
			"html_url": "https://github.com/org/repo/pull/42#issuecomment-123",
			"user": {"login": "commenter"}
		}
	}`

	got, err := ParseGitHubWebhook("issue_comment", []byte(payload))
	if err != nil {
		t.Fatalf("ParseGitHubWebhook() error = %v", err)
	}
	if got.CommentBody != "/review please" {
		t.Errorf("CommentBody = %q, want %q", got.CommentBody, "/review please")
	}
	if got.CommentURL != "https://github.com/org/repo/pull/42#issuecomment-123" {
		t.Errorf("CommentURL = %q, want %q", got.CommentURL, "https://github.com/org/repo/pull/42#issuecomment-123")
	}
}

func TestParseGitHubWebhook_PullRequestReviewComment_ExtractsCommentFields(t *testing.T) {
	payload := `{
		"action": "created",
		"sender": {"login": "testuser"},
		"repository": {"full_name": "org/repo", "name": "repo", "owner": {"login": "org"}},
		"pull_request": {
			"number": 99,
			"title": "Fix bug",
			"body": "Fixes the bug",
			"html_url": "https://github.com/org/repo/pull/99",
			"head": {"ref": "fix-branch"}
		},
		"comment": {
			"body": "nit: rename this variable",
			"html_url": "https://github.com/org/repo/pull/99#discussion_r456",
			"user": {"login": "reviewer"}
		}
	}`

	got, err := ParseGitHubWebhook("pull_request_review_comment", []byte(payload))
	if err != nil {
		t.Fatalf("ParseGitHubWebhook() error = %v", err)
	}
	if got.CommentBody != "nit: rename this variable" {
		t.Errorf("CommentBody = %q, want %q", got.CommentBody, "nit: rename this variable")
	}
	if got.CommentURL != "https://github.com/org/repo/pull/99#discussion_r456" {
		t.Errorf("CommentURL = %q, want %q", got.CommentURL, "https://github.com/org/repo/pull/99#discussion_r456")
	}
}

func TestParseGitHubWebhook_PullRequestReview_ExtractsCommentFields(t *testing.T) {
	payload := `{
		"action": "submitted",
		"sender": {"login": "testuser"},
		"repository": {"full_name": "org/repo", "name": "repo", "owner": {"login": "org"}},
		"pull_request": {
			"number": 50,
			"title": "Add feature",
			"body": "New feature",
			"html_url": "https://github.com/org/repo/pull/50",
			"head": {"ref": "feat-branch"}
		},
		"review": {
			"body": "LGTM with minor comments",
			"html_url": "https://github.com/org/repo/pull/50#pullrequestreview-789",
			"user": {"login": "lead-reviewer"}
		}
	}`

	got, err := ParseGitHubWebhook("pull_request_review", []byte(payload))
	if err != nil {
		t.Fatalf("ParseGitHubWebhook() error = %v", err)
	}
	if got.CommentBody != "LGTM with minor comments" {
		t.Errorf("CommentBody = %q, want %q", got.CommentBody, "LGTM with minor comments")
	}
	if got.CommentURL != "https://github.com/org/repo/pull/50#pullrequestreview-789" {
		t.Errorf("CommentURL = %q, want %q", got.CommentURL, "https://github.com/org/repo/pull/50#pullrequestreview-789")
	}
}

func TestExtractGitHubWorkItemCommentFields(t *testing.T) {
	eventData := &GitHubEventData{
		Event:       "pull_request_review_comment",
		CommentBody: "nit: rename this",
		CommentURL:  "https://github.com/org/repo/pull/99#discussion_r456",
	}

	vars := ExtractGitHubWorkItem(eventData, nil)
	if vars["CommentBody"] != "nit: rename this" {
		t.Errorf("CommentBody = %v, want %q", vars["CommentBody"], "nit: rename this")
	}
	if vars["CommentURL"] != "https://github.com/org/repo/pull/99#discussion_r456" {
		t.Errorf("CommentURL = %v, want %q", vars["CommentURL"], "https://github.com/org/repo/pull/99#discussion_r456")
	}
}

func TestExtractGitHubWorkItemNoCommentFields(t *testing.T) {
	eventData := &GitHubEventData{
		Event: "push",
	}

	vars := ExtractGitHubWorkItem(eventData, nil)
	if _, ok := vars["CommentBody"]; ok {
		t.Error("CommentBody should not be set for non-comment events")
	}
	if _, ok := vars["CommentURL"]; ok {
		t.Error("CommentURL should not be set for non-comment events")
	}
}

func TestParseGitHubWebhook_IssueCommentOnIssue_NoPullRequestAPIURL(t *testing.T) {
	payload := `{
		"action": "created",
		"sender": {"login": "testuser"},
		"repository": {"full_name": "org/repo", "name": "repo", "owner": {"login": "org"}},
		"issue": {
			"number": 10,
			"title": "Plain Issue",
			"body": "Issue body",
			"html_url": "https://github.com/org/repo/issues/10",
			"state": "open"
		},
		"comment": {"body": "hello"}
	}`

	got, err := ParseGitHubWebhook("issue_comment", []byte(payload))
	if err != nil {
		t.Fatalf("ParseGitHubWebhook() error = %v", err)
	}

	if got.PullRequestAPIURL != "" {
		t.Errorf("PullRequestAPIURL should be empty for plain issues, got %q", got.PullRequestAPIURL)
	}
}

func TestParseGitHubWebhook_HeadSHA(t *testing.T) {
	tests := []struct {
		name      string
		eventType string
		payload   string
		wantSHA   string
	}{
		{
			name:      "pull_request event extracts head SHA",
			eventType: "pull_request",
			payload: `{
				"action": "opened",
				"sender": {"login": "testuser"},
				"repository": {"full_name": "org/repo", "name": "repo", "owner": {"login": "org"}},
				"pull_request": {
					"number": 1,
					"title": "Test PR",
					"html_url": "https://github.com/org/repo/pull/1",
					"state": "open",
					"head": {"ref": "feature", "sha": "abc123def456"}
				}
			}`,
			wantSHA: "abc123def456",
		},
		{
			name:      "pull_request_review event extracts head SHA",
			eventType: "pull_request_review",
			payload: `{
				"action": "submitted",
				"sender": {"login": "reviewer"},
				"repository": {"full_name": "org/repo", "name": "repo", "owner": {"login": "org"}},
				"review": {"state": "approved"},
				"pull_request": {
					"number": 2,
					"title": "Review PR",
					"html_url": "https://github.com/org/repo/pull/2",
					"state": "open",
					"head": {"ref": "feature", "sha": "deadbeef0000"}
				}
			}`,
			wantSHA: "deadbeef0000",
		},
		{
			name:      "pull_request_review_comment event extracts head SHA",
			eventType: "pull_request_review_comment",
			payload: `{
				"action": "created",
				"sender": {"login": "reviewer"},
				"repository": {"full_name": "org/repo", "name": "repo", "owner": {"login": "org"}},
				"comment": {"body": "nit"},
				"pull_request": {
					"number": 3,
					"title": "Comment PR",
					"html_url": "https://github.com/org/repo/pull/3",
					"state": "open",
					"head": {"ref": "feature", "sha": "cafebabe1234"}
				}
			}`,
			wantSHA: "cafebabe1234",
		},
		{
			name:      "issues event has no head SHA",
			eventType: "issues",
			payload: `{
				"action": "opened",
				"sender": {"login": "testuser"},
				"repository": {"full_name": "org/repo", "name": "repo", "owner": {"login": "org"}},
				"issue": {
					"number": 5,
					"title": "Bug",
					"html_url": "https://github.com/org/repo/issues/5",
					"state": "open"
				}
			}`,
			wantSHA: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseGitHubWebhook(tt.eventType, []byte(tt.payload))
			if err != nil {
				t.Fatalf("ParseGitHubWebhook() error = %v", err)
			}
			if got.HeadSHA != tt.wantSHA {
				t.Errorf("HeadSHA = %q, want %q", got.HeadSHA, tt.wantSHA)
			}
		})
	}
}

func TestNeedsBranchEnrichment(t *testing.T) {
	tests := []struct {
		name      string
		eventData *GitHubEventData
		want      bool
	}{
		{
			name: "needs enrichment - PR comment with no branch",
			eventData: &GitHubEventData{
				PullRequestAPIURL: "https://api.github.com/repos/org/repo/pulls/42",
			},
			want: true,
		},
		{
			name: "no enrichment needed - branch already set",
			eventData: &GitHubEventData{
				Branch:            "feature-branch",
				PullRequestAPIURL: "https://api.github.com/repos/org/repo/pulls/42",
			},
			want: false,
		},
		{
			name: "no enrichment needed - plain issue comment",
			eventData: &GitHubEventData{
				PullRequestAPIURL: "",
			},
			want: false,
		},
		{
			name:      "no enrichment needed - empty event data",
			eventData: &GitHubEventData{},
			want:      false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := needsBranchEnrichment(tt.eventData)
			if got != tt.want {
				t.Errorf("needsBranchEnrichment() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestParseGitHubWebhook_CreateEvent_Tag(t *testing.T) {
	payload := `{
		"ref": "v1.2.3",
		"ref_type": "tag",
		"sender": {"login": "releaser"},
		"repository": {"full_name": "org/repo", "name": "repo", "owner": {"login": "org"}}
	}`

	eventData, err := ParseGitHubWebhook("create", []byte(payload))
	if err != nil {
		t.Fatalf("ParseGitHubWebhook() error = %v", err)
	}

	if eventData.Event != "create" {
		t.Errorf("Event = %v, want create", eventData.Event)
	}
	if eventData.Ref != "v1.2.3" {
		t.Errorf("Ref = %v, want v1.2.3", eventData.Ref)
	}
	if eventData.RefType != "tag" {
		t.Errorf("RefType = %v, want tag", eventData.RefType)
	}
	if eventData.Tag != "v1.2.3" {
		t.Errorf("Tag = %v, want v1.2.3", eventData.Tag)
	}
	if eventData.Branch != "" {
		t.Errorf("Branch = %v, want empty for tag creation", eventData.Branch)
	}
	if eventData.Sender != "releaser" {
		t.Errorf("Sender = %v, want releaser", eventData.Sender)
	}
	if eventData.Title != "Tag created: v1.2.3" {
		t.Errorf("Title = %v, want 'Tag created: v1.2.3'", eventData.Title)
	}
	if eventData.ID != "v1.2.3" {
		t.Errorf("ID = %v, want v1.2.3", eventData.ID)
	}
	if eventData.Repository != "org/repo" {
		t.Errorf("Repository = %v, want org/repo", eventData.Repository)
	}
}

func TestParseGitHubWebhook_CreateEvent_Branch(t *testing.T) {
	payload := `{
		"ref": "feature/new-thing",
		"ref_type": "branch",
		"sender": {"login": "developer"},
		"repository": {"full_name": "org/repo", "name": "repo", "owner": {"login": "org"}}
	}`

	eventData, err := ParseGitHubWebhook("create", []byte(payload))
	if err != nil {
		t.Fatalf("ParseGitHubWebhook() error = %v", err)
	}

	if eventData.RefType != "branch" {
		t.Errorf("RefType = %v, want branch", eventData.RefType)
	}
	if eventData.Branch != "feature/new-thing" {
		t.Errorf("Branch = %v, want feature/new-thing", eventData.Branch)
	}
	if eventData.Tag != "" {
		t.Errorf("Tag = %v, want empty for branch creation", eventData.Tag)
	}
	if eventData.Title != "Branch created: feature/new-thing" {
		t.Errorf("Title = %v, want 'Branch created: feature/new-thing'", eventData.Title)
	}
}

func TestParseGitHubWebhook_ReleaseEvent(t *testing.T) {
	payload := `{
		"action": "published",
		"sender": {"login": "releaser"},
		"release": {
			"id": 12345,
			"tag_name": "v2.0.0",
			"name": "Release v2.0.0",
			"body": "## What's Changed\n- Feature A\n- Feature B",
			"html_url": "https://github.com/org/repo/releases/tag/v2.0.0",
			"draft": false,
			"prerelease": false
		},
		"repository": {"full_name": "org/repo", "name": "repo", "owner": {"login": "org"}}
	}`

	eventData, err := ParseGitHubWebhook("release", []byte(payload))
	if err != nil {
		t.Fatalf("ParseGitHubWebhook() error = %v", err)
	}

	if eventData.Event != "release" {
		t.Errorf("Event = %v, want release", eventData.Event)
	}
	if eventData.Action != "published" {
		t.Errorf("Action = %v, want published", eventData.Action)
	}
	if eventData.Tag != "v2.0.0" {
		t.Errorf("Tag = %v, want v2.0.0", eventData.Tag)
	}
	if eventData.Title != "Release v2.0.0" {
		t.Errorf("Title = %v, want 'Release v2.0.0'", eventData.Title)
	}
	if eventData.Body != "## What's Changed\n- Feature A\n- Feature B" {
		t.Errorf("Body = %v, want release body", eventData.Body)
	}
	if eventData.URL != "https://github.com/org/repo/releases/tag/v2.0.0" {
		t.Errorf("URL = %v, want release HTML URL", eventData.URL)
	}
	if eventData.ID != "12345" {
		t.Errorf("ID = %v, want 12345", eventData.ID)
	}
	if eventData.Sender != "releaser" {
		t.Errorf("Sender = %v, want releaser", eventData.Sender)
	}
	if eventData.Repository != "org/repo" {
		t.Errorf("Repository = %v, want org/repo", eventData.Repository)
	}
}

func TestMatchesGitHubEvent_CreateTagEvent(t *testing.T) {
	spawner := &kelos.GitHubWebhook{
		Events: []string{"create"},
		Filters: []kelos.GitHubWebhookFilter{
			{
				Event: "create",
				Tag:   "v*",
			},
		},
	}

	tests := []struct {
		name    string
		payload string
		want    bool
	}{
		{
			name: "matching tag pattern",
			payload: `{
				"ref": "v1.0.0",
				"ref_type": "tag",
				"sender": {"login": "user"},
				"repository": {"full_name": "org/repo", "name": "repo", "owner": {"login": "org"}}
			}`,
			want: true,
		},
		{
			name: "non-matching tag pattern",
			payload: `{
				"ref": "release-1.0",
				"ref_type": "tag",
				"sender": {"login": "user"},
				"repository": {"full_name": "org/repo", "name": "repo", "owner": {"login": "org"}}
			}`,
			want: false,
		},
		{
			name: "branch creation does not match tag filter",
			payload: `{
				"ref": "v1-branch",
				"ref_type": "branch",
				"sender": {"login": "user"},
				"repository": {"full_name": "org/repo", "name": "repo", "owner": {"login": "org"}}
			}`,
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseAndMatch(t, spawner, "create", []byte(tt.payload))
			if err != nil {
				t.Errorf("MatchesGitHubEvent() error = %v", err)
				return
			}
			if got != tt.want {
				t.Errorf("MatchesGitHubEvent() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestMatchesGitHubEvent_CreateBranchEvent(t *testing.T) {
	spawner := &kelos.GitHubWebhook{
		Events: []string{"create"},
		Filters: []kelos.GitHubWebhookFilter{
			{
				Event:  "create",
				Branch: "feature/*",
			},
		},
	}

	tests := []struct {
		name    string
		payload string
		want    bool
	}{
		{
			name: "matching branch pattern",
			payload: `{
				"ref": "feature/new-thing",
				"ref_type": "branch",
				"sender": {"login": "user"},
				"repository": {"full_name": "org/repo", "name": "repo", "owner": {"login": "org"}}
			}`,
			want: true,
		},
		{
			name: "non-matching branch pattern",
			payload: `{
				"ref": "bugfix/thing",
				"ref_type": "branch",
				"sender": {"login": "user"},
				"repository": {"full_name": "org/repo", "name": "repo", "owner": {"login": "org"}}
			}`,
			want: false,
		},
		{
			name: "tag creation does not match branch filter",
			payload: `{
				"ref": "feature/v1",
				"ref_type": "tag",
				"sender": {"login": "user"},
				"repository": {"full_name": "org/repo", "name": "repo", "owner": {"login": "org"}}
			}`,
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseAndMatch(t, spawner, "create", []byte(tt.payload))
			if err != nil {
				t.Errorf("MatchesGitHubEvent() error = %v", err)
				return
			}
			if got != tt.want {
				t.Errorf("MatchesGitHubEvent() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestMatchesGitHubEvent_MalformedGlobPattern(t *testing.T) {
	tests := []struct {
		name    string
		spawner *kelos.GitHubWebhook
		event   string
		payload string
	}{
		{
			name: "malformed tag pattern rejects event",
			spawner: &kelos.GitHubWebhook{
				Events: []string{"create"},
				Filters: []kelos.GitHubWebhookFilter{
					{
						Event: "create",
						Tag:   "[invalid",
					},
				},
			},
			event: "create",
			payload: `{
				"ref": "v1.0.0",
				"ref_type": "tag",
				"sender": {"login": "user"},
				"repository": {"full_name": "org/repo", "name": "repo", "owner": {"login": "org"}}
			}`,
		},
		{
			name: "malformed branch pattern rejects event",
			spawner: &kelos.GitHubWebhook{
				Events: []string{"push"},
				Filters: []kelos.GitHubWebhookFilter{
					{
						Event:  "push",
						Branch: "[invalid",
					},
				},
			},
			event: "push",
			payload: `{
				"ref": "refs/heads/main",
				"sender": {"login": "user"},
				"head_commit": {"id": "abc123"}
			}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseAndMatch(t, tt.spawner, tt.event, []byte(tt.payload))
			if err != nil {
				t.Errorf("MatchesGitHubEvent() error = %v", err)
				return
			}
			if got {
				t.Errorf("MatchesGitHubEvent() = true, want false for malformed glob pattern")
			}
		})
	}
}

func TestMatchesGitHubEvent_ReleaseEvent(t *testing.T) {
	spawner := &kelos.GitHubWebhook{
		Events: []string{"release"},
		Filters: []kelos.GitHubWebhookFilter{
			{
				Event:  "release",
				Action: "published",
				Tag:    "v*",
			},
		},
	}

	tests := []struct {
		name    string
		payload string
		want    bool
	}{
		{
			name: "published release with matching tag",
			payload: `{
				"action": "published",
				"sender": {"login": "user"},
				"release": {"id": 1, "tag_name": "v1.0.0", "name": "v1.0.0", "html_url": "https://github.com/org/repo/releases/tag/v1.0.0"},
				"repository": {"full_name": "org/repo", "name": "repo", "owner": {"login": "org"}}
			}`,
			want: true,
		},
		{
			name: "created release does not match published filter",
			payload: `{
				"action": "created",
				"sender": {"login": "user"},
				"release": {"id": 2, "tag_name": "v2.0.0", "name": "v2.0.0", "html_url": "https://github.com/org/repo/releases/tag/v2.0.0"},
				"repository": {"full_name": "org/repo", "name": "repo", "owner": {"login": "org"}}
			}`,
			want: false,
		},
		{
			name: "published release with non-matching tag",
			payload: `{
				"action": "published",
				"sender": {"login": "user"},
				"release": {"id": 3, "tag_name": "release-1.0", "name": "release-1.0", "html_url": "https://github.com/org/repo/releases/tag/release-1.0"},
				"repository": {"full_name": "org/repo", "name": "repo", "owner": {"login": "org"}}
			}`,
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseAndMatch(t, spawner, "release", []byte(tt.payload))
			if err != nil {
				t.Errorf("MatchesGitHubEvent() error = %v", err)
				return
			}
			if got != tt.want {
				t.Errorf("MatchesGitHubEvent() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestMatchesGitHubEvent_ReleaseNoFilter(t *testing.T) {
	// When no filters are set, all release events should match
	spawner := &kelos.GitHubWebhook{
		Events: []string{"release"},
	}

	payload := `{
		"action": "published",
		"sender": {"login": "user"},
		"release": {"id": 1, "tag_name": "v1.0.0", "name": "v1.0.0", "html_url": "https://github.com/org/repo/releases/tag/v1.0.0"},
		"repository": {"full_name": "org/repo", "name": "repo", "owner": {"login": "org"}}
	}`

	got, err := parseAndMatch(t, spawner, "release", []byte(payload))
	if err != nil {
		t.Fatalf("MatchesGitHubEvent() error = %v", err)
	}
	if !got {
		t.Error("Expected release event to match when no filters are set")
	}
}

func TestExtractGitHubWorkItem_CreateTagEvent(t *testing.T) {
	eventData := &GitHubEventData{
		Event:           "create",
		Sender:          "releaser",
		Ref:             "v1.0.0",
		RefType:         "tag",
		Tag:             "v1.0.0",
		ID:              "v1.0.0",
		Title:           "Tag created: v1.0.0",
		Repository:      "org/repo",
		RepositoryOwner: "org",
		RepositoryName:  "repo",
	}

	vars := ExtractGitHubWorkItem(eventData, nil)

	if vars["Tag"] != "v1.0.0" {
		t.Errorf("Tag = %v, want v1.0.0", vars["Tag"])
	}
	if vars["RefType"] != "tag" {
		t.Errorf("RefType = %v, want tag", vars["RefType"])
	}
	if vars["Ref"] != "v1.0.0" {
		t.Errorf("Ref = %v, want v1.0.0", vars["Ref"])
	}
	if vars["Event"] != "create" {
		t.Errorf("Event = %v, want create", vars["Event"])
	}
}

func TestExtractGitHubWorkItem_ReleaseEvent(t *testing.T) {
	eventData := &GitHubEventData{
		Event:           "release",
		Action:          "published",
		Sender:          "releaser",
		Tag:             "v2.0.0",
		ID:              "12345",
		Title:           "Release v2.0.0",
		Body:            "Release notes here",
		URL:             "https://github.com/org/repo/releases/tag/v2.0.0",
		Repository:      "org/repo",
		RepositoryOwner: "org",
		RepositoryName:  "repo",
	}

	vars := ExtractGitHubWorkItem(eventData, nil)

	if vars["Tag"] != "v2.0.0" {
		t.Errorf("Tag = %v, want v2.0.0", vars["Tag"])
	}
	if vars["Action"] != "published" {
		t.Errorf("Action = %v, want published", vars["Action"])
	}
	if vars["Body"] != "Release notes here" {
		t.Errorf("Body = %v, want 'Release notes here'", vars["Body"])
	}
	if vars["URL"] != "https://github.com/org/repo/releases/tag/v2.0.0" {
		t.Errorf("URL = %v, want release URL", vars["URL"])
	}
}

// checkRunPayload builds a check_run webhook payload for the given check name
// and conclusion, associated with PR #7 on branch "feature-branch".
func checkRunPayload(name, conclusion string) string {
	return fmt.Sprintf(`{
		"action":"completed",
		"sender":{"login":"github-actions[bot]"},
		"repository":{"full_name":"org/repo","name":"repo","owner":{"login":"org"}},
		"check_run":{
			"id":9876,
			"name":%q,
			"head_sha":"abc123def456",
			"html_url":"https://github.com/org/repo/runs/9876",
			"status":"completed",
			"conclusion":%q,
			"app":{"name":"GitHub Actions"},
			"pull_requests":[{"number":7,"head":{"ref":"feature-branch"}}]
		}
	}`, name, conclusion)
}

func TestMatchesGitHubEvent_CheckRunConclusionAndName(t *testing.T) {
	spawner := &kelos.GitHubWebhook{
		Events: []string{"check_run"},
		Filters: []kelos.GitHubWebhookFilter{
			{
				Event:      "check_run",
				Action:     "completed",
				Conclusion: "failure",
				CheckName:  "lint*",
			},
		},
	}

	tests := []struct {
		name       string
		checkName  string
		conclusion string
		want       bool
	}{
		{
			name:       "failing lint check matches (happy path)",
			checkName:  "lint",
			conclusion: "failure",
			want:       true,
		},
		{
			name:       "failing lint check with glob suffix matches",
			checkName:  "lint-go",
			conclusion: "failure",
			want:       true,
		},
		{
			name:       "successful lint check rejected by conclusion",
			checkName:  "lint",
			conclusion: "success",
			want:       false,
		},
		{
			name:       "failing check with non-matching name rejected",
			checkName:  "unit-tests",
			conclusion: "failure",
			want:       false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			payload := []byte(checkRunPayload(tt.checkName, tt.conclusion))
			got, err := parseAndMatch(t, spawner, "check_run", payload)
			if err != nil {
				t.Fatalf("MatchesGitHubEvent() error = %v", err)
			}
			if got != tt.want {
				t.Errorf("MatchesGitHubEvent() = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestMatchesGitHubEvent_CheckRunEventTypeNotAllowed verifies that a check_run
// event is rejected when the spawner does not list "check_run" in its events.
func TestMatchesGitHubEvent_CheckRunEventTypeNotAllowed(t *testing.T) {
	spawner := &kelos.GitHubWebhook{
		Events: []string{"pull_request"},
	}

	got, err := parseAndMatch(t, spawner, "check_run", []byte(checkRunPayload("lint", "failure")))
	if err != nil {
		t.Fatalf("MatchesGitHubEvent() error = %v", err)
	}
	if got {
		t.Errorf("MatchesGitHubEvent() = true, want false for unlisted event type")
	}
}

func TestParseGitHubWebhook_CheckRunEvent(t *testing.T) {
	eventData, err := ParseGitHubWebhook("check_run", []byte(checkRunPayload("lint", "failure")))
	if err != nil {
		t.Fatalf("ParseGitHubWebhook() error = %v", err)
	}

	if eventData.Repository != "org/repo" {
		t.Errorf("Repository = %q, want org/repo", eventData.Repository)
	}
	if eventData.Sender != "github-actions[bot]" {
		t.Errorf("Sender = %q, want github-actions[bot]", eventData.Sender)
	}
	if eventData.Title != "lint" {
		t.Errorf("Title = %q, want lint", eventData.Title)
	}
	if eventData.HeadSHA != "abc123def456" {
		t.Errorf("HeadSHA = %q, want abc123def456", eventData.HeadSHA)
	}
	if eventData.Branch != "feature-branch" {
		t.Errorf("Branch = %q, want feature-branch", eventData.Branch)
	}
	if eventData.Number != 7 {
		t.Errorf("Number = %d, want 7", eventData.Number)
	}
	if eventData.URL != "https://github.com/org/repo/runs/9876" {
		t.Errorf("URL = %q, want run URL", eventData.URL)
	}
}

func TestExtractGitHubWorkItem_CheckRunEvent(t *testing.T) {
	eventData, err := ParseGitHubWebhook("check_run", []byte(checkRunPayload("unit-tests", "failure")))
	if err != nil {
		t.Fatalf("ParseGitHubWebhook() error = %v", err)
	}

	vars := ExtractGitHubWorkItem(eventData, nil)

	cases := map[string]interface{}{
		"CheckName":   "unit-tests",
		"Conclusion":  "failure",
		"CheckRunURL": "https://github.com/org/repo/runs/9876",
		"HeadSHA":     "abc123def456",
		"CheckApp":    "GitHub Actions",
		"Branch":      "feature-branch",
		"Number":      7,
	}
	for key, want := range cases {
		if vars[key] != want {
			t.Errorf("vars[%q] = %v, want %v", key, vars[key], want)
		}
	}
}

// TestExtractGitHubWorkItem_CheckRunEventWithoutPR verifies that a check_run
// event not associated with a pull request (e.g. a check on a push to a branch)
// omits the Branch and Number template variables. Templates that must handle
// these events therefore have to reference those keys defensively (via `index`
// / `if index`) rather than with `{{.Branch}}`, which would fail under
// missingkey=error.
func TestExtractGitHubWorkItem_CheckRunEventWithoutPR(t *testing.T) {
	payload := `{
		"action":"completed",
		"sender":{"login":"github-actions[bot]"},
		"repository":{"full_name":"org/repo","name":"repo","owner":{"login":"org"}},
		"check_run":{
			"id":9876,
			"name":"lint",
			"head_sha":"abc123def456",
			"html_url":"https://github.com/org/repo/runs/9876",
			"status":"completed",
			"conclusion":"failure",
			"app":{"name":"GitHub Actions"},
			"pull_requests":[]
		}
	}`
	eventData, err := ParseGitHubWebhook("check_run", []byte(payload))
	if err != nil {
		t.Fatalf("ParseGitHubWebhook() error = %v", err)
	}

	vars := ExtractGitHubWorkItem(eventData, nil)

	if _, ok := vars["Branch"]; ok {
		t.Errorf("Branch should be omitted for a check_run without a linked PR, got %v", vars["Branch"])
	}
	if _, ok := vars["Number"]; ok {
		t.Errorf("Number should be omitted for a check_run without a linked PR, got %v", vars["Number"])
	}
	// CI-specific fields that do not depend on a PR must still be present.
	if vars["CheckName"] != "lint" || vars["HeadSHA"] != "abc123def456" {
		t.Errorf("expected CheckName/HeadSHA to be populated, got CheckName=%v HeadSHA=%v", vars["CheckName"], vars["HeadSHA"])
	}
}

func TestMatchesGitHubEvent_RequestedReviewer(t *testing.T) {
	tests := []struct {
		name      string
		eventType string
		payload   string
		wantMatch bool
	}{
		{
			name:      "requested reviewer differs from sender and PR author",
			eventType: "pull_request",
			payload:   `{"action":"review_requested","sender":{"login":"sender"},"pull_request":{"user":{"login":"author"}},"requested_reviewer":{"login":"gunju-kim"}}`,
			wantMatch: true,
		},
		{
			name:      "sender PR author and existing reviewers do not match",
			eventType: "pull_request",
			payload:   `{"action":"review_requested","sender":{"login":"gunju-kim"},"pull_request":{"user":{"login":"gunju-kim"},"requested_reviewers":[{"login":"gunju-kim"}]},"requested_reviewer":{"login":"someone-else"}}`,
		},
		{
			name:      "case must match",
			eventType: "pull_request",
			payload:   `{"action":"review_requested","requested_reviewer":{"login":"Gunju-Kim"}}`,
		},
		{
			name:      "login must match exactly",
			eventType: "pull_request",
			payload:   `{"action":"review_requested","requested_reviewer":{"login":"gunju-kim-bot"}}`,
		},
		{
			name:      "team review request does not match",
			eventType: "pull_request",
			payload:   `{"action":"review_requested","requested_team":{"name":"gunju-kim","slug":"gunju-kim"}}`,
		},
		{
			name:      "missing requested reviewer does not match",
			eventType: "pull_request",
			payload:   `{"action":"opened","sender":{"login":"gunju-kim"}}`,
		},
		{
			name:      "null requested reviewer does not match",
			eventType: "pull_request",
			payload:   `{"action":"review_requested","requested_reviewer":null}`,
		},
		{
			name:      "missing login does not match",
			eventType: "pull_request",
			payload:   `{"action":"review_requested","requested_reviewer":{}}`,
		},
		{
			name:      "empty login does not match",
			eventType: "pull_request",
			payload:   `{"action":"review_requested","requested_reviewer":{"login":""}}`,
		},
		{
			name:      "criterion also matches a removed review request",
			eventType: "pull_request",
			payload:   `{"action":"review_request_removed","requested_reviewer":{"login":"gunju-kim"}}`,
			wantMatch: true,
		},
		{
			name:      "pull request target extracts requested reviewer",
			eventType: "pull_request_target",
			payload:   `{"action":"review_requested","requested_reviewer":{"login":"gunju-kim"}}`,
			wantMatch: true,
		},
		{
			name:      "pull request target without requested reviewer does not match",
			eventType: "pull_request_target",
			payload:   `{"action":"review_requested","requested_team":{"slug":"gunju-kim"}}`,
		},
		{
			name:      "unrelated event does not match",
			eventType: "push",
			payload:   `{"ref":"refs/heads/main","sender":{"login":"gunju-kim"}}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, mode := range []string{"filters", "excludeFilters"} {
				t.Run(mode, func(t *testing.T) {
					spawner := &kelos.GitHubWebhook{Events: []string{tt.eventType}}
					want := tt.wantMatch
					if mode == "filters" {
						spawner.Filters = []kelos.GitHubWebhookFilter{{Event: tt.eventType, RequestedReviewer: "gunju-kim"}}
					} else {
						spawner.ExcludeFilters = []kelos.GitHubWebhookFilter{{RequestedReviewer: "gunju-kim"}}
						want = !want
					}
					got, err := parseAndMatch(t, spawner, tt.eventType, []byte(tt.payload))
					if err != nil {
						t.Fatalf("MatchesGitHubEvent() error = %v", err)
					}
					if got != want {
						t.Errorf("MatchesGitHubEvent() = %v, want %v", got, want)
					}
				})
			}
		})
	}
}

func TestMatchesGitHubEvent_RequestedTeam(t *testing.T) {
	const team = "platform-reviewers"
	for _, event := range []string{"pull_request", "pull_request_target"} {
		accept := &kelos.GitHubWebhook{
			Events:  []string{event},
			Filters: []kelos.GitHubWebhookFilter{{Event: event, Action: "review_requested", RequestedTeam: team}},
		}
		exclude := &kelos.GitHubWebhook{
			Events:         []string{event},
			ExcludeFilters: []kelos.GitHubWebhookFilter{{RequestedTeam: team}},
		}
		for _, tt := range []struct {
			name         string
			payload      string
			wantAccepted bool
			wantExcluded bool
		}{
			{"matching slug", `{"action":"review_requested","requested_team":{"name":"Platform Reviewers","slug":"platform-reviewers"}}`, true, true},
			{"removed request", `{"action":"review_request_removed","requested_team":{"slug":"platform-reviewers"}}`, false, true},
			{"different slug", `{"action":"review_requested","requested_team":{"name":"platform-reviewers","slug":"platform-reviewers-bot"}}`, false, false},
			{"different case", `{"action":"review_requested","requested_team":{"slug":"Platform-Reviewers"}}`, false, false},
			{"individual request with team pending", `{"action":"review_requested","requested_reviewer":{"login":"platform-reviewers"},"pull_request":{"requested_teams":[{"slug":"platform-reviewers"}]}}`, false, false},
			{"missing slug", `{"action":"review_requested","requested_team":{"name":"platform-reviewers"}}`, false, false},
		} {
			t.Run(event+"/"+tt.name, func(t *testing.T) {
				got, err := parseAndMatch(t, accept, event, []byte(tt.payload))
				if err != nil || got != tt.wantAccepted {
					t.Errorf("accepting filter matched = %v, want %v, err = %v", got, tt.wantAccepted, err)
				}
				got, err = parseAndMatch(t, exclude, event, []byte(tt.payload))
				if err != nil || got != !tt.wantExcluded {
					t.Errorf("unscoped exclusion allowed event = %v, want %v, err = %v", got, !tt.wantExcluded, err)
				}
			})
		}
	}
}

func TestMatchesGitHubEvent_RequestedReviewerWithAction(t *testing.T) {
	spawner := &kelos.GitHubWebhook{
		Events: []string{"pull_request"},
		Filters: []kelos.GitHubWebhookFilter{{
			Event:             "pull_request",
			Action:            "review_requested",
			RequestedReviewer: "gunju-kim",
		}},
	}
	for _, tt := range []struct {
		action   string
		reviewer string
		want     bool
	}{
		{"review_requested", "gunju-kim", true},
		{"review_requested", "someone-else", false},
		{"review_request_removed", "gunju-kim", false},
	} {
		t.Run(tt.action+"/"+tt.reviewer, func(t *testing.T) {
			payload := fmt.Sprintf(`{"action":%q,"requested_reviewer":{"login":%q}}`, tt.action, tt.reviewer)
			got, err := parseAndMatch(t, spawner, "pull_request", []byte(payload))
			if err != nil {
				t.Fatalf("MatchesGitHubEvent() error = %v", err)
			}
			if got != tt.want {
				t.Errorf("MatchesGitHubEvent() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestMatchesGitHubEvent_PullRequestAuthorFilter(t *testing.T) {
	// The positive criterion, used on an accepting filter.
	spawner := &kelos.GitHubWebhook{
		Events: []string{"pull_request", "push"},
		Filters: []kelos.GitHubWebhookFilter{
			{
				Event:             "pull_request",
				PullRequestAuthor: "release-bot",
			},
		},
	}

	tests := []struct {
		name      string
		eventType string
		payload   string
		want      bool
	}{
		{
			name:      "matching PR author is accepted",
			eventType: "pull_request",
			payload:   `{"action":"opened","sender":{"login":"human"},"pull_request":{"number":1,"user":{"login":"release-bot"}}}`,
			want:      true,
		},
		{
			name:      "different PR author is not accepted",
			eventType: "pull_request",
			payload:   `{"action":"opened","sender":{"login":"release-bot"},"pull_request":{"number":1,"user":{"login":"human"}}}`,
			want:      false,
		},
		{
			name:      "event with no PR author does not match the criterion",
			eventType: "push",
			payload:   `{"ref":"refs/heads/main","sender":{"login":"release-bot"},"head_commit":{"id":"abc"}}`,
			want:      false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseAndMatch(t, spawner, tt.eventType, []byte(tt.payload))
			if err != nil {
				t.Fatalf("MatchesGitHubEvent() error = %v", err)
			}
			if got != tt.want {
				t.Errorf("MatchesGitHubEvent() = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestMatchesGitHubEvent_ExcludeFiltersHumanActionOnBotPR is the regression
// case: a human takes a bot-authored PR out of draft. excludeAuthors matches
// only the sender, so it admits the event; an excludeFilters rule keyed on
// pullRequestAuthor rejects it.
func TestMatchesGitHubEvent_ExcludeFiltersHumanActionOnBotPR(t *testing.T) {
	payload := []byte(`{
		"action":"ready_for_review",
		"sender":{"login":"knechtionscoding"},
		"pull_request":{"number":37938,"user":{"login":"anomalogravity[bot]"}}
	}`)

	// Documents the pre-existing behavior the exclusion rule exists to fix.
	senderOnly := &kelos.GitHubWebhook{
		Events:         []string{"pull_request"},
		ExcludeAuthors: []string{"anomalogravity[bot]"},
	}
	got, err := parseAndMatch(t, senderOnly, "pull_request", payload)
	if err != nil {
		t.Fatalf("MatchesGitHubEvent() error = %v", err)
	}
	if !got {
		t.Error("Expected excludeAuthors alone to admit a human-sent event on a bot-authored PR")
	}

	withExcludeFilter := &kelos.GitHubWebhook{
		Events:         []string{"pull_request"},
		ExcludeAuthors: []string{"anomalogravity[bot]"},
		ExcludeFilters: []kelos.GitHubWebhookFilter{
			{PullRequestAuthor: "anomalogravity[bot]"},
		},
	}
	got, err = parseAndMatch(t, withExcludeFilter, "pull_request", payload)
	if err != nil {
		t.Fatalf("MatchesGitHubEvent() error = %v", err)
	}
	if got {
		t.Error("Expected an excludeFilters pullRequestAuthor rule to reject the event")
	}
}

func TestMatchesGitHubEvent_ExcludeFiltersOverrideAcceptingFilters(t *testing.T) {
	// An exclusion wins over any accepting filter that would have matched,
	// including one keyed on the sender.
	spawner := &kelos.GitHubWebhook{
		Events: []string{"pull_request"},
		Filters: []kelos.GitHubWebhookFilter{
			{Event: "pull_request", Author: "human-user"},
			{Event: "pull_request", Action: "ready_for_review"},
		},
		ExcludeFilters: []kelos.GitHubWebhookFilter{
			{PullRequestAuthor: "bot-user"},
		},
	}

	payload := []byte(`{"action":"ready_for_review","sender":{"login":"human-user"},
		"pull_request":{"number":1,"user":{"login":"bot-user"}}}`)
	got, err := parseAndMatch(t, spawner, "pull_request", payload)
	if err != nil {
		t.Fatalf("MatchesGitHubEvent() error = %v", err)
	}
	if got {
		t.Error("Expected an exclusion rule to reject the event despite two matching accepting filters")
	}
}

func TestMatchesGitHubEvent_ExcludeFiltersConditionsAreANDed(t *testing.T) {
	// Criteria within one rule are ANDed: the rule excludes only a bot-authored
	// PR going out of draft, not every bot-authored PR event.
	spawner := &kelos.GitHubWebhook{
		Events: []string{"pull_request"},
		ExcludeFilters: []kelos.GitHubWebhookFilter{
			{Action: "ready_for_review", PullRequestAuthor: "bot-user"},
		},
	}

	tests := []struct {
		name    string
		payload string
		want    bool
	}{
		{
			name: "both conditions hold, so the event is excluded",
			payload: `{"action":"ready_for_review","sender":{"login":"human"},
				"pull_request":{"number":1,"user":{"login":"bot-user"}}}`,
			want: false,
		},
		{
			name: "only the author matches, so the rule does not apply",
			payload: `{"action":"opened","sender":{"login":"human"},
				"pull_request":{"number":1,"user":{"login":"bot-user"}}}`,
			want: true,
		},
		{
			name: "only the action matches, so the rule does not apply",
			payload: `{"action":"ready_for_review","sender":{"login":"human"},
				"pull_request":{"number":1,"user":{"login":"human"}}}`,
			want: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseAndMatch(t, spawner, "pull_request", []byte(tt.payload))
			if err != nil {
				t.Fatalf("MatchesGitHubEvent() error = %v", err)
			}
			if got != tt.want {
				t.Errorf("MatchesGitHubEvent() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestMatchesGitHubEvent_ExcludeFiltersAnyRuleRejects(t *testing.T) {
	// OR semantics across rules: either rule is enough to reject.
	spawner := &kelos.GitHubWebhook{
		Events: []string{"pull_request"},
		ExcludeFilters: []kelos.GitHubWebhookFilter{
			{PullRequestAuthor: "bot-one"},
			{PullRequestAuthor: "bot-two"},
		},
	}

	for _, author := range []string{"bot-one", "bot-two"} {
		payload := []byte(`{"action":"opened","sender":{"login":"human"},
			"pull_request":{"number":1,"user":{"login":"` + author + `"}}}`)
		got, err := parseAndMatch(t, spawner, "pull_request", payload)
		if err != nil {
			t.Fatalf("MatchesGitHubEvent() error = %v", err)
		}
		if got {
			t.Errorf("Expected PR authored by %s to be excluded", author)
		}
	}
}

// TestMatchesGitHubEvent_ExcludeFiltersUnscopedAppliesAcrossEvents covers a rule
// that omits event, which accepting filters may not do. It applies to every
// subscribed event that carries the criterion, and leaves the rest matching.
func TestMatchesGitHubEvent_ExcludeFiltersUnscopedAppliesAcrossEvents(t *testing.T) {
	events := []string{
		"pull_request", "pull_request_target", "pull_request_review",
		"pull_request_review_comment", "pull_request_review_thread",
		"issue_comment", "issues", "push", "check_run",
	}
	spawner := &kelos.GitHubWebhook{
		Events: events,
		ExcludeFilters: []kelos.GitHubWebhookFilter{
			{PullRequestAuthor: "bot-user"},
		},
	}

	tests := []struct {
		name      string
		eventType string
		payload   string
		want      bool
	}{
		{
			name:      "pull_request is excluded",
			eventType: "pull_request",
			payload:   `{"action":"opened","sender":{"login":"human"},"pull_request":{"number":1,"user":{"login":"bot-user"}}}`,
			want:      false,
		},
		{
			name:      "pull_request_target is excluded",
			eventType: "pull_request_target",
			payload:   `{"action":"opened","sender":{"login":"human"},"pull_request":{"number":1,"user":{"login":"bot-user"}}}`,
			want:      false,
		},
		{
			name:      "pull_request_review is excluded",
			eventType: "pull_request_review",
			payload:   `{"action":"submitted","sender":{"login":"human"},"pull_request":{"number":1,"user":{"login":"bot-user"}},"review":{"body":"lgtm"}}`,
			want:      false,
		},
		{
			name:      "pull_request_review_comment is excluded",
			eventType: "pull_request_review_comment",
			payload:   `{"action":"created","sender":{"login":"human"},"pull_request":{"number":1,"user":{"login":"bot-user"}},"comment":{"body":"nit"}}`,
			want:      false,
		},
		{
			name:      "pull_request_review_thread is excluded",
			eventType: "pull_request_review_thread",
			payload:   `{"action":"resolved","sender":{"login":"human"},"pull_request":{"number":1,"user":{"login":"bot-user"}}}`,
			want:      false,
		},
		{
			name:      "issue_comment on a bot-authored PR is excluded",
			eventType: "issue_comment",
			payload: `{"action":"created","sender":{"login":"human"},
				"issue":{"number":1,"pull_request":{"url":"https://api.github.com/repos/o/r/pulls/1"},"user":{"login":"bot-user"}},
				"comment":{"body":"/gravity approve"}}`,
			want: false,
		},
		{
			name:      "issue_comment on a bot-authored plain issue still matches",
			eventType: "issue_comment",
			payload: `{"action":"created","sender":{"login":"human"},
				"issue":{"number":1,"user":{"login":"bot-user"}},
				"comment":{"body":"/gravity approve"}}`,
			want: true,
		},
		{
			name:      "issues carries no PR author and still matches",
			eventType: "issues",
			payload:   `{"action":"opened","sender":{"login":"human"},"issue":{"number":1,"user":{"login":"bot-user"}}}`,
			want:      true,
		},
		{
			name:      "push carries no PR author and still matches",
			eventType: "push",
			payload:   `{"ref":"refs/heads/main","sender":{"login":"human"},"head_commit":{"id":"abc"}}`,
			want:      true,
		},
		{
			// GitHub's check_run.pull_requests entries carry no user, which the
			// godoc, the reference table, and example 17 all state. Pin it.
			name:      "check_run carries no PR author and still matches",
			eventType: "check_run",
			payload: `{"action":"completed","sender":{"login":"human"},
				"check_run":{"id":1,"name":"build","conclusion":"failure","head_sha":"abc",
				"pull_requests":[{"number":7,"head":{"ref":"topic"},"base":{"ref":"main"}}]}}`,
			want: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseAndMatch(t, spawner, tt.eventType, []byte(tt.payload))
			if err != nil {
				t.Fatalf("MatchesGitHubEvent() error = %v", err)
			}
			if got != tt.want {
				t.Errorf("MatchesGitHubEvent() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestMatchesGitHubEvent_ExcludeFiltersScopedToEvent(t *testing.T) {
	// A rule that does set event applies only to that event type.
	spawner := &kelos.GitHubWebhook{
		Events: []string{"pull_request", "pull_request_review"},
		ExcludeFilters: []kelos.GitHubWebhookFilter{
			{Event: "pull_request", PullRequestAuthor: "bot-user"},
		},
	}

	got, err := parseAndMatch(t, spawner, "pull_request",
		[]byte(`{"action":"opened","sender":{"login":"human"},"pull_request":{"number":1,"user":{"login":"bot-user"}}}`))
	if err != nil {
		t.Fatalf("MatchesGitHubEvent() error = %v", err)
	}
	if got {
		t.Error("Expected the scoped rule to exclude its own event type")
	}

	got, err = parseAndMatch(t, spawner, "pull_request_review",
		[]byte(`{"action":"submitted","sender":{"login":"human"},"pull_request":{"number":1,"user":{"login":"bot-user"}},"review":{"body":"lgtm"}}`))
	if err != nil {
		t.Fatalf("MatchesGitHubEvent() error = %v", err)
	}
	if !got {
		t.Error("Expected the scoped rule not to exclude a different event type")
	}
}

// TestMatchesGitHubEvent_ExcludeFiltersSenderIndependence confirms the two
// exclusion mechanisms match different subjects and neither subsumes the other.
func TestMatchesGitHubEvent_ExcludeFiltersSenderIndependence(t *testing.T) {
	// Bot sender, human-authored PR: excludeAuthors rejects, the rule does not.
	payload := []byte(`{"action":"created","sender":{"login":"bot-user"},
		"issue":{"number":1,"pull_request":{"url":"https://api.github.com/repos/o/r/pulls/1"},"user":{"login":"human"}},
		"comment":{"body":"assessment"}}`)

	ruleOnly := &kelos.GitHubWebhook{
		Events:         []string{"issue_comment"},
		ExcludeFilters: []kelos.GitHubWebhookFilter{{PullRequestAuthor: "bot-user"}},
	}
	got, err := parseAndMatch(t, ruleOnly, "issue_comment", payload)
	if err != nil {
		t.Fatalf("MatchesGitHubEvent() error = %v", err)
	}
	if !got {
		t.Error("Expected a pullRequestAuthor rule not to exclude a bot-sent event on a human-authored PR")
	}

	senders := &kelos.GitHubWebhook{
		Events:         []string{"issue_comment"},
		ExcludeAuthors: []string{"bot-user"},
	}
	got, err = parseAndMatch(t, senders, "issue_comment", payload)
	if err != nil {
		t.Fatalf("MatchesGitHubEvent() error = %v", err)
	}
	if got {
		t.Error("Expected excludeAuthors to exclude a bot-sent event")
	}
}

// TestGitHubWebhookNeedsChangedFiles_ExcludedEventSkipsFetch pins that an
// excluded event does not trigger the changed-files GitHub API fetch.
func TestGitHubWebhookNeedsChangedFiles_ExcludedEventSkipsFetch(t *testing.T) {
	spawner := &kelos.GitHubWebhook{
		Events: []string{"pull_request"},
		Filters: []kelos.GitHubWebhookFilter{
			{
				Event:        "pull_request",
				FilePatterns: &kelos.FilePatterns{Include: []string{"**/*.go"}},
			},
		},
	}
	payload := []byte(`{"action":"opened","sender":{"login":"human"},"pull_request":{"number":1,"user":{"login":"bot-user"}}}`)
	eventData, err := ParseGitHubWebhook("pull_request", payload)
	if err != nil {
		t.Fatalf("ParseGitHubWebhook() error = %v", err)
	}

	if !githubWebhookNeedsChangedFiles(spawner, "pull_request", eventData) {
		t.Fatal("expected a filePatterns filter to need changed files without an exclusion")
	}

	spawner.ExcludeFilters = []kelos.GitHubWebhookFilter{{PullRequestAuthor: "bot-user"}}
	if githubWebhookNeedsChangedFiles(spawner, "pull_request", eventData) {
		t.Error("expected an excluded event to skip the changed-files fetch")
	}
}

// TestMatchesCriteria_TypeSpecificCriteriaSkippedOutsideTheirArm documents why
// CEL requires an event scope on a rule using a type-specific criterion. The
// matcher's event-specific switch has no default arm, so these criteria are
// skipped — and therefore satisfied — for any event type outside their arm. An
// unscoped exclusion rule built from one would reject every such event, which is
// why validation refuses it rather than the matcher silently allowing it. This
// pins the matcher behavior so a future default arm shows up here as a change.
func TestMatchesCriteria_TypeSpecificCriteriaSkippedOutsideTheirArm(t *testing.T) {
	draft := true
	tests := []struct {
		name   string
		filter kelos.GitHubWebhookFilter
	}{
		{"labels", kelos.GitHubWebhookFilter{Labels: []string{"wip"}}},
		{"excludeLabels", kelos.GitHubWebhookFilter{ExcludeLabels: []string{"skip"}}},
		{"state", kelos.GitHubWebhookFilter{State: "closed"}},
		{"draft", kelos.GitHubWebhookFilter{Draft: &draft}},
		{"commentOn", kelos.GitHubWebhookFilter{CommentOn: kelos.CommentOnPullRequest}},
		{"bodyPattern", kelos.GitHubWebhookFilter{BodyPattern: "^/deploy"}},
		{"conclusion", kelos.GitHubWebhookFilter{Conclusion: "failure"}},
		{"checkName", kelos.GitHubWebhookFilter{CheckName: "build"}},
	}

	// A push payload reaches none of the switch arms.
	eventData, err := ParseGitHubWebhook("push",
		[]byte(`{"ref":"refs/heads/main","sender":{"login":"human"},"head_commit":{"id":"abc"}}`))
	if err != nil {
		t.Fatalf("ParseGitHubWebhook() error = %v", err)
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if !matchesFilterWithoutFilePatterns(tt.filter, eventData) {
				t.Errorf("criterion %s no longer matches a push event; the matcher gained a "+
					"default arm, so the excludeFilters event-scoping rule can be relaxed for it", tt.name)
			}
		})
	}

	// The criteria that are safe unscoped behave the other way: a value the
	// event does not carry never matches.
	for _, tt := range []struct {
		name   string
		filter kelos.GitHubWebhookFilter
	}{
		{"action", kelos.GitHubWebhookFilter{Action: "opened"}},
		{"author", kelos.GitHubWebhookFilter{Author: "someone-else"}},
		{"pullRequestAuthor", kelos.GitHubWebhookFilter{PullRequestAuthor: "bot-user"}},
		{"requestedReviewer", kelos.GitHubWebhookFilter{RequestedReviewer: "gunju-kim"}},
		{"requestedTeam", kelos.GitHubWebhookFilter{RequestedTeam: "platform-reviewers"}},
		{"tag", kelos.GitHubWebhookFilter{Tag: "v1.0.0"}},
	} {
		t.Run(tt.name+" is safe unscoped", func(t *testing.T) {
			if matchesFilterWithoutFilePatterns(tt.filter, eventData) {
				t.Errorf("criterion %s matched a push event that does not carry it", tt.name)
			}
		})
	}
}

package source

import (
	"bytes"
	"fmt"
	"strings"
	"text/template"
)

const defaultPromptTemplate = `{{.Kind}} #{{.Number}}: {{.Title}}

{{.Body}}
{{- if .Comments}}

Comments:
{{.Comments}}
{{- end}}`

// RenderPrompt renders a prompt for the given work item using the provided template.
// If promptTemplate is empty, a default template is used.
func RenderPrompt(promptTemplate string, item WorkItem) (string, error) {
	tmplStr := promptTemplate
	if tmplStr == "" {
		tmplStr = defaultPromptTemplate
	}
	return RenderTemplate(tmplStr, item)
}

// WorkItemToTemplateVars converts a WorkItem into a map suitable for use with
// taskbuilder.BuildTask. The keys match the fields exposed by RenderTemplate
// so that the same promptTemplate / branch / metadata templates work for both
// polling-based and webhook-based TaskSpawners.
func WorkItemToTemplateVars(item WorkItem) map[string]interface{} {
	kind := item.Kind
	if kind == "" {
		kind = "Issue"
	}
	vars := map[string]interface{}{
		"ID":             item.ID,
		"Number":         item.Number,
		"Title":          item.Title,
		"Body":           item.Body,
		"URL":            item.URL,
		"Labels":         strings.Join(item.Labels, ", "),
		"Comments":       item.Comments,
		"Kind":           kind,
		"Branch":         item.Branch,
		"ReviewState":    item.ReviewState,
		"ReviewComments": item.ReviewComments,
		"Time":           item.Time,
		"Schedule":       item.Schedule,
	}
	if item.Agora != nil {
		message := item.Agora.delivery.Message
		vars["MessageID"] = message.ID
		vars["ConversationID"] = message.ConversationID
		vars["Sender"] = message.Sender
		vars["Participants"] = strings.Join(message.Participants, ", ")
	}
	return vars
}

// RenderTemplate renders a Go text/template string with the given work item's fields.
// This function is used by polling-based TaskSpawners (githubIssues, githubPullRequests, jira, agora, cron).
// Webhook-based TaskSpawners use a different template rendering path with additional variables.
//
// Available variables (all sources): {{.ID}}, {{.Title}}, {{.Kind}}
// GitHub issue/Jira sources: {{.Number}}, {{.Body}}, {{.URL}}, {{.Labels}}, {{.Comments}}
// GitHub pull request sources additionally expose: {{.Branch}}, {{.ReviewState}}, {{.ReviewComments}}
// Agora sources: {{.Sender}}, {{.MessageID}}, {{.ConversationID}}, {{.Participants}}, {{.Body}}
// Cron sources: {{.Time}}, {{.Schedule}}
func RenderTemplate(tmplStr string, item WorkItem) (string, error) {
	tmpl, err := template.New("tmpl").Option("missingkey=error").Parse(tmplStr)
	if err != nil {
		return "", fmt.Errorf("parsing template: %w", err)
	}

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, WorkItemToTemplateVars(item)); err != nil {
		return "", fmt.Errorf("executing template: %w", err)
	}

	return buf.String(), nil
}

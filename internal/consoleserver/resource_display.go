package consoleserver

import (
	"fmt"
	"net/url"
	"strings"
	"time"

	"sigs.k8s.io/controller-runtime/pkg/client"

	kelos "github.com/kelos-dev/kelos/api/v1alpha2"
)

// Annotations a TaskSpawner can set on the Tasks it creates, through
// spec.taskTemplate.metadata.annotations, to say what a Task is for. The
// Console shows them instead of the generated Task name.
const (
	consoleTitleAnnotation  = "console.kelos.dev/title"
	consoleDetailAnnotation = "console.kelos.dev/detail"
	consoleSpawnerLabel     = "kelos.dev/taskspawner"
)

// consoleResourceDisplay returns a human-friendly title and a one-line detail
// for resources whose own name says little: TaskRecords, Tasks that carry the
// Console annotations, and a one-line summary for AgentConfigs and Workspaces.
// Both are empty for every other resource, which keeps showing its name.
func consoleResourceDisplay(object client.Object) (title, detail string) {
	if task, ok := object.(*kelos.Task); ok {
		return task.Annotations[consoleTitleAnnotation], task.Annotations[consoleDetailAnnotation]
	}
	if config, ok := object.(*kelos.AgentConfig); ok {
		return "", consoleAgentConfigSummary(config)
	}
	if workspace, ok := object.(*kelos.Workspace); ok {
		return "", strings.TrimSpace(consoleRepoDisplay(workspace.Spec.Repo) + consoleRefSuffix(workspace.Spec.Ref))
	}
	record, ok := object.(*kelos.TaskRecord)
	if !ok {
		return "", ""
	}
	title = record.Spec.TaskRef.Name
	var parts []string
	if spawner := record.Labels[consoleSpawnerLabel]; spawner != "" {
		parts = append(parts, spawner)
	}
	if record.Spec.StartTime != nil && record.Spec.CompletionTime != nil {
		if elapsed := record.Spec.CompletionTime.Sub(record.Spec.StartTime.Time); elapsed >= 0 {
			parts = append(parts, formatConsoleDuration(elapsed))
		}
	}
	if record.Spec.Usage != nil && record.Spec.Usage.CostUSD != nil {
		parts = append(parts, fmt.Sprintf("$%.2f", record.Spec.Usage.CostUSD.AsApproximateFloat64()))
	}
	return title, strings.Join(parts, " · ")
}

func formatConsoleDuration(duration time.Duration) string {
	duration = duration.Round(time.Second)
	switch {
	case duration < time.Minute:
		return fmt.Sprintf("%ds", int(duration/time.Second))
	case duration < time.Hour:
		return fmt.Sprintf("%dm %02ds", int(duration/time.Minute), int(duration%time.Minute/time.Second))
	default:
		return fmt.Sprintf("%dh %02dm", int(duration/time.Hour), int(duration%time.Hour/time.Minute))
	}
}

func consoleRefSuffix(ref string) string {
	if ref == "" {
		return ""
	}
	return " @ " + ref
}

// consoleRepoDisplay drops any credentials embedded in a repository URL.
func consoleRepoDisplay(repo string) string {
	parsed, err := url.Parse(repo)
	if err != nil || parsed.User == nil {
		return repo
	}
	parsed.User = nil
	return parsed.String()
}

// consoleResourceGrouping returns what the Console needs to group and total
// runs: the Task a record belongs to, the TaskSpawner that created it and its
// cost. It is empty for every other kind of resource.
func consoleResourceGrouping(object client.Object) (task, spawner string, costUSD float64) {
	switch value := object.(type) {
	case *kelos.TaskRecord:
		task, spawner = value.Spec.TaskRef.Name, value.Labels[consoleSpawnerLabel]
		if value.Spec.Usage != nil && value.Spec.Usage.CostUSD != nil {
			costUSD = value.Spec.Usage.CostUSD.AsApproximateFloat64()
		}
	case *kelos.Task:
		task, spawner = value.Name, value.Labels[consoleSpawnerLabel]
	}
	return task, spawner, costUSD
}

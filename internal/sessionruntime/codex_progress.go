package sessionruntime

import (
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// Progress is visible even when the corresponding message is off screen.
// Only excerpt plain prose. Check the entire line before shortening it.
var progressProse = regexp.MustCompile(`^\p{L}[\p{L}\p{M}0-9 ,.'’?!…。，！？#():/-]+$`)
var privateProgressText = regexp.MustCompile(`(?i)password|passwd|passphrase|credential|secret|token|bearer|cookie|api[ -]?key|private[ -]?key|authorization|agora-message|` +
	`\b(sk-|ghp-)|key[ -]?id|\bkey:|[a-z0-9]{20}|[0-9]{7}|://`)
var progressCommand = regexp.MustCompile(` -|--|(^|(?i:\b(run|running|ran|execute|executing|executed)[: ]+)|: )` +
	`(git|gh|curl|wget|sudo|bash|sh|npm|npx|kubectl|docker|echo|cat|grep|export|make|go test|python|node|ls|rm|printenv|env|ssh|cargo|pip|chmod|touch|mkdir|cd|pwd|whoami)\b`)

func progressExcerpt(text string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(text), "\n")
	line = strings.TrimSpace(line)
	if !progressProse.MatchString(line) || privateProgressText.MatchString(line) || progressCommand.MatchString(line) {
		return ""
	}
	if !strings.Contains(line, " ") && len(line) == utf8.RuneCountInString(line) {
		return ""
	}
	const limit = 80
	runes := []rune(strings.Join(strings.Fields(line), " "))
	if len(runes) > limit {
		return strings.TrimSpace(string(runes[:limit-1])) + "…"
	}
	return string(runes)
}

type codexProgress struct {
	tracksGoal bool
	task       string
	plan       string
	commentary string
	tools      []progressTool
}

type progressTool struct {
	id    string
	label string
}

func (p *codexProgress) snapshot() TurnProgress {
	activity := p.plan
	if activity == "" && len(p.tools) > 0 {
		activity = p.tools[len(p.tools)-1].label
	}
	if activity == "" {
		activity = p.commentary
	}
	return TurnProgress{Task: p.task, Activity: activity}
}

func (p *codexProgress) update(event *Event) {
	before := p.snapshot()
	switch event.Type {
	case EventGoalUpdated:
		if p.tracksGoal {
			p.task = ""
			if event.Goal != nil && event.Goal.Status == "active" {
				p.task = progressExcerpt(event.Goal.Objective)
			}
		}
	case EventTurnProgress:
		if event.Status == "completed" {
			// A goal can span several native turns within one Kelos turn.
			*p = codexProgress{task: p.task, tracksGoal: p.tracksGoal}
		} else {
			p.plan = event.activity
		}
	case EventAssistantMessage:
		p.commentary = ""
		if event.activity != "" {
			p.commentary = "Last update · " + event.activity
		}
	case EventToolStarted:
		if event.ToolID != "" && event.activity != "" {
			p.tools = append(p.tools, progressTool{event.ToolID, event.activity})
		}
	case EventToolCompleted:
		p.tools = slices.DeleteFunc(p.tools, func(tool progressTool) bool { return tool.id == event.ToolID })
	default:
		return
	}
	if next := p.snapshot(); next != before {
		event.Progress = &next
	}
}

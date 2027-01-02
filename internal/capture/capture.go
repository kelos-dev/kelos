package capture

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/kelos-dev/kelos/internal/results"
)

const (
	markerStart               = "---KELOS_OUTPUTS_START---"
	markerEnd                 = "---KELOS_OUTPUTS_END---"
	detectDegenerateOutputEnv = "KELOS_CLAUDE_CODE_DETECT_DEGENERATE_OUTPUT"
	commandTimeout            = 30 * time.Second
)

// Run forwards the agent's JSON stream to stdout and records Task outputs
// in a receipt for external storage or between markers on stdout.
// It returns non-zero on stream errors, a Claude Code startup permission mode
// mismatch, an unsuccessful Claude Code result, or a failed opt-in short-response check.
func Run() int {
	return run(os.Getenv("KELOS_AGENT_TYPE"), os.Getenv(detectDegenerateOutputEnv), os.Stdin, os.Stdout, os.Stderr, realRunner{})
}

func run(agentType, detectDegenerateOutputValue string, input io.Reader, stdout, stderr io.Writer, commandRunner runner) int {
	var detectDegenerateOutput bool
	if agentType == "claude-code" && detectDegenerateOutputValue != "" {
		var err error
		detectDegenerateOutput, err = strconv.ParseBool(detectDegenerateOutputValue)
		if err != nil {
			fmt.Fprintf(stderr, "kelos-capture: %s must be a boolean\n", detectDegenerateOutputEnv)
			return 1
		}
	}
	external := os.Getenv(results.DirectoryEnv) != ""
	usage, err := streamUsage(agentType, detectDegenerateOutput, input, stdout, !external)
	exitCode := 0
	if err != nil {
		fmt.Fprintf(stderr, "kelos-capture: %v\n", err)
		exitCode = 1
	}
	outputs := captureOutputs(commandRunner, usage)
	if external {
		receipt := results.Receipt{UID: os.Getenv(results.TaskUIDEnv), Outputs: outputs}
		if err := receipt.Write(); err != nil {
			fmt.Fprintf(stderr, "kelos-capture: %v\n", err)
			return 1
		}
		return exitCode
	}
	if len(outputs) == 0 {
		return exitCode
	}
	fmt.Fprintln(stdout, markerStart)
	for _, line := range outputs {
		fmt.Fprintln(stdout, line)
	}
	fmt.Fprintln(stdout, markerEnd)
	return exitCode
}

// runner abstracts command execution for testing.
type runner interface {
	run(name string, args ...string) (string, error)
}

type realRunner struct{}

func (realRunner) run(name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), commandTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = io.Discard
	err := cmd.Run()
	return strings.TrimSpace(stdout.String()), err
}

func captureOutputs(r runner, usage map[string]string) []string {
	var outputs []string

	inGitRepo := isGitRepo(r)

	if inGitRepo {
		branch, err := r.run("git", "branch", "--show-current")
		if err == nil && branch != "" {
			outputs = append(outputs, "branch: "+branch)
			outputs = append(outputs, capturePRs(r, branch)...)
		}

		commit, err := r.run("git", "rev-parse", "HEAD")
		if err == nil && commit != "" {
			outputs = append(outputs, "commit: "+commit)
		}
	}

	if base := os.Getenv("KELOS_BASE_BRANCH"); base != "" {
		outputs = append(outputs, "base-branch: "+base)
	} else if inGitRepo {
		ref, err := r.run("git", "symbolic-ref", "refs/remotes/origin/HEAD")
		if err == nil && ref != "" {
			branch := strings.TrimPrefix(ref, "refs/remotes/origin/")
			if branch != "" {
				outputs = append(outputs, "base-branch: "+branch)
			}
		}
	}

	for _, key := range []string{"cost-usd", "input-tokens", "output-tokens", "response", "degenerate"} {
		if v, ok := usage[key]; ok {
			outputs = append(outputs, key+": "+v)
		}
	}

	return outputs
}

func isGitRepo(r runner) bool {
	_, err := r.run("git", "rev-parse", "--is-inside-work-tree")
	return err == nil
}

func capturePRs(r runner, branch string) []string {
	// Check origin repo (current behavior)
	lines := queryPRs(r, branch, "")

	// Also check upstream repo if set (fork workflow)
	if upstreamRepo := os.Getenv("KELOS_UPSTREAM_REPO"); upstreamRepo != "" {
		lines = append(lines, queryPRs(r, branch, upstreamRepo)...)
	}

	return lines
}

func queryPRs(r runner, branch, repo string) []string {
	args := []string{"pr", "list", "--head", branch, "--json", "url"}
	if repo != "" {
		args = append(args, "--repo", repo)
	}
	output, err := r.run("gh", args...)
	if err != nil || output == "" {
		return nil
	}
	var prs []struct {
		URL string `json:"url"`
	}
	if json.Unmarshal([]byte(output), &prs) != nil {
		return nil
	}
	var lines []string
	for _, pr := range prs {
		if pr.URL != "" {
			lines = append(lines, "pr: "+pr.URL)
		}
	}
	return lines
}

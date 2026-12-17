package claudecode

import (
	"strings"
	"testing"
)

// garbledText is the final message from a real degenerate run: the agent did
// substantial work and then emitted markup fragments instead of an answer.
const garbledText = "`stale=False</li>\n</ul>\n</section\n</section>"

func TestResultStatus(t *testing.T) {
	tests := []struct {
		name        string
		result      Result
		wantStatus  ResultStatus
		wantDetails string
	}{
		{
			name:       "normal completion",
			result:     Result{Subtype: "success", StopReason: "end_turn", TerminalReason: "completed"},
			wantStatus: ResultCompleted,
		},
		{
			name:       "older result without reasons",
			result:     Result{Subtype: "success"},
			wantStatus: ResultCompleted,
		},
		{
			name:        "pending tool use",
			result:      Result{Subtype: "success", StopReason: "tool_use"},
			wantStatus:  ResultIncomplete,
			wantDetails: "stop_reason=tool_use",
		},
		{
			name:        "turn limit",
			result:      Result{Subtype: "success", StopReason: "tool_use", TerminalReason: "max_turns"},
			wantStatus:  ResultIncomplete,
			wantDetails: "terminal_reason=max_turns, stop_reason=tool_use",
		},
		{
			name:        "output token limit",
			result:      Result{Subtype: "success", StopReason: "max_tokens", TerminalReason: "completed"},
			wantStatus:  ResultIncomplete,
			wantDetails: "stop_reason=max_tokens",
		},
		{
			name:        "error subtype",
			result:      Result{Subtype: "error_max_turns", IsError: true, StopReason: "tool_use", TerminalReason: "max_turns"},
			wantStatus:  ResultError,
			wantDetails: "subtype=error_max_turns, is_error=true",
		},
		{
			name:       "short response after many turns",
			result:     Result{Subtype: "success", Text: "OPS-1234", NumTurns: 41},
			wantStatus: ResultCompleted,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.result.Status(); got != tt.wantStatus {
				t.Fatalf("Status() = %q, want %q", got, tt.wantStatus)
			}
			if got := tt.result.Details(); got != tt.wantDetails {
				t.Fatalf("Details() = %q, want %q", got, tt.wantDetails)
			}
			if tt.wantStatus == ResultCompleted && tt.result.FailureMessage() != "" {
				t.Fatalf("FailureMessage() = %q, want empty", tt.result.FailureMessage())
			}
			if tt.wantStatus != ResultCompleted && tt.result.FailureMessage() == "" {
				t.Fatal("FailureMessage() is empty for non-completed result")
			}
		})
	}
}

func TestDegenerateOutputError(t *testing.T) {
	for _, tc := range []struct {
		name      string
		turns     int
		text      string
		wantError bool
	}{
		{"missing turn count", 0, garbledText, false},
		{"below turn floor", 9, garbledText, false},
		{"at turn floor", 10, garbledText, true},
		{"whitespace only", 41, "   ", true},
		{"below character floor after trimming", 41, " " + strings.Repeat("漢", 199) + " ", true},
		{"at character floor", 41, strings.Repeat("漢", 200), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := Result{NumTurns: tc.turns, Text: tc.text}
			if err := r.DegenerateOutputError(); (err != nil) != tc.wantError {
				t.Fatalf("DegenerateOutputError() = %v, want error %t", err, tc.wantError)
			}
		})
	}
}

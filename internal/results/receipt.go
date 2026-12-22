package results

import (
	"encoding/json"
	"errors"
	"os"
	"strings"
)

const MaxReceiptSize = 3072

// Receipt travels via the termination message or the worker status annotation.
// The publication step sets Key only after the manifest is committed.
type Receipt struct {
	UID     string   `json:"uid"`
	Key     string   `json:"key,omitempty"`
	Outputs []string `json:"outputs,omitempty"`
}

func (r Receipt) Write() error {
	data, err := json.Marshal(r)
	if err != nil {
		return err
	}
	if len(data) > MaxReceiptSize {
		return errors.New("results metadata exceeds receipt size limit")
	}
	return os.WriteFile(os.Getenv(ReceiptEnv), data, 0600)
}

func ParseReceipt(data, uid string) (Receipt, error) {
	var r Receipt
	if len(data) > MaxReceiptSize || json.Unmarshal([]byte(data), &r) != nil || r.UID != uid || uid == "" {
		return Receipt{}, errors.New("invalid or missing results receipt")
	}
	for _, line := range r.Outputs {
		k, _, ok := strings.Cut(line, ": ")
		if !ok || strings.ContainsAny(line, "\r\n") {
			return Receipt{}, errors.New("invalid results metadata")
		}
		switch k {
		case "cost-usd", "input-tokens", "output-tokens", "degenerate", "branch", "base-branch", "pr", "commit":
		default:
			return Receipt{}, errors.New("unexpected results metadata")
		}
	}
	return r, nil
}

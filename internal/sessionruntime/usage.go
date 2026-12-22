package sessionruntime

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"k8s.io/apimachinery/pkg/api/resource"
	"k8s.io/utils/ptr"

	kelos "github.com/kelos-dev/kelos/api/v1alpha2"
)

// A conversation can resume with cumulative counters or start a new provider
// process whose counters begin at zero. Only the former has a stable source ID.
type conversationUsage struct {
	SourceID     string             `json:"sourceID,omitempty"`
	InputTokens  int64              `json:"inputTokens"`
	OutputTokens int64              `json:"outputTokens"`
	CostUSD      *resource.Quantity `json:"costUSD,omitempty"`
}

type sessionUsage struct {
	mu    sync.Mutex
	path  string
	dirty bool

	Total         *kelos.TaskUsage             `json:"total"`
	Conversations map[string]conversationUsage `json:"conversations"`
}

func (u *sessionUsage) restore(stateDir string) error {
	u.path = filepath.Join(stateDir, "usage.json")
	data, err := os.ReadFile(u.path)
	if errors.Is(err, os.ErrNotExist) {
		// A workspace reset removes the checkpoint but retains the Session.
		return nil
	}
	if err != nil {
		return fmt.Errorf("reading Session usage: %w", err)
	}
	if err := json.Unmarshal(data, u); err != nil {
		return fmt.Errorf("decoding Session usage: %w", err)
	}
	for id, usage := range u.Conversations {
		if usage.SourceID == "" {
			delete(u.Conversations, id)
		}
	}
	return nil
}

// Providers that accumulate turn or message counts locally need the last
// checkpoint as their starting point when resuming the same conversation.
func (u *sessionUsage) previous(id string) conversationUsage {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.Conversations[id]
}

func (c conversationUsage) resume(sourceID string) *RuntimeUsage {
	if sourceID == "" || c.SourceID != sourceID {
		return nil
	}
	return &RuntimeUsage{
		sourceID: sourceID, InputTokens: c.InputTokens, OutputTokens: c.OutputTokens,
		TotalTokens: c.InputTokens + c.OutputTokens, CostUSD: c.CostUSD,
	}
}

// Observe every snapshot so a provider conversation reset between status
// publications cannot discard the preceding conversation's final usage.
func (u *sessionUsage) observe(id string, usage *RuntimeUsage) {
	if usage.provisional {
		return
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	previous := u.Conversations[id]
	if usage.countersReset || usage.sourceID != previous.SourceID {
		previous = conversationUsage{SourceID: usage.sourceID}
	}
	input := max(usage.InputTokens-previous.InputTokens, 0)
	output := max(usage.OutputTokens-previous.OutputTokens, 0)
	cost := usage.CostUSD
	costChanged := cost != nil && cost.Sign() >= 0 && (previous.CostUSD == nil || cost.Cmp(*previous.CostUSD) > 0)
	if input == 0 && output == 0 && !costChanged {
		return
	}
	total := u.Total.DeepCopy()
	if total == nil {
		total = &kelos.TaskUsage{}
	}
	if input > 0 || output > 0 {
		total.InputTokens = ptr.To(ptr.Deref(total.InputTokens, 0) + input)
		total.OutputTokens = ptr.To(ptr.Deref(total.OutputTokens, 0) + output)
		previous.InputTokens += input
		previous.OutputTokens += output
	}
	if costChanged {
		if total.CostUSD == nil {
			total.CostUSD = &resource.Quantity{}
		}
		if previous.CostUSD != nil {
			total.CostUSD.Sub(*previous.CostUSD)
		}
		total.CostUSD.Add(*cost)
		previous.CostUSD = cost
	}
	if u.Conversations == nil {
		u.Conversations = make(map[string]conversationUsage)
	}
	u.Conversations[id] = previous
	u.Total = total
	u.dirty = true
}

func (u *sessionUsage) forget(id string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if _, ok := u.Conversations[id]; ok {
		delete(u.Conversations, id)
		u.dirty = true
	}
}

// Save the total and its per-conversation counters together before publishing.
// Retrying a status patch or restarting after a failed patch reuses the total.
func (u *sessionUsage) checkpoint() (*kelos.TaskUsage, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.dirty {
		if err := writeSubsessionState(u.path, u); err != nil {
			return nil, fmt.Errorf("saving Session usage: %w", err)
		}
		u.dirty = false
	}
	return u.Total, nil
}

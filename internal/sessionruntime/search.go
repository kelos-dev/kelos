package sessionruntime

import (
	"math"
	"strings"
)

func (s *Server) searchConversations(requestID, query string) Event {
	query = strings.ToLower(strings.TrimSpace(query))
	result := Event{Type: EventSearch, RequestID: requestID}
	if query == "" {
		return result
	}
	if transcriptContains(s.journal, query) {
		result.Subsessions = append(result.Subsessions, Subsession{Name: "Main conversation"})
	}
	if s.subsessions != nil && s.subsessions.root == s {
		for _, conversation := range s.subsessions.list() {
			if conversation.ID == "" {
				continue
			}
			child, err := s.subsessions.get(conversation.ID)
			if err == nil && (strings.Contains(strings.ToLower(conversation.Name), query) || transcriptContains(child.journal, query)) {
				result.Subsessions = append(result.Subsessions, conversation)
			}
		}
	}
	return result
}

func transcriptContains(journal *Journal, query string) bool {
	items, state, _ := projectHistoryWithMessageLimit(journal.Snapshot(), math.MaxInt)
	if state.PendingTurn != nil && strings.Contains(strings.ToLower(state.PendingTurn.Text), query) {
		return true
	}
	for _, item := range items {
		for _, event := range item.events {
			switch event.Type {
			case EventUserMessage, EventUserSteer, EventAssistantMessage, EventAssistantDelta:
				if strings.Contains(strings.ToLower(event.Text), query) {
					return true
				}
			}
		}
	}
	return false
}

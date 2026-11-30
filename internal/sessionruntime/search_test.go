package sessionruntime

import (
	"encoding/json"
	"net"
	"strings"
	"testing"
	"time"
)

func TestSearchConversations(t *testing.T) {
	root := &Server{journal: NewJournal()}
	child := &Server{journal: NewJournal()}
	root.subsessions = &subsessionGroup{
		root: root, names: map[string]Subsession{"child": {ID: "child", Name: "Design notes"}},
		children: map[string]*subsessionRuntime{"child": {Server: child}},
	}
	for _, e := range []Event{
		{Type: EventUserMessage, TurnID: "queued", Text: "superseded"},
		{Type: EventUserMessageUpdated, TurnID: "queued", Text: "Edited request"},
		{Type: EventAssistantDelta, TurnID: "active", Text: "release "},
		{Type: EventAssistantDelta, TurnID: "active", Text: "date"},
		{Type: EventUserMessage, TurnID: "deleted", Text: "removed"},
		{Type: EventUserMessageRemoved, TurnID: "deleted"},
	} {
		if err := root.journal.Append(e); err != nil {
			t.Fatal(err)
		}
	}
	padding := strings.Repeat("a", maxHistoryMessageBytes)
	if err := child.journal.Append(Event{Type: EventAssistantMessage, Text: padding + "milestone" + padding}); err != nil {
		t.Fatal(err)
	}
	runtime, client := net.Pipe()
	defer client.Close()
	go root.handleConnection(t.Context(), runtime)
	if err := client.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	enc, dec := json.NewEncoder(client), json.NewDecoder(client)
	for _, tc := range []struct {
		query   string
		wantID  string
		matches int
	}{
		{" RELEASE DATE ", "", 1}, {"edited", "", 1}, {"milestone", "child", 1}, {"design", "child", 1},
		{"removed", "", 0}, {"superseded", "", 0}, {" ", "", 0},
	} {
		if err := enc.Encode(ClientRequest{Type: "search", RequestID: "lookup", Text: tc.query}); err != nil {
			t.Fatal(err)
		}
		var result Event
		if err := dec.Decode(&result); err != nil {
			t.Fatal(err)
		}
		if result.Type != EventSearch || result.RequestID != "lookup" || len(result.Subsessions) != tc.matches ||
			(tc.matches > 0 && result.Subsessions[0].ID != tc.wantID) {
			t.Errorf("search %q returned %+v", tc.query, result)
		}
	}
}

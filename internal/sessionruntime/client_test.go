package sessionruntime

import (
	"net"
	"path/filepath"
	"testing"
)

func messageSocket(t *testing.T, server *Server) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "send.sock")
	listener, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	go func() {
		conn, err := listener.Accept()
		if err == nil {
			server.handleConnection(t.Context(), conn)
		}
	}()
	return path
}

func TestSendMessage(t *testing.T) {
	for _, text := range []string{"!exit", "/now hello", "/goal hello"} {
		t.Run(text, func(t *testing.T) {
			journal := NewJournal()
			defer journal.Close()
			server := NewServer(Config{}, journal, nil)
			request := ClientRequest{RequestID: "r1", Text: text}
			if err := SendMessage(messageSocket(t, server), request); err != nil {
				t.Fatal(err)
			}
			events := journal.Snapshot()
			if len(events) != 1 || events[0].Type != EventUserMessage || events[0].RequestID != "r1" || events[0].Text != text || events[0].SessionCommand {
				t.Fatalf("unexpected events %#v", events)
			}
		})
	}
}

func TestSendMessageActiveTurn(t *testing.T) {
	server, provider, stdin := startCodexSessionTurn(t)
	path := messageSocket(t, server)
	done := make(chan error, 1)
	go func() { done <- SendMessage(path, ClientRequest{RequestID: "follow-up", Text: "/now hello"}) }()
	params := replyToCodexRequest(t, provider, stdin, "turn/steer", `{"turnId":"native"}`)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	events := server.journal.Snapshot()
	last := events[len(events)-1]
	if params["expectedTurnId"] != "native" || last.Type != EventUserSteer || last.RequestID != "follow-up" || last.Text != "/now hello" {
		t.Fatalf("params = %#v, last event = %#v", params, last)
	}
}

func TestSendMessageRejection(t *testing.T) {
	journal := NewJournal()
	defer journal.Close()
	server := NewServer(Config{}, journal, nil)
	server.providerStopping.Store(true)
	if err := SendMessage(messageSocket(t, server), ClientRequest{RequestID: "r1", Text: "hello"}); err == nil || len(journal.Snapshot()) != 0 {
		t.Fatal("restarting provider accepted a message")
	}
}

package source

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/kelos-dev/agora"
)

func TestAgoraFindsAllowedSenderBeyondFirstPage(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/v1/inbox" {
			t.Errorf("unexpected request during discovery: %s %s", r.Method, r.URL.Path)
			http.Error(w, "unexpected request", http.StatusBadRequest)
			return
		}
		query := r.URL.Query()
		switch query.Get("after") {
		case "0":
			limit, err := strconv.Atoi(query.Get("limit"))
			if err != nil || limit < 1 || limit > 100 {
				t.Errorf("invalid page size %q", query.Get("limit"))
				return
			}
			page := make([]agora.Delivery, limit)
			for i := range page {
				page[i].Message = agora.Message{Sequence: int64(201 + i - limit), Sender: "untrusted"}
			}
			json.NewEncoder(w).Encode(page)
		case "200":
			json.NewEncoder(w).Encode([]agora.Delivery{{
				ID: "d_a", Message: agora.Message{ID: "msg_a", Sender: "aloop", Body: "review", Sequence: 215},
			}})
		default:
			t.Errorf("unexpected cursor %q", query.Get("after"))
		}
	}))
	defer server.Close()
	c, err := agora.NewClient(server.URL, "test", server.Client())
	if err != nil {
		t.Fatal(err)
	}
	src, err := NewAgoraSource(c, []string{"aloop"})
	if err != nil {
		t.Fatal(err)
	}
	items, err := src.Discover(t.Context())
	if err != nil || len(items) != 1 || items[0].ID != "d_a" {
		t.Fatalf("expected one allowed message, got %d items: %v", len(items), err)
	}
	got, err := RenderTemplate("{{.Sender}} {{.MessageID}} {{.Body}}", items[0])
	if err != nil || got != "aloop msg_a review" {
		t.Fatalf("unexpected template result %q: %v", got, err)
	}
}

package live

import (
	"context"
	"net/http"
	"slices"
	"testing"

	"github.com/abiriadev/ggdiko/internal/backend"
)

func TestSearch(t *testing.T) {
	m, s := connectMock(t)
	asked := 0
	m.handle("GET /api/v9/guilds/{id}/messages/search", func(w http.ResponseWriter, r *http.Request) {
		if asked++; asked == 1 {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusAccepted)
			w.Write([]byte(`{"message":"Index not yet available. Try again later","code":110000,"retry_after":0.01}`))
			return
		}
		if q := r.URL.Query(); q.Get("content") != "hi there" || q.Get("author_id") != "101" || q.Get("offset") != "25" || q.Get("min_id") != "7" || q.Get("max_id") != "9" || q.Get("pinned") != "true" || !slices.Equal(q["author_type"], []string{"user", "bot"}) || q.Has("channel_id") {
			t.Errorf("query = %v", q)
		}
		hit := m.add("101", "marlow", "hi there")
		hit["hit"] = true
		writeJSON(w, map[string]any{"total_results": 26, "messages": []any{[]any{m.add("102", "clyde", "around it"), hit}}})
	})
	page, err := s.Search(context.Background(), backend.SearchQuery{Guild: 1000, Content: "hi there", Author: 101, Offset: 25,
		After: 7, Before: 9, Pinned: "true", AuthorType: "user", More: backend.SearchMore{AuthorTypes: "bot"}})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 26 || len(page.Messages) != 1 || page.Messages[0].Content != "hi there" {
		t.Errorf("page = %+v", page)
	}
	if name := s.ChannelName(page.Messages[0].ChannelID); name != "general" {
		t.Errorf("channel name = %q", name)
	}
}

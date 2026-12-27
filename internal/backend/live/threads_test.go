package live

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"testing"

	"github.com/abiriadev/ggdiko/internal/backend"
)

func threadJSON(id, name string) map[string]any {
	return map[string]any{
		"id": id, "guild_id": guildID, "parent_id": textID, "type": 11, "name": name, "message_count": 3,
		"thread_metadata": map[string]any{"archived": false, "auto_archive_duration": 4320, "archive_timestamp": "2026-12-27T12:00:00Z", "locked": false},
	}
}

func names(s backend.Session) []string {
	var out []string
	for _, c := range s.Channels(1000) {
		out = append(out, c.Name)
	}
	return out
}

func TestThreadsAreListedWhenJoinedOrOpened(t *testing.T) {
	m, s := connectMock(t)
	m.handle("GET /api/v9/channels/{id}/threads/search", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("archived") != "false" {
			t.Errorf("query = %v", r.URL.Query())
		}
		first := m.add("101", "marlow", "how it began")
		first["id"] = "6001"
		writeJSON(w, map[string]any{"threads": []any{threadJSON("6001", "plans")}, "has_more": true, "first_messages": []any{first}, "members": []any{}, "total_results": 1})
	})
	page, err := s.Threads(context.Background(), 1002, false, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Threads) != 1 || !page.More || page.Threads[0].First.Content != "how it began" || page.Threads[0].Messages != 3 {
		t.Fatalf("page = %+v", page)
	}
	if slices.Contains(names(s), "plans") {
		t.Error("a thread the account is not in is listed")
	}
	if !s.ShowThread(6001) || s.ShowThread(1002) || s.ShowThread(1) {
		t.Error("ShowThread took the wrong channels")
	}
	got := names(s)
	if i := slices.Index(got, "plans"); i < 1 || got[i-1] != "general" {
		t.Errorf("channels = %q, want the thread after its channel", got)
	}

	// Joining one elsewhere lists it.
	heard[backend.GuildsChanged](t, s, func() { m.dispatch("THREAD_CREATE", threadJSON("6002", "notes")) })
	heard[backend.GuildsChanged](t, s, func() {
		m.dispatch("THREAD_MEMBERS_UPDATE", map[string]any{"id": "6002", "guild_id": guildID, "member_count": 1,
			"added_members": []any{map[string]any{"id": "6002", "user_id": meID, "join_timestamp": "2026-12-27T12:00:00Z", "flags": 0}}})
	})
	if !slices.Contains(names(s), "notes") {
		t.Errorf("channels = %q", names(s))
	}
}

func TestStartThread(t *testing.T) {
	m, s := connectMock(t)
	m.handle("POST /api/v9/channels/{id}/messages/{message}/threads", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, threadJSON(r.PathValue("message"), "from a message"))
	})
	m.handle("POST /api/v9/channels/{id}/threads", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Name    string
			Tags    []string `json:"applied_tags"`
			Message struct{ Content string }
		}
		json.NewDecoder(r.Body).Decode(&body)
		if body.Name != "post" || body.Message.Content != "text" || !slices.Equal(body.Tags, []string{"5"}) {
			t.Errorf("body = %+v", body)
		}
		writeJSON(w, threadJSON("6003", "post"))
	})
	ctx := context.Background()
	if id, err := s.StartThread(ctx, 1002, backend.NewThread{Name: "from a message", From: 5001}); err != nil || id != 5001 {
		t.Errorf("from a message: %v, %v", id, err)
	}
	if id, err := s.StartThread(ctx, 1002, backend.NewThread{Name: "post", Content: "text", Tags: []backend.ID{5}}); err != nil || id != 6003 {
		t.Errorf("a post: %v, %v", id, err)
	}
	if got := names(s); !slices.Contains(got, "from a message") || !slices.Contains(got, "post") {
		t.Errorf("channels = %q", got)
	}
}

package live

import (
	"context"
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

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
		last := m.add("101", "marlow", "how it went on")
		last["channel_id"] = "6001"
		writeJSON(w, map[string]any{"threads": []any{threadJSON("6001", "plans")}, "has_more": true, "first_messages": []any{first}, "most_recent_messages": []any{last}, "members": []any{}, "total_results": 1})
	})
	page, err := s.Threads(context.Background(), 1002, backend.ThreadAsk{})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Threads) != 1 || !page.More || page.Threads[0].First.Content != "how it began" || page.Threads[0].Latest.Content != "how it went on" || page.Threads[0].Messages != 3 {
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

func TestThreadSettings(t *testing.T) {
	m, s := connectMock(t)
	var asked []string
	note := func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		asked = append(asked, strings.TrimSpace(r.Method+" "+strings.TrimPrefix(r.URL.Path, "/api/v9")+" "+string(body)))
		w.WriteHeader(http.StatusNoContent)
	}
	m.handle("PATCH /api/v9/channels/{id}/thread-members/@me/settings", note)
	m.handle("PUT /api/v9/channels/{id}/thread-members/@me", note)
	m.handle("PATCH /api/v9/channels/{id}", note)
	heard[backend.GuildsChanged](t, s, func() { m.dispatch("THREAD_CREATE", threadJSON("6002", "notes")) })
	s.ShowThread(6002)
	of := func() backend.Channel {
		for _, c := range s.Channels(1000) {
			if c.ID == 6002 {
				return c
			}
		}
		t.Fatal("no thread")
		return backend.Channel{}
	}
	ctx := context.Background()

	// One who is not in it joins to be told of it.
	if err := s.SetNotify(ctx, 1000, 6002, backend.NotifyMentions); err != nil {
		t.Fatal(err)
	}
	if len(asked) != 2 || !strings.HasPrefix(asked[0], "PUT /channels/6002/thread-members/@me") ||
		asked[1] != `PATCH /channels/6002/thread-members/@me/settings {"flags":4}` {
		t.Errorf("asked %q", asked)
	}

	// What was chosen here or in another client comes by an event, which
	// says too that the account is in the thread.
	member := func(more map[string]any) {
		ev := map[string]any{"id": "6002", "user_id": meID, "guild_id": guildID, "join_timestamp": "2026-12-27T12:00:00Z", "flags": 4}
		maps.Copy(ev, more)
		heard[backend.GuildsChanged](t, s, func() { m.dispatch("THREAD_MEMBER_UPDATE", ev) })
	}
	member(map[string]any{"muted": true, "mute_config": map[string]any{"selected_time_window": 3600, "end_time": time.Now().Add(time.Hour).UTC().Format(time.RFC3339)}})
	if c := of(); !c.Joined || !c.Muted || c.MutedUntil.IsZero() || c.Notify != backend.NotifyMentions {
		t.Errorf("thread = %+v", c)
	}
	member(map[string]any{"muted": true, "mute_config": map[string]any{"selected_time_window": 3600, "end_time": "2026-12-01T12:00:00Z"}})
	if c := of(); c.Muted {
		t.Error("muted past its time")
	}

	// Once in it there is no more joining, and a thread is not muted by the
	// settings of its server.
	asked = nil
	if err := s.SetMuted(ctx, 1000, 6002, backend.Mute{}); err != nil {
		t.Fatal(err)
	}
	was := s.(*Session).ChannelSettings(6002)
	next := was
	if next.HideAfter != 3*24*time.Hour {
		t.Errorf("hides after %v", next.HideAfter)
	}
	next.HideAfter = time.Hour
	if err := s.(*Session).EditChannel(ctx, 6002, was, next); err != nil {
		t.Fatal(err)
	}
	want := []string{`PATCH /channels/6002/thread-members/@me/settings {"muted":false}`, `PATCH /channels/6002 {"auto_archive_duration":60}`}
	if !slices.Equal(asked, want) {
		t.Errorf("asked %q", asked)
	}
}

// A thread has a list of its own members, grouped as a channel's is.
func TestThreadMembers(t *testing.T) {
	m, s := connectMock(t)
	heard[backend.GuildsChanged](t, s, func() { m.dispatch("THREAD_CREATE", threadJSON("6002", "notes")) })
	if list := s.Members(6002); len(list.Rows) != 0 {
		t.Fatalf("members before Discord sent any = %+v", list)
	}
	in := func(id, name, status string, roles ...string) map[string]any {
		return map[string]any{"user_id": id, "member": map[string]any{"user": map[string]any{"id": id, "username": name}, "roles": roles},
			"presence": map[string]any{"user": map[string]any{"id": id}, "status": status}}
	}
	m.dispatch("THREAD_MEMBER_LIST_UPDATE", map[string]any{"guild_id": guildID, "thread_id": "6002", "members": []any{
		in("102", "clyde", "offline"), in("101", "marlow", "idle", roleID),
	}})
	var got []string
	list := s.Members(6002)
	for end := time.Now().Add(5 * time.Second); len(list.Rows) == 0 && time.Now().Before(end); list = s.Members(6002) {
		time.Sleep(5 * time.Millisecond)
	}
	for _, r := range list.Rows {
		got = append(got, r.Section+r.Member.User.Name)
	}
	if want := []string{"maintainers", "marlow", "Offline", "clyde"}; !slices.Equal(got, want) || list.Total != 2 || list.Online != 1 {
		t.Fatalf("members = %q, %d of %d online; want %q", got, list.Online, list.Total, want)
	}
}

// A message has the card of a thread that someone begins from it.
func TestThreadBegunFromAMessage(t *testing.T) {
	m, s := connectMock(t)
	said := m.add("101", "marlow", "who brings the rope")
	heard[backend.MessageCreated](t, s, func() { m.dispatch("MESSAGE_CREATE", said) })
	ev := heard[backend.MessageUpdated](t, s, func() {
		m.dispatch("THREAD_CREATE", threadJSON(said["id"].(string), "rope"))
	})
	if ev.Message.Thread.Name != "rope" || ev.Message.Thread.ID != ev.Message.ID || ev.Message.Content != "who brings the rope" {
		t.Errorf("the message became %+v", ev.Message)
	}
}

// The same goes for a thread that is only heard of later.
func TestThreadSyncedUnderItsMessage(t *testing.T) {
	m, s := connectMock(t)
	said := m.add("101", "marlow", "who brings the rope")
	heard[backend.MessageCreated](t, s, func() { m.dispatch("MESSAGE_CREATE", said) })
	ev := heard[backend.MessageUpdated](t, s, func() {
		m.dispatch("THREAD_LIST_SYNC", map[string]any{"guild_id": guildID, "threads": []any{threadJSON(said["id"].(string), "rope")}})
	})
	if ev.Message.Thread.Name != "rope" {
		t.Errorf("the message became %+v", ev.Message)
	}
}

// A thread that was only looked at leaves the list when someone closes it.
func TestThreadClosedByAnother(t *testing.T) {
	m, s := connectMock(t)
	heard[backend.GuildsChanged](t, s, func() { m.dispatch("THREAD_CREATE", threadJSON("6001", "plans")) })
	if !s.ShowThread(6001) || !slices.Contains(names(s), "plans") {
		t.Fatalf("channels = %q, want the thread", names(s))
	}
	closed := threadJSON("6001", "plans")
	closed["thread_metadata"].(map[string]any)["archived"] = true
	heard[backend.GuildsChanged](t, s, func() { m.dispatch("THREAD_UPDATE", closed) })
	if slices.Contains(names(s), "plans") {
		t.Errorf("channels = %q, with the closed thread", names(s))
	}
}

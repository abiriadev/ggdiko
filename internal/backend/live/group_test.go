package live

import (
	"slices"
	"testing"
	"time"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// Who comes into a group and leaves it is heard of from its messages.
func TestGroupMembers(t *testing.T) {
	m, s := connectMock(t)
	names := func() (out []string) {
		for _, row := range s.Members(3002).Rows {
			if row.Section == "" {
				out = append(out, row.Member.User.Name)
			}
		}
		return out
	}
	say := func(id string, kind int, want ...string) {
		t.Helper()
		m.dispatch("MESSAGE_CREATE", map[string]any{
			"id": id, "channel_id": "3002", "type": kind, "content": "", "timestamp": "2026-12-01T00:00:00+00:00",
			"author":   map[string]any{"id": "101", "username": "marlow"},
			"mentions": []any{map[string]any{"id": "103", "username": "rowan"}},
		})
		for range 250 {
			if slices.Equal(names(), want) {
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Errorf("in the group are %q, want %q", names(), want)
	}
	if got := names(); !slices.Equal(got, []string{"clyde", "June", "Marlow"}) {
		t.Fatalf("in the group are %q", got)
	}
	for _, c := range s.Channels(backend.Home) {
		if c.ID == 3002 && c.With != [3]string{"Marlow", "clyde"} {
			t.Errorf("the group is with %q", c.With)
		}
	}
	say("30", 1, "clyde", "June", "Marlow", "rowan")
	say("31", 2, "clyde", "June", "Marlow")
}

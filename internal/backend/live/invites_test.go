package live

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/abiriadev/ggdiko/internal/backend"
)

func TestCreateInvite(t *testing.T) {
	m, s := connectMock(t)
	var body map[string]any
	m.handle("POST /api/v9/channels/{id}/invites", func(w http.ResponseWriter, r *http.Request) {
		body = nil
		json.NewDecoder(r.Body).Decode(&body)
		body["channel"] = r.PathValue("id")
		writeJSON(w, map[string]any{"code": "abc", "channel": map[string]any{"id": textID}})
	})
	for _, tt := range []struct {
		o         backend.InviteOptions
		age, uses float64
	}{
		{backend.DefaultInvite, 2592000, 0},
		{backend.InviteOptions{MaxUses: 5}, 0, 5}, // never expires, which must be said
		{backend.InviteOptions{MaxAge: 30 * time.Minute, MaxUses: 1}, 1800, 1},
	} {
		link, err := s.CreateInvite(context.Background(), 1002, tt.o)
		if err != nil || link != "https://discord.gg/abc" {
			t.Fatalf("link = %q, %v", link, err)
		}
		if body["max_age"] != tt.age || body["max_uses"] != tt.uses || body["channel"] != textID {
			t.Errorf("%+v asked for %v", tt.o, body)
		}
	}
}

func TestCanInvite(t *testing.T) {
	const view, invite = 1 << 10, 1
	everyone := func(perms int) func(map[string]any) {
		return func(ready map[string]any) {
			guild := ready["guilds"].([]any)[0].(map[string]any)
			guild["roles"].([]any)[0].(map[string]any)["permissions"] = strconv.Itoa(perms)
		}
	}
	for _, tt := range []struct {
		name  string
		tweak func(map[string]any)
		want  bool
	}{
		{"not allowed", nil, false},
		{"allowed by the role", everyone(view | invite), true},
		{"administrator", everyone(1 << 3), true},
		{"denied in the channel", func(ready map[string]any) {
			everyone(view | invite)(ready)
			for _, c := range ready["guilds"].([]any)[0].(map[string]any)["channels"].([]any) {
				c.(map[string]any)["permission_overwrites"] = []map[string]any{{"id": guildID, "type": 0, "allow": "0", "deny": "1"}}
			}
		}, false},
		{"owner", func(ready map[string]any) { ready["guilds"].([]any)[0].(map[string]any)["owner_id"] = meID }, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, s := connectTweaked(t, tt.tweak)
			for _, c := range s.Channels(1000) {
				if want := tt.want && c.Kind != backend.KindCategory; c.CanInvite != want {
					t.Errorf("%s: can invite = %v, want %v", c.Name, c.CanInvite, want)
				}
			}
		})
	}
}

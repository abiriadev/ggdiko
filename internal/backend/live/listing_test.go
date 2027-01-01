package live

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"
	"testing"
	"time"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// What an account lists of a server, and is told of there, is in flags and
// fields arikawa leaves out.
func TestListingSettings(t *testing.T) {
	settings := func(flags int, more map[string]any, overrides ...any) map[string]any {
		out := map[string]any{"guild_id": guildID, "flags": flags, "message_notifications": 3, "channel_overrides": overrides}
		for k, v := range more {
			out[k] = v
		}
		return out
	}
	of := func(flags int) any {
		return map[string]any{"channel_id": textID, "flags": flags, "message_notifications": 3}
	}
	m, s := connectTweaked(t, func(ready map[string]any) {
		ready["user_guild_settings"] = map[string]any{"version": 1, "partial": false, "entries": []any{settings(guildFollows, nil, of(channelFollows|channelTop))}}
	})
	if g := s.Guilds()[0]; !g.Follows || !textChannel(s).Followed || !textChannel(s).Top {
		t.Errorf("follows %v, %+v", g.Follows, textChannel(s))
	}
	if n := s.Notices(1000); n != (backend.Notices{Mobile: true}) {
		t.Errorf("notices %+v", n)
	}
	heard[backend.GuildsChanged](t, s, func() {
		m.dispatch("USER_GUILD_SETTINGS_UPDATE", settings(0, map[string]any{"suppress_roles": true, "mobile_push": false, "notify_highlights": 1}, of(0)))
	})
	if g := s.Guilds()[0]; g.Follows || textChannel(s).Followed {
		t.Errorf("follows %v, %+v", g.Follows, textChannel(s))
	}
	was := backend.Notices{NoRoles: true, NoHighlights: true}
	if n := s.Notices(1000); n != was {
		t.Errorf("notices %+v", n)
	}

	var body map[string]any
	m.handle("PATCH /api/v9/users/@me/guilds/{guild}/settings", func(w http.ResponseWriter, r *http.Request) {
		body = nil
		json.NewDecoder(r.Body).Decode(&body)
		writeJSON(w, map[string]any{})
	})
	for _, tc := range []struct {
		do   func(context.Context) error
		want map[string]any
	}{
		{func(ctx context.Context) error {
			return s.SetNotices(ctx, 1000, was, backend.Notices{NoRoles: true, NoEvents: true, Mobile: true})
		}, map[string]any{"mute_scheduled_events": true, "mobile_push": true, "notify_highlights": 2.0}},
		{func(ctx context.Context) error { return s.FollowSome(ctx, 1000, true) }, map[string]any{"flags": float64(guildFollows)}},
	} {
		if err := tc.do(t.Context()); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(body, tc.want) {
			t.Errorf("sent %v, want %v", body, tc.want)
		}
	}
}

// TestPausedServers learns what of a server is paused as the account signs
// in, and as it changes.
func TestPausedServers(t *testing.T) {
	later, before := time.Now().Add(time.Hour).Format(time.RFC3339), time.Now().Add(-time.Hour).Format(time.RFC3339)
	paused := func(invites, messages any) map[string]any {
		return map[string]any{"invites_disabled_until": invites, "dms_disabled_until": messages}
	}
	m, s := connectTweaked(t, func(ready map[string]any) {
		ready["guilds"].([]any)[0].(map[string]any)["incidents_data"] = paused(later, nil)
	})
	if g := s.Guilds()[0]; !g.InvitesPaused || !g.Secured {
		t.Errorf("signed in: paused %v, secured %v", g.InvitesPaused, g.Secured)
	}
	for _, c := range []struct {
		data             any
		features         []string
		invites, secured bool
	}{
		{paused(before, later), nil, false, true},
		{nil, []string{"INVITES_DISABLED"}, true, false},
		{paused(before, nil), nil, false, false},
	} {
		heard[backend.GuildsChanged](t, s, func() {
			m.dispatch("GUILD_UPDATE", map[string]any{"id": guildID, "name": "Renamed", "owner_id": meID, "incidents_data": c.data, "features": c.features,
				"premium_progress_bar_enabled": true})
		})
		if g := s.Guilds()[0]; g.InvitesPaused != c.invites || g.Secured != c.secured || g.Name != "Renamed" || !g.BoostBar {
			t.Errorf("%v %v: %+v", c.data, c.features, g)
		}
	}
}

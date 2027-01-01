package live

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/diamondburned/arikawa/v3/discord"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// asOwner makes the account own the guild.
func asOwner(ready map[string]any) { theGuild(ready)["owner_id"] = meID }

func theGuild(ready map[string]any) map[string]any {
	return ready["guilds"].([]any)[0].(map[string]any)
}

// recorded answers requests with answer and tells of the last one: its
// method, path and body, and the reason given.
func recorded(t *testing.T, m *mockDiscord, answer any, patterns ...string) func() string {
	t.Helper()
	got := make(chan string, 8)
	for _, p := range patterns {
		method, path, _ := strings.Cut(p, " ")
		m.handle(method+" /api/v9"+path, func(w http.ResponseWriter, r *http.Request) {
			line := r.Method + " " + strings.TrimPrefix(r.URL.Path, "/api/v9")
			var body any
			if json.NewDecoder(r.Body).Decode(&body) == nil {
				text, _ := json.Marshal(body)
				line += " " + string(text)
			}
			if why := r.Header.Get("X-Audit-Log-Reason"); why != "" {
				line += " because " + why
			}
			got <- line
			writeJSON(w, answer)
		})
	}
	return func() string {
		select {
		case line := <-got:
			return line
		default:
			return "nothing"
		}
	}
}

func TestChannelRequests(t *testing.T) {
	m, s := connectTweaked(t, asOwner)
	asked := recorded(t, m, map[string]any{"id": "1099", "type": 0, "name": "new", "parent_id": "1001"},
		"POST /guilds/1000/channels", "PATCH /channels/{id}", "DELETE /channels/{id}", "PUT /channels/{id}/permissions/{who}", "DELETE /channels/{id}/permissions/{who}")
	ctx := context.Background()
	now := s.ChannelSettings(1002)
	if now.Name != "general" || now.Parent != 1001 || now.Kind != backend.KindText {
		t.Fatalf("settings = %+v", now)
	}
	moved := now
	moved.Name, moved.Parent, moved.Slow = "lobby", 0, 30*time.Second
	for _, tt := range []struct {
		do   func() error
		want string
	}{
		{func() error {
			id, err := s.CreateChannel(ctx, 1000, backend.ChannelEdit{Name: "new", Parent: 1001})
			if id != 1099 || !slices.ContainsFunc(s.Channels(1000), func(c backend.Channel) bool { return c.ID == id }) {
				t.Errorf("made %v, which is not listed", id)
			}
			return err
		}, `POST /guilds/1000/channels {"name":"new","parent_id":"1001","type":0}`},
		{func() error {
			_, err := s.CreateChannel(ctx, 1000, backend.ChannelEdit{Name: "den", Kind: backend.KindVoice, Private: true, For: []backend.ID{7000}})
			return err
		}, `POST /guilds/1000/channels {"name":"den","permission_overwrites":[{"allow":"0","deny":"1049600","id":"1000","type":0},` +
			`{"allow":"1049600","deny":"0","id":"100","type":1},{"allow":"1049600","deny":"0","id":"7000","type":0}],"type":2}`},
		{func() error { return s.EditChannel(ctx, 1002, now, now) }, "nothing"},
		{func() error { return s.EditChannel(ctx, 1002, now, moved) }, `PATCH /channels/1002 {"name":"lobby","parent_id":null,"rate_limit_per_user":30}`},
		{func() error { return s.DeleteChannel(ctx, 1002) }, `DELETE /channels/1002`},
		{func() error { return s.SetOverwrite(ctx, 1002, backend.Overwrite{ID: 7000, Allow: backend.MayView}) },
			`PUT /channels/1002/permissions/7000 {"allow":"1024","deny":"0","id":"7000","type":0}`},
		{func() error { return s.SetOverwrite(ctx, 1002, backend.Overwrite{ID: 7000}) }, `DELETE /channels/1002/permissions/7000`},
	} {
		if err := tt.do(); err != nil {
			t.Error(err)
		}
		if got := asked(); got != tt.want {
			t.Errorf("asked\n%s\nwant\n%s", got, tt.want)
		}
	}
}

func TestOverwrites(t *testing.T) {
	_, s := connectTweaked(t, asOwner)
	if got := s.Overwrites(1002); len(got) != 1 || got[0].ID != 1000 || got[0].Name != "everyone" {
		t.Errorf("of a channel with none: %+v", got)
	}
	if got := s.Overwrites(1005); len(got) != 1 || !got[0].Deny.Has(backend.MayView) {
		t.Errorf("of a hidden channel: %+v", got)
	}
}

func TestRoleRequests(t *testing.T) {
	m, s := connectTweaked(t, asOwner)
	asked := recorded(t, m, map[string]any{"id": "7001"}, "POST /guilds/1000/roles", "PATCH /guilds/1000/roles/{role}", "DELETE /guilds/1000/roles/{role}", "PATCH /guilds/1000")
	ctx := context.Background()
	role := s.Roles(1000)[0].Edit()
	role.Mentionable = true
	for _, tt := range []struct {
		do   func() error
		want string
	}{
		{func() error { return s.RenameGuild(ctx, 1000, "Birch Lodge") }, `PATCH /guilds/1000 {"name":"Birch Lodge"}`},
		{func() error {
			_, err := s.CreateRole(ctx, 1000, backend.RoleEdit{Name: "tea", Permissions: backend.MayKick})
			return err
		},
			`POST /guilds/1000/roles {"color":0,"hoist":false,"mentionable":false,"name":"tea","permissions":"2"}`},
		// Only what changed: a color of two shades would go otherwise.
		{func() error { return s.EditRole(ctx, 1000, 7000, role) }, `PATCH /guilds/1000/roles/7000 {"mentionable":true}`},
		{func() error { return s.DeleteRole(ctx, 1000, 7000) }, `DELETE /guilds/1000/roles/7000`},
	} {
		if err := tt.do(); err != nil {
			t.Error(err)
		}
		if got := asked(); got != tt.want {
			t.Errorf("asked\n%s\nwant\n%s", got, tt.want)
		}
	}
	if e := s.Everyone(1000); e.ID != 1000 || !e.Permissions.Has(backend.MayView) || !e.Below {
		t.Errorf("everyone = %+v", e)
	}
}

func TestMemberRequests(t *testing.T) {
	m, s := connectTweaked(t, asOwner)
	asked := recorded(t, m, map[string]any{}, "PUT /guilds/1000/incident-actions", "PATCH /guilds/1000/members/{who}", "DELETE /guilds/1000/members/{who}", "PUT /guilds/1000/bans/{who}", "DELETE /guilds/1000/bans/{who}", "DELETE /invites/{code}")
	ctx := context.Background()
	for _, tt := range []struct {
		do   func() error
		want string
	}{
		{func() error { return s.SetRoles(ctx, 1000, 101, []backend.ID{7000}) }, `PATCH /guilds/1000/members/101 {"roles":["7000"]}`},
		{func() error { return s.SetRoles(ctx, 1000, 101, nil) }, `PATCH /guilds/1000/members/101 {"roles":[]}`},
		{func() error { return s.TimeOut(ctx, 1000, 101, 0) }, `PATCH /guilds/1000/members/101 {"communication_disabled_until":null}`},
		{func() error { return s.Kick(ctx, 1000, 101, "no tea, twice") }, `DELETE /guilds/1000/members/101 because no%20tea%2C%20twice`},
		{func() error { return s.Ban(ctx, 1000, 101, "", time.Hour) }, `PUT /guilds/1000/bans/101 {"delete_message_seconds":3600}`},
		{func() error { return s.Unban(ctx, 1000, 101) }, `DELETE /guilds/1000/bans/101`},
		{func() error { return s.RevokeInvite(ctx, "abc") }, `DELETE /invites/abc`},
		{func() error { return s.SetPauses(ctx, 1000, backend.Pauses{Invites: time.Unix(3600, 0)}) }, `PUT /guilds/1000/incident-actions {"dms_disabled_until":null,"invites_disabled_until":"1970-01-01T01:00:00Z"}`},
	} {
		if err := tt.do(); err != nil {
			t.Error(err)
		}
		if got := asked(); got != tt.want {
			t.Errorf("asked\n%s\nwant\n%s", got, tt.want)
		}
	}
	if err := s.TimeOut(ctx, 1000, 101, time.Hour); err != nil {
		t.Error(err)
	}
	until := strings.TrimSuffix(strings.TrimPrefix(asked(), `PATCH /guilds/1000/members/101 {"communication_disabled_until":"`), `"}`)
	if at, err := time.Parse(time.RFC3339, until); err != nil || time.Until(at) < 58*time.Minute || time.Until(at) > time.Hour {
		t.Errorf("timed out until %q", until)
	}
}

func TestInvitesAndBans(t *testing.T) {
	m, s := connectTweaked(t, asOwner)
	m.handle("GET /api/v9/guilds/1000/invites", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`[{"code":"abc","channel":{"id":"1002","name":"general","type":0},"inviter":{"id":"101","username":"marlow"},
			"uses":3,"max_uses":5,"max_age":3600,"temporary":false,"created_at":"2026-12-28T00:00:00.000000+00:00"},
			{"code":"def","channel":{"id":"1002","name":"general","type":0},"uses":0,"max_uses":0,"max_age":0,"created_at":"2026-12-28T00:00:00.000000+00:00"}]`))
	})
	m.handle("GET /api/v9/guilds/1000/bans", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`[{"reason":null,"user":{"id":"103","username":"hazel"}}]`))
	})
	ctx := context.Background()
	list, err := s.Invites(ctx, 1000)
	if err != nil || len(list) != 2 {
		t.Fatalf("invites = %+v, %v", list, err)
	}
	if in := list[0]; in.Code != "abc" || in.Channel != "general" || in.ChannelID != 1002 || in.By.ID != 101 || in.Uses != 3 || in.MaxUses != 5 ||
		!in.Expires.Equal(time.Date(2026, 12, 28, 1, 0, 0, 0, time.UTC)) {
		t.Errorf("the first = %+v", in)
	}
	if in := list[1]; !in.Expires.IsZero() || in.By.ID.Valid() {
		t.Errorf("the second = %+v", in)
	}
	if bans, err := s.Bans(ctx, 1000); err != nil || len(bans) != 1 || bans[0].User.ID != 103 || bans[0].Reason != "" {
		t.Errorf("bans = %+v, %v", bans, err)
	}
}

// What the account may do follows from its roles, and whom it may do it to
// from their order.
func TestStanding(t *testing.T) {
	const kick, admin = "2", "8"
	// The account holds a role in the middle of three.
	middle := func(perms string) func(map[string]any) {
		return func(ready map[string]any) {
			g := theGuild(ready)
			g["roles"] = append(g["roles"].([]any),
				map[string]any{"id": "7002", "name": "mine", "permissions": perms, "position": 2},
				map[string]any{"id": "7003", "name": "top", "permissions": "0", "position": 3})
			g["members"].([]any)[0].(map[string]any)["roles"] = []string{"7002"}
		}
	}
	for _, tt := range []struct {
		name       string
		tweak      func(map[string]any)
		kick, all  bool
		below      []bool // of the roles, the highest first
		over, high bool   // one with no role, one with the top role
	}{
		{"no role", nil, false, false, []bool{false}, false, false},
		{"owner", asOwner, true, true, []bool{true}, true, true},
		{"a role in the middle", middle(kick), true, false, []bool{false, false, true}, true, false},
		{"administrator", middle(admin), true, true, []bool{false, false, true}, true, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, s := connectTweaked(t, tt.tweak)
			may := s.Guilds()[0].May
			if may.Has(backend.MayKick) != tt.kick || may.Has(backend.MayAll) != tt.all || !may.Has(backend.MayView) {
				t.Errorf("may %b", may)
			}
			var below []bool
			for _, r := range s.Roles(1000) {
				below = append(below, r.Below)
			}
			if !slices.Equal(below, tt.below) {
				t.Errorf("roles below = %v, want %v", below, tt.below)
			}
			live := s.(*Session)
			if got := live.aboveMember(1000, 101, nil); got != tt.over {
				t.Errorf("above one with no role = %v", got)
			}
			if len(tt.below) == 3 {
				if got := live.aboveMember(1000, 101, []discord.RoleID{7003, 7000}); got != tt.high {
					t.Errorf("above one with the top role = %v", got)
				}
			}
			if tt.name != "owner" && live.aboveMember(1000, 999, nil) {
				t.Error("above the owner")
			}
		})
	}
}

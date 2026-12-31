package live

import (
	"context"
	"encoding/json"
	"slices"
	"testing"

	"github.com/diamondburned/arikawa/v3/discord"

	"github.com/abiriadev/ggdiko/internal/backend"
)

func TestPlaced(t *testing.T) {
	const text, voice, category = discord.GuildText, discord.GuildVoice, discord.GuildCategory
	ch := func(id, parent, position int, kind discord.ChannelType) discord.Channel {
		return discord.Channel{ID: discord.ChannelID(id), ParentID: discord.ChannelID(parent), Position: position, Type: kind}
	}
	// Two categories, with 13 hidden from the account.
	all := []discord.Channel{
		ch(1, 0, 0, category), ch(2, 0, 1, category),
		ch(11, 1, 0, text), ch(12, 1, 1, text), ch(13, 1, 2, text), ch(14, 1, 3, text), ch(21, 2, 4, text),
		ch(31, 2, 0, voice), ch(90, 11, 0, discord.GuildPublicThread),
	}
	in := func(ps ...backend.ID) (out []backend.Place) { // pairs of channel and category
		for i := 0; i < len(ps); i += 2 {
			out = append(out, backend.Place{ID: ps[i], Parent: ps[i+1]})
		}
		return out
	}
	for name, tt := range map[string]struct {
		order []backend.Place
		want  string
	}{
		"as it is":           {in(1, 0, 11, 1, 12, 1, 14, 1, 2, 0, 21, 2, 31, 2), `[]`},
		"swapped":            {in(1, 0, 12, 1, 11, 1, 14, 1, 2, 0, 21, 2, 31, 2), `[{"id":"12","position":0},{"id":"11","position":1}]`},
		"to the other":       {in(1, 0, 11, 1, 12, 1, 2, 0, 14, 2, 21, 2, 31, 2), `[{"id":"14","parent_id":"2","position":3}]`},
		"out of both":        {in(21, 0, 1, 0, 11, 1, 12, 1, 14, 1, 2, 0, 31, 2), `[{"id":"21","parent_id":null,"position":0},{"id":"11","position":1},{"id":"12","position":3},{"id":"14","position":4}]`},
		"categories swapped": {in(2, 0, 21, 2, 31, 2, 1, 0, 11, 1, 12, 1, 14, 1), `[{"id":"2","position":0},{"id":"1","position":1},{"id":"21","position":0},{"id":"11","position":1},{"id":"12","position":3},{"id":"14","position":4}]`},
	} {
		if got, _ := json.Marshal(placed(all, tt.order)); string(got) != tt.want {
			t.Errorf("%s: %s\nwant %s", name, got, tt.want)
		}
	}
}

func TestOneMove(t *testing.T) {
	stays := map[string]any{"id": "1", "position": 0}
	moves := func(id string) map[string]any { return map[string]any{"id": id, "position": 1, "parent_id": "9"} }
	for want, changes := range map[string][]map[string]any{
		`null`: {},
		`[[{"id":"1","position":0},{"id":"2","parent_id":"9","position":1}]]`: {stays, moves("2")},
		`[[{"id":"2","parent_id":"9","position":1}],[{"id":"3","parent_id":"9","position":1}],` +
			`[{"id":"1","position":0},{"id":"2","position":1},{"id":"3","position":1}]]`: {stays, moves("2"), moves("3")},
	} {
		if got, _ := json.Marshal(oneMove(changes)); string(got) != want {
			t.Errorf("%s\nwant %s", got, want)
		}
	}
}

func TestArrangeRequests(t *testing.T) {
	m, s := connectTweaked(t, func(ready map[string]any) {
		asOwner(ready)
		g := theGuild(ready)
		g["roles"] = append(g["roles"].([]any), map[string]any{"id": "7001", "name": "tea club", "permissions": "0", "position": 2})
	})
	asked := recorded(t, m, map[string]any{"user": map[string]any{"id": meID, "username": "juniper"}, "nick": "Junie", "avatar": "abc", "roles": []string{}},
		"PATCH /guilds/1000", "PATCH /guilds/1000/roles", "PATCH /guilds/1000/channels", "PATCH /guilds/1000/members/{who}",
		"POST /guilds/1000/emojis", "PATCH /guilds/1000/emojis/{id}", "DELETE /guilds/1000/emojis/{id}")
	ctx := context.Background()
	if got := s.Nickname(1000); got != "mik" {
		t.Errorf("nickname = %q", got)
	}
	picture := []byte("\x89PNG\r\n\x1a\n")
	for _, tt := range []struct {
		do   func() error
		want string
	}{
		{func() error { return s.SetGuildIcon(ctx, 1000, picture) }, `PATCH /guilds/1000 {"icon":"data:image/png;base64,iVBORw0KGgo="}`},
		{func() error { return s.SetGuildIcon(ctx, 1000, nil) }, `PATCH /guilds/1000 {"icon":null}`},
		{func() error { return s.MoveRoles(ctx, 1000, []backend.ID{7001, 7000}) }, "nothing"},
		{func() error { return s.MoveRoles(ctx, 1000, []backend.ID{7000, 7001}) }, `PATCH /guilds/1000/roles [{"id":"7000","position":2},{"id":"7001","position":1}]`},
		{func() error {
			return s.MoveChannels(ctx, 1000, []backend.Place{{ID: 1003}, {ID: 1004, Parent: 1003}, {ID: 1001}, {ID: 1002, Parent: 1001}, {ID: 1005, Parent: 1001}})
		}, `PATCH /guilds/1000/channels [{"id":"1003","position":0},{"id":"1001","position":1}]`},
		{func() error {
			return s.MoveChannels(ctx, 1000, []backend.Place{{ID: 1001}, {ID: 1002, Parent: 1001}, {ID: 1003}, {ID: 1004, Parent: 1003}, {ID: 1005, Parent: 1003, Sync: true}})
		}, `PATCH /guilds/1000/channels [{"id":"1005","lock_permissions":true,"parent_id":"1003","position":1}]`},
		{func() error { return s.SetNickname(ctx, 1000, 101, "") }, `PATCH /guilds/1000/members/101 {"nick":""}`},
		{func() error { return s.AddEmoji(ctx, 1000, "tea", picture) }, `POST /guilds/1000/emojis {"image":"data:image/png;base64,iVBORw0KGgo=","name":"tea"}`},
		{func() error { return s.RenameEmoji(ctx, 1000, 55, "cup") }, `PATCH /guilds/1000/emojis/55 {"name":"cup"}`},
		{func() error { return s.DeleteEmoji(ctx, 1000, 55) }, `DELETE /guilds/1000/emojis/55`},
	} {
		if err := tt.do(); err != nil {
			t.Error(err)
		}
		if got := asked(); got != tt.want {
			t.Errorf("asked %s\nwant %s", got, tt.want)
		}
	}
	// The account's own goes another way, and shows at once.
	named := heard[backend.MembersNamed](t, s, func() {
		if err := s.SetNickname(ctx, 1000, 100, "Junie"); err != nil {
			t.Error(err)
		}
	})
	if got := asked(); got != `PATCH /guilds/1000/members/@me {"nick":"Junie"}` {
		t.Errorf("asked %s", got)
	}
	if s.Nickname(1000) != "Junie" || named.Users[0].Name != "Junie" || named.Users[0].AvatarURL != "https://cdn.discordapp.com/guilds/1000/users/100/avatars/abc.png?size=128" {
		t.Errorf("then %q, told of %+v", s.Nickname(1000), named)
	}
}

// A category with nothing in it shows to one who can fill it alone.
func TestEmptyCategory(t *testing.T) {
	empty := func(ready map[string]any) {
		g := theGuild(ready)
		g["channels"] = append(g["channels"].([]any), map[string]any{"id": "1009", "guild_id": guildID, "name": "Garden", "type": 4, "position": 5})
	}
	listed := func(s backend.Session) bool {
		return slices.ContainsFunc(s.Channels(1000), func(c backend.Channel) bool { return c.ID == 1009 })
	}
	if _, s := connectTweaked(t, func(r map[string]any) { empty(r); asOwner(r) }); !listed(s) {
		t.Error("the owner does not see it")
	}
	if _, s := connectTweaked(t, empty); listed(s) {
		t.Error("a member sees it")
	}
}

func TestAuditLog(t *testing.T) {
	m, s := connectTweaked(t, asOwner)
	entry := func(id, action int, target any, changes []any, options map[string]any) map[string]any {
		return map[string]any{"id": backend.ID(id).String(), "user_id": meID, "target_id": target, "action_type": action, "changes": changes, "options": options}
	}
	change := func(key string, from, to any) any {
		return map[string]any{"key": key, "old_value": from, "new_value": to}
	}
	recorded(t, m, map[string]any{
		"users": []any{map[string]any{"id": meID, "username": "juniper"}, map[string]any{"id": "101", "username": "marlow"}},
		"audit_log_entries": []any{
			entry(20, 11, textID, []any{change("rate_limit_per_user", 0, 30), change("name", "lounge", "general"), change("flags", 0, 1)}, nil),
			entry(19, 12, "4444", []any{change("name", "old-room", nil), change("type", 0, nil), change("topic", "tea", nil)}, nil),
			entry(19, 11, "4444", []any{change("topic", nil, "tea")}, nil),
			entry(19, 14, "4445", nil, map[string]any{"id": roleID, "type": "0", "role_name": "maintainers"}),
			entry(19, 33, nil, nil, nil),
			entry(18, 25, "101", []any{change("$add", nil, []any{map[string]any{"id": roleID, "name": "maintainers"}})}, nil),
			entry(17, 14, textID, []any{change("deny", "0", "2048")}, map[string]any{"id": roleID, "type": "0", "role_name": "maintainers"}),
			entry(16, 30, "5555", []any{change("name", nil, "gone role"), change("color", nil, 0), change("hoist", nil, true)}, nil),
			entry(15, 72, "101", nil, map[string]any{"channel_id": textID, "count": "3"}),
			entry(14, 250, nil, nil, nil),
		},
	}, "GET /guilds/1000/audit-logs")
	got, err := s.AuditLog(context.Background(), 1000, 21)
	if err != nil {
		t.Fatal(err)
	}
	want := []struct {
		text  string
		lines []string
	}{
		{"changed the channel #general", []string{"Slow mode: off -> 30s", "Name: lounge -> general"}},
		{"deleted the channel #old-room", nil},
		{"changed the channel #old-room", []string{"Topic: tea"}},
		{"changed permissions of a deleted channel for maintainers", nil},
		{"changed the order of the roles", nil},
		{"changed the roles of marlow", []string{"Given: maintainers"}},
		{"changed permissions of #general for maintainers", []string{"Denied, added: Send Messages"}},
		{"created the role gone role", []string{"Shown apart: yes"}},
		{"deleted messages of marlow in #general", []string{"Count: 3"}},
		{"did something this client does not know (250)", nil},
	}
	if len(got) != len(want) {
		t.Fatalf("%d entries", len(got))
	}
	for i, w := range want {
		if got[i].Text != w.text || !slices.Equal(got[i].Changes, w.lines) || got[i].By.Name != "mik" {
			t.Errorf("entry %d = %+v, want %+v", i, got[i], w)
		}
	}
}

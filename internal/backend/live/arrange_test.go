package live

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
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
	why := func(e map[string]any, reason string) map[string]any { e["reason"] = reason; return e }
	recorded(t, m, map[string]any{
		"auto_moderation_rules": []any{map[string]any{"id": "77", "name": "Block Custom Words"}},
		"users":                 []any{map[string]any{"id": meID, "username": "juniper"}, map[string]any{"id": "101", "username": "marlow"}},
		"audit_log_entries": []any{
			entry(20, 11, textID, []any{change("rate_limit_per_user", 0, 30), change("name", "lounge", "general"), change("flags", 0, 1)}, nil),
			entry(19, 12, "4444", []any{change("name", "old-room", nil), change("type", 0, nil), change("topic", "tea", nil)}, nil),
			entry(19, 11, "4444", []any{change("topic", nil, "tea")}, nil),
			entry(19, 33, nil, nil, map[string]any{"count": "2"}),
			entry(18, 25, "101", []any{change("$add", nil, []any{map[string]any{"id": roleID, "name": "maintainers"}})}, nil),
			entry(17, 14, textID, []any{change("deny", "0", "34816")}, map[string]any{"id": roleID, "type": "0", "role_name": "maintainers"}),
			entry(16, 30, "5555", []any{change("name", nil, "gone role"), change("color", nil, 0), change("hoist", nil, true)}, nil),
			entry(15, 72, "101", nil, map[string]any{"channel_id": textID, "count": "3"}),
			entry(14, 26, nil, nil, map[string]any{"channel_id": voiceID, "count": "5", "unique_count": "2"}),
			entry(14, 250, nil, nil, nil),
			why(entry(13, 140, "77", []any{change("trigger_type", nil, 1), change("$add_keyword_filter", nil, []any{"teapot", "kettle"}),
				change("actions", nil, []any{map[string]any{"type": 1}, map[string]any{"type": 2}}), change("enabled", nil, true)}, nil), "tidy"),
			entry(12, 143, "101", nil, map[string]any{"channel_id": textID, "auto_moderation_rule_name": "Block Custom Words"}),
			entry(11, 1, guildID, []any{change("description", "Hats", nil)}, nil),
			entry(10, 1, guildID, []any{change("preferred_locale", "en-US", "de"), change("description", nil, "Hats")}, nil),
			entry(8, 163, "78", []any{change("id", nil, "78"), change("title", nil, "Hats?"), change("options", nil, []any{
				map[string]any{"id": "1", "title": "Felt", "channel_ids": []any{textID}, "role_ids": []any{roleID, "404"}}})}, nil),
			entry(7, 164, "78", []any{change("options",
				[]any{map[string]any{"id": "1", "title": "Felt", "channel_ids": []any{textID}}, map[string]any{"id": "2", "title": "Straw"}},
				[]any{map[string]any{"id": "1", "title": "Wool", "channel_ids": []any{}}})}, nil),
			entry(6, 191, guildID, []any{
				change("welcome_message", nil, map[string]any{"message": "Hi", "author_ids": []any{meID}}),
				change("new_member_actions", []any{map[string]any{"channel_id": "1", "title": "Read"}}, []any{map[string]any{"channel_id": "2", "title": "Say hi"}})}, nil),
			entry(9, 40, nil, []any{change("code", nil, "tea"), change("max_age", nil, 0), change("max_uses", nil, 0), change("uses", nil, 0), change("temporary", nil, false)}, nil),
		},
	}, "GET /guilds/1000/audit-logs")
	got, more, err := s.AuditLog(context.Background(), 1000, 21, backend.AuditFilter{By: 101, Action: 25})
	if err != nil || more {
		t.Fatal(err, more)
	}
	// A name or a value that stands out is between asterisks.
	words := func(list []backend.AuditWord) string {
		out := ""
		for _, w := range list {
			if w.Dot != 0 {
				w.Text = fmt.Sprintf("(%06x)", w.Dot&0xffffff)
			}
			if w.Strong {
				w.Text = "*" + w.Text + "*"
			}
			out += w.Text
		}
		return out
	}
	want := []struct {
		text  string
		lines []string
	}{
		{"juniper made changes to *#general*", []string{"Set slowmode to *30 seconds*", "Changed the name from *lounge* to *general*", "Changed channel settings"}},
		{"juniper removed *#old-room*", nil},
		{"juniper made changes to *#old-room*", []string{"Set the topic to *tea*"}},
		{"juniper moved *2 roles*", nil},
		{"juniper updated roles for *marlow*", []string{"*Added* a role: maintainers"}},
		{"juniper updated channel overrides for *#general*", []string{"*Denied* permissions for *maintainers*: Send Messages, Attach Files"}},
		{"juniper created the role *gone role*", []string{"With the name *gone role*", "With no color", "Hoisted"}},
		{"juniper deleted *3 messages* by *marlow* in *#general*", nil},
		{"juniper moved *2 users* to *General* (*5 actions*)", nil},
		{"juniper did something this client does not know (250)", nil},
		{"juniper created AutoMod rule *Block Custom Words*", []string{"With reason *tidy*", "Set the trigger type to *Block Custom Words*", "added keywords *'teapot', 'kettle'*", "Set actions to *Block message, Send alert*", "Enabled rule"}},
		{"AutoMod blocked a message sent by *marlow* in *#general*", nil},
		{"juniper made changes to *Maple Lodge*", []string{"Set the preferred locale to *Deutsch*", "Set the server description to *Hats*", "*Cleared* the server description"}},
		{"juniper created a new customization question", []string{"Set the title to empty", "Changed answers for customization question: Created answer *Felt*, with roles *@maintainers*, with channels *#general*"}},
		{"juniper updated the customization question *78*", []string{"Changed answers for customization question: Deleted answer *Straw*, Updated answer *Wool*, removed channels *#general*, Changed *title* from *Felt* to *Wool*"}},
		{"juniper updated the Server Guide for this server", []string{"Changed the welcome message: Change welcome message author from *None* to *juniper*, Change welcome message from *None* to *Hi*", "Changed the new member To Dos: Added To Do *Say hi*, Removed To Do *Read*"}},
		{"juniper created an invite *tea*", []string{"With code *tea*", "Which *never* expires", "Which has *unlimited* uses", "With temporary *off*"}},
	}
	for i, e := range got {
		if i >= len(want) {
			t.Errorf("more: %s", words(e.Text))
			continue
		}
		var lines []string
		for _, c := range e.Changes {
			line := words(c.Text)
			var under []string
			for _, part := range c.List {
				under = append(under, words(part.Text))
			}
			if len(under) > 0 {
				line += ": " + strings.Join(under, ", ")
			}
			lines = append(lines, line)
		}
		if words(e.Text) != want[i].text || !slices.Equal(lines, want[i].lines) || e.By.Username != "juniper" {
			t.Errorf("entry %d = %s %q, want %+v", i, words(e.Text), lines, want[i])
		}
	}
	if len(got) != len(want) {
		t.Errorf("%d entries", len(got))
	}
	// What is not told of has a number still, as in Discord.
	if q := got[13].Changes; q[0].No != 2 || q[1].No != 3 {
		t.Errorf("the details are numbered %d and %d", q[0].No, q[1].No)
	}
	// What was done to one thing again and again is one entry.
	if got[12].ID == got[12].Last {
		t.Error("the two changes of the server are not one")
	}
}

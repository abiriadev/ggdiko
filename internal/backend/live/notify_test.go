package live

import (
	"testing"

	"github.com/abiriadev/ggdiko/internal/backend"
)

func TestNotifies(t *testing.T) {
	const all, onlyMentions, nothing, inherit = 0, 1, 2, 3
	me := map[string]any{"mentions": []any{map[string]any{"id": meID, "username": "juniper"}}}
	role := map[string]any{"mention_roles": []string{roleID}}
	everyone := map[string]any{"mention_everyone": true}
	server := func(level int, more map[string]any, overrides ...any) map[string]any {
		out := map[string]any{"guild_id": guildID, "message_notifications": level, "channel_overrides": overrides}
		for k, v := range more {
			out[k] = v
		}
		return out
	}
	channel := func(id string, level int, muted bool) any {
		return map[string]any{"channel_id": id, "message_notifications": level, "muted": muted}
	}
	tests := []struct {
		name       string
		settings   map[string]any // nil for none
		serverOnly bool           // the server's own default is mentions only
		msg        map[string]any
		want       bool
		mentions   bool
	}{
		{name: "by default", want: true},
		{name: "the server's default", serverOnly: true},
		{name: "the server's default, mentioned", serverOnly: true, msg: me, want: true, mentions: true},
		{name: "left to the server's default", serverOnly: true, settings: server(inherit, nil)},
		{name: "all", settings: server(all, nil), want: true},
		{name: "mentions only", settings: server(onlyMentions, nil)},
		{name: "mentioned", settings: server(onlyMentions, nil), msg: me, want: true, mentions: true},
		{name: "role mentioned", settings: server(onlyMentions, nil), msg: role, want: true, mentions: true},
		{name: "roles left out", settings: server(onlyMentions, map[string]any{"suppress_roles": true}), msg: role},
		{name: "everyone", settings: server(onlyMentions, nil), msg: everyone, want: true, mentions: true},
		{name: "everyone left out", settings: server(onlyMentions, map[string]any{"suppress_everyone": true}), msg: everyone},
		{name: "nothing", settings: server(nothing, nil), msg: me, mentions: true},
		{name: "muted server", settings: server(all, map[string]any{"muted": true}), msg: me, mentions: true},
		{name: "muted channel", settings: server(all, nil, channel(textID, inherit, true)), msg: me, mentions: true},
		{name: "muted category", settings: server(all, nil, channel("1001", inherit, true))},
		{name: "channel over server", settings: server(nothing, nil, channel(textID, all, false)), want: true},
		{name: "channel like its server", settings: server(onlyMentions, nil, channel(textID, inherit, false))},
		{name: "silent", msg: map[string]any{"flags": 1 << 12}},
		{name: "own", msg: map[string]any{"author": map[string]any{"id": meID, "username": "juniper"}}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			m, s := connectTweaked(t, func(ready map[string]any) {
				if test.settings != nil {
					ready["user_guild_settings"] = []any{test.settings}
				}
				guild := ready["guilds"].([]any)[0].(map[string]any)
				if test.serverOnly {
					guild["default_message_notifications"] = 1
				}
				guild["members"].([]any)[0].(map[string]any)["roles"] = []string{roleID}
			})
			msg := m.add("101", "marlow", "hello")
			for k, v := range test.msg {
				msg[k] = v
			}
			ev := heard[backend.MessageCreated](t, s, func() { m.dispatch("MESSAGE_CREATE", msg) })
			if ev.Notify != test.want || ev.Message.MentionsMe != test.mentions || ev.GuildID != 1000 {
				t.Errorf("notify %v, mentions %v, in %v; want %v, %v, in 1000", ev.Notify, ev.Message.MentionsMe, ev.GuildID, test.want, test.mentions)
			}
		})
	}
}

func TestDirectMessageNotifies(t *testing.T) {
	m, s := connectMock(t)
	msg := m.add("101", "marlow", "hello")
	msg["channel_id"] = "3001"
	delete(msg, "guild_id")
	ev := heard[backend.MessageCreated](t, s, func() { m.dispatch("MESSAGE_CREATE", msg) })
	if !ev.Notify || ev.GuildID != backend.Home {
		t.Errorf("notify %v in %v", ev.Notify, ev.GuildID)
	}
}

// Unmuting a channel leaves it with the server's level, not with all
// messages.
func TestUnmutedChannelKeepsTheServersLevel(t *testing.T) {
	settings := func(overrides ...any) map[string]any {
		return map[string]any{"guild_id": guildID, "message_notifications": 1, "channel_overrides": overrides}
	}
	m, s := connectTweaked(t, func(ready map[string]any) {
		ready["user_guild_settings"] = []any{settings(map[string]any{"channel_id": textID, "message_notifications": 3, "muted": true})}
	})
	heard[backend.GuildsChanged](t, s, func() { m.dispatch("USER_GUILD_SETTINGS_UPDATE", settings()) })
	ev := heard[backend.MessageCreated](t, s, func() { m.dispatch("MESSAGE_CREATE", m.add("101", "marlow", "hello")) })
	if ev.Notify {
		t.Error("a message without a mention notifies")
	}
	if c := textChannel(s); c.Notify != backend.NotifyDefault {
		t.Errorf("a channel with no level of its own has %v", c.Notify)
	}
}

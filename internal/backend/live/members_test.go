package live

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/diamondburned/arikawa/v3/discord"

	"github.com/abiriadev/ggdiko/internal/backend"
)

const serverPicture = "https://cdn.discordapp.com/guilds/1000/users/101/avatars/abc123.png?size=128"

func marlow() map[string]any {
	return map[string]any{"user": map[string]any{"id": "101", "username": "marlow", "global_name": "Marlow", "avatar": "fff"}, "nick": "Mar", "avatar": "abc123", "roles": []string{}}
}

// History names accounts only, not the guild or how it knows them: the
// session asks for that.
func TestHistoryShowsServerProfiles(t *testing.T) {
	m, s := connectMock(t)
	m.members = map[string]any{"101": marlow()}
	for range 3 {
		msg := m.add("101", "marlow", "hi")
		delete(msg, "guild_id")
		msg["mentions"] = []any{map[string]any{"id": "101", "username": "marlow"}, map[string]any{"id": "102", "username": "clyde"}}
		msg["content"] = "<@101> and <@102>"
	}
	hook := m.add("103", "hook", "from a webhook")
	delete(hook, "guild_id")
	hook["webhook_id"] = "103"

	var page []backend.Message
	read := func() {
		var err error
		if page, err = s.Messages(context.Background(), 1002, 0, 50); err != nil {
			t.Fatal(err)
		}
	}
	named := heard[backend.MembersNamed](t, s, read)
	page = page[len(page)-4:]
	if page[0].Author.Name != "Marlow" {
		t.Errorf("before the answer the author is %+v", page[0].Author)
	}
	if named.GuildID != 1000 || len(named.Users) != 1 || named.Users[0].Name != "Mar" || named.Users[0].AvatarURL != serverPicture {
		t.Fatalf("told of %+v", named)
	}
	msg := page[0].Named(map[backend.ID]backend.User{101: named.Users[0]})
	if name, _ := msg.MentionName(backend.MentionUser, 101); msg.Author != named.Users[0] || name != "Mar" {
		t.Errorf("then shows %+v, %+v", msg.Author, msg.Mentions)
	}
	if name, _ := page[0].MentionName(backend.MentionUser, 101); name == "Mar" {
		t.Error("the message from before was changed too")
	}
	read()
	page = page[len(page)-4:]
	if page[0].Author != named.Users[0] {
		t.Errorf("read again, the author is %+v", page[0].Author)
	}
	// Each was asked for once, the one who is no member as well.
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.wanted) != 1 || !slices.Equal(m.wanted[0], []string{"101", "102"}) {
		t.Errorf("asked for %v", m.wanted)
	}
}

func TestMemberChanges(t *testing.T) {
	m, s := connectMock(t)
	got := heard[backend.MembersNamed](t, s, func() {
		ev := marlow()
		ev["guild_id"] = guildID
		m.dispatch("GUILD_MEMBER_UPDATE", ev)
	})
	if got.Users[0].Name != "Mar" || got.Users[0].AvatarURL != serverPicture {
		t.Errorf("told of %+v", got)
	}
	created := heard[backend.MessageCreated](t, s, func() {
		m.dispatch("MESSAGE_CREATE", m.add("101", "marlow", "hi"))
	})
	if created.Message.Author != got.Users[0] {
		t.Errorf("a new message is by %+v", created.Message.Author)
	}
}

func TestNewHere(t *testing.T) {
	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	ago := func(days int) discord.Timestamp { return discord.NewTimestamp(now.AddDate(0, 0, -days)) }
	old, young := discord.GuildID(discord.NewSnowflake(now.AddDate(-1, 0, 0))), discord.GuildID(discord.NewSnowflake(now.AddDate(0, 0, -3)))
	for name, tc := range map[string]struct {
		m     discord.Member
		guild discord.GuildID
		want  bool
	}{
		"new":               {discord.Member{Joined: ago(2)}, old, true},
		"long there":        {discord.Member{Joined: ago(9)}, old, false},
		"not known":         {discord.Member{}, old, false},
		"a bot":             {discord.Member{Joined: ago(2), User: discord.User{Bot: true}}, old, false},
		"back again":        {discord.Member{Joined: ago(2), Flags: discord.MemberFlagsDidRejoin}, old, false},
		"in a young server": {discord.Member{Joined: ago(2)}, young, false},
	} {
		if got := newHere(tc.m, tc.guild, now); got != tc.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}

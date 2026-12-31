package live

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/diamondburned/arikawa/v3/discord"

	"github.com/abiriadev/ggdiko/internal/backend"
)

func TestTagBook(t *testing.T) {
	const body = `[{"id":"9","author":{"id":"5","username":"ann","primary_guild":{"identity_guild_id":"77","identity_enabled":true,"tag":"TEA","badge":"abc"}}},
		{"id":"10","author":{"id":"6","username":"bo","primary_guild":null}},
		{"id":"11","author":{"id":"7","username":"cy","primary_guild":{"identity_guild_id":"77","identity_enabled":false,"tag":"OFF","badge":"x"}}}]`
	var b tagBook
	rest, err := io.ReadAll(b.read(io.NopCloser(strings.NewReader(body))))
	if err != nil || string(rest) != body {
		t.Fatalf("the body came back changed: %v", err)
	}
	got, ok := b.of(5)
	if !ok || got.text != "TEA" || got.badgeURL() != "https://cdn.discordapp.com/guild-tag-badges/77/abc.png?size=16" {
		t.Errorf("tag of 5: %+v %v", got, ok)
	}
	for _, id := range []uint64{6, 7} {
		if _, ok := b.of(discord.UserID(id)); ok {
			t.Errorf("%d has a tag", id)
		}
	}
	if !tagged("/api/v9/channels/1/messages") || tagged("/api/v9/users/@me") {
		t.Error("tagged tells the paths apart wrongly")
	}
}

// The tags of the account's servers come with signing in, and one of them
// is worn and taken off.
func TestWearTag(t *testing.T) {
	m, s := connectTweaked(t, func(ready map[string]any) {
		ready["guilds"].([]any)[0].(map[string]any)["profile"] = map[string]any{"tag": "TEA", "badge": "abc"}
	})
	tags := s.ServerTags()
	if len(tags) != 1 || tags[0].Guild != 1000 || tags[0].Text != "TEA" || !strings.HasSuffix(tags[0].Badge, "/1000/abc.png?size=16") {
		t.Fatalf("tags = %+v", tags)
	}
	var body string
	m.handle("PUT /api/v9/users/@me/clan", func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		body = strings.TrimSpace(string(data))
		worn := map[string]any{"identity_guild_id": nil, "identity_enabled": false, "tag": nil, "badge": nil}
		if strings.Contains(body, "true") {
			worn = map[string]any{"identity_guild_id": guildID, "identity_enabled": true, "tag": "TEA", "badge": "abc"}
		}
		writeJSON(w, map[string]any{"id": s.Me().ID.String(), "username": "ann", "primary_guild": worn})
	})
	heard[backend.SelfChanged](t, s, func() {
		if err := s.WearTag(t.Context(), 1000); err != nil {
			t.Error(err)
		}
	})
	if body != `{"identity_enabled":true,"identity_guild_id":"1000"}` {
		t.Errorf("asked for %s", body)
	}
	if me := s.Me(); me.Tag != "TEA" || me.TagGuild != 1000 {
		t.Errorf("wears %q of %d", me.Tag, me.TagGuild)
	}
	if err := s.WearTag(t.Context(), backend.Home); err != nil || body != `{"identity_enabled":false,"identity_guild_id":null}` {
		t.Errorf("asked for %s, %v", body, err)
	}
	if me := s.Me(); me.Tag != "" || me.TagGuild.Valid() {
		t.Errorf("still wears %q", me.Tag)
	}
}

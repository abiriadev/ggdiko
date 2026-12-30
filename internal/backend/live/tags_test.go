package live

import (
	"io"
	"strings"
	"testing"

	"github.com/diamondburned/arikawa/v3/discord"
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

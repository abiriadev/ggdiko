package app

import (
	"context"
	"testing"

	"github.com/abiriadev/ggdiko/internal/backend/fake"
)

func TestBoosts(t *testing.T) {
	h := ready(t, desktop)
	h.p.Tap("Server Boosts")
	h.see("Level 3")
	h.wait("the page", func() bool { return h.p.Read(h.m.Page) == PageBoosts })
	h.shot("boosts", desktop)

	// The bar shows once the server asks for it, and leads there too.
	if h.has("Server Boosts: 3") {
		t.Error("a bar nobody asked for")
	}
	was, err := h.s.GuildSettings(context.Background(), fake.DemoGuild)
	if err != nil {
		t.Fatal(err)
	}
	now := was
	now.BoostBar = true
	if err := h.s.SetGuildSettings(context.Background(), fake.DemoGuild, was, now); err != nil {
		t.Fatal(err)
	}
	h.wait("the bar", func() bool { h.p.Frame(); return h.has("Server Boosts: 3") })
	h.open(fake.DemoGeneral)
	h.shot("boost-bar", desktop)
	h.p.Tap("Server Boosts: 3")
	h.wait("the page again", func() bool { return h.p.Read(h.m.Page) == PageBoosts })
}

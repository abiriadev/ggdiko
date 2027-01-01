package app

import (
	"slices"
	"testing"

	"github.com/ironpark/ggui"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/backend/fake"
)

func TestSpoilersShowOneByOne(t *testing.T) {
	h := ready(t, desktop)
	h.s.Receive(fake.DemoGeneral, backend.Message{Author: fake.DemoFriend, Content: "||one|| and ||two with *more*||\n> ||three||"})
	covered := func() int {
		n := 0
		for _, f := range h.p.FindAll("") {
			if f.Label == "Spoiler" {
				n++
			}
		}
		return n
	}
	// The second is of two runs of text.
	h.wait("the spoilers", func() bool { return covered() == 4 })
	h.shot("spoilers", desktop)
	first, _ := h.p.Find("Spoiler")
	h.p.Click(first.Center())
	h.wait("the first alone to show", func() bool { return covered() == 3 })
	second, _ := h.p.Find("Spoiler")
	h.p.Click(second.Center())
	h.wait("the whole second to show", func() bool { return covered() == 1 })
	h.shot("spoilers-shown", desktop)
}

func TestEmojiCard(t *testing.T) {
	h := ready(t, desktop)
	h.s.Receive(fake.DemoGeneral, backend.Message{Author: fake.DemoFriend, Content: "look: \U0001F440 <:teapot:9001> <:lost:77>"})
	at := func(name string) ggui.Point {
		t.Helper()
		var found ggui.Point
		h.wait("the emoji "+name, func() bool {
			for _, n := range h.p.Semantics().All() {
				if n.Name == name {
					found = n.Rect.Center()
				}
			}
			return found != ggui.Point{}
		})
		return found
	}
	eyes := at("\U0001F440\uFE0F")
	h.p.Move(eyes)
	h.see("Click to learn more")
	h.shot("emoji-tip", desktop)
	h.p.Click(eyes)
	h.see("A default emoji. You can use this emoji everywhere on Discord.")
	h.shot("emoji-card", desktop)
	h.p.Key("escape")
	h.gone("A default emoji. You can use this emoji everywhere on Discord.")
	h.p.Click(at(":teapot:"))
	h.see("Get this emoji from")
	h.see("Join Server")
	h.shot("emoji-card-server", desktop)
	h.p.Key("escape")
	h.gone("Join Server")
	h.p.Click(at(":lost:"))
	h.see("This emoji is from a server that is either invite-only or unavailable. Learn more about using custom emoji.")
}

func TestLeavingDiscord(t *testing.T) {
	h := ready(t, desktop)
	var opened []string
	old := openURL
	openURL = func(address string) { opened = append(opened, address) }
	defer func() { openURL = old }()
	h.s.Receive(fake.DemoGeneral, backend.Message{Author: fake.DemoFriend, Content: "[words](https://example.org/a/path) https://example.com/plain [help](https://support.discord.com/x)"})
	h.named("words")
	// An address that is all there is to read, and Discord's own, are
	// followed at once.
	h.p.Tap("https://example.com/plain")
	h.p.Tap("help")
	h.wait("two addresses", func() bool {
		return slices.Equal(opened, []string{"https://example.com/plain", "https://support.discord.com/x"})
	})
	h.p.Tap("words")
	h.see("This link is taking you to the following website")
	h.shot("leaving", desktop)
	h.p.Tap("Trust example.org links from now on")
	h.p.Tap("Visit Site")
	h.wait("the address", func() bool { return len(opened) == 3 && opened[2] == "https://example.org/a/path" })
	h.gone("Visit Site")
	h.p.Tap("words")
	h.wait("no question again", func() bool { return len(opened) == 4 })
	if got := h.p.Read(h.m.Prefs()).Trusted; !slices.Equal(got, []string{"example.org"}) {
		t.Errorf("trusted: %v", got)
	}
}

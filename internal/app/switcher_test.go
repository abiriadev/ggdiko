package app

import (
	"testing"

	"github.com/ironpark/ggui"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/backend/fake"
)

func TestSwitchPlaces(t *testing.T) {
	h := ready(t, desktop)
	names := func(q string) []string {
		var out []string
		for _, p := range switchPlaces(h.s, q, fake.DemoGuild) {
			out = append(out, p.name())
		}
		return out
	}
	if got := names("gen"); len(got) == 0 || got[0] != "general" {
		t.Errorf("gen finds %q", got)
	}
	for _, p := range switchPlaces(h.s, "@", fake.DemoGuild) {
		if p.guild.ID != backend.Home {
			t.Errorf("@ finds %q of a server", p.name())
		}
	}
	for _, p := range switchPlaces(h.s, "*", fake.DemoGuild) {
		if p.channel.ID.Valid() {
			t.Errorf("* finds the channel %q", p.name())
		}
	}
	if got := names("no such place anywhere"); len(got) != 0 {
		t.Errorf("found %q", got)
	}
}

func TestQuickSwitcher(t *testing.T) {
	h := ready(t, desktop)
	h.p.Do(h.m.OpenSwitcher)
	h.named("Quick switcher")
	h.shot("switcher", desktop)
	h.p.Tap("Quick switcher")
	h.p.Text("rand")
	h.see("random")
	h.shot("switcher-typed", desktop)
	h.p.Key("enter")
	h.wait("the channel", func() bool { return h.p.Read(h.m.Channel) == fake.DemoRandom })
	if _, ok := h.p.Find("Quick switcher"); ok {
		t.Error("the switcher stayed open")
	}
	// A place of another server shows that server.
	h.p.Do(h.m.OpenSwitcher)
	h.p.Tap("Quick switcher")
	h.p.Text("#라운")
	h.p.Key("enter")
	h.wait("the other server", func() bool { return h.p.Read(h.m.Guild) != fake.DemoGuild && h.p.Read(h.m.Current).Name == "라운지" })
}

func TestShortcuts(t *testing.T) {
	h := ready(t, desktop)
	for _, group := range shortcuts {
		for _, k := range group.keys {
			if _, err := ggui.ParseChord(k.chord); err != nil {
				t.Errorf("%s: %v", k.chord, err)
			}
		}
	}
	// The channels in turn, and those with something unread.
	h.p.Key("alt+down")
	h.wait("the next channel", func() bool { return h.p.Read(h.m.Channel) == fake.DemoRandom })
	h.p.Key("alt+up")
	h.wait("the channel before", func() bool { return h.p.Read(h.m.Channel) == fake.DemoGeneral })
	h.p.Key("ctrl+alt+down")
	h.wait("the next server", func() bool { return h.p.Read(h.m.Guild) != fake.DemoGuild })
	// Back through what was shown, and forward again.
	next := h.p.Read(h.m.Guild)
	h.p.Key("alt+left")
	h.wait("the place before", func() bool { return h.p.Read(h.m.Guild) == fake.DemoGuild && h.p.Read(h.m.Channel) == fake.DemoGeneral })
	h.p.Key("alt+left")
	h.wait("the one before that", func() bool { return h.p.Read(h.m.Channel) == fake.DemoRandom })
	h.p.Key("alt+right")
	h.p.Key("alt+right")
	h.wait("the way forward", func() bool { return h.p.Read(h.m.Guild) == next })
	h.p.Key("ctrl+alt+right")
	h.wait("the direct messages", func() bool { return h.p.Read(h.m.Guild) == backend.Home })
	h.p.Key("ctrl+alt+right")
	h.wait("the server last shown", func() bool { return h.p.Read(h.m.Guild) == next })
	h.p.Key("alt+left")
	h.p.Do(func(u ggui.UI) { h.m.SelectGuild(u, fake.DemoGuild); h.m.SelectChannel(u, fake.DemoGeneral) })
	for _, k := range []struct {
		chord string
		open  *ggui.StateValue[bool]
	}{{"ctrl+p", h.m.pinsOpen}, {"ctrl+i", h.m.inboxOpen}, {"ctrl+e", h.m.emojiOpen}, {"ctrl+g", h.m.gifsOpen}, {"ctrl+s", h.m.stickersOpen}} {
		h.p.Key(k.chord)
		h.wait(k.chord+" to open", func() bool { return h.p.Read(k.open) })
		h.p.Key("escape")
		h.wait(k.chord+" to close", func() bool { return !h.p.Read(k.open) })
	}
	h.p.Key("ctrl+f")
	h.p.Text("tea")
	h.wait("the search field to take the keys", func() bool { return h.p.Read(h.m.SearchDraft) == "tea" })
	h.p.Key("escape")
	h.p.Key("ctrl+slash")
	h.see("Previous unread channel")
	h.shot("shortcuts", desktop)
}

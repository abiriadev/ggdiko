package app

import (
	"slices"
	"testing"
	"time"

	"github.com/ironpark/ggui"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/backend/fake"
)

// places are the channels a listing has in a part, by their names.
func places(chs []backend.Channel) []string {
	out := []string{}
	for _, c := range chs {
		out = append(out, c.Name)
	}
	return out
}

func TestListChannels(t *testing.T) {
	category := func(id backend.ID, name string) backend.Channel {
		return backend.Channel{ID: id, Name: name, Kind: backend.KindCategory}
	}
	in := func(parent, id backend.ID, name string, change func(*backend.Channel)) backend.Channel {
		c := backend.Channel{ID: id, ParentID: parent, Name: name}
		if change != nil {
			change(&c)
		}
		return c
	}
	followed := func(c *backend.Channel) { c.Followed = true }
	talks := func(c *backend.Channel) { c.Kind = backend.KindVoice }
	thread := func(c *backend.Channel) { c.Kind, c.Unread = backend.KindThread, true }
	all := []backend.Channel{
		in(0, 1, "rules", followed), in(0, 2, "news", func(c *backend.Channel) { c.Resource = true }),
		category(10, "Text"), in(10, 11, "general", followed), in(10, 12, "random", nil), in(12, 13, "a thread", thread),
		in(10, 14, "asked", func(c *backend.Channel) { c.Mentions = 2 }), in(10, 15, "top", func(c *backend.Channel) { c.Top, c.Followed = true, true }),
		category(20, "Voice"), in(20, 21, "Lounge", talks),
		category(30, "Quiet"), in(30, 31, "dust", nil),
	}
	m := &Model{}
	some := backend.Guild{ID: 9, Guided: true, Follows: true}
	check := func(what string, got []backend.Channel, want ...string) {
		t.Helper()
		if !slices.Equal(places(got), want) {
			t.Errorf("%s: %v, want %v", what, places(got), want)
		}
	}
	l := m.listChannels(some, all, false, false, nil, 0)
	check("pinned", l.pinned, "top")
	check("offered", l.offered, "a thread", "asked")
	check("main", l.main, "rules", "Text", "general")
	check("voices", l.voices)
	if !l.hidden {
		t.Error("nothing tells of the voice channels put away")
	}
	l = m.listChannels(some, all, false, true, nil, 12)
	check("with the shown one", l.offered, "random", "a thread", "asked")
	check("voices listed", l.voices, "Voice", "Lounge")
	l = m.listChannels(backend.Guild{ID: 9}, all, false, false, nil, 0)
	check("all of them", l.main, "rules", "news", "Text", "general", "random", "a thread", "asked", "Voice", "Lounge", "Quiet", "dust")
	if len(l.offered) != 0 || l.hidden {
		t.Errorf("a server that lists all offers %v", l.offered)
	}
}

// A community's channels are followed one by one, and an event that goes on
// is over them.
func TestFollowChannels(t *testing.T) {
	size := ggui.Sz(1280, 800)
	h := ready(t, size)
	h.s.SetEvents(fake.DemoGuild,
		backend.GuildEvent{ID: 9501, Name: "Kettle hour", Start: time.Now(), Channel: fake.DemoVoice, Live: true},
		backend.GuildEvent{ID: 9502, Name: "Walk by the lake", Start: time.Now().Add(time.Hour), Where: "The lake"})
	h.p.Tap("Channels & Roles")
	h.p.Tap("Browse Channels")
	h.named("Follow general")
	// With the first that is left out the others are followed.
	h.p.Tap("Follow tea-room")
	h.wait("the channel gone", func() bool { return h.p.Read(h.m.Guilds)[0].Follows && !h.channelNamed("tea-room").Followed })
	if !h.channelNamed("general").Followed || !h.channelNamed("ggui").Followed {
		t.Error("the others are not followed")
	}
	if _, ok := h.p.Find("tea-room"); ok {
		t.Error("a channel that is not followed is listed")
	}
	h.p.Settle(200 * time.Millisecond)
	h.shot("browse-followed", size)
	h.p.Tap("Follow Text Channels")
	h.wait("the category followed", func() bool { return h.channelNamed("Text Channels").Followed })
	h.named("tea-room")
	h.p.Tap("Follow Text Channels")
	h.wait("the category left", func() bool { return !h.channelNamed("Text Channels").Followed })

	// What goes on is told over the channels, until it is put away.
	h.see("Live Now")
	h.p.Tap("general")
	h.p.Settle(200 * time.Millisecond)
	h.shot("event-banner", size)
	h.p.Tap("Close")
	h.wait("the notice gone", func() bool { _, ok := h.p.FindText("Live Now"); return !ok })
	h.p.Do(func(u ggui.UI) { u.Set(h.m.HideMuted, map[backend.ID]bool{}) })

	voice := h.channelNamed("General")
	h.p.Do(func(u ggui.UI) { h.m.followChannel(u, fake.DemoGuild, voice.ID, false) })
	h.wait("the voice channel left", func() bool { return !h.channelNamed("General").Followed })
	h.p.Do(func(u ggui.UI) { h.m.toggleVoices(u) })
	h.p.Settle(200 * time.Millisecond)
	h.p.Do(func(u ggui.UI) { h.m.listAll(fake.DemoGuild, true) })
	h.wait("all channels listed", func() bool { return !h.p.Read(h.m.Guilds)[0].Follows })
}

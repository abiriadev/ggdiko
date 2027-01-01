package app

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ironpark/ggui"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/backend/fake"
)

// The list of the server these rules were read off in Discord: two channels
// in no category, one in the first, two to talk in in the second, and a
// category with nothing in it.
const (
	saucers backend.ID = iota + 1
	kettles
	textual
	general
	vocal
	lounge
	workshop
	backRoom
)

func dragList() []backend.Channel {
	return []backend.Channel{
		{ID: saucers, Kind: backend.KindText},
		{ID: kettles, Kind: backend.KindText},
		{ID: textual, Kind: backend.KindCategory},
		{ID: general, ParentID: textual, Kind: backend.KindText},
		{ID: vocal, Kind: backend.KindCategory},
		{ID: lounge, ParentID: vocal, Kind: backend.KindVoice},
		{ID: workshop, ParentID: vocal, Kind: backend.KindVoice},
		{ID: backRoom, Kind: backend.KindCategory},
	}
}

var dragNames = []string{"", "saucers", "kettles", "[Text]", "general", "[Voice]", "Lounge", "Workshop", "[Back Room]"}

func dragText(order []backend.Place) string {
	var out []string
	for _, p := range order {
		out = append(out, dragNames[p.ID])
	}
	return strings.Join(out, " ")
}

func TestDropChannels(t *testing.T) {
	const still = "stays"
	for _, c := range []struct {
		moved, onto backend.ID
		want        string // the order after, or nothing where it cannot be dropped
	}{
		{kettles, saucers, "kettles saucers [Text] general [Voice] Lounge Workshop [Back Room]"},
		{kettles, kettles, still},
		{kettles, textual, "saucers [Text] kettles general [Voice] Lounge Workshop [Back Room]"},
		{kettles, general, "saucers [Text] general kettles [Voice] Lounge Workshop [Back Room]"},
		{kettles, vocal, "saucers [Text] general [Voice] kettles Lounge Workshop [Back Room]"},
		{kettles, lounge, ""},
		{kettles, backRoom, "saucers [Text] general [Voice] Lounge Workshop [Back Room] kettles"},
		{general, saucers, "general saucers kettles [Text] [Voice] Lounge Workshop [Back Room]"},
		{general, textual, "saucers kettles general [Text] [Voice] Lounge Workshop [Back Room]"},
		{workshop, saucers, ""},
		{workshop, textual, "saucers kettles Workshop [Text] general [Voice] Lounge [Back Room]"},
		{workshop, general, ""},
		{workshop, vocal, "saucers kettles [Text] general Workshop [Voice] Lounge [Back Room]"},
		{workshop, lounge, "saucers kettles [Text] general [Voice] Workshop Lounge [Back Room]"},
		{workshop, backRoom, "saucers kettles [Text] general [Voice] Lounge [Back Room] Workshop"},
		{vocal, saucers, ""},
		{vocal, textual, "saucers kettles [Voice] Lounge Workshop [Text] general [Back Room]"},
		{vocal, general, ""},
		{vocal, workshop, ""},
		{vocal, backRoom, "saucers kettles [Text] general [Back Room] [Voice] Lounge Workshop"},
		{textual, vocal, ""},
		{textual, lounge, ""},
		{textual, workshop, "saucers kettles [Voice] Lounge Workshop [Text] general [Back Room]"},
	} {
		list := dragList()
		ref, parent, ok := dropSpot(list, c.moved, c.onto)
		got := ""
		if ok {
			got = still
			if order := rearranged(list, c.moved, ref, parent); order != nil {
				got = dragText(order)
			}
		}
		if got != c.want {
			t.Errorf("%s onto %s: %q, want %q", dragNames[c.moved], dragNames[c.onto], got, c.want)
		}
	}
}

// channelNames are the channels as the client lists them.
func (h *harness) channelNames() string {
	var out []string
	for _, c := range h.p.Read(h.m.Channels) {
		if c.Kind == backend.KindCategory {
			out = append(out, "["+c.Name+"]")
		} else if c.Kind != backend.KindThread {
			out = append(out, c.Name)
		}
	}
	return strings.Join(out, " ")
}

func TestChannelDrag(t *testing.T) {
	tall := ggui.Size{W: 1100, H: 860}
	h := ready(t, tall)
	at := func(name string) ggui.Point {
		t.Helper()
		h.p.Frame()
		n, ok := h.p.Find(name)
		if !ok {
			t.Fatalf("no %s in the list", name)
		}
		return n.Rect.Center()
	}
	hold := func(from, to string) ggui.Point {
		a, b := at(from), at(to)
		h.p.Press(a)
		for i := 1; i <= 6; i++ {
			f := float64(i) / 6
			h.p.Move(ggui.Pt(a.X+(b.X-a.X)*f, a.Y+(b.Y-a.Y)*f))
		}
		h.p.Frame()
		return b
	}
	drag := func(from, to, want string) {
		t.Helper()
		h.p.Release(hold(from, to))
		h.wait(from+" at its new place", func() bool { h.p.Frame(); return h.channelNames() == want })
	}
	// Down onto the one after it, and back up onto the first.
	drag("random", "tea-room", "[Text Channels] general tea-room random [Development] ggui announcements releases ideas [Voice Channels] General")
	drag("random", "general", "[Text Channels] random general tea-room [Development] ggui announcements releases ideas [Voice Channels] General")
	// Into another category, first by its heading.
	drag("random", "Fold Development", "[Text Channels] general tea-room [Development] random ggui announcements releases ideas [Voice Channels] General")

	// What is written in goes nowhere among those to talk in, which are
	// dim meanwhile.
	was := h.channelNames()
	to := hold("random", "General")
	h.shot("channel-held", tall)
	h.p.Release(to)
	h.p.Frame()
	if got := h.channelNames(); got != was || h.p.Read(h.m.chanHeld) != (channelDrag{}) {
		t.Errorf("order = %s, held %v", got, h.p.Read(h.m.chanHeld))
	}

	// A category takes its channels along.
	to = hold("Fold Voice Channels", "Fold Text Channels")
	h.shot("category-held", tall)
	h.p.Release(to)
	h.wait("the category over the other", func() bool {
		h.p.Frame()
		return h.channelNames() == "[Voice Channels] General [Text Channels] general tea-room [Development] random ggui announcements releases ideas"
	})
}

// TestDragScrolls holds a channel at the bottom of a list with more in it.
func TestDragScrolls(t *testing.T) {
	h := ready(t, ggui.Size{W: 1100, H: 560})
	h.p.Frame()
	n, _ := h.p.Find("general")
	at := n.Rect.Center()
	h.p.Press(at)
	h.p.Move(at.Add(ggui.Pt(0, 10)))
	edge := ggui.Pt(at.X, 560-60-8-10)
	h.p.Move(edge)
	ends := func() float64 {
		n, _ := h.p.Find("General")
		return n.Rect.Origin.Y + n.Rect.Size.H
	}
	for i := range 120 {
		// The probe hands out a pointer only as it moves, where a window
		// does with every frame.
		h.p.Move(edge.Add(ggui.Pt(float64(i%2), 0)))
		h.p.Advance(time.Second / 60)
	}
	h.shot("channel-edge", ggui.Size{W: 1100, H: 560})
	if got := ends(); got > 560-60 {
		t.Errorf("the last channel ends at %v, under the account's panel", got)
	}
	h.p.Release(edge)
}

// TestSyncPermissions asks what becomes of the permissions of a channel
// that had those of the category it leaves.
func TestSyncPermissions(t *testing.T) {
	h := ready(t, desktop)
	chans := h.p.Read(h.m.Channels)
	dev := chans[slices.IndexFunc(chans, func(c backend.Channel) bool { return c.Name == "Development" })]
	if err := h.s.SetOverwrite(context.Background(), dev.ID, backend.Overwrite{ID: fake.DemoGuild, Deny: backend.MayView}); err != nil {
		t.Fatal(err)
	}
	parent := func() backend.ID {
		for _, c := range h.s.Channels(fake.DemoGuild) {
			if c.ID == fake.DemoRandom {
				return c.ParentID
			}
		}
		return 0
	}
	drop := func() {
		h.p.Do(func(u ggui.UI) { h.m.dropChannel(u, channelDrag{fake.DemoRandom, backend.KindText}, dev.ID) })
	}
	before := parent()
	drop()
	h.named("Sync Permissions")
	h.shot("channel-sync", desktop)
	h.p.Tap("Close")
	h.gone("Sync Permissions")
	if parent() != before {
		t.Error("the channel was moved")
	}
	drop()
	h.p.Tap("Sync Permissions")
	h.wait("the channel in the category", func() bool { return parent() == dev.ID })
	if o := h.s.Overwrites(fake.DemoRandom); len(o) == 0 || o[0].Deny != backend.MayView {
		t.Errorf("its permissions are %+v", o)
	}
}

// TestMoveMenu moves channels and categories from their menus, and says why
// where they cannot be moved.
func TestMoveMenu(t *testing.T) {
	tall := ggui.Size{W: 1100, H: 900}
	h := ready(t, tall)
	order := func(want string) {
		t.Helper()
		h.wait("the order "+want, func() bool { h.p.Frame(); return h.channelNames() == want })
	}
	option := func(name string) {
		t.Helper()
		h.wait(name, func() bool { _, ok := h.p.FindSemantics(ggui.RoleMenuItem, name); return ok })
	}
	h.rightClick("random")
	h.p.Tap("Move to...")
	option("First in Category")
	h.p.Tap("Category")
	option("Uncategorized")
	h.shot("channel-move", tall)
	h.p.Tap("Development")
	order("[Text Channels] general tea-room [Development] ggui announcements releases ideas random [Voice Channels] General")
	h.rightClick("random")
	h.p.Tap("Move to...")
	h.p.Tap("First in Category")
	order("[Text Channels] general tea-room [Development] random ggui announcements releases ideas [Voice Channels] General")
	h.rightClick("random")
	h.p.Tap("Move to...")
	h.p.Tap("Category")
	h.p.Tap("Uncategorized")
	order("random [Text Channels] general tea-room [Development] ggui announcements releases ideas [Voice Channels] General")
	h.rightClick("Fold Development")
	h.p.Tap("Move to...")
	h.p.Tap("First in List")
	order("random [Development] ggui announcements releases ideas [Text Channels] general tea-room [Voice Channels] General")

	// A pinned one stays where it is until it is not pinned.
	pull := func(name string) {
		t.Helper()
		h.p.Frame()
		n, ok := h.p.Find(name)
		if !ok {
			t.Fatalf("no %s in the list", name)
		}
		at := n.Rect.Center()
		h.p.Press(at)
		for i := 1; i <= 4; i++ {
			h.p.Move(at.Add(ggui.Pt(0, float64(8*i))))
		}
		h.p.Release(at.Add(ggui.Pt(0, 32)))
	}
	was := h.channelNames()
	h.rightClick("tea-room")
	h.p.Tap("Pin Channel to Top")
	h.wait("the channel pinned", func() bool { return h.channelNamed("tea-room").Top })
	h.rightClick("tea-room")
	h.named("Unpin Channel")
	if h.has("Move to...") {
		t.Error("a pinned channel can be moved")
	}
	h.p.Key("escape")
	pull("tea-room")
	h.see("Trying to reorder a pinned channel?")
	h.shot("channel-pinned", tall)
	h.p.Tap("Unpin Channel")
	h.wait("the channel not pinned", func() bool { return !h.channelNamed("tea-room").Top })

	// So does every one where only some are listed, which is said until
	// it is not to be said again.
	if err := h.s.FollowSome(context.Background(), fake.DemoGuild, true); err != nil {
		t.Fatal(err)
	}
	h.wait("some channels listed", func() bool { return h.p.Read(h.m.Guilds)[0].Follows })
	pull("general")
	h.see("Trying to reorder channels?")
	h.shot("channel-order", tall)
	h.p.Tap("Don't show again")
	h.p.Tap("Take Me There")
	h.named("Show All Channels")
	h.p.Key("escape")
	h.gone("Show All Channels")
	pull("general")
	h.p.Settle(time.Second)
	if h.has("Trying to reorder channels?") || h.channelNames() != was {
		t.Errorf("it is said again, or the order is %s", h.channelNames())
	}
}

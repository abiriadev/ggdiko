package app

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/ironpark/ggui"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/backend/fake"
)

// railText writes a rail as "1 [2 3] 4": a folder in brackets.
func railText(entries []backend.RailEntry) string {
	var parts []string
	for _, e := range entries {
		ids := make([]string, len(e.Guilds))
		for i, id := range e.Guilds {
			ids[i] = fmt.Sprint(uint64(id))
		}
		text := strings.Join(ids, " ")
		if e.Folder.ID != 0 {
			text = "[" + text + "]"
		}
		parts = append(parts, text)
	}
	return strings.Join(parts, " ")
}

func TestArrangeRail(t *testing.T) {
	// 1, a folder 7 of 2 and 3, and 4.
	rail := []backend.RailEntry{
		{Guilds: []backend.ID{1}},
		{Folder: backend.Folder{ID: 7, Name: "pair"}, Guilds: []backend.ID{2, 3}},
		{Guilds: []backend.ID{4}},
	}
	guild := func(id backend.ID) railDrag { return railDrag{guild: id} }
	on := func(id backend.ID) railSpot { return railSpot{guild: id} }
	folder := railSpot{folder: 7}
	for _, c := range []struct {
		name  string
		drag  railDrag
		to    railSpot
		where railDrop
		want  string
	}{
		{"a server before another", guild(4), on(1), dropBefore, "4 1 [2 3]"},
		{"a server after another", guild(1), on(4), dropAfter, "[2 3] 4 1"},
		{"a server onto another makes a folder", guild(4), on(1), dropInto, "[1 4] [2 3]"},
		{"a server onto a folder joins it", guild(1), folder, dropInto, "[2 3 1] 4"},
		{"a server before a folder", guild(4), folder, dropBefore, "1 4 [2 3]"},
		{"a server after a folder", guild(1), folder, dropAfter, "[2 3] 1 4"},
		{"a server between those of a folder", guild(4), on(3), dropBefore, "1 [2 4 3]"},
		{"a server after the last of a folder", guild(1), on(3), dropAfter, "[2 3 1] 4"},
		{"a server within its folder", guild(3), on(2), dropBefore, "1 [3 2] 4"},
		{"a server out of its folder", guild(3), on(4), dropAfter, "1 [2] 4 3"},
		{"a server onto one of its folder goes after it", guild(2), on(3), dropInto, "1 [3 2] 4"},
		{"a folder before a server", railDrag{folder: 7}, on(1), dropBefore, "[2 3] 1 4"},
		{"a folder onto a server goes after it", railDrag{folder: 7}, on(4), dropInto, "1 4 [2 3]"},
		{"a server onto itself", guild(1), on(1), dropInto, ""},
		{"a folder onto its own server", railDrag{folder: 7}, on(2), dropBefore, ""},
		{"a server to where it is", guild(1), folder, dropBefore, ""},
	} {
		got, ok := arrangeRail(rail, c.drag, c.to, c.where, func() int64 { return 9 })
		if text := railText(got); text != c.want || ok != (c.want != "") {
			t.Errorf("%s: %q (changed: %v), want %q", c.name, text, ok, c.want)
		}
	}
	if text := railText(rail); text != "1 [2 3] 4" {
		t.Errorf("the rail given was changed: %q", text)
	}
	// Emptied, a folder is gone, and a new one keeps its ID.
	one := []backend.RailEntry{{Guilds: []backend.ID{1}}, {Folder: backend.Folder{ID: 7}, Guilds: []backend.ID{2}}}
	if got, _ := arrangeRail(one, guild(2), on(1), dropInto, func() int64 { return 9 }); railText(got) != "[1 2]" || got[0].Folder.ID != 9 {
		t.Errorf("the last of a folder onto a server: %q, %+v", railText(got), got)
	}
}

func TestRailDrag(t *testing.T) {
	h := ready(t, desktop)
	center := func(name string) ggui.Point {
		t.Helper()
		h.p.Frame()
		n, ok := h.p.Find(name)
		if !ok {
			t.Fatalf("no %s on the rail", name)
		}
		return n.Rect.Center()
	}
	// drag picks up what is at from and puts it down at to, by way of a
	// few steps as a hand would.
	drag := func(from, to ggui.Point) {
		h.p.Press(from)
		for i := 1; i <= 6; i++ {
			f := float64(i) / 6
			h.p.Move(ggui.Pt(from.X+(to.X-from.X)*f, from.Y+(to.Y-from.Y)*f))
		}
		h.p.Frame()
		h.p.Release(to)
	}
	rail := func() string { return railText(railOf(h.p.Read(h.m.Guilds))) }
	lodge, long := uint64(fake.DemoGuild), uint64(fake.DemoLongGuild)
	if got, want := rail(), fmt.Sprintf("%d %d", lodge, long); got != want {
		t.Fatalf("the rail starts as %q, want %q", got, want)
	}

	// Over the upper edge of the first: before it.
	top := center("Maple Lodge")
	top.Y -= guildIconSize/2 - 3
	drag(center("\ud55c\uae00 \uc11c\ubc84"), top)
	h.wait("the servers to change places", func() bool { return rail() == fmt.Sprintf("%d %d", long, lodge) })

	// While one is held over the other an empty slot is in its place, and
	// the other shows the folder it would become.
	h.p.Press(center("Maple Lodge"))
	h.p.Move(center("Maple Lodge").Add(ggui.Pt(0, -12)))
	h.p.Move(center("\ud55c\uae00 \uc11c\ubc84"))
	h.shot("rail-held", desktop)
	for _, name := range []string{"Maple Lodge", "\ud55c\uae00 \uc11c\ubc84"} {
		if _, ok := h.p.Find(name); ok {
			t.Errorf("%s is still on the rail", name)
		}
	}
	h.p.Move(ggui.Pt(700, 300))
	h.p.Release(ggui.Pt(700, 300))
	h.p.Frame()

	// Onto the other: a folder of the two.
	drag(center("Maple Lodge"), center("\ud55c\uae00 \uc11c\ubc84"))
	h.wait("a folder of the two", func() bool { return rail() == fmt.Sprintf("[%d %d]", long, lodge) })
	h.shot("rail-folder", desktop)

	// The folder's menu names and colors it.
	h.p.ClickButton(center("Folder"), ggui.MouseButtonRight)
	h.p.Tap("Folder Settings")
	h.p.Tap("Folder Name")
	h.p.Text("Tea")
	h.p.Tap("Color #3498db")
	h.p.Tap("Save folder")
	h.wait("the folder's name", func() bool {
		f := h.p.Read(h.m.Guilds)[0].Folder
		return f.Name == "Tea" && f.Color == 0x3498db
	})

	// Open, a server is dragged out over the folder's upper edge.
	h.p.Tap("Tea")
	out := center("Tea")
	out.Y -= guildIconSize/2 - 3
	drag(center("Maple Lodge"), out)
	h.wait("the server out of the folder", func() bool { return rail() == fmt.Sprintf("%d [%d]", lodge, long) })
	h.shot("rail-dragged", desktop)

	// Its menu puts it back, and closes every folder.
	h.p.ClickButton(center("Tea"), ggui.MouseButtonRight)
	h.p.Tap("Move to...")
	h.p.Tap("First in List")
	h.wait("the folder first", func() bool { return rail() == fmt.Sprintf("[%d] %d", long, lodge) })
	h.p.ClickButton(center("Tea"), ggui.MouseButtonRight)
	h.p.Tap("Close All Folders")
	h.wait("the folder closed", func() bool { return len(h.p.Read(h.m.OpenFolders)) == 0 })
}

func TestChannelTarget(t *testing.T) {
	channels := []backend.Channel{
		{ID: 10, Kind: backend.KindCategory},
		{ID: 1, ParentID: 10, Kind: backend.KindText},
		{ID: 9, ParentID: 1, Kind: backend.KindThread},
		{ID: 2, ParentID: 10, Kind: backend.KindText},
		{ID: 20, Kind: backend.KindCategory},
		{ID: 3, ParentID: 20, Kind: backend.KindText},
	}
	for _, c := range []struct {
		name          string
		moved, onto   backend.ID
		before        bool
		parent, after backend.ID
		ok            bool
	}{
		{"after a channel", 3, 1, false, 10, 1, true},
		{"before the first of a category", 3, 1, true, 10, 0, true},
		{"before a later one: after the one before it", 3, 2, true, 10, 1, true},
		{"before the one after itself: where it is", 1, 2, true, 10, 0, true},
		{"onto a category", 1, 20, false, 20, 0, true},
		{"onto itself", 1, 1, false, 0, 0, false},
		{"onto a thread", 3, 9, false, 0, 0, false},
	} {
		parent, after, ok := channelTarget(channels, c.moved, c.onto, c.before)
		if parent != c.parent || after != c.after || ok != c.ok {
			t.Errorf("%s: into %d after %d (%v), want into %d after %d (%v)", c.name, parent, after, ok, c.parent, c.after, c.ok)
		}
	}
}

func TestChannelDrag(t *testing.T) {
	h := ready(t, desktop)
	spot := func(name string, dy float64) ggui.Point {
		t.Helper()
		h.p.Frame()
		n, ok := h.p.Find(name)
		if !ok {
			t.Fatalf("no %s in the list", name)
		}
		at := n.Rect.Center()
		at.Y += dy
		return at
	}
	drag := func(from, to ggui.Point) {
		h.p.Press(from)
		for i := 1; i <= 6; i++ {
			f := float64(i) / 6
			h.p.Move(ggui.Pt(from.X+(to.X-from.X)*f, from.Y+(to.Y-from.Y)*f))
		}
		h.p.Frame()
		h.p.Release(to)
	}
	// order is where the channels are in the list, and under what.
	place := func(id backend.ID) (int, backend.ID) {
		chs := h.p.Read(h.m.Channels)
		i := slices.IndexFunc(chs, func(c backend.Channel) bool { return c.ID == id })
		return i, chs[i].ParentID
	}
	random, _ := place(fake.DemoRandom)
	bots, _ := place(fake.DemoBots)
	if bots != random+1 {
		t.Fatalf("random at %d, tea-room at %d", random, bots)
	}
	// Onto the lower half of the one after it: they change places.
	drag(spot("random", 0), spot("tea-room", 8))
	h.wait("random under tea-room", func() bool {
		r, _ := place(fake.DemoRandom)
		b, _ := place(fake.DemoBots)
		return r == b+1
	})
	// Onto the upper half of the first one: to the top of its category.
	drag(spot("random", 0), spot("general", -8))
	h.wait("random over general", func() bool {
		r, _ := place(fake.DemoRandom)
		g, _ := place(fake.DemoGeneral)
		return r == g-1
	})
	// Onto another category's first channel: into that category.
	_, text := place(fake.DemoGeneral)
	_, dev := place(fake.DemoDev)
	drag(spot("random", 0), spot("ggui", 8))
	h.wait("random in the other category", func() bool {
		r, parent := place(fake.DemoRandom)
		d, _ := place(fake.DemoDev)
		// Under ggui, and over the next channel there; ggui's thread may
		// stand between.
		next, _ := place(1006)
		return parent == dev && parent != text && r > d && r < next
	})
	h.shot("channel-dragged", desktop)
}

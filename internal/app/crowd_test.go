package app

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/ironpark/ggui"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// crowded is a client whose account is in a hundred servers, the first of
// them with hundreds of channels and members.
func crowded(t *testing.T) (h *harness, big backend.ID) {
	t.Helper()
	h = ready(t, desktop)
	id := backend.ID(9_000_000_000)
	next := func() backend.ID { id++; return id }
	for i := range 100 {
		n := 30
		if i == 0 {
			n = 400
		}
		var channels []backend.Channel
		var category backend.ID
		for j := range n {
			c := backend.Channel{ID: next(), Name: fmt.Sprintf("room-%d-%d", i, j), Kind: backend.KindText, Position: j, ParentID: category}
			if j%10 == 0 {
				category = c.ID
				c.Name, c.Kind, c.ParentID = fmt.Sprintf("Floor %d", j/10), backend.KindCategory, 0
			}
			channels = append(channels, c)
		}
		g := backend.Guild{ID: next(), Name: fmt.Sprintf("House %d", i)}
		if i == 0 {
			big = g.ID
		}
		h.s.AddGuild(g, channels...)
	}
	var list backend.MemberList
	for i := range 400 {
		list.Rows = append(list.Rows, backend.MemberRow{Member: backend.Member{User: backend.User{ID: next(), Name: fmt.Sprintf("Guest %d", i)}, Status: backend.StatusOnline}})
	}
	h.s.SetMembers(big, list)
	h.wait("the servers", func() bool { return len(h.p.Read(h.m.Guilds)) >= 100 })
	h.p.Do(func(u ggui.UI) { h.m.SelectGuild(u, big) })
	h.wait("the channels and the members", func() bool {
		return len(h.p.Read(h.m.Channels)) == 400 && len(h.p.Read(h.m.Members).Rows) == 400
	})
	h.see("room-0-1")
	return h, big
}

// made counts the buttons there are whose name begins with prefix.
func (h *harness) made(prefix string) int {
	n := 0
	for _, f := range h.p.FindAll(ggui.RoleButton) {
		if len(f.Label) > len(prefix) && f.Label[:len(prefix)] == prefix {
			n++
		}
	}
	return n
}

// Each row that is made is laid out and drawn at every frame: a list of
// hundreds has only those near what is in view.
func TestLongListsMakeWhatIsNear(t *testing.T) {
	h, _ := crowded(t)
	if n := h.made("room-0-"); n < 15 || n > 60 {
		t.Errorf("%d rows of channels are made of 360", n)
	}
	if n := h.made("Profile of Guest"); n < 10 || n > 60 {
		t.Errorf("%d rows of members are made of 400", n)
	}
	h.p.ScrollPixels(ggui.Pt(200, 400), ggui.Pt(0, -5000), ggui.Mods{})
	h.wait("the rows there", func() bool {
		at, ok := h.p.Find("room-0-151")
		return ok && at.Rect.Size.H > 0
	})
	if n := h.made("room-0-"); n > 60 {
		t.Errorf("%d rows of channels are made after scrolling", n)
	}
	h.shot("crowd-scrolled", desktop)
}

// A message in a channel far down the list is found by the bar that says
// so, though the row was never made.
func TestUnreadFarDownTheList(t *testing.T) {
	h, big := crowded(t)
	far := h.s.Channels(big)[355]
	h.s.Receive(far.ID, backend.Message{Content: "hello?", Author: backend.User{ID: 77, Name: "Wren"}})
	h.p.Tap("Unread below")
	h.wait("the channel in view", func() bool {
		at, ok := h.p.Find(far.Name)
		return ok && at.Rect.Origin.Y > 100 && at.Rect.Origin.Y < 600
	})
	if _, ok := h.p.Find("Unread below"); ok {
		t.Error("something is said to be below")
	}
}

// The rows of a list stand where their heights say, whatever is made.
func TestRowWindow(t *testing.T) {
	high := rowHeights[int]{of: func(i int) float64 { return float64(20 + i%3*10) }, gap: 2}
	items := make([]int, 300)
	for i := range items {
		items[i] = i
	}
	tops := high.tops(items)
	for _, offset := range []float64{-100, 0, 399, 400, 3123, tops[300] - 500, tops[300] + 100} {
		w := windowOf(high, items, offset, 500)
		for i, top := range tops[:300] {
			seen := top < offset+500 && top+high.of(i) > offset
			if seen && (i < w.first || i >= w.last) {
				t.Errorf("at %v the row %d is in view and not made", offset, i)
			}
		}
		total := w.above + w.below
		if w.last > w.first {
			if w.above != tops[w.first] {
				t.Errorf("at %v the first row made is at %v, not %v", offset, w.above, tops[w.first])
			}
			total += tops[w.last-1] + high.of(w.last-1) - tops[w.first]
		}
		if total != tops[300] {
			t.Errorf("at %v the list is %v tall, not %v", offset, total, tops[300])
		}
		if n := w.last - w.first; n > 70 {
			t.Errorf("at %v %d rows are made", offset, n)
		}
	}
	if w := windowOf(high, nil, 0, 500); w != (rowWindow{}) {
		t.Errorf("of none: %+v", w)
	}
}

// The quick switcher reads the servers once, as it opens, and not at every
// key and every row the choice moves to.
func TestSwitcherReadsOnce(t *testing.T) {
	h, _ := crowded(t)
	h.p.WaitFor(func() bool { return false }, 100*time.Millisecond)
	before := h.s.GuildReads()
	h.p.Do(h.m.OpenSwitcher)
	h.named("Quick switcher")
	h.p.Text("room-7-1")
	h.see("House 7")
	h.p.Key("down")
	h.p.Key("up")
	if n := h.s.GuildReads() - before; n != 1 {
		t.Errorf("the servers were read %d times", n)
	}
	h.p.Key("enter")
	h.wait("the channel", func() bool { return h.p.Read(h.m.Current).Name == "room-7-1" })
}

// Forward To lists the direct messages, then the shown server's channels.
func TestForwardPlaces(t *testing.T) {
	h, big := crowded(t)
	all := readPlaces(h.s)
	got := forwardPlaces(all, "", big, 0, nil)
	if len(got) != forwardListed {
		t.Fatalf("%d places", len(got))
	}
	i := slices.IndexFunc(got, func(p switchPlace) bool { return p.guild.ID != backend.Home })
	if i < 1 || got[i].guild.ID != big || got[len(got)-1].guild.ID != big {
		t.Errorf("the places begin %+v", got[:3])
	}
	if got := forwardPlaces(all, "ROOM-9-", big, 0, nil); len(got) != 27 {
		t.Errorf("found %d channels of a house", len(got))
	}
}

// A group in Forward To says who is in it.
func TestGroupWith(t *testing.T) {
	for _, c := range []struct {
		with    [3]string
		members int
		want    string
	}{
		{[3]string{}, 1, "1 Member"},
		{[3]string{"Anna", "Bob"}, 3, "Anna, Bob"},
		{[3]string{"Anna", "Bob", "Cleo"}, 5, "Anna, Bob, Cleo, and 1 other"},
		{[3]string{"Anna", "Bob", "Cleo"}, 6, "Anna, Bob, Cleo, and 2 others"},
	} {
		if got := groupWith(backend.Channel{With: c.with, Members: c.members}); got != c.want {
			t.Errorf("a group of %d is with %q, want %q", c.members, got, c.want)
		}
	}
}

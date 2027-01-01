package app

import (
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/ironpark/ggui"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/backend/fake"
)

// rightClick opens the context menu of what is named name.
func (h *harness) rightClick(name string) {
	h.t.Helper()
	at, ok := h.p.Find(name)
	if !ok {
		h.t.Fatalf("nothing named %q", name)
	}
	h.p.ClickButton(at.Center(), ggui.MouseButtonRight)
	h.p.Advance(time.Second)
}

// TestFrameMenus opens the menus of the frame around the content in every
// theme.
func TestFrameMenus(t *testing.T) {
	h := ready(t, desktop)
	for _, theme := range []ThemeChoice{ThemeDark, ThemeLight, ThemeAsh, ThemeOnyx} {
		h.p.Do(func(u ggui.UI) { u.Set(h.m.ThemeMode, theme) })
		h.p.Move(ggui.Pt(500, 300))
		h.shot("frame-"+string(theme), desktop)
		h.rightClick("Maple Lodge")
		h.see("Mark As Read")
		h.shot("menu-server-"+string(theme), desktop)
		h.p.Key("escape")
		h.rightClick("random")
		h.see("Copy Link")
		h.shot("menu-channel-"+string(theme), desktop)
		h.p.Key("escape")
		at, _ := h.p.Find("Member List")
		h.p.Move(at.Center())
		h.p.Advance(time.Second)
		h.shot("tooltip-"+string(theme), desktop)
	}
}

// TestFrameShapes puts the frame in each density, and the pointer over its
// parts.
func TestFrameShapes(t *testing.T) {
	h := ready(t, desktop)
	for _, d := range densities {
		h.p.Do(func(u ggui.UI) {
			s := u.Peek(h.m.Shape)
			s.Density = d
			u.Set(h.m.Shape, s)
		})
		h.p.Frame()
		h.shot("frame-"+string(d), desktop)
	}
	h.p.Do(func(u ggui.UI) {
		s := u.Peek(h.m.Shape)
		s.Density = DensityDefault
		u.Set(h.m.Shape, s)
	})
	for i, name := range []string{"tea-room", "Discover", "Account", "Mute", "Fold Text Channels", "Notification Settings", "Inbox", "Server Menu"} {
		at, ok := h.p.Find(name)
		if !ok {
			t.Fatalf("no %q", name)
		}
		h.p.Move(at.Center())
		h.p.Advance(time.Second)
		h.shot("over-"+strconv.Itoa(i), desktop)
	}
	h.p.Tap("Mute")
	h.p.Tap("Deafen")
	h.p.Advance(time.Second)
	h.shot("muted", desktop)
	h.p.Tap("Output Options")
	h.see("Output Volume")
	h.shot("output-options", desktop)
	h.p.Tap("Voice Settings")
	h.see("Echo Cancellation")
}

// TestServerProfileFromMenu goes from a server's menu to the account's
// profile there.
func TestServerProfileFromMenu(t *testing.T) {
	h := ready(t, desktop)
	h.rightClick("Maple Lodge")
	h.p.Tap("Edit Per-server Profile")
	h.named("Server Nickname")
	h.p.Key("escape")
	h.gone("Server Nickname")
	h.p.Tap("Settings")
	h.p.Tap("Edit Profiles")
	h.named("Display Name") // the next time it is the one everywhere
}

// TestListMenu opens the menu of the room under the channels.
func TestListMenu(t *testing.T) {
	h := ready(t, ggui.Sz(1100, 1400))
	h.p.ClickButton(ggui.Pt(200, 1250), ggui.MouseButtonRight)
	h.see("Hide Muted Channels")
	h.see("Create Category")
	h.p.Key("escape")
	h.gone("Create Category")
	h.rightClick("Settings")
	h.see("Log Out")
	h.shot("settings-menu", ggui.Sz(1100, 1400))
}

// TestQuietRows mutes a channel, which dims it, and looks at the members
// who are away and at the owner.
func TestQuietRows(t *testing.T) {
	h := ready(t, desktop)
	h.p.Do(func(u ggui.UI) { h.m.SetMuted(u, fake.DemoGuild, fake.DemoBots, backend.Mute{On: true}) })
	h.wait("the mute", func() bool {
		return slices.ContainsFunc(h.p.Read(h.m.Channels), func(c backend.Channel) bool { return c.ID == fake.DemoBots && c.Muted })
	})
	h.named("Invite to general") // on the shown one
	if h.has("Invite to random") {
		t.Error("a channel offers its buttons away from the pointer")
	}
	at, _ := h.p.Find("random")
	h.p.Move(at.Center())
	h.named("Invite to random")
	h.named("Edit random")
	h.shot("quiet-rows", desktop)
	h.p.Tap("Edit random")
	h.see("Slowmode")
}

// TestFolderLooks draws a folder closed, open and in a color of its own.
func TestFolderLooks(t *testing.T) {
	h := ready(t, desktop)
	for _, tint := range []uint32{0, 0x2ecc71} {
		folder := backend.Folder{ID: 7, Name: "Friends", Color: tint}
		if err := h.s.Arrange(t.Context(), []backend.RailEntry{{Folder: folder, Guilds: []backend.ID{fake.DemoGuild, fake.DemoLongGuild}}}); err != nil {
			t.Fatal(err)
		}
		h.wait("the folder", func() bool { return h.p.Read(h.m.Guilds)[0].Folder == folder })
		h.named("Friends")
		h.shot("folder-shut-"+strconv.Itoa(int(tint)), desktop)
		h.p.Tap("Friends")
		h.named("Maple Lodge")
		h.shot("folder-open-"+strconv.Itoa(int(tint)), desktop)
		h.p.Tap("Friends")
	}
}

func TestOutOfView(t *testing.T) {
	near, far, loud := waiting{0, 32, false}, waiting{200, 232, false}, waiting{400, 432, true}
	rows := []waiting{near, far, loud}
	for _, c := range []struct {
		offset, height, cover float64
		want                  unseen
	}{
		{0, 500, 0, unseen{}},
		{0, 100, 0, unseen{below: loud, anyBelow: true}},
		{40, 500, 0, unseen{above: near, anyAbove: true}},
		{0, 500, 48, unseen{above: near, anyAbove: true}},
		{240, 100, 0, unseen{above: far, anyAbove: true, below: loud, anyBelow: true}},
		{440, 100, 0, unseen{above: loud, anyAbove: true}},
		{0, 0, 0, unseen{}},
	} {
		if got := outOfView(rows, c.offset, c.height, c.cover); got != c.want {
			t.Errorf("at %v, %v high under %v: got %+v, want %+v", c.offset, c.height, c.cover, got, c.want)
		}
	}
}

// TestWaitingBars looks for what says that something waits out of view,
// and goes there with it.
func TestWaitingBars(t *testing.T) {
	h := ready(t, ggui.Sz(1000, 360))
	h.p.Scroll(ggui.Pt(200, 200), ggui.Pt(0, 300)) // from the shown channel to the top
	h.shot("waiting", ggui.Sz(1000, 360))
	h.p.Tap("Unread below")
	h.wait("the row to come into view", func() bool { return !h.has("Unread below") })
	at, ok := h.p.Find("random")
	if !ok || at.Center().Y < 80 || at.Center().Y > 300 {
		t.Errorf("the channel that waits is at %v", at)
	}
	h.shot("waiting-shown", ggui.Sz(1000, 360))
}

// TestTitleMenu opens the menu of the shown channel's name, and that of
// what the account is told of in it.
func TestTitleMenu(t *testing.T) {
	h := ready(t, desktop)
	at, ok := h.p.Find("Notification Settings")
	if !ok {
		t.Fatal("no notification settings")
	}
	h.p.Tap("Notification Settings")
	h.see("Use Category Default")
	h.shot("bell-menu", desktop)
	h.p.Key("escape")
	h.gone("Use Category Default")
	h.p.ClickButton(ggui.Pt(430, at.Center().Y), ggui.MouseButtonRight)
	h.see("Copy Channel ID")
	if h.has("Mark As Read") {
		t.Error("the menu of the name offers to mark the shown channel read")
	}
	h.shot("title-menu", desktop)
}

// TestSideWidth drags the edge of the channels, and moves it with the keys,
// between the bounds Discord has.
func TestSideWidth(t *testing.T) {
	h := ready(t, desktop)
	drag := func(by, want float64) {
		t.Helper()
		if _, ok := h.p.FindSemantics(ggui.RoleSeparator, "Resize Sidebar"); !ok {
			t.Fatal("no edge to drag")
		}
		from := ggui.Pt(h.p.Read(h.m.SideWidth)-2, 300)
		h.p.Move(from)
		h.p.Press(from)
		h.p.Move(from.Add(ggui.Pt(by, 0)))
		h.p.Release(from.Add(ggui.Pt(by, 0)))
		h.p.Frame()
		if got := h.p.Read(h.m.SideWidth); got != want {
			t.Errorf("dragged by %v: %v wide, want %v", by, got, want)
		}
	}
	drag(20, 395)
	drag(300, sideMax)
	h.shot("side-wide", desktop)
	drag(-400, sideMin)
	h.shot("side-narrow", desktop)
	h.p.Key("right")
	if got := h.p.Read(h.m.SideWidth); got != sideMin+10 {
		t.Errorf("the right arrow makes it %v wide", got)
	}
	if got := h.p.Read(h.m.Prefs()).SideWidth; got != sideMin+10 {
		t.Errorf("%v is kept as the width", got)
	}
}

// TestNarrowWindow makes the window narrow, where the search field gives way.
func TestNarrowWindow(t *testing.T) {
	h := ready(t, desktop)
	for _, c := range []struct{ window, field float64 }{{1600, 244}, {1000, 244}, {900, 181}, {760, 64}, {640, 64}} {
		size := ggui.Sz(c.window, 700)
		h.p.Resize(size)
		h.p.Frame()
		h.p.Frame()
		h.shot("window-"+strconv.Itoa(int(c.window)), size)
		at, ok := h.p.Find("Search")
		if !ok {
			t.Fatal("no search field")
		}
		// The field leaves room for its glass and its line.
		if w := at.Rect.Size.W; w > c.field || w < c.field-32 {
			t.Errorf("in a window of %v the field is %v wide, want about %v", c.window, w, c.field)
		}
	}
}

// TestServerMenuOpens opens the menu of the shown server, which lies under
// the middle of the channels.
func TestServerMenuOpens(t *testing.T) {
	h := ready(t, desktop)
	h.p.Tap("Server Menu")
	h.see("Edit Per-server Profile")
	h.p.Advance(time.Second)
	h.shot("server-menu-open", desktop)
	h.p.Key("escape")
	h.gone("Edit Per-server Profile")
}

// TestMessageSkeleton has shapes in the place of a channel's messages for
// as long as the first of them are on their way.
func TestMessageSkeleton(t *testing.T) {
	h := ready(t, desktop)
	h.s.Delay = time.Second
	h.p.Do(func(u ggui.UI) { h.m.SelectChannel(u, fake.DemoRandom) })
	h.wait("the shapes", func() bool { return h.sees(ggui.RoleProgress, "Loading messages") })
	h.shot("skeleton", desktop)
	h.wait("the messages", func() bool { return len(h.p.Read(h.m.Messages)) > 0 })
	if h.sees(ggui.RoleProgress, "Loading messages") {
		t.Error("the shapes stay with the messages there")
	}
}

// TestPageKeys has Page Up and Page Down turn the messages from the message
// field, and Home leave them where they are.
func TestPageKeys(t *testing.T) {
	h := ready(t, desktop)
	h.p.Do(func(u ggui.UI) { h.m.SelectGuild(u, fake.DemoLongGuild) })
	h.wait("the long channel", func() bool { return len(h.p.Read(h.m.Messages)) == pageSize })
	h.p.Frame()
	h.p.Do(func(u ggui.UI) { h.m.focusDraft(u) })
	h.wait("the end", func() bool { return h.m.transcript.Position() > 0 && !h.m.transcript.Visibility().CanScrollEnd })
	end := h.m.transcript.Position()
	h.p.Key("PageUp")
	h.p.Frame()
	up := h.m.transcript.Position()
	if up >= end {
		t.Fatalf("Page Up went from %v to %v", end, up)
	}
	h.p.Key("Home")
	h.p.Frame()
	if now := h.m.transcript.Position(); now != up {
		t.Errorf("Home went from %v to %v", up, now)
	}
	h.p.Key("PageDown")
	h.p.Frame()
	if now := h.m.transcript.Position(); now <= up {
		t.Errorf("Page Down went from %v to %v", up, now)
	}
	// Nothing asked for the messages before these.
	if n := len(h.p.Read(h.m.Messages)); n != pageSize {
		t.Errorf("%d messages were loaded, want %d", n, pageSize)
	}
}

// TestEscapeReads has Escape, and the bar's button, be done with what was
// marked unread by hand.
func TestEscapeReads(t *testing.T) {
	h := ready(t, desktop)
	unread := func() bool { return h.p.Read(h.m.Current).Unread }
	for _, by := range []struct {
		name string
		do   func()
	}{
		{"Escape", func() { h.p.Key("Escape") }},
		{"the button", func() { h.p.Tap("Mark As Read") }},
	} {
		h.p.Do(func(u ggui.UI) { h.m.MarkUnread(u, u.Peek(h.m.Messages)[2]) })
		h.wait("the channel unread", func() bool { return unread() && h.p.Read(h.m.Fresh).Valid() })
		h.p.Do(func(u ggui.UI) { h.m.focusDraft(u) })
		if by.name == "the button" {
			h.wait("the bar", func() bool { return h.has("Mark As Read") })
		}
		by.do()
		// The button leaves the line over what was new.
		line := by.name == "the button"
		h.wait("the channel read by "+by.name, func() bool { return !unread() && h.p.Read(h.m.Fresh).Valid() == line })
		h.gone("Mark As Read")
	}
}

// TestCallKeys has the keys start a call, answer one, turn one down and go
// to where the call is.
func TestCallKeys(t *testing.T) {
	h := ready(t, desktop)
	h.s.Ring(fake.DemoDMFriend, true)
	h.wait("the call", func() bool { return len(h.p.Read(h.m.Rings)) == 1 })
	h.p.Do(func(u ggui.UI) { h.m.focusDraft(u) })
	h.p.Key("escape")
	h.wait("the call turned down", func() bool { return len(h.p.Read(h.m.Rings)) == 0 })
	h.s.Ring(fake.DemoDMFriend, true)
	h.wait("the call again", func() bool { return len(h.p.Read(h.m.Rings)) == 1 })
	h.p.Key("ctrl+enter")
	h.wait("the call answered", func() bool { return h.s.Call().Channel == fake.DemoDMFriend })
	h.wait("the call shown", func() bool { return h.p.Read(h.m.Call).State == backend.CallOn })
	h.p.Key("ctrl+alt+shift+v")
	h.wait("where the call is", func() bool { return h.p.Read(h.m.Channel) == fake.DemoDMFriend })
	h.p.Do(h.m.LeaveCall)
	h.wait("the call left", func() bool { return h.p.Read(h.m.Call).State == backend.CallNone })
	h.p.Key("ctrl+quote")
	h.wait("the call begun", func() bool { return h.s.Call().Channel == fake.DemoDMFriend })
}

// TestOldestUnread has Shift and Page Up go to the first new message.
func TestOldestUnread(t *testing.T) {
	h := ready(t, desktop)
	h.p.Do(func(u ggui.UI) { h.m.MarkUnread(u, u.Peek(h.m.Messages)[2]) })
	h.wait("the channel unread", func() bool { return h.p.Read(h.m.Fresh).Valid() })
	h.p.Do(func(u ggui.UI) { h.m.focusDraft(u) })
	h.p.Key("shift+pageup")
	h.wait("the first new message", func() bool { return h.p.Read(h.m.Marked) == h.p.Read(h.m.Messages)[2].ID })
}

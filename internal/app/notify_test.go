package app

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ironpark/ggui"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/backend/fake"
)

func (h *harness) note(channel backend.ID) (ggui.Notification, bool) {
	for _, n := range h.p.Notifications() {
		if n.ID == noteID(channel) {
			return n, true
		}
	}
	return ggui.Notification{}, false
}

// receive has another person write, and waits until the client knows.
func (h *harness) receive(channel backend.ID, content string) {
	h.t.Helper()
	h.s.Receive(channel, backend.Message{Author: backend.User{ID: 101, Name: "Marlow"}, Content: content})
	h.p.Frame()
	h.p.Frame()
}

func (h *harness) focus(on bool) { h.p.Do(func(u ggui.UI) { h.m.focus(u, on) }) }

func TestNotifiesAndOpens(t *testing.T) {
	h := ready(t, desktop)
	h.receive(fake.DemoRandom, "**lunch**?\nI mean ||pizza||")
	h.receive(fake.DemoRandom, "**lunch**, anyone?\nI mean ||pizza||")
	n, ok := h.note(fake.DemoRandom)
	if !ok || len(h.p.Notifications()) != 1 {
		t.Fatalf("notifications = %+v, want one", h.p.Notifications())
	}
	if n.Title != "Marlow" || n.Subtitle != "#random, Maple Lodge" || n.Body != "lunch, anyone?\nI mean (spoiler)" || !n.Sound {
		t.Errorf("notification = %+v", n)
	}
	h.p.Do(func(u ggui.UI) { h.m.SelectGuild(u, backend.Home); u.Set(h.m.Page, PageFriends) })
	h.p.ClickNotification(n.ID, "")
	h.p.Frame()
	if g, c, page := h.p.Read(h.m.Guild), h.p.Read(h.m.Channel), h.p.Read(h.m.Page); g != fake.DemoGuild || c != fake.DemoRandom || page != PageChat {
		t.Errorf("the click opened channel %v of %v, page %v", c, g, page)
	}
}

func TestShownChannelNotifiesOnlyWithoutFocus(t *testing.T) {
	h := ready(t, desktop)
	shown := h.p.Read(h.m.Channel)
	h.receive(shown, "one")
	if len(h.p.Notifications()) != 0 {
		t.Error("the channel in front of the user notified")
	}
	h.focus(false)
	h.receive(shown, "two")
	if _, ok := h.note(shown); !ok {
		t.Fatal("no notification without the focus")
	}
	if !h.p.Read(h.m.Current).Unread {
		t.Error("the message was marked read without the focus")
	}
	h.focus(true)
	h.wait("the message to be read", func() bool { return !h.p.Read(h.m.Current).Unread })
	if len(h.p.Notifications()) != 0 {
		t.Error("the notification outlived the reading")
	}
}

func TestReadElsewhereWithdraws(t *testing.T) {
	h := ready(t, desktop)
	h.receive(fake.DemoRandom, "hi")
	h.s.MarkRead(fake.DemoRandom, 1<<62)
	h.wait("the notification to go", func() bool { return len(h.p.Notifications()) == 0 })
}

func TestQuiet(t *testing.T) {
	for name, quiet := range map[string]func(u ggui.UI, h *harness){
		"turned off":     func(u ggui.UI, h *harness) { u.Set(h.m.Notify, false) },
		"do not disturb": func(u ggui.UI, h *harness) { h.m.SetStatus(u, backend.StatusDND, 0) },
		"muted":          func(u ggui.UI, h *harness) { h.m.SetMuted(u, fake.DemoGuild, fake.DemoRandom, backend.Mute{On: true}) },
	} {
		t.Run(name, func(t *testing.T) {
			h := ready(t, desktop)
			h.p.Do(func(u ggui.UI) { quiet(u, h) })
			h.wait("the change", func() bool {
				muted := false
				for _, c := range h.p.Read(h.m.Channels) {
					muted = muted || c.ID == fake.DemoRandom && c.Muted
				}
				return !h.p.Read(h.m.Notify) || h.p.Read(h.m.Self).Status == backend.StatusDND || muted
			})
			h.receive(fake.DemoRandom, "hi")
			if got := h.p.Notifications(); len(got) != 0 {
				t.Errorf("notifications = %+v", got)
			}
		})
	}
}

func TestSignOutWithdraws(t *testing.T) {
	h := ready(t, desktop)
	h.receive(fake.DemoRandom, "hi")
	h.p.Do(func(u ggui.UI) { h.m.Logout(u) })
	if got := h.p.Notifications(); len(got) != 0 {
		t.Errorf("notifications = %+v", got)
	}
}

func TestNoteBody(t *testing.T) {
	m := &Model{}
	for _, test := range []struct {
		msg  backend.Message
		want string
	}{
		{backend.Message{Content: "<@5> look", Mentions: []backend.Mention{{Kind: backend.MentionUser, ID: 5, Name: "June"}}}, "@June look"},
		{backend.Message{Attachments: []backend.Attachment{{Name: "tea.png"}}}, "Sent a file: tea.png"},
		{backend.Message{Stickers: []backend.Sticker{{Name: "Wave"}}}, "Sent a sticker: Wave"},
		{backend.Message{System: "June pinned a message."}, "June pinned a message."},
	} {
		if got := noteBody(m, test.msg); got != test.want {
			t.Errorf("body = %q, want %q", got, test.want)
		}
	}
	if got := noteBody(m, backend.Message{Content: strings.Repeat("a", 1000)}); len(got) > 310 {
		t.Errorf("a long message gives %d bytes", len(got))
	}
}

func TestBadge(t *testing.T) {
	for n, want := range map[int]string{-1: "\u2022", 0: "", 7: "7", 120: "99+"} {
		if got := badgeLabel(n); got != want {
			t.Errorf("badgeLabel(%d) = %q, want %q", n, got, want)
		}
	}
}

// The list keeps to its end though the pointer moved over it, unless the
// user scrolled away, and always shows what they send.
func TestListFollowsNewMessages(t *testing.T) {
	h := ready(t, desktop)
	general := h.p.Read(h.m.Channel)
	shown := func(text string) bool {
		n, ok := h.p.FindText(text)
		field, _ := h.p.Find("Message")
		return ok && n.Rect.Origin.Y+n.Rect.Size.H <= field.Rect.Origin.Y
	}
	list, ok := h.p.Find("Messages")
	if !ok {
		t.Fatal("no list")
	}
	at := list.Rect.Center()
	h.p.Move(at)
	h.p.Move(at.Add(ggui.Pt(5, 5)))
	h.p.Click(at)
	for _, text := range []string{"first new one", "second new one", "third new one"} {
		h.receive(general, text)
		h.wait(text, func() bool { return shown(text) })
	}
	h.p.Scroll(at, ggui.Pt(0, 400))
	h.p.Frame()
	h.receive(general, "while scrolled up")
	if shown("while scrolled up") {
		t.Error("a new message moved the list under a reader")
	}
	h.p.Set(h.m.Draft, "my own words")
	h.p.Do(func(u ggui.UI) { h.m.Send(u) })
	h.wait("the sent message", func() bool { return shown("my own words") })
}

// TestWindowTitle follows the title of the window from page to page.
func TestWindowTitle(t *testing.T) {
	h := ready(t, desktop)
	title := h.m.windowTitle()
	is := func(want string) {
		t.Helper()
		got := h.p.Read(title)
		if _, after, ok := strings.Cut(got, "ggdiko"); !ok || after != want {
			t.Errorf("the title is %q, want ggdiko%s at its end", got, want)
		}
	}
	is(" | #general | Maple Lodge")
	if got := h.p.Read(title); !strings.HasPrefix(got, "(") {
		t.Errorf("the title %q does not count what waits", got)
	}
	h.p.Tap("Members")
	is(" | Members | Maple Lodge")
	h.p.Tap("Channels & Roles")
	is(" | Channels & Roles - Maple Lodge")
	h.p.Tap("Server Boosts")
	is("")
	h.p.Tap("Direct Messages")
	h.p.Settle(300 * time.Millisecond)
	t.Log(h.p.Read(title))
	h.p.Do(func(u ggui.UI) {
		u.Set(h.m.HomeUnread, 0)
		guilds := slices.Clone(u.Peek(h.m.Guilds))
		for i := range guilds {
			guilds[i].Mentions, guilds[i].Unread = 0, i == 0
		}
		u.Set(h.m.Guilds, guilds)
	})
	if got := h.p.Read(title); !strings.HasPrefix(got, "\u2022 ggdiko") {
		t.Errorf("the title %q has no dot for what is unread", got)
	}
	h.p.Set(h.m.Badge, false)
	if got := h.p.Read(title); !strings.HasPrefix(got, "ggdiko") {
		t.Errorf("the title %q tells what is unread though it is not to", got)
	}
}

package app

import (
	"testing"

	"github.com/ironpark/ggui"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/backend/fake"
)

func TestRailEntries(t *testing.T) {
	work := backend.Folder{ID: 5, Name: "Work"}
	got := railEntries([]backend.Guild{{ID: 1}, {ID: 2, Folder: work}, {ID: 3}, {ID: 4, Folder: work}})
	if len(got) != 3 || len(got[1].guilds) != 2 || got[1].guilds[1].ID != 4 || got[2].guilds[0].ID != 3 {
		t.Errorf("entries = %+v", got)
	}
}

func TestFolders(t *testing.T) {
	h := ready(t, desktop)
	h.s.AddGuild(backend.Guild{ID: 77, Name: "Tea House"}, backend.Channel{ID: 78, Name: "tea", Kind: backend.KindText})
	h.s.SetFolder(backend.Folder{ID: 9, Name: "Friends", Color: 0x57f287}, fake.DemoLongGuild, 77)
	h.named("Friends")
	if _, ok := h.p.Find("Tea House"); ok {
		t.Error("a closed folder shows its servers")
	}
	h.shot("folder-closed", desktop)
	h.p.Tap("Friends")
	h.named("Tea House")
	h.p.Tap("Tea House")
	h.wait("the server", func() bool { return h.p.Read(h.m.Guild) == 77 })
	h.shot("folder-open", desktop)
	h.p.Tap("Friends")
	h.wait("the folder to close", func() bool { _, ok := h.p.Find("Tea House"); return !ok })
}

func TestMuting(t *testing.T) {
	h := ready(t, desktop)
	h.p.Do(func(u ggui.UI) { h.m.SetMuted(u, fake.DemoGuild, fake.DemoGeneral, backend.Mute{On: true}) })
	h.wait("the mute", func() bool { return h.p.Read(h.m.Current).Muted })
	h.s.Receive(fake.DemoRandom, backend.Message{Author: fake.DemoFriend, Content: "x"})
	h.shot("muted", desktop)
	h.p.Tap("Notification Settings")
	h.shot("notify-menu", desktop)
	h.p.Tap("Unmute Channel")
	h.wait("the mute to end", func() bool { return !h.p.Read(h.m.Current).Muted })
	// Which of its messages the account is told of.
	h.p.Tap("Notification Settings")
	h.p.Tap("Only @mentions")
	h.wait("the choice", func() bool { return h.p.Read(h.m.Current).Notify == backend.NotifyMentions })

	// A muted server is not unread, except for a mention.
	unread := func() bool { return h.p.Read(h.m.Guilds)[1].Unread }
	h.s.Receive(fake.DemoLongLounge, backend.Message{Author: fake.DemoFriend, Content: "x"})
	h.wait("the unread mark", unread)
	h.p.Do(func(u ggui.UI) { h.m.SetMuted(u, fake.DemoLongGuild, 0, backend.Mute{On: true}) })
	h.wait("the mark to go", func() bool { return !unread() })
	h.s.Receive(fake.DemoLongLounge, backend.Message{Author: fake.DemoFriend, Content: "x", MentionsMe: true})
	h.wait("the mark for a mention", unread)
}

func TestChannelMenu(t *testing.T) {
	h := ready(t, desktop)
	unread := func(id backend.ID) bool {
		for _, c := range h.p.Read(h.m.Channels) {
			if c.ID == id {
				return c.Unread
			}
		}
		return false
	}
	h.wait("the unread channel", func() bool { return unread(fake.DemoRandom) })
	row, _ := h.p.Find("random")
	h.p.ClickButton(row.Center(), ggui.MouseButtonRight)
	h.see("Copy Channel ID")
	h.see("Notification Settings")
	h.shot("channel-menu", desktop)
	h.p.Tap("Mark As Read")
	h.wait("the channel to be read", func() bool { return !unread(fake.DemoRandom) })
	h.p.ClickButton(row.Center(), ggui.MouseButtonRight)
	h.p.Tap("Copy Link")
	h.wait("the link", func() bool {
		return ggui.CurrentClipboard().Read() == "https://discord.com/channels/"+fake.DemoGuild.String()+"/"+fake.DemoRandom.String()
	})
	// A server's menu.
	server, _ := h.p.Find("한글 서버")
	h.p.ClickButton(server.Center(), ggui.MouseButtonRight)
	h.see("Copy Server Info")
	h.shot("server-menu", desktop)
}

func TestUserMenu(t *testing.T) {
	h := ready(t, desktop)
	who, _ := h.p.Find("Profile of Marlow")
	h.p.ClickButton(who.Center(), ggui.MouseButtonRight)
	h.see("Copy User ID")
	h.shot("user-menu", desktop)
	h.p.Tap("Mention")
	h.wait("the mention", func() bool { return h.p.Read(h.m.Draft) == "@marlow_k " })
}

func TestServerMenu(t *testing.T) {
	h := ready(t, desktop)
	h.p.Do(func(u ggui.UI) { h.m.SetMuted(u, fake.DemoGuild, fake.DemoBots, backend.Mute{On: true}) })
	h.wait("the mute", func() bool {
		for _, c := range h.p.Read(h.m.Channels) {
			if c.ID == fake.DemoBots {
				return c.Muted
			}
		}
		return false
	})
	h.p.Tap("Server Menu")
	h.see("Notification Settings")
	h.shot("server-dropdown", desktop)
	h.p.Tap("Hide Muted Channels")
	h.p.Key("escape")
	h.wait("the muted channel to go", func() bool { _, ok := h.p.Find("tea-room"); return !ok })
	// The server is left once that is confirmed.
	h.p.Resize(ggui.Sz(desktop.W, 1000))
	h.p.Tap("Server Menu")
	h.p.Tap("Leave Server")
	h.see("Are you sure you want to leave Maple Lodge? You won't be able to rejoin this server unless you are re-invited.")
	h.shot("leave-server", desktop)
	h.p.Tap("Leave Server")
	h.wait("the server to go", func() bool {
		for _, g := range h.p.Read(h.m.Guilds) {
			if g.ID == fake.DemoGuild {
				return false
			}
		}
		return h.p.Read(h.m.Guild) == backend.Home
	})
}

// A server with no icon has the letters Discord makes of its name, and the
// more of them the smaller they are.
func TestInitials(t *testing.T) {
	for _, c := range []struct {
		name, want       string
		rail, face, tiny float64
	}{
		{"Kettle Works", "KW", 18, 14, 8},
		{"tea", "t", 18, 16, 10},
		{"Ann's Tea and Cake", "ATaC", 16, 12, 6},
		{"\ucc28(Green, Black)", "\ucc28(G,B)", 12, 8, 4},
	} {
		if got := initials(c.name); got != c.want {
			t.Errorf("initials(%q) = %q; want %q", c.name, got, c.want)
		}
		if got := railInitialsSize(c.name); got != c.rail {
			t.Errorf("%q on the rail is %v; want %v", c.name, got, c.rail)
		}
		if got := initialsSize(40, c.name); got != c.face {
			t.Errorf("%q at 40 is %v; want %v", c.name, got, c.face)
		}
		if got := initialsSize(16, c.name); got != c.tiny {
			t.Errorf("%q at 16 is %v; want %v", c.name, got, c.tiny)
		}
	}
}

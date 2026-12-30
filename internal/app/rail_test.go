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

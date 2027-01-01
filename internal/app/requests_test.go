package app

import (
	"testing"
	"time"

	"github.com/ironpark/ggui"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/backend/fake"
)

func TestMessageRequests(t *testing.T) {
	h := ready(t, desktop)
	h.p.Do(func(u ggui.UI) { h.m.SelectGuild(u, backend.Home) })
	h.p.Frame()
	if h.has("Message Requests") {
		t.Fatal("a row for requests without any")
	}
	before := h.p.Read(h.m.HomeUnread)
	ask := func(id backend.ID, name string, spam bool) {
		who := backend.User{ID: id + 1, Name: name, Username: "the." + name}
		h.s.AskToMessage(backend.Channel{ID: id, Kind: backend.KindDM, Name: name, Peer: who, Spam: spam},
			backend.Message{ID: id + 2, ChannelID: id, Author: who, Content: "hello from " + name, Time: demoNow.Add(-26 * time.Hour)})
	}
	ask(7001, "Sorrel", false)
	ask(7011, "Basil", false)
	ask(7021, "Cheap Kettles", true)
	h.wait("the requests", func() bool { return h.p.Read(h.m.HomeUnread) == before+2 })
	h.p.Tap("Message Requests")
	h.p.Frame()
	h.see("Pending Requests \u2014 2")
	h.see("1d ago")
	h.see("No Mutual Servers")
	h.shot("requests", desktop)
	h.p.Tap("Spam (1)")
	h.see("Spam - 1")
	h.named("Report Spam Cheap Kettles")
	h.shot("requests-spam", desktop)
	h.p.Tap("Requests")

	// One is read before it is answered, and stays shown as others change.
	h.p.Tap("Message request from Sorrel")
	h.wait("what it says", func() bool { return len(h.p.Read(h.m.Messages)) == 1 })
	h.p.Frame()
	h.shot("requests-open", desktop)
	h.s.AddDM(backend.Channel{ID: 7100, Kind: backend.KindDM, Name: "Fennel"})
	h.wait("the new one", func() bool { return len(h.p.Read(h.m.Channels)) == 3 })
	if at := h.p.Read(h.m.Channel); at != 7001 {
		t.Errorf("shown is %v", at)
	}
	h.p.Tap("Message Requests")
	h.p.Tap("Accept DM Sorrel")
	h.wait("the conversation", func() bool { return len(h.p.Read(h.m.Channels)) == 4 && len(h.p.Read(h.m.Requests)) == 2 })
	h.p.Tap("Decline Basil")
	h.wait("the other to go", func() bool { return len(h.p.Read(h.m.Requests)) == 1 })
	h.p.Frame()
	h.see("There are no pending message requests. Here's Wumpus for now.")
}

func TestCleanUpGroups(t *testing.T) {
	h := ready(t, desktop)
	for i, name := range []string{"Old tea", "Older tea"} {
		id := backend.ID(1_200_000_000_000_000_000 + i<<22)
		h.s.AddDM(backend.Channel{ID: id, Kind: backend.KindGroupDM, Named: true, Name: name})
		h.s.SetGroup(id, fake.DemoFriend)
	}
	h.p.Do(func(u ggui.UI) { h.m.SelectGuild(u, backend.Home) })
	h.p.Frame()
	had := len(h.p.Read(h.m.Channels))
	h.p.Tap("More direct message actions")
	h.p.Tap("Clean up Group DMs\u2026")
	h.p.Frame()
	h.named("Leave 2 Group DMs Silently")
	h.shot("groups-clean", desktop)
	h.p.Tap("Unselect All")
	h.see("Leave Group DMs Silently")
	h.p.Tap("Leave Older tea")
	h.p.Tap("Leave 1 Group DM Silently")
	h.wait("it to be left", func() bool { return len(h.p.Read(h.m.Channels)) == had-1 })
}

package app

import (
	"testing"
	"time"

	"github.com/ironpark/ggui"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/backend/fake"
)

// The messages of an ignored account next to one another are one line that
// tells how many they are, until the reader asks for them.
func TestIgnoredMessages(t *testing.T) {
	h := ready(t, desktop)
	h.p.Do(func(u ggui.UI) { h.m.SelectGuild(u, backend.Home); h.m.SelectChannel(u, fake.DemoDMFriend) })
	h.wait("the conversation", func() bool { return len(h.p.Read(h.m.Messages)) > 0 })
	for i := range 3 {
		h.s.Receive(fake.DemoDMFriend, backend.Message{Author: fake.DemoFriend, Content: "steeping " + string(rune('a'+i))})
	}
	h.see("steeping c")
	dialog := func(title string) {
		t.Helper()
		h.wait(title, func() bool { return h.sees(ggui.RoleDialog, title) })
		h.p.Settle(300 * time.Millisecond)
	}
	h.p.Do(func(u ggui.UI) { h.m.confirmIgnore(u, fake.DemoFriend) })
	dialog("Ignore Marlow?")
	h.shot("ignore", desktop)
	h.p.Tap("View details")
	dialog("Block Marlow?")
	h.shot("block", desktop)
	h.p.Tap("View details")
	dialog("Ignore Marlow?")
	h.p.Tap("Ignore")
	h.wait("the messages to hide", func() bool { _, ok := h.p.FindText("steeping c"); return !ok })
	h.shot("ignored", desktop)
	h.p.Tap("Show") // the first, which is before the three
	h.see("psst, a direct message")
	h.shot("ignored-shown", desktop)
	h.p.Do(func(ggui.UI) { h.m.setIgnored(fake.DemoFriend, false) })
	h.see("steeping a")
	h.wait("the line to go", func() bool { return !h.has("Hide") && !h.has("Show") })
}

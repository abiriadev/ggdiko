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

// Before the profile of an ignored account is shown the reader is asked,
// once for each time, or never again.
func TestAskBeforeProfile(t *testing.T) {
	h := ready(t, roomy)
	h.p.Do(func(u ggui.UI) { h.m.SelectGuild(u, backend.Home); h.m.SelectChannel(u, fake.DemoDMFriend) })
	h.named("View Full Profile")
	h.p.Do(func(ggui.UI) { h.m.setIgnored(fake.DemoFriend, true) })
	h.see("Show Profile?") // in the panel beside the conversation
	h.gone("View Full Profile")
	h.p.Settle(time.Second)
	h.shot("ask-side", roomy)

	h.p.Do(func(u ggui.UI) { h.m.ShowProfile(u, fake.DemoFriend) })
	h.see("They will still be ignored")
	h.p.Settle(time.Second)
	h.shot("ask-window", roomy)
	h.p.Key("escape")
	h.wait("the question to close", func() bool { _, ok := h.p.FindText("They will still be ignored"); return !ok })

	h.p.Tap("Yes, show profile")
	h.named("Unignore")
	h.p.Settle(time.Second)
	h.shot("ask-side-shown", roomy)
	h.p.Tap("View Full Profile") // is not asked about again
	h.named("Close profile")
	h.p.Settle(time.Second)
	h.shot("ask-window-shown", roomy)
	if _, ok := h.p.FindText("They will still be ignored"); ok {
		t.Error("asked twice")
	}
	h.p.Key("escape")
	h.p.Settle(time.Second)

	h.p.Do(func(u ggui.UI) { h.m.ShowProfile(u, fake.DemoFriend) })
	h.see("They will still be ignored")
	h.wait("the settings", func() bool { return h.p.Read(h.m.Privacy).Known })
	h.p.Tap("Don't show this again")
	h.wait("that to be kept", func() bool { return h.p.Read(h.m.Privacy).ShowIgnored && h.m.privacySaved.ShowIgnored })
	h.p.Key("escape")
	h.p.Settle(time.Second)
	h.p.Do(func(u ggui.UI) { h.m.ShowProfile(u, fake.DemoFriend) })
	h.named("Close profile")
	if _, ok := h.p.FindText("They will still be ignored"); ok {
		t.Error("asked though told not to")
	}
}

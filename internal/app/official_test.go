package app

import (
	"testing"
	"time"

	"github.com/ironpark/ggui"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/backend/fake"
)

// What Discord itself writes to an account is only read.
func TestOfficialMessages(t *testing.T) {
	h := ready(t, roomy)
	who := backend.User{ID: 1_400_000_000_000_000_001, Name: "Kettle Office", Username: "kettle.office", Bot: true, System: true}
	dm := backend.ID(1_400_000_000_000_000_002)
	h.s.AddDM(backend.Channel{ID: dm, Kind: backend.KindDM, Name: who.Name, Peer: who})
	h.s.Receive(dm, backend.Message{Author: who, Content: "The kettles are in order."})
	h.s.Receive(dm, backend.Message{Author: who, Embeds: []backend.Embed{
		{Title: "x", Notice: backend.AccountNotice{Kind: backend.PolicyNotice}},
		{Title: "Your kettle is back", Description: "We looked at it again and found it in order, so it boils as before.", URL: "https://example.com", Time: time.Now(),
			Notice: backend.AccountNotice{Kind: backend.SystemNotice, Mark: "default", Link: true}},
	}})
	h.p.Do(func(u ggui.UI) { h.m.SelectGuild(u, backend.Home); h.m.SelectChannel(u, dm) })
	h.wait("the conversation", func() bool { return h.p.Read(h.m.Current).ID == dm })
	h.p.Frame()
	h.shot("official", roomy)
	h.see("OFFICIAL")
	h.see("Official Discord Message")
	h.see("This chat is reserved for official Discord notifications.")
	h.see("Created On")
	h.named("Learn more")
	h.see("Your kettle is back")
	h.see("Today")
	h.named("Learn More")
	for _, name := range []string{"Start Voice Call", "Pinned Messages", "Add to DM", "Member List", "View Full Profile", "Friend", "Add Friend"} {
		if h.has(name) {
			t.Errorf("there is %q", name)
		}
	}
}

// Beside a direct message is the profile of the other.
func TestProfileBesideDM(t *testing.T) {
	h := ready(t, roomy)
	h.p.Do(func(u ggui.UI) { h.m.SelectGuild(u, backend.Home); h.m.SelectChannel(u, fake.DemoDMFriend) })
	h.wait("the conversation", func() bool { return h.p.Read(h.m.Current).ID == fake.DemoDMFriend })
	h.wait("the profile", func() bool { return h.has("Friend") })
	h.p.Frame()
	h.shot("dm-side", roomy)
	h.see("Member Since")
	h.p.Tap("Friend")
	h.named("Remove Friend")
	h.shot("dm-side-friend", roomy)
	h.p.Key("escape")
	h.p.Tap("View Full Profile")
	h.wait("the whole of it", func() bool { return h.has("Message " + fake.DemoFriend.Name) })
}

func TestDaysAgo(t *testing.T) {
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	for hours, want := range map[int]string{1: "Today", 23: "Today", 24: "Yesterday", 6*24 - 1: "5 days ago", 30 * 24: "30 days ago", 31 * 24: ">30 days ago"} {
		if got := daysAgo(now.Add(-time.Duration(hours)*time.Hour), now); got != want {
			t.Errorf("%d hours ago is %q, want %q", hours, got, want)
		}
	}
}

// A window that is not wide has no room for the profile, nor for the
// buttons of GIFs and stickers.
func TestNarrowDM(t *testing.T) {
	h := ready(t, roomy)
	h.p.Do(func(u ggui.UI) { h.m.SelectGuild(u, backend.Home); h.m.SelectChannel(u, fake.DemoDMFriend) })
	h.named("View Full Profile")
	h.named("Open GIF picker")
	h.p.Resize(ggui.Sz(800, 600))
	h.wait("the profile to go", func() bool { return !h.has("View Full Profile") && !h.has("Open GIF picker") })
	h.named("Add Emoji")
	h.shot("dm-narrow", ggui.Sz(800, 600))
}

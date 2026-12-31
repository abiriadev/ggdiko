package app

import (
	"context"
	"errors"
	"testing"

	"github.com/ironpark/ggui"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/backend/fake"
)

func (h *harness) see(text string) {
	h.t.Helper()
	h.wait("the text "+text, func() bool { _, ok := h.p.FindText(text); return ok })
}

func (h *harness) named(name string) {
	h.t.Helper()
	h.wait("the widget "+name, func() bool { _, ok := h.p.Find(name); return ok })
}

func (h *harness) relation(id backend.ID) backend.Relation {
	return relationIn(h.p.Read(h.m.Contacts), id)
}

func TestFriendsPage(t *testing.T) {
	h := ready(t, desktop)
	h.p.Do(h.m.OpenFriends)
	h.named("Profile of Marlow") // the one online
	if _, ok := h.p.Find("Profile of Rowan"); ok {
		t.Error("a friend who is offline is among those online")
	}
	h.shot("friends-online", desktop)
	h.p.Do(func(u ggui.UI) { u.Set(h.m.FriendsTab, 1) })
	h.named("Profile of Rowan")
	h.shot("friends", desktop)
	h.p.Do(func(u ggui.UI) { u.Set(h.m.FriendsTab, 2) })
	h.named("Accept Hazel")
	h.shot("friends-pending", desktop)
	h.p.Tap("Add Friend")
	h.named("Username")
	h.shot("friends-add", desktop)
	h.p.Tap("Pending")
	h.p.Tap("Accept Hazel")
	h.wait("the new friend", func() bool { return h.relation(105) == backend.RelationFriend })

	// The page outlasts what refreshes the channels under it.
	h.s.Receive(fake.DemoDMGroup, backend.Message{Author: fake.DemoBot, Content: "hi"})
	h.s.AddGuild(backend.Guild{ID: 77, Name: "New"})
	h.wait("the new server", func() bool { return len(h.p.Read(h.m.Guilds)) == 3 })
	if h.p.Read(h.m.Page) != PageFriends {
		t.Error("the friends page did not stay")
	}
	// A conversation takes its place.
	h.p.Do(func(u ggui.UI) { h.m.MessageUser(u, fake.DemoFriend.ID) })
	h.wait("the conversation", func() bool {
		return h.p.Read(h.m.Page) == PageChat && h.p.Read(h.m.Channel) == fake.DemoDMFriend
	})
}

func TestAddFriend(t *testing.T) {
	h := ready(t, desktop)
	h.p.Do(func(u ggui.UI) {
		h.m.OpenFriends(u)
		u.Set(h.m.FriendDraft, " @clyde ")
		h.m.AddFriend(u)
	})
	h.wait("the request", func() bool { return h.relation(fake.DemoBot.ID) == backend.RelationOutgoing })
	h.see("Friend request sent")
	h.p.Do(func(u ggui.UI) {
		u.Set(h.m.FriendDraft, "no-one")
		h.m.AddFriend(u)
	})
	h.see("The request was not sent")
}

func TestProfile(t *testing.T) {
	h := ready(t, desktop)
	h.p.Do(func(u ggui.UI) { h.m.ShowProfile(u, fake.DemoFriend) })
	h.see("tea club")
	h.shot("profile", desktop)
	h.p.Tap("Message Marlow")
	h.wait("the conversation", func() bool { return h.p.Read(h.m.Channel) == fake.DemoDMFriend })
	if _, ok := h.p.FindText("tea club"); ok {
		t.Error("the profile stayed open")
	}
	// A profile that does not load still says who it is.
	h.s.SendErr = errors.New("refused")
	h.p.Do(func(u ggui.UI) { h.m.ShowProfile(u, fake.DemoBot) })
	h.see("The rest of the profile could not be loaded.")
}

func TestBlockedMessagesAreHidden(t *testing.T) {
	h := ready(t, desktop)
	h.see("hello from marlow_k (Maple Lodge)")
	if err := h.s.SetRelation(context.Background(), fake.DemoFriend.ID, backend.RelationBlocked); err != nil {
		t.Fatal(err)
	}
	h.wait("the messages to hide", func() bool { _, ok := h.p.FindText("hello from marlow_k (Maple Lodge)"); return !ok })
	h.shot("blocked", desktop)
	h.p.Tap("Show blocked message")
	h.see("hello from marlow_k (Maple Lodge)")
}

// A member's row opens the small card beside it; its name there opens the
// whole profile, and its field writes to the account.
func TestProfilePopout(t *testing.T) {
	h := ready(t, desktop)
	h.open(fake.DemoDev)
	h.p.Tap("Profile of Marlow")
	h.named("Message @Marlow")
	h.see("tea club")
	h.shot("profile-popout", desktop)
	h.p.Tap("Message @Marlow")
	h.p.Text("hello there")
	h.p.Key("enter")
	h.wait("the conversation", func() bool { return h.p.Read(h.m.Channel) == fake.DemoDMFriend })
	h.see("hello there")
}

func TestProfileTabs(t *testing.T) {
	h := ready(t, desktop)
	h.p.Do(func(u ggui.UI) { h.m.ShowProfile(u, fake.DemoFriend) })
	h.named("1 Mutual Friend")
	h.p.Tap("1 Mutual Friend")
	h.named("Mutual friend Rowan")
	h.shot("profile-friends", desktop)
	h.p.Tap("More about Marlow")
	h.see("Block")
}

func TestNewMessage(t *testing.T) {
	h := ready(t, desktop)
	h.p.Tap("Direct Messages")
	h.p.Tap("Create DM")
	h.see("1 / 10 member limit")
	h.p.Tap("Pick Marlow")
	h.p.Tap("Pick Rowan")
	h.see("3 / 10 member limit")
	h.shot("new-message", desktop)
	h.p.Tap("Create Message")
	h.wait("the group to open", func() bool { return h.p.Read(h.m.Current).Name == "Marlow, Rowan" })
}

// A profile that was shown is kept: shown again it is there at once, and
// Discord is asked for it again only once it is old, or has changed.
func TestProfileIsKept(t *testing.T) {
	h := ready(t, desktop)
	h.p.Do(func(u ggui.UI) { h.m.ShowProfile(u, fake.DemoFriend) })
	h.see("tea club")
	asked := h.s.ProfileAsks()
	h.p.Key("Escape")
	h.gone("tea club")
	// Slow as Discord may be now, the kept one shows.
	h.s.SendErr = errors.New("refused")
	h.p.Do(func(u ggui.UI) { h.m.ShowProfile(u, fake.DemoFriend) })
	h.p.Frame()
	h.p.Frame()
	if _, ok := h.p.FindText("tea club"); !ok {
		t.Fatal("the kept profile is not shown at once")
	}
	if _, ok := h.p.Find("Loading profile"); ok {
		t.Error("a kept profile says it is loading")
	}
	if got := h.s.ProfileAsks(); got != asked {
		t.Errorf("a fresh profile was asked for again: %d times, was %d", got, asked)
	}
	h.p.Key("Escape")
	h.gone("tea club")

	// Old, it is shown and asked for behind; one that cannot be had
	// leaves the kept one.
	for key, kept := range h.m.profiles {
		kept.at = kept.at.Add(-2 * profileFresh)
		h.m.profiles[key] = kept
	}
	h.p.Do(func(u ggui.UI) { h.m.ShowProfile(u, fake.DemoFriend) })
	h.wait("the profile asked for again", func() bool { return h.s.ProfileAsks() == asked+1 })
	h.p.Frame()
	if _, ok := h.p.FindText("tea club"); !ok {
		t.Error("the kept profile went when a newer one could not be had")
	}
	if _, ok := h.p.FindText("The rest of the profile could not be loaded."); ok {
		t.Error("a kept profile says it could not be loaded")
	}
}

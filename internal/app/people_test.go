package app

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"slices"
	"testing"
	"time"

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

// drawn waits for a picture to be there, and for a few frames more.
func (h *harness) drawn(alt string) {
	h.t.Helper()
	h.wait("the picture "+alt, func() bool { _, ok := h.p.FindSemantics(ggui.RoleImage, alt); return ok })
	h.p.Settle(50 * time.Millisecond)
}

func (h *harness) relation(id backend.ID) backend.Relation {
	return relationIn(h.p.Read(h.m.Contacts), id)
}

func TestFriendsPage(t *testing.T) {
	h := ready(t, desktop)
	h.p.Do(h.m.OpenFriends)
	h.named("Open conversation with Marlow") // the one online
	if _, ok := h.p.Find("Open conversation with Rowan"); ok {
		t.Error("a friend who is offline is among those online")
	}
	h.shot("friends-online", desktop)
	h.p.Do(func(u ggui.UI) { u.Set(h.m.FriendsTab, 1) })
	h.named("Open conversation with Rowan")
	h.shot("friends", desktop)
	h.p.Do(func(u ggui.UI) { u.Set(h.m.FriendsTab, 2) })
	h.named("Accept friend request from Hazel")
	h.shot("friends-pending", desktop)
	h.p.Tap("Add Friend")
	h.named("Username")
	h.shot("friends-add", desktop)
	h.p.Tap("Pending")
	h.p.Tap("Accept friend request from Hazel")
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
	h.wait("the answer", func() bool { return h.p.Read(h.m.FriendAnswer).sent == "clyde" })
	h.p.Do(func(u ggui.UI) {
		u.Set(h.m.FriendDraft, "no_one")
		h.m.AddFriend(u)
	})
	h.wait("the refusal", func() bool { return h.p.Read(h.m.FriendAnswer).failed == friendRefused })
}

func TestProfile(t *testing.T) {
	h := ready(t, desktop)
	h.p.Do(func(u ggui.UI) { h.m.ShowProfile(u, fake.DemoFriend) })
	h.see("tea club")
	// Its board is what shows first, with the games it put there.
	h.see("Leaf & Kettle")
	h.see("Looking for tips")
	h.see("Friends Since")
	h.drawn("Profile effect")
	h.shot("profile", desktop)
	h.p.Tap("Message Marlow")
	h.wait("the conversation", func() bool { return h.p.Read(h.m.Channel) == fake.DemoDMFriend })
	if _, ok := h.p.FindText("tea club"); ok {
		t.Error("the profile stayed open")
	}
	// A profile that does not load still says who it is.
	h.s.SendErr = errors.New("refused")
	h.p.Do(func(u ggui.UI) { h.m.ShowProfile(u, fake.DemoBot) })
	h.see("Unable to load parts of profile")
}

func TestBlockedMessagesAreHidden(t *testing.T) {
	h := ready(t, desktop)
	h.see("hello from marlow_k (Maple Lodge)")
	if err := h.s.SetRelation(context.Background(), fake.DemoFriend.ID, backend.RelationBlocked); err != nil {
		t.Fatal(err)
	}
	h.wait("the messages to hide", func() bool { _, ok := h.p.FindText("hello from marlow_k (Maple Lodge)"); return !ok })
	h.shot("blocked", desktop)
	h.p.Tap("Show")
	h.see("hello from marlow_k (Maple Lodge)")
	h.p.Tap("Hide")
	h.wait("the messages to hide again", func() bool { _, ok := h.p.FindText("hello from marlow_k (Maple Lodge)"); return !ok })
}

// A member's row opens the small card beside it; its name there opens the
// whole profile, and its field writes to the account.
func TestProfilePopout(t *testing.T) {
	h := ready(t, desktop)
	h.open(fake.DemoDev)
	h.p.Tap("Profile of Marlow")
	h.named("Message @Marlow")
	h.see("tea club")
	h.see("Game Collection")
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
	h.see("Share Profile")
	h.see("View Main Profile")
	h.shot("profile-more", desktop)
	h.p.Key("escape")
	// What there is to do about being friends is under a button of its own.
	h.p.Tap("Friends with Marlow")
	h.see("Remove Friend")
}

func TestProfileActivity(t *testing.T) {
	h := ready(t, desktop)
	h.p.Do(func(u ggui.UI) { h.m.ShowProfile(u, fake.DemoFriend) })
	h.see("Steeping")
	h.named("Activity")
	h.p.Tap("Activity")
	h.see("Recent activity")
	for _, text := range []string{"Current activity", "Playing", "Opening: two stars", "Kettle Song", "The Steepers, Rowan", "Night Train", "5h ago", "Harbor Lights", "2d ago"} {
		h.see(text)
	}
	h.shot("profile-activity", desktop)
}

// A badge tells of itself once Discord was asked, as the pointer is on it.
func TestBadgeCard(t *testing.T) {
	h := ready(t, desktop)
	h.p.Do(func(u ggui.UI) { h.m.ShowProfile(u, fake.DemoFriend) })
	h.see("Friends Since")
	h.drawn("Early Tea Drinker")
	at, _ := h.p.FindSemantics(ggui.RoleImage, "Early Tea Drinker")
	h.p.Move(at.Rect.Center())
	h.p.Advance(time.Second)
	h.p.Advance(time.Second)
	h.see("KETTLE")
	h.see("Since 1/8/23")
	h.shot("profile-badge", desktop)
}

func TestNewMessage(t *testing.T) {
	h := ready(t, desktop)
	h.p.Tap("Direct Messages")
	h.p.Tap("Create Message")
	h.see("1 / 10 member limit")
	h.p.Tap("Pick Marlow")
	h.p.Tap("Pick Rowan")
	h.see("3 / 10 member limit")
	h.shot("new-message", desktop)
	h.p.Tap("Create Group Message")
	h.wait("the group to open", func() bool { return h.p.Read(h.m.Current).Name == "Marlow, Rowan" })
}

// A profile that was shown is kept: shown again it is there at once, and
// Discord is asked for it again only once it is old, or has changed.
func TestProfileIsKept(t *testing.T) {
	h := ready(t, desktop)
	h.p.Do(func(u ggui.UI) { h.m.ShowProfile(u, fake.DemoFriend) })
	h.wait("Discord to be asked", func() bool { return h.s.ProfileAsks() > 0 })
	h.see("tea club")
	h.named("Note")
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

// A card opens at once with what the session knows already, the roles
// among it, and is filled in when Discord's answer is here.
func TestPopoutShowsWhatIsKnown(t *testing.T) {
	h := ready(t, desktop)
	h.open(fake.DemoDev)
	h.s.Delay = 400 * time.Millisecond
	h.p.Tap("Profile of Marlow")
	h.named("Message @Marlow")
	h.p.Frame()
	if _, ok := h.p.FindText("maintainers"); !ok {
		t.Error("the roles are not shown before the profile is here")
	}
	if _, ok := h.p.FindText("1 Mutual Server"); ok {
		t.Fatal("the profile was here already: the test proves nothing")
	}
	h.see("1 Mutual Server")
}

// The roles of a card go on two rows, with a count that shows the rest.
func TestPopoutRoles(t *testing.T) {
	var roles []backend.Role
	for i := range 12 {
		roles = append(roles, backend.Role{ID: backend.ID(i + 1), Name: fmt.Sprintf("a role of some length %d", i)})
	}
	if got := hidden(roles, 268, 4, 36); got != 10 {
		t.Errorf("%d roles are left out of two rows, want 10", got)
	}
	if got := hidden(roles[:2], 268, 4, 36); got != 0 {
		t.Errorf("%d of two roles are left out", got)
	}
}

// A banner without a picture or a color is of the color the account's
// picture is mostly of.
func TestMostly(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 40, 40))
	for y := range 40 {
		for x := range 40 {
			c := color.RGBA{200, 30, 30, 255}
			if y < 12 {
				c = color.RGBA{20, 20, 220, 255}
			}
			img.Set(x, y, c)
		}
	}
	if got := mostly(img); got != (color.RGBA{204, 28, 28, 255}) {
		t.Errorf("mostly = %v, want the red, in the middle of its step", got)
	}
	// What is seen through counts as black.
	if got := mostly(image.NewRGBA(image.Rect(0, 0, 8, 8))); got != (color.RGBA{0, 0, 0, 255}) {
		t.Errorf("mostly of nothing = %v, want black", got)
	}
}

// An effect's layers come and go as they are timed.
func TestEffectLayersAreTimed(t *testing.T) {
	var got []bool
	playLayer(context.Background(), backend.EffectLayer{Start: time.Millisecond, Length: time.Millisecond}, func(v bool) { got = append(got, v) })
	if !slices.Equal(got, []bool{true, false}) {
		t.Errorf("a layer that starts late and plays once went %v", got)
	}
	ctx, stop := context.WithCancel(context.Background())
	got = nil
	playLayer(ctx, backend.EffectLayer{Length: time.Millisecond, Pause: time.Millisecond, Loop: true}, func(v bool) {
		if got = append(got, v); len(got) == 4 {
			stop()
		}
	})
	if !slices.Equal(got, []bool{false, true, false, true}) {
		t.Errorf("a layer that loops after a pause went %v", got)
	}
	// One that loops without a rest never goes.
	playLayer(context.Background(), backend.EffectLayer{Length: time.Millisecond, Loop: true}, func(bool) { t.Error("a layer that loops on its own was hidden") })
}

// A conversation is taken off the list from its row; a group asks first.
func TestCloseConversation(t *testing.T) {
	h := ready(t, desktop)
	h.p.Do(func(u ggui.UI) { h.m.OpenFriends(u) })
	row, ok := h.p.Find("Marlow")
	if !ok {
		t.Fatal("no row of the conversation")
	}
	h.p.Move(row.Center())
	h.named("Close DM Marlow")
	h.shot("home-hover", desktop)
	h.p.Tap("Close DM Marlow")
	h.gone("Marlow")
	group, _ := h.p.Find("Marlow, Clyde")
	h.p.Move(group.Center())
	h.named("Leave Group Marlow, Clyde")
	h.p.Tap("Leave Group Marlow, Clyde")
	h.see("Leave 'Marlow, Clyde'")
	h.shot("leave-group", desktop)
	h.p.Tap("Leave Group")
	h.gone("Marlow, Clyde")
}

// A menu opened before the whole profile is here stays open when it comes.
func TestProfileMenuOutlivesLoading(t *testing.T) {
	loaded := func(h *harness) {
		t.Helper()
		h.wait("the profile", func() bool { return h.s.ProfileAsks() > 0 })
		h.p.Settle(300 * time.Millisecond)
	}
	h := ready(t, desktop)
	h.s.Delay = 1500 * time.Millisecond
	h.p.Do(func(u ggui.UI) { h.m.ShowProfile(u, fake.DemoFriend) })
	h.p.Tap("More about Marlow")
	h.named("Block")
	if h.s.ProfileAsks() != 0 {
		t.Skip("the profile was here before the menu could be opened")
	}
	loaded(h)
	h.see("Friends Since")
	if !h.has("Block") {
		t.Error("the menu closed when the profile came")
	}
	h.p.Key("escape")
	h.p.Key("escape")
	h.gone("Friends Since")

	// Nor does one close as an older profile is asked for again.
	later := h.m.Now().Add(2 * profileFresh)
	h.m.Now = func() time.Time { return later }
	asked := h.s.ProfileAsks()
	h.p.Do(func(u ggui.UI) { h.m.ShowProfile(u, fake.DemoFriend) })
	h.p.Tap("Moderate Marlow")
	h.named("Change Nickname")
	h.wait("the profile again", func() bool { return h.s.ProfileAsks() > asked })
	h.p.Settle(300 * time.Millisecond)
	if !h.has("Change Nickname") {
		t.Error("the menu closed when the profile was read again")
	}
}

// The header of a direct message has its own buttons, and makes a group of
// it and some friends.
func TestAddToDM(t *testing.T) {
	h := ready(t, desktop)
	h.p.Do(func(u ggui.UI) { h.m.SelectGuild(u, backend.Home) })
	h.named("Add to DM")
	h.named("Start Voice Call")
	if h.has("Notification Settings") {
		t.Error("a direct message has the bell of a channel")
	}
	h.shot("dm", desktop)
	h.p.Tap("Add to DM")
	h.see("2 / 10 member limit")
	h.shot("dm-add", desktop)
	var other string
	for _, c := range h.p.Read(h.m.Contacts) {
		if isFriend(c) && c.User.ID != h.p.Read(h.m.Current).Peer.ID {
			other = c.User.Name
		}
	}
	if h.has("Pick " + h.p.Read(h.m.Current).Name) {
		t.Error("the one written to can be picked again")
	}
	if other == "" {
		t.Skip("the demo has one friend only")
	}
	h.p.Tap("Pick " + other)
	h.see("3 / 10 member limit")
	h.p.Tap("Create Group Message")
	h.wait("the group", func() bool { return h.p.Read(h.m.Current).Kind == backend.KindGroupDM })
}

// The small card tells of the voice channel an account is in, and of the
// screen it shares there, with the way into the channel.
func TestTalkCard(t *testing.T) {
	h := ready(t, desktop)
	h.s.SetProfile(backend.Profile{User: fake.DemoFriend, Status: backend.StatusOnline})
	rowan := backend.Talker{User: backend.User{ID: 7001, Name: "Rowan", Username: "rowan"}}
	friend := backend.Talker{User: fake.DemoFriend}
	h.s.SetTalkers(fake.DemoVoice, friend, rowan, rowan, rowan, rowan)
	h.open(fake.DemoDev)
	h.p.Tap("Profile of Marlow")
	h.see("In voice")
	h.see("in Maple Lodge")
	h.shot("profile-talks", desktop)
	h.p.Key("escape")
	friend.Sharing = true
	h.s.SetTalkers(fake.DemoVoice, friend, rowan, rowan, rowan, rowan)
	h.p.Tap("Profile of Marlow")
	h.see("Streaming")
	h.shot("profile-streams", desktop)
	h.p.Tap("Join Voice")
	h.wait("the call", func() bool { return h.s.Call().State == backend.CallOn })
	h.p.Tap("Profile of Marlow")
	h.named("Open Voice")
}

// The profile of an account leads to the one it has outside the server, and
// to sending its address to others.
func TestProfileViewsAndSharing(t *testing.T) {
	h := ready(t, desktop)
	// What is known of an account shows at once, and the rest moves what is
	// under it as it comes: nothing is to be tapped before.
	whole := func(guild backend.ID) {
		t.Helper()
		h.wait("the whole profile", func() bool { _, ok := h.m.profiles[profileKey{guild, fake.DemoFriend.ID}]; return ok })
		h.p.Settle(time.Second)
	}
	h.p.Do(func(u ggui.UI) { h.m.ShowProfile(u, fake.DemoFriend) })
	h.see("Member Since")
	whole(fake.DemoGuild)
	h.p.Tap("More about Marlow")
	h.p.Tap("View Main Profile")
	whole(backend.Home)
	h.p.Tap("More about Marlow")
	h.p.Tap("View Per-server Profile")
	h.p.Settle(time.Second)
	h.p.Tap("More about Marlow")
	h.p.Tap("Share Profile")
	h.see("Select where you want to share this message.")
	h.p.Tap("Search places")
	h.p.Text("ran")
	h.p.Tap("Send to random")
	h.p.Tap("Optional message")
	h.p.Text("meet them")
	h.shot("share-profile", desktop)
	h.p.Tap("Copy Link")
	h.see("Link Copied!")
	h.p.Tap("Send")
	h.wait("the address to be sent", func() bool {
		got, _ := h.s.Messages(context.Background(), fake.DemoRandom, 0, 50)
		return len(got) > 0 && got[len(got)-1].Content == profileLink(fake.DemoFriend.ID)+"\nmeet them"
	})
	// Under the address is the card of the account, which leads to it.
	h.p.Key("escape")
	h.p.Settle(4 * time.Second)
	h.open(fake.DemoRandom)
	h.named("View Profile")
	h.shot("profile-link", ggui.Sz(1280, 1000))
	h.p.Tap("View Profile")
	h.named("Close profile")
}

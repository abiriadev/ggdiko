package app

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/ironpark/ggui"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/backend/fake"
)

func (h *harness) gone(name string) {
	h.t.Helper()
	h.wait(name+" to go", func() bool { _, ok := h.p.Find(name); return !ok })
}

// typed puts text in the field of a name, in place of what is there.
func (h *harness) typed(field, text string) {
	h.t.Helper()
	h.p.Tap(field)
	h.p.Key("Ctrl+A")
	h.p.Text(text)
}

func (h *harness) channelNamed(name string) backend.Channel {
	for _, c := range h.p.Read(h.m.Channels) {
		if c.Name == name {
			return c
		}
	}
	return backend.Channel{}
}

func (h *harness) channelIn(u ggui.UI, id backend.ID) backend.Channel {
	for _, c := range u.Peek(h.m.Channels) {
		if c.ID == id {
			return c
		}
	}
	return backend.Channel{}
}

// TestCopyChannel makes a channel with the settings of another.
func TestCopyChannel(t *testing.T) {
	h := ready(t, desktop)
	h.p.Do(func(u ggui.UI) { h.m.copyChannelDialog(u, u.Peek(h.m.Current)) })
	h.see("in Text Channels")
	h.p.Settle(300 * time.Millisecond)
	h.shot("manage-copy-channel", desktop)
	h.p.Tap("Channel Name")
	h.p.Text("general 2")
	h.p.Tap("Create Channel")
	h.wait("the copy", func() bool { return h.p.Read(h.m.Current).Name == "general-2" })
	if c := h.channelNamed("general-2"); c.ParentID != 1001 || c.Kind != backend.KindText {
		t.Errorf("made %+v", c)
	}
}

func TestCreateChannel(t *testing.T) {
	// Tall, or the dialog scrolls.
	tall := ggui.Sz(1100, 860)
	h := ready(t, tall)
	h.shot("manage-sidebar", tall)
	h.p.Tap("Create Channel in Development")
	h.see("in Development")
	if _, ok := h.p.Find("Go on to create it"); ok {
		t.Error("a channel with no name can be made")
	}
	h.p.Settle(300 * time.Millisecond)
	h.shot("manage-new-channel-empty", tall)
	// A channel to write in has neither capitals nor spaces in its name.
	h.p.Tap("Channel Name")
	h.p.Text("Green House")
	h.p.Tap("Private Channel")
	h.shot("manage-new-channel", tall)
	// Who sees it is asked next, and back again nothing is lost.
	h.p.Tap("Go on to create it")
	h.see("Add members or roles")
	h.p.Settle(300 * time.Millisecond)
	h.p.Tap("Back")
	h.see("green-house")
	h.p.Settle(300 * time.Millisecond)
	h.p.Tap("Go on to create it")
	h.named("Create it")
	h.p.Settle(300 * time.Millisecond)
	h.p.Tap("tea club")
	h.p.Settle(300 * time.Millisecond)
	h.shot("manage-new-channel-roles", tall)
	h.p.Tap("Create it")
	h.wait("the channel", func() bool { return h.p.Read(h.m.Current).Name == "green-house" })
	c := h.channelNamed("green-house")
	if c.ParentID != 1004 || c.Kind != backend.KindText {
		t.Errorf("made %+v", c)
	}
	if o := h.s.Overwrites(c.ID); len(o) != 2 || !o[0].Deny.Has(backend.MayView) || o[1].ID != 8 || !o[1].Allow.Has(backend.MayView) {
		t.Errorf("seen by %+v", o)
	}
}

func TestCreateCategory(t *testing.T) {
	h := ready(t, desktop)
	h.p.Tap("Server Menu")
	h.shot("manage-menu", desktop)
	h.p.Tap("Create Category")
	h.p.Tap("Category Name")
	h.p.Text("Garden")
	h.shot("manage-new-category", desktop)
	h.p.Tap("Go on to create it")
	h.wait("the category", func() bool { return h.channelNamed("Garden").Kind == backend.KindCategory })
}

func TestEditChannel(t *testing.T) {
	h := ready(t, ggui.Sz(1280, 1400))
	open := func() { h.p.Do(func(u ggui.UI) { h.m.editChannel(u, u.Peek(h.m.Current)) }) }
	open()
	h.named("Channel Topic")
	h.shot("channel-overview", ggui.Sz(1280, 1400))
	h.typed("Channel Name", "lobby")
	h.typed("Channel Topic", "in")
	// What is pressed goes around the caret, which stays in the middle.
	h.p.Tap("Bold")
	h.p.Settle(50 * time.Millisecond)
	h.p.Text("Come")
	h.p.Tap("Slowmode")
	h.p.Tap("30 seconds")
	h.p.Tap("Content Visibility: Spoiler Channel")
	h.s.SendErr = errors.New("missing permissions")
	h.save()
	h.wait("the complaint", func() bool { return len(h.m.toasts) == 1 })
	h.s.SendErr = nil
	h.save()
	h.wait("the new name", func() bool { return h.p.Read(h.m.Current).Name == "lobby" })
	want := backend.ChannelEdit{Name: "lobby", Topic: "in**Come**", Parent: 1001, Slow: 30 * time.Second}
	got := h.s.ChannelSettings(fake.DemoGeneral)
	if got.Name != want.Name || got.Topic != want.Topic || got.Parent != want.Parent || got.Slow != want.Slow || got.Adult || !got.Spoiler {
		t.Errorf("settings = %+v", got)
	}
	h.p.Settle(900 * time.Millisecond)
	h.gone("Save Changes")

	// Deleting asks first, and closes what showed the channel.
	h.p.Tap("Delete Channel")
	h.named("Delete it")
	h.p.Settle(300 * time.Millisecond)
	h.shot("manage-delete-channel", ggui.Sz(1280, 1400))
	if !h.channelNamed("lobby").ID.Valid() {
		t.Error("deleted before it was confirmed")
	}
	h.p.Tap("Delete it")
	h.wait("the channel to go", func() bool { return !h.channelNamed("lobby").ID.Valid() })
	h.wait("the settings to close", func() bool { return h.m.leaving == nil })
	if got := h.p.Read(h.m.Channel); got != fake.DemoRandom {
		t.Errorf("shows %v", got)
	}
}

// TestChannelInvites lists the invites to one channel.
func TestChannelInvites(t *testing.T) {
	h := ready(t, desktop)
	h.p.Do(func(u ggui.UI) { h.m.editChannel(u, h.channelIn(u, fake.DemoRandom)) })
	h.page("Invites")
	h.see("Here's a list of all active invite links. You can revoke any one or create one.")
	h.see("open-door")
	h.named("Pause Invites")
	h.gone("Create Invite Link")
	h.shot("channel-invites", desktop)
}

func TestEditCategory(t *testing.T) {
	h := ready(t, desktop)
	h.p.Do(func(u ggui.UI) { h.m.editChannel(u, h.channelIn(u, 1004)) })
	h.named("Category Name")
	for _, name := range []string{"Channel Topic", "Invites", "Integrations"} {
		if _, ok := h.p.Find(name); ok {
			t.Errorf("a category has %s", name)
		}
	}
	h.typed("Category Name", "Workshop")
	h.save()
	h.wait("the new name", func() bool { return h.channelNamed("Workshop").ID == 1004 })
}

// TestEditVoiceChannel changes what only a voice channel has.
func TestEditVoiceChannel(t *testing.T) {
	h := ready(t, ggui.Sz(1280, 1400))
	var c backend.Channel
	for _, o := range h.s.Channels(fake.DemoGuild) {
		if o.Kind == backend.KindVoice {
			c = o
			break
		}
	}
	h.p.Do(func(u ggui.UI) { h.m.editChannel(u, c) })
	h.named("Bitrate")
	if _, ok := h.p.Find("Channel Topic"); ok {
		t.Error("a voice channel has a topic")
	}
	h.p.Tap("Region Override")
	h.p.Tap("Japan")
	h.p.Tap("720p")
	h.shot("channel-voice", ggui.Sz(1280, 1400))
	h.save()
	h.wait("the region", func() bool { got := h.s.ChannelSettings(c.ID); return got.Region == "japan" && got.HD })
}

func TestChannelPermissions(t *testing.T) {
	h := ready(t, desktop)
	h.p.Do(func(u ggui.UI) { h.m.editChannel(u, u.Peek(h.m.Current)) })
	h.p.Tap("Permissions")
	h.see("Use permissions to customize who can do what in this channel.")
	h.p.Tap("Advanced permissions")
	h.named("View Channel, Deny")
	h.shot("channel-permissions", ggui.Sz(1280, 1400))
	if _, ok := h.p.FindText("Speak"); ok {
		t.Error("a text channel has permissions of a voice channel")
	}
	h.p.Tap("View Channel, Deny")
	// It is a private one now, which tells who sees it.
	h.see("Who can access this channel?")
	h.p.Tap("Add members or roles")
	h.named("Search roles")
	h.p.Settle(300 * time.Millisecond)
	h.shot("channel-add-roles", desktop)
	h.p.Tap("tea club")
	h.p.Tap("Done")
	h.named("Remove tea club")
	h.shot("channel-private", ggui.Sz(1280, 1400))
	h.save()
	want := []backend.Overwrite{{ID: fake.DemoGuild, Name: "everyone", Deny: backend.MayView}, {ID: 8, Name: "tea club", Allow: backend.MayView}}
	same := func() bool {
		got := h.s.Overwrites(fake.DemoGeneral)
		return slices.Equal(saying(got), saying(want))
	}
	h.wait("the permissions", same)
	h.p.Settle(900 * time.Millisecond)
	h.gone("Save Changes")

	// The category says otherwise, and can be followed again.
	h.p.Tap("Sync Now")
	h.p.Tap("Sync Permissions")
	want = h.s.Overwrites(1001)
	h.wait("the category's", same)
	h.gone("Sync Now")
}

func openSettingsOf(h *harness) {
	h.t.Helper()
	h.p.Tap("Server Menu")
	h.p.Tap("Server Settings")
	h.named("Close settings")
}

// save saves the changes of a page, once the bar that offers to has come to
// rest.
func (h *harness) save() {
	h.t.Helper()
	h.named("Save Changes")
	h.p.Settle(700 * time.Millisecond)
	h.p.Tap("Save Changes")
}

// page shows a page of the open window of settings: those far down its
// list are out of sight.
func (h *harness) page(name string) {
	h.t.Helper()
	h.p.Do(func(u ggui.UI) { u.Set(h.m.settingsAt, name) })
}

func TestRenameServer(t *testing.T) {
	h := ready(t, desktop)
	openSettingsOf(h)
	h.named("Server name")
	h.shot("manage-overview", desktop)
	h.typed("Server name", "Birch Lodge")
	h.save()
	h.wait("the new name", func() bool { return h.p.Read(h.m.Guilds)[0].Name == "Birch Lodge" })
}

func TestRoles(t *testing.T) {
	tall := ggui.Sz(1280, 1400) // that no switch is below the window
	h := ready(t, tall)
	openSettingsOf(h)
	h.p.Tap("Roles")
	h.named("Edit role maintainers")
	h.shot("manage-roles", tall)
	h.p.Tap("Create Role")
	h.named("Role name") // it is there at once, to be changed
	h.typed("Role name", "gardeners")
	h.p.Tap("Color #2ecc71")
	h.p.Tap("Display role members separately from online members")
	h.shot("role-display", tall)

	// Another role is not shown while this one has changes.
	h.p.Tap("Role tea club")
	h.p.Settle(200 * time.Millisecond)
	h.see("Edit Role \u2014 gardeners")
	h.p.Settle(1200 * time.Millisecond)
	h.save()
	made := func() backend.Role { roles := h.s.Roles(fake.DemoGuild); return roles[len(roles)-1] }
	h.wait("the role", func() bool {
		return made().Edit() == (backend.RoleEdit{Name: "gardeners", Color: 0x2ecc71, Hoist: true})
	})
	h.p.Settle(900 * time.Millisecond)

	h.p.Tap("Role tea club")
	h.see("Edit Role \u2014 tea club")
	h.p.Tap("Permissions")
	h.typed("Search permissions", "admin")
	h.p.Tap("Administrator")
	h.shot("role-permissions", tall)
	h.save()
	h.wait("the permission", func() bool {
		got := h.s.Roles(fake.DemoGuild)[1]
		return got.Permissions.Has(backend.MayAdminister) && got.Mentionable
	})
	h.p.Settle(900 * time.Millisecond)

	// Who has it, and who is to.
	h.p.Tap("Manage Members")
	h.named("Remove Marlow")
	h.shot("role-members", tall)
	has := func() bool {
		p, _ := h.s.Profile(context.Background(), fake.DemoGuild, fake.DemoFriend.ID)
		return slices.ContainsFunc(p.Roles, func(r backend.Role) bool { return r.Name == "tea club" })
	}
	h.p.Tap("Remove Marlow")
	h.wait("the role to go", func() bool { return !has() })

	h.p.Tap("Role gardeners")
	h.see("Edit Role \u2014 gardeners")
	h.p.Tap("More Options")
	h.p.Tap("Delete")
	h.p.Tap("Okay")
	h.named("Edit role maintainers") // back at the list
	h.gone("Edit role gardeners")

	// Everyone's role has nothing but permissions, and cannot be deleted.
	h.p.Tap("Edit role @everyone")
	h.see("Edit Role \u2014 @everyone")
	if _, ok := h.p.Find("Role name"); ok {
		t.Error("everyone's role can be renamed")
	}
	h.p.Tap("More Options")
	if _, ok := h.p.Find("Delete"); ok {
		t.Error("everyone's role can be deleted")
	}
}

func TestInvitesAndBans(t *testing.T) {
	h := ready(t, desktop)
	openSettingsOf(h)
	h.p.Tap("Invites")
	h.named("Revoke tea-for-two")
	h.see("#random")
	h.see("41")
	row, ok := h.p.FindSemantics(ggui.RoleText, "tea-for-two")
	if !ok {
		t.Fatal("no invite")
	}
	h.p.Move(row.Rect.Center())
	h.p.Settle(200 * time.Millisecond)
	h.shot("manage-invites", desktop)
	// It goes at once, as in Discord.
	h.p.Tap("Revoke tea-for-two")
	h.gone("Revoke tea-for-two")
	h.named("Revoke open-door")
	h.p.Tap("Pause Invites")
	h.see("Security Actions")
	h.p.Settle(300 * time.Millisecond)
	h.shot("manage-pause", ggui.Sz(1280, 800))
	h.p.Tap("Pause DMs")
	h.p.Tap("Save")
	h.wait("the messages to be paused", func() bool {
		p, _ := h.s.Pauses(t.Context(), fake.DemoGuild)
		return p.Messages.Equal(demoNow.Add(2*time.Hour)) && p.Invites.IsZero()
	})
	h.wait("the server to be secured", func() bool { g := h.p.Read(h.m.Guilds)[0]; return g.Secured && !g.InvitesPaused })
	h.page("Bans")
	h.see("Advertising")
	h.shot("manage-bans", desktop)
	h.p.Tap("Unban Spam Bot")
	h.see("No Bans")
	h.p.Key("Escape")
	h.wait("the settings to close", func() bool { return h.m.leaving == nil })

	h.s.SendErr = errors.New("not now")
	openSettingsOf(h)
	h.p.Tap("Invites")
	h.see("Not now.")
	h.s.SendErr = nil
	h.p.Tap("Retry")
	h.named("Revoke open-door")
}

// TestPausedServer shows that nobody can come into a server for now.
func TestPausedServer(t *testing.T) {
	tall := ggui.Sz(1100, 1000)
	h := ready(t, tall)
	pause := func(p backend.Pauses) {
		t.Helper()
		if err := h.s.SetPauses(t.Context(), fake.DemoGuild, p); err != nil {
			t.Fatal(err)
		}
		h.wait("what is paused", func() bool {
			g := h.p.Read(h.m.Guilds)[0]
			return g.Secured && g.InvitesPaused == !p.Invites.IsZero()
		})
		h.p.Settle(time.Second)
	}
	// A mention takes the place of the mark.
	h.p.Do(func(u ggui.UI) { h.m.MarkAllRead(u, fake.DemoRandom) })
	h.wait("nothing to read", func() bool { return h.p.Read(h.m.Guilds)[0].Mentions == 0 })
	pause(backend.Pauses{Messages: demoNow.Add(time.Hour)})
	if h.has("Invites paused") {
		t.Error("the rail has a mark for paused messages")
	}
	pause(backend.Pauses{Invites: demoNow.Add(time.Hour)})
	h.see("Invites paused")
	h.p.Tap("Server Menu")
	h.named("Edit Security Actions")
	h.p.Text("copy")
	h.p.Key("right")
	h.named("Copy Server Banner Image Link")
	h.shot("server-paused", tall)
	h.p.Key("enter")
	h.wait("the ID", func() bool { return ggui.CurrentClipboard().Read() == fake.DemoGuild.String() })
}

func TestModerate(t *testing.T) {
	h := ready(t, desktop)
	profile := func() backend.Profile {
		p, _ := h.s.Profile(context.Background(), fake.DemoGuild, fake.DemoFriend.ID)
		return p
	}
	open := func() {
		t.Helper()
		h.p.Do(func(u ggui.UI) { h.m.ShowProfile(u, fake.DemoFriend) })
		h.named("Moderate Marlow")
	}
	open()
	h.p.Tap("Moderate Marlow")
	h.shot("manage-moderate", desktop)
	h.p.Tap("Time Out")
	h.p.Tap("For 1 hour")
	h.see("Timed out until " + demoNow.Add(time.Hour).Format("January 2, 15:04") + ".")
	h.p.Tap("Moderate Marlow")
	h.p.Tap("End Time-out")
	h.wait("the end", func() bool {
		_, ok := h.p.FindText("Timed out until " + demoNow.Add(time.Hour).Format("January 2, 15:04") + ".")
		return !ok && profile().TimedOut.IsZero()
	})

	h.p.Tap("Moderate Marlow")
	h.p.Tap("Change Roles")
	h.named("Save Roles")
	h.shot("manage-member-roles", desktop)
	h.p.Tap("Roles")
	h.p.Tap("maintainers")
	h.p.Key("Escape")
	h.p.Tap("Save Roles")
	h.wait("the roles", func() bool { return len(profile().Roles) == 1 })
	if got := profile().Roles[0].Name; got != "tea club" {
		t.Errorf("left with %q", got)
	}

	h.p.Tap("Moderate Marlow")
	h.p.Tap("Ban")
	h.p.Tap("Reason")
	h.p.Text("no tea")
	h.shot("manage-ban", desktop)
	h.p.Tap("Ban")
	h.gone("Moderate Marlow")
	bans, _ := h.s.Bans(context.Background(), fake.DemoGuild)
	if n := len(bans); n != 2 || bans[1].User.ID != fake.DemoFriend.ID || bans[1].Reason != "no tea" {
		t.Errorf("bans = %+v", bans)
	}
}

func TestManageOnlyWhereAllowed(t *testing.T) {
	h := ready(t, desktop)
	for may, want := range map[backend.Permissions]int{0: 0, backend.MayKick: 0, backend.MayManageChannels: 2, backend.MayBan: 0, backend.MayMakeEvents: 1, backend.MayManageEvents: 0, backend.MayAll: 3} {
		if got := len(h.m.makeEntries(backend.Guild{May: may})); got != want {
			t.Errorf("with %b: %d entries, want %d", may, got, want)
		}
	}
	h.p.Do(func(u ggui.UI) { h.m.SelectGuild(u, fake.DemoLongGuild) })
	h.p.Tap("Server Menu")
	h.see("Notification Settings")
	if _, ok := h.p.FindText("Server Settings"); ok {
		t.Error("the settings of a server are offered to one who may not change them")
	}
	h.p.Key("escape")
	h.gone("Edit Channel")
	// Nor over one who ranks higher.
	p := backend.Profile{User: fake.DemoFriend}
	if moderateButton(h.m, backend.Guild{May: backend.MayKick | backend.MayBan | backend.MayTimeOut}, p, nil, nil) != nil {
		t.Error("offers to moderate someone who ranks higher")
	}
}

func TestColorOf(t *testing.T) {
	for text, want := range map[string]uint32{"": 0, "#3498db": 0x3498db, " 00ff00": 0xff00} {
		if got, ok := colorOf(text); !ok || got != want {
			t.Errorf("%q = %x, %v", text, got, ok)
		}
	}
	for _, text := range []string{"#123", "red", "#12345678"} {
		if _, ok := colorOf(text); ok {
			t.Errorf("%q is taken for a color", text)
		}
	}
	if got := colorText(0xff00); got != "#00ff00" {
		t.Errorf("wrote %q", got)
	}
}

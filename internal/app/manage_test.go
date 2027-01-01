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
	h := ready(t, desktop)
	h.p.Do(func(u ggui.UI) { h.m.editChannelDialog(u, u.Peek(h.m.Current)) })
	h.named("Topic")
	h.shot("manage-edit-channel", desktop)
	h.typed("Name", "lobby")
	h.typed("Topic", "Come in")
	h.p.Tap("Slow mode")
	h.p.Tap("30 seconds")
	h.s.SendErr = errors.New("missing permissions")
	h.p.Tap("Save")
	h.see("Missing permissions.")
	h.s.SendErr = nil
	h.p.Tap("Save")
	h.wait("the new name", func() bool { return h.p.Read(h.m.Current).Name == "lobby" })
	want := backend.ChannelEdit{Name: "lobby", Topic: "Come in", Parent: 1001, Slow: 30 * time.Second}
	got := h.s.ChannelSettings(fake.DemoGeneral)
	if got.Name != want.Name || got.Topic != want.Topic || got.Parent != want.Parent || got.Slow != want.Slow || got.Adult {
		t.Errorf("settings = %+v", got)
	}
	h.gone("Topic")

	// Deleting asks first, and closes what showed the channel.
	h.p.Do(func(u ggui.UI) { h.m.editChannelDialog(u, u.Peek(h.m.Current)) })
	h.p.Tap("Delete Channel")
	h.named("Delete it")
	h.p.Settle(300 * time.Millisecond)
	h.shot("manage-delete-channel", desktop)
	if !h.channelNamed("lobby").ID.Valid() {
		t.Error("deleted before it was confirmed")
	}
	h.p.Tap("Delete it")
	h.wait("the channel to go", func() bool { return !h.channelNamed("lobby").ID.Valid() })
	h.gone("Topic")
	if got := h.p.Read(h.m.Channel); got != fake.DemoRandom {
		t.Errorf("shows %v", got)
	}
}

func TestEditCategory(t *testing.T) {
	h := ready(t, desktop)
	h.p.Do(func(u ggui.UI) { h.m.editChannelDialog(u, h.channelIn(u, 1004)) })
	h.named("Name")
	if _, ok := h.p.Find("Topic"); ok {
		t.Error("a category has a topic")
	}
	h.typed("Name", "Workshop")
	h.p.Tap("Save")
	h.wait("the new name", func() bool { return h.channelNamed("Workshop").ID == 1004 })
}

func TestChannelPermissions(t *testing.T) {
	h := ready(t, desktop)
	h.p.Do(func(u ggui.UI) { h.m.editChannelDialog(u, u.Peek(h.m.Current)) })
	h.p.Tap("Permissions")
	h.named("Who")
	h.shot("manage-permissions", desktop)
	if _, ok := h.p.FindText("Speak"); ok {
		t.Error("a text channel has permissions of a voice channel")
	}
	// The first of the choices is "Deny" of the first permission.
	h.p.Tap("Deny")
	h.p.Tap("Who")
	h.p.Tap("@tea club")
	h.p.Tap("Allow")
	h.p.Tap("Save Permissions")
	h.gone("Who")
	got := h.s.Overwrites(fake.DemoGeneral)
	want := []backend.Overwrite{{ID: fake.DemoGuild, Name: "everyone", Deny: backend.MayView}, {ID: 8, Name: "tea club", Allow: backend.MayView}}
	if !slices.Equal(got, want) {
		t.Errorf("overwrites = %+v, want %+v", got, want)
	}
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
	h := ready(t, desktop)
	openSettingsOf(h)
	h.p.Tap("Roles")
	h.named("Edit role maintainers")
	h.shot("manage-roles", desktop)
	h.p.Tap("Create Role")
	h.named("Role name")
	h.p.Tap("Role name")
	h.p.Text("gardeners")
	h.typed("Role color", "#12")
	h.see("Six hexadecimal digits, like #3498db.")
	h.p.Tap("Color #2ecc71")
	h.p.Tap("Show its members apart in the member list")
	h.shot("manage-role", desktop)
	h.p.Tap("Create")
	h.named("Edit role gardeners") // the list follows
	roles := h.s.Roles(fake.DemoGuild)
	if got := roles[len(roles)-1].Edit(); got != (backend.RoleEdit{Name: "gardeners", Color: 0x2ecc71, Hoist: true}) {
		t.Errorf("made %+v", got)
	}

	h.p.Tap("Edit role tea club")
	h.named("Role name")
	h.p.Tap("Administrator")
	h.p.Tap("Save Role")
	h.gone("Role name")
	if got := h.s.Roles(fake.DemoGuild)[1]; !got.Permissions.Has(backend.MayAdminister) || !got.Mentionable {
		t.Errorf("changed to %+v", got)
	}
	h.p.Tap("Edit role gardeners")
	h.p.Tap("Delete Role")
	h.p.Tap("Okay")
	h.gone("Edit role gardeners")

	// Everyone's role has no name to change and cannot be deleted.
	h.p.Tap("Edit role @everyone")
	h.see("What every member may do, whatever their other roles.")
	if _, ok := h.p.Find("Delete Role"); ok {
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
	h.shot("manage-invites", desktop)
	h.p.Tap("Revoke tea-for-two")
	h.see("Revoke Invite")
	h.p.Tap("Revoke")
	h.gone("Revoke tea-for-two")
	h.named("Revoke open-door")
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
	for may, want := range map[backend.Permissions]int{0: 0, backend.MayKick: 0, backend.MayManageChannels: 2, backend.MayBan: 1, backend.MaySeeAuditLog: 1, backend.MayManageEvents: 1, backend.MayAll: 4} {
		if got := len(h.m.manageEntries(backend.Guild{May: may})); got != want {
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

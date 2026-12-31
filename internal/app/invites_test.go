package app

import (
	"errors"
	"testing"
	"time"

	"github.com/ironpark/ggui"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/backend/fake"
)

func TestInviteTarget(t *testing.T) {
	chs := []backend.Channel{
		{ID: 1, Kind: backend.KindCategory},
		{ID: 2, Kind: backend.KindVoice, CanInvite: true},
		{ID: 3, Kind: backend.KindText},
		{ID: 4, Kind: backend.KindText, CanInvite: true},
		{ID: 5, Kind: backend.KindText, CanInvite: true},
		{ID: 6, ParentID: 5, Kind: backend.KindThread},
	}
	for shown, want := range map[backend.ID]backend.ID{0: 4, 3: 4, 5: 5, 6: 5, 2: 2} {
		if got := inviteTarget(chs, shown).ID; got != want {
			t.Errorf("with %d shown: %d, want %d", shown, got, want)
		}
	}
	if got := inviteTarget(chs[:2], 0).ID; got != 2 {
		t.Errorf("with a voice channel only: %d", got)
	}
	if got := inviteTarget(chs[2:3], 3).ID; got.Valid() {
		t.Errorf("where not allowed: %d", got)
	}
}

func TestInvite(t *testing.T) {
	h := ready(t, desktop)
	h.open(fake.DemoRandom)
	h.p.Tap("Invite to Server")
	h.see("https://discord.gg/not-a-real-invite-1")
	h.see("This link expires after 1 day, and any number of people can use it.")
	h.shot("invite", desktop)
	// A friend is sent the link in a direct message.
	h.p.Tap("Invite Marlow")
	h.see("Sent")
	h.p.Tap("Copy link")
	h.named("Copied link")
	h.shot("invite-copied", desktop)
	var got string
	h.p.Do(func(ggui.UI) { got = ggui.CurrentClipboard().Read() })
	if got != "https://discord.gg/not-a-real-invite-1" {
		t.Errorf("copied %q", got)
	}

	// The same choices make no other link; different ones do when asked.
	if _, ok := h.p.Find("Make New Link"); ok {
		t.Error("the same link can be asked for again")
	}
	h.p.Tap("Expires after")
	h.p.Tap("Never")
	h.p.Tap("Can be used")
	h.p.Tap("5 uses")
	if n := len(h.s.InvitesMade()); n != 1 {
		t.Fatalf("%d invites made before asking for another", n)
	}
	h.p.Tap("Make New Link")
	h.see("This link expires after 5 uses.")
	made := h.s.InvitesMade()
	if len(made) != 2 || made[0].Channel != fake.DemoRandom || made[0].Options != backend.DefaultInvite ||
		made[1].Options != (backend.InviteOptions{MaxUses: 5}) {
		t.Errorf("invites = %+v", made)
	}
}

func TestInviteFails(t *testing.T) {
	h := ready(t, desktop)
	h.s.SendErr = errors.New("no more invites")
	h.p.Tap("Invite to Server")
	h.see("The link was not made: no more invites")
	h.s.SendErr = nil
	h.p.Tap("Make New Link")
	h.see("https://discord.gg/not-a-real-invite-1")
}

func TestInviteOnlyWhereAllowed(t *testing.T) {
	h := ready(t, desktop)
	entries := func(guild backend.ID) (n int) {
		h.p.Do(func(ggui.UI) { n = len(h.m.inviteEntries(guild)) })
		return n
	}
	if a, b := entries(fake.DemoGuild), entries(fake.DemoLongGuild); a != 1 || b != 0 {
		t.Errorf("menus offer %d and %d ways to invite, want 1 and 0", a, b)
	}
	for _, guild := range []backend.ID{fake.DemoLongGuild, backend.Home} {
		h.p.Do(func(u ggui.UI) { h.m.SelectGuild(u, guild) })
		h.wait("the button to go", func() bool { _, ok := h.p.Find("Invite to Server"); return !ok })
	}
}

func TestInviteLabels(t *testing.T) {
	for want, o := range map[string]backend.InviteOptions{
		"This link never expires, and any number of people can use it.": {},
		"This link expires after 1 hour or 1 use.":                      {MaxAge: time.Hour, MaxUses: 1},
	} {
		if got := aboutInvite(o); got != want {
			t.Errorf("%+v = %q, want %q", o, got, want)
		}
	}
	for d, want := range map[time.Duration]string{0: "Never", 30 * time.Minute: "30 minutes", time.Hour: "1 hour", 7 * 24 * time.Hour: "7 days"} {
		if got := ageLabel(d); got != want {
			t.Errorf("%v = %q, want %q", d, got, want)
		}
	}
}

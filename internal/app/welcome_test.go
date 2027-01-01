package app

import (
	"testing"
	"time"

	"github.com/ironpark/ggui"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/backend/fake"
)

// TestWelcome begins a new server with what to do about it, each step dim
// once it is done, and an old one with its name.
func TestWelcome(t *testing.T) {
	h := ready(t, desktop)
	h.p.Do(h.m.JumpToTop)
	h.see("This is the beginning of this server.")
	h.gone("Invite your friends")

	id := backend.ID(time.Now().UnixMilli()-1420070400000) << 22
	h.s.AddGuild(backend.Guild{ID: id, Name: "Teapot Club", Owned: true, May: backend.MayAll},
		backend.Channel{ID: id + 1, GuildID: id, Name: "general", CanInvite: true, CanManage: true, CanPermit: true},
		backend.Channel{ID: id + 2, GuildID: id, Name: "cups", CanInvite: true, CanManage: true, CanPermit: true})
	h.p.Do(func(u ggui.UI) { h.m.SelectGuild(u, id) })
	h.see("This is your brand new, shiny server. Here are some steps to help you get started. For more, check out our Getting Started guide.")
	h.named("Personalize your server with an icon")
	h.named("Add your first app")
	h.shot("welcome", ggui.Sz(1100, 800))
	h.p.Tap("Unlock perks for everyone with Boosts")
	h.wait("the boosts", func() bool { return h.p.Read(h.m.Page) == PageBoosts })

	// Any other channel begins as itself, with the way to change it.
	h.open(id + 2)
	h.see("Welcome to #cups!")
	h.p.Tap("Edit Channel")
	h.see("Slowmode")
}

// TestLetIn lets a role into a private channel from its beginning.
func TestLetIn(t *testing.T) {
	h := ready(t, desktop)
	if err := h.s.SetOverwrite(t.Context(), fake.DemoRandom, backend.Overwrite{ID: fake.DemoGuild, Deny: backend.MayView}); err != nil {
		t.Fatal(err)
	}
	h.open(fake.DemoRandom)
	h.wait("a private channel", func() bool { h.p.Frame(); return h.p.Read(h.m.Current).Private })
	h.p.Do(h.m.JumpToTop)
	h.named("Add members or roles")
	h.shot("private-more", desktop)
	// A channel with little in it stands on its composer.
	if last, ok := h.p.FindText("a message nobody has read yet"); !ok || last.Rect.Origin.Y < 500 {
		t.Errorf("the message before the last is at %v of 720", last.Rect)
	}
	h.p.Tap("Add members or roles")
	role := h.s.Roles(fake.DemoGuild)[0]
	h.named(role.Name)
	h.shot("let-in", desktop)
	h.p.Tap(role.Name)
	h.p.Tap("Done")
	h.wait("the role let in", func() bool {
		for _, o := range h.s.Overwrites(fake.DemoRandom) {
			if o.ID == role.ID {
				return o.Allow&backend.MayView != 0
			}
		}
		return false
	})
}

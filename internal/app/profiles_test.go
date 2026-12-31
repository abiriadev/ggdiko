package app

import (
	"testing"
	"time"

	"github.com/ironpark/ggui"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/backend/fake"
)

func TestProfilesPage(t *testing.T) {
	h := ready(t, desktop)
	h.s.SetCollectibles(
		backend.Collectible{ID: 71, Kind: backend.CollectibleDecoration, Name: "Gold Ring", Picture: "demo:ring"},
		backend.Collectible{ID: 72, Kind: backend.CollectibleNameplate, Name: "Sunset", Picture: "demo:sunset"},
	)
	h.p.Tap("Settings")
	h.page(pageProfiles)
	h.named("Display Name")
	if h.has("Save Changes") {
		t.Fatal("the bar shows before anything changed")
	}
	own := func(guild backend.ID) backend.OwnProfile {
		p, err := h.s.OwnProfile(t.Context(), guild)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}

	// What is written is saved together.
	h.typed("Pronouns", "they/them")
	h.named("Save Changes")
	h.shot("profiles", desktop)
	h.p.Tap("Save Changes")
	h.wait("the profile", func() bool { p := own(backend.Home); return p.Pronouns == "they/them" })
	h.gone("Save Changes")

	// What was bought is worn at a tap, and taken off.
	// reach scrolls the page until something is well inside it.
	reach := func(name string) {
		t.Helper()
		h.named(name)
		for range 80 {
			f, ok := h.p.Find(name)
			if ok && f.Rect.Size.H > 18 && f.Rect.Origin.Y > 120 && f.Rect.Origin.Y+f.Rect.Size.H < 600 {
				return
			}
			by := -4.0
			if ok && f.Rect.Origin.Y <= 120 {
				by = 4
			}
			h.p.Scroll(ggui.Pt(500, 400), ggui.Pt(0, by))
			h.p.Settle(20 * time.Millisecond)
		}
		t.Fatalf("%s cannot be scrolled to", name)
	}
	reach("Wear Gold Ring")
	h.p.Tap("Wear Gold Ring")
	h.shot("profiles-wear", desktop)
	h.wait("the decoration", func() bool { return own(backend.Home).Decoration == 71 && h.p.Read(h.m.Me).Decoration == "demo:ring" })
	reach("No decoration")
	h.p.Tap("No decoration")
	h.wait("no decoration", func() bool { return own(backend.Home).Decoration == 0 && h.p.Read(h.m.Me).Decoration == "" })
	reach("Wear Sunset")
	h.p.Tap("Wear Sunset")
	h.wait("the nameplate", func() bool { return own(backend.Home).Nameplate == 72 })

	// Without Nitro the theme cannot be typed; with it, it is saved.
	h.s.SetPremium(true)
	// The page is opened anew: one read again in place would show its old
	// fields until the new ones are there.
	h.page(pageAccount)
	h.page(pageProfiles)
	h.named("Theme accent color")
	reach("Banner Color")
	h.typed("Banner Color", "#3ba55d")
	reach("Theme accent color")
	h.typed("Theme primary color", "#112233")
	h.typed("Theme accent color", "#445566")
	h.p.Tap("Save Changes")
	h.wait("the theme", func() bool {
		p := own(backend.Home)
		return p.Theme == [2]uint32{0x112233 | 1<<24, 0x445566 | 1<<24} && p.Accent == 0x3ba55d|1<<24
	})

	// A server has a profile of its own.
	reach("Profile to change")
	h.p.Do(func(u ggui.UI) { u.Set(h.m.profileAt, fake.DemoGuild) }) // its name is on the rail too
	h.named("Server Nickname")
	h.shot("profiles-server", desktop)
	h.typed("Server Nickname", "Juniper")
	h.p.Tap("Save Changes")
	h.wait("the nickname", func() bool { return own(fake.DemoGuild).Name == "Juniper" })
	if own(backend.Home).Name == "Juniper" {
		t.Error("the nickname of a server became the name everywhere")
	}
}

// A tap on a server tag opens what Discord tells of the server, and the
// account's bar its own card.
func TestTagAndAccountCards(t *testing.T) {
	h := ready(t, desktop)
	h.named("Server tag TEA")
	h.p.Tap("Server tag TEA")
	h.see("Server Tag")
	h.see("A quiet place by the lake.")
	h.named("Go to Server")
	h.shot("tag-card", desktop)
	h.p.Key("escape")

	h.p.Tap("Account")
	h.named("Copy User ID")
	h.p.Tap("Edit Profile")
	h.named("Display Name")
}

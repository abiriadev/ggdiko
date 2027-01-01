package app

import (
	"testing"
	"time"

	"github.com/ironpark/ggui"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/backend/fake"
)

// editor opens the editor of the account's profile.
func (h *harness) editor() {
	h.t.Helper()
	h.p.Tap("Settings")
	h.p.Tap("Edit Profiles")
	h.named("Change Avatar")
}

func TestProfileEditor(t *testing.T) {
	h := ready(t, ggui.Size{W: 1280, H: 760})
	h.s.SetCollectibles(
		backend.Collectible{ID: 71, Kind: backend.CollectibleDecoration, Name: "Gold Ring", Picture: "demo:ring"},
		backend.Collectible{ID: 72, Kind: backend.CollectibleNameplate, Name: "Sunset", Picture: "demo:sunset"},
	)
	h.editor()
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
	save := func() {
		t.Helper()
		h.named("Save Changes")
		h.p.Tap("Save Changes")
		h.gone("Save Changes")
		h.named("Change Avatar")
	}

	// What is written is saved together, and until then does not let the
	// window go.
	h.typed("Pronouns", "they/them")
	h.named("Save Changes")
	h.shot("profiles", ggui.Size{W: 1280, H: 760})
	h.p.Tap("Close profile editor")
	h.named("Save Changes")
	save()
	h.wait("the profile", func() bool { p := own(backend.Home); return p.Pronouns == "they/them" })

	// What was bought is put on in a window of its own, and taken off.
	h.p.Tap("Change Avatar Decoration")
	h.named("Wear Gold Ring")
	h.p.Tap("Wear Gold Ring")
	h.shot("profiles-wear", ggui.Size{W: 1280, H: 760})
	h.p.Tap("Apply")
	if own(backend.Home).Decoration != 0 {
		t.Error("a decoration was worn before it was saved")
	}
	h.p.Settle(300 * time.Millisecond)
	save()
	h.wait("the decoration", func() bool { return own(backend.Home).Decoration == 71 && h.p.Read(h.m.Me).Decoration == "demo:ring" })
	at, _ := h.p.Find("Change Avatar Decoration")
	h.p.Move(at.Center())
	h.p.Tap("Remove Avatar Decoration")
	save()
	h.wait("no decoration", func() bool { return own(backend.Home).Decoration == 0 && h.p.Read(h.m.Me).Decoration == "" })
	h.p.Tap("Change Nameplate")
	h.named("Wear Sunset")
	h.p.Tap("Wear Sunset")
	h.shot("profiles-plate", ggui.Size{W: 1280, H: 760})
	h.p.Tap("Apply")
	h.p.Settle(300 * time.Millisecond)

	// Without Nitro the rest is locked, and can be looked at.
	h.named("Preview Nitro")
	h.shot("profiles-locked", ggui.Size{W: 1280, H: 760})
	h.p.Tap("Preview Nitro")
	h.named("Surprise Me!")
	h.shot("profiles-try", ggui.Size{W: 1280, H: 760})
	if h.has("Save Changes") {
		t.Error("what is only tried can be saved")
	}
	h.p.Tap("Surprise Me!")
	h.p.Tap("Exit Preview")
	h.named("Change Nameplate")
	h.named("Save Changes")

	// The banner is a color without it; with it, there is a theme and a
	// style of the name.
	h.p.Tap("Change Banner Color")
	h.typed("Hex color code", "3ba55d")
	h.p.Key("escape")
	h.p.Settle(300 * time.Millisecond)
	h.s.SetPremium(true)
	save()
	h.wait("the nameplate and the color", func() bool {
		p := own(backend.Home)
		return p.Nameplate == 72 && p.Accent == 0x3ba55d|1<<24
	})
	for name, hex := range map[string]string{"Change Primary Color": "112233", "Change Accent Color": "445566"} {
		h.p.Tap(name)
		h.typed("Hex color code", hex)
		h.shot("profiles-color", ggui.Size{W: 1280, H: 760})
		h.p.Key("escape")
		h.p.Settle(300 * time.Millisecond)
	}
	h.p.Tap("Change Display Name Style")
	h.named("Font Sakura")
	h.p.Tap("Font Sakura")
	h.p.Tap("Effect Prism")
	h.shot("profiles-style", ggui.Size{W: 1280, H: 760})
	h.p.Tap("Apply")
	h.p.Settle(300 * time.Millisecond)
	h.shot("profiles-themed", ggui.Size{W: 1280, H: 760})
	// The styles are put away, which makes the window narrower, and brought
	// back by the tab at its side.
	was, _ := h.p.Find("Close profile editor")
	h.p.Tap("Hide Styles")
	h.gone("Change Avatar")
	h.p.Settle(300 * time.Millisecond)
	if at, _ := h.p.Find("Close profile editor"); at.Center().X != was.Center().X-(1184.0-profileWidth)/2 {
		t.Errorf("the window ends at %v without its styles, and at %v with them", at.Center().X, was.Center().X)
	}
	h.p.Tap("Show Styles")
	h.named("Change Avatar")
	save()
	h.wait("the theme and the style", func() bool {
		p := own(backend.Home)
		return p.Theme == [2]uint32{0x112233 | 1<<24, 0x445566 | 1<<24} && p.Style.Font == 3 && p.Style.Effect == namePrism && len(p.Style.Colors) == 5
	})

	// A server has a profile of its own.
	h.p.Tap("Profile to change")
	h.p.Tap("Edit profile: Maple Lodge")
	h.named("Server Nickname")
	h.shot("profiles-server", ggui.Size{W: 1280, H: 760})
	h.typed("Server Nickname", "Juniper")
	save()
	h.wait("the nickname", func() bool { return own(fake.DemoGuild).Name == "Juniper" })
	if own(backend.Home).Name == "Juniper" {
		t.Error("the nickname of a server became the name everywhere")
	}
	h.p.Tap("Close profile editor")
	h.gone("Change Avatar")
}

// The tag beside the name is chosen among those of the account's servers.
func TestWearServerTag(t *testing.T) {
	size := ggui.Size{W: 1280, H: 760}
	h := ready(t, size)
	h.editor()
	h.p.Tap("Server Tag")
	h.named("Wear the tag of Maple Lodge")
	h.shot("profiles-tags", size)
	h.typed("Search server tags", "goph")
	h.gone("Wear the tag of Maple Lodge")
	h.p.Tap("Search server tags")
	h.p.Key("Ctrl+A")
	h.p.Key("Backspace")
	h.named("Wear the tag of Maple Lodge")
	h.p.Tap("Wear the tag of Maple Lodge")
	h.named("Save Changes")
	h.shot("profiles-tag", size)
	if h.p.Read(h.m.Me).Tag != "" {
		t.Error("the tag was worn before it was saved")
	}
	h.p.Tap("Save Changes")
	h.wait("the tag", func() bool { me := h.p.Read(h.m.Me); return me.Tag == "TEA" && me.TagGuild == fake.DemoGuild })
	h.gone("Save Changes")
	h.named("Server Tag")
	h.p.Tap("Server Tag")
	h.named("No Server Tag")
	h.p.Tap("No Server Tag")
	h.named("Save Changes")
	h.p.Tap("Save Changes")
	h.wait("no tag", func() bool { return h.p.Read(h.m.Me).Tag == "" })
}

func TestColorsRoundTrip(t *testing.T) {
	for _, c := range []uint32{0, 0xffffff, 0x6e3acf, 0x3a4acf, 0x3ba55d, 0xff0000, 0x123456} {
		if got := hsvOf(rgb(c)).number() & 0xffffff; got != c {
			t.Errorf("%06x came back as %06x", c, got)
		}
	}
}

// A tap on a server tag opens what Discord tells of the server, and the
// account's bar its own card.
func TestTagAndAccountCards(t *testing.T) {
	h := ready(t, desktop)
	h.p.Tap("Dismiss") // the bar over the messages covers one
	h.named("Server tag TEA")
	// That of a message: the first is of one in the voice channel, far down
	// the list of channels.
	for _, f := range h.p.FindAll("") {
		if f.Label == "Server tag TEA" && f.Rect.Origin.X > sideWidth {
			h.p.Click(f.Center())
			break
		}
	}
	h.see("Maple Lodge")
	h.see("Friendly")
	h.see("A quiet place by the lake.")
	h.named("Go to Server: Maple Lodge")
	h.shot("tag-card", desktop)
	h.p.Key("escape")

	h.p.Tap("Account")
	h.named("Copy User ID")
	h.p.Tap("Edit Profile")
	h.named("Display Name")
}

package app

import (
	"image"
	"image/color"
	"testing"
	"time"

	"github.com/ggstaxx/ggfx"
	"github.com/ironpark/ggui"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/backend/fake"
)

// TestCardGrounds looks at the grounds a server's card may have: each is
// drawn, in its own color, and the preview wears the one chosen.
func TestCardGrounds(t *testing.T) {
	h := ready(t, desktop)
	openSettingsOf(h)
	h.named("Server name")
	size := ggui.Sz(1100, 1300)
	h.p.Resize(size)
	h.p.Settle(300 * time.Millisecond)
	img := h.picture(size)
	seen := map[color.RGBA]string{}
	for _, look := range cardLooks {
		f, ok := h.p.Find(look.name)
		if !ok {
			t.Fatalf("no ground %q", look.name)
		}
		c := f.Center()
		at := img.RGBAAt(int(c.X), int(c.Y))
		if other, twice := seen[at]; twice {
			t.Errorf("%q and %q are both %v", look.name, other, at)
		}
		seen[at] = look.name
	}
	// The card itself, over its middle, for two of them.
	card := map[color.RGBA]bool{}
	for _, c := range []uint32{cardLooks[1].color, cardLooks[2].color} {
		look := ggui.Const(Theme(ThemeDark, 1))
		p := ggui.NewProbe(provideLook(look, serverPreview(backend.Guild{Name: "Hat Stand"}, backend.Discovered{}, backend.GuildProfile{Name: "Hat Stand", Color: c})), ggui.Sz(300, 300))
		shown := ggfx.NewImage(300, 300)
		p.Draw(shown)
		out := image.NewRGBA(shown.Bounds())
		shown.ReadPixels(out.Pix)
		shown.Deallocate()
		p.Close()
		card[out.RGBAAt(150, 60)] = true
	}
	if len(card) != 2 {
		t.Errorf("the preview is the same on two grounds: %v", card)
	}
}

func TestServerSettingsPages(t *testing.T) {
	h := ready(t, desktop)
	// The members of a community are in place of a channel.
	h.p.Tap("Members")
	h.named("Member Rowan")
	h.see("maple")
	h.shot("server-members", desktop)
	h.p.Tap("Prune")
	h.see("This will kick 2 members who have not been seen in 7 days and have no roles.")
	h.p.Key("escape")
	h.gone("This will kick 2 members who have not been seen in 7 days and have no roles.")
	openSettingsOf(h)
	h.named("Server name")
	h.shot("server-profile", ggui.Sz(1280, 1400))
	h.p.Resize(desktop)

	// What is chosen is saved together, from Discord's bar.
	h.page("Engagement")
	h.see("System Messages Channel")
	if h.has("Save Changes") {
		t.Fatal("the bar shows before anything changed")
	}
	h.p.Tap("Send helpful tips for server setup.")
	h.named("Save Changes")
	h.shot("server-engagement", desktop)
	h.p.Settle(700 * time.Millisecond)
	h.p.Tap("Reset")
	h.p.Settle(900 * time.Millisecond)
	h.gone("Save Changes")
	h.p.Tap("Send helpful tips for server setup.")
	h.save()
	h.wait("the tips off", func() bool { set, _, _, _ := h.s.Admin(fake.DemoGuild); return !set.Tips })
	h.p.Settle(900 * time.Millisecond)
	h.gone("Save Changes")

	h.page("Boost Perks")
	h.see("Show Boost progress bar")
	h.shot("server-boosts", desktop)

	h.page("Stickers")
	h.named("Upload Sticker")
	h.page("Soundboard")
	h.named("Delete sound kettle")
	h.p.Tap("Delete sound kettle")
	h.p.Tap("Delete")
	h.see("No Sounds")

	// A webhook is made, and deleted.
	h.page("Integrations")
	h.see("Clyde")
	h.shot("server-integrations", desktop)
	h.p.Tap("View Webhooks")
	h.named("Edit webhook Release notes")
	h.p.Tap("New Webhook")
	h.wait("the webhook", func() bool {
		_, hooks, _, _ := h.s.Admin(fake.DemoGuild)
		return len(hooks) == 2 && hooks[1].Name == "Captain Hook"
	})
	h.named("Edit webhook Captain Hook")
	h.p.Tap("Edit webhook Captain Hook")
	h.typed("Webhook name", "Smee")
	h.p.Tap("Channel")
	h.p.Tap("#random")
	h.shot("server-webhooks", desktop)
	h.save()
	h.wait("the webhook's name", func() bool {
		_, hooks, _, _ := h.s.Admin(fake.DemoGuild)
		return hooks[1].Name == "Smee" && hooks[1].Channel == fake.DemoRandom
	})
	h.p.Settle(900 * time.Millisecond)
	h.gone("Save Changes")
	h.p.Tap("Delete webhook Captain Hook")
	h.p.Tap("Delete")
	h.gone("Edit webhook Captain Hook")

	h.page("Server Template")
	h.named("Template Title")
	h.typed("Template Title", "Lodges")
	h.p.Tap("Generate Template")
	h.see("https://discord.new/demoTemplate")
	h.shot("server-template", desktop)
	h.p.Tap("Delete this template")
	h.see("Are you sure you want to delete this template? Its link stops working.")
	h.p.Tap("Delete Template")
	h.see("Generate Template")

	h.page("Community Overview")
	h.see("Community Settings")
	h.typed("Server Description", "A lodge")
	h.shot("server-community-on", desktop)
	h.save()
	h.p.Resize(ggui.Sz(1100, 1000)) // the page is longer than the window
	h.p.Settle(2 * time.Second)     // and the bar goes
	h.p.Tap("Disable Community")
	h.p.Tap("Disable")
	h.see("Are you building a Community?")
	h.shot("server-community", desktop)

	// What keeps a server that is none safe is on one page, and is saved as
	// it is changed.
	h.page("Safety Setup")
	h.p.Tap("Change Verification Level")
	h.named("Verification Level: High")
	h.p.Tap("Verification Level: High")
	h.wait("the level", func() bool { set, _, _, _ := h.s.Admin(fake.DemoGuild); return set.Verification == 3 })
	h.shot("server-safety", desktop)
	h.page("AutoMod")
	h.named("Edit rule No spoilers")
	h.shot("server-automod", desktop)
	h.page("Enable Community")
	h.p.Tap("Enable Community server")
	h.shot("community-start", desktop)
	h.p.Tap("Get Started")
	h.see("Keep your community safe")
	h.shot("community-safe", desktop)
	h.p.Tap("Enable")
	h.see("Set up the basics")
	h.shot("community-basics", desktop)
	h.p.Tap("Next")
	h.see("Update default settings")
	h.shot("community-defaults", desktop)
	h.p.Tap("Enable")
	h.see("One last step")
	h.p.Tap("I agree and understand")
	h.shot("community-last", desktop)
	h.p.Tap("Finish Setup")
	h.see("Community Settings")

	h.page("Access")
	h.named("Rule 1")
	h.typed("Rule 1", "Be kind")
	h.p.Tap("Server Rules")
	h.shot("server-access", desktop)
	h.save()
	h.wait("the rules", func() bool {
		rules, _, _ := h.s.ServerRules(t.Context(), fake.DemoGuild)
		return len(rules) == 1 && rules[0] == "Be kind"
	})

}

func TestOnboardingPage(t *testing.T) {
	h := ready(t, desktop)
	h.p.Resize(ggui.Sz(1280, 1400))
	if err := h.s.SetOverwrite(t.Context(), fake.DemoBots, backend.Overwrite{ID: fake.DemoGuild, Deny: backend.MayWrite}); err != nil {
		t.Fatal(err)
	}
	h.p.Do(func(u ggui.UI) { h.m.serverSettingsAt(u, fake.DemoGuild, "Onboarding") })
	now := func() backend.Newcomers {
		n, _ := h.s.Newcomers(t.Context(), fake.DemoGuild)
		return n
	}
	h.see("Onboarding is Disabled")
	h.p.Tap("Enable Onboarding")
	h.see("Onboarding is Enabled")
	h.shot("onboarding", ggui.Sz(1280, 1400))

	h.p.Tap("Edit Default Channels")
	h.p.Tap("Default channel general")
	h.shot("onboarding-channels", ggui.Sz(1280, 1400))
	h.p.Tap("Back")
	h.see("You have 1 Default Channel")

	h.p.Tap("Edit Questions")
	h.named("Question 1")
	h.typed("Question 1", "Tea or coffee?")
	h.shot("onboarding-questions", ggui.Sz(1280, 1400))
	h.p.Tap("Edit answer Coffee")
	h.typed("Answer", "Cocoa")
	h.shot("onboarding-answer", ggui.Sz(1280, 1400))
	h.p.Tap("Cancel")
	h.p.Tap("Back")

	h.p.Tap("Edit Server Guide")
	h.p.Tap("Edit Welcome Sign")
	h.typed("Welcome Message", "Hello [@username]")
	h.shot("onboarding-sign", ggui.Sz(1280, 1400))
	h.p.Tap("Save")
	h.p.Tap("Edit task Say hello")
	h.p.Tap("Member sends a message in the channel")
	h.shot("onboarding-task", ggui.Sz(1280, 1400))
	h.p.Tap("Save")
	h.p.Resize(ggui.Sz(1280, 1900))
	h.p.Settle(time.Second)
	h.shot("onboarding-guide", ggui.Sz(1280, 1900))
	h.p.Tap("Add a resource")
	// Only a channel nobody writes in will do.
	h.p.Tap("Resource channel")
	h.named("#tea-room")
	if h.has("#random") {
		t.Error("a channel everyone writes in can be a resource")
	}
	h.p.Tap("#tea-room")
	h.typed("Resource name", "Teas")
	h.p.Settle(time.Second)
	h.shot("onboarding-resource", ggui.Sz(1280, 1900))
	h.p.Tap("Save")
	h.named("Edit resource Teas")
	h.shot("onboarding-resources", ggui.Sz(1280, 1900))
	h.save()
	h.wait("what was set", func() bool {
		n := now()
		return n.Enabled && len(n.Channels) == 1 && n.Prompts[0].Title == "Tea or coffee?" && n.Guide.Welcome == "Hello [@username]" && n.Guide.Actions[0].Talk && len(n.Guide.Resources) == 2 && n.Guide.Resources[1].Title == "Teas"
	})
}

func TestDeleteServer(t *testing.T) {
	h := ready(t, desktop)
	// The row that asks is at the foot of the list of pages, out of sight.
	h.p.Do(func(u ggui.UI) { h.m.deleteServerDialog(u, h.m.guildNow(fake.DemoGuild), func(ggui.UI) {}) })
	h.typed("Enter server name", "Maple")
	h.p.Tap("Delete Server")
	h.see("You didn't enter the server name correctly.")
	h.typed("Enter server name", "Maple Lodge")
	h.p.Tap("Delete Server")
	h.wait("the server gone", func() bool {
		for _, g := range h.s.Guilds() {
			if g.ID == fake.DemoGuild {
				return false
			}
		}
		return true
	})
}

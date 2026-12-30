package app

import (
	"testing"

	"github.com/ironpark/ggui"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/backend/fake"
)

func TestServerSettingsPages(t *testing.T) {
	h := ready(t, desktop)
	openSettingsOf(h)
	h.shot("server-profile", desktop)

	// What is chosen is saved together, from Discord's bar.
	h.page("Engagement")
	h.see("System Messages Channel")
	if h.has("Save Changes") {
		t.Fatal("the bar shows before anything changed")
	}
	h.p.Tap("Send helpful tips for server setup.")
	h.named("Save Changes")
	h.shot("server-engagement", desktop)
	h.p.Tap("Reset")
	h.gone("Save Changes")
	h.p.Tap("Send helpful tips for server setup.")
	h.p.Tap("Save Changes")
	h.wait("the tips off", func() bool { set, _, _, _ := h.s.Admin(fake.DemoGuild); return !set.Tips })
	h.gone("Save Changes")

	h.page("Safety Setup")
	h.named("Verification Level: High")
	h.p.Tap("Verification Level: High")
	h.p.Tap("Save Changes")
	h.wait("the level", func() bool { set, _, _, _ := h.s.Admin(fake.DemoGuild); return set.Verification == 3 })
	h.shot("server-safety", desktop)

	h.page("Boost Perks")
	h.see("Level 1")
	h.see("3 Boosts")

	h.page("Members")
	h.named("Member Rowan")
	h.see("maple")
	h.shot("server-members", desktop)
	h.p.Tap("Prune")
	h.see("This will kick 2 members who have not been seen in 7 days and have no roles.")
	h.p.Key("Escape")

	h.page("Stickers")
	h.named("Upload Sticker")
	h.page("Soundboard")
	h.named("Delete sound kettle")
	h.p.Tap("Delete sound kettle")
	h.p.Tap("Delete")
	h.see("No Sounds. Get the party started by uploading a sound.")

	// A webhook is made, and deleted.
	h.page("Integrations")
	h.named("Edit webhook Release notes")
	h.see("Clyde")
	h.p.Tap("New Webhook")
	h.p.Tap("Channel")
	h.p.Tap("#random")
	h.p.Tap("Create")
	h.wait("the webhook", func() bool {
		_, hooks, _, _ := h.s.Admin(fake.DemoGuild)
		return len(hooks) == 2 && hooks[1].Name == "Captain Hook"
	})
	h.named("Edit webhook Captain Hook")
	h.shot("server-integrations", desktop)
	h.p.Tap("Delete webhook Captain Hook")
	h.p.Tap("Delete")
	h.gone("Edit webhook Captain Hook")

	// A rule of AutoMod is turned on, and one is set up.
	h.page("AutoMod")
	h.named("Edit rule No spoilers")
	h.shot("server-automod", desktop)
	h.p.Tap("Enable No spoilers")
	h.wait("the rule on", func() bool { _, _, auto, _ := h.s.Admin(fake.DemoGuild); return auto[1].Enabled })
	h.named("Set Up Block Commonly Flagged Words")
	h.p.Tap("Set Up Block Commonly Flagged Words")
	h.p.Tap("Save")
	h.wait("the rule", func() bool {
		_, _, auto, _ := h.s.Admin(fake.DemoGuild)
		return len(auto) == 3 && auto[2].Kind == backend.AutoFlagged && auto[2].Profanity && auto[2].Block
	})
	h.named("Edit rule Block Commonly Flagged Words")

	h.page("Server Template")
	h.named("Template Title")
	h.typed("Template Title", "Lodges")
	h.p.Tap("Generate Template")
	h.see("https://discord.new/demoTemplate")
	h.shot("server-template", desktop)
	h.p.Tap("Delete Template")
	h.p.Tap("Delete")
	h.see("Generate Template")

	h.page("Enable Community")
	h.see("Community Overview")
	h.p.Tap("Disable Community")
	h.p.Tap("Disable")
	h.see("Are you building a Community?")
	h.shot("server-community", desktop)

	h.page("Access")
	h.named("Server rules")
	h.typed("Server rules", "Be kind")
	h.p.Tap("Save Rules")
	h.wait("the rules", func() bool {
		rules, _, _ := h.s.ServerRules(t.Context(), fake.DemoGuild)
		return len(rules) == 1 && rules[0] == "Be kind"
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

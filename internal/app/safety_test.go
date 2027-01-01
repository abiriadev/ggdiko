package app

import (
	"strings"
	"testing"
	"time"

	"github.com/ironpark/ggui"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/backend/fake"
)

// rules are those of AutoMod the demo's server has.
func (h *harness) rules() []backend.AutoRule {
	_, _, rules, _ := h.s.Admin(fake.DemoGuild)
	return rules
}

// A community has AutoMod, and all that keeps it safe, in its Safety Setup.
func TestSafetySetupOfACommunity(t *testing.T) {
	size := ggui.Sz(1280, 1700)
	h := ready(t, size)
	openSettingsOf(h)
	h.named("Server name")
	if _, ok := h.p.Find("AutoMod"); ok {
		t.Error("a community has AutoMod beside its Safety Setup")
	}
	h.page("Safety Setup")
	h.see("1 of 5 enabled")
	h.shot("safety-setup", size)

	h.p.Tap("Edit DM and Spam Protection")
	h.p.Tap("Verification Level")
	h.p.Tap("High")
	h.p.Tap("Save")
	h.wait("the level", func() bool { g, _, _, _ := h.s.Admin(fake.DemoGuild); return g.Verification == 3 })
	h.p.Settle(time.Second)
	h.shot("safety-spam", size)
	h.p.Tap("Back")

	h.p.Tap("Edit Raid Protection and CAPTCHA")
	h.p.Tap("Expand Activity Alerts")
	h.p.Tap("Safety Notifications Channel")
	h.p.Tap("#random")
	h.wait("the channel of the alerts", func() bool { g, _, _, _ := h.s.Admin(fake.DemoGuild); return g.Safety == fake.DemoRandom })
	h.shot("safety-raids", size)
	h.p.Tap("Back")
	h.p.Tap("Edit Permissions")
	h.see("Remove risky permissions from @everyone")
	h.shot("safety-permissions", size)
	h.p.Tap("Back")

	// Each kind of rule is made in three steps, where it stands.
	h.p.Tap("Edit AutoMod")
	h.named("Edit rule No spoilers")
	h.shot("automod", size)
	h.p.Tap("Enable No spoilers")
	h.wait("the rule on", func() bool { return h.rules()[1].Enabled })
	h.p.Tap("Set Up Block Commonly Flagged Words")
	h.see("Currently Editing \"Block Commonly Flagged Words\" Rule")
	h.p.Tap("Severe Profanity")
	h.see(carefulWords)
	h.save()
	h.wait("the rule", func() bool {
		r := h.rules()
		return len(r) == 3 && r[2].Kind == backend.AutoFlagged && r[2].Profanity && !r[2].Slurs && r[2].Block
	})
	h.p.Settle(900 * time.Millisecond)
	h.gone("Save Changes")

	// One with words cannot be saved without any. An Enter begins another
	// line of them, and is not part of a rule's name.
	h.p.Tap("Create Block Custom Words")
	h.save()
	h.see("Please enter at least one keyword or one regex pattern.")
	h.typed("Rule Name", "No tea")
	h.p.Key("enter")
	h.p.Tap("Choose your words")
	h.p.Text("tea*, kettle")
	h.p.Key("enter")
	h.p.Text("cup")
	h.see("3 / 1000")
	h.p.Tap("Timeout member")
	h.p.Tap("Save")
	h.p.Tap("Use regex patterns for advanced matching (optional)")
	h.p.Tap("Regex patterns")
	h.p.Text("^te+a$")
	h.p.Key("enter")
	h.p.Text("mug")
	h.p.Tap("Search channels or roles")
	h.p.Tap("#random")
	h.p.Key("escape")
	h.see(carefulWords)
	h.shot("automod-words", size)

	// Another is not begun before the changes to this are given up.
	h.p.Tap("Edit rule Block Mention Spam")
	h.see("Unsaved Changes")
	h.p.Settle(400 * time.Millisecond)
	h.shot("automod-unsaved", size)
	h.p.Key("escape")
	h.gone("Confirm")
	h.save()
	h.wait("the words", func() bool { return len(h.rules()) == 4 })
	r := h.rules()[3]
	if r.Name != "No tea" || strings.Join(r.Words, "|") != "tea*|kettle|cup" || strings.Join(r.Patterns, "|") != "^te+a$|mug" ||
		r.Timeout != time.Minute || len(r.PassChannels) != 1 || r.PassChannels[0] != fake.DemoRandom || len(r.PassRoles) != 0 {
		t.Errorf("the rule is %+v", r)
	}
	h.p.Settle(time.Second)
	h.p.Tap("More options of No tea")
	h.p.Tap("Delete Rule")
	h.see("Are you sure you want to remove the \"No tea\" AutoMod rule?")
	h.p.Tap("Confirm")
	h.wait("the rule gone", func() bool { return len(h.rules()) == 3 })
}

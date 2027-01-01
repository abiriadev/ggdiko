package app

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/ironpark/ggui"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/backend/fake"
)

// What a server may tell the account of is in a dialog of its menu, and so
// is what its members may do.
func TestServerDialogs(t *testing.T) {
	size := ggui.Sz(1280, 1500)
	h := ready(t, size)
	scroll := func(by float64) {
		h.p.Scroll(ggui.Pt(640, 750), ggui.Pt(0, by))
		h.p.Settle(300 * time.Millisecond)
	}
	h.p.Tap("Server Menu")
	h.shot("server-menu", size)
	// What is under the dialog and the menu has the same names.
	press := func(role ggui.Role, name string) {
		t.Helper()
		at, ok := h.p.FindSemantics(role, name)
		if !ok {
			t.Fatalf("no %s", name)
		}
		h.p.Click(ggui.Pt(at.Rect.Origin.X+20, at.Rect.Origin.Y+10))
	}
	press(ggui.RoleMenuItem, "Notification Settings")
	h.named("Suppress All Role @mentions")
	h.shot("server-notify", size)
	scroll(-1000)
	h.p.Tap("Suppress All Role @mentions")
	h.wait("no roles", func() bool { return h.s.Notices(fake.DemoGuild) == backend.Notices{NoRoles: true, Mobile: true} })
	scroll(1000)
	h.p.Tap("Nothing")
	h.wait("nothing told", func() bool { return h.p.Read(h.m.Guilds)[0].Notify == backend.NotifyNothing })
	h.p.Tap("In-app alerts")
	h.wait("no bar", func() bool { p, _ := h.s.Privacy(context.Background()); return len(p.NoAlertBar) == 1 })

	// One channel differs from the rest.
	scroll(-1000)
	h.p.Tap("Select a channel or category\u2026")
	h.p.Text("rand")
	h.p.Key("down")
	h.p.Key("enter")
	h.named("All messages for random")
	h.p.Tap("All messages for random")
	h.wait("one told of", func() bool { return h.channelNamed("random").Notify == backend.NotifyAll })
	h.p.Tap("Mute random")
	h.wait("one muted", func() bool { return h.channelNamed("random").Muted })
	h.p.Settle(300 * time.Millisecond)
	h.shot("server-notify-one", size)
	h.p.Tap("Remove notification override for random")
	h.wait("none differs", func() bool { c := h.channelNamed("random"); return !c.Muted && c.Notify == backend.NotifyDefault })
	scroll(1000)
	h.p.Tap("Mute Maple Lodge")
	h.wait("the server muted", func() bool { return h.p.Read(h.m.Guilds)[0].Muted })
	h.p.Tap("Mute duration")
	h.p.Tap("For 8 Hours")
	h.wait("for a while", func() bool { return !h.p.Read(h.m.Guilds)[0].MutedUntil.IsZero() })
	h.p.Settle(300 * time.Millisecond)
	h.shot("server-notify-muted", size)
	h.p.Tap("Done")
	h.gone("Suppress All Role @mentions")

	h.p.Tap("Server Menu")
	h.p.Tap("Privacy Settings")
	h.named("Activity joining")
	press(ggui.RoleSwitch, "Direct Messages")
	h.wait("no DMs", func() bool {
		p, _ := h.s.Privacy(context.Background())
		return slices.Equal(p.NoDMs, []backend.ID{fake.DemoGuild})
	})
	h.p.Settle(300 * time.Millisecond)
	h.shot("server-privacy", size)
	h.p.Key("escape")
	h.gone("Activity joining")

	h.p.Tap("Server Menu")
	h.p.Tap("Report Raid")
	h.named("Spamming DMs")
	h.p.Tap("Spamming DMs")
	h.shot("server-raid", size)
	h.p.Tap("Cancel")
	h.gone("Spamming DMs")

	h.p.Tap("Server Menu")
	h.p.Tap("Server Insights")
	h.named("Go to Server Insights")
	h.p.Settle(300 * time.Millisecond)
	h.shot("server-insights", size)
}

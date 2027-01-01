package app

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/ironpark/ggui"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/backend/fake"
)

// kept waits for the session to hold what a change made of the privacy.
func (h *harness) kept(what string, ok func(backend.Privacy) bool) {
	h.t.Helper()
	h.wait(what, func() bool {
		p, err := h.s.Privacy(context.Background())
		return err == nil && ok(p)
	})
}

// settingsAt opens the settings at a page, once the privacy is known.
func (h *harness) settings(page string) {
	h.t.Helper()
	h.p.Tap("Settings")
	h.wait("the privacy", func() bool { return h.p.Read(h.m.Privacy).Known })
	h.page(page)
}

var longWindow = ggui.Sz(1280, 2400)

func TestDataPage(t *testing.T) {
	h := ready(t, longWindow)
	h.settings(pageData)
	h.p.Tap("Use my Discord activity to personalize Sponsored Content")
	h.kept("no ads by activity", func(p backend.Privacy) bool { return !p.Ads })

	// What Discord is no longer to use is asked about first.
	h.p.Tap("Use data to improve Discord")
	h.see("Turn off use data to improve Discord?")
	h.p.Tap("No, take me back!")
	h.gone("No, take me back!")
	h.p.Tap("Use data to personalize my Discord experience")
	h.p.Tap("Yes, I'm sure")
	h.kept("nothing personal", func(p backend.Privacy) bool { return !p.Personal && p.Improve })

	// A profile for friends asks about the activity too.
	h.p.Tap("Share my full profile with: Friends Only")
	h.see("Stop sharing activity too?")
	h.p.Tap("Stop sharing")
	h.kept("no server told", func(p backend.Privacy) bool {
		return p.Profile == backend.AudienceFriends && p.Activity == backend.AudienceFriends && len(p.Hidden) == len(h.p.Read(h.m.Guilds))
	})

	// What Discord refuses goes back.
	h.s.SendErr = errors.New("no")
	h.p.Tap("Share when I update my profile")
	h.wait("it to go back", func() bool { return len(h.m.toasts) == 1 && h.p.Read(h.m.Privacy).PushProfile })
}

func TestActivityServers(t *testing.T) {
	h := ready(t, longWindow)
	h.settings(pageActivity)
	h.p.Tap("Share activity with Maple Lodge")
	h.kept("one server not told", func(p backend.Privacy) bool { return slices.Equal(p.Hidden, []backend.ID{fake.DemoGuild}) })
	h.p.Tap("Toggle All Off")
	h.kept("none told", func(p backend.Privacy) bool { return len(p.Hidden) == len(h.p.Read(h.m.Guilds)) })
	h.p.Tap("Toggle All On")
	h.kept("all told", func(p backend.Privacy) bool { return len(p.Hidden) == 0 })
	h.typed("Search my servers", "maple")
	h.wait("the others to go", func() bool {
		return h.has("Share activity with Maple Lodge") && !h.has("Share activity with \ud55c\uae00 \uc11c\ubc84")
	})
}

func TestActivityOrder(t *testing.T) {
	all := []backend.Guild{{ID: 1, Joined: demoNow}, {ID: 2, Joined: demoNow.AddDate(1, 0, 0)}, {ID: 3}}
	for o, want := range map[serverOrder][]backend.ID{
		serversAsListed: {1, 2, 3}, serversNewest: {2, 1, 3}, serversOn: {1, 3, 2}, serversOff: {2, 1, 3},
	} {
		var got []backend.ID
		for _, g := range o.inOrder(all, []backend.ID{2}) {
			got = append(got, g.ID)
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: %v, not %v", o, got, want)
		}
	}
}

func TestSpamFilter(t *testing.T) {
	h := ready(t, longWindow)
	h.settings(pageMessaging)
	h.p.Tap("Filter all spam")
	h.kept("all filtered", func(p backend.Privacy) bool { return p.Spam == backend.SpamAll })
}

func TestConnectedApps(t *testing.T) {
	h := ready(t, longWindow)
	h.settings(pageApps)
	h.p.Tap("Permissions of Card Table")
	h.see("Send you direct messages")
	h.p.Tap("About and Policies of Card Table")
	h.named("Privacy Policy of Card Table")
	h.p.Tap("Deauthorize Tea Timer")
	h.p.Tap("Deauthorize")
	h.gone("Deauthorize Tea Timer")
	h.p.Tap("Display GitHub on profile")
	h.wait("it to be off the profile", func() bool {
		all, _ := h.s.Connected(context.Background())
		return len(all) == 1 && !all[0].Shown
	})
	h.p.Tap("Disconnect GitHub")
	h.p.Tap("Disconnect")
	h.see("No Connections")
}

func TestDevicesPage(t *testing.T) {
	h := ready(t, longWindow)
	h.settings(pageAccount)
	h.p.Tap("Go to " + pageDevices)
	h.see("Old Mill, Northland \u00b7 5 days ago")
	h.p.Tap("Back to " + pageAccount)
	h.named("Go to " + pageDevices)
}

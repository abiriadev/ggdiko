package app

import (
	"testing"

	"github.com/ironpark/ggui"
)

func TestServerSettingsMenu(t *testing.T) {
	h := ready(t, desktop)
	h.p.Frame()
	icon, ok := h.p.Find("Maple Lodge")
	if !ok {
		t.Fatal("no server in the rail")
	}
	h.p.ClickButton(icon.Rect.Center(), ggui.MouseButtonRight)
	h.p.Frame()
	h.p.Tap("Server Settings")
	h.named("Audit Log")
	h.shot("server-settings-menu", desktop)
	h.p.Tap("Roles")
	h.see("Use roles to group your server members and assign permissions.")
}

// TestListSizes has what opens from the headers follow the window, as
// Discord's do.
func TestListSizes(t *testing.T) {
	h := ready(t, desktop)
	for _, tt := range []struct {
		window            ggui.Size
		pins, wide, inbox float64
	}{
		{ggui.Sz(1280, 800), 640, 480, 640 - inboxHead},
		{ggui.Sz(1600, 1000), 800, 560, 700 - inboxHead},
		{ggui.Sz(2560, 600), 480, 600, 510 - inboxHead},
	} {
		h.p.Do(ggui.SetTo(h.m.window, tt.window))
		if got := h.p.Read(h.m.pinsHeight(0)); got != tt.pins {
			t.Errorf("%v: pins %v tall, want %v", tt.window, got, tt.pins)
		}
		if got := h.p.Read(h.m.threadsWidth()); got != tt.wide {
			t.Errorf("%v: threads %v wide, want %v", tt.window, got, tt.wide)
		}
		if got := h.p.Read(h.m.inboxHeight()); got != tt.inbox {
			t.Errorf("%v: inbox %v tall, want %v", tt.window, got, tt.inbox)
		}
	}
}

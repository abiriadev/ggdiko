package app

import (
	"testing"
	"time"

	"github.com/ironpark/ggui"
)

// TestFieldRims has the room around a text lead to the text.
func TestFieldRims(t *testing.T) {
	field := func(h *harness, name string) ggui.SemNode {
		t.Helper()
		h.named(name)
		n, ok := h.p.FindSemantics(ggui.RoleTextField, name)
		if !ok {
			t.Fatal("no field ", name)
		}
		return n
	}
	try := func(h *harness, name string, offs ...float64) {
		t.Helper()
		for _, off := range offs {
			was := field(h, name)
			h.p.Click(ggui.Pt(was.Rect.Center().X, was.Rect.Origin.Y+off))
			h.p.Frame()
			h.p.Text("z")
			h.p.Settle(50 * time.Millisecond)
			if now := field(h, name); now.Value != was.Value+"z" {
				t.Errorf("%s: a press at %v leads to %q after %q", name, off, now.Value, was.Value)
			}
			// Elsewhere, so that the next press has to lead back.
			h.p.Key("tab")
		}
	}
	h := ready(t, ggui.Sz(1280, 1400))
	try(h, "Message", -12, 30)
	openSettingsOf(h)
	h.page("Server Profile")
	try(h, "Trait 3", -8, 26)
	try(h, "Server description", -8, 60)
	h = ready(t, desktop)
	h.p.Do(func(u ggui.UI) {
		h.m.OpenFriends(u)
		u.Set(h.m.FriendsTab, 2)
	})
	h.named("Accept friend request from Hazel")
	h.p.Tap("Add Friend")
	h.p.Settle(time.Second)
	try(h, "Username", -12, 30)
	try(h, "Friend request note", -8)
}

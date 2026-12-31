package app

import (
	"errors"
	"testing"

	"github.com/ironpark/ggui"
)

// TestToasts has them come one after another at the top of the window,
// away from the message field, and take no click.
func TestToasts(t *testing.T) {
	h := ready(t, desktop)
	h.p.Do(func(u ggui.UI) {
		h.m.complain(u, "The channel was not moved", errors.New("missing permissions"))
		h.m.say(u, toastGood, "Link copied")
		h.m.say(u, toastPlain, "Nothing to do")
	})
	h.see("The channel was not moved: missing permissions")
	n, _ := h.p.FindText("The channel was not moved: missing permissions")
	if at := n.Rect; at.Origin.Y < 90 || at.Origin.Y+at.Size.H > 200 || at.Center().X < 540 || at.Center().X > 575 {
		t.Errorf("the toast is at %v", at)
	}
	if _, ok := h.p.FindText("Link copied"); ok {
		t.Error("two at a time")
	}
	h.shot("toast-bad", desktop)
	h.see("Link copied")
	h.shot("toast-good", desktop)
	h.see("Nothing to do")
	h.shot("toast-plain", desktop)
	h.wait("the last gone", func() bool { _, ok := h.p.FindText("Nothing to do"); return !ok })
}

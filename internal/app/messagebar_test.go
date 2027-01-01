package app

import (
	"testing"

	"github.com/ironpark/ggui"
)

// The bar over a message of one line is as large as over a taller one.
func TestBarOverOneLine(t *testing.T) {
	h := ready(t, desktop)
	// Two in a row: the second has no name over it.
	for _, text := range []string{"one line", "and one more"} {
		h.p.Do(func(u ggui.UI) { u.Set(h.m.Draft, text) })
		h.p.Tap("Send")
		h.wait("the message", func() bool { _, ok := h.p.FindText(text); return ok })
	}
	line, _ := h.p.FindText("and one more")
	h.p.Move(ggui.Pt(line.Rect.Origin.X+5, line.Rect.Origin.Y+5))
	h.p.Frame()
	h.shot("bar-one-line", desktop)
	for _, name := range []string{"Add Reaction", "Edit", "Forward"} {
		got, ok := h.p.Find(name)
		if !ok {
			t.Fatalf("no %q on the bar", name)
		}
		if got.Rect.Size != ggui.Sz(28, 28) {
			t.Errorf("%q is %v; want 28 on 28", name, got.Rect.Size)
		}
	}
}

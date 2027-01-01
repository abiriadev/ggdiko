package app

import (
	"math"
	"testing"

	"github.com/ironpark/ggui"
)

func TestCloseUp(t *testing.T) {
	// What is under the pointer stays there.
	at := ggui.Pt(.75, .25)
	seen := func(z closeUp) ggui.Point { return ggui.Pt(z.x+(at.X-.5)/z.by, z.y+(at.Y-.5)/z.by) }
	z := wholeScreen
	for range 4 {
		to := z.zoomed(z.by*1.3, at)
		if a, b := seen(z), seen(to); math.Abs(a.X-b.X) > 1e-9 || math.Abs(a.Y-b.Y) > 1e-9 {
			t.Errorf("zoomed from %v to %v it goes from %v to %v", z, to, a, b)
		}
		z = to
	}
	if got := z.zoomed(100, at); got.by != closestUp {
		t.Errorf("it goes as near as %v", got.by)
	}
	if got := z.zoomed(0, at); got != wholeScreen {
		t.Errorf("zoomed out it is %v", got)
	}
	// Nothing past the edges shows, however far it is dragged.
	if got := (closeUp{2, .5, .5}).moved(ggui.Pt(9, -9)); got != (closeUp{2, .25, .75}) {
		t.Errorf("dragged past its corner it is %v", got)
	}
}

func TestZoomScreen(t *testing.T) {
	h := inCall(t, desktop)
	h.p.Tap("Watch the screen of Marlow")
	h.wait("the screen", func() bool { return h.has("Screen of Marlow") })
	at := ggui.Pt(desktop.W-500, 250)
	h.p.Move(at)
	h.wait("the button", func() bool { return h.has("Zoom In") && !h.has("Zoom Out") })
	h.p.Tap("Zoom In")
	h.wait("the map", func() bool { return h.has("Map of the screen") && h.has("Zoom Out") })
	h.press("Zoom In", ggui.MouseButtonLeft)
	h.press("Zoom In", ggui.MouseButtonLeft)
	h.shot("stage-zoomed", desktop)
	// A press on it does not bring the others back.
	h.p.Click(at)
	if !h.p.Read(h.m.StageFocus).screen {
		t.Error("a press on a screen that is near leaves it")
	}
	h.wait("the map again", func() bool { return h.has("Zoom Out") })
	for range 3 {
		h.press("Zoom Out", ggui.MouseButtonLeft)
	}
	h.wait("all of it", func() bool { return h.has("Zoom In") && !h.has("Map of the screen") })
	// The wheel zooms as well.
	h.p.Scroll(at, ggui.Pt(0, 4))
	h.wait("the map", func() bool { return h.has("Map of the screen") })
	h.p.Scroll(at, ggui.Pt(0, -9))
	h.p.Move(at.Add(ggui.Pt(3, 3)))
	h.wait("all of it", func() bool { return !h.has("Map of the screen") })
}

package app

import (
	"math"
	"testing"
	"time"

	"github.com/ironpark/ggui"

	"github.com/abiriadev/ggdiko/internal/backend/fake"
)

// TestFlash lights the message jumped to, which fades out after a while.
func TestFlash(t *testing.T) {
	for at, want := range map[float64]float64{0: 1, 0.2: 0, 0.4: 1, 0.6: 0, 0.8: 1, 0.9: 1, 1: 1} {
		if got := pulsed(at); math.Abs(got-want) > 1e-6 {
			t.Errorf("at %v it shows %v, not %v", at, got, want)
		}
	}
	h := ready(t, desktop)
	h.open(fake.DemoGeneral)
	msgs := h.p.Read(h.m.Messages)
	h.p.Do(func(u ggui.UI) { h.m.reveal(u, msgs[len(msgs)-2].ID) })
	for range 7 {
		h.p.Advance(100 * time.Millisecond)
	}
	if got := h.p.Read(h.m.flash.glow); got != 1 {
		t.Errorf("it glows at %v", got)
	}
	h.shot("flash", desktop)
	h.wait("the light to go out", func() bool { return h.p.Read(h.m.Marked) == 0 })
	if got := h.m.flash.glow.Target(); got != 0 {
		t.Errorf("it still goes to %v", got)
	}
}

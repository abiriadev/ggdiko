package app

import (
	"image"
	"math"
	"testing"
	"time"

	"github.com/ggstaxx/ggfx"
	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"
)

// A switch says which way it is in every theme, by where its knob is and by
// a knob that stands off from its ground.
func TestSwitch(t *testing.T) {
	const wide, tall = 48, 24
	for _, choice := range []ThemeChoice{ThemeLight, ThemeAsh, ThemeDark, ThemeOnyx} {
		on := ggui.State(false)
		p := ggui.NewProbe(provideLook(ggui.Const(Theme(choice, 1)),
			widget.Box(toggle("Try", on, nil)).Fill(theme.Bg)), ggui.Sz(wide, tall))
		// stands is how far what is at x differs from the middle.
		look := func() (stands func(x int) float64) {
			if !p.Settle(time.Second) {
				t.Errorf("%s: the switch does not come to rest", choice)
			}
			img := ggfx.NewImage(wide, tall)
			defer img.Deallocate()
			p.Draw(img)
			out := image.NewRGBA(img.Bounds())
			img.ReadPixels(out.Pix)
			return func(x int) float64 {
				return math.Abs(luminance(out.RGBAAt(x, tall/2)) - luminance(out.RGBAAt(wide/2, tall/2)))
			}
		}
		if stands := look(); stands(13) < .1 || stands(36) > .05 {
			t.Errorf("%s: off, the knob stands off by %.2f on the left and %.2f on the right", choice, stands(13), stands(36))
		}
		p.Tap("Try")
		if !p.Read(on) {
			t.Errorf("%s: pressing it does not turn it", choice)
		}
		if stands := look(); stands(36) < .1 || stands(13) > .05 {
			t.Errorf("%s: on, the knob stands off by %.2f on the left and %.2f on the right", choice, stands(13), stands(36))
		}
		p.Close()
	}
}

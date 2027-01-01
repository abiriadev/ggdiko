package app

import (
	"math"
	"time"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// flash is how the message that was jumped to shows: it lights up, pulses,
// and fades out after a while.
type flash struct {
	glow, pulse *ggui.TweenValue[float64]
}

const (
	flashIn    = 200 * time.Millisecond
	flashOut   = 600 * time.Millisecond
	flashPulse = 600 * time.Millisecond
)

func newFlash() *flash {
	// What CSS calls ease.
	return &flash{ggui.Tween(0, flashIn).Easing(ggui.CubicBezier(0.25, 0.1, 0.25, 1)), ggui.Tween(0, flashPulse).Easing(ggui.EaseLinear)}
}

func (f *flash) on(u ggui.UI) {
	f.glow.Jump(0)
	f.pulse.Jump(0)
	u.Set(f.glow.Duration(flashIn), 1)
	u.Set(f.pulse, 1)
}

func (f *flash) off(u ggui.UI) { u.Set(f.glow.Duration(flashOut), 0) }

// pulsed is how much is seen of what pulses at v of the way through: all of
// it at the ends and nothing of it twice between.
func pulsed(v float64) float64 {
	at := v * 5
	i := math.Floor(at)
	part := ggui.EaseInOut(at - i)
	if int(i)%2 == 0 && i < 4 {
		return 1 - part
	} else if i < 4 {
		return part
	}
	return 1
}

// flashed draws the flash behind a message's row and over it.
func flashed(m *Model, msg backend.Message, row ggui.Widget) ggui.Widget {
	at := ggui.Map(m.Marked, func(now backend.ID) bool { return now == msg.ID && m.flash != nil })
	round := ggui.Corners{TopRight: 4, BottomRight: 4}
	behind := ggui.If(at, func() ggui.Widget {
		return widget.Opacity(widget.EmptyBox().Corners(round).Fill(markedFill), 0).BindOpacity(m.flash.glow)
	})
	over := ggui.If(at, func() ggui.Widget {
		return widget.Opacity(widget.Box(widget.Row(widget.EmptyBox().Width(2).Fill(brandColor)).Stretch()).Corners(round).Clip().Fill(markedFill), 0).
			BindOpacity(ggui.Derived(func(r ggui.Read) float64 {
				if p := r.Get(m.flash.pulse); p < 1 {
					return pulsed(p)
				}
				return r.Get(m.flash.glow)
			}))
	})
	return widget.Stack(under(row, behind)).Over(over, ggui.EdgeInsets{})
}

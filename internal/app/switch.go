package app

import (
	"image/color"
	"time"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/layout"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"
)

// The size of a switch, and how long it takes to turn.
const (
	switchWide, switchHigh = 48.0, 24.0
	switchTurn             = 300 * time.Millisecond
)

// toggle is a switch in Discord's shape: longer than ggui's, which lies
// over it unseen but for the ring of the keyboard and takes the presses.
func toggle(name string, on ggui.Binding[bool], off ggui.Readable[bool]) ggui.Widget {
	return ggui.Component(func(ggui.Build) ggui.Widget { return toggleDrawn(name, on, off) })
}

func toggleDrawn(name string, on ggui.Binding[bool], off ggui.Readable[bool]) ggui.Widget {
	if off == nil {
		off = ggui.Const(false)
	}
	// Held down it starts to turn, and goes on once it is let go: held is
	// what it was then, which it is no more once it has turned.
	const none, whileOff, whileOn = 0, 1, 2
	over, held := ggui.State(false), ggui.State(none)
	at := ggui.TweenOf(ggui.Derived(func(r ggui.Read) float64 {
		is, held := r.Get(on), r.Get(held)
		switch {
		case is && held == whileOn:
			return .9
		case is:
			return 1
		case held == whileOff:
			return .1
		}
		return 0
	}), switchTurn).Easing(ggui.EaseLinear)
	face := ggui.Custom(func(*ggui.Mount) *switchFace {
		return &switchFace{on: on, over: ggui.Derived(func(r ggui.Read) bool { return r.Get(over) && !r.Get(off) }), at: at}
	})
	// Its colors are taken from it, so that its ring alone is seen.
	unseen := theme.Override(func(t *theme.Tokens) {
		t.ControlSize = layout.Px(20)
		t.Primary, t.PrimaryFg, t.InputBorder = color.Transparent, color.Transparent, color.Transparent
		t.Fg, t.Bg = color.Transparent, color.Transparent // of the knob, on a dark ground and on a light one
	}, ui.Switch(on, "").Name(name).BindDisabled(off))
	all := widget.Box(widget.Stack(widget.Opacity(face, 1).BindOpacity(ggui.Map(off, func(off bool) float64 {
		if off {
			return .5
		}
		return 1
	}))).Over(widget.Center(unseen), ggui.EdgeInsets{})).Size(switchWide, switchHigh)
	return widget.Within(all).
		OnDown(func(ggui.PointerEvent) {
			ggui.RunAction(func(u ggui.UI) {
				switch {
				case u.Peek(off):
				case u.Peek(on):
					u.Set(held, whileOn)
				default:
					u.Set(held, whileOff)
				}
			})
		}).
		OnHover(func(is bool) {
			ggui.RunAction(ggui.SetTo(over, is))
			if !is {
				ggui.RunAction(ggui.SetTo(held, none))
			}
		})
}

// switchFace draws a switch on its way, as Discord's does: the knob goes
// flat and wide as it starts, is large in the middle, and is round again at
// the end.
type switchFace struct {
	on   ggui.Source[bool]
	over ggui.Source[bool]
	at   ggui.Source[float64]
}

func (f *switchFace) Layout(lc *ggui.Layout, _ ggui.Constraints) ggui.Size {
	lc.Present()
	return ggui.Sz(switchWide, switchHigh)
}

// The stops of a switch's way: of its colors, of where its knob is, and of
// the knob's shape turning on and turning off.
var (
	switchInks = []float64{0, .1, .9, 1}
	switchRoad = []float64{0, .1, .4, .6, .9, 1}
	switchOn   = []float64{0, .3, .5, .8, .9, 1}
	switchOff  = []float64{0, .1, .2, .5, .7, 1}
)

// along is what stands for v where the stops have those of to.
func along(v float64, stops, to []float64) float64 {
	for i := 1; i < len(stops); i++ {
		if v <= stops[i] {
			return to[i-1] + (to[i]-to[i-1])*(v-stops[i-1])/(stops[i]-stops[i-1])
		}
	}
	return to[len(to)-1]
}

// inkAlong is the same of colors.
func inkAlong(v float64, stops []float64, to ...color.Color) color.Color {
	for i := 1; i < len(stops); i++ {
		if v <= stops[i] {
			return ggui.LerpColor(to[i-1], to[i], (v-stops[i-1])/(stops[i]-stops[i-1]))
		}
	}
	return to[len(to)-1]
}

func (f *switchFace) Paint(pc *ggui.Paint) {
	r, dst, v := pc.Rect(), pc.Canvas(), min(max(pc.Get(f.at), 0), 1)
	ink := func(c color.Color) color.Color { return ggui.ResolveColor(c, pc.Env()) }
	off, offLine, on, onLine := ink(offFill), ink(offLine), ink(theme.Primary), ink(onLine)
	if pc.Get(f.over) {
		offLine, on = ink(offLit), rgb(0x4452bb)
	}
	knob := ink(offKnob)
	dst.FillRoundRect(r, switchHigh/2, inkAlong(v, switchInks, off, ink(offFill), rgb(0x3a48a3), on))
	dst.StrokeRoundRect(r, switchHigh/2, 1, inkAlong(v, switchInks, offLine, offLine, onLine, onLine))
	stops, x, y, w, h := switchOff, []float64{4, 4, 2.5, 1, 2.5, 4}, []float64{4, 7, 2.5, 7, 2.5, 4}, []float64{16, 16, 19, 22, 19, 16}, []float64{16, 10, 19, 10, 19, 16}
	if pc.Get(f.on) {
		stops = switchOn
	}
	size := ggui.Sz(along(v, stops, w), along(v, stops, h))
	left := along(v, switchRoad, []float64{1, 1, 1, 24, 24, 24})
	dst.FillRoundRect(ggui.Rect{Origin: r.Origin.Add(ggui.Pt(left+along(v, stops, x), along(v, stops, y))), Size: size},
		size.H/2, inkAlong(v, switchInks, knob, knob, color.White, color.White))
}

package app

import (
	"image/color"
	"math"
	"time"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/widget"
)

// movingName is a name whose effect moves while it is shown, over and
// over, as Discord has them on a profile and under the pointer. It is laid
// out, read and pointed at as the text it holds.
type movingName struct {
	*widget.TextWidget
	// more are what is painted besides the text, laid out as it is.
	more []*widget.TextWidget
	// draw paints the name as it is t seconds after it began.
	draw func(dst *ggui.Canvas, r ggui.Rect, t float64)

	began time.Time
	still bool // less motion is asked for
}

func (n *movingName) Layout(c ggui.Constraints, env ggui.Env) ggui.Size {
	n.still = env.ReducedMotion()
	for _, w := range n.more {
		w.Layout(c, env)
	}
	return n.TextWidget.Layout(c, env)
}

func (n *movingName) Paint(dst *ggui.Canvas, r ggui.Rect) {
	t := 0.0
	if !n.still && !dst.Visible(r).Empty() {
		now, _ := ggui.PacedDecorative(time.Second / 30)
		if n.began.IsZero() {
			n.began = now
		}
		t = now.Sub(n.began).Seconds()
	}
	n.draw(dst, r, t)
}

// keyframe is what something is at a part of a cycle.
type keyframe struct{ at, is float64 }

// keyed is what the keyframes say at a part of the cycle, from 0 to 1,
// each stretch between two of them eased.
func keyed(at float64, ease ggui.Easing, frames ...keyframe) float64 {
	for i := 1; i < len(frames); i++ {
		a, b := frames[i-1], frames[i]
		if at < b.at {
			return a.is + (b.is-a.is)*ease(max(at-a.at, 0)/(b.at-a.at))
		}
	}
	return frames[len(frames)-1].is
}

// phase is how far in its cycle something is after t seconds.
func phase(t, cycle float64) float64 {
	_, f := math.Modf(max(t, 0) / cycle)
	return f
}

// All but the colors of Prism, which go round in two seconds, take four.
const effectCycle = 4

var (
	flickerEase = ggui.CubicBezier(.24, .31, .36, .93)
	effectEase  = ggui.CubicBezier(.44, .29, .48, 1)
)

// inkText fills what text covers.
func inkText(dst *ggui.Canvas, text *widget.TextWidget, r ggui.Rect, fill func(dst *ggui.Canvas)) {
	dst.Mask(r, func(dst *ggui.Canvas) { dst.Paint(text, r) }, fill)
}

// flickered is Neon's name: the letters go dim three times, briefly.
func flickered(name, letters *widget.TextWidget, dim color.RGBA) *movingName {
	return &movingName{TextWidget: name, more: []*widget.TextWidget{letters}, draw: func(dst *ggui.Canvas, r ggui.Rect, t float64) {
		dst.Paint(name, r)
		off := keyed(phase(t, effectCycle), flickerEase, keyframe{0, 0}, keyframe{.15, 0}, keyframe{.16, 1}, keyframe{.18, 0},
			keyframe{.20, 0}, keyframe{.22, 1}, keyframe{.23, 0}, keyframe{.25, 0}, keyframe{.28, 1}, keyframe{.50, 0})
		if off > 0 {
			inkText(dst, letters, r, func(dst *ggui.Canvas) {
				dst.FillRect(r, color.NRGBA{dim.R, dim.G, dim.B, uint8(255 * off)})
			})
		}
	}}
}

// swept is Toon's name: a run of colors four times as tall as the name
// goes up through the letters.
func swept(name, letters *widget.TextWidget, colors ggui.Gradient) *movingName {
	return &movingName{TextWidget: name, more: []*widget.TextWidget{letters}, draw: func(dst *ggui.Canvas, r ggui.Rect, t float64) {
		dst.Paint(name, r)
		up := keyed(phase(t, effectCycle), effectEase, keyframe{0, 0}, keyframe{.05, 0}, keyframe{.55, 1})
		inkText(dst, letters, r, func(dst *ggui.Canvas) {
			dst.FillGradientRect(ggui.Rct(ggui.Pt(r.Origin.X, r.Origin.Y-3*r.Size.H*up), ggui.Size{W: r.Size.W, H: 4 * r.Size.H}), colors)
		})
	}}
}

// hopped is Pop's name: the letters rise off what lies behind them, which
// stays, and drop onto it.
func hopped(name, behind *widget.TextWidget, size float64) *movingName {
	return &movingName{TextWidget: name, more: []*widget.TextWidget{behind}, draw: func(dst *ggui.Canvas, r ggui.Rect, t float64) {
		dst.Paint(behind, r)
		down := keyed(phase(t, effectCycle), effectEase, keyframe{0, 0}, keyframe{.18, -.05}, keyframe{.35, .08}, keyframe{.5, 0})
		dst.Paint(name, ggui.Rct(r.Origin.Add(ggui.Pt(0, down*size)), r.Size))
	}}
}

// rolled is Prism's name: its colors go round to the left.
func rolled(name *widget.TextWidget, colors []color.RGBA, cycle float64) *movingName {
	fill := runs(colors, cycle)
	return &movingName{TextWidget: name, draw: func(dst *ggui.Canvas, r ggui.Rect, t float64) {
		inkText(dst, name, r, func(dst *ggui.Canvas) { fill(dst, r, -cycle*phase(t, 2)) })
	}}
}

// squished is Gummy's name: one after the other its letters give way and
// spring back. A name that is cut short or on more than one line stands
// still.
type squished struct {
	*widget.RichTextWidget
	letters []*widget.TextWidget
	sizes   []ggui.Size
	began   time.Time
	still   bool
}

func (n *squished) Layout(c ggui.Constraints, env ggui.Env) ggui.Size {
	n.sizes, n.still = n.sizes[:0], env.ReducedMotion()
	for _, w := range n.letters {
		n.sizes = append(n.sizes, w.Layout(ggui.Loose(ggui.Size{W: math.Inf(1), H: math.Inf(1)}), env))
	}
	return n.RichTextWidget.Layout(c, env)
}

func (n *squished) Paint(dst *ggui.Canvas, r ggui.Rect) {
	wide := 0.0
	for _, s := range n.sizes {
		wide += s.W
	}
	if n.still || len(n.sizes) == 0 || wide > r.Size.W+1 || r.Size.H > 1.5*n.sizes[0].H || dst.Visible(r).Empty() {
		dst.Paint(n.RichTextWidget, r)
		return
	}
	now, _ := ggui.PacedDecorative(time.Second / 30)
	if n.began.IsZero() {
		n.began = now
	}
	t, x := now.Sub(n.began).Seconds(), r.Origin.X
	for i, w := range n.letters {
		at := phase(t-.05*float64(i), effectCycle)
		if t < .05*float64(i) {
			at = 0
		}
		sx := keyed(at, effectEase, keyframe{0, 1}, keyframe{.07, 1.28}, keyframe{.14, .82}, keyframe{.21, 1.1}, keyframe{.28, .96}, keyframe{.35, 1})
		sy := keyed(at, effectEase, keyframe{0, 1}, keyframe{.07, .72}, keyframe{.14, 1.18}, keyframe{.21, .9}, keyframe{.28, 1.04}, keyframe{.35, 1})
		box := ggui.Rct(ggui.Pt(x, r.Origin.Y), n.sizes[i])
		x += n.sizes[i].W
		if sx == 1 && sy == 1 {
			dst.Paint(w, box)
			continue
		}
		c := box.Center()
		around := ggui.Rct(box.Origin.Add(ggui.Pt(-box.Size.W, -box.Size.H/2)), ggui.Size{W: 3 * box.Size.W, H: 2 * box.Size.H})
		dst.TransformBounds(around, ggui.Affine{}.Scale(sx, sy).About(c), func(dst *ggui.Canvas) { dst.Paint(w, box) })
	}
}

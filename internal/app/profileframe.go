package app

import (
	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/widget"
)

// profileSpan is how a profile, or the editor of the account's own, takes
// the room of a window, as Discord's does. In a low window it reaches from
// the top to the foot, and in a narrow one from side to side.
type profileSpan struct {
	w, h, radius float64
	pad          float64 // around the card and what is beside it
	card         float64 // how wide the card is
}

// spanProfile is what a profile takes of a window, with the styles of the
// editor beside it or without.
func spanProfile(room ggui.Size, styles bool) profileSpan {
	const beside = 48 // left free at each side
	s := profileSpan{h: room.H, pad: 32}
	if room.H >= 785 {
		s.h, s.radius = min(profileHeight, room.H-2*beside), 16
	}
	taken := 0.0 // of the window, by others than the profile
	switch {
	case styles && room.W >= 1169:
		s.w, taken = min(profileWidth+stylesWidth-2, room.W-2*beside), stylesWidth+2*beside
	case styles && room.W >= 929:
		s.w, s.radius, taken = room.W, 0, stylesWidth-1
	case room.W >= 929:
		s.w, taken = min(profileWidth, room.W-2*beside), 2*beside
	default:
		s.w, s.radius = room.W, 0
	}
	if room.W >= 1267 || !styles && room.W >= 1025 {
		s.pad = 48
	}
	s.card = min(max(300, (room.W-taken)*0.455), profileCard)
	return s
}

// profileFrame is an open profile's own place in the window: it is worked
// out anew as the window changes, and what is inside follows it.
type profileFrame struct {
	styles bool // whether the styles of the editor are beside it
	room   ggui.Size
	span   profileSpan
	box    *widget.BoxWidget
}

// showStyles says whether the styles of the editor are beside the profile.
func (f *profileFrame) showStyles(shown bool) {
	f.styles = shown
	f.span = spanProfile(f.room, shown)
	f.box.Size(f.span.w, f.span.h).Radius(f.span.radius)
}

// window is the profile's own box, in the middle of the window it is over.
func (f *profileFrame) window(inside *widget.BoxWidget) ggui.Widget {
	f.box = inside
	return widget.Center(f.fit(inside.Clip(), func(b *widget.BoxWidget) {
		b.Size(f.span.w, f.span.h).Radius(f.span.radius)
	}, true))
}

// columns are the card and what is beside it.
func (f *profileFrame) columns(card, side ggui.Widget) ggui.Widget {
	fixed := f.fit(widget.Box(card), func(b *widget.BoxWidget) { b.Width(f.span.card) }, false)
	return f.fit(widget.Box(widget.Row(fixed, widget.Expanded(widget.Padding(side, 20, 0, 0, 0))).Gap(32).Stretch()),
		func(b *widget.BoxWidget) { b.Pad(f.span.pad, f.span.pad-16, 0, f.span.pad) }, false)
}

// beside is what stands at the profile's top left: down from its top, and
// out at its left by as much as past.
func (f *profileFrame) beside(tab ggui.Widget, down, past float64) ggui.Widget {
	return f.fit(widget.Box(widget.Align(tab).Left().Top()), func(b *widget.BoxWidget) {
		b.Pad((f.room.H-f.span.h)/2+down, 0, 0, max((f.room.W-f.span.w)/2-past, 0))
	}, true)
}

// fit gives a box what the frame says of it. The outermost, which is given
// the whole window, works the frame out.
func (f *profileFrame) fit(b *widget.BoxWidget, set func(*widget.BoxWidget), outer bool) ggui.Widget {
	return &fitted{BoxWidget: b, frame: f, set: set, outer: outer}
}

type fitted struct {
	*widget.BoxWidget
	frame *profileFrame
	set   func(*widget.BoxWidget)
	outer bool
	was   profileSpan
}

func (b *fitted) Layout(c ggui.Constraints, env ggui.Env) ggui.Size {
	if b.outer {
		b.frame.room = ggui.Size{W: c.MaxW, H: c.MaxH}
		b.frame.span = spanProfile(b.frame.room, b.frame.styles)
	}
	if b.was != b.frame.span {
		b.was = b.frame.span
		b.set(b.BoxWidget)
	}
	return b.BoxWidget.Layout(c, env)
}

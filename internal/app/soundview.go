package app

import (
	"image/color"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"
)

// The colors of the players of sounds, the same in every theme: they are on
// black, or on blurple.
var (
	barRest    = color.NRGBA{0xc9, 0xca, 0xce, 0x4d}
	barLoaded  = color.NRGBA{0xff, 0xff, 0xff, 0x78}
	barPointed = color.NRGBA{0xff, 0xff, 0xff, 0x4d}
	barInk     = rgb(0xdcdcdf)
	barHandle  = rgb(0x4654c0)
	waveRest   = color.NRGBA{0x97, 0x97, 0x9f, 0x14}
	wavePlayed = rgb(0x6c7ff6)
	rippleFill = rgb(0x505ddb)
	onRipple   = rgb(0xdbe2ff)
)

// slideOf is a place to drag in, as large as its room up to width by
// height, which tells the share of it, from 0 to 1, that the pointer is at.
type slideOf struct {
	upright bool
	// inset is the room at each end that is no part of the way.
	inset         float64
	width, height float64
	down, up      ggui.Action
	to            func(ggui.UI, float64)
	draw          func(pc *ggui.Paint, r ggui.Rect)
	rect          ggui.Rect
}

func (s *slideOf) share(at ggui.Point) float64 {
	from, room, pos := s.rect.Origin.X, s.rect.Size.W, at.X
	if s.upright {
		from, room, pos = s.rect.Origin.Y, s.rect.Size.H, at.Y
	}
	share := min(max((pos-from-s.inset)/max(room-2*s.inset, 1), 0), 1)
	if s.upright {
		return 1 - share
	}
	return share
}

// Layout implements ggui.CustomNode.
func (s *slideOf) Layout(_ *ggui.Layout, c ggui.Constraints) ggui.Size {
	return c.Constrain(ggui.Sz(s.width, s.height))
}

// Paint implements ggui.CustomNode.
func (s *slideOf) Paint(pc *ggui.Paint) {
	s.rect = pc.Rect()
	s.draw(pc, s.rect)
}

func (s *slideOf) view() *widget.PointerWidget {
	run := func(act ggui.Action) {
		if act != nil {
			ggui.RunAction(act)
		}
	}
	return widget.Pointer(ggui.Custom(func(*ggui.Mount) *slideOf { return s })).Cursor(ggui.CursorShapePointer).
		OnDown(func(ev ggui.PointerEvent) {
			run(s.down)
			ggui.RunAction(func(u ggui.UI) { s.to(u, s.share(ev.Pos)) })
		}).
		OnDrag(func(ev ggui.PointerEvent) { ggui.RunAction(func(u ggui.UI) { s.to(u, s.share(ev.Pos)) }) }).
		OnUp(func(ggui.PointerEvent) { run(s.up) })
}

// track is what the bar of a player goes by, of a sound or of a video.
type track struct {
	m          *Model
	name       string
	at, length *ggui.StateValue[time.Duration]
	muted      *ggui.StateValue[bool]
	// loaded says that the whole file is here.
	loaded ggui.Readable[bool]
	// hold and release are called around move, which goes to a share of
	// it, and sound when it is to be as loud as is chosen.
	hold, release, sound ggui.Action
	move                 func(ggui.UI, float64)
}

func (p *tune) track() track {
	return track{p.m, p.file.Name, p.at, p.length, p.muted, p.loaded, p.hold, p.release, p.sound, p.move}
}

// seekBar is the line that shows how far a sound was played, and goes to
// another place in it.
func seekBar(p track) ggui.Widget {
	// at is the share of it that the pointer is at, or less than 0.
	at := ggui.State(-1.0)
	s := &slideOf{width: endless, height: 32, inset: 4, down: p.hold, up: p.release}
	s.to = func(u ggui.UI, share float64) {
		u.Set(at, share)
		p.move(u, share)
	}
	s.draw = func(pc *ggui.Paint, r ggui.Rect) {
		const thick, over = 6, 3 // its round ends are beyond the way
		c, way := pc.Canvas(), r.Size.W-2*s.inset
		line := func(share float64, ink color.Color) {
			c.FillRoundRect(ggui.Rct(ggui.Pt(r.Origin.X+s.inset-over, r.Center().Y-thick/2), ggui.Sz(way*share+2*over, thick)), thick/2, ink)
		}
		loaded, pointed, done := pc.Get(p.loaded), pc.Get(at), 0.0
		if length := pc.Get(p.length); length > 0 {
			done = min(float64(pc.Get(p.at))/float64(length), 1)
		}
		if loaded {
			line(1, barLoaded)
		} else {
			line(1, barRest)
		}
		if loaded && pointed > done {
			line(pointed, barPointed)
		}
		line(done, blurple)
		if pointed >= 0 {
			c.FillCircle(ggui.Pt(r.Origin.X+s.inset+way*done, r.Center().Y), 5, barHandle)
		}
	}
	line := s.view().
		OnMove(func(ev ggui.PointerEvent) { ggui.RunAction(ggui.SetTo(at, s.share(ev.Pos))) }).
		OnExit(func() { ggui.RunAction(ggui.SetTo(at, -1)) })
	tip := ggui.View(ggui.Derived(func(r ggui.Read) string {
		if length, share := r.Get(p.length), r.Get(at); share >= 0 && length > 0 {
			return callTime(time.Duration(share * float64(length)))
		}
		return ""
	}), func(text string) ggui.Widget {
		if text == "" {
			return ggui.Empty()
		}
		return widget.Column(
			widget.Box(widget.Text(text).Size(12).LineHeight(1.5).Weight(ggui.WeightSemibold).Color(rgb(0xfbfbfb)).NoWrap()).Pad(0, 8).Radius(3).Fill(color.Black),
			widget.SVGFrom(art("tip")).Size(10, 5).Color(color.Black),
		).Align(widget.AlignCenter)
	})
	return widget.Semantics(widget.Stack(line).Over(afloat(tip, func(lc *ggui.Layout, room, size ggui.Size) ggui.Point {
		return ggui.Pt(s.inset+(room.W-2*s.inset)*max(lc.Get(at), 0)-size.W/2, 8-size.H)
	}), ggui.EdgeInsets{}), ggui.RoleSlider, "Place in "+p.name)
}

// endless is more than any room.
const endless = 1 << 14

// afloat lays child out over the room it is given, where place says, and
// takes no heed of whether it is within.
func afloat(child ggui.Widget, place func(lc *ggui.Layout, room, size ggui.Size) ggui.Point) ggui.Widget {
	return ggui.Custom(func(m *ggui.Mount) *afloatNode {
		return &afloatNode{child: m.Slot(child), place: place}
	})
}

type afloatNode struct {
	child ggui.ChildSlot
	place func(lc *ggui.Layout, room, size ggui.Size) ggui.Point
}

// Layout implements ggui.CustomNode.
func (n *afloatNode) Layout(lc *ggui.Layout, c ggui.Constraints) ggui.Size {
	room := c.Max()
	size := lc.Measure(n.child, ggui.Constraints{MaxW: endless, MaxH: endless})
	lc.Place(n.child, n.place(lc, room, size))
	return room
}

// Paint implements ggui.CustomNode.
func (n *afloatNode) Paint(pc *ggui.Paint) { pc.Child(n.child) }

// volumeView is the button that silences a sound, size across, with the
// slider for how loud sounds are over it while the pointer is there. ink is
// the color of its mark, which is as large as mark.
func volumeView(p track, size, mark float64, ink ggui.Readable[color.Color]) ggui.Widget {
	level, over, near, held := p.m.mediaLevel(), ggui.State(false), ggui.State(false), ggui.State(false)
	silent := ggui.Derived(func(r ggui.Read) int {
		switch v := r.Get(level); {
		case r.Get(p.muted) || v <= 0:
			return 0
		case v < .5:
			return 1
		}
		return 2
	})
	icon := ggui.View(silent, func(loud int) ggui.Widget {
		return glyph([]string{"sound-off", "sound-low", "sound"}[loud], mark).BindColor(ink)
	})
	button := ui.ButtonWith(widget.Box(widget.Center(icon)).Size(size, size), func(u ggui.UI) {
		u.Set(p.muted, !u.Peek(p.muted))
		p.sound(u)
	}).Variant(bareRow).Pad(0).Name("Control volume")
	s := &slideOf{upright: true, width: 14, height: 88, inset: 8, down: ggui.SetTo(held, true), up: ggui.SetTo(held, false)}
	s.to = func(u ggui.UI, v float64) {
		u.Set(p.muted, false)
		u.Set(level, v)
		p.sound(u)
	}
	s.draw = func(pc *ggui.Paint, r ggui.Rect) {
		c, tall := pc.Canvas(), r.Size.H-2*s.inset
		c.FillRoundRect(r, 8, color.NRGBA{A: 0xad})
		v := pc.Get(level)
		if pc.Get(p.muted) {
			v = 0
		}
		line := func(share float64, ink color.Color) {
			c.FillRoundRect(ggui.Rct(ggui.Pt(r.Center().X-3, r.Origin.Y+s.inset+tall*(1-share)), ggui.Sz(6, tall*share)), 3, ink)
		}
		line(1, barRest)
		line(v, blurple)
	}
	slider := ggui.If(ggui.Derived(func(r ggui.Read) bool { return r.Get(over) || r.Get(near) || r.Get(held) }), func() ggui.Widget {
		// What is between the two keeps it up as well.
		return widget.Semantics(widget.Within(widget.Padding(s.view(), 0, 8, 4, 8)).
			OnHover(func(now bool) { ggui.RunAction(ggui.SetTo(near, now)) }), ggui.RoleSlider, "Volume of sounds")
	})
	return widget.Within(widget.Stack(button).Over(afloat(slider, func(_ *ggui.Layout, room, size ggui.Size) ggui.Point {
		return ggui.Pt((room.W-size.W)/2, -size.H)
	}), ggui.EdgeInsets{})).OnHover(func(now bool) { ggui.RunAction(ggui.SetTo(over, now)) })
}

// steady is a color that does not change.
func steady(c color.Color) ggui.Readable[color.Color] { return ggui.State(c) }

// soundBar plays a sound: the button, the time, its place and its volume.
func soundBar(p *tune) ggui.Widget {
	over := ggui.State(false)
	button := ggui.View(p.on, func(on bool) ggui.Widget {
		name, mark := "Play", "play"
		if on {
			name, mark = "Pause", "pause"
		}
		return ui.ButtonWith(widget.Box(widget.Center(glyph(mark, 24).BindColor(ggui.Map(over, func(is bool) color.Color {
			if is {
				return color.White
			}
			return barInk
		})))).Size(32, 32), p.toggle).Variant(bareRow).Pad(0).Name(name + " " + p.file.Name)
	})
	return widget.Box(widget.Row(
		widget.Within(button).OnHover(func(now bool) { ggui.RunAction(ggui.SetTo(over, now)) }),
		widget.Padding(barClock(p.track()), 0, 4, 0, 12),
		widget.Expanded(widget.Padding(seekBar(p.track()), 0, 3)),
		volumeView(p.track(), 32, 24, steady(barInk)),
	).Align(widget.AlignCenter)).Height(32).Radius(8).Fill(color.NRGBA{A: 0x66})
}

// barClock tells the place in what is played, and how long it is.
func barClock(p track) ggui.Widget {
	mono := func(src ggui.Source[string]) *widget.TextWidget {
		return widget.TextOf(src).Size(12).LineHeight(1).Weight(ggui.WeightMedium).Font(ggui.DefaultMonoFont()).Color(color.White).NoWrap()
	}
	clock := func(at ggui.Source[time.Duration]) ggui.Source[string] {
		return ggui.Derived(func(r ggui.Read) string {
			if r.Get(p.length) == 0 {
				return "-:--"
			}
			return callTime(r.Get(at))
		})
	}
	return widget.Row(mono(clock(p.at)), widget.Padding(mono(ggui.State("/")), 0, 2), mono(clock(p.length)))
}

// waveWidth is how wide the wave of a voice message is: wider the longer it
// is, up to 45 seconds, in whole bars.
func waveWidth(length time.Duration) float64 {
	w := 294.0
	switch s := length.Seconds(); {
	case s <= .5:
		w = 40
	case s < 45:
		w = (s-.5)/44.5*254 + 40
	}
	return waveStep*math.Floor((w+waveStep-waveBar)/waveStep) - (waveStep - waveBar)
}

const (
	// waveStep is from one bar of a wave to the next, and waveBar how wide
	// each is.
	waveStep, waveBar = 6.0, 2.0
	// waveRise is how long a bar takes to take its color.
	waveRise = 150 * time.Millisecond
)

// waveBars are n bars for a wave, each as loud, from 0 to 1, as the part of
// the wave it stands for.
func waveBars(wave string, n int) []float64 {
	out := make([]float64, max(n, 0))
	if len(wave) <= n {
		for i := range len(wave) {
			out[i] = float64(wave[i]) / 255
		}
		return out
	}
	from := 0
	for i := range out {
		to := min(int(math.Round(float64(i+1)*float64(len(wave))/float64(n))), len(wave))
		for _, v := range []byte(wave[from:to]) {
			out[i] += float64(v) / 255 / float64(to-from)
		}
		from = to
	}
	return out
}

// waveView draws the wave of a voice message, as far as it was played in
// another color, and goes to a place in it.
func waveView(p *tune) ggui.Widget {
	width := waveWidth(p.file.Length)
	bars := waveBars(p.file.Waveform, int((width+waveStep-waveBar)/waveStep))
	s := &slideOf{width: width, height: 32, down: p.hold, up: p.release, to: p.move}
	s.draw = func(pc *ggui.Paint, r ggui.Rect) {
		c, on, begun := pc.Canvas(), pc.Get(p.on), pc.Get(p.begun)
		var back, done color.Color
		env := pc.Env()
		switch {
		case on:
			back, done = wavePlayed, color.White
		case begun:
			back, done = waveRest, ggui.ResolveColor(strongColor, env)
		default:
			back, done = waveRest, ggui.ResolveColor(subtleColor, env)
		}
		bar := func(i int, tall float64, ink color.Color) {
			if tall > 0 {
				c.FillRoundRect(ggui.Rct(ggui.Pt(r.Origin.X+float64(i)*waveStep, r.Center().Y-tall/2), ggui.Sz(waveBar, tall)), waveBar/2, ink)
			}
		}
		length, at := max(pc.Get(p.length), 1), pc.Get(p.at)
		for i, v := range bars {
			bar(i, 22*v+waveBar, back)
			grown := 1.0
			if begun {
				from := time.Duration((float64(i) + .5) / float64(len(bars)) * float64(length))
				grown = min(max(float64(at-from)/float64(waveRise), 0), 1)
			}
			if grown > 0 {
				bar(i, (22*v+waveBar)*grown, done)
			}
		}
	}
	return widget.Semantics(s.view(), ggui.RoleSlider, "Place in the voice message")
}

// voiceCard plays a voice message.
func voiceCard(p *tune) ggui.Widget {
	return ggui.Component(func(ggui.Build) ggui.Widget { return voiceFace(p) })
}

func voiceFace(p *tune) ggui.Widget {
	rateOver := ggui.State(false)
	spread := ggui.TweenOf(ggui.Map(p.on, func(on bool) float64 {
		if on {
			return 1
		}
		return 0
	}), 200*time.Millisecond).Easing(ggui.EaseInOut)
	ripple := ggui.Custom(func(*ggui.Mount) *rippleNode { return &rippleNode{spread} })
	either := func(on, off color.Color) ggui.Readable[color.Color] {
		return ggui.Map(p.on, func(is bool) color.Color {
			if is {
				return on
			}
			return off
		})
	}
	button := ggui.View(p.on, func(on bool) ggui.Widget {
		name, mark := "Play", "play"
		if on {
			name, mark = "Pause", "pause"
		}
		face := widget.Box(widget.Center(glyph(mark, 16).Color(playInk(on)))).Size(32, 32).Radius(16)
		if on {
			face = face.Fill(color.White)
		} else {
			face = face.Gradient(ggui.LinearGradient(61.11*math.Pi/180, ggui.Stops(rgb(0x6374f4), rgb(0x4654c0))...))
		}
		return ui.ButtonWith(face, p.toggle).Variant(bareRow).Pad(0).Radius(16).Name(name + " voice message")
	})
	left := ggui.Derived(func(r ggui.Read) string {
		at := time.Duration(0)
		if r.Get(p.begun) {
			at = r.Get(p.at)
		}
		return callTime((r.Get(p.length) - at + time.Second - 1).Truncate(time.Second))
	})
	speed := ui.ButtonWith(widget.Box(widget.Center(widget.TextOf(ggui.Map(p.m.VoiceSpeed, func(v float64) string {
		return strings.TrimPrefix(strconv.FormatFloat(v, 'f', -1, 64), "0") + "X"
	})).Size(12).LineHeight(16.0/12).Weight(ggui.WeightSemibold).BindColor(either(onRipple, subtleColor)).NoWrap())).
		Size(32, 16).Radius(4).BindFill(ggui.Derived(func(r ggui.Read) color.Color {
		if r.Get(p.on) && !r.Get(rateOver) {
			return color.NRGBA{0x97, 0x97, 0x9f, 0x29}
		}
		return theme.Accent
	})), p.faster).Variant(bareRow).Pad(0).Radius(4).Name("Playback speed")
	row := widget.Row(
		widget.Box(afloat(button, func(_ *ggui.Layout, _, _ ggui.Size) ggui.Point { return ggui.Pt(-4, -4) })).Size(28, 24),
		widget.Box(afloat(waveView(p), func(_ *ggui.Layout, _, _ ggui.Size) ggui.Point { return ggui.Pt(0, -4) })).Size(waveWidth(p.file.Length), 24),
		widget.TextOf(left).Size(14).LineHeight(18.0/14).BindColor(either(color.White, subtleColor)).NoWrap(),
		widget.Within(speed).OnHover(func(now bool) { ggui.RunAction(ggui.SetTo(rateOver, now)) }),
		volumeView(p.track(), 24, 24, either(onRipple, subtleColor)),
	).Gap(12).Align(widget.AlignCenter)
	return widget.Semantics(widget.Stack(widget.Box(row).Pad(12)).
		Under(widget.Box(ripple).Radius(24).Clip().Fill(theme.Accent).Border(1, cardLine)), ggui.RoleGroup, "Voice message")
}

func playInk(on bool) color.Color {
	if on {
		return brandColor
	}
	return color.White
}

// rippleNode is the blurple that spreads from the button of a voice message
// over its card when it plays.
type rippleNode struct{ spread ggui.Source[float64] }

// Layout implements ggui.CustomNode.
func (n *rippleNode) Layout(_ *ggui.Layout, c ggui.Constraints) ggui.Size { return c.Max() }

// Paint implements ggui.CustomNode.
func (n *rippleNode) Paint(pc *ggui.Paint) {
	if at := pc.Get(n.spread); at > 0 {
		r := pc.Rect()
		pc.Canvas().FillCircle(ggui.Pt(r.Origin.X+24, r.Center().Y), r.Size.W*at, rippleFill)
	}
}

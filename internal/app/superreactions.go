package app

import (
	"image/color"
	"math"
	"slices"
	"strconv"
	"time"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/platform"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// given is one of the chips under a message: what was given of an emoji as
// a reaction, or as a super reaction.
type given struct {
	emoji  backend.Emoji
	super  bool
	count  int
	me     bool
	colors [3]string
}

// called is what its tab in the dialog is called.
func (g given) called() string {
	if g.super {
		return "Super reactions " + emojiName(g.emoji)
	}
	return "Reactions " + emojiName(g.emoji)
}

// givenTo is every chip of a message, in order: the super reactions of an
// emoji before its others.
func givenTo(msg backend.Message) []given {
	var out []given
	for _, r := range msg.Reactions {
		if r.Supers > 0 {
			out = append(out, given{emoji: r.Emoji, super: true, count: r.Supers, me: r.MySuper, colors: r.Colors})
		}
		if r.Count > 0 {
			out = append(out, given{emoji: r.Emoji, count: r.Count, me: r.Me})
		}
	}
	return out
}

// byCount is them as the dialog about them has them: the most given first.
func byCount(all []given) []given {
	out := slices.Clone(all)
	slices.SortStableFunc(out, func(a, b given) int { return b.count - a.count })
	return out
}

// superLook is how a super reaction is colored: its ground, let through in
// part, and its count.
type superLook struct {
	ground, ink color.RGBA
	alpha       float64
}

// superLookOf is how Discord colors a super reaction, on a light page or a
// dark one, from the colors it tells of its emoji. The most vivid of them
// is made as light or dark as it takes to stand out. It is false for an
// emoji without colors.
func superLookOf(colors [3]string, light bool) (superLook, bool) {
	var main color.RGBA
	best := -1.0
	for _, s := range colors {
		v, err := strconv.ParseUint(cutHash(s), 16, 24)
		if err != nil || len(s) != 7 {
			continue
		}
		c := rgb(uint32(v))
		if at := vivid(c); at > best {
			main, best = c, at
		}
	}
	if best < 0 {
		return superLook{}, false
	}
	h, s, l := hsl(main)
	if light {
		if l += .6; l > 1 {
			l = .9
		}
		look := superLook{standOut(fromHSL(h, s, l), rgb(0xffffff), 3), standOut(main, rgb(0xffffff), 7), .1}
		if s < .1 {
			look.alpha = .35
		}
		return look, true
	}
	if l -= .6; l < 0 {
		l = .1
	}
	page := rgb(0x36393e)
	look := superLook{standOut(fromHSL(h, s, l), page, 5), standOut(main, page, 7), .2}
	if s < .1 {
		look.alpha = .5
	}
	return look, true
}

func cutHash(s string) string {
	if len(s) > 0 && s[0] == '#' {
		return s[1:]
	}
	return s
}

// vivid is how strong and bright a color is, in hundredths of each.
func vivid(c color.RGBA) float64 {
	hi, lo := float64(max(c.R, c.G, c.B)), float64(min(c.R, c.G, c.B))
	if hi == 0 {
		return 0
	}
	return math.Round(100*(hi-lo)/hi)/100 + math.Round(100*hi/255)/100
}

// standOut makes c lighter on a dark page and darker on a light one, a
// twentieth at a time, until the contrast is as asked.
func standOut(c, page color.RGBA, want float64) color.RGBA {
	step := .05
	if luminance(page) > .5 {
		step = -step
	}
	for range 10 {
		h, s, l := hsl(c)
		if contrast(c, page) >= want || step > 0 && l >= .95 || step < 0 && l <= .05 {
			break
		}
		c = fromHSL(h, s, l+step)
	}
	return c
}

// through is a color let through in part.
func through(c color.RGBA, alpha float64) color.NRGBA {
	return color.NRGBA{c.R, c.G, c.B, uint8(math.Round(255 * alpha))}
}

// glowReach is how far a super reaction glows around itself.
const glowReach = 16

// glow is child with light of a color around it, none of it behind it.
func glow(child ggui.Widget, radius float64, c color.RGBA) ggui.Widget {
	return &glowBox{BoxWidget: widget.Box(child), radius: radius, color: c}
}

type glowBox struct {
	*widget.BoxWidget
	radius float64
	color  color.RGBA
}

// Paint draws the light in rings: a blur of glowReach as CSS has it, at a
// third of its strength.
func (b *glowBox) Paint(dst *ggui.Canvas, r ggui.Rect) {
	for i := range glowReach {
		out := float64(i + 1)
		ring := ggui.Rct(r.Origin.Sub(ggui.Pt(out, out)), ggui.Sz(r.Size.W+2*out, r.Size.H+2*out))
		dst.StrokeRoundRect(ring, b.radius+out, 1, through(b.color, .35*math.Erfc((out-.5)/(glowReach/2*math.Sqrt2))/2))
	}
	dst.Paint(b.BoxWidget, r)
}

// trembling is child, and what shakes it for half a second.
func trembling(child ggui.Widget) (ggui.Widget, func()) {
	turns := ggui.State(0.0)
	at := ggui.TweenOf(turns, 500*time.Millisecond).Easing(ggui.EaseLinear)
	frames := func(of func(shake) float64) func(float64) float64 {
		return func(v float64) float64 {
			v -= math.Floor(v)
			if v == 0 {
				return 0
			}
			i := min(int(v*10), len(shakes)-2)
			return of(shakes[i]) + (of(shakes[i+1])-of(shakes[i]))*ggui.EaseInOut(v*10-float64(i))
		}
	}
	x, y := frames(func(s shake) float64 { return s.x }), frames(func(s shake) float64 { return s.y })
	turn := frames(func(s shake) float64 { return s.turn * math.Pi / 180 })
	return widget.Transform(child).
			BindOffset(ggui.Map(at, func(v float64) ggui.Point { return ggui.Pt(x(v), y(v)) })).
			BindRotate(ggui.Map(at, turn)),
		func() {
			ggui.RunAction(func(u ggui.UI) { u.Set(turns, u.Peek(turns)+1) })
		}
}

// shake is where a shaking chip is, and how many degrees it is turned.
type shake struct{ x, y, turn float64 }

// shakes are ten stretches of the same length.
var shakes = [...]shake{
	{1, 1, 0}, {-1, -1, -1}, {-2, 0, 1}, {2, 1, 0}, {1, -1, 1}, {-1, 1, -1},
	{-2, 1, 0}, {2, 1, -1}, {-1, -1, 1}, {1, 1, 0}, {1, -1, -1},
}

// superOffer is under who gave a super reaction, for an account that
// cannot give one.
func superOffer() ggui.Widget {
	return widget.Column(
		widget.Box(widget.EmptyBox()).Height(1).Fill(theme.Border),
		widget.Padding(widget.Text("Want to start the hype train? Get Nitro to add a Super Reaction.").Style(line18).Weight(ggui.WeightRegular), 8, 0),
		widget.Box(ui.ButtonWith(widget.Center(widget.Row(
			lucide.Gem.Icon().Size(20).Color(color.Black),
			widget.Text("Unlock with Nitro").Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).Color(color.Black).NoWrap(),
		).Gap(4).Align(widget.AlignCenter)), func(ggui.UI) { _ = platform.OpenURL(nitroPage) }).
			Variant(bareRow).Pad(0).Radius(8).Name("Unlock with Nitro")).Height(40).Radius(8).Fill(color.White),
	).Stretch()
}

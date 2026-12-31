package app

import (
	"embed"
	"image/color"
	"math"
	"sync"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

//go:embed fonts/*.ttf
var nameFontFiles embed.FS

// nameFontNames are Discord's fonts for a display name, by their numbers.
// Two are not free to ship and have the nearest that is in their place:
// Neo-Castel (7) and Hexagon (17). The numbers Discord has given up (1,
// 2, 5 and 9) are written in the client's own font, as there.
var nameFontNames = map[int]string{
	3: "cherrybomb", 4: "chicle", 6: "museomoderno", 7: "grenzegotisch", 8: "pixelify", 10: "sinistre", 12: "zillaslab",
	13: "playpensans", 14: "orbitron", 15: "newrocker", 16: "kalam", 17: "squadaone",
}

// nameTracking is the room Discord puts between the letters of a font, as
// a part of its size. The two that stand in for another have what brings
// a name to about the width it has there.
var nameTracking = map[int]float64{3: .04, 6: .01, 7: .06, 8: .02, 10: .01, 12: .03, 14: .03, 17: .06}

// nameZero is how wide the "0" of each of Discord's fonts is, as a part of
// its size: the length of a run of Prism's colors is counted in those.
var nameZero = map[int]float64{
	3: .637, 4: .514, 6: .597, 7: .5, 8: .592, 10: .617, 12: .576, 13: .674, 14: .684, 15: .548, 16: .513, 17: .573,
}

// prismCycle is how wide the colors of a Prism name are before they come
// round again: a "0" for each of its letters, and 38 at least.
func prismCycle(name string, font int, size float64) float64 {
	zero, ok := nameZero[font]
	if !ok {
		zero = .589
	}
	return max(float64(len([]rune(name)))*size*zero, 38)
}

var (
	nameFontsMu sync.Mutex
	nameFonts   = map[int]*ggui.Font{}
)

// nameFont is the font of a name style, or nil for the client's own. A
// font is read when first asked for.
func nameFont(id int) *ggui.Font {
	name, ok := nameFontNames[id]
	if !ok {
		return nil
	}
	nameFontsMu.Lock()
	defer nameFontsMu.Unlock()
	if f, ok := nameFonts[id]; ok {
		return f
	}
	var f *ggui.Font
	if data, err := nameFontFiles.ReadFile("fonts/" + name + ".ttf"); err == nil {
		f, _ = ggui.LoadFont(data)
	}
	nameFonts[id] = f
	return f
}

// The effects of a name style, by Discord's numbers.
const (
	nameSolid    = 1
	nameGradient = 2
	nameNeon     = 3
	nameToon     = 4
	namePop      = 5
	nameGlow     = 6
	namePrism    = 7
	nameGummy    = 8
)

// nameType is how large a styled name is written, and on what.
type nameType struct {
	size, line float64
	weight     ggui.FontWeight
	// lines is the most lines it may take, or 0 for as many as it needs.
	lines int
	// light is whether the ground under it is a light one, and ink the
	// color of a name that asks for none, or nil for strongColor.
	light bool
	ink   color.Color
	// moves is whether its effect does, as on a profile and under the
	// pointer.
	moves bool
}

// text is a run of the name in one color.
func (l nameType) text(name string, font int, ink color.Color) *widget.TextWidget {
	t := widget.Text(name).Size(l.size).Weight(l.weight).Color(ink).Tracking(nameTracking[font])
	if l.line > 0 {
		t = t.LineHeight(l.line)
	}
	if f := nameFont(font); f != nil {
		t = t.Font(f)
	}
	if l.lines == 1 {
		return t.NoWrap().Ellipsis()
	}
	if l.lines > 1 {
		return t.MaxLines(l.lines).Ellipsis()
	}
	return t
}

// styledName is a display name as its account styled it: in the style's
// font, with its effect as Discord draws it, moving or at rest.
func styledName(name string, st backend.NameStyle, l nameType) ggui.Widget {
	if l.ink == nil {
		l.ink = strongColor
	}
	if len(st.Colors) == 0 {
		return l.text(name, st.Font, l.ink)
	}
	// Each color is brought to where it can be read on the ground.
	ground, ratio := rgb(0x121214), 3.0
	if l.light {
		ground = rgb(0xffffff)
	}
	switch st.Effect {
	case nameToon:
		ground = rgb(0x333333)
	case nameGradient, nameGlow, namePrism:
		ratio = 2.5
	}
	colors := make([]color.RGBA, len(st.Colors))
	for i, c := range st.Colors {
		colors[i] = legible(rgb(c), ground, ratio)
	}
	main := colors[0]
	white := rgb(0xffffff)
	h, sat, light := hsl(main)
	at := func(l float64) color.RGBA { return fromHSL(h, sat, min(max(l, 0), 1)) }
	switch st.Effect {
	case nameGradient, nameGlow:
		stops := make([]ggui.GradientStop, len(colors))
		for i, c := range colors {
			stops[i] = ggui.GradientStop{Color: c, Offset: .5}
			if len(colors) > 1 {
				stops[i].Offset = .1 + .8*float64(i)/float64(len(colors)-1)
			}
		}
		return &inkedName{TextWidget: l.text(name, st.Font, white), fill: func(dst *ggui.Canvas, r ggui.Rect) {
			// To the corner, as CSS has it: the middle color runs from
			// one of the other two corners to the other.
			dst.FillGradientRect(r, ggui.LinearGradient(math.Atan2(r.Size.W, r.Size.H), stops...))
		}}
	case namePrism:
		// The colors come round to the first, about once in the name.
		text, colors, cycle := l.text(name, st.Font, white), append(colors, main), prismCycle(name, st.Font, l.size)
		if l.moves {
			return rolled(text, colors, cycle)
		}
		fill := runs(colors, cycle)
		return &inkedName{TextWidget: text, fill: func(dst *ggui.Canvas, r ggui.Rect) { fill(dst, r, 0) }}
	case nameNeon:
		text := l.text(name, st.Font, white).
			Outline((1+.04*l.size)/2, fromHSL(h, min(1, sat*1.2), min(.6, light+.1))).
			Shadow(ggui.ShadowStyle{Blur: 4 + .12*l.size, Color: main})
		if l.moves {
			return flickered(text, l.text(name, st.Font, white), fromHSL(h, min(1, sat*1.1+.1), .85))
		}
		return text
	case nameToon:
		// Discord shows the first quarter of a run four times as tall as
		// the name, which it moves through under the pointer.
		text := l.text(name, st.Font, white).Outline((1.6+.04*l.size)/2, at(max(.12, light*.4)))
		if l.moves {
			pale, bright := at(light*1.6), at(light*1.2)
			return swept(text, l.text(name, st.Font, white), ggui.LinearGradient(math.Pi/2,
				ggui.GradientStop{Color: white}, ggui.GradientStop{Color: pale, Offset: .08}, ggui.GradientStop{Color: bright, Offset: .15},
				ggui.GradientStop{Color: main, Offset: .25}, ggui.GradientStop{Color: pale, Offset: .45}, ggui.GradientStop{Color: main, Offset: .55},
				ggui.GradientStop{Color: white, Offset: .75}, ggui.GradientStop{Color: pale, Offset: .83}, ggui.GradientStop{Color: bright, Offset: .9},
				ggui.GradientStop{Color: main, Offset: 1}))
		}
		return text.
			Gradient(ggui.LinearGradient(math.Pi/2,
				ggui.GradientStop{Color: white}, ggui.GradientStop{Color: at(light * 1.6), Offset: .32},
				ggui.GradientStop{Color: at(light * 1.2), Offset: .6}, ggui.GradientStop{Color: main, Offset: 1}))
	case namePop:
		// What lies behind is the letters with their outline, lower.
		line := (1.2 + .04*l.size) / 2
		text := l.text(name, st.Font, white).Outline(line, at(light*.2))
		if l.moves {
			// Only the shadow is painted of what stays: its letters have
			// no ink.
			behind := l.text(name, st.Font, color.Transparent).Shadow(ggui.ShadowStyle{Offset: ggui.Pt(0, .08*l.size), Spread: line, Color: main})
			return hopped(text, behind, l.size)
		}
		return text.
			Shadow(ggui.ShadowStyle{Offset: ggui.Pt(0, .08*l.size), Spread: line, Color: main})
	case nameGummy:
		spans := make([]widget.TextSpan, 0, len(name))
		var letters []*widget.TextWidget
		n := 0
		for _, r := range name {
			sp, ink := widget.Span(string(r)), main
			if r != ' ' {
				ink = colors[n%len(colors)]
				sp = sp.Color(ink)
				n++
			}
			letters = append(letters, l.text(string(r), st.Font, ink))
			spans = append(spans, sp)
		}
		t := widget.RichText(spans...).Style(ggui.TextStyle{
			Size: l.size, LineHeight: l.line, Weight: l.weight, Font: nameFont(st.Font), Tracking: nameTracking[st.Font],
		})
		switch {
		case l.lines == 1:
			t = t.NoWrap().Ellipsis()
		case l.lines > 1:
			t = t.MaxLines(l.lines).Ellipsis()
		}
		if l.moves {
			return &squished{RichTextWidget: t, letters: letters}
		}
		return t
	}
	return l.text(name, st.Font, main)
}

// runs fills with the colors from left to right, over and over, once in
// every cycle, moved to the right by what it is given.
func runs(colors []color.RGBA, cycle float64) func(*ggui.Canvas, ggui.Rect, float64) {
	stops := make([]color.Color, len(colors))
	for i, c := range colors {
		stops[i] = c
	}
	g := ggui.LinearGradient(0, ggui.Stops(stops...)...)
	return func(dst *ggui.Canvas, r ggui.Rect, by float64) {
		by = math.Mod(by, cycle)
		if by > 0 {
			by -= cycle
		}
		for x := by; x < r.Size.W; x += cycle {
			dst.FillGradientRect(ggui.Rct(ggui.Pt(r.Origin.X+x, r.Origin.Y), ggui.Size{W: cycle, H: r.Size.H}), g)
		}
	}
}

// inkedName is a name filled with what depends on how large it is, which
// a Gradient of its text cannot: one that runs to a corner, or one that
// comes round again every so far. Only the text is laid out, read and
// pointed at.
type inkedName struct {
	*widget.TextWidget
	// fill paints what shows through the letters.
	fill func(dst *ggui.Canvas, r ggui.Rect)
}

func (n *inkedName) Paint(dst *ggui.Canvas, r ggui.Rect) {
	dst.Mask(r, func(dst *ggui.Canvas) { dst.Paint(n.TextWidget, r) }, func(dst *ggui.Canvas) { n.fill(dst, r) })
}

// legible keeps a color of a name readable on its ground, as Discord does:
// a step at a time lighter on a dark one or darker on a light one, until
// the two are far enough apart.
func legible(c, ground color.RGBA, ratio float64) color.RGBA {
	h, s, l := hsl(c)
	dark := luminance(ground) <= .5
	for range 10 {
		if contrast(c, ground) >= ratio {
			break
		}
		if dark && l < .95 {
			l += .05
		} else if !dark && l > .05 {
			l -= .05
		} else {
			break
		}
		c = fromHSL(h, s, l)
	}
	return c
}

// luminance is how bright a color is, from 0 to 1, as WCAG has it.
func luminance(c color.RGBA) float64 {
	part := func(v uint8) float64 {
		x := float64(v) / 255
		if x <= .03928 {
			return x / 12.92
		}
		return math.Pow((x+.055)/1.055, 2.4)
	}
	return .2126*part(c.R) + .7152*part(c.G) + .0722*part(c.B)
}

// contrast is how far apart two colors are to the eye, from 1 to 21.
func contrast(a, b color.RGBA) float64 {
	x, y := luminance(a), luminance(b)
	return (max(x, y) + .05) / (min(x, y) + .05)
}

// hsl is a color's hue in degrees, its saturation and its lightness.
func hsl(c color.RGBA) (h, s, l float64) {
	r, g, b := float64(c.R)/255, float64(c.G)/255, float64(c.B)/255
	hi, lo := max(r, g, b), min(r, g, b)
	l = (hi + lo) / 2
	d := hi - lo
	if d == 0 {
		return 0, 0, l
	}
	s = d / (1 - math.Abs(2*l-1))
	switch hi {
	case r:
		h = math.Mod((g-b)/d+6, 6)
	case g:
		h = (b-r)/d + 2
	default:
		h = (r-g)/d + 4
	}
	return h * 60, s, l
}

// fromHSL is the color of a hue, a saturation and a lightness.
func fromHSL(h, s, l float64) color.RGBA {
	a := s * min(l, 1-l)
	part := func(n float64) uint8 {
		k := math.Mod(n+h/30, 12)
		return uint8(math.Round(255 * (l - a*max(min(k-3, 9-k, 1), -1))))
	}
	return color.RGBA{part(0), part(8), part(4), 0xff}
}

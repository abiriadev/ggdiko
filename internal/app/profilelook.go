package app

import (
	"image/color"
	"math"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// profileLook is how a profile with a theme of its own is drawn: Discord
// lays the profile's two colors down its card and one between them behind
// it, veils both, and writes on them in dark or in light as the first
// color asks. The numbers are of its stylesheets and its script.
type profileLook struct {
	themed bool
	// ground are the colors down the first of the profile's window, and
	// card those down its card from the foot of the banner.
	ground, card [2]color.RGBA
	// frame are the two colors themselves, as the thin frame around the
	// small card has them.
	frame [2]color.RGBA
	look  *theme.Theme
	// high is the ground of what is raised over the card.
	high color.RGBA
	// band are the colors of what is across the top of a private profile.
	band [2]color.RGBA
	// light is whether the profile is written in dark on a light ground.
	light bool
}

// groundTall is how far down the window its ground still changes.
const groundTall = 300

// profileLook is the look of a profile: the client's own for one without
// a theme.
func (m *Model) profileLook(p backend.Profile) profileLook {
	if p.Theme[0] == 0 {
		var light bool
		ggui.RunAction(func(u ggui.UI) { light = u.Peek(m.ThemeMode) == ThemeLight })
		return profileLook{light: light}
	}
	scale := 1.0
	ggui.RunAction(func(u ggui.UI) { scale = u.Peek(m.TextScale) })
	return themedLook(rgb(p.Theme[0]&0xffffff), rgb(p.Theme[1]&0xffffff), scale)
}

// themedLook is the look a profile's two colors give it.
func themedLook(top, bottom color.RGBA, scale float64) profileLook {
	light := luminance(top) > .5
	over, choice := rgb(0), ThemeDark
	if light {
		over, choice = rgb(0xffffff), ThemeLight
	}
	l := profileLook{themed: true, light: light, frame: [2]color.RGBA{top, bottom}}
	// The veil over the card is six parts in ten. The window's thins from
	// eight parts of it to two.
	l.card = [2]color.RGBA{mixed(top, over, .6), mixed(bottom, over, .6)}
	behind := betweenColors(top, bottom, light)
	for i, share := range [...]float64{.8, .2} {
		c, a := okMix(over, .6, behind, share)
		l.ground[i] = mixed(behind, c, a)
	}
	for i, share := range [...]float64{.65, .6} {
		l.band[i] = premultiplied(okMix(over, .6, top, share))
	}
	white := func(a uint8) color.NRGBA { return color.NRGBA{0xff, 0xff, 0xff, a} }
	ink := func(a uint8) color.NRGBA { return color.NRGBA{A: a} }
	tint := profileTint(top, bottom, light)
	tinted := func(c uint32) color.RGBA {
		out, _ := okMix(rgb(c), 1, tint, .8)
		return out
	}
	strong, label, quiet := tinted(0x28282d), rgb(0x28282d), tinted(0x595a63)
	rest, hover, line := white(0xb8), white(0xeb), uint8(0x33)
	if !light {
		ink, strong, label, quiet = white, tinted(0xfbfbfb), rgb(0xfbfbfb), tinted(0xabacb2)
		rest, hover, line = white(0x14), white(0x29), 0x1f
	}
	l.high = highColor(top, bottom, light)
	press := buttonColor(top)
	t := Theme(choice, scale)
	for token, c := range map[theme.Color]color.Color{
		theme.Bg: l.ground[1], theme.Card: l.card[0], theme.Muted: l.glass(),
		theme.Fg: ink(0xf5), strongColor: strong, subtleColor: ink(0xe0), channelColor: quiet, theme.MutedFg: ink(0xc2),
		theme.Border: thin(0x97979f, line), theme.InputBorder: thin(0x97979f, 2*line),
		theme.Primary: press, theme.PrimaryFg: badgeText, theme.PrimaryHover: mixed(press, over, .1),
		theme.Secondary: rest, theme.Accent: thin(0x97979f, 0x1f),
	} {
		t = t.SetColor(token, c)
	}
	secondary := func(*theme.Theme) ui.ButtonStyle {
		return ui.ButtonStyle{Fill: rest, Hover: hover, Label: label, Border: thin(0x97979f, line)}
	}
	l.look = ui.ButtonOutline.Restyle(ui.ButtonSecondary.Restyle(t, secondary), secondary)
	return l
}

// profileTint is the color a part of which is in what a profile of two
// colors says: as strong a one as there is of the hue of the darker on a
// light ground, and of the lighter on a dark one.
func profileTint(top, bottom color.RGBA, light bool) color.RGBA {
	high, low := top, bottom
	if luminance(low) > luminance(high) {
		high, low = low, high
	}
	from := high
	if h, s, _ := hsl(low); light && s > 0 && h > 0 {
		from = low
	}
	h, _, _ := hsl(from)
	blue := h >= 200 && h <= 300
	switch {
	case light && blue:
		return fromHSL(h, 1, .25)
	case light:
		return fromHSL(h, 1, .15)
	case blue:
		return fromHSL(h, 1, .8)
	}
	return fromHSL(h, 1, .95)
}

// premultiplied is a color that lets what is under it through.
func premultiplied(c color.RGBA, a float64) color.RGBA {
	part := func(v uint8) uint8 { return uint8(float64(v)*a + .5) }
	return color.RGBA{part(c.R), part(c.G), part(c.B), part(0xff)}
}

// privateWords say that a profile is private.
func privateWords() ggui.Widget {
	return widget.Center(widget.Row(
		glyph("lock", 16).Color(theme.Fg), widget.Text("Private Profile").Size(14).Weight(ggui.WeightSemibold).NoWrap(),
	).Gap(4).Align(widget.AlignCenter))
}

// privateBand is across the top of the window of a private profile.
func (l profileLook) privateBand() ggui.Widget {
	box := widget.Box(privateWords()).Height(48)
	if !l.themed {
		return box.Fill(theme.Popover)
	}
	return l.under(box, l.band, 0, 0)
}

// glass is the ground of a card within the profile.
func (l profileLook) glass() color.Color {
	if !l.themed {
		return overlayFill
	}
	return boardGround(l.light)
}

// edge is the line around such a card.
func (l profileLook) edge() color.Color { return boardEdge(l.light) }

// raised is the ground of what stands out of the profile, which nothing
// shows through.
func (l profileLook) raised() color.Color {
	if l.themed {
		return l.high
	}
	return theme.Card
}

// over puts a widget under the profile's look.
func (l profileLook) over(w ggui.Widget) ggui.Widget {
	if !l.themed {
		return w
	}
	return theme.With(l.look, w)
}

// under lays two of the look's colors under a widget: the first of them
// down to from, and then on its way to the second at to, or at the foot of
// the widget for a to of 0. A profile without a theme has nothing laid.
func (l profileLook) under(w ggui.Widget, c [2]color.RGBA, from, to float64) ggui.Widget {
	if !l.themed {
		return w
	}
	return widget.Stack(w).Under(&shade{BoxWidget: widget.EmptyBox(), colors: c, from: from, to: to})
}

// shade is a ground of two colors that change over a length, however tall
// it is.
type shade struct {
	*widget.BoxWidget
	colors   [2]color.RGBA
	from, to float64
}

func (s *shade) Paint(dst *ggui.Canvas, r ggui.Rect) {
	tall := max(r.Size.H, 1)
	to := s.to
	if to == 0 {
		to = tall
	}
	foot := s.colors[1]
	if to > tall { // it ends before the second color is reached
		foot, to = mixed(s.colors[0], foot, max(tall-s.from, 0)/(to-s.from)), tall
	}
	dst.FillGradientRect(r, ggui.LinearGradient(math.Pi/2,
		ggui.GradientStop{Color: s.colors[0], Offset: min(s.from/tall, 1)},
		ggui.GradientStop{Color: foot, Offset: to / tall}))
}

// The banner behind a themed profile's window: how far down it fades out,
// and how wide it is for its height.
const (
	backdropTall = 280
	backdropWide = 962.0 / 385
)

// backdrop is the banner again behind the whole of a themed profile, faint
// and fading out downward.
func (l profileLook) backdrop(url string) ggui.Widget {
	strength := .3
	if l.light {
		strength = .4
	}
	pic := widget.AsyncImage(url).Loader(loadImage).Fit(ggui.FitCover).Alt("")
	return &fading{BoxWidget: widget.EmptyBox(), picture: widget.Opacity(pic, strength)}
}

type fading struct {
	*widget.BoxWidget
	picture ggui.Widget
}

func (f *fading) Layout(c ggui.Constraints, env ggui.Env) ggui.Size {
	size := f.BoxWidget.Layout(c, env)
	ggui.MeasureWidget(f.picture, ggui.Tight(ggui.Size{W: size.W, H: size.W / backdropWide}), env)
	return size
}

func (f *fading) Paint(dst *ggui.Canvas, r ggui.Rect) {
	shown := ggui.Rct(r.Origin, ggui.Size{W: r.Size.W, H: backdropTall})
	dst.Mask(shown, func(dst *ggui.Canvas) {
		dst.FillGradientRect(shown, ggui.LinearGradient(math.Pi/2, ggui.Stops(color.Black, color.Transparent)...))
	}, func(dst *ggui.Canvas) {
		dst.Paint(f.picture, ggui.Rct(r.Origin, ggui.Size{W: r.Size.W, H: r.Size.W / backdropWide}))
	})
}

// betweenColors is the color behind a themed profile: halfway from one of
// its colors to the other, and pale on a light profile or nearly black on
// a dark one.
func betweenColors(a, b color.RGBA, light bool) color.RGBA {
	x, y := toLab(a), toLab(b)
	for i := range x {
		x[i] = (x[i] + y[i]) / 2
	}
	h, s, l := hsl(fromLab(x))
	l = math.Round(l*100) / 100
	if light {
		return fromHSL(h, s, min(max(l, .8), 1))
	}
	return fromHSL(h, s, min(l, .1))
}

// highColor is the client's ground of what is raised, with a third of the
// lighter color of a light profile in it, or of the darker of a dark one,
// at its most colorful.
func highColor(a, b color.RGBA, light bool) color.RGBA {
	if luminance(a) < luminance(b) == light {
		a = b
	}
	h, _, _ := hsl(a)
	ground, tint := looks[ThemeDark].floating, fromHSL(h, 1, .05)
	if light {
		ground, tint = looks[ThemeLight].floating, fromHSL(h, 1, .9)
	}
	return mixed(ground, tint, .35)
}

// buttonColor is the first color of a profile darkened, or brightened,
// until white words on it can be read.
func buttonColor(c color.RGBA) color.RGBA {
	const least, most, step = 7, 10, 18
	lab, white := toLab(c), rgb(0xffffff)
	for range 100 {
		switch far := contrast(white, fromLab(lab)); {
		case far < least:
			lab[0] -= step
		case far > most:
			lab[0] += step
		default:
			return fromLab(lab)
		}
	}
	return fromLab(lab)
}

// toLinear and fromLinear go between a part of a color as it is written,
// of 255, and the light it stands for.
func toLinear(v uint8) float64 {
	x := float64(v) / 255
	if x <= .04045 {
		return x / 12.92
	}
	return math.Pow((x+.055)/1.055, 2.4)
}

func fromLinear(x float64) uint8 {
	if x <= .0031308 {
		x *= 12.92
	} else {
		x = 1.055*math.Pow(x, 1/2.4) - .055
	}
	return uint8(min(max(x, 0), 1)*255 + .5)
}

// labWhite is white in XYZ, as the web client's script has it.
var labWhite = [3]float64{.950470, 1, 1.088830}

// toLab and fromLab go between a color and CIE Lab, which the web client
// mixes the colors of profiles in.
func toLab(c color.RGBA) [3]float64 {
	r, g, b := toLinear(c.R), toLinear(c.G), toLinear(c.B)
	part := func(v float64) float64 {
		if v > .008856452 {
			return math.Cbrt(v)
		}
		return v/.12841855 + 4.0/29
	}
	x := part((.4124564*r + .3575761*g + .1804375*b) / labWhite[0])
	y := part((.2126729*r + .7151522*g + .0721750*b) / labWhite[1])
	z := part((.0193339*r + .1191920*g + .9503041*b) / labWhite[2])
	return [3]float64{116*y - 16, 500 * (x - y), 200 * (y - z)}
}

func fromLab(lab [3]float64) color.RGBA {
	part := func(v float64) float64 {
		if v > .206896552 {
			return v * v * v
		}
		return .12841855 * (v - 4.0/29)
	}
	at := (lab[0] + 16) / 116
	x, y, z := labWhite[0]*part(at+lab[1]/500), labWhite[1]*part(at), labWhite[2]*part(at-lab[2]/200)
	return color.RGBA{
		fromLinear(3.2404542*x - 1.5371385*y - .4985314*z),
		fromLinear(-.9692660*x + 1.8760108*y + .0415560*z),
		fromLinear(.0556434*x - .2040259*y + 1.0572252*z), 0xff,
	}
}

// okMix mixes share of a color of some strength into a solid one as
// stylesheets do in Oklab, and tells the strength of what comes out.
func okMix(a color.RGBA, strength float64, b color.RGBA, share float64) (color.RGBA, float64) {
	out := share*strength + 1 - share
	by := share * strength / out
	x, y := toOK(a), toOK(b)
	for i := range x {
		x[i] = x[i]*by + y[i]*(1-by)
	}
	return fromOK(x), out
}

// toOK and fromOK go between a color and Oklab.
func toOK(c color.RGBA) [3]float64 {
	r, g, b := toLinear(c.R), toLinear(c.G), toLinear(c.B)
	l := math.Cbrt(.4122214708*r + .5363325363*g + .0514459929*b)
	m := math.Cbrt(.2119034982*r + .6806995451*g + .1073969566*b)
	s := math.Cbrt(.0883024619*r + .2817188376*g + .6299787005*b)
	return [3]float64{
		.2104542553*l + .7936177850*m - .0040720468*s,
		1.9779984951*l - 2.4285922050*m + .4505937099*s,
		.0259040371*l + .7827717662*m - .8086757660*s,
	}
}

func fromOK(c [3]float64) color.RGBA {
	cube := func(v float64) float64 { return v * v * v }
	l := cube(c[0] + .3963377774*c[1] + .2158037573*c[2])
	m := cube(c[0] - .1055613458*c[1] - .0638541728*c[2])
	s := cube(c[0] - .0894841775*c[1] - 1.2914855480*c[2])
	return color.RGBA{
		fromLinear(4.0767416621*l - 3.3077115913*m + .2309699292*s),
		fromLinear(-1.2684380046*l + 2.6097574011*m - .3413193965*s),
		fromLinear(-.0041960863*l - .7034186147*m + 1.7076147010*s), 0xff,
	}
}

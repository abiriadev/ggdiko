package app

import (
	"context"
	"image/color"
	"math"
	"strconv"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// gradientStops are the colors a name runs through: one for a plain
// role, two for a gradient, and three for a holographic one, which comes
// back to its first.
func gradientStops(first, second, third uint32) []color.RGBA {
	of := func(c uint32) color.RGBA { return color.RGBA{uint8(c >> 16), uint8(c >> 8), uint8(c), 0xff} }
	switch {
	case second == 0:
		return []color.RGBA{of(first)}
	case third == 0:
		return []color.RGBA{of(first), of(second)}
	}
	return []color.RGBA{of(first), of(second), of(third)}
}

// gradientName fills a name with the colors of a gradient role, which run
// from left to right and back to the first in every hundred units, as
// Discord has them, and a little darker on a light ground.
func gradientName(text *widget.TextWidget, first, second, third uint32) ggui.Widget {
	stops := gradientStops(first, second, third)
	stops = append(stops, stops[0])
	dark := make([]color.RGBA, len(stops))
	for i, c := range stops {
		dark[i] = mixed(c, rgb(0), .15)
	}
	const cycle = 100
	onDark, onLight := runs(stops, cycle), runs(dark, cycle)
	return &inkedName{TextWidget: text, fill: func(dst *ggui.Canvas, r ggui.Rect) {
		if lightGround(dst.Env()) {
			onLight(dst, r)
			return
		}
		onDark(dst, r)
	}}
}

// lightGround is whether the client is drawn in dark on a light ground.
func lightGround(env ggui.Env) bool {
	r, g, b, _ := ggui.ResolveColor(strongColor, env).RGBA()
	return luminance(color.RGBA{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8), 0xff}) < .5
}

// nameLabel is an account's name in the font it chose and the color of
// its role, or the colors of a gradient one. plain leaves those out.
func nameLabel(u backend.User, size float64, weight ggui.FontWeight, ellipsis, plain bool) ggui.Widget {
	ink := nameInk(u)
	if plain {
		ink = strongColor
	}
	text := widget.Text(u.Name).Size(size).Weight(weight).Color(ink).NoWrap()
	if font := nameFont(u.NameFont); font != nil {
		text = text.Font(font).Tracking(nameTracking[u.NameFont])
	}
	if ellipsis {
		text = text.Ellipsis()
	}
	if u.Color2 != 0 && !plain {
		return gradientName(text, u.Color, u.Color2, u.Color3)
	}
	return text
}

// roleNamed is the name of an account as the client's shape has role
// colors shown: in the name, as a dot beside it, or not at all.
func roleNamed(m *Model, u backend.User, size float64, weight ggui.FontWeight, ellipsis bool) ggui.Widget {
	plain := m.shape.PlainNames || u.Color == 0
	label := nameLabel(u, size, weight, ellipsis, plain)
	if !m.shape.PlainNames || !m.shape.RoleDots || u.Color == 0 {
		return label
	}
	dot := widget.EmptyBox().Size(10, 10).Radius(5).Fill(nameInk(u))
	if ellipsis {
		label = widget.Flexible(label)
	}
	return widget.Row(dot, label).Gap(6).Align(widget.AlignCenter)
}

// decorationScale is how much wider than the avatar its frame is, as
// Discord draws it.
const decorationScale = 1.2

// adorned puts the frame an account wears around its picture. The frame
// reaches past the picture without taking room.
func adorned(pic ggui.Widget, u backend.User, size float64) ggui.Widget {
	if u.Decoration == "" {
		return pic
	}
	// The frame is laid out on the picture and painted larger about its
	// middle: a Stack's layer cannot be given room past the stack.
	frame := widget.AsyncImage(u.Decoration).Loader(loadImage).Size(size, size).Fit(ggui.FitContain).Alt("Avatar decoration")
	return widget.Stack(pic).Over(widget.Transform(frame).Scale(decorationScale))
}

// face is an account's picture with the frame it wears.
func face(u backend.User, size float64) ggui.Widget {
	return adorned(picture(u.AvatarURL, u.Name, size, size/2), u, size)
}

// rowPlated is a row over a nameplate: the pointer over it lightens the
// plate, and does not hide it.
var rowPlated = ui.NewVariant("row-plated", func(*theme.Theme) ui.ButtonStyle {
	return ui.ButtonStyle{Hover: color.NRGBA{0xff, 0xff, 0xff, 0x14}, Label: channelColor, HoverLabel: strongColor}
})

// platedRow is the look of a row of an account: one that wears a
// nameplate lets it show through.
func platedRow(u backend.User) *ui.ButtonVariant {
	if u.Nameplate == "" {
		return rowQuiet
	}
	return rowPlated
}

// plateShape is how a nameplate lies under what wears it: its height, how
// strong its picture and its color at either end are, and how round its
// corners. In a list the plate gives way to the words on it.
type plateShape struct {
	height, picture, radius float64
	// left is where the words begin, or 0 for a plate that does not mind
	// them.
	left float64
	// ground is how strong the plate's color is at the left, at a fifth,
	// in the middle and at the right.
	ground [4]float64
}

// listPlate is a plate under a row of a list whose words begin at left.
func listPlate(height, left float64) plateShape {
	return plateShape{height: height, picture: .6, radius: 8, left: left, ground: [4]float64{0, .08, .08, .2}}
}

// accountPlate is the plate under the account's own bar.
var accountPlate = plateShape{height: 56, picture: .4, ground: [4]float64{.1, .16, .25, .4}}

// plateWide is how wide the picture of a nameplate is for its height.
const plateWide = 16.0 / 3

// nameplated puts the picture an account wears behind its name under a
// row. words is what the row says, which the picture fades under.
func nameplated(row ggui.Widget, u backend.User, words ggui.Widget, shape plateShape) ggui.Widget {
	if u.Nameplate == "" {
		return row
	}
	pic := widget.AsyncImage(u.Nameplate).Loader(loadImage).Size(shape.height*plateWide, shape.height).Fit(ggui.FitCover).Alt("Nameplate")
	return &onPlate{
		BoxWidget: widget.Box(row), shape: shape, words: words, color: u.PlateColor,
		picture: widget.Opacity(pic, shape.picture),
	}
}

// onPlate is a row with a nameplate under it.
type onPlate struct {
	*widget.BoxWidget
	shape          plateShape
	color          [2]uint32
	picture, words ggui.Widget
	pictured       ggui.Size
	// end is how far the words reach into the row.
	end float64
}

func (p *onPlate) Layout(c ggui.Constraints, env ggui.Env) ggui.Size {
	if p.words != nil {
		// The words as wide as they are, before the row lays them out in
		// the room there is.
		p.end = p.shape.left + ggui.MeasureWidget(p.words, ggui.Loose(ggui.Size{W: max(c.MaxW-p.shape.left, 0), H: c.MaxH}), env).W
	}
	size := p.BoxWidget.Layout(c, env)
	p.pictured = ggui.MeasureWidget(p.picture, ggui.Loose(ggui.Size{W: p.shape.height * plateWide, H: p.shape.height}), env)
	return size
}

func (p *onPlate) Paint(dst *ggui.Canvas, r ggui.Rect) {
	ink := rgb(p.color[0])
	if lightGround(dst.Env()) {
		ink = rgb(p.color[1])
	}
	stops := make([]ggui.GradientStop, len(p.shape.ground))
	for i, at := range [...]float64{0, .2, .5, 1} {
		stops[i] = ggui.GradientStop{Color: color.NRGBA{ink.R, ink.G, ink.B, uint8(p.shape.ground[i]*255 + .5)}, Offset: at}
	}
	dst.FillGradientRoundRect(r, p.shape.radius, ggui.LinearGradient(0, stops...))
	at := ggui.Rct(ggui.Pt(r.Origin.X+r.Size.W-p.pictured.W, r.Origin.Y+(r.Size.H-p.pictured.H)/2), p.pictured)
	dst.ClipRoundRect(r, p.shape.radius, func(dst *ggui.Canvas) {
		if p.words == nil {
			dst.Paint(p.picture, at)
			return
		}
		const veil = 50
		start := (p.end + 2) / r.Size.W
		clear, faint := color.Black, color.NRGBA{A: 0x4d}
		dst.Mask(r, func(dst *ggui.Canvas) {
			dst.FillGradientRect(r, ggui.LinearGradient(0, ggui.GradientStop{Color: faint, Offset: min(start, 1)}, ggui.GradientStop{Color: clear, Offset: start + veil/r.Size.W}))
		}, func(dst *ggui.Canvas) { dst.Paint(p.picture, at) })
	})
	dst.Paint(p.BoxWidget, r)
}

// doingLine is what an account is doing as a line under its name: an icon
// and what it plays or hears, a count of what it does besides, and what it
// says of itself. With words of its own the icon stands alone. To be in
// voice, where talks is set, is one more thing it does, and is told by
// itself only where it does nothing else.
func doingLine(d backend.Doing, icons, talks bool) ggui.Widget {
	text := func(s string) *widget.TextWidget {
		return widget.Text(s).Size(12).LineHeight(16.0 / 12).Weight(ggui.WeightMedium).Color(theme.MutedFg).NoWrap().Ellipsis()
	}
	var parts []ggui.Widget
	if talks {
		d.More++
	}
	if d.Kind == backend.DoingNothing && talks {
		parts = append(parts, voiceMark(12))
		if d.Says == "" {
			parts = append(parts, text(inVoice).Color(channelColor))
		}
	}
	if d.Kind != backend.DoingNothing {
		if icon := map[backend.DoingKind]string{backend.DoingPlay: "playing", backend.DoingListen: "music", backend.DoingWatch: "watching"}[d.Kind]; icons && icon != "" {
			parts = append(parts, ui.Tooltip(widget.SVGFrom(art(icon)).Size(12, 12).Color(doingColor), d.Hint))
		}
		if d.Says == "" || !icons {
			parts = append(parts, widget.Flexible(text(d.Name)))
		}
		if d.More > 0 {
			more := text("+" + strconv.Itoa(d.More))
			if d.Says != "" {
				more = more.Color(doingColor)
			}
			parts = append(parts, more)
		}
	}
	if own := d.Emoji.Name != "" || d.Says != ""; own {
		if len(parts) > 0 {
			parts = append(parts, widget.Text("\u2022").Size(12).LineHeight(16.0/12))
		}
		if d.Emoji.Name != "" {
			parts = append(parts, widget.Box(ownEmoji(d.Emoji, 14)).Size(14, 14))
		}
		if d.Says != "" {
			parts = append(parts, widget.Flexible(text(d.Says)))
		}
	}
	if len(parts) == 0 {
		return nil
	}
	return widget.Box(widget.Row(parts...).Gap(4).Align(widget.AlignCenter)).Height(16)
}

// ownEmoji is the picture of the emoji in an account's status.
func ownEmoji(e backend.Emoji, size float64) ggui.Widget {
	if !e.ID.Valid() {
		return glyphPicture(e.Name, size)
	}
	return widget.AsyncImage(emojiURL(e.ID, e.Animated)).Loader(loadImage).Size(size, size).Fit(ggui.FitContain).Alt(e.Name)
}

// roleName is a role's name as its members' names are written: in its
// colors, if it is a gradient role.
func roleName(r backend.Role) ggui.Widget {
	name := widget.Text(r.Name).NoWrap().Ellipsis()
	if r.Color2 == 0 {
		return name
	}
	return gradientName(name, r.Color, r.Color2, r.Color3)
}

// profileLook is how a profile with a theme of its own is drawn: Discord
// lays the profile's two colors down the whole of it, and writes on them
// in dark or in light as the colors ask.
type profileLook struct {
	themed bool
	// ground are the colors down the window of the profile, and card
	// those down its card.
	ground, card [2]color.RGBA
	// frame are the two colors themselves, as the thin frame around the
	// small card has them.
	frame [2]color.RGBA
	look  *theme.Theme
	// light is whether the profile is written in dark on a light ground.
	light bool
}

// mixed is a on its way to b: by 0 it is a, by 1 it is b.
func mixed(a, b color.RGBA, by float64) color.RGBA {
	part := func(x, y uint8) uint8 { return uint8(float64(x) + (float64(y)-float64(x))*by + 0.5) }
	return color.RGBA{part(a.R, b.R), part(a.G, b.G), part(a.B, b.B), 0xff}
}

// vivid is the hue of c at a lightness of its own choosing, with enough
// color left to be told from gray: what a themed profile's button wears.
func vivid(c color.RGBA, light float64) color.RGBA {
	r, g, b := float64(c.R)/255, float64(c.G)/255, float64(c.B)/255
	hi, lo := max(r, g, b), min(r, g, b)
	var h float64
	switch d := hi - lo; {
	case d == 0:
	case hi == r:
		h = math.Mod((g-b)/d, 6)
	case hi == g:
		h = (b-r)/d + 2
	default:
		h = (r-g)/d + 4
	}
	sat := 0.0
	if hi != lo {
		sat = max((hi-lo)/(1-math.Abs(hi+lo-1)), 0.45)
	}
	chroma := (1 - math.Abs(2*light-1)) * sat
	x, base := chroma*(1-math.Abs(math.Mod(h+6, 2)-1)), light-chroma/2
	var out [3]float64
	switch int(math.Mod(h+6, 6)) {
	case 0:
		out = [3]float64{chroma, x, 0}
	case 1:
		out = [3]float64{x, chroma, 0}
	case 2:
		out = [3]float64{0, chroma, x}
	case 3:
		out = [3]float64{0, x, chroma}
	case 4:
		out = [3]float64{x, 0, chroma}
	default:
		out = [3]float64{chroma, 0, x}
	}
	part := func(v float64) uint8 { return uint8(min(max(v+base, 0), 1)*255 + 0.5) }
	return color.RGBA{part(out[0]), part(out[1]), part(out[2]), 0xff}
}

// profileLook is the look of a profile: the client's own for one without
// a theme.
func (m *Model) profileLook(p backend.Profile) profileLook {
	if p.Theme[0] == 0 {
		var light bool
		ggui.RunAction(func(u ggui.UI) { light = u.Peek(m.ThemeMode) == ThemeLight })
		return profileLook{light: light}
	}
	top, bottom := rgb(p.Theme[0]&0xffffff), rgb(p.Theme[1]&0xffffff)
	scale := 1.0
	ggui.RunAction(func(u ggui.UI) { scale = u.Peek(m.TextScale) })
	white, black := rgb(0xffffff), rgb(0)
	// Discord writes in dark on a first color of more than half its
	// brightness, and veils the colors with white by six parts in ten, or
	// with black on a darker one.
	bright := (0.2126*float64(top.R)+0.7152*float64(top.G)+0.0722*float64(top.B))/255 > 0.5
	l := profileLook{themed: true, frame: [2]color.RGBA{top, bottom}, light: bright}
	var field, border, button color.RGBA
	choice := ThemeDark
	if bright {
		choice = ThemeLight
		// Behind the card Discord lays the two colors as one, under a pale
		// veil that thins downward: as measured, nearly white at the top.
		between := mixed(top, bottom, 0.5)
		l.ground = [2]color.RGBA{mixed(between, white, 0.8), mixed(between, white, 0.45)}
		l.card = [2]color.RGBA{mixed(top, white, 0.6), mixed(bottom, white, 0.6)}
		mid := mixed(l.card[0], l.card[1], 0.5)
		field, border, button = mixed(mid, white, 0.55), mixed(mid, black, 0.1), vivid(top, 0.3)
	} else {
		// On a dark profile the veil is nearly black.
		between := mixed(top, bottom, 0.5)
		l.ground = [2]color.RGBA{mixed(between, black, 0.88), mixed(between, black, 0.93)}
		l.card = [2]color.RGBA{mixed(top, black, 0.6), mixed(bottom, black, 0.6)}
		mid := mixed(l.card[0], l.card[1], 0.5)
		field, border, button = mixed(mid, black, 0.35), mixed(mid, white, 0.12), vivid(top, 0.32)
	}
	t := Theme(choice, scale)
	for token, c := range map[theme.Color]color.RGBA{
		theme.Bg: mixed(l.ground[0], l.ground[1], 0.5), theme.Card: l.card[0], theme.Muted: field, theme.Secondary: field,
		theme.Border: border, theme.InputBorder: border, theme.Primary: button, theme.PrimaryHover: mixed(button, black, 0.15),
		theme.Accent: mixed(field, black, 0.08),
	} {
		t = t.SetColor(token, c)
	}
	l.look = t
	return l
}

// over puts a widget under the profile's look.
func (l profileLook) over(w ggui.Widget) ggui.Widget {
	if !l.themed {
		return w
	}
	return theme.With(l.look, w)
}

// down is two of the look's colors from top to bottom, or no gradient
// for a profile without a theme.
func (l profileLook) down(c [2]color.RGBA) ggui.Gradient {
	if !l.themed {
		return ggui.Gradient{}
	}
	return ggui.LinearGradient(math.Pi/2, ggui.Stops(c[0], c[1])...)
}

// tagCard is what opens at a tap on a server tag: Discord's small card of
// the server whose tag it is.
func tagCard(m *Model, guild backend.ID, tag, badge string, shut ggui.Action) ggui.Widget {
	const width = 300
	state := ggui.State(loaded[backend.Discovered]{loading: true}).WithEqual(func(a, b loaded[backend.Discovered]) bool { return false })
	var got backend.Discovered
	m.attempt(func(ctx context.Context, s backend.Session) (err error) {
		got, err = s.GuildCard(ctx, guild)
		return err
	}, func(u ggui.UI, err error) {
		next := loaded[backend.Discovered]{got: got}
		if err != nil {
			next.err = "This server does not show itself."
		}
		u.Set(state, next)
	})
	return ggui.View(state, func(st loaded[backend.Discovered]) ggui.Widget {
		d := st.got
		// What is known before Discord answers: the tag, and the server
		// if the account is in it.
		if g := m.guildNow(guild); g.ID.Valid() && d.Name == "" {
			d.Name, d.IconURL = g.Name, g.IconURL
		}
		head := widget.Row(
			picture(d.IconURL, cmpOr(d.Name, tag), 48, 14),
			widget.Expanded(widget.Column(
				widget.Text(cmpOr(d.Name, "Server")).Size(16).Weight(ggui.WeightSemibold).Color(strongColor).NoWrap().Ellipsis(),
				widget.Row(tagChip(nil, tag, badge, 0), ui.Caption("Server Tag")).Gap(6).Align(widget.AlignCenter),
			).Gap(4).Stretch()),
		).Gap(12).Align(widget.AlignCenter)
		parts := []ggui.Widget{head}
		switch {
		case st.loading:
			parts = append(parts, widget.Row(ui.Spinner().Size(14).Name("Loading server"), ui.Caption("Loading...")).Gap(8))
		case st.err != "":
			parts = append(parts, ui.Caption(st.err))
		default:
			dot := func(c color.Color) ggui.Widget { return widget.EmptyBox().Size(8, 8).Radius(4).Fill(c) }
			parts = append(parts, widget.Row(
				dot(statusOnline), ui.Caption(grouped(d.Online)+" Online").NoWrap(),
				widget.EmptyBox().Width(6),
				dot(theme.MutedFg), ui.Caption(countOf(d.Members, "Member")).NoWrap(),
			).Gap(4).Align(widget.AlignCenter))
			if d.Description != "" {
				parts = append(parts, widget.Text(d.Description).Size(14).MaxLines(6))
			}
			parts = append(parts, widget.Row(
				lucide.CalendarDays.Icon().Size(14).Color(theme.MutedFg),
				ui.Caption("Est. "+guild.Time().Local().Format("Jan 2006")),
			).Gap(6).Align(widget.AlignCenter))
		}
		if m.guildNow(guild).ID.Valid() {
			parts = append(parts, ui.Button("Go to Server", func(u ggui.UI) {
				shut(u)
				m.port.Post(func(u ggui.UI) { m.SelectGuild(u, guild) })
			}).Secondary().Name("Go to Server"))
		}
		var body ggui.Widget = widget.Padding(widget.Column(parts...).Gap(12).Stretch(), 16)
		if d.BannerURL != "" {
			body = widget.Column(
				widget.AsyncImage(d.BannerURL).Loader(loadImage).Height(96).Fit(ggui.FitCover).Alt("Server banner"),
				body,
			).Stretch()
		}
		return widget.Box(body).Width(width).Radius(8).Clip().Fill(theme.Card).Border(1, theme.Border)
	})
}

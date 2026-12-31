package app

import (
	"context"
	"image/color"
	"math"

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

// along is the color at t, from 0 to 1, of a run through stops.
func along(stops []color.RGBA, t float64) color.RGBA {
	if len(stops) == 1 || t <= 0 {
		return stops[0]
	}
	if t >= 1 {
		return stops[len(stops)-1]
	}
	at := t * float64(len(stops)-1)
	i := int(at)
	f := at - float64(i)
	a, b := stops[i], stops[i+1]
	mix := func(x, y uint8) uint8 { return uint8(float64(x)*(1-f) + float64(y)*f + 0.5) }
	return color.RGBA{mix(a.R, b.R), mix(a.G, b.G), mix(a.B, b.B), 0xff}
}

// gradientName writes a name in the colors of a gradient role: letter by
// letter, from the first color to the last.
func gradientName(name string, first, second, third uint32) *widget.RichTextWidget {
	stops := gradientStops(first, second, third)
	letters := []rune(name)
	spans := make([]widget.TextSpan, len(letters))
	for i, r := range letters {
		t := 0.0
		if len(letters) > 1 {
			t = float64(i) / float64(len(letters)-1)
		}
		spans[i] = widget.Span(string(r)).Color(along(stops, t))
	}
	return widget.RichText(spans...)
}

// nameLabel is an account's name in the color of its role: one color, or
// for a gradient role each letter in its own. plain leaves the colors
// out.
func nameLabel(u backend.User, size float64, weight ggui.FontWeight, ellipsis, plain bool) ggui.Widget {
	// The font the account chose for its name, where the app has it.
	font := nameFont(u.NameFont)
	if u.Color2 != 0 && !plain {
		rich := gradientName(u.Name, u.Color, u.Color2, u.Color3).Size(size).Weight(weight).NoWrap()
		if font != nil {
			rich = rich.Font(font)
		}
		if ellipsis {
			rich = rich.Ellipsis()
		}
		return rich
	}
	ink := nameInk(u)
	if plain {
		ink = strongColor
	}
	text := widget.Text(u.Name).Size(size).Weight(weight).Color(ink).NoWrap()
	if font != nil {
		text = text.Font(font)
	}
	if ellipsis {
		text = text.Ellipsis()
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

// nameplated puts the picture an account wears behind its name under a
// row of a list.
func nameplated(row ggui.Widget, u backend.User, radius float64) ggui.Widget {
	if u.Nameplate == "" {
		return row
	}
	// As Discord draws it: the picture fades into the list toward the
	// name, so that the name stays readable on any plate.
	veil := widget.EmptyBox().Gradient(ggui.LinearGradient(0, ggui.Stops(theme.Bg.Alpha(0.85), theme.Bg.Alpha(0.45), theme.Bg.Alpha(0))...))
	plate := widget.Box(widget.Stack(widget.Row(widget.Expanded(
		widget.AsyncImage(u.Nameplate).Loader(loadImage).Fit(ggui.FitCover).Alt("Nameplate"),
	)).Stretch()).Over(veil)).Radius(radius).Clip()
	return widget.Stack(row).Under(plate)
}

// roleName is a role's name as its members' names are written: in its
// colors, if it is a gradient role.
func roleName(r backend.Role) ggui.Widget {
	if r.Color2 == 0 {
		return widget.Text(r.Name).NoWrap().Ellipsis()
	}
	return gradientName(r.Name, r.Color, r.Color2, r.Color3).NoWrap().Ellipsis()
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

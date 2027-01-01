package app

import (
	"context"
	"image/color"
	"strconv"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/platform"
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
// Discord has them, and a little darker on a light ground. While over, if
// that is given, they move to the right and glow around the name.
func gradientName(text *widget.TextWidget, first, second, third uint32, over ggui.Source[bool]) ggui.Widget {
	stops := gradientStops(first, second, third)
	stops = append(stops, stops[0])
	dark := make([]color.RGBA, len(stops))
	for i, c := range stops {
		dark[i] = mixed(c, rgb(0), .15)
	}
	const cycle = 100
	filled := func(alpha float64) func(*ggui.Canvas, ggui.Rect, float64) {
		onDark, onLight := runs(faded(stops, alpha), cycle), runs(faded(dark, alpha), cycle)
		return func(dst *ggui.Canvas, r ggui.Rect, by float64) {
			if lightGround(dst.Env()) {
				onLight(dst, r, by)
				return
			}
			onDark(dst, r, by)
		}
	}
	fill := filled(1)
	still := &inkedName{TextWidget: text, fill: func(dst *ggui.Canvas, r ggui.Rect) { fill(dst, r, 0) }}
	if over == nil {
		return still
	}
	glow := filled(.7)
	return ggui.View(over, func(over bool) ggui.Widget {
		if !over {
			return still
		}
		return &movingName{TextWidget: text, draw: func(dst *ggui.Canvas, r ggui.Rect, t float64) {
			by := cycle * phase(t, 1.5)
			dst.Blur(r, 4, func(dst *ggui.Canvas) { inkText(dst, text, r, func(dst *ggui.Canvas) { glow(dst, r, by) }) })
			inkText(dst, text, r, func(dst *ggui.Canvas) { fill(dst, r, by) })
		}}
	})
}

// faded are the colors let through in part.
func faded(colors []color.RGBA, alpha float64) []color.RGBA {
	out := make([]color.RGBA, len(colors))
	for i, c := range colors {
		of := func(v uint8) uint8 { return uint8(float64(v)*alpha + .5) }
		out[i] = color.RGBA{of(c.R), of(c.G), of(c.B), of(c.A)}
	}
	return out
}

// lightGround is whether the client is drawn in dark on a light ground.
func lightGround(env ggui.Env) bool {
	r, g, b, _ := ggui.ResolveColor(strongColor, env).RGBA()
	return luminance(color.RGBA{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8), 0xff}) < .5
}

// nameLabel is an account's name in the font it chose and the color of
// its role, or the colors of a gradient one, which move while over. plain
// leaves those out: the name is then in the ink of the row it is in, where
// over is what the pointer does there.
func nameLabel(u backend.User, size float64, weight ggui.FontWeight, ellipsis, plain bool, over ggui.Source[bool]) ggui.Widget {
	text := widget.Text(u.Name).Size(size).LineHeight(lineSpace).Weight(weight).NoWrap()
	switch {
	case !plain:
		text = text.Color(nameInk(u))
	case over == nil:
		text = text.Color(strongColor)
	}
	if font := nameFont(u.NameFont); font != nil {
		text = text.Font(font).Tracking(nameTracking[u.NameFont])
	}
	if ellipsis {
		text = text.Ellipsis()
	}
	if u.Color2 != 0 && !plain {
		return gradientName(text, u.Color, u.Color2, u.Color3, over)
	}
	return text
}

// roleNamed is the name of an account as the client's shape has role
// colors shown: in the name, as a dot beside it, or not at all. Those of a
// gradient move while over, or with none given under the pointer.
func roleNamed(m *Model, u backend.User, size float64, weight ggui.FontWeight, ellipsis bool, over ggui.Source[bool]) ggui.Widget {
	plain := m.shape.PlainNames || u.Color == 0
	var label ggui.Widget
	if u.Color2 != 0 && !plain && over == nil {
		own := ggui.State(false)
		label = widget.Within(nameLabel(u, size, weight, ellipsis, plain, own)).
			OnHover(func(on bool) { ggui.RunAction(ggui.SetTo(own, on)) })
	} else {
		label = nameLabel(u, size, weight, ellipsis, plain, over)
	}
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
	return withFrame(pic, u.Decoration, u.Decoration, size)
}

// withFrame puts the frame at url around a picture, and until it is here the
// one at still.
func withFrame(pic ggui.Widget, still, url string, size float64) ggui.Widget {
	if url == "" {
		return pic
	}
	// The frame is laid out on the picture and painted larger about its
	// middle: a Stack's layer cannot be given room past the stack.
	at := func(img *widget.AsyncImageWidget) *widget.AsyncImageWidget {
		return img.Size(size, size).Fit(ggui.FitContain).Alt("Avatar decoration")
	}
	frame := at(widget.AsyncImage(still).Loader(loadImage))
	if url != still {
		frame = at(movingOver(url, frame))
	}
	return widget.Stack(pic).Over(widget.Transform(frame).Scale(decorationScale))
}

// face is an account's picture with the frame it wears.
func face(u backend.User, size float64) ggui.Widget {
	return adorned(picture(u.AvatarURL, u.Name, size, size/2), u, size)
}

// livingFace is face, moving while over: a picture and a frame that move
// do so only under the pointer, as in Discord.
func livingFace(u backend.User, size float64, over ggui.Source[bool]) ggui.Widget {
	moving, frame := backend.MovingFace(u.AvatarURL), backend.MovingFrame(u.Decoration)
	if moving == u.AvatarURL && frame == u.Decoration {
		return face(u, size)
	}
	return ggui.View(over, func(over bool) ggui.Widget {
		if !over {
			return face(u, size)
		}
		pic := picture(u.AvatarURL, u.Name, size, size/2)
		if moving != u.AvatarURL {
			pic = widget.Box(movingOver(moving, pic).Size(size, size).Fit(ggui.FitCover)).Size(size, size).Radius(size / 2).Clip()
		}
		return withFrame(pic, u.Decoration, frame, size)
	})
}

// movingOver is a picture that moves, with what stands still in its place
// until it is here.
func movingOver(url string, still ggui.Widget) *widget.AsyncImageWidget {
	return widget.AsyncImage(url).Loader(loadImage).Placeholder(still).Fallback(still)
}

// rowPlated is a row over a nameplate: the pointer over it lightens the
// plate, and does not hide it.
var rowPlated = buttonLook("row-plated", func(*theme.Theme) ui.ButtonStyle {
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
// row. words is what the row says, which the picture fades under: widgets
// of their own, as they are laid out apart from the row.
func nameplated(row ggui.Widget, u backend.User, words ggui.Widget, shape plateShape) ggui.Widget {
	if u.Nameplate == "" {
		return row
	}
	return &onPlate{BoxWidget: widget.Box(row), under: plateOf(u, words, shape)}
}

// nameplatedWhile is nameplated with the plate there only while on. The row
// stays as it is when that comes and goes.
func nameplatedWhile(on ggui.Source[bool], row ggui.Widget, u backend.User, words ggui.Widget, shape plateShape) ggui.Widget {
	if u.Nameplate == "" {
		return row
	}
	return &onPlate{BoxWidget: widget.Box(row), under: ggui.If(on, func() ggui.Widget { return plateOf(u, words, shape) })}
}

// onPlate is a row with something under it that is as large.
type onPlate struct {
	*widget.BoxWidget
	under ggui.Widget
}

func (p *onPlate) Layout(c ggui.Constraints, env ggui.Env) ggui.Size {
	size := p.BoxWidget.Layout(c, env)
	ggui.MeasureWidget(p.under, ggui.Tight(size), env)
	return size
}

func (p *onPlate) Paint(dst *ggui.Canvas, r ggui.Rect) {
	dst.Paint(p.under, r)
	dst.Paint(p.BoxWidget, r)
}

func plateOf(u backend.User, words ggui.Widget, shape plateShape) ggui.Widget {
	pic := widget.AsyncImage(u.Nameplate).Loader(loadImage).Size(shape.height*plateWide, shape.height).Fit(ggui.FitCover).Alt("Nameplate")
	return &plate{BoxWidget: widget.EmptyBox(), shape: shape, words: words, color: u.PlateColor, picture: widget.Opacity(pic, shape.picture)}
}

// plate is a nameplate: a color that grows to the right, and the picture at
// that end.
type plate struct {
	*widget.BoxWidget
	shape          plateShape
	color          [2]uint32
	picture, words ggui.Widget
	pictured       ggui.Size
	// end is how far the words reach into the row.
	end float64
}

func (p *plate) Layout(c ggui.Constraints, env ggui.Env) ggui.Size {
	if p.words != nil {
		// The words as wide as they are, not as the row lays them out in
		// the room there is.
		p.end = p.shape.left + ggui.MeasureWidget(p.words, ggui.Loose(ggui.Size{W: max(c.MaxW-p.shape.left, 0), H: c.MaxH}), env).W
	}
	p.pictured = ggui.MeasureWidget(p.picture, ggui.Loose(ggui.Size{W: p.shape.height * plateWide, H: p.shape.height}), env)
	return p.BoxWidget.Layout(c, env)
}

func (p *plate) Paint(dst *ggui.Canvas, r ggui.Rect) {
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
}

// doingLine is what an account is doing as a line under its name: an icon
// and what it plays or hears, a count of what it does besides, and what it
// says of itself. With words of its own the icon stands alone. To be in
// voice, where talks is set, is one more thing it does, and is told by
// itself only where it does nothing else.
func doingLine(d backend.Doing, icons, talks bool) ggui.Widget {
	return doingWords(d, icons, talks, 12)
}

// doingWords is doingLine in words of a size. The larger ones, of the list
// of friends, name what the account does beside its own words too.
func doingWords(d backend.Doing, icons, talks bool, size float64) ggui.Widget {
	high, named := size+4, size > 12
	text := func(s string) *widget.TextWidget {
		return widget.Text(s).Size(size).LineHeight(high / size).Weight(ggui.WeightMedium).Color(theme.MutedFg).NoWrap().Ellipsis()
	}
	var parts []ggui.Widget
	if talks {
		d.More++
	}
	if d.Kind == backend.DoingNothing && talks {
		parts = append(parts, voiceMark(size))
		if d.Says == "" {
			parts = append(parts, text(inVoice).Color(channelColor))
		}
	}
	if d.Kind != backend.DoingNothing {
		if icon := map[backend.DoingKind]string{backend.DoingPlay: "playing", backend.DoingListen: "music", backend.DoingWatch: "watching"}[d.Kind]; icons && icon != "" {
			parts = append(parts, ui.Tooltip(widget.SVGFrom(art(icon)).Size(size, size).Color(doingColor), d.Hint))
		}
		if d.Says == "" || !icons || named {
			parts = append(parts, widget.Flexible(text(d.Name)))
		}
		if d.More > 0 {
			more := text("+" + strconv.Itoa(d.More))
			if d.Says != "" && !named {
				more = more.Color(doingColor)
			}
			parts = append(parts, more)
		}
	}
	if own := d.Emoji.Name != "" || d.Says != ""; own {
		if len(parts) > 0 {
			parts = append(parts, widget.Text("\u2022").Size(size).LineHeight(high/size))
		}
		if d.Emoji.Name != "" {
			parts = append(parts, widget.Box(ownEmoji(d.Emoji, size+2)).Size(size+2, size+2))
		}
		if d.Says != "" {
			parts = append(parts, widget.Flexible(text(d.Says)))
		}
	}
	if len(parts) == 0 {
		return nil
	}
	return widget.Box(widget.Row(parts...).Gap(4).Align(widget.AlignCenter)).Height(high)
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
	return gradientName(name, r.Color, r.Color2, r.Color3, nil)
}

// mixed is a on its way to b: by 0 it is a, by 1 it is b.
func mixed(a, b color.RGBA, by float64) color.RGBA {
	part := func(x, y uint8) uint8 { return uint8(float64(x) + (float64(y)-float64(x))*by + 0.5) }
	return color.RGBA{part(a.R, b.R), part(a.G, b.G), part(a.B, b.B), 0xff}
}

// tagCard is what opens at a tap on a server tag: Discord's small card of
// the server whose tag it is.
func tagCard(m *Model, guild backend.ID, tag, badge string, shut ggui.Action) ggui.Widget {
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
		const width = 300
		switch {
		case st.loading:
			return widget.Box(widget.Center(ui.Spinner().Size(32).Name("Loading server"))).Size(width+34, 66).Radius(16).Fill(theme.Card).Border(1, cardLine)
		case st.err != "":
			line := []ggui.Widget{widget.Expanded(smallLine(st.err))}
			if tag != "" {
				line = append([]ggui.Widget{tagChip(nil, tag, badge, 0)}, line...)
			}
			return widget.Box(widget.Row(line...).Gap(8).Align(widget.AlignCenter)).Width(width).Pad(16).Radius(16).Fill(theme.Card).Border(1, cardLine)
		}
		d := st.got
		d.Tag, d.TagBadge = cmpOr(d.Tag, tag), cmpOr(d.TagBadge, badge)
		return serverCard(m, d, width, 120, func(u ggui.UI) {
			shut(u)
			_ = platform.OpenURL("https://discord.com/channels/" + guild.String())
		}, shut)
	})
}

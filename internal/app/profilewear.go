package app

import (
	"fmt"
	"image/color"
	"math"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// pickerDialog is a window of the editor to choose in: what there is on
// the one side, how it looks on the other, and the buttons that take the
// choice or leave it.
func (m *Model) pickerDialog(title string, width, height float64, body ggui.Widget, apply ggui.Action) {
	var shown ggui.OverlayHandle
	shut := func(ggui.UI) { shown.Dismiss() }
	foot := widget.Row(
		widget.Spacer(),
		widget.Box(ui.Button("Cancel", shut).Secondary().Name("Cancel")).Size(100, 40),
		widget.Box(ui.ButtonWith(widget.Text("Apply"), func(u ggui.UI) {
			apply(u)
			shut(u)
		}).Variant(rowSave).Name("Apply")).Size(100, 40),
	).Gap(8)
	view := widget.Box(widget.Column(
		widget.Row(
			widget.Expanded(widget.Text(title).Size(20).LineHeight(24.0/20).Weight(ggui.WeightSemibold).Color(strongColor).NoWrap()),
			ui.ButtonWith(lucide.X.Icon().Size(20), shut).Ghost().Size(ui.ButtonIcon).Name("Close "+title),
		).Align(widget.AlignCenter),
		widget.Expanded(body),
		foot,
	).Gap(12).Stretch()).Width(width).MaxHeight(height).Pad(16, 24, 16, 24).Radius(12).Fill(theme.Card).Border(1, theme.Border)
	m.port.Post(func(u ggui.UI) {
		shown = u.Present(ggui.NewOverlay(ggui.OverlaySpec{
			Layer: ggui.LayerModal, Modal: true, TrapFocus: true, DismissOnEsc: true, DismissOnScrim: true,
			Scrim: windowScrim,
			Build: func(func()) ggui.Widget { return widget.Padding(widget.Center(view), 24) },
		}))
	})
}

// pickCell is a thing to choose in a picker, ringed once it is chosen.
func pickCell(name string, width, height float64, on bool, inside ggui.Widget, tap ggui.Action) ggui.Widget {
	var edge color.Color = theme.Border
	line := 1.0
	if on {
		edge, line = blurple, 2
	}
	return ui.ButtonWith(widget.Box(inside).Size(width, height).Radius(8).Clip().Fill(tileGround).Border(line, edge), tap).
		Ghost().Pad(0).Radius(8).Name(name).Selected(on)
}

// wearDialog chooses what the account wears of a kind, among what it
// bought.
func (ed *profileEdits) wearDialog(kind backend.CollectibleKind) {
	var start attire
	ggui.RunAction(func(u ggui.UI) { start = u.Peek(ed.now) })
	title, owned, none := "Change Avatar Decoration", "Your Decorations", "No decoration"
	worn, width, height := start.decoration, 75.0, 80.0
	put := func(a *attire, id backend.ID) { a.decoration = id }
	if kind == backend.CollectibleNameplate {
		title, owned, none = "Change Nameplate", "Your Nameplates", "No nameplate"
		worn, width, height = start.nameplate, 224, 42
		put = func(a *attire, id backend.ID) { a.nameplate = id }
	}
	chosen := ggui.State(worn)
	mine := ofKind(ed.d.bought, kind)
	list := ggui.View(chosen, func(now backend.ID) ggui.Widget {
		blank := widget.Center(widget.Column(lucide.Ban.Icon().Size(24).Color(strongColor), widget.Text("None").Size(12).Color(strongColor)).Gap(4).Align(widget.AlignCenter))
		empty := pickCell(none, 75, 80, !now.Valid(), blank, ggui.SetTo(chosen, backend.ID(0)))
		cells := make([]ggui.Widget, 0, len(mine)+1)
		if kind == backend.CollectibleDecoration {
			cells = append(cells, empty)
		}
		for _, c := range mine {
			var inside ggui.Widget
			if kind == backend.CollectibleNameplate {
				inside = plateRow(backend.User{Nameplate: c.Picture, PlateColor: c.Color}, width, false)
			} else {
				inside = widget.Center(widget.AsyncImage(c.Picture).Loader(loadImage).Size(64, 64).Fit(ggui.FitContain).Alt(c.Name))
			}
			cells = append(cells, ui.Tooltip(pickCell("Wear "+c.Name, width, height, c.ID == now, inside, ggui.SetTo(chosen, c.ID)), c.Name))
		}
		parts := []ggui.Widget{widget.Text(owned).Size(16).Weight(ggui.WeightSemibold).Color(strongColor)}
		if kind == backend.CollectibleNameplate {
			parts = append(parts, empty)
		}
		if len(mine) == 0 {
			parts = append(parts, ui.Caption("There are none yet. They are bought in Discord's shop."))
		}
		return widget.Scroll(widget.Padding(widget.Column(append(parts, widget.Wrap(cells...).Gap(12).RunGap(12))...).Gap(12), 0, 8, 12, 0))
	})
	preview := ggui.View(chosen, func(now backend.ID) ggui.Widget {
		a := start
		put(&a, now)
		me := ed.me(a)
		c := ed.d.named(now)
		var shows ggui.Widget
		if kind == backend.CollectibleNameplate {
			blank := func() ggui.Widget { return plateRow(backend.User{}, 224, false) }
			shows = widget.Column(blank(), plateRow(me, 224, true), blank()).Gap(4)
		} else {
			sizes := widget.Column(face(me, 40), face(me, 32), face(me, 32)).Gap(16)
			shows = widget.Row(widget.Padding(face(me, 120), 24), sizes).Gap(12).Align(widget.AlignCenter)
		}
		parts := []ggui.Widget{widget.Box(widget.Center(shows)).Height(190).Radius(8).Clip().Fill(theme.Bg)}
		if c.ID.Valid() {
			about := []ggui.Widget{widget.Text(c.Name).Size(14).Weight(ggui.WeightSemibold).Color(strongColor)}
			if !c.At.IsZero() {
				about = append(about, widget.Text("Acquired "+c.At.Local().Format("January 2006")).Size(12).Color(theme.MutedFg))
			}
			parts = append(parts, widget.Box(widget.Column(about...).Gap(4)).Pad(12).Radius(4).Border(2, theme.Border))
		}
		return widget.Column(parts...).Gap(12).Stretch()
	})
	ed.m.pickerDialog(title, 604, 542, widget.Row(widget.Expanded(list), widget.Box(preview).Width(276)).Gap(16).Stretch(), func(u ggui.UI) {
		id := u.Peek(chosen)
		ed.change(u, func(a *attire) { put(a, id) })
	})
}

// nameFontChoice is a font of a name as Discord calls it.
type nameFontChoice struct {
	id   int
	name string
}

// nameFontChoices are the fonts Discord offers, in its order.
var nameFontChoices = []nameFontChoice{
	{plainNameFont, "gg sans"}, {12, "Tempo"}, {3, "Sakura"}, {4, "Jellybean"}, {6, "Modern"}, {7, "Medieval"},
	{8, "8Bit"}, {10, "Vampyre"}, {13, "Monkey Bars"}, {14, "Mainframe"}, {15, "Headbang"}, {16, "Journal"},
}

// plainNameFont is the number of the client's own font.
const plainNameFont = 11

// nameEffectChoice is an effect of a name with the colors Discord offers
// for it.
type nameEffectChoice struct {
	id     int
	name   string
	colors [][]uint32
}

var plainColors = [][]uint32{{0x24e36d}, {0x1c98eb}, {0xc32aff}, {0xda0149}, {0xf93722}, {0xc6a615}}

// withFirst are the plain colors after the one an effect starts with.
func withFirst(c uint32) [][]uint32 { return append([][]uint32{{c}}, plainColors...) }

var nameEffectChoices = []nameEffectChoice{
	{nameSolid, "Solid", plainColors},
	{nameGradient, "Gradient", [][]uint32{{0x2aaea6, 0xffc490}, {0xe45eff, 0x267de0}, {0x7e4fcb, 0x67cb98}, {0xefb4aa, 0xe46ce2}, {0xf5983c, 0xe55ae7}}},
	{nameNeon, "Neon", withFirst(0x691ded)},
	{nameToon, "Toon", withFirst(0xf42098)},
	{namePop, "Pop", withFirst(0x0fcf86)},
	{nameGummy, "Gummy", [][]uint32{
		{0xe9a9d5, 0xa9ddf0, 0xb9a7ee, 0xb9eacb}, {0xff6fc2, 0xf54fa8, 0xff9bd6, 0xd96ab7}, {0xffb57a, 0xff936f, 0xff7c78, 0xf06b8a},
		{0xc4ed65, 0x98de60, 0x6ccd63, 0x45bc66}, {0x7cb8ff, 0x8ee0d0, 0x9d94f5, 0x66cff0}, {0xd77bff, 0xb56bff, 0xe45ce5, 0x8b6cff},
		{0xd83a5f, 0xc94bcb, 0x8b5cff, 0xb06cff},
	}},
	{namePrism, "Prism", [][]uint32{
		{0xfe9242, 0x35ed7e, 0xffe047, 0xff4cd2, 0x5865f2}, {0x7ee7d8, 0x7ccbff, 0x7f8cff, 0xb56dff, 0xf38ad8}, {0x7a0906, 0xc81e12, 0xf45a18, 0xff9500, 0xffd447},
	}},
}

// styleDialog chooses how the account's name is drawn.
func (ed *profileEdits) styleDialog(ggui.UI) {
	var start attire
	ggui.RunAction(func(u ggui.UI) { start = u.Peek(ed.now) })
	if start.style.Font == 0 {
		start.style.Font = plainNameFont
	}
	if start.style.Effect == 0 {
		start.style.Effect = nameSolid
	}
	style := ggui.State(start.style).WithEqual(backend.NameStyle.Equal)
	name := ed.me(start).Name
	set := func(change func(*backend.NameStyle)) ggui.Action {
		return func(u ggui.UI) {
			st := u.Peek(style)
			change(&st)
			u.Set(style, st)
		}
	}
	heading := func(text string) ggui.Widget {
		return widget.Row(widget.Text(text).Size(16).Weight(ggui.WeightSemibold).Color(strongColor), nitroMark()).Gap(6).Align(widget.AlignCenter)
	}
	choices := ggui.View(style, func(now backend.NameStyle) ggui.Widget {
		fonts := make([]ggui.Widget, len(nameFontChoices))
		for i, f := range nameFontChoices {
			text := widget.Text("Gg").Size(22).Weight(ggui.WeightSemibold).Color(strongColor)
			if font := nameFont(f.id); font != nil {
				text = text.Font(font)
			}
			fonts[i] = ui.Tooltip(pickCell("Font "+f.name, 90, 68, f.id == now.Font, widget.Center(text), set(func(st *backend.NameStyle) { st.Font = f.id })), f.name)
		}
		var colors []ggui.Widget
		effects := make([]ggui.Widget, len(nameEffectChoices))
		for i, e := range nameEffectChoices {
			sample := backend.NameStyle{Effect: e.id, Colors: e.colors[0]}
			if e.id == nameSolid {
				sample.Colors = nil
			}
			show := styledName(e.name, sample, nameType{size: 16, weight: ggui.WeightMedium})
			effects[i] = pickCell("Effect "+e.name, 90, 68, e.id == now.Effect,
				widget.Center(show),
				set(func(st *backend.NameStyle) {
					st.Effect, st.Colors = e.id, e.colors[0]
					if e.id == nameSolid {
						st.Colors = nil
					}
				}))
			if e.id != now.Effect {
				continue
			}
			if e.id == nameSolid {
				colors = append(colors, colorCell("Default color", len(now.Colors) == 0, nil, set(func(st *backend.NameStyle) { st.Colors = nil })))
			}
			for _, c := range e.colors {
				colors = append(colors, colorCell("Color "+colorText(c[0]), len(now.Colors) > 0 && now.Colors[0] == c[0], c,
					set(func(st *backend.NameStyle) { st.Colors = c })))
			}
		}
		return widget.Scroll(widget.Padding(widget.Column(
			heading("Choose Font"), widget.Wrap(fonts...).Gap(6).RunGap(8), widget.EmptyBox().Height(8),
			heading("Choose Effect"), widget.Wrap(effects...).Gap(6).RunGap(8), widget.EmptyBox().Height(8),
			heading("Choose Color"), widget.Wrap(colors...).Gap(8).RunGap(8),
		).Gap(8), 0, 4, 12, 0))
	})
	preview := ggui.View(style, func(now backend.NameStyle) ggui.Widget {
		a := start
		a.style = now
		me := ed.me(a)
		// In a chat the name has its font, and the color of its role.
		return widget.Column(
			widget.Box(widget.Column(face(me, 80), styledName(name, now, nameType{size: 20, weight: ggui.WeightSemibold})).Gap(12)).
				Pad(16).Radius(8).Fill(theme.Bg).Border(1, theme.Border),
			widget.Box(widget.Row(face(me, 40), widget.Expanded(widget.Column(
				nameLabel(me, 16, ggui.WeightMedium, true, false, nil), widget.Text("does anyone read this?").Size(16),
			).Stretch())).Gap(16)).Pad(16).Radius(8).Fill(theme.Bg).Border(1, theme.Border),
			plateRow(me, 282, true),
		).Gap(16).Stretch()
	})
	ed.m.pickerDialog("Change Display Name Style", 836, 665, widget.Row(widget.Box(choices).Width(400), widget.Expanded(widget.Align(preview).At(0.5, 0.4))).Gap(24).Stretch(), func(u ggui.UI) {
		st := u.Peek(style)
		if st.Font == plainNameFont && st.Effect == nameSolid && len(st.Colors) == 0 {
			st = backend.NameStyle{}
		}
		ed.change(u, func(a *attire) { a.style = st })
	})
}

// colorCell is a color, or a run of them, to choose for a name.
func colorCell(name string, on bool, colors []uint32, tap ggui.Action) ggui.Widget {
	fill := widget.EmptyBox().Size(40, 40)
	switch len(colors) {
	case 0:
		fill = fill.Fill(strongColor)
	case 1:
		fill = fill.Fill(rgb(colors[0]))
	default:
		stops := make([]color.Color, len(colors))
		for i, c := range colors {
			stops[i] = rgb(c)
		}
		fill = fill.Gradient(ggui.LinearGradient(math.Pi/4, ggui.Stops(stops...)...))
	}
	return pickCell(name, 40, 40, on, fill, tap)
}

// hsv is a color by its hue, how much of it there is, and how bright it
// is, each from 0 to 1.
type hsv struct{ h, s, v float64 }

func hsvOf(c color.RGBA) hsv {
	r, g, b := float64(c.R)/255, float64(c.G)/255, float64(c.B)/255
	hi, lo := max(r, g, b), min(r, g, b)
	out := hsv{v: hi}
	d := hi - lo
	if d == 0 {
		return out
	}
	out.s = d / hi
	switch hi {
	case r:
		out.h = math.Mod((g-b)/d+6, 6)
	case g:
		out.h = (b-r)/d + 2
	default:
		out.h = (r-g)/d + 4
	}
	out.h /= 6
	return out
}

func (c hsv) color() color.RGBA {
	part := func(n float64) uint8 {
		k := math.Mod(n+c.h*6, 6)
		return uint8(255*(c.v-c.v*c.s*max(0, min(k, 4-k, 1))) + 0.5)
	}
	return color.RGBA{part(5), part(3), part(1), 0xff}
}

// number is the color as a profile keeps it: with the bit that tells black
// from none.
func (c hsv) number() uint32 {
	rgba := c.color()
	return uint32(rgba.R)<<16 | uint32(rgba.G)<<8 | uint32(rgba.B) | 1<<24
}

// hexOf is the number of a color as it is typed, or nothing for none.
func hexOf(c uint32) string {
	if c == 0 {
		return ""
	}
	return fmt.Sprintf("%06x", c&0xffffff)
}

// dragLeaf is a leaf that a color is chosen on by dragging over it. paint
// draws it with the color now, and pick is told where on it the pointer
// is, from 0 to 1 each way.
type dragLeaf struct {
	size  ggui.Size
	now   ggui.Source[hsv]
	rect  ggui.Rect
	paint func(dst *ggui.Canvas, r ggui.Rect, now hsv)
}

func dragField(name string, size ggui.Size, now ggui.Source[hsv], paint func(*ggui.Canvas, ggui.Rect, hsv), pick func(u ggui.UI, x, y float64)) ggui.Widget {
	return ggui.Custom(func(m *ggui.Mount) *dragLeaf {
		f := &dragLeaf{size: size, now: now, paint: paint}
		m.Handle(ggui.Handlers{
			CaptureDrag: true,
			Pointer: func(u ggui.UI, ev ggui.PointerEvent) bool {
				if ev.Kind != ggui.PointerDown && ev.Kind != ggui.PointerDrag {
					return false
				}
				at := func(v, from, long float64) float64 { return min(max((v-from)/long, 0), 1) }
				pick(u, at(ev.Pos.X, f.rect.Origin.X, f.rect.Size.W), at(ev.Pos.Y, f.rect.Origin.Y, f.rect.Size.H))
				return true
			},
			Describe: func() ggui.Semantics { return ggui.Semantics{Role: ggui.RoleSlider, Name: name} },
		})
		return f
	})
}

func (f *dragLeaf) Layout(lc *ggui.Layout, _ ggui.Constraints) ggui.Size {
	lc.Present()
	return f.size
}

func (f *dragLeaf) Paint(pc *ggui.Paint) {
	f.rect = pc.Rect()
	f.paint(pc.Canvas(), f.rect, pc.Get(f.now))
}

// hues are the colors around the wheel, back to the first.
var hues = []color.Color{rgb(0xff0000), rgb(0xffff00), rgb(0x00ff00), rgb(0x00ffff), rgb(0x0000ff), rgb(0xff00ff), rgb(0xff0000)}

// colorCard chooses a color: on a field of its shades, by its hue, by its
// number, or if offer is set among a few that go with it. Zero is none.
func colorCard(from uint32, offer bool, set func(ggui.UI, uint32)) ggui.Widget {
	start := hsvOf(rgb(from & 0xffffff))
	now := ggui.State(start)
	text := ggui.State(hexOf(from))
	put := func(u ggui.UI, c hsv) {
		n := c.number()
		u.Set(now, c)
		u.Set(text, hexOf(n))
		set(u, n)
	}
	shades := dragField("Shade", ggui.Size{W: 220, H: 150}, now, func(dst *ggui.Canvas, r ggui.Rect, c hsv) {
		dst.FillRoundRect(r, 3, hsv{c.h, 1, 1}.color())
		dst.FillGradientRoundRect(r, 3, ggui.LinearGradient(0, ggui.Stops(rgb(0xffffff), color.NRGBA{0xff, 0xff, 0xff, 0})...))
		dst.FillGradientRoundRect(r, 3, ggui.LinearGradient(math.Pi/2, ggui.Stops(color.NRGBA{}, rgb(0))...))
		at := ggui.Pt(r.Origin.X+c.s*r.Size.W, r.Origin.Y+(1-c.v)*r.Size.H)
		dst.StrokeCircle(at, 4, 1.5, rgb(0xffffff))
	}, func(u ggui.UI, x, y float64) { put(u, hsv{u.Peek(now).h, x, 1 - y}) })
	hue := dragField("Hue", ggui.Size{W: 220, H: 16}, now, func(dst *ggui.Canvas, r ggui.Rect, c hsv) {
		line := ggui.Rect{Origin: ggui.Pt(r.Origin.X, r.Origin.Y+4), Size: ggui.Size{W: r.Size.W, H: 8}}
		dst.FillGradientRoundRect(line, 3, ggui.LinearGradient(0, ggui.Stops(hues...)...))
		dst.FillRoundRect(ggui.Rect{Origin: ggui.Pt(r.Origin.X+c.h*(r.Size.W-8), r.Origin.Y), Size: ggui.Size{W: 8, H: 16}}, 3, rgb(0xffffff))
	}, func(u ggui.UI, x, _ float64) {
		c := u.Peek(now)
		c.h = min(x, 0.9999)
		put(u, c)
	})
	typed := ui.TextField(text).Name("Hex color code").Placeholder("rrggbb").Filter(func(s string) string { return cutTo(s, 7) }).OnChange(func(v string) {
		c, ok := tint(v)
		if !ok {
			return
		}
		ggui.RunAction(func(u ggui.UI) {
			if c != 0 {
				u.Set(now, hsvOf(rgb(c&0xffffff)))
			}
			set(u, c)
		})
	})
	// Around the wheel from where it starts, as muted as Discord's.
	near := make([]ggui.Widget, 5)
	for i, turn := range []float64{0, 0.2, 0.4, 0.6, 0.8} {
		c := hsv{math.Mod(start.h+turn, 1), 0.42, 0.71}
		near[i] = ui.ButtonWith(widget.EmptyBox().Size(34, 34).Radius(4).Fill(c.color()).Border(1, rgb(0x84858d)), func(u ggui.UI) { put(u, c) }).
			Ghost().Pad(0).Radius(4).Name("Suggested color " + hexOf(c.number()))
	}
	parts := []ggui.Widget{
		widget.Column(shades, hue).Gap(4),
		widget.Box(widget.Row(widget.Text("#").Size(16).Color(theme.MutedFg), widget.Expanded(lineField(typed))).Gap(6).Align(widget.AlignCenter)).Height(40),
	}
	if offer {
		parts = append(parts, widget.Row(near...).Gap(12))
	}
	return widget.Box(widget.Column(parts...).Gap(16).Stretch()).Width(254).Pad(16).Radius(4).Fill(theme.Popover).Border(1, theme.Border)
}

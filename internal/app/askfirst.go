package app

import (
	"image/color"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// unheardNow is whether this account hears from another, as it changes.
func (m *Model) unheardNow(id backend.ID) ggui.Source[unheard] {
	return ggui.Map(m.Contacts, func(cs []backend.Contact) unheard { return unheardIn(cs, id) })
}

// isAway is whether an account is blocked or ignored.
func (m *Model) isAway(id backend.ID) ggui.Source[bool] {
	return ggui.Map(m.Contacts, func(cs []backend.Contact) bool { return unheardIn(cs, id) != heard })
}

// askFirst is the profile of an account, but of one that is blocked or
// ignored first the question whether to show it, which ask draws. shown is
// what the reader agreed to see. For ignored accounts the question can be
// done without for good.
func (m *Model) askFirst(who backend.User, shown *ggui.StateValue[bool], ask func(why unheard, yes, never ggui.Action) ggui.Widget, profile func() ggui.Widget) ggui.Widget {
	m.port.Post(func(u ggui.UI) {
		if unheardIn(u.Peek(m.Contacts), who.ID) == ignored && !u.Peek(m.Privacy).Known {
			m.loadPrivacy(u)
		}
	})
	yes := ggui.SetTo(shown, true)
	never := func(u ggui.UI) {
		yes(u)
		m.SetPrivacy(u, func(p *backend.Privacy) { p.ShowIgnored = true })
	}
	why := ggui.Derived(func(r ggui.Read) unheard {
		why := unheardIn(r.Get(m.Contacts), who.ID)
		if r.Get(shown) || why == ignored && r.Get(m.Privacy).ShowIgnored {
			return heard
		}
		return why
	})
	return ggui.View(why, func(why unheard) ggui.Widget {
		if why == heard {
			return profile()
		}
		return ask(why, yes, never)
	})
}

// awayFace is the picture of an account with the mark of its being away.
func awayFace(who backend.User, why unheard, ground color.Color) ggui.Widget {
	badge := widget.Box(widget.Center(glyph(why.mark(), 24).Color(theme.MutedFg))).Size(32, 32).Radius(16).Fill(ground)
	return widget.Box(widget.Stack(face(who, 56)).Over(nudged(widget.Align(badge).Right().Bottom(), 8, 8))).Size(56, 56)
}

// askNever is the way not to be asked again, which there is for ignored
// accounts alone.
func askNever(why unheard, never ggui.Action) []ggui.Widget {
	if why != ignored {
		return nil
	}
	return []ggui.Widget{ui.ButtonWith(widget.Text("Don't show this again").Size(14).LineHeight(18.0/14).Weight(ggui.WeightMedium).Color(textBrand).NoWrap(), never).
		Variant(bareRow).Pad(0).Radius(4).Name("Don't show this again")}
}

// askOnCard is the question as the small card of an account has it, over
// the ghost of a profile. What opens over the window takes the keys for its
// button, by show.
func askOnCard(who backend.User, why unheard, ghost []ghostPart, show func(ggui.Widget) ggui.Widget, yes, never ggui.Action) ggui.Widget {
	words := widget.RichText(
		widget.Span("You "+why.String()+" "), widget.Span(who.Name).Weight(ggui.WeightSemibold),
		widget.Span(", so just making sure. They won't be notified, and will still be "+why.String()),
	).Size(14).LineHeight(18.0 / 14).Weight(ggui.WeightMedium).Align(.5)
	acts := append([]ggui.Widget{show(ui.Button("Yes, show profile", yes).Size(ui.ButtonSmall).Radius(8))}, askNever(why, never)...)
	body := widget.Column(
		awayFace(who, why, thin(0x97979f, 0x29)),
		widget.Padding(widget.Text("Show Profile?").Size(20).LineHeight(1.2).Weight(ggui.WeightSemibold).Color(strongColor), 8, 0, 0, 0),
		widget.Padding(words, 8, 0, 16, 0),
		widget.Column(acts...).Gap(8).Align(widget.AlignCenter),
	).Align(widget.AlignCenter)
	back := widget.Opacity(widget.Blur(newGhost(ghost), ghostBlur), .3)
	return widget.Stack(widget.Center(widget.Box(body).Width(240))).Under(back)
}

// askInWindow is the question as the window of a profile has it.
func askInWindow(frame *profileFrame, light bool, who backend.User, why unheard, yes, never, shut ggui.Action) ggui.Widget {
	tell := func(text string) ggui.Widget {
		return widget.Padding(widget.Row(glyph("circle-check", 24), widget.Text(text).Size(16).LineHeight(1.25).Color(strongColor)).
			Gap(16).Align(widget.AlignCenter), 16)
	}
	fill := color.Color(thin(0x97979f, 0x1f))
	if light {
		fill = thin(0xffffff, 0x3d)
	}
	table := widget.Box(widget.Column(
		tell("They won't be notified"),
		widget.Padding(widget.EmptyBox().Height(1).Fill(thin(0x97979f, 0x1f)), 0, 0, 0, 56),
		tell("They will still be "+why.String()),
	).Stretch()).Width(376).Radius(16).Fill(fill)
	words := widget.RichText(
		widget.Span("You "+why.String()+" "), widget.Span(who.Name).Weight(ggui.WeightSemibold), widget.Span(", so just making sure."),
	).Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).Align(.5)
	acts := append([]ggui.Widget{ui.Button("Yes, show profile", yes).Size(ui.ButtonLarge).Radius(8)}, askNever(why, never)...)
	body := widget.Column(
		awayFace(who, why, thin(0x97979f, 0x29)),
		widget.Column(widget.Text("Show Profile?").Size(24).LineHeight(32.0/24).Weight(ggui.WeightSemibold), words).Gap(8).Align(widget.AlignCenter),
		table,
		widget.Column(acts...).Gap(8).Align(widget.AlignCenter),
	).Gap(16).Align(widget.AlignCenter)
	close := ui.ButtonWith(lucide.X.Icon().Size(16), shut).Secondary().Size(ui.ButtonIcon).Name("Close profile")
	// The ghost is of a dark profile whatever the theme, under a veil.
	veiled := widget.Stack(widget.Center(widget.Padding(body, 0, 16))).Under(widget.Opacity(widget.EmptyBox().Fill(theme.Card), .7))
	return frame.window(widget.Box(widget.Stack(veiled).Under(widget.Blur(newGhost(windowGhost), ghostBlur)).
		Over(widget.Align(widget.Padding(close, 8, 8, 0, 0)).Right().Top())).Fill(theme.Card).Border(1, theme.Border))
}

// awayNote says in a profile that its account is not heard from, and for
// an ignored one offers to change that.
func (m *Model) awayNote(who backend.User, look profileLook, pad float64) ggui.Widget {
	return ggui.View(m.unheardNow(who.ID), func(why unheard) ggui.Widget {
		if why == heard {
			return ggui.Empty()
		}
		said := func(text string) *widget.TextWidget {
			return widget.Text(text).Size(14).LineHeight(18.0 / 14).Weight(ggui.WeightSemibold).NoWrap()
		}
		parts := []ggui.Widget{said("You " + why.String() + " them")}
		if why == ignored {
			parts = append(parts, said("\u2022"), ui.ButtonWith(said("Unignore").Color(linkColor), func(ggui.UI) { m.setIgnored(who, false) }).
				Variant(textLink).Pad(0).Radius(0).Name("Unignore"))
		}
		note := widget.Box(widget.Row(parts...).Gap(8).Align(widget.AlignCenter)).Radius(8).Fill(look.glass())
		if look.light {
			return note.Pad(pad-1).Border(1, look.edge())
		}
		return note.Pad(pad)
	})
}

// ghostBlur is how blurred the ghost of a profile is.
const ghostBlur = 5

// ghostPart is a rounded place in the ghost of a profile, where something
// of a profile would be.
type ghostPart struct {
	x, y, w, h, r float64
	ink           color.NRGBA
}

var (
	ghostInk   = color.NRGBA{0x80, 0x84, 0x8e, 61}
	ghostFaint = color.NRGBA{0x97, 0x97, 0x9f, 20}
	ghostCard  = color.NRGBA{0x24, 0x24, 0x29, 255}
)

func ghostOf(ink color.NRGBA, at ...[5]float64) []ghostPart {
	out := make([]ghostPart, len(at))
	for i, p := range at {
		out[i] = ghostPart{p[0], p[1], p[2], p[3], p[4], ink}
	}
	return out
}

// The ghosts are laid out as a profile is: in a small card, in the panel
// beside a conversation, and in a window.
var (
	cardGhost = ghostOf(ghostInk,
		[5]float64{0, 0, 300, 105, 0}, [5]float64{16, 65, 80, 80, 40}, // the banner and the picture
		[5]float64{16, 168, 83, 14, 7}, [5]float64{16, 186, 110, 14, 7}, [5]float64{18, 214, 42, 16, 8}, [5]float64{64, 215, 110, 14, 7},
		[5]float64{16, 244, 268, 132, 8}, [5]float64{24, 252, 110, 14, 7}, [5]float64{24, 274, 36, 36, 4},
		[5]float64{68, 274, 208, 12, 6}, [5]float64{68, 294, 208, 12, 6}, [5]float64{68, 314, 208, 12, 6}, [5]float64{24, 334, 252, 34, 4},
		[5]float64{16, 388, 69, 22, 4}, [5]float64{89, 388, 114, 22, 4}, [5]float64{207, 388, 77, 22, 4}, [5]float64{16, 414, 79, 22, 4}, [5]float64{99, 414, 63, 22, 4},
		[5]float64{22, 392, 57, 14, 7}, [5]float64{95, 392, 102, 14, 7}, [5]float64{213, 392, 65, 14, 7}, [5]float64{22, 418, 67, 14, 7}, [5]float64{105, 418, 51, 14, 7},
		[5]float64{16, 452, 268, 44, 4}, [5]float64{28, 467, 82, 14, 7}, [5]float64{248, 462, 24, 24, 12})
	sideGhost = ghostOf(ghostInk,
		[5]float64{0, 0, 340, 120, 0}, [5]float64{16, 80, 80, 80, 40},
		[5]float64{16, 183, 83, 14, 7}, [5]float64{16, 201, 110, 14, 7},
		[5]float64{16, 227, 308, 132, 8}, [5]float64{24, 235, 110, 14, 7}, [5]float64{24, 257, 36, 36, 4},
		[5]float64{68, 257, 248, 12, 6}, [5]float64{68, 277, 248, 12, 6}, [5]float64{68, 297, 248, 12, 6}, [5]float64{24, 317, 292, 34, 4},
		[5]float64{16, 371, 308, 255, 8}, [5]float64{28, 383, 110, 14, 7}, [5]float64{28, 409, 284, 14, 7}, [5]float64{28, 427, 180, 14, 7},
		[5]float64{28, 453, 110, 14, 7}, [5]float64{28, 479, 284, 14, 7}, [5]float64{28, 497, 180, 14, 7},
		[5]float64{28, 536, 110, 14, 7}, [5]float64{28, 562, 284, 14, 7}, [5]float64{28, 580, 180, 14, 7},
		[5]float64{16, 638, 308, 101, 8}, [5]float64{28, 654, 110, 14, 7}, [5]float64{28, 705, 110, 14, 7}, [5]float64{115, 825, 110, 14, 7})
	windowGhost = append(append(ghostOf(color.NRGBA{0x1a, 0x1a, 0x1e, 255}, [5]float64{-200, -200, 1400, 1400, 0}),
		ghostOf(ghostCard, [5]float64{48, 32, 400, 800, 16},
			[5]float64{480, 56, 60, 35, 12}, [5]float64{564, 56, 129, 35, 12}, [5]float64{717, 56, 129, 35, 12}, [5]float64{480, 115, 100, 16, 8},
			[5]float64{480, 139, 432, 150, 12}, [5]float64{480, 297, 432, 150, 12}, [5]float64{480, 471, 100, 16, 8},
			[5]float64{480, 495, 432, 80, 12}, [5]float64{480, 583, 432, 80, 12}, [5]float64{480, 671, 432, 80, 12}, [5]float64{480, 759, 432, 80, 12})...),
		ghostOf(ghostFaint, [5]float64{48, 32, 400, 120, 0}, [5]float64{80, 102, 100, 100, 50},
			[5]float64{80, 215, 118, 35, 12}, [5]float64{80, 262, 282, 16, 8}, [5]float64{80, 302, 118, 40, 8}, [5]float64{206, 302, 40, 40, 8}, [5]float64{254, 302, 40, 40, 8},
			[5]float64{80, 366, 336, 16, 8}, [5]float64{80, 390, 314, 16, 8}, [5]float64{80, 414, 324, 16, 8}, [5]float64{80, 438, 224, 16, 8},
			[5]float64{80, 478, 76, 16, 8}, [5]float64{80, 502, 314, 16, 8}, [5]float64{80, 542, 99, 16, 8}, [5]float64{80, 566, 314, 16, 8}, [5]float64{80, 590, 336, 16, 8},
			[5]float64{80, 630, 31, 16, 8}, [5]float64{80, 654, 121, 16, 8})...)
)

// ghost draws one from the top left of where it is, as much as fits.
type ghost struct {
	*widget.BoxWidget
	parts []ghostPart
}

func newGhost(parts []ghostPart) *ghost { return &ghost{widget.EmptyBox(), parts} }

func (g *ghost) Paint(dst *ggui.Canvas, r ggui.Rect) {
	for _, p := range g.parts {
		dst.FillRoundRect(ggui.Rct(r.Origin.Add(ggui.Pt(p.x, p.y)), ggui.Size{W: p.w, H: p.h}), p.r, p.ink)
	}
}

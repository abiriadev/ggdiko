package app

import (
	"context"
	"image/color"
	"math"
	"time"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/platform"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// The settings of a server and of a channel take the whole window in
// Discord, unlike those of the client, which float over it: the pages down
// the left, and the shown one in a column beside them.

// The sizes of that window, as measured.
const (
	fullSide   = 264.0 // the list of pages, its padding with it
	fullGutter = 8.0   // the scrollbar beside that
	fullMain   = 800.0 // what the page has before both share the rest
	fullColumn = 740.0 // a page with its padding
	fullPad    = 40.0  // at either side of a page
	fullTop    = 60.0  // over a page, and over the list
	fullClose  = 73.0  // the button that closes, with the room around it
	fullTime   = 200 * time.Millisecond
)

// pageRoom is how wide a page of a whole window is.
type pageRoom int

const (
	// pageColumn is the usual column.
	pageColumn pageRoom = iota
	// pageWide takes all the room there is beside the button that closes.
	pageWide
	// pageBare lays itself out in all the room, from edge to edge.
	pageBare
)

// fullPage is a page of a whole window. act, if any, is what its row does
// in place of showing it, danger marks one that cannot be taken back, and
// note is what the row says at its right.
type fullPage struct {
	note string
	settingsPage
	width  pageRoom
	act    func(shut ggui.Action) ggui.Action
	danger bool
}

// leaving is what a whole window has to say before a page with changes is
// left.
type leaving struct {
	// now is the page's bar of changes, or nil.
	now *ggui.StateValue[*unsaved]
	// shake starts the bar's shaking, harder each time.
	shake *ggui.TimelineValue
	hard  float64
	red   *ggui.StateValue[bool]
	tries int
	// width is how wide the column of a page is.
	width ggui.Source[float64]
}

// unsaved is a page's changes that are not saved yet.
type unsaved struct {
	// there is whether there are any, and busy whether they are being
	// saved.
	there ggui.Source[bool]
	busy  ggui.Source[bool]
	// wrong is whether they cannot be saved as they are.
	wrong       ggui.Source[bool]
	reset, save ggui.Action
	// say is what the bar says in place of that there are changes, bad
	// whether that is of a mistake, and undo the name of reset.
	say  ggui.Source[string]
	bad  ggui.Source[bool]
	undo string
	// free lets one leave without them.
	free bool
	// within has the bar no wider than what is on the page.
	within bool
}

const carefulWords = "Careful \u2014 you have unsaved changes!"

// try does act, unless there are changes that are not saved: then the bar
// that tells of them shakes.
func (l *leaving) try(m *Model, act ggui.Action) ggui.Action {
	return func(u ggui.UI) {
		if now := u.Peek(l.now); now == nil || now.free || !u.Peek(now.there) {
			act(u)
			return
		}
		l.tries++
		l.hard = min(1.4+2*float64(l.tries-1), 8)
		l.shake.Seek(0)
		l.shake.Play()
		u.Set(l.red, true)
		tries := l.tries
		time.AfterFunc(time.Second, func() {
			m.port.Post(func(u ggui.UI) {
				if l.tries == tries {
					u.Set(l.red, false)
				}
			})
		})
	}
}

// hold has the bar tell of the changes of the page that is shown.
func (m *Model) hold(c unsaved) {
	if m.leaving != nil {
		ggui.RunAction(ggui.SetTo(m.leaving.now, &c))
	}
}

// fullWindow shows pages of settings over the whole window. head stands
// over the first of them, and at is the one to begin with, if any.
func (m *Model) fullWindow(head ggui.Widget, all []fullPage, at string) {
	if len(all) == 0 {
		return
	}
	if at == "" {
		at = all[0].name
	}
	page := ggui.State(at)
	m.settingsAt = page
	var shown ggui.OverlayHandle
	there := ggui.State(true)
	leave := &leaving{now: ggui.State((*unsaved)(nil)), red: ggui.State(false)}
	m.leaving = leave
	gone := func(u ggui.UI) {
		u.Set(there, false)
		time.AfterFunc(fullTime, func() { m.port.Post(func(ggui.UI) { shown.Dismiss() }) })
	}

	m.shutSettings = gone

	row := func(p fullPage) ggui.Widget {
		ink, over := ggui.Widget(nil), ggui.Widget(nil)
		if p.mark != "" {
			ink = glyph(p.mark, 20)
		} else {
			ink = p.icon().Size(20)
		}
		if p.act != nil && !p.danger {
			over = lucide.ExternalLink.Icon().Size(16)
		}
		if p.note != "" {
			over = widget.Text(p.note).Size(16).LineHeight(1.25).Weight(ggui.WeightRegular).Color(theme.MutedFg).NoWrap()
		}
		line := []ggui.Widget{ink, widget.Expanded(widget.Text(p.name).Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).NoWrap().Ellipsis())}
		if over != nil {
			line = append(line, over)
		}
		act := leave.try(m, ggui.SetTo(page, p.name))
		if p.act != nil {
			act = p.act(gone)
		}
		button := ui.ButtonWith(widget.Row(line...).Gap(8).Align(widget.AlignCenter), act).Start().Radius(8).Pad(8).Name(p.name)
		if p.danger {
			button.Variant(fullDanger)
		} else {
			on := ggui.Equal(page, p.name)
			button.BindSelected(on).BindVariant(ggui.Map(on, func(on bool) *ui.ButtonVariant {
				if on {
					return rowShown
				}
				return fullQuiet
			}))
		}
		return widget.Padding(widget.Box(button).Height(36), 0, 0, 4, 0)
	}
	rows := []ggui.Widget{widget.Box(widget.Align(head).At(0, .5)).Height(34).Pad(0, 8)}
	group := all[0].group
	for _, p := range all {
		if p.group != group {
			group = p.group
			rows = append(rows, widget.Padding(thinRule(), 8))
			if group != "" && group != noGroup && group != noGroup+noGroup {
				rows = append(rows, widget.Box(widget.Align(widget.Text(group).Style(line18).Color(theme.MutedFg).NoWrap()).At(0, .5)).Height(34).Pad(0, 8))
			}
		}
		rows = append(rows, row(p))
	}
	// What both columns get of a window wider than they need is shared.
	sideWidth := ggui.Map(m.window, func(s ggui.Size) float64 {
		return max(fullSide+fullGutter, math.Floor(fullSide+(s.W-fullSide-fullMain)/2))
	})
	side := widget.Box(widget.Scroll(widget.Padding(widget.Align(
		widget.Box(widget.Column(rows...).Stretch()).Width(fullSide).Pad(fullTop, 6, fullTop, 20)).At(1, 0), 0, fullGutter, 0, 0))).
		BindWidth(sideWidth).Fill(theme.Sidebar)

	room := ggui.Combine(m.window, sideWidth, func(s ggui.Size, side float64) float64 { return s.W - side - fullClose })
	narrow := ggui.Map(room, func(w float64) float64 { return max(460, min(fullColumn, w)) })
	leave.width = narrow
	shut := ui.ButtonWith(widget.Box(widget.Center(lucide.X.Icon().Size(18))).Size(36, 36).Radius(18).Border(2, subtleColor), leave.try(m, gone)).Variant(closeRing).Size(closeSize).Pad(0).Name("Close settings")
	closer := widget.Column(shut, widget.Text("ESC").Size(12).LineHeight(16.0/12).Weight(ggui.WeightSemibold).Color(subtleColor).NoWrap()).
		Gap(6).Align(widget.AlignCenter)
	body := ggui.View(page, func(name string) ggui.Widget {
		ggui.RunAction(ggui.SetTo(leave.now, (*unsaved)(nil)))
		for _, p := range all {
			if p.name != name || p.body == nil {
				continue
			}
			width := ggui.Source[float64](narrow)
			if p.width == pageWide {
				width = room
			}
			inner := p.body(gone)
			if p.width != pageBare {
				inner = columnOf(inner, width)
			}
			// The button follows the edge of the page.
			return widget.Stack(inner).Expand().Over(widget.Row(
				widget.EmptyBox().BindWidth(width), widget.Padding(closer, fullTop, 0, 0, 0),
			).Align(widget.AlignStart))
		}
		return ggui.Empty()
	})
	window := widget.Box(widget.Row(side,
		widget.Expanded(widget.Box(widget.Stack(body).Expand().Over(ggui.Component(func(ggui.Build) ggui.Widget {
			return changesBar(leave, narrow)
		}))).Fill(panelFill).Clip()),
	).Stretch()).Fill(theme.Sidebar)
	m.port.Post(func(u ggui.UI) {
		shown = u.Present(ggui.NewOverlay(ggui.OverlaySpec{
			Layer: ggui.LayerModal, Modal: true, TrapFocus: true,
			OnDismiss: func() {
				if m.leaving == leave {
					m.leaving = nil
				}
			},
			Build: func(func()) ggui.Widget {
				// Escape leaves even with changes, as in Discord.
				return widget.Shortcut(widget.Presence(there, widget.Transition(window).Fade().Scale(1.1).Duration(fullTime).Easing(ggui.EaseOut)),
					ggui.MustChord("escape"), func() { m.port.Post(gone) })
			},
		}))
	})
}

// columnOf is a page in a column, which scrolls with all the room beside it.
func columnOf(page ggui.Widget, width ggui.Source[float64]) ggui.Widget {
	return widget.Scroll(widget.Row(widget.Box(page).BindWidth(width).Pad(fullTop, fullPad, 80, fullPad)))
}

// pageColumn is the usual column for a part of a page that is bare.
func (m *Model) pageColumn(page ggui.Widget) ggui.Widget { return columnOf(page, m.leaving.width) }

// endlessColumn is pageColumn for a page that grows: more is run whenever
// its end is in sight.
func (m *Model) endlessColumn(page ggui.Widget, more ggui.Action) ggui.Widget {
	width := m.leaving.width
	return ggui.Component(func(b ggui.Build) ggui.Widget {
		offset, size, view := ggui.State(0.0), ggui.State(ggui.Size{}), ggui.State(ggui.Size{})
		ended := ggui.Derived(func(r ggui.Read) bool {
			whole, seen := r.Get(size).H, r.Get(view).H
			return seen > 0 && r.Get(offset)+seen >= whole-1
		})
		b.Effect(func(r ggui.Read) ggui.Cleanup {
			r.Get(size) // once more when it has grown and the end is in sight still
			if r.Get(ended) {
				m.port.Post(more)
			}
			return nil
		})
		return widget.Measured(widget.Scroll(widget.Measured(widget.Row(widget.Box(page).BindWidth(width).Pad(fullTop, fullPad, 80, fullPad)), size)).BindOffset(offset), view)
	})
}

// changesBar is the bar at the foot of a page with changes, which springs
// up once there are any, and shakes in red when one tries to leave them.
func changesBar(l *leaving, width ggui.Source[float64]) ggui.Widget {
	const away = 111.0
	l.shake = ggui.Timeline(330 * time.Millisecond)
	there := ggui.Derived(func(r ggui.Read) float64 {
		if now := r.Get(l.now); now != nil && r.Get(now.there) {
			return 1
		}
		return 0
	})
	up := ggui.SpringOf(there).Stiffness(300).Damping(22)
	// The last changes there were stay in the bar as it goes.
	var last *unsaved
	at := ggui.Derived(func(r ggui.Read) ggui.Point {
		p := ggui.Pt(0, (1-r.Get(up))*away)
		if t := r.Get(l.shake); t > 0 && t < 1 {
			step := int(t * 7)
			p.X = l.hard * float64(1-2*(step%2))
			p.Y += l.hard * [...]float64{.1, -.9, .5, -.2, .8, -.6, .3}[step%7] / 2
		}
		return p
	})
	pick := func(calm, alarm color.Color) ggui.Source[color.Color] {
		return ggui.Map(l.red, func(red bool) color.Color {
			if red {
				return alarm
			}
			return calm
		})
	}
	shown := ggui.Derived(func(r ggui.Read) bool { return r.Get(there) > 0 || r.Get(up) > .01 })
	return ggui.If(shown, func() ggui.Widget {
		return ggui.View(l.now, func(now *unsaved) ggui.Widget {
			if now != nil {
				last = now
			}
			if last == nil {
				return ggui.Empty()
			}
			c := *last
			held := ggui.Derived(func(r ggui.Read) bool { return r.Get(c.busy) || c.wrong != nil && r.Get(c.wrong) })
			words := func(text string) *widget.TextWidget {
				return widget.Text(text).Size(16).LineHeight(1.25).Weight(ggui.WeightMedium)
			}
			said := ggui.Widget(words(carefulWords).BindColor(pick(strongColor, alarmText)).NoWrap().Ellipsis())
			if c.say != nil {
				said = ggui.View(c.say, func(text string) ggui.Widget {
					return ggui.View(c.bad, func(bad bool) ggui.Widget {
						if bad {
							return words(text).Weight(ggui.WeightRegular).Color(theme.Destructive).MaxLines(2)
						}
						return words(text).Color(strongColor).NoWrap().Ellipsis()
					})
				})
			}
			side := 20.0
			if c.within {
				side = fullPad
			}
			undo := cmpOr(c.undo, "Reset")
			bar := widget.AnimatedBox(widget.Row(
				widget.Expanded(said),
				ui.Button(undo, c.reset).Variant(linkWords).Size(ui.ButtonSmall).BindDisabled(c.busy).Name(undo),
				ui.Button("Save Changes", c.save).Variant(successButton).Size(ui.ButtonSmall).BindDisabled(held).Name("Save Changes"),
			).Gap(10).Align(widget.AlignCenter)).Height(54).Pad(0, 10, 0, 16).Radius(8).
				BindFill(pick(overlayFill, alarmFill)).BindBorderColor(pick(theme.Border, theme.Destructive)).Border(1, theme.Border).Duration(200 * time.Millisecond)
			shadowed := widget.Box(bar).Radius(8).Shadow(ggui.ShadowStyle{Offset: ggui.Pt(0, 2), Blur: 10, Color: color.NRGBA{A: 0x33}})
			return widget.Align(widget.Opacity(widget.Transform(
				widget.Box(shadowed).BindWidth(width).Pad(0, side, 20, side)).BindOffset(at), 1).
				BindOpacity(ggui.Map(up, func(v float64) float64 { return max(0, min(1, v)) }))).At(0, 1)
		})
	})
}

// The looks of the list of pages and of what stands beside a page.
var (
	fullQuiet = buttonLook("full-row", func(t *theme.Theme) ui.ButtonStyle {
		return ui.ButtonStyle{Hover: rowTint, Label: subtleColor, HoverLabel: strongColor}
	})
	fullDanger = buttonLook("full-danger", func(t *theme.Theme) ui.ButtonStyle {
		return ui.ButtonStyle{Hover: rowTint, Label: t.Destructive, HoverLabel: t.Destructive}
	})
	closeRing = buttonLook("close-ring", func(*theme.Theme) ui.ButtonStyle {
		return ui.ButtonStyle{Hover: rowTint, Label: subtleColor, HoverLabel: strongColor}
	})
	closeSize = ui.NewVariant("close-36", func(*theme.Theme) ui.ButtonSize { return square(36, 18) })
	brandInk  = theme.Var("brand-ink")
	textBrand = theme.Var("text-brand")
	// linkWords is words in the brand's color, underlined under the
	// pointer.
	linkWords = buttonLook("link-words", func(*theme.Theme) ui.ButtonStyle {
		return ui.ButtonStyle{Label: brandInk, HoverLabel: brandInk, Underline: true}
	})
)

// pageTitle is the name of a page, and under it what it is for.
func pageTitle(title, note string) ggui.Widget {
	head := widget.Text(title).Size(20).LineHeight(1.2).Weight(ggui.WeightSemibold).Color(strongColor)
	if note == "" {
		return head
	}
	return widget.Column(head, widget.Text(note).Style(line18).Color(theme.Fg)).Gap(8).Stretch()
}

// parts lays the parts of a page out, with a line between them.
func parts(list ...ggui.Widget) ggui.Widget {
	out := make([]ggui.Widget, 0, 2*len(list))
	for i, p := range list {
		if i > 0 {
			out = append(out, widget.EmptyBox().Height(1).Fill(ruleColor))
		}
		out = append(out, p)
	}
	return widget.Column(out...).Gap(40).Stretch()
}

// fieldset is some settings of one kind, under their name and what is said
// of them.
func fieldset(title, note string, rows ...ggui.Widget) ggui.Widget {
	head := widget.Text(title).Size(20).LineHeight(1.2).Weight(ggui.WeightMedium).Color(strongColor)
	var top ggui.Widget = head
	if note != "" {
		top = widget.Column(head, widget.Text(note).Size(14).LineHeight(18.0/14).Color(theme.Fg)).Gap(4).Stretch()
	}
	return widget.Column(top, widget.Column(rows...).Gap(24).Stretch()).Gap(16).Stretch()
}

// lineSwitch is a choice of a fieldset to turn on or off, a line high.
func lineSwitch(title string, on ggui.Binding[bool]) ggui.Widget {
	return widget.Row(widget.Expanded(label(title, "")), toggle(title, on, nil)).Gap(24).Align(widget.AlignCenter)
}

// web is a link of a text that opens a page of Discord's.
func web(text, url string) widget.TextSpan {
	return widget.Span(text).URL(url).Color(linkColor).OnTap(func() { _ = platform.OpenURL(url) })
}

// thinRule is the faint line between the parts of an older page.
func thinRule() ggui.Widget {
	return widget.Row(widget.Expanded(widget.EmptyBox().Height(1).Fill(rowTint)))
}

// savedForm is a page of settings that are saved together: build shows what
// load read, and once it is not the same any more the window's bar offers
// to save it, or to take it back.
func savedForm[T any](m *Model, what string, load func(context.Context, backend.Session) (T, error), same func(a, b T) bool,
	save func(ctx context.Context, s backend.Session, was, now T) error, build func(now *ggui.StateValue[T]) ggui.Widget) ggui.Widget {
	return ggui.Component(func(ggui.Build) ggui.Widget {
		got := ggui.State(loaded[bool]{loading: true})
		never := func(a, b T) bool { return false }
		var none T
		was, now := ggui.State(none).WithEqual(never), ggui.State(none).WithEqual(never)
		ggui.RunAction(func(ggui.UI) {
			var v T
			m.attempt(func(ctx context.Context, s backend.Session) (err error) {
				v, err = load(ctx, s)
				return err
			}, func(u ggui.UI, err error) {
				next := loaded[bool]{got: true}
				if err != nil {
					next.err = err.Error()
				}
				u.Set(was, v)
				u.Set(now, v)
				u.Set(got, next)
			})
		})
		busy := ggui.State(false)
		m.hold(unsaved{
			there: ggui.Combine(was, now, func(a, b T) bool { return !same(a, b) }),
			busy:  busy,
			reset: func(u ggui.UI) { u.Set(now, u.Peek(was)) },
			save: func(u ggui.UI) {
				a, b := u.Peek(was), u.Peek(now)
				u.Set(busy, true)
				m.attempt(func(ctx context.Context, s backend.Session) error { return save(ctx, s, a, b) }, func(u ggui.UI, err error) {
					u.Set(busy, false)
					if err != nil {
						m.complain(u, "The settings were not saved", err)
						return
					}
					u.Set(was, b)
				})
			},
		})
		return ggui.View(got, func(st loaded[bool]) ggui.Widget {
			if note, ok := pageNote(st, what); ok {
				return note
			}
			return build(now)
		})
	})
}

// of is a part of something that is changed as a whole, to bind a control
// to.
func of[S, T any](now *ggui.StateValue[S], get func(S) T, set func(*S, T)) ggui.Binding[T] {
	return ggui.Bind(
		func(r ggui.Read) T { return get(r.Get(now)) },
		func(u ggui.UI, v T) {
			s := u.Peek(now)
			set(&s, v)
			u.Set(now, s)
		},
	)
}

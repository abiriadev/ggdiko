package app

import (
	"context"
	"fmt"
	"image/color"
	"slices"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/icons"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// auditLog is what the audit log's page has to show.
type auditLog struct {
	loading bool // the first of it
	further bool // what was done before that
	err     string
	list    []backend.AuditEntry
	more    bool // there may be earlier ones
}

// auditPage lists what was done to a server, the latest first, of all or
// of one who did it, and of everything or of one action.
func auditPage(m *Model, guild backend.ID) ggui.Widget {
	return ggui.Component(func(ggui.Build) ggui.Widget {
		have := auditLog{loading: true}
		state := ggui.State(have).WithEqual(func(a, b auditLog) bool { return false })
		// Those who did something are learned as the log is read.
		doers := ggui.State([]backend.ID{0}).WithEqual(slices.Equal)
		names := map[backend.ID]string{0: "All Users"}
		by, action, open := ggui.State(backend.ID(0)), ggui.State(0), ggui.State(backend.ID(0))
		turn := 0
		load := func(u ggui.UI) {
			var before backend.ID
			if n := len(have.list); n > 0 {
				before = have.list[n-1].ID
			}
			turn++
			mine := turn
			which := backend.AuditFilter{By: u.Peek(by), Action: u.Peek(action)}
			u.Set(state, have)
			var got []backend.AuditEntry
			var more bool
			m.attempt(func(ctx context.Context, s backend.Session) (err error) {
				got, more, err = s.AuditLog(ctx, guild, before, which)
				return err
			}, func(u ggui.UI, err error) {
				if mine != turn {
					return // another one is asked for by now
				}
				have.loading, have.further, have.err = false, false, ""
				if err != nil {
					have.err, have.more = sentence(err), false
				} else {
					have.list, have.more = append(have.list, got...), more
					known := slices.Clone(u.Peek(doers))
					for _, e := range got {
						if id := e.By.ID; id.Valid() && names[id] == "" {
							names[id] = cmpOr(e.By.Username, e.By.Name)
							known = append(known, id)
						}
					}
					u.Set(doers, known)
				}
				u.Set(state, have)
			})
		}
		afresh := func(u ggui.UI) {
			have = auditLog{loading: true}
			u.Set(open, 0)
			load(u)
		}
		m.port.Post(load)
		further := func(u ggui.UI) {
			if have.more && !have.further && !have.loading {
				have.further = true
				load(u)
			}
		}
		actions, said := []int{0}, map[int]string{0: "All Actions"}
		for _, a := range backend.AuditActions {
			actions, said[a.ID] = append(actions, a.ID), a.Name
		}
		// Choosing reads the log again.
		whose := ggui.Bind(func(r ggui.Read) backend.ID { return r.Get(by) }, func(u ggui.UI, id backend.ID) { u.Set(by, id); afresh(u) })
		what := ggui.Bind(func(r ggui.Read) int { return r.Get(action) }, func(u ggui.UI, id int) { u.Set(action, id); afresh(u) })
		filters := widget.Row(
			widget.Box(questioned("Filter by User", false, tallSelect(ui.Combobox(whose).BindOptions(doers).Name("Filter by User").Placeholder("Search Members").
				Format(func(id backend.ID) string { return names[id] })))).Width(243),
			widget.Box(questioned("Filter by Action", false, tallSelect(ui.Combobox(what).Options(actions).Name("Filter by Action").Placeholder("Search Actions").
				Format(func(id int) string { return said[id] })))).Width(243),
		).Gap(16)
		body := ggui.View(state, func(st auditLog) ggui.Widget {
			switch {
			case st.loading:
				return widget.Padding(widget.Center(ui.Spinner().Size(32).Name("Loading list")), 40, 0)
			case st.err != "" && len(st.list) == 0:
				return widget.Padding(widget.Center(emptyNote("This is Awkward", "We broke something. Come back later.")), 40, 0)
			case len(st.list) == 0:
				return widget.Padding(widget.Center(widget.Box(emptyNote("No Logs Yet", "Once moderators begin moderating, you can moderate the moderation here.")).MaxWidth(300)), 40, 0)
			}
			rows := make([]ggui.Widget, 0, len(st.list)+1)
			for _, e := range st.list {
				rows = append(rows, auditRow(m, e, open))
			}
			switch {
			case st.err != "":
				rows = append(rows, widget.Text(st.err).Color(theme.Destructive), widget.Row(ui.Button("Retry", func(u ggui.UI) {
					have.more, have.err = true, ""
					further(u)
				}).Secondary()))
			case st.further:
				rows = append(rows, widget.Padding(widget.Center(ui.Spinner().Size(32).Name("Loading list")), 8, 0))
			}
			return widget.Column(rows...).Gap(8).Stretch()
		})
		return m.endlessColumn(widget.Column(
			widget.Row(pageTitle("Audit Log", ""), widget.Spacer(), filters).Gap(8).Align(widget.AlignCenter),
			widget.Padding(thinRule(), 20, 0),
			body,
		).Stretch(), further)
	})
}

// auditInk is the color of something made, ended or changed.
func auditInk(act backend.AuditAct) (*icons.Glyph, color.Color) {
	switch act {
	case backend.AuditMade:
		return lucide.CirclePlus, rgb(0x45a366)
	case backend.AuditEnded:
		return lucide.CircleMinus, rgb(0xda3e44)
	}
	return lucide.RotateCw, rgb(0xfea500)
}

// auditSign is what something was done to, marked with whether it was
// made, ended or changed.
func auditSign(action int) ggui.Widget {
	act, on := backend.AuditKind(action)
	return auditSignOf(act, on)
}

// auditSignOf is that of a part of an entry, which may have been made where
// the whole was changed.
func auditSignOf(act backend.AuditAct, on backend.AuditTarget) ggui.Widget {
	mark, ink := auditInk(act)
	what := map[backend.AuditTarget]string{
		backend.AuditServer: "info", backend.AuditChannel: "lines", backend.AuditMember: "user", backend.AuditRole: "shield-user",
		backend.AuditOnboarding: "guide", backend.AuditIntegration: "puzzle", backend.AuditWebhook: "apps",
		backend.AuditEmoji: "emoji", backend.AuditSticker: "sticker", backend.AuditStage: "stage", backend.AuditEvent: "events",
		backend.AuditThread: "thread", backend.AuditCommand: "slant", backend.AuditHome: "house",
		backend.AuditSound: "sound", backend.AuditMessage: "chat", backend.AuditBlocked: "shield",
	}[on]
	var sign ggui.Widget = glyph(cmpOr(what, "lines"), 20).Color(subtleColor)
	switch on {
	case backend.AuditInvite:
		sign = lucide.Link.Icon().Size(20).Color(subtleColor)
	case backend.AuditAutoMod:
		sign = lucide.Bot.Icon().Size(20).Color(subtleColor)
	}
	return widget.Box(widget.Stack(
		widget.Align(sign).Left().Top(),
		widget.Align(widget.Box(widget.Center(mark.Icon().Size(10).Color(ink))).Size(13, 13).Radius(6.5).Fill(theme.Card)).Bottom().Right(),
	)).Size(24, 24)
}

// auditWords are words of the log in a line.
func (m *Model) auditWords(words []backend.AuditWord) []widget.TextSpan {
	out := make([]widget.TextSpan, 0, len(words))
	for _, w := range words {
		if w.Dot != 0 {
			out = append(out, widget.WidgetSpan(widget.Box(widget.EmptyBox()).Size(12, 12).Radius(3).Fill(rgb(w.Dot&0xffffff))).Alt(fmt.Sprintf("#%06X", w.Dot&0xffffff)))
			continue
		}
		text := w.Text
		if !w.At.IsZero() {
			text = m.calendar(w.At)
		}
		span := widget.Span(text)
		if w.Strong {
			span = span.Weight(ggui.WeightMedium).Color(strongColor)
		}
		out = append(out, span)
	}
	return out
}

// auditPlain is the same without what stands out.
func (m *Model) auditPlain(words []backend.AuditWord) string {
	out := ""
	for _, w := range words {
		if !w.At.IsZero() {
			w.Text = m.calendar(w.At)
		}
		out += w.Text
	}
	return out
}

// auditParts are the parts of a detail, under it: names after a dot each, or
// what became of each thing with the sign of it.
func (m *Model) auditParts(list []backend.AuditPart, action int) []ggui.Widget {
	_, on := backend.AuditKind(action)
	if len(list) == 0 {
		return nil
	}
	line := func(p backend.AuditPart, height float64) ggui.Widget {
		return widget.RichText(m.auditWords(p.Text)...).Size(16).LineHeight(height).Color(theme.Fg)
	}
	var out []ggui.Widget
	if on != backend.AuditOnboarding {
		for _, p := range list {
			out = append(out, widget.Padding(widget.Row(
				widget.EmptyBox().Size(4, 4).Radius(2).Fill(theme.MutedFg), widget.Flexible(line(p, 1)),
			).Gap(8).Align(widget.AlignCenter), 8, 0, 0, 0))
		}
		return out
	}
	for _, p := range list {
		switch {
		case p.Signed:
			out = append(out, widget.Row(auditSignOf(p.Act, on), widget.Expanded(widget.Padding(line(p, 1.25), 4, 0, 0, 0))).Gap(8))
		case p.Deeper:
			out = append(out, widget.Padding(line(p, 1.25), 0, 0, 0, 40))
		default:
			out = append(out, line(p, 1.25))
		}
	}
	if action == 190 || action == 191 {
		return out // those of the Server Guide have no room around them
	}
	return []ggui.Widget{widget.Padding(widget.Column(out...).Stretch(), 12, 0, 11, 0)}
}

// auditRow is something that was done: who did what and when, and once it
// is opened, one at a time, the details, numbered as Discord has them.
func auditRow(m *Model, e backend.AuditEntry, open *ggui.StateValue[backend.ID]) ggui.Widget {
	act, on := backend.AuditKind(e.Action)
	when := m.calendar(e.ID.Time())
	if last := m.calendar(e.Last.Time()); e.Last.Valid() && last != when {
		when += "\u2014" + last
	}
	row := []ggui.Widget{auditSign(e.Action)}
	if on == backend.AuditBlocked {
		row = append(row, widget.Box(widget.Center(glyph("tools", 24).Color(color.White))).Size(40, 40).Radius(20).Fill(theme.Primary))
	} else if e.By.ID.Valid() {
		row = append(row, picture(e.By.AvatarURL, e.By.Name, 40, 20))
	}
	row = append(row, widget.Expanded(widget.Column(
		widget.RichText(m.auditWords(e.Text)...).Size(16).LineHeight(1.25).MaxLines(1).Weight(ggui.WeightRegular).Color(theme.Fg),
		widget.Text(when).Size(14).LineHeight(18.0/14).Weight(ggui.WeightRegular).Color(theme.MutedFg),
	).Stretch()))
	mine := ggui.Equal(open, e.ID)
	if len(e.Changes) > 0 {
		row = append(row, ggui.View(mine, func(on bool) ggui.Widget {
			if on {
				return lucide.ChevronDown.Icon().Size(24).Color(theme.Fg)
			}
			return lucide.ChevronRight.Icon().Size(24).Color(theme.Fg)
		}))
	}
	look := ggui.Map(mine, func(on bool) *ui.ButtonVariant {
		if on {
			return rowShown
		}
		return bareLook
	})
	head := ui.ButtonWith(widget.Row(row...).Gap(10).Align(widget.AlignCenter), func(u ggui.UI) {
		switch {
		case len(e.Changes) == 0:
		case u.Peek(open) == e.ID:
			u.Set(open, 0)
		default:
			u.Set(open, e.ID)
		}
	}).BindVariant(look).Start().Pad(10, 20, 10, 10).Radius(4).Name(m.auditPlain(e.Text))
	_, ink := auditInk(act)
	body := ggui.If(mine, func() ggui.Widget {
		lines := make([]ggui.Widget, len(e.Changes))
		for i, c := range e.Changes {
			said := []ggui.Widget{widget.RichText(m.auditWords(c.Text)...).Size(16).LineHeight(1)}
			said = append(said, m.auditParts(c.List, e.Action)...)
			lines[i] = widget.Row(
				widget.Box(widget.Text(fmt.Sprintf("%02d", c.No)+" \u2014").Size(12).LineHeight(16.0/12).Weight(ggui.WeightBold).Font(ggui.DefaultMonoFont()).Color(ink).NoWrap()).Height(16),
				widget.Expanded(widget.Column(said...).Stretch()),
			).Gap(10).Align(widget.AlignStart)
		}
		return widget.Padding(widget.Column(lines...).Gap(9).Stretch(), 10, 8, 10, 48)
	})
	return widget.Box(widget.Column(head, body).Stretch()).Pad(4).Radius(8).Fill(theme.Card).Border(1, theme.Border)
}

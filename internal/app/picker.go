package app

import (
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/icons"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/emoji"
)

// The sizes of the panel emoji, stickers and GIFs are chosen from, as
// Discord's is measured.
const (
	pickerWidth   = 498.0
	pickerHeight  = 486.0
	pickerColumns = 9
	pickerCell    = 48.0
	pickerGlyph   = 32.0
	pickerRail    = 48.0
	// railStep is from one mark on the rail to the next.
	railStep = 40.0
	// pickerResults is how many emoji a search of the picker shows.
	pickerResults = 72
)

// pickerTab is one of the panel's kinds of thing to choose.
type pickerTab int

const (
	tabGIFs pickerTab = iota
	tabStickers
	tabEmoji
)

// picks are what is done with a thing chosen in the panel. A kind with
// nothing to do with it has no tab.
type picks struct {
	gif     func(ggui.UI, backend.GIF)
	sticker func(ggui.UI, backend.Sticker)
	emoji   func(ggui.UI, backend.Emoji)
}

// pickerEmoji is an emoji in the picker and what it is called there.
type pickerEmoji struct {
	Emoji backend.Emoji
	Label string
	// From is the server a custom emoji is of, as the picker names it.
	From string
}

// pickerRow is one row of the picker: the heading of a group, or some of
// its emoji.
type pickerRow struct {
	Key     string
	Heading string
	Emojis  []pickerEmoji
	// Title and Icon head a server's group with its name and picture,
	// and Server is whether the group is a server's.
	Title, Icon string
	Server      bool
	// Folded is whether the group's emoji are put away.
	Folded bool
}

// Equal reports whether two rows show the same, which one of a search often
// does after another key.
func (a pickerRow) Equal(b pickerRow) bool {
	return a.Key == b.Key && a.Heading == b.Heading && a.Title == b.Title && a.Icon == b.Icon &&
		a.Server == b.Server && a.Folded == b.Folded && slices.Equal(a.Emojis, b.Emojis)
}

// pickerRows lays groups of emoji out in rows: each group under its
// heading, the custom emoji of the server first. With a query it is the
// emoji whose names match, under no heading.
func pickerRows(query string, custom []emojiGroup, folded ...map[string]bool) []pickerRow {
	var rows []pickerRow
	away := map[string]bool{}
	if len(folded) > 0 {
		away = folded[0]
	}
	var head pickerRow
	group := func(name, key string, emojis []pickerEmoji) {
		if len(emojis) == 0 {
			return
		}
		key = cmpOr(key, name)
		if name != "" {
			head.Key, head.Heading, head.Folded = key, name, away[key]
			rows = append(rows, head)
			if away[key] {
				return
			}
		}
		for at := 0; at < len(emojis); at += pickerColumns {
			rows = append(rows, pickerRow{
				Key:    key + "/" + strconv.Itoa(at),
				Emojis: emojis[at:min(at+pickerColumns, len(emojis))],
			})
		}
	}
	query = strings.ToLower(strings.Trim(strings.TrimSpace(query), ":"))
	var found []pickerEmoji
	for _, g := range custom {
		var own []pickerEmoji
		for _, e := range g.emojis {
			if query == "" || strings.Contains(strings.ToLower(e.Name), query) {
				own = append(own, pickerEmoji{Emoji: e, Label: ":" + e.Name + ":", From: g.name})
			}
		}
		if query == "" {
			head = pickerRow{Title: g.title, Icon: g.icon, Server: true}
			group(g.name, g.key, own)
		}
		found = append(found, own...)
	}
	if query != "" {
		for _, e := range emoji.Search(query, pickerResults) {
			found = append(found, pickerEmoji{Emoji: backend.Emoji{Name: e.Glyph}, Label: e.Name})
		}
		group("", "", found)
		return rows
	}
	head = pickerRow{}
	for _, g := range emoji.Groups() {
		list := make([]pickerEmoji, len(g.Emojis))
		for i, e := range g.Emojis {
			list[i] = pickerEmoji{Emoji: backend.Emoji{Name: e.Glyph}, Label: e.Name}
		}
		group(g.Name, "", list)
	}
	return rows
}

// pickerSearch is the field over a tab of the panel.
func pickerSearch(query *ggui.StateValue[string], name, placeholder string) ggui.Widget {
	return widget.Padding(widget.Box(widget.Row(
		lucide.Search.Icon().Size(16).Color(subtleColor),
		// Typing searches at once, as in Discord.
		widget.Expanded(widget.AutoFocus(widget.TextInput(query).Lines(1).Name(name).Placeholder(placeholder).Style(ggui.TextStyle{Size: 16}))),
	).Gap(10).Align(widget.AlignCenter)).Height(40).Pad(0, 12).Radius(8).Fill(theme.Bg).Border(1, theme.Border), 0, 16, 12, 16)
}

// pickerHeading is the name over a part of a tab's list: its mark, its
// name, and the arrow that says whether it is open. A tap folds it, as in
// Discord.
func pickerHeading(mark ggui.Widget, name string, folded bool, toggle ggui.Action) ggui.Widget {
	arrow := lucide.ChevronDown.Icon()
	if folded {
		arrow = lucide.ChevronRight.Icon()
	}
	return ui.ButtonWith(widget.Row(
		mark,
		widget.Flexible(widget.Text(name).Size(12).Weight(ggui.WeightSemibold).Color(theme.MutedFg).NoWrap().Ellipsis()),
		arrow.Size(14).Color(theme.MutedFg),
	).Gap(6).Align(widget.AlignCenter), toggle).Ghost().Pad(2, 4).Radius(4).Name("Fold " + name)
}

// pickerRailOf is the rail beside a tab's list: a button for each part of
// it. Only the buttons in sight are made, so that a hundred servers cost no
// more than the dozen that fit.
func pickerRailOf[T any](src ggui.Source[[]T], key func(T) string, button func(T) ggui.Widget) ggui.Widget {
	list := widget.VirtualList(src, key, func(_ ggui.Build, _ string, of ggui.Source[T]) ggui.Widget {
		return ggui.View(of, func(of T) ggui.Widget { return widget.Padding(widget.Center(button(of)), 0, 0, 4, 0) })
	}).EstimatedExtent(railStep)
	return widget.Box(widget.Scroll(list)).Width(pickerRail).Pad(4, 0).Fill(theme.Bg)
}

// railButton is one mark on the rail.
func railButton(mark ggui.Widget, name, says string, tap ggui.Action) ggui.Widget {
	return ui.Tooltip(ui.ButtonWith(mark, tap).Ghost().Size(ui.ButtonIcon).Name(name), says)
}

// serverMark is a server's picture as the picker shows it, small beside
// a heading and larger on the rail.
func serverMark(icon, name string, size float64) ggui.Widget {
	return picture(icon, name, size, size/3)
}

// railMark is one mark on the rail of the emoji: a group, or with no
// heading the line between the servers and Discord's groups.
type railMark struct {
	key, heading, title, icon string
	server                    bool
}

// toggled is set with one name more, or one less.
func toggled(set map[string]bool, name string) map[string]bool {
	out := maps.Clone(set)
	if out == nil {
		out = map[string]bool{}
	}
	if out[name] {
		delete(out, name)
	} else {
		out[name] = true
	}
	return out
}

// pickerInspector is the foot of a tab: what the pointer is over, larger,
// with its name and where it is from.
func pickerInspector(face ggui.Widget, name, from string) ggui.Widget {
	lines := []ggui.Widget{widget.Text(name).Size(16).Weight(ggui.WeightSemibold).NoWrap().Ellipsis()}
	if from != "" {
		lines = append(lines, widget.Text("from "+from).Size(12).Color(theme.MutedFg).NoWrap().Ellipsis())
	}
	return widget.Box(widget.Row(
		widget.Box(widget.Center(face)).Size(32, 32),
		widget.Expanded(widget.Column(lines...).Stretch()),
	).Gap(8).Align(widget.AlignCenter)).Height(48).Pad(0, 16).Fill(theme.Bg)
}

// groupIcon is the mark of a group of emoji on the rail beside them.
func groupIcon(name string) *icons.Widget {
	switch {
	case strings.Contains(name, "People"):
		return lucide.UserRound.Icon()
	case strings.Contains(name, "Animals"):
		return lucide.Leaf.Icon()
	case strings.Contains(name, "Food"):
		return lucide.Utensils.Icon()
	case strings.Contains(name, "Travel"):
		return lucide.Plane.Icon()
	case strings.Contains(name, "Activities"):
		return lucide.Gamepad2.Icon()
	case strings.Contains(name, "Objects"):
		return lucide.Lightbulb.Icon()
	case strings.Contains(name, "Symbols"):
		return lucide.Heart.Icon()
	case strings.Contains(name, "Flags"):
		return lucide.Flag.Icon()
	case name == thisServer:
		return lucide.Star.Icon()
	case name == "Smileys & Emotion" || name == "":
		return lucide.FaceSlightlySmiling.Icon()
	}
	// Another server's emoji.
	return lucide.Server.Icon()
}

// emojiPicker is the tab emoji are chosen from: a search field over every
// emoji by group, the groups down a rail beside them, and at the foot the
// one the pointer is over. pick is told the one chosen.
func emojiPicker(m *Model, pick func(ggui.UI, backend.Emoji)) ggui.Widget {
	return ggui.Component(func(ggui.Build) ggui.Widget {
		query := ggui.State("")
		folded := ggui.State(map[string]bool(nil)).WithEqual(maps.Equal[map[string]bool])
		// What there is changes with the server, not with what is typed.
		groups := ggui.Derived(func(r ggui.Read) []emojiGroup {
			r.Get(m.Changes)
			return m.emojiGroups(r.Get(m.Guild))
		}).WithEqual(func(a, b []emojiGroup) bool { return slices.EqualFunc(a, b, emojiGroup.Equal) })
		rows := ggui.Derived(func(r ggui.Read) []pickerRow {
			return pickerRows(r.Get(query), r.Get(groups), r.Get(folded))
		})
		none := ggui.IsEmpty(rows)
		over := ggui.State(pickerEmoji{})
		scroll := &widget.ScrollController{}

		list := widget.VirtualList(rows, func(r pickerRow) string { return r.Key },
			func(_ ggui.Build, _ string, row ggui.Source[pickerRow]) ggui.Widget {
				return ggui.View(row, func(row pickerRow) ggui.Widget {
					if row.Heading != "" {
						var mark ggui.Widget = groupIcon(row.Heading).Size(16).Color(theme.MutedFg)
						if row.Server {
							mark = serverMark(row.Icon, cmpOr(row.Title, row.Heading), 16)
						}
						return widget.Box(widget.Align(pickerHeading(mark, cmpOr(row.Title, row.Heading), row.Folded, func(u ggui.UI) {
							u.Set(folded, toggled(u.Peek(folded), row.Key))
						})).Left().Bottom()).Height(pickerCell).Pad(0, 4, 6, 4)
					}
					cells := make([]ggui.Widget, len(row.Emojis))
					for i, e := range row.Emojis {
						cells[i] = widget.Within(
							ui.ButtonWith(widget.Center(emojiGlyph(e.Emoji, pickerGlyph)), func(u ggui.UI) { pick(u, e.Emoji) }).
								Ghost().Pad(0).Radius(4).Name(e.Label),
						).OnHover(func(on bool) {
							if on {
								ggui.RunAction(ggui.SetTo(over, e))
							}
						})
						cells[i] = widget.Box(cells[i]).Size(pickerCell, pickerCell)
					}
					return widget.Row(cells...)
				})
			}).ItemExtent(pickerCell)

		// The servers come first on the rail, by their pictures, and a line
		// sets them off from Discord's own groups.
		marks := ggui.Map(groups, func(groups []emojiGroup) []railMark {
			var out []railMark
			for _, g := range groups {
				out = append(out, railMark{key: g.key, heading: g.name, title: g.title, icon: g.icon, server: true})
			}
			if len(out) > 0 {
				out = append(out, railMark{})
			}
			for _, g := range emoji.Groups() {
				out = append(out, railMark{key: g.Name, heading: g.Name})
			}
			return out
		})
		rail := pickerRailOf(marks, func(k railMark) string { return k.key }, func(k railMark) ggui.Widget {
			if k.heading == "" {
				return widget.Box(ui.Divider()).Width(28)
			}
			var mark ggui.Widget = groupIcon(k.heading).Size(20).Color(subtleColor)
			if k.server {
				mark = serverMark(k.icon, cmpOr(k.title, k.heading), 28)
			}
			return railButton(mark, "Go to "+k.heading, cmpOr(k.title, k.heading), func(u ggui.UI) {
				// The rows are all of one height.
				if i := slices.IndexFunc(u.Peek(rows), func(row pickerRow) bool { return row.Heading != "" && row.Key == k.key }); i >= 0 {
					scroll.JumpTo(float64(i) * pickerCell)
				}
			})
		})
		foot := ggui.View(over, func(e pickerEmoji) ggui.Widget {
			if e.Label == "" {
				return pickerInspector(lucide.FaceSlightlySmiling.Icon().Size(24).Color(theme.MutedFg), "Pick an emoji", "")
			}
			from := e.From
			if from == thisServer {
				from = "this server"
			}
			name := e.Label
			if !strings.HasPrefix(name, ":") {
				name = ":" + strings.ReplaceAll(name, " ", "_") + ":"
			}
			return pickerInspector(emojiGlyph(e.Emoji, 24), name, from)
		})

		return widget.Column(
			pickerSearch(query, "Search emoji", "Find the perfect emoji"),
			widget.Expanded(widget.Row(
				rail,
				widget.Expanded(widget.Stack(widget.Scroll(list).Controller(scroll)).Over(
					ggui.If(none, func() ggui.Widget {
						return widget.Center(ui.Caption("No emoji found."))
					}), ggui.EdgeInsets{},
				)),
			).Stretch()),
			ui.Divider(),
			foot,
		).Stretch()
	})
}

// expressionPicker is the panel GIFs, stickers and emoji are chosen from,
// each under its tab as in Discord. It opens at first.
func expressionPicker(m *Model, first pickerTab, p picks) ggui.Widget {
	tab := ggui.State(first)
	var heads []ggui.Widget
	head := func(t pickerTab, name string) {
		on := ggui.Equal(tab, t)
		heads = append(heads, ui.ButtonWith(widget.Text(name).Size(14).Weight(ggui.WeightSemibold).NoWrap(), ggui.SetTo(tab, t)).
			BindVariant(ggui.Map(on, func(on bool) *ui.ButtonVariant {
				if on {
					return rowShown
				}
				return rowQuiet
			})).Pad(6, 12).Radius(8).Name(name+" tab").BindSelected(on))
	}
	if p.gif != nil {
		head(tabGIFs, "GIFs")
	}
	if p.sticker != nil {
		head(tabStickers, "Stickers")
	}
	if p.emoji != nil {
		head(tabEmoji, "Emoji")
	}
	body := ggui.View(tab, func(t pickerTab) ggui.Widget {
		switch {
		case t == tabGIFs && p.gif != nil:
			return gifPicker(m, p.gif)
		case t == tabStickers && p.sticker != nil:
			return stickerPicker(m, p.sticker)
		}
		return emojiPicker(m, p.emoji)
	})
	parts := []ggui.Widget{widget.Expanded(body)}
	if len(heads) > 1 {
		parts = append([]ggui.Widget{widget.Padding(widget.Row(heads...).Gap(8), 0, 16)}, parts...)
	}
	return widget.Box(widget.Column(parts...).Gap(12).Stretch()).Size(pickerWidth, pickerHeight).Pad(16, 0, 0, 0)
}

// pickerButton is a button that opens the panel beside it, at a tab.
// open, if not nil, follows whether it is open.
func pickerButton(m *Model, face ggui.Widget, name string, open *ggui.StateValue[bool], first pickerTab, p picks) *ui.PopoverWidget {
	if open == nil {
		open = ggui.State(false)
	}
	// On the client's own port: work begun from the panel's would be
	// given up as the panel closes.
	if pick := p.gif; pick != nil {
		p.gif = func(u ggui.UI, g backend.GIF) {
			u.Set(open, false)
			m.port.Post(func(u ggui.UI) { pick(u, g) })
		}
	}
	if pick := p.sticker; pick != nil {
		p.sticker = func(u ggui.UI, s backend.Sticker) {
			u.Set(open, false)
			m.port.Post(func(u ggui.UI) { pick(u, s) })
		}
	}
	if pick := p.emoji; pick != nil {
		p.emoji = func(u ggui.UI, e backend.Emoji) {
			u.Set(open, false)
			m.port.Post(func(u ggui.UI) { pick(u, e) })
		}
	}
	popover := ui.PopoverWith(face, ggui.If(open, func() ggui.Widget { return expressionPicker(m, first, p) })).
		BindOpen(open).Name(name).Side(widget.PopupTop).Align(widget.PopupEnd).Width(pickerWidth).Pad(0)
	popover.Trigger().Variant(composeTool).Size(tool32)
	return popover
}

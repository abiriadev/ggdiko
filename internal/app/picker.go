package app

import (
	"strconv"
	"strings"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/emoji"
)

const (
	pickerColumns = 8
	pickerCell    = 36.0
	pickerWidth   = pickerColumns*pickerCell + 24
	pickerHeight  = 300.0
	// pickerResults is how many emoji a search of the picker shows.
	pickerResults = 64
)

// pickerEmoji is an emoji in the picker and what it is called there.
type pickerEmoji struct {
	Emoji backend.Emoji
	Label string
}

// pickerRow is one row of the picker: the heading of a group, or some of
// its emoji.
type pickerRow struct {
	Key     string
	Heading string
	Emojis  []pickerEmoji
}

// pickerRows lays groups of emoji out in rows: each group under its
// heading, the custom emoji of the server first. With a query it is the
// emoji whose names match, under no heading.
func pickerRows(query string, custom []backend.Emoji) []pickerRow {
	var rows []pickerRow
	group := func(name string, emojis []pickerEmoji) {
		if len(emojis) == 0 {
			return
		}
		if name != "" {
			rows = append(rows, pickerRow{Key: name, Heading: name})
		}
		for at := 0; at < len(emojis); at += pickerColumns {
			rows = append(rows, pickerRow{
				Key:    name + "/" + strconv.Itoa(at),
				Emojis: emojis[at:min(at+pickerColumns, len(emojis))],
			})
		}
	}
	query = strings.ToLower(strings.Trim(strings.TrimSpace(query), ":"))
	var own []pickerEmoji
	for _, e := range custom {
		if query == "" || strings.Contains(strings.ToLower(e.Name), query) {
			own = append(own, pickerEmoji{Emoji: e, Label: ":" + e.Name + ":"})
		}
	}
	if query != "" {
		found := own
		for _, e := range emoji.Search(query, pickerResults) {
			found = append(found, pickerEmoji{Emoji: backend.Emoji{Name: e.Glyph}, Label: e.Name})
		}
		group("", found)
		return rows
	}
	group("This Server", own)
	for _, g := range emoji.Groups() {
		list := make([]pickerEmoji, len(g.Emojis))
		for i, e := range g.Emojis {
			list[i] = pickerEmoji{Emoji: backend.Emoji{Name: e.Glyph}, Label: e.Name}
		}
		group(g.Name, list)
	}
	return rows
}

// emojiPicker is the panel emoji are chosen from: a search field over
// every emoji by group. pick is told the one chosen.
func emojiPicker(m *Model, pick func(ggui.UI, backend.Emoji)) ggui.Widget {
	return ggui.Component(func(ggui.Build) ggui.Widget {
		query := ggui.State("")
		rows := ggui.Derived(func(r ggui.Read) []pickerRow {
			return pickerRows(r.Get(query), m.CustomEmojis(r.Get(m.Guild)))
		})
		none := ggui.Map(rows, func(rows []pickerRow) bool { return len(rows) == 0 })

		list := widget.VirtualList(rows, func(r pickerRow) string { return r.Key },
			func(_ ggui.Build, _ string, row ggui.Source[pickerRow]) ggui.Widget {
				return ggui.View(row, func(row pickerRow) ggui.Widget {
					if row.Heading != "" {
						return widget.Box(widget.Align(ui.Caption(row.Heading)).Left().Bottom()).Height(pickerCell).Pad(0, 4, 4, 4)
					}
					cells := make([]ggui.Widget, len(row.Emojis))
					for i, e := range row.Emojis {
						cells[i] = ui.Tooltip(
							ui.ButtonWith(emojiGlyph(e.Emoji, 20), func(u ggui.UI) { pick(u, e.Emoji) }).
								Ghost().Size(ui.ButtonIcon).Name(e.Label),
							e.Label,
						)
					}
					return widget.Row(cells...)
				})
			}).ItemExtent(pickerCell)

		return widget.Box(widget.Column(
			ui.TextField(query).Placeholder("Search emoji").Name("Search emoji"),
			widget.Box(widget.Stack(widget.Scroll(list)).Over(
				ggui.If(none, func() ggui.Widget {
					return widget.Center(ui.Caption("No emoji found."))
				}), ggui.EdgeInsets{},
			)).Height(pickerHeight),
		).Gap(8).Stretch()).Width(pickerWidth)
	})
}

// pickerButton is a button that opens a picker beside it. open, if not
// nil, follows whether it is open.
func pickerButton[T any](m *Model, face ggui.Widget, name string, open *ggui.StateValue[bool],
	picker func(*Model, func(ggui.UI, T)) ggui.Widget, pick func(ggui.UI, T)) *ui.PopoverWidget {
	if open == nil {
		open = ggui.State(false)
	}
	popover := ui.PopoverWith(face, ggui.If(open, func() ggui.Widget {
		return picker(m, func(u ggui.UI, e T) {
			u.Set(open, false)
			// On the client's own port: work begun from the picker's
			// would be given up as the picker closes.
			m.port.Post(func(u ggui.UI) { pick(u, e) })
		})
	})).BindOpen(open).Name(name).Side(widget.PopupTop).Align(widget.PopupEnd).Width(pickerWidth + 24)
	popover.Trigger().Ghost().Size(ui.ButtonIconSmall)
	return popover
}

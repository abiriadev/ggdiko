package app

import (
	"image/color"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/emoji"
)

// The sizes of the panel emoji, stickers and GIFs are chosen from, as
// Discord's is measured.
const (
	pickerWidth    = 498.0
	pickerHeight   = 486.0
	pickerColumns  = 9
	pickerCell     = 48.0
	pickerGlyph    = 38.0
	pickerHead     = 32.0
	pickerGap      = 12.0 // under a group
	pickerRail     = 48.0
	railButtonSize = 32.0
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
	// shut closes the panel.
	shut ggui.Action
	// reaction is true where the emoji becomes a reaction.
	reaction bool
}

// pickerEmoji is an emoji in the picker and what it is called there.
type pickerEmoji struct {
	Emoji backend.Emoji
	Label string
	// Code is what it is called between colons, and Plain a Unicode emoji,
	// which may come in tones of skin.
	Code  string
	Plain emoji.Emoji
	// From is the server a custom emoji is of, as the picker names it.
	From string
	// Locked is whether it takes Nitro to use it here.
	Locked bool
}

// Equal reports whether two are the same emoji under one name. Its name
// says all there is of a Unicode emoji.
func (e pickerEmoji) Equal(o pickerEmoji) bool {
	return e.Emoji == o.Emoji && e.Label == o.Label && e.Code == o.Code && e.From == o.From && e.Locked == o.Locked
}

// customEmoji is an emoji of a server.
func customEmoji(e backend.Emoji, from string, locked bool) pickerEmoji {
	return pickerEmoji{Emoji: e, Label: ":" + e.Name + ":", Code: ":" + e.Name + ":", From: from, Locked: locked}
}

// plainQuery is what a search looks for.
func plainQuery(query string) string {
	return strings.ToLower(strings.Trim(strings.TrimSpace(query), ":"))
}

func plainEmoji(e emoji.Emoji) pickerEmoji {
	return pickerEmoji{Emoji: backend.Emoji{Name: e.Glyph}, Label: e.Name, Code: ":" + e.Codes[0] + ":", Plain: e}
}

// toned is the emoji in a tone of skin, if it comes in any.
func (e pickerEmoji) toned(tone int) backend.Emoji {
	if e.Emoji.ID.Valid() {
		return e.Emoji
	}
	return backend.Emoji{Name: e.Plain.Toned(tone)}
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
	// Top is whether it is the first of all.
	Top bool
	// Folded is whether the group's emoji are put away.
	Folded bool
	// Locked is whether it takes Nitro to use what is in the row. Lead is
	// set of the first such row, over which the lock is, and End of the one
	// that ends them.
	Locked, Lead, End bool
	// More is the key of the group whose other emoji the last cell of the
	// row shows.
	More string
}

// high is the height of the row.
func (r pickerRow) high() float64 {
	switch {
	case r.End:
		return lockedEnd
	case r.Heading == "":
		return pickerCell
	case r.Lead:
		return lockedLead + 1 + pickerGap + pickerHead
	case r.Top:
		return pickerHead
	}
	return pickerGap + pickerHead
}

// Equal reports whether two rows show the same, which one of a search often
// does after another key.
func (a pickerRow) Equal(b pickerRow) bool {
	return a.Key == b.Key && a.Heading == b.Heading && a.Title == b.Title && a.Icon == b.Icon &&
		a.Server == b.Server && a.Top == b.Top && a.Folded == b.Folded && a.Locked == b.Locked && a.Lead == b.Lead &&
		a.End == b.End && a.More == b.More && slices.EqualFunc(a.Emojis, b.Emojis, pickerEmoji.Equal)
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
	query = plainQuery(query)
	var found []pickerEmoji
	for _, g := range custom {
		var own []pickerEmoji
		for i, e := range slices.Concat(g.emojis, g.locked) {
			if query == "" || strings.Contains(strings.ToLower(e.Name), query) {
				own = append(own, customEmoji(e, g.name, i >= len(g.emojis)))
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
			found = append(found, plainEmoji(e))
		}
		group("", "", found)
		return rows
	}
	head = pickerRow{}
	for _, g := range emoji.Groups() {
		list := make([]pickerEmoji, len(g.Emojis))
		for i, e := range g.Emojis {
			list[i] = plainEmoji(e)
		}
		group(g.Name, "", list)
	}
	return rows
}

// frequent is the name of the group of the emoji used most.
const frequent = "Frequently Used"

// favored is that of the favorites.
const favored = "Favorites"

// firstEmoji are the emoji Discord counts as used by who has used none.
var firstEmoji = []string{"thumbsup", "eyes", "laughing", "watermelon", "fork_and_knife", "yum", "weary", "tired_face", "poop", "100"}

// frequentEmoji are the emoji used most, by how often each was: a Unicode
// emoji under its first name, a server's under its ID.
func frequentEmoji(uses map[string]int, custom []emojiGroup) []pickerEmoji {
	keys := slices.Collect(maps.Keys(uses))
	slices.SortFunc(keys, func(a, b string) int {
		if uses[a] != uses[b] {
			return uses[b] - uses[a]
		}
		return strings.Compare(a, b)
	})
	for _, code := range firstEmoji {
		if uses[code] == 0 {
			keys = append(keys, code)
		}
	}
	var list []pickerEmoji
	for _, key := range keys {
		if e, ok := emojiCalled(key, custom); ok {
			list = append(list, e)
		}
	}
	return list
}

// emojiCalled is the emoji that a first name or an ID stands for, if it is
// there.
func emojiCalled(key string, custom []emojiGroup) (pickerEmoji, bool) {
	if e, ok := emoji.ByCode(key); ok {
		return plainEmoji(e), true
	}
	for _, g := range custom {
		for i, e := range slices.Concat(g.emojis, g.locked) {
			if e.ID.String() == key {
				return customEmoji(e, g.name, i >= len(g.emojis)), true
			}
		}
	}
	return pickerEmoji{}, false
}

// frequentRows are the rows of the emoji used most.
func frequentRows(uses map[string]int, custom []emojiGroup, folded bool) []pickerRow {
	list := frequentEmoji(uses, custom)
	return groupRows(frequent, list[:min(len(list), 4*pickerColumns)], folded)
}

// groupRows are the rows of one group under its heading.
func groupRows(name string, list []pickerEmoji, folded bool) []pickerRow {
	rows := []pickerRow{{Key: name, Heading: name, Folded: folded}}
	for at := 0; at < len(list) && !folded; at += pickerColumns {
		rows = append(rows, pickerRow{Key: name + "/" + strconv.Itoa(at), Emojis: list[at:min(at+pickerColumns, len(list))]})
	}
	return rows
}

// useEmoji counts an emoji as used once more.
func (m *Model) useEmoji(u ggui.UI, e backend.Emoji) {
	key := keyOf(e)
	if key == "" {
		return
	}
	uses := maps.Clone(u.Peek(m.EmojiUses))
	if uses == nil {
		uses = map[string]int{}
	}
	uses[key]++
	u.Set(m.EmojiUses, uses)
}

// pickerSearch is the head of a tab of the panel: the field that searches
// it, and what stands beside the field.
func pickerSearch(m *Model, query *ggui.StateValue[string], name, placeholder string, before []ggui.Widget, after ...ggui.Widget) ggui.Widget {
	// Typing searches at once, as in Discord. The panel gives its first
	// control the focus as it opens, which is a tab: the field asks for it
	// after that.
	input := ggui.Component(func(ggui.Build) ggui.Widget {
		early := ggui.State(true)
		m.port.Post(ggui.SetTo(early, false))
		return widget.AutoFocus(widget.TextInput(query).Name(name).Placeholder(placeholder).Style(ggui.TextStyle{Size: 16})).BindDisabled(early)
	})
	clear := ggui.If(ggui.Map(query, func(q string) bool { return q != "" }), func() ggui.Widget {
		return ui.ButtonWith(glyph("circle-x", 16), ggui.SetTo(query, "")).Variant(headerIcon).Size(tool24).Name("Clear the search")
	})
	parts := append(before, widget.Expanded(field(widget.Row(
		lucide.Search.Icon().Size(16).Color(theme.Fg),
		widget.Expanded(input), clear,
	).Gap(12).Align(widget.AlignCenter), 40)))
	return widget.Column(
		widget.Padding(widget.Row(append(parts, after...)...).Gap(12).Align(widget.AlignCenter), 0, 16, 12, 16),
		ui.Divider(),
	).Stretch()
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
		widget.Flexible(widget.Text(name).Size(14).LineHeight(18.0/14).Weight(ggui.WeightSemibold).Color(theme.Fg).NoWrap().Ellipsis()),
		arrow.Size(16).Color(theme.Fg),
	).Gap(4).Align(widget.AlignCenter), toggle).Variant(bareRow).Pad(0).Radius(4).Name("Fold " + name)
}

// pickerRailOf is the rail beside a tab's list: a button for each part of
// it. Only the buttons in sight are made, so that a hundred servers cost no
// more than the dozen that fit.
func pickerRailOf[T any](src ggui.Source[[]T], gap float64, key func(T) string, button func(T) ggui.Widget) ggui.Widget {
	list := widget.VirtualList(src, key, func(_ ggui.Build, _ string, of ggui.Source[T]) ggui.Widget {
		return ggui.View(of, func(of T) ggui.Widget { return widget.Padding(button(of), 0, 0, gap, 0) })
	}).EstimatedExtent(railButtonSize + gap)
	return widget.Box(widget.Scroll(list).Bar(color.Transparent)).Pad(8, 0)
}

// railButton is an entry of the rail beside a tab's list: lit, with a bar
// at the edge, while its part of the list is the one in sight.
func railButton(mark ggui.Widget, name, tip string, lit ggui.Source[bool], act ggui.Action) ggui.Widget {
	fill := ggui.Map(lit, func(on bool) color.Color {
		if on {
			return panelFill
		}
		return color.Transparent
	})
	box := widget.Box(ui.ButtonWith(widget.Center(mark), act).Variant(bareRow).Pad(0).Radius(4).Name("Go to "+name).BindSelected(lit)).
		Size(railButtonSize, railButtonSize).Radius(4).BindFill(fill)
	return ui.Tooltip(widget.Stack(widget.Padding(box, 0, 8)).Over(ggui.If(lit, func() ggui.Widget {
		return widget.Align(widget.EmptyBox().Size(4, 24).Corners(ggui.Corners{TopRight: 4, BottomRight: 4}).Fill(strongColor)).Left()
	})), tip)
}

// pickerBody is a tab under its head: the rail down one side, and beside
// it the list with the foot under it.
func pickerBody(rail, list, foot ggui.Widget) ggui.Widget {
	return widget.Row(
		widget.Box(rail).Width(pickerRail).Fill(theme.Bg),
		widget.Expanded(widget.Column(widget.Expanded(list), widget.EmptyBox().Height(1).Fill(theme.InputBorder), foot).Stretch()),
	).Stretch()
}

// partAt is which part of a tab's list is in sight, scrolled so far down:
// the last whose heading is at the top or over it. heights are of the
// rows, and heads which of them are headings.
func partAt(scrolled float64, heights []float64, heads []bool) int {
	at, top := 0, 0.0
	for i, h := range heights {
		if heads[i] && top <= scrolled+pickerGap+1 {
			at = i
		}
		top += h
	}
	return at
}

// railMark is one mark on the rail of the emoji: a group, or with no
// heading the line between the servers and Discord's groups.
type railMark struct {
	key, heading, title, icon string
	server, locked            bool
}

// railMark is what the rail has for the group a row is the heading of.
func (r pickerRow) railMark() railMark {
	return railMark{key: r.Key, heading: r.Heading, title: r.Title, icon: r.Icon, server: r.Server, locked: r.Locked}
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
// with its name and where it is from, and a star if it is a favorite.
func pickerInspector(face ggui.Widget, name, from string, kept bool) ggui.Widget {
	if name == "" {
		return widget.EmptyBox().Height(47).Fill(theme.Bg)
	}
	var title ggui.Widget = widget.Text(name).Size(16).LineHeight(1.25).Weight(ggui.WeightSemibold).NoWrap().Ellipsis()
	if kept {
		title = widget.Row(glyph("star", 16).Color(theme.Fg), widget.Flexible(title)).Gap(2).Align(widget.AlignCenter)
	}
	lines := []ggui.Widget{title}
	if from != "" {
		lines = append(lines, widget.RichText(widget.Span("from "), widget.Span(from).Weight(ggui.WeightSemibold)).
			Size(12).LineHeight(16.0/12).Color(subtleColor).NoWrap().Ellipsis())
	}
	return widget.Box(widget.Row(
		widget.Box(widget.Center(face)).Size(28, 28),
		widget.Expanded(widget.Column(lines...).Stretch()),
	).Gap(8).Align(widget.AlignCenter)).Height(47).Pad(0, 16).Fill(theme.Bg)
}

// groupMark is the mark of a group of emoji, on the rail and over them.
func groupMark(k railMark, size float64, ink color.Color) ggui.Widget {
	if k.locked && !k.server {
		return lucide.Gem.Icon().Size(size).Color(ink)
	}
	if k.server {
		if size > 16 {
			face := serverFace(k.icon, cmpOr(k.title, k.heading), 32, 8)
			if k.locked {
				return lockBadge(face)
			}
			return face
		}
		return serverFace(k.icon, cmpOr(k.title, k.heading), size, 3)
	}
	name := map[string]string{
		favored: "star", frequent: "clock", "People": "emoji", "Nature": "nature", "Food": "food", "Activities": "activity",
		"Travel": "travel", "Objects": "objects", "Symbols": "symbols", "Flags": "flags",
	}[k.heading]
	return glyph(cmpOr(name, "emoji"), size).Color(ink)
}

func sameGroups(a, b []emojiGroup) bool { return slices.EqualFunc(a, b, emojiGroup.Equal) }

// emojiPicker is the tab emoji are chosen from: a search field over every
// emoji by group, the groups down a rail beside them, and at the foot the
// one the pointer is over. pick is told the one chosen.
func emojiPicker(m *Model, pick func(ggui.UI, backend.Emoji), shut ggui.Action, reaction bool) ggui.Widget {
	placeholder := "Find the perfect emoji"
	if reaction {
		placeholder = "Find the perfect reaction"
	}
	return ggui.Component(func(ggui.Build) ggui.Widget {
		query := ggui.State("")
		folded := ggui.State(map[string]bool(nil)).WithEqual(maps.Equal[map[string]bool])
		// What there is changes with the server, not with what is typed.
		groups := ggui.Derived(func(r ggui.Read) []emojiGroup {
			r.Get(m.Changes)
			return m.emojiGroups(r.Get(m.Guild))
		}).WithEqual(sameGroups)
		locked := ggui.Derived(func(r ggui.Read) []emojiGroup {
			r.Get(m.Changes)
			return m.lockedEmoji(r.Get(m.Guild))
		}).WithEqual(sameGroups)
		whole := ggui.State(map[string]bool(nil)).WithEqual(maps.Equal[map[string]bool])
		// What was used most is as it was when the panel opened: a pick
		// does not move the emoji under the pointer.
		var uses map[string]int
		ggui.RunAction(func(u ggui.UI) {
			uses = u.Peek(m.EmojiUses)
			m.loadKept(u)
		})
		kept := ggui.Derived(func(r ggui.Read) []pickerEmoji {
			return keptEmoji(r.Get(m.Kept).Emoji, slices.Concat(r.Get(groups), r.Get(locked)))
		}).WithEqual(func(a, b []pickerEmoji) bool { return slices.EqualFunc(a, b, pickerEmoji.Equal) })
		rows := ggui.Derived(func(r ggui.Read) []pickerRow {
			q, custom, away := r.Get(query), r.Get(groups), r.Get(folded)
			shut := r.Get(locked)
			rows := withLocked(pickerRows(q, custom, away), lockedRows(q, shut, away, r.Get(whole)))
			if strings.TrimSpace(q) == "" {
				first := frequentRows(uses, slices.Concat(custom, shut), away[frequent])
				if list := r.Get(kept); len(list) > 0 {
					first = append(groupRows(favored, list, away[favored]), first...)
				}
				first[0].Top = true
				rows = append(first, rows...)
			}
			return rows
		})
		none := ggui.IsEmpty(rows)
		over := ggui.State(pickerEmoji{})
		scrolled := ggui.State(0.0)

		list := widget.VirtualList(rows, func(r pickerRow) string { return r.Key },
			func(_ ggui.Build, _ string, row ggui.Source[pickerRow]) ggui.Widget {
				return ggui.View(row, func(row pickerRow) ggui.Widget {
					if row.End {
						return lockedLast()
					}
					if row.Heading != "" {
						top := pickerGap
						if row.Top {
							top = 0
						}
						head := widget.Box(widget.Align(pickerHeading(groupMark(row.railMark(), 16, theme.Fg), cmpOr(row.Title, row.Heading), row.Folded, func(u ggui.UI) {
							u.Set(folded, toggled(u.Peek(folded), row.Key))
						})).Left()).Height(top+pickerHead).Pad(top, 8, 0, 8)
						if row.Locked {
							return onLocked(head, top+pickerHead, row.Lead)
						}
						return head
					}
					cells := make([]ggui.Widget, len(row.Emojis))
					for i, e := range row.Emojis {
						face := ggui.Widget(widget.Center(emojiGlyph(e.Emoji, pickerGlyph)))
						if e.Plain.Tones {
							face = ggui.View(m.SkinTone, func(tone int) ggui.Widget { return widget.Center(emojiGlyph(e.toned(tone), pickerGlyph)) })
						}
						keep := func(u ggui.UI) { m.KeepEmoji(u, e.Emoji, !m.keepsEmoji(u, e.Emoji)) }
						act := func(u ggui.UI) {
							if ggui.CurrentMods().Alt {
								keep(u)
								return
							}
							pick(u, e.toned(u.Peek(m.SkinTone)))
						}
						if e.Locked {
							act = func(u ggui.UI) {
								if ggui.CurrentMods().Alt {
									keep(u)
									return
								}
								m.port.Post(func(u ggui.UI) { nitroOffer(u, false) })
							}
							if !row.Locked {
								face = lockOver(face, 40, 2)
							}
						}
						cells[i] = widget.Within(ui.ContextMenuFunc(
							ui.ButtonWith(face, act).
								Variant(cellLook).Pad(0).Radius(4).Name(e.Label),
							func() []ui.MenuEntry { return m.keepEntry(pointedAt{emoji: e.Emoji}) },
						)).OnHover(func(on bool) {
							if on {
								ggui.RunAction(ggui.SetTo(over, e))
							}
						})
						cells[i] = widget.Box(cells[i]).Size(pickerCell, pickerCell)
					}
					if row.More != "" {
						more := ui.ButtonWith(widget.Center(widget.Box(widget.Center(lucide.ChevronDown.Icon().Size(24).Color(strongColor))).
							Size(40, 40).Radius(20).Border(1, lockedLine)), func(u ggui.UI) { u.Set(whole, toggled(u.Peek(whole), row.More)) }).
							Variant(bareRow).Pad(0).Radius(4).Name("Show more")
						cells = append(cells, widget.Box(more).Size(pickerCell, pickerCell))
					}
					line := widget.Padding(widget.Row(cells...), 0, 0, 0, 8)
					if row.Locked {
						return onLocked(line, pickerCell, false)
					}
					return line
				})
			}).EstimatedExtent(pickerCell)

		// What was used most is first on the rail, then the servers, by
		// their pictures, and a line sets them off from Discord's own
		// groups.
		marks := ggui.Derived(func(r ggui.Read) []railMark {
			groups, locked := r.Get(groups), r.Get(locked)
			var out []railMark
			if len(r.Get(kept)) > 0 {
				out = append(out, railMark{key: favored, heading: favored})
			}
			out = append(out, railMark{key: frequent, heading: frequent})
			for _, g := range groups {
				out = append(out, railMark{key: g.key, heading: g.name, title: g.title, icon: g.icon, server: true})
			}
			for _, g := range locked {
				out = append(out, railMark{key: g.key, heading: g.name, title: g.title, icon: g.icon, server: true, locked: true})
			}
			if len(groups)+len(locked) > 0 {
				out = append(out, railMark{})
			}
			for _, g := range emoji.Groups() {
				out = append(out, railMark{key: g.Name, heading: g.Name})
			}
			return out
		})
		// lit is the group in sight. A search has none.
		lit := ggui.Derived(func(r ggui.Read) string {
			rows := r.Get(rows)
			if strings.TrimSpace(r.Get(query)) != "" || len(rows) == 0 {
				return ""
			}
			heights, heads := make([]float64, len(rows)), make([]bool, len(rows))
			for i, row := range rows {
				heights[i], heads[i] = row.high(), row.Heading != ""
			}
			return rows[partAt(r.Get(scrolled), heights, heads)].Key
		})
		rail := pickerRailOf(marks, 2, func(k railMark) string { return k.key }, func(k railMark) ggui.Widget {
			if k.heading == "" {
				return widget.Padding(ui.Divider(), 4, 8, 6, 8)
			}
			on := ggui.Equal(lit, k.key)
			mark := ggui.View(on, func(on bool) ggui.Widget {
				if on {
					return groupMark(k, 24, strongColor)
				}
				return groupMark(k, 24, subtleColor)
			})
			return railButton(mark, k.heading, cmpOr(k.title, k.heading), on, func(u ggui.UI) {
				u.Set(query, "")
				list.ScrollToKey(k.key)
			})
		})
		foot := ggui.View(ggui.Derived(func(r ggui.Read) pickerEmoji {
			e := r.Get(over)
			if all := r.Get(rows); e.Label == "" {
				// Before the pointer is over any, it is the first.
				for _, row := range all {
					if len(row.Emojis) > 0 {
						e = row.Emojis[0]
						break
					}
				}
			}
			e.Emoji = e.toned(r.Get(m.SkinTone))
			return e
		}).WithEqual(func(a, b pickerEmoji) bool { return a.Equal(b) }), func(e pickerEmoji) ggui.Widget {
			from := e.From
			if from == thisServer {
				from = "this server"
			}
			face := emojiGlyph(e.Emoji, 26)
			if !e.Emoji.ID.Valid() {
				face = widget.Text(e.Emoji.Name).Size(26).LineHeight(1).NoWrap()
			}
			return ggui.View(ggui.Map(m.Kept, func(k keptExpressions) bool { return slices.Contains(k.Emoji, keyOf(e.Emoji)) }), func(kept bool) ggui.Widget {
				return pickerInspector(face, e.Code, from, kept)
			})
		})
		beside := []ggui.Widget{toneButton(m)}
		var guild backend.ID
		ggui.RunAction(func(u ggui.UI) { guild = u.Peek(m.Guild) })
		if guild != backend.Home && m.guildNow(guild).May.Has(backend.MayManageEmoji) {
			beside = append(beside, ui.Button("Add Emoji", func(u ggui.UI) {
				shut(u)
				m.port.Post(func(u ggui.UI) {
					m.serverSettings(u, guild)
					u.Set(m.settingsAt, "Emoji")
				})
			}).Secondary().Size(ui.ButtonLarge).Name("Add an emoji to the server"))
		}
		return widget.Column(
			pickerSearch(m, query, "Search emoji", placeholder, nil, beside...),
			widget.Expanded(pickerBody(rail, widget.Stack(widget.Scroll(list).BindOffset(scrolled)).Over(
				ggui.If(none, func() ggui.Widget {
					return widget.Center(widget.Text("No emojis match your search").Size(16).Color(theme.MutedFg))
				}), ggui.EdgeInsets{},
			).Over(nitroFloat("emoji", ggui.Derived(func(r ggui.Read) bool {
				at, top, in := r.Get(scrolled), 0.0, false
				for _, row := range r.Get(rows) {
					if row.Lead {
						in = at >= top+lockedLead
					}
					if row.End {
						return in && top+lockedEnd > at+pickerSight
					}
					top += row.high()
				}
				return false
			})), ggui.EdgeInsets{}), foot)),
		).Stretch()
	})
}

// cellLook is the look of an emoji or a sticker to choose.
var cellLook = buttonLook("cell", func(t *theme.Theme) ui.ButtonStyle {
	return ui.ButtonStyle{Hover: t.SidebarAccent}
})

// toneButton is the choice of the tone of skin the emoji that have one
// come in: clapping hands, over the same in the other tones.
func toneButton(m *Model) ggui.Widget {
	clap, _ := emoji.ByCode("clap")
	open := ggui.State(false)
	names := []string{"None", "Light", "Medium Light", "Medium", "Medium Dark", "Dark"}
	face := ggui.View(m.SkinTone, func(tone int) ggui.Widget { return widget.Text(clap.Toned(tone)).Size(22).NoWrap() })
	popover := ui.PopoverWith(face, ggui.View(m.SkinTone, func(now int) ggui.Widget {
		var rows []ggui.Widget
		for i := range names {
			tone := (now + i) % len(names)
			rows = append(rows, ui.ButtonWith(widget.Box(widget.Center(widget.Text(clap.Toned(tone)).Size(22).NoWrap())).Size(38, 38), func(u ggui.UI) {
				u.Set(m.SkinTone, tone)
				u.Set(open, false)
			}).Variant(cellLook).Pad(0).Radius(4).Name("Skin tone "+names[tone]).Selected(tone == now))
		}
		return widget.Column(rows...)
	})).BindOpen(open).BindName(ggui.Map(m.SkinTone, func(tone int) string { return "Select emoji skin tone, " + names[tone] })).Pad(0).Width(40).Gap(-38)
	popover.Trigger().Variant(bareRow).Pad(7).Radius(4)
	return widget.Box(popover).Size(38, 38)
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
		return emojiPicker(m, p.emoji, p.shut, p.reaction)
	})
	parts := []ggui.Widget{widget.Expanded(body)}
	if len(heads) > 1 {
		parts = append([]ggui.Widget{widget.Padding(widget.Row(heads...).Gap(8), 0, 16)}, parts...)
	}
	return widget.Box(widget.Column(parts...).Gap(12).Stretch()).Size(pickerWidth, pickerHeight).Pad(16, 0, 0, 0).Radius(8).Clip().Fill(theme.Card)
}

// pickerButton is a button that opens the panel beside it, at a tab.
// open, if not nil, follows whether it is open.
func pickerButton(m *Model, face ggui.Widget, name string, open *ggui.StateValue[bool], first pickerTab, p picks) *ui.PopoverWidget {
	if open == nil {
		open = ggui.State(false)
	}
	p.shut = ggui.SetTo(open, false)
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
			m.port.Post(func(u ggui.UI) {
				m.useEmoji(u, e)
				pick(u, e)
			})
		}
	}
	popover := ui.PopoverWith(face, ggui.If(open, func() ggui.Widget { return expressionPicker(m, first, p) })).
		BindOpen(open).Name(name).Side(widget.PopupTop).Align(widget.PopupEnd).Width(pickerWidth).Pad(0)
	popover.Popup().FocusOnOpen(false) // the search takes it
	popover.Trigger().Ghost().Size(ui.ButtonIconSmall)
	return popover
}

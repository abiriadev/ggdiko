package app

import (
	"image/color"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/platform"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// What only an account that pays may use is shown to the others as well,
// as in Discord: under a lock, on a ground of its own, and a press on it
// tells what it takes.

var (
	lockedGround = ggui.LinearGradient(0, ggui.GradientStop{Offset: 0, Color: color.NRGBA{0x8c, 0x13, 0x81, 102}},
		ggui.GradientStop{Offset: 1, Color: color.NRGBA{0x14, 0x14, 0xcb, 102}})
	// The same two colors shine from the upper corners of the offer.
	offerLeft = ggui.RadialGradient(ggui.GradientStop{Offset: 0, Color: color.NRGBA{0x8c, 0x13, 0x81, 130}},
		ggui.GradientStop{Offset: 1, Color: color.NRGBA{0x8c, 0x13, 0x81, 0}}).Center(0, 0).Radius(1.1)
	offerRight = ggui.RadialGradient(ggui.GradientStop{Offset: 0, Color: color.NRGBA{0x14, 0x14, 0xcb, 130}},
		ggui.GradientStop{Offset: 1, Color: color.NRGBA{0x14, 0x14, 0xcb, 0}}).Center(1, 0).Radius(1.1)
	lockedLine = color.NRGBA{0x97, 0x97, 0x9f, 51}
)

const (
	// lockedLead is what is over the line that begins what is locked, and
	// lockedEnd the height of the row that ends it.
	lockedLead = 28.0
	lockedEnd  = 21.0
	// lockedShown is how many emoji of a locked server are shown until the
	// rest is asked for; the last of them is the button that asks.
	lockedShown = 3 * pickerColumns
	// pickerSight is how much of a tab's list is in sight.
	pickerSight = 325.0
)

// lockedEmoji are the emoji the account would have with Nitro, of the
// other servers it is in.
func (m *Model) lockedEmoji(guild backend.ID) []emojiGroup {
	if m.session == nil || m.session.Premium() {
		return nil
	}
	var out []emojiGroup
	for _, g := range m.guilds {
		if g.ID == guild {
			continue
		}
		if list := m.session.Emojis(g.ID); len(list) > 0 {
			out = append(out, emojiGroup{name: g.Name, key: g.ID.String(), locked: list, title: g.Name, icon: g.IconURL})
		}
	}
	return out
}

// lockedRows are the rows of what is locked: each server's emoji under its
// name, or what a search finds of them all under one. whole are the
// servers all of whose emoji were asked for.
func lockedRows(query string, groups []emojiGroup, folded, whole map[string]bool) []pickerRow {
	query = plainQuery(query)
	var parts []pickerRow
	var lists [][]pickerEmoji
	var found []pickerEmoji
	for _, g := range groups {
		var list []pickerEmoji
		for _, e := range g.locked {
			if query == "" || strings.Contains(strings.ToLower(e.Name), query) {
				list = append(list, customEmoji(e, g.name, true))
			}
		}
		if query != "" {
			found = append(found, list...)
			continue
		}
		parts = append(parts, pickerRow{Key: g.key, Heading: g.name, Title: g.title, Icon: g.icon, Server: true, Folded: folded[g.key]})
		lists = append(lists, list)
	}
	if len(found) > 0 {
		const key = "nitro"
		parts, lists = []pickerRow{{Key: key, Heading: "Available with Nitro", Folded: folded[key]}}, [][]pickerEmoji{found}
	}
	var rows []pickerRow
	for i, head := range parts {
		head.Locked, head.Lead = true, i == 0
		rows = append(rows, head)
		list := lists[i]
		if head.Folded {
			continue
		}
		more := query == "" && len(list) > lockedShown && !whole[head.Key]
		if more {
			list = list[:lockedShown-1]
		}
		for at := 0; at < len(list); at += pickerColumns {
			rows = append(rows, pickerRow{Key: head.Key + "/" + strconv.Itoa(at), Locked: true, Emojis: list[at:min(at+pickerColumns, len(list))]})
		}
		if more {
			rows[len(rows)-1].More = head.Key
		}
	}
	if len(rows) > 0 {
		rows = append(rows, pickerRow{Key: "locked/end", Locked: true, End: true})
	}
	return rows
}

// withLocked puts what is locked between the servers' own emoji and
// Discord's, or after what a search found.
func withLocked(rows, locked []pickerRow) []pickerRow {
	at := slices.IndexFunc(rows, func(r pickerRow) bool { return r.Heading != "" && !r.Server })
	if at < 0 {
		at = len(rows)
	}
	return slices.Insert(slices.Clip(rows), at, locked...)
}

// onLocked puts a row on the ground of what is locked. lead has the line
// with the lock over it, which begins it.
func onLocked(row ggui.Widget, high float64, lead bool) ggui.Widget {
	ground := widget.Box(widget.Stack(widget.EmptyBox()).Expand().
		Over(widget.EmptyBox().Gradient(lockedGround), ggui.EdgeInsets{}).
		Over(row, ggui.EdgeInsets{})).Height(high)
	if !lead {
		return widget.Padding(ground, 0, 8, 0, 0)
	}
	lock := widget.Box(widget.Center(glyph("lock", 16).Color(strongColor))).Size(30, 30).Radius(15).Fill(theme.Popover).Border(1, lockedLine)
	return widget.Padding(widget.Stack(widget.Padding(widget.Column(widget.EmptyBox().Height(1).Fill(lockedLine), ground).Stretch(), lockedLead, 0, 0, 0)).
		Over(widget.Padding(widget.Align(lock).Top(), lockedLead-14, 0, 0, 0), ggui.EdgeInsets{}), 0, 8, 0, 0)
}

// lockedLast ends what is locked.
func lockedLast() ggui.Widget {
	return widget.Padding(widget.Column(
		widget.EmptyBox().Height(16).Gradient(lockedGround),
		widget.EmptyBox().Height(1).Fill(lockedLine),
	).Stretch(), 0, 8, lockedEnd-17, 0)
}

// lockOver covers a picture that is locked among others that are not.
func lockOver(face ggui.Widget, size, radius float64) ggui.Widget {
	veil := widget.Box(widget.Center(glyph("lock", 16).Color(color.White))).Size(size, size).Radius(radius).Fill(color.NRGBA{0, 0, 0, 153})
	return widget.Stack(face).Over(widget.Center(veil), ggui.EdgeInsets{})
}

// lockBadge is the mark on a server's picture on the rail whose things are
// locked.
func lockBadge(face ggui.Widget) ggui.Widget {
	badge := widget.Box(widget.Center(glyph("lock", 10).Color(strongColor))).Size(18, 18).Radius(9).Fill(theme.Card)
	return widget.Stack(face).Over(widget.Transform(widget.Align(badge).Right().Bottom()).Offset(ggui.Pt(1, 1)), ggui.EdgeInsets{})
}

// nitroFloat is the offer that floats over a tab's list while what is
// locked is in sight, and only that.
func nitroFloat(what string, shown ggui.Readable[bool]) ggui.Widget {
	return ggui.Component(func(ggui.Build) ggui.Widget {
		at := ggui.TweenOf(ggui.Map(shown, func(on bool) float64 {
			if on {
				return 1
			}
			return 0
		}), 200*time.Millisecond)
		box := widget.Box(widget.Row(
			widget.Expanded(widget.Padding(widget.RichText(
				widget.Span("Unlock every "+what+" with "),
				widget.Span("Nitro").Color(linkColor).OnTap(func() { _ = platform.OpenURL(nitroPage) }),
			).Style(line18).Color(strongColor), 0, 0, 0, 8)),
			widget.Box(nitroButton(14, 16)).Width(100).Height(32),
		).Gap(8).Align(widget.AlignCenter)).Height(56).Pad(12).Radius(12).Fill(theme.Bg)
		return ggui.If(ggui.Map(at, func(v float64) bool { return v > 0 }), func() ggui.Widget {
			return widget.Align(widget.Transform(widget.Opacity(widget.Padding(box, 0, 16, 8, 8), 1).BindOpacity(at)).
				BindOffset(ggui.Map(at, func(v float64) ggui.Point { return ggui.Pt(0, 67*(1-v)) }))).Bottom()
		})
	})
}

// nitroButton goes to where Discord tells of Nitro. Nothing is bought
// here.
func nitroButton(size, mark float64) ggui.Widget {
	return widget.Box(ui.ButtonWith(widget.Center(widget.Row(
		lucide.Gem.Icon().Size(mark).Color(color.Black),
		widget.Text("Get Nitro").Size(size).LineHeight(1.25).Weight(ggui.WeightMedium).Color(color.Black).NoWrap(),
	).Gap(4).Align(widget.AlignCenter)), func(ggui.UI) { _ = platform.OpenURL(nitroPage) }).Variant(bareRow).Pad(0).Radius(8).Name("Get Nitro")).
		Radius(8).Fill(color.White).Shadow(ggui.ShadowStyle{Blur: 12, Color: color.NRGBA{0x58, 0x65, 0xf2, 150}})
}

// nitroOffer tells what it takes to use an emoji or a sticker that is
// locked.
func nitroOffer(u ggui.UI, sticker bool) {
	title, text, mark := "Take your emoji game\nto the next level", "Add your own flair to any conversation with animated and custom emoji across all servers. Only with Nitro.", "emoji"
	if sticker {
		title, text, mark = "Say it with a sticker", "Use custom stickers from any server, anywhere you chat. Only with Nitro.", "sticker"
	}
	var shown ggui.OverlayHandle
	art := widget.Box(widget.Stack(widget.EmptyBox()).Expand().
		Over(widget.EmptyBox().Gradient(offerLeft), ggui.EdgeInsets{}).
		Over(widget.EmptyBox().Gradient(offerRight), ggui.EdgeInsets{}).
		Over(widget.Center(glyph(mark, 128).Color(blurple)), ggui.EdgeInsets{}).
		Over(widget.Align(ui.ButtonWith(lucide.X.Icon().Size(24), func(ggui.UI) { shown.Dismiss() }).Variant(bareLook).Size(tool32).Name("Close")).
			Right().Top(), ggui.EdgeInsets{Top: 16, Right: 16})).Height(311)
	box := widget.Box(widget.Column(
		art,
		widget.Padding(widget.Column(
			widget.Text(title).Size(24).LineHeight(32.0/24).Weight(ggui.WeightSemibold).Color(strongColor).Align(.5),
			widget.Padding(widget.Text(text).Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).Color(subtleColor).Align(.5), 16, 26, 20, 26),
			widget.Row(
				widget.Expanded(ui.Button("View All Nitro Perks", func(ggui.UI) { _ = platform.OpenURL(nitroPage) }).Secondary().Size(ui.ButtonLarge)),
				widget.Expanded(widget.Box(nitroButton(16, 20)).Height(40)),
			).Gap(8),
		).Stretch(), 32),
	).Stretch()).Width(496).Radius(8).Clip().Fill(theme.Card).Shadow(liftShadow...)
	shown = present(u, strings.ReplaceAll(title, "\n", " "), box)
}

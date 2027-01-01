package app

import (
	"context"
	"fmt"
	"image/color"
	"maps"
	"math"
	"slices"
	"strconv"
	"time"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/platform"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// The looks of a row of the channels: quiet until there is something to
// read in it, and on a ground of its own while it is the one shown.
var (
	rowQuiet = buttonLook("row", func(t *theme.Theme) ui.ButtonStyle {
		return ui.ButtonStyle{Hover: rowTint, Label: channelColor, HoverLabel: strongColor}
	})
	rowUnread = buttonLook("row-unread", func(t *theme.Theme) ui.ButtonStyle {
		return ui.ButtonStyle{Hover: rowTint, Label: strongColor, HoverLabel: strongColor}
	})
	rowShown = buttonLook("row-shown", func(t *theme.Theme) ui.ButtonStyle {
		return ui.ButtonStyle{Fill: t.SidebarAccent, Hover: t.SidebarAccent, Label: strongColor, HoverLabel: strongColor}
	})
)

// listRow is a row of the channels: content that opens something, drawn by
// whether that is shown and whether it has something unread.
func listRow(name string, shown ggui.Source[bool], unread bool, content ggui.Widget, act ggui.Action) *ui.ButtonWidget {
	variant := ggui.Map(shown, func(on bool) *ui.ButtonVariant {
		switch {
		case on:
			return rowShown
		case unread:
			return rowUnread
		}
		return rowQuiet
	})
	return ui.ButtonWith(content, act).BindVariant(variant).Start().Radius(8).Name(name).BindSelected(shown)
}

// bannerHeight is how tall a server's banner is over its channels.
const bannerHeight = 130

// channelPane is the shown server's name and its channels.
func channelPane(m *Model) ggui.Widget {
	// The server's name is the button of its menu, as in Discord.
	header := func(ink color.Color) ggui.Widget {
		return widget.Box(
			widget.Row(
				widget.Expanded(widget.Align(serverButton(m, ink)).Left()),
				inviteButton(m, ink),
			).Gap(4).Align(widget.AlignCenter),
		).Height(headerHeight).Pad(8, m.shape.room(), 8, m.shape.room()-1)
	}

	// Over the direct messages is what finds a conversation: the quick
	// switcher, as in Discord.
	find := widget.Box(widget.Column(widget.Expanded(ui.ButtonWith(
		widget.Text("Find or start a conversation").Size(14).LineHeight(18.0/14).Weight(ggui.WeightMedium).NoWrap().Ellipsis(), m.OpenSwitcher,
	).Secondary().Pad(0, 12).Radius(8).Name("Find or start a conversation"))).Stretch()).Height(headerHeight).Pad(8, m.shape.room())
	// shownKey is the row that is shown: the friends page, or a channel.
	shownKey := ggui.Derived(func(r ggui.Read) string {
		switch r.Get(m.Page) {
		case PageFriends:
			return friendsKey
		case PageRequests:
			return requestsKey
		case PageGuide:
			return guideKey
		case PageRoles:
			return rolesKey
		case PageBoosts:
			return boostsKey
		case PageMembers:
			return membersKey
		}
		at := r.Get(m.Channel)
		if slices.ContainsFunc(r.Get(m.Requests), func(c backend.Channel) bool { return c.ID == at }) {
			return requestsKey
		}
		return at.String()
	})
	atHome := ggui.Equal(m.Guild, backend.Home)
	// rows are the channels as they are listed, with those talking under
	// theirs.
	rows := ggui.Derived(func(r ggui.Read) []sideRow {
		r.Get(m.Voices)
		channels, at := r.Get(m.Channels), r.Get(m.Channel)
		if !r.Get(atHome) {
			id := r.Get(m.Guild)
			var g backend.Guild
			for _, other := range r.Get(m.Guilds) {
				if other.ID == id {
					g = other
				}
			}
			voices := r.Get(m.VoiceOpen)[id]
			return m.listedRows(m.listChannels(g, channels, r.Get(m.HideMuted)[id], voices, r.Get(m.Folded), at), g.Follows, voices, r.Get(m.Call))
		}
		return sideRows(m, channels, r.Get(m.Call))
	}).WithEqual(slices.Equal)
	m.listed = func(u ggui.UI) []backend.Channel {
		var out []backend.Channel
		for _, row := range u.Peek(rows) {
			if row.part == sideNone && !row.talker.User.ID.Valid() && row.channel.Kind != backend.KindThread {
				out = append(out, row.channel)
			}
		}
		return out
	}
	heights := rowHeights[sideRow]{of: func(row sideRow) float64 { return row.height(m.shape) }, gap: 2}
	listed := func(at func(ggui.Read) (float64, float64)) ggui.Widget {
		return windowed(rows, heights, sideRow.key, at, func(row sideRow) ggui.Widget {
			if row.part != sideNone {
				return m.partRow(row)
			}
			if row.talker.User.ID.Valid() {
				return talkerRow(m, row.channel.ID, row.talker)
			}
			return channelRow(m, row, shownKey)
		})
	}
	// offset is how far the channels are scrolled, and offsetOf the server
	// it is of. left is how far each was scrolled as another was shown.
	offset, left := ggui.State(0.0), map[backend.ID]float64{}
	var offsetOf backend.ID
	// What the rows over the channels are made of. The channels are not
	// in it: only the rows that changed are made again.
	shownPlace := ggui.Combine(m.Guilds, m.Guild, func(gs []backend.Guild, id backend.ID) backend.Guild {
		for _, g := range gs {
			if g.ID == id {
				banner := ""
				if g.BannerURL != "" {
					banner = "has" // which one is watched apart
				}
				return backend.Guild{ID: id, Guided: g.Guided, Community: g.Community, Asks: g.Asks, Follows: g.Follows, BannerURL: banner,
					BoostBar: g.BoostBar, Boosts: g.Boosts, Planned: g.Planned, Owned: g.Owned, May: g.May}
			}
		}
		return backend.Guild{ID: id}
	})
	list := ggui.View(shownPlace, func(s backend.Guild) ggui.Widget {
		kept := false
		if s.ID != offsetOf {
			ggui.RunAction(func(u ggui.UI) {
				left[offsetOf] = u.Peek(offset)
				delete(left, backend.Home) // which begins at the top again
				u.Set(offset, left[s.ID])
			})
			offsetOf = s.ID
			_, kept = left[s.ID]
		}
		// lead is how tall what is over the channels is, and view how
		// much of the list is in sight.
		lead := ggui.State(ggui.Size{})
		if s.ID == backend.Home {
			heading := widget.Padding(widget.Row(
				widget.Expanded(widget.Text("Direct Messages").Size(14).LineHeight(18.0/14).Weight(ggui.WeightMedium).Color(channelColor).NoWrap()),
				ui.Tooltip(widget.Box(cleanUpMenu(m)).Size(24, 24), "More"),
				widget.EmptyBox().Width(4),
				ui.Tooltip(widget.Box(ui.ButtonWith(lucide.Plus.Icon().Size(16), m.newMessageDialog).
					Variant(headerIcon).Pad(4).Radius(4).Name("Create Message")).Size(24, 24), "Create Message"),
			).Align(widget.AlignCenter), 0, m.shape.room()-4, 1, m.shape.pad()-8)
			top := []ggui.Widget{friendsRow(m, shownKey), requestsRow(m, shownKey)}
			for _, p := range homePlaces {
				top = append(top, homeRow(m, p.icon, p.name, ggui.Const(false), ggui.Empty(), func(ggui.UI) { _ = platform.OpenURL(p.url) }))
			}
			top = append(top, widget.Padding(ui.Divider(), 11, 0, 8, 0), heading)
			view := ggui.State(ggui.Size{})
			body := widget.Column(widget.Measured(widget.Padding(widget.Column(top...).Gap(2).Stretch(), 9, 8, 2, 8), lead),
				widget.Padding(listed(func(r ggui.Read) (float64, float64) { return r.Get(offset) - r.Get(lead).H, r.Get(view).H }), 0, 8, 17, 8)).Stretch()
			return followShown(widget.Measured(sideScroll(widget.Scroll(body).BindOffset(offset)), view), rows, heights, shownKey, lead, view, offset, 0, false, true)
		}
		// A server's banner is over its channels, as in Discord.
		banner := ggui.View(ggui.Combine(m.Guilds, m.Guild, func(gs []backend.Guild, id backend.ID) string {
			for _, g := range gs {
				if g.ID == id {
					return g.BannerURL
				}
			}
			return ""
		}), func(url string) ggui.Widget {
			if url == "" {
				return ggui.Empty()
			}
			return widget.AsyncImage(url).Loader(loadImage).Height(bannerHeight).Fit(ggui.FitCover).
				Placeholder(widget.Box(widget.EmptyBox()).Height(bannerHeight).Fill(theme.Muted)).Alt("Server banner")
		})
		waits := newWaitScroll("NEW UNREADS", offset)
		if s.BannerURL != "" {
			waits.cover = headerHeight
		}
		side := m.shape.room() - 1 // the border is of it, in Discord
		over := widget.Column(banner, widget.EmptyBox().Height(m.shape.listTop()+1)).Stretch()
		if s.BannerURL != "" {
			over = widget.Column(banner, m.liveNotice(), widget.EmptyBox().Height(m.shape.listTop()+1)).Stretch()
		}
		if pages := pageRows(m, s, s.Owned || s.May.Has(backend.MayAdminister), shownKey); len(pages) > 0 {
			// Channels that are in no category stand away from them, as the
			// name of one does.
			bare := ggui.Map(rows, func(rows []sideRow) bool {
				return len(rows) > 0 && rows[0].part == sideNone && rows[0].channel.Kind != backend.KindCategory
			})
			over = widget.Column(over, widget.Padding(widget.Column(pages...).Gap(2).Stretch(), 0, 9, 2, side),
				ggui.If(bare, func() ggui.Widget { return widget.EmptyBox().Height(m.shape.listTop()) })).Stretch()
		}
		body := widget.Column(widget.Measured(over, lead),
			widget.Padding(listed(func(r ggui.Read) (float64, float64) { return r.Get(offset) - r.Get(lead).H, r.Get(waits.size).H }), 0, 9, 17, side)).Stretch()
		list := followShown(waits.over(widget.Scroll(body), waitingRows(rows, heights, lead)), rows, heights, shownKey, lead, waits.size, offset, waits.cover, kept, false)
		return ui.ContextMenuFunc(dragEdges(waits, list),
			func() []ui.MenuEntry { return m.listEntries(s.ID) })
	})

	// A server's banner begins at the top, behind its name, as in Discord:
	// the name takes a ground of its own once the banner is scrolled away.
	bannered := ggui.Combine(m.Guilds, m.Guild, func(gs []backend.Guild, id backend.ID) bool {
		return slices.ContainsFunc(gs, func(g backend.Guild) bool { return g.ID == id && g.BannerURL != "" })
	})
	server := ggui.View(bannered, func(has bool) ggui.Widget {
		if !has {
			return widget.Column(header(strongColor), ui.Divider(), m.liveNotice(), widget.Expanded(list)).Stretch()
		}
		away := ggui.Map(offset, func(o float64) bool { return o > bannerHeight-headerHeight })
		ground := ggui.View(away, func(away bool) ggui.Widget {
			if away {
				return widget.Column(widget.Expanded(widget.Box(widget.EmptyBox()).Fill(theme.Sidebar)), ui.Divider()).Stretch()
			}
			// A shade keeps the name readable over a light picture.
			return widget.Box(widget.EmptyBox()).Gradient(ggui.LinearGradient(math.Pi/2,
				ggui.Stops(color.NRGBA{0, 0, 0, 0x73}, color.NRGBA{0, 0, 0, 0})...))
		})
		// Over the picture the name is white in every theme.
		head := ggui.View(away, func(away bool) ggui.Widget {
			if away {
				return header(strongColor)
			}
			return header(color.White)
		})
		return widget.Stack(list).Over(widget.Align(widget.Stack(head).Under(ground)).Top())
	})
	pane := ggui.If(atHome, func() ggui.Widget {
		return widget.Column(find, ui.Divider(), widget.Expanded(list)).Stretch()
	}).Else(func() ggui.Widget { return server })
	// Discover belongs to no server, and has a column of its own.
	discovering := ggui.Equal(m.Page, PageDiscover)
	return ggui.If(discovering, discoverColumn).Else(func() ggui.Widget { return pane })
}

// cleanUpMenu is what else there is to do with the direct messages.
func cleanUpMenu(m *Model) ggui.Widget {
	more := ui.MenuWith(lucide.Ellipsis.Icon().Size(16), m.posted("Clean up Group DMs\u2026", m.cleanUpDialog)).Name("More direct message actions")
	more.Trigger().Variant(headerIcon).Pad(4).Radius(4)
	return more
}

// friendsKey is the friends page among the channels of the direct messages.
const friendsKey = "friends"

func friendsRow(m *Model, shownKey ggui.Source[string]) ggui.Widget {
	shown := ggui.Equal(shownKey, friendsKey)
	return homeRow(m, "person", "Friends", shown, ggui.View(m.Contacts, func(cs []backend.Contact) ggui.Widget {
		if n := incoming(cs); n > 0 {
			return mentionBadge(n)
		}
		return ggui.Empty()
	}), m.OpenFriends)
}

// homeRow is a row over the direct messages: an icon, a name, and what may
// be at its end.
func homeRow(m *Model, icon, name string, shown ggui.Source[bool], end ggui.Widget, act ggui.Action) ggui.Widget {
	return homeListRow(name, shown, false, widget.Row(
		glyph(icon, 20),
		widget.Expanded(widget.Text(name).Size(textSize).LineHeight(1.25).Weight(ggui.WeightMedium).NoWrap()),
		end,
	).Gap(12).Align(widget.AlignCenter), act).Pad(9, 16, 9, m.shape.room())
}

// homePlaces are what Discord offers over the direct messages that this
// client has no page of: they open in the browser.
var homePlaces = []struct {
	name, url, icon string
}{
	{"Nitro", "https://discord.com/store", "nitro"},
	{"Shop", "https://discord.com/shop", "shop"},
	{"Quests", "https://discord.com/quest-home", "quests"},
}

// The looks of a row of the home column, which is brighter at rest than
// one of a server's channels.
var homeQuiet = buttonLook("home-row", func(t *theme.Theme) ui.ButtonStyle {
	return ui.ButtonStyle{Hover: t.Accent, Label: t.MutedFg, HoverLabel: strongColor}
})

// homeShown is the one shown, which is not written as strongly as a channel.
var homeShown = buttonLook("home-row-shown", func(t *theme.Theme) ui.ButtonStyle {
	return ui.ButtonStyle{Fill: t.SidebarAccent, Hover: t.SidebarAccent, Label: t.Fg, HoverLabel: t.Fg}
})

func homeListRow(name string, shown ggui.Source[bool], unread bool, content ggui.Widget, act ggui.Action) *ui.ButtonWidget {
	return listRow(name, shown, unread, content, act).BindVariant(ggui.Map(shown, func(on bool) *ui.ButtonVariant {
		switch {
		case on:
			return homeShown
		case unread:
			return rowUnread
		}
		return homeQuiet
	}))
}

// directRow is a conversation of the direct messages: a taller row, with a
// face, what the other is doing or how many there are, and the button that
// takes it off the list while the pointer is there.
func directRow(m *Model, c backend.Channel, shown ggui.Source[bool], open ggui.Action) ggui.Widget {
	hover := ggui.State(false)
	written := func() *widget.TextWidget {
		text := widget.Text(c.Name).Size(textSize).LineHeight(1.25).Weight(ggui.WeightMedium).NoWrap().Ellipsis()
		if font := nameFont(c.Peer.NameFont); font != nil {
			text = text.Font(font).Tracking(nameTracking[c.Peer.NameFont])
		}
		return text
	}
	plain := written()
	// The effect of the name shows under the pointer and on the shown one.
	var name ggui.Widget = plain
	if style := c.Peer.Style(); len(style.Colors) > 0 {
		state := ggui.Derived(func(r ggui.Read) [2]bool { return [2]bool{r.Get(hover), r.Get(shown)} })
		name = ggui.View(state, func(on [2]bool) ggui.Widget {
			if !on[0] && !on[1] {
				return plain
			}
			return styledName(c.Name, style, nameType{size: textSize, line: 1.25, weight: ggui.WeightMedium, lines: 1, moves: on[0]})
		})
	}
	// So does its nameplate, and its picture moves.
	lit := ggui.Derived(func(r ggui.Read) bool { return r.Get(hover) || r.Get(shown) })
	shut := "Close DM"
	var face ggui.Widget
	names := []ggui.Widget{widget.Flexible(name)}
	var under ggui.Widget
	if c.Kind == backend.KindDM {
		under = doingLine(c.Doing, !c.Peer.Bot, false)
		peer := c.Peer
		peer.AvatarURL, peer.Name = c.IconURL, c.Name
		face = withStatus(livingFace(peer, 32, lit), c.Status, theme.Sidebar)
		if c.Peer.System {
			// Discord's own is neither here nor away.
			face = livingFace(peer, 32, lit)
			under = ggui.View(shown, func(on bool) ggui.Widget {
				ink := color.Color(theme.MutedFg)
				if on {
					ink = theme.Fg
				}
				return widget.Text("Official Discord Message").Size(12).LineHeight(16.0 / 12).Weight(ggui.WeightMedium).Color(ink).NoWrap().Ellipsis()
			})
		}
		if c.Peer.Tag != "" || c.Peer.Bot || c.Peer.System {
			names = append(names, listTag(m, c.Peer))
		}
	} else {
		shut, face = "Leave Group", groupWithStatus(c, 32, theme.Sidebar)
		if c.Members > 0 {
			under = doingLine(backend.Doing{Says: plural(c.Members, "Member", "Members")}, false, false)
		}
	}
	lines := []ggui.Widget{widget.Row(names...).Gap(4).Align(widget.AlignCenter)}
	if under != nil {
		lines = append(lines, nudged(under, 0, -1))
	}
	end := ggui.View(hover, func(over bool) ggui.Widget {
		switch {
		case over:
			return widget.EmptyBox().Width(24)
		case c.Unread:
			return unreadMark(c)
		}
		return ggui.Empty()
	})
	row := homeListRow(c.Name, shown, c.Unread, widget.Row(
		face, widget.Expanded(widget.Column(lines...).Stretch()), end,
	).Gap(12).Align(widget.AlignCenter), open).Pad(0, 8, 0, m.shape.room())
	button := ggui.If(hover, func() ggui.Widget {
		return widget.Box(ui.ButtonWith(lucide.X.Icon().Size(18), func(u ggui.UI) { m.closeDM(u, c) }).
			Variant(headerIcon).Pad(3).Name(shut+" "+c.Name)).Size(24, 24)
	})
	tall := m.shape.directHeight()
	// What the nameplate fades under, as wide as what is written.
	words := []ggui.Widget{written()}
	if c.Peer.Tag != "" || c.Peer.Bot || c.Peer.System {
		words[0] = widget.Row(widget.Flexible(written()), listTag(m, c.Peer)).Gap(4)
	}
	if line := doingLine(c.Doing, !c.Peer.Bot, false); line != nil {
		words = append(words, line)
	}
	return widget.Within(widget.Stack(nameplatedWhile(lit, widget.Box(row).Height(tall), c.Peer, widget.Column(words...), listPlate(tall, 52))).
		Over(widget.Align(button).Right(), ggui.EdgeInsets{Right: 8})).
		OnHover(func(over bool) { ggui.RunAction(ggui.SetTo(hover, over)) })
}

// plural is a count with the word for one or for many.
func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}

// closeDM takes a conversation off the list. A group is left, which is
// asked about first.
func (m *Model) closeDM(u ggui.UI, c backend.Channel) {
	shut := func(u ggui.UI) {
		m.do("The conversation was not closed", func(ctx context.Context, s backend.Session) error {
			return s.CloseDM(ctx, c.ID)
		}, func(u ggui.UI) {
			if u.Peek(m.Channel) == c.ID {
				m.OpenFriends(u)
			}
		})
	}
	if c.Kind != backend.KindGroupDM {
		shut(u)
		return
	}
	m.confirm(u, "Leave '"+c.Name+"'", []widget.TextSpan{
		widget.Span("Are you sure you want to leave "), widget.Span(c.Name).Weight(ggui.WeightBold),
		widget.Span("? You won't be able to rejoin this group unless you are re-invited."),
	}, "Leave Group", shut)
}

// openChannel shows a channel of the list. A voice channel is joined, and
// shown once the account is in it, as Discord does.
func (m *Model) openChannel(u ggui.UI, c backend.Channel) {
	if c.Kind.Speaks() {
		if call := u.Peek(m.Call); call.Channel != c.ID || call.State == backend.CallNone {
			m.JoinCall(u, c.ID)
			return
		}
	}
	m.SelectChannel(u, c.ID)
}

// sideRow is a row of the channels: a channel or a category, or one who
// talks in a voice channel.
type sideRow struct {
	channel backend.Channel
	// part is what a row is that is no channel, head its name, and on
	// whether its button is on.
	part sidePart
	head string
	on   bool
	// last is whether a thread, or one who talks, is the last of its
	// channel.
	last   bool
	talker backend.Talker
	// room is what is known of a voice channel, where somebody is in it,
	// busy, or it has a status; in is whether the account is.
	room     backend.VoiceRoom
	busy, in bool
}

// lined is whether the row has a second line, for a status.
func (r sideRow) lined() bool {
	return r.channel.Event != "" || r.room.Status != "" || r.in && r.room.May.Has(backend.MaySetVoiceStatus)
}

func (r sideRow) key() string {
	if r.part != sideNone {
		return fmt.Sprintf("part/%d/%s/%d", r.part, r.head, r.channel.ID)
	}
	if r.talker.User.ID.Valid() {
		return r.channel.ID.String() + "/" + r.talker.User.ID.String()
	}
	return r.channel.ID.String()
}

// height is how tall the row is, which its list has to know before the row
// is made.
func (r sideRow) height(s Shape) float64 {
	switch {
	case r.part == sideHead:
		return 22 + s.categoryGap()
	case r.part == sideLine:
		return 10
	case r.part == sideVoices:
		return 43
	case r.talker.User.ID.Valid() && r.last:
		return talkerHeight + 8
	case r.talker.User.ID.Valid():
		return talkerHeight
	case r.channel.Kind == backend.KindCategory:
		return 22 + s.categoryGap()
	case r.channel.Kind == backend.KindDM, r.channel.Kind == backend.KindGroupDM:
		return s.directHeight()
	case r.channel.Kind == backend.KindThread:
		return 2*(s.rowPad()+2) + 18
	}
	if r.lined() {
		return s.rowHeight() + 16
	}
	return s.rowHeight()
}

// sideRows turns a guild's channels, sorted as the backend sorts them, into
// the rows of the list.
func sideRows(m *Model, channels []backend.Channel, call backend.Call) []sideRow {
	rows := make([]sideRow, 0, len(channels))
	for i, c := range channels {
		// The last thread of a channel ends the line they hang on.
		row := sideRow{channel: c, last: i+1 == len(channels) || channels[i+1].Kind != backend.KindThread}
		row.room, row.busy = m.roomAt(c)
		row.in = call.State != backend.CallNone && call.Channel == c.ID && c.Kind.Speaks()
		rows = append(rows, row)
		if row.busy {
			// Those who share a screen are first.
			talkers := m.session.Talkers(c.ID)
			slices.SortStableFunc(talkers, func(a, b backend.Talker) int {
				switch {
				case a.Sharing == b.Sharing:
					return 0
				case a.Sharing:
					return -1
				}
				return 1
			})
			for i, t := range talkers {
				rows = append(rows, sideRow{channel: backend.Channel{ID: c.ID, Kind: c.Kind}, talker: t, last: i == len(talkers)-1})
			}
		}
	}
	return rows
}

// unfolded leaves out the channels of the categories that are folded, but
// for those Discord keeps in sight: the shown one, one with something
// unread that is not muted, and a voice channel someone is in.
func unfolded(m *Model, channels []backend.Channel, folded map[backend.ID]bool, at backend.ID) []backend.Channel {
	if len(folded) == 0 {
		return channels
	}
	out := make([]backend.Channel, 0, len(channels))
	var category backend.ID
	for _, c := range channels {
		switch {
		case c.Kind == backend.KindCategory:
			category = c.ID
			out = append(out, c)
			continue
		case c.Kind != backend.KindThread && !c.ParentID.Valid():
			category = 0
		}
		if !folded[category] || c.ID == at || c.Mentions > 0 || c.Unread && !c.Muted && !c.Kind.Speaks() ||
			c.Kind.Speaks() && m.session != nil && len(m.session.Talkers(c.ID)) > 0 {
			out = append(out, c)
		}
	}
	return out
}

// ToggleCategory folds a category, or opens it again.
func (m *Model) ToggleCategory(u ggui.UI, id backend.ID) {
	folded := maps.Clone(u.Peek(m.Folded))
	if folded == nil {
		folded = map[backend.ID]bool{}
	}
	if folded[id] {
		delete(folded, id)
	} else {
		folded[id] = true
	}
	u.Set(m.Folded, folded)
}

// FoldAll folds every category of the shown server, as Discord's
// "Collapse All Categories" does.
func (m *Model) FoldAll(u ggui.UI) {
	folded := maps.Clone(u.Peek(m.Folded))
	if folded == nil {
		folded = map[backend.ID]bool{}
	}
	for _, c := range u.Peek(m.Channels) {
		if c.Kind == backend.KindCategory {
			folded[c.ID] = true
		}
	}
	u.Set(m.Folded, folded)
}

// categoryEntries is the menu of a category, as Discord's: it marks its
// channels read, folds it or all of them, mutes it and says what the
// account is told of in it.
func (m *Model) categoryEntries(c backend.Channel) []ui.MenuEntry {
	var within []backend.ID
	unread := false
	ggui.RunAction(func(u ggui.UI) {
		for _, ch := range u.Peek(m.Channels) {
			if ch.ParentID == c.ID {
				within = append(within, ch.ID)
				unread = unread || ch.Unread
			}
		}
	})
	folded := ggui.Bind(func(r ggui.Read) bool { return r.Get(m.Folded)[c.ID] }, func(u ggui.UI, _ bool) { m.ToggleCategory(u, c.ID) })
	entries := []ui.MenuEntry{
		ui.MenuItem("Mark As Read", func(u ggui.UI) { m.MarkAllRead(u, within...) }).Disabled(!unread),
		ui.MenuSeparator(),
	}
	entries = append(append(entries, m.followEntries(c)...),
		ui.MenuCheck("Collapse Category", folded),
		ui.MenuItem("Collapse All Categories", func(u ggui.UI) { m.FoldAll(u) }),
		ui.MenuSeparator())
	entries = append(entries, m.muteEntries("Category", c.Muted, c.MutedUntil, func(u ggui.UI, mute backend.Mute) { m.SetMuted(u, c.GuildID, c.ID, mute) })...)
	entries = append(entries, told(ui.Submenu("Notification Settings", notifyEntries(m, c.GuildID, c.ID, c.Notify)...), m.toldOf(c).String()))
	if c.CanManage {
		entries = append(append(entries, m.moveEntries(c)...), ui.MenuSeparator(),
			m.posted("Edit Category", func(u ggui.UI) { m.editChannel(u, c) }),
			m.posted("Delete Category", func(u ggui.UI) { m.confirmDeleteChannel(u, c, nil) }).Destructive())
	}
	return m.withID(entries, "Copy Category ID", c.ID)
}

// categoryRow is the heading over the channels of a category: a tap on it
// folds the category.
func categoryRow(m *Model, c backend.Channel) ggui.Widget {
	// The arrow turns as the category is folded.
	turn := ggui.TweenOf(ggui.Map(m.Folded, func(f map[backend.ID]bool) float64 {
		if f[c.ID] {
			return -math.Pi / 2
		}
		return 0
	}), 100*time.Millisecond)
	chevron := widget.Transform(lucide.ChevronDown.Icon().Size(12)).BindRotate(turn)
	parts := []ggui.Widget{
		widget.Expanded(widget.Align(ui.ButtonWith(widget.Row(
			widget.Flexible(widget.Text(c.Name).Size(14).LineHeight(18.0/14).Weight(ggui.WeightMedium).NoWrap().Ellipsis()),
			chevron,
		).Gap(4).Align(widget.AlignCenter), func(u ggui.UI) { m.ToggleCategory(u, c.ID) }).
			Variant(bareLook).Pad(0).Name("Fold " + c.Name)).Left()),
	}
	if c.CanManage {
		parts = append(parts, categoryAdd(m, c))
	}
	gap := m.shape.categoryGap()
	row := channelZone(m, c, widget.Box(widget.Row(parts...).Gap(4).Align(widget.AlignCenter)).Height(22+gap).Pad(gap-1, m.shape.room()-4, 0, m.shape.room()))
	if c.Muted {
		row = widget.Opacity(row, .5)
	}
	return ui.ContextMenuFunc(row, func() []ui.MenuEntry { return m.categoryEntries(c) })
}

// channelRow is one channel, or one conversation of the direct messages.
func channelRow(m *Model, r sideRow, shownKey ggui.Source[string]) ggui.Widget {
	c, last := r.channel, r.last
	if c.Kind == backend.KindCategory {
		return categoryRow(m, c)
	}
	key := c.ID.String()
	shown := ggui.Equal(shownKey, key)
	open := func(u ggui.UI) { m.openChannel(u, c) }
	menu := func(row ggui.Widget) ggui.Widget {
		return ui.ContextMenuFunc(row, func() []ui.MenuEntry { return m.channelEntries(c) })
	}
	if c.Kind == backend.KindDM || c.Kind == backend.KindGroupDM {
		return menu(directRow(m, c, shown, open))
	}

	if c.Kind == backend.KindThread {
		return threadRow(m, c, shown, open, menu, last)
	}
	return speakRow(m, r, shown, open, menu)
}

// speakRow is the row of a channel that is no thread.
func speakRow(m *Model, r sideRow, shown ggui.Source[bool], open ggui.Action, menu func(ggui.Widget) ggui.Widget) ggui.Widget {
	c := r.channel
	if c.Kind.Speaks() && !r.in {
		// What is written beside a talk is news to those in it.
		c.Unread = false
	}
	text := widget.Text(c.Name).Size(textSize).Weight(ggui.WeightMedium).NoWrap().Ellipsis()
	name := widget.Expanded(text)
	// The icon keeps its color under the pointer, where the name is lit;
	// beside a name with something unread it is lit a little.
	quiet := c.Muted && c.Mentions == 0
	var icon ggui.Widget = ggui.View(shown, func(on bool) ggui.Widget {
		switch {
		case r.busy || r.in || c.Event != "":
			return markOf(c, 20, goodColor)
		case on:
			return markOf(c, 20, nil)
		case c.Unread && !quiet:
			return markOf(c, 20, subtleColor)
		}
		return markOf(c, 20, channelColor)
	})
	if quiet {
		// A muted one is dim, unless it is the one shown.
		seen := ggui.Map(shown, func(on bool) float64 {
			if on {
				return 1
			}
			return .5
		})
		icon, name = widget.Opacity(icon, .5).BindOpacity(seen), widget.Expanded(widget.Opacity(text, .5).BindOpacity(seen))
	}
	// What can be done about the channel shows on the shown one, and under
	// the pointer.
	hover := ggui.State(false)
	acts := ggui.Combine(hover, shown, func(a, b bool) bool { return a || b })
	if r.busy {
		acts = ggui.Combine(hover, shown, func(a, _ bool) bool { return a }) // a clock is there else
	}
	var tools []ggui.Widget
	invite := "Invite to Channel"
	if c.Kind.Speaks() {
		invite = "Invite to Voice"
		tools = append(tools, ui.Tooltip(ui.ButtonWith(glyph("chat", 16), func(u ggui.UI) { m.openVoiceChat(u, c.ID) }).
			Variant(rowTool).Size(tool24).Name("Open the chat of "+c.Name), "Open Chat"))
	}
	if c.CanInvite {
		tools = append(tools, ui.Tooltip(ui.ButtonWith(glyph("invite", 16), func(u ggui.UI) { m.inviteDialog(u, c) }).
			Variant(rowTool).Size(tool24).Name("Invite to "+c.Name), invite))
	}
	if c.CanManage {
		tools = append(tools, ui.Tooltip(ui.ButtonWith(glyph("gear", 16), func(u ggui.UI) { m.editChannel(u, c) }).
			Variant(rowTool).Size(tool24).Name("Edit "+c.Name), "Edit Channel"))
	}
	over := 24*float64(len(tools)) - 4
	parts := []ggui.Widget{widget.Box(widget.Center(icon)).Size(20, m.shape.rowHeight()), name}
	if len(tools) > 0 {
		parts = append(parts, ggui.If(acts, func() ggui.Widget { return widget.EmptyBox().Width(over) }))
	}
	if info := voiceInfo(m, r); info != nil {
		// What can be done takes its place.
		parts = append(parts, ggui.If(ggui.Map(acts, func(on bool) bool { return !on }), func() ggui.Widget { return info }))
	}
	if c.Mentions > 0 {
		parts = append(parts, mentionBadge(c.Mentions))
	}
	room := m.shape.room()
	var content ggui.Widget = widget.Row(parts...).Gap(room).Align(widget.AlignCenter)
	if r.lined() {
		line := eventLine(c.Event)
		if c.Event == "" {
			line = roomLine(m, c, r.room, r.in)
		}
		content = widget.Box(widget.Column(widget.Box(content).Height(m.shape.rowHeight()-2),
			widget.Padding(line, 0, 0, 2, 20+room)).Stretch()).Height(r.height(m.shape))
	}
	row := listRow(c.Name, shown, r.in || c.Unread && !quiet, content, open).Pad(0, room)
	if !c.Kind.Opens() {
		row = row.Disabled(true)
	}
	// One who may change the channel drags it to another place.
	out := menu(channelZone(m, c, row))
	if len(tools) > 0 {
		right := room - 4
		if c.Mentions > 0 {
			right = room + 24
		}
		over := ggui.If(acts, func() ggui.Widget { return widget.Row(tools...) })
		out = widget.Within(
			widget.Stack(out).Over(widget.Align(widget.Box(over).Height(m.shape.rowHeight())).Right().Top(), ggui.EdgeInsets{Right: right}),
		).OnHover(func(over bool) { ggui.RunAction(ggui.SetTo(hover, over)) })
	}
	if c.Unread && c.Mentions == 0 && !quiet {
		// Something unread shows as a mark at the list's edge.
		out = edgeMark(out)
	}
	return out
}

// threadRow is a thread under its channel, as Discord draws one: its name
// alone, smaller, hung on a line that comes down from the channel.
func threadRow(m *Model, c backend.Channel, shown ggui.Source[bool], open ggui.Action, menu func(ggui.Widget) ggui.Widget, last bool) ggui.Widget {
	parts := []ggui.Widget{widget.Expanded(widget.Text(c.Name).Size(14).Weight(ggui.WeightMedium).NoWrap().Ellipsis())}
	if c.Mentions > 0 {
		parts = append(parts, mentionBadge(c.Mentions))
	}
	row := listRow(c.Name, shown, c.Unread, widget.Row(parts...).Gap(8).Align(widget.AlignCenter), open).Pad(m.shape.rowPad()+2, m.shape.room())
	line := func() ggui.Widget { return widget.Expanded(widget.Box(widget.EmptyBox()).Width(2).Fill(replySpine)) }
	// The line reaches over the gap to the next.
	elbow, below, reach := "thread-tee", line(), -2.0
	if last {
		elbow, below, reach = "thread-elbow", widget.Expanded(widget.EmptyBox()), 0
	}
	above := widget.Box(widget.EmptyBox()).Size(2, m.shape.rowPad()+3).Fill(replySpine)
	spine := widget.Column(above, widget.SVGFrom(art(elbow)).Size(10, 16).Color(replySpine), below)
	out := widget.Stack(widget.Padding(menu(row), 0, 0, 0, 28)).Over(widget.Align(spine).Left(), ggui.EdgeInsets{Left: m.shape.room() + 8, Bottom: reach})
	if c.Unread && c.Mentions == 0 {
		return edgeMark(out)
	}
	return out
}

// MarkAllRead marks channels read up to their latest messages.
func (m *Model) MarkAllRead(u ggui.UI, channels ...backend.ID) {
	if m.session == nil {
		return
	}
	if slices.Contains(channels, m.heldUnread) {
		m.heldUnread = 0
	}
	m.session.MarkAllRead(channels)
	if slices.Contains(channels, u.Peek(m.Channel)) {
		// The line over what was new stays, as in Discord.
		u.Set(m.FreshDone, true)
	}
}

// toldOf is what the account is told of in a channel, that of its
// category or its server where nothing is chosen for it.
func (m *Model) toldOf(c backend.Channel) backend.Notify {
	if c.Notify != backend.NotifyDefault || m.session == nil {
		return c.Notify
	}
	if c.ParentID.Valid() {
		for _, in := range m.session.Channels(c.GuildID) {
			// A thread goes by its channel, and that by its category.
			if in.ID == c.ParentID {
				return m.toldOf(in)
			}
		}
	}
	if n := m.guildNow(c.GuildID).Notify; n != backend.NotifyDefault {
		return n
	}
	return backend.NotifyAll
}

// titleEntries are what the menu of the shown channel's name in the header
// offers: Discord has muting first there.
func (m *Model) titleEntries(c backend.Channel) []ui.MenuEntry {
	guild := c.GuildID
	if !c.ID.Valid() || !guild.Valid() || guild == backend.Home || c.Kind == backend.KindThread {
		return m.channelEntries(c)
	}
	entries := m.muteEntries("Channel", c.Muted, c.MutedUntil, func(u ggui.UI, mute backend.Mute) { m.SetMuted(u, guild, c.ID, mute) })
	entries = append(entries, ui.MenuSeparator(),
		told(ui.Submenu("Notification Settings", notifyEntries(m, guild, c.ID, c.Notify)...), m.toldOf(c).String()))
	if c.CanManage {
		entries = append(entries, m.posted("Edit Channel", func(u ggui.UI) { m.editChannel(u, c) }))
	}
	entries = append(entries, ui.MenuSeparator())
	if c.CanInvite {
		entries = append(entries, m.posted("Invite to Channel", func(u ggui.UI) { m.inviteDialog(u, c) }))
	}
	entries = append(entries, ui.MenuItem("Copy Link", func(ggui.UI) { ggui.CurrentClipboard().Write(channelLink(guild, c.ID)) }))
	if c.CanManage {
		entries = append(entries, m.ownerEntries(c, true)...)
	}
	return m.withID(entries, "Copy Channel ID", c.ID)
}

// openVoiceChat shows what is written in a voice channel, without joining
// it.
func (m *Model) openVoiceChat(u ggui.UI, channel backend.ID) {
	m.SelectChannel(u, channel)
	m.showVoiceChat(u, true)
}

// channelEntries are what the menu of a channel in the list offers, in
// the order of Discord's.
func (m *Model) channelEntries(c backend.Channel) []ui.MenuEntry {
	direct := c.Kind == backend.KindDM || c.Kind == backend.KindGroupDM
	guild := c.GuildID
	if direct {
		guild = backend.Home
	}
	copies := func(text string) ggui.Action { return func(ggui.UI) { ggui.CurrentClipboard().Write(text) } }
	if c.Peer.System {
		return m.withID(m.withID([]ui.MenuEntry{m.posted("Close DM", func(u ggui.UI) { m.closeDM(u, c) })},
			"Copy User ID", c.Peer.ID), "Copy Channel ID", c.ID)
	}
	if c.Kind == backend.KindDM && c.Peer.ID.Valid() {
		return m.directEntries(c, true)
	}
	entries := []ui.MenuEntry{
		ui.MenuItem("Mark As Read", func(u ggui.UI) { m.MarkAllRead(u, c.ID) }).Disabled(!c.Unread),
		ui.MenuSeparator(),
	}
	if c.CanInvite {
		to := "Invite to Channel"
		if c.Kind == backend.KindVoice {
			to = "Invite to Voice"
		}
		entries = append(entries, m.posted(to, func(u ggui.UI) { m.inviteDialog(u, c) }))
	}
	if !direct {
		where := channelLink(guild, c.ID)
		if c.Kind != backend.KindThread {
			entries = append(entries, m.followEntries(c)...)
		}
		entries = append(entries, ui.MenuItem("Copy Link", copies(where)), ui.MenuSeparator())
		if c.Kind.Speaks() {
			// What is written beside the talk, without joining it.
			entries = append(entries, m.posted("Open Chat", func(u ggui.UI) { m.openVoiceChat(u, c.ID) }))
			if room, _ := m.roomAt(c); room.May.Has(backend.MaySetVoiceStatus) {
				entries = append(entries, m.posted("Set Channel Status", func(u ggui.UI) { m.statusDialog(u, c) }))
			}
			entries = append(entries, ui.MenuSeparator())
		}
	}
	if c.Kind == backend.KindThread {
		return m.withID(menuGroups([]ui.MenuEntry{entries[0]}, m.threadActs(c, true), m.threadHears(c),
			m.threadDelete(c), m.threadJoin(c, !c.Joined)), "Copy Thread ID", c.ID)
	}
	what := "Channel"
	if direct {
		what = "Conversation"
	}
	group := c.Kind == backend.KindGroupDM
	if group {
		entries = append(entries, m.posted("Edit Group", func(u ggui.UI) { m.editGroupDialog(u, c) }), ui.MenuSeparator())
	}
	entries = append(entries, m.muteEntries(what, c.Muted, c.MutedUntil, func(u ggui.UI, mute backend.Mute) { m.SetMuted(u, guild, c.ID, mute) })...)
	if !direct && !c.Kind.Speaks() {
		entries = append(entries, told(ui.Submenu("Notification Settings", notifyEntries(m, guild, c.ID, c.Notify)...), m.toldOf(c).String()))
	}
	if c.CanManage && !direct {
		entries = append(append(entries, m.moveEntries(c)...), ui.MenuSeparator(),
			m.posted("Edit Channel", func(u ggui.UI) { m.editChannel(u, c) }))
		entries = append(entries, m.ownerEntries(c, false)...)
	}
	if group {
		entries = append(entries, ui.MenuSeparator(), m.posted("Leave Group", func(u ggui.UI) { m.closeDM(u, c) }).Destructive())
	}
	return m.withID(entries, "Copy Channel ID", c.ID)
}

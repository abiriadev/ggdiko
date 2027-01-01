package app

import (
	"context"
	"fmt"
	"image/color"
	"maps"
	"slices"
	"strconv"
	"time"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// suggested is how many channels that are not followed are listed over the
// rest.
const suggested = 5

// sidePart is a row among the channels that is none.
type sidePart int

const (
	sideNone sidePart = iota
	// sideHead is a heading, and sideLine a line between two parts.
	sideHead
	sideLine
	// sideVoices is the button that lists the voice channels that are not
	// followed, or puts them away.
	sideVoices
)

// listing is the channels of a server as they are listed, in parts.
type listing struct {
	// pinned are those kept over the rest, and offered those that are not
	// followed but have something for the account.
	pinned, offered []backend.Channel
	// main is the rest, under its categories.
	main []backend.Channel
	// voices are the voice channels that are not followed, under their
	// categories, and hidden whether there are more.
	voices []backend.Channel
	hidden bool
}

// listChannels is which channels of a server are listed, and where, by
// Discord's rules: all of them, or those the account follows.
func (m *Model) listChannels(g backend.Guild, channels []backend.Channel, hideMuted, voices bool, folded map[backend.ID]bool, at backend.ID) listing {
	var out listing
	byID := make(map[backend.ID]backend.Channel, len(channels))
	for _, c := range channels {
		byID[c.ID] = c
	}
	talked := func(c backend.Channel) bool { return m.session != nil && len(m.session.Talkers(c.ID)) > 0 }
	// The shown one stays, and one that mentions the account.
	kept := func(c backend.Channel) bool { return c.ID == at || c.Mentions > 0 }
	follows := func(c backend.Channel) bool { return !g.Follows || c.Followed || byID[c.ParentID].Followed }
	pinned := func(id backend.ID) bool { return byID[id].Top }
	var main, apart []backend.Channel
	for _, c := range channels {
		if c.Kind == backend.KindThread {
			// A thread is where its channel is.
			switch from := byID[c.ParentID]; {
			case from.Top:
				out.pinned = append(out.pinned, c)
			case follows(from):
				main = append(main, c)
			case kept(c) || c.Unread && !c.Muted:
				out.offered = append(out.offered, c)
			}
			continue
		}
		if c.Kind == backend.KindCategory {
			// Which of them have channels is known only after.
			main, apart = append(main, c), append(apart, c)
			continue
		}
		switch {
		case c.Top:
			out.pinned = append(out.pinned, c)
		case g.Guided && g.Follows && c.Resource && c.ID != at:
			// The guide leads there.
		case follows(c):
			if !hideMuted || !c.Muted || kept(c) {
				main = append(main, c)
			}
		case kept(c) && !(c.Kind.Speaks() && (voices || talked(c))):
			out.offered = append(out.offered, c)
		case c.Kind.Speaks():
			if voices || talked(c) {
				apart = append(apart, c)
			} else {
				out.hidden = true
			}
		}
	}
	main = unfolded(m, main, folded, at)
	if g.Follows {
		// Only a category that is followed shows with nothing in it, to
		// who can fill it.
		some := map[backend.ID]bool{}
		for _, c := range channels {
			if c.Kind != backend.KindCategory && c.Kind != backend.KindThread {
				some[c.ParentID] = some[c.ParentID] || follows(c) && !pinned(c.ID)
			}
		}
		main = slices.DeleteFunc(main, func(c backend.Channel) bool {
			return c.Kind == backend.KindCategory && !some[c.ID] && !c.Followed
		})
	}
	out.main = main
	for i, c := range apart {
		if c.Kind != backend.KindCategory || i+1 < len(apart) && apart[i+1].Kind != backend.KindCategory {
			out.voices = append(out.voices, c)
		}
	}
	n := 0
	out.offered = slices.DeleteFunc(out.offered, func(c backend.Channel) bool {
		n++
		return n > suggested && !kept(c)
	})
	return out
}

// listedRows are the rows of a server's channels.
func (m *Model) listedRows(l listing, follows, voices bool, call backend.Call) []sideRow {
	var out []sideRow
	part := func(name string, channels []backend.Channel) {
		if len(channels) > 0 {
			out = append(out, sideRow{part: sideHead, head: name})
			out = append(out, sideRows(m, channels, call)...)
		}
	}
	part("Pinned Channels", l.pinned)
	part("Suggested", l.offered)
	if len(out) > 0 && len(l.main) > 0 {
		out = append(out, sideRow{part: sideLine, head: "channels"})
	}
	out = append(out, sideRows(m, l.main, call)...)
	if !follows || len(l.voices) == 0 && !l.hidden {
		return out
	}
	if len(l.voices) > 0 {
		out = append(out, sideRow{part: sideLine, head: "voices"})
		if !voices {
			out = append(out, sideRow{part: sideHead, head: "Active Now"})
			l.voices = slices.DeleteFunc(l.voices, func(c backend.Channel) bool { return c.Kind == backend.KindCategory })
		}
		for _, row := range sideRows(m, l.voices, call) {
			if row.channel.Kind == backend.KindCategory {
				row = sideRow{part: sideHead, head: row.channel.Name, channel: backend.Channel{ID: row.channel.ID}}
			}
			out = append(out, row)
		}
	}
	return append(out, sideRow{part: sideVoices, on: voices})
}

// partRow draws a row that is no channel.
func (m *Model) partRow(r sideRow) ggui.Widget {
	switch r.part {
	case sideLine:
		return widget.Padding(widget.Align(ui.Divider()).Bottom(), 0, 8)
	case sideVoices:
		name := "Show All"
		if r.on {
			name = "Hide Voice Channels"
		}
		return widget.Padding(widget.Column(ui.ButtonWith(widget.Row(glyph("voice", 20),
			widget.Text(name).Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).NoWrap()).Gap(4).Align(widget.AlignCenter), m.toggleVoices).
			Secondary().Size(ui.ButtonLarge).Name(name)).Stretch(), 3, 9, 0, 8)
	}
	gap := m.shape.categoryGap()
	return widget.Box(widget.Align(widget.Text(r.head).Size(14).LineHeight(18.0/14).Weight(ggui.WeightMedium).Color(channelColor).NoWrap().Ellipsis()).Left()).
		Height(22+gap).Pad(gap-1, 8, 0, 8)
}

// toggleVoices lists the voice channels of the shown server that are not
// followed, or puts them away again.
func (m *Model) toggleVoices(u ggui.UI) {
	open := maps.Clone(u.Peek(m.VoiceOpen))
	if open == nil {
		open = map[backend.ID]bool{}
	}
	id := u.Peek(m.Guild)
	if open[id] = !open[id]; !open[id] {
		delete(open, id)
	}
	u.Set(m.VoiceOpen, open)
}

// listsAll is whether all the channels of a server count as followed: none
// was ever chosen.
func listsAll(g backend.Guild, channels []backend.Channel) bool {
	return !g.Follows && !slices.ContainsFunc(channels, func(c backend.Channel) bool { return c.Followed })
}

// followChannel has a channel, or all of a category, listed or not. Where nothing
// was chosen yet, all the others are from then on.
func (m *Model) followChannel(_ ggui.UI, guild, channel backend.ID, on bool) {
	g := m.guildNow(guild)
	m.do("That did not work", func(ctx context.Context, s backend.Session) error {
		all := s.Channels(guild)
		if !listsAll(g, all) {
			return s.FollowChannels(ctx, guild, on, channel)
		}
		rest := []backend.ID{}
		for _, c := range all {
			if c.Kind != backend.KindThread && c.Kind != backend.KindCategory && c.ID != channel {
				rest = append(rest, c.ID)
			}
		}
		if on {
			rest = append(rest, channel)
		}
		return s.FollowChannels(ctx, guild, true, rest...)
	}, nil)
}

// listAll has all the channels of a server listed, or those followed.
func (m *Model) listAll(guild backend.ID, on bool) {
	g := m.guildNow(guild)
	m.do("That did not work", func(ctx context.Context, s backend.Session) error {
		all := s.Channels(guild)
		if on || !listsAll(g, all) {
			return s.FollowSome(ctx, guild, !on)
		}
		var every []backend.ID
		for _, c := range all {
			if c.Kind != backend.KindThread && c.Kind != backend.KindCategory {
				every = append(every, c.ID)
			}
		}
		return s.FollowChannels(ctx, guild, true, every...)
	}, nil)
}

// showAll is the entry of a community's menus that lists all its channels.
func (m *Model) showAll(guild backend.ID) ui.MenuCheckEntry {
	return ui.MenuCheck("Show All Channels", ggui.Bind(func(r ggui.Read) bool {
		for _, g := range r.Get(m.Guilds) {
			if g.ID == guild {
				return !g.Follows
			}
		}
		return true
	}, func(_ ggui.UI, on bool) { m.listAll(guild, on) }))
}

// pinChannel has a channel over the others, or no longer.
func (m *Model) pinChannel(c backend.Channel, on bool) {
	m.do("That did not work", func(ctx context.Context, s backend.Session) error { return s.PinChannel(ctx, c.GuildID, c.ID, on) }, nil)
}

// followEntries are what the menu of a channel offers to have it over the
// others, or in the list at all.
func (m *Model) followEntries(c backend.Channel) []ui.MenuEntry {
	var out []ui.MenuEntry
	if c.Kind != backend.KindCategory {
		name := "Pin Channel to Top"
		if c.Top {
			name = "Unpin Channel"
		}
		out = append(out, ui.MenuItem(name, func(ggui.UI) { m.pinChannel(c, !c.Top) }))
	}
	if !m.guildNow(c.GuildID).Follows {
		return out
	}
	id, on, name := c.ID, !c.Followed, "Add to Channel List"
	if c.Followed {
		name = "Remove from Channel List"
	}
	if m.session != nil && c.ParentID.Valid() {
		for _, p := range m.session.Channels(c.GuildID) {
			if p.ID == c.ParentID && p.Followed {
				id, on, name = p.ID, false, "Unfollow Channel Category"
			}
		}
	}
	return append(out, ui.MenuItem(name, func(u ggui.UI) { m.followChannel(u, c.GuildID, id, on) }))
}

// liveNotice is what goes on in the shown server, over its channels: an
// event, until it is put away.
func (m *Model) liveNotice() ggui.Widget {
	type notice struct {
		guild   backend.ID
		event   backend.LiveEvent
		channel backend.Channel
		in      bool
		// who talks there: some of them, and how many.
		who [3]backend.User
		n   int
	}
	now := ggui.Derived(func(r ggui.Read) notice {
		id := r.Get(m.Guild)
		for _, g := range r.Get(m.Guilds) {
			if g.ID != id || !g.Live.ID.Valid() || slices.Contains(r.Get(m.LiveHidden), uint64(g.Live.ID)) {
				continue
			}
			n := notice{guild: id, event: g.Live}
			if g.Live.Channel.Valid() {
				r.Get(m.Voices)
				for _, c := range r.Get(m.Channels) {
					if c.ID == g.Live.Channel {
						n.channel = backend.Channel{ID: c.ID, Name: c.Name, Kind: c.Kind, Private: c.Private}
					}
				}
				if m.session != nil {
					talkers := m.session.Talkers(g.Live.Channel)
					n.n = len(talkers)
					for i := range min(len(n.who), n.n) {
						n.who[i] = talkers[i].User
					}
				}
				call := r.Get(m.Call)
				n.in = call.State != backend.CallNone && call.Channel == g.Live.Channel
			}
			return n
		}
		return notice{}
	})
	return ggui.View(now, func(n notice) ggui.Widget {
		if !n.event.ID.Valid() {
			return ggui.Empty()
		}
		head, where := "Live Now", n.channel.Name
		small := func(s string) *widget.TextWidget {
			return widget.Text(s).Size(12).LineHeight(16.0 / 12).Color(channelColor).NoWrap().Ellipsis()
		}
		var mark ggui.Widget = markOf(n.channel, 16, channelColor)
		act := ui.Button("Join", func(u ggui.UI) { m.openChannel(u, n.channel) }).Name("Join " + n.event.Name)
		if !n.event.Channel.Valid() {
			head, where, mark = "Happening Now", n.event.Where, glyph("place", 16).Color(channelColor)
			act = ui.Button("Event Details", func(u ggui.UI) { m.eventDialog(u, n.guild, n.event.ID, func() {}) })
		}
		parts := []ggui.Widget{
			widget.Row(widget.EmptyBox().Size(8, 8).Radius(4).Fill(statusOnline), widget.EmptyBox().Width(4),
				widget.Expanded(widget.Text(head).Size(12).LineHeight(16.0/12).Weight(ggui.WeightSemibold).Color(goodColor).NoWrap()),
				ui.ButtonWith(lucide.X.Icon().Size(16).Color(channelColor), func(u ggui.UI) {
					hidden := append(slices.Clone(u.Peek(m.LiveHidden)), uint64(n.event.ID))
					u.Set(m.LiveHidden, hidden[max(0, len(hidden)-50):])
				}).Variant(bareLook).Pad(0, 2).Radius(4).Name("Close")).Align(widget.AlignCenter),
			widget.Padding(widget.Text(n.event.Name).Size(16).LineHeight(1.25).Weight(ggui.WeightSemibold).Color(strongColor).MaxLines(2), 8, 0, 0, 0),
			widget.Padding(widget.Row(mark, widget.Flexible(small(where))).Gap(4).Align(widget.AlignCenter), 8, 0, 0, 0),
		}
		if n.n > 0 {
			var faces []ggui.Widget
			for _, u := range n.who[:min(n.n, len(n.who))] {
				faces = append(faces, picture(u.AvatarURL, u.Name, 16, 8))
			}
			said := n.who[0].Name
			if n.n > 1 {
				said = fmt.Sprintf("%s and %s", said, plural(n.n-1, "other", "others"))
			}
			parts = append(parts, widget.Padding(widget.Row(widget.Row(faces...).Gap(-4), widget.Flexible(small(said))).Gap(8).Align(widget.AlignCenter), 8, 0, 0, 0))
		}
		if !n.in {
			parts = append(parts, widget.Padding(widget.Row(widget.Expanded(act.Variant(successButton).Size(ui.ButtonSmall))), 8, 0, 0, 0))
		}
		return widget.Column(widget.Padding(widget.Column(parts...).Stretch(), 8, 16), ui.Divider()).Stretch()
	})
}

// eventLine is the name of the event that goes on in a voice channel,
// under that of the channel.
func eventLine(name string) ggui.Widget {
	return widget.Text(name).Size(12).LineHeight(16.0 / 12).Color(theme.MutedFg).NoWrap().Ellipsis()
}

// Members are the pages that show who is in a server: those who keep it in
// order have it over the channels of a community.
const membersKey = "members"

// OpenMembers shows who is in the shown server.
func (m *Model) OpenMembers(u ggui.UI) { m.openPage(u, PageMembers) }

// keeps is what it takes to see who is in a server.
const keeps = backend.MayManageServer | backend.MayManageRoles | backend.MayKick | backend.MayBan

// keptMembersPage is who is in the shown server, in place of a channel.
func keptMembersPage(m *Model) ggui.Widget {
	return ggui.Component(func(ggui.Build) ggui.Widget {
		var g backend.Guild
		ggui.RunAction(func(u ggui.UI) { g = m.shownGuild(u) })
		return widget.Column(
			pageHead(m, glyph("members", 20).Color(subtleColor), "Members"),
			ui.Divider(),
			widget.Expanded(widget.Scroll(widget.Padding(membersTable(m, g), 16))),
		).Stretch()
	})
}

// chooseNote says what the channels are ticked for, until it is put away.
func chooseNote(m *Model) ggui.Widget {
	return ggui.View(m.ChoseChannels, func(done bool) ggui.Widget {
		if done {
			return ggui.Empty()
		}
		said := func(spans ...widget.TextSpan) ggui.Widget {
			return widget.RichText(spans...).Size(16).LineHeight(1.25)
		}
		// A list of channels: one is liked, and one goes.
		bar := func(left, seen float64, end ggui.Widget) ggui.Widget {
			return widget.Padding(widget.Row(widget.Opacity(glyph("hash", 16).Color(rgb(0xffffff)), seen), widget.Opacity(widget.EmptyBox().Size(84, 6).Radius(3).Fill(rgb(0xffffff)), seen), end).
				Gap(9).Align(widget.AlignCenter), 0, 0, 0, left)
		}
		art := widget.Box(widget.Padding(widget.Column(
			bar(0, 1, lucide.Heart.Icon().Size(11).Color(statusOnline)),
			bar(0, .6, ggui.Empty()),
			bar(18, .2, lucide.X.Icon().Size(16).Color(rgb(0xda3e44))),
			bar(0, .6, ggui.Empty()),
		).Gap(9), 11, 0, 0, 11)).Size(180, 125).Radius(8).Fill(rgb(0x393a41))
		return widget.Padding(widget.Box(widget.Stack(
			widget.Padding(widget.Row(widget.Align(widget.Box(widget.Align(art).Top()).Size(180, 113).Clip()).Bottom(), widget.Flexible(widget.Column(
				widget.Text("Choose Your Channels").Size(20).LineHeight(1.2).Weight(ggui.WeightSemibold).Color(strongColor),
				widget.Padding(said(widget.Span("Customize what's on your channel list, so you see just the stuff you care about.")), 8, 0, 4, 0),
				said(widget.Span("Tip:").Weight(ggui.WeightSemibold), widget.Span(" Channels with mentions will always appear on your channel list, even if you hide them.")),
			))).Gap(24).Align(widget.AlignCenter), 16, 26, 0, 16),
		).Over(widget.Align(ui.ButtonWith(lucide.X.Icon().Size(24).Color(subtleColor), ggui.SetTo(m.ChoseChannels, true)).Variant(bareLook).Size(tool24).Name("Close")).Right().Top(), ggui.Insets(12)),
		).Radius(8).Clip().Fill(theme.Sidebar), 16, 0, 8, 0)
	})
}

// browsedRow is a channel to have listed or not, with what there is to
// know of it. fixed is for one whose whole category is followed.
func (m *Model) browsedRow(g backend.Guild, c backend.Channel, on, fixed bool) ggui.Widget {
	ink := color.Color(theme.Fg)
	if fixed {
		ink = theme.MutedFg
	}
	text := []ggui.Widget{widget.Row(
		markOf(c, 20, channelColor),
		widget.Flexible(widget.Text(c.Name).Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).Color(ink).NoWrap().Ellipsis()),
	).Gap(8).Align(widget.AlignCenter)}
	small := func(s string) *widget.TextWidget {
		return widget.Text(s).Size(12).LineHeight(16.0 / 12).Color(theme.Fg).NoWrap()
	}
	var notes []ggui.Widget
	if at := m.session.Latest(c.ID); !c.Kind.Speaks() && !at.IsZero() {
		notes = append(notes, small("Active "+relativeTime(at, time.Now())))
	}
	if c.Topic != "" {
		if len(notes) > 0 {
			notes = append(notes, small("\u00b7"))
		}
		notes = append(notes, widget.Flexible(topicLine(m, firstLine(c.Topic)).Size(12).LineHeight(16.0/12).Weight(ggui.WeightRegular).Color(theme.Fg)))
	}
	high := 36.0
	if len(notes) > 0 {
		text, high = append(text, widget.Row(notes...).Gap(4).Align(widget.AlignCenter)), 40
	}
	box := checkMark(on)
	if fixed {
		box = widget.Opacity(box, .5)
	}
	view := "View"
	switch {
	case c.Kind.Speaks():
		view = "Join"
	case c.Kind == backend.KindForum:
		view = "Open"
	}
	over := ggui.State(false)
	row := ui.ButtonWith(widget.Box(widget.Row(
		widget.Expanded(widget.Column(text...).Gap(4).Stretch()),
		ggui.If(over, func() ggui.Widget { return widget.EmptyBox().Width(72) }),
		box,
	).Align(widget.AlignCenter)).Height(high), func(u ggui.UI) { m.followChannel(u, g.ID, c.ID, !on) }).
		Ghost().Start().Pad(8, 12).Radius(0).Name("Follow " + c.Name).Selected(on)
	var whole ggui.Widget = row
	if fixed {
		whole = ui.Tooltip(row.Disabled(true), "You must unfollow this category to add or remove specific channels.")
	}
	// Under the pointer it can be looked at.
	return ui.ContextMenuFunc(widget.Within(widget.Stack(whole).Over(widget.Align(ggui.If(over, func() ggui.Widget {
		return ui.Button(view, func(u ggui.UI) { m.openChannel(u, c) }).Secondary().Size(ui.ButtonSmall).Name(view + " " + c.Name)
	})).At(1, .5), ggui.EdgeInsets{Right: 48})).OnHover(func(in bool) { ggui.RunAction(ggui.SetTo(over, in)) }),
		func() []ui.MenuEntry { return m.channelEntries(c) })
}

// channelCount is how many channels the shown server has to look through.
func (m *Model) channelCount() ggui.Widget {
	n := ggui.Map(m.Channels, func(chs []backend.Channel) int {
		n := 0
		for _, c := range chs {
			if c.Kind != backend.KindCategory && c.Kind != backend.KindThread && c.Kind.Opens() {
				n++
			}
		}
		return n
	})
	return ggui.View(n, func(n int) ggui.Widget {
		return widget.Box(widget.Align(widget.Text(strconv.Itoa(n)).Size(12).LineHeight(16.0/12).Weight(ggui.WeightSemibold).Color(strongColor).NoWrap()).At(.5, .5)).
			MinWidth(16).Height(16).Pad(0, 4).Radius(8).Fill(countTint)
	})
}

// countTint is the ground of a count that asks for nothing.
var countTint = color.NRGBA{0x97, 0x97, 0x9f, 0x29}

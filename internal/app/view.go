package app

import (
	"context"
	"image/color"
	"slices"
	"strconv"
	"strings"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/platform"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/icons"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/markup"
)

// Sizes of the window's fixed parts, in logical pixels.
const (
	// sideWidth is the rail and the channels together, whatever the
	// density makes of the rail, until it is dragged to another between
	// sideMin and sideMax.
	sideWidth     = 375
	sideMin       = 264
	sideMax       = 432
	headerHeight  = 48
	titleHeight   = 32
	guildIconSize = 40
	// guildIconRadius rounds a server's icon.
	guildIconRadius = 12
	// textSize is the size of the names of channels and members.
	textSize = 16
)

// Root is the window's content: the login screen until a session is up,
// then the client.
func Root(m *Model) ggui.Widget {
	// Connecting keeps the login screen, with its controls held, so a
	// refused token comes back to the field it was typed in. An account
	// whose token was kept is waited for instead.
	screen := ggui.Derived(func(r ggui.Read) Phase {
		p := r.Get(m.Phase)
		if p == PhaseConnecting {
			if r.Get(m.Returning) {
				return PhaseStarting
			}
			return PhaseLogin
		}
		return p
	})
	return measured(&m.width, ggui.View(screen, func(p Phase) ggui.Widget {
		switch p {
		case PhaseStarting:
			return loadingView(m)
		case PhaseLogin:
			return loginView(m)
		}
		lost := ggui.If(m.Lost, func() ggui.Widget { return loadingView(m) })
		return widget.Stack(widget.EmptyBox()).Expand().Over(clientView(m), ggui.EdgeInsets{}).Over(lost, ggui.EdgeInsets{})
	}))
}

func clientView(m *Model) ggui.Widget {
	// A choice about the client's shape builds it again: its parts read the
	// shape as they are built.
	return ggui.View(m.Shape, func(s Shape) ggui.Widget {
		m.shape = s
		playing.Store(&s.opts)
		// The rail and the channels are one ground, with the account's panel
		// across the foot of both.
		around := func(w ggui.Widget) ggui.Widget { return w }
		if s.DarkSide {
			around = m.darkened
		}
		side := widget.Box(around(widget.Box(widget.Column(
			widget.Expanded(widget.Row(guildRail(m), widget.Expanded(framed(channelPane(m)))).Stretch()),
			accountPanel(m),
		).Stretch()).Fill(theme.Sidebar))).BindWidth(m.SideWidth)
		page := widget.Column(ui.Divider(), widget.Expanded(chatPane(m))).Stretch()
		// Onyx has the same ground on both sides, and a line between them.
		ruled := ggui.Map(m.ThemeMode, func(t ThemeChoice) bool { return t == ThemeOnyx })
		client := withShortcuts(m, widget.Within(widget.Measured(widget.Column(
			around(atOnce(titleBar(m))),
			widget.Expanded(widget.Row(
				widget.Stack(side).Over(widget.Align(sideHandle(m)).Right()),
				ggui.If(ruled, func() ggui.Widget { return ui.Divider().Vertical() }),
				widget.Expanded(page),
			).Stretch()),
		).Stretch(), m.window)).
			OnDown(func(ggui.PointerEvent) { m.byKeys = false }).
			OnKey(func(ev ggui.KeyEvent) bool { return typeIntoComposer(m, ev) }))
		client = withFloating(m, client)
		if s.StillMotion {
			return ggui.Provide(ggui.ReducedMotionKey, true, client)
		}
		return client
	})
}

// darkened has child in Ash where the client is in Light.
func (m *Model) darkened(child ggui.Widget) ggui.Widget {
	return provideLook(ggui.Combine3(m.ThemeMode, ggui.SystemDark(), m.TextScale, func(choice ThemeChoice, system bool, scale float64) *theme.Theme {
		if choice = choice.Resolve(system); choice == ThemeLight {
			choice = ThemeAsh
		}
		return Theme(choice, scale)
	}), child)
}

// framed draws the line around the channels: over them and down their
// left, round where the two meet.
func framed(pane ggui.Widget) ggui.Widget {
	inner := widget.Box(widget.Padding(pane, 1, 0, 0, 1)).Corners(ggui.Corners{TopLeft: 12}).Clip()
	// The line is a box's whose other two sides are past the pane.
	line := widget.Box(widget.EmptyBox()).Corners(ggui.Corners{TopLeft: 12}).Border(1, theme.Border)
	return widget.Box(widget.Stack(inner).Over(line, ggui.EdgeInsets{Right: -2, Bottom: -2})).Clip()
}

// helpURL is where Discord answers questions.
const helpURL = "https://support.discord.com"

// titleBar is the strip across the top of the client, as Discord has it:
// what is shown in the middle, and at its end the inbox and the way to
// help.
func titleBar(m *Model) ggui.Widget {
	type place struct {
		name, icon string
		home       bool
	}
	at := ggui.Derived(func(r ggui.Read) place {
		if r.Get(m.Page) == PageDiscover {
			return place{name: "Discover"}
		}
		id := r.Get(m.Guild)
		for _, g := range r.Get(m.Guilds) {
			if g.ID == id {
				return place{name: g.Name, icon: g.IconURL}
			}
		}
		if r.Get(m.Page) == PageFriends {
			return place{name: "Friends", home: true}
		}
		return place{name: "Direct Messages", home: true}
	})
	middle := ggui.View(at, func(p place) ggui.Widget {
		var mark ggui.Widget
		switch {
		case p.home:
			mark = glyph("discord", 16).Color(subtleColor)
			if p.name == "Friends" {
				mark = glyph("person", 16).Color(subtleColor)
			}
		case p.name == "Discover":
			mark = glyph("compass", 16).Color(subtleColor)
		default:
			if mark = picture(p.icon, p.name, 16, 4); p.icon == "" {
				mark = lettered(widget.Text(initials(p.name)).Size(initialsSize(16, p.name)).Color(theme.Fg), 16)
			}
		}
		return widget.Row(mark, widget.Text(p.name).Size(14).Weight(ggui.WeightMedium).Color(theme.Fg).NoWrap().Ellipsis()).
			Gap(8).Align(widget.AlignCenter)
	})
	help := ui.Tooltip(ui.ButtonWith(glyph("help", 18), func(ggui.UI) {
		_ = platform.OpenURL(helpURL)
	}).Variant(titleTool).Size(tool24).Name("Help"), "Help")
	return widget.Box(widget.Stack(widget.Center(middle)).
		Over(widget.Align(widget.Row(inboxButton(m), help).Gap(12).Align(widget.AlignCenter)).Right(), ggui.EdgeInsets{Right: 12})).
		Height(titleHeight).Fill(theme.Sidebar)
}

// railBadge puts a count of mentions on the corner of a rail entry.
func railBadge(entry ggui.Widget, mentions int) ggui.Widget {
	if mentions == 0 {
		return entry
	}
	return cornerMark(entry, mentionBadge(mentions))
}

// pausedBadge is the mark of a server nobody can come into for now.
func pausedBadge() ggui.Widget {
	return widget.Semantics(widget.Box(widget.Center(glyph("pause", 10).Color(strongColor))).Size(16, 16).Radius(8).Fill(rowTint), ggui.RoleText, "Invites paused")
}

// cornerMark puts a badge at the lower corner of an entry of the rail.
func cornerMark(entry, badge ggui.Widget) ggui.Widget {
	// The ring in the rail's color sets the badge off from the icon.
	badge = widget.Box(badge).Pad(3).Radius(11).Fill(theme.Sidebar)
	return widget.Stack(entry).Over(nudged(widget.Align(badge).Right().Bottom(), 3, 3))
}

// mentionBadge is a count of mentions, as a red pill.
func mentionBadge(n int) ggui.Widget {
	text := strconv.Itoa(n)
	if n > 99 {
		text = "99+"
	}
	// No Center here: it would take all the width it is offered.
	pad := 4.0
	if n < 10 {
		// One figure is in a circle, whatever its width.
		return widget.Box(widget.Center(
			widget.Text(text).Size(12).LineHeight(16.0/12).Weight(ggui.WeightSemibold).Color(badgeText).NoWrap(),
		)).Size(16, 16).Radius(8).Fill(badgeFill)
	}
	return widget.Box(
		widget.Text(text).Size(12).LineHeight(16.0/12).Weight(ggui.WeightSemibold).Color(badgeText).NoWrap(),
	).Pad(0, pad).Radius(8).Fill(badgeFill)
}

// unreadMark is what a channel's row carries at its end: its mentions, or
// a dot while it only has something unread.
func unreadMark(c backend.Channel) ggui.Widget {
	if c.Mentions > 0 {
		return mentionBadge(c.Mentions)
	}
	return widget.EmptyBox().Size(8, 8).Radius(4).Fill(strongColor)
}

// channelMark is the mark of a channel of a kind in a list: Discord's
// leaning hash for one of text.
// markName names the client's own icon of a channel, if it has one: with a
// lock where not everyone may come.
func markName(c backend.Channel) string {
	if c.Post {
		return "chat"
	}
	if c.Rules {
		return "rules"
	}
	name := kindGlyph(c.Kind)
	if c.Private && (name == "hash" || name == "voice") {
		name += "-lock"
	}
	return name
}

// markOf is the icon of a channel, in the color around it when ink is nil.
func markOf(c backend.Channel, size float64, ink color.Color) ggui.Widget {
	if name := markName(c); name != "" {
		g := glyph(name, size)
		if ink != nil {
			g = g.Color(ink)
		}
		return g
	}
	icon := channelIcon(c.Kind).Size(size)
	if ink != nil {
		icon = icon.Color(ink)
	}
	return icon
}

func channelMark(k backend.ChannelKind, size float64) ggui.Widget {
	if name := kindGlyph(k); name != "" {
		return glyph(name, size)
	}
	return channelIcon(k).Size(size)
}

// kindGlyph names the client's own icon of a kind of channel, if it has
// one.
func kindGlyph(k backend.ChannelKind) string {
	switch k {
	case backend.KindText:
		return "hash"
	case backend.KindVoice:
		return "voice"
	case backend.KindStage:
		return "stage"
	case backend.KindAnnouncement:
		return "announce"
	case backend.KindForum:
		return "forum"
	case backend.KindThread:
		return "thread"
	}
	return ""
}

func channelIcon(k backend.ChannelKind) *icons.Widget {
	switch k {
	case backend.KindVoice, backend.KindStage:
		return lucide.Volume2.Icon()
	case backend.KindAnnouncement:
		return lucide.Megaphone.Icon()
	case backend.KindForum:
		return lucide.MessagesSquare.Icon()
	case backend.KindDM:
		return lucide.AtSign.Icon()
	case backend.KindGroupDM:
		return lucide.Users.Icon()
	}
	return lucide.Hash.Icon()
}

// topicLine is a channel's topic on one line, with what it marks drawn as
// in a message.
func topicLine(m *Model, topic string) *widget.RichTextWidget {
	b := &bodyBuilder{m: m}
	spans := b.open(plainCode(markup.ParseInline(strings.Join(strings.Fields(topic), " "))))
	return widget.RichText(spans...).Size(14).Weight(ggui.WeightMedium).Color(theme.MutedFg).NoWrap().Ellipsis()
}

// plainCode gives inline code back as the text it was written as: the
// header's line shows it so in Discord, backticks and all.
func plainCode(nodes []markup.Inline) []markup.Inline {
	out := make([]markup.Inline, len(nodes))
	for i, n := range nodes {
		if n.Kind == markup.CodeSpan {
			n = markup.Inline{Kind: markup.Text, Text: "`" + n.Text + "`"}
		}
		n.Children = plainCode(n.Children)
		out[i] = n
	}
	return out
}

// topicDialog shows the whole topic of a channel, as Discord does when
// its line in the header is pressed. The sizes are Discord's: a box 480
// wide with 24 around, the heading at 20 over the channel's name, the
// topic at 16 on lines of 22, and a button of 40 in the corner to close.
func (m *Model) topicDialog(u ggui.UI, c backend.Channel) {
	var shown ggui.OverlayHandle
	under := widget.Row(
		markOf(c, 18, nil),
		widget.Flexible(widget.Text(c.Name).Size(16).LineHeight(1.25).Color(theme.MutedFg).NoWrap().Ellipsis()),
	).Gap(4).Align(widget.AlignCenter)
	head := widget.Row(
		widget.Expanded(widget.Column(
			widget.Text("Channel Topic").Size(20).LineHeight(1.2).Weight(ggui.WeightSemibold).Color(theme.Fg),
			under,
		).Gap(8)),
	).Align(widget.AlignStart)
	shut := ui.ButtonWith(lucide.X.Icon().Size(24).Color(subtleColor), func(ggui.UI) { shown.Dismiss() }).
		Ghost().Pad(0).Radius(8).Name("Close")
	// A topic is marked within its lines only, as in Discord: a heading, a
	// list or a block of code is the text it was written as.
	b := &bodyBuilder{m: m}
	var lines []ggui.Widget
	for _, line := range strings.Split(strings.TrimSpace(c.Topic), "\n") {
		if strings.TrimSpace(line) == "" {
			lines = append(lines, widget.EmptyBox().Height(22))
			continue
		}
		spans := b.open(plainCode(markup.ParseInline(line)))
		lines = append(lines, widget.RichText(spans...).Size(16).LineHeight(1.375).Color(theme.Fg))
	}
	body := widget.Column(lines...).Stretch()
	shown = arrive(u, ggui.OverlaySpec{
		Layer: ggui.LayerModal, Modal: true, TrapFocus: true, DismissOnEsc: true, DismissOnScrim: true,
		Scrim: windowScrim,
		Build: func(func()) ggui.Widget {
			box := widget.Box(widget.Column(
				head,
				widget.Box(widget.Scroll(body)).MaxHeight(560),
			).Gap(24).Stretch()).Width(480).Pad(24).Radius(12).Fill(theme.Popover).Border(1, theme.Border)
			// The button sits 8 from the corner, over the box's own edge.
			whole := widget.Stack(box).Over(widget.Align(widget.Box(shut).Size(40, 40)).At(1, 0), ggui.EdgeInsets{Left: 8, Top: 8, Right: 8, Bottom: 8})
			return widget.Padding(widget.Center(widget.Semantics(whole, ggui.RoleDialog, "Channel Topic")), 56, 24)
		},
	})
}

// chatPane is the shown channel: its header, its messages and the
// composer.
func chatPane(m *Model) ggui.Widget {
	return ggui.View(m.Page, func(p Page) ggui.Widget {
		switch p {
		case PageFriends:
			return widget.Column(
				widget.Box(friendsHeader(m)).Height(headerHeight).Pad(0, 16, 0, m.shape.pad()),
				ui.Divider(),
				widget.Expanded(friendsPage(m)),
			).Stretch()
		case PageRequests:
			return requestsPage(m)
		case PageGuide:
			return guidePage(m)
		case PageRoles:
			return channelsAndRolesPage(m)
		case PageBoosts:
			return boostsPage(m)
		case PageMembers:
			return keptMembersPage(m)
		case PageDiscover:
			return discoverPage(m)
		}
		return channelPage(m)
	})
}

// aside is what a button of the header has beside a chat: the members, or
// in a direct message the other's profile.
type aside struct{ shown, dm, official, narrow, searching bool }

// addToDMButton has others come into a direct message: with one it makes a
// group, and into a group it invites.
func addToDMButton(m *Model) ggui.Widget {
	now := ggui.Map(m.Current, func(c backend.Channel) backend.Channel {
		if c.Kind != backend.KindDM && c.Kind != backend.KindGroupDM || c.Peer.System {
			return backend.Channel{}
		}
		return backend.Channel{ID: c.ID, Kind: c.Kind, Members: c.Members, Peer: backend.User{ID: c.Peer.ID}}
	})
	return ggui.View(now, func(c backend.Channel) ggui.Widget {
		if !c.ID.Valid() {
			return ggui.Empty()
		}
		tip, act := "Add to DM", func(u ggui.UI) { m.pickFriends(u, c.Peer.ID) }
		if c.Kind == backend.KindGroupDM {
			tip, act = "Invite to Group DM", func(u ggui.UI) { m.groupInviteDialog(u, c) }
		}
		return ui.Tooltip(ui.ButtonWith(glyph("invite", 20), act).Variant(toolLook).Size(tool32).Name(tip), tip)
	})
}

func channelPage(m *Model) ggui.Widget {
	name := ggui.Map(m.Current, func(c backend.Channel) string { return c.Name })
	// A thread is named after the channel it is in.
	parent := ggui.Derived(func(r ggui.Read) backend.Channel {
		c := r.Get(m.Current)
		if c.Kind != backend.KindThread {
			return backend.Channel{}
		}
		all := r.Get(m.Channels)
		if i := slices.IndexFunc(all, func(in backend.Channel) bool { return in.ID == c.ParentID }); i >= 0 {
			return backend.Channel{ID: c.ParentID, Name: all[i].Name, Kind: all[i].Kind, Private: all[i].Private}
		}
		return backend.Channel{ID: c.ParentID, Name: m.channelName(c.ParentID)}
	})
	// topical is what the header says of a channel after its name.
	type topical struct {
		channel backend.Channel
		// found is whether what is said in it may be shown on the web.
		found bool
	}
	webbed := m.webUntold()
	topic := ggui.Derived(func(r ggui.Read) topical {
		c := r.Get(m.Current)
		var t topical
		t.found = m.onTheWeb(r)
		// A thread has no topic, and a forum's is its guidelines, which
		// are not for one line.
		if c.Kind != backend.KindThread && c.Kind != backend.KindForum && strings.TrimSpace(c.Topic) != "" {
			t.channel = backend.Channel{ID: c.ID, Name: c.Name, Topic: c.Topic, Kind: c.Kind}
		}
		return t
	})
	forum := ggui.Map(m.Current, func(c backend.Channel) backend.Channel {
		if c.Kind != backend.KindForum {
			return backend.Channel{}
		}
		return backend.Channel{ID: c.ID, Name: c.Name, Topic: c.Topic, Kind: c.Kind, CanManage: c.CanManage, ReadOnly: c.ReadOnly}
	})
	kind := ggui.Map(m.Current, func(c backend.Channel) backend.ChannelKind { return c.Kind })
	room := ggui.State(ggui.Size{W: 1000})
	// What is shown gives way to the tools, and is cut where it has no room.
	named := widget.Row(
		ggui.View(ggui.Map(m.Current, func(c backend.Channel) backend.Channel {
			return backend.Channel{Kind: c.Kind, Private: c.Private, Post: c.Post, Rules: c.Rules}
		}), func(c backend.Channel) ggui.Widget {
			if c.Kind == backend.KindThread {
				return ggui.Empty() // after the channel it is in
			}
			if c.Kind == backend.KindDM {
				// A direct message is headed by the face of the other, as
				// in Discord.
				return ggui.View(ggui.Map(m.Current, func(c backend.Channel) backend.Channel {
					return backend.Channel{Name: c.Name, IconURL: c.IconURL, Status: c.Status, Peer: backend.User{System: c.Peer.System}}
				}), func(c backend.Channel) ggui.Widget {
					if c.Peer.System {
						return ggui.Empty()
					}
					return withStatus(picture(c.IconURL, c.Name, 20, 10), c.Status, theme.Bg)
				})
			}
			return markOf(c, 20, channelColor)
		}),
		ggui.View(ggui.Combine(parent, ggui.Map(m.Current, func(c backend.Channel) bool { return c.Post }), func(p backend.Channel, post bool) threadHead {
			return threadHead{p, post}
		}), func(h threadHead) ggui.Widget {
			if !h.over.ID.Valid() {
				return ggui.Empty()
			}
			return widget.Row(
				markOf(h.over, 20, channelColor),
				widget.Box(ui.ButtonWith(widget.Text(h.over.Name).Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).NoWrap().Ellipsis(),
					func(u ggui.UI) { m.SelectChannel(u, h.over.ID) }).Variant(headName).Pad(0, 1).Radius(4).Name("Channel "+h.over.Name)).MaxWidth(200),
				widget.Box(widget.Center(lucide.ChevronRight.Icon().Size(12).Color(theme.MutedFg))).Size(10, 24),
				markOf(backend.Channel{Kind: backend.KindThread, Post: h.post}, 20, channelColor),
			).Gap(8).Align(widget.AlignCenter)
		}),
		ui.ContextMenuFunc(widget.Box(headerTitle(name)).MaxWidth(360), func() []ui.MenuEntry {
			var cur backend.Channel
			ggui.RunAction(func(u ggui.UI) { cur = u.Peek(m.Current) })
			return m.titleEntries(cur)
		}),
		ggui.View(ggui.Map(m.Current, func(c backend.Channel) backend.Channel {
			if c.Kind != backend.KindAnnouncement {
				return backend.Channel{}
			}
			return backend.Channel{ID: c.ID, Name: c.Name, Kind: c.Kind}
		}), func(c backend.Channel) ggui.Widget {
			if !c.ID.Valid() {
				return ggui.Empty()
			}
			return ui.Button("Follow", func(u ggui.UI) { m.followDialog(u, c) }).Outline().Size(ui.ButtonSmall).Name("Follow #" + c.Name)
		}),
		widget.Expanded(ggui.View(topic, func(t topical) ggui.Widget {
			var parts []ggui.Widget
			if t.found {
				// As Discord has it: a dot, and the word for a channel of a
				// server that can be found.
				parts = append(parts,
					widget.Padding(widget.EmptyBox().Size(4, 4).Radius(2).Fill(theme.Border), 0, 4, 0, 0),
					widget.Stack(widget.Box(widget.Center(ui.Tooltip(widget.Text("Discoverable").Size(14).Weight(ggui.WeightMedium).Color(theme.MutedFg).NoWrap(),
						"Messages in this channel may be shown on web pages."))).Height(headerHeight)).
						Over(ggui.If(webbed, webNotch), ggui.EdgeInsets{}))
			}
			if t.channel.ID.Valid() {
				// A line sets the topic off: one line of it, which opens
				// the whole.
				parts = append(parts,
					widget.EmptyBox().Size(1, 16).Fill(theme.Border),
					widget.Flexible(ui.ButtonWith(topicLine(m, t.channel.Topic), func(u ggui.UI) { m.topicDialog(u, t.channel) }).
						Ghost().Pad(0).Radius(4).Name("Open Channel Topic")))
			}
			return widget.Row(parts...).Gap(8).Align(widget.AlignCenter)
		})),
	).Gap(8).Align(widget.AlignCenter)
	about := widget.Box(ggui.If(ggui.Map(kind, func(k backend.ChannelKind) bool { return k == backend.KindGroupDM }), func() ggui.Widget {
		return widget.Row(widget.Flexible(ui.ContextMenuFunc(groupTitle(m), func() []ui.MenuEntry {
			var cur backend.Channel
			ggui.RunAction(func(u ggui.UI) { cur = u.Peek(m.Current) })
			return m.titleEntries(cur)
		})))
	}).Else(func() ggui.Widget { return named })).Clip()
	// What Discord itself says is only read: nothing is done about it.
	official := ggui.Map(m.Current, func(c backend.Channel) bool { return c.Peer.System })
	header := widget.Box(widget.Row(
		widget.Expanded(about),
		callButton(m),
		threadsButton(m),
		muteButton(m),
		ggui.View(ggui.Combine(forum, official, func(f backend.Channel, system bool) bool { return f.ID.Valid() || system }), func(none bool) ggui.Widget {
			if none {
				return ggui.Empty()
			}
			return pinsButton(m)
		}),
		addToDMButton(m),
		ggui.View(ggui.Derived(func(r ggui.Read) aside {
			dm := r.Get(m.Current).Kind == backend.KindDM
			return aside{r.Get(m.ShowMembers), dm, r.Get(official), dm && r.Get(m.window).W < profileBeside, r.Get(m.ShowSearch)}
		}), func(now aside) ggui.Widget {
			if now.official {
				return ggui.Empty()
			}
			look, tip, on := toolLook, "Show ", now.shown && !now.narrow && !now.searching
			if on {
				look, tip = toolOn, "Hide "
			}
			mark := ggui.Widget(glyph("members", 20))
			if now.dm {
				tip, mark = tip+"User Profile", glyph("profile", 20)
			} else {
				tip += "Member List"
			}
			if now.narrow {
				tip += " (Unavailable)"
			}
			return ui.Tooltip(
				ui.ButtonWith(mark, func(u ggui.UI) { u.Toggle(m.ShowMembers) }).
					Variant(look).Size(tool32).Name("Member List").Selected(on).Disabled(now.narrow),
				tip,
			)
		}),
		threadMore(m),
		widget.Padding(searchField(m, ggui.Map(room, func(s ggui.Size) float64 {
			// It gives way in a narrow window, down to its glass.
			return min(max(64, s.W-344), searchFieldWidth)
		})), 0, 0, 0, 4),
	).Gap(m.shape.room()).Align(widget.AlignCenter)).Height(headerHeight).Pad(0, 8, 0, m.shape.pad())

	hasChannel := ggui.Map(m.Channel, backend.ID.Valid)
	body := ggui.If(hasChannel, func() ggui.Widget {
		return ggui.View(forum, func(f backend.Channel) ggui.Widget {
			if f.ID.Valid() {
				return forumPage(m, f)
			}
			chat := widget.Column(
				widget.Expanded(messageList(m)),
				ggui.View(ggui.Map(m.Current, func(c backend.Channel) backend.Channel {
					if c.Peer.System {
						return backend.Channel{Peer: backend.User{System: true}}
					}
					if !c.ReadOnly {
						return backend.Channel{}
					}
					return backend.Channel{ID: c.ID, Name: c.Name, Kind: c.Kind, ReadOnly: true}
				}), func(c backend.Channel) ggui.Widget {
					if c.Peer.System {
						return officialBar(m)
					}
					if c.ReadOnly {
						return readOnlyBar(m, c)
					}
					return composer(m)
				}),
			).Stretch()
			// A voice channel has its talk in the middle, and what is
			// written beside it.
			return ggui.View(kind, func(k backend.ChannelKind) ggui.Widget {
				if !k.Speaks() {
					// The screens shared in the call of a direct message
					// show over what is written there.
					return widget.Column(callScreens(m), widget.Expanded(chat)).Stretch()
				}
				return voicePage(m, chat)
			})
		})
	}).Else(func() ggui.Widget {
		return ui.EmptyState("Nothing to show", "There is no conversation here you can read.")
	})

	// The search takes the member list's place while it is open.
	searching := ggui.Combine(m.ShowSearch, hasChannel, func(show, has bool) bool { return show && has })
	// A voice channel shows those in it, not all who could come.
	showMembers := ggui.Derived(func(r ggui.Read) bool {
		if r.Get(m.Current).Kind == backend.KindDM && r.Get(m.window).W < profileBeside {
			return false
		}
		return r.Get(m.ShowMembers) && r.Get(hasChannel) && !r.Get(searching) && !r.Get(kind).Speaks()
	})
	// A voice channel has its header over the call.
	return ggui.If(ggui.Map(kind, backend.ChannelKind.Speaks), func() ggui.Widget { return body }).Else(func() ggui.Widget {
		return widget.Column(
			widget.Measured(atOnce(header), room),
			ui.Divider(),
			widget.Expanded(widget.Row(
				widget.Expanded(widget.Column(ggui.If(webbed, func() ggui.Widget { return webBar(m) }), widget.Expanded(body)).Stretch()),
				ggui.If(searching, func() ggui.Widget { return searchPane(m) }),
				ggui.If(showMembers, func() ggui.Widget { return membersPane(m) }),
			).Stretch()),
		).Stretch()
	})
}

// profileBeside is how wide the window has to be for a profile to stand
// beside a direct message.
const profileBeside = 1132

// membersPane lists who can see the shown channel, under the headings
// Discord groups them by.
func membersPane(m *Model) ggui.Widget {
	// Beside a direct message is the profile of the other, as in Discord.
	peer := ggui.Map(m.Current, func(c backend.Channel) backend.User {
		if c.Kind != backend.KindDM {
			return backend.User{}
		}
		return c.Peer
	})
	return ggui.View(peer, func(who backend.User) ggui.Widget {
		if !who.ID.Valid() {
			return memberList(m)
		}
		return widget.Padding(profileSide(m, who), 8)
	})
}

// memberList lists who can see the shown channel.
func memberList(m *Model) ggui.Widget {
	// Each row lives as long as its member is listed: what the list hears
	// of others, and of this one, leaves an open card of it open. Only
	// those near what is in view are made: a server may have thousands.
	talking := m.inVoiceNow()
	rows := widget.VirtualList(ggui.Map(m.Members, func(l backend.MemberList) []backend.MemberRow { return l.Rows }),
		func(r backend.MemberRow) string {
			if r.Section != "" {
				return "section/" + r.Section
			}
			return r.Member.User.ID.String()
		},
		func(_ ggui.Build, key string, item ggui.Source[backend.MemberRow]) ggui.Widget {
			if strings.HasPrefix(key, "section/") {
				return ggui.View(item, func(row backend.MemberRow) ggui.Widget {
					dash := " \u2014 "
					if row.Section == "Members" && m.inGroup() {
						dash = "\u2014" // as Discord has it here alone
					}
					var head ggui.Widget = widget.Text(row.Section + dash + strconv.Itoa(row.Count)).Size(14).LineHeight(18.0 / 14).Weight(ggui.WeightMedium).
						Color(channelColor).NoWrap().Ellipsis()
					if row.SectionIcon != "" {
						// The role's picture goes before its name, as in Discord.
						head = widget.Row(roleIcon(backend.User{RoleIcon: row.SectionIcon}, 20), widget.Flexible(head)).Gap(4).Align(widget.AlignCenter)
					}
					return widget.Padding(head, m.shape.pad()+3, 4, 3, m.shape.pad()-8)
				})
			}
			open := ggui.State(false)
			now := func() (row backend.MemberRow) {
				ggui.RunAction(func(u ggui.UI) { row = u.Peek(item) })
				return row
			}
			face := ggui.View(item, func(row backend.MemberRow) ggui.Widget {
				return ggui.View(ggui.Map(talking, func(in map[backend.ID]bool) bool { return in[row.Member.User.ID] }), func(talks bool) ggui.Widget {
					return memberRow(m, row.Member, talks, open)
				})
			})
			card := ggui.If(open, func() ggui.Widget { return profilePopout(m, now().Member.User, ggui.SetTo(open, false)) })
			popup := widget.Popup(face, card).BindOpen(open).Side(widget.PopupLeft).Gap(cardGap + 8)
			return ui.ContextMenuFunc(popup, func() []ui.MenuEntry {
				return m.userEntries(now().Member.User)
			})
		}).EstimatedExtent(42).Gap(2).Else(func() ggui.Widget { return widget.Padding(ui.Caption("No members to show yet."), 16) })
	// Under those of a group is the way to have more.
	group := ggui.Map(m.Current, func(c backend.Channel) backend.Channel {
		if c.Kind != backend.KindGroupDM {
			return backend.Channel{}
		}
		return backend.Channel{ID: c.ID, Kind: c.Kind, Members: c.Members}
	})
	more := ggui.View(group, func(c backend.Channel) ggui.Widget {
		if !c.ID.Valid() {
			return ggui.Empty()
		}
		return widget.Padding(widget.Box(widget.Row(widget.Expanded(groupInviteButton(m, c).Name("Invite more to the group"))).Stretch()).Height(40), 4, 16, 16, 16)
	})
	list := sideScroll(widget.Scroll(widget.Column(widget.Padding(rows, 1, 8, 12, 8), more).Stretch()))
	return widget.Row(
		ui.Divider().Vertical(),
		widget.Box(list).Width(m.shape.membersWidth()),
	).Stretch()
}

// inGroup is whether a group is shown.
func (m *Model) inGroup() (group bool) {
	ggui.RunAction(func(u ggui.UI) { group = u.Peek(m.Current).Kind == backend.KindGroupDM })
	return group
}

// memberRow is a member in the list of them: its picture with whether it
// is around, its name in its role's color, and what it is doing,
// which for one that talks is to be in voice. open shows its card.
func memberRow(m *Model, mem backend.Member, talks bool, open *ggui.StateValue[bool]) ggui.Widget {
	who, away := mem.User, mem.Status == backend.StatusOffline
	hover := ggui.State(false)
	if mem.Color != 0 {
		who.Color = mem.Color
	}
	// Made twice: for the row, and for the nameplate to measure.
	title := func() ggui.Widget {
		// A name with no color is gray here, and lit under the pointer.
		var name ggui.Widget = widget.Text(who.Name).Size(textSize).Weight(ggui.WeightMedium).NoWrap().Ellipsis()
		if who.Color != 0 || who.Color2 != 0 || who.NameFont != 0 {
			name = roleNamed(m, who, textSize, ggui.WeightMedium, true, hover)
		}
		// The tag of a server and the gem of one who boosts this one follow
		// the name, as in Discord, which shows no role's picture here.
		after := []ggui.Widget{widget.Flexible(name)}
		if mem.User.Tag != "" {
			after = append(after, tagChip(nil, mem.User.Tag, mem.User.TagBadge, 0))
		}
		if mem.Owner {
			owner := "Server Owner"
			if m.inGroup() {
				owner = "Group Owner"
			}
			after = append(after, ui.Tooltip(glyph("crown", 14).Color(crownColor), owner))
		}
		if !mem.Boosting.IsZero() {
			after = append(after, ui.Tooltip(widget.SVGFrom(art("boost")).Size(14, 14).Color(rgb(0xff73fa)), "Server boosting since "+mem.Boosting.Local().Format("Jan 2, 2006")))
		}
		if len(after) > 1 {
			name = widget.Row(after...).Gap(4).Align(widget.AlignCenter)
		}
		return name
	}
	// The second line lies two higher than its place, as in Discord.
	words, text := title(), widget.Box(widget.Align(title()).Left()).Height(20)
	if line := doingLine(mem.Doing, !mem.User.Bot, talks); line != nil {
		words = widget.Column(words, doingLine(mem.Doing, !mem.User.Bot, talks))
		text = widget.Box(widget.Column(text, nudged(line, 0, -2)).Stretch()).Height(34)
	}
	pic := livingFace(mem.User, 32, hover)
	if !away {
		pic = withStatus(pic, mem.Status, theme.Bg)
	}
	row := nameplated(ui.ButtonWith(widget.Row(
		pic,
		widget.Expanded(text),
	).Gap(12).Align(widget.AlignCenter), ggui.SetTo(open, true)).
		BindVariant(ggui.Map(open, func(on bool) *ui.ButtonVariant {
			// It is lit as long as its card is open.
			if on {
				return rowShown
			}
			return platedRow(mem.User)
		})).Start().Pad(4, 8, 4, m.shape.room()).Radius(8).Name("Profile of "+mem.User.Name), mem.User, words, listPlate(42, 52))
	row = widget.Within(row).OnHover(func(over bool) { ggui.RunAction(ggui.SetTo(hover, over)) })
	if !away {
		return row
	}
	// Those away are dim until the pointer is over them or their card is
	// open, as Discord has them.
	return dimmed(row, .3, open)
}

// typeIntoComposer sends what is typed or pasted while something of the
// client other than a text field has the keys to the message field, as
// Discord does: the field takes the keys and the character. Other keys
// held with Ctrl, Alt or the command key are shortcuts and are left alone,
// and so is all of it where there is no message field.
func typeIntoComposer(m *Model, ev ggui.KeyEvent) bool {
	if ev.Kind != ggui.KeyPress {
		return false
	}
	if ev.Key == ggui.KeyV && ev.Mods.Cmd() && !ev.Mods.Alt {
		return m.intoComposer(func(u ggui.UI) string {
			if m.PasteFiles(u) || m.PastePicture(u) {
				return ""
			}
			return ggui.CurrentClipboard().Read()
		})
	}
	if ev.Mods.Ctrl || ev.Mods.Alt || ev.Mods.Meta || ev.IMEInputSource {
		return false
	}
	if m.turnPage(ev) {
		return true
	}
	if ev.Key == ggui.KeyEscape && !ev.Mods.Shift {
		caught := false
		ggui.RunAction(func(u ggui.UI) { caught = m.decline(u) || m.CatchUp(u) })
		return caught
	}
	typed := typedKeys[ev.Key]
	if ev.Key >= ggui.KeyA && ev.Key <= ggui.KeyZ {
		at := byte(ev.Key - ggui.KeyA)
		typed = string([]byte{'a' + at, 'A' + at})
	}
	if typed == "" {
		return false
	}
	if ev.Mods.Shift {
		typed = typed[1:]
	}
	return m.intoComposer(func(ggui.UI) string { return typed[:1] })
}

// typedKeys are the characters of the keys that are not letters, without
// Shift and with it. A key press says the key and not what the layout has
// on it, so they are those of a US keyboard.
var typedKeys = map[ggui.KeyboardKey]string{
	ggui.KeyDigit1: "1!", ggui.KeyDigit2: "2@", ggui.KeyDigit3: "3#", ggui.KeyDigit4: "4$", ggui.KeyDigit5: "5%",
	ggui.KeyDigit6: "6^", ggui.KeyDigit7: "7&", ggui.KeyDigit8: "8*", ggui.KeyDigit9: "9(", ggui.KeyDigit0: "0)",
	ggui.KeyBackquote: "`~", ggui.KeyMinus: "-_", ggui.KeyEqual: "=+", ggui.KeyBracketLeft: "[{", ggui.KeyBracketRight: "]}",
	ggui.KeyBackslash: "\\|", ggui.KeySemicolon: ";:", ggui.KeyQuote: "'\"", ggui.KeyComma: ",<", ggui.KeyPeriod: ".>",
	ggui.KeySlash: "/?",
}

// intoComposer puts what text returns at the end of the draft and has the
// message field take the keys. It reports whether there is such a field.
func (m *Model) intoComposer(text func(ggui.UI) string) bool {
	taken := false
	ggui.RunAction(func(u ggui.UI) {
		cur := u.Peek(m.Current)
		if u.Peek(m.Page) != PageChat || !cur.ID.Valid() || cur.ReadOnly || cur.Kind == backend.KindForum {
			return
		}
		draft := u.Peek(m.Draft) + text(u)
		u.Set(m.Draft, draft)
		m.composer.Focus()
		// The caret goes after what was typed, where the next letter is
		// to go, once the field has the new text.
		m.port.Post(func(ggui.UI) {
			if m.Offers.input != nil {
				m.Offers.input.Select(len(draft), len(draft))
			}
		})
		taken = true
	})
	return taken
}

// nudged paints a widget moved by dx, dy without moving what is around
// it, in a Stack, a Column or wherever it is.
func nudged(w ggui.Widget, dx, dy float64) ggui.Widget {
	return widget.Transform(w).Translate(dx, dy)
}

// withStatus puts a status dot on the corner of an account's picture,
// ringed in the color of what is behind it.
func withStatus(pic ggui.Widget, s backend.Status, behind color.Color) ggui.Widget {
	// Discord cuts a hole of 16 out of a picture of 32, around a mark of
	// 10 whose middle is 5 from the picture's corner.
	return widget.Stack(pic).Over(nudged(widget.Align(statusMark(s, 10, 3, behind)).Right().Bottom(), 3, 3))
}

// statusMark is the mark of a status in Discord's shapes: a dot for one
// online, a crescent for one idle, a bar across for one not to be
// disturbed and a ring for one away. It is size wide, in a ring of the
// color behind it.
func statusMark(s backend.Status, size, ring float64, behind color.Color) ggui.Widget {
	if s == backend.StatusPhone {
		return phoneMark(size, ring, behind)
	}
	// What is cut out of the dot is drawn over it, in the color behind.
	var cut ggui.Widget
	var at ggui.EdgeInsets
	switch s {
	case backend.StatusIdle:
		cut = widget.EmptyBox().Size(size*.75, size*.75).Radius(size * .375).Fill(behind)
		// The crescent's hole reaches past the dot's corner.
		cut = nudged(cut, -size*.125, -size*.125)
	case backend.StatusDND:
		cut = widget.EmptyBox().Size(size*.75, size*.25).Radius(size * .125).Fill(behind)
		at = ggui.EdgeInsets{Left: size * .125, Top: size * .375}
	case backend.StatusOnline:
	default:
		cut = widget.EmptyBox().Size(size*.5, size*.5).Radius(size * .25).Fill(behind)
		at = ggui.EdgeInsets{Left: size * .25, Top: size * .25}
	}
	var dot ggui.Widget = widget.EmptyBox().Size(size, size)
	if cut != nil {
		dot = widget.Stack(dot).Over(widget.Align(cut).Left().Top(), at)
	}
	return widget.Box(widget.Box(dot).Size(size, size).Radius(size / 2).Fill(statusColor(s)).Clip()).
		Pad(ring).Radius(size/2 + ring).Fill(behind)
}

// phoneMark stands for the dot of one online from a phone alone: as wide
// as the dot, and half as high again, with the screen and the button under
// it cut out.
func phoneMark(size, ring float64, behind color.Color) ggui.Widget {
	screen := widget.EmptyBox().Size(size*.75, size*.75).Fill(behind)
	button := widget.EmptyBox().Size(size*.25, size*.25).Radius(size * .125).Fill(behind)
	phone := widget.Stack(widget.EmptyBox().Size(size, size*1.5)).
		Over(widget.Align(screen).Left().Top(), ggui.EdgeInsets{Left: size * .125, Top: size * .25}).
		Over(widget.Align(button).Left().Top(), ggui.EdgeInsets{Left: size * .375, Top: size * 1.125})
	return widget.Box(widget.Box(phone).Size(size, size*1.5).Radius(size * .1875).Fill(statusOnline)).
		Pad(ring).Radius(size * .42).Fill(behind)
}

func statusColor(s backend.Status) color.Color {
	switch s {
	case backend.StatusOnline, backend.StatusPhone:
		return statusOnline
	case backend.StatusIdle:
		return statusIdle
	case backend.StatusDND:
		return statusDND
	}
	return statusOffline
}

// threadHead is what stands before the name of a thread in its header: the
// channel it is in, and whether it is a post of a forum.
type threadHead struct {
	over backend.Channel
	post bool
}

// headName is the name of that channel, which opens it.
var headName = buttonLook("head-name", func(t *theme.Theme) ui.ButtonStyle {
	return ui.ButtonStyle{Label: theme.Fg, HoverLabel: theme.Fg}
})

// headerTitle is the name of what a page shows, in its header.
func headerTitle(name ggui.Source[string]) ggui.Widget {
	return widget.TextOf(name).Size(16).Weight(ggui.WeightMedium).Color(strongColor).NoWrap().Ellipsis()
}

// followDialog asks which channel of the account's servers an
// announcement channel is to be followed into.
func (m *Model) followDialog(u ggui.UI, c backend.Channel) {
	if m.session == nil {
		return
	}
	chosen := ggui.State(backend.ID(0))
	var rows []ggui.Widget
	for _, g := range m.guilds {
		for _, into := range m.session.Channels(g.ID) {
			if !into.CanWebhook || into.Kind != backend.KindText {
				continue
			}
			rows = append(rows, ui.ButtonWith(widget.Row(
				lucide.Hash.Icon().Size(16).Color(subtleColor),
				widget.Text(into.Name).NoWrap().Ellipsis(),
				widget.Expanded(widget.Align(widget.Text(g.Name).Size(12).Color(theme.MutedFg).NoWrap().Ellipsis()).Right()),
			).Gap(8).Align(widget.AlignCenter), func(u ggui.UI) { u.Set(chosen, into.ID) }).
				Ghost().Start().BindSelected(ggui.Equal(chosen, into.ID)).
				Name("Into #"+into.Name))
		}
	}
	var dialog ggui.OverlayHandle
	body := []ggui.Widget{ui.Caption("Updates published in #" + c.Name + " will be posted in the channel you choose.")}
	if len(rows) == 0 {
		body = append(body, widget.Text("You need the Manage Webhooks permission in a server to follow a channel there.").Color(theme.MutedFg))
	} else {
		body = append(body, widget.Box(widget.Scroll(widget.Column(rows...).Gap(2).Stretch())).MaxHeight(280))
	}
	dialog = u.Present(ui.Dialog("Follow this channel", widget.Column(body...).Gap(12).Stretch()).Name("Follow this channel").Width(440).
		Footer(ui.Button("Follow", func(u ggui.UI) {
			into := u.Peek(chosen)
			dialog.Dismiss()
			m.do("The channel was not followed", func(ctx context.Context, s backend.Session) error { return s.Follow(ctx, c.ID, into) }, nil)
		}).BindDisabled(ggui.Map(chosen, func(id backend.ID) bool { return !id.Valid() })).Name("Follow the channel")))
}

package app

import (
	"bytes"
	"context"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"path/filepath"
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
	// density makes of the rail.
	sideWidth     = 375
	headerHeight  = 48
	titleHeight   = 32
	guildIconSize = 40
	// guildIconRadius rounds a server's icon.
	guildIconRadius = 12
	// textSize is the size of the names of channels and members.
	textSize = 16
	// composerMaxHeight is where the composer stops growing and scrolls.
	composerMaxHeight = 240
)

// Root is the window's content: the login screen until a session is up,
// then the client.
func Root(m *Model) ggui.Widget {
	// Connecting keeps the login screen, with its controls held, so a
	// refused token comes back to the field it was typed in.
	screen := ggui.Map(m.Phase, func(p Phase) Phase {
		if p == PhaseConnecting {
			return PhaseLogin
		}
		return p
	})
	return ggui.View(screen, func(p Phase) ggui.Widget {
		switch p {
		case PhaseStarting:
			return widget.Center(ui.Spinner().Name("Starting"))
		case PhaseLogin:
			return loginView(m)
		}
		return clientView(m)
	})
}

func loginView(m *Model) ggui.Widget {
	busy := ggui.Equal(m.Phase, PhaseConnecting)
	field := ui.TextField(m.TokenDraft).Password().Name("Token").
		Placeholder("Paste your Discord token").
		BindDisabled(busy).
		OnSubmit(func(string) { ggui.RunAction(m.SubmitToken) })
	label := ggui.Map(busy, func(b bool) string {
		if b {
			return "Signing in..."
		}
		return "Sign in"
	})
	button := ui.Button("Sign in", m.SubmitToken).BindName(label).BindDisabled(busy)
	button.Relabel("Sign in")
	form := widget.Column(
		ui.Title("ggdiko"),
		ui.Caption("Sign in with the token of your Discord account. It is kept in this system's keychain."),
		keptAccounts(m, busy),
		ui.Field("Token", field).BindError(m.LoginErr),
		widget.Row(
			widget.Spacer(),
			ggui.If(busy, func() ggui.Widget { return ui.Spinner().Size(16).Name("Signing in") }),
			button,
		).Gap(12),
	).Gap(16).Stretch()
	return widget.Center(widget.Box(ui.Card(form).Pad(24)).Width(400))
}

func clientView(m *Model) ggui.Widget {
	// A choice about the client's shape builds it again: its parts read the
	// shape as they are built.
	return ggui.View(m.Shape, func(s Shape) ggui.Widget {
		m.shape = s
		playing.Store(&s.opts)
		// The rail and the channels are one ground, with the account's panel
		// across the foot of both.
		side := widget.Box(widget.Column(
			widget.Expanded(widget.Row(guildRail(m), widget.Expanded(framed(channelPane(m)))).Stretch()),
			accountPanel(m),
		).Stretch()).Width(sideWidth).Fill(theme.Sidebar)
		client := withShortcuts(m, widget.Within(widget.Column(
			titleBar(m),
			widget.Expanded(widget.Row(
				side,
				widget.Expanded(widget.Column(ui.Divider(), widget.Expanded(chatPane(m))).Stretch()),
			).Stretch()),
		).Stretch()).OnKey(func(ev ggui.KeyEvent) bool { return typeIntoComposer(m, ev) }))
		if s.StillMotion {
			return ggui.Provide(ggui.ReducedMotionKey, true, client)
		}
		return client
	})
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
			mark = lucide.MessageCircle.Icon().Size(16).Color(subtleColor)
		case p.name == "Discover":
			mark = lucide.Compass.Icon().Size(16).Color(subtleColor)
		default:
			mark = picture(p.icon, p.name, 16, 4)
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
	// The ring in the rail's color sets the badge off from the icon.
	badge := widget.Box(mentionBadge(mentions)).Pad(3).Radius(11).Fill(theme.Sidebar)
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

// voiceChatWidth is how wide the messages of a voice channel are, beside
// those in it.
const voiceChatWidth = 380

// channelMark is the mark of a channel of a kind in a list: Discord's
// leaning hash for one of text.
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
	case backend.KindThread:
		return lucide.CornerDownRight.Icon()
	case backend.KindDM:
		return lucide.AtSign.Icon()
	case backend.KindGroupDM:
		return lucide.Users.Icon()
	}
	return lucide.Hash.Icon()
}

// topicLine is a channel's topic on one line, with what it marks drawn as
// in a message.
func topicLine(m *Model, topic string) ggui.Widget {
	b := &bodyBuilder{m: m}
	spans := b.spans(nil, plainCode(markup.ParseInline(strings.Join(strings.Fields(topic), " "))), inlineStyle{}, true)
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
		channelMark(c.Kind, 18),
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
		spans := b.spans(nil, plainCode(markup.ParseInline(line)), inlineStyle{}, true)
		lines = append(lines, widget.RichText(spans...).Size(16).LineHeight(1.375).Color(theme.Fg))
	}
	body := widget.Column(lines...).Stretch()
	shown = u.Present(ggui.NewOverlay(ggui.OverlaySpec{
		Layer: ggui.LayerModal, Modal: true, TrapFocus: true, DismissOnEsc: true, DismissOnScrim: true,
		Scrim: color.NRGBA{A: 0xb3},
		Build: func(func()) ggui.Widget {
			box := widget.Box(widget.Column(
				head,
				widget.Box(widget.Scroll(body)).MaxHeight(560),
			).Gap(24).Stretch()).Width(480).Pad(24).Radius(12).Fill(theme.Popover).Border(1, theme.Border)
			// The button sits 8 from the corner, over the box's own edge.
			whole := widget.Stack(box).Over(widget.Align(widget.Box(shut).Size(40, 40)).At(1, 0), ggui.EdgeInsets{Left: 8, Top: 8, Right: 8, Bottom: 8})
			return widget.Padding(widget.Center(widget.Semantics(whole, ggui.RoleDialog, "Channel Topic")), 56, 24)
		},
	}))
}

// chatPane is the shown channel: its header, its messages and the
// composer.
func chatPane(m *Model) ggui.Widget {
	return ggui.View(m.Page, func(p Page) ggui.Widget {
		switch p {
		case PageFriends:
			return widget.Column(
				widget.Box(friendsHeader(m)).Height(headerHeight).Pad(0, 16),
				ui.Divider(),
				widget.Expanded(friendsPage(m)),
			).Stretch()
		case PageGuide:
			return guidePage(m)
		case PageRoles:
			return channelsAndRolesPage(m)
		case PageDiscover:
			return discoverPage(m)
		}
		return channelPage(m)
	})
}

func channelPage(m *Model) ggui.Widget {
	name := ggui.Map(m.Current, func(c backend.Channel) string { return c.Name })
	// A thread is named after the channel it is in.
	parent := ggui.Map(m.Current, func(c backend.Channel) string {
		if c.Kind != backend.KindThread {
			return ""
		}
		return m.channelName(c.ParentID)
	})
	// topical is what the header says of a channel after its name.
	type topical struct {
		channel backend.Channel
		// found is whether what is said in it may be shown on the web.
		found bool
	}
	topic := ggui.Derived(func(r ggui.Read) topical {
		c := r.Get(m.Current)
		var t topical
		if c.Kind == backend.KindText || c.Kind == backend.KindAnnouncement || c.Kind == backend.KindThread {
			guild := r.Get(m.Guild)
			t.found = slices.ContainsFunc(r.Get(m.Guilds), func(g backend.Guild) bool { return g.ID == guild && g.Discoverable })
		}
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
		return backend.Channel{ID: c.ID, Name: c.Name, Topic: c.Topic, Kind: c.Kind}
	})
	kind := ggui.Map(m.Current, func(c backend.Channel) backend.ChannelKind { return c.Kind })
	header := widget.Box(widget.Row(
		ggui.View(ggui.Map(m.Current, func(c backend.Channel) backend.ChannelKind {
			if c.Post {
				return backend.KindForum
			}
			return c.Kind
		}), func(k backend.ChannelKind) ggui.Widget {
			if k == backend.KindDM {
				// A direct message is headed by the face of the other, as
				// in Discord.
				return ggui.View(ggui.Map(m.Current, func(c backend.Channel) backend.Channel {
					return backend.Channel{Name: c.Name, IconURL: c.IconURL, Status: c.Status}
				}), func(c backend.Channel) ggui.Widget {
					return withStatus(picture(c.IconURL, c.Name, 24, 12), c.Status, theme.Bg)
				})
			}
			if name := kindGlyph(k); name != "" {
				return glyph(name, 20).Color(channelColor)
			}
			return channelIcon(k).Size(20).Color(channelColor)
		}),
		ggui.View(parent, func(p string) ggui.Widget {
			if p == "" {
				return ggui.Empty()
			}
			return widget.Row(
				widget.Box(widget.Text(p).Size(16).Weight(ggui.WeightMedium).Color(subtleColor).NoWrap().Ellipsis()).MaxWidth(200),
				lucide.ChevronRight.Icon().Size(16).Color(theme.MutedFg),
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
					ui.Tooltip(widget.Text("Discoverable").Size(14).Weight(ggui.WeightMedium).Color(theme.MutedFg).NoWrap(),
						"Messages in this channel may be shown on web pages."))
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
		connBadge(m),
		callButton(m),
		threadsButton(m),
		muteButton(m),
		ggui.View(forum, func(f backend.Channel) ggui.Widget {
			if f.ID.Valid() {
				return ggui.Empty()
			}
			return pinsButton(m)
		}),
		ggui.View(m.ShowMembers, func(on bool) ggui.Widget {
			look, tip := toolLook, "Show Member List"
			if on {
				look, tip = toolOn, "Hide Member List"
			}
			return ui.Tooltip(
				ui.ButtonWith(glyph("members", 20), func(u ggui.UI) { u.Toggle(m.ShowMembers) }).
					Variant(look).Size(tool32).Name("Members").Selected(on),
				tip,
			)
		}),
		threadMore(m),
		searchField(m),
	).Gap(8).Align(widget.AlignCenter)).Height(headerHeight).Pad(0, 8, 0, m.shape.pad())

	hasChannel := ggui.Map(m.Channel, backend.ID.Valid)
	body := ggui.If(hasChannel, func() ggui.Widget {
		return ggui.View(forum, func(f backend.Channel) ggui.Widget {
			if f.ID.Valid() {
				return forumPage(m, f)
			}
			chat := widget.Column(
				widget.Expanded(messageList(m)),
				ggui.View(ggui.Map(m.Current, func(c backend.Channel) backend.Channel {
					if !c.ReadOnly {
						return backend.Channel{}
					}
					return backend.Channel{ID: c.ID, Name: c.Name, Kind: c.Kind, ReadOnly: true}
				}), func(c backend.Channel) ggui.Widget {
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
				// The talk fills the page; what is written shows beside
				// it once asked for, as in Discord.
				return widget.Row(
					widget.Expanded(voiceStage(m)),
					ggui.If(m.VoiceChat, func() ggui.Widget {
						return widget.Row(ui.Divider().Vertical(), widget.Box(chat).Width(voiceChatWidth)).Stretch()
					}),
				).Stretch()
			})
		})
	}).Else(func() ggui.Widget {
		return ui.EmptyState("Nothing to show", "There is no conversation here you can read.")
	})

	// The search takes the member list's place while it is open.
	searching := ggui.Combine(m.ShowSearch, hasChannel, func(show, has bool) bool { return show && has })
	// A voice channel shows those in it, not all who could come.
	showMembers := ggui.Derived(func(r ggui.Read) bool {
		return r.Get(m.ShowMembers) && r.Get(hasChannel) && !r.Get(searching) && !r.Get(kind).Speaks()
	})
	return widget.Column(
		header,
		ui.Divider(),
		widget.Expanded(widget.Row(
			widget.Expanded(body),
			ggui.If(searching, func() ggui.Widget { return searchPane(m) }),
			ggui.If(showMembers, func() ggui.Widget { return membersPane(m) }),
		).Stretch()),
	).Stretch()
}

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
		return widget.Row(
			ui.Divider().Vertical(),
			widget.Box(widget.Scroll(widget.Padding(profilePopout(m, who, func(ggui.UI) {}), 8))).Width(popoutWidth+16),
		).Stretch()
	})
}

// memberList lists who can see the shown channel.
func memberList(m *Model) ggui.Widget {
	// Each row lives as long as its member is listed: what the list hears
	// of others, and of this one, leaves an open card of it open.
	rows := widget.EachKeyed(ggui.Map(m.Members, func(l backend.MemberList) []backend.MemberRow { return l.Rows }),
		func(r backend.MemberRow) string {
			if r.Section != "" {
				return "section/" + r.Section
			}
			return r.Member.User.ID.String()
		},
		func(_ ggui.Build, key string, item ggui.Source[backend.MemberRow]) ggui.Widget {
			if strings.HasPrefix(key, "section/") {
				return ggui.View(item, func(row backend.MemberRow) ggui.Widget {
					var head ggui.Widget = widget.Text(row.Section + " \u2014 " + strconv.Itoa(row.Count)).Size(14).Weight(ggui.WeightMedium).
						Color(channelColor).NoWrap().Ellipsis()
					if row.SectionIcon != "" {
						// The role's picture goes before its name, as in Discord.
						head = widget.Row(roleIcon(backend.User{RoleIcon: row.SectionIcon}), widget.Flexible(head)).Gap(4).Align(widget.AlignCenter)
					}
					return widget.Padding(head, m.shape.pad()+4, 4, 4, m.shape.pad()-8)
				})
			}
			open := ggui.State(false)
			now := func() (row backend.MemberRow) {
				ggui.RunAction(func(u ggui.UI) { row = u.Peek(item) })
				return row
			}
			face := ggui.View(item, func(row backend.MemberRow) ggui.Widget {
				return memberRow(m, row.Member, ggui.SetTo(open, true))
			})
			card := ggui.If(open, func() ggui.Widget { return profilePopout(m, now().Member.User, ggui.SetTo(open, false)) })
			popup := widget.Popup(face, card).BindOpen(open).Side(widget.PopupLeft).Gap(8)
			return ui.ContextMenuFunc(popup, func() []ui.MenuEntry {
				return m.userEntries(now().Member.User)
			})
		}).Gap(2).Else(func() ggui.Widget { return widget.Padding(ui.Caption("No members to show yet."), 16) })
	list := sideScroll(widget.Scroll(widget.Padding(rows, 0, 8, 12, 8)))
	return widget.Row(
		ui.Divider().Vertical(),
		widget.Box(list).Width(m.shape.membersWidth()),
	).Stretch()
}

// memberRow is a member in the list of them: its picture with whether it
// is around, its name in its role's color, and what it is doing. open
// shows its card.
func memberRow(m *Model, mem backend.Member, open ggui.Action) ggui.Widget {
	who, away := mem.User, mem.Status == backend.StatusOffline
	if mem.Color != 0 {
		who.Color = mem.Color
	}
	// A name with no color is gray here, and lit under the pointer.
	var name ggui.Widget = widget.Text(who.Name).Size(textSize).Weight(ggui.WeightMedium).NoWrap().Ellipsis()
	if who.Color != 0 || who.Color2 != 0 || who.NameFont != 0 {
		name = roleNamed(m, who, textSize, ggui.WeightMedium, true)
	}
	// The tag of a server and the gem of one who boosts this one follow
	// the name, as in Discord, which shows no role's picture here.
	after := []ggui.Widget{widget.Flexible(name)}
	if mem.User.Tag != "" {
		after = append(after, tagChip(nil, mem.User.Tag, mem.User.TagBadge, 0))
	}
	if mem.Owner {
		after = append(after, ui.Tooltip(glyph("crown", 14).Color(crownColor), "Server Owner"))
	}
	if mem.Boosting {
		after = append(after, ui.Tooltip(widget.SVGFrom(art("boost")).Size(14, 14).Color(rgb(0xff73fa)), "Server Booster"))
	}
	if len(after) > 1 {
		name = widget.Row(after...).Gap(4).Align(widget.AlignCenter)
	}
	text := []ggui.Widget{name}
	if mem.Activity != "" {
		text = append(text, widget.Text(mem.Activity).Size(12).LineHeight(16.0/12).Weight(ggui.WeightMedium).Color(theme.MutedFg).NoWrap().Ellipsis())
	}
	pic := face(mem.User, 32)
	if !away {
		pic = withStatus(pic, mem.Status, theme.Bg)
	}
	row := nameplated(ui.ButtonWith(widget.Row(
		pic,
		widget.Expanded(widget.Column(text...).Stretch()),
	).Gap(12).Align(widget.AlignCenter), open).
		Variant(platedRow(mem.User)).Start().Pad(4, 8).Radius(8).Name("Profile of "+mem.User.Name), mem.User, 8)
	if !away {
		return row
	}
	// Those away are dim until the pointer is over them, as Discord has
	// them.
	return dimmed(row, .3)
}

// typeIntoComposer sends a letter or a digit typed while something of the
// client other than a text field has the keys to the message field, as
// Discord does: the field takes the keys and the character. Keys held
// with Ctrl, Alt or the command key are shortcuts and are left alone, and
// so is all of it where there is no message field.
func typeIntoComposer(m *Model, ev ggui.KeyEvent) bool {
	if ev.Kind != ggui.KeyPress || ev.Mods.Ctrl || ev.Mods.Alt || ev.Mods.Meta || ev.IMEInputSource {
		return false
	}
	var typed rune
	switch {
	case ev.Key >= ggui.KeyA && ev.Key <= ggui.KeyZ:
		typed = 'a' + rune(ev.Key-ggui.KeyA)
		if ev.Mods.Shift {
			typed -= 'a' - 'A'
		}
	case ev.Key >= ggui.KeyDigit0 && ev.Key <= ggui.KeyDigit9 && !ev.Mods.Shift:
		typed = '0' + rune(ev.Key-ggui.KeyDigit0)
	default:
		return false
	}
	taken := false
	ggui.RunAction(func(u ggui.UI) {
		cur := u.Peek(m.Current)
		if u.Peek(m.Page) != PageChat || !cur.ID.Valid() || cur.ReadOnly || cur.Kind == backend.KindForum {
			return
		}
		draft := u.Peek(m.Draft) + string(typed)
		u.Set(m.Draft, draft)
		m.composer.Focus()
		// The caret goes after what was typed, where the next letter is
		// to go, once the field has the new text.
		m.port.Post(func(ggui.UI) {
			if m.input != nil {
				m.input.Select(len(draft), len(draft))
			}
		})
		taken = true
	})
	return taken
}

// nudged paints a widget moved by dx, dy without moving what is around
// it: ggui takes a negative inset of a Stack's layer for none, so what is
// to reach past the edge of what it lies on is moved there in painting.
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

func statusColor(s backend.Status) color.Color {
	switch s {
	case backend.StatusOnline:
		return statusOnline
	case backend.StatusIdle:
		return statusIdle
	case backend.StatusDND:
		return statusDND
	}
	return statusOffline
}

// headerTitle is the name of what a page shows, in its header.
func headerTitle(name ggui.Source[string]) ggui.Widget {
	return widget.TextOf(name).Size(16).Weight(ggui.WeightMedium).Color(strongColor).NoWrap().Ellipsis()
}

// connBadge says so when the session is not connected.
func connBadge(m *Model) ggui.Widget {
	down := ggui.NotEqual(m.Conn, backend.Connected)
	return ggui.If(down, func() ggui.Widget { return ui.Badge("Reconnecting...") })
}

// readOnlyBar stands where the composer would in a channel the account
// may not write in. Under announcements it is the way to follow them.
func readOnlyBar(m *Model, c backend.Channel) ggui.Widget {
	var row ggui.Widget
	if c.Kind == backend.KindAnnouncement {
		row = widget.Row(
			widget.Expanded(widget.Text("Follow to get this channel's updates in your own server.").Weight(ggui.WeightSemibold).Color(strongColor).NoWrap().Ellipsis()),
			ui.Button("Follow", func(u ggui.UI) { m.followDialog(u, c) }).Outline().Size(ui.ButtonSmall).Name("Follow"),
		).Gap(12).Align(widget.AlignCenter)
	} else {
		row = widget.Text("You do not have permission to send messages in this channel.").Color(theme.MutedFg).NoWrap().Ellipsis()
	}
	return widget.Padding(widget.Box(widget.Row(widget.Expanded(row)).Align(widget.AlignCenter)).
		Height(52).Pad(0, 16).Radius(8).Fill(theme.Card).Border(1, theme.Border), 0, 8, 8, 8)
}

// followDialog asks which channel of the account's servers an
// announcement channel is to be followed into.
func (m *Model) followDialog(u ggui.UI, c backend.Channel) {
	if m.session == nil {
		return
	}
	chosen := ggui.State(backend.ID(0))
	var rows []ggui.Widget
	for _, g := range m.session.Guilds() {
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

func composer(m *Model) ggui.Widget {
	return ggui.Component(func(b ggui.Build) ggui.Widget {
		// Typing in the composer is told to the channel.
		b.Watch(m.Draft, func(u ggui.UI, _ string) ggui.Cleanup {
			m.NoteTyping(u)
			return nil
		})
		return composerView(m)
	})
}

func composerView(m *Model) ggui.Widget {
	// The field is built again for each channel, which names it in its
	// placeholder; its key hands the focus on to the new one.
	//
	// It is a bare editor in a box of our own, not a ui.TextField, which
	// as a multiline field is never less than four lines tall: a composer
	// is one line that grows with what is typed.
	title := ggui.Map(m.Current, func(c backend.Channel) string {
		if c.Post {
			return "Send a message in \"" + c.Name + "\""
		}
		return "Message " + c.Title()
	})
	field := ggui.View(title, func(title string) ggui.Widget {
		// It has the keys as soon as its channel opens, to write or paste
		// into.
		input := widget.TextInput(m.Draft).Lines(1).Name("Message").Key("composer").
			Style(ggui.TextStyle{Size: m.shape.FontSize}).
			Placeholder(title).
			Atoms(m.shownAtoms).
			OnKey(func(ev ggui.KeyEvent) bool {
				// Enter sends; with Shift it breaks the line, as the
				// editor does on its own.
				if ev.Kind != ggui.KeyPress {
					return false
				}
				// The editor keeps modified arrows to itself: the shortcuts
				// made of them are run from here.
				if slices.Contains([]ggui.KeyboardKey{ggui.KeyArrowUp, ggui.KeyArrowDown, ggui.KeyArrowLeft, ggui.KeyArrowRight}, ev.Key) && runShortcut(m, ev) {
					return true
				}
				// Copied files and pictures are attached, where the editor
				// would paste their names, or what words came with them.
				if ev.Key == ggui.KeyV && ev.Mods.Cmd() {
					taken := false
					ggui.RunAction(func(u ggui.UI) { taken = m.PasteFiles(u) || m.PastePicture(u) })
					if taken {
						return true
					}
				}
				// While completions are offered the keys choose among
				// them.
				if ev.Key == ggui.KeyArrowUp || ev.Key == ggui.KeyArrowDown || ev.Key == ggui.KeyTab ||
					ev.Key == ggui.KeyEnter || ev.Key == ggui.KeyNumpadEnter || ev.Key == ggui.KeyEscape {
					taken := false
					ggui.RunAction(func(u ggui.UI) {
						switch ev.Key {
						case ggui.KeyArrowUp:
							taken = m.MoveSuggestion(u, -1)
						case ggui.KeyArrowDown:
							taken = m.MoveSuggestion(u, 1)
						case ggui.KeyEscape:
							taken = m.DismissSuggestions(u)
						default:
							taken = m.AcceptSuggestion(u, u.Peek(m.SuggestAt))
						}
					})
					if taken {
						return true
					}
				}
				switch ev.Key {
				case ggui.KeyEscape:
					// Escape gives up a reply or an edit.
					taken := false
					ggui.RunAction(func(u ggui.UI) {
						if taken = m.Composing(u); taken {
							m.CancelCompose(u)
						}
					})
					return taken
				case ggui.KeyArrowUp:
					// Up in an empty composer edits the last message sent.
					taken := false
					ggui.RunAction(func(u ggui.UI) {
						if u.Peek(m.Draft) == "" && !m.Composing(u) {
							taken = m.EditLast(u)
						}
					})
					return taken
				case ggui.KeyEnter, ggui.KeyNumpadEnter:
					if ev.Mods.Shift {
						return false
					}
					ggui.RunAction(m.Send)
					return true
				}
				return false
			})
		// The field as it is now, for what moves its caret from outside.
		m.input = input
		return widget.AutoFocus(input)
	})
	empty := ggui.Derived(func(r ggui.Read) bool { return isBlank(r.Get(m.Draft)) && len(r.Get(m.Pending)) == 0 })
	// An edit changes the text alone.
	editing := ggui.Map(m.Editing, func(msg backend.Message) bool { return msg.ID.Valid() })
	failed := ggui.NotEqual(m.SendErr, "")
	// The three buttons open the one panel, each at its own tab.
	chosen := picks{gif: m.SendGIF, sticker: m.SendSticker, emoji: m.InsertEmoji}
	box := widget.Box(widget.Column(scheduleBar(m), pendingView(m), widget.Row(
		attachMenu(m, editing),
		widget.Expanded(widget.Box(m.composer.Attach(field)).Pad(10, 4).MaxHeight(composerMaxHeight)),
		pickerButton(m, lucide.ImagePlay.Icon().Size(20).Color(subtleColor), "GIFs", m.gifsOpen, tabGIFs, chosen).BindDisabled(editing),
		pickerButton(m, lucide.Sticker.Icon().Size(20).Color(subtleColor), "Stickers", m.stickersOpen, tabStickers, chosen).BindDisabled(editing),
		pickerButton(m, lucide.FaceSlightlySmiling.Icon().Size(20).Color(subtleColor), "Emoji", m.emojiOpen, tabEmoji, chosen),
		sendButton(m, empty),
	).Gap(8).Align(widget.AlignEnd)).Stretch()).Pad(7, 12).Radius(8).Fill(theme.Muted).Border(1, theme.Border)
	return widget.Padding(widget.Column(
		ggui.If(failed, func() ggui.Widget {
			return widget.TextOf(m.SendErr).Color(theme.Destructive).Size(13)
		}),
		suggestionsView(m),
		composeBar(m),
		box,
		// The line is always there, so the composer does not jump when
		// someone starts typing.
		widget.Box(widget.Row(
			widget.Expanded(widget.Align(widget.TextOf(ggui.Map(m.Typing, typingLine)).Size(13).Color(theme.MutedFg).NoWrap().Ellipsis()).Left()),
			// That one must wait between messages, as Discord says it.
			ggui.If(ggui.Map(m.Current, func(c backend.Channel) bool { return c.Slowmode > 0 }), func() ggui.Widget {
				return widget.Row(
					lucide.Timer.Icon().Size(13).Color(theme.MutedFg),
					widget.Text("Slowmode is enabled.").Size(12).Color(theme.MutedFg).NoWrap(),
				).Gap(4).Align(widget.AlignCenter)
			}),
		).Gap(8).Align(widget.AlignCenter)).Height(20).Pad(0, 8),
	).Gap(4).Stretch(), 0, 8, 2, 8)
}

// sendButton sends the draft, for those who chose to have a button for
// it: Enter sends without one, as in Discord. It lights up once there is
// something to send.
func sendButton(m *Model, empty ggui.Source[bool]) ggui.Widget {
	if !m.shape.SendButton {
		return ggui.Empty()
	}
	return ui.ButtonWith(lucide.SendHorizontal.Icon().Size(18), m.Send).
		BindVariant(ggui.Map(empty, func(e bool) *ui.ButtonVariant {
			if e {
				return ui.ButtonGhost
			}
			return ui.ButtonPrimary
		})).Size(ui.ButtonIcon).Name("Send").BindDisabled(empty)
}

// composeBar says what the draft is, above the composer, while it is an
// answer or an edit, with a button to make it a plain message again.
func composeBar(m *Model) ggui.Widget {
	type state struct {
		editing bool
		name    string // who is answered
	}
	what := ggui.Combine(m.Replying, m.Editing, func(reply, edit backend.Message) state {
		return state{editing: edit.ID.Valid(), name: reply.Author.Name}
	})
	return ggui.View(what, func(s state) ggui.Widget {
		var label ggui.Widget
		var cancel string
		switch {
		case s.editing:
			label, cancel = widget.RichText(
				widget.Span("Editing message").Weight(ggui.WeightMedium),
				widget.Span("  Escape to cancel, Enter to save").Color(theme.MutedFg),
			).Size(13), "Cancel edit"
		case s.name != "":
			label, cancel = widget.RichText(
				widget.Span("Replying to ").Color(theme.MutedFg),
				widget.Span(s.name).Weight(ggui.WeightMedium),
			).Size(13), "Cancel reply"
		default:
			return ggui.Empty()
		}
		return widget.Box(widget.Row(
			widget.Expanded(label),
			ui.ButtonWith(lucide.X.Icon().Size(14), m.CancelCompose).Ghost().Size(ui.ButtonIconExtraSmall).Name(cancel),
		).Gap(8).Align(widget.AlignCenter)).Pad(4, 6, 4, 14).Radius(8).Fill(theme.Card).Border(1, theme.Border)
	})
}

// pendingView lists the files the next message carries, each with a
// button that takes it off.
func pendingView(m *Model) ggui.Widget {
	return ggui.View(m.Pending, func(files []backend.Upload) ggui.Widget {
		if len(files) == 0 {
			return ggui.Empty()
		}
		chips := make([]ggui.Widget, len(files))
		for i, f := range files {
			chips[i] = widget.Box(widget.Row(
				pendingIcon(f),
				widget.Box(widget.Text(f.Name).Size(13).NoWrap().Ellipsis()).MaxWidth(200),
				ui.Caption(byteSize(int64(len(f.Data)))).NoWrap(),
				ui.ButtonWith(lucide.X.Icon().Size(14), func(u ggui.UI) { m.Detach(u, i) }).
					Ghost().Size(ui.ButtonIconSmall).Name("Remove "+f.Name),
			).Gap(6).Align(widget.AlignCenter)).Pad(2, 2, 2, 8).Radius(8).Fill(theme.Bg).Border(1, theme.Border)
		}
		return widget.Padding(widget.Wrap(chips...).Gap(6), 2, 0, 6, 0)
	})
}

// pendingIcon is a small copy of a picture to be sent, or the sign of a
// file.
func pendingIcon(f backend.Upload) ggui.Widget {
	icon := fileIcon(backend.Attachment{Name: f.Name}).Size(16).Color(theme.MutedFg)
	switch strings.ToLower(filepath.Ext(f.Name)) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp":
	default:
		return icon
	}
	// The cache knows a picture by its address: these have none but what
	// they are.
	src := fmt.Sprintf("pending:%s:%d:%08x", f.Name, len(f.Data), crc32.ChecksumIEEE(f.Data))
	return widget.Box(widget.AsyncImage(src).Loader(func(context.Context, string) (image.Image, error) {
		img, _, err := image.Decode(bytes.NewReader(f.Data))
		return img, err
	}).MaxSize(96).Size(28, 28).Fit(ggui.FitCover).Alt(f.Name).Placeholder(widget.Center(icon)).Fallback(widget.Center(icon))).
		Size(28, 28).Radius(4).Clip()
}

func isBlank(s string) bool {
	for _, r := range s {
		if r != ' ' && r != '\n' && r != '\t' && r != '\r' {
			return false
		}
	}
	return true
}

// attachMenu is the composer's "+": what can be added to the channel
// besides text, as in Discord's menu.
func attachMenu(m *Model, off ggui.Readable[bool]) ggui.Widget {
	menu := ui.MenuWith(lucide.Plus.Icon().Size(20).Color(subtleColor),
		ui.MenuItem("Upload a File", func(ggui.UI) { m.port.Post(m.ChooseFiles) }).Leading(lucide.FileUp.Icon().Size(16)),
		ui.MenuItem("Create Thread", func(ggui.UI) {
			m.port.Post(func(u ggui.UI) {
				c := u.Peek(m.Current)
				if c.Kind != backend.KindText && c.Kind != backend.KindAnnouncement {
					u.Set(m.SendErr, "A thread can be started in a text channel only.")
					return
				}
				m.newThreadDialog(u, backend.Message{ChannelID: c.ID})
			})
		}).Leading(lucide.MessagesSquare.Icon().Size(16)),
		ui.MenuItem("Create Poll", func(ggui.UI) { m.port.Post(m.pollDialog) }).Leading(lucide.ChartBarBig.Icon().Size(16)),
		ui.MenuItem("Use Apps", func(u ggui.UI) { u.Set(m.Draft, "/") }).Leading(lucide.LayoutGrid.Icon().Size(16)),
		ui.MenuItem("Schedule Message", func(ggui.UI) { m.port.Post(m.scheduleDialog) }).Leading(lucide.CalendarClock.Icon().Size(16)),
	).Name("Attach files").BindDisabled(off)
	menu.Trigger().Ghost().Size(ui.ButtonIcon)
	menu.Popup().Side(widget.PopupTop)
	return menu
}

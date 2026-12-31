package app

import (
	"context"
	"image/color"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/chat"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/emoji"
	"github.com/abiriadev/ggdiko/internal/markup"
)

const (
	avatarSize = 40
	// messageInset is where a message's text starts: the avatar and the
	// gap after it.
	messageInset = avatarSize + 16
	// groupWindow is how long after a message the same author's next one
	// still joins it under one header.
	groupWindow = 7 * time.Minute
	// compactInset is where the lines of a message begin after a row's own
	// room where each is on a line with its author, and compactHang how far
	// before that the author does.
	compactInset = 64
	compactHang  = 10.4
	// mentionedBarWidth is how wide the line is down the edge of a message
	// that mentions the account.
	mentionedBarWidth = 2
	// rowGutter is the room that Discord leaves for the scrollbar at the
	// right of the messages: no row reaches into it.
	rowGutter = 16
	// tagHeight is how tall the tags after an author's name are.
	tagHeight = 16
)

// messageText sets what a message says in the size it is read at.
func messageText(m *Model, body ggui.Widget) ggui.Widget {
	return widget.Styled(body).Size(m.shape.FontSize).LineHeight(1.375)
}

// rowShape is what of a message's surroundings decides how its row looks.
type rowShape struct {
	// head is true for a message that shows its author: the first of a
	// run by one author.
	head bool
	// day is true for the first message of a day, which a date rule
	// precedes.
	day bool
	// hidden is true for a message of a blocked account.
	hidden bool
	// op is true for a message of the one who wrote the shown post.
	op bool
	// fresh is true for the first message that was not read when the
	// channel was opened.
	fresh bool
	// invites is how many of the invites in it are known of.
	invites int
}

// shapeOf says how msg is drawn after prev, the message before it, if any.
func shapeOf(prev *backend.Message, msg backend.Message) rowShape {
	if prev == nil {
		return rowShape{head: true, day: true}
	}
	day := !sameDay(prev.Time, msg.Time)
	if msg.System != "" {
		// Notices stand close together, whomever they are about.
		return rowShape{head: day || prev.System == "", day: day}
	}
	// An answer shows what it answers, and so begins a run of its own.
	head := day || prev.System != "" || prev.Author.ID != msg.Author.ID || msg.Time.Sub(prev.Time) > groupWindow || msg.Reply.ID.Valid() || msg.Used.Command != ""
	return rowShape{head: head, day: day}
}

func sameDay(a, b time.Time) bool {
	ay, am, ad := a.Local().Date()
	by, bm, bd := b.Local().Date()
	return ay == by && am == bm && ad == bd
}

// messageList is the shown channel's messages. It is built again for each
// channel, so each opens at its latest message.
func messageList(m *Model) ggui.Widget {
	return ggui.Remount(m.Channel, func(b ggui.Build, _ backend.ID) ggui.Widget {
		port := b.Port()

		// A row is built once and kept while its message and its shape
		// stay the same, so a new message costs one row, not the list.
		type built struct {
			msg   backend.Message
			shape rowShape
			row   ggui.Widget
		}
		rows := map[backend.ID]built{}
		// order is the place of each message among those shown.
		order := map[string]int{}
		// firstNew is the place of the first that is new, or -1.
		firstNew := -1
		// The beginning is built again with the list when what it tells of
		// the channel changes: the list measures only what is new in it.
		var opened opening
		var first ggui.Widget
		end := widget.EmptyBox().Height(24)
		entries := ggui.Derived(func(r ggui.Read) []chat.MessageEntry {
			msgs := r.Get(m.Messages)
			atStart := r.Get(m.History).AtStart
			contacts := r.Get(m.Contacts)
			shown := r.Get(m.Current)
			read := r.Get(m.Fresh)
			r.Get(m.InvitesSeen)
			out := make([]chat.MessageEntry, 0, len(msgs)+1)
			if atStart {
				if now := openingOf(shown, msgs); first == nil || now != opened {
					opened, first = now, beginningRow(m, now)
				}
				out = append(out, chat.MessageEntry{ID: "beginning", Content: first})
			}
			live := make(map[backend.ID]built, len(msgs))
			clear(order)
			firstNew = -1
			if read.Valid() {
				firstNew = slices.IndexFunc(msgs, func(msg backend.Message) bool { return msg.ID > read })
			}
			for i, msg := range msgs {
				var prev *backend.Message
				if i > 0 {
					prev = &msgs[i-1]
				}
				shape := shapeOf(prev, msg)
				shape.hidden = relationIn(contacts, msg.Author.ID) == backend.RelationBlocked
				shape.invites = m.invitesKnown(msg.Content)
				shape.op = shown.Post && shown.OwnerID.Valid() && msg.Author.ID == shown.OwnerID
				shape.fresh = read.Valid() && msg.ID > read && prev != nil && prev.ID <= read
				row, ok := rows[msg.ID]
				if !ok || !row.msg.Equal(msg) || row.shape != shape {
					row = built{msg, shape, messageRow(m, msg, shape)}
				}
				live[msg.ID] = row
				id := msg.ID.String()
				order[id] = i
				out = append(out, chat.MessageEntry{ID: id, Content: row.row})
			}
			rows = live
			// Air between the last message and the composer.
			out = append(out, chat.MessageEntry{ID: "end", Content: end})
			return out
		})

		// atEnd is whether the end was in view at the last paint, and far
		// whether a page of messages or more was below it.
		atEnd := true
		far, wasFar := ggui.State(false), false
		// above is whether what is new begins over what is in view. Once
		// that was in view, it is known.
		above, wasAbove, known := ggui.State(false), false, false
		scroller := chat.MessageScroller(entries).Name("Messages").Gap(0).AutoScroll(true).StartButton(false).EndButton(false).
			// As tall as its room, rather than the 320 it is by default.
			Height(ggui.Unbounded).
			OnVisibility(func(v chat.TranscriptVisibility) {
				atEnd = !v.CanScrollEnd
				if now := isFar(order, v); now != wasFar {
					wasFar = now
					port.Post(func(u ggui.UI) { u.Set(far, now) })
				}
				if at := firstSeen(order, v); firstNew >= 0 && at >= 0 && !known {
					known = at <= firstNew
					if now := !known; now != wasAbove {
						wasAbove = now
						port.Post(func(u ggui.UI) { u.Set(above, now) })
					}
				}
				// Reaching the first loaded message asks for the ones
				// before it. This runs while painting: the request waits
				// for the frame to end.
				if !v.CanScrollStart && len(v.VisibleMessageIDs) > 0 {
					port.Post(m.LoadOlder)
				}
			})
		m.toPresent = scroller.ScrollToEnd
		m.transcript = scroller
		// The scroller stops following the end at any click or key in it. In
		// a chat whoever is at the end stays there, and what
		// they send is shown wherever they are.
		var last backend.ID
		b.Watch(m.Messages, func(_ ggui.UI, msgs []backend.Message) ggui.Cleanup {
			if len(msgs) == 0 {
				return nil
			}
			newest := msgs[len(msgs)-1]
			if last.Valid() && newest.ID > last && (atEnd || newest.Author.ID == m.self) {
				scroller.ScrollToEnd()
			}
			last = newest.ID
			return nil
		})
		b.Watch(m.Jumped, func(_ ggui.UI, to jump) ggui.Cleanup {
			if to.ID.Valid() {
				scroller.ScrollToMessage(to.ID.String(), chat.ScrollAlignCenter)
			}
			return nil
		})
		skeleton := ggui.View(firstLoading(m), func(channel backend.ID) ggui.Widget {
			if !channel.Valid() {
				return ggui.Empty()
			}
			return messageSkeleton(m, channel)
		})
		return widget.Stack(scroller).Expand().Over(skeleton, ggui.EdgeInsets{}).Over(historyStatus(m)).Over(widget.Align(typingBar(m)).Bottom()).
			Over(widget.Align(freshBar(m, above)).Top(), ggui.EdgeInsets{Left: 8, Right: 16}).
			Over(widget.Align(ggui.If(far, func() ggui.Widget { return olderBar(scroller.ScrollToEnd) })).Bottom(), ggui.EdgeInsets{Bottom: 28}).
			Over(widget.Align(suggestionsView(m)).Bottom(), ggui.EdgeInsets{Top: 8, Left: 8, Right: 8, Bottom: 8})
	})
}

// farFrom is how many messages below the view make it one of older
// messages: a page, which Discord no longer keeps loaded by then.
const farFrom = 50

// isFar reports whether v is a view of older messages, given the place of
// each message in the list.
func isFar(order map[string]int, v chat.TranscriptVisibility) bool {
	if !v.CanScrollEnd || len(v.VisibleMessageIDs) == 0 {
		return false
	}
	i, ok := order[v.VisibleMessageIDs[len(v.VisibleMessageIDs)-1]]
	return ok && len(order)-1-i >= farFrom
}

// firstSeen is the place of the first message in view, or -1.
func firstSeen(order map[string]int, v chat.TranscriptVisibility) int {
	for _, id := range v.VisibleMessageIDs {
		if i, ok := order[id]; ok {
			return i
		}
	}
	return -1
}

// olderBar floats over old messages and goes to the latest.
func olderBar(present func()) ggui.Widget {
	return widget.Box(widget.Row(
		widget.Text("You're Viewing Older Messages").Size(14).LineHeight(18.0/14).Weight(ggui.WeightMedium).NoWrap(),
		ui.Button("Jump To Present", func(ggui.UI) { present() }).Radius(8).Name("Jump To Present"),
	).Gap(12).Align(widget.AlignCenter)).Pad(7, 11).Radius(16).Fill(overlayFill).Border(1, codeLine).
		Shadow(ggui.ShadowStyle{Offset: ggui.Pt(0, 4), Blur: 8, Color: color.NRGBA{0, 0, 0, 0x29}})
}

// freshBar says how much of the shown channel is new, over its messages,
// while above is true: where the new begins is over what is in view. It
// goes there, and has the way to be done with it.
func freshBar(m *Model, above ggui.Source[bool]) ggui.Widget {
	type news struct {
		first backend.ID
		count int
		more  bool
		since time.Time
	}
	src := ggui.Derived(func(r ggui.Read) news {
		read := r.Get(m.Fresh)
		// Of a channel marked unread by hand it tells in any case.
		if over := r.Get(above); !read.Valid() || !over && m.heldUnread != r.Get(m.Channel) {
			return news{}
		}
		msgs := r.Get(m.Messages)
		i := slices.IndexFunc(msgs, func(msg backend.Message) bool { return msg.ID > read })
		if i < 0 {
			return news{}
		}
		// With nothing older loaded, there may be more that is new.
		return news{msgs[i].ID, len(msgs) - i, i == 0 && !r.Get(m.History).AtStart, msgs[i].Time}
	})
	return ggui.View(src, func(n news) ggui.Widget {
		if n.count == 0 {
			return ggui.Empty()
		}
		text := countOf(n.count, "new message")
		if n.more {
			text = strconv.Itoa(n.count) + "+ new messages"
		}
		said := func(text string, weight ggui.FontWeight) *widget.TextWidget {
			return widget.Text(text).Size(14).LineHeight(18.0 / 14).Weight(weight).Color(color.White).NoWrap()
		}
		return widget.Box(widget.Row(
			widget.Expanded(ui.ButtonWith(widget.Row(widget.Flexible(said(text+" since "+m.stamp(n.since), ggui.WeightMedium).Ellipsis())),
				func(u ggui.UI) { m.JumpTo(u, n.first) }).Variant(freshButton).Start().Pad(8, 12, 8, 4).Name("Go to the new messages")),
			ui.ButtonWith(widget.Row(
				said("Mark As Read", ggui.WeightSemibold),
				lucide.MessageCircleCheck.Icon().Size(16).Color(color.White),
			).Gap(8).Align(widget.AlignCenter), func(u ggui.UI) {
				// Also of one that was marked unread by hand.
				m.MarkAllRead(u, u.Peek(m.Channel))
			}).Variant(freshButton).Pad(4, 8).Radius(8).Name("Mark As Read"),
		).Align(widget.AlignCenter)).Height(34).Pad(0, 17).Corners(ggui.Corners{BottomLeft: 8, BottomRight: 8}).Fill(blurple)
	})
}

// freshButton is a button on the bar of what is new: of its color.
var freshButton = ui.NewVariant("fresh", func(*theme.Theme) ui.ButtonStyle {
	return ui.ButtonStyle{Hover: color.NRGBA{0xff, 0xff, 0xff, 0x24}, Label: color.White}
})

// forwardOrigin names where a forwarded message is from, when it is a
// channel the account knows, and goes there.
func forwardOrigin(m *Model, from backend.Origin) ggui.Widget {
	if m.session == nil || !from.ChannelID.Valid() {
		return ggui.Empty()
	}
	name := m.session.ChannelName(from.ChannelID)
	if name == "" {
		return ggui.Empty()
	}
	return ggui.View(m.Guild, func(shown backend.ID) ggui.Widget {
		// Of another server it says which, with its picture.
		var parts []ggui.Widget
		text := "#" + name
		if from.GuildID.Valid() && from.GuildID != shown {
			if there := m.guildNow(from.GuildID); there.ID.Valid() {
				text = there.Name
				parts = append(parts, picture(there.IconURL, there.Name, 16, 4))
			}
		}
		if !from.Time.IsZero() {
			text += "  \u2022  " + m.dayStamp(from.Time)
		}
		parts = append(parts,
			widget.Box(widget.Text(text).Size(14).LineHeight(18.0/14).Weight(ggui.WeightMedium).Color(theme.MutedFg).NoWrap().Ellipsis()).MaxWidth(360),
			lucide.ChevronRight.Icon().Size(12).Color(theme.MutedFg),
		)
		return widget.Padding(widget.Row(ui.ButtonWith(widget.Box(widget.Row(parts...).Gap(4).Align(widget.AlignCenter)).Height(20), func(u ggui.UI) {
			if from.GuildID.Valid() && u.Peek(m.Guild) != from.GuildID {
				m.SelectGuild(u, from.GuildID)
				m.port.Post(func(u ggui.UI) { m.OpenMessage(u, backend.Message{ID: from.MessageID, ChannelID: from.ChannelID}) })
				return
			}
			m.OpenMessage(u, backend.Message{ID: from.MessageID, ChannelID: from.ChannelID})
		}).Ghost().Pad(0).Radius(4).Name("Go to the forwarded message")), 4, 0, 0, 0)
	})
}

// dayStamp is a time by its day, and by the clock for today and yesterday.
func (m *Model) dayStamp(t time.Time) string {
	now := m.Now().Local()
	if t = t.Local(); sameDay(t, now) || sameDay(t, now.AddDate(0, 0, -1)) {
		return m.stamp(t)
	}
	return t.Format("1/2/06")
}

// opening is what a channel's beginning tells of it: no more than that,
// as the rest of a channel changes while it is read.
type opening struct {
	kind        backend.ChannelKind
	post        bool
	name, topic string
	peer        backend.User // the other in a direct message
	starter     string       // who started a thread, once it is known
}

// openingOf is what the beginning of c tells, given its loaded messages.
func openingOf(c backend.Channel, msgs []backend.Message) opening {
	o := opening{kind: c.Kind, post: c.Post, name: c.Name, topic: c.Topic}
	switch c.Kind {
	case backend.KindDM:
		o.peer = c.Peer
	case backend.KindThread:
		for _, msg := range msgs {
			if c.OwnerID.Valid() && msg.Author.ID == c.OwnerID {
				o.starter = msg.Author.Name
				break
			}
		}
	}
	return o
}

// beginningRow is what stands above a channel's first message.
func beginningRow(m *Model, o opening) ggui.Widget {
	switch {
	case o.post:
		// A post begins with its title, large, as Discord's does.
		return beginning(beginningMark(theme.Bg, 64, lucide.MessageCircle.Icon().Size(40).Color(strongColor)), o.name, nil)
	case o.kind == backend.KindThread:
		var note ggui.Widget
		if o.starter != "" {
			note = widget.RichText(widget.Span("Started by "), widget.Span(o.starter).Weight(ggui.WeightSemibold).Color(strongColor)).Size(16).LineHeight(1.25)
		}
		return beginning(beginningMark(tagFill, 64, glyph("thread", 32).Color(theme.MutedFg)), o.name, note)
	case o.peer.ID.Valid():
		return dmBeginning(m, o.peer)
	}
	title, note := "Welcome to #"+o.name+"!", "This is the start of the #"+o.name+" channel."
	switch o.kind {
	case backend.KindGroupDM:
		title, note = o.name, "Welcome to the beginning of the "+o.name+" group."
	case backend.KindDM:
		title, note = o.name, "This is the start of your conversation with "+o.name+"."
	}
	if o.topic != "" {
		note += " " + o.topic
	}
	var mark ggui.Widget
	if name := kindGlyph(o.kind); name != "" {
		mark = glyph(name, 42).Color(strongColor)
	} else {
		mark = channelIcon(o.kind).Size(42).Color(strongColor)
	}
	return beginning(beginningMark(answerFill, 68, mark), title, markupBlocks(&bodyBuilder{m: m}, note))
}

// beginning is how a channel begins: its mark, its name, and a word on it.
func beginning(mark ggui.Widget, title string, note ggui.Widget) ggui.Widget {
	parts := []ggui.Widget{
		widget.Row(mark),
		widget.Padding(widget.Text(title).Size(32).LineHeight(1.25).Weight(ggui.WeightBold).Color(strongColor), 8, 0),
	}
	if note != nil {
		parts = append(parts, note)
	}
	return widget.Padding(widget.Column(parts...).Stretch(), 32, 32, 0, 16)
}

// beginningMark is the round picture over how a channel begins.
func beginningMark(fill color.Color, size float64, icon ggui.Widget) ggui.Widget {
	return widget.Box(widget.Center(icon)).Size(size, size).Radius(size / 2).Fill(fill)
}

// dmBeginning is how a direct message begins, as Discord's does: the
// other's face and names, large, and what can be done about them.
func dmBeginning(m *Model, who backend.User) ggui.Widget {
	set := func(to backend.Relation) ggui.Action { return func(u ggui.UI) { m.SetRelation(u, who.ID, to) } }
	buttons := ggui.View(ggui.Map(m.Contacts, func(cs []backend.Contact) backend.Relation { return relationIn(cs, who.ID) }),
		func(r backend.Relation) ggui.Widget {
			var out []ggui.Widget
			small := func(label string, do ggui.Action) *ui.ButtonWidget {
				return ui.Button(label, do).Size(ui.ButtonSmall).Radius(8).Name(label + " " + who.Name)
			}
			switch r {
			case backend.RelationNone:
				if !who.Bot {
					out = append(out, small("Add Friend", set(backend.RelationFriend)))
				}
			case backend.RelationFriend:
				out = append(out, small("Remove Friend", func(u ggui.UI) { m.confirmUnfriend(u, who) }).Secondary())
			case backend.RelationIncoming:
				out = append(out, small("Accept Friend Request", set(backend.RelationFriend)))
			case backend.RelationOutgoing:
				out = append(out, small("Cancel Friend Request", set(backend.RelationNone)).Secondary())
			}
			if r == backend.RelationBlocked {
				out = append(out, small("Unblock", set(backend.RelationNone)).Secondary())
			} else {
				out = append(out, small("Block", func(u ggui.UI) { m.confirmBlock(u, who) }).Secondary())
			}
			return widget.Row(out...).Gap(8)
		})
	state := ggui.State(profileState{profile: backend.Profile{User: who}}).WithEqual(func(a, b profileState) bool { return false })
	if s := m.session; s != nil {
		m.loadProfile(s, backend.Home, who, state, ggui.State(""), false)
	}
	return widget.Padding(widget.Column(
		picture(who.AvatarURL, who.Name, 80, 40),
		widget.Padding(startTitle(widget.Text(who.Name)), 8, 0),
		widget.Text(who.Username).Size(24).LineHeight(32.0/24).Weight(ggui.WeightMedium).Color(strongColor),
		widget.Padding(widget.RichText(
			widget.Span("This is the beginning of your direct message history with "),
			widget.Span(who.Name).Weight(ggui.WeightSemibold),
			widget.Span("."),
		).Size(16).LineHeight(1.25), 20, 0, 8, 0),
		widget.Row(ggui.View(state, func(p profileState) ggui.Widget { return sharedServers(m, p.profile) }), buttons).
			Gap(8).Align(widget.AlignCenter),
	), 32, 16, 20, 16)
}

// startTitle is the large name at the start of a conversation.
func startTitle(name *widget.TextWidget) ggui.Widget {
	return name.Size(32).LineHeight(1.25).Weight(ggui.WeightBold).Color(strongColor)
}

// sharedServers are the servers this account shares with another, which
// open its profile.
func sharedServers(m *Model, p backend.Profile) ggui.Widget {
	n := len(p.Mutual)
	if n == 0 {
		return widget.EmptyBox()
	}
	faces := make([]ggui.Widget, min(n, 3))
	for i := range faces {
		faces[i] = picture(p.Mutual[i].IconURL, p.Mutual[i].Name, 24, 7)
	}
	return widget.Row(
		ui.ButtonWith(widget.Row(
			widget.Row(faces...).Gap(-4),
			widget.Text(plural(n, "Mutual Server", "Mutual Servers")).Size(14).LineHeight(18.0/14).Color(subtleColor).NoWrap(),
		).Gap(8).Align(widget.AlignCenter), func(u ggui.UI) { m.ShowProfile(u, p.User) }).
			Variant(bareRow).Pad(0).Name(plural(n, "Mutual Server", "Mutual Servers")),
		widget.Padding(widget.EmptyBox().Size(4, 4).Radius(2).Fill(theme.Secondary), 0, 4),
	).Gap(8).Align(widget.AlignCenter)
}

// historyStatus floats over the top of the list while a page of history
// is on its way, or says why it did not come.
func historyStatus(m *Model) ggui.Widget {
	first := firstLoading(m)
	return ggui.View(ggui.Combine(m.History, first, func(h History, first backend.ID) History {
		h.Loading = h.Loading && !first.Valid()
		return h
	}), func(h History) ggui.Widget {
		var content ggui.Widget
		switch {
		case h.Err != "":
			content = widget.Row(
				widget.Text(h.Err).Size(13),
				ui.Button("Retry", m.Retry).Outline(),
			).Gap(12)
		case h.Loading:
			content = widget.Row(
				ui.Spinner().Size(14).Name("Loading messages"),
				ui.Caption("Loading messages..."),
			).Gap(8)
		default:
			return ggui.Empty()
		}
		pill := widget.Box(content).Pad(6, 12).Radius(16).Fill(theme.Popover).Border(1, theme.Border)
		return widget.Align(widget.Padding(pill, 8)).Top()
	})
}

// extrasColumn lays out what is under a message's words.
func extrasColumn(extras []ggui.Widget) ggui.Widget {
	return widget.Padding(widget.Column(extras...).Gap(4).Stretch(), 2, 0)
}

// messageRow draws one message: under its author's name and picture when
// it starts a run, under the one before it otherwise.
func messageRow(m *Model, msg backend.Message, shape rowShape) ggui.Widget {
	if msg.PollResult.Question != "" {
		return m.withDay(msg, shape, pollResultRow(m, msg))
	}
	if msg.System != "" {
		return m.withDay(msg, shape, systemRow(m, msg, shape))
	}
	if shape.hidden {
		return m.withDay(msg, shape, hiddenRow(func() ggui.Widget { return messageRow(m, msg, rowShape{head: true}) }))
	}
	hover := ggui.State(false)
	var lead ggui.Widget
	if m.shape.Compact {
		lead = compactLead(m, msg, shape)
	}
	worded := msg.Content != "" && !justItsPicture(msg)
	words := lead
	if worded || lead == nil {
		words = ledBody(m, msg, lead)
	}
	text := messageText(m, words)
	body := text
	if msg.Author.ID == m.self {
		body = ggui.View(ggui.Map(m.Editing, func(now backend.Message) bool { return now.ID == msg.ID }), func(on bool) ggui.Widget {
			if on && m.shape.Compact {
				return widget.Column(compactLead(m, msg, shape), editBox(m)).Stretch()
			} else if on {
				return editBox(m)
			}
			return text
		})
	}
	extras, after := append(inviteViews(m, msg), messageExtras(m, msg)...), []ggui.Widget(nil)
	if !worded && !msg.Edited.IsZero() && len(extras) > 0 {
		extras = append(extras, editedLine())
	}
	if n := messageFoot(m, msg); msg.Forwarded {
		// What was said to a message that passes one on is not part of what
		// it passes on.
		after = n
	} else {
		extras = append(extras, n...)
	}
	if len(extras) > 0 {
		under := extrasColumn(extras)
		if worded || m.shape.Compact {
			under = widget.Column(body, under).Stretch()
		}
		body = under
	}
	if msg.Forwarded {
		// What is passed on stands behind a bar, under a word that says so.
		body = widget.Row(
			widget.EmptyBox().Width(4).Radius(2).Fill(dayLine),
			widget.Expanded(widget.Column(
				widget.Padding(widget.Row(
					lucide.Forward.Icon().Size(16).Color(theme.MutedFg),
					widget.Text("Forwarded").Size(14).LineHeight(18.0/14).Weight(ggui.WeightSemibold).Italic().Color(theme.MutedFg).NoWrap(),
				).Gap(4).Align(widget.AlignCenter), 2, 0, 4, 0),
				body,
				forwardOrigin(m, msg.Origin),
			).Stretch()),
		).Gap(12).Stretch()
		body = extrasColumn(append([]ggui.Widget{body}, after...))
	}
	// A message that mentions the account has a line down its edge, in
	// the room of its inset.
	left := m.shape.pad()
	if msg.MentionsMe {
		left -= mentionedBarWidth
	}
	inset := m.shape.messageInset()
	var row ggui.Widget
	if m.shape.Compact {
		// Each message is a line of its own: its time, its author, and what
		// it says.
		over := 2.0
		if msg.Reply.ID.Valid() || msg.Used.Command != "" {
			over = 0 // what it answers stands right on it
		}
		row = widget.Padding(body, over, 24, 2, left+compactInset)
		if msg.Reply.ID.Valid() {
			row = widget.Column(replyPreview(m, msg.Reply, left), row).Stretch()
		} else if msg.Used.Command != "" {
			row = widget.Column(usedLine(m, msg, left), row).Stretch()
		}
	} else if shape.head {
		after := func(w ggui.Widget, room float64) ggui.Widget { return widget.Padding(w, 0, 0, 0, room) }
		header := []ggui.Widget{
			// A long name gives way to the time after it.
			widget.Flexible(opensProfile(m, msg.Author, roleNamed(m, msg.Author, m.shape.FontSize, ggui.WeightMedium, true, nil))),
		}
		if msg.Author.Bot || msg.Author.Tag != "" {
			header = append(header, after(authorTag(m, msg.Author), 4))
		}
		if shape.op {
			header = append(header, after(opTag(shape), 4))
		}
		room := 8.0
		if msg.Author.RoleIcon != "" {
			header, room = append(header, after(roleIcon(msg.Author), 4)), 4
		}
		if msg.Silent() {
			header = append(header, after(ui.Tooltip(lucide.BellOff.Icon().Size(16).Color(stampColor), "This was a @silent message."), 4))
		}
		// The time is smaller than the name: it is let down to its line.
		header = append(header, widget.Padding(stampText(m.stamp(msg.Time)), 2, 0, 0, room))
		named := widget.Box(widget.Row(header...).Align(widget.AlignCenter)).Height(m.shape.FontSize * lineSpace)
		row = widget.Padding(widget.Row(
			widget.Padding(opensProfile(m, msg.Author, livingFace(msg.Author, avatarSize, hover)), 2, 0, 0, 0),
			widget.Expanded(widget.Column(named, body).Stretch()),
		).Gap(inset-avatarSize).Align(widget.AlignStart), 2, 24, 2, left)
		if msg.Reply.ID.Valid() {
			row = widget.Column(replyPreview(m, msg.Reply, left), row).Stretch()
		} else if msg.Used.Command != "" {
			row = widget.Column(usedLine(m, msg, left), row).Stretch()
		}
	} else {
		row = widget.Row(widget.Expanded(widget.Padding(body, 2, 24, 2, left+inset)))
	}
	if msg.Thread.ID.Valid() {
		// A line goes from under the picture to the card of the thread.
		top := 28.0
		if shape.head && !m.shape.Compact {
			top = 48
		}
		if msg.Reply.ID.Valid() || msg.Used.Command != "" {
			top += 22
		}
		row = threadSpine(m, row, left, top)
	}
	if m.shape.Compact {
		// The time is smaller than the words, and let down to their line. In
		// a run it is only seen under the pointer.
		top := 2.0
		if msg.Reply.ID.Valid() || msg.Used.Command != "" {
			top += 18
		}
		stamp := func() ggui.Widget {
			return widget.Align(widget.Box(widget.Align(stampText(msg.Time.Local().Format(m.shape.clock())).Size(11).LineHeight(2)).Right()).
				Size(left+compactInset-compactHang-4, 22)).Left().Top()
		}
		at := stamp
		if !shape.head {
			at = func() ggui.Widget { return ggui.If(hover, stamp) }
		}
		row = widget.Stack(row).Over(at(), ggui.EdgeInsets{Top: top + 1})
	} else if !shape.head {
		// The time of a message under another's name shows while the pointer
		// is over it, in the room of the picture.
		row = widget.Stack(row).Over(ggui.If(hover, func() ggui.Widget {
			return widget.Align(widget.Box(widget.Align(stampText(msg.Time.Local().Format(m.shape.clock())).Size(11).LineHeight(2)).Right()).Width(left + avatarSize)).Left().Top()
		}), ggui.EdgeInsets{Top: 2})
	}
	if msg.MentionsMe {
		row = widget.Row(widget.EmptyBox().Width(mentionedBarWidth).Fill(mentionedBar), widget.Expanded(row)).Stretch()
	}
	row = widget.Box(row).Corners(ggui.Corners{TopRight: 4, BottomRight: 4}).BindFill(rowFill(m, msg, hover))
	row = widget.Within(row).OnHover(func(over bool) { ggui.RunAction(ggui.SetTo(hover, over)) })
	if !msg.Private {
		// Discord knows nothing of a private message to act on.
		row = withActions(m, msg, row)
	}
	row = widget.Padding(row, 0, rowGutter, 0, 0)
	row = m.apart(row, shape)
	return m.withDay(msg, shape, row)
}

// withDay puts the day's rule over the first row of a day, and the red
// line over the first message that is new.
func (m *Model) withDay(msg backend.Message, shape rowShape, row ggui.Widget) ggui.Widget {
	rule := func(c color.Color) ggui.Widget { return widget.Expanded(widget.EmptyBox().Height(1).Fill(c)) }
	switch {
	case shape.day:
		// The line has the date in it, and is red when what is new begins
		// there.
		var line, ink color.Color = dayLine, dayInk
		if shape.fresh {
			line, ink = freshLine, freshLine
		}
		parts := []ggui.Widget{rule(line), widget.Padding(widget.Text(msg.Time.Local().Format("January 2, 2006")).Size(12).LineHeight(13.0/12).
			Weight(ggui.WeightSemibold).Color(ink).NoWrap(), 0, 4), rule(line)}
		if shape.fresh {
			parts = append(parts, newFlag())
		}
		return widget.Column(widget.Padding(widget.Box(widget.Row(parts...).Align(widget.AlignCenter)).Height(17),
			16, 14+rowGutter, 0, 16), row).Stretch()
	case shape.fresh:
		// It takes no room of its own: it lies in the middle of what is
		// between the two messages, or on their seam where they are of one
		// run.
		top := -newFlagHeight / 2
		if shape.head {
			top += max(m.shape.GroupGap+1, 0) / 2
		}
		line := widget.Row(rule(freshLine), newFlag()).Align(widget.AlignCenter)
		return widget.Stack(row).Over(widget.Align(line).Top(), ggui.EdgeInsets{Top: top, Left: 16, Right: 14 + rowGutter})
	}
	return row
}

// newFlagHeight is how tall the flag at the end of the red line is.
const newFlagHeight = 13.0

// newFlag is the flag at the end of the line over what is new.
func newFlag() ggui.Widget {
	return widget.Row(
		widget.SVGFrom(art("new-cap")).Size(8, newFlagHeight).Color(freshLine),
		widget.Box(widget.Center(widget.Text("NEW").Size(10).LineHeight(0.9).Weight(ggui.WeightBold).Color(color.White).NoWrap())).
			Height(newFlagHeight).Pad(0, 4, 0, 1).Corners(ggui.Corners{TopRight: 4, BottomRight: 4}).Fill(freshLine),
	)
}

// dayRule is the line between the messages of one day and the next.
func dayRule(at time.Time) ggui.Widget {
	rule := func() ggui.Widget { return widget.Expanded(widget.EmptyBox().Height(1).Fill(dayLine)) }
	return widget.Box(widget.Row(rule(), widget.Padding(widget.Text(at.Local().Format("January 2, 2006")).Size(12).LineHeight(13.0/12).
		Weight(ggui.WeightSemibold).Color(dayInk).NoWrap(), 0, 4), rule()).Align(widget.AlignCenter)).Height(17)
}

// systemRow draws Discord's notice about the channel: a mark where the
// picture would be, and the sentence, with the names in it picked out.
func systemRow(m *Model, msg backend.Message, shape rowShape) ggui.Widget {
	size := m.shape.FontSize
	who := widget.Span(msg.Author.Name).Weight(ggui.WeightMedium).Color(nameInk(msg.Author)).Name("Profile of " + msg.Author.Name)
	var open ggui.Action
	who = who.OnTap(func() { ggui.RunAction(open) })
	var spans []widget.TextSpan
	strong := func(text, name string, act ggui.Action) widget.TextSpan {
		return widget.Span(text).Weight(ggui.WeightMedium).Color(strongColor).Name(name).OnTap(func() { ggui.RunAction(act) })
	}
	before, after, named := strings.Cut(msg.System, msg.Author.Name)
	switch {
	case msg.Thread.ID.Valid():
		// Who started it, its name, which opens it, and the way to all the
		// threads of the channel.
		spans = append(spans, who, widget.Span(" started a thread: "),
			strong(msg.Thread.Name, "Open thread "+msg.Thread.Name, func(u ggui.UI) { m.OpenThread(u, msg.Thread.ID) }),
			widget.Span(". See all "), strong("threads", "See all threads", ggui.SetTo(m.ThreadsOpen, true)), widget.Span("."))
	case named && msg.Author.Name != "":
		spans = append(spans, widget.Span(before), who, widget.Span(after))
	default:
		spans = append(spans, widget.Span(msg.System))
	}
	line := widget.RichText(append(spans, widget.Span("  "+m.stamp(msg.Time)).Size(12).Weight(ggui.WeightMedium).Color(stampColor))...).
		Size(size).LineHeight(lineSpace).Color(noticeColor).Selectable()
	left, markWidth, words := m.shape.pad(), float64(avatarSize), m.shape.messageInset()
	gap := left
	if m.shape.Compact {
		// The mark stands closer to the words, and those before the others'.
		words = compactInset
		gap, markWidth = 16, 18
		left += compactInset - 3.4 - gap - markWidth
	}
	var row ggui.Widget = widget.Row(
		widget.Box(widget.Center(noticeMark(msg))).Size(markWidth, size*lineSpace),
		widget.Expanded(profilePopup(m, msg.Author, widget.PopupRight, func(show ggui.Action) ggui.Widget {
			open = show
			return line
		})),
	).Gap(gap).Align(widget.AlignStart)
	row = widget.Padding(row, 4, 24, 4, left)
	if msg.Thread.ID == msg.ID && msg.ID.Valid() {
		// One that began with the notice, and not with a message, has its
		// card here.
		row = widget.Column(row, widget.Padding(threadChip(m, msg.Thread), 0, 24, 4, m.shape.pad()+words)).Stretch()
		row = threadSpine(m, row, m.shape.pad(), 28)
	}
	hover := ggui.State(false)
	row = widget.Box(row).Corners(ggui.Corners{TopRight: 4, BottomRight: 4}).BindFill(rowFill(m, msg, hover))
	row = widget.Within(row).OnHover(func(over bool) { ggui.RunAction(ggui.SetTo(hover, over)) })
	row = widget.Padding(row, 0, rowGutter, 0, 0)
	return m.apart(row, shape)
}

// noticeMark is the mark of what a notice tells of.
func noticeMark(msg backend.Message) ggui.Widget {
	const size = 16
	switch msg.Notice {
	case backend.NoticeJoin:
		return lucide.ArrowRight.Icon().Size(size).Color(joinedColor)
	case backend.NoticeLeave:
		return lucide.ArrowLeft.Icon().Size(size).Color(leftColor)
	case backend.NoticeBoost:
		return widget.SVGFrom(art("boost")).Size(size, size).Color(rgb(0xff73fa))
	case backend.NoticePin:
		return lucide.Pin.Icon().Size(size).Color(noticeColor)
	case backend.NoticeCall:
		return lucide.Phone.Icon().Size(size).Color(joinedColor)
	case backend.NoticeEdit:
		return lucide.Pencil.Icon().Size(size).Color(noticeColor)
	case backend.NoticeThread:
		return widget.SVGFrom(art("thread")).Size(18, 18).Color(noticeColor)
	}
	return lucide.ArrowRight.Icon().Size(size).Color(noticeColor)
}

// apart stands a row that begins a run off from the one before it, and
// from the line of a day that begins with it.
func (m *Model) apart(row ggui.Widget, shape rowShape) ggui.Widget {
	if !shape.head {
		return row
	}
	room := m.shape.GroupGap + 1
	if shape.day {
		room = max(room-8, 0)
	}
	return widget.Padding(row, room, 0, 0, 0)
}

// threadSpine draws the line that goes down from top of a row, under the
// picture or the mark in it, to the card of the thread at its end. left is
// the room before the picture.
func threadSpine(m *Model, row ggui.Widget, left, top float64) ggui.Widget {
	at, width := left+avatarSize/2-1, 32.0
	if m.shape.Compact {
		at, width = left+32, 30
	}
	return widget.Stack(row).Over(widget.Column(
		widget.Expanded(widget.Row(widget.EmptyBox().Width(2).Fill(quoteBar)).Stretch()),
		widget.SVGFrom(art("thread-spine")).Size(width, 9).Color(quoteBar),
	), ggui.EdgeInsets{Top: top, Left: at, Bottom: threadCardHeight/2 + 3})
}

// compactLead is what stands before the words of a message where each is
// on a line of its own: its author, with a small picture if those are
// wanted. It begins a little before the words' other lines do.
func compactLead(m *Model, msg backend.Message, shape rowShape) ggui.Widget {
	hang := compactHang
	parts := []ggui.Widget{opensProfile(m, msg.Author, roleNamed(m, msg.Author, m.shape.FontSize, ggui.WeightMedium, false, nil))}
	if m.shape.CompactAvatars {
		hang -= 1.6
		parts = append([]ggui.Widget{opensProfile(m, msg.Author, picture(msg.Author.AvatarURL, msg.Author.Name, 16, 8))}, parts...)
	}
	if msg.Author.Bot || msg.Author.Tag != "" {
		parts = append(parts, authorTag(m, msg.Author))
	}
	if shape.op {
		parts = append(parts, opTag(shape))
	}
	if msg.Author.RoleIcon != "" {
		parts = append(parts, roleIcon(msg.Author))
	}
	if msg.Silent() {
		parts = append(parts, ui.Tooltip(lucide.BellOff.Icon().Size(16).Color(stampColor), "This was a @silent message."))
	}
	return hung(widget.Padding(widget.Box(widget.Row(parts...).Gap(4).Align(widget.AlignCenter)).Height(m.shape.FontSize*lineSpace), 0, 7.5, 0, 0), hang)
}

// serverTag is the tag of a server an account wears beside its name, as
// Discord draws it: its little picture and its letters in a chip.
func serverTag(m *Model, u backend.User) ggui.Widget {
	if u.Tag == "" {
		return ggui.Empty()
	}
	return tagChip(m, u.Tag, u.TagBadge, u.TagGuild)
}

// tagChip is a server's tag in its chip. With a model and the server
// known, a tap on it opens what Discord tells of the server.
func tagChip(m *Model, tag, badge string, guild backend.ID) ggui.Widget {
	u := struct{ Tag, TagBadge string }{tag, badge}
	parts := []ggui.Widget{}
	if u.TagBadge != "" {
		parts = append(parts, widget.AsyncImage(u.TagBadge).Loader(loadImage).Size(14, 14).Fit(ggui.FitContain).
			Placeholder(widget.EmptyBox().Size(14, 14)).Alt("tag badge"))
	}
	parts = append(parts, widget.Text(u.Tag).Size(12).LineHeight(1).Weight(ggui.WeightSemibold).NoWrap())
	chip := widget.Box(widget.Row(parts...).Gap(2).Align(widget.AlignCenter)).Pad(0, 4).Height(tagHeight).Radius(4).Fill(tagFill)
	if m == nil || !guild.Valid() {
		return chip
	}
	open := ggui.State(false)
	card := ggui.If(open, func() ggui.Widget { return tagCard(m, guild, tag, badge, ggui.SetTo(open, false)) })
	return widget.Popup(ui.ButtonWith(chip, ggui.SetTo(open, true)).Ghost().Pad(0).Radius(4).Name("Server tag "+tag), card).
		BindOpen(open).Side(widget.PopupRight).Gap(8)
}

// authorTag marks a bot's messages, and shows the server tag of anyone
// else who wears one.
func authorTag(m *Model, u backend.User) ggui.Widget {
	if !u.Bot {
		return serverTag(m, u)
	}
	// Discord calls a bot an app.
	return solidTag("APP", blurple, badgeText, u.VerifiedBot)
}

// solidTag is a word on a ground of its own after an author's name, with
// a check before it for an app that Discord verified.
func solidTag(word string, fill, ink color.Color, verified bool) ggui.Widget {
	text := widget.Text(word).Size(12.8).LineHeight(15 / 12.8).Weight(ggui.WeightSemibold).Color(ink).NoWrap()
	left := 4.4
	var in ggui.Widget = text
	if verified {
		left = 3
		in = widget.Row(lucide.Check.Icon().Size(11).Color(ink), text).Gap(2).Align(widget.AlignCenter)
	}
	return widget.Box(in).Pad(0, 4.4, 0, left).Radius(4).Fill(fill)
}

// nameInk is the color of an author's name: that of their highest role
// with one, as Discord has it.
func nameInk(u backend.User) color.Color {
	if u.Color == 0 {
		return strongColor
	}
	return color.RGBA{uint8(u.Color >> 16), uint8(u.Color >> 8), uint8(u.Color), 0xff}
}

// roleIcon is the picture of an author's highest role that has one.
func roleIcon(u backend.User) ggui.Widget {
	const size = 20
	var icon ggui.Widget
	switch {
	case u.RoleIcon == "":
		return ggui.Empty()
	case strings.HasPrefix(u.RoleIcon, "https://"):
		icon = widget.AsyncImage(u.RoleIcon).Loader(loadImage).Size(size, size).Fit(ggui.FitContain).
			Placeholder(widget.EmptyBox().Size(size, size)).Alt("role icon")
	default:
		icon = glyphPicture(u.RoleIcon, size)
	}
	if u.RoleIconName == "" {
		return icon
	}
	return ui.Tooltip(icon, u.RoleIconName)
}

// stampText is a time in the size and color of a message's.
func stampText(text string) *widget.TextWidget {
	return widget.Text(text).Size(12).LineHeight(lineSpace).Weight(ggui.WeightMedium).Color(stampColor).NoWrap()
}

// opTag marks the one who wrote the post, as Discord does.
func opTag(shape rowShape) ggui.Widget {
	if !shape.op {
		return ggui.Empty()
	}
	return solidTag("OP", rgb(0xc7d2ff), rgb(0x4654c0), false)
}

// stamp is how a message's time reads beside its author.
func (m *Model) stamp(t time.Time) string {
	now := m.Now().Local()
	t = t.Local()
	clock := m.shape.clock()
	switch {
	case sameDay(t, now):
		// Discord says no more of today than the time.
		return t.Format(clock)
	case sameDay(t, now.AddDate(0, 0, -1)):
		return "Yesterday at " + t.Format(clock)
	}
	return t.Format("1/2/06, " + clock)
}

// picture is an account's or a server's image, round or rounded, or its
// initials while there is none.
func picture(url, name string, size, radius float64) ggui.Widget {
	initials := ui.Avatar(name).Size(size)
	if radius < size/2 {
		initials = initials.Square()
	}
	if url == "" {
		return widget.Box(initials).Size(size, size).Radius(radius).Clip()
	}
	img := widget.AsyncImage(url).Loader(loadImage).Size(size, size).Fit(ggui.FitCover).
		Placeholder(initials).Fallback(initials).Alt(name)
	return widget.Box(img).Size(size, size).Radius(radius).Clip()
}

// replyRoom is the room between a message and what it answers, but for
// that of the message.
func (m *Model) replyRoom() float64 {
	if m.shape.Compact {
		return 0
	}
	return 2
}

// replySpineAt is the line that goes from the picture of a message up to
// what it answers. left is the room before the picture.
func replySpineAt(m *Model, left float64) ggui.Widget {
	if m.shape.Compact {
		// It reaches a little into the message.
		line := widget.SVGFrom(art("reply-spine")).Size(36, 13).Color(replySpine)
		return widget.Stack(widget.EmptyBox().Size(left+compactInset, 20)).Over(widget.Align(line).Left().Top(), ggui.EdgeInsets{Top: 9, Left: left + compactInset - 40, Bottom: -2})
	}
	return widget.Padding(widget.SVGFrom(art("reply-spine")).Size(33, 13).Color(replySpine), 9, 4, 0, left+avatarSize/2-1)
}

// replyPreview is the line above an answer that says what it answers. A
// tap on it goes there.
//
// It is laid out as Discord's: a line that rises from the middle of the
// author's picture below and turns to the answered author's small
// picture, their name, and the first line of what they said. A message of
// no words says what it has in its place.
func replyPreview(m *Model, r backend.Reply, left float64) ggui.Widget {
	const size = 14
	// The spine is 33 by 13, a pixel left of the picture's middle, and ends
	// 4 above the picture.
	spine := replySpineAt(m, left)
	badge := widget.Box(widget.Center(lucide.Reply.Icon().Size(14).Color(theme.Fg))).Size(16, 16).Radius(8).Fill(theme.Sidebar)
	var parts []ggui.Widget
	if r.Gone {
		parts = []ggui.Widget{
			badge,
			widget.Padding(widget.Text("Original message was deleted").Size(size).LineHeight(18.0/size).Italic().Color(theme.Fg).NoWrap(), 0, 0, 0, 4),
		}
	} else {
		name := r.Author.Name
		if r.Pinged {
			name = "@" + name
		}
		text, placeholder := previewText(m, r.Content), false
		var mark ggui.Widget
		switch {
		case r.Sticker:
			mark = lucide.Sticker.Icon().Size(16).Color(subtleColor)
		case r.Attached:
			mark = lucide.Image.Icon().Size(16).Color(subtleColor)
		}
		if text == "" {
			placeholder = true
			switch {
			case r.Sticker:
				text = "Click to see sticker"
			case r.Attached:
				text = "Click to see attachment"
			default:
				text = "Click to see message"
			}
		}
		said := widget.Text(text).Size(size).LineHeight(18.0 / size).Color(subtleColor).NoWrap().Ellipsis()
		if placeholder {
			said = said.Italic()
		}
		var who ggui.Widget = badge
		if !m.shape.Compact {
			who = picture(r.Author.AvatarURL, r.Author.Name, 16, 8)
		}
		parts = []ggui.Widget{
			who,
			widget.Padding(widget.Opacity(widget.Text(name).Size(size).LineHeight(18.0/size).Weight(ggui.WeightMedium).Color(nameInk(r.Author)).NoWrap(), 0.64), 0, 4, 0, 4),
		}
		if r.Author.Tag != "" {
			parts = append(parts, widget.Padding(widget.Opacity(serverTag(m, r.Author), 0.64), 0, 4, 0, 0))
		}
		parts = append(parts, widget.Flexible(said))
		if mark != nil {
			parts = append(parts, widget.Padding(widget.Box(widget.Center(mark)).Size(20, 20), 0, 0, 0, 4))
		}
	}
	height := 18.0
	if !r.Gone && (r.Sticker || r.Attached) {
		height = 20
	}
	var line ggui.Widget = widget.Box(widget.Row(parts...).Align(widget.AlignCenter)).Height(height)
	if !r.Gone {
		line = widget.Pointer(line).Cursor(ggui.CursorShapePointer).OnTap(func(u ggui.UI) { m.JumpTo(u, r.ID) })
	}
	return widget.Row(spine, widget.Expanded(widget.Padding(line, 2, 24, m.replyRoom(), 0))).Align(widget.AlignStart)
}

// previewText is a message's first line as plain text.
func previewText(m *Model, content string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(content), "\n")
	// What marks the line as a heading, small print, a quote or an item of
	// a list is not part of what it says.
	for _, mark := range []string{"### ", "## ", "# ", "-# ", "> ", "- ", "* "} {
		if rest, ok := strings.CutPrefix(line, mark); ok {
			line = strings.TrimSpace(rest)
			break
		}
	}
	return plainLine(m, line, func(backend.MentionKind, backend.ID) (string, bool) { return "", false })
}

// plainLine is a line of a message without its markup, with the mentions
// that name knows by their names.
func plainLine(m *Model, line string, name func(backend.MentionKind, backend.ID) (string, bool)) string {
	mention := func(kind backend.MentionKind, id uint64, fallback string) string {
		if s, ok := name(kind, backend.ID(id)); ok && s != "" {
			return s
		}
		return fallback
	}
	return markup.Plain(markup.ParseInline(line), func(n markup.Inline) string {
		switch n.Kind {
		case markup.UserMention:
			return "@" + mention(backend.MentionUser, n.ID, "user")
		case markup.RoleMention:
			return "@" + mention(backend.MentionRole, n.ID, "role")
		case markup.ChannelMention:
			return "#" + mention(backend.MentionChannel, n.ID, "channel")
		case markup.Timestamp:
			return formatTimestamp(time.Unix(int64(n.ID), 0), n.Format, m.Now(), m.shape.clock())
		}
		return ""
	})
}

// barIcon is the size of a mark on the bar of what can be done with a
// message.
const barIcon = 20

// barButton and barButtonSize are how a button on that bar looks.
var (
	barButton = ui.NewVariant("bar", func(*theme.Theme) ui.ButtonStyle {
		return ui.ButtonStyle{Hover: rowHover, Label: subtleColor, HoverLabel: strongColor}
	})
	barButtonSize = ui.NewVariant("bar", func(*theme.Theme) ui.ButtonSize {
		return ui.ButtonSize{Height: 28, Square: true, Radius: 6, IconSize: barIcon}
	})
)

// withActions gives a message's row what can be done with it: a bar of
// buttons while the pointer is over it, and the same in a context menu.
func withActions(m *Model, msg backend.Message, row ggui.Widget) ggui.Widget {
	reply := func(u ggui.UI) { m.StartReply(u, msg) }
	edit := func(u ggui.UI) { m.StartEdit(u, msg) }

	hover := ggui.State(false)
	// The bar stays while its picker is open, wherever the pointer goes.
	picking := ggui.State(false)
	shown := ggui.Derived(func(r ggui.Read) bool { return r.Get(hover) || r.Get(picking) })
	bar := ggui.If(shown, func() ggui.Widget {
		button := func(name string, icon ggui.Widget, action ggui.Action) ggui.Widget {
			return ui.Tooltip(ui.ButtonWith(icon, action).Variant(barButton).Size(barButtonSize).Name(name), name)
		}
		var buttons []ggui.Widget
		for _, name := range quickReactions[:3] {
			e := backend.Emoji{Name: name}
			buttons = append(buttons, ui.Tooltip(
				ui.ButtonWith(glyphPicture(name, barIcon), func(u ggui.UI) { m.ToggleReaction(u, msg, e) }).
					Variant(barButton).Size(barButtonSize).Name("React "+name),
				":"+emoji.Name(name)+":\nClick to react",
			))
		}
		picker := pickerButton(m, glyph("emoji", barIcon), "Add Reaction", picking, tabEmoji, picks{emoji: func(u ggui.UI, e backend.Emoji) {
			m.ToggleReaction(u, msg, e)
		}}).Side(widget.PopupBottom)
		picker.Trigger().Variant(barButton).Size(barButtonSize)
		buttons = append(buttons,
			widget.Padding(widget.EmptyBox().Size(1, 24).Fill(cardLine), 0, 4),
			ui.Tooltip(picker, "Add Reaction"),
		)
		// One's own is edited, anyone else's answered: the rest is in the
		// menu, as under the other button.
		if msg.Author.ID == m.self {
			buttons = append(buttons, button("Edit", glyph("pencil", barIcon), edit))
		} else {
			buttons = append(buttons, button("Reply", lucide.Reply.Icon().Size(barIcon), reply))
		}
		buttons = append(buttons, button("Forward", lucide.Forward.Icon().Size(barIcon), func(ggui.UI) {
			m.port.Post(func(u ggui.UI) { m.forwardDialog(u, msg) })
		}))
		more := ui.MenuWith(lucide.Ellipsis.Icon().Size(barIcon), messageEntries(m, msg)...).Name("More")
		more.Trigger().Variant(barButton).Size(barButtonSize)
		more.Popup().OnClose(func() { ggui.RunAction(ggui.SetTo(picking, false)) })
		buttons = append(buttons, ui.Tooltip(widget.Within(more).OnDown(func(ggui.PointerEvent) {
			ggui.RunAction(ggui.SetTo(picking, true))
		}), "More"))
		return widget.Box(widget.Row(buttons...)).Pad(2).Radius(8).Fill(theme.Card).Border(1, barLine).
			Shadow(ggui.ShadowStyle{Offset: ggui.Pt(0, 1), Blur: 4, Color: color.NRGBA{A: 0x24}})
	})
	hovered := widget.Within(
		widget.Stack(row).Over(nudged(widget.Align(bar).Right().Top(), 0, -25), ggui.EdgeInsets{Right: 14}),
	).OnHover(func(over bool) { ggui.RunAction(ggui.SetTo(hover, over)) })

	return ui.ContextMenuFunc(hovered, func() []ui.MenuEntry { return messageEntries(m, msg) })
}

// confirmDelete asks before a message is taken away.
func (m *Model) confirmDelete(u ggui.UI, msg backend.Message) {
	u.Present(ui.AlertDialog("Delete message?", "This cannot be undone.").
		Confirm("Delete", func(u ggui.UI) { m.DeleteMessage(u, msg) }).Destructive())
}

// messageEntries are what a message's menu offers.
func messageEntries(m *Model, msg backend.Message) []ui.MenuEntry {
	reply := func(u ggui.UI) { m.StartReply(u, msg) }
	edit := func(u ggui.UI) { m.StartEdit(u, msg) }
	remove := func(u ggui.UI) { m.confirmDelete(u, msg) }
	copyText := func(ggui.UI) { ggui.CurrentClipboard().Write(msg.Content) }
	reactions := make([]ui.MenuEntry, len(quickReactions))
	for i, name := range quickReactions {
		emoji := backend.Emoji{Name: name}
		reactions[i] = ui.MenuItem(name, func(u ggui.UI) { m.ToggleReaction(u, msg, emoji) })
	}
	// In the order of Discord's menu.
	entries := []ui.MenuEntry{
		ui.Submenu("Add Reaction", reactions...).Leading(lucide.FaceSlightlySmilingPlus.Icon().Size(16)),
		ui.MenuSeparator(),
	}
	if msg.Author.ID == m.self {
		entries = append(entries, ui.MenuItem("Edit Message", edit).Leading(lucide.Pencil.Icon().Size(16)))
	}
	if len(msg.Reactions) > 0 {
		entries = append(entries, ui.MenuItem("View Reactions", func(ggui.UI) {
			m.port.Post(func(u ggui.UI) { m.reactionsDialog(u, msg, 0) })
		}).Leading(lucide.FaceSlightlySmilingPlus.Icon().Size(16)))
	}
	entries = append(entries, ui.MenuItem("Reply", reply).Leading(lucide.Reply.Icon().Size(16)))
	entries = append(entries, ui.MenuItem("Forward", func(ggui.UI) {
		m.port.Post(func(u ggui.UI) { m.forwardDialog(u, msg) })
	}).Leading(lucide.Forward.Icon().Size(16)))
	kind := m.kindOf(msg.ChannelID)
	if !msg.Thread.ID.Valid() && (kind == backend.KindText || kind == backend.KindAnnouncement) {
		entries = append(entries, ui.MenuItem("Create Thread", func(u ggui.UI) {
			m.port.Post(func(u ggui.UI) { m.newThreadDialog(u, msg) })
		}).Leading(lucide.MessagesSquare.Icon().Size(16)))
	}
	entries = append(entries, ui.MenuSeparator())
	if msg.Content != "" {
		entries = append(entries, ui.MenuItem("Copy Text", copyText).Leading(lucide.Copy.Icon().Size(16)))
	}
	if m.mayPin(msg.ChannelID) {
		label, pin := "Pin Message", true
		if msg.Pinned {
			label, pin = "Unpin Message", false
		}
		entries = append(entries, ui.MenuItem(label, func(ggui.UI) {
			m.port.Post(func(u ggui.UI) { m.askPin(u, msg, pin) })
		}).Leading(lucide.Pin.Icon().Size(16)))
	}
	entries = append(entries, m.savedEntries(msg)...)
	entries = append(entries,
		ui.MenuItem("Mark Unread", func(u ggui.UI) { m.MarkUnread(u, msg) }).Leading(lucide.MessageCircleDashed.Icon().Size(16)),
		ui.MenuItem("Copy Message Link", func(u ggui.UI) {
			ggui.CurrentClipboard().Write(messageLink(u.Peek(m.Guild), msg.ChannelID, msg.ID))
		}).Leading(lucide.Link.Icon().Size(16)),
	)
	if msg.Author.ID == m.self {
		entries = append(entries, ui.MenuSeparator(), ui.MenuItem("Delete Message", remove).Leading(lucide.Trash.Icon().Size(16)).Destructive())
	}
	return m.withID(entries, "Copy Message ID", msg.ID)
}

// messageLink is the address of a message, as Discord writes it.
func messageLink(guild, channel, message backend.ID) string {
	where := "@me"
	if guild != backend.Home {
		where = guild.String()
	}
	return "https://discord.com/channels/" + where + "/" + channel.String() + "/" + message.String()
}

// MarkUnread makes a message of the shown channel, and what came after
// it, unread again. They stay so until the channel is opened anew.
func (m *Model) MarkUnread(_ ggui.UI, msg backend.Message) {
	m.heldUnread = msg.ChannelID
	m.do("The message was not marked unread", func(ctx context.Context, s backend.Session) error {
		return s.MarkUnread(ctx, msg.ChannelID, msg.ID)
	}, func(u ggui.UI) {
		if m.session != nil && u.Peek(m.Channel) == msg.ChannelID {
			u.Set(m.Fresh, m.session.LastRead(msg.ChannelID))
		}
	})
}

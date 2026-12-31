package app

import (
	"context"
	"image/color"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/abiriadev/ggdiko/internal/markup"
	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/chat"
	"github.com/ironpark/ggui/ui/icons"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

const (
	avatarSize = 40
	// messageInset is where a message's text starts: the avatar and the
	// gap after it.
	messageInset = avatarSize + 16
	// groupWindow is how long after a message the same author's next one
	// still joins it under one header.
	groupWindow = 7 * time.Minute
	// compactStampWidth is the room of a message's time where each is on
	// a line of its own.
	compactStampWidth = 64
	// mentionedBarWidth is how wide the line is down the edge of a message
	// that mentions the account.
	mentionedBarWidth = 2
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
}

// shapeOf says how msg is drawn after prev, the message before it, if any.
func shapeOf(prev *backend.Message, msg backend.Message) rowShape {
	if prev == nil {
		return rowShape{head: true, day: true}
	}
	day := !sameDay(prev.Time, msg.Time)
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
		beginning := beginningRow(m)
		end := widget.EmptyBox().Height(16)
		entries := ggui.Derived(func(r ggui.Read) []chat.MessageEntry {
			msgs := r.Get(m.Messages)
			atStart := r.Get(m.History).AtStart
			contacts := r.Get(m.Contacts)
			shown := r.Get(m.Current)
			read := r.Get(m.Fresh)
			out := make([]chat.MessageEntry, 0, len(msgs)+1)
			if atStart {
				out = append(out, chat.MessageEntry{ID: "beginning", Content: beginning})
			}
			live := make(map[backend.ID]built, len(msgs))
			for i, msg := range msgs {
				var prev *backend.Message
				if i > 0 {
					prev = &msgs[i-1]
				}
				shape := shapeOf(prev, msg)
				shape.hidden = relationIn(contacts, msg.Author.ID) == backend.RelationBlocked
				shape.op = shown.Post && shown.OwnerID.Valid() && msg.Author.ID == shown.OwnerID
				shape.fresh = read.Valid() && msg.ID > read && prev != nil && prev.ID <= read
				row, ok := rows[msg.ID]
				if !ok || !row.msg.Equal(msg) || row.shape != shape {
					row = built{msg, shape, messageRow(m, msg, shape)}
				}
				live[msg.ID] = row
				out = append(out, chat.MessageEntry{ID: msg.ID.String(), Content: row.row})
			}
			rows = live
			// Air between the last message and the composer.
			out = append(out, chat.MessageEntry{ID: "end", Content: end})
			return out
		})

		// atEnd is whether the end was in view at the last paint.
		atEnd := true
		scroller := chat.MessageScroller(entries).Name("Messages").Gap(0).AutoScroll(true).StartButton(false).
			// As tall as its room, rather than the 320 it is by default.
			Height(ggui.Unbounded).
			OnVisibility(func(v chat.TranscriptVisibility) {
				atEnd = !v.CanScrollEnd
				// Reaching the first loaded message asks for the ones
				// before it. This runs while painting: the request waits
				// for the frame to end.
				if !v.CanScrollStart && len(v.VisibleMessageIDs) > 0 {
					port.Post(m.LoadOlder)
				}
			})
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
		return widget.Stack(scroller).Expand().Over(historyStatus(m)).Over(widget.Align(freshBar(m)).Top(), ggui.EdgeInsets{Left: 8, Right: 8})
	})
}

// freshBarFrom is how many new messages it takes for the bar over the
// list: fewer are in view with the line they begin under.
const freshBarFrom = 8

// freshBar says how much of the shown channel is new, over its messages,
// when it is more than is in view. It goes to where the new begins, and
// has the way to be done with it.
func freshBar(m *Model) ggui.Widget {
	type news struct {
		first backend.ID
		count int
		more  bool
		since time.Time
	}
	src := ggui.Derived(func(r ggui.Read) news {
		read := r.Get(m.Fresh)
		if !read.Valid() {
			return news{}
		}
		msgs := r.Get(m.Messages)
		i := slices.IndexFunc(msgs, func(msg backend.Message) bool { return msg.ID > read })
		if i < 0 || len(msgs)-i < freshBarFrom {
			return news{}
		}
		// With nothing older loaded, there may be more that is new.
		return news{msgs[i].ID, len(msgs) - i, i == 0 && !r.Get(m.History).AtStart, msgs[i].Time}
	})
	return ggui.View(src, func(n news) ggui.Widget {
		if n.count == 0 {
			return ggui.Empty()
		}
		count := strconv.Itoa(n.count)
		if n.more {
			count += "+"
		}
		text := count + " new messages since " + m.stamp(n.since)
		return widget.Box(widget.Row(
			widget.Expanded(ui.ButtonWith(widget.Text(text).Size(13).Weight(ggui.WeightMedium).Color(color.White).NoWrap().Ellipsis(),
				func(u ggui.UI) { m.JumpTo(u, n.first) }).Variant(freshButton).Start().Size(ui.ButtonSmall).Name("Go to the new messages")),
			ui.ButtonWith(widget.Row(
				widget.Text("Mark As Read").Size(13).Weight(ggui.WeightSemibold).Color(color.White).NoWrap(),
				lucide.CheckCheck.Icon().Size(14).Color(color.White),
			).Gap(6).Align(widget.AlignCenter), func(u ggui.UI) {
				u.Set(m.Fresh, 0)
				m.markRead(u)
			}).Variant(freshButton).Size(ui.ButtonSmall).Name("Mark As Read"),
		).Gap(8).Align(widget.AlignCenter)).Pad(2, 4).Radius(8).Fill(blurple)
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
	text := "#" + name
	if !from.Time.IsZero() {
		text += " \u2022 " + m.stamp(from.Time)
	}
	return widget.Row(ui.ButtonWith(widget.Row(
		widget.Box(widget.Text(text).Size(12).Color(theme.MutedFg).NoWrap().Ellipsis()).MaxWidth(360),
		lucide.ChevronRight.Icon().Size(12).Color(theme.MutedFg),
	).Gap(2).Align(widget.AlignCenter), func(u ggui.UI) {
		if from.GuildID.Valid() && u.Peek(m.Guild) != from.GuildID {
			m.SelectGuild(u, from.GuildID)
			m.port.Post(func(u ggui.UI) { m.OpenMessage(u, backend.Message{ID: from.MessageID, ChannelID: from.ChannelID}) })
			return
		}
		m.OpenMessage(u, backend.Message{ID: from.MessageID, ChannelID: from.ChannelID})
	}).Ghost().Pad(0).Name("Go to the forwarded message"))
}

// beginningRow is what stands above a channel's first message.
func beginningRow(m *Model) ggui.Widget {
	post := ggui.Map(m.Current, func(c backend.Channel) bool { return c.Post })
	return ggui.If(post, func() ggui.Widget {
		// A post begins with its title, large, as Discord's does.
		return widget.Padding(widget.Column(
			widget.Box(widget.Center(lucide.MessageCircle.Icon().Size(28).Color(strongColor))).Size(52, 52).Radius(26).Fill(theme.Secondary),
			widget.TextOf(ggui.Map(m.Current, func(c backend.Channel) string { return c.Name })).Size(28).Weight(ggui.WeightBold).Color(strongColor),
		).Gap(12), 24, 16, 12, 16)
	}).Else(func() ggui.Widget { return channelBeginning(m) })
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
	return widget.Padding(widget.Column(
		picture(who.AvatarURL, who.Name, 80, 40),
		widget.Text(who.Name).Size(32).Weight(ggui.WeightBold).Color(strongColor),
		widget.Text(who.Username).Size(24).Weight(ggui.WeightMedium).Color(strongColor),
		widget.EmptyBox().Height(4),
		widget.RichText(
			widget.Span("This is the beginning of your direct message history with "),
			widget.Span(who.Name).Weight(ggui.WeightSemibold),
			widget.Span("."),
		).Size(16),
		buttons,
	).Gap(8), 24, 16, 12, 16)
}

func channelBeginning(m *Model) ggui.Widget {
	peer := ggui.Map(m.Current, func(c backend.Channel) backend.User {
		if c.Kind != backend.KindDM {
			return backend.User{}
		}
		return c.Peer
	})
	return ggui.View(peer, func(who backend.User) ggui.Widget {
		if who.ID.Valid() {
			return dmBeginning(m, who)
		}
		return otherBeginning(m)
	})
}

func otherBeginning(m *Model) ggui.Widget {
	title := ggui.Map(m.Current, func(c backend.Channel) string {
		switch c.Kind {
		case backend.KindDM, backend.KindGroupDM, backend.KindThread:
			return c.Name
		}
		return "Welcome to #" + c.Name
	})
	note := ggui.Map(m.Current, func(c backend.Channel) string {
		switch c.Kind {
		case backend.KindDM:
			return "This is the start of your conversation with " + c.Name + "."
		case backend.KindGroupDM:
			return "This is the start of the group."
		case backend.KindThread:
			return "This is the start of the thread."
		}
		return "This is the start of the channel."
	})
	return widget.Padding(widget.Column(
		ui.TitleOf(title),
		ui.CaptionOf(note),
	).Gap(4), 24, 16, 8, 16)
}

// historyStatus floats over the top of the list while a page of history
// is on its way, or says why it did not come.
func historyStatus(m *Model) ggui.Widget {
	return ggui.View(m.History, func(h History) ggui.Widget {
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

// messageRow draws one message: under its author's name and picture when
// it starts a run, under the one before it otherwise.
func messageRow(m *Model, msg backend.Message, shape rowShape) ggui.Widget {
	if msg.PollResult.Question != "" {
		return withDay(msg, shape, pollResultRow(m, msg))
	}
	if msg.System != "" {
		return withDay(msg, shape, systemRow(m, msg))
	}
	if shape.hidden {
		return withDay(msg, shape, hiddenRow(func() ggui.Widget { return messageRow(m, msg, rowShape{head: true}) }))
	}
	body := messageText(m, messageBody(m, msg))
	if extras := messageExtras(m, msg); len(extras) > 0 {
		parts := extras
		if msg.Content != "" && !justItsPicture(msg) || !msg.Edited.IsZero() {
			parts = append([]ggui.Widget{body}, extras...)
		}
		body = widget.Column(parts...).Gap(6).Stretch()
	}
	if msg.Forwarded {
		// What is passed on stands behind a bar, under a word that says so.
		body = widget.Row(
			widget.EmptyBox().Width(4).Radius(2).Fill(theme.Border),
			widget.Expanded(widget.Column(
				widget.Row(
					lucide.Forward.Icon().Size(14).Color(theme.MutedFg),
					widget.Text("Forwarded").Size(13).Italic().Color(theme.MutedFg).NoWrap(),
				).Gap(4).Align(widget.AlignCenter),
				body,
				forwardOrigin(m, msg.Origin),
			).Gap(4).Stretch()),
		).Gap(12).Stretch()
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
		parts := []ggui.Widget{
			// The time is smaller than the words: it is let down to their line.
			widget.Padding(widget.Box(widget.Align(ui.Caption(msg.Time.Local().Format(m.shape.clock())).NoWrap()).Right()).Width(compactStampWidth), 3, 0, 0, 0),
		}
		if m.shape.CompactAvatars {
			parts = append(parts, widget.Padding(opensProfile(m, msg.Author, picture(msg.Author.AvatarURL, msg.Author.Name, 16, 8)), 3, 0, 0, 0))
		}
		parts = append(parts,
			opensProfile(m, msg.Author, nameLabel(msg.Author, m.shape.FontSize, ggui.WeightMedium, false, false)),
			roleIcon(msg.Author),
			authorTag(m, msg.Author),
			opTag(shape),
			widget.Expanded(body),
		)
		row = widget.Padding(messageText(m, widget.Row(parts...).Gap(8).Align(widget.AlignStart)), 1, 24, 1, left-8)
		if msg.Reply.ID.Valid() {
			row = widget.Column(replyPreview(m, msg.Reply, left+compactStampWidth-avatarSize/2), row).Stretch()
		} else if msg.Used.Command != "" {
			row = widget.Column(usedLine(msg.Used), row).Stretch()
		}
	} else if shape.head {
		header := widget.Row(
			// A long name gives way to the time after it.
			widget.Flexible(opensProfile(m, msg.Author, nameLabel(msg.Author, m.shape.FontSize, ggui.WeightMedium, true, false))),
			roleIcon(msg.Author),
			authorTag(m, msg.Author),
			opTag(shape),
			// The time is smaller than the name: it is let down to its line.
			widget.Padding(ui.Caption(m.stamp(msg.Time)).NoWrap(), 2, 0, 0, 0),
		).Gap(8).Align(widget.AlignCenter)
		row = widget.Padding(widget.Row(
			widget.Padding(opensProfile(m, msg.Author, face(msg.Author, avatarSize)), 2, 0, 0, 0),
			widget.Expanded(widget.Column(header, body).Stretch()),
		).Gap(inset-avatarSize).Align(widget.AlignStart), 2, 24, 2, left)
		if msg.Reply.ID.Valid() {
			row = widget.Column(replyPreview(m, msg.Reply, left), row).Stretch()
		} else if msg.Used.Command != "" {
			row = widget.Column(usedLine(msg.Used), row).Stretch()
		}
	} else {
		row = widget.Row(widget.Expanded(widget.Padding(body, 2, 24, 2, left+inset)))
	}
	if msg.MentionsMe {
		row = widget.Row(widget.EmptyBox().Width(mentionedBarWidth).Fill(mentionedBar), widget.Expanded(row)).Stretch()
	}
	hover := ggui.State(false)
	row = widget.Box(row).BindFill(rowFill(m, msg, hover))
	row = widget.Within(row).OnHover(func(over bool) { ggui.RunAction(ggui.SetTo(hover, over)) })
	if !msg.Private {
		// Discord knows nothing of a private message to act on.
		row = withActions(m, msg, row)
	}
	if shape.head && m.shape.GroupGap > 0 {
		// A run stands off from the one before it.
		row = widget.Padding(row, m.shape.GroupGap, 0, 0, 0)
	}
	return withDay(msg, shape, row)
}

// withDay puts the day's rule over the first row of a day.
func withDay(msg backend.Message, shape rowShape, row ggui.Widget) ggui.Widget {
	if shape.fresh {
		// What is new begins under a red line, which has the date too when
		// a day begins there.
		line := func() ggui.Widget { return widget.Expanded(widget.EmptyBox().Height(1).Fill(theme.Destructive)) }
		parts := []ggui.Widget{line()}
		if shape.day {
			parts = append(parts, widget.Text(msg.Time.Local().Format("January 2, 2006")).Size(12).Weight(ggui.WeightSemibold).Color(theme.Destructive).NoWrap(), line())
		}
		parts = append(parts, widget.Box(widget.Text("NEW").Size(10).Weight(ggui.WeightBold).Color(color.White).NoWrap()).Pad(1, 4).Radius(4).Fill(theme.Destructive))
		top := float64(8)
		if shape.day {
			top = 24
		}
		return widget.Column(widget.Padding(widget.Row(parts...).Gap(4).Align(widget.AlignCenter), top, 16, 8, 16), row).Stretch()
	}
	if !shape.day {
		return row
	}
	rule := chat.Marker(widget.Text(msg.Time.Local().Format("January 2, 2006")).Size(12).Weight(ggui.WeightSemibold).Color(theme.MutedFg)).Separator()
	return widget.Column(widget.Padding(rule, 24, 16, 8, 16), row).Stretch()
}

// systemRow draws Discord's notice about the channel: a mark where the
// picture would be, and the sentence.
func systemRow(m *Model, msg backend.Message) ggui.Widget {
	if msg.Thread.ID.Valid() {
		return threadStartRow(m, msg)
	}
	mark := widget.Box(widget.Center(lucide.ArrowRight.Icon().Size(16).Color(theme.MutedFg))).Width(avatarSize)
	return widget.Padding(widget.Row(
		mark,
		widget.Expanded(widget.Wrap(
			widget.Text(msg.System).Size(14).Color(theme.MutedFg),
			ui.Caption(m.stamp(msg.Time)).NoWrap(),
		).Gap(8)),
	).Gap(messageInset-avatarSize).Align(widget.AlignCenter), 8, 16, 2, 16)
}

// threadStartRow is the notice of a thread that was started, as Discord
// words it: who started it, its name, which opens it, and the way to
// all the threads of the channel.
func threadStartRow(m *Model, msg backend.Message) ggui.Widget {
	strong := func(text, name string, act ggui.Action) widget.TextSpan {
		return widget.Span(text).Weight(ggui.WeightMedium).Color(strongColor).Name(name).OnTap(func() { ggui.RunAction(act) })
	}
	who := widget.Span(msg.Author.Name).Weight(ggui.WeightMedium).Color(nameInk(msg.Author))
	plain := func(text string) widget.TextSpan { return widget.Span(text).Color(theme.MutedFg) }
	line := widget.RichText(
		who, plain(" started a thread: "),
		strong(msg.Thread.Name, "Open thread "+msg.Thread.Name, func(u ggui.UI) { m.OpenThread(u, msg.Thread.ID) }),
		plain(". See all "), strong("threads", "See all threads", ggui.SetTo(m.ThreadsOpen, true)), plain(". "),
		widget.Span(m.stamp(msg.Time)).Size(12).Weight(ggui.WeightMedium).Color(theme.MutedFg),
	).Size(textSize).LineHeight(1.375)
	mark := widget.Box(widget.Center(widget.SVGFrom(art("thread")).Size(18, 18).Color(theme.MutedFg))).Width(avatarSize)
	return widget.Padding(widget.Row(
		mark, widget.Expanded(line),
	).Gap(messageInset-avatarSize).Align(widget.AlignCenter), 8, 16, 2, 16)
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
		parts = append(parts, widget.AsyncImage(u.TagBadge).Loader(loadImage).Size(12, 12).Fit(ggui.FitContain).
			Placeholder(widget.EmptyBox().Size(12, 12)).Alt("tag badge"))
	}
	parts = append(parts, widget.Text(u.Tag).Size(11).Weight(ggui.WeightSemibold).Color(strongColor).NoWrap())
	chip := widget.Box(widget.Row(parts...).Gap(3).Align(widget.AlignCenter)).Pad(1, 4).Radius(4).Fill(theme.Secondary).Border(1, theme.Border)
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
	return widget.Box(
		widget.Text("APP").Size(11).Weight(ggui.WeightSemibold).Color(badgeText).NoWrap(),
	).Pad(1, 5).Radius(4).Fill(blurple)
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
	const size = 16
	switch {
	case u.RoleIcon == "":
		return ggui.Empty()
	case strings.HasPrefix(u.RoleIcon, "https://"):
		return widget.AsyncImage(u.RoleIcon).Loader(loadImage).Size(size, size).Fit(ggui.FitContain).
			Placeholder(widget.EmptyBox().Size(size, size)).Alt("role icon")
	}
	return widget.Text(u.RoleIcon).Size(14).NoWrap()
}

// opTag marks the one who wrote the post, as Discord does.
func opTag(shape rowShape) ggui.Widget {
	if !shape.op {
		return ggui.Empty()
	}
	return widget.Box(
		widget.Text("OP").Size(11).Weight(ggui.WeightSemibold).Color(reactedColor).NoWrap(),
	).Pad(1, 5).Radius(4).Fill(mentionFill)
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
	spine := widget.Padding(widget.SVGFrom(art("reply-spine")).Size(33, 13).Color(replySpine), 9, 4, 0, left+avatarSize/2-1)
	var parts []ggui.Widget
	if r.Gone {
		parts = []ggui.Widget{
			widget.Box(widget.Center(lucide.Reply.Icon().Size(10).Color(subtleColor))).Size(16, 16).Radius(8).Fill(theme.Secondary),
			widget.Padding(widget.Text("Original message was deleted").Size(size).Italic().Color(subtleColor).NoWrap(), 0, 0, 0, 4),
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
		said := widget.Text(text).Size(size).Color(subtleColor).NoWrap().Ellipsis()
		if placeholder {
			said = said.Italic()
		}
		parts = []ggui.Widget{
			picture(r.Author.AvatarURL, r.Author.Name, 16, 8),
			widget.Padding(widget.Opacity(widget.Text(name).Size(size).Weight(ggui.WeightMedium).Color(nameInk(r.Author)).NoWrap(), 0.64), 0, 4, 0, 4),
			widget.Flexible(said),
		}
		if mark != nil {
			parts = append(parts, widget.Padding(widget.Box(widget.Center(mark)).Size(20, 20), 0, 0, 0, 4))
		}
	}
	var line ggui.Widget = widget.Box(widget.Row(parts...).Align(widget.AlignCenter)).Height(20)
	if !r.Gone {
		line = widget.Pointer(line).Cursor(ggui.CursorShapePointer).OnTap(func(u ggui.UI) { m.JumpTo(u, r.ID) })
	}
	return widget.Row(spine, widget.Expanded(widget.Padding(line, 2, 24, 2, 0))).Align(widget.AlignStart)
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
		button := func(name string, icon *icons.Widget, action ggui.Action) ggui.Widget {
			return ui.Tooltip(ui.ButtonWith(icon.Size(16), action).Ghost().Size(ui.ButtonIconSmall).Name(name), name)
		}
		var buttons []ggui.Widget
		for _, name := range quickReactions[:3] {
			emoji := backend.Emoji{Name: name}
			buttons = append(buttons, ui.Tooltip(
				ui.ButtonWith(widget.Text(name).Size(15), func(u ggui.UI) { m.ToggleReaction(u, msg, emoji) }).
					Ghost().Size(ui.ButtonIconSmall).Name("React "+name),
				"React "+name,
			))
		}
		buttons = append(buttons,
			ui.Tooltip(pickerButton(m, lucide.FaceSlightlySmilingPlus.Icon().Size(16), "Add Reaction", picking, tabEmoji, picks{emoji: func(u ggui.UI, e backend.Emoji) {
				m.ToggleReaction(u, msg, e)
			}}).Side(widget.PopupBottom), "Add Reaction"),
			button("Reply", lucide.Reply.Icon(), reply),
		)
		if msg.Author.ID == m.self {
			buttons = append(buttons, button("Edit", lucide.Pencil.Icon(), edit))
		}
		// The rest is in the menu, as under the other button.
		more := ui.MenuWith(lucide.Ellipsis.Icon().Size(16), messageEntries(m, msg)...).Name("More")
		more.Trigger().Ghost().Size(ui.ButtonIconSmall)
		more.Popup().OnClose(func() { ggui.RunAction(ggui.SetTo(picking, false)) })
		buttons = append(buttons, ui.Tooltip(widget.Within(more).OnDown(func(ggui.PointerEvent) {
			ggui.RunAction(ggui.SetTo(picking, true))
		}), "More"))
		return widget.Box(widget.Row(buttons...).Gap(2)).Pad(2).Radius(8).Fill(theme.Popover).Border(1, theme.Border)
	})
	hovered := widget.Within(
		widget.Stack(row).Over(widget.Align(bar).Right().Top(), ggui.EdgeInsets{Top: -12, Right: 16}),
	).OnHover(func(over bool) { ggui.RunAction(ggui.SetTo(hover, over)) })

	return ui.ContextMenuFunc(hovered, func() []ui.MenuEntry { return messageEntries(m, msg) })
}

// messageEntries are what a message's menu offers.
func messageEntries(m *Model, msg backend.Message) []ui.MenuEntry {
	reply := func(u ggui.UI) { m.StartReply(u, msg) }
	edit := func(u ggui.UI) { m.StartEdit(u, msg) }
	remove := func(u ggui.UI) {
		u.Present(ui.AlertDialog("Delete message?", "This cannot be undone.").
			Confirm("Delete", func(u ggui.UI) { m.DeleteMessage(u, msg) }).Destructive())
	}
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
	// Anyone may pin in a direct message. In a server it takes a
	// permission the client does not work out yet.
	if kind == backend.KindDM || kind == backend.KindGroupDM {
		label, pin := "Pin Message", true
		if msg.Pinned {
			label, pin = "Unpin Message", false
		}
		entries = append(entries, ui.MenuItem(label, func(u ggui.UI) { m.PinMessage(u, msg, pin) }).Leading(lucide.Pin.Icon().Size(16)))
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
	entries = append(entries, ui.MenuSeparator(),
		ui.MenuItem("Copy Message ID", func(ggui.UI) { ggui.CurrentClipboard().Write(msg.ID.String()) }).Leading(lucide.IdCard.Icon().Size(16)))
	return entries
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

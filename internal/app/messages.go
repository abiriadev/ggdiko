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
	"github.com/abiriadev/ggdiko/internal/markup"
)

const (
	avatarSize = 40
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
	// hidden is why a message is not shown unless asked for, being of a
	// blocked or an ignored account, run whether those next to one another
	// are, and runs how many they are, for the first of them.
	hidden unheard
	run    *ggui.StateValue[bool]
	runs   int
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
		// Notices stand close together, whomever they are about, but for
		// those of a thread, which have its card under them.
		return rowShape{head: day || prev.System == "" || msg.Notice == backend.NoticeThread, day: day}
	}
	// An answer shows what it answers, and so begins a run of its own, as
	// does a message with a thread, one only the account sees next to one
	// for all, and one sent without a notification after one with. What a
	// thread or a post was begun with stands alone.
	head := day || prev.System != "" || prev.Author.ID != msg.Author.ID || prev.Author.Name != msg.Author.Name && msg.Author.Bot ||
		msg.Time.Sub(prev.Time) > groupWindow || msg.Reply.ID.Valid() || msg.Used.Command != "" || msg.Thread.ID.Valid() ||
		msg.Private != prev.Private || msg.Silent() && !prev.Silent() || prev.Starter || prev.ID == prev.ChannelID && prev.ID.Valid()
	return rowShape{head: head, day: day}
}

func sameDay(a, b time.Time) bool {
	ay, am, ad := a.Local().Date()
	by, bm, bd := b.Local().Date()
	return ay == by && am == bm && ad == bd
}

// messageList is the shown channel's messages. It is built again for each
// channel, which opens where what is new in it begins, where it was left,
// or at its latest message.
func messageList(m *Model) ggui.Widget {
	return ggui.Remount(m.Channel, func(b ggui.Build, channel backend.ID) ggui.Widget {
		port := b.Port()
		clear(m.pickers)
		m.flash = newFlash()
		b.OnCleanup(m.hush)
		b.OnCleanup(m.endFilms)

		// A row is built once and kept while its message and its shape
		// stay the same, so a new message costs one row, not the list.
		type built struct {
			msg     backend.Message
			shape   rowShape
			row     *tallRow
			dispose ggui.Cleanup
		}
		// What a row mounts lives as long as the row. The entries below are
		// made again at each change, which would end what was mounted in
		// them, with the rows that stay.
		scope := ggui.CurrentScope()
		// Each is a component: ggui keeps the nodes drawn by hand with the
		// component around them, which would be the whole list. So a row is
		// built only as it is first laid out.
		mount := func(build func() ggui.Widget) (*tallRow, ggui.Cleanup) {
			row, dispose := scope.Mount(func() ggui.Widget {
				return ggui.Component(func(ggui.Build) ggui.Widget { return build() })
			})
			return tall(row), dispose
		}
		rows := map[backend.ID]built{}
		// runs are whether messages of those not heard are shown, by the
		// first of each run.
		runs := map[backend.ID]*ggui.StateValue[bool]{}
		// order is the place of each message among those shown.
		order := map[string]int{}
		// firstNew is the place of the first that is new, or -1.
		// The beginning is built again with the list when what it tells of
		// the channel changes: the list measures only what is new in it.
		var opened opening
		var first, older *tallRow
		var endFirst ggui.Cleanup
		end := tall(widget.EmptyBox().Height(24))
		// listed are the rows as they stand in the list.
		var listed []*tallRow
		entries := ggui.Derived(func(r ggui.Read) []chat.MessageEntry {
			msgs := r.Get(m.Messages)
			atStart := r.Get(m.History).AtStart
			contacts := r.Get(m.Contacts)
			shown := r.Get(m.Current)
			read := r.Get(m.Fresh)
			r.Get(m.InvitesSeen)
			out := make([]chat.MessageEntry, 0, len(msgs)+1)
			if atStart {
				now := openingOf(shown, msgs)
				now.home = m.welcomeTo(r, shown, msgs)
				now.alone = m.seesAlone(shown)
				if first == nil || now != opened {
					if endFirst != nil {
						endFirst()
					}
					opened = now
					first, endFirst = mount(func() ggui.Widget { return beginningRow(m, now) })
				}
				out = append(out, chat.MessageEntry{ID: "beginning", Content: first})
			} else if len(msgs) > 0 {
				if older == nil {
					older, _ = mount(func() ggui.Widget { return olderSkeleton(m, msgs[0].ChannelID) })
				}
				out = append(out, chat.MessageEntry{ID: olderID, Content: older})
			}
			clear(listed) // those let go of are not to be held here
			listed = listed[:0]
			if atStart {
				listed = append(listed, first)
			} else if len(msgs) > 0 {
				listed = append(listed, older)
			}
			live := make(map[backend.ID]built, len(msgs))
			clear(order)
			why := func(msg backend.Message) unheard {
				if msg.System != "" || msg.PollResult.Question != "" {
					return heard
				}
				return unheardIn(contacts, msg.Author.ID)
			}
			var begins backend.ID
			for i, msg := range msgs {
				var prev *backend.Message
				if i > 0 {
					prev = &msgs[i-1]
				}
				shape := shapeOf(prev, msg)
				if shape.hidden = why(msg); shape.hidden != heard {
					if prev == nil || shape.day || why(*prev) != shape.hidden {
						begins = msg.ID
						shape.runs = 1
						for j := i + 1; j < len(msgs) && why(msgs[j]) == shape.hidden && sameDay(msgs[j-1].Time, msgs[j].Time); j++ {
							shape.runs++
						}
					}
					if runs[begins] == nil {
						runs[begins] = ggui.State(false)
					}
					shape.run = runs[begins]
				}
				shape.invites = m.invitesKnown(msg.Content)
				shape.op = shown.Post && shown.OwnerID.Valid() && msg.Author.ID == shown.OwnerID
				shape.fresh = read.Valid() && msg.ID > read && prev != nil && prev.ID <= read
				row, ok := rows[msg.ID]
				if !ok || !row.msg.Equal(msg) || row.shape != shape {
					row = built{msg: msg, shape: shape}
					row.row, row.dispose = mount(func() ggui.Widget { return messageRow(m, msg, shape) })
				}
				live[msg.ID] = row
				id := msg.ID.String()
				order[id] = i
				out = append(out, chat.MessageEntry{ID: id, Content: row.row})
				listed = append(listed, row.row)
			}
			for id, row := range rows {
				if live[id].row != row.row {
					row.dispose()
				}
			}
			rows = live
			// Air between the last message and the composer.
			out = append(out, chat.MessageEntry{ID: endID, Content: end})
			listed = append(listed, end)
			return out
		})

		// atEnd is whether the end was in view at the last paint, and far
		// whether it was of older messages.
		atEnd := true
		far, wasFar := ggui.State(false), false
		// back is the message that told of the one jumped to, and jumped
		// whether the last jump went to what was not loaded yet.
		back, jumped := ggui.State(backend.ID(0)), false
		// told is whether the model knows where the view stands, and placed
		// whether the view was brought to where the channel opens.
		told, placed := false, false
		var scroller *chat.MessageScrollerWidget
		var oldest backend.ID
		scroller = chat.MessageScroller(entries).Name("Messages").Gap(0).AutoScroll(true).StartButton(false).EndButton(false).
			// As tall as its room, rather than the 320 it is by default.
			Height(ggui.Unbounded).
			OnVisibility(func(v chat.TranscriptVisibility) {
				if was := atEnd; was == v.CanScrollEnd || !told && placed {
					atEnd, told = !v.CanScrollEnd, true
					port.Post(func(u ggui.UI) {
						m.behind = !atEnd
						m.markRead(u)
						m.trim(u, channel)
					})
				}
				if len(m.films) > 0 {
					inView := slices.Clone(v.VisibleMessageIDs)
					port.Post(func(u ggui.UI) { m.restFilms(u, order, inView) })
				}
				if now := isFar(order, v, wasFar, jumped); now != wasFar {
					wasFar = now
					if !now {
						jumped = false
					}
					port.Post(func(u ggui.UI) {
						u.Set(far, now)
						if !now {
							u.Set(back, 0)
						}
					})
				}
				// Getting near the first loaded message asks for the ones
				// before it. This runs while painting: the request waits
				// for the frame to end. With no message there yet, only
				// air, the first page may arrive by then, and a second one
				// would be asked for that nobody scrolled to.
				near := scroller.Position() < olderHeight+olderAhead
				if seen := v.VisibleMessageIDs; len(order) > 0 && len(seen) > 0 && (near || seen[0] == olderID) {
					from := oldest
					port.Post(func(u ggui.UI) {
						// Some may have come by then, which the view has yet
						// to make room for. After a failure they are asked for
						// by hand.
						if msgs := u.Peek(m.Messages); len(msgs) > 0 && msgs[0].ID == from && u.Peek(m.History).Err == "" {
							m.LoadOlder(u)
						}
					})
				}
			})
		b.OnCleanup(func() {
			if at := scroller.Save(); atEnd || m.places == nil {
				delete(m.places, channel)
			} else if _, ok := order[at.MessageID]; ok {
				m.places[channel] = at
			}
		})
		m.toPresent = scroller.ScrollToEnd
		m.transcript = scroller
		// The scroller stops following the end at any click or key in it. In
		// a chat whoever is at the end stays there, and what
		// they send is shown wherever they are.
		var last backend.ID
		b.Watch(m.Messages, func(u ggui.UI, msgs []backend.Message) ggui.Cleanup {
			if len(msgs) == 0 {
				return nil
			}
			if !placed {
				placed = true
				if at, ok := m.opensAt(u, msgs); ok {
					scroller.Restore(at)
					atEnd = false
				}
			}
			// Older messages take the room of what stood in for them: what
			// is in view stays in view.
			if at := scroller.Save(); oldest.Valid() && msgs[0].ID < oldest && at.MessageID == olderID {
				scroller.Restore(chat.TranscriptPosition{MessageID: oldest.String(), Offset: at.Offset - olderHeight})
			}
			oldest = msgs[0].ID
			newest := msgs[len(msgs)-1]
			if last.Valid() && newest.ID > last && (atEnd || newest.Author.ID == m.self) {
				scroller.ScrollToEnd()
			} else if newest.ID == last && atEnd {
				// One that is changed may grow: the end stays in view.
				scroller.Restore(chat.TranscriptPosition{MessageID: endID, Following: true})
			}
			last = newest.ID
			return nil
		})
		b.Watch(m.Jumped, func(u ggui.UI, to jump) ggui.Cleanup {
			if to.ID.Valid() {
				placed = true
				jumped = jumped || to.Back
				if u.Set(back, 0); to.Back {
					u.Set(back, to.From)
				}
				scroller.ScrollToMessage(to.ID.String(), chat.ScrollAlignCenter)
			}
			return nil
		})
		skeleton := ggui.View(firstLoading(m), func(channel backend.ID) ggui.Widget {
			if !channel.Valid() {
				return ggui.Empty()
			}
			return messageSkeleton(m, channel, "Loading messages")
		})
		// A drag selects through the messages it reaches, as on a page.
		return widget.Stack(wideBar(grounded(widget.SelectionArea(scroller), func() []*tallRow { return listed }))).Expand().Over(skeleton, ggui.EdgeInsets{}).Over(historyStatus(m)).Over(widget.Align(typingBar(m)).Bottom()).
			Over(widget.Align(messageKeys(m)).Bottom().Left()).
			Over(widget.Align(freshBar(m)).Top(), ggui.EdgeInsets{Left: 8, Right: 16}).
			Over(widget.Align(ggui.If(far, func() ggui.Widget { return olderBar(m, back, scroller.ScrollToEnd) })).Bottom(), ggui.EdgeInsets{Bottom: 28}).
			Over(widget.Align(offersView(m.Offers)).Bottom(), ggui.EdgeInsets{Top: 8, Left: 8, Right: 8, Bottom: 8})
	})
}

// How many messages below the view make it one of older messages: what
// Discord no longer keeps loaded when it is scrolled there, what it loads at
// once on the way back, and what it has loaded below one jumped to.
const (
	farFrom   = 100
	farUntil  = 50
	farJumped = 15
)

// isFar reports whether v is a view of older messages, given the place of
// each message in the list, whether it was one before, and whether what is in
// view was jumped to.
func isFar(order map[string]int, v chat.TranscriptVisibility, was, jumped bool) bool {
	if !v.CanScrollEnd || len(v.VisibleMessageIDs) == 0 {
		return false
	}
	last := v.VisibleMessageIDs[len(v.VisibleMessageIDs)-1]
	i, ok := order[last]
	if last == olderID {
		i, ok = 0, true
	}
	least := farFrom
	switch {
	case jumped:
		least = farJumped
	case was:
		least = farUntil
	}
	return ok && len(order)-1-i >= least
}

// olderBar floats over old messages and goes to the latest, or to the
// message back that told of the one in view.
func olderBar(m *Model, back ggui.Source[backend.ID], present func()) ggui.Widget {
	return ggui.View(back, func(from backend.ID) ggui.Widget {
		text, label, leave := "You're Viewing Older Messages", "Jump To Present", func(ggui.UI) { present() }
		if from.Valid() {
			text, label, leave = "You Are Viewing a Reply.", "Jump To Original Message", func(u ggui.UI) { m.JumpTo(u, from) }
		}
		bar := widget.Box(widget.Row(
			widget.Text(text).Size(14).LineHeight(18.0/14).Weight(ggui.WeightMedium).NoWrap(),
			ui.Button(label, leave).Radius(8).Name(label),
		).Gap(12).Align(widget.AlignCenter)).Pad(8, 12, 8, 16).Radius(16).Fill(overlayFill).Border(1, codeLine).
			Shadow(ggui.ShadowStyle{Offset: ggui.Pt(0, 4), Blur: 8, Color: color.NRGBA{0, 0, 0, 0x29}})
		return widget.Pointer(bar).Cursor(ggui.CursorShapePointer).OnTap(leave)
	})
}

// newBarRoom is how far under the top of the view the red line is when a
// channel opens there.
const newBarRoom = 32

// opensAt is where the list of a channel that was just opened stands, if
// that is not its end: where what is new begins, or where it was left.
func (m *Model) opensAt(u ggui.UI, msgs []backend.Message) (chat.TranscriptPosition, bool) {
	if log := m.logs[u.Peek(m.Channel)]; log != nil && log.want.Valid() {
		return chat.TranscriptPosition{}, false // a jump is on its way
	}
	read := u.Peek(m.Fresh)
	if !read.Valid() {
		at, ok := m.places[u.Peek(m.Channel)]
		return at, ok && slices.ContainsFunc(msgs, func(msg backend.Message) bool { return msg.ID.String() == at.MessageID })
	}
	i := slices.IndexFunc(msgs, func(msg backend.Message) bool { return msg.ID > read })
	switch {
	case i < 0:
		return chat.TranscriptPosition{}, false
	case i > 0:
		at := m.freshAt(shapeOf(&msgs[i-1], msgs[i]))
		return chat.TranscriptPosition{MessageID: msgs[i].ID.String(), Offset: at - newBarRoom}, true
	case u.Peek(m.History).AtStart:
		return chat.TranscriptPosition{MessageID: "beginning"}, true
	}
	// More may be new than is loaded: as far up as asks for no more.
	return chat.TranscriptPosition{MessageID: olderID, Offset: olderHeight + olderAhead + 2}, true
}

// freshAt is how far down in the row of the first new message the red line
// is.
func (m *Model) freshAt(shape rowShape) float64 {
	switch {
	case shape.day:
		return 24
	case shape.head:
		return max(m.shape.GroupGap+1, 0) / 2
	}
	return 0
}

// freshBar says how much of the shown channel is new, over its messages,
// until that was read. It goes where the new begins, and has the way to be
// done with it.
func freshBar(m *Model) ggui.Widget {
	type news struct {
		first backend.ID
		count int
		more  bool
		since time.Time
	}
	src := ggui.Derived(func(r ggui.Read) news {
		read := r.Get(m.Fresh)
		if r.Get(m.FreshDone) || !read.Valid() {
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
			widget.Expanded(ui.ButtonWith(widget.Row(widget.Flexible(said(text+" since "+m.since(n.since), ggui.WeightMedium).Ellipsis())),
				func(u ggui.UI) { m.JumpTo(u, n.first) }).Variant(freshButton).Start().Pad(8, 12, 8, 4).Name("Go to the new messages")),
			ui.ButtonWith(widget.Row(
				said("Mark As Read", ggui.WeightSemibold),
				widget.SVGFrom(art("read")).Size(16, 16).Color(color.White),
			).Gap(8).Align(widget.AlignCenter), func(u ggui.UI) {
				// Also of one that was marked unread by hand.
				m.MarkAllRead(u, u.Peek(m.Channel))
			}).Variant(freshButton).Pad(4, 8).Radius(8).Name("Mark As Read"),
		).Align(widget.AlignCenter)).Height(34).Pad(0, 17).Corners(ggui.Corners{BottomLeft: 8, BottomRight: 8}).Fill(blurple)
	})
}

// freshButton is a button on the bar of what is new: of its color.
var freshButton = buttonLook("fresh", func(*theme.Theme) ui.ButtonStyle {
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
				parts = append(parts, serverFace(there.IconURL, there.Name, 16, 4))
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
	private     bool
	name, topic string
	peer        backend.User // the other in a direct message
	starter     string       // who started a thread, once it is known
	// edits and permits are whether the account may change the channel, and
	// who comes into it.
	edits, permits bool
	// alone is whether nobody but the account sees the channel.
	alone bool
	// home is what the channel of a server that is shown first begins with.
	home welcome
}

// openingOf is what the beginning of c tells, given its loaded messages.
func openingOf(c backend.Channel, msgs []backend.Message) opening {
	o := opening{kind: c.Kind, post: c.Post, private: c.Private, name: c.Name, topic: c.Topic, edits: c.CanManage, permits: c.CanPermit}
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
	case o.home.server != "":
		return welcomeRow(m, o.home)
	case o.post:
		// A post begins with its title, large, as Discord's does.
		return beginning(beginningMark(theme.Bg, 64, lucide.MessageCircle.Icon().Size(40).Color(strongColor)), o.name, nil)
	case o.kind == backend.KindThread:
		var note ggui.Widget
		if o.starter != "" {
			note = widget.RichText(widget.Span("Started by "), widget.Span(o.starter).Weight(ggui.WeightSemibold).Color(strongColor)).Size(16).LineHeight(1.25)
			note = widget.Padding(note, 0, 0, 2, 0)
		}
		return beginning(beginningMark(tagFill, 64, glyph("thread", 32).Color(subtleColor)), o.name, note)
	case o.peer.ID.Valid():
		return dmBeginning(m, o.peer)
	case o.kind == backend.KindGroupDM:
		return groupBeginning(m)
	}
	title, note := "Welcome to #"+o.name+"!", "This is the start of the #"+o.name+" channel."
	switch o.kind {
	case backend.KindVoice, backend.KindStage:
		title, note = "Welcome to "+o.name+"!", "This is the start of the "+o.name+" channel."
	case backend.KindDM:
		title, note = o.name, "This is the start of your conversation with "+o.name+"."
	}
	if o.private {
		note = strings.Replace(note, o.name+" channel.", o.name+" **private** channel.", 1)
	}
	if o.topic != "" {
		note += " " + o.topic
	}
	mark := markOf(backend.Channel{Kind: o.kind, Private: o.private}, 42, strongColor)
	if o.kind.Speaks() {
		// What is written in a voice channel is its chat.
		mark = glyph("chat", 42).Color(strongColor)
	}
	parts := []ggui.Widget{markupBlocks(&bodyBuilder{m: m}, note)}
	if more := beginningMore(m, o); more != nil {
		parts = append(parts, more)
	}
	return beginning(beginningMark(answerFill, 68, mark), title, widget.Column(parts...).Stretch())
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
	if who.System {
		return widget.Padding(widget.Column(
			picture(who.AvatarURL, who.Name, 80, 40),
			widget.Padding(startTitle(widget.Text(who.Name)), 8, 0),
			widget.Text("This is an official message from Team Discord. Please be advised that Discord will never ask you for your password or account token.").
				Size(16).LineHeight(1.25),
		), 32, 32, 8, 16)
	}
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
		faces[i] = serverFace(p.Mutual[i].IconURL, p.Mutual[i].Name, 24, 7)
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

// historyStatus floats over the top of the list to say why a page of
// history did not come.
func historyStatus(m *Model) ggui.Widget {
	return ggui.View(m.History, func(h History) ggui.Widget {
		var content ggui.Widget
		switch {
		case h.Err != "":
			content = widget.Row(
				widget.Text(h.Err).Size(13),
				ui.Button("Retry", m.Retry).Outline(),
			).Gap(12)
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
		return m.withDay(msg, shape, noticeBack(m, msg, shape, pollResultRow(m, msg, false)))
	}
	if msg.System != "" {
		return m.withDay(msg, shape, systemRow(m, msg, shape))
	}
	if shape.hidden != heard {
		return m.withDay(msg, shape, unheardRow(m, msg, shape))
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
		extras = append(extras, editedLine(m, msg))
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
			row = widget.Column(replyPreview(m, msg.ID, msg.Reply, left), row).Stretch()
		} else if msg.Used.Command != "" {
			row = widget.Column(usedLine(m, msg, left), row).Stretch()
		}
	} else if shape.head {
		after := func(w ggui.Widget, room float64) ggui.Widget { return widget.Padding(w, 0, 0, 0, room) }
		header := []ggui.Widget{
			opensProfile(m, msg.Author, roleNamed(m, msg.Author, m.shape.FontSize, ggui.WeightMedium, true, nil)),
		}
		if msg.Author.Bot || msg.Author.Tag != "" {
			header = append(header, after(authorTag(m, msg.Author), 4))
		}
		if shape.op {
			header = append(header, after(opTag(shape), 4))
		}
		room := 8.0
		if msg.Author.RoleIcon != "" {
			header, room = append(header, after(livelyRoleIcon(m, msg.Author), 4)), 4
		}
		if msg.Silent() {
			header = append(header, after(ui.Tooltip(lucide.BellOff.Icon().Size(16).Color(stampColor), "This was a @silent message."), 4))
		}
		if msg.Author.NewHere {
			header, room = append(header, after(newHere(m, msg.Author), 4)), 4
		}
		// The time is smaller than the name: it is let down to its line.
		header = append(header, widget.Padding(m.dated(m.stampText(m.stamp(msg.Time), 12), msg.Time), 2, 0, 0, room))
		// Where there is no room for the time it goes under the name.
		named := widget.Box(widget.Wrap(header...).Align(widget.AlignCenter)).MinHeight(m.shape.FontSize * lineSpace)
		row = widget.Padding(widget.Row(
			widget.Padding(opensProfile(m, msg.Author, livingFace(msg.Author, avatarSize, hover)), 2, 0, 0, 0),
			widget.Expanded(widget.Column(named, body).Stretch()),
		).Gap(inset-avatarSize).Align(widget.AlignStart), 2, 24, 2, left)
		if msg.Reply.ID.Valid() {
			row = widget.Column(replyPreview(m, msg.ID, msg.Reply, left), row).Stretch()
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
			return widget.Align(widget.Box(widget.Align(m.dated(m.stampText(msg.Time.Local().Format(m.shape.clock()), 11).LineHeight(2), msg.Time)).Right()).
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
			return widget.Align(widget.Box(widget.Align(m.dated(m.stampText(msg.Time.Local().Format(m.shape.clock()), 11).LineHeight(2), msg.Time)).Right()).Width(left + avatarSize)).Left().Top()
		}), ggui.EdgeInsets{Top: 2})
	}
	if msg.MentionsMe {
		row = widget.Row(widget.EmptyBox().Width(mentionedBarWidth).Fill(mentionedBar), widget.Expanded(row)).Stretch()
	}
	row = widget.Box(row).Corners(ggui.Corners{TopRight: 4, BottomRight: 4}).BindFill(rowFill(m, msg, hover))
	row = flashed(m, msg, row)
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
		top := m.freshAt(shape) - newFlagHeight/2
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
	return wordRule(at.Local().Format("January 2, 2006"), theme.Bg)
}

// wordRule is a line with words in its middle, on ground.
func wordRule(words string, ground color.Color) ggui.Widget {
	rule := func() ggui.Widget { return widget.Expanded(widget.EmptyBox().Height(1).Fill(dayLine)) }
	date := widget.Box(widget.Text(words).Size(12).LineHeight(13.0/12).
		Weight(ggui.WeightSemibold).Color(dayInk).NoWrap()).Pad(2, 4).Radius(8).Fill(ground)
	return widget.Box(widget.Row(rule(), date, rule()).Align(widget.AlignCenter)).Height(17)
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
	case msg.Notice == backend.NoticePin && msg.About.Valid():
		// The message, and the way to all that are pinned.
		spans = append(spans, who, widget.Span(" pinned "),
			strong("a message", "Go to the pinned message", func(u ggui.UI) { m.jumpFrom(u, msg.About, msg.ID) }),
			widget.Span(" to this channel. See all "), strong("pinned messages", "See all pinned messages", ggui.SetTo(m.pinsOpen, true)), widget.Span("."))
	case named && msg.Author.Name != "":
		spans = append(spans, widget.Span(before), who, widget.Span(after))
	default:
		spans = append(spans, widget.Span(msg.System))
	}
	left, markWidth, words := m.shape.pad(), float64(avatarSize), m.shape.messageInset()
	gap, stamp := left, 12.0
	if m.shape.Compact {
		stamp = 11
		// The mark stands closer to the words, and those before the others'.
		words = compactInset
		gap, markWidth = 16, 18
		left += compactInset - 3.4 - gap - markWidth
	}
	line := widget.RichText(append(spans, widget.Span("  ").Size(12),
		widget.WidgetSpan(m.dated(m.stampText(m.stamp(msg.Time), stamp), msg.Time)).Alt(m.stamp(msg.Time)))...).
		Size(size).LineHeight(lineSpace).Color(noticeColor).Selectable()
	var row ggui.Widget = widget.Row(
		widget.Box(widget.Center(noticeMark(msg))).Size(markWidth, size*lineSpace),
		widget.Expanded(profilePopup(m, msg.Author, widget.PopupRight, func(show ggui.Action) ggui.Widget {
			open = show
			return line
		})),
	).Gap(gap).Align(widget.AlignStart)
	if msg.Greet.ID.Valid() && m.mayWrite(msg.ChannelID) {
		row = widget.Column(row, widget.Padding(widget.Align(waveButton(m, msg)).Left(), 2, 0, 2, markWidth+gap)).Stretch()
	}
	row = widget.Padding(row, 4, 24, 4, left)
	if msg.Thread.ID == msg.ID && msg.ID.Valid() {
		// One that began with the notice, and not with a message, has its
		// card here.
		row = widget.Column(row, widget.Padding(threadChip(m, msg.Thread), 0, 24, 4, m.shape.pad()+words)).Stretch()
		row = threadSpine(m, row, m.shape.pad(), 28)
	}
	return noticeBack(m, msg, shape, row)
}

// noticeBack puts a notice on the ground of a message: lit under the pointer
// and where it names the account, with the bar of actions and the menu.
func noticeBack(m *Model, msg backend.Message, shape rowShape, row ggui.Widget) ggui.Widget {
	if msg.MentionsMe {
		row = widget.Stack(row).Over(widget.Row(widget.EmptyBox().Width(mentionedBarWidth).Fill(mentionedBar)).Stretch(), ggui.EdgeInsets{})
	}
	hover := ggui.State(false)
	row = widget.Box(row).Corners(ggui.Corners{TopRight: 4, BottomRight: 4}).BindFill(rowFill(m, msg, hover))
	row = flashed(m, msg, row)
	row = widget.Within(row).OnHover(func(over bool) { ggui.RunAction(ggui.SetTo(hover, over)) })
	row = widget.Padding(withActions(m, msg, row), 0, rowGutter, 0, 0)
	return m.apart(row, shape)
}

// waveButton greets someone who joined, with a sticker.
func waveButton(m *Model, msg backend.Message) ggui.Widget {
	return ui.ButtonWith(widget.Row(
		stickerView(msg.Greet, 24),
		widget.Text("Wave to say hi!").Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).NoWrap(),
	).Gap(4).Align(widget.AlignCenter), func(ggui.UI) {
		m.do("Your greeting was not sent", func(ctx context.Context, s backend.Session) error { return s.Greet(ctx, msg) }, nil)
	}).Variant(cardButton).Size(eventButton).Name("Wave to say hi!")
}

// noticeMark is the mark of what a notice tells of.
func noticeMark(msg backend.Message) ggui.Widget {
	const size = 16
	switch msg.Notice {
	case backend.NoticeJoin:
		return widget.SVGFrom(art("joined")).Size(size, size).Color(joinedColor)
	case backend.NoticeLeave:
		return widget.SVGFrom(art("left")).Size(size, size).Color(leftColor)
	case backend.NoticeBoost:
		return widget.SVGFrom(art("boost")).Size(size, size).Color(rgb(0xff73fa))
	case backend.NoticePin:
		return glyph("pin", 18).Color(noticeColor)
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
		// The line keeps its own room where runs are close to each other.
		// Half of the date's height is in it.
		room = max(room, 24-m.shape.GroupGap) - 8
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
		parts = append(parts, livelyRoleIcon(m, msg.Author))
	}
	if msg.Author.NewHere {
		parts = append(parts, newHere(m, msg.Author))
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
	parts = append(parts, widget.Text(u.Tag).Color(theme.Fg).Size(12).LineHeight(1).Weight(ggui.WeightSemibold).NoWrap())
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
	return tagSized(m, u, 12.8)
}

// listTag is that tag in lists and on profiles, a little smaller.
func listTag(m *Model, u backend.User) ggui.Widget { return tagSized(m, u, 12) }

func tagSized(m *Model, u backend.User, size float64) ggui.Widget {
	switch {
	case u.System:
		return ui.Tooltip(solidTag("OFFICIAL", size, blurple, badgeText, true), "Official Discord Message")
	case !u.Bot:
		return serverTag(m, u)
	}
	// Discord calls a bot an app.
	return solidTag("APP", size, blurple, badgeText, u.VerifiedBot)
}

// solidTag is a word on a ground of its own after an author's name, with
// a check before it for an app that Discord verified.
func solidTag(word string, size float64, fill, ink color.Color, verified bool) ggui.Widget {
	tall, side := 15.0, 4.4
	if size == 12 {
		tall, side = 16, 4
	}
	text := widget.Text(word).Size(size).LineHeight(tall / size).Weight(ggui.WeightSemibold).Color(ink).NoWrap()
	left := side
	var in ggui.Widget = text
	if verified {
		left = side/2 - 1
		in = widget.Row(widget.Box(widget.Center(lucide.Check.Icon().Size(14).Color(ink))).Size(16, tall), text).Align(widget.AlignCenter)
	}
	return widget.Box(in).Pad(0, side, 0, left).Radius(4).Fill(fill)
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
func roleIcon(u backend.User, size float64) ggui.Widget {
	switch {
	case u.RoleIcon == "":
		return ggui.Empty()
	case strings.HasPrefix(u.RoleIcon, "https://"):
		return widget.AsyncImage(u.RoleIcon).Loader(loadImage).Size(size, size).Fit(ggui.FitContain).
			Placeholder(widget.EmptyBox().Size(size, size)).Alt("role icon")
	}
	return glyphPicture(u.RoleIcon, size)
}

// stampText is a time in the size and color of a message's.
func (m *Model) stampText(text string, size float64) *widget.TextWidget {
	return widget.Text(text).Size(m.shape.chat(size)).LineHeight(lineSpace).Weight(ggui.WeightMedium).Color(stampColor).NoWrap()
}

// opTag marks the one who wrote the post, as Discord does.
func opTag(shape rowShape) ggui.Widget {
	if !shape.op {
		return ggui.Empty()
	}
	return solidTag("OP", 12.8, rgb(0xc7d2ff), rgb(0x4654c0), false)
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

// since is a time as the bar of what is new has it.
func (m *Model) since(t time.Time) string {
	t = t.Local()
	if clock := t.Format(m.shape.clock()); sameDay(t, m.Now().Local()) {
		return clock
	} else {
		return clock + " on " + t.Format("January 2, 2006")
	}
}

// dated tells under the pointer when exactly something was, of what says
// it in short.
func (m *Model) dated(short ggui.Widget, at time.Time) ggui.Widget {
	return ui.Tooltip(short, wrapped(at.Local().Format("Monday, January 2, 2006 at "+m.shape.clock()), dateLine)).Delay(dateDelay)
}

const (
	// dateLine is how many letters of a date go on a line of its tooltip,
	// which Discord has 200 wide.
	dateLine = 25
	// dateDelay is how long the pointer rests on a time before that.
	dateDelay = time.Second
)

// wrapped is text broken into lines of no more than most letters.
func wrapped(text string, most int) string {
	line, out := 0, ""
	for i, word := range strings.Fields(text) {
		switch n := len([]rune(word)); {
		case i == 0:
			line = n
		case line+1+n > most:
			out, line = out+"\n", n
		default:
			out, line = out+" ", line+1+n
		}
		out += word
	}
	return out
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
func replyPreview(m *Model, from backend.ID, r backend.Reply, left float64) ggui.Widget {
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
		named := r.Author
		named.Name = name
		text, placeholder := previewText(m, r.Content), false
		var mark ggui.Widget
		switch {
		case r.Sticker:
			mark = glyph("sticker", 20).Color(theme.Fg)
		case r.Attached:
			mark = glyph("picture", 20).Color(theme.Fg)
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
		// The pointer on the words, and not on the name, makes them strong.
		over := ggui.State(false)
		type look struct {
			over bool
			away unheard
		}
		said := widget.Within(ggui.View(ggui.Combine(over, m.unheardNow(r.Author.ID), func(over bool, away unheard) look { return look{over, away} }), func(now look) ggui.Widget {
			var ink color.Color = theme.Fg
			if now.over {
				ink = strongColor
			}
			text, placeholder := text, placeholder
			switch now.away {
			case blocked:
				text, placeholder = "Blocked message", true
			case ignored:
				text, placeholder = "Ignored message", true
			}
			if placeholder {
				return widget.Text(text).Size(size).LineHeight(18.0 / size).Color(ink).NoWrap().Ellipsis().Italic()
			}
			return previewLine(m, backend.Message{Content: r.Content, Mentions: r.Mentions, Edited: r.Edited}, ink)
		})).OnHover(func(on bool) { ggui.RunAction(ggui.SetTo(over, on)) })
		var who ggui.Widget = badge
		if !m.shape.Compact {
			// One who is blocked has no face.
			who = ggui.View(m.unheardNow(r.Author.ID), func(away unheard) ggui.Widget {
				if away == blocked {
					return badge
				}
				return picture(r.Author.AvatarURL, r.Author.Name, 16, 8)
			})
		}
		parts = []ggui.Widget{
			who,
			widget.Padding(widget.Opacity(roleNamed(m, named, size, ggui.WeightMedium, false, nil), 0.64), 0, 4, 0, 4),
		}
		if r.Author.Tag != "" {
			parts = append(parts, widget.Padding(widget.Opacity(serverTag(m, r.Author), 0.64), 0, 6, 0, 0))
		}
		parts = append(parts, widget.Flexible(said))
		if mark != nil {
			parts = append(parts, widget.Padding(mark, 0, 0, 0, 4))
		}
	}
	height := 18.0
	if !r.Gone && (r.Sticker || r.Attached) {
		height = 20
	}
	var line ggui.Widget = widget.Box(widget.Row(parts...).Align(widget.AlignCenter)).Height(height)
	if !r.Gone {
		line = widget.Pointer(line).Cursor(ggui.CursorShapePointer).OnTap(func(u ggui.UI) { m.jumpFrom(u, r.ID, from) })
	}
	return widget.Row(spine, widget.Expanded(widget.Padding(line, 2, 24, m.replyRoom(), 0))).Align(widget.AlignStart)
}

// previewText is a message's first line as plain text.
func previewText(m *Model, content string) string {
	return plainLine(m, leadLine(content), func(backend.MentionKind, backend.ID) (string, bool) { return "", false })
}

// previewLine is all of a message on one line as it is written, cut where
// its room ends.
func previewLine(m *Model, msg backend.Message, ink color.Color) ggui.Widget {
	b := &bodyBuilder{m: m, msg: msg, size: cardText, ink: ink}
	return b.line(onOneLine(markup.Parse(msg.Content)))
}

// onOneLine is what blocks say one after the other, the items of a list
// with their marks.
func onOneLine(blocks []markup.Block) []markup.Inline {
	var out []markup.Inline
	say := func(text string) { out = append(out, markup.Inline{Kind: markup.Text, Text: text}) }
	for i, block := range blocks {
		if i > 0 {
			say(" ")
		}
		switch block.Kind {
		case markup.Code:
			out = append(out, markup.Inline{Kind: markup.CodeSpan, Text: strings.Join(strings.Fields(block.Text), " ")})
		case markup.Quote:
			out = append(out, onOneLine(block.Children)...)
		case markup.Heading:
			out = append(out, markup.Inline{Kind: markup.Bold, Children: unbroken(block.Inlines)})
			say("   ")
		case markup.ListItem:
			mark := "\u2022 "
			if block.Ordered {
				mark = strconv.Itoa(block.Number) + ". "
			}
			say(mark)
			out = append(append(out, unbroken(block.Inlines)...), onOneLine(block.Children)...)
			say(" ")
		default:
			out = append(out, unbroken(block.Inlines)...)
		}
	}
	return out
}

// unbroken is inline text with spaces for its line breaks.
func unbroken(nodes []markup.Inline) []markup.Inline {
	out := slices.Clone(nodes)
	for i := range out {
		if out[i].Kind == markup.Text {
			out[i].Text = strings.ReplaceAll(out[i].Text, "\n", " ")
		}
		out[i].Children = unbroken(out[i].Children)
	}
	return out
}

// leadLine is the first line of a message without what marks it as
// something else than text.
func leadLine(content string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(content), "\n")
	// What marks the line as a heading, small print, a quote or an item of
	// a list is not part of what it says.
	for _, mark := range []string{"### ", "## ", "# ", "-# ", "> ", "- ", "* "} {
		if rest, ok := strings.CutPrefix(line, mark); ok {
			line = strings.TrimSpace(rest)
			break
		}
	}
	return line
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
			u.Set(m.FreshDone, false)
		}
	})
}

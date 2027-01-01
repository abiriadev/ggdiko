package app

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// ThreadList is what is loaded of a channel's threads: the active ones
// first, and then, once those are all there, the archived.
type ThreadList struct {
	Threads []backend.Thread
	Loading bool
	Err     string
	// ask says which page comes next, and done that none does.
	ask  backend.ThreadAsk
	done bool
	// turn counts what was asked for anew: an answer to what was asked
	// before is of no use. stale is true while the threads are still of
	// that.
	turn  int
	stale bool
}

// askThreads asks for the first page of a channel's threads of a kind. What
// is listed stays until it is there.
func (m *Model) askThreads(u ggui.UI, channel backend.ID, list *ggui.StateValue[ThreadList], ask backend.ThreadAsk) {
	cur := u.Peek(list)
	u.Set(list, ThreadList{Threads: cur.Threads, ask: ask, turn: cur.turn + 1, stale: true})
	m.nextThreads(u, channel, list)
}

// nextThreads asks for a channel's next page of threads and adds it to the list.
func (m *Model) nextThreads(u ggui.UI, channel backend.ID, list *ggui.StateValue[ThreadList]) {
	cur := u.Peek(list)
	if m.session == nil || cur.Loading || cur.done {
		return
	}
	cur.Loading, cur.Err = true, ""
	u.Set(list, cur)
	s := m.session
	m.port.Post(func(u ggui.UI) {
		u.Async(cur.ask, func(ctx context.Context, ask backend.ThreadAsk) (backend.ThreadPage, error) {
			ctx, cancel := context.WithTimeout(ctx, time.Minute)
			defer cancel()
			page, err := s.Threads(ctx, channel, ask)
			if err == nil && !ask.Archived && !page.More {
				// The archived ones follow at once: a short list of
				// active threads should not look like all there is.
				ask.Archived, ask.Offset = true, 0
				old, oldErr := s.Threads(ctx, channel, ask)
				if oldErr != nil {
					return page, oldErr
				}
				page.Threads, page.More = append(page.Threads, old.Threads...), old.More
				return page, nil
			}
			return page, err
		}, func(u ggui.UI, page backend.ThreadPage, err error) {
			if u.Peek(list).turn != cur.turn {
				return
			}
			cur.Loading = false
			if err != nil {
				cur.Err = "Could not load the threads: " + err.Error()
			} else {
				if cur.stale {
					cur.Threads, cur.stale = nil, false
				}
				cur.Threads = slices.Clone(cur.Threads)
				for _, t := range page.Threads {
					// Discord finds some both among those that go on and
					// the old ones.
					if !slices.ContainsFunc(cur.Threads, func(x backend.Thread) bool { return x.Channel.ID == t.Channel.ID }) {
						cur.Threads = append(cur.Threads, t)
					}
					if t.Archived && !cur.ask.Archived {
						cur.ask.Archived, cur.ask.Offset = true, 0
					}
					cur.ask.Offset++
				}
				cur.done = !page.More
			}
			u.Set(list, cur)
		})
	})
}

// OpenThread lists a thread of the shown server and shows it.
func (m *Model) OpenThread(u ggui.UI, id backend.ID) {
	if m.session == nil {
		return
	}
	if !m.session.ShowThread(id) {
		u.Set(m.SendErr, "That thread cannot be opened here.")
		return
	}
	u.Set(m.Channels, m.session.Channels(u.Peek(m.Guild)))
	m.SelectChannel(u, id)
}

// StartThread starts a thread in a channel and shows it.
func (m *Model) StartThread(_ ggui.UI, channel backend.ID, n backend.NewThread) {
	var id backend.ID
	m.do("The thread was not started", func(ctx context.Context, s backend.Session) (err error) {
		id, err = s.StartThread(ctx, channel, n)
		return err
	}, func(u ggui.UI) { m.OpenThread(u, id) })
}

// shownThread follows the thread shown, or the zero value elsewhere. What
// comes and goes with every message is left out: a menu stays open.
func shownThread(m *Model) ggui.Source[backend.Channel] {
	return ggui.Map(m.Current, func(c backend.Channel) backend.Channel {
		if c.Kind != backend.KindThread {
			return backend.Channel{}
		}
		c.Unread, c.Mentions = false, 0
		return c
	})
}

// menuGroups puts groups of entries under each other, a line between those
// that have any.
func menuGroups(groups ...[]ui.MenuEntry) []ui.MenuEntry {
	var out []ui.MenuEntry
	for _, g := range groups {
		if len(g) == 0 {
			continue
		}
		if len(out) > 0 {
			out = append(out, ui.MenuSeparator())
		}
		out = append(out, g...)
	}
	return out
}

// threadWhat is what Discord calls a thread: in a forum it is a post.
func threadWhat(c backend.Channel) string {
	if c.Post {
		return "Post"
	}
	return "Thread"
}

// threadJoin is the entry that takes the account out of a thread, or with
// in what puts it there, in Discord's words: a post is followed, a thread
// joined.
func (m *Model) threadJoin(c backend.Channel, in bool) []ui.MenuEntry {
	if c.Joined == in {
		return nil
	}
	label := "Join Thread"
	switch {
	case c.Post && c.Joined:
		label = "Unfollow Post"
	case c.Post:
		label = "Follow Post"
	case c.Joined:
		label = "Leave Thread"
	}
	return []ui.MenuEntry{ui.MenuItem(label, func(ggui.UI) {
		m.do("That did not work", func(ctx context.Context, s backend.Session) error { return s.JoinThread(ctx, c.ID, in) }, nil)
	})}
}

// threadMute is what mutes a thread. Nobody mutes one they are not in.
func (m *Model) threadMute(c backend.Channel) []ui.MenuEntry {
	what := "Mute " + threadWhat(c)
	if !c.Joined {
		return []ui.MenuEntry{ui.MenuItem(what, func(ggui.UI) {}).Disabled(true)}
	}
	return m.muteEntries(threadWhat(c), c.Muted, c.MutedUntil, func(u ggui.UI, mute backend.Mute) { m.SetMuted(u, c.GuildID, c.ID, mute) })
}

// threadTold is what the account is told of in a thread: nothing until it
// is in it.
func (m *Model) threadTold(c backend.Channel) backend.Notify {
	if !c.Joined {
		return backend.NotifyNothing
	}
	return m.toldOf(c)
}

// threadLevels are the choices of what to be told of in a thread.
func (m *Model) threadLevels(c backend.Channel) []ui.MenuEntry {
	chosen := ggui.State(m.threadTold(c))
	at := ggui.Bind(func(r ggui.Read) backend.Notify { return r.Get(chosen) }, func(u ggui.UI, n backend.Notify) {
		u.Set(chosen, n)
		m.SetNotify(u, c.GuildID, c.ID, n)
	})
	var out []ui.MenuEntry
	for _, n := range []backend.Notify{backend.NotifyAll, backend.NotifyMentions, backend.NotifyNothing} {
		out = append(out, ui.MenuRadio(n.String(), at, n))
	}
	return out
}

// threadHears are both, as the longer menus have them.
func (m *Model) threadHears(c backend.Channel) []ui.MenuEntry {
	return append(m.threadMute(c), ui.Submenu("Notification Settings", m.threadLevels(c)...).Disabled(!c.Joined))
}

// threadEdit is the entry that opens the settings of a thread, for who
// began it and those who manage it.
func (m *Model) threadEdit(c backend.Channel) []ui.MenuEntry {
	if !c.CanClose {
		return nil
	}
	return []ui.MenuEntry{m.posted("Edit "+threadWhat(c), func(u ggui.UI) { m.editThreadDialog(u, c) })}
}

func (m *Model) threadLink(c backend.Channel) ui.MenuEntry {
	return ui.MenuItem("Copy Link", func(ggui.UI) { ggui.CurrentClipboard().Write(channelLink(c.GuildID, c.ID)) })
}

// threadActs are what closes and locks a thread, and in its row's menu what
// edits it and copies where it is.
func (m *Model) threadActs(c backend.Channel, row bool) []ui.MenuEntry {
	what := threadWhat(c)
	do := func(act func(context.Context, backend.Session) error) ggui.Action {
		return func(ggui.UI) { m.do("That did not work", act, nil) }
	}
	var out []ui.MenuEntry
	if c.CanClose {
		out = append(out, ui.MenuItem("Close "+what, do(func(ctx context.Context, s backend.Session) error { return s.CloseThread(ctx, c.ID) })))
	}
	if c.CanManage {
		lock := "Lock "
		if c.Locked {
			lock = "Unlock "
		}
		out = append(out, ui.MenuItem(lock+what, do(func(ctx context.Context, s backend.Session) error { return s.LockThread(ctx, c.ID, !c.Locked) })))
	}
	if row {
		out = append(append(out, m.threadEdit(c)...), m.threadLink(c))
	}
	return out
}

func (m *Model) threadDelete(c backend.Channel) []ui.MenuEntry {
	if !c.CanManage {
		return nil
	}
	return []ui.MenuEntry{m.posted("Delete "+threadWhat(c), func(u ggui.UI) { m.confirmDeleteChannel(u, c, nil) }).Destructive()}
}

// hideAfters are how long a thread may stay in the list with nothing said.
var hideAfters = []time.Duration{time.Hour, 24 * time.Hour, 3 * 24 * time.Hour, 7 * 24 * time.Hour}

// editThreadDialog changes a thread.
func (m *Model) editThreadDialog(u ggui.UI, c backend.Channel) {
	if m.session == nil {
		return
	}
	now := m.session.ChannelSettings(c.ID)
	name := nameField(now.Name)
	name.Label = threadWhat(c) + " Name"
	with := func(all []time.Duration, d time.Duration) []time.Duration {
		if slices.Contains(all, d) {
			return all
		}
		return append(slices.Clone(all), d)
	}
	secs := func(d time.Duration) []string { return []string{strconv.Itoa(int(d / time.Second))} }
	fields := []backend.Field{name}
	if c.CanManage {
		fields = append(fields, backend.Field{ID: "slow", Label: "Slowmode", Kind: backend.FieldChoice, Required: true,
			Description: "Members will be restricted to sending one message per this interval, unless they have the Bypass Slowmode permission.",
			Choices:     spans(with(slowModes, now.Slow), "Off"), Values: secs(now.Slow)})
	}
	fields = append(fields, backend.Field{ID: "hide", Label: "Hide After Inactivity", Kind: backend.FieldChoice, Required: true,
		Description: "Threads will not show in the channel list after being inactive for the specified duration.",
		Choices:     spans(with(hideAfters, now.HideAfter), "Off"), Values: secs(now.HideAfter)})
	m.present(u, sheet{
		title: "Edit " + threadWhat(c), button: "Save", fields: fields,
		submit: func(ctx context.Context, s backend.Session, a backend.Answers) error {
			next := now
			next.Name, next.HideAfter = answered(a, "name"), firstSpan(a, "hide")
			if c.CanManage {
				next.Slow = firstSpan(a, "slow")
			}
			return s.EditChannel(ctx, c.ID, now, next)
		},
		extra: func(dismiss func()) []*ui.ButtonWidget {
			if !c.CanManage {
				return nil
			}
			return []*ui.ButtonWidget{ui.Button("Delete "+threadWhat(c), func(u ggui.UI) { m.confirmDeleteChannel(u, c, ggui.Do(dismiss)) }).Destructive()}
		},
	})
}

// threadMore is the header's menu of a thread, in Discord's order.
func threadMore(m *Model) ggui.Widget {
	return ggui.View(shownThread(m), func(c backend.Channel) ggui.Widget {
		if !c.ID.Valid() {
			return ggui.Empty()
		}
		entries := menuGroups(m.threadJoin(c, true),
			[]ui.MenuEntry{ui.MenuItem("Jump To Top", func(u ggui.UI) { m.JumpToTop(u) })},
			m.threadHears(c), m.threadEdit(c), append(m.threadActs(c, false), m.threadDelete(c)...),
			m.threadJoin(c, false), []ui.MenuEntry{m.threadLink(c)})
		menu := ui.MenuWith(lucide.Ellipsis.Icon().Size(20), m.withID(entries, "Copy Thread ID", c.ID)...).Name("More")
		menu.Trigger().Variant(toolLook).Size(tool32)
		return ui.Tooltip(menu, "More")
	})
}

// threadBell is the header's notification menu of a thread: a bell struck
// through while the account is told of nothing in it.
func threadBell(c backend.Channel, m *Model) ggui.Widget {
	icon := "bell"
	if m.threadTold(c) == backend.NotifyNothing {
		icon = "bell-off"
	}
	menu := ui.MenuWith(glyph(icon, 20), menuGroups(append(m.threadJoin(c, true), m.threadMute(c)...),
		m.threadLevels(c), m.threadJoin(c, false))...).Name("Notification Settings")
	menu.Trigger().Variant(toolLook).Size(tool32)
	return ui.Tooltip(menu, "Notification Settings")
}

// threadsButton is the header's button that lists the shown channel's
// threads. In a thread those of its channel, and the thread's bell.
func threadsButton(m *Model) ggui.Widget {
	type state struct {
		kind   backend.ChannelKind
		id     backend.ID
		thread backend.Channel
		wide   float64
	}
	at := ggui.Combine(m.Current, shownThread(m), func(c, thread backend.Channel) state {
		return state{c.Kind, c.ID, thread, 0}
	})
	return ggui.View(ggui.Combine(at, m.threadsWidth(), func(s state, wide float64) state {
		s.wide = wide
		return s
	}), func(s state) ggui.Widget {
		switch s.kind {
		case backend.KindThread:
			if s.thread.Post {
				return threadBell(s.thread, m)
			}
			// Beside its bell are the threads of the channel it is in.
			s.id = s.thread.ParentID
		case backend.KindText, backend.KindAnnouncement:
		default:
			return ggui.Empty()
		}
		open := m.ThreadsOpen
		popover := ui.PopoverWith(glyph("thread", 20), ggui.If(open, func() ggui.Widget {
			// As Discord's: its name, a field to find a thread by its
			// name, and what starts one.
			query := ggui.State("")
			find := widget.Box(litField(32, widget.Padding(widget.Row(
				lucide.Search.Icon().Size(16).Color(subtleColor),
				widget.Expanded(hinted(hintColor, widget.TextInput(query).Name("Search threads").Placeholder("Search for Thread Name").
					Style(ggui.TextStyle{Size: 14}))),
			).Gap(7).Align(widget.AlignCenter), 0, 12, 0, 8))).Width(230)
			head := widget.Box(widget.Row(
				glyph("thread", 24).Color(subtleColor),
				widget.Padding(widget.Text("Threads").Size(16).LineHeight(1.25).Weight(ggui.WeightSemibold).Color(strongColor).NoWrap(), 0, 16, 0, 8),
				widget.EmptyBox().Size(1, 24).Fill(theme.Border),
				widget.Padding(find, 0, 0, 0, 16),
				widget.Spacer(),
				ui.Button("Create", func(u ggui.UI) {
					u.Set(open, false)
					m.port.Post(func(u ggui.UI) { m.newThreadDialog(u, backend.Message{ChannelID: s.id}) })
				}).Size(ui.ButtonSmall).Name("Create Thread"),
			).Align(widget.AlignCenter)).Height(48).Pad(0, 16)
			return widget.Box(widget.Column(
				head,
				ui.Divider(),
				capped(widget.Box(widget.Scroll(widget.Padding(threadList(m, s.id, query, func(u ggui.UI, id backend.ID) {
					u.Set(open, false)
					m.port.Post(func(u ggui.UI) { m.OpenThread(u, id) })
				}), 8, 24, 72, 16))).MinHeight(threadsMinHeight), m.pinsHeight(49)),
			).Stretch()).Radius(8).Clip().Fill(theme.Card)
		})).BindOpen(open).Name("Threads").Align(widget.PopupEnd).AlignOffset(-1).Gap(8).Width(s.wide + 2).Pad(0)
		popover.Trigger().BindVariant(litWhile(open, toolLook)).Size(tool32)
		list := ui.Tooltip(popover, "Threads")
		if s.kind == backend.KindThread {
			return widget.Row(list, threadBell(s.thread, m)).Gap(8)
		}
		return list
	})
}

// threadList lists a channel's threads. show is told the one to open.
func threadList(m *Model, channel backend.ID, filter ggui.Source[string], show func(ggui.UI, backend.ID)) ggui.Widget {
	return ggui.Component(func(ggui.Build) ggui.Widget {
		list := ggui.State(ThreadList{}).WithEqual(func(a, b ThreadList) bool { return false })
		more := func(u ggui.UI) { m.nextThreads(u, channel, list) }
		ggui.RunAction(more)
		return ggui.View(filter, func(named string) ggui.Widget {
			return ggui.View(list, func(l ThreadList) ggui.Widget { return threadRows(m, l, named, more, show) })
		})
	})
}

// threadRows are the threads of a list whose name holds what is named,
// headed as Discord heads them: those the account is in, the others that
// are active, and the older ones.
func threadRows(m *Model, l ThreadList, named string, more ggui.Action, show func(ggui.UI, backend.ID)) ggui.Widget {
	named = strings.ToLower(strings.TrimSpace(named))
	threads := slices.DeleteFunc(slices.Clone(l.Threads), func(t backend.Thread) bool {
		return !strings.Contains(strings.ToLower(t.Channel.Name), named)
	})
	slices.SortStableFunc(threads, func(a, b backend.Thread) int {
		switch {
		case a.Archived != b.Archived:
			return after(a.Archived)
		case !a.Archived && a.Channel.Joined != b.Channel.Joined:
			return after(b.Channel.Joined)
		}
		return b.Last.Compare(a.Last)
	})
	under := func(t backend.Thread) string {
		switch {
		case t.Archived:
			return "older threads"
		case t.Channel.Joined:
			return "joined threads"
		}
		return "other active threads"
	}
	count := map[string]int{}
	for _, t := range threads {
		count[under(t)]++
	}
	rows := make([]ggui.Widget, 0, len(l.Threads)+2)
	last := ""
	for _, t := range threads {
		if head := under(t); head != last {
			last = head
			if !t.Archived {
				head = strconv.Itoa(count[head]) + " " + head
			}
			rows = append(rows, widget.Box(widget.Align(widget.Text(head).Size(14).Weight(ggui.WeightMedium).NoWrap()).At(0, .5)).Height(24))
		}
		rows = append(rows, threadCard(m, t, func(u ggui.UI) { show(u, t.Channel.ID) }))
	}
	if len(rows) == 0 && len(l.Threads) == 0 && l.done {
		return widget.Padding(ui.Caption("This channel has no threads."), 12, 0)
	}
	return widget.Column(append(rows, moreThreads(l, more)...)...).Gap(8).Stretch()
}

// after is the place of a beside b where only the later of them is so.
func after(later bool) int {
	if later {
		return 1
	}
	return -1
}

// moreThreads is what stands at the end of a list of threads: that more
// are on the way, or what asks for them.
func moreThreads(l ThreadList, more ggui.Action) []ggui.Widget {
	switch {
	case l.Loading:
		return []ggui.Widget{widget.Padding(widget.Row(ui.Spinner().Size(14).Name("Loading threads"), ui.Caption("Loading...")).Gap(8), 8, 0)}
	case l.Err != "":
		return []ggui.Widget{widget.Text(l.Err).Size(13).Color(theme.Destructive), ui.Button("Retry", more).Outline()}
	case !l.done:
		return []ggui.Widget{ui.Button("Show more", more).Outline()}
	}
	return nil
}

// threadCard is one thread of a list: its name, what was last said in it,
// and some of those in it at the end.
func threadCard(m *Model, t backend.Thread, open ggui.Action) ggui.Widget {
	title := []ggui.Widget{widget.Flexible(widget.Text(t.Channel.Name).Size(16).LineHeight(1.25).Weight(ggui.WeightSemibold).NoWrap().Ellipsis())}
	if t.Channel.Unread {
		title = append(title, unreadMark(t.Channel))
	}
	ago := shortAgo(t.Last, m.Now())
	small := func(text string) *widget.TextWidget {
		return widget.Text(text).Size(14).LineHeight(18.0 / 14).NoWrap()
	}
	var line []ggui.Widget
	switch {
	case t.Archived && t.Owner.ID.Valid():
		line = []ggui.Widget{
			widget.Padding(face(t.Owner, 16), 0, 8, 0, 0), small("Started by "), small(t.Owner.Name).Weight(ggui.WeightSemibold),
			widget.Padding(small("\u2022").Color(barLine), 0, 8), small("Last active " + ago),
		}
	case t.Archived:
		line = []ggui.Widget{small("Last active " + ago)}
	case t.Latest.ID.Valid():
		text := previewText(m, t.Latest.Content)
		if text == "" && len(t.Latest.Attachments) > 0 {
			text = "(a file)"
		}
		line = []ggui.Widget{
			widget.Padding(face(t.Latest.Author, 16), 0, 8, 0, 0),
			widget.Flexible(widget.RichText(
				widget.Span(t.Latest.Author.Name).Weight(ggui.WeightSemibold), widget.Span(": "), widget.Span(text).Size(16),
			).Size(14).LineHeight(20.0 / 14).NoWrap().Ellipsis()),
			widget.Padding(small("\u2022"), 0, 6), small(ago),
		}
	default:
		line = []ggui.Widget{small("No recent messages"), widget.Padding(small("\u2022"), 0, 6), small(ago)}
	}
	parts := []ggui.Widget{widget.Expanded(widget.Column(
		widget.Row(title...).Gap(8).Align(widget.AlignCenter),
		widget.Box(widget.Row(line...).Align(widget.AlignCenter)).Height(20),
	).Stretch())}
	// How many more there are than those shown is after them.
	if n := len(t.People); n > 0 {
		const most = 5
		faces := make([]ggui.Widget, 0, most+1)
		for _, who := range t.People[:min(n, most)] {
			faces = append(faces, picture(who.AvatarURL, who.Name, 24, 12))
		}
		if more := max(t.Members, n) - min(n, most); more > 0 {
			faces = append(faces, widget.Box(widget.Center(widget.Text("+"+strconv.Itoa(more)).Size(11).Weight(ggui.WeightSemibold).NoWrap())).
				Height(24).MinWidth(24).Pad(0, 6).Radius(12).Fill(theme.Muted))
		}
		parts = append(parts, widget.Row(faces...).Gap(-6).Align(widget.AlignCenter))
	}
	return ui.ButtonWith(widget.Box(widget.Row(parts...).Gap(16).Align(widget.AlignCenter)).Height(40), open).
		Variant(threadButton).Start().Pad(16).Radius(8).Name("Open " + t.Channel.Name)
}

// threadButton is a thread's card.
var threadButton = buttonLook("thread-card", func(t *theme.Theme) ui.ButtonStyle {
	return ui.ButtonStyle{Fill: t.Popover, Hover: overlayFill.In(t), Label: t.Fg, HoverLabel: t.Fg, Border: cardLine.In(t)}
})

// postThumb is the side of the picture at the corner of a post's card.
const postThumb = 72

// postPicture is the picture that stands for a post: the first its first
// message shows.
func postPicture(msg backend.Message) backend.Picture {
	for _, a := range msg.Attachments {
		if a.Picture.URL != "" && !a.Spoiler {
			return a.Picture
		}
	}
	for _, e := range msg.Embeds {
		if e.Image.URL != "" {
			return e.Image
		}
		if e.Thumbnail.URL != "" {
			return e.Thumbnail
		}
	}
	return backend.Picture{}
}

// shortAgo says how long ago t was, as Discord's lists of threads do:
// "2h ago", "6d ago", ">30d ago", and a date for what is older than a year.
func shortAgo(t, now time.Time) string {
	d := now.Sub(t)
	switch {
	case d < time.Minute:
		return "1m ago"
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d/time.Minute))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh ago", int(d/time.Hour))
	case d < 30*24*time.Hour:
		return fmt.Sprintf("%dd ago", int(d/(24*time.Hour)))
	case d < 360*24*time.Hour:
		return ">30d ago"
	}
	return t.Local().Format("January 2, 2006")
}

// countOf counts things: "1 message", "2 messages".
func countOf(n int, thing string) string {
	if n == 1 {
		return "1 " + thing
	}
	return strconv.Itoa(n) + " " + thing + "s"
}

const (
	// The card of a thread under the message it was started from.
	threadCardWidth  = 498
	threadCardHeight = 56
)

// threadChip is the way from a message to the thread started from it: a
// card with its name, how much was said in it and the last of that.
func threadChip(m *Model, ref backend.ThreadRef) ggui.Widget {
	known := backend.ThreadNews{Count: ref.Messages, Archived: ref.Archived, Time: ref.Last}
	at, ok := m.threadNews[ref.ID]
	if !ok {
		if now, ok := m.newsOf(ref.ID); ok {
			known = now
		}
		at = ggui.State(known).WithEqual(func(a, b backend.ThreadNews) bool {
			return a.Count == b.Count && a.Archived == b.Archived && a.Time.Equal(b.Time) && a.Last.Equal(b.Last)
		})
		m.threadNews[ref.ID] = at
	}
	return ggui.View(at, func(now backend.ThreadNews) ggui.Widget { return threadNewsCard(m, ref, now) })
}

func (m *Model) newsOf(thread backend.ID) (backend.ThreadNews, bool) {
	if m.session == nil {
		return backend.ThreadNews{}, false
	}
	return m.session.ThreadNews(thread)
}

// tellThread has the card of a thread, or with no ID those of all, show what
// is known of it now.
func (m *Model) tellThread(u ggui.UI, thread backend.ID) {
	for id, at := range m.threadNews {
		if thread.Valid() && id != thread {
			continue
		}
		if now, ok := m.newsOf(id); ok {
			u.Set(at, now)
		}
	}
}

func threadNewsCard(m *Model, ref backend.ThreadRef, now backend.ThreadNews) ggui.Widget {
	small := func(text string) *widget.TextWidget {
		return widget.Text(text).Size(14).LineHeight(18.0 / 14).NoWrap()
	}
	see := "See Thread"
	if now.Count > 0 {
		see = countOf(now.Count, "Message")
	}
	var last ggui.Widget
	dated := !now.Time.IsZero()
	switch {
	case now.Archived || now.Count > 0 && !now.Last.ID.Valid():
		last, dated = small("There are no recent messages in this thread.").Ellipsis(), dated && !now.Archived
	case now.Count == 0:
		last, dated = small("There are no messages in this thread yet.").Ellipsis(), false
	default:
		who := now.Last.Author
		parts := []ggui.Widget{
			widget.Padding(picture(who.AvatarURL, who.Name, 16, 8), 0, 8, 0, 0),
			widget.Padding(widget.Opacity(small(who.Name).Weight(ggui.WeightMedium).Color(nameInk(who)), .64), 0, 4, 0, 0),
		}
		if who.Tag != "" {
			parts = append(parts, widget.Padding(serverTag(m, who), 0, 4, 0, 0))
		}
		said := previewLine(m, now.Last, nil)
		if previewText(m, now.Last.Content) == "" {
			what := "Click to see message"
			switch {
			case len(now.Last.Stickers) > 0:
				what = "Click to see sticker"
			case len(now.Last.Attachments)+len(now.Last.Embeds) > 0:
				what = "Click to see attachment"
			}
			said = small(what).Italic().Ellipsis()
		}
		last = widget.Row(append(parts, widget.Flexible(said))...).Align(widget.AlignCenter)
	}
	under := []ggui.Widget{widget.Flexible(last)}
	if dated {
		under = append(under, widget.Padding(small(shortAgo(now.Time, m.Now())).Color(theme.MutedFg), 0, 0, 0, 8))
	}
	hover := ggui.State(false)
	card := widget.Box(widget.Column(
		widget.Row(
			widget.Flexible(small(ref.Name).Weight(ggui.WeightSemibold).Color(strongColor).Ellipsis()),
			ggui.View(hover, func(over bool) ggui.Widget {
				more := widget.Span(see + " \u203a").Weight(ggui.WeightSemibold).Color(linkColor)
				if over {
					more = more.Underline()
				}
				return widget.RichText(more).Size(14).LineHeight(18.0 / 14).NoWrap()
			}),
		).Gap(8),
		widget.Row(under...).Align(widget.AlignCenter),
	).Gap(2)).Height(threadCardHeight).Pad(8).Radius(4).Fill(theme.Card).Border(1, cardLine)
	tap := ui.ButtonWith(card, func(u ggui.UI) { m.OpenThread(u, ref.ID) }).
		Ghost().Pad(0).Radius(4).Name("Open thread " + ref.Name)
	// Its menu is that of the thread, not of the message it is under.
	menu := ui.ContextMenuFunc(tap, func() []ui.MenuEntry {
		if c, ok := m.session.Thread(ref.ID); ok {
			return m.channelEntries(c)
		}
		return nil
	})
	return widget.Align(fitContent(widget.Within(menu).OnHover(func(over bool) { ggui.RunAction(ggui.SetTo(hover, over)) }), threadCardWidth)).Left()
}

// newThreadDialog asks for the name of a thread started from a message.
func (m *Model) newThreadDialog(u ggui.UI, msg backend.Message) {
	name, text := ggui.State(strings.TrimSpace(cutTo(previewText(m, msg.Content), 60))), ggui.State("")
	// One that is not started from a message begins with one of its own.
	alone := !msg.ID.Valid()
	var dialog ggui.OverlayHandle
	start := func(u ggui.UI) {
		if isBlank(u.Peek(name)) || alone && isBlank(u.Peek(text)) {
			return
		}
		dialog.Dismiss()
		m.StartThread(u, msg.ChannelID, backend.NewThread{
			Name: strings.TrimSpace(u.Peek(name)), From: msg.ID, Content: strings.TrimSpace(u.Peek(text)),
		})
	}
	off := ggui.Map(name, isBlank)
	body := []ggui.Widget{
		ui.Caption("Thread Name"),
		lineField(ui.TextField(name).Name("Thread name").Placeholder("New Thread").OnSubmit(func(string) { ggui.RunAction(start) })),
	}
	if alone {
		off = ggui.Derived(func(r ggui.Read) bool { return isBlank(r.Get(name)) || isBlank(r.Get(text)) })
		body = append(body,
			ui.Caption("Starter Message"),
			areaBox(text, "Starter message", "Enter a message to start the conversation!", 80, 4000),
		)
	}
	dialog = u.Present(ui.Dialog("New Thread", widget.Column(body...).Gap(8).Stretch()).Name("New Thread").
		Footer(ui.Button("Create Thread", start).BindDisabled(off).Name("Start Thread")))
}

package app

import (
	"context"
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
	// archived and offset say which page comes next, and done that none
	// does.
	archived bool
	offset   int
	done     bool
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
		u.Async(cur.offset, func(ctx context.Context, offset int) (backend.ThreadPage, error) {
			ctx, cancel := context.WithTimeout(ctx, time.Minute)
			defer cancel()
			page, err := s.Threads(ctx, channel, cur.archived, offset)
			if err == nil && !cur.archived && !page.More {
				// The archived ones follow at once: a short list of
				// active threads should not look like all there is.
				old, oldErr := s.Threads(ctx, channel, true, 0)
				if oldErr != nil {
					return page, oldErr
				}
				page.Threads, page.More = append(page.Threads, old.Threads...), old.More
				return page, nil
			}
			return page, err
		}, func(u ggui.UI, page backend.ThreadPage, err error) {
			cur.Loading = false
			if err != nil {
				cur.Err = "Could not load the threads: " + err.Error()
			} else {
				cur.Threads = append(slices.Clone(cur.Threads), page.Threads...)
				for _, t := range page.Threads {
					if t.Archived && !cur.archived {
						cur.archived, cur.offset = true, 0
					}
					cur.offset++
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

// JoinThread puts the account in the shown thread, or takes it out.
func (m *Model) JoinThread(u ggui.UI, join bool) {
	id := u.Peek(m.Channel)
	m.do("That did not work", func(ctx context.Context, s backend.Session) error { return s.JoinThread(ctx, id, join) }, nil)
}

// threadsButton is the header's button that lists the shown channel's
// threads. In a thread it is one that joins or leaves it.
func threadsButton(m *Model) ggui.Widget {
	type state struct {
		kind   backend.ChannelKind
		id     backend.ID
		joined bool
	}
	return ggui.View(ggui.Map(m.Current, func(c backend.Channel) state { return state{c.Kind, c.ID, c.Joined} }), func(s state) ggui.Widget {
		switch s.kind {
		case backend.KindThread:
			label := "Join Thread"
			if s.joined {
				label = "Leave Thread"
			}
			return ui.Button(label, func(u ggui.UI) { m.JoinThread(u, !s.joined) }).Outline().Size(ui.ButtonSmall)
		case backend.KindText, backend.KindAnnouncement:
		default:
			return ggui.Empty()
		}
		open := ggui.State(false)
		popover := ui.PopoverWith(lucide.MessagesSquare.Icon().Size(18), ggui.If(open, func() ggui.Widget {
			return widget.Box(threadList(m, s.id, "This channel has no threads.", func(u ggui.UI, id backend.ID) {
				u.Set(open, false)
				m.port.Post(func(u ggui.UI) { m.OpenThread(u, id) })
			})).MaxHeight(pinsMaxHeight)
		})).BindOpen(open).Name("Threads").Title("Threads").Align(widget.PopupEnd).Width(pinsWidth)
		popover.Trigger().Ghost().Size(ui.ButtonIconSmall)
		return ui.Tooltip(popover, "Threads")
	})
}

// forumPage is a forum's posts, in place of messages.
func forumPage(m *Model, forum backend.Channel) ggui.Widget {
	return widget.Column(
		widget.Padding(widget.Row(
			widget.Spacer(),
			ui.Button("New Post", func(u ggui.UI) { m.newPostDialog(u, forum) }).Leading(lucide.Plus.Icon().Size(16)),
		).Gap(12).Align(widget.AlignCenter), 12, 16),
		widget.Expanded(widget.Padding(threadList(m, forum.ID, "This forum has no posts yet.", m.OpenThread), 0, 16)),
	).Stretch()
}

// threadList lists a channel's threads. show is told the one to open.
func threadList(m *Model, channel backend.ID, empty string, show func(ggui.UI, backend.ID)) ggui.Widget {
	return ggui.Component(func(ggui.Build) ggui.Widget {
		list := ggui.State(ThreadList{}).WithEqual(func(a, b ThreadList) bool { return false })
		more := func(u ggui.UI) { m.nextThreads(u, channel, list) }
		ggui.RunAction(more)
		return ggui.View(list, func(l ThreadList) ggui.Widget {
			rows := make([]ggui.Widget, 0, len(l.Threads)+2)
			archived := false
			for _, t := range l.Threads {
				if t.Archived && !archived {
					archived = true
					rows = append(rows, widget.Padding(ui.Caption("Older"), 8, 0, 0, 0))
				}
				rows = append(rows, threadCard(m, t, func(u ggui.UI) { show(u, t.Channel.ID) }))
			}
			switch {
			case l.Loading:
				rows = append(rows, widget.Padding(widget.Row(ui.Spinner().Size(14).Name("Loading threads"), ui.Caption("Loading...")).Gap(8), 8, 0))
			case l.Err != "":
				rows = append(rows, widget.Text(l.Err).Size(13).Color(theme.Destructive), ui.Button("Retry", more).Outline())
			case len(rows) == 0:
				return widget.Padding(ui.Caption(empty), 12, 0)
			case !l.done:
				rows = append(rows, ui.Button("Show more", more).Outline())
			}
			return widget.Scroll(widget.Padding(widget.Column(rows...).Gap(8).Stretch(), 0, 0, 12, 0))
		})
	})
}

func threadCard(m *Model, t backend.Thread, open ggui.Action) ggui.Widget {
	title := []ggui.Widget{widget.Expanded(widget.Text(t.Channel.Name).Weight(ggui.WeightSemibold).NoWrap().Ellipsis())}
	if t.Channel.Unread {
		title = append(title, unreadMark(t.Channel))
	}
	parts := []ggui.Widget{widget.Row(title...).Gap(8).Align(widget.AlignCenter)}
	if t.First.ID.Valid() {
		text := previewText(m, t.First.Content)
		if text == "" && len(t.First.Attachments) > 0 {
			text = "(a file)"
		}
		parts = append(parts, widget.Text(t.First.Author.Name+": "+text).Size(13).Color(theme.MutedFg).NoWrap().Ellipsis())
	}
	foot := []string{countOf(t.Messages, "message")}
	if !t.Last.IsZero() {
		foot = append(foot, m.stamp(t.Last))
	}
	bottom := []ggui.Widget{ui.Caption(strings.Join(foot, ", ")).NoWrap()}
	for _, tag := range t.Tags {
		bottom = append(bottom, widget.Box(widget.Text(tag).Size(11).NoWrap()).Pad(1, 6).Radius(6).Fill(theme.Card))
	}
	parts = append(parts, widget.Wrap(bottom...).Gap(6))
	return ui.ButtonWith(widget.Column(parts...).Gap(4).Stretch(), open).Secondary().Start().Pad(10, 12).Name("Open " + t.Channel.Name)
}

// countOf counts things: "1 message", "2 messages".
func countOf(n int, thing string) string {
	if n == 1 {
		return "1 " + thing
	}
	return strconv.Itoa(n) + " " + thing + "s"
}

// threadChip is the way from a message to the thread started from it.
func threadChip(m *Model, ref backend.ThreadRef) ggui.Widget {
	text := ref.Name
	if ref.Messages > 0 {
		text += " (" + countOf(ref.Messages, "message") + ")"
	}
	return widget.Row(ui.ButtonWith(widget.Row(
		lucide.MessagesSquare.Icon().Size(14).Color(theme.MutedFg),
		widget.Box(widget.Text(text).Size(13).NoWrap().Ellipsis()).MaxWidth(360),
	).Gap(6).Align(widget.AlignCenter), func(u ggui.UI) { m.OpenThread(u, ref.ID) }).
		Outline().Size(ui.ButtonSmall).Name("Open thread " + ref.Name))
}

// newThreadDialog asks for the name of a thread started from a message.
func (m *Model) newThreadDialog(u ggui.UI, msg backend.Message) {
	name := ggui.State(cut(previewText(m, msg.Content), 60))
	var dialog ggui.OverlayHandle
	start := func(u ggui.UI) {
		if isBlank(u.Peek(name)) {
			return
		}
		dialog.Dismiss()
		m.StartThread(u, msg.ChannelID, backend.NewThread{Name: strings.TrimSpace(u.Peek(name)), From: msg.ID})
	}
	dialog = u.Present(ui.Dialog("New Thread", ui.TextField(name).Name("Thread name").Placeholder("Name").
		OnSubmit(func(string) { ggui.RunAction(start) })).
		Footer(ui.Button("Start Thread", start).BindDisabled(ggui.Map(name, isBlank))))
}

// newPostDialog writes a new post of a forum.
func (m *Model) newPostDialog(u ggui.UI, forum backend.Channel) {
	if m.session == nil {
		return
	}
	title, text := ggui.State(""), ggui.State("")
	chosen := ggui.State([]backend.ID(nil)).WithEqual(slices.Equal[[]backend.ID])
	var tags []ggui.Widget
	for _, t := range m.session.Tags(forum.ID) {
		if t.Moderated {
			continue
		}
		on := ggui.Map(chosen, func(ids []backend.ID) bool { return slices.Contains(ids, t.ID) })
		toggle := func(u ggui.UI) {
			ids := slices.Clone(u.Peek(chosen))
			if i := slices.Index(ids, t.ID); i >= 0 {
				ids = slices.Delete(ids, i, i+1)
			} else if len(ids) < 5 { // as many as Discord takes
				ids = append(ids, t.ID)
			}
			u.Set(chosen, ids)
		}
		tags = append(tags, ggui.View(on, func(on bool) ggui.Widget {
			b := ui.Button(t.Name, toggle).Size(ui.ButtonSmall).Name("Tag " + t.Name).Selected(on)
			if !on {
				b = b.Outline()
			}
			return b
		}))
	}
	parts := []ggui.Widget{
		ui.TextField(title).Name("Title").Placeholder("Title"),
		ui.TextField(text).Multiline().Lines(6).Name("Post").Placeholder("What do you want to say?"),
	}
	if len(tags) > 0 {
		parts = append(parts, widget.Wrap(tags...).Gap(6))
	}
	var dialog ggui.OverlayHandle
	blank := ggui.Combine(title, text, func(a, b string) bool { return isBlank(a) || isBlank(b) })
	dialog = u.Present(ui.Dialog("New Post in "+forum.Name, widget.Column(parts...).Gap(12).Stretch()).Width(520).
		Footer(ui.Button("Post", func(u ggui.UI) {
			dialog.Dismiss()
			m.StartThread(u, forum.ID, backend.NewThread{
				Name: strings.TrimSpace(u.Peek(title)), Content: strings.TrimSpace(u.Peek(text)), Tags: u.Peek(chosen),
			})
		}).Name("Send post").BindDisabled(blank)))
}

// cut shortens text to at most n characters.
func cut(text string, n int) string {
	if r := []rune(text); len(r) > n {
		return strings.TrimSpace(string(r[:n]))
	}
	return text
}

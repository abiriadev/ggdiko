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

// threadShown is what the header's menus need of the thread shown.
type threadShown struct {
	id, guild backend.ID
	joined    bool
	post      bool
}

// shownThread follows the thread shown, or the zero value elsewhere.
func shownThread(m *Model) ggui.Source[threadShown] {
	return ggui.Map(m.Current, func(c backend.Channel) threadShown {
		if c.Kind != backend.KindThread {
			return threadShown{}
		}
		return threadShown{c.ID, c.GuildID, c.Joined, c.Post}
	})
}

// follow is the menu's entry that puts the account in a thread or takes
// it out, in Discord's words: a post of a forum is followed, a thread
// joined.
func (t threadShown) follow(m *Model) ui.MenuEntry {
	label := "Join Thread"
	switch {
	case t.post && t.joined:
		label = "Unfollow Post"
	case t.post:
		label = "Follow Post"
	case t.joined:
		label = "Leave Thread"
	}
	return ui.MenuItem(label, func(u ggui.UI) { m.JoinThread(u, !t.joined) })
}

// threadMore is the header's menu of a thread, as Discord's: it joins or
// leaves it, goes to its first message, and copies where it is.
func threadMore(m *Model) ggui.Widget {
	return ggui.View(shownThread(m), func(t threadShown) ggui.Widget {
		if !t.id.Valid() {
			return ggui.Empty()
		}
		top := ui.MenuItem("Jump To Top", func(u ggui.UI) { m.JumpToTop(u) })
		where := "https://discord.com/channels/" + t.guild.String() + "/" + t.id.String()
		link := ui.MenuItem("Copy Link", func(ggui.UI) { ggui.CurrentClipboard().Write(where) })
		// Discord has what joins a thread first, and what leaves it after
		// the rest.
		entries := []ui.MenuEntry{t.follow(m), ui.MenuSeparator(), top, ui.MenuSeparator(), link}
		if t.joined {
			entries = []ui.MenuEntry{top, ui.MenuSeparator(), t.follow(m), ui.MenuSeparator(), link}
		}
		menu := ui.MenuWith(lucide.Ellipsis.Icon().Size(20).Color(subtleColor), m.withID(entries, "Copy Thread ID", t.id)...).Name("More")
		menu.Trigger().Ghost().Size(ui.ButtonIconSmall)
		return ui.Tooltip(menu, "More")
	})
}

// threadBell is the header's notification menu of a thread: a bell struck
// through while the account is not in it, as Discord's.
func threadBell(t threadShown, m *Model) ggui.Widget {
	icon := lucide.BellOff
	if t.joined {
		icon = lucide.Bell
	}
	menu := ui.MenuWith(icon.Icon().Size(20).Color(subtleColor), t.follow(m)).Name("Notification Settings")
	menu.Trigger().Ghost().Size(ui.ButtonIconSmall)
	return ui.Tooltip(menu, "Notification Settings")
}

// threadsButton is the header's button that lists the shown channel's
// threads. In a thread it is the menu that joins or leaves it.
func threadsButton(m *Model) ggui.Widget {
	type state struct {
		kind   backend.ChannelKind
		thread threadShown
	}
	return ggui.View(ggui.Map(m.Current, func(c backend.Channel) state {
		return state{c.Kind, threadShown{c.ID, c.GuildID, c.Joined, c.Post}}
	}), func(s state) ggui.Widget {
		switch s.kind {
		case backend.KindThread:
			return threadBell(s.thread, m)
		case backend.KindText, backend.KindAnnouncement:
		default:
			return ggui.Empty()
		}
		open := m.ThreadsOpen
		popover := ui.PopoverWith(lucide.MessagesSquare.Icon().Size(20).Color(subtleColor), ggui.If(open, func() ggui.Widget {
			// As Discord's: its name, a field to find a thread by its
			// name, and what starts one.
			query, filter := ggui.State(""), ggui.State(postFilter{})
			find := widget.Box(widget.Row(
				lucide.Search.Icon().Size(16).Color(theme.MutedFg),
				widget.Expanded(widget.TextInput(query).Lines(1).Name("Search threads").Placeholder("Search for Thread Name").
					Style(ggui.TextStyle{Size: 14}).OnChange(func(q string) { ggui.RunAction(ggui.SetTo(filter, postFilter{query: q})) })),
			).Gap(8).Align(widget.AlignCenter)).Height(32).Pad(0, 8).Radius(8).Fill(theme.Bg).Border(1, theme.Border)
			head := widget.Box(widget.Row(
				lucide.MessagesSquare.Icon().Size(20).Color(theme.MutedFg),
				widget.Text("Threads").Size(16).Weight(ggui.WeightSemibold).NoWrap(),
				widget.EmptyBox().Size(1, 24).Fill(theme.Border),
				widget.Expanded(find),
				ui.Button("Create", func(u ggui.UI) {
					u.Set(open, false)
					m.port.Post(func(u ggui.UI) { m.newThreadDialog(u, backend.Message{ChannelID: s.thread.id}) })
				}).Size(ui.ButtonSmall).Name("Create Thread"),
			).Gap(12).Align(widget.AlignCenter)).Height(48).Pad(0, 16)
			return widget.Column(
				head,
				ui.Divider(),
				widget.Box(widget.Padding(threadList(m, s.thread.id, "This channel has no threads.", filter, func(u ggui.UI, id backend.ID) {
					u.Set(open, false)
					m.port.Post(func(u ggui.UI) { m.OpenThread(u, id) })
				}), 8, 16, 16, 16)).MaxHeight(pinsMaxHeight),
			).Stretch()
		})).BindOpen(open).Name("Threads").Align(widget.PopupEnd).Width(threadsWidth).Pad(0)
		popover.Trigger().Ghost().Size(ui.ButtonIconSmall)
		return ui.Tooltip(popover, "Threads")
	})
}

// postFilter is which of a forum's posts are listed, and in what order.
type postFilter struct {
	// query is what a post's title must hold, and tags, each ended by a
	// newline, those of which it must carry one.
	query, tags string
	// byDate lists the posts as they were made, not as they were last
	// answered.
	byDate bool
}

func (f postFilter) has(tag string) bool { return strings.Contains(f.tags, tag+"\n") }

// shows reports whether a post is one the filter lists.
func (f postFilter) shows(t backend.Thread) bool {
	if q := strings.ToLower(strings.TrimSpace(f.query)); q != "" && !strings.Contains(strings.ToLower(t.Channel.Name), q) {
		return false
	}
	return f.tags == "" || slices.ContainsFunc(t.Tags, f.has)
}

// forumPage is a forum's posts, in place of messages, under what finds
// and orders them.
func forumPage(m *Model, forum backend.Channel) ggui.Widget {
	return ggui.Component(func(ggui.Build) ggui.Widget {
		query := ggui.State("")
		filter := ggui.State(postFilter{})
		typed := func(q string) { ggui.RunAction(func(u ggui.UI) { f := u.Peek(filter); f.query = q; u.Set(filter, f) }) }
		search := widget.Box(widget.Row(
			lucide.Search.Icon().Size(20).Color(subtleColor),
			widget.Expanded(widget.TextInput(query).Lines(1).Name("Search posts").Placeholder("Search or create a post...").
				Style(ggui.TextStyle{Size: 16}).OnChange(typed)),
			ui.Button("New Post", func(u ggui.UI) { m.newPostDialog(u, forum) }).Leading(lucide.MessageCircle.Icon().Size(16)).Size(ui.ButtonSmall),
		).Gap(10).Align(widget.AlignCenter)).Height(48).Pad(0, 8, 0, 12).Radius(8).Fill(theme.Bg).Border(1, theme.Border)

		order := ui.MenuWith(widget.Row(
			lucide.ArrowUpDown.Icon().Size(14).Color(subtleColor),
			widget.Text("Sort & View").Size(13).Weight(ggui.WeightMedium).NoWrap(),
			lucide.ChevronDown.Icon().Size(14).Color(subtleColor),
		).Gap(6).Align(widget.AlignCenter),
			ui.MenuItem("Recently Active", func(u ggui.UI) { f := u.Peek(filter); f.byDate = false; u.Set(filter, f) }),
			ui.MenuItem("Date Posted", func(u ggui.UI) { f := u.Peek(filter); f.byDate = true; u.Set(filter, f) }),
		).Name("Sort & View")
		bar := []ggui.Widget{order}
		var tags []backend.Tag
		if m.session != nil {
			tags = m.session.Tags(forum.ID)
		}
		if len(tags) > 0 {
			bar = append(bar, widget.EmptyBox().Size(1, 24).Fill(theme.Border))
		}
		for _, t := range tags {
			on := ggui.Map(filter, func(f postFilter) bool { return f.has(t.Name) })
			bar = append(bar, ui.ButtonWith(tagFace(t.Name, t.Emoji, 13), func(u ggui.UI) {
				f := u.Peek(filter)
				if f.has(t.Name) {
					f.tags = strings.Replace(f.tags, t.Name+"\n", "", 1)
				} else {
					f.tags += t.Name + "\n"
				}
				u.Set(filter, f)
			}).Outline().Size(ui.ButtonSmall).Radius(16).BindSelected(on).Name("Posts tagged "+t.Name))
		}
		return widget.Column(
			widget.Padding(widget.Column(
				search,
				// Room under the tags for the bar that scrolls them.
				widget.Scroll(widget.Padding(widget.Row(bar...).Gap(8).Align(widget.AlignCenter), 0, 0, 10, 0)).Horizontal(),
			).Gap(12).Stretch(), 16, 16, 2, 16),
			// The post is opened from the window, not from its card: what the
			// card starts ends with the forum's page, and the post would wait
			// for its messages for good.
			widget.Expanded(widget.Padding(threadList(m, forum.ID, "This forum has no posts yet.", filter, func(_ ggui.UI, id backend.ID) {
				m.port.Post(func(u ggui.UI) { m.OpenThread(u, id) })
			}), 0, 16)),
		).Stretch()
	})
}

// tagFace is a forum's tag: its emoji, if it has one, and its name.
func tagFace(name string, emoji backend.Emoji, size float64) ggui.Widget {
	text := widget.Text(name).Size(size).Weight(ggui.WeightMedium).NoWrap()
	if emoji.Name == "" && !emoji.ID.Valid() {
		return text
	}
	return widget.Row(emojiGlyph(emoji, size), text).Gap(4).Align(widget.AlignCenter)
}

// threadList lists a channel's threads. show is told the one to open.
func threadList(m *Model, channel backend.ID, empty string, filter ggui.Source[postFilter], show func(ggui.UI, backend.ID)) ggui.Widget {
	return ggui.Component(func(ggui.Build) ggui.Widget {
		list := ggui.State(ThreadList{}).WithEqual(func(a, b ThreadList) bool { return false })
		more := func(u ggui.UI) { m.nextThreads(u, channel, list) }
		ggui.RunAction(more)
		return ggui.View(filter, func(f postFilter) ggui.Widget {
			return ggui.View(list, func(l ThreadList) ggui.Widget { return threadRows(m, l, f, empty, more, show) })
		})
	})
}

// threadRows are the threads of a list that a filter lets through.
func threadRows(m *Model, l ThreadList, f postFilter, empty string, more ggui.Action, show func(ggui.UI, backend.ID)) ggui.Widget {
	{
		{
			rows := make([]ggui.Widget, 0, len(l.Threads)+2)
			archived := false
			// What a forum pins is first, whenever it was last answered,
			// and the rest as they were last answered.
			threads := slices.DeleteFunc(slices.Clone(l.Threads), func(t backend.Thread) bool { return !f.shows(t) })
			slices.SortStableFunc(threads, func(a, b backend.Thread) int {
				switch {
				case a.Pinned != b.Pinned && a.Pinned:
					return -1
				case a.Pinned != b.Pinned:
					return 1
				case a.Archived != b.Archived && b.Archived:
					return -1
				case a.Archived != b.Archived:
					return 1
				}
				if f.byDate {
					// A post made later has the greater ID.
					switch {
					case a.Channel.ID > b.Channel.ID:
						return -1
					case a.Channel.ID < b.Channel.ID:
						return 1
					}
					return 0
				}
				return b.Last.Compare(a.Last)
			})
			// A channel's threads are headed as Discord heads them: how
			// many are active, and then the older ones.
			posts := slices.ContainsFunc(threads, func(t backend.Thread) bool { return t.Channel.Post })
			heading := func(text string) ggui.Widget {
				return widget.Padding(widget.Text(text).Size(14).Weight(ggui.WeightMedium).Color(theme.MutedFg), 4, 0, 0, 0)
			}
			if active := len(threads) - len(slices.DeleteFunc(slices.Clone(threads), func(t backend.Thread) bool { return !t.Archived })); !posts && active > 0 {
				rows = append(rows, heading(countOf(active, "active thread")))
			}
			for _, t := range threads {
				if t.Pinned {
					rows = append(rows, threadCard(m, t, func(u ggui.UI) { show(u, t.Channel.ID) }))
					continue
				}
				if t.Archived && !archived {
					archived = true
					rows = append(rows, heading("older threads"))
				}
				rows = append(rows, threadCard(m, t, func(u ggui.UI) { show(u, t.Channel.ID) }))
			}
			switch {
			case l.Loading:
				rows = append(rows, widget.Padding(widget.Row(ui.Spinner().Size(14).Name("Loading threads"), ui.Caption("Loading...")).Gap(8), 8, 0))
			case l.Err != "":
				rows = append(rows, widget.Text(l.Err).Size(13).Color(theme.Destructive), ui.Button("Retry", more).Outline())
			case len(rows) == 0 && len(l.Threads) > 0 && l.done:
				return widget.Padding(ui.Caption("No posts match."), 12, 0)
			case len(rows) == 0 && l.done:
				return widget.Padding(ui.Caption(empty), 12, 0)
			case !l.done:
				rows = append(rows, ui.Button("Show more", more).Outline())
			}
			return widget.Scroll(widget.Padding(widget.Column(rows...).Gap(8).Stretch(), 0, 0, 12, 0))
		}
	}
}

// threadCard is one thread of a list. A forum's post is laid out as
// Discord's: its tags, its title, how it begins, then how it was answered.
func threadCard(m *Model, t backend.Thread, open ggui.Action) ggui.Widget {
	var parts []ggui.Widget
	if len(t.Tags) > 0 || t.Pinned {
		var tags []ggui.Widget
		if t.Pinned {
			tags = append(tags, widget.Box(widget.Center(lucide.Pin.Icon().Size(12).Color(badgeText))).Size(22, 22).Radius(11).Fill(blurple))
		}
		emoji := map[string]backend.Emoji{}
		if m.session != nil {
			for _, tag := range m.session.Tags(t.Channel.ParentID) {
				emoji[tag.Name] = tag.Emoji
			}
		}
		for _, tag := range t.Tags {
			tags = append(tags, widget.Box(tagFace(tag, emoji[tag], 12)).Pad(2, 8).Radius(11).Fill(theme.Card).Border(1, theme.Border))
		}
		parts = append(parts, widget.Wrap(tags...).Gap(6).RunGap(4))
	}
	title := []ggui.Widget{widget.Expanded(widget.Text(t.Channel.Name).Size(16).Weight(ggui.WeightSemibold).Color(strongColor).NoWrap().Ellipsis())}
	if t.Channel.Unread {
		title = append(title, unreadMark(t.Channel))
	}
	parts = append(parts, widget.Row(title...).Gap(8).Align(widget.AlignCenter))
	var thumb backend.Picture
	if t.First.ID.Valid() {
		text := previewText(m, t.First.Content)
		if text == "" && len(t.First.Attachments) > 0 {
			text = "(a file)"
		}
		parts = append(parts, widget.RichText(
			widget.Span(t.First.Author.Name+": ").Weight(ggui.WeightMedium).Color(strongColor),
			widget.Span(text),
		).Size(13).Color(theme.MutedFg).NoWrap().Ellipsis())
		thumb = postPicture(t.First)
	}
	var foot []ggui.Widget
	if len(t.First.Reactions) > 0 {
		// The most given answer stands for them all.
		top := slices.MaxFunc(t.First.Reactions, func(a, b backend.Reaction) int { return a.Count - b.Count })
		foot = append(foot, widget.Box(widget.Row(
			emojiGlyph(top.Emoji, 14),
			widget.Text(strconv.Itoa(top.Count)).Size(12).Weight(ggui.WeightMedium).Color(subtleColor).NoWrap(),
		).Gap(6).Align(widget.AlignCenter)).Pad(2, 8).Radius(8).Fill(theme.Card))
	}
	foot = append(foot, widget.Row(
		lucide.MessageCircle.Icon().Size(13).Color(theme.MutedFg),
		ui.Caption(countOf(t.Messages, "message")).NoWrap(),
	).Gap(4).Align(widget.AlignCenter))
	if !t.Last.IsZero() {
		foot = append(foot, widget.EmptyBox().Size(3, 3).Radius(2).Fill(theme.Border), ui.Caption(shortAgo(t.Last, m.Now())).NoWrap())
	}
	parts = append(parts, widget.Row(foot...).Gap(8).Align(widget.AlignCenter))
	var card ggui.Widget = widget.Column(parts...).Gap(6).Stretch()
	if thumb.URL != "" {
		card = widget.Row(
			widget.Expanded(card),
			widget.Box(widget.AsyncImage(backend.Resized(thumb.URL, 2*postThumb, 2*postThumb)).Loader(loadImage).
				Size(postThumb, postThumb).Fit(ggui.FitCover).Placeholder(widget.EmptyBox().Size(postThumb, postThumb).Fill(theme.Muted))).
				Size(postThumb, postThumb).Radius(8).Clip(),
		).Gap(12).Align(widget.AlignCenter)
	}
	// Some of those in a thread are at the end of its card, and how many
	// more there are.
	if n := len(t.People); n > 0 && !t.Channel.Post && thumb.URL == "" {
		const most = 5
		faces := make([]ggui.Widget, 0, most+1)
		for _, who := range t.People[:min(n, most)] {
			faces = append(faces, picture(who.AvatarURL, who.Name, 24, 12))
		}
		if more := max(t.Members, n) - min(n, most); more > 0 {
			faces = append(faces, widget.Box(widget.Center(widget.Text("+"+strconv.Itoa(more)).Size(11).Weight(ggui.WeightSemibold).NoWrap())).
				Height(24).MinWidth(24).Pad(0, 6).Radius(12).Fill(theme.Muted))
		}
		card = widget.Row(widget.Expanded(card), widget.Row(faces...).Gap(-6).Align(widget.AlignCenter)).Gap(12).Align(widget.AlignCenter)
	}
	// A card has a line around it, as Discord's has.
	return ui.ButtonWith(card, open).Outline().Start().Pad(12, 12).Radius(8).Name("Open " + t.Channel.Name)
}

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

// shortAgo says how long ago t was, as a forum's list does: "2h ago",
// "6d ago", and a date for what is older than a month.
func shortAgo(t, now time.Time) string {
	d := now.Sub(t)
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d/time.Minute))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh ago", int(d/time.Hour))
	case d < 30*24*time.Hour:
		return fmt.Sprintf("%dd ago", int(d/(24*time.Hour)))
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
		ui.TextField(name).Name("Thread name").Placeholder("New Thread").OnSubmit(func(string) { ggui.RunAction(start) }),
	}
	if alone {
		off = ggui.Derived(func(r ggui.Read) bool { return isBlank(r.Get(name)) || isBlank(r.Get(text)) })
		body = append(body,
			ui.Caption("Starter Message"),
			ui.TextField(text).Name("Starter message").Placeholder("Enter a message to start the conversation!").Lines(3),
		)
	}
	dialog = u.Present(ui.Dialog("New Thread", widget.Column(body...).Gap(8).Stretch()).Name("New Thread").
		Footer(ui.Button("Create Thread", start).BindDisabled(off).Name("Start Thread")))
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

package app

import (
	"context"
	"image/color"
	"math"
	"slices"
	"strconv"
	"time"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/icons"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// The sizes of the inbox, as Discord's are measured.
const (
	inboxWidth = 562.0
	// inboxHead is how tall what is over its list is.
	inboxHead = 103.0
	// inboxChannels is how many unread channels the inbox lists, and
	// inboxMessages how many messages of each.
	inboxChannels = 10
	inboxMessages = 25
)

// inboxButton is the header's button that opens the inbox: what is unread
// and where the account was mentioned, wherever it is.
func inboxButton(m *Model) ggui.Widget {
	open := m.inboxOpen
	popover := ui.PopoverWith(glyph("inbox", 18), ggui.If(open, func() ggui.Widget {
		return inboxPanel(m, ggui.SetTo(open, false), func(u ggui.UI, guild, channel, message backend.ID) {
			u.Set(open, false)
			// On the client's own port: the panel is gone by then.
			m.port.Post(func(u ggui.UI) { m.goTo(u, guild, channel, message) })
		})
	})).BindOpen(open).Name("Inbox").Align(widget.PopupEnd).AlignOffset(-1).Gap(8).Width(inboxWidth).Pad(0)
	popover.Trigger().BindVariant(litWhile(open, titleTool)).Size(tool24)
	return ui.Tooltip(popover, "Inbox")
}

// unreadPlace is a channel with something unread in it.
type unreadPlace struct {
	guild   backend.Guild
	channel backend.Channel
}

// rank is how soon a channel with something unread is listed: direct
// messages first, then where the account is mentioned, then by what it is
// told of there and how old that is.
func (p unreadPlace) rank(m *Model) int {
	c := p.channel
	old := 24 * time.Hour
	switch last := m.Now().Sub(m.session.LastActivity(c.ID)); {
	case p.guild.ID == backend.Home:
		return 1
	case c.Mentions > 0:
		return 2
	case last > 10*old:
		return rankOld
	case last > 2*old:
		return 6
	}
	told := backend.Notify(0)
	if c.Kind == backend.KindThread {
		told = m.threadTold(c)
	} else {
		told = m.toldOf(c)
	}
	switch told {
	case backend.NotifyAll:
		return 4
	case backend.NotifyNothing:
		return rankQuiet
	}
	return 5
}

// The ranks that have a line with words over them.
const (
	rankQuiet = 7
	rankOld   = 8
)

// unreadPlaces are the channels with something unread, those first that
// matter most.
func (m *Model) unreadPlaces() []unreadPlace {
	if m.session == nil {
		return nil
	}
	var out []unreadPlace
	add := func(g backend.Guild) {
		for _, c := range m.session.Channels(g.ID) {
			if c.Unread && c.Kind.Readable() {
				out = append(out, unreadPlace{g, c})
			}
		}
	}
	add(backend.Guild{ID: backend.Home, Name: "Direct Messages"})
	for _, g := range m.guilds {
		// Only a server with something unread is asked for its channels.
		if g.Unread || g.Mentions > 0 {
			add(g)
		}
	}
	ranks := map[backend.ID]int{}
	for _, p := range out {
		ranks[p.channel.ID] = p.rank(m)
	}
	slices.SortStableFunc(out, func(a, b unreadPlace) int { return ranks[a.channel.ID] - ranks[b.channel.ID] })
	return out[:min(len(out), inboxChannels)]
}

// The tabs of the inbox.
const (
	inboxUnreads = iota
	inboxMentions
	inboxBookmarks
	inboxReminders
	inboxScheduled
)

// inboxTabs is the line of tabs: each as wide as the others, and the one
// shown with a bar under it.
func inboxTabs(at *ggui.StateValue[int]) ggui.Widget {
	return ggui.View(at, func(now int) ggui.Widget {
		var tabs []ggui.Widget
		for i, name := range []string{"Unreads", "Mentions", "Bookmarks", "Reminders", "Scheduled"} {
			look, bar := inboxTabLook, widget.EmptyBox().Height(2)
			if i == now {
				look = inboxTabShown
			}
			// The bar is there under the pointer too.
			over := ggui.State(false)
			bar.BindFill(ggui.Map(over, func(over bool) color.Color {
				if over || i == now {
					return textBrand
				}
				return color.Transparent
			})).Radius(1)
			tabs = append(tabs, widget.Expanded(widget.Within(widget.Column(
				widget.Box(ui.ButtonWith(widget.Padding(widget.Center(widget.Text(name).LineHeight(20.0/14).Weight(ggui.WeightSemibold).NoWrap()), 0, 0, 14, 0), ggui.SetTo(at, i)).Name(name).Variant(look).Size(inboxTabSize).Selected(i == now)).Height(34),
				bar,
			).Stretch()).OnHover(func(on bool) { ggui.RunAction(ggui.SetTo(over, on)) })))
		}
		return widget.Row(tabs...).Gap(24)
	})
}

var (
	inboxTabLook = buttonLook("inbox-tab", func(*theme.Theme) ui.ButtonStyle {
		return ui.ButtonStyle{Label: subtleColor, HoverLabel: strongColor}
	})
	inboxTabShown = buttonLook("inbox-tab-shown", func(*theme.Theme) ui.ButtonStyle {
		return ui.ButtonStyle{Label: textBrand, HoverLabel: strongColor}
	})
	inboxTabSize = ui.NewVariant("inbox-tab", func(*theme.Theme) ui.ButtonSize {
		return ui.ButtonSize{Height: 34, Radius: 4, TextSize: 14, LineHeight: 18.0 / 14}
	})
)

// inboxEmpty stands in a tab with nothing in it: a sign, a line, and how
// something gets there.
func inboxEmpty(sign ggui.Widget, title string, text ...widget.TextSpan) ggui.Widget {
	spark := func(size float64, c color.Color) ggui.Widget {
		return widget.SVGFrom(art("spark")).Size(size, size).Color(c)
	}
	mark := widget.Box(widget.Stack(
		widget.Center(widget.Box(widget.Center(sign)).Size(80, 80).Radius(40).Fill(theme.Sidebar)),
		widget.Align(spark(18, color.NRGBA{0xff, 0xc6, 0x2b, 0xff})).Bottom().Left(),
		widget.Align(spark(20, color.NRGBA{0x84, 0xf2, 0xf0, 0xff})).Top().Right(),
	)).Size(108, 84)
	return widget.Padding(widget.Center(widget.Column(
		mark,
		widget.Padding(widget.Text(title).Size(24).LineHeight(32.0/24).Weight(ggui.WeightSemibold).Color(strongColor).Align(0.5), 24, 0, 8, 0),
		widget.RichText(text...).Size(14).LineHeight(18.0/14).Color(subtleColor).Align(0.5),
	).Align(widget.AlignCenter)), 64, 16, 96, 16)
}

// inboxTool is a button of the inbox's.
func inboxTool(icon ggui.Widget, act ggui.Action) *ui.ButtonWidget {
	return ui.ButtonWith(icon, act).Secondary().Size(tool32)
}

// inboxCard is a place with something of it: its server's picture, its
// name with where it is under it, buttons, and what of it there is. With
// counted the mentions in it are counted beside the name.
func inboxCard(m *Model, guild, channel backend.ID, counted bool, body ggui.Widget, tools ...ggui.Widget) ggui.Widget {
	var g backend.Guild
	var c backend.Channel
	where := ""
	if m.session != nil {
		for _, have := range m.guilds {
			if have.ID == guild {
				g = have
			}
		}
		if !guild.Valid() {
			guild = backend.Home
		}
		all := m.session.Channels(guild)
		for _, have := range all {
			if have.ID == channel {
				c = have
			}
		}
		where = g.Name
		for _, have := range all {
			if c.ParentID.Valid() && have.ID == c.ParentID {
				where += " \u203a " + have.Name
			}
		}
	}
	if !c.ID.Valid() {
		c = backend.Channel{ID: channel, Name: m.channelName(channel), Kind: backend.KindText}
	}
	name := ggui.Widget(widget.Text(c.Name).Size(16).LineHeight(1.25).Weight(ggui.WeightSemibold).Color(strongColor).NoWrap().Ellipsis())
	parts := []ggui.Widget{picture(c.IconURL, c.Name, 32, 8)}
	if guild != backend.Home {
		count := ggui.Empty()
		if c.Mentions > 0 && counted {
			count = widget.Padding(mentionBadge(c.Mentions), 0, 0, 0, 4)
		}
		named := widget.Row(markOf(c, 12, subtleColor), widget.Flexible(name), count).Gap(4).Align(widget.AlignCenter)
		parts[0] = serverFace(cmp(c.IconURL, g.IconURL), cmp(g.Name, c.Name), 32, 8)
		name = widget.Column(
			named,
			widget.Text(where).Size(12).LineHeight(16.0/12).Color(theme.Fg).NoWrap().Ellipsis(),
		).Stretch()
		parts = append(parts, lucide.ChevronRight.Icon().Size(12).Color(subtleColor))
	}
	parts = append(append(parts, widget.Expanded(name)), tools...)
	return widget.Box(widget.Column(
		widget.Box(widget.Row(parts...).Gap(8).Align(widget.AlignCenter)).Height(60).Pad(0, 12),
		body,
	).Stretch()).Radius(12).Fill(theme.Popover).Border(1, theme.Border).Clip()
}

// inboxHeight is how tall the list in the inbox may be under its head: more
// of a low window than of a tall one.
func (m *Model) inboxHeight() ggui.Source[float64] {
	return ggui.Map(m.window, func(s ggui.Size) float64 {
		part := .7
		switch {
		case s.H <= 700:
			part = .85
		case s.H <= 800:
			part = .8
		}
		return math.Round(s.H*part) - inboxHead
	})
}

// inboxPanel is the inbox. show is told the message to go to, and shut
// closes the panel.
func inboxPanel(m *Model, shut ggui.Action, show func(u ggui.UI, guild, channel, message backend.ID)) ggui.Widget {
	return ggui.Component(func(ggui.Build) ggui.Widget {
		at := ggui.State(inboxUnreads)
		which := ggui.State(backend.MentionFilter{Everyone: true, Roles: true})
		// read are the places marked read from here, which leave the list.
		read := ggui.State(map[backend.ID]bool{}).WithEqual(func(a, b map[backend.ID]bool) bool { return false })
		places := m.unreadPlaces()
		leave := func(u ggui.UI, ids ...backend.ID) {
			hidden := u.Peek(read)
			for _, id := range ids {
				hidden[id] = true
			}
			u.Set(read, hidden)
		}

		tools := ggui.View(at, func(now int) ggui.Widget {
			switch now {
			case inboxUnreads:
				return ui.Tooltip(inboxTool(glyph("check-all", 16), func(u ggui.UI) {
					m.confirmAllRead(u, func(u ggui.UI) {
						var ids []backend.ID
						for _, p := range places {
							ids = append(ids, p.channel.ID)
						}
						m.MarkAllRead(u, ids...)
						leave(u, ids...)
					})
				}).Name("Mark All as Read"), "Mark All as Read")
			case inboxMentions:
				return mentionFilter(m, which)
			}
			return widget.EmptyBox()
		})
		asked := ggui.View(ggui.Map(m.Contacts, incoming), func(n int) ggui.Widget {
			if n == 0 {
				return ui.Tooltip(widget.Box(ui.ButtonWith(glyph("person", 16), func(u ggui.UI) {
					shut(u)
					m.port.Post(m.showRequests)
				}).Secondary().Pad(0, 9).Name("View Friend Requests, 0")).Height(34), "View Friend Requests")
			}
			count := widget.Box(widget.Center(widget.Text(strconv.Itoa(n)).Size(12).LineHeight(16.0/12).Weight(ggui.WeightSemibold).NoWrap())).
				Height(16).MinWidth(16).Pad(0, 5).Radius(8).Fill(theme.Muted)
			return ui.Tooltip(widget.Box(ui.ButtonWith(widget.Row(glyph("person", 18), count).Gap(8).Align(widget.AlignCenter), func(u ggui.UI) {
				shut(u)
				m.port.Post(m.showRequests)
			}).Secondary().Pad(0, 11).Name("View Friend Requests, "+strconv.Itoa(n))).Height(34), "View Friend Requests")
		})
		head := widget.Box(widget.Row(
			glyph("inbox", 20),
			widget.Expanded(widget.Text("Inbox").Size(20).LineHeight(1.2).Weight(ggui.WeightSemibold).Color(strongColor).NoWrap()),
			tools, asked,
		).Gap(8).Align(widget.AlignCenter)).Height(66).Pad(0, 16)

		list := func(rows []ggui.Widget) ggui.Widget {
			return capped(widget.Scroll(widget.Padding(widget.Column(rows...).Gap(16).Stretch(), 16)), m.inboxHeight())
		}
		sign := func(icon *icons.Widget) ggui.Widget { return icon.Size(40).Color(theme.MutedFg) }
		bold := func(s string) widget.TextSpan { return widget.Span(s).Weight(ggui.WeightSemibold) }

		page := ggui.View(at, func(now int) ggui.Widget {
			switch now {
			case inboxMentions:
				return ggui.View(which, func(f backend.MentionFilter) ggui.Widget { return mentionList(m, f, show, list) })
			case inboxBookmarks:
				return savedList(m, false, show, inboxEmpty(sign(lucide.Bookmark.Icon()), "Collect your favorite memories",
					widget.Span("Right-click any message and pick "), bold("Bookmark Message"), widget.Span(". Find it here, for your eyes only.")), list)
			case inboxReminders:
				return savedList(m, true, show, inboxEmpty(sign(lucide.AlarmClock.Icon()), "Stay organized, never forget a follow-up",
					widget.Span("Right-click any message and pick "), bold("Create Reminder"), widget.Span(". We'll nudge you here when it's due.")), list)
			case inboxScheduled:
				return scheduledList(m, inboxEmpty(sign(lucide.CalendarClock.Icon()), "Send it at the perfect moment",
					widget.Span("Draft your message then click the plus button and pick "), bold("Schedule Message"),
					widget.Span(" to choose when to send. We'll handle the rest.")), list)
			}
			return ggui.View(read, func(hidden map[backend.ID]bool) ggui.Widget {
				var rows []ggui.Widget
				over := 0
				for _, p := range places {
					if !hidden[p.channel.ID] {
						if rank := p.rank(m); rank != over {
							switch over = rank; rank {
							case rankOld:
								rows = append(rows, widget.Padding(wordRule("Messages older than 10 days", theme.Card), 32, 0, 16, 0))
							case rankQuiet:
								rows = append(rows, widget.Padding(wordRule("Notifications disabled", theme.Card), 32, 0, 16, 0))
							}
						}
						rows = append(rows, unreadCard(m, p, show, func(u ggui.UI) { leave(u, p.channel.ID) }))
					}
				}
				if len(rows) == 0 {
					return inboxEmpty(glyph("inbox", 40).Color(theme.MutedFg), "You're all caught up!",
						widget.Span("Unread messages from all your unmuted channels will show up here."))
				}
				return list(rows)
			})
		})
		return widget.Box(widget.Column(head, inboxTabs(at), ui.Divider(), page).Stretch()).Radius(8).Clip().Fill(theme.Card)
	})
}

// confirmAllRead asks before all that is unread is marked read, which
// cannot be taken back, but with Shift held.
func (m *Model) confirmAllRead(u ggui.UI, act ggui.Action) {
	if ggui.CurrentMods().Shift {
		act(u)
		return
	}
	var shown ggui.OverlayHandle
	shown = modal{
		title: "Mark all as read?", near: true, sure: true,
		body: widget.Text("This will mark all your unmuted channels as read. Are you sure you want to continue?").Size(14).LineHeight(18.0 / 14),
		buttons: []*ui.ButtonWidget{
			ui.Button("Cancel", func(ggui.UI) { shown.Dismiss() }).Secondary(),
			ui.Button("Mark As Read", func(ggui.UI) {
				shown.Dismiss()
				m.port.Post(act)
			}),
		},
	}.show(u)
}

// showRequests goes to the friend requests.
func (m *Model) showRequests(u ggui.UI) {
	m.SelectGuild(u, backend.Home)
	u.Set(m.Page, PageFriends)
	for i, t := range friendsTabs {
		if t.label == "Pending" {
			u.Set(m.FriendsTab, i)
		}
	}
}

// mentionFilter is the menu of which mentions to list.
func mentionFilter(m *Model, which *ggui.StateValue[backend.MentionFilter]) ggui.Widget {
	check := func(label string, get func(backend.MentionFilter) bool, set func(*backend.MentionFilter, bool)) ui.MenuEntry {
		return ui.MenuCheck(label, ggui.Bind(func(r ggui.Read) bool { return get(r.Get(which)) }, func(u ggui.UI, on bool) {
			f := u.Peek(which)
			set(&f, on)
			u.Set(which, f)
		}))
	}
	entries := []ui.MenuEntry{
		check("Include @everyone mentions", func(f backend.MentionFilter) bool { return f.Everyone }, func(f *backend.MentionFilter, on bool) { f.Everyone = on }),
		check("Include @role mentions", func(f backend.MentionFilter) bool { return f.Roles }, func(f *backend.MentionFilter, on bool) { f.Roles = on }),
	}
	// Only from a server is there one to keep to.
	var guild backend.ID
	ggui.RunAction(func(u ggui.UI) { guild = u.Peek(m.Guild) })
	if guild != backend.Home {
		entries = append(entries, check("Include all servers", func(f backend.MentionFilter) bool { return !f.Guild.Valid() }, func(f *backend.MentionFilter, on bool) {
			f.Guild = guild
			if on {
				f.Guild = 0
			}
		}))
	}
	menu := ui.MenuWith(lucide.SlidersHorizontal.Icon().Size(16), entries...).Name("Filter")
	menu.Trigger().Secondary().Size(tool32)
	return ui.Tooltip(menu, "Filter")
}

// mentionList is where the account was mentioned.
func mentionList(m *Model, which backend.MentionFilter, show func(u ggui.UI, guild, channel, message backend.ID), list func([]ggui.Widget) ggui.Widget) ggui.Widget {
	return ggui.Component(func(ggui.Build) ggui.Widget {
		type state struct {
			loading bool
			err     string
			msgs    []backend.Message
		}
		got := ggui.State(state{loading: true}).WithEqual(func(a, b state) bool { return false })
		ggui.RunAction(func(u ggui.UI) {
			s := m.session
			if s == nil {
				return
			}
			u.Async(which, func(ctx context.Context, which backend.MentionFilter) ([]backend.Message, error) {
				ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
				defer cancel()
				return s.Mentions(ctx, which)
			}, func(u ggui.UI, msgs []backend.Message, err error) {
				next := state{msgs: msgs}
				if err != nil {
					next.err = "Could not load the mentions: " + err.Error()
				}
				u.Set(got, next)
			})
		})
		return ggui.View(got, func(s state) ggui.Widget {
			switch {
			case s.loading:
				return inboxWaits("Loading mentions")
			case s.err != "":
				return widget.Padding(widget.Text(s.err).Size(14).Color(theme.Destructive), 16)
			case len(s.msgs) == 0:
				return inboxEmpty(lucide.AtSign.Icon().Size(40).Color(theme.MutedFg), "You made it through everything!",
					widget.Span("Protip: ").Color(goodColor), widget.Span("Whenever someone mentions you it will be saved here for 7 days.").Size(12))
			}
			var rows []ggui.Widget
			for _, msg := range s.msgs {
				guild := msg.GuildID
				if !guild.Valid() {
					guild = backend.Home
				}
				open := func(u ggui.UI) { show(u, guild, msg.ChannelID, msg.ID) }
				rows = append(rows, inboxCard(m, guild, msg.ChannelID, false,
					widget.Column(ui.Divider(), widget.Padding(briefMessage(m, msg, open, false), 4, 0)).Stretch(),
					ui.Tooltip(inboxTool(glyph("jump", 16), open).Name("Jump to message"), "Jump to Message"),
					ui.Tooltip(inboxTool(lucide.Check.Icon().Size(16), func(u ggui.UI) {
						m.do("The mention was not marked read", func(ctx context.Context, s backend.Session) error {
							return s.ForgetMention(ctx, msg.ID)
						}, nil)
						left := u.Peek(got)
						left.msgs = slices.DeleteFunc(slices.Clone(left.msgs), func(have backend.Message) bool { return have.ID == msg.ID })
						u.Set(got, left)
					}).Name("Mark mention "+msg.ID.String()+" as read"), "Mark As Read")))
			}
			return list(rows)
		})
	})
}

// inboxWaits stands in a tab that is being loaded.
func inboxWaits(name string) ggui.Widget {
	return widget.Padding(widget.Center(ui.Spinner().Size(24).Name(name)), 64, 16)
}

// unreadCard is a place with what is unread in it: its name, buttons that
// choose what to be told of there, mark it read and fold it, and its
// latest unread messages.
func unreadCard(m *Model, p unreadPlace, show func(u ggui.UI, guild, channel, message backend.ID), gone ggui.Action) ggui.Widget {
	return ggui.Component(func(ggui.Build) ggui.Widget {
		type state struct {
			loading bool
			err     string
			msgs    []backend.Message
		}
		got := ggui.State(state{loading: true}).WithEqual(func(a, b state) bool { return false })
		folded := ggui.State(false)
		s := m.session
		ggui.RunAction(func(u ggui.UI) {
			if s == nil {
				return
			}
			u.Async(p.channel.ID, func(ctx context.Context, id backend.ID) ([]backend.Message, error) {
				ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
				defer cancel()
				// Those not read, or the last one if all were.
				if last := s.LastRead(id); last.Valid() {
					if msgs, err := s.MessagesAfter(ctx, id, last, inboxMessages); err != nil || len(msgs) > 0 {
						return msgs, err
					}
					return s.Messages(ctx, id, 0, 1)
				}
				return s.Messages(ctx, id, 0, inboxMessages)
			}, func(u ggui.UI, msgs []backend.Message, err error) {
				next := state{msgs: msgs}
				if err != nil {
					next.err = "Could not load the messages: " + err.Error()
				}
				u.Set(got, next)
			})
		})
		name := p.channel.Title()
		what := "Channel"
		if p.guild.ID == backend.Home {
			what = "Conversation"
		}
		bell := ui.MenuWith(glyph("bell", 16), append(append(
			m.muteEntries(what, p.channel.Muted, p.channel.MutedUntil, func(u ggui.UI, mute backend.Mute) { m.SetMuted(u, p.guild.ID, p.channel.ID, mute) }),
			ui.MenuSeparator()), notifyEntries(m, p.guild.ID, p.channel.ID, p.channel.Notify)...)...).Name("Notification Settings of " + name)
		bell.Trigger().Secondary().Size(tool32)
		mark := ui.Tooltip(inboxTool(lucide.Check.Icon().Size(16), func(u ggui.UI) {
			m.MarkAllRead(u, p.channel.ID)
			gone(u)
		}).Name("Mark "+name+" as read"), "Mark as Read")
		fold := ggui.View(folded, func(shut bool) ggui.Widget {
			icon, says := lucide.ChevronDown, "Collapse "
			if shut {
				icon, says = lucide.ChevronRight, "Expand "
			}
			return ui.ButtonWith(icon.Icon().Size(16), ggui.SetTo(folded, !shut)).Variant(headerIcon).Size(tool24).Name(says + name)
		})
		messages := ggui.View(got, func(s state) ggui.Widget {
			switch {
			case s.loading:
				return widget.Padding(widget.Center(ui.Spinner().Size(20).Name("Loading "+name)), 24, 16)
			case s.err != "":
				return widget.Padding(widget.Text(s.err).Size(14).Color(theme.Destructive), 12, 16)
			}
			var rows []ggui.Widget
			var day time.Time
			for _, msg := range s.msgs {
				if t := msg.Time.Local(); t.YearDay() != day.YearDay() || t.Year() != day.Year() {
					day = t
					rows = append(rows, widget.Padding(dayRule(t), 8, 16))
				}
				rows = append(rows, briefMessage(m, msg, func(u ggui.UI) { show(u, p.guild.ID, p.channel.ID, msg.ID) }, false))
			}
			return widget.Padding(widget.Column(rows...).Stretch(), 8, 0)
		})
		body := ggui.View(folded, func(shut bool) ggui.Widget {
			if shut {
				return widget.EmptyBox()
			}
			return widget.Column(ui.Divider(), messages).Stretch()
		})
		return inboxCard(m, p.guild.ID, p.channel.ID, true, body, bell, mark, fold)
	})
}

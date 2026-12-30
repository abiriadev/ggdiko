package app

import (
	"context"
	"time"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// The sizes of the inbox, as Discord's are measured.
const (
	inboxWidth     = 560.0
	inboxMaxHeight = 480.0
	// inboxChannels is how many unread channels the inbox lists, and
	// inboxMessages how many messages of each.
	inboxChannels = 10
	inboxMessages = 5
)

// inboxButton is the header's button that opens the inbox: what is unread
// and where the account was mentioned, wherever it is.
func inboxButton(m *Model) ggui.Widget {
	open := ggui.State(false)
	popover := ui.PopoverWith(lucide.Inbox.Icon().Size(20).Color(subtleColor), ggui.If(open, func() ggui.Widget {
		return inboxPanel(m, func(u ggui.UI, guild, channel, message backend.ID) {
			u.Set(open, false)
			// On the client's own port: the panel is gone by then.
			m.port.Post(func(u ggui.UI) { m.goTo(u, guild, channel, message) })
		})
	})).BindOpen(open).Name("Inbox").Align(widget.PopupEnd).Width(inboxWidth).Pad(0)
	popover.Trigger().Ghost().Size(ui.ButtonIconSmall)
	return ui.Tooltip(popover, "Inbox")
}

// unreadPlace is a channel with something unread in it.
type unreadPlace struct {
	guild   backend.Guild
	channel backend.Channel
}

// unreadPlaces are the channels with something unread, the direct
// messages first.
func (m *Model) unreadPlaces() []unreadPlace {
	if m.session == nil {
		return nil
	}
	var out []unreadPlace
	add := func(g backend.Guild) {
		for _, c := range m.session.Channels(g.ID) {
			if c.Unread && c.Kind.Readable() && len(out) < inboxChannels {
				out = append(out, unreadPlace{g, c})
			}
		}
	}
	add(backend.Guild{ID: backend.Home, Name: "Direct Messages"})
	for _, g := range m.session.Guilds() {
		add(g)
	}
	return out
}

// inboxPanel is the inbox. show is told the message to go to.
func inboxPanel(m *Model, show func(u ggui.UI, guild, channel, message backend.ID)) ggui.Widget {
	head := widget.Box(widget.Row(
		lucide.Inbox.Icon().Size(22).Color(theme.MutedFg),
		widget.Text("Inbox").Size(20).Weight(ggui.WeightSemibold).NoWrap(),
	).Gap(10).Align(widget.AlignCenter)).Height(56).Pad(0, 16)
	empty := func(title, text string) ggui.Widget {
		return widget.Padding(widget.Column(
			lucide.Inbox.Icon().Size(56).Color(theme.MutedFg),
			widget.Text(title).Size(16).Weight(ggui.WeightSemibold).Align(0.5),
			widget.Text(text).Size(14).Color(theme.MutedFg).Align(0.5),
		).Gap(8).Align(widget.AlignCenter), 40, 24)
	}
	list := func(rows []ggui.Widget) ggui.Widget {
		return widget.Box(widget.Scroll(widget.Padding(widget.Column(rows...).Gap(12).Stretch(), 16))).MaxHeight(inboxMaxHeight)
	}
	// The name of a place: its channel, and under it its server.
	place := func(g backend.Guild, c backend.Channel) ggui.Widget {
		return widget.Row(
			picture(cmp(g.IconURL, c.IconURL), cmp(g.Name, c.Name), 32, 10),
			widget.Column(
				widget.Text(c.Title()).Size(16).Weight(ggui.WeightSemibold).NoWrap().Ellipsis(),
				widget.Text(g.Name).Size(12).Color(theme.MutedFg).NoWrap().Ellipsis(),
			).Gap(0),
		).Gap(10).Align(widget.AlignCenter)
	}

	unreads := ggui.Component(func(ggui.Build) ggui.Widget {
		// read are the places marked read from here, which leave the list.
		read := ggui.State(map[backend.ID]bool{}).WithEqual(func(a, b map[backend.ID]bool) bool { return false })
		places := m.unreadPlaces()
		return ggui.View(read, func(hidden map[backend.ID]bool) ggui.Widget {
			var rows []ggui.Widget
			for _, p := range places {
				if hidden[p.channel.ID] {
					continue
				}
				rows = append(rows, unreadCard(m, p, place(p.guild, p.channel), show, func(u ggui.UI) {
					hidden[p.channel.ID] = true
					u.Set(read, hidden)
				}))
			}
			if len(rows) == 0 {
				return empty("You're all caught up!", "Nothing is unread in the channels you follow.")
			}
			return list(rows)
		})
	})
	mentions := ggui.Component(func(ggui.Build) ggui.Widget {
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
			u.Async(struct{}{}, func(ctx context.Context, _ struct{}) ([]backend.Message, error) {
				ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
				defer cancel()
				return s.Mentions(ctx)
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
				return widget.Padding(widget.Row(ui.Spinner().Size(14).Name("Loading mentions"), ui.Caption("Loading...")).Gap(8), 16)
			case s.err != "":
				return widget.Padding(widget.Text(s.err).Size(13).Color(theme.Destructive), 16)
			case len(s.msgs) == 0:
				return empty("Nothing here yet", "When someone mentions you, it shows up here.")
			}
			guilds := map[backend.ID]backend.Guild{}
			if m.session != nil {
				for _, g := range m.session.Guilds() {
					guilds[g.ID] = g
				}
			}
			var rows []ggui.Widget
			for _, msg := range s.msgs {
				g := guilds[msg.GuildID]
				if !msg.GuildID.Valid() {
					g = backend.Guild{ID: backend.Home, Name: "Direct Messages"}
				}
				c := backend.Channel{ID: msg.ChannelID, Name: m.channelName(msg.ChannelID), Kind: backend.KindText}
				go2 := func(u ggui.UI) { show(u, g.ID, msg.ChannelID, msg.ID) }
				rows = append(rows, widget.Column(place(g, c), searchCard(m, msg, go2)).Gap(8).Stretch())
			}
			return list(rows)
		})
	})
	return widget.Column(
		head,
		ui.Tabs(ggui.State(0), ui.Tab("Unreads", unreads), ui.Tab("Mentions", mentions),
			ui.Tab("Bookmarks", savedList(m, false, show,
				empty("Collect your favorite memories", "Right-click any message and pick Bookmark Message. Find it here, for your eyes only."), list)),
			ui.Tab("Reminders", savedList(m, true, show,
				empty("Stay organized, never forget a follow-up", "Right-click any message and pick Create Reminder. It shows here with when it is due."), list)),
			ui.Tab("Scheduled", scheduledList(m,
				empty("Nothing waits to be sent", "Pick Schedule Message from the plus beside the composer to send one later."), list)),
		).Line(),
	).Stretch()
}

// unreadCard is a place with what is unread in it: its name, a button
// that marks it read, and its latest unread messages.
func unreadCard(m *Model, p unreadPlace, name ggui.Widget, show func(u ggui.UI, guild, channel, message backend.ID), gone ggui.Action) ggui.Widget {
	return ggui.Component(func(ggui.Build) ggui.Widget {
		type state struct {
			loading bool
			err     string
			msgs    []backend.Message
		}
		got := ggui.State(state{loading: true}).WithEqual(func(a, b state) bool { return false })
		s := m.session
		ggui.RunAction(func(u ggui.UI) {
			if s == nil {
				return
			}
			u.Async(p.channel.ID, func(ctx context.Context, id backend.ID) ([]backend.Message, error) {
				ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
				defer cancel()
				return s.Messages(ctx, id, 0, 25)
			}, func(u ggui.UI, msgs []backend.Message, err error) {
				next := state{}
				if err != nil {
					next.err = "Could not load the messages: " + err.Error()
				}
				// Those not read, or the last one if all were.
				last := s.LastRead(p.channel.ID)
				for _, msg := range msgs {
					if msg.ID > last {
						next.msgs = append(next.msgs, msg)
					}
				}
				if len(next.msgs) == 0 && len(msgs) > 0 {
					next.msgs = msgs[len(msgs)-1:]
				}
				if n := len(next.msgs); n > inboxMessages {
					next.msgs = next.msgs[n-inboxMessages:]
				}
				u.Set(got, next)
			})
		})
		mark := ui.Tooltip(ui.ButtonWith(lucide.Check.Icon().Size(16), func(u ggui.UI) {
			if msgs := u.Peek(got).msgs; s != nil && len(msgs) > 0 {
				s.MarkRead(p.channel.ID, msgs[len(msgs)-1].ID)
			}
			gone(u)
		}).Secondary().Size(ui.ButtonIconSmall).Name("Mark "+p.channel.Title()+" as read"), "Mark as Read")
		head := widget.Box(widget.Row(widget.Expanded(name), mark).Gap(8).Align(widget.AlignCenter)).Pad(12, 16)
		body := ggui.View(got, func(s state) ggui.Widget {
			switch {
			case s.loading:
				return widget.Padding(widget.Row(ui.Spinner().Size(14), ui.Caption("Loading...")).Gap(8), 12, 16)
			case s.err != "":
				return widget.Padding(widget.Text(s.err).Size(13).Color(theme.Destructive), 12, 16)
			}
			rows := make([]ggui.Widget, len(s.msgs))
			for i, msg := range s.msgs {
				rows[i] = briefMessage(m, msg, func(u ggui.UI) { show(u, p.guild.ID, p.channel.ID, msg.ID) }, false)
			}
			return widget.Padding(widget.Column(rows...).Gap(4).Stretch(), 4, 0, 8, 0)
		})
		return widget.Box(widget.Column(head, ui.Divider(), body).Stretch()).Radius(8).Fill(theme.Bg).Border(1, theme.Border)
	})
}

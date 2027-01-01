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

// schedule has Discord send the draft later. The draft is cleared at
// once, and put back if Discord refuses.
func (m *Model) schedule(u ggui.UI, channel backend.ID, content, draft string, at time.Time) {
	if len(u.Peek(m.Pending)) > 0 {
		u.Set(m.SendErr, "A scheduled message takes no files here yet. Remove them, or send now.")
		return
	}
	if !at.After(m.Now()) {
		u.Set(m.SendErr, "The time set for this message has passed. Set another.")
		return
	}
	u.Set(m.Draft, "")
	u.Set(m.SendAt, time.Time{})
	u.Set(m.SendErr, "")
	s := m.session
	m.port.Post(func(u ggui.UI) {
		u.Async(struct{}{}, func(ctx context.Context, _ struct{}) (backend.Scheduled, error) {
			ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
			defer cancel()
			return s.Schedule(ctx, channel, content, at)
		}, func(u ggui.UI, _ backend.Scheduled, err error) {
			if m.session != s {
				return
			}
			if err == nil {
				m.say(u, toastGood, "Message scheduled. It will be sent "+m.stamp(at)+".")
				return
			}
			if u.Peek(m.Channel) == channel {
				u.Set(m.SendErr, "Message not scheduled: "+err.Error())
				if u.Peek(m.Draft) == "" {
					u.Set(m.Draft, draft)
					u.Set(m.SendAt, at)
				}
			} else if _, busy := m.desks[channel]; !busy {
				m.putDesk(channel, desk{draft: draft, sendAt: at, err: "Message not scheduled: " + err.Error()})
			}
		})
	})
}

// scheduleTimes are the times of day a message can be scheduled for:
// every half hour, as in Discord's list.
func scheduleTimes() []int {
	out := make([]int, 48)
	for i := range out {
		out[i] = i * 30
	}
	return out
}

// scheduleDialog asks when the next message is to be sent, as Discord's
// Schedule Message does.
func (m *Model) scheduleDialog(u ggui.UI) {
	now := m.Now()
	// The next half hour that is at least a few minutes away.
	first := now.Add(5 * time.Minute).Truncate(30 * time.Minute).Add(30 * time.Minute)
	if was := u.Peek(m.SendAt); was.After(now) {
		first = was
	}
	day := ggui.State(time.Date(first.Year(), first.Month(), first.Day(), 0, 0, 0, 0, first.Location()))
	minutes := ggui.State(first.Hour()*60 + first.Minute())
	chosen := func(d time.Time, mins int) time.Time {
		return time.Date(d.Year(), d.Month(), d.Day(), mins/60, mins%60, 0, 0, now.Location())
	}
	past := ggui.Derived(func(r ggui.Read) bool { return !chosen(r.Get(day), r.Get(minutes)).After(m.Now()) })
	clock := m.shape.clock()
	var dialog ggui.OverlayHandle
	field := func(title string, w ggui.Widget) ggui.Widget {
		return widget.Column(widget.Text(title).Size(16).Weight(ggui.WeightMedium), w).Gap(8).Stretch()
	}
	dialog = u.Present(ui.Dialog("Schedule Message", widget.Column(
		widget.Row(
			widget.Expanded(field("Date", ui.DatePicker(day).Name("Date").Format(func(t time.Time) string { return t.Format("Jan 2, 2006") }))),
			widget.Expanded(field("Time", ui.Select(minutes).Options(scheduleTimes()).Name("Time").Format(func(mins int) string {
				return time.Date(2000, 1, 1, mins/60, mins%60, 0, 0, time.UTC).Format(clock)
			}))),
		).Gap(16),
		ggui.If(past, func() ggui.Widget {
			return widget.Text("That time has passed.").Size(13).Color(theme.Destructive)
		}),
	).Gap(12).Stretch()).Name("Schedule Message").Width(480).
		Footer(widget.Row(
			widget.Expanded(ui.Button("Cancel", func(ggui.UI) { dialog.Dismiss() }).Secondary()),
			widget.Expanded(ui.Button("Set Schedule", func(u ggui.UI) {
				u.Set(m.SendAt, chosen(u.Peek(day), u.Peek(minutes)))
				dialog.Dismiss()
			}).BindDisabled(past).Name("Set Schedule")),
		).Gap(8)))
}

// scheduleBar says over the composer when the next message will be sent,
// once a time was set for it.
func scheduleBar(m *Model) ggui.Widget {
	return ggui.View(m.SendAt, func(at time.Time) ggui.Widget {
		if at.IsZero() {
			return ggui.Empty()
		}
		return widget.Padding(widget.Row(
			lucide.CalendarClock.Icon().Size(16).Color(theme.MutedFg),
			widget.Expanded(widget.Text("Your message will be sent "+m.stamp(at)).Size(13).Color(theme.MutedFg).NoWrap().Ellipsis()),
			ui.Button("Change", func(ggui.UI) { m.port.Post(m.scheduleDialog) }).Link().Size(ui.ButtonSmall).Name("Change schedule"),
			ui.ButtonWith(lucide.X.Icon().Size(14), ggui.SetTo(m.SendAt, time.Time{})).Ghost().Size(ui.ButtonIconSmall).Name("Send now instead"),
		).Gap(8).Align(widget.AlignCenter), 2, 0, 6, 4)
	})
}

// scheduledList is the inbox's tab of the messages waiting to be sent.
func scheduledList(m *Model, empty ggui.Widget, list func([]ggui.Widget) ggui.Widget) ggui.Widget {
	return ggui.Component(func(ggui.Build) ggui.Widget {
		type state struct {
			loading bool
			err     string
			items   []scheduledIn
		}
		got := ggui.State(state{loading: true}).WithEqual(func(a, b state) bool { return false })
		load := func(u ggui.UI) {
			s := m.session
			if s == nil {
				return
			}
			u.Async(struct{}{}, func(ctx context.Context, _ struct{}) ([]scheduledIn, error) {
				ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
				defer cancel()
				items, err := s.Scheduled(ctx)
				return placed(s, items), err
			}, func(u ggui.UI, items []scheduledIn, err error) {
				next := state{items: items}
				if err != nil {
					next.err = "Could not load the scheduled messages: " + err.Error()
				}
				u.Set(got, next)
			})
		}
		ggui.RunAction(load)
		return ggui.View(got, func(s state) ggui.Widget {
			switch {
			case s.loading:
				return inboxWaits("Loading scheduled messages")
			case s.err != "":
				return widget.Padding(widget.Text(s.err).Size(13).Color(theme.Destructive), 16)
			case len(s.items) == 0:
				return empty
			}
			rows := make([]ggui.Widget, len(s.items))
			for i, it := range s.items {
				rows[i] = inboxCard(m, it.guild, it.ChannelID, false,
					widget.Column(ui.Divider(), widget.Padding(widget.Text(it.Content).Size(16).LineHeight(1.375), 12, 16)).Stretch(),
					widget.Text("Sends "+m.stamp(it.At)).Style(line18).Color(subtleColor).NoWrap(),
					ui.Tooltip(inboxTool(glyph("trash", 16).Color(theme.Destructive), func(ggui.UI) {
						m.do("The message was not removed", func(ctx context.Context, s backend.Session) error {
							return s.Unschedule(ctx, it.ID)
						}, load)
					}).Name("Delete scheduled "+it.ID.String()), "Delete"))
			}
			return list(rows)
		})
	})
}

// scheduledIn is a message waiting to be sent, and the server it goes to,
// home for a conversation.
type scheduledIn struct {
	backend.Scheduled
	guild backend.ID
}

// placed finds the servers of messages. It looks through every channel, and
// so is not for the UI thread.
func placed(s backend.Session, items []backend.Scheduled) []scheduledIn {
	if len(items) == 0 {
		return nil
	}
	of := map[backend.ID]backend.ID{}
	for _, g := range s.Guilds() {
		for _, c := range s.Channels(g.ID) {
			of[c.ID] = g.ID
		}
	}
	out := make([]scheduledIn, len(items))
	for i, it := range items {
		out[i] = scheduledIn{it, backend.Home}
		if g, ok := of[it.ChannelID]; ok {
			out[i].guild = g
		}
	}
	return out
}

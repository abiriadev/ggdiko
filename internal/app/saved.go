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

// refreshSaved asks again for the messages kept for later.
func (m *Model) refreshSaved() {
	var got []backend.Saved
	m.do("The saved messages were not loaded", func(ctx context.Context, s backend.Session) (err error) {
		got, err = s.Saved(ctx)
		return err
	}, func(u ggui.UI) { u.Set(m.Saved, got) })
}

// SaveMessage keeps a message for later: as a bookmark, or with due as a
// reminder to come back to it then.
func (m *Model) SaveMessage(_ ggui.UI, msg backend.Message, due time.Time) {
	m.do("The message was not saved", func(ctx context.Context, s backend.Session) error {
		_, err := s.Save(ctx, msg.ChannelID, msg.ID, due)
		return err
	}, func(ggui.UI) { m.refreshSaved() })
}

// UnsaveMessage lets go of a bookmark or a reminder.
func (m *Model) UnsaveMessage(_ ggui.UI, channel, message backend.ID) {
	m.do("The message was not removed", func(ctx context.Context, s backend.Session) error {
		return s.Unsave(ctx, channel, message)
	}, func(ggui.UI) { m.refreshSaved() })
}

// remindTimes are when Discord offers to remind of a message.
func remindTimes(now time.Time) []struct {
	label string
	at    time.Time
} {
	morning := func(days int) time.Time {
		d := now.AddDate(0, 0, days)
		return time.Date(d.Year(), d.Month(), d.Day(), 9, 0, 0, 0, now.Location())
	}
	monday := (int(time.Monday) - int(now.Weekday()) + 7) % 7
	if monday == 0 {
		monday = 7
	}
	return []struct {
		label string
		at    time.Time
	}{
		{"in 30m", now.Add(30 * time.Minute)},
		{"in 1h", now.Add(time.Hour)},
		{"in 4h", now.Add(4 * time.Hour)},
		{"Tomorrow at 9:00am", morning(1)},
		{"Monday at 9:00am", morning(monday)},
	}
}

// savedEntries are the entries of a message's menu that keep it for
// later, as Discord has them.
func (m *Model) savedEntries(msg backend.Message) []ui.MenuEntry {
	kept := m.keptOf(msg.ID)
	mark, remind := savedLabels(kept)
	var out []ui.MenuEntry
	if kept.Message.ID.Valid() && kept.Due.IsZero() {
		out = append(out, ui.MenuItem(mark, func(u ggui.UI) { m.UnsaveMessage(u, msg.ChannelID, msg.ID) }).
			Leading(lucide.BookmarkMinus.Icon().Size(16)))
	} else {
		out = append(out, ui.MenuItem(mark, func(u ggui.UI) { m.SaveMessage(u, msg, time.Time{}) }).
			Leading(lucide.Bookmark.Icon().Size(16)))
	}
	if !kept.Due.IsZero() {
		return append(out, ui.MenuItem(remind, func(u ggui.UI) { m.UnsaveMessage(u, msg.ChannelID, msg.ID) }).
			Leading(lucide.AlarmClockOff.Icon().Size(16)))
	}
	var times []ui.MenuEntry
	for _, t := range remindTimes(m.Now()) {
		times = append(times, ui.MenuItem(t.label, func(u ggui.UI) { m.SaveMessage(u, msg, t.at) }))
	}
	return append(out, ui.Submenu(remind, times...).Leading(lucide.AlarmClock.Icon().Size(16)))
}

// keptOf is how a message is kept for later, if it is.
func (m *Model) keptOf(id backend.ID) (kept backend.Saved) {
	ggui.RunAction(func(u ggui.UI) {
		for _, s := range u.Peek(m.Saved) {
			if s.Message.ID == id {
				kept = s
			}
		}
	})
	return kept
}

// savedLabels are what a message's menu says of keeping it, as it is
// kept now.
func savedLabels(kept backend.Saved) (mark, remind string) {
	mark, remind = "Bookmark Message", "Create Reminder"
	switch {
	case !kept.Message.ID.Valid():
	case kept.Due.IsZero():
		mark = "Remove Bookmark"
	default:
		remind = "Remove Reminder"
	}
	return mark, remind
}

// dueLine says when a reminder is due.
func dueLine(due, now time.Time) string {
	d := due.Sub(now)
	switch {
	case d <= 0:
		return "Overdue"
	case d < time.Hour:
		return "Due in " + countOf(max(int(d.Minutes()+0.5), 1), "minute")
	case d < 24*time.Hour:
		return "Due in " + countOf(int(d.Hours()+0.5), "hour")
	}
	return "Due in " + countOf(int(d.Hours()/24+0.5), "day")
}

// savedList is a tab of the inbox with the messages kept for later:
// the reminders, or the bookmarks.
func savedList(m *Model, reminders bool, show func(u ggui.UI, guild, channel, message backend.ID), empty ggui.Widget, list func([]ggui.Widget) ggui.Widget) ggui.Widget {
	return ggui.View(m.Saved, func(all []backend.Saved) ggui.Widget {
		guilds := map[backend.ID]backend.Guild{}
		if m.session != nil {
			for _, g := range m.session.Guilds() {
				guilds[g.ID] = g
			}
		}
		var rows []ggui.Widget
		for _, kept := range all {
			if kept.Due.IsZero() == reminders {
				continue
			}
			msg := kept.Message
			g := guilds[msg.GuildID]
			if !msg.GuildID.Valid() {
				g = backend.Guild{ID: backend.Home, Name: "Direct Messages"}
			}
			name := m.channelName(msg.ChannelID)
			remove := "Remove Bookmark"
			if reminders {
				remove = "Remove Reminder"
			}
			head := widget.Row(
				picture(g.IconURL, cmp(g.Name, name), 32, 10),
				widget.Expanded(widget.Column(
					widget.Text("#"+name).Size(16).Weight(ggui.WeightSemibold).NoWrap().Ellipsis(),
					widget.Text(g.Name).Size(12).Color(theme.MutedFg).NoWrap().Ellipsis(),
				).Gap(0).Stretch()),
				ui.Tooltip(ui.ButtonWith(lucide.X.Icon().Size(16), func(u ggui.UI) { m.UnsaveMessage(u, msg.ChannelID, msg.ID) }).
					Secondary().Size(ui.ButtonIconSmall).Name(remove+" "+msg.ID.String()), remove),
			).Gap(10).Align(widget.AlignCenter)
			parts := []ggui.Widget{}
			if reminders {
				parts = append(parts, widget.Box(widget.Center(widget.Row(
					lucide.Clock.Icon().Size(14).Color(theme.MutedFg),
					widget.Text(dueLine(kept.Due, m.Now())).Size(14).Weight(ggui.WeightMedium).Color(theme.MutedFg).NoWrap(),
				).Gap(6).Align(widget.AlignCenter))).Pad(8, 12), ui.Divider())
			}
			parts = append(parts, widget.Box(head).Pad(12, 16), ui.Divider())
			if msg.Author.ID.Valid() {
				parts = append(parts, briefMessage(m, msg, func(u ggui.UI) { show(u, g.ID, msg.ChannelID, msg.ID) }, false))
			} else {
				parts = append(parts, widget.Padding(ui.Caption("This message is gone."), 12, 16))
			}
			rows = append(rows, widget.Box(widget.Column(parts...).Stretch()).Radius(8).Fill(theme.Bg).Border(1, theme.Border))
		}
		if len(rows) == 0 {
			return empty
		}
		return list(rows)
	})
}

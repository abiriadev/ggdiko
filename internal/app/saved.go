package app

import (
	"context"
	"time"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/ui"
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
	}, ggui.Do(m.refreshSaved))
}

// UnsaveMessage lets go of a bookmark or a reminder.
func (m *Model) UnsaveMessage(_ ggui.UI, channel, message backend.ID) {
	m.do("The message was not removed", func(ctx context.Context, s backend.Session) error {
		return s.Unsave(ctx, channel, message)
	}, ggui.Do(m.refreshSaved))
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
			Leading(lucide.BookmarkMinus.Icon().Size(menuIcon)))
	} else {
		out = append(out, ui.MenuItem(mark, func(u ggui.UI) { m.SaveMessage(u, msg, time.Time{}) }).
			Leading(lucide.Bookmark.Icon().Size(menuIcon)))
	}
	if !kept.Due.IsZero() {
		return append(out, ui.MenuItem(remind, func(u ggui.UI) { m.UnsaveMessage(u, msg.ChannelID, msg.ID) }).
			Leading(glyph("clock", menuIcon)))
	}
	times := []ui.MenuEntry{ui.MenuLabel("Remind Me")}
	for _, t := range remindTimes(m.Now()) {
		times = append(times, ui.MenuItem(t.label, func(u ggui.UI) { m.SaveMessage(u, msg, t.at) }))
	}
	return append(out, ui.Submenu(remind, times...).Leading(glyph("clock", menuIcon)))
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
		var rows []ggui.Widget
		for _, kept := range all {
			if kept.Due.IsZero() == reminders {
				continue
			}
			msg := kept.Message
			guild := msg.GuildID
			if !guild.Valid() {
				guild = backend.Home
			}
			remove, when := "Remove Bookmark", ggui.Widget(widget.EmptyBox())
			if reminders {
				remove = "Remove Reminder"
				when = widget.Row(
					lucide.Clock.Icon().Size(14).Color(subtleColor),
					widget.Text(dueLine(kept.Due, m.Now())).Style(line18).Color(subtleColor).NoWrap(),
				).Gap(4).Align(widget.AlignCenter)
			}
			open := func(u ggui.UI) { show(u, guild, msg.ChannelID, msg.ID) }
			body := ggui.Widget(widget.Padding(ui.Caption("This message is gone."), 12, 16))
			if msg.Author.ID.Valid() {
				body = widget.Padding(briefMessage(m, msg, open, false), 4, 0)
			}
			rows = append(rows, inboxCard(m, guild, msg.ChannelID, false, widget.Column(ui.Divider(), body).Stretch(), when,
				ui.Tooltip(inboxTool(glyph("jump", 16), open).Name("Jump to message"), "Jump to Message"),
				ui.Tooltip(inboxTool(lucide.X.Icon().Size(16), func(u ggui.UI) { m.UnsaveMessage(u, msg.ChannelID, msg.ID) }).
					Name(remove+" "+msg.ID.String()), remove)))
		}
		if len(rows) == 0 {
			return empty
		}
		return list(rows)
	})
}

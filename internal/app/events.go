package app

import (
	"context"
	"fmt"
	"image/color"
	"math"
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

// eventsDialog is Discord's Events: what a server has planned, who is
// interested, and for those who may, planning one more.
func (m *Model) eventsDialog(u ggui.UI, guild backend.ID) {
	g := m.guildNow(guild)
	if !g.ID.Valid() {
		return
	}
	plans := g.May.Has(backend.MayManageEvents) || g.May.Has(backend.MayManageServer)
	names := map[backend.ID]string{}
	if m.session != nil {
		for _, c := range m.session.Channels(guild) {
			names[c.ID] = c.Name
		}
	}
	var dialog ggui.OverlayHandle
	body := ggui.Component(func(ggui.Build) ggui.Widget {
		state := ggui.State(fetched[backend.GuildEvent]{loading: true}).WithEqual(func(a, b fetched[backend.GuildEvent]) bool { return false })
		load := func(ggui.UI) {
			var got []backend.GuildEvent
			m.attempt(func(ctx context.Context, s backend.Session) (err error) {
				got, err = s.Events(ctx, guild)
				return err
			}, func(u ggui.UI, err error) {
				next := fetched[backend.GuildEvent]{list: got}
				if err != nil {
					next.err = sentence(err)
				}
				u.Set(state, next)
			})
		}
		ggui.RunAction(load)
		head := ggui.View(state, func(st fetched[backend.GuildEvent]) ggui.Widget {
			parts := []ggui.Widget{
				lucide.CalendarDays.Icon().Size(20).Color(theme.MutedFg),
				widget.Text(eventCount(st)).Size(16).Weight(ggui.WeightSemibold),
				widget.Spacer(),
			}
			if plans {
				parts = append(parts, ui.Button("Create Event", func(u ggui.UI) { m.newEventDialog(u, guild, load) }).Size(ui.ButtonSmall).Name("New event"))
			}
			return widget.Row(parts...).Gap(8).Align(widget.AlignCenter)
		})
		list := ggui.View(state, func(st fetched[backend.GuildEvent]) ggui.Widget {
			switch {
			case st.loading:
				return widget.Center(widget.Row(ui.Spinner().Size(14).Name("Loading events"), ui.Caption("Loading...")).Gap(8))
			case st.err != "":
				return widget.Column(widget.Text(st.err).Color(theme.Destructive), ui.Button("Retry", load).Outline()).Gap(8)
			case len(st.list) == 0:
				return widget.Center(widget.Column(
					lucide.CalendarDays.Icon().Size(40).Color(theme.MutedFg),
					widget.Text("There are no upcoming events.").Size(16).Weight(ggui.WeightSemibold),
					ui.Caption("Schedule an event for any planned activity in your server."),
				).Gap(8).Align(widget.AlignCenter))
			}
			cards := make([]ggui.Widget, len(st.list))
			for i, e := range st.list {
				cards[i] = m.eventCard(guild, e, names[e.Channel], plans, load)
			}
			return widget.Scroll(widget.Column(cards...).Gap(12).Stretch())
		})
		return widget.Column(head, ui.Divider(), widget.Box(list).Height(420)).Gap(12).Stretch()
	})
	dialog = u.Present(ui.Dialog("Events", body).Name("Events").Width(600))
	_ = dialog
}

// eventWhen says when an event starts as Discord does: that it goes on
// once it does, and how soon it is in the hour before it.
func (m *Model) eventWhen(e backend.GuildEvent) string {
	now, at := m.Now(), e.Start.Local()
	start := m.eventTime(at)
	end := ""
	if !e.End.IsZero() {
		end = m.eventTime(e.End.Local())
		if sameDay(at, e.End) {
			end = e.End.Local().Format(m.shape.clock())
		}
	}
	soon := at.Sub(now)
	switch {
	case e.Live && end != "":
		return start + " \u2014 Ends " + end
	case e.Live && e.Channel.Valid():
		return "Live Now"
	case e.Live:
		return "Happening Now"
	case soon < time.Minute:
		return "Starting soon"
	case soon <= time.Hour:
		return fmt.Sprintf("Starting in %dm", int(soon/time.Minute))
	case end != "":
		return start + " \u2014 " + end
	}
	return start
}

// eventTime is a time as an event's card writes it.
func (m *Model) eventTime(at time.Time) string {
	clock, now := m.shape.clock(), m.Now().Local()
	day := func(t time.Time) time.Time { return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location()) }
	switch days := int(math.Round(day(at).Sub(day(now)).Hours() / 24)); {
	case days == 0:
		return "Today at " + at.Format(clock)
	case days == 1:
		return "Tomorrow at " + at.Format(clock)
	}
	nth := "th"
	if n := at.Day(); n < 11 || n > 13 {
		switch n % 10 {
		case 1:
			nth = "st"
		case 2:
			nth = "nd"
		case 3:
			nth = "rd"
		}
	}
	year := ""
	if at.Year() != now.Year() {
		year = ", " + strconv.Itoa(at.Year())
	}
	return at.Format("Mon Jan 2") + nth + year + " \u00b7 " + at.Format(clock)
}

// eventTone is the color of when an event starts: of its own while it goes
// on, and when it is near.
func (m *Model) eventTone(e backend.GuildEvent) color.Color {
	switch {
	case e.Live && e.End.IsZero():
		return goodColor
	case !e.Live && e.Start.Sub(m.Now()) <= time.Hour:
		return brandColor
	}
	return theme.Fg
}

// eventCard is one event: when, how many are interested, what and where,
// and the buttons to be interested or to cancel it.
func (m *Model) eventCard(guild backend.ID, e backend.GuildEvent, channel string, plans bool, reload ggui.Action) ggui.Widget {
	var tone = blurple
	if e.Live {
		tone = rgb(0x23a55a)
	}
	when := widget.Row(
		lucide.CalendarDays.Icon().Size(16).Color(tone),
		widget.Text(m.eventWhen(e)).Size(13).Weight(ggui.WeightSemibold).Color(tone).NoWrap(),
		widget.Spacer(),
		lucide.Users.Icon().Size(14).Color(theme.MutedFg),
		widget.Text(strconv.Itoa(e.Interested)).Size(13).Color(theme.MutedFg),
	).Gap(6).Align(widget.AlignCenter)
	where := widget.Row(lucide.MapPin.Icon().Size(16).Color(theme.MutedFg), widget.Text(e.Where).Size(14).Color(theme.MutedFg).NoWrap().Ellipsis())
	if e.Channel.Valid() {
		where = widget.Row(lucide.Volume2.Icon().Size(16).Color(theme.MutedFg), widget.Text(cmpOr(channel, "Unknown channel")).Size(14).Color(theme.MutedFg).NoWrap().Ellipsis())
	}
	interested := ui.ButtonWith(widget.Row(
		lucide.Bell.Icon().Size(14), widget.Text("Interested").Size(14).Weight(ggui.WeightMedium),
	).Gap(6).Align(widget.AlignCenter), func(ggui.UI) {
		m.do("That was not saved", func(ctx context.Context, s backend.Session) error {
			return s.SetInterested(ctx, guild, e.ID, !e.Going)
		}, reload)
	}).Size(ui.ButtonSmall).Name("Interested in " + e.Name)
	if e.Going {
		interested = interested.Outline().Selected(true)
	} else {
		interested = interested.Secondary()
	}
	buttons := []ggui.Widget{widget.Expanded(where.Gap(6).Align(widget.AlignCenter))}
	if plans {
		buttons = append(buttons, ui.Button("Cancel Event", func(u ggui.UI) {
			u.Present(ui.AlertDialog("Cancel Event?", "Are you sure you want to cancel "+e.Name+"?").Confirm("Cancel Event", func(ggui.UI) {
				m.do("The event was not canceled", func(ctx context.Context, s backend.Session) error {
					return s.CancelEvent(ctx, guild, e.ID)
				}, reload)
			}).Destructive())
		}).Ghost().Size(ui.ButtonSmall).Name("Cancel "+e.Name))
	}
	buttons = append(buttons, interested)
	parts := []ggui.Widget{when, widget.Text(e.Name).Size(18).Weight(ggui.WeightSemibold)}
	if e.Description != "" {
		parts = append(parts, widget.Text(e.Description).Size(14).Color(theme.MutedFg))
	}
	if e.By.ID.Valid() {
		parts = append(parts, widget.Row(picture(e.By.AvatarURL, e.By.Name, 16, 8), ui.Caption("Created by "+e.By.Name)).Gap(6).Align(widget.AlignCenter))
	}
	parts = append(parts, ui.Divider(), widget.Row(buttons...).Gap(8).Align(widget.AlignCenter))
	var card ggui.Widget = widget.Column(parts...).Gap(8).Stretch()
	if e.ImageURL != "" {
		card = widget.Column(
			widget.Box(widget.AsyncImage(e.ImageURL).Loader(loadImage).Fit(ggui.FitCover).Alt("event cover")).Height(160).Radius(8).Clip(),
			card,
		).Gap(12).Stretch()
	}
	return widget.Box(card).Pad(16).Radius(8).Fill(theme.Muted).Border(1, theme.Border)
}

// newEventDialog plans an event, as the steps of Discord's Create Event
// do in one: where, what, when.
func (m *Model) newEventDialog(u ggui.UI, guild backend.ID, after ggui.Action) {
	now := m.Now()
	first := now.Add(5 * time.Minute).Truncate(time.Hour).Add(time.Hour)
	place := ggui.State(backend.ID(0))
	where, topic, about := ggui.State(""), ggui.State(""), ggui.State("")
	day := ggui.State(time.Date(first.Year(), first.Month(), first.Day(), 0, 0, 0, 0, first.Location()))
	minutes := ggui.State(first.Hour()*60 + first.Minute())
	hours := ggui.State(1)
	chosen := func(d time.Time, mins int) time.Time {
		return time.Date(d.Year(), d.Month(), d.Day(), mins/60, mins%60, 0, 0, now.Location())
	}
	clock := m.shape.clock()
	field := func(title string, w ggui.Widget) ggui.Widget {
		return widget.Column(widget.Text(title).Size(14).Weight(ggui.WeightMedium), w).Gap(6).Stretch()
	}
	elsewhere := ggui.Map(place, func(id backend.ID) bool { return !id.Valid() })
	body := widget.Column(
		field("Where is your event?", channelSelect(m, guild, "Event place", "Somewhere Else", place, backend.KindVoice, backend.KindStage)),
		ggui.If(elsewhere, func() ggui.Widget {
			return field("Location", ui.TextField(where).Name("Event location").Placeholder("Add a location, link, or something."))
		}),
		field("Event Topic", ui.TextField(topic).Name("Event Topic").Placeholder("What's your event?").Filter(func(s string) string { return cutTo(s, 100) })),
		widget.Row(
			widget.Expanded(field("Start Date", ui.DatePicker(day).Name("Start Date").Format(func(t time.Time) string { return t.Format("Jan 2, 2006") }))),
			widget.Expanded(field("Start Time", ui.Select(minutes).Options(scheduleTimes()).Name("Start Time").Format(func(mins int) string {
				return time.Date(2000, 1, 1, mins/60, mins%60, 0, 0, time.UTC).Format(clock)
			}))),
		).Gap(16),
		ggui.If(elsewhere, func() ggui.Widget {
			return field("Lasts", ui.Select(hours).Options([]int{1, 2, 3, 4, 6, 8, 12, 24}).Name("Event length").Format(func(h int) string { return countOf(h, "hour") }))
		}),
		field("Description", ui.TextArea(about).Lines(3).Name("Event description").Placeholder("Tell people a little more about your event.")),
	).Gap(14).Stretch()
	m.ask(u, question{
		title: "New Event", body: body, width: 480, button: "Create Event",
		held: func(r ggui.Read) bool {
			return strings.TrimSpace(r.Get(topic)) == "" || !chosen(r.Get(day), r.Get(minutes)).After(m.Now()) ||
				(!r.Get(place).Valid() && strings.TrimSpace(r.Get(where)) == "")
		},
		submit: func(u ggui.UI) func(context.Context, backend.Session) error {
			e := backend.GuildEvent{
				Name: strings.TrimSpace(u.Peek(topic)), Description: strings.TrimSpace(u.Peek(about)),
				Start: chosen(u.Peek(day), u.Peek(minutes)), Channel: u.Peek(place),
			}
			if !e.Channel.Valid() {
				e.Where, e.End = strings.TrimSpace(u.Peek(where)), e.Start.Add(time.Duration(u.Peek(hours))*time.Hour)
			}
			return func(ctx context.Context, s backend.Session) error { return s.CreateEvent(ctx, guild, e) }
		},
		after: after,
	})
}

// eventCount heads the list: how many events, once that is known.
func eventCount(st fetched[backend.GuildEvent]) string {
	if st.loading || st.err != "" {
		return "Events"
	}
	return countOf(len(st.list), "Event")
}

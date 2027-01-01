package app

import (
	"context"
	"errors"
	"fmt"
	"image/color"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/platform"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// eventStep is a step of planning an event.
type eventStep int

const (
	stepWhere eventStep = iota
	stepInfo
	stepReview
)

// eventPlaces are the kinds of place an event is held in.
type eventPlaces int

const (
	placeUnset eventPlaces = iota
	placeVoice
	placeStage
	placeElsewhere
)

// eventDraft is an event while it is planned.
type eventDraft struct {
	kind eventPlaces
	e    backend.GuildEvent
}

// ready is whether a step has all it asks for.
func (d eventDraft) ready(step eventStep, now time.Time) bool {
	placed := d.e.Channel.Valid()
	if d.kind == placeElsewhere {
		placed = strings.TrimSpace(d.e.Where) != ""
	}
	if step == stepWhere {
		return placed
	}
	if d.kind == placeElsewhere && !d.e.End.After(d.e.Start) {
		return false
	}
	return placed && strings.TrimSpace(d.e.Name) != "" && (d.e.Live || d.e.Start.After(now))
}

// eventTimes are the times of day an event may start: each quarter of an
// hour, and the one it has, where another client set that.
func eventTimes(now int) []int {
	out := make([]int, 0, 97)
	for i := 0; i < 24*60; i += 15 {
		if now > i-15 && now < i {
			out = append(out, now)
		}
		out = append(out, i)
	}
	if now > 24*60-15 {
		out = append(out, now)
	}
	return out
}

func dayOf(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}

func minuteOf(t time.Time) int { return t.Hour()*60 + t.Minute() }

func atTime(day time.Time, minutes int) time.Time {
	return time.Date(day.Year(), day.Month(), day.Day(), minutes/60, minutes%60, 0, 0, time.Local)
}

// eventSteps plans an event, or changes one, in Discord's three steps:
// where it is, what it is about and when, and how it will look.
func (m *Model) eventSteps(u ggui.UI, guild backend.ID, was backend.GuildEvent) {
	g := m.guildNow(guild)
	if m.session == nil || !g.ID.Valid() {
		return
	}
	now := m.Now()
	d := eventDraft{e: was}
	if was.ID.Valid() {
		d.kind = placeElsewhere
		if was.Channel.Valid() {
			d.kind = placeVoice
			for _, c := range m.session.Channels(guild) {
				if c.ID == was.Channel && c.Kind == backend.KindStage {
					d.kind = placeStage
				}
			}
		}
		d.e.Start = was.Start.Local()
		d.e.End = was.End.Local()
		if was.End.IsZero() {
			d.e.End = d.e.Start.Add(2 * time.Hour)
		}
	} else {
		d.e.Start = now.Local().Add(5 * time.Minute).Truncate(time.Hour).Add(time.Hour)
		d.e.End = d.e.Start.Add(2 * time.Hour)
		d.e.By = u.Peek(m.Me)
	}
	draft := ggui.State(d).WithEqual(func(a, b eventDraft) bool { return false })
	step := ggui.State(stepWhere)
	busy, failed := ggui.State(false), ggui.State("")
	var shown ggui.OverlayHandle

	bars := ggui.View(step, func(at eventStep) ggui.Widget {
		out := make([]ggui.Widget, 3)
		for i, name := range []string{"Location", "Event Info", "Review"} {
			ink := color.Color(theme.MutedFg)
			if eventStep(i) == at {
				ink = brandInk
			}
			out[i] = widget.Expanded(widget.Column(
				widget.EmptyBox().Height(4).Radius(4).Fill(ink),
				widget.Text(name).Size(12).LineHeight(16.0/12).Color(ink).NoWrap(),
			).Gap(8).Stretch())
		}
		return widget.Row(out...).Gap(8)
	})
	head := func(over float64, title, under string) ggui.Widget {
		return widget.Padding(widget.Column(
			widget.Text(title).Size(24).LineHeight(32.0/24).Weight(ggui.WeightSemibold).Color(strongColor),
			widget.Text(under).Style(plain18).Color(subtleColor),
		).Gap(4).Stretch(), over, 0, 16, 0)
	}
	page := func(at eventStep) ggui.Widget {
		switch at {
		case stepInfo:
			return widget.Column(head(16, "What's your event about?", "Fill out the details of your event."), m.eventDetails(draft, was.Live)).Stretch()
		case stepReview:
			var e backend.GuildEvent
			ggui.RunAction(func(u ggui.UI) { e = draftEvent(u.Peek(draft)) })
			return widget.Column(
				widget.Padding(m.eventCard(g, e, nil), 24, 0, 24, 0),
				widget.Text("Here's a preview of your event.").Size(24).LineHeight(32.0/24).Weight(ggui.WeightSemibold).Color(strongColor).Align(.5),
				widget.Padding(widget.Row(widget.Expanded(widget.Text("This event will auto start when it's time.").Size(16).LineHeight(1.25).Color(subtleColor).Align(.5))), 8, 0, 16, 0),
			).Stretch()
		}
		return widget.Column(head(24, "Where is your event?", "So no one gets lost on where to go."), m.eventWhere(guild, draft)).Stretch()
	}
	finish := func(u ggui.UI) {
		e := draftEvent(u.Peek(draft))
		u.Set(busy, true)
		u.Set(failed, "")
		id := e.ID
		m.attempt(func(ctx context.Context, s backend.Session) (err error) {
			if id.Valid() {
				return s.EditEvent(ctx, guild, e)
			}
			id, err = s.CreateEvent(ctx, guild, e)
			return err
		}, func(u ggui.UI, err error) {
			u.Set(busy, false)
			if err != nil {
				u.Set(failed, sentence(err))
				return
			}
			shown.Dismiss()
			m.askPlanned(guild)
			if !e.ID.Valid() {
				m.eventMade(u, guild, e.Channel, id)
			}
		})
	}
	held := ggui.Derived(func(r ggui.Read) bool {
		at := r.Get(step)
		return r.Get(busy) || !r.Get(draft).ready(at, now)
	})
	foot := ggui.View(step, func(at eventStep) ggui.Widget {
		next, go_ := "Next", ggui.Action(ggui.SetTo(step, at+1))
		if at == stepReview {
			next, go_ = "Create Event", finish
			if was.ID.Valid() {
				next = "Save Event"
			}
		}
		parts := []ggui.Widget{}
		if at > stepWhere {
			parts = append(parts, widget.Padding(ui.ButtonWith(widget.Text("Back").Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).NoWrap(), ggui.SetTo(step, at-1)).Variant(plainLook).Pad(0).BindDisabled(busy).Name("Back"), 0, 0, 0, 19))
		}
		on := widget.Box(widget.Column(ui.Button(next, go_).Size(ui.ButtonLarge).BindDisabled(held).Name(next)).Stretch())
		if at != stepReview {
			on = on.Width(100)
		}
		parts = append(parts, widget.Spacer(),
			widget.Box(widget.Column(ui.Button("Cancel", func(ggui.UI) { shown.Dismiss() }).Secondary().Size(ui.ButtonLarge)).Stretch()).Width(100), on)
		return widget.Row(parts...).Gap(8).Align(widget.AlignCenter)
	})
	box := widget.Box(widget.HugY(widget.Column(
		widget.Flexible(widget.Scroll(widget.Padding(widget.Column(
			bars, ggui.View(step, page), said(failed),
		).Stretch(), 16, 24, 16, 16))),
		widget.Padding(foot, 16, 24, 16, 16),
	).Stretch())).Width(482).Radius(12).Clip().Fill(theme.Card).Border(1, cardLine).Shadow(liftShadow...)
	shown = presentAs(u, "Create Event", box, false)
}

// draftEvent is the event a draft comes to.
func draftEvent(d eventDraft) backend.GuildEvent {
	e := d.e
	e.Name, e.Description, e.Where = strings.TrimSpace(e.Name), strings.TrimSpace(e.Description), strings.TrimSpace(e.Where)
	if d.kind == placeElsewhere {
		e.Channel = 0
	} else {
		e.Where, e.End = "", time.Time{}
	}
	return e
}

// questioned is a field under its name, which is marked where it must be filled
// in.
func questioned(name string, must bool, control ggui.Widget) ggui.Widget {
	if must {
		return widget.Column(needed(name), control).Gap(8).Stretch()
	}
	return widget.Column(fieldLabel(name), control).Gap(8).Stretch()
}

// eventWhere asks where an event is held: in a voice channel, in a stage
// where the server has one, or anywhere else.
func (m *Model) eventWhere(guild backend.ID, draft *ggui.StateValue[eventDraft]) ggui.Widget {
	rooms := map[eventPlaces][]backend.ID{}
	names := map[backend.ID]string{}
	for _, c := range m.session.Channels(guild) {
		names[c.ID] = c.Name
		switch c.Kind {
		case backend.KindVoice:
			rooms[placeVoice] = append(rooms[placeVoice], c.ID)
		case backend.KindStage:
			rooms[placeStage] = append(rooms[placeStage], c.ID)
		}
	}
	kind := ggui.Map(draft, func(d eventDraft) eventPlaces { return d.kind })
	pick := func(k eventPlaces) ggui.Action {
		return func(u ggui.UI) {
			d := u.Peek(draft)
			if d.kind == k {
				return
			}
			d.kind, d.e.Where, d.e.Channel = k, "", 0
			if of := rooms[k]; len(of) > 0 {
				d.e.Channel = of[0]
			}
			u.Set(draft, d)
		}
	}
	rows := []ggui.Widget{}
	for _, o := range []struct {
		kind        eventPlaces
		mark        ggui.Widget
		label, note string
	}{
		{placeStage, glyph("stage", 20).Color(strongColor), "Stage Channel", "Great for larger community audio events."},
		{placeVoice, glyph("voice", 20).Color(strongColor), "Voice Channel", "Hang out with voice, video, screenshare, and Go Live."},
		{placeElsewhere, glyph("place", 20).Color(strongColor), "Somewhere Else", "Text channel, external link, or in-person location."},
	} {
		if o.kind != placeElsewhere && len(rooms[o.kind]) == 0 {
			continue
		}
		on := ggui.Equal(kind, o.kind)
		rows = append(rows, ui.ButtonWith(widget.Row(
			ggui.View(on, func(on bool) ggui.Widget { return radioDot(on) }),
			widget.Expanded(widget.Column(
				widget.Row(o.mark, widget.Text(o.label).Size(16).LineHeight(21.0/16).Weight(ggui.WeightRegular).Color(theme.Fg).NoWrap()).Gap(4).Align(widget.AlignCenter),
				widget.Text(o.note).Style(plain18).Weight(ggui.WeightRegular).Color(subtleColor),
			).Gap(4).Stretch()),
		).Gap(12).Align(widget.AlignStart), pick(o.kind)).Variant(bareRow).Start().Pad(0).Radius(0).Name(o.label).BindSelected(on))
	}
	return widget.Column(
		widget.Padding(widget.Column(rows...).Gap(15).Stretch(), 7, 0, 4, 0),
		ggui.View(kind, func(k eventPlaces) ggui.Widget {
			switch k {
			case placeUnset:
				return ggui.Empty()
			case placeElsewhere:
				where := of(draft, func(d eventDraft) string { return d.e.Where }, func(d *eventDraft, v string) { d.e.Where = v })
				return widget.Padding(questioned("Enter a location", true, fieldBox(where, "Event location", "Add a location, link, or something.", 100)), 16, 0, 0, 0)
			}
			channel := of(draft, func(d eventDraft) backend.ID { return d.e.Channel }, func(d *eventDraft, v backend.ID) { d.e.Channel = v })
			return widget.Padding(questioned("Select a channel", true, tallSelect(ui.Select(channel).Options(rooms[k]).Name("Event place").
				Format(func(id backend.ID) string { return names[id] }))), 16, 0, 0, 0)
		}),
	).Stretch()
}

// eventDetails asks what an event is about, when it is, and for a picture.
func (m *Model) eventDetails(draft *ggui.StateValue[eventDraft], live bool) ggui.Widget {
	clock := m.shape.clock()
	write := func(mins int) string { return time.Date(2000, 1, 1, mins/60, mins%60, 0, 0, time.UTC).Format(clock) }
	// The end keeps its distance from a start that is moved.
	move := func(d *eventDraft, to time.Time) {
		d.e.End = to.Add(d.e.End.Sub(d.e.Start))
		d.e.Start = to
	}
	when := func(name string, get func(eventDraft) time.Time, set func(*eventDraft, time.Time)) ggui.Widget {
		day := of(draft, func(d eventDraft) time.Time { return dayOf(get(d)) }, func(d *eventDraft, v time.Time) { set(d, atTime(v, minuteOf(get(*d)))) })
		mins := of(draft, func(d eventDraft) int { return minuteOf(get(d)) }, func(d *eventDraft, v int) { set(d, atTime(get(*d), v)) })
		var first int
		ggui.RunAction(func(u ggui.UI) { first = minuteOf(get(u.Peek(draft))) })
		return widget.Row(
			widget.Expanded(questioned(name+" Date", true, dateField(day, name+" Date", live && name == "Start"))),
			widget.Expanded(questioned(name+" Time", true, tallSelect(ui.Select(mins).Options(eventTimes(first)).Name(name+" Time").Disabled(live && name == "Start").Format(write)))),
		).Gap(16)
	}
	topic := of(draft, func(d eventDraft) string { return d.e.Name }, func(d *eventDraft, v string) { d.e.Name = v })
	about := of(draft, func(d eventDraft) string { return d.e.Description }, func(d *eventDraft, v string) { d.e.Description = v })
	repeat := of(draft, func(d eventDraft) backend.EventRepeat { return d.e.Repeat }, func(d *eventDraft, v backend.EventRepeat) { d.e.Repeat = v })
	parts := []ggui.Widget{
		widget.Padding(questioned("Event Topic", true, widget.AutoFocus(fieldBox(topic, "Event Topic", "What's your event?", 100))), 0, 0, 24, 0),
		when("Start", func(d eventDraft) time.Time { return d.e.Start }, move),
		ggui.If(ggui.Map(draft, func(d eventDraft) bool { return d.kind == placeElsewhere }), func() ggui.Widget {
			return when("End", func(d eventDraft) time.Time { return d.e.End }, func(d *eventDraft, v time.Time) { d.e.End = v })
		}),
		// What is offered follows from the day it starts on.
		ggui.View(ggui.Map(draft, func(d eventDraft) time.Time { return dayOf(d.e.Start) }), func(day time.Time) ggui.Widget {
			offered := []backend.EventRepeat{backend.RepeatNever, backend.RepeatWeekly, backend.RepeatFortnightly, backend.RepeatMonthly, backend.RepeatYearly, backend.RepeatDaily}
			if w := day.Weekday(); w != time.Saturday && w != time.Sunday {
				offered = append(offered, backend.RepeatWorkdays)
			}
			ggui.RunAction(func(u ggui.UI) {
				if u.Peek(draft).e.Repeat == backend.RepeatOther {
					offered = append(offered, backend.RepeatOther)
				}
			})
			return questioned("Event Frequency", true, tallSelect(ui.Select(repeat).Options(offered).Name("Event Frequency").Format(func(r backend.EventRepeat) string { return repeatChoice(r, day) })))
		}),
		questioned("Description", false, areaBox(about, "Event description", "Tell people a little more about your event. Markdown, new lines, and links are supported.", 90, 1000)),
		widget.Column(
			fieldLabel("Cover Image"),
			widget.Text("We recommend an image that's at least 800px wide and 320px tall.").Style(plain18).Color(subtleColor),
			m.eventPicture(draft),
		).Gap(4),
	}
	return widget.Column(parts...).Gap(16).Stretch()
}

// eventPicture is the button that puts a picture over an event, and the
// picture once there is one.
func (m *Model) eventPicture(draft *ggui.StateValue[eventDraft]) ggui.Widget {
	return ggui.View(ggui.Map(draft, func(d eventDraft) string { return d.e.ImageURL }), func(at string) ggui.Widget {
		name := "Upload Cover Image"
		if at != "" {
			name = "Change Cover Image"
		}
		button := ui.Button(name, func(u ggui.UI) {
			m.choosePicture(u, "Choose a cover image", coverPicture, func(u ggui.UI, _ string, data []byte) {
				d := u.Peek(draft)
				d.e.Cover, d.e.ImageURL = data, dataURL(data)
				u.Set(draft, d)
			})
		}).Size(ui.ButtonSmall).Name(name)
		if at == "" {
			return button
		}
		return widget.Column(widget.Padding(widget.Box(widget.AsyncImage(at).Loader(loadImage).Size(440, 176).Fit(ggui.FitCover).Alt("Cover image")).Radius(8).Clip(), 4, 0), button).Gap(4)
	})
}

// eventMade tells that an event is planned, with a link to send to others.
func (m *Model) eventMade(u ggui.UI, guild, at, event backend.ID) {
	s := m.session
	if s == nil {
		return
	}
	to := inviteTarget(s.Channels(guild), at)
	if !to.ID.Valid() {
		return
	}
	state := ggui.State(inviteState{loading: true})
	o := backend.InviteOptions{MaxAge: 7 * 24 * time.Hour}
	var made string
	m.attempt(func(ctx context.Context, s backend.Session) (err error) {
		made, err = s.CreateInvite(ctx, to.ID, o)
		return err
	}, func(u ggui.UI, err error) {
		if err != nil {
			u.Set(state, inviteState{err: "The link was not made: " + err.Error()})
			return
		}
		u.Set(state, inviteState{link: made + "?event=" + event.String(), options: o})
	})
	star := func(ink color.Color) ggui.Widget { return glyph("spark", 12).Color(ink) }
	sign := widget.Stack(widget.Padding(widget.Box(widget.Center(glyph("events", 30).Color(strongColor))).Size(64, 64).Radius(32).Fill(theme.Sidebar), 0, 12)).
		Over(widget.Align(star(rgb(0xfdc61b))).At(0, 1), ggui.EdgeInsets{}).
		Over(widget.Align(star(rgb(0x3fd9c8))).At(1, 0), ggui.EdgeInsets{})
	modal{
		title: "All set. Now share your event!", width: 482,
		head: widget.Padding(widget.Column(
			sign,
			widget.Padding(widget.Text("All set. Now share your event!").Size(24).LineHeight(32.0/24).Weight(ggui.WeightSemibold).Color(strongColor).Align(.5), 24, 0, 8, 0),
			widget.Text("Copy the event link below to invite people to your event. This also acts as a server invite link.").Size(16).LineHeight(1.25).Align(.5),
		).Align(widget.AlignCenter), 24, 24, 0, 24),
		body: widget.Column(
			copyLine(state),
			ggui.View(state, func(st inviteState) ggui.Widget {
				if st.link == "" {
					return widget.EmptyBox().Height(16)
				}
				return widget.Text("Your invite link expires in 7 days.").Size(12).LineHeight(16.0 / 12)
			}),
		).Gap(8).Stretch(),
	}.show(u)
}

// stamped is a time as calendars write it in an address or a file.
func stamped(t time.Time) string { return t.UTC().Format("20060102T150405Z") }

// calendarRule is how often an event comes again as calendars write it, or
// empty for once.
func calendarRule(e backend.GuildEvent) string {
	day := strings.ToUpper(e.Start.UTC().Format("Mon")[:2])
	switch e.Repeat {
	case backend.RepeatWeekly:
		return "FREQ=WEEKLY;INTERVAL=1;BYDAY=" + day
	case backend.RepeatFortnightly:
		return "FREQ=WEEKLY;INTERVAL=2;BYDAY=" + day
	case backend.RepeatMonthly:
		return fmt.Sprintf("FREQ=MONTHLY;BYDAY=%d%s", backend.NthWeekday(e.Start.UTC()), day)
	case backend.RepeatYearly:
		return "FREQ=YEARLY"
	case backend.RepeatDaily:
		return "FREQ=DAILY"
	case backend.RepeatWorkdays:
		return "FREQ=WEEKLY;BYDAY=MO,TU,WE,TH,FR"
	}
	return ""
}

func googleCalendar(e backend.GuildEvent) string {
	q := url.Values{"action": {"TEMPLATE"}, "text": {e.Name}, "dates": {stamped(e.Start) + "/" + stamped(e.End)}, "details": {e.Description}, "location": {e.Where}}
	if r := calendarRule(e); r != "" {
		q.Set("recur", "RRULE:"+r)
	}
	return "https://calendar.google.com/calendar/render?" + q.Encode()
}

func yahooCalendar(e backend.GuildEvent) string {
	q := url.Values{"v": {"60"}, "title": {e.Name}, "st": {stamped(e.Start)}, "et": {stamped(e.End)}, "desc": {e.Description}, "in_loc": {e.Where}}
	return "https://calendar.yahoo.com/?" + q.Encode()
}

func outlookCalendar(e backend.GuildEvent) string {
	q := url.Values{"path": {"/calendar/action/compose"}, "rru": {"addevent"}, "subject": {e.Name}, "startdt": {e.Start.UTC().Format(time.RFC3339)}, "enddt": {e.End.UTC().Format(time.RFC3339)}, "body": {e.Description}, "location": {e.Where}}
	return "https://outlook.live.com/calendar/0/deeplink/compose?" + q.Encode()
}

// calendarFile is an event as a file that calendars read.
func calendarFile(e backend.GuildEvent, now time.Time) string {
	plain := strings.NewReplacer("\\", "\\\\", ";", "\\;", ",", "\\,", "\r\n", "\\n", "\n", "\\n").Replace
	lines := []string{
		"BEGIN:VCALENDAR", "VERSION:2.0", "PRODID:-//ggdiko//EN", "BEGIN:VEVENT",
		"UID:" + e.ID.String() + "-" + stamped(e.Start), "DTSTAMP:" + stamped(now), "DTSTART:" + stamped(e.Start), "DTEND:" + stamped(e.End),
		"SUMMARY:" + plain(e.Name), "DESCRIPTION:" + plain(e.Description), "LOCATION:" + plain(e.Where),
	}
	if r := calendarRule(e); r != "" {
		lines = append(lines, "RRULE:"+r)
	}
	return strings.Join(append(lines, "END:VEVENT", "END:VCALENDAR", ""), "\r\n")
}

// saveCalendar asks where to keep the calendar file of an event.
func (m *Model) saveCalendar(u ggui.UI, e backend.GuildEvent) {
	dialogs, text := ggui.CurrentHost().Dialogs(), calendarFile(e, m.Now())
	u.Async(struct{}{}, func(context.Context, struct{}) (struct{}, error) {
		to, err := dialogs.SaveFile(platform.FileDialog{Title: "Save Event", FileName: "event.ics"})
		if errors.Is(err, platform.ErrCanceled) || err == nil && to == "" {
			return struct{}{}, nil
		}
		if err != nil {
			return struct{}{}, err
		}
		return struct{}{}, os.WriteFile(to, []byte(text), 0o644)
	}, func(u ggui.UI, _ struct{}, err error) {
		if err != nil {
			m.complain(u, "The event was not saved", err)
		}
	})
}

// dateField is a day, in a field that opens a calendar.
func dateField(day ggui.Binding[time.Time], name string, fixed bool) ggui.Widget {
	open := ggui.State(false)
	text := ggui.Derived(func(r ggui.Read) string { return r.Get(day).Format("Jan 2, 2006") })
	return widget.Popup(ui.ButtonWith(widget.Row(
		widget.Expanded(widget.TextOf(text).Size(16).LineHeight(1.25).Weight(ggui.WeightRegular).Color(theme.Fg).NoWrap()),
		glyph("events", 18).Color(theme.Fg),
	).Gap(8).Align(widget.AlignCenter), func(u ggui.UI) { u.Toggle(open) }).Variant(fieldLook).Start().Size(fieldSize).Name(name).Disabled(fixed),
		ggui.If(open, func() ggui.Widget {
			return widget.Box(ui.Calendar(day).Name(name+" calendar").OnChange(func(time.Time) { ggui.RunAction(ggui.SetTo(open, false)) })).
				Pad(12).Radius(8).Fill(overlayFill).Border(1, cardLine).Shadow(liftShadow...)
		})).BindOpen(open).Side(widget.PopupBottom).Align(widget.PopupStart).Gap(4)
}

var (
	// fieldLook is a button that looks like a field.
	fieldLook = buttonLook("field", func(t *theme.Theme) ui.ButtonStyle {
		return ui.ButtonStyle{Fill: inputFill, Hover: inputFill, Label: t.Fg, HoverLabel: t.Fg, Border: theme.InputBorder}
	})
	fieldSize = ui.NewVariant("field-40", func(*theme.Theme) ui.ButtonSize {
		return ui.ButtonSize{Height: 40, Pad: ggui.Insets(0, 12), Radius: 8}
	})
)

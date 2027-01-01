package app

import (
	"context"
	"fmt"
	"image/color"
	"math"
	"strconv"
	"time"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/platform"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

const (
	eventsWidth  = 604.0
	eventsHeight = 402.0
	eventWidth   = 680.0
	// seriesShown is how many more times a series is listed for, and by
	// how many more that grows.
	seriesShown = 4
)

// plain18 is a small line of text that says nothing of note.
var plain18 = ggui.TextStyle{Size: 14, LineHeight: 18.0 / 14}

// eventsDialog is Discord's Events: what a server has planned, who is
// interested, and for those who may, planning one more.
func (m *Model) eventsDialog(u ggui.UI, guild backend.ID) {
	g := m.guildNow(guild)
	if !g.ID.Valid() {
		return
	}
	plans := g.May.Has(backend.MayMakeEvents)
	state := m.plannedIn(guild)
	if !u.Peek(state).loading {
		m.askPlanned(guild)
	}
	var shown ggui.OverlayHandle
	title := ggui.Map(state, eventCount)
	head := []ggui.Widget{
		glyph("events", 24).Color(theme.MutedFg),
		widget.Padding(widget.TextOf(title).Size(16).LineHeight(1.25).Weight(ggui.WeightSemibold).Color(strongColor).NoWrap(), 0, 0, 0, 8),
	}
	if plans {
		head = append(head,
			widget.Padding(widget.Box(widget.EmptyBox()).Size(1, 16).Fill(rowTint), 0, 17),
			ui.Button("Create Event", func(u ggui.UI) { m.eventSteps(u, guild, backend.GuildEvent{}) }).Size(ui.ButtonSmall).Name("New event"))
	}
	head = append(head, widget.Spacer(),
		ui.ButtonWith(lucide.X.Icon().Size(24).Color(theme.MutedFg), func(ggui.UI) { shown.Dismiss() }).Variant(bareLook).Size(tool24).Name("Close"))
	centered := func(w ggui.Widget) ggui.Widget {
		return widget.Box(widget.Center(w)).Height(eventsHeight - 66)
	}
	list := ggui.View(state, func(st fetched[backend.GuildEvent]) ggui.Widget {
		switch {
		case st.loading:
			return centered(ui.Spinner().Size(24).Name("Loading events"))
		case st.err != "" && len(st.list) == 0:
			return centered(widget.Column(
				widget.Text(st.err).Color(theme.Destructive),
				ui.Button("Retry", func(ggui.UI) { m.askPlanned(guild) }).Secondary(),
			).Gap(16).Align(widget.AlignCenter))
		case len(st.list) == 0:
			words := []ggui.Widget{
				widget.Padding(widget.Text("There are no upcoming events.").Size(24).LineHeight(32.0/24).Weight(ggui.WeightSemibold).Color(strongColor), 0, 0, 8, 0),
				widget.Text("Schedule an event for any planned activity in your server.").Style(plain18),
			}
			if g.May.Has(backend.MayManageServer) {
				words = append(words, widget.Padding(widget.RichText(
					widget.Span("You can give other people permission to create events in "),
					widget.Span("Server Settings > Roles").Weight(ggui.WeightSemibold).Color(linkColor).OnTap(func() {
						shown.Dismiss()
						m.port.Post(func(u ggui.UI) { m.serverSettingsAt(u, guild, "Roles") })
					}), widget.Span("."),
				).Style(plain18), 4, 0, 0, 0))
			}
			return centered(widget.Column(words...).Align(widget.AlignCenter))
		}
		cards := make([]ggui.Widget, len(st.list))
		for i, e := range st.list {
			cards[i] = m.eventCard(g, e, func() { shown.Dismiss() })
		}
		return widget.Box(widget.Padding(widget.Column(cards...).Gap(8).Stretch(), 0, 24, 16, 24)).MinHeight(eventsHeight - 66)
	})
	box := widget.Box(widget.HugY(widget.Column(
		widget.Padding(widget.Row(head...).Align(widget.AlignCenter), 16, 24),
		widget.Flexible(widget.Scroll(list)),
	).Stretch())).Width(eventsWidth).Radius(12).Clip().Fill(theme.Card).Border(1, cardLine).Shadow(liftShadow...)
	shown = present(u, "Events", box)
}

// present shows a box as a dialog that says what it is called itself.
func present(u ggui.UI, name string, box ggui.Widget) ggui.OverlayHandle {
	return presentAs(u, name, box, true)
}

// presentAs is present for a dialog that may be one to leave by its own
// buttons alone, as one with much to fill in is.
func presentAs(u ggui.UI, name string, box ggui.Widget, lightly bool) ggui.OverlayHandle {
	return arrive(u, ggui.OverlaySpec{
		Layer: ggui.LayerModal, Modal: true, TrapFocus: true, DismissOnEsc: lightly, DismissOnScrim: lightly,
		Scrim: windowScrim,
		Build: func(func()) ggui.Widget {
			return widget.Padding(widget.Center(widget.Semantics(box, ggui.RoleDialog, name)), 56, 24)
		},
	})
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

// calendar is a moment by the day, as Discord writes those that passed.
func (m *Model) calendar(at time.Time) string {
	clock, now := m.shape.clock(), m.Now().Local()
	at = at.Local()
	day := func(t time.Time) time.Time { return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location()) }
	switch days := int(math.Round(day(at).Sub(day(now)).Hours() / 24)); {
	case days == 0:
		return "Today at " + at.Format(clock)
	case days == -1:
		return "Yesterday at " + at.Format(clock)
	case days == 1:
		return "Tomorrow at " + at.Format(clock)
	case days < 0 && days > -7:
		return "Last " + at.Format("Monday") + " at " + at.Format(clock)
	case days > 0 && days < 7:
		return at.Format("Monday") + " at " + at.Format(clock)
	}
	return at.Format("01/02/2006")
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

// eventStart is when an event starts as its card says it: that it is on,
// how soon it is in the hour before, or the day and time. With until it
// says too when one ends.
func (m *Model) eventStart(e backend.GuildEvent, until bool) ggui.Widget {
	text := func(words string, ink color.Color) *widget.TextWidget {
		return widget.Text(words).Style(line18).Weight(ggui.WeightSemibold).Color(ink).NoWrap()
	}
	clock := m.shape.clock()
	if e.Live {
		on := "Happening Now"
		if e.Channel.Valid() {
			on = "Live Now"
		}
		if !until || e.End.IsZero() {
			return text(on, goodColor)
		}
		return widget.RichText(widget.Span(on).Color(goodColor), widget.Span(" \u2014 Ends "+e.End.Local().Format(clock))).
			Style(line18).Weight(ggui.WeightSemibold).NoWrap()
	}
	switch soon := e.Start.Sub(m.Now()); {
	case soon < time.Minute:
		return text("Starting soon", brandInk)
	case soon <= time.Hour:
		return text(fmt.Sprintf("Starting in %dm", int(soon/time.Minute)), brandInk)
	}
	when := m.eventTime(e.Start.Local())
	if until && !e.End.IsZero() {
		if sameDay(e.Start, e.End) {
			when += " \u2014 " + e.End.Local().Format(clock)
		} else {
			when += " \u2014 " + m.eventTime(e.End.Local())
		}
	}
	return text(when, theme.Fg)
}

// nthWords are the words for which of its weekday in a month a day is.
var nthWords = []string{"", "first", "second", "third", "fourth", "fifth"}

// repeatChoice is how often an event comes again, as one chooses it for an
// event that starts at a time.
func repeatChoice(r backend.EventRepeat, at time.Time) string {
	day := at.Format("Monday")
	switch r {
	case backend.RepeatWeekly:
		return "Weekly on " + day
	case backend.RepeatFortnightly:
		return "Every other " + day
	case backend.RepeatMonthly:
		return "Monthly on the " + nthWords[backend.NthWeekday(at)] + " " + day
	case backend.RepeatYearly:
		return "Annually on " + at.Format("Jan 02")
	case backend.RepeatDaily:
		return "Every day"
	case backend.RepeatWorkdays:
		return "Every weekday (Monday to Friday)"
	case backend.RepeatOther:
		return "Custom"
	}
	return "Does not repeat"
}

// repeatNote is the same as the card of the event says it.
func repeatNote(r backend.EventRepeat, at time.Time) string {
	switch r {
	case backend.RepeatWeekly:
		return "Repeats every " + at.Format("Monday")
	case backend.RepeatFortnightly:
		return "Repeats every other " + at.Format("Monday")
	case backend.RepeatMonthly:
		return "Repeats monthly on the " + nthWords[backend.NthWeekday(at)] + " " + at.Format("Monday")
	case backend.RepeatYearly:
		return "Repeats every " + at.Format("Jan 02")
	case backend.RepeatDaily:
		return "Repeats every day"
	case backend.RepeatWorkdays:
		return "Repeats every weekday (Monday to Friday)"
	case backend.RepeatOther:
		return "Repeats"
	}
	return ""
}

// eventSign is the icon beside when an event starts.
func eventSign(e backend.GuildEvent) ggui.Widget {
	switch {
	case e.Live:
		return glyph("events", 20).Color(goodColor)
	case e.Repeat != backend.RepeatNever:
		return glyph("clock", 20).Color(brandInk)
	}
	return glyph("events", 20).Color(brandInk)
}

// eventPlace is where an event is held, with an icon in a color. A tap on
// a channel goes there.
func (m *Model) eventPlace(e backend.GuildEvent, gap float64, ink color.Color) ggui.Widget {
	mark, where := "", e.Where
	if e.Channel.Valid() {
		mark, where = "voice", cmpOr(m.channelName(e.Channel), "Unknown channel")
	}
	sign := ggui.Widget(glyph("place", 20).Color(ink))
	if mark != "" {
		sign = glyph(mark, 20).Color(ink)
	}
	return widget.Row(sign, widget.Flexible(widget.Text(where).Style(plain18).NoWrap().Ellipsis())).Gap(gap).Align(widget.AlignCenter)
}

// eventAbout is what an event is about, with its markup. pressed is for the
// card of one, which is pressed as a whole.
func (m *Model) eventAbout(guild backend.ID, e backend.GuildEvent, pressed bool) ggui.Widget {
	b := &bodyBuilder{m: m, msg: backend.Message{ChannelID: e.Channel, GuildID: guild}, size: cardText, pressed: pressed}
	return markupBlocks(b, e.Description)
}

// eventSummary is the card of an event without what can be done about it:
// when it is, who made it, how many are interested, what it is about.
func (m *Model) eventSummary(g backend.Guild, e backend.GuildEvent) []ggui.Widget {
	when := []ggui.Widget{m.eventStart(e, false)}
	if note := repeatNote(e.Repeat, e.Start.Local()); note != "" {
		when = append(when, widget.Text(note).Size(12).LineHeight(16.0/12).NoWrap())
	}
	head := []ggui.Widget{eventSign(e), widget.Padding(widget.Column(when...), 1, 0, 0, 8), widget.Spacer()}
	if e.By.ID.Valid() {
		head = append(head, widget.Padding(ui.Tooltip(opensProfile(m, e.By, picture(e.By.AvatarURL, e.By.Name, 20, 10)), "Created by "+e.By.Name), 0, 12, 0, 0))
	}
	head = append(head, widget.Box(widget.Row(
		glyph("members", 12), widget.Text(strconv.Itoa(e.Interested)).Style(plain18).NoWrap(),
	).Gap(4).Align(widget.AlignCenter)).Pad(1, 8).Radius(12).Fill(theme.Sidebar))
	parts := []ggui.Widget{
		widget.Row(head...).Align(widget.AlignStart),
		widget.Padding(widget.Text(e.Name).Size(20).LineHeight(1.2).Weight(ggui.WeightMedium).Color(strongColor), 12, 0, 8, 0),
	}
	if e.Description != "" {
		parts = append(parts, m.eventAbout(g.ID, e, true))
	}
	return parts
}

// eventFrame is the card that holds the parts of an event, with the
// picture of the event over them and foot under a line.
func eventFrame(image ggui.Widget, line color.Color, body []ggui.Widget, feet ...ggui.Widget) ggui.Widget {
	all := []ggui.Widget{}
	if image != nil {
		all = append(all, image)
	}
	all = append(all, widget.Padding(widget.Column(body...).Stretch(), 16))
	for _, foot := range feet {
		all = append(all, widget.EmptyBox().Height(1).Fill(rowTint), widget.Padding(foot, 12, 16, 16, 16))
	}
	return widget.Box(widget.Column(all...).Stretch()).Radius(8).Clip().Border(1, line)
}

// eventCover is the picture over the card of an event, or nil.
func eventCover(e backend.GuildEvent, width float64) ggui.Widget {
	if e.ImageURL == "" {
		return nil
	}
	return widget.AsyncImage(e.ImageURL).Loader(loadImage).Size(width, math.Round(width*.4)).Fit(ggui.FitCover).Alt("Event cover")
}

// eventCard is one event of the list: when, what and where, and the
// buttons to be interested in it or to be there. A tap shows all of it. out
// closes the list it is in; the card of one still being made has nil.
func (m *Model) eventCard(g backend.Guild, e backend.GuildEvent, out func()) ggui.Widget {
	feet := []ggui.Widget{m.eventPlace(e, 4, strongColor)}
	if out != nil {
		feet[0] = widget.Row(append([]ggui.Widget{widget.Expanded(feet[0])}, m.eventButtons(g, e, false, out)...)...).Gap(8).Align(widget.AlignCenter)
		if e.Repeat != backend.RepeatNever {
			feet = append(feet, widget.Box(m.eventSeries(g, e)).MaxHeight(180))
		}
	}
	if out == nil {
		return widget.Box(eventFrame(eventCover(e, 440), rowTint, m.eventSummary(g, e), feet...)).Radius(8).Fill(rowTint)
	}
	return ggui.View(ggui.Map(m.Call, func(c backend.Call) bool {
		return e.Live && e.Channel.Valid() && c.State != backend.CallNone && c.Channel == e.Channel
	}), func(there bool) ggui.Widget {
		line := color.Color(rowTint)
		if there {
			line = rgb(0x008043)
		}
		card := eventFrame(eventCover(e, eventsWidth-50), line, m.eventSummary(g, e), feet...)
		return ui.ButtonWith(card, func(u ggui.UI) { m.eventDialog(u, g.ID, e.ID, out) }).Variant(eventLook).Start().Pad(0).Radius(8).Name("Event: " + e.Name)
	})
}

// eventButtons are what can be done about an event: what its menu has, to
// send it to others, and to say that one is interested or to go there.
// They are large in the dialog of the event. away closes what they are in.
func (m *Model) eventButtons(g backend.Guild, e backend.GuildEvent, large bool, away func()) []ggui.Widget {
	size, icon, text := eventSmall, 16.0, 14.0
	if large {
		size, icon, text = eventButton, 20, 16
	}
	words := func(mark ggui.Widget, label string) ggui.Widget {
		label14 := widget.Text(label).Size(text).LineHeight(18.0 / 14).Weight(ggui.WeightMedium).NoWrap()
		if mark == nil {
			return label14
		}
		return widget.Row(mark, label14).Gap(4).Align(widget.AlignCenter)
	}
	more := ui.MenuWith(lucide.Ellipsis.Icon().Size(icon).Color(strongColor), m.eventEntries(g, e)...).Name("More about " + e.Name)
	more.Trigger().Secondary().Size(size).Pad((size2(large) - icon) / 2)
	share, mark := "Copy Link", ggui.Widget(lucide.Link.Icon().Size(icon))
	if e.Live && !large {
		share, mark = "Share", lucide.Share.Icon().Size(icon)
	}
	out := []ggui.Widget{more, ui.ButtonWith(words(mark, share), func(u ggui.UI) { m.shareEvent(u, g, e) }).Secondary().Size(size).Name(share)}
	if e.Live && e.Channel.Valid() {
		return append(out, ggui.View(ggui.Map(m.Call, func(c backend.Call) bool {
			return c.State != backend.CallNone && c.Channel == e.Channel
		}), func(there bool) ggui.Widget {
			name := "Join"
			if there {
				name = "Go To Channel"
			}
			return ui.ButtonWith(words(nil, name), func(u ggui.UI) {
				away()
				if there {
					m.goTo(u, g.ID, e.Channel, 0)
					return
				}
				m.JoinCall(u, e.Channel)
			}).Variant(successButton).Size(size).Name(name)
		}))
	}
	look, sure := ggui.Widget(glyph("bell", icon)), false
	if e.Going {
		look, sure = lucide.Check.Icon().Size(icon), true
	}
	going := ui.ButtonWith(words(look, "Interested"), func(ggui.UI) {
		m.do("That was not saved", func(ctx context.Context, s backend.Session) error {
			return s.SetInterested(ctx, g.ID, e.ID, !e.Going)
		}, func(ggui.UI) { m.askPlanned(g.ID) })
	}).Secondary()
	if sure {
		going = going.Variant(successButton)
	}
	return append(out, going.Size(size).Name("Interested in "+e.Name).Selected(e.Going))
}

var eventSmall = ui.NewVariant("event-small", func(*theme.Theme) ui.ButtonSize {
	return ui.ButtonSize{Height: 32, Pad: ggui.Insets(0, 12), Radius: 8}
})

// eventLook is the card of an event, a little lighter under the pointer.
var eventLook = buttonLook("event-card", func(t *theme.Theme) ui.ButtonStyle {
	return ui.ButtonStyle{Fill: overlayFill, Hover: rowTint, Label: t.Fg, HoverLabel: t.Fg}
})

func size2(large bool) float64 {
	if large {
		return 40
	}
	return 32
}

// eventSeries are the next times of an event that comes again.
func (m *Model) eventSeries(g backend.Guild, e backend.GuildEvent) ggui.Widget {
	many := ggui.State(seriesShown)
	rows := ggui.View(many, func(n int) ggui.Widget {
		list := make([]ggui.Widget, 0, n+1)
		for _, at := range e.Coming(n) {
			at = at.Local()
			when := m.eventTime(at)
			more := ui.MenuWith(lucide.Ellipsis.Icon().Size(16).Color(subtleColor), m.seriesEntries(g, e, at)...).Name("More options, " + when)
			more.Trigger().Ghost().Size(tool32)
			list = append(list, ui.ButtonWith(widget.Row(
				glyph("events", 20).Color(brandInk),
				widget.Expanded(widget.Text(when).Style(line18).Weight(ggui.WeightSemibold).Color(theme.Fg).NoWrap()),
				more,
			).Gap(8).Align(widget.AlignCenter), func(ggui.UI) {}).Variant(fullQuiet).Start().Pad(2, 0).Radius(4).Name("In the series: "+when))
		}
		if len(list) == n {
			list = append(list, widget.Padding(widget.Center(ui.ButtonWith(
				widget.Text("View future events").Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).NoWrap(),
				ggui.SetTo(many, n+seriesShown)).Variant(linkWords).Pad(0).Radius(0).Name("View future events")), 8, 0, 0, 0))
		}
		return widget.Column(list...).Stretch()
	})
	return widget.Column(
		widget.Padding(widget.Text("Events in series").Style(line18).Weight(ggui.WeightMedium).Color(strongColor), 4, 0, 8, 0),
		widget.Flexible(widget.Scroll(rows)),
	).Stretch()
}

// eventAddress is the address of an event.
func eventAddress(guild backend.ID, e backend.GuildEvent) string {
	return "https://discord.com/events/" + guild.String() + "/" + e.ID.String()
}

// shareEvent shows an invite that leads to an event. Who may invite nobody
// has the address of the event copied.
func (m *Model) shareEvent(u ggui.UI, g backend.Guild, e backend.GuildEvent) {
	if m.session != nil {
		if to := inviteTarget(m.session.Channels(g.ID), e.Channel); to.ID.Valid() {
			m.inviteTo(u, to, e.ID)
			return
		}
	}
	ggui.CurrentClipboard().Write(eventAddress(g.ID, e))
}

// calendars are the ways to note a time of an event in a calendar.
func (m *Model) calendars(e backend.GuildEvent, at time.Time) ui.SubmenuEntry {
	end := at.Add(time.Hour)
	if !e.End.IsZero() {
		end = at.Add(e.End.Sub(e.Start))
	}
	e.Start, e.End = at, end
	if e.Channel.Valid() {
		e.Where = "https://discord.com/channels/" + e.Channel.String()
	}
	open := func(name, url string) ui.MenuEntry {
		return ui.MenuItem(name, func(ggui.UI) { _ = platform.OpenURL(url) })
	}
	return ui.Submenu("Add to Calendar",
		open("Add to Google Calendar", googleCalendar(e)),
		ui.MenuItem("Download ICS file", func(u ggui.UI) { m.saveCalendar(u, e) }),
		open("Add to Yahoo", yahooCalendar(e)),
		open("Add to Outlook", outlookCalendar(e)),
	)
}

// eventEntries are the menu of an event.
func (m *Model) eventEntries(g backend.Guild, e backend.GuildEvent) []ui.MenuEntry {
	var out []ui.MenuEntry
	mine := g.May.Has(backend.MayManageEvents) || e.By.ID.Valid() && e.By.ID == m.self
	if !e.Live {
		out = append(out, m.calendars(e, e.Start))
	}
	if mine && !e.Live {
		out = append(out, m.posted("Start Event", func(u ggui.UI) { m.startEvent(u, g, e) }))
	}
	if mine {
		out = append(out, m.posted("Edit Event", func(u ggui.UI) { m.eventSteps(u, g.ID, e) }))
	}
	switch {
	case mine && e.Live:
		out = append(out, m.posted("End Event", func(u ggui.UI) {
			m.confirm(u, "End Event", []widget.TextSpan{widget.Span("Are you sure you want to end the event?")}, "Yes, end the event", func(ggui.UI) {
				m.do("The event was not ended", func(ctx context.Context, s backend.Session) error {
					return s.EndEvent(ctx, g.ID, e.ID)
				}, func(ggui.UI) { m.askPlanned(g.ID) })
			})
		}).Destructive())
	case mine && e.Repeat != backend.RepeatNever:
		out = append(out, m.cancelSeries(g, e, e.Start))
	case mine:
		out = append(out, m.posted("Cancel Event", func(u ggui.UI) { m.cancelEvent(u, g, e) }).Destructive())
	}
	out = append(out, ui.MenuItem("Copy Event Link", func(ggui.UI) { ggui.CurrentClipboard().Write(eventAddress(g.ID, e)) }))
	out = m.withID(out, "Copy Event ID", e.ID)
	return m.withRecurrence(out, e, e.Start)
}

// withRecurrence adds to a menu the ID of one time of a series, where it
// has the ID of the event already.
func (m *Model) withRecurrence(out []ui.MenuEntry, e backend.GuildEvent, at time.Time) []ui.MenuEntry {
	if e.Repeat == backend.RepeatNever || !m.shape.opts.Developer {
		return out
	}
	return append(out, ui.MenuItem("Copy Recurrence ID", func(ggui.UI) {
		ggui.CurrentClipboard().Write(backend.IDAt(at).String())
	}).Leading(glyph("id", 20)))
}

// seriesEntries are the menu of one of the next times of a series.
func (m *Model) seriesEntries(g backend.Guild, e backend.GuildEvent, at time.Time) []ui.MenuEntry {
	out := []ui.MenuEntry{m.calendars(e, at)}
	if g.May.Has(backend.MayManageEvents) || e.By.ID.Valid() && e.By.ID == m.self {
		out = append(out, m.posted("Edit Event", func(u ggui.UI) { m.eventSteps(u, g.ID, e) }), m.cancelSeries(g, e, at))
	}
	out = append(out, ui.MenuItem("Copy Event Link", func(ggui.UI) { ggui.CurrentClipboard().Write(eventAddress(g.ID, e)) }))
	return m.withRecurrence(m.withID(out, "Copy Event ID", e.ID), e, at)
}

// cancelSeries calls off one time of a series, or all of it.
func (m *Model) cancelSeries(g backend.Guild, e backend.GuildEvent, at time.Time) ui.MenuEntry {
	return ui.Submenu("Cancel Event",
		m.posted("Cancel this Event", func(u ggui.UI) {
			m.askCancel(u, func(ctx context.Context, s backend.Session) error { return s.SkipEvent(ctx, g.ID, e.ID, at) }, g.ID)
		}).Destructive(),
		m.posted("Cancel all Events in this Series", func(u ggui.UI) { m.cancelEvent(u, g, e) }).Destructive(),
	)
}

func (m *Model) cancelEvent(u ggui.UI, g backend.Guild, e backend.GuildEvent) {
	m.askCancel(u, func(ctx context.Context, s backend.Session) error { return s.CancelEvent(ctx, g.ID, e.ID) }, g.ID)
}

func (m *Model) askCancel(u ggui.UI, work func(context.Context, backend.Session) error, guild backend.ID) {
	var shown ggui.OverlayHandle
	shown = modal{
		title: "Cancel Event?", width: 400, sure: true,
		under: widget.Text("Are you sure you want to cancel this event?").Size(16).LineHeight(1.25).Color(subtleColor),
		buttons: []*ui.ButtonWidget{
			ui.Button("Never Mind", func(ggui.UI) { shown.Dismiss() }).Secondary(),
			ui.Button("Cancel Event", func(ggui.UI) {
				shown.Dismiss()
				m.do("The event was not canceled", work, func(ggui.UI) { m.askPlanned(guild) })
			}).Destructive().Name("Cancel the event"),
		},
	}.show(u)
}

// startEvent asks before an event begins. One in a voice channel takes
// the account there.
func (m *Model) startEvent(u ggui.UI, g backend.Guild, e backend.GuildEvent) {
	var shown ggui.OverlayHandle
	shown = modal{
		title: e.Name,
		under: widget.Text("You are about to start this event").Size(16).LineHeight(1.25).Color(subtleColor),
		body:  m.eventCard(g, e, nil),
		buttons: []*ui.ButtonWidget{ui.Button("Start Event", func(ggui.UI) {
			shown.Dismiss()
			m.do("The event was not started", func(ctx context.Context, s backend.Session) error {
				return s.StartEvent(ctx, g.ID, e.ID)
			}, func(u ggui.UI) {
				m.askPlanned(g.ID)
				if e.Channel.Valid() {
					m.JoinCall(u, e.Channel)
				}
			})
		}).Variant(successButton).Name("Start the event")},
	}.show(u)
}

// eventDialog is all there is to an event: what its card says and where it
// is, and who is interested. out closes the list it was opened from.
func (m *Model) eventDialog(u ggui.UI, guild, event backend.ID, out func()) {
	g := m.guildNow(guild)
	planned := ggui.Map(m.plannedIn(guild), func(st fetched[backend.GuildEvent]) backend.GuildEvent {
		for _, e := range st.list {
			if e.ID == event {
				return e
			}
		}
		return backend.GuildEvent{}
	}).WithEqual(func(a, b backend.GuildEvent) bool { return false })
	people := ggui.State(false)
	tab := func(on bool, name string) ggui.Widget {
		lit := ggui.Equal(people, on)
		ink := ggui.Map(lit, func(lit bool) color.Color {
			if lit {
				return strongColor
			}
			return subtleColor
		})
		return ui.ButtonWith(widget.Stack(
			widget.Padding(widget.Text(name).Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).BindColor(ink).NoWrap(), 0, 0, 16, 0),
		).Over(widget.Align(ggui.If(lit, func() ggui.Widget {
			return widget.Row(widget.Expanded(widget.EmptyBox().Height(2).Radius(1).Fill(textBrand)))
		})).At(0, 1), ggui.EdgeInsets{}), ggui.SetTo(people, on)).Variant(bareLook).Pad(0).Radius(0).Name(name).BindSelected(lit)
	}
	var shown ggui.OverlayHandle
	away := func() {
		shown.Dismiss()
		out()
	}
	title := ""
	for _, e := range u.Peek(m.plannedIn(guild)).list {
		if e.ID == event {
			title = e.Name
		}
	}
	body := ggui.View(planned, func(e backend.GuildEvent) ggui.Widget {
		if !e.ID.Valid() {
			// It is over, or was called off.
			return widget.Text("This event is over.").Size(16).LineHeight(1.25)
		}
		tabs := widget.Stack(widget.Column(widget.EmptyBox().Height(34), widget.EmptyBox().Height(2).Radius(1).Fill(rowTint)).Stretch()).
			Over(widget.Row(tab(false, "Event Info"), tab(true, strconv.Itoa(e.Interested)+" Interested")).Gap(32), ggui.EdgeInsets{})
		return widget.Column(tabs, ggui.If(people, func() ggui.Widget { return m.eventPeople(g, e) }).
			Else(func() ggui.Widget { return m.eventInfo(g, e) })).Stretch()
	})
	foot := ggui.View(planned, func(e backend.GuildEvent) ggui.Widget {
		if !e.ID.Valid() {
			return ggui.Empty()
		}
		return widget.Padding(widget.Row(append([]ggui.Widget{widget.Spacer()}, m.eventButtons(g, e, true, away)...)...).Gap(8), 24, 24, 24, 24)
	})
	shown = modal{title: title, width: eventWidth, body: body, more: foot, flush: true}.show(u)
}

// eventInfo is the first part of the dialog of an event.
func (m *Model) eventInfo(g backend.Guild, e backend.GuildEvent) ggui.Widget {
	line := func(mark ggui.Widget, text string) ggui.Widget {
		return widget.Row(mark, widget.Flexible(widget.Text(text).Style(plain18).NoWrap().Ellipsis())).Gap(8).Align(widget.AlignCenter)
	}
	when := []ggui.Widget{m.eventStart(e, true)}
	if note := repeatNote(e.Repeat, e.Start.Local()); note != "" {
		when = append(when, widget.Text(note).Size(12).LineHeight(16.0/12).NoWrap())
	}
	interested := countOf(e.Interested, "person") + " is interested"
	if e.Interested != 1 {
		interested = strconv.Itoa(e.Interested) + " people are interested"
	}
	rows := []ggui.Widget{
		line(serverFace(g.IconURL, g.Name, 20, 6), g.Name),
		m.eventPlace(e, 8, theme.MutedFg),
		line(glyph("members", 20).Color(theme.MutedFg), interested),
	}
	if e.By.ID.Valid() {
		rows = append(rows, opensProfile(m, e.By, line(picture(e.By.AvatarURL, e.By.Name, 20, 10), "Created by "+e.By.Name)))
	}
	out := []ggui.Widget{
		widget.Padding(widget.Row(eventSign(e), widget.Padding(widget.Column(when...), 1, 0, 0, 0)).Gap(8).Align(widget.AlignStart), 28, 0, 0, 0),
		widget.Padding(widget.Text(e.Name).Size(20).LineHeight(1.2).Weight(ggui.WeightSemibold).Color(strongColor), 16, 0),
	}
	if cover := eventCover(e, eventWidth-50); cover != nil {
		out = append([]ggui.Widget{widget.Padding(widget.Box(cover).Radius(8).Clip(), 24, 0, 0, 0)}, out...)
	}
	out = append(out, widget.Column(rows...).Gap(8).Stretch())
	if e.Description != "" {
		out = append(out, widget.Padding(m.eventAbout(g.ID, e, false), 16, 0, 0, 0))
	}
	if e.Repeat != backend.RepeatNever {
		out = append(out, widget.Padding(widget.Row(widget.Expanded(widget.EmptyBox().Height(1).Fill(rowTint))), 32, 0, 8, 0), widget.Padding(m.eventSeries(g, e), 0, 12))
	}
	return widget.Column(append(out, widget.EmptyBox().Height(24))...).Stretch()
}

// eventPeople are those interested in an event.
func (m *Model) eventPeople(g backend.Guild, e backend.GuildEvent) ggui.Widget {
	return ggui.Component(func(ggui.Build) ggui.Widget {
		state := ggui.State(fetched[backend.User]{loading: true}).WithEqual(func(a, b fetched[backend.User]) bool { return false })
		var got []backend.User
		m.attempt(func(ctx context.Context, s backend.Session) (err error) {
			got, err = s.EventPeople(ctx, g.ID, e.ID)
			return err
		}, func(u ggui.UI, err error) {
			next := fetched[backend.User]{list: got}
			if err != nil {
				next.err = sentence(err)
			}
			u.Set(state, next)
		})
		return widget.Padding(ggui.View(state, func(st fetched[backend.User]) ggui.Widget {
			switch {
			case st.loading:
				return widget.Box(widget.Center(ui.Spinner().Size(20).Name("Loading people"))).Height(40)
			case st.err != "":
				return widget.Text(st.err).Style(plain18).Color(theme.Destructive)
			}
			rows := make([]ggui.Widget, len(st.list))
			for i, who := range st.list {
				rows[i] = profilePopup(m, who, widget.PopupRight, func(open ggui.Action) ggui.Widget {
					return ui.ButtonWith(widget.Box(widget.Row(
						picture(who.AvatarURL, who.Name, 24, 12),
						widget.Flexible(widget.Text(who.Name).Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).Color(theme.Fg).NoWrap().Ellipsis()),
					).Gap(10).Align(widget.AlignCenter)).Height(40), open).Variant(fullQuiet).Start().Pad(0, 8, 0, 0).Radius(4).Name(who.Name)
				})
			}
			return widget.Box(widget.Scroll(widget.Column(rows...).Gap(1).Stretch())).MaxHeight(360)
		}), 24, 4, 8, 4)
	})
}

// eventCount heads the list: how many events, once that is known.
func eventCount(st fetched[backend.GuildEvent]) string {
	if st.loading || len(st.list) == 0 {
		return "Events"
	}
	return countOf(len(st.list), "Event")
}

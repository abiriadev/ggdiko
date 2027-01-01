package app

import (
	"strings"
	"testing"
	"time"

	"github.com/ironpark/ggui"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/backend/fake"
)

// tallWindow is a window with room for a whole dialog.
var tallWindow = ggui.Sz(1100, 1000)

func TestEvents(t *testing.T) {
	h := ready(t, desktop)
	events := func() []backend.GuildEvent {
		list, err := h.s.Events(t.Context(), fake.DemoGuild)
		if err != nil {
			t.Fatal(err)
		}
		return list
	}
	h.p.Tap("2 Events")
	h.see("Release party")
	h.see("Toolkit meetup")
	h.see("The lodge by the lake")
	h.shot("events", desktop)

	// Being interested is counted.
	h.p.Tap("Interested in Release party")
	h.wait("interested", func() bool { e := events()[0]; return e.Going && e.Interested == 4 })

	// One more is planned, in three steps: somewhere else, first.
	h.named("New event")
	h.p.Tap("New event")
	h.named("Somewhere Else")
	h.p.Tap("Somewhere Else")
	h.typed("Event location", "The pier")
	h.shot("events-where", desktop)
	h.p.Tap("Next")
	h.typed("Event Topic", "Night swim")
	h.p.Tap("Event Frequency")
	h.p.Tap("Every day")
	h.p.Tap("Start Date")
	h.named("Start Date calendar")
	h.shot("events-day", tallWindow)
	h.p.Key("escape")
	h.shot("events-about", tallWindow)
	h.p.Tap("Next")
	h.see("Here's a preview of your event.")
	h.see("Repeats every day")
	h.shot("events-review", tallWindow)
	h.p.Tap("Create Event")
	h.wait("the new event", func() bool {
		for _, e := range events() {
			if e.Name == "Night swim" && e.Where == "The pier" && e.End.Equal(e.Start.Add(2*time.Hour)) && e.Repeat == backend.RepeatDaily {
				return true
			}
		}
		return false
	})
	// Then there is a link to send.
	h.see("All set. Now share your event!")
	h.named("Copy link")
	h.shot("events-made", tallWindow)
	h.p.Key("escape")
	h.see("Night swim")
	h.see("Events in series")
	h.shot("events-list", tallWindow)

	// A tap on one shows all of it, and who is interested.
	h.p.Tap("Event: Release party")
	h.named("Event Info")
	h.see("4 people are interested")
	h.see("Created by Marlow")
	h.shot("event", tallWindow)
	h.p.Tap("4 Interested")
	h.named("Hazel")
	h.shot("event-people", tallWindow)
	h.p.Key("escape")

	// One is changed.
	h.p.Tap("More about Toolkit meetup")
	h.shot("event-menu", tallWindow)
	h.p.Tap("Edit Event")
	h.named("Next")
	h.p.Tap("Next")
	h.typed("Event Topic", "Toolkit supper")
	h.p.Tap("Next")
	h.named("Save Event")
	h.p.Tap("Save Event")
	h.wait("the new name", func() bool {
		for _, e := range events() {
			if e.Name == "Toolkit supper" && e.Where == "The lodge by the lake" && e.Repeat == backend.RepeatNever {
				return true
			}
		}
		return false
	})

	// And one is canceled.
	h.named("More about Release party")
	h.p.Tap("More about Release party")
	h.p.Tap("Cancel Event")
	h.named("Cancel the event")
	h.shot("events-cancel", tallWindow)
	h.p.Tap("Cancel the event")
	h.wait("the canceled event", func() bool {
		for _, e := range events() {
			if e.Name == "Release party" {
				return false
			}
		}
		return true
	})
	h.gone("Release party")
}

// TestEventStarts has an event begin, and go on.
func TestEventStarts(t *testing.T) {
	h := ready(t, desktop)
	h.p.Tap("2 Events")
	h.named("More about Release party")
	h.p.Tap("More about Release party")
	h.p.Tap("Start Event")
	h.see("You are about to start this event")
	h.shot("event-start", tallWindow)
	h.p.Tap("Start the event")
	h.wait("the call", func() bool { return h.p.Read(h.m.Call).Channel == fake.DemoVoice })
	h.named("Go To Channel")
	h.shot("event-live", tallWindow)
	h.p.Tap("More about Release party")
	h.p.Tap("End Event")
	h.named("Yes, end the event")
	h.p.Tap("Yes, end the event")
	h.gone("Release party")
}

func TestComing(t *testing.T) {
	at := time.Date(2026, 1, 30, 18, 0, 0, 0, time.UTC) // the fifth Friday
	for _, tt := range []struct {
		repeat backend.EventRepeat
		want   string
		choice string
	}{
		{backend.RepeatNever, "", "Does not repeat"},
		{backend.RepeatWeekly, "Feb 6, Feb 13, Feb 20", "Weekly on Friday"},
		{backend.RepeatFortnightly, "Feb 13, Feb 27, Mar 13", "Every other Friday"},
		{backend.RepeatMonthly, "May 29, Jul 31, Oct 30", "Monthly on the fifth Friday"},
		{backend.RepeatYearly, "Jan 30, Jan 30, Jan 30", "Annually on Jan 30"},
		{backend.RepeatDaily, "Jan 31, Feb 1, Feb 2", "Every day"},
		{backend.RepeatWorkdays, "Feb 2, Feb 3, Feb 4", "Every weekday (Monday to Friday)"},
	} {
		e := backend.GuildEvent{Start: at, Repeat: tt.repeat}
		var got []string
		for _, next := range e.Coming(3) {
			got = append(got, next.Format("Jan 2"))
		}
		if s := strings.Join(got, ", "); s != tt.want {
			t.Errorf("%s: %s, want %s", tt.choice, s, tt.want)
		}
		if s := repeatChoice(tt.repeat, at); s != tt.choice {
			t.Errorf("%q, want %q", s, tt.choice)
		}
	}
	e := backend.GuildEvent{Start: at.Add(351 * time.Millisecond), Repeat: backend.RepeatDaily, Skipped: []time.Time{at.AddDate(0, 0, 1)}}
	if got := e.Coming(1); len(got) != 1 || got[0].Unix() != at.AddDate(0, 0, 2).Unix() {
		t.Errorf("after one called off: %v", got)
	}
}

func TestEventTimes(t *testing.T) {
	if got := eventTimes(18 * 60); len(got) != 96 || got[72] != 18*60 {
		t.Errorf("%d times, the 73rd %d", len(got), got[72])
	}
	if got := eventTimes(7); len(got) != 97 || got[1] != 7 || got[2] != 15 {
		t.Errorf("an odd time: %v", got[:3])
	}
	if got := eventTimes(23*60 + 50); got[len(got)-1] != 23*60+50 {
		t.Errorf("the last is %d", got[len(got)-1])
	}
}

func TestCalendarFile(t *testing.T) {
	at := time.Date(2027, 1, 1, 6, 0, 0, 0, time.UTC)
	text := calendarFile(backend.GuildEvent{ID: 7, Name: "Tea, twice", Description: "a\nb", Start: at, End: at.Add(time.Hour), Repeat: backend.RepeatFortnightly}, at)
	for _, want := range []string{"DTSTART:20270101T060000Z\r\n", "DTEND:20270101T070000Z\r\n", `SUMMARY:Tea\, twice`, `DESCRIPTION:a\nb`, "RRULE:FREQ=WEEKLY;INTERVAL=2;BYDAY=FR\r\n"} {
		if !strings.Contains(text, want) {
			t.Errorf("no %q in %q", want, text)
		}
	}
}

package app

import (
	"testing"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/backend/fake"
)

func TestEvents(t *testing.T) {
	h := ready(t, desktop)
	events := func() []backend.GuildEvent {
		list, err := h.s.Events(t.Context(), fake.DemoGuild)
		if err != nil {
			t.Fatal(err)
		}
		return list
	}
	h.p.Tap("Events")
	h.see("Release party")
	h.see("Toolkit meetup")
	h.see("The lodge by the lake")
	h.shot("events", desktop)

	// Being interested is counted.
	h.p.Tap("Interested in Release party")
	h.wait("interested", func() bool { e := events()[0]; return e.Going && e.Interested == 4 })

	// One more is planned, somewhere else.
	h.named("New event")
	h.p.Tap("New event")
	h.named("Event Topic")
	h.typed("Event location", "The pier")
	h.typed("Event Topic", "Night swim")
	h.shot("events-create", desktop)
	h.p.Tap("Create Event")
	h.wait("the new event", func() bool {
		for _, e := range events() {
			if e.Name == "Night swim" && e.Where == "The pier" && e.End.After(e.Start) {
				return true
			}
		}
		return false
	})
	h.see("Night swim")

	// And one is canceled.
	h.named("Cancel Release party")
	h.p.Tap("Cancel Release party")
	h.shot("events-cancel", desktop)
	h.named("Cancel Event")
	h.p.Tap("Cancel Event")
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

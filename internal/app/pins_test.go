package app

import (
	"testing"

	"github.com/abiriadev/ggdiko/internal/backend/fake"
)

// The pin of the header has a dot while some pins were not looked at, and
// loses it as its list opens.
func TestNewPins(t *testing.T) {
	h := ready(t, desktop)
	h.open(fake.DemoRandom)
	if !h.p.Read(h.m.Current).NewPins {
		t.Fatal("no new pins")
	}
	h.shot("pins-new", desktop)
	h.p.Tap("Pinned Messages")
	h.wait("the pins to be seen", func() bool { return !h.p.Read(h.m.Current).NewPins })
}

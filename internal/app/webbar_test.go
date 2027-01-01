package app

import (
	"testing"
	"time"

	"github.com/abiriadev/ggdiko/internal/backend/fake"
)

// TestWebBar has the word on web pages stay away once it was put away, in
// that channel.
func TestWebBar(t *testing.T) {
	h := ready(t, desktop)
	h.named("Dismiss")
	h.p.Settle(300 * time.Millisecond)
	h.shot("web-bar", desktop)
	h.p.Tap("Dismiss")
	h.gone("Dismiss")
	h.open(fake.DemoDev)
	h.named("Dismiss")
	h.open(fake.DemoGeneral)
	h.gone("Dismiss")
}

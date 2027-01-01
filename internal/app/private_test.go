package app

import (
	"context"
	"testing"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/backend/fake"
)

// TestPrivateChannel puts a lock where not everyone may come.
func TestPrivateChannel(t *testing.T) {
	h := ready(t, desktop)
	if err := h.s.SetOverwrite(context.Background(), fake.DemoRandom, backend.Overwrite{ID: fake.DemoGuild, Deny: backend.MayView}); err != nil {
		t.Fatal(err)
	}
	h.open(fake.DemoRandom)
	h.wait("a private channel", func() bool { h.p.Frame(); return h.p.Read(h.m.Current).Private })
	h.p.Do(h.m.JumpToTop)
	h.shot("private", desktop)
	if got := markName(h.p.Read(h.m.Current)); got != "hash-lock" {
		t.Errorf("icon %q", got)
	}
}

package app

import (
	"testing"
	"time"

	"github.com/ironpark/ggui"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/backend/fake"
)

func TestRoughSize(t *testing.T) {
	for n, want := range map[int64]string{1: "1 MB", 77008: "1 MB", 1500 * 1024: "2 MB", 2500 * 1000 * 1024: "2.5 GB"} {
		if got := roughSize(n); got != want {
			t.Errorf("%d bytes are %q, not %q", n, got, want)
		}
	}
}

// TestViewerGoesThrough steps through the pictures of a message by the keys
// and by the small ones at the foot.
func TestViewerGoesThrough(t *testing.T) {
	h := ready(t, desktop)
	pic := func(name string, w, ht int) backend.Attachment {
		return backend.Attachment{Name: name, ContentType: "image/png", Size: 77008, Picture: backend.Picture{URL: "demo:" + name, Width: w, Height: ht}}
	}
	h.s.Receive(fake.DemoGeneral, backend.Message{Author: fake.DemoFriend,
		Attachments: []backend.Attachment{pic("ocean", 520, 300), pic("forest", 300, 500), pic("sunset", 400, 400)}})
	tap := func(role ggui.Role, name string) {
		t.Helper()
		h.wait(name, func() bool { _, ok := h.p.FindSemantics(role, name); return ok })
		node, _ := h.p.FindSemantics(role, name)
		h.p.Click(node.Rect.Center())
	}
	tap(ggui.RoleImage, "ocean")
	h.named("Previous")
	h.p.Advance(time.Second)
	h.shot("viewer-many", desktop)
	h.p.Key("left")
	h.p.Advance(time.Second)
	h.shot("viewer-many-last", desktop)
	tap(ggui.RoleButton, "Item 2 of 3")
	h.p.Tap("More")
	h.see("View Details")
	h.p.Advance(time.Second)
	h.shot("viewer-many-details", desktop)
}

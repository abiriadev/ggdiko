package app

import (
	"testing"

	"github.com/ironpark/ggui"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// The word before the caret is completed, wherever that is.
func TestCompletesAtTheCaret(t *testing.T) {
	h := ready(t, desktop)
	h.wait("the members", func() bool { return len(h.p.Read(h.m.Members).Rows) > 0 })
	h.p.Set(h.m.Draft, "ask @ma there")
	h.p.Frame()
	if list := h.p.Read(h.m.Offers.List); len(list) != 0 {
		t.Fatalf("offered at the end: %+v", list)
	}
	h.p.Key("ArrowLeft", "ArrowLeft", "ArrowLeft", "ArrowLeft", "ArrowLeft", "ArrowLeft")
	h.wait("the offers", func() bool { return len(h.p.Read(h.m.Offers.List)) == 2 })
	h.p.Key("Enter")
	if got := h.p.Read(h.m.Draft); got != "ask @Marlow  there" {
		t.Fatalf("draft = %q", got)
	}
	// The caret is after the name, and goes on there.
	h.p.Frame()
	h.p.Text("#ra")
	h.wait("the channels", func() bool { return len(h.p.Read(h.m.Offers.List)) == 3 })
	h.p.Key("Tab")
	if got := h.p.Read(h.m.Draft); got != "ask @Marlow #random  there" {
		t.Fatalf("draft = %q", got)
	}
}

// A message that is edited offers its completions by the word.
func TestCompletesWhileEditing(t *testing.T) {
	h := ready(t, desktop)
	h.wait("the members", func() bool { return len(h.p.Read(h.m.Members).Rows) > 0 })
	h.p.Set(h.m.Draft, "the last")
	h.p.Tap("Send")
	h.wait("the message", func() bool {
		msgs := h.p.Read(h.m.Messages)
		return msgs[len(msgs)-1].Content == "the last" && msgs[len(msgs)-1].ID.Valid()
	})
	h.p.Do(func(u ggui.UI) { h.m.EditLast(u) })
	h.p.Frame()
	h.p.Frame()
	h.p.Text(" @")
	h.wait("the list", func() bool { _, ok := h.p.Find("Complete @Marlow"); return ok })
	h.shot("edit-offers", desktop)
	h.p.Text("ma")
	h.wait("fewer", func() bool { return len(h.p.Read(h.m.EditOffers.List)) == 2 })
	h.shot("edit-offers-matching", desktop)
	if len(h.p.Read(h.m.Offers.List)) != 0 {
		t.Error("the composer offers them as well")
	}
	h.p.Key("Enter")
	if got := h.p.Read(h.m.EditDraft); got != "the last @Marlow " {
		t.Fatalf("draft = %q", got)
	}
	h.p.Frame()
	h.p.Text("@")
	h.wait("the list again", func() bool { return len(h.p.Read(h.m.EditOffers.List)) > 0 })
	h.p.Key("Escape") // which gives the edit up, as in Discord
	if h.p.Read(h.m.Editing).ID.Valid() {
		t.Error("still edited after Escape")
	}
}

// The address of a GIF is not read over the GIF itself.
func TestGIFWithoutItsAddress(t *testing.T) {
	still := backend.Picture{URL: "https://example.com/w.gif", Width: 320, Height: 240}
	msg := backend.Message{Content: "https://example.com/w", Embeds: []backend.Embed{{URL: "https://example.com/w", Image: still, Video: true,
		VideoURL: "https://example.com/w.mp4", GIF: backend.GIF{URL: "https://example.com/w", Preview: still}}}}
	if !justItsPicture(msg) {
		t.Error("its address shows")
	}
	msg.Content += " look"
	if justItsPicture(msg) {
		t.Error("what was said with it does not show")
	}
}

package app

import (
	"testing"
	"time"

	"github.com/ironpark/ggui"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/backend/fake"
)

// TestMessageKeys goes through the messages by keys, and acts on them.
func TestMessageKeys(t *testing.T) {
	h := ready(t, desktop)
	sent := h.s.Receive(fake.DemoGeneral, backend.Message{Author: fake.DemoMe, Content: "the kettle is on"})
	h.wait("the message", func() bool {
		msgs := h.p.Read(h.m.Messages)
		return msgs[len(msgs)-1].ID == sent.ID
	})
	msgs := h.p.Read(h.m.Messages)
	h.p.Do(func(ggui.UI) { h.m.messagesAt.Focus() })
	h.wait("the last message", func() bool { return h.p.Read(h.m.OnMessage) == sent.ID })
	h.p.Key("up")
	before := msgs[len(msgs)-2]
	h.wait("the one before", func() bool { return h.p.Read(h.m.OnMessage) == before.ID })
	h.p.Advance(time.Second)
	h.shot("message-keys", desktop)
	h.p.Key("r")
	h.wait("an answer", func() bool { return h.p.Read(h.m.Replying).ID == before.ID })
	h.p.Key("escape")
	h.wait("no answer", func() bool { return !h.p.Read(h.m.Replying).ID.Valid() })

	// The keys have been there: Up in an empty field goes back.
	h.p.Do(func(ggui.UI) { h.m.byKeys = true })
	h.p.Key("up")
	h.wait("the last message again", func() bool { return h.p.Read(h.m.OnMessage) == sent.ID })
	h.p.Key("ctrl+c")
	h.p.Key("backspace")
	h.see("Are you sure you want to delete this message?")
	h.p.Key("escape")
	h.p.Advance(time.Second)
	h.p.Do(func(ggui.UI) { h.m.messagesAt.Focus() })
	h.wait("the message to be at", func() bool { return h.p.Read(h.m.OnMessage) == sent.ID })
	h.p.Key("e")
	h.wait("the message to be edited", func() bool { return h.p.Read(h.m.Editing).ID == sent.ID })
	if got := h.p.Read(h.m.Draft); got != "" {
		t.Errorf("the keys wrote %q", got)
	}
}

package app

import (
	"testing"
	"time"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/backend/fake"
)

// TestThreadCard has the card of a thread follow what is said in it.
func TestThreadCard(t *testing.T) {
	h := ready(t, desktop)
	const empty = backend.ID(1032)
	h.s.AddThread(fake.DemoDev, backend.Thread{Channel: backend.Channel{ID: empty, Name: "Boathouse"}})
	for _, ref := range []backend.ThreadRef{{ID: fake.DemoThread, Name: "Release checklist"}, {ID: empty, Name: "Boathouse"}} {
		h.s.Receive(fake.DemoGeneral, backend.Message{Author: fake.DemoFriend, Content: "About " + ref.Name, Thread: ref})
	}
	h.wait("the cards", func() bool { return h.m.threadNews[empty] != nil && h.m.threadNews[fake.DemoThread] != nil })
	said := func(id backend.ID) backend.ThreadNews { return h.p.Read(h.m.threadNews[id]) }
	if now := said(empty); now.Count != 0 || now.Last.ID.Valid() {
		t.Errorf("the card of the empty thread has %+v", now)
	}
	if now := said(fake.DemoThread); now.Count != 2 || now.Last.Content != "I will take the notes" {
		t.Errorf("the card of the thread has %+v", now)
	}
	h.p.Advance(time.Second)
	h.shot("thread-cards", desktop)

	h.s.Receive(empty, backend.Message{Author: fake.DemoFriend, Content: "the rope is **under** the bench, next to the long oars that nobody uses"})
	h.wait("what was said", func() bool { return said(empty).Count == 1 })
	h.p.Frame()
	h.shot("thread-cards-said", desktop)
}

func TestThreadCardMenu(t *testing.T) {
	h := ready(t, desktop)
	h.s.Receive(fake.DemoGeneral, backend.Message{Author: fake.DemoFriend, Content: "what is left",
		Thread: backend.ThreadRef{ID: fake.DemoThread, Name: "Release checklist"}})
	h.named("Open thread Release checklist")
	h.p.Settle(300 * time.Millisecond)
	h.rightClick("Open thread Release checklist")
	h.named("Close Thread")
	h.named("Leave Thread")
	h.gone("Copy Message Link")
}

// What begins a run of its own by the same author, as in Discord.
func TestRuns(t *testing.T) {
	at := time.Date(2027, 1, 2, 12, 0, 0, 0, time.Local)
	said := func(change func(*backend.Message)) backend.Message {
		m := backend.Message{ID: 7, ChannelID: 5, Author: fake.DemoFriend, Time: at}
		if change != nil {
			change(&m)
		}
		return m
	}
	plain := said(nil)
	const silent = 1 << 12
	for _, c := range []struct {
		what      string
		prev, msg backend.Message
		head      bool
	}{
		{"one after another", plain, plain, false},
		{"one with a thread", plain, said(func(m *backend.Message) { m.Thread.ID = 9 }), true},
		{"one after one with a thread", said(func(m *backend.Message) { m.Thread.ID = 9 }), plain, false},
		{"the first in a thread", said(func(m *backend.Message) { m.Starter = true }), plain, true},
		{"the first answer to a post", said(func(m *backend.Message) { m.ID = m.ChannelID }), plain, true},
		{"one only the account sees", plain, said(func(m *backend.Message) { m.Private = true }), true},
		{"a silent one", plain, said(func(m *backend.Message) { m.Flags = silent }), true},
		{"one after a silent one", said(func(m *backend.Message) { m.Flags = silent }), plain, false},
	} {
		if got := shapeOf(&c.prev, c.msg).head; got != c.head {
			t.Errorf("%s: shows its author %v", c.what, got)
		}
	}
}

package app

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/backend/fake"
)

// TestChannelsKeepTheirDrafts writes, answers and edits in one channel and
// looks into another meanwhile, where nothing of it is.
func TestChannelsKeepTheirDrafts(t *testing.T) {
	h := ready(t, desktop)
	h.p.Tap("Message")
	h.p.Text("one line")
	h.p.Key("enter")
	h.wait("the message", func() bool {
		all := h.p.Read(h.m.Messages)
		return all[len(all)-1].Content == "one line"
	})
	h.p.Text("begun")
	h.p.Tap("random")
	h.wait("the other channel", func() bool { return h.p.Read(h.m.Channel) == fake.DemoRandom })
	if got := h.p.Read(h.m.Draft); got != "" {
		t.Fatalf("the draft of one channel is in another: %q", got)
	}
	h.p.Text("another")
	h.p.Tap("general")
	h.wait("the first", func() bool { return h.p.Read(h.m.Channel) == fake.DemoGeneral })
	h.p.Text(" here")
	if got := h.p.Read(h.m.Draft); got != "begun here" {
		t.Fatalf("the draft came back as %q", got)
	}
	h.p.Key("cmd+a")
	h.p.Key("backspace")

	h.p.Key("up")
	h.named("Edit message")
	h.p.Text(" more")
	h.p.Tap("random")
	h.p.Settle(200 * time.Millisecond)
	if got := h.p.Read(h.m.Draft); got != "another" {
		t.Fatalf("the other channel has %q", got)
	}
	if h.p.Read(h.m.Editing).ID.Valid() {
		t.Error("an edit went along to another channel")
	}
	h.p.Tap("general")
	h.p.Settle(200 * time.Millisecond)
	if got := h.p.Read(h.m.EditDraft); got != "one line more" {
		t.Errorf("the edit came back as %q", got)
	}
}

// A message that fails once another channel shows waits in its own.
func TestFailureWaitsInItsChannel(t *testing.T) {
	h := ready(t, desktop)
	h.s.Delay = 300 * time.Millisecond
	h.s.SendErr = errors.New("no permission")
	h.p.Tap("Message")
	h.p.Text("lost?")
	h.p.Key("enter")
	h.p.Tap("random")
	h.p.Settle(time.Second)
	if h.p.Read(h.m.SendErr) != "" || h.p.Read(h.m.Draft) != "" {
		t.Error("the failure is told in another channel")
	}
	h.wait("the draft put back", func() bool {
		h.p.Tap("general")
		h.p.Settle(100 * time.Millisecond)
		got := h.p.Read(h.m.Draft)
		if got == "" {
			h.p.Tap("random")
			h.p.Settle(100 * time.Millisecond)
		}
		return got == "lost?"
	})
	if !strings.Contains(h.p.Read(h.m.SendErr), "no permission") {
		t.Errorf("it is not told why: %q", h.p.Read(h.m.SendErr))
	}
}

// TestOpensWhereItWas closes the program in a channel with something
// written, and opens it again. The first time of all it opens on the friends.
func TestOpensWhereItWas(t *testing.T) {
	prefs := filepath.Join(t.TempDir(), "prefs.json")
	h := startWith(t, goodToken, prefs, desktop)
	h.wait("the friends", func() bool { return h.p.Read(h.m.Page) == PageFriends })
	h.p.Tap("Maple Lodge")
	h.p.Tap("random")
	h.wait("the channel", func() bool { return h.p.Read(h.m.Channel) == fake.DemoRandom })
	h.p.Text("unsent")
	h.wait("it to be kept", func() bool {
		p, _ := LoadPrefs(prefs)
		for _, left := range p.Left {
			return left.Drafts[uint64(fake.DemoRandom)] == "unsent"
		}
		return false
	})
	h.p.Close()

	h = startWith(t, goodToken, prefs, desktop)
	h.wait("the channel again", func() bool { return h.p.Read(h.m.Channel) == fake.DemoRandom })
	if got := h.p.Read(h.m.Draft); got != "unsent" {
		t.Errorf("the draft is %q", got)
	}
	h.p.Key("cmd+a")
	h.p.Key("backspace")
	h.p.Tap("Direct Messages")
	h.p.Tap("Friends")
	h.wait("the friends kept", func() bool {
		p, _ := LoadPrefs(prefs)
		for _, left := range p.Left {
			return left.Friends && len(left.Drafts) == 0
		}
		return false
	})
}

// A server opens on the channel placed highest, in whatever category.
func TestFirstChannel(t *testing.T) {
	channels := []backend.Channel{
		{ID: 5, Name: "rules", Kind: backend.KindText, Position: 1},
		{ID: 2, Kind: backend.KindCategory}, {ID: 6, Kind: backend.KindVoice, ParentID: 2},
		{ID: 4, Name: "general", Kind: backend.KindText, ParentID: 2}, {ID: 9, Kind: backend.KindForum, ParentID: 2},
	}
	if got := firstChannel(1, channels); got != 4 {
		t.Errorf("a server opens on %v", got)
	}
}

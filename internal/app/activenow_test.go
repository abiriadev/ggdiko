package app

import (
	"testing"
	"time"

	"github.com/ironpark/ggui"

	"github.com/abiriadev/ggdiko/internal/backend/fake"
)

// A friend who plays has a card beside the friends, from which it can be
// written to.
func TestActiveNow(t *testing.T) {
	h := ready(t, desktop)
	h.p.Resize(ggui.Sz(1280, 700))
	h.p.Do(func(u ggui.UI) { h.m.OpenFriends(u) })
	h.wait("the card", func() bool { return h.has("Activity of " + fake.DemoFriend.Name) })
	h.see("1 Person")
	h.p.Tap("Activity of " + fake.DemoFriend.Name)
	h.p.Frame()
	h.shot("active-now", ggui.Sz(1280, 700))
	h.named("Profile of " + fake.DemoFriend.Name)
	h.p.Tap("Message")
	h.wait("the conversation", func() bool { return h.p.Read(h.m.Current).ID == fake.DemoDMFriend })
}

func TestPlayedFor(t *testing.T) {
	for d, want := range map[time.Duration]string{
		30 * time.Second: " - just now", 3 * time.Minute: " \u2013 3m", 2*time.Hour + 50*time.Minute: " \u2013 2h", 49 * time.Hour: " \u2013 2d",
	} {
		if got := playedFor(d); got != want {
			t.Errorf("%v is %q, want %q", d, got, want)
		}
	}
}

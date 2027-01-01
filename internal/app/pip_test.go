package app

import (
	"testing"
	"time"

	"github.com/ironpark/ggui"

	"github.com/abiriadev/ggdiko/internal/backend/fake"
)

func TestFloatPlace(t *testing.T) {
	room := ggui.Sz(1280, 657)
	p := floatPlace{width: 320}
	if at := p.origin(room); at != ggui.Pt(880, 345) {
		t.Errorf("at first it is at %v", at)
	}
	p = p.dropped(room, ggui.Pt(-500, -300))
	if at := p.origin(room); !p.left || !p.top || at != ggui.Pt(80, 80) {
		t.Errorf("dropped at the top left it is at %v", at)
	}
	if p = p.dropped(room, ggui.Pt(30, 20)); !p.left || !p.top {
		t.Error("a small move takes it to another corner")
	}
	if w := p.resized(room, ggui.Pt(100, 0)).width; w != 420 {
		t.Errorf("dragged wider it is %v", w)
	}
	if w := p.resized(room, ggui.Pt(-100, 0)).width; w != floatLeast {
		t.Errorf("dragged narrower it is %v", w)
	}
	if p := p.resized(room, ggui.Pt(5000, 0)); p.width > 960 || p.size().H > 657 {
		t.Errorf("at the most it is %v", p.size())
	}
}

// A screen that is watched stays in a corner while something else shows.
func TestFloating(t *testing.T) {
	h := inCall(t, desktop)
	h.p.Tap("Watch the screen of Marlow")
	h.wait("the screen", func() bool { return h.has("Screen of Marlow") })
	if h.has("Floating screen of Marlow") {
		t.Error("it floats over its own page")
	}
	h.p.Do(func(u ggui.UI) { h.m.SelectChannel(u, fake.DemoGeneral) })
	h.wait("it to float", func() bool { return h.has("Floating screen of Marlow") })
	h.p.Move(ggui.Pt(desktop.W-200, desktop.H-250))
	h.wait("its buttons", func() bool { return h.has("Back to the call") && h.has("Stop Watching") })
	h.shot("float", desktop)
	h.p.Tap("Back to the call")
	h.wait("the call", func() bool { return h.has("Screen of Marlow") && !h.has("Floating screen of Marlow") })
	h.p.Do(func(u ggui.UI) { h.m.SelectChannel(u, fake.DemoGeneral) })
	h.wait("it to float again", func() bool { return h.has("Floating screen of Marlow") })
	h.p.Move(ggui.Pt(desktop.W-200, desktop.H-250))
	h.wait("its buttons", func() bool { return h.has("Stop Watching") })
	h.p.Tap("Stop Watching")
	h.wait("nothing to float", func() bool { return !h.has("Floating screen of Marlow") })
}

func TestChatWidth(t *testing.T) {
	for _, c := range []struct {
		page, wide, want float64
		over             bool
	}{{1224, 480, 480, false}, {1224, 900, 674, false}, {1224, 100, 450, false}, {904, 480, 450, true}, {400, 480, 400, true}} {
		if w, over := chatRoom(c.page, c.wide); w != c.want || over != c.over {
			t.Errorf("in %v, asked for %v: %v %v", c.page, c.wide, w, over)
		}
	}
	big := ggui.Sz(1600, 900)
	h := inCall(t, big)
	h.p.Tap("Show Chat")
	h.wait("the chat", func() bool { return h.has("Resize Chat") })
	h.shot("stage-chat-wide", big)
	if !h.has("Add Emoji") || !h.has("Apps") || h.has("Open GIF picker") || h.has("Send a gift") {
		t.Error("the composer beside a call has not the two buttons of it")
	}
	h.p.Set(h.m.ChatWide, 600)
	h.wait("it kept", func() bool { return h.p.Read(h.m.Prefs()).ChatWidth == 600 })

	h = inCall(t, desktop)
	h.p.Tap("Show Chat")
	h.wait("the chat", func() bool { return h.has("Hide Chat") && h.has("Close Chat") })
	h.shot("stage-chat-over", desktop)
}

// The row of one who shares a screen shows it under the pointer.
func TestLiveCard(t *testing.T) {
	h := ready(t, desktop)
	h.wait("the row", func() bool { return h.has("Rowan") })
	h.p.Scroll(ggui.Pt(200, 400), ggui.Pt(0, -300))
	h.p.Settle(300 * time.Millisecond)
	at, ok := h.p.FindText("LIVE")
	if !ok {
		t.Fatal("nobody shares a screen")
	}
	h.p.Move(ggui.Pt(at.Rect.Origin.X-40, at.Rect.Origin.Y+at.Rect.Size.H/2))
	h.wait("the card", func() bool { return h.has("Streaming Now") })
	h.shot("live-card", desktop)
	h.p.Tap("Watch the stream of Marlow")
	h.wait("the call and the screen", func() bool {
		return h.has("Leave the voice channel") && h.has("Screen of Marlow") || h.has("Stop Watching")
	})
}

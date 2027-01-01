package app

import (
	"testing"
	"time"

	"github.com/ironpark/ggui"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/backend/fake"
)

// TestSelectAcross drags from one message into another and copies what is
// between.
func TestSelectAcross(t *testing.T) {
	h := ready(t, desktop)
	for _, text := range []string{"alpha one", "beta two", "gamma three"} {
		h.s.Receive(fake.DemoGeneral, backend.Message{Author: fake.DemoFriend, Content: text})
	}
	h.see("gamma three")
	h.p.Settle(time.Second)
	from, _ := h.p.FindText("alpha one")
	to, _ := h.p.FindText("gamma three")
	edge := func(r ggui.Rect, x float64) ggui.Point { return ggui.Pt(r.Origin.X+x, r.Center().Y) }
	h.p.Press(edge(from.Rect, 1))
	h.p.Move(edge(from.Rect, 30))
	h.p.Move(edge(to.Rect, 20))
	h.p.Move(edge(to.Rect, to.Rect.Size.W-1))
	h.p.Release(edge(to.Rect, to.Rect.Size.W-1))
	h.p.Frame()
	h.shot("select-across", desktop)
	h.p.Key("ctrl+c")
	if got, want := ggui.CurrentClipboard().Read(), "alpha one\nbeta two\ngamma three"; got != want {
		t.Errorf("copied %q, want %q", got, want)
	}
	// A click takes the selection away: there is nothing to copy.
	h.p.Click(edge(from.Rect, 5))
	ggui.CurrentClipboard().Write("kept")
	h.p.Key("ctrl+c")
	if got := ggui.CurrentClipboard().Read(); got != "kept" {
		t.Errorf("copied %q with nothing selected", got)
	}
}

package app

import (
	"context"
	"testing"
	"time"

	"github.com/ironpark/ggui"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/backend/fake"
)

// keeps is what the account keeps, as the service has it.
func (h *harness) keeps() backend.Expressions {
	got, _ := h.s.FavoriteExpressions(context.Background())
	return got
}

func TestFavoriteEmoji(t *testing.T) {
	h := ready(t, roomy)
	h.s.Receive(fake.DemoGeneral, backend.Message{Author: fake.DemoFriend, Content: "look first \U0001F440"})
	var emoji ggui.Rect
	h.wait("the emoji", func() bool {
		for _, n := range h.p.Semantics().All() {
			if n.Name == "\U0001F440\uFE0F" {
				emoji = n.Rect
			}
		}
		return emoji.Size.W > 0
	})
	right := func(at ggui.Point) {
		h.p.Move(at)
		h.p.Settle(100 * time.Millisecond)
		h.p.ClickButton(at, ggui.MouseButtonRight)
	}
	right(emoji.Center())
	h.p.Tap("Favorite Emoji")
	h.wait("it to be kept", func() bool { got := h.keeps().Emoji; return len(got) == 1 && got[0] == "eyes" })
	// Beside it the menu has nothing of it.
	right(emoji.Center().Add(ggui.Pt(120, 0)))
	h.named("Copy Message Link")
	h.gone("Unfavorite Emoji")
	h.p.Key("escape")
	h.p.Tap("Add Emoji")
	h.named("Fold Favorites")
	h.p.Settle(300 * time.Millisecond)
	h.shot("picker-favorites", roomy)
	h.p.Tap("Go to Favorites")
	h.named("Fold Frequently Used")
}

func TestFavoriteKeys(t *testing.T) {
	for _, c := range []struct {
		e    backend.Emoji
		want string
	}{
		{backend.Emoji{Name: "\U0001F44D\U0001F3FD"}, "thumbsup"},
		{backend.Emoji{ID: 42, Name: "leaf"}, "42"},
		{backend.Emoji{Name: "no emoji"}, ""},
	} {
		if got := keyOf(c.e); got != c.want {
			t.Errorf("%v is kept as %q, want %q", c.e, got, c.want)
		}
	}
}

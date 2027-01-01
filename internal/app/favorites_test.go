package app

import (
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/ironpark/ggui"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/backend/fake"
)

func TestFavoriteGIFs(t *testing.T) {
	h := ready(t, roomy)
	where := func(name string) ggui.Point {
		h.named(name)
		f, _ := h.p.Find(name)
		return f.Center()
	}
	kept := func() []backend.GIF {
		got, err := h.s.FavoriteGIFs(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	h.p.Tap("Open GIF picker")
	h.p.Tap("Favorite GIFs")
	h.see("Click the star in the corner of a gif to favorite it")
	h.p.Tap("Back to the categories")
	h.p.Tap("Trending GIFs")
	h.p.Move(where("GIF Waves"))
	h.p.Tap("Add to Favorites")
	h.wait("the favorite", func() bool { got := kept(); return len(got) == 1 && got[0].Title == "Waves" })
	h.named("Remove from Favorites")
	h.shot("gif-starred", roomy)
	h.p.Tap("Back to the categories")
	h.shot("gif-favorites", roomy)
	h.p.Tap("Favorite GIFs")
	h.p.Move(where("GIF Waves"))
	h.p.Tap("Remove from Favorites")
	h.see("Click the star in the corner of a gif to favorite it")
	h.wait("it to be let go", func() bool { return len(kept()) == 0 })
}

// A GIF of a message is kept from there.
func TestFavoriteFromMessage(t *testing.T) {
	h := ready(t, desktop)
	pic := backend.Picture{URL: "demo:ocean", Moving: "demo:moving-ocean", Width: 320, Height: 240}
	h.s.Receive(fake.DemoGeneral, backend.Message{Author: fake.DemoMe, Content: "https://example.com/gull", Embeds: []backend.Embed{{
		URL: "https://example.com/gull", Image: pic, Video: true, GIF: backend.GIF{URL: "https://example.com/gull", Preview: pic},
	}}})
	h.wait("the message", func() bool { return h.last().Content == "https://example.com/gull" })
	h.p.Settle(300 * time.Millisecond)
	field, _ := h.p.Find("Message")
	h.p.Move(ggui.Pt(field.Rect.Origin.X+60, field.Rect.Origin.Y-100))
	h.p.Tap("Add to Favorites")
	h.named("Remove from Favorites")
	h.shot("gif-message", desktop)
	h.wait("it to be kept", func() bool { got, _ := h.s.FavoriteGIFs(context.Background()); return len(got) == 1 })
}

// A star that is clicked while the favorites are still being read stays.
func TestFavoriteKeptWhileRead(t *testing.T) {
	h := ready(t, desktop)
	for i := range 40 {
		g := backend.GIF{URL: "https://example.com/" + strconv.Itoa(i)}
		h.p.Do(func(u ggui.UI) {
			h.m.loadFavorites(u)
			h.m.KeepGIF(u, g, true)
		})
		h.p.Settle(10 * time.Millisecond)
		h.wait("the favorite", func() bool { return h.p.Read(h.m.Favorites).has(g) })
	}
	h.p.Settle(100 * time.Millisecond)
	if n := len(h.p.Read(h.m.Favorites).list); n != 40 {
		t.Errorf("%d of 40 are kept", n)
	}
}

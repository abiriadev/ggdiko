package live

import (
	"context"
	"net/http"
	"testing"

	"github.com/abiriadev/ggdiko/internal/backend"
)

func TestStickers(t *testing.T) {
	m, s := connectMock(t)
	m.handle("GET /api/v9/guilds/{guild}/stickers", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, []any{
			map[string]any{"id": "71", "name": "still", "format_type": 1, "available": true},
			map[string]any{"id": "72", "name": "moving", "format_type": 4},
			map[string]any{"id": "73", "name": "vectors", "format_type": 3},
			map[string]any{"id": "74", "name": "lost", "format_type": 1, "available": false},
		})
	})
	ctx := context.Background()
	got, err := s.Stickers(ctx, 1000)
	if err != nil || len(got) != 3 {
		t.Fatalf("stickers = %+v, %v", got, err)
	}
	if got[0].URL != "https://media.discordapp.net/stickers/71.png?size=320" || got[1].URL != "https://media.discordapp.net/stickers/72.gif" ||
		got[2].URL != "https://media.discordapp.net/stickers/73.json" || got[0].Lottie || got[1].Lottie || !got[2].Lottie {
		t.Errorf("stickers = %+v", got)
	}

	msg, err := s.Send(ctx, 1002, backend.Outgoing{Sticker: 71, Nonce: "n"})
	if err != nil || len(msg.Stickers) != 1 || msg.Stickers[0] != got[0] || msg.Nonce != "n" {
		t.Errorf("sent %+v, %v", msg.Stickers, err)
	}
}

func TestGIFs(t *testing.T) {
	m, s := connectMock(t)
	m.handle("GET /api/v9/gifs/{what}", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, []any{map[string]any{"title": r.PathValue("what") + " " + r.URL.Query().Get("q"), "url": "https://example.com/g", "preview": "https://example.com/g.gif", "width": 220, "height": 100}})
	})
	for query, want := range map[string]string{"": "trending-gifs ", "tea & milk": "search tea & milk"} {
		got, err := s.GIFs(context.Background(), query)
		if err != nil || len(got) != 1 || got[0] != (backend.GIF{Title: want, URL: "https://example.com/g",
			Preview: backend.Picture{URL: "https://example.com/g.gif", Width: 220, Height: 100}}) {
			t.Errorf("%q found %+v, %v", query, got, err)
		}
	}
}

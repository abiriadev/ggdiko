package live

import (
	"context"
	"net/http"
	"slices"
	"testing"

	"github.com/diamondburned/arikawa/v3/discord"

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
	const pictures = "https://media.discordapp.net/stickers/"
	if got[0].URL != pictures+"71.webp?size=320&quality=lossless" || got[0].Still != "" ||
		got[1].URL != pictures+"72.gif?size=320" || got[1].Still != pictures+"72.webp?size=320&quality=lossless" ||
		got[2].URL != "https://media.discordapp.net/stickers/73.json" || got[0].Lottie || got[1].Lottie || !got[2].Lottie {
		t.Errorf("stickers = %+v", got)
	}

	msg, err := s.Send(ctx, 1002, backend.Outgoing{Sticker: 71, Nonce: "n"})
	if err != nil || len(msg.Stickers) != 1 || msg.Stickers[0] != got[0] || msg.Nonce != "n" {
		t.Errorf("sent %+v, %v", msg.Stickers, err)
	}
}

// The sticker under a notice follows from when the account and the notice
// were made, as in Discord.
func TestGreetingSticker(t *testing.T) {
	at := func(ms int64) uint64 { return uint64(ms-1420070400000) << 22 }
	self := discord.UserID(at(1500000000000)) // a multiple of 6
	for i, want := range waves {
		if got := greetingSticker(self, discord.MessageID(at(1600000000002+int64(i)))); got != want {
			t.Errorf("%d: %v, want %v", i, got, want)
		}
	}
}

func TestStickersChange(t *testing.T) {
	m, s := connectMock(t)
	names := func() (out []string) {
		for _, set := range s.StickerSets() {
			for _, st := range set.Stickers {
				out = append(out, st.Name)
			}
		}
		return out
	}
	if got := names(); len(got) != 0 {
		t.Fatalf("stickers before any: %v", got)
	}
	m.dispatch("GUILD_STICKERS_UPDATE", map[string]any{"guild_id": guildID, "stickers": []any{
		map[string]any{"id": "71", "name": "waving", "format_type": 2, "available": true},
		map[string]any{"id": "72", "name": "lost", "format_type": 1, "available": false},
	}})
	eventually(t, "the sticker", func() bool { return slices.Equal(names(), []string{"waving"}) })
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

func TestGIFCategories(t *testing.T) {
	m, s := connectMock(t)
	m.handle("GET /api/v9/gifs/trending", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, map[string]any{
			"categories": []any{map[string]any{"name": "tea", "src": "https://example.com/tea.gif"}},
			"gifs":       []any{map[string]any{"src": "https://example.com/hot.gif"}},
		})
	})
	got, err := s.GIFCategories(context.Background())
	want := []backend.GIFCategory{{Preview: "https://example.com/hot.gif"}, {Name: "tea", Preview: "https://example.com/tea.gif"}}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("got %+v, %v", got, err)
	}
}

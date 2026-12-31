package live

import (
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/abiriadev/ggdiko/internal/backend"
)

func TestWidgetOf(t *testing.T) {
	w, ok := widgetOf([]byte(`{"type":"favorite_games","games":[{"game_id":"5","comment":"hi","tags":["expert"]}]}`))
	if !ok || w.Kind != backend.WidgetFavorite || len(w.Games) != 1 || w.Games[0].Game != 5 || w.Games[0].Comment != "hi" || !slices.Equal(w.Games[0].Tags, []string{"expert"}) {
		t.Errorf("read %+v, %v", w, ok)
	}
	for _, other := range []string{`{"type":"application","application_id":"9"}`, `{"type":"played_games","games":[]}`, `7`} {
		if _, ok := widgetOf([]byte(other)); ok {
			t.Errorf("%s is read as a widget of games", other)
		}
	}
}

// Games and effects are asked for once.
func TestShowcase(t *testing.T) {
	m, s := connectMock(t)
	asked := 0
	m.handle("GET /api/v9/games", func(w http.ResponseWriter, r *http.Request) {
		asked++
		if got := r.URL.Query()["game_ids"]; !slices.Equal(got, []string{"5", "6"}) {
			t.Errorf("asked for the games %v", got)
		}
		writeJSON(w, []any{
			map[string]any{"id": "5", "name": "Kettle", "icon_hash": "abc", "media": map[string]any{"cover": map[string]any{"type": "url", "value": "https://example.com/c.jpg"}}},
			map[string]any{"id": "6", "name": "Lamp", "media": map[string]any{"cover": map[string]any{"type": "hash", "value": "def"}}},
		})
	})
	for range 2 {
		games, err := s.Games(t.Context(), []backend.ID{5, 6, 5})
		slices.SortFunc(games, func(a, b backend.Game) int { return int(a.ID) - int(b.ID) })
		games = slices.Compact(games)
		if err != nil || len(games) != 2 || games[0].CoverURL != "https://example.com/c.jpg" || games[0].IconURL != cdn+"app-icons/5/abc.png?size=256" ||
			games[1].CoverURL != cdn+"app-icons/6/def.png?size=256" {
			t.Fatalf("games %+v, %v", games, err)
		}
	}
	m.handle("GET /api/v9/collectibles-products/80", func(w http.ResponseWriter, r *http.Request) {
		asked++
		writeJSON(w, map[string]any{"name": "Petals", "items": []any{map[string]any{"type": 1, "reducedMotionSrc": "still", "effects": []any{
			map[string]any{"src": "over", "zIndex": 101, "start": 500, "duration": 2000, "loop": true, "loopDelay": 1000},
			map[string]any{"src": "under", "zIndex": 100},
		}}}})
	})
	for range 2 {
		e, err := s.Effect(t.Context(), 80)
		want := backend.EffectLayer{URL: "over", Start: 500 * time.Millisecond, Length: 2 * time.Second, Pause: time.Second, Loop: true}
		if err != nil || e.StillURL != "still" || len(e.Layers) != 2 || e.Layers[0].URL != "under" || e.Layers[1] != want {
			t.Fatalf("effect %+v, %v", e, err)
		}
	}
	if asked != 2 {
		t.Errorf("Discord was asked %d times, not once for each", asked)
	}
}

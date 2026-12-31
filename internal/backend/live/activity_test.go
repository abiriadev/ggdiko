package live

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/diamondburned/arikawa/v3/discord"

	"github.com/abiriadev/ggdiko/internal/backend"
)

func TestActivitiesOf(t *testing.T) {
	var list []discord.Activity
	if err := json.Unmarshal([]byte(`[
		{"type":4,"name":"Custom Status","state":"steeping"},
		{"type":0,"name":"Leaf","application_id":"7","details":"Level 2","timestamps":{"start":1798728779896},
		 "assets":{"large_image":"mp:external/ab/https/example.com/a.png","small_image":"55"}},
		{"type":2,"name":"Spotify","details":"Kettle Song","state":"June; Rowan","sync_id":"s1","assets":{"large_image":"spotify:ab67"},
		 "timestamps":{"start":1798728779896,"end":1798728879896}}]`), &list); err != nil {
		t.Fatal(err)
	}
	got := activitiesOf(list)
	if len(got) != 2 {
		t.Fatalf("%d activities, want 2: words of its own are none", len(got))
	}
	game, song := got[0], got[1]
	if game.Head != "Playing" || game.Name != "Leaf" || game.Details != "Level 2" || game.App != 7 ||
		game.Picture != "https://media.discordapp.net/external/ab/https/example.com/a.png" ||
		game.Small != "https://cdn.discordapp.com/app-assets/7/55.png?size=160" || game.Since.UnixMilli() != 1798728779896 {
		t.Errorf("the game is %+v", game)
	}
	if song.Head != "Listening to Spotify" || song.Name != "Kettle Song" || song.Details != "June, Rowan" || song.State != "" ||
		song.Picture != "https://i.scdn.co/image/ab67" || song.Link != spotifySong+"s1" || song.Until.Sub(song.Since) != 100*time.Second {
		t.Errorf("the song is %+v", song)
	}
}

func TestRecentOf(t *testing.T) {
	read := func(s string) (backend.Activity, bool) {
		var e outboxEntry
		if err := json.Unmarshal([]byte(s), &e); err != nil {
			t.Fatal(err)
		}
		return recentOf(e)
	}
	if a, ok := read(`{"ended_at":"2026-12-30T19:01:38Z","extra":{"type":"played_game_extra","game_name":"Leaf","application_id":"7"}}`); !ok || a.Name != "Leaf" || a.App != 7 {
		t.Errorf("the game is %+v, %v", a, ok)
	}
	song := `"extra":{"type":"listened_session_extra","last_update":"2026-12-31T11:05:43Z","entries":[{"media":{"title":"Kettle Song","image_url":"u","artists":[{"name":"June"},{"name":"Rowan"}]}}]}}`
	if a, ok := read(`{` + song); !ok || a.Name != "Kettle Song" || a.Details != "June, Rowan" || a.Picture != "u" || a.Until.IsZero() {
		t.Errorf("the song is %+v, %v", a, ok)
	}
	if _, ok := read(`{"traits":[{"type":3,"is_live":true}],` + song); ok {
		t.Error("what still goes on is no past activity")
	}
	if _, ok := read(`{"extra":{"type":"something_new"}}`); ok {
		t.Error("an entry of a kind not known is left out")
	}
}

func TestBadgeCard(t *testing.T) {
	for _, c := range []struct{ json, of, title string }{
		{`{"badge_id":1,"name":"Nitro","current_tier":"gold","tiers":[{"key":"gold","name":"Gold"}]}`, "", "Nitro Gold"},
		{`{"badge_id":18,"name":"Account Age","current_tier":"one_year","tiers":[{"key":"one_year","name":"Seed"}]}`, "Account Age", "Seed"},
		{`{"badge_id":12,"name":"Server Boosting","current_tier":"level_9","tiers":[{"key":"level_9"}]}`, "", "Server Boosting"},
	} {
		var b badgeAnswer
		if err := json.Unmarshal([]byte(c.json), &b); err != nil {
			t.Fatal(err)
		}
		if got := b.card(); got.Of != c.of || got.Title != c.title {
			t.Errorf("%s tells %q, %q", c.json, got.Of, got.Title)
		}
	}
	for key, want := range map[string]int{"premium": 1, "premium_tenure_12_month_v2": 1, "guild_booster_lvl9": 12, "legacy_username": 13, "new_one": 0} {
		if got := badgeNumber(key); got != want {
			t.Errorf("badge %s is number %d, want %d", key, got, want)
		}
	}
}

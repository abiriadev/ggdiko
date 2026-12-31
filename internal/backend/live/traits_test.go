package live

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// The words a server says of itself stand in their own order, and an emoji
// of the server's own is left out.
func TestGuildCardTraits(t *testing.T) {
	var card guildCard
	err := json.Unmarshal([]byte(`{"name":"Lodge","traits":[
		{"label":"Calm","position":2,"emoji_id":"12","emoji_name":"leaf"},
		{"label":"Tea","position":0,"emoji_name":"\ud83c\udf75"},
		{"label":"","position":1}]}`), &card)
	if err != nil {
		t.Fatal(err)
	}
	want := []backend.Trait{{Emoji: "\U0001F375", Label: "Tea"}, {Label: "Calm"}}
	if got := card.discovered(5).Traits; !slices.Equal(got, want) {
		t.Errorf("traits %v, want %v", got, want)
	}
}

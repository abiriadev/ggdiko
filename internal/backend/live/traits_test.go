package live

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// The words a server says of itself stand in their own order, and an emoji
// of the server's own comes with its ID.
func TestGuildCardTraits(t *testing.T) {
	var card guildCard
	err := json.Unmarshal([]byte(`{"name":"Lodge","traits":[
		{"label":"Calm","position":2,"emoji_id":"12","emoji_name":"leaf"},
		{"label":"Tea","position":0,"emoji_name":"\ud83c\udf75"},
		{"label":"","position":1}]}`), &card)
	if err != nil {
		t.Fatal(err)
	}
	want := []backend.Trait{{Emoji: "\U0001F375", Label: "Tea"}, {Emoji: "leaf", Label: "Calm", EmojiID: 12}}
	if got := card.discovered(5).Traits; !slices.Equal(got, want) {
		t.Errorf("traits %v, want %v", got, want)
	}
}

// Only what changed of a server's card is sent, and its words all together.
func TestProfilePatch(t *testing.T) {
	was := backend.GuildProfile{Name: "Lodge", Color: 0xe8c02f, Private: true, Traits: []backend.Trait{{Label: "Calm"}}}
	if got := profilePatch(was, was); len(got) != 0 {
		t.Errorf("nothing changed, but %v goes", got)
	}
	now := was
	now.Color, now.Private, now.NewIcon = 0, false, true
	now.Traits = append([]backend.Trait{{Emoji: "teapot", Label: "Tea"}}, was.Traits...)
	got, err := json.Marshal(profilePatch(was, now))
	if err != nil {
		t.Fatal(err)
	}
	const want = `{"brand_color_primary":null,"icon":null,"traits":[{"emoji_name":"teapot","label":"Tea","position":0},{"label":"Calm","position":1}],"visibility":1}`
	if string(got) != want {
		t.Errorf("sent %s, want %s", got, want)
	}
}

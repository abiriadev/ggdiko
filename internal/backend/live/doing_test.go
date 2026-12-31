package live

import (
	"testing"

	"github.com/diamondburned/arikawa/v3/discord"

	"github.com/abiriadev/ggdiko/internal/backend"
)

func TestDoingOf(t *testing.T) {
	game := discord.Activity{Name: "Go", Type: discord.GameActivity}
	song := discord.Activity{Name: "Spotify", Type: discord.ListeningActivity, State: "Ada; Bo", Details: "A song"}
	stream := discord.Activity{Name: "Twitch", Type: discord.StreamingActivity, Details: "Building a boat"}
	said := discord.Activity{Name: "Custom Status", Type: discord.CustomActivity, State: " Brewing ", Emoji: &discord.Emoji{ID: 7, Name: "tea", Animated: true}}
	for name, c := range map[string]struct {
		in   []discord.Activity
		want backend.Doing
	}{
		"nothing":                {},
		"a game":                 {[]discord.Activity{game}, backend.Doing{Kind: backend.DoingPlay, Name: "Go", Hint: "Playing Go"}},
		"one game told of twice": {[]discord.Activity{game, game}, backend.Doing{Kind: backend.DoingPlay, Name: "Go", Hint: "Playing Go"}},
		"music":                  {[]discord.Activity{song}, backend.Doing{Kind: backend.DoingListen, Name: "Ada, Bo", Hint: "Listening to Ada, Bo"}},
		"a stream":               {[]discord.Activity{stream}, backend.Doing{Kind: backend.DoingWatch, Name: "Building a boat", Hint: "Streaming Building a boat"}},
		"all of it": {[]discord.Activity{said, game, song}, backend.Doing{
			Kind: backend.DoingPlay, Name: "Go", Hint: "Playing Go", More: 1,
			Emoji: backend.Emoji{ID: 7, Name: "tea", Animated: true}, Says: "Brewing",
		}},
	} {
		if got := doingOf(c.in); got != c.want {
			t.Errorf("%s: %+v, want %+v", name, got, c.want)
		}
	}
}

func TestPlateColor(t *testing.T) {
	worn := &discord.Collectibles{Nameplate: &discord.Nameplate{Asset: "nameplates/a/b/", Palette: "berry"}}
	if u := plated(backend.User{}, worn); u.Nameplate == "" || u.PlateColor != [2]uint32{0x893a99, 0xb11fcf} {
		t.Errorf("%+v", u)
	}
	if u := plated(backend.User{}, nil); u.Nameplate != "" || u.PlateColor != [2]uint32{} {
		t.Errorf("%+v", u)
	}
}

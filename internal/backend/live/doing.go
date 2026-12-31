package live

import (
	"cmp"
	"strings"

	"github.com/diamondburned/arikawa/v3/discord"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// doingOf reads what an account is doing from its activities, as Discord
// puts them in a line: the first with its name, how many there are
// besides, and the account's own status.
func doingOf(activities []discord.Activity) backend.Doing {
	var out backend.Doing
	seen := map[string]bool{}
	for _, a := range activities {
		if a.Type == discord.CustomActivity {
			out.Says = strings.TrimSpace(a.State)
			if e := a.Emoji; e != nil {
				out.Emoji = backend.Emoji{ID: backend.ID(e.ID), Name: e.Name, Animated: e.Animated}
			}
			continue
		}
		kind, name, hint := backend.DoingPlay, a.Name, "Playing "
		switch a.Type {
		case discord.GameActivity:
		case discord.CompetingActivity:
			hint = "Competing in "
		case discord.ListeningActivity:
			kind, hint = backend.DoingListen, "Listening to "
			// Of Spotify the artists are named.
			if a.Name == "Spotify" && a.State != "" {
				name = strings.ReplaceAll(a.State, "; ", ", ")
			}
		case discord.WatchingActivity:
			kind, hint = backend.DoingWatch, "Watching "
		case discord.StreamingActivity:
			kind, name, hint = backend.DoingWatch, cmp.Or(a.Details, a.Name), "Streaming "
		default:
			continue
		}
		if name == "" || seen[a.Name] {
			continue
		}
		seen[a.Name] = true
		if out.Kind != backend.DoingNothing {
			out.More++
			continue
		}
		out.Kind, out.Name, out.Hint = kind, name, hint+name
	}
	return out
}

// plateColors are the colors behind the nameplates of a palette, on a dark
// client and on a light one.
var plateColors = map[string][2]uint32{
	"crimson": {0x900007, 0xe7040f}, "berry": {0x893a99, 0xb11fcf}, "sky": {0x0080b7, 0x56ccff},
	"teal": {0x086460, 0x7deed7}, "forest": {0x2d5401, 0x6aa624}, "bubble_gum": {0xdc3e97, 0xf957b3},
	"violet": {0x730bc8, 0x972fed}, "cobalt": {0x0131c2, 0x4278ff}, "clover": {0x047b20, 0x63cd5a},
	"lemon": {0xf6cd12, 0xfed400}, "white": {0xffffff, 0xffffff},
}

// plated puts the nameplate an account wears on it.
func plated(u backend.User, c *discord.Collectibles) backend.User {
	u.Nameplate = nameplateURL(c)
	if u.Nameplate != "" {
		u.PlateColor = plateColors[c.Nameplate.Palette]
	}
	return u
}

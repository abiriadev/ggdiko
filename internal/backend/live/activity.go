package live

import (
	"cmp"
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/diamondburned/arikawa/v3/api"
	"github.com/diamondburned/arikawa/v3/discord"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// spotifySong is where a song of Spotify's is played.
const spotifySong = "https://open.spotify.com/track/"

// activitiesOf are the cards of what an account is doing. Its own words
// are none.
func activitiesOf(activities []discord.Activity) []backend.Activity {
	var out []backend.Activity
	for _, a := range activities {
		c := backend.Activity{Kind: backend.DoingPlay, Head: "Playing", Name: a.Name, Details: a.Details, State: a.State, App: backend.ID(a.AppID)}
		switch a.Type {
		case discord.GameActivity:
		case discord.CompetingActivity:
			c.Head = "Competing in"
		case discord.ListeningActivity:
			c.Kind, c.Head = backend.DoingListen, "Listening to "+a.Name
			// The song takes the place of the name, and the artists
			// follow.
			if a.Details != "" {
				c.Name, c.Details, c.State = a.Details, strings.ReplaceAll(a.State, "; ", ", "), ""
			}
			if a.Name == "Spotify" && a.SyncID != "" {
				c.Link = spotifySong + a.SyncID
			}
		case discord.WatchingActivity:
			c.Kind, c.Head = backend.DoingWatch, "Watching"
		case discord.StreamingActivity:
			c.Kind, c.Head, c.Link = backend.DoingWatch, "Live on "+a.Name, a.URL
			c.Name, c.Details = cmp.Or(a.Details, a.Name), ""
		default:
			continue
		}
		if a.Assets != nil {
			c.Picture, c.Small = activityPicture(a.AppID, a.Assets.LargeImage), activityPicture(a.AppID, a.Assets.SmallImage)
			if c.Picture == "" {
				c.Picture, c.Small = c.Small, ""
			}
		}
		if t := a.Timestamps; t != nil {
			if t.Start > 0 {
				c.Since = t.Start.Time()
			}
			if t.End > 0 {
				c.Until = t.End.Time()
			}
		}
		out = append(out, c)
	}
	return out
}

// activityPicture is the address of a picture of an activity: one of the
// application's own, or one from elsewhere under the name of its place.
func activityPicture(app discord.AppID, key string) string {
	place, rest, ok := strings.Cut(key, ":")
	switch {
	case key == "":
		return ""
	case !ok:
		if !app.IsValid() {
			return ""
		}
		return cdn + "app-assets/" + app.String() + "/" + key + ".png?size=160"
	case place == "mp":
		return "https://media.discordapp.net/" + rest
	case place == "spotify":
		return "https://i.scdn.co/image/" + rest
	case place == "twitch":
		return "https://static-cdn.jtvnw.net/previews-ttv/live_user_" + rest + "-162x90.jpg"
	case place == "youtube":
		return "https://i.ytimg.com/vi/" + rest + "/hqdefault_live.jpg"
	}
	return ""
}

// outboxEntry is something an account did, as Discord keeps it for its
// friends to see.
type outboxEntry struct {
	Traits []struct {
		Live bool `json:"is_live"`
	} `json:"traits"`
	Began time.Time `json:"started_at"`
	Ended time.Time `json:"ended_at"`
	Extra struct {
		Type string            `json:"type"`
		Game string            `json:"game_name"`
		App  discord.Snowflake `json:"application_id"`
		// Last is when the last song was heard.
		Last    time.Time `json:"last_update"`
		Entries []struct {
			Media struct {
				Title   string `json:"title"`
				Image   string `json:"image_url"`
				ID      string `json:"external_id"`
				Artists []struct {
					Name string `json:"name"`
				} `json:"artists"`
			} `json:"media"`
		} `json:"entries"`
	} `json:"extra"`
}

// recentOf reads what an account did, unless it still does it.
func recentOf(e outboxEntry) (backend.Activity, bool) {
	for _, t := range e.Traits {
		if t.Live {
			return backend.Activity{}, false
		}
	}
	out := backend.Activity{Since: e.Began, Until: e.Ended}
	switch e.Extra.Type {
	case "played_game_extra":
		out.Kind, out.Name, out.App = backend.DoingPlay, e.Extra.Game, backend.ID(e.Extra.App)
	case "listened_session_extra":
		if len(e.Extra.Entries) == 0 {
			return backend.Activity{}, false
		}
		m := e.Extra.Entries[0].Media
		out.Kind, out.Name, out.Picture = backend.DoingListen, m.Title, m.Image
		if m.ID != "" {
			out.Link = spotifySong + m.ID
		}
		names := make([]string, len(m.Artists))
		for i, a := range m.Artists {
			names[i] = a.Name
		}
		out.Details = strings.Join(names, ", ")
		if out.Until.IsZero() {
			out.Until = e.Extra.Last
		}
	}
	return out, out.Name != "" && !out.Until.IsZero()
}

func (s *Session) Recent(ctx context.Context, user backend.ID) ([]backend.Activity, error) {
	var ans struct {
		Entries []outboxEntry `json:"entries"`
	}
	if err := s.ask(ctx, &ans, "GET", api.Endpoint+"content-inventory/users/"+user.String()+"/outbox", nil); err != nil {
		return nil, err
	}
	var out []backend.Activity
	for _, e := range ans.Entries {
		if a, ok := recentOf(e); ok {
			out = append(out, a)
		}
	}
	slices.SortStableFunc(out, func(a, b backend.Activity) int { return b.Until.Compare(a.Until) })
	return out, nil
}

// badgeNumbers are the numbers of badges by the names a profile has them
// under, where those differ from the badge's own.
var badgeNumbers = map[string]int{
	"premium": 1, "partner": 2, "certified_moderator": 3, "hypesquad": 4,
	"hypesquad_house_1": 5, "hypesquad_house_2": 6, "hypesquad_house_3": 7,
	"bug_hunter_level_1": 8, "bug_hunter_level_2": 9, "verified_developer": 10, "early_supporter": 11,
	"legacy_username": 13, "quest_completed": 14, "orb_profile_badge": 16, "gifting": 17, "account_age": 18,
	"streaming": 19, "game_time": 20, "game_variety": 21, "staff": 22,
}

// nitroBadge and boostBadge are the badges a profile has under a name for
// each of their tiers.
const nitroBadge, boostBadge = 1, 12

// badgeNumber is the number of a badge by its name on a profile, or 0.
func badgeNumber(key string) int {
	switch {
	case strings.HasPrefix(key, "premium_tenure_"):
		return nitroBadge
	case strings.HasPrefix(key, "guild_booster_lvl"):
		return boostBadge
	}
	return badgeNumbers[key]
}

// badgeAnswer is a badge as Discord describes it.
type badgeAnswer struct {
	ID       int        `json:"badge_id"`
	Name     string     `json:"name"`
	Info     string     `json:"info_label"`
	Obtained *time.Time `json:"obtained_at"`
	Tier     string     `json:"current_tier"`
	Tiers    []struct {
		Key  string `json:"key"`
		Name string `json:"name"`
	} `json:"tiers"`
	Small  string `json:"simple_icon_raster_url"`
	Moving string `json:"complex_icon_animated_url"`
}

// card is what the badge tells of itself.
func (b badgeAnswer) card() backend.BadgeCard {
	out := backend.BadgeCard{Title: b.Name, Says: b.Info, Picture: cmp.Or(b.Moving, b.Small)}
	if out.Says == "" && b.Obtained != nil {
		out.Says = b.Obtained.Local().Format("Jan 2, 2006")
	}
	for _, t := range b.Tiers {
		if t.Key != b.Tier || t.Name == "" {
			continue
		}
		if b.ID == nitroBadge {
			out.Title = b.Name + " " + t.Name
		} else {
			out.Of, out.Title = b.Name, t.Name
		}
	}
	return out
}

func (s *Session) BadgeCards(ctx context.Context, user backend.ID) (map[string]backend.BadgeCard, error) {
	var ans struct {
		Badges []badgeAnswer `json:"badges"`
	}
	if err := s.ask(ctx, &ans, "GET", api.EndpointUsers+user.String()+"/badges", nil); err != nil {
		return nil, err
	}
	out := map[string]backend.BadgeCard{}
	for _, b := range ans.Badges {
		out[strconv.Itoa(b.ID)] = b.card()
	}
	return out, nil
}

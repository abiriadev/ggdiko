package live

import (
	"context"
	"encoding/json"
	"maps"
	"net/url"
	"slices"
	"time"

	"github.com/diamondburned/arikawa/v3/api"
	"github.com/diamondburned/arikawa/v3/discord"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// wornSKU is something bought that a profile wears.
type wornSKU struct {
	SKU discord.Snowflake `json:"sku_id"`
}

// id is the ID of it, or zero.
func (w *wornSKU) id() backend.ID {
	if w == nil {
		return 0
	}
	return backend.ID(w.SKU)
}

// widgetKinds are the widgets with games on them, by Discord's names.
var widgetKinds = map[string]backend.WidgetKind{
	"favorite_games": backend.WidgetFavorite, "current_games": backend.WidgetCurrent,
	"played_games": backend.WidgetPlayed, "want_to_play_games": backend.WidgetWanted,
}

// widgetOf reads a widget of a profile, if it is one of games. The others
// belong to applications, and each is drawn from its application's own
// layout.
func widgetOf(data []byte) (backend.Widget, bool) {
	var w struct {
		Type  string `json:"type"`
		Games []struct {
			ID      discord.Snowflake `json:"game_id"`
			Comment string            `json:"comment"`
			Tags    []string          `json:"tags"`
		} `json:"games"`
	}
	if json.Unmarshal(data, &w) != nil {
		return backend.Widget{}, false
	}
	kind, ok := widgetKinds[w.Type]
	if !ok || len(w.Games) == 0 {
		return backend.Widget{}, false
	}
	out := backend.Widget{Kind: kind}
	for _, g := range w.Games {
		out.Games = append(out.Games, backend.WidgetGame{Game: backend.ID(g.ID), Comment: g.Comment, Tags: g.Tags})
	}
	return out, true
}

// gamePicture is a picture of a game: a file of Discord's by its hash, or
// an address.
type gamePicture struct {
	Type  string `json:"type"`
	Value string `json:"value"`
}

func (p *gamePicture) url(game discord.Snowflake) string {
	switch {
	case p == nil || p.Value == "":
		return ""
	case p.Type == "hash":
		return cdn + "app-icons/" + game.String() + "/" + p.Value + ".png?size=256"
	case p.Type == "url":
		return p.Value
	}
	return ""
}

// gamesAtOnce is how many games the web client asks for in a request.
const gamesAtOnce = 100

func (s *Session) Games(ctx context.Context, ids []backend.ID) ([]backend.Game, error) {
	var out []backend.Game
	var want []backend.ID
	s.mu.Lock()
	for _, id := range ids {
		if g, ok := s.games[id]; ok {
			out = append(out, g)
		} else if !slices.Contains(want, id) {
			want = append(want, id)
		}
	}
	s.mu.Unlock()
	for some := range slices.Chunk(want, gamesAtOnce) {
		query := url.Values{}
		for _, id := range some {
			query.Add("game_ids", id.String())
		}
		var list []struct {
			ID    discord.Snowflake `json:"id"`
			Name  string            `json:"name"`
			Icon  string            `json:"icon_hash"`
			Media struct {
				Icon  *gamePicture `json:"icon"`
				Cover *gamePicture `json:"cover"`
			} `json:"media"`
		}
		if err := s.ask(ctx, &list, "GET", api.Endpoint+"games?"+query.Encode(), nil); err != nil {
			return out, err
		}
		found := map[backend.ID]backend.Game{}
		for _, g := range list {
			game := backend.Game{ID: backend.ID(g.ID), Name: g.Name, IconURL: g.Media.Icon.url(g.ID), CoverURL: g.Media.Cover.url(g.ID)}
			if game.IconURL == "" && g.Icon != "" {
				game.IconURL = (&gamePicture{Type: "hash", Value: g.Icon}).url(g.ID)
			}
			found[game.ID] = game
			out = append(out, game)
		}
		s.mu.Lock()
		if s.games == nil {
			s.games = map[backend.ID]backend.Game{}
		}
		maps.Copy(s.games, found)
		s.mu.Unlock()
	}
	return out, nil
}

// product is something of the shop, with what an effect in it is made of.
type product struct {
	Name  string `json:"name"`
	Items []struct {
		Type    int            `json:"type"`
		Reduced string         `json:"reducedMotionSrc"`
		Layers  []productLayer `json:"effects"`
	} `json:"items"`
}

type productLayer struct {
	Src      string `json:"src"`
	Loop     bool   `json:"loop"`
	Duration int    `json:"duration"`
	Start    int    `json:"start"`
	Delay    int    `json:"loopDelay"`
	Z        int    `json:"zIndex"`
}

// effect is the profile effect among what the product holds.
func (p product) effect() backend.ProfileEffect {
	out := backend.ProfileEffect{Name: p.Name}
	ms := func(n int) time.Duration { return time.Duration(n) * time.Millisecond }
	for _, it := range p.Items {
		if backend.CollectibleKind(it.Type) != backend.CollectibleEffect {
			continue
		}
		out.StillURL = it.Reduced
		slices.SortStableFunc(it.Layers, func(a, b productLayer) int { return a.Z - b.Z })
		for _, l := range it.Layers {
			out.Layers = append(out.Layers, backend.EffectLayer{URL: l.Src, Loop: l.Loop, Start: ms(l.Start), Length: ms(l.Duration), Pause: ms(l.Delay)})
		}
		break
	}
	return out
}

func (s *Session) Effect(ctx context.Context, id backend.ID) (backend.ProfileEffect, error) {
	s.mu.Lock()
	known, ok := s.effects[id]
	s.mu.Unlock()
	if ok {
		return known, nil
	}
	var p product
	if err := s.ask(ctx, &p, "GET", api.Endpoint+"collectibles-products/"+id.String()+"?locale="+systemLocale, nil); err != nil {
		return backend.ProfileEffect{}, err
	}
	e := p.effect()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.effects == nil {
		s.effects = map[backend.ID]backend.ProfileEffect{}
	}
	s.effects[id] = e
	return e, nil
}

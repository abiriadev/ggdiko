package app

import (
	"context"
	"image/color"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// effectShape is how much higher than wide the pictures of a profile's
// effect are.
const effectShape = 880.0 / 450

// profileEffect is the effect a profile wears, to be laid over its card:
// its layers one after another as Discord times them, or for one who wants
// no movement the still picture that stands for them.
func profileEffect(m *Model, id backend.ID, width float64) ggui.Widget {
	if !id.Valid() {
		return ggui.Empty()
	}
	return ggui.Component(func(b ggui.Build) ggui.Widget {
		got, still := ggui.State(backend.ProfileEffect{}).WithEqual(func(a, b backend.ProfileEffect) bool { return false }), ggui.State(false)
		var e backend.ProfileEffect
		m.attempt(func(ctx context.Context, s backend.Session) (err error) {
			e, err = s.Effect(ctx, id)
			return err
		}, func(u ggui.UI, err error) {
			if err == nil {
				u.Set(got, e)
			}
		})
		ctx, stop := context.WithCancel(context.Background())
		b.OnCleanup(stop)
		picture := func(url string) ggui.Widget {
			return widget.Align(widget.AsyncImage(url).Loader(loadImage).Size(width, width*effectShape).Fit(ggui.FitCover).Alt("Profile effect")).Left().Top()
		}
		shown := ggui.View(ggui.Combine(got, still, func(e backend.ProfileEffect, still bool) effectNow { return effectNow{e, still} }).
			WithEqual(func(a, b effectNow) bool { return false }), func(now effectNow) ggui.Widget {
			if now.still {
				if now.effect.StillURL == "" {
					return ggui.Empty()
				}
				return picture(now.effect.StillURL)
			}
			layers := widget.Stack(widget.EmptyBox())
			for _, l := range now.effect.Layers {
				on := ggui.State(l.Start == 0)
				go playLayer(ctx, l, func(v bool) { m.port.Post(ggui.SetTo(on, v)) })
				layers = layers.Over(ggui.If(on, func() ggui.Widget { return picture(l.URL) }))
			}
			return layers
		})
		// Whether things move is known where they are laid out.
		seen := false
		return ggui.WithEnv(func(env ggui.Env) ggui.Env {
			if rests, _ := env.Get(ggui.ReducedMotionKey); rests && !seen {
				seen = true
				m.port.Post(ggui.SetTo(still, true))
			}
			return env
		}, shown)
	})
}

// effectNow is an effect, and whether it is to keep still.
type effectNow struct {
	effect backend.ProfileEffect
	still  bool
}

// playLayer shows and hides a layer of an effect as it is timed, until ctx
// is done.
func playLayer(ctx context.Context, l backend.EffectLayer, show func(bool)) {
	rest := func(d time.Duration) bool {
		select {
		case <-ctx.Done():
			return false
		case <-time.After(d):
			return true
		}
	}
	if l.Start > 0 {
		if !rest(l.Start) {
			return
		}
		show(true)
	}
	for l.Length > 0 && (!l.Loop || l.Pause > 0) {
		if !rest(l.Length) {
			return
		}
		show(false)
		if !l.Loop || !rest(l.Pause) {
			return
		}
		show(true)
	}
}

// widgetTitles are the headings of a board's cards.
var widgetTitles = map[backend.WidgetKind]string{
	backend.WidgetFavorite: "Favorite Game", backend.WidgetCurrent: "Games in Rotation",
	backend.WidgetPlayed: "Games I Like", backend.WidgetWanted: "Want to Play",
}

// The sizes of a board's cards, as measured.
const (
	coverWidth, coverHeight = 88.0, 117.0
	coverGap                = 16.0
	boardColumns            = 4
	// boardRows is how many games a list shows, and boardCovers how many a
	// grid of them does, before the rest are asked for.
	boardRows   = 2
	boardCovers = 8
)

// boardEdge is the line around such a card, which only a light profile
// has.
func boardEdge(light bool) color.Color {
	if light {
		return theme.Border
	}
	return color.Transparent
}

// boardGround is the ground of a card on a profile, over whatever colors
// the profile has.
func boardGround(light bool) color.Color {
	if light {
		return color.NRGBA{0xff, 0xff, 0xff, 0x3d}
	}
	return color.NRGBA{0x97, 0x97, 0x9f, 0x29}
}

// withGames looks the games of a profile's widgets up and draws them by
// ID: until they are here, and those Discord does not know, are left out
// of the map.
func withGames(m *Model, widgets []backend.Widget, draw func(map[backend.ID]backend.Game) ggui.Widget) ggui.Widget {
	return ggui.Component(func(ggui.Build) ggui.Widget {
		got := ggui.State(map[backend.ID]backend.Game(nil)).WithEqual(func(a, b map[backend.ID]backend.Game) bool { return false })
		var ids []backend.ID
		for _, w := range widgets {
			for _, g := range w.Games {
				ids = append(ids, g.Game)
			}
		}
		var list []backend.Game
		m.attempt(func(ctx context.Context, s backend.Session) (err error) {
			list, err = s.Games(ctx, ids)
			return err
		}, func(u ggui.UI, _ error) {
			games := map[backend.ID]backend.Game{}
			for _, g := range list {
				games[g.ID] = g
			}
			u.Set(got, games)
		})
		return ggui.View(got, draw)
	})
}

// profileBoard is the board of a profile: its widgets, one under another.
func profileBoard(m *Model, widgets []backend.Widget, light bool) ggui.Widget {
	return withGames(m, widgets, func(games map[backend.ID]backend.Game) ggui.Widget {
		cards := make([]ggui.Widget, len(widgets))
		for i, w := range widgets {
			cards[i] = widget.Box(widget.Column(
				widget.Box(widget.Align(widget.Text(widgetTitles[w.Kind]).Size(14).LineHeight(18.0/14).Weight(ggui.WeightMedium).Color(strongColor)).At(0, 0.5)).Height(24),
				boardGames(w, games),
			).Gap(8).Stretch()).Pad(12, 16, 16, 16).Radius(16).Fill(boardGround(light)).Border(1, boardEdge(light))
		}
		return widget.Column(cards...).Gap(12).Stretch()
	})
}

// boardGames are the games of a widget: each with what the account says of
// it, or for those it likes or wants a grid of their covers.
func boardGames(w backend.Widget, games map[backend.ID]backend.Game) ggui.Widget {
	most := boardRows
	grid := w.Kind == backend.WidgetPlayed || w.Kind == backend.WidgetWanted
	if grid {
		most = boardCovers
	}
	all := ggui.State(false)
	return ggui.View(all, func(every bool) ggui.Widget {
		list := w.Games
		if !every && len(list) > most {
			list = list[:most]
		}
		var body ggui.Widget
		if grid {
			var rows []ggui.Widget
			for some := range slices.Chunk(list, boardColumns) {
				covers := make([]ggui.Widget, len(some))
				for i, g := range some {
					covers[i] = ui.Tooltip(gameCover(games[g.Game]), cmpOr(games[g.Game].Name, "Game"))
				}
				rows = append(rows, widget.Row(covers...).Gap(coverGap))
			}
			body = widget.Column(rows...).Gap(coverGap)
		} else {
			rows := make([]ggui.Widget, len(list))
			for i, g := range list {
				rows[i] = widget.Row(gameCover(games[g.Game]), widget.Expanded(gameWords(games[g.Game].Name, g))).Gap(coverGap).Align(widget.AlignCenter)
			}
			body = widget.Column(rows...).Gap(12).Stretch()
		}
		if len(w.Games) <= most {
			return body
		}
		label := "Show more"
		if every {
			label = "Show less"
		}
		more := widget.Pointer(widget.Text(label).Size(14).LineHeight(18.0 / 14).Weight(ggui.WeightMedium).Color(theme.Fg)).
			Cursor(ggui.CursorShapePointer).OnTap(ggui.SetTo(all, !every))
		return widget.Column(body, widget.Align(more).Left()).Gap(8).Stretch()
	})
}

// gameWords are a game's name and what an account says of it.
func gameWords(name string, g backend.WidgetGame) ggui.Widget {
	parts := []ggui.Widget{widget.Text(name).Size(14).LineHeight(18.0 / 14).Weight(ggui.WeightMedium).Color(strongColor)}
	if g.Comment != "" {
		parts = append(parts, widget.Text(g.Comment).Size(14).LineHeight(18.0/14))
	}
	if len(g.Tags) > 0 {
		tags := make([]ggui.Widget, len(g.Tags))
		for i, t := range g.Tags {
			tags[i] = widget.Box(widget.Row(widget.Text(tagWords(t)).Size(10).Weight(ggui.WeightMedium).Color(theme.Fg).NoWrap()).Align(widget.AlignCenter)).
				Height(20).Pad(0, 7).Radius(8).Border(1, theme.Border)
		}
		parts = append(parts, widget.Padding(widget.Wrap(tags...).Gap(4).RunGap(4), 4, 0, 0, 0))
	}
	return widget.Column(parts...).Gap(4).Stretch()
}

// tagWords writes a tag of a game out: "looking_for_tips" as "Looking for
// tips".
func tagWords(tag string) string {
	words := strings.ReplaceAll(tag, "_", " ")
	if words == "" {
		return ""
	}
	return strings.ToUpper(words[:1]) + words[1:]
}

// gameCover is a game's cover, or its name in its place.
func gameCover(g backend.Game) ggui.Widget {
	ground := widget.Box(widget.Center(widget.Text(g.Name).Size(12).Align(0.5).MaxLines(4).Ellipsis())).
		Size(coverWidth, coverHeight).Pad(4).Radius(8).Fill(theme.Fg.Alpha(0.12))
	if g.CoverURL == "" {
		return ground
	}
	return widget.Box(widget.AsyncImage(g.CoverURL).Loader(loadImage).Size(coverWidth, coverHeight).Fit(ggui.FitCover).
		Placeholder(widget.Box(widget.EmptyBox()).Size(coverWidth, coverHeight).Fill(theme.Fg.Alpha(0.12))).Fallback(ground).Alt(g.Name)).Radius(8).Clip()
}

// gameCollection is the row of a small card that stands for a board: the
// icons of its games, each once. It opens the whole profile.
func gameCollection(m *Model, widgets []backend.Widget, light bool, size float64) ggui.Widget {
	const shown = 4
	return withGames(m, widgets, func(games map[backend.ID]backend.Game) ggui.Widget {
		var ids []backend.ID
		for _, w := range widgets {
			for _, g := range w.Games {
				if !slices.Contains(ids, g.Game) {
					ids = append(ids, g.Game)
				}
			}
		}
		var icons []ggui.Widget
		for i, id := range ids[:min(shown, len(ids))] {
			var icon ggui.Widget = widget.Box(picture(games[id].IconURL, games[id].Name, 24, 4)).Radius(4).Fill(theme.Fg.Alpha(0.24))
			if more := len(ids) - shown; i == shown-1 && more > 0 {
				icon = widget.Stack(icon).Over(widget.Box(widget.Center(
					widget.Text("+" + strconv.Itoa(more)).Size(12).Weight(ggui.WeightMedium).Color(rgb(0xe0e0e3)).NoWrap(),
				)).Radius(4).Fill(color.NRGBA{A: 0x99}))
			}
			icons = append(icons, icon)
		}
		return widget.Box(widget.Row(
			widget.Expanded(widget.Text("Game Collection").Size(size).Weight(ggui.WeightMedium).Color(strongColor).NoWrap()),
			widget.Row(icons...).Gap(4),
		).Align(widget.AlignCenter)).Height(40).Pad(0, 8).Radius(8).Fill(boardGround(light)).Border(1, boardEdge(light))
	})
}

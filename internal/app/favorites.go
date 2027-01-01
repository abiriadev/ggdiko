package app

import (
	"context"
	"slices"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// favoriteGIFs are the GIFs the account keeps, the last one first, and
// whether they are known yet.
type favoriteGIFs struct {
	known bool
	list  []backend.GIF
}

func (f favoriteGIFs) has(g backend.GIF) bool {
	return slices.ContainsFunc(f.list, func(o backend.GIF) bool { return o.URL == g.URL })
}

// loadFavorites reads them anew: they may have been changed elsewhere. What
// is read while one is kept or let go may not have that yet, and is read
// again once that is done.
func (m *Model) loadFavorites(ggui.UI) {
	var got []backend.GIF
	asked := m.keeps
	m.attempt(func(ctx context.Context, s backend.Session) (err error) {
		got, err = s.FavoriteGIFs(ctx)
		return err
	}, func(u ggui.UI, err error) {
		if err != nil {
			m.complain(u, "Your favorite GIFs were not read", err)
			return
		}
		if m.keeping > 0 {
			m.readAgain = true
			return
		} else if m.keeps != asked {
			m.loadFavorites(u)
			return
		}
		u.Set(m.Favorites, favoriteGIFs{true, got})
	})
}

// KeepGIF adds a GIF to the favorites, or takes it out.
func (m *Model) KeepGIF(u ggui.UI, g backend.GIF, keep bool) {
	old := u.Peek(m.Favorites)
	now := slices.DeleteFunc(slices.Clone(old.list), func(o backend.GIF) bool { return o.URL == g.URL })
	if keep {
		now = slices.Insert(now, 0, g)
	}
	u.Set(m.Favorites, favoriteGIFs{old.known, now})
	m.keeping++
	m.attempt(func(ctx context.Context, s backend.Session) error { return s.KeepGIF(ctx, g, keep) }, func(u ggui.UI, err error) {
		m.keeping--
		m.keeps++
		if m.keeping == 0 && m.readAgain {
			m.readAgain = false
			m.loadFavorites(u)
		}
		if err != nil {
			m.complain(u, "Your favorite GIFs were not changed", err)
			u.Set(m.Favorites, old)
		}
	})
}

// starred is a GIF with the star that makes it a favorite, which shows
// under the pointer: at its right in the picker, and at its left in a
// message.
func starred(m *Model, g backend.GIF, right bool, shown ggui.Widget) ggui.Widget {
	return ggui.Component(func(ggui.Build) ggui.Widget {
		over := ggui.State(false)
		type now struct{ over, kept bool }
		star := ggui.View(ggui.Derived(func(r ggui.Read) now { return now{r.Get(over), r.Get(m.Favorites).has(g)} }), func(n now) ggui.Widget {
			if !n.over {
				return ggui.Empty()
			}
			mark, look, name := ggui.Widget(lucide.Star.Icon().Size(20)), starQuiet, "Add to Favorites"
			if n.kept {
				mark, look, name = glyph("star", 20), starLit, "Remove from Favorites"
			}
			return ui.Tooltip(ui.ButtonWith(mark, func(u ggui.UI) { m.KeepGIF(u, g, !n.kept) }).Variant(look).Size(tool32).Radius(5).Name(name), name)
		})
		at := widget.Align(star).Top().Left()
		in := ggui.EdgeInsets{Top: 6, Left: 6}
		if right {
			at, in = widget.Align(star).Top().Right(), ggui.EdgeInsets{Top: 4, Right: 4}
		}
		return widget.Within(widget.Stack(shown).Over(at, in)).OnHover(func(on bool) {
			ggui.RunAction(func(u ggui.UI) {
				u.Set(over, on)
				if on && !u.Peek(m.Favorites).known {
					m.loadFavorites(u)
				}
			})
		})
	})
}

// noFavorites stands in the place of favorites that are not there.
func noFavorites() ggui.Widget {
	return widget.Center(widget.Column(
		widget.Text("So uhh\u2026 maybe go favorite some GIFs?").Size(16).LineHeight(1.25).Weight(ggui.WeightSemibold).Color(strongColor).Align(0.5),
		widget.Text("Click the star in the corner of a gif to favorite it").Size(14).LineHeight(18.0/14).Color(theme.MutedFg).Align(0.5),
	).Gap(8).Align(widget.AlignCenter))
}

// The star on a GIF that is no favorite, and on one that is.
var (
	starFill  = rgb(0xfdb833)
	starQuiet = ui.NewVariant("star-quiet", func(t *theme.Theme) ui.ButtonStyle {
		return ui.ButtonStyle{Fill: t.Card, Hover: t.Card, Label: strongColor.In(t), HoverLabel: starFill}
	})
	starLit = ui.NewVariant("star-lit", func(t *theme.Theme) ui.ButtonStyle {
		return ui.ButtonStyle{Fill: t.Card, Hover: t.Card, Label: starFill, HoverLabel: starFill}
	})
)

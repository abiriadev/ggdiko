package app

import (
	"context"
	"fmt"
	"time"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/platform"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// activityShape is how large the card of an activity is drawn: on a whole
// profile, and on the small card of one.
type activityShape struct {
	// picture and small are the sides of the large picture and of the
	// little one on it, which reaches out over the corner of it.
	picture, small, out float64
	pad, radius, gap    float64
}

var (
	wholeActivity = activityShape{picture: 100, small: 32, out: 4, pad: 12, radius: 12, gap: 12}
	smallActivity = activityShape{picture: 60, small: 24, out: 4, pad: 8, radius: 8, gap: 8}
	pastActivity  = activityShape{picture: 60, pad: 12, radius: 12, gap: 12}
)

// ticking is a text that says something else as time passes. It is as wide
// as its first words are, so that it does not move what is beside it.
type ticking struct {
	*widget.TextWidget
	say  func(now time.Time) string
	now  func() time.Time
	env  ggui.Env
	said string
	line *widget.TextWidget
	like func(string) *widget.TextWidget
}

// tickingText is a text of what say makes of the time, made anew each
// second it is seen, by like.
func tickingText(now func() time.Time, say func(time.Time) string, like func(string) *widget.TextWidget) ggui.Widget {
	return &ticking{TextWidget: like(say(now())), say: say, now: now, like: like}
}

func (t *ticking) Layout(c ggui.Constraints, env ggui.Env) ggui.Size {
	t.env, t.line = env, nil
	return t.TextWidget.Layout(c, env)
}

func (t *ticking) Paint(dst *ggui.Canvas, r ggui.Rect) {
	if text := t.say(t.now()); t.line == nil || text != t.said {
		t.said, t.line = text, t.like(text)
		ggui.MeasureWidget(t.line, ggui.Loose(ggui.Size{W: dst.Size().W, H: r.Size.H}), t.env)
	}
	dst.Paint(t.line, r)
	ggui.WakeAt(ggui.FrameTime().Add(time.Second))
}

// bar is how much of something has passed, as a line that fills.
type bar struct {
	*widget.BoxWidget
	passed func() float64
}

func (b *bar) Paint(dst *ggui.Canvas, r ggui.Rect) {
	env := dst.Env()
	dst.FillRoundRect(r, r.Size.H/2, thin(0x97979f, 0x29))
	r.Size.W *= min(max(b.passed(), 0), 1)
	dst.FillRoundRect(r, r.Size.H/2, ggui.ResolveColor(strongColor, env))
}

// clockTime is a length of time as a clock has it: 04:05, 1:02:03.
func clockTime(d time.Duration) string {
	s := max(int(d/time.Second), 0)
	if s >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", s/3600, s/60%60, s%60)
	}
	return fmt.Sprintf("%02d:%02d", s/60, s%60)
}

// activityIcon is the glyph of a kind of activity.
func activityIcon(k backend.DoingKind) string {
	switch k {
	case backend.DoingListen:
		return "music"
	case backend.DoingWatch:
		return "watching"
	}
	return "playing"
}

// withPictures finds the pictures of the games that a list of activities
// has none of its own for, and draws it: at once, and again with them.
func withPictures(m *Model, list []backend.Activity, draw func([]backend.Activity) ggui.Widget) ggui.Widget {
	var games []backend.WidgetGame
	for _, a := range list {
		if a.Picture == "" && a.App.Valid() {
			games = append(games, backend.WidgetGame{Game: a.App})
		}
	}
	if len(games) == 0 {
		return draw(list)
	}
	return withGames(m, []backend.Widget{{Games: games}}, func(found map[backend.ID]backend.Game) ggui.Widget {
		with := make([]backend.Activity, len(list))
		for i, a := range list {
			if a.Picture == "" {
				a.Picture = found[a.App].IconURL
			}
			with[i] = a
		}
		return draw(with)
	})
}

// activityFace is an activity's picture, or the glyph of its kind.
func activityFace(a backend.Activity, shape activityShape) ggui.Widget {
	side := shape.picture
	if a.Picture == "" {
		return widget.Box(widget.Center(widget.SVGFrom(art(activityIcon(a.Kind))).Size(side/2, side/2).Color(theme.MutedFg))).
			Size(side, side).Radius(8).Fill(pollTile)
	}
	pic := widget.Box(widget.AsyncImage(a.Picture).Loader(loadImage).Size(side, side).Fit(ggui.FitCover).Alt(a.Name)).Size(side, side).Radius(8).Clip()
	if a.Small == "" || shape.small == 0 {
		return pic
	}
	small := widget.Box(widget.AsyncImage(a.Small).Loader(loadImage).Size(shape.small, shape.small).Fit(ggui.FitCover).Alt("")).
		Size(shape.small, shape.small).Radius(shape.small / 2).Clip()
	return widget.Stack(pic).Over(widget.Transform(widget.Align(small).Right().Bottom()).Translate(shape.out, shape.out))
}

// activityWords are the lines of an activity: its name, and what there is
// to say under it.
func activityWords(a backend.Activity) ggui.Widget {
	lines := []ggui.Widget{widget.Text(a.Name).Size(14).LineHeight(18.0 / 14).Weight(ggui.WeightSemibold).NoWrap().Ellipsis()}
	for _, s := range []string{a.Details, a.State} {
		if s != "" {
			lines = append(lines, widget.Text(s).Size(12).LineHeight(16.0/12).NoWrap().Ellipsis())
		}
	}
	return widget.Column(lines...).Stretch()
}

// activityCard is the card of what an account is doing now.
func activityCard(m *Model, a backend.Activity, look profileLook) ggui.Widget {
	return shapedActivity(m, a, look, wholeActivity)
}

func shapedActivity(m *Model, a backend.Activity, look profileLook, shape activityShape) ggui.Widget {
	mono := func(s string) *widget.TextWidget {
		return widget.Text(s).Size(12).LineHeight(16.0 / 12).Font(ggui.DefaultMonoFont()).NoWrap()
	}
	words := []ggui.Widget{activityWords(a)}
	switch {
	case a.Kind == backend.DoingListen && !a.Since.IsZero() && a.Until.After(a.Since):
		long := a.Until.Sub(a.Since)
		at := func(now time.Time) time.Duration { return min(max(now.Sub(a.Since), 0), long) }
		words = append(words, widget.Row(
			tickingText(m.Now, func(now time.Time) string { return clockTime(at(now)) }, mono),
			widget.Expanded(&bar{BoxWidget: widget.EmptyBox().Height(2), passed: func() float64 { return float64(at(m.Now())) / float64(long) }}),
			mono(clockTime(long)),
		).Gap(8).Align(widget.AlignCenter))
	case !a.Since.IsZero():
		words = append(words, widget.Row(
			widget.SVGFrom(art(activityIcon(a.Kind))).Size(12, 12).Color(goodColor),
			tickingText(m.Now, func(now time.Time) string { return clockTime(now.Sub(a.Since)) },
				func(s string) *widget.TextWidget { return mono(s).Color(goodColor) }),
		).Gap(4).Align(widget.AlignCenter))
	}
	if a.Link != "" && shape == wholeActivity {
		label := "Watch"
		if a.Kind == backend.DoingListen {
			label = "Play on Spotify"
		}
		words = append(words, widget.Padding(widget.Align(
			ui.Button(label, func(ggui.UI) { _ = platform.OpenURL(a.Link) }).Secondary().Size(ui.ButtonSmall)).Left(), 4, 0, 0, 0))
	}
	return widget.Box(widget.Column(
		widget.Text(a.Head).Size(12).LineHeight(16.0/12).Weight(ggui.WeightMedium).NoWrap().Ellipsis(),
		widget.Row(activityFace(a, shape), widget.Expanded(widget.Column(words...).Gap(4).Stretch())).Gap(shape.gap).Align(widget.AlignCenter),
	).Gap(8).Stretch()).Pad(shape.pad).Radius(shape.radius).Fill(look.glass()).Border(1, look.edge())
}

// popoutActivity is what an account is doing on the small card of it: the
// first thing, with the edge of another card under it where there is more.
func popoutActivity(m *Model, list []backend.Activity, look profileLook, talks bool) ggui.Widget {
	card := withPictures(m, list[:1], func(list []backend.Activity) ggui.Widget {
		return shapedActivity(m, list[0], look, smallActivity)
	})
	return underCard(card, len(list) > 1 || talks, look)
}

// underCard shows the edge of another card under one, where there is more.
func underCard(card ggui.Widget, has bool, look profileLook) ggui.Widget {
	if !has {
		return card
	}
	more := widget.EmptyBox().Height(8).Corners(ggui.Corners{BottomLeft: 8, BottomRight: 8}).Fill(look.glass()).Border(1, look.edge())
	return widget.Column(card, widget.Padding(widget.Row(widget.Expanded(more)), 0, 8)).Stretch()
}

// recentCard is the card of what an account did before.
func recentCard(m *Model, a backend.Activity, look profileLook) ggui.Widget {
	when := widget.Row(
		widget.SVGFrom(art(activityIcon(a.Kind))).Size(12, 12).Color(theme.Fg),
		widget.Text(shortAgo(a.Until, m.Now())).Size(12).LineHeight(16.0/12).NoWrap(),
	).Gap(4).Align(widget.AlignCenter)
	return widget.Box(widget.Row(
		activityFace(a, pastActivity),
		widget.Expanded(widget.Column(activityWords(a), when).Gap(4).Stretch()),
	).Gap(pastActivity.gap).Align(widget.AlignCenter)).Pad(pastActivity.pad).Radius(pastActivity.radius).Fill(look.glass()).Border(1, look.edge())
}

// activityPane is what an account does and did, under their headings. none
// is what stands there for one that shows nothing of it.
func activityPane(m *Model, p backend.Profile, look profileLook, hold func(ggui.Widget) ggui.Widget, none ggui.Widget) ggui.Widget {
	return ggui.Component(func(ggui.Build) ggui.Widget {
		recent := ggui.State([]backend.Activity(nil)).WithEqual(func(a, b []backend.Activity) bool { return false })
		if !p.User.Bot {
			var list []backend.Activity
			m.attempt(func(ctx context.Context, s backend.Session) (err error) {
				list, err = s.Recent(ctx, p.User.ID)
				return err
			}, func(u ggui.UI, err error) {
				if err == nil && len(list) > 0 {
					u.Set(recent, list)
				}
			})
		}
		part := func(title string, list []backend.Activity, card func(*Model, backend.Activity, profileLook) ggui.Widget) ggui.Widget {
			return withPictures(m, list, func(list []backend.Activity) ggui.Widget {
				cards := make([]ggui.Widget, len(list))
				for i, a := range list {
					cards[i] = card(m, a, look)
				}
				return widget.Column(
					widget.Text(title).Size(12).LineHeight(16.0/12).Weight(ggui.WeightMedium).Color(subtleColor),
					widget.Column(cards...).Gap(8).Stretch(),
				).Gap(8).Stretch()
			})
		}
		return ggui.View(recent, func(before []backend.Activity) ggui.Widget {
			var parts []ggui.Widget
			if len(p.Activities) > 0 {
				parts = append(parts, part("Current activity", p.Activities, activityCard))
			}
			if len(before) > 0 {
				parts = append(parts, part("Recent activity", before, recentCard))
			}
			if len(parts) == 0 {
				return none
			}
			return hold(widget.Column(parts...).Gap(24).Stretch())
		})
	})
}

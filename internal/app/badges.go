package app

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// badgesShown is how many badges a profile shows; the rest are counted.
const badgesShown = 6

// profileBadges are the badges Discord gives a profile, each a little
// picture that tells of itself under the pointer. They sit in a faint
// pill.
func profileBadges(m *Model, p backend.Profile, look profileLook, size float64) ggui.Widget {
	if len(p.Badges) == 0 {
		return ggui.Empty()
	}
	pill := widget.Box(badgeRow(m, p, badgesShown, size)).Pad(1, 3).Radius(8)
	if look.themed && look.light {
		return pill.Fill(look.glass()).Border(1, theme.Border)
	}
	return pill.Fill(pollTile)
}

// badgeRow are the first badges of a profile, and how many more there are.
func badgeRow(m *Model, p backend.Profile, most int, size float64) ggui.Widget {
	shown := p.Badges[:min(len(p.Badges), most)]
	cards := ggui.State(map[string]backend.BadgeCard(nil)).WithEqual(func(a, b map[string]backend.BadgeCard) bool { return false })
	out := make([]ggui.Widget, 0, len(shown)+1)
	for _, b := range shown {
		pic := widget.AsyncImage(b.IconURL).Loader(loadImage).Size(size, size).Fit(ggui.FitContain).Alt(b.Name)
		card := ggui.View(cards, func(all map[string]backend.BadgeCard) ggui.Widget {
			c, ok := all[b.Key]
			if !ok {
				c = backend.BadgeCard{Title: b.Name, Picture: b.IconURL}
			}
			return badgeCard(c, ok)
		})
		out = append(out, ui.HoverCard(pic, card).Key("badge "+b.Key+b.Name+p.User.ID.String()).Name(b.Name).
			Side(widget.PopupTop).AlignOffset(0).Width(200).Delay(300*time.Millisecond).CloseDelay(0))
	}
	if rest := p.Badges[len(shown):]; len(rest) > 0 {
		names := make([]string, len(rest))
		for i, b := range rest {
			names[i] = b.Name
		}
		out = append(out, ui.Tooltip(widget.Box(widget.Center(widget.Text("+"+strconv.Itoa(len(rest))).Size(14).NoWrap())).Height(size).Pad(0, 2),
			strings.Join(names, ", ")))
	}
	// What they tell is asked for as the pointer gets to them, once.
	asked := false
	return widget.Pointer(widget.Row(out...).Gap(2).Align(widget.AlignCenter)).OnEnter(func() {
		if asked {
			return
		}
		asked = true
		var got map[string]backend.BadgeCard
		m.attempt(func(ctx context.Context, s backend.Session) (err error) {
			got, err = s.BadgeCards(ctx, p.User.ID)
			return err
		}, func(u ggui.UI, err error) {
			if err == nil {
				u.Set(cards, got)
			}
		})
	})
}

// badgeCard is what a badge tells of itself: its picture, how far one got
// in it, and since when. Of one Discord did not tell of there is only its
// line, which is no title.
func badgeCard(c backend.BadgeCard, told bool) ggui.Widget {
	small := func(s string) ggui.Widget {
		return widget.Text(s).Size(14).LineHeight(18.0 / 14).Weight(ggui.WeightMedium).Color(subtleColor).Align(0.5)
	}
	var lines []ggui.Widget
	if c.Of != "" {
		lines = append(lines, small(c.Of))
	}
	if told {
		lines = append(lines, widget.Text(strings.ToUpper(c.Title)).Size(16).LineHeight(1).Weight(ggui.WeightBlack).Color(strongColor).Align(0.5))
	} else {
		lines = append(lines, small(c.Title))
	}
	if c.Says != "" {
		lines = append(lines, small(c.Says))
	}
	return widget.Padding(widget.Column(
		widget.Center(widget.AsyncImage(c.Picture).Loader(loadImage).Size(64, 64).Fit(ggui.FitContain).Alt("")),
		widget.Column(lines...).Gap(4).Stretch(),
	).Gap(12).Stretch(), 6, 2)
}

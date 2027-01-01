package app

import (
	"strconv"
	"strings"
	"time"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/platform"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// noticeCard is a word of Discord's own about the account. What it has to
// say of a violation shows only in its own client, which the card opens.
func noticeCard(msg backend.Message, e backend.Embed) ggui.Widget {
	title, words := e.Title, e.Description
	policy := e.Notice.Kind == backend.PolicyNotice
	mark, danger := e.Notice.Mark, e.Notice.Danger
	if policy {
		title, words, mark, danger = "You broke Discord's community guidelines", "We've taken action that affects your account.", "danger", true
	}
	details := func(ggui.UI) { _ = platform.OpenURL(channelLink(backend.Home, msg.ChannelID)) }

	head := []ggui.Widget{}
	switch mark {
	case "danger":
		head = append(head, glyph("warning", 14).Color(theme.Destructive))
	case "default":
		head = append(head, glyph("announce", 16).Color(linkColor))
	}
	head = append(head, widget.Flexible(widget.Text(title).Size(16).LineHeight(1.25).Weight(ggui.WeightSemibold).Color(strongColor)))
	said := widget.Padding(widget.Column(
		widget.Row(head...).Gap(4).Align(widget.AlignCenter),
		widget.Padding(widget.Text(daysAgo(e.Time, ggui.Now())).Size(12).LineHeight(16.0/12).Weight(ggui.WeightMedium).Color(strongColor), 4, 0, 8, 0),
		widget.Text(strings.Join(strings.Fields(words), " ")).Size(16).LineHeight(1.25).Color(theme.MutedFg),
	).Stretch(), 12)

	heavy := ggui.WeightRegular
	if policy {
		heavy = ggui.WeightMedium
	}
	link := func(label string, do ggui.Action, high float64) ggui.Widget {
		look := ui.NewVariant("notice", func(t *theme.Theme) ui.ButtonStyle {
			ink := linkColor.In(t)
			if danger {
				ink = badgeText
			}
			return ui.ButtonStyle{Label: ink, HoverLabel: ink}
		})
		return widget.Box(ui.ButtonWith(widget.Text(label).Size(16).LineHeight(1.25).Weight(heavy).NoWrap(), do).
			Variant(look).Pad(0, 8).Name(label)).Height(high)
	}
	var foot []ggui.Widget
	high := 32.0
	if policy {
		high = 36
		foot = append(foot, widget.Padding(link("Learn more", details, high), 0, 0, 0, 4))
	}
	if e.Notice.Details {
		foot = append(foot, link("See Details", details, high))
	}
	if e.Notice.Link && e.URL != "" {
		foot = append(foot, link("Learn More", func(ggui.UI) { _ = platform.OpenURL(e.URL) }, high))
	}
	parts := []ggui.Widget{said}
	if len(foot) > 0 {
		row := widget.Box(widget.Row(foot...)).Height(high)
		if danger {
			row = row.Fill(badgeFill)
		} else {
			row = row.Fill(boardGround(false))
		}
		parts = append(parts, row)
	}
	card := widget.Box(widget.Column(parts...).Stretch()).Radius(8).Clip().Fill(theme.Card)
	if policy {
		card = card.Fill(theme.Bg)
	}
	return widget.Row(widget.Expanded(card))
}

// daysAgo says how many whole days ago something was.
func daysAgo(at, now time.Time) string {
	switch n := int(now.Sub(at) / (24 * time.Hour)); {
	case n <= 0:
		return "Today"
	case n == 1:
		return "Yesterday"
	case n > 30:
		return ">30 days ago"
	default:
		return strconv.Itoa(n) + " days ago"
	}
}

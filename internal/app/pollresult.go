package app

import (
	"embed"
	"fmt"
	"sync"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

//go:embed art/*.svg
var artFiles embed.FS

// art is a drawing of ours by its name, in the color it is given.
var art = func() func(name string) *widget.SVGSource {
	var mu sync.Mutex
	parsed := map[string]*widget.SVGSource{}
	return func(name string) *widget.SVGSource {
		mu.Lock()
		defer mu.Unlock()
		if src, ok := parsed[name]; ok {
			return src
		}
		data, _ := artFiles.ReadFile("art/" + name + ".svg")
		src, _ := widget.ParseSVGSource(data)
		parsed[name] = src
		return src
	}
}()

// winnerDisc is behind the check on what won a poll.
var winnerDisc = rgb(0x008545)

// pollResultRow draws Discord's notice that a poll has closed, as Discord
// does: whose poll it was, and a card with the answer that won and the way
// to the poll. Where it is shown away from its channel, it has no room of
// its own around it and no button.
func pollResultRow(m *Model, msg backend.Message, away bool) ggui.Widget {
	r := msg.PollResult
	see := func(u ggui.UI) { m.jumpFrom(u, r.Poll, msg.ID) }
	markWidth, left, gap, hang, stamp := float64(avatarSize), m.shape.pad(), m.shape.pad(), 0.0, 12.0
	switch {
	case away:
		gap = 16
	case m.shape.Compact:
		// The line begins a little before the card, as the words of the
		// others do.
		markWidth, hang, gap, stamp = 16, 5.7, 16, 11
		left = m.shape.pad() + compactInset - hang - gap - markWidth
	}
	mark := widget.Box(widget.Center(widget.SVGFrom(art("poll")).Size(16, 16).Color(theme.MutedFg))).Width(markWidth).Height(22)
	size := m.shape.FontSize
	line := widget.RichText(
		widget.Span(msg.Author.Name).Color(strongColor).Weight(ggui.WeightMedium),
		widget.Span("'s poll "),
		widget.Span(r.Question).Color(strongColor).Weight(ggui.WeightMedium).OnTap(func() { m.port.Post(see) }).Name("Go to the poll "+r.Question),
		widget.Span(" has closed."),
	).Size(size).Color(theme.MutedFg)
	head := widget.Wrap(line, widget.Padding(m.stampText(m.stamp(msg.Time), stamp).NoWrap(), 3, 0, 0, 0)).Gap(4)

	// What won: its emoji, or a mark of ours where it has none.
	var picture ggui.Widget = widget.SVGFrom(art("no-winner")).Size(24, 24).Color(theme.Fg)
	words := []ggui.Widget{widget.Text("There was no winner").Size(m.shape.chat(14)).Weight(ggui.WeightSemibold).NoWrap()}
	if r.Winner != "" || r.WinnerEmoji.Name != "" {
		switch e := r.WinnerEmoji; {
		case e.ID.Valid():
			picture = widget.AsyncImage(emojiURL(e.ID, e.Animated)).Loader(loadImage).Size(24, 24).Fit(ggui.FitContain).
				Placeholder(widget.EmptyBox().Size(24, 24)).Alt(":" + e.Name + ":")
		case e.Name != "":
			picture = widget.Text(e.Name).Size(m.shape.chat(22)).NoWrap()
		default:
			picture = lucide.CircleCheck.Icon().Size(24).Color(theme.Fg)
		}
		share := 0
		if r.Total > 0 {
			share = (100*r.WinnerVotes + r.Total/2) / r.Total
		}
		words = []ggui.Widget{
			widget.Row(
				widget.Flexible(widget.Text(r.Winner).Size(m.shape.chat(14)).Weight(ggui.WeightSemibold).NoWrap().Ellipsis()),
				checkDisc(16, winnerDisc, badgeText),
			).Gap(4).Align(widget.AlignCenter),
			widget.Text(fmt.Sprintf("Winning answer \u2022 %d%%", share)).Size(m.shape.chat(12)).Color(theme.MutedFg).NoWrap(),
		}
	}
	inCard := []ggui.Widget{
		widget.Box(widget.Center(picture)).Size(40, 40).Radius(8).Fill(pollTile),
		widget.Expanded(widget.Column(words...).Gap(2)),
	}
	if !away {
		inCard = append(inCard, ui.Button("View Poll", see).Secondary().Size(ui.ButtonSmall))
	}
	card := widget.Box(widget.Row(inCard...).Gap(8).Align(widget.AlignCenter)).Width(402).Pad(8, 16, 8, 8).Radius(8).Fill(theme.Card).Border(1, theme.Border)

	row := widget.Row(
		mark,
		widget.Expanded(widget.Column(head, widget.Padding(widget.Align(card).Left(), 8, 0, 2, hang))),
	).Gap(gap).Align(widget.AlignStart)
	if away {
		return row
	}
	return widget.Padding(row, 4, 24, 2, left)
}

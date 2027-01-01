package app

import (
	"image/color"
	"math"
	"strconv"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/icons"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// boostPink is the color of a boost.
var boostPink = rgb(0xff4cd2)

// boostLevel is what a server gets for its boosts: how many a level takes
// over the one before it, and what comes with it.
type boostLevel struct {
	takes int
	perks []boostPerk
}

type boostPerk struct {
	icon func() *icons.Widget
	name string
}

var boostLevels = []boostLevel{
	{2, []boostPerk{
		{lucide.FaceSlightlySmiling.Icon, "100 Emoji Slots"}, {lucide.Volume2.Icon, "24 Soundboard Slots"},
		{lucide.ImagePlay.Icon, "Animated Server Icon"}, {lucide.Headphones.Icon, "Better Quality Audio"},
	}},
	{5, []boostPerk{
		{lucide.MonitorUp.Icon, "HD Streaming"}, {lucide.Upload.Icon, "50MB File Uploads"},
		{lucide.Shield.Icon, "Custom Role Icons"}, {lucide.Image.Icon, "Server Banner"},
	}},
	{7, []boostPerk{
		{lucide.Link.Icon, "Custom Server Invite Link"}, {lucide.Upload.Icon, "100MB File Uploads"},
		{lucide.Headphones.Icon, "Highest Quality Audio"}, {lucide.ImagePlay.Icon, "Animated Server Banner"},
	}},
}

// boostsForAll is how many boosts all the levels take.
func boostsForAll() int {
	n := 0
	for _, l := range boostLevels {
		n += l.takes
	}
	return n
}

// boostBar is how far a server's boosts go, over its channels. Discord
// also writes how many there may be, with the prices of perks that it does
// not say anywhere: here the count stands alone.
func boostBar(m *Model, boosts int) ggui.Widget {
	part := min(1, float64(boosts)/float64(boostsForAll()))
	hover := ggui.State(false)
	text := func(s string) *widget.TextWidget {
		return widget.Text(s).Size(12).LineHeight(16.0 / 12).Weight(ggui.WeightSemibold).Color(theme.Fg).NoWrap()
	}
	fill := ggui.View(hover, func(on bool) ggui.Widget {
		from, to := uint8(0x66), uint8(0x1a)
		if on {
			from, to = 0xb3, 0x40
		}
		return widget.Box(widget.EmptyBox()).Radius(11).Gradient(ggui.LinearGradient(math.Pi,
			ggui.Stops(thin(0xff4cd2, from), thin(0xff4cd2, to))...))
	})
	bar := widget.Stack(widget.Column(widget.Box(widget.EmptyBox()).Height(26).Radius(13).Fill(theme.Bg).Border(1, theme.Border)).Stretch()).
		Over(widget.Row(widget.Flex(fill, part), widget.Flex(widget.EmptyBox(), 1-part)).Stretch(), ggui.Insets(2)).
		Over(widget.Row(widget.Expanded(text("Boost Goal").Ellipsis()),
			widget.Opacity(text(plural(boosts, "Boost", "Boosts")), .7),
			widget.Opacity(lucide.ChevronRight.Icon().Size(12).Color(theme.Fg), .7),
		).Gap(2).Align(widget.AlignCenter), ggui.EdgeInsets{Left: 8, Right: 8})
	row := ui.ButtonWith(widget.Row(widget.Expanded(bar)), m.OpenBoosts).Variant(plainLook).Start().Pad(0).Radius(13).Name("Server Boosts: " + strconv.Itoa(boosts))
	return widget.Column(
		widget.Padding(widget.Within(widget.Column(row).Stretch()).OnHover(func(in bool) { ggui.RunAction(ggui.SetTo(hover, in)) }), 4, 4, 12, 4),
		ui.Divider(), widget.EmptyBox().Height(12),
	).Stretch()
}

// boostsPage is what the boosts of the shown server come to. What takes
// money is left to Discord's own client.
func boostsPage(m *Model) ggui.Widget {
	server := ggui.Combine(m.Guilds, m.Guild, func(gs []backend.Guild, id backend.ID) [2]int {
		for _, g := range gs {
			if g.ID == id {
				return [2]int{g.BoostLevel, g.Boosts}
			}
		}
		return [2]int{}
	})
	body := ggui.View(server, func(now [2]int) ggui.Widget {
		cards := make([]ggui.Widget, len(boostLevels))
		for i, l := range boostLevels {
			cards[i] = boostCard(i+1, l, now[0] > i, i == 0, i == len(boostLevels)-1)
		}
		levels := widget.Column(
			widget.Text("Levels").Size(20).LineHeight(1.2).Weight(ggui.WeightSemibold).Color(strongColor),
			widget.Text("Your server will automatically \u201clevel up\u201d once it has enough available Boosts.").Size(14).LineHeight(18.0/14).Color(theme.Fg),
			widget.EmptyBox().Height(16),
			widget.Scroll(widget.Row(cards...).Gap(16)).Horizontal(),
		).Stretch()
		// Discord also tells those spent on perks from those left, which it
		// says to nobody but its own client.
		total := widget.Box(widget.Center(widget.Column(
			widget.Row(glyph("boost", 20).Color(boostPink), widget.Text(strconv.Itoa(now[1])).Size(20).LineHeight(1.2).Weight(ggui.WeightMedium).Color(strongColor)).Gap(4).Align(widget.AlignCenter),
			widget.Text("Total").Size(14).LineHeight(18.0/14).Color(subtleColor),
		).Gap(2).Align(widget.AlignCenter))).Height(76).Radius(8).Fill(answerFill).Border(1, theme.Border)
		side := widget.Box(widget.Padding(widget.Column(
			widget.Text("Server Boosts").Size(16).LineHeight(1.25).Weight(ggui.WeightSemibold).Color(strongColor),
			total,
		).Gap(8).Stretch(), 16)).Width(376)
		return widget.Row(widget.Expanded(widget.Scroll(widget.Padding(levels, 24))),
			widget.EmptyBox().Width(1).Fill(theme.Border), side).Stretch()
	})
	return widget.Column(
		widget.Box(widget.Row(glyph("boost", 20).Color(channelColor), headerTitle(ggui.Const("Server Boosts"))).Gap(8).Align(widget.AlignCenter)).Height(headerHeight).Pad(0, 16, 0, m.shape.pad()),
		ui.Divider(),
		widget.Expanded(body),
	).Stretch()
}

// boostCard is one level: lit once the server has it, on a line that goes
// on to the next.
func boostCard(level int, l boostLevel, has, first, last bool) ggui.Widget {
	ink, mark, line := color.Color(theme.MutedFg), color.Color(subtleColor), color.Color(theme.Border)
	title := ink
	if has {
		ink, title, mark, line = theme.Fg, strongColor, boostPink, boostPink
	}
	rows := []ggui.Widget{widget.Padding(widget.Text("Level "+strconv.Itoa(level)).Size(16).LineHeight(1.25).Weight(ggui.WeightSemibold).Color(title), 0, 0, 8, 0)}
	for _, p := range l.perks {
		rows = append(rows, widget.Row(p.icon().Size(18).Color(ink), widget.Expanded(widget.Text(p.name).Size(14).LineHeight(18.0/14).Color(ink).NoWrap().Ellipsis())).Gap(8).Align(widget.AlignCenter))
	}
	rows = append(rows, widget.Text("...and more!").Size(14).LineHeight(18.0/14).Color(ink), widget.Spacer(),
		widget.Row(glyph("boost", 18).Color(boostPink), widget.Text(strconv.Itoa(l.takes)+" Boosts").Size(14).LineHeight(1.25).Weight(ggui.WeightSemibold).Color(subtleColor)).Gap(6).Align(widget.AlignCenter))
	// The line runs from the first card's mark to the last's, and stops short
	// of each mark.
	run := func(on bool) *widget.BoxWidget {
		b := widget.Box(widget.EmptyBox()).Height(6)
		if on {
			b.Fill(line)
		}
		return b
	}
	progress := widget.Stack(widget.Row(run(!first).Width(12), widget.EmptyBox().Width(40), widget.Expanded(run(!last))).Align(widget.AlignCenter)).
		Over(widget.Align(widget.Box(widget.Center(glyph("boost", 20).Color(mark))).Size(32, 32).Radius(16).Fill(answerFill)).Left(), ggui.EdgeInsets{Left: 16, Top: -13, Bottom: -13})
	return widget.Box(widget.Column(widget.EmptyBox().Height(32), progress, widget.EmptyBox().Height(13),
		widget.Expanded(widget.Padding(widget.Column(rows...).Gap(8).Stretch(), 16))).Stretch()).
		Size(224, 296).Radius(16).Border(1, theme.Border)
}

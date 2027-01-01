package app

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"math"
	"strconv"
	"strings"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/platform"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// checkpointColors are the colors of a card by the number of its palette:
// of its marks, of itself, and of the lines on it.
var checkpointColors = [][3]color.RGBA{
	{rgb(0x34e2f1), rgb(0x94ccd1), rgb(0xa5e3e9)},
	{rgb(0x34e2f1), rgb(0x94ccd1), rgb(0xa5e3e9)},
	{rgb(0x7d53de), rgb(0xbcb1d5), rgb(0xcfc3eb)},
	{rgb(0xff4cd2), rgb(0xd5a9d6), rgb(0xe9bbe9)},
	{rgb(0x35ed7e), rgb(0xb2c5b1), rgb(0xb5dcb3)},
	{rgb(0xef3054), rgb(0xe5a1ae), rgb(0xf6afbc)},
	{rgb(0xffe047), rgb(0xe6cba8), rgb(0xffe0b8)},
}

const (
	checkpointWidth  = 432.0
	checkpointNarrow = 200.0 // of a card of the figure or the lines alone
	checkpointHeight = 284.0
	checkpointFigure = 224.0
)

// checkpointCard is someone's recap of the year: the figure they made, and
// what they did the most.
func checkpointCard(m *Model, c backend.Checkpoint) ggui.Widget {
	if c.Old != nil && c.Stats != nil {
		return oldCheckpointCard(m, c)
	}
	colors := checkpointColors[0]
	if c.Palette > 0 && c.Palette < len(checkpointColors) {
		colors = checkpointColors[c.Palette]
	}
	ink := color.Color(color.Black)
	plate := widget.Stack(widget.SVGFrom(art("cut-plate")).Size(44, 44).Color(colors[0])).
		Over(widget.Center(glyph("discord", 30).Color(ink)), ggui.EdgeInsets{})
	year := widget.SVGFrom(art("year-2026")).Size(44, 103).Color(colors[0])
	if len(c.Figure) == 0 {
		year = widget.SVGFrom(art("year-26")).Size(44, 49).Color(colors[0])
	}
	foot := widget.Row(
		widget.Box(widget.Center(widget.Text("CHECKPOINT").Size(12).LineHeight(14.0/12).Weight(ggui.WeightBlack).Tracking(.13).Color(ink).NoWrap())).
			Width(112).
			Height(28).Pad(0, 3, 0, 12).Fill(colors[0]),
		widget.SVGFrom(art("cut-corner")).Size(13, 28).Color(colors[0]),
	).Gap(0)
	width, yearAt := checkpointNarrow, 0.0
	var inside ggui.Widget = widget.EmptyBox()
	figure := func() ggui.Widget {
		layers := widget.Stack(widget.EmptyBox().Size(checkpointFigure, checkpointFigure))
		for _, url := range c.Figure {
			layers = layers.Over(widget.AsyncImage(url).Loader(loadImage).Size(checkpointFigure, checkpointFigure).Fit(ggui.FitContain).Alt(""), ggui.EdgeInsets{})
		}
		return layers
	}
	switch {
	case c.Stats != nil && len(c.Figure) > 0:
		width, yearAt = checkpointWidth, checkpointWidth/2+16
		inside = widget.Stack(widget.EmptyBox().Size(width, checkpointHeight)).
			Over(widget.Align(figure()).Left().Top(), ggui.EdgeInsets{Left: (checkpointWidth/2 - checkpointFigure) / 2, Top: 16}).
			Over(widget.Align(widget.Box(checkpointLines(*c.Stats, colors[2], 12)).Width(184)).Right().Top(), ggui.EdgeInsets{Top: 16, Right: 16})
	case c.Stats != nil:
		inside = widget.Padding(checkpointLines(*c.Stats, colors[2], 8), 56, 12, 44, 12)
	case len(c.Figure) > 0:
		inside = widget.Padding(figure(), 16, 0, 44, (checkpointNarrow-checkpointFigure)/2)
	}
	launch := ui.ButtonWith(widget.Center(lucide.ArrowRight.Icon().Size(14).Color(ink)), func(ggui.UI) { _ = platform.OpenURL(webClient) }).
		Variant(bareRow).Pad(0).Name("Launch Checkpoint")
	ground := colors[1]
	texture := widget.AsyncImage(fmt.Sprintf("stipple:%vx%02x%02x%02x", width, ground.R, ground.G, ground.B)).
		Loader(func(context.Context, string) (image.Image, error) {
			return stippled(int(width), checkpointHeight, ground), nil
		}).
		Size(width, checkpointHeight).Alt("")
	card := widget.Stack(widget.Box(texture).Size(width, checkpointHeight).Fill(ground)).
		Over(widget.Align(plate).Left().Top(), ggui.EdgeInsets{}).
		Over(widget.Align(year).Right().Top(), ggui.EdgeInsets{Right: yearAt}).
		Over(inside, ggui.EdgeInsets{}).
		Over(widget.Align(foot).Left().Bottom(), ggui.EdgeInsets{}).
		Over(widget.Align(widget.Stack(widget.Padding(widget.EmptyBox().Size(28, 28).Fill(ink), 2, 0, 0, 2)).
			Over(widget.Align(widget.Box(launch).Size(28, 28).Fill(colors[0]).Border(2, ink)).Left().Top(), ggui.EdgeInsets{})).Right().Bottom(), ggui.EdgeInsets{Right: 8, Bottom: 8})
	return widget.Align(widget.Semantics(widget.Box(card).Size(width, checkpointHeight).Clip(), ggui.RoleGroup, "Checkpoint 2026")).Left()
}

// webClient is Discord in the browser, where one's own Checkpoint is.
const webClient = "https://discord.com/app"

// stipple is a pattern that lays out light points among dark ones, the more
// of them the lighter a place is: ordered dithering, of four by four.
var stipple = [4][4]float64{{0, 8, 2, 10}, {12, 4, 14, 6}, {3, 11, 1, 9}, {15, 7, 13, 5}}

// stippled is a color as the ground of a card, in points two wide: dark at
// the left and the foot, and light toward the right.
func stippled(w, h int, c color.RGBA) image.Image {
	tone := func(t float64) color.RGBA { // laid over the color
		at := func(v uint8) uint8 {
			b := float64(v) / 255
			if b < .5 {
				return uint8(2*b*t*255 + .5)
			}
			return uint8((1-2*(1-b)*(1-t))*255 + .5)
		}
		return color.RGBA{at(c.R), at(c.G), at(c.B), 255}
	}
	dark, light := tone(.22), tone(.6)
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			u, v := float64(x)/checkpointWidth, float64(y)/float64(h)
			much := .1 + .9*math.Pow(u, .9)*(1-.75*math.Pow(v, 4))
			ink := dark
			if much > (stipple[y/2%4][x/2%4]+.5)/16 {
				ink = light
			}
			out.SetRGBA(x, y, ink)
		}
	}
	return out
}

// checkpointLines are what was done in the year, one under the other.
func checkpointLines(s backend.CheckpointStats, fill color.Color, gap float64) ggui.Widget {
	line := func(mark ggui.Widget, text string) ggui.Widget {
		return widget.Box(checkpointLine(mark, text)).Height(16).Pad(0, 4).Fill(fill)
	}
	icon, image := checkpointIcon, checkpointImage
	many := func(n int, thing string) string {
		if n == 0 {
			return countOf(0, thing)
		}
		return grouped(n)
	}
	lines := []ggui.Widget{line(icon("mic"), checkpointTime(s.VoiceMinutes)), line(icon("chat"), many(s.Messages, "message"))}
	days := "No top server"
	if s.Server != "" {
		var mark ggui.Widget = widget.Box(widget.Center(widget.Text(firstOf(s.Server)).Size(12).LineHeight(1).Color(color.Black).NoWrap())).
			Size(16, 16).Fill(color.NRGBA{0, 0, 0, 0x33}).Border(1, color.Black)
		if s.ServerIcon != "" {
			mark = image(s.ServerIcon)
		}
		lines, days = append(lines, line(mark, s.Server)), strconv.Itoa(s.ServerDays)+"d"
	}
	lines = append(lines, line(icon("towers"), days), line(icon("emoji"), many(s.Emojis, "emoji")))
	if s.Emojis > 0 && s.Emoji.Name != "" {
		lines = append(lines, line(pictureOf(s.Emoji, 14), emojiCode(s.Emoji)))
	}
	if s.DaysPlayed == 0 {
		lines = append(lines, line(icon("playing"), "No games"))
	} else {
		lines = append(lines, line(icon("playing"), strconv.Itoa(s.DaysPlayed)+"d"))
		if s.Game != "" {
			mark := icon("help")
			if s.GameIcon != "" {
				mark = image(s.GameIcon)
			}
			lines = append(lines, line(mark, s.Game))
		}
	}
	return widget.Column(lines...).Gap(gap).Stretch()
}

// checkpointLine is a mark and what it stands for.
func checkpointLine(mark ggui.Widget, text string) ggui.Widget {
	return widget.Row(
		widget.Box(mark).Size(16, 16),
		widget.Flexible(widget.Text(text).Size(14).LineHeight(18.0/14).Weight(ggui.WeightMedium).Color(color.Black).NoWrap().Ellipsis()),
	).Gap(8).Align(widget.AlignCenter)
}

func checkpointIcon(name string) ggui.Widget { return glyph(name, 16).Color(color.Black) }

func checkpointImage(url string) ggui.Widget {
	return widget.AsyncImage(url).Loader(loadImage).Size(16, 16).Fit(ggui.FitCover).Alt("")
}

// checkpointTime is a time in whole hours, or in minutes when it has none.
func checkpointTime(minutes int) string {
	switch {
	case minutes == 0:
		return "0 minutes"
	case minutes < 60:
		return strconv.Itoa(minutes) + "m"
	}
	return strconv.Itoa(minutes/60) + "h"
}

// oldCheckpointColors are the colors of a card of 2025 by the number of its
// picture: of the card, and of its foot, which is thin over it.
var oldCheckpointColors = [][2]color.RGBA{
	{rgb(0x35ed7e), rgb(0x14a74e)}, {rgb(0x5efde2), rgb(0x1c9681)}, {rgb(0x8eb6fb), rgb(0x616abb)}, {rgb(0xca9ef9), rgb(0xa365e6)},
	{rgb(0xf262d5), rgb(0xaa1d86)}, {rgb(0xf75990), rgb(0xd42361)}, {rgb(0xff9138), rgb(0xcb630f)}, {rgb(0xffe047), rgb(0xb69c1b)},
	{rgb(0xd9b777), rgb(0xad8a46)}, {rgb(0xeeeeee), rgb(0xa9a9a9)},
}

// oldCheckpointCard is the recap of 2025: a picture Discord chose, and what
// was done the most.
func oldCheckpointCard(m *Model, c backend.Checkpoint) ggui.Widget {
	const width, height, foot = 380.0, 201.0, 33.0
	colors := oldCheckpointColors[min(max(c.Palette, 0), len(oldCheckpointColors)-1)]
	s, thin := *c.Stats, color.NRGBA{colors[1].R, colors[1].G, colors[1].B, 0x33}
	boxed := func(mark ggui.Widget) ggui.Widget { return widget.Box(mark).Size(16, 16).Fill(color.Black) }
	none := checkpointIcon("help")
	emojiAt, emojiText := none, "No Reactions"
	if s.Emoji.Name != "" {
		emojiAt, emojiText = boxed(pictureOf(s.Emoji, 16)), emojiCode(s.Emoji)
	}
	gameAt, game := none, "No Games"
	if s.Game != "" {
		game = s.Game
		if s.GameIcon != "" {
			gameAt = boxed(checkpointImage(s.GameIcon))
		}
	}
	serverAt, server := none, "No Servers"
	if s.Server != "" {
		serverAt, server = checkpointIcon("towers"), s.Server
		// The icon it has now: the one it had then may be gone.
		for _, g := range m.guilds {
			if g.ID == s.ServerID && g.IconURL != "" {
				serverAt = boxed(checkpointImage(g.IconURL))
			}
		}
	}
	lines := widget.Column(
		checkpointLine(checkpointIcon("chat"), compact(s.Messages, 2)),
		checkpointLine(checkpointIcon("mic"), checkpointTime(s.VoiceMinutes)),
		checkpointLine(checkpointIcon("emoji"), compact(s.Emojis, 2)),
		checkpointLine(emojiAt, emojiText),
		checkpointLine(gameAt, game),
		checkpointLine(serverAt, server),
	).Gap(8).Stretch()
	picture := widget.AsyncImage(c.Old.Picture).Loader(loadImage).Size(120, 120).Fit(ggui.FitFill).Alt("")
	// Each color has a picture of its own, by which it is kept.
	r, g, b, _ := colors[0].RGBA()
	texture := widget.AsyncImage(c.Old.Texture+fmt.Sprintf("#%02x%02x%02x", r>>8, g>>8, b>>8)).Loader(func(ctx context.Context, url string) (image.Image, error) {
		url, _, _ = strings.Cut(url, "#")
		pic, err := loadStill(ctx, url)
		if err != nil {
			return nil, err
		}
		return burned(pic, colors[0]), nil
	}).Size(136, 152).Fit(ggui.FitCover).Alt("")
	marks := make([]ggui.Widget, 10)
	for i := range marks {
		ink := color.NRGBA{A: 0xff}
		if i >= c.Old.Tenths {
			ink.A = 0x4d
		}
		marks[i] = widget.EmptyBox().Size(4, 6).Fill(ink)
	}
	// The plate of the level is as wide as its text, and its corner is cut.
	said := func(text string, weight ggui.FontWeight) ggui.Widget {
		return widget.Text(text).Size(12).LineHeight(16.0 / 12).Weight(weight).Color(color.Black).NoWrap()
	}
	level := widget.Column(
		widget.Row(marks...).Gap(2),
		widget.Padding(widget.Row(said("LVL", ggui.WeightRegular), said(compact(c.Old.Level, 0), ggui.WeightSemibold)).Gap(4), 2, 0, 0, 0),
	)
	plate := widget.Row(
		widget.Box(level).Height(36).Pad(8, 0, 4, 8).Fill(colors[0]),
		widget.Box(widget.SVGFrom(art("cut-level")).Size(12, 36).Color(colors[0])),
	)
	card := widget.Stack(widget.EmptyBox().Size(width, height).Fill(colors[0])).
		Over(widget.Align(texture).Left().Top(), ggui.EdgeInsets{Top: 8, Left: 8}).
		Over(widget.Align(picture).Left().Top(), ggui.EdgeInsets{Top: 24, Left: 16}).
		Over(lines, ggui.EdgeInsets{Top: 8, Left: 152, Right: 8}).
		Over(widget.Align(plate).Left().Top(), ggui.EdgeInsets{}).
		Over(widget.Align(widget.Box(widget.Align(
			widget.Text("CHECKPOINT").Size(16).LineHeight(17.0/16).Weight(ggui.WeightBlack).Tracking(.13).Color(color.Black).NoWrap()).Left()).
			Size(width, foot).Pad(8).Fill(thin)).Left().Bottom(), ggui.EdgeInsets{})
	return widget.Align(widget.Semantics(widget.Box(card).Size(width, height).Clip(), ggui.RoleGroup, "Checkpoint 2025")).Left()
}

// burned is a picture over a color, which it darkens as a color burn does.
func burned(pic image.Image, on color.RGBA) image.Image {
	at := pic.Bounds()
	out := image.NewNRGBA(image.Rect(0, 0, at.Dx(), at.Dy()))
	back := [3]float64{float64(on.R) / 255, float64(on.G) / 255, float64(on.B) / 255}
	for y := range at.Dy() {
		for x := range at.Dx() {
			c := color.NRGBAModel.Convert(pic.At(at.Min.X+x, at.Min.Y+y)).(color.NRGBA)
			alpha, i := float64(c.A)/255, out.PixOffset(x, y)
			for k, v := range [3]uint8{c.R, c.G, c.B} {
				burn := 1.0
				if back[k] < 1 {
					burn = 0
					if v > 0 {
						burn = 1 - min(1, (1-back[k])*255/float64(v))
					}
				}
				out.Pix[i+k] = uint8((back[k]*(1-alpha)+burn*alpha)*255 + .5)
			}
			out.Pix[i+3] = 255
		}
	}
	return out
}

// compact is a count in thousands or millions, as in 68.24K: with up to
// digits after the point, or where digits is 0 with one only before ten.
func compact(n, digits int) string {
	v, unit := float64(n), ""
	for _, u := range []string{"K", "M", "B"} {
		if v < 999.5 {
			break
		}
		v, unit = v/1000, u
	}
	if digits == 0 && v < 10 {
		digits = 1
	}
	s := strconv.FormatFloat(v, 'f', digits, 64)
	if strings.Contains(s, ".") {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	return s + unit
}

// firstOf is the first letter of a name.
func firstOf(name string) string {
	for _, r := range name {
		return string(r)
	}
	return ""
}

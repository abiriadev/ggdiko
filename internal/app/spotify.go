package app

import (
	"context"
	"image/color"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/platform"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// spotifyHeight is how tall Discord shows Spotify's player of one song, and
// spotifyWidth how wide.
const spotifyWidth, spotifyHeight = 400, 80

// isSpotify reports whether an embed is the preview of something there.
func isSpotify(e backend.Embed) bool {
	return e.Provider == "Spotify" && e.Title != "" && e.Thumbnail.URL != "" && webLink(e.URL)
}

// spotifyCard stands where Discord has Spotify's own player, which is a web
// page: what is played, in the colors of its picture, and a button that
// opens it there.
func spotifyCard(e backend.Embed) ggui.Widget {
	white := rgb(0xffffff)
	open := func(ggui.UI) { _ = platform.OpenURL(e.URL) }
	words := widget.Column(
		widget.Text(e.Title).Size(14).LineHeight(20.0/14).Weight(ggui.WeightBold).Color(white).NoWrap().Ellipsis(),
		widget.Text(e.Provider).Size(12).LineHeight(16.0/12).Color(color.NRGBA{0xff, 0xff, 0xff, 0xb3}).NoWrap(),
	).Stretch()
	play := ui.Tooltip(ui.ButtonWith(widget.Box(widget.Center(lucide.Play.Icon().Size(14).Color(rgb(0x000000)))).
		Size(30, 30).Radius(15).Fill(white), open).Variant(bareRow).Pad(0).Radius(15).Name("Play on Spotify"), "Play on Spotify")
	face := widget.Padding(widget.Row(
		pictureWith(e.Thumbnail, e.Title, 64, 64, false, 8, open),
		widget.Expanded(words), play,
	).Gap(16).Align(widget.AlignCenter), 8)
	return widget.Align(tinted(widget.Box(face).Width(spotifyWidth).Height(spotifyHeight).Radius(12).Clip(), e.Thumbnail.URL)).Left()
}

// tinted fills a box with the color of a picture, dark enough for white
// words on it.
func tinted(box *widget.BoxWidget, url string) ggui.Widget {
	deep := func(c color.RGBA) color.Color { return blend(c, color.RGBA{0, 0, 0, 0xff}, .6) }
	if c, ok := pictureInks.Load(url); ok {
		return box.Fill(deep(c.(color.RGBA)))
	}
	ink := ggui.State(screenFill)
	ggui.RunAction(func(u ggui.UI) {
		u.Async(url, func(ctx context.Context, url string) (color.RGBA, error) {
			img, err := loadImage(ctx, url)
			if err != nil {
				return color.RGBA{}, err
			}
			return dominant(img), nil
		}, func(u ggui.UI, c color.RGBA, err error) {
			if err == nil {
				pictureInks.Store(url, c)
				u.Set(ink, c)
			}
		})
	})
	return box.BindFill(ggui.Map(ink, deep))
}

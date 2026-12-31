package app

import (
	"context"
	"fmt"
	"image/color"
	"slices"
	"strings"
	"time"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/platform"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/icons"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/emoji"
	"github.com/abiriadev/ggdiko/internal/markup"
)

const (
	// mediaMaxWidth and mediaMaxHeight bound a picture shown in a message.
	mediaMaxWidth  = 550
	mediaMaxHeight = 350
	// thumbnailSize bounds the small picture at an embed's corner.
	thumbnailSize = 80
)

// messageExtras are the widgets under a message's text: its attachments,
// its embeds and what else is part of it.
func messageExtras(m *Model, msg backend.Message) []ggui.Widget {
	var out []ggui.Widget
	if len(msg.Attachments) > 0 {
		out = append(out, attachmentsView(m, msg, msg.Attachments))
	}
	for _, st := range msg.Stickers {
		out = append(out, widget.Align(stickerView(st, stickerSize)).Left())
	}
	for _, e := range msg.Embeds {
		if m != nil && !m.shape.opts.Embeds {
			break
		}
		out = append(out, embedView(m, msg, e))
	}
	if msg.Poll.Asked() {
		out = append(out, pollView(m, msg))
	}
	if len(msg.Components) > 0 {
		out = append(out, componentsView(m, msg))
	}
	if msg.Waiting {
		out = append(out, ui.Caption(msg.Author.Name+" is thinking..."))
	}
	if msg.Private {
		out = append(out, privateLine(m, msg))
	}
	return out
}

// messageFoot is what is under all a message says: what was thought of it,
// and the thread started from it.
func messageFoot(m *Model, msg backend.Message) []ggui.Widget {
	var out []ggui.Widget
	if len(msg.Reactions) > 0 && (m == nil || m.shape.opts.Reactions) {
		out = append(out, reactionsView(m, msg))
	}
	if msg.Thread.ID.Valid() {
		out = append(out, widget.Padding(threadChip(m, msg.Thread), 8, 0, 0, 0))
	}
	return out
}

// attachmentsView shows the files of a message: its pictures and videos
// together, as Discord does, and the others under them.
func attachmentsView(m *Model, msg backend.Message, files []backend.Attachment) ggui.Widget {
	var seen, rest []backend.Attachment
	for _, a := range files {
		if a.Picture.URL != "" && (m == nil || m.shape.opts.Uploaded) {
			seen = append(seen, a)
		} else {
			rest = append(rest, a)
		}
	}
	var parts []ggui.Widget
	switch {
	case len(seen) == 1:
		parts = append(parts, attachmentView(m, msg, seen[0]))
	case len(seen) > 1:
		cells := make([]cell, len(seen))
		for i, a := range seen {
			cells[i] = func(w, h float64) ggui.Widget { return coveredView(m, a, w, h, attachedPicture(m, msg, a, w, h, true)) }
		}
		parts = append(parts, mosaic(cells, mediaMaxWidth))
	}
	for i, a := range rest {
		// The first of the files stands 8 under what is over it.
		room := 0.0
		if i == 0 {
			room = 8
			if len(seen) > 0 {
				room -= mosaicGap
			}
		}
		parts = append(parts, widget.Padding(attachmentView(m, msg, a), room, 0, 0, 0))
	}
	return widget.Column(parts...).Gap(mosaicGap).Stretch()
}

// mosaicGap is the room between the pictures of a message.
const mosaicGap = 4

// cell draws one picture of a mosaic, w by h or in that shape.
type cell func(w, h float64) ggui.Widget

// mosaic lays pictures out side by side as Discord does: three to a row,
// and what is left over in a row of its own above, larger.
func mosaic(cells []cell, width float64) ggui.Widget {
	part := func(n float64) float64 { return (width - (n-1)*mosaicGap) / n }
	row := func(cells []cell, h float64) ggui.Widget {
		items := make([]ggui.Widget, len(cells))
		for i, c := range cells {
			items[i] = widget.Expanded(c(part(float64(len(cells))), h))
		}
		return widget.AspectRatio(width/h, widget.Row(items...).Gap(mosaicGap).Stretch())
	}
	var rows []ggui.Widget
	switch n := len(cells); {
	case n == 3:
		// One large, and two beside it.
		h := width * 350 / 550
		third := part(3)
		rows = append(rows, widget.AspectRatio(width/h, widget.Row(
			widget.Flex(cells[0](width-third-mosaicGap, h), 2),
			widget.Expanded(widget.Column(
				widget.Expanded(cells[1](third, (h-mosaicGap)/2)),
				widget.Expanded(cells[2](third, (h-mosaicGap)/2)),
			).Gap(mosaicGap).Stretch()),
		).Gap(mosaicGap).Stretch()))
	case n == 4:
		h := (width*350/550 - mosaicGap) / 2
		rows = append(rows, row(cells[:2], h), row(cells[2:], h))
	default:
		first := n % 3
		switch first {
		case 1:
			rows = append(rows, row(cells[:1], width*280/550))
		case 2:
			rows = append(rows, row(cells[:2], part(2)))
		}
		for at := first; at < n; at += 3 {
			rows = append(rows, row(cells[at:at+3], part(3)))
		}
	}
	return widget.Align(widget.Box(widget.Column(rows...).Gap(mosaicGap).Stretch()).MaxWidth(width).Radius(8).Clip()).Left()
}

// fitWithin scales a size down to fit a box, keeping its shape. A size
// that is not known takes the box's.
func fitWithin(w, h int, maxW, maxH float64) (float64, float64) {
	if w <= 0 || h <= 0 {
		return maxW, maxH
	}
	scale := min(1, maxW/float64(w), maxH/float64(h))
	return max(1, float64(w)*scale), max(1, float64(h)*scale)
}

// pictureView shows a remote picture no larger than the box, and opens
// link in the browser on a tap.
func pictureView(p backend.Picture, name, link string, maxW, maxH float64, video bool) ggui.Widget {
	w, h := fitWithin(p.Width, p.Height, maxW, maxH)
	return pictureWith(p, name, w, h, video, 8, func(ggui.UI) { _ = platform.OpenURL(link) })
}

// pictureWith is a picture w by h, less in a narrower place, with its
// corners rounded by radius, and tap for what a tap on it does. One of
// another shape is cut to it.
func pictureWith(p backend.Picture, name string, w, h float64, video bool, radius float64, tap ggui.Action) ggui.Widget {
	load := func(url string) *widget.AsyncImageWidget {
		if p.Width > 0 && p.Height > 0 {
			// Ask for twice the points, for a dense screen, but not for more
			// than the picture has.
			// It covers its place: the proxy is asked for a whole picture as
			// large as that takes.
			scale := min(1, max(w*2/float64(p.Width), h*2/float64(p.Height)))
			url = backend.Resized(url, int(float64(p.Width)*scale), int(float64(p.Height)*scale))
		}
		return widget.AsyncImage(url).Loader(loadImage).Fit(ggui.FitCover).Alt(name)
	}
	placeholder := widget.EmptyBox().Fill(theme.Muted)
	failed := widget.Box(widget.Center(widget.Column(
		lucide.ImageOff.Icon().Size(20).Color(subtleColor),
		ui.Caption(name),
	).Gap(4).Align(widget.AlignCenter))).Fill(theme.Muted)
	var view ggui.Widget = load(p.URL).Placeholder(placeholder).Fallback(failed)
	if video {
		play := widget.Box(widget.Center(lucide.Play.Icon().Size(24).Color(color.White))).
			Size(48, 48).Radius(24).Fill(color.NRGBA{A: 0x99})
		view = widget.Stack(view).Over(widget.Center(play))
	}
	if p.Moving != "" {
		// The still one is there long before, and is all there is when the
		// other cannot be had.
		waiting := load(p.URL).Placeholder(widget.EmptyBox().Fill(theme.Muted))
		still, moving := view, load(p.Moving).Placeholder(waiting).Fallback(view)
		view = moving
		if !moves().GIFs {
			// It plays under the pointer, as Discord has one that is not
			// to play by itself.
			view = touched(func(over bool) ggui.Widget {
				if over {
					return moving
				}
				return still
			})
		}
	}
	if p.Moving != "" {
		view = widget.Stack(view).Over(widget.Align(widget.Padding(gifTag(), 6)).Left().Top())
	}
	clipped := widget.Box(widget.AspectRatio(w/h, view)).MaxWidth(w).Radius(radius).Clip()
	return widget.Pointer(clipped).Cursor(ggui.CursorShapePointer).OnTap(tap)
}

// gifTag says over a picture that it moves.
func gifTag() ggui.Widget {
	return widget.Box(widget.Center(widget.Text("GIF").Size(14).LineHeight(1).Weight(ggui.WeightBold).Color(color.White).NoWrap())).
		Size(29, 22).Radius(4).Fill(gifFill)
}

// gifFill is what the sign lies on.
var gifFill = rgb(0x1e1f22)

// attachedPicture is the picture of a file, or the first frame of a video,
// w by h: in a mosaic, where it is cut to that and has no corners of its
// own.
func attachedPicture(m *Model, msg backend.Message, a backend.Attachment, w, h float64, inMosaic bool) ggui.Widget {
	radius := 8.0
	if inMosaic {
		radius = 0
	}
	if a.Video || m == nil {
		return pictureWith(a.Picture, a.Name, w, h, a.Video, radius, func(ggui.UI) { _ = platform.OpenURL(a.URL) })
	}
	return mediaWith(m, msg, a.Picture, a.Name, a.URL, w, h, radius)
}

// attachmentView shows a file: a picture or a video's first frame where
// there is one, a card naming it otherwise.
func attachmentView(m *Model, msg backend.Message, a backend.Attachment) ggui.Widget {
	if a.Picture.URL != "" && (m == nil || m.shape.opts.Uploaded) {
		w, h := fitWithin(a.Picture.Width, a.Picture.Height, mediaMaxWidth, mediaMaxHeight)
		// Discord leaves a little under a picture by itself.
		return widget.Padding(widget.Align(coveredView(m, a, w, h, attachedPicture(m, msg, a, w, h, false))).Left(), 0, 0, 3, 0)
	}
	// Pictures sent as files may not be wanted: the file is named.
	card := fileCard(a)
	switch {
	case showsText(a):
		card = textCard(a)
	case isAudio(a):
		card = audioCard(a)
	}
	return widget.Align(coveredView(m, a, fileCardWidth, fileCardHeight, card)).Left()
}

// coveredView is the view of a file, w by h, covered until it is asked for
// if it is a spoiler: a picture is blurred, as Discord has it.
func coveredView(m *Model, a backend.Attachment, w, h float64, view ggui.Widget) ggui.Widget {
	if !a.Spoiler {
		return view
	}
	revealed := ggui.State(m != nil && m.shape.OpenSpoilers)
	word := widget.Box(widget.Text("SPOILER").Size(15).LineHeight(1).Weight(ggui.WeightSemibold).Color(rgb(0xe4e4e6)).NoWrap()).
		Pad(8, 12).Radius(20).Fill(color.NRGBA{A: 0x99})
	return ggui.View(revealed, func(shown bool) ggui.Widget {
		if shown {
			return view
		}
		var under ggui.Widget = widget.EmptyBox().Fill(spoilerColor)
		if a.Picture.URL != "" {
			under = widget.Box(widget.Blur(widget.AsyncImage(backend.Resized(a.Picture.URL, 64, 64*max(a.Picture.Height, 1)/max(a.Picture.Width, 1))).
				Loader(loadImage).Size(w, h).Fit(ggui.FitCover).Placeholder(widget.EmptyBox().Size(w, h).Fill(spoilerColor)), 22)).Clip()
		}
		cover := widget.Box(widget.AspectRatio(w/h, widget.Stack(under).Expand().Over(widget.Center(word)))).MaxWidth(w).Radius(8).Clip()
		return ui.ButtonWith(cover, ggui.SetTo(revealed, true)).Ghost().Pad(0).Radius(8).Name("Show spoiler")
	})
}

const (
	// fileCardWidth and fileCardHeight are the size of the card of a file.
	fileCardWidth  = 432
	fileCardHeight = 74
)

// fileCard names a file that is not shown: its name, which opens it in
// the browser, and its size.
func fileCard(a backend.Attachment) ggui.Widget {
	url := a.URL
	name := widget.RichText(
		widget.Span(a.Name).Color(linkColor).OnTap(func() { _ = platform.OpenURL(url) }),
	).Size(16).LineHeight(1.25).NoWrap().Ellipsis()
	size := widget.Text(byteSize(a.Size)).Size(12).LineHeight(16.0 / 12).Color(theme.MutedFg).NoWrap()
	return widget.Box(widget.Row(
		widget.Box(widget.Center(fileIcon(a).Size(34).Color(subtleColor))).Size(30, 40),
		widget.Expanded(widget.Column(name, size)),
	).Gap(8).Align(widget.AlignCenter)).Pad(16).Radius(8).MaxWidth(fileCardWidth).Height(fileCardHeight).
		Fill(theme.Card).Border(1, cardLine)
}

func fileIcon(a backend.Attachment) *icons.Widget {
	kind, _, _ := strings.Cut(a.ContentType, "/")
	switch {
	case kind == "video":
		return lucide.Film.Icon()
	case kind == "audio":
		return lucide.FileMusic.Icon()
	case kind == "text":
		return lucide.FileText.Icon()
	case strings.Contains(a.ContentType, "zip"), strings.Contains(a.ContentType, "compressed"), strings.Contains(a.ContentType, "tar"):
		return lucide.FileArchive.Icon()
	}
	return lucide.File.Icon()
}

// byteSize writes a file's size as people read it.
func byteSize(n int64) string {
	const unit = 1024
	switch {
	case n < unit:
		return fmt.Sprintf("%d bytes", n)
	case n < unit*unit:
		return fmt.Sprintf("%.2f KB", float64(n)/unit)
	case n < unit*unit*unit:
		return fmt.Sprintf("%.2f MB", float64(n)/(unit*unit))
	}
	return fmt.Sprintf("%.2f GB", float64(n)/(unit*unit*unit))
}

// embedView draws an embed: a card with an accent bar, or, for the
// preview of a bare picture or video, just the picture.
func embedView(m *Model, msg backend.Message, e backend.Embed) ggui.Widget {
	link := e.URL
	text := e.Provider != "" || e.Author != "" || e.Title != "" || e.Description != "" || e.Footer != "" || len(e.Fields) > 0
	if e.Image.Width == 0 || e.Image.Height == 0 {
		// Discord could not have it, and shows nothing of it.
		e.Image = backend.Picture{}
	}
	if !text {
		if e.Image.URL == "" || m != nil && !m.shape.opts.Linked {
			// A picture a link leads to is not shown: the link is there.
			return ggui.Empty()
		}
		w, h := fitWithin(e.Image.Width, e.Image.Height, embedPictureWidth, embedPictureHeight)
		if !e.Video {
			return widget.Align(mediaWith(m, msg, e.Image, "", e.Image.URL, w, h, 4)).Left()
		}
		return widget.Align(pictureWith(e.Image, "", w, h, true, 4, func(ggui.UI) { _ = platform.OpenURL(cmp(link, e.Image.URL)) })).Left()
	}

	b := &bodyBuilder{m: m, msg: msg, size: cardText}
	line := func(src string, style inlineStyle) ggui.Widget { return b.text(markup.ParseInline(src), style, false) }
	small := func(text string, ink color.Color) *widget.TextWidget {
		return widget.Text(text).Size(12).LineHeight(16.0 / 12).Color(ink)
	}
	leads := func(w ggui.Widget, url string) ggui.Widget {
		if url == "" {
			return w
		}
		return widget.Pointer(w).Cursor(ggui.CursorShapePointer).OnTap(func(ggui.UI) { _ = platform.OpenURL(url) })
	}
	icon := func(url string, size float64) ggui.Widget {
		return widget.Box(widget.AsyncImage(url).Loader(loadImage).Size(size, size).Fit(ggui.FitCover).
			Placeholder(widget.EmptyBox().Size(size, size))).Radius(size / 2).Clip()
	}
	var parts []ggui.Widget
	add := func(w ggui.Widget) { parts = append(parts, widget.Padding(w, 8, 0, 0, 0)) }
	if e.Provider != "" {
		ink := color.Color(theme.Fg)
		if e.ProviderURL != "" {
			ink = subtleColor
		}
		add(leads(small(e.Provider, ink), e.ProviderURL))
	}
	if e.Author != "" {
		name := widget.Text(e.Author).Size(cardText).LineHeight(22.0 / cardText).Weight(ggui.WeightSemibold).Color(strongColor)
		if e.AuthorIcon != "" {
			add(widget.Row(icon(e.AuthorIcon, 24), widget.Flexible(leads(name, e.AuthorURL))).Gap(8).Align(widget.AlignCenter))
		} else {
			add(leads(name, e.AuthorURL))
		}
	}
	if e.Title != "" {
		add(line(e.Title, inlineStyle{weight: ggui.WeightSemibold, size: 16, color: strongColor, link: link}))
	}
	if e.Description != "" {
		add(markupBlocks(b, e.Description))
	}
	if len(e.Fields) > 0 {
		add(embedFields(b, e))
	}
	body := ggui.Widget(widget.Column(parts...).Stretch())
	if e.Thumbnail.URL != "" && e.Image.URL == "" {
		w, h := fitWithin(e.Thumbnail.Width, e.Thumbnail.Height, thumbnailSize, thumbnailSize)
		body = widget.Row(
			widget.Expanded(body),
			widget.Padding(mediaWith(m, msg, e.Thumbnail, "", e.Thumbnail.URL, w, h, 4), 8, 0, 0, 0),
		).Gap(16).Align(widget.AlignStart)
	}
	content := []ggui.Widget{body}
	if e.Image.URL != "" {
		w, h := embedPictureSize(e)
		var pic ggui.Widget
		switch {
		case len(e.More) > 0:
			var cells []cell
			for _, p := range append([]backend.Picture{e.Image}, e.More...) {
				cells = append(cells, func(w, h float64) ggui.Widget { return mediaWith(m, msg, p, "", p.URL, w, h, 0) })
			}
			pic = mosaic(cells, w)
		case e.Video:
			pic = pictureWith(e.Image, "", w, h, true, 4, func(ggui.UI) { _ = platform.OpenURL(cmp(link, e.Image.URL)) })
		default:
			pic = mediaWith(m, msg, e.Image, "", e.Image.URL, w, h, 4)
		}
		if len(parts) > 0 {
			pic = widget.Padding(pic, 16, 0, 0, 0)
		} else {
			pic = widget.Padding(pic, 14, 0, 0, 0)
		}
		content = append(content, widget.Align(pic).Left())
	}
	if e.Footer != "" || !e.Time.IsZero() {
		text := e.Footer
		if !e.Time.IsZero() {
			if text != "" {
				text += " \u2022 "
			}
			text += m.stamp(e.Time)
		}
		foot := []ggui.Widget{}
		if e.FooterIcon != "" && e.Footer != "" {
			foot = append(foot, icon(e.FooterIcon, 20))
		}
		foot = append(foot, widget.Flexible(small(text, theme.Fg).Weight(ggui.WeightMedium)))
		content = append(content, widget.Padding(widget.Row(foot...).Gap(8).Align(widget.AlignCenter), 8, 0, 0, 0))
	}

	var accent color.Color = codeLine
	if e.Color != 0 {
		accent = rgb(e.Color)
	}
	card := widget.Box(widget.Padding(widget.Column(content...).Stretch(), 2, 16, 16, 12+embedBar-1)).
		Border(1, cardLine).Fill(theme.Card)
	bar := widget.Row(widget.EmptyBox().Width(embedBar).Fill(accent)).Stretch()
	return widget.Align(fitContent(widget.Box(widget.Stack(card).Over(bar)).Radius(4).Clip(), embedWidth(e))).Left()
}

// embedPictureFits is how large the picture of a card or the video whose
// preview it is may be, and whether the card is no wider than that.
func embedPictureFits(e backend.Embed) (w, h float64, bounds bool) {
	if e.VideoWidth > 0 && e.VideoHeight > 0 {
		// A video has its own shape, whatever that of its preview, and
		// more room if it is upright.
		most := float64(embedPictureHeight)
		if e.VideoHeight > e.VideoWidth {
			most = embedVideoHeight
		}
		w, h = fitWithin(e.VideoWidth, e.VideoHeight, embedPictureWidth, most)
		return w, h, true
	}
	if e.Image.URL == "" {
		return 0, 0, false
	}
	if len(e.More) > 0 {
		return embedPictureWidth, embedPictureHeight, true
	}
	w, h = fitWithin(e.Image.Width, e.Image.Height, embedPictureWidth, embedPictureHeight)
	return w, h, w > embedPictureSmall
}

// embedWidth is how wide a card gets: no wider than a picture that is
// large, and around a small one as if it were not there.
func embedWidth(e backend.Embed) float64 {
	if w, _, bounds := embedPictureFits(e); bounds {
		return w + embedMaxWidth - embedTextWidth - 1
	}
	return embedMaxWidth
}

// embedPictureSize is how large the picture is drawn: the card's edges
// take a point of its room.
func embedPictureSize(e backend.Embed) (w, h float64) {
	w, h, bounds := embedPictureFits(e)
	if bounds {
		return w - 1, (w - 1) * h / w
	}
	return w, h
}

const (
	// embedBar is how wide the colored line down an embed's edge is, and
	// embedMaxWidth how wide the whole gets, with embedTextWidth for what
	// it says.
	embedBar       = 4
	embedTextWidth = 488
	embedMaxWidth  = embedTextWidth + embedBar + 12 + 16 + 1
	// embedPictureWidth and embedPictureHeight bound its large picture.
	embedPictureWidth  = 400
	embedPictureHeight = 300
	// embedPictureSmall is how wide a picture is at most that does not
	// bound its card, and embedVideoHeight how tall an upright video gets.
	embedPictureSmall = 256
	embedVideoHeight  = 450
)

// embedFields lays the titled values of an embed out: those that may
// stand side by side up to three in a row, or two beside a small picture.
func embedFields(b *bodyBuilder, e backend.Embed) ggui.Widget {
	most := 3
	if e.Thumbnail.URL != "" && e.Image.URL == "" {
		most = 2
	}
	var rows [][]gridCell
	for at := 0; at < len(e.Fields); {
		n := 1
		for e.Fields[at].Inline && n < most && at+n < len(e.Fields) && e.Fields[at+n].Inline {
			n++
		}
		cells := make([]gridCell, n)
		for i, f := range e.Fields[at : at+n] {
			cells[i] = gridCell{
				span: gridColumns / n,
				body: widget.Column(
					b.text(markup.ParseInline(f.Name), inlineStyle{weight: ggui.WeightSemibold, color: strongColor}, false),
					markupBlocks(b, f.Value),
				).Gap(2).Stretch(),
				words: b.longWords(f.Value),
			}
		}
		rows = append(rows, cells)
		at += n
	}
	return cssGrid(rows, 8)
}

// longWords are the longest words of text, one under the other.
func (b *bodyBuilder) longWords(text string) ggui.Widget {
	list := strings.FieldsFunc(text, func(r rune) bool { return r <= ' ' || r >= 0x2e80 && r < 0x1f000 })
	slices.SortStableFunc(list, func(a, b string) int { return len(b) - len(a) })
	var out []ggui.Widget
	for _, word := range list[:min(3, len(list))] {
		out = append(out, b.text(markup.ParseInline(word), inlineStyle{}, false))
	}
	return widget.Column(out...)
}

// cmp is a, or b when a is empty.
func cmp(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// quickReactions are the emoji offered without a picker.
var quickReactions = []string{"\U0001F44D", "\u2764\uFE0F", "\U0001F602", "\U0001F389", "\U0001F62E", "\U0001F622", "\U0001F64F", "\U0001F440"}

// emojiGlyph draws a reaction's emoji at about size points.
func emojiGlyph(e backend.Emoji, size float64) ggui.Widget {
	if !e.ID.Valid() {
		return widget.Text(e.Name).Size(size).NoWrap()
	}
	name := ":" + e.Name + ":"
	return widget.AsyncImage(emojiURL(e.ID, e.Animated)).Loader(loadImage).
		Size(size+2, size+2).Fit(ggui.FitContain).Alt(name).
		Placeholder(widget.EmptyBox().Size(size+2, size+2)).
		Fallback(widget.Text(name).Size(12).Color(theme.MutedFg).NoWrap())
}

// emojiName is how a reaction's emoji is said.
func emojiName(e backend.Emoji) string {
	if e.ID.Valid() {
		return ":" + e.Name + ":"
	}
	return e.Name
}

// reactionsView is the row of a message's reactions: each a chip with
// its count, lit when the account is among them, that a tap toggles.
func reactionsView(m *Model, msg backend.Message) ggui.Widget {
	chips := make([]ggui.Widget, len(msg.Reactions))
	for i, r := range msg.Reactions {
		emoji := r.Emoji
		var fill, border, ink color.Color = pollTile, color.Transparent, subtleColor
		if r.Me {
			fill, border, ink = mentionFill, blurple, reactedColor
		}
		chip := widget.Box(widget.Row(
			reactionPicture(emoji),
			widget.Text(fmt.Sprint(r.Count)).Size(16).LineHeight(1).Weight(ggui.WeightSemibold).Color(ink).NoWrap(),
		).Gap(6).Align(widget.AlignCenter)).Pad(0, 6).Height(reactionHeight).Radius(8).Fill(fill).Border(1, border)
		at := i
		chips[i] = ui.ContextMenuFunc(ui.Tooltip(ui.ButtonWith(chip, func(u ggui.UI) { m.ToggleReaction(u, msg, emoji) }).
			Ghost().Pad(0).Radius(8).Name(fmt.Sprintf("%s %d", emojiName(emoji), r.Count)), reactionWords(emoji, r.Count)),
			func() []ui.MenuEntry {
				return []ui.MenuEntry{ui.MenuItem("View Reactions", func(ggui.UI) {
					m.port.Post(func(u ggui.UI) { m.reactionsDialog(u, msg, at) })
				}).Leading(lucide.FaceSlightlySmilingPlus.Icon().Size(16))}
			})
	}
	if m != nil && !msg.Private {
		more := pickerButton(m, lucide.FaceSlightlySmilingPlus.Icon().Size(18), "Add another reaction", nil, tabEmoji, picks{emoji: func(u ggui.UI, e backend.Emoji) {
			m.ToggleReaction(u, msg, e)
		}}).Side(widget.PopupRight)
		more.Trigger().Variant(moreReactions).Size(moreReactionsSize)
		chips = append(chips, ui.Tooltip(more, "Add Reaction"))
	}
	return widget.Padding(widget.Wrap(chips...).Gap(4).RunGap(4), 2, 0, 2, 0)
}

// reactionHeight is how tall a reaction under a message is.
const reactionHeight = 30

// moreReactions and moreReactionsSize are how the button after the
// reactions looks, which adds one.
var (
	moreReactions = ui.NewVariant("more-reactions", func(t *theme.Theme) ui.ButtonStyle {
		return ui.ButtonStyle{Fill: pollTile, Hover: hoveredFill.In(t), Label: subtleColor, HoverLabel: strongColor}
	})
	moreReactionsSize = ui.NewVariant("more-reactions", func(*theme.Theme) ui.ButtonSize {
		return ui.ButtonSize{Height: reactionHeight, Pad: ggui.Insets(0, 8), Radius: 8, IconSize: 18}
	})
)

// reactionPicture is a reaction's emoji in its pill.
func reactionPicture(e backend.Emoji) ggui.Widget { return pictureOf(e, 20) }

// pictureOf is an emoji of either kind drawn size points a side.
func pictureOf(e backend.Emoji, size float64) ggui.Widget {
	if !e.ID.Valid() {
		return glyphPicture(e.Name, size)
	}
	name := ":" + e.Name + ":"
	return widget.AsyncImage(emojiURL(e.ID, e.Animated)).Loader(loadImage).
		Size(size, size).Fit(ggui.FitContain).Alt(name).
		Placeholder(widget.EmptyBox().Size(size, size)).
		Fallback(widget.Text(name).Size(12).Color(theme.MutedFg).NoWrap())
}

// reactionWords is what is said of a reaction under the pointer.
func reactionWords(e backend.Emoji, count int) string {
	name := ":" + e.Name + ":"
	if !e.ID.Valid() {
		name = ":" + strings.ReplaceAll(emoji.Name(e.Name), " ", "_") + ":"
	}
	return name + "\n" + countOf(count, "reaction")
}

// reactionsDialog lists who reacted to a message: its reactions on the
// left, and on the right those who gave the chosen one.
func (m *Model) reactionsDialog(u ggui.UI, msg backend.Message, at int) {
	s := m.session
	if s == nil || len(msg.Reactions) == 0 {
		return
	}
	type state struct {
		loading bool
		err     string
		users   []backend.User
	}
	chosen := ggui.State(min(max(at, 0), len(msg.Reactions)-1))
	tabs := make([]ggui.Widget, len(msg.Reactions))
	for i, r := range msg.Reactions {
		tabs[i] = ui.ButtonWith(widget.Row(
			emojiGlyph(r.Emoji, 18),
			widget.Text(fmt.Sprint(r.Count)).Size(14).Weight(ggui.WeightMedium).NoWrap(),
		).Gap(8).Align(widget.AlignCenter), ggui.SetTo(chosen, i)).Ghost().Start().Radius(8).
			BindSelected(ggui.Equal(chosen, i)).Name("Reactions " + emojiName(r.Emoji))
	}
	who := ggui.View(chosen, func(i int) ggui.Widget {
		return ggui.Component(func(ggui.Build) ggui.Widget {
			got := ggui.State(state{loading: true}).WithEqual(func(a, b state) bool { return false })
			ggui.RunAction(func(u ggui.UI) {
				u.Async(msg.Reactions[i].Emoji, func(ctx context.Context, e backend.Emoji) ([]backend.User, error) {
					ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
					defer cancel()
					return s.Reactors(ctx, msg.ChannelID, msg.ID, e)
				}, func(u ggui.UI, users []backend.User, err error) {
					next := state{users: users}
					if err != nil {
						next.err = "Could not load who reacted: " + err.Error()
					}
					u.Set(got, next)
				})
			})
			return ggui.View(got, func(st state) ggui.Widget {
				switch {
				case st.loading:
					return widget.Row(ui.Spinner().Size(14).Name("Loading reactions"), ui.Caption("Loading...")).Gap(8)
				case st.err != "":
					return widget.Text(st.err).Size(13).Color(theme.Destructive)
				}
				rows := make([]ggui.Widget, len(st.users))
				for i, who := range st.users {
					rows[i] = widget.Row(
						picture(who.AvatarURL, who.Name, 32, 16),
						widget.Column(
							widget.Text(who.Name).Size(16).Weight(ggui.WeightMedium).NoWrap().Ellipsis(),
							widget.Text(who.Username).Size(12).Color(theme.MutedFg).NoWrap().Ellipsis(),
						).Gap(0),
					).Gap(10).Align(widget.AlignCenter)
				}
				return widget.Scroll(widget.Column(rows...).Gap(12).Stretch())
			})
		})
	})
	u.Present(ui.Dialog("Reactions", widget.Box(widget.Row(
		widget.Box(widget.Scroll(widget.Column(tabs...).Gap(4).Stretch())).Width(96),
		ui.Divider().Vertical(),
		widget.Expanded(who),
	).Gap(16).Stretch()).Height(320)).Name("Reactions").Width(480))
}

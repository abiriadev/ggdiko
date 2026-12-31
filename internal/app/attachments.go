package app

import (
	"context"
	"fmt"
	"image/color"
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
	"github.com/abiriadev/ggdiko/internal/markup"
)

const (
	// mediaMaxWidth and mediaMaxHeight bound a picture shown in a message.
	mediaMaxWidth  = 550
	mediaMaxHeight = 350
	// embedWidth is how wide an embed's card is.
	embedWidth = 432
	// thumbnailSize bounds the small picture at an embed's corner.
	thumbnailSize = 80
)

// messageExtras are the widgets under a message's text: its attachments
// and its embeds.
func messageExtras(m *Model, msg backend.Message) []ggui.Widget {
	var out []ggui.Widget
	for _, a := range msg.Attachments {
		out = append(out, attachmentView(m, msg, a))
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
	if len(msg.Reactions) > 0 && (m == nil || m.shape.opts.Reactions) {
		out = append(out, reactionsView(m, msg))
	}
	if msg.Thread.ID.Valid() {
		out = append(out, threadChip(m, msg.Thread))
	}
	return out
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
	return pictureWith(p, name, maxW, maxH, video, func(ggui.UI) { _ = platform.OpenURL(link) })
}

// pictureWith is pictureView with what a tap on the picture does.
func pictureWith(p backend.Picture, name string, maxW, maxH float64, video bool, tap ggui.Action) ggui.Widget {
	w, h := fitWithin(p.Width, p.Height, maxW, maxH)
	load := func(url string) *widget.AsyncImageWidget {
		if p.Width > 0 && p.Height > 0 {
			// Ask for twice the points, for a dense screen, but not for more
			// than the picture has.
			url = backend.Resized(url, min(int(w*2), p.Width), min(int(h*2), p.Height))
		}
		return widget.AsyncImage(url).Loader(loadImage).Size(w, h).Fit(ggui.FitCover).Alt(name)
	}
	placeholder := widget.EmptyBox().Size(w, h).Fill(theme.Muted)
	failed := widget.Box(widget.Center(widget.Column(
		lucide.ImageOff.Icon().Size(20).Color(subtleColor),
		ui.Caption(name),
	).Gap(4).Align(widget.AlignCenter))).Size(w, h).Fill(theme.Muted)
	var view ggui.Widget = load(p.URL).Placeholder(placeholder).Fallback(failed)
	if video {
		play := widget.Box(widget.Center(lucide.Play.Icon().Size(24).Color(color.White))).
			Size(48, 48).Radius(24).Fill(color.RGBA{0, 0, 0, 0xa0})
		view = widget.Stack(view).Over(widget.Center(play))
	}
	if p.Moving != "" {
		// The still one is there long before, and is all there is when the
		// other cannot be had.
		waiting := load(p.URL).Placeholder(widget.EmptyBox().Size(w, h).Fill(theme.Muted))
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
	clipped := widget.Box(view).Size(w, h).Radius(8).Clip()
	return widget.Pointer(clipped).Cursor(ggui.CursorShapePointer).OnTap(tap)
}

// attachmentView shows a file: a picture or a video's first frame where
// there is one, a card naming it otherwise.
func attachmentView(m *Model, msg backend.Message, a backend.Attachment) ggui.Widget {
	var view ggui.Widget
	if m != nil && !m.shape.opts.Uploaded {
		// Pictures sent as files are not shown: the file is named.
		view = fileCard(a)
	} else if a.Picture.URL != "" && !a.Video && m != nil {
		view = mediaView(m, msg, a.Picture, a.Name, a.URL, mediaMaxWidth, mediaMaxHeight)
	} else if a.Picture.URL != "" {
		view = pictureView(a.Picture, a.Name, a.URL, mediaMaxWidth, mediaMaxHeight, a.Video)
	} else {
		view = fileCard(a)
	}
	if !a.Spoiler {
		return widget.Align(view).Left()
	}
	// A spoiler is covered until it is asked for.
	revealed := ggui.State(m != nil && m.shape.OpenSpoilers)
	w, h := fitWithin(a.Picture.Width, a.Picture.Height, mediaMaxWidth, mediaMaxHeight)
	if a.Picture.URL == "" {
		w, h = mediaMaxWidth, 64
	}
	cover := ui.ButtonWith(
		widget.Box(widget.Center(ui.Badge("SPOILER"))).Size(w, h).Radius(8).Fill(spoilerColor),
		ggui.SetTo(revealed, true),
	).Ghost().Pad(0).Radius(8).Name("Show spoiler")
	return widget.Align(ggui.View(revealed, func(shown bool) ggui.Widget {
		if shown {
			return view
		}
		return cover
	})).Left()
}

// fileCard names a file that is not shown: its name, which opens it in
// the browser, and its size.
func fileCard(a backend.Attachment) ggui.Widget {
	url := a.URL
	name := widget.RichText(
		widget.Span(a.Name).Color(linkColor).OnTap(func() { _ = platform.OpenURL(url) }),
	).NoWrap().Ellipsis()
	return widget.Box(widget.Row(
		fileIcon(a).Size(28).Color(theme.MutedFg),
		widget.Expanded(widget.Column(name, ui.Caption(byteSize(a.Size))).Gap(2)),
	).Gap(12).Align(widget.AlignCenter)).Pad(12).Radius(8).Width(mediaMaxWidth).
		Fill(theme.Card).Border(1, theme.Border)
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
		return fmt.Sprintf("%.1f KB", float64(n)/unit)
	case n < unit*unit*unit:
		return fmt.Sprintf("%.1f MB", float64(n)/(unit*unit))
	}
	return fmt.Sprintf("%.1f GB", float64(n)/(unit*unit*unit))
}

// embedView draws an embed: a card with an accent bar, or, for the
// preview of a bare picture or video, just the picture.
func embedView(m *Model, msg backend.Message, e backend.Embed) ggui.Widget {
	link := e.URL
	text := e.Provider != "" || e.Author != "" || e.Title != "" || e.Description != "" || e.Footer != "" || len(e.Fields) > 0
	if !text {
		if e.Image.URL == "" || m != nil && !m.shape.opts.Linked {
			// A picture a link leads to is not shown: the link is there.
			return ggui.Empty()
		}
		if !e.Video {
			return widget.Align(mediaView(m, msg, e.Image, "", e.Image.URL, mediaMaxWidth, mediaMaxHeight)).Left()
		}
		return widget.Align(pictureView(e.Image, "", cmp(link, e.Image.URL), mediaMaxWidth, mediaMaxHeight, e.Video)).Left()
	}

	b := &bodyBuilder{m: m, msg: msg}
	formatted := func(src string) ggui.Widget {
		blocks := markupBlocks(b, src)
		if len(blocks) == 1 {
			return blocks[0]
		}
		return widget.Column(blocks...).Gap(4).Stretch()
	}
	var parts []ggui.Widget
	if e.Provider != "" {
		parts = append(parts, ui.Caption(e.Provider))
	}
	if e.Author != "" {
		parts = append(parts, widget.Text(e.Author).Size(13).Weight(ggui.WeightSemibold))
	}
	if e.Title != "" {
		parts = append(parts, b.text(markup.ParseInline(e.Title), inlineStyle{bold: true, link: link}, false))
	}
	if e.Description != "" {
		parts = append(parts, formatted(e.Description))
	}
	for _, f := range e.Fields {
		parts = append(parts, widget.Column(
			b.text(markup.ParseInline(f.Name), inlineStyle{bold: true, size: 13}, false),
			formatted(f.Value),
		).Gap(2).Stretch())
	}
	body := ggui.Widget(widget.Column(parts...).Gap(6).Stretch())
	if e.Thumbnail.URL != "" && e.Image.URL == "" {
		body = widget.Row(
			widget.Expanded(body),
			mediaView(m, msg, e.Thumbnail, "", e.Thumbnail.URL, thumbnailSize, thumbnailSize),
		).Gap(12).Align(widget.AlignStart)
	}
	content := []ggui.Widget{body}
	if e.Image.URL != "" {
		var pic ggui.Widget
		if e.Video {
			pic = pictureView(e.Image, "", cmp(link, e.Image.URL), embedWidth-4-2*12, mediaMaxHeight, e.Video)
		} else {
			pic = mediaView(m, msg, e.Image, "", e.Image.URL, embedWidth-4-2*12, mediaMaxHeight)
		}
		content = append(content, widget.Align(pic).Left())
	}
	if e.Footer != "" {
		content = append(content, ui.Caption(e.Footer))
	}

	var accent color.Color = theme.Border
	if e.Color != 0 {
		accent = color.RGBA{uint8(e.Color >> 16), uint8(e.Color >> 8), uint8(e.Color), 0xff}
	}
	card := widget.Box(widget.Row(
		widget.EmptyBox().Width(4).Fill(accent),
		widget.Expanded(widget.Padding(widget.Column(content...).Gap(8).Stretch(), 10, 12)),
	).Stretch()).Width(embedWidth).Radius(6).Clip().Fill(theme.Card)
	return widget.Align(card).Left()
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
		fill, border, ink := color.Color(theme.Secondary), color.Color(theme.Secondary), color.Color(subtleColor)
		if r.Me {
			fill, border, ink = mentionFill, blurple, reactedColor
		}
		chip := widget.Box(widget.Row(
			emojiGlyph(emoji, 14),
			widget.Text(fmt.Sprint(r.Count)).Size(13).Weight(ggui.WeightMedium).Color(ink).NoWrap(),
		).Gap(6).Align(widget.AlignCenter)).Pad(3, 8).Radius(8).Fill(fill).Border(1, border)
		at := i
		chips[i] = ui.ContextMenuFunc(ui.Tooltip(ui.ButtonWith(chip, func(u ggui.UI) { m.ToggleReaction(u, msg, emoji) }).
			Ghost().Pad(0).Radius(8).Name(fmt.Sprintf("%s %d", emojiName(emoji), r.Count)), ":"+emojiName(emoji)+":"),
			func() []ui.MenuEntry {
				return []ui.MenuEntry{ui.MenuItem("View Reactions", func(ggui.UI) {
					m.port.Post(func(u ggui.UI) { m.reactionsDialog(u, msg, at) })
				}).Leading(lucide.FaceSlightlySmilingPlus.Icon().Size(16))}
			})
	}
	return widget.Wrap(chips...).Gap(4).RunGap(4)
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

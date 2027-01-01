package app

import (
	"path"
	"strings"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/platform"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// showsText reports whether a file is one that Discord shows the text of.
func showsText(a backend.Attachment) bool {
	if a.Picture.URL != "" {
		return false
	}
	if strings.HasPrefix(a.ContentType, "text/") || strings.HasPrefix(a.ContentType, "application/json") {
		return true
	}
	_, known := codeLanguage(strings.TrimPrefix(path.Ext(a.Name), "."))
	return known
}

func isAudio(a backend.Attachment) bool { return strings.HasPrefix(a.ContentType, "audio/") }

// audioCard is the card of a sound: its name and size over the bar that it
// is played with.
func audioCard(m *Model, a backend.Attachment) ggui.Widget {
	url := a.URL
	name := widget.RichText(widget.Span(a.Name).Color(linkColor).OnTap(func() { _ = platform.OpenURL(url) })).
		Size(16).LineHeight(1.25).NoWrap().Ellipsis()
	head := widget.Row(
		widget.Box(widget.Center(lucide.FileMusic.Icon().Size(28).Color(subtleColor))).Size(24, 40),
		widget.Expanded(widget.Column(name,
			widget.Text(byteSize(a.Size)).Size(12).LineHeight(16.0/12).Color(theme.MutedFg).NoWrap(),
		)),
	).Gap(8).Align(widget.AlignCenter)
	return widget.Box(widget.Column(head, soundBar(m.soundOf(a))).Gap(4).Stretch()).Pad(16).Radius(8).MaxWidth(fileCardWidth).
		Fill(theme.Card).Border(1, cardLine)
}

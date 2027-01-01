package app

import (
	"image/color"
	"slices"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/platform"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// webHelp tells of channels whose messages show on web pages.
const webHelp = "https://support.discord.com/hc/en-us/articles/44302319454359"

// The ground of the word on that, and the line around it.
var (
	webFill = color.NRGBA{0x00, 0x74, 0xe3, 0x14}
	webLine = color.NRGBA{0x00, 0x74, 0xe3, 0x85}
)

// onTheWeb is whether what is said in the shown channel can show on web
// pages, as in a server that anyone can find.
func (m *Model) onTheWeb(r ggui.Read) bool {
	switch r.Get(m.Current).Kind {
	case backend.KindText, backend.KindAnnouncement, backend.KindThread:
		guild := r.Get(m.Guild)
		return slices.ContainsFunc(r.Get(m.Guilds), func(g backend.Guild) bool { return g.ID == guild && g.Discoverable })
	}
	return false
}

// webUntold is whether the account is yet to put the word on that away.
func (m *Model) webUntold() ggui.Source[bool] {
	return ggui.Derived(func(r ggui.Read) bool {
		return m.onTheWeb(r) && !slices.Contains(r.Get(m.WebTold), uint64(r.Get(m.Channel)))
	})
}

// webBar is the word itself, a bar under the header.
func webBar(m *Model) ggui.Widget {
	return widget.Column(
		widget.Box(widget.Row(
			widget.Expanded(widget.RichText(
				widget.Span("Message content in this channel can be shown on web pages. "),
				widget.Span("Learn more").Underline().OnTap(func() { _ = platform.OpenURL(webHelp) }),
			).Style(line18).Weight(ggui.WeightRegular).Color(theme.Fg)),
			ui.ButtonWith(lucide.X.Icon().Size(18), func(u ggui.UI) {
				u.Set(m.WebTold, append(slices.Clone(u.Peek(m.WebTold)), uint64(u.Peek(m.Channel))))
			}).Variant(headerIcon).Size(tool32).Name("Dismiss"),
		).Align(widget.AlignCenter)).MinHeight(39).Pad(3, 8, 4, 16).Fill(webFill),
		widget.EmptyBox().Height(1).Fill(webLine),
	).Stretch()
}

// webNotch is the point of the bar, under the word in the header it is
// about.
func webNotch() ggui.Widget {
	shape := func(name string, c color.Color) ggui.Widget {
		return widget.SVGFrom(art(name)).Size(16, 9).Color(c)
	}
	return widget.Align(widget.Stack(shape("notch", theme.Bg)).
		Over(shape("notch", webFill), ggui.EdgeInsets{}).
		Over(shape("notch-line", webLine), ggui.EdgeInsets{})).Bottom()
}

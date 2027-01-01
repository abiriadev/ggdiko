package app

import (
	"net/url"
	"slices"
	"strings"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/platform"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"
)

// ownHosts are the sites of Discord's, which it does not ask about.
var ownHosts = []string{"discord.com", "discord.gg", "discord.gift", "discord.new", "discordapp.com", "discordapp.net"}

// openURL hands an address to the desktop. Tests put their own in its
// place.
var openURL = func(address string) { _ = platform.OpenURL(address) }

// ownHost is whether a site is of Discord's.
func ownHost(host string) bool {
	return slices.ContainsFunc(ownHosts, func(own string) bool { return host == own || strings.HasSuffix(host, "."+own) })
}

// follow opens the address of a link whose words do not say it. Of a site
// that is not trusted yet it is told first.
func (m *Model) follow(u ggui.UI, address string) {
	at, err := url.Parse(address)
	if err != nil || at.Host == "" || ownHost(at.Hostname()) || slices.Contains(u.Peek(m.Trusted), at.Hostname()) {
		openURL(address)
		return
	}
	host := at.Hostname()
	before, after, _ := strings.Cut(address, at.Host)
	quiet := func(text string) widget.TextSpan { return widget.Span(text).Color(theme.MutedFg) }
	trust := ggui.State(false)
	var shown ggui.OverlayHandle
	shown = modal{
		title: "Leaving Discord", sure: true,
		under: widget.Text("This link is taking you to the following website").Size(16).LineHeight(1.25).Color(subtleColor),
		body: widget.Column(
			widget.Box(widget.RichText(quiet(before), widget.Span(at.Host).Weight(ggui.WeightSemibold), quiet(after)).Size(16).LineHeight(1.25)).
				Pad(16).Radius(8).Border(1, theme.Border),
			ui.ButtonWith(widget.Row(
				ggui.View(trust, checkMark),
				widget.RichText(widget.Span("Trust "), widget.Span(host).Weight(ggui.WeightSemibold), widget.Span(" links from now on")).
					Size(16).LineHeight(1.25).Color(subtleColor),
			).Gap(12).Align(widget.AlignCenter), func(u ggui.UI) { u.Toggle(trust) }).Variant(bareRow).Pad(0).Start().
				Name("Trust "+host+" links from now on").BindSelected(trust),
		).Gap(12).Stretch(),
		buttons: []*ui.ButtonWidget{
			ui.Button("Go Back", func(ggui.UI) { shown.Dismiss() }).Secondary(),
			ui.Button("Visit Site", func(u ggui.UI) {
				shown.Dismiss()
				if u.Peek(trust) {
					u.Set(m.Trusted, append(slices.Clone(u.Peek(m.Trusted)), host))
				}
				openURL(address)
			}),
		},
	}.show(u)
}

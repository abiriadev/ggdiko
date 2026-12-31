package app

import (
	"context"
	"image/color"
	"strings"
	"time"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// discoverTabs are the kinds of servers Discord's Discover offers, in
// its order.
var discoverTabs = []struct {
	name     string
	category backend.DiscoverCategory
}{
	{"Home", backend.DiscoverHome}, {"Gaming", backend.DiscoverGaming}, {"Music", backend.DiscoverMusic},
	{"Entertainment", backend.DiscoverEntertainment}, {"Science & Tech", backend.DiscoverScience},
	{"Education", backend.DiscoverEducation},
}

// discoverCard is how wide and how tall the picture of a server's card is.
const (
	discoverCardWidth  = 280
	discoverCardBanner = 140
)

// OpenDiscover shows Discord's Discover in place of a server.
func (m *Model) OpenDiscover(u ggui.UI) { m.openPage(u, PageDiscover) }

// guildShown is whether a server, or the direct messages, is what the
// window shows: none is while Discover is up.
func (m *Model) guildShown(id backend.ID) ggui.Source[bool] {
	return ggui.Combine(m.Guild, m.Page, func(cur backend.ID, p Page) bool { return cur == id && p != PageDiscover })
}

// discoverColumn stands where a server's channels do while Discover is
// up.
func discoverColumn() ggui.Widget {
	servers := listRow("Servers", ggui.Const(true), false, widget.Row(
		lucide.Compass.Icon().Size(20), widget.Expanded(widget.Text("Servers").Size(textSize).NoWrap()),
	).Gap(12).Align(widget.AlignCenter), func(ggui.UI) {}).Pad(10, 10)
	return widget.Row(
		ui.Divider().Vertical(),
		widget.Expanded(widget.Column(
			widget.Box(widget.Row(
				widget.Expanded(widget.Text("Discover").Size(20).Weight(ggui.WeightSemibold).Color(strongColor).NoWrap()),
			).Align(widget.AlignCenter)).Height(headerHeight).Pad(0, 16),
			ui.Divider(),
			// As wide as a server's channels are.
			widget.Expanded(widget.Scroll(widget.Padding(widget.Column(servers).Stretch(), 8))),
		).Stretch()),
	).Stretch()
}

// discoverState is what Discover shows: what was asked, and the servers
// read so far.
type discoverState struct {
	query   backend.DiscoverQuery
	loading bool
	err     string
	list    []backend.Discovered
	total   int
}

// discoverPage is Discord's Discover: servers open to all, by kind or by
// a search.
func discoverPage(m *Model) ggui.Widget {
	return ggui.Component(func(ggui.Build) ggui.Widget {
		state := ggui.State(discoverState{loading: true}).WithEqual(func(a, b discoverState) bool { return false })
		typed := ggui.State("")
		// load reads the servers of a query: the first ones, or with an
		// offset those after the ones shown.
		load := func(u ggui.UI, q backend.DiscoverQuery) {
			s := m.session
			if s == nil {
				return
			}
			now := u.Peek(state)
			if q.Offset == 0 {
				now = discoverState{}
			}
			now.query, now.loading, now.err = q, true, ""
			u.Set(state, now)
			u.Async(q, func(ctx context.Context, q backend.DiscoverQuery) ([]backend.Discovered, error) {
				ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
				defer cancel()
				list, total, err := s.Discover(ctx, q)
				// The count comes along at the end of the list.
				return append(list, backend.Discovered{Members: total}), err
			}, func(u ggui.UI, list []backend.Discovered, err error) {
				now := u.Peek(state)
				if now.query != q {
					return // asked for something else meanwhile
				}
				now.loading = false
				if err != nil {
					now.err = err.Error()
				} else {
					now.total = list[len(list)-1].Members
					now.list = append(now.list[:len(now.list):len(now.list)], list[:len(list)-1]...)
				}
				u.Set(state, now)
			})
		}
		ggui.RunAction(func(u ggui.UI) { load(u, backend.DiscoverQuery{}) })
		search := func(u ggui.UI) {
			if q := strings.TrimSpace(u.Peek(typed)); q != "" {
				load(u, backend.DiscoverQuery{Search: q})
			}
		}
		clear := func(u ggui.UI) {
			u.Set(typed, "")
			load(u, backend.DiscoverQuery{})
		}

		shown := ggui.Map(state, func(s discoverState) backend.DiscoverQuery {
			q := s.query
			q.Offset = 0
			return q
		})
		bar := ggui.View(shown, func(q backend.DiscoverQuery) ggui.Widget {
			var left []ggui.Widget
			if q.Search != "" {
				left = []ggui.Widget{
					ui.ButtonWith(lucide.ArrowLeft.Icon().Size(18), clear).Secondary().Size(ui.ButtonIconSmall).Name("Back to Discover"),
					widget.Flexible(widget.Text("Search results for \"" + q.Search + "\"").Size(16).Weight(ggui.WeightSemibold).Color(strongColor).NoWrap().Ellipsis()),
				}
			} else {
				left = nil
				for _, t := range discoverTabs {
					// The shown tab is filled, as the Friends page's.
					look := rowQuiet
					if t.category == q.Category {
						look = rowShown
					}
					left = append(left, ui.Button(t.name, func(u ggui.UI) { load(u, backend.DiscoverQuery{Category: t.category}) }).
						Variant(look).Size(ui.ButtonSmall).Radius(8).Selected(t.category == q.Category).Name("Discover "+t.name))
				}
			}
			return widget.Row(widget.Expanded(widget.Scroll(widget.Row(left...).Gap(2).Align(widget.AlignCenter)).Horizontal().Bar(color.Transparent)))
		})
		field := widget.Box(widget.Row(
			lucide.Search.Icon().Size(16).Color(theme.MutedFg),
			widget.Expanded(widget.TextInput(typed).Name("Search servers").Placeholder("Search").
				OnSubmit(func(string) { ggui.RunAction(search) }).Style(ggui.TextStyle{Size: 14})),
		).Gap(6).Align(widget.AlignCenter)).Width(220).Height(32).Pad(0, 8).Radius(8).Fill(theme.Bg).Border(1, theme.Border)

		body := ggui.View(state, func(s discoverState) ggui.Widget {
			var out []ggui.Widget
			home := s.query.Search == "" && s.query.Category == backend.DiscoverHome
			if home {
				out = append(out, widget.Box(widget.Column(
					widget.Text("FIND YOUR COMMUNITY ON DISCORD").Size(36).Weight(ggui.WeightBold).Color(badgeText),
					widget.Text("From gaming, to music, to learning, there's a place for you.").Size(16).Color(rgb(0xc9cdfb)),
				).Gap(12).Stretch()).Pad(48, 32).Radius(12).Fill(rgb(0x23286b)))
			}
			switch {
			case s.query.Search != "":
			case home:
				out = append(out, widget.Text("Featured Servers").Size(20).Weight(ggui.WeightSemibold).Color(strongColor))
			default:
				for _, t := range discoverTabs {
					if t.category == s.query.Category {
						out = append(out, widget.Text(t.name).Size(20).Weight(ggui.WeightSemibold).Color(strongColor))
					}
				}
			}
			cards := make([]ggui.Widget, len(s.list))
			for i, d := range s.list {
				cards[i] = discoverCard(m, d)
			}
			if len(cards) > 0 {
				// As Discord's grid: as many columns as fit with none
				// narrower than 280, the cards as wide as their column.
				out = append(out, widget.GridFill(discoverCardWidth, cards...).Gap(16))
			}
			switch {
			case s.loading:
				out = append(out, widget.Row(ui.Spinner().Size(16).Name("Loading servers"), ui.Caption("Loading...")).Gap(8).Align(widget.AlignCenter))
			case s.err != "":
				out = append(out, widget.Text("Could not load the servers: "+s.err).Size(14).Color(theme.Destructive))
			case len(s.list) == 0:
				out = append(out, widget.Text("No servers found.").Size(14).Color(theme.MutedFg))
			case len(s.list) < s.total:
				next := s.query
				next.Offset = len(s.list)
				out = append(out, widget.Align(ui.Button("Load More", func(u ggui.UI) { load(u, next) }).Secondary().Name("Load More")).Left())
			}
			// Discord's page is no wider than 1300.
			return widget.Scroll(widget.Align(widget.Box(widget.Padding(widget.Column(out...).Gap(16).Stretch(), 16, 24, 32, 24)).MaxWidth(1300)).Left().Top())
		})
		return widget.Column(
			widget.Box(widget.Row(widget.Expanded(bar), field).Gap(12).Align(widget.AlignCenter)).Height(headerHeight).Pad(0, 16),
			ui.Divider(),
			widget.Expanded(body),
		).Stretch()
	})
}

// discoverMark is the mark Discord gives a verified or partnered server.
func discoverMark(d backend.Discovered) ggui.Widget {
	switch {
	case d.Verified:
		return ui.Tooltip(lucide.BadgeCheck.Icon().Size(16).Color(rgb(0x23a55a)), "Verified")
	case d.Partnered:
		return ui.Tooltip(lucide.BadgeCheck.Icon().Size(16).Color(blurple), "Discord Partner")
	}
	return nil
}

// discoverCounts says how many are in a server now and in all.
func discoverCounts(d backend.Discovered) ggui.Widget {
	dot := func(fill ggui.Widget, text string) ggui.Widget {
		return widget.Row(fill, widget.Text(text).Size(12).Color(theme.MutedFg).NoWrap()).Gap(4).Align(widget.AlignCenter)
	}
	return widget.Row(
		dot(widget.EmptyBox().Size(8, 8).Radius(4).Fill(rgb(0x23a55a)), grouped(d.Online)+" Online"),
		dot(widget.EmptyBox().Size(8, 8).Radius(4).Fill(theme.MutedFg), grouped(d.Members)+" Members"),
	).Gap(12)
}

// discoverCard is a server as Discover lists it: its picture, its icon
// and name, what it is about and how many are there.
func discoverCard(m *Model, d backend.Discovered) ggui.Widget {
	var banner ggui.Widget = widget.Box(widget.EmptyBox()).Height(discoverCardBanner).Fill(theme.Muted)
	if d.BannerURL != "" {
		banner = widget.Column(widget.AsyncImage(d.BannerURL).Loader(loadImage).Height(discoverCardBanner).Fit(ggui.FitCover).
			Placeholder(widget.Box(widget.EmptyBox()).Height(discoverCardBanner).Fill(theme.Muted)).Alt(d.Name)).Stretch()
	}
	title := []ggui.Widget{picture(d.IconURL, d.Name, 32, 10)}
	if mark := discoverMark(d); mark != nil {
		title = append(title, mark)
	}
	title = append(title, widget.Expanded(widget.Text(d.Name).Size(16).Weight(ggui.WeightSemibold).Color(strongColor).NoWrap().Ellipsis()))
	card := widget.Column(
		banner,
		widget.Padding(widget.Column(
			widget.Row(title...).Gap(8).Align(widget.AlignCenter),
			widget.Box(widget.Text(d.Description).Size(14).Color(theme.MutedFg).MaxLines(3)).Height(60),
			discoverCounts(d),
		).Gap(8).Stretch(), 12, 16, 16, 16),
	).Stretch()
	return widget.Box(ui.ButtonWith(card, func(ggui.UI) { m.port.Post(func(u ggui.UI) { m.discoveredDialog(u, d) }) }).
		Ghost().Pad(0).Radius(8).Name("Server "+d.Name)).Radius(8).Clip().Fill(theme.Card).Border(1, theme.Border)
}

// discoveredDialog says all Discover knows of a server.
func (m *Model) discoveredDialog(u ggui.UI, d backend.Discovered) {
	title := []ggui.Widget{picture(d.IconURL, d.Name, 48, 14)}
	if mark := discoverMark(d); mark != nil {
		title = append(title, mark)
	}
	title = append(title, widget.Expanded(widget.Text(d.Name).Size(20).Weight(ggui.WeightSemibold).Color(strongColor)))
	rows := []ggui.Widget{widget.Row(title...).Gap(10).Align(widget.AlignCenter)}
	if d.Description != "" {
		rows = append(rows, widget.Text(d.Description).Size(14))
	}
	rows = append(rows, discoverCounts(d),
		widget.Text("Joining a server from here is not built yet.").Size(12).Color(theme.MutedFg))
	u.Present(ui.Dialog(d.Name, widget.Column(rows...).Gap(12).Stretch()).Name("About " + d.Name).Width(440).
		Footer(ui.Button("Copy Server ID", func(ggui.UI) { ggui.CurrentClipboard().Write(d.ID.String()) }).Secondary().Name("Copy Server ID")))
}

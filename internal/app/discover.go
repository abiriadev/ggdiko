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
// its order, with what it says at the top of each.
var discoverTabs = []struct {
	name     string
	category backend.DiscoverCategory
	title    string
	note     string
	list     string
}{
	{"Home", backend.DiscoverHome, "Find your community on Discord", "From gaming, to music, to learning, there's a place for you.", "Featured Servers"},
	{"Gaming", backend.DiscoverGaming, "Gaming", "Get updates, connect with developers, and chat with other players.", "Popular Gaming Servers"},
	{"Music", backend.DiscoverMusic, "Music", "Get updates, connect with artists, and chat with other music fans.", "Popular Music Servers"},
	{"Entertainment", backend.DiscoverEntertainment, "Entertainment", "Connect with your favorite creators and their fans.", "Popular Entertainment Servers"},
	{"Science & Tech", backend.DiscoverScience, "Science & Tech", "Connect with developers, aficionados, and technology brands.", "Popular Science & Tech Servers"},
	{"Education", backend.DiscoverEducation, "Education", "Connect with students, teachers, and learning centers.", "Popular Education Servers"},
}

// discoverLanguages are those a search can ask for, by their codes at
// Discord and by their own names.
var discoverLanguages = [][2]string{
	{"en", "English"}, {"zh-CN", "\u4e2d\u6587"}, {"zh-TW", "\u7e41\u9ad4\u4e2d\u6587"}, {"cs", "\u010ce\u0161tina"}, {"da", "Dansk"}, {"nl", "Nederlands"},
	{"fr", "Fran\u00e7ais"}, {"de", "Deutsch"}, {"el", "\u0395\u03bb\u03bb\u03b7\u03bd\u03b9\u03ba\u03ac"}, {"hu", "Magyar"}, {"it", "Italiano"},
	{"ja", "\u65e5\u672c\u8a9e"}, {"ko", "\ud55c\uad6d\uc5b4"}, {"pl", "Polski"}, {"pt-PT", "Portugu\u00eas"}, {"pt-BR", "Portugu\u00eas do Brasil"},
	{"ru", "\u0420\u0443\u0441\u0441\u043a\u0438\u0439"}, {"sk", "Sloven\u010dina"}, {"es-419", "Espa\u00f1ol, LATAM"}, {"es-ES", "Espa\u00f1ol"},
	{"sv-SE", "Svenska"}, {"tr", "T\u00fcrk\u00e7e"}, {"bg", "\u0431\u044a\u043b\u0433\u0430\u0440\u0441\u043a\u0438"},
	{"uk", "\u0423\u043a\u0440\u0430\u0457\u043d\u0441\u044c\u043a\u0430"}, {"fi", "Suomi"}, {"no", "Norsk"}, {"hr", "Hrvatski"}, {"ro", "Rom\u00e2n\u0103"},
	{"lt", "Lietuvi\u0161kai"}, {"th", "\u0e44\u0e17\u0e22"}, {"vi", "Ti\u1ebfng Vi\u1ec7t"}, {"hi", "\u0939\u093f\u0902\u0926\u0940"},
	{"he", "\u05e2\u05b4\u05d1\u05e8\u05b4\u05d9\u05ea"}, {"ar", "\u0627\u0644\u0639\u0631\u0628\u064a\u0629"}, {"id", "Bahasa Indonesia"},
}

const (
	discoverTop    = 348.0  // the picture over the servers, the bar with it
	discoverWide   = 1300.0 // what a page is no wider than
	discoverBanner = 146.0  // the picture of a card
	discoverSide   = 1000.0 // a page this wide has the kinds beside a search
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
	servers := ui.ButtonWith(widget.Row(
		glyph("towers", 24), widget.Expanded(widget.Text("Servers").Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).NoWrap()),
	).Gap(12).Align(widget.AlignCenter), func(ggui.UI) {}).Variant(rowShown).Start().Pad(12, 8).Radius(8).Name("Servers").Selected(true)
	return widget.Row(
		ui.Divider().Vertical(),
		widget.Expanded(widget.Column(
			widget.Box(widget.Align(widget.Text("Discover").Size(20).LineHeight(1.2).Weight(ggui.WeightSemibold).Color(strongColor).NoWrap()).At(0, .5)).
				Height(headerHeight).Pad(0, 16),
			ui.Divider(),
			// As wide as a server's channels are.
			widget.Expanded(widget.Scroll(widget.Padding(widget.Column(widget.Box(servers).Height(48)).Stretch(), 8))),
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
	kinds   []backend.DiscoverKind
}

// discoverPage is Discord's Discover: servers open to all, by kind or by
// a search.
func discoverPage(m *Model) ggui.Widget {
	return ggui.Component(func(ggui.Build) ggui.Widget {
		state := ggui.State(discoverState{loading: true}).WithEqual(func(a, b discoverState) bool { return false })
		typed, searching, language := ggui.State(""), ggui.State(false), ggui.State("en")
		offset := ggui.State(0.0)
		// load reads the servers of a query: the first ones, or with an
		// offset those after the ones shown.
		load := func(u ggui.UI, q backend.DiscoverQuery) {
			s := m.session
			if s == nil {
				return
			}
			now := u.Peek(state)
			if q.Offset == 0 {
				kinds := now.kinds
				if q.Search != now.query.Search {
					kinds = nil
				}
				now = discoverState{kinds: kinds}
				u.Set(offset, 0)
			}
			now.query, now.loading, now.err = q, true, ""
			u.Set(state, now)
			u.Async(q, func(ctx context.Context, q backend.DiscoverQuery) (backend.DiscoverFound, error) {
				ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
				defer cancel()
				return s.Discover(ctx, q)
			}, func(u ggui.UI, found backend.DiscoverFound, err error) {
				now := u.Peek(state)
				if now.query != q {
					return // asked for something else meanwhile
				}
				now.loading = false
				if err != nil {
					now.err = err.Error()
				} else {
					now.total = found.Total
					now.list = append(now.list[:len(now.list):len(now.list)], found.Servers...)
					if len(found.Kinds) > 0 {
						now.kinds = found.Kinds
					}
				}
				u.Set(state, now)
			})
		}
		ggui.RunAction(func(u ggui.UI) { load(u, backend.DiscoverQuery{}) })
		search := func(u ggui.UI) {
			if q := strings.TrimSpace(u.Peek(typed)); q != "" {
				load(u, backend.DiscoverQuery{Search: q, Language: u.Peek(language)})
			}
		}
		back := func(u ggui.UI) {
			u.Set(typed, "")
			u.Set(searching, false)
			load(u, backend.DiscoverQuery{})
		}
		more := func(u ggui.UI) {
			now := u.Peek(state)
			if now.query.Search != "" && !now.loading && now.err == "" && len(now.list) < now.total {
				next := now.query
				next.Offset = len(now.list)
				load(u, next)
			}
		}
		choose := func(u ggui.UI, kind backend.DiscoverCategory) {
			q := u.Peek(state).query
			q.Category, q.Offset = kind, 0
			load(u, q)
		}

		field := func() ggui.Widget {
			clear := ggui.View(ggui.Map(typed, func(s string) bool { return s != "" }), func(some bool) ggui.Widget {
				if !some {
					return ggui.Empty()
				}
				return ui.ButtonWith(glyph("circle-x", 16).Color(subtleColor), ggui.SetTo(typed, "")).Variant(bareLook).Size(tool16).Name("Clear")
			})
			input := widget.TextInput(typed).Name("Search servers").Placeholder("Search").
				OnSubmit(func(string) { ggui.RunAction(search) }).Style(ggui.TextStyle{Size: 14})
			return widget.Box(litField(32, widget.Align(widget.Padding(widget.Row(
				lucide.Search.Icon().Size(16).Color(theme.Fg), widget.Expanded(widget.AutoFocus(hinted(hintColor, input))), clear,
			).Gap(7).Align(widget.AlignCenter), 0, 8)).At(0, .5))).Width(240)
		}
		asked := ggui.Map(state, func(s discoverState) backend.DiscoverQuery {
			return backend.DiscoverQuery{Category: s.query.Category, Search: s.query.Search}
		})
		bar := ggui.View(asked, func(q backend.DiscoverQuery) ggui.Widget {
			if q.Search != "" {
				return widget.Row(
					ui.ButtonWith(lucide.ArrowLeft.Icon().Size(18).Color(strongColor), back).Variant(discoverQuiet).Size(discoverBack).Name("Back to Discover"),
					widget.Expanded(widget.Text("Search results for \""+q.Search+"\"").Size(20).LineHeight(1.2).Weight(ggui.WeightSemibold).Color(strongColor).NoWrap().Ellipsis()),
					field(),
				).Gap(20).Align(widget.AlignCenter)
			}
			tabs := make([]ggui.Widget, len(discoverTabs))
			for i, t := range discoverTabs {
				on := t.category == q.Category
				word := widget.Text(t.name).Size(14).LineHeight(18.0 / 14).Weight(ggui.WeightSemibold).NoWrap()
				face := widget.Stack(widget.Box(widget.Align(word).At(0, .5)).Height(headerHeight))
				if on {
					word.Color(strongColor)
					face.Over(widget.Align(widget.Row(widget.Expanded(widget.EmptyBox().Height(2).Radius(1).Fill(strongColor)))).At(0, 1), ggui.EdgeInsets{})
				} else {
					word.Color(subtleColor)
				}
				tabs[i] = ui.ButtonWith(face, func(u ggui.UI) { load(u, backend.DiscoverQuery{Category: t.category}) }).
					Variant(bareLook).Pad(0).Radius(0).Selected(on).Name("Discover " + t.name)
			}
			end := ggui.View(searching, func(on bool) ggui.Widget {
				if on {
					return field()
				}
				return ui.ButtonWith(lucide.Search.Icon().Size(18).Color(strongColor), ggui.SetTo(searching, true)).Variant(bareLook).Size(tool24).Name("Search servers")
			})
			return widget.Row(glyph("towers", 24).Color(strongColor),
				widget.Expanded(widget.Scroll(widget.Row(tabs...).Gap(24)).Horizontal().Bar(color.Transparent)), end).Gap(20).Align(widget.AlignCenter)
		})

		var ctl widget.ScrollController
		// The next ones are asked for before the end is seen.
		place := ggui.Bind(func(r ggui.Read) float64 { return r.Get(offset) }, func(u ggui.UI, v float64) {
			u.Set(offset, v)
			if v > 0 && v > ctl.MaxOffset()-600 {
				m.port.Post(more)
			}
		})
		type look struct {
			s    discoverState
			side bool
		}
		wide := ggui.Map(m.window, func(s ggui.Size) bool { return s.W-sideWidth >= discoverSide })
		body := ggui.View(ggui.Combine(state, wide, func(s discoverState, wide bool) look { return look{s, wide} }).
			WithEqual(func(a, b look) bool { return false }), func(l look) ggui.Widget {
			s := l.s
			cards := make([]ggui.Widget, len(s.list))
			for i, d := range s.list {
				cards[i] = discoverCard(m, d)
			}
			var end ggui.Widget
			switch {
			case s.loading:
				end = widget.Box(widget.Center(ui.Spinner().Size(32).Name("Loading servers"))).Height(120)
			case s.err != "":
				end = widget.Padding(widget.Text("Could not load the servers: "+s.err).Size(14).Color(theme.Destructive), 16, 0)
			case len(s.list) == 0:
				end = widget.Padding(widget.Text("No servers found.").Size(14).Color(theme.MutedFg), 16, 0)
			}
			grid := func(least float64) ggui.Widget {
				parts := []ggui.Widget{}
				if len(cards) > 0 {
					parts = append(parts, widget.GridFill(least, cards...).Gap(16).RowGap(14))
				}
				if end != nil {
					parts = append(parts, end)
				}
				return widget.Column(parts...).Stretch()
			}
			if s.query.Search != "" {
				speaks := widget.Box(tallSelect(ui.Select(ggui.Bind(func(r ggui.Read) string { return r.Get(language) }, func(u ggui.UI, code string) {
					u.Set(language, code)
					q := u.Peek(state).query
					q.Language, q.Offset = code, 0
					load(u, q)
				})).Options(languageCodes()).Format(languageName).Name("Select preferred language")))
				if l.side {
					// The list stays as the servers go by.
					return widget.Stack(widget.Scroll(widget.Padding(grid(240), 32, 202-8, 32, 32)).Gutter().BindOffset(place).Controller(&ctl)).
						Over(widget.Align(widget.Box(widget.Column(speaks.Width(170), discoverKinds(s, choose)).Gap(23).Stretch()).Width(170)).At(1, 0), ggui.EdgeInsets{Top: 5, Right: 16})
				}
				return widget.Scroll(widget.Padding(widget.Column(
					widget.Row(widget.Expanded(widget.Row(discoverShow(s, choose))), speaks.Width(180)).Gap(8).Align(widget.AlignCenter), grid(172),
				).Gap(20).Stretch(), 24, 32, 32, 32)).Gutter().BindOffset(place).Controller(&ctl)
			}
			tab := discoverTabs[0]
			for _, t := range discoverTabs {
				if t.category == s.query.Category {
					tab = t
				}
			}
			shade := widget.Opacity(widget.Box(widget.Column(widget.EmptyBox().Height(discoverTop).Gradient(discoverGlow)).Stretch()).Fill(discoverGround), .7)
			words := widget.Column(
				widget.Text(strings.ToUpper(tab.title)).Size(44).LineHeight(1).Weight(ggui.WeightBlack).Color(strongColor),
				widget.Text(tab.note).Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).Color(theme.MutedFg),
			).Gap(16)
			top := widget.Stack(widget.Row(widget.Expanded(shade))).Over(
				ofWidth(widget.Padding(widget.Align(widget.Box(words).MaxWidth(740)).At(0, .5), 60, 0, 0, 32)), ggui.EdgeInsets{})
			return widget.Scroll(widget.Column(top, ofWidth(widget.Column(
				widget.Padding(widget.Text(tab.list).Size(20).LineHeight(1.2).Weight(ggui.WeightSemibold).Color(strongColor), 24, 32, 0, 32),
				widget.Padding(grid(280), 16, 20),
			).Stretch())).Stretch()).Gutter().BindOffset(place).Controller(&ctl)
		})
		// The bar lies over the picture, and gets a ground of its own as
		// that goes away under it.
		ground := widget.Opacity(widget.Row(widget.Expanded(widget.EmptyBox().Height(headerHeight).Fill(theme.Bg))), 1).
			BindOpacity(ggui.Map(offset, func(y float64) float64 { return min(1, max(0, y/100)) }))
		header := widget.Box(bar).Height(headerHeight).Pad(0, 16)
		return ggui.View(ggui.Map(asked, func(q backend.DiscoverQuery) bool { return q.Search != "" }), func(found bool) ggui.Widget {
			if found {
				return widget.Box(widget.Column(header, ui.Divider(), widget.Expanded(body)).Stretch()).Fill(panelFill)
			}
			return widget.Stack(body).Over(widget.Align(widget.Column(widget.Stack(ground).Over(header, ggui.EdgeInsets{}), ui.Divider()).Stretch()).At(0, 0), ggui.EdgeInsets{})
		})
	})
}

// discoverGlow is the light at the corner of the picture over Discover,
// on discoverGround.
var (
	discoverGlow = ggui.RadialGradient(ggui.GradientStop{Offset: 0, Color: rgb(0x2f72c1)}, ggui.GradientStop{Offset: .3573, Color: color.NRGBA{37, 34, 154, 204}},
		ggui.GradientStop{Offset: 1, Color: color.NRGBA{25, 23, 92, 0}}).Center(-.04, 0).Radius(3.3)
	discoverGround = color.Black
	discoverQuiet  = ui.NewVariant("discover-quiet", func(t *theme.Theme) ui.ButtonStyle {
		return ui.ButtonStyle{Fill: rowTint, Hover: t.SidebarAccent, Label: strongColor, HoverLabel: strongColor}
	})
	discoverBack = ui.NewVariant("discover-back", func(*theme.Theme) ui.ButtonSize { return square(32, 4) })
)

// ofWidth is a part of a page in the middle of the room, no wider than a
// page is.
func ofWidth(part ggui.Widget) ggui.Widget {
	return widget.Row(widget.Expanded(widget.Box(part).MaxWidth(discoverWide))).Justify(widget.JustifyCenter)
}

func languageCodes() []string {
	out := make([]string, len(discoverLanguages))
	for i, l := range discoverLanguages {
		out[i] = l[0]
	}
	return out
}

func languageName(code string) string {
	for _, l := range discoverLanguages {
		if l[0] == code {
			return l[1]
		}
	}
	return code
}

// shownKinds are the kinds there is room for beside what was found.
func shownKinds(all []backend.DiscoverKind) []backend.DiscoverKind { return all[:min(len(all), 8)] }

// discoverKinds lists the kinds of what was found, to see one alone.
func discoverKinds(s discoverState, choose func(ggui.UI, backend.DiscoverCategory)) ggui.Widget {
	rows := []ggui.Widget{}
	for _, k := range shownKinds(s.kinds) {
		look := fullQuiet
		if k.Category == s.query.Category {
			look = rowShown
		}
		rows = append(rows, widget.Box(ui.ButtonWith(widget.Row(
			widget.Expanded(widget.Text(k.Name).Style(line18).Color(strongColor).NoWrap().Ellipsis()),
			widget.Text(grouped(k.Count)).Size(14).LineHeight(18.0/14).Color(theme.MutedFg).NoWrap(),
		).Gap(8).Align(widget.AlignCenter), func(u ggui.UI) { choose(u, k.Category) }).Variant(look).Start().Pad(8).Radius(4).
			Name("Show "+k.Name).Selected(k.Category == s.query.Category)).Height(34))
	}
	return widget.Column(rows...).Gap(2).Stretch()
}

// discoverShow is the same as a menu, where there is no room beside.
func discoverShow(s discoverState, choose func(ggui.UI, backend.DiscoverCategory)) ggui.Widget {
	name := "All"
	var entries []ui.MenuEntry
	for _, k := range s.kinds {
		if k.Category == s.query.Category {
			name = k.Name
		}
		entries = append(entries, ui.MenuItem(k.Name, func(u ggui.UI) { choose(u, k.Category) }).Shortcut(grouped(k.Count)))
	}
	menu := ui.MenuWith(widget.Row(widget.Text(name).Style(line18).Color(subtleColor).NoWrap(), lucide.ChevronDown.Icon().Size(16).Color(theme.MutedFg)).
		Gap(8).Align(widget.AlignCenter), entries...).Name("Show")
	menu.Trigger().Variant(rowShown).Size(discoverFilter)
	return widget.Row(widget.Text("Show").Style(line18).Color(subtleColor), menu).Gap(8).Align(widget.AlignCenter)
}

// discoverFilter is a button of the height of the choice of kinds.
var discoverFilter = ui.NewVariant("discover-filter", func(*theme.Theme) ui.ButtonSize {
	return ui.ButtonSize{Pad: ggui.EdgeInsets{Top: 4, Right: 8, Bottom: 4, Left: 8}, Height: 26, Radius: 4}
})

// discoverMark is the mark Discord gives a verified or partnered server.
func discoverMark(d backend.Discovered) ggui.Widget {
	flower := func(ink color.Color, in ggui.Widget, name string) ggui.Widget {
		return ui.Tooltip(widget.Stack(glyph("seal", 16).Color(ink)).Over(widget.Center(in), ggui.EdgeInsets{}), name)
	}
	switch {
	case d.Verified && d.Partnered:
		return flower(rgb(0x3d9e60), lucide.Check.Icon().Size(10).Color(color.White), "Verified & Partnered")
	case d.Verified:
		return flower(rgb(0x3d9e60), lucide.Check.Icon().Size(10).Color(color.White), "Verified")
	case d.Partnered:
		return flower(blurple, lucide.Infinity.Icon().Size(10).Color(color.White), "Discord Partner")
	}
	return nil
}

// discoverCard is a server as Discover lists it: its picture, its icon
// and name, what it is about and how many are there.
func discoverCard(m *Model, d backend.Discovered) ggui.Widget {
	over, open := ggui.State(false), ggui.State(false)
	empty := widget.Box(widget.EmptyBox()).Height(discoverBanner).Fill(rowTint)
	banner := ggui.Widget(widget.Row(widget.Expanded(empty)))
	if d.BannerURL != "" {
		banner = widget.Column(widget.AsyncImage(d.BannerURL).Loader(loadImage).Height(discoverBanner).Fit(ggui.FitCover).
			Placeholder(empty).Alt(d.Name)).Stretch()
	}
	title := []ggui.Widget{}
	if mark := discoverMark(d); mark != nil {
		title = append(title, widget.Transform(mark).Offset(ggui.Pt(-2, 0)))
	}
	title = append(title, widget.Flexible(widget.Text(d.Name).Size(16).LineHeight(1.25).Weight(ggui.WeightSemibold).Color(strongColor).NoWrap().Ellipsis()))
	count := func(dot color.Color, n int, what string) ggui.Widget {
		return widget.Flexible(widget.Row(widget.EmptyBox().Size(8, 8).Radius(4).Fill(dot),
			widget.Flexible(widget.Text(grouped(n)+" "+what).Size(12).LineHeight(16.0/12).Color(theme.Fg).NoWrap().Ellipsis())).Gap(4).Align(widget.AlignCenter))
	}
	words := []ggui.Widget{widget.Row(title...).Gap(4).Align(widget.AlignCenter)}
	if d.Description != "" {
		words = append(words, widget.Text(d.Description).Size(14).LineHeight(18.0/14).Color(theme.Fg).MaxLines(3))
	}
	face := ggui.View(over, func(on bool) ggui.Widget {
		fill, line := color.Color(panelFill), color.Color(theme.Border)
		if on {
			fill, line = theme.Card, thin(0x96969f, 0x70)
		}
		icon := widget.Box(picture(d.IconURL, d.Name, 48, 14)).Pad(4).Radius(18).Fill(fill)
		// Its name is where the icon ends, whose half is over the banner.
		return widget.Box(widget.Stack(widget.Column(banner,
			widget.Box(widget.Column(widget.Expanded(widget.Column(words...).Gap(4).Stretch()),
				widget.Row(count(statusOnline, d.Online, "Online"), count(rgb(0x9d9ea5), d.Members, "Members")).Gap(16)).Stretch()).Height(174).Pad(28, 16, 16, 16),
		).Stretch()).Over(widget.Align(icon).At(0, 0), ggui.EdgeInsets{Left: 12, Top: 113})).
			Height(322).Radius(8).Clip().Fill(fill).Border(1, line)
	})
	visit := func(u ggui.UI) {
		// Discord lets anyone look around in it, which takes a place among
		// its members for a while: its card tells enough.
		if m.guildNow(d.ID).ID.Valid() {
			m.port.Post(func(u ggui.UI) { m.SelectGuild(u, d.ID) })
			return
		}
		u.Set(open, true)
	}
	card := ggui.If(open, func() ggui.Widget { return tagCard(m, d.ID, d.Tag, d.TagBadge, ggui.SetTo(open, false)) })
	expand := ggui.View(ggui.Combine(over, open, func(a, b bool) bool { return a || b }), func(on bool) ggui.Widget {
		if !on {
			return widget.EmptyBox().Size(32, 32)
		}
		return ui.ButtonWith(widget.Box(widget.Center(lucide.Maximize2.Icon().Size(16).Color(rgb(0xc9cace)))).Size(32, 32).Radius(4).Fill(color.NRGBA{0, 0, 0, 184}),
			ggui.SetTo(open, true)).Variant(bareLook).Pad(0).Radius(4).Name("About " + d.Name)
	})
	whole := widget.Stack(ui.ButtonWith(widget.Row(widget.Expanded(face)), visit).Variant(bareLook).Pad(0).Radius(8).Name("Server "+d.Name)).
		Over(widget.Align(widget.Popup(expand, card).BindOpen(open).Side(widget.PopupLeft).Align(widget.PopupStart).Gap(8)).At(1, 0), ggui.EdgeInsets{Top: 9, Right: 9})
	return widget.Pointer(whole).OnHover(func(on bool) { ggui.RunAction(ggui.SetTo(over, on)) })
}

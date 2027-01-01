package app

import (
	"context"
	"image/color"
	"slices"
	"strings"
	"time"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// The rows over a server's channels that lead to its pages.
const (
	guideKey  = "guide"
	rolesKey  = "roles"
	boostsKey = "boosts"
)

// pageWidth is how wide what a server's page says may get.
const pageWidth = 704

// openPage shows a page of the shown server in place of a channel.
func (m *Model) openPage(u ggui.UI, p Page) {
	if m.session == nil {
		return
	}
	m.showChannel(u, 0)
	u.Set(m.Page, p)
}

// OpenGuide shows the server's guide, and OpenRoles its "Channels &
// Roles".
func (m *Model) OpenGuide(u ggui.UI) { m.openPage(u, PageGuide) }
func (m *Model) OpenRoles(u ggui.UI) { m.openPage(u, PageRoles) }

// OpenBoosts shows what the boosts of the server come to.
func (m *Model) OpenBoosts(u ggui.UI) { m.openPage(u, PageBoosts) }

// shownGuild is the server whose channels are listed.
func (m *Model) shownGuild(u ggui.UI) backend.Guild {
	id := u.Peek(m.Guild)
	for _, g := range u.Peek(m.Guilds) {
		if g.ID == id {
			return g
		}
	}
	return backend.Guild{}
}

// pageRows are the rows over a server's channels that lead to its guide
// and to its channels and roles, where it has them. Who keeps order has its
// members there too, and only who runs it its boosts.
func pageRows(m *Model, g backend.Guild, runs bool, shownKey ggui.Source[string]) []ggui.Widget {
	var rows []ggui.Widget
	row := func(key, name string, icon ggui.Widget, act ggui.Action) {
		shown := ggui.Equal(shownKey, key)
		rows = append(rows, listRow(name, shown, false, widget.Row(
			widget.Box(widget.Center(icon)).Size(20, m.shape.rowHeight()), widget.Expanded(widget.Text(name).Size(textSize).Weight(ggui.WeightMedium).NoWrap().Ellipsis()),
		).Gap(m.shape.room()).Align(widget.AlignCenter), act).Pad(0, m.shape.room()))
	}
	own := g.ID.Valid() && g.ID != backend.Home
	if own && g.BoostBar && g.Boosts > 0 {
		rows = append(rows, boostBar(m, g.Boosts))
	}
	if g.Guided {
		row(guideKey, "Server Guide", glyph("guide", 20), m.OpenGuide)
	}
	if own && (g.May.Has(backend.MayMakeEvents) || g.Planned > 0) {
		// Events open over the channel, as Discord's do: the row is never
		// the one shown.
		name := "Events"
		if g.Planned > 0 {
			name = countOf(g.Planned, "Event")
		}
		row("events", name, glyph("events", 20), func(u ggui.UI) { m.eventsDialog(u, g.ID) })
	}
	switch {
	case g.Community && g.Asks:
		row(rolesKey, "Channels & Roles", glyph("browse", 20), m.OpenRoles)
	case g.Community && g.Follows:
		row(rolesKey, "Browse Channels", glyph("browse", 20), m.OpenRoles)
	}
	if g.Community && g.May&keeps != 0 {
		row(membersKey, "Members", glyph("members", 20), m.OpenMembers)
	}
	if own && runs {
		row(boostsKey, "Server Boosts", glyph("boost", 20), m.OpenBoosts)
	}
	if len(rows) > 0 {
		rows = append(rows, widget.Padding(ui.Divider(), max(m.shape.room()+1, 2*m.shape.rowPad()-1), m.shape.pad()-9, 0, m.shape.room()))
	}
	return rows
}

// loaded is something read from Discord for a page: still on its way,
// there, or failed.
type loaded[T any] struct {
	loading bool
	err     string
	got     T
}

// pageHead is over a page of a server: its icon and its name.
func pageHead(m *Model, icon ggui.Widget, title string) ggui.Widget {
	return widget.Box(widget.Row(icon, headerTitle(ggui.Const(title))).Gap(6).Align(widget.AlignCenter)).Height(headerHeight).Pad(0, 16, 0, m.shape.pad()+10)
}

// pageOf is a page that shows what load reads for the shown server.
func pageOf[T any](m *Model, title string, icon ggui.Widget, load func(context.Context, backend.Session, backend.ID) (T, error),
	body func(g backend.Guild, got *ggui.StateValue[loaded[T]]) ggui.Widget) ggui.Widget {
	return ggui.Component(func(ggui.Build) ggui.Widget {
		got := ggui.State(loaded[T]{loading: true}).WithEqual(func(a, b loaded[T]) bool { return false })
		var g backend.Guild
		ggui.RunAction(func(u ggui.UI) {
			g = m.shownGuild(u)
			s := m.session
			if s == nil {
				return
			}
			u.Async(g.ID, func(ctx context.Context, id backend.ID) (T, error) {
				ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
				defer cancel()
				return load(ctx, s, id)
			}, func(u ggui.UI, v T, err error) {
				next := loaded[T]{got: v}
				if err != nil {
					next.err = err.Error()
				}
				u.Set(got, next)
			})
		})
		return widget.Column(
			pageHead(m, icon, title),
			ui.Divider(),
			widget.Expanded(body(g, got)),
		).Stretch()
	})
}

// pageNote is what a page says while it has nothing to show.
func pageNote[T any](s loaded[T], what string) (ggui.Widget, bool) {
	switch {
	case s.loading:
		return widget.Center(widget.Row(ui.Spinner().Size(16).Name("Loading "+what), ui.Caption("Loading...")).Gap(8).Align(widget.AlignCenter)), true
	case s.err != "":
		return widget.Center(widget.Text("Could not load " + what + ": " + s.err).Size(14).Color(theme.Destructive)), true
	}
	return nil, false
}

// guidePage is Discord's Server Guide: the server, a welcome, what to do
// first and what is worth reading.
func guidePage(m *Model) ggui.Widget {
	return pageOf(m, "Server Guide", glyph("guide", 20).Color(subtleColor),
		func(ctx context.Context, s backend.Session, id backend.ID) (backend.Guide, error) {
			return s.Guide(ctx, id)
		},
		func(g backend.Guild, got *ggui.StateValue[loaded[backend.Guide]]) ggui.Widget {
			return ggui.View(got, func(s loaded[backend.Guide]) ggui.Widget {
				if note, ok := pageNote(s, "the server guide"); ok {
					return note
				}
				return guideBody(m, g, s.got)
			})
		})
}

func guideBody(m *Model, g backend.Guild, guide backend.Guide) ggui.Widget {
	// The banner is as wide as the page, and the rest a column in the
	// middle that begins over its lower edge.
	const face, over = 108.0, 50.0
	high := 103.0
	banner := widget.Box(widget.EmptyBox()).Height(high).Radius(16).Fill(theme.Sidebar)
	if g.BannerURL != "" {
		high = 160
		banner = widget.Box(widget.Column(widget.AsyncImage(g.BannerURL).Loader(loadImage).Height(high).Fit(ggui.FitCover).
			Placeholder(widget.Box(widget.EmptyBox()).Height(high).Fill(theme.Muted)).Alt("Server banner")).Stretch()).Radius(16).Clip()
	}
	name := []ggui.Widget{widget.Flexible(widget.Text(g.Name).Size(32).LineHeight(1.25).Weight(ggui.WeightSemibold).Color(strongColor).NoWrap().Ellipsis())}
	if g.Community {
		name = append(name, communityBadge(g, 24, strongColor, theme.Sidebar))
	}
	head := []ggui.Widget{widget.Expanded(widget.Row(name...).Gap(8).Align(widget.AlignCenter))}
	var to backend.Channel
	ggui.RunAction(func(u ggui.UI) { to = inviteTarget(u.Peek(m.Channels), 0) })
	if to.ID.Valid() {
		head = append(head, widget.Box(ui.Button("Invite", func(u ggui.UI) { m.inviteDialog(u, to) }).Secondary().Size(ui.ButtonLarge).Name("Invite to the server")).Width(100))
	}
	out := []ggui.Widget{
		widget.Row(widget.Box(serverFace(g.IconURL, g.Name, face-8, 26)).Pad(4).Radius(30).Fill(theme.Bg)),
		widget.Padding(widget.Row(head...).Gap(8).Align(widget.AlignCenter), 16, 0, 0, 0),
	}
	card := func(name string, act ggui.Action, parts ...ggui.Widget) ggui.Widget {
		return ui.ButtonWith(widget.Box(widget.Row(parts...).Gap(8).Align(widget.AlignCenter)).MinHeight(40), act).
			Variant(guideCard).Start().Pad(12, 20).Radius(8).Name(name)
	}
	mark := func(in ggui.Widget) ggui.Widget {
		return widget.Box(widget.Center(in)).Size(40, 40).Radius(20).Fill(theme.Sidebar)
	}
	titled := func(title, note string) ggui.Widget {
		lines := []ggui.Widget{boldLine(title)}
		if note != "" {
			lines = append(lines, widget.Text(note).Size(12).LineHeight(16.0/12).Color(hintColor).NoWrap().Ellipsis())
		}
		return widget.Expanded(widget.Column(lines...).Gap(2).Stretch())
	}
	// part is a heading with its cards.
	part := func(heading string, cards []ggui.Widget) {
		out = append(out, widget.Padding(widget.Column(append([]ggui.Widget{
			widget.Text(heading).Size(20).LineHeight(1.2).Weight(ggui.WeightSemibold).Color(strongColor)}, cards...)...).Gap(8).Stretch(), 16, 0))
	}
	gap := 32.0
	if guide.Welcome != "" {
		card, over := welcomeCard(m, g, guide, theme.Card)
		out = append(out, widget.Padding(card, gap-over, 0, 0, 0))
		gap = 0
	}
	if gap > 0 {
		out = append(out, widget.EmptyBox().Height(gap-16))
	}
	if len(guide.Actions) > 0 || g.Rules.Valid() {
		var cards []ggui.Widget
		for _, a := range guide.Actions {
			check := lucide.Circle.Icon().Size(24).Color(hintColor)
			if a.Done {
				check = lucide.CircleCheck.Icon().Size(24).Color(rgb(0x3d9e60))
			}
			var face ggui.Widget = mark(glyph("hash", 20).Color(subtleColor))
			if a.Emoji.Name != "" || a.Emoji.ID.Valid() {
				face = mark(emojiGlyph(a.Emoji, 24))
			}
			cards = append(cards, card(a.Title, func(u ggui.UI) { m.SelectChannel(u, a.ChannelID) },
				face, titled(a.Title, "#"+m.channelName(a.ChannelID)), check))
		}
		if g.Rules.Valid() {
			cards = append(cards, card("Read the rules", func(u ggui.UI) { m.SelectChannel(u, g.Rules) },
				mark(glyph("rules", 20).Color(subtleColor)), titled("Read the rules", "")))
		}
		part("Get Started", cards)
	}
	if len(guide.Resources) > 0 {
		var cards []ggui.Widget
		for _, r := range guide.Resources {
			cards = append(cards, card(r.Title, func(u ggui.UI) { m.SelectChannel(u, r.ChannelID) },
				mark(lucide.BookOpen.Icon().Size(20).Color(subtleColor)), titled(r.Title, r.Description),
				lucide.ChevronRight.Icon().Size(20).Color(subtleColor)))
		}
		part("Resources", cards)
	}
	column := widget.Padding(widget.Center(widget.Box(widget.Column(out...).Stretch()).MaxWidth(pageWidth)), high-over, 16, 32, 16)
	return widget.Scroll(widget.Padding(widget.Stack(column).Under(widget.Align(widget.Column(banner).Stretch()).Top()), 16, 16, 0, 16))
}

// guideCard is the look of a thing to do or to read.
var guideCard = buttonLook("guide-card", func(t *theme.Theme) ui.ButtonStyle {
	return ui.ButtonStyle{Fill: t.Card, Hover: t.Muted}
})

// channelsAndRolesPage is Discord's Channels & Roles: the server's questions, and
// its channels to look through.
func channelsAndRolesPage(m *Model) ggui.Widget {
	return pageOf(m, "Channels & Roles", glyph("browse", 20).Color(subtleColor),
		func(ctx context.Context, s backend.Session, id backend.ID) (backend.Onboarding, error) {
			return s.Onboarding(ctx, id)
		},
		func(g backend.Guild, got *ggui.StateValue[loaded[backend.Onboarding]]) ggui.Widget {
			tab := ggui.State(0)
			var heads []ggui.Widget
			for i, name := range []string{"Customize", "Browse Channels"} {
				heads = append(heads, ggui.View(ggui.Equal(tab, i), func(on bool) ggui.Widget {
					ink, line := color.Color(subtleColor), color.Color(color.Transparent)
					if on {
						ink, line = brandInk, brandInk
					}
					label := []ggui.Widget{widget.Text(name).Style(line18).Weight(ggui.WeightSemibold).Color(ink).NoWrap()}
					if i == 1 {
						label = append(label, m.channelCount())
					}
					return widget.Stack(ui.ButtonWith(widget.Box(widget.Row(label...).Gap(8).Align(widget.AlignCenter)).Height(48), ggui.SetTo(tab, i)).
						Variant(bareRow).Pad(0).Radius(4).Name(name).Selected(on)).
						Over(widget.Align(widget.Column(widget.EmptyBox().Height(2).Fill(line)).Stretch()).Bottom(), ggui.EdgeInsets{})
				}))
			}
			bar := widget.Padding(widget.Stack(widget.Row(append(heads, widget.Spacer())...).Gap(48)).
				Over(widget.Align(widget.Column(widget.EmptyBox().Height(1).Fill(theme.InputBorder)).Stretch()).Bottom(), ggui.EdgeInsets{}), 16, 32, 0, 32)
			body := ggui.View(tab, func(at int) ggui.Widget {
				if at == 1 {
					return browseChannels(m, g)
				}
				return ggui.View(got, func(s loaded[backend.Onboarding]) ggui.Widget {
					if note, ok := pageNote(s, "the server's questions"); ok {
						return widget.Box(note).Height(160)
					}
					if len(s.got.Prompts) == 0 {
						return nothingToCustomize(ggui.SetTo(tab, 1))
					}
					return widget.Scroll(widget.Padding(customizeBody(m, g, got, s.got), 32, 40, 32, 32))
				})
			})
			return widget.Column(bar, widget.Expanded(body)).Stretch()
		})
}

// nothingToCustomize is in place of the questions of a server that has
// none, and browse leads to its channels.
func nothingToCustomize(browse ggui.Action) ggui.Widget {
	spark := func(size float64, c color.Color) ggui.Widget {
		return widget.SVGFrom(art("spark")).Size(size, size).Color(c)
	}
	mark := widget.Box(widget.Stack(
		widget.Center(widget.Box(widget.Center(glyph("shield-user", 40).Color(subtleColor))).Size(64, 64).Radius(32).Fill(theme.Sidebar)),
		widget.Align(spark(18, color.NRGBA{0xff, 0xc6, 0x2b, 0xff})).Bottom().Left(),
		widget.Align(spark(20, color.NRGBA{0x3d, 0xd6, 0x6c, 0xff})).Top().Right(),
	)).Size(104, 80)
	return widget.Box(widget.Center(widget.Column(
		mark,
		widget.Padding(widget.Text("There are no customization options yet.").Size(16).LineHeight(1.25).Weight(ggui.WeightSemibold).Color(strongColor), 16, 0, 4, 0),
		widget.RichText(widget.Span("You can add and remove channels from "),
			widget.Span("Browse Channels").Name("Browse Channels instead").Color(linkColor).OnTap(func() { ggui.RunAction(browse) }), widget.Span(".")).
			Style(line18).Color(theme.PopoverFg),
	).Align(widget.AlignCenter))).Fill(theme.Popover)
}

// customizeBody is the server's questions with what the account chose.
// Choosing tells Discord at once, as in Discord.
func customizeBody(m *Model, g backend.Guild, got *ggui.StateValue[loaded[backend.Onboarding]], o backend.Onboarding) ggui.Widget {
	title := "Customization Questions"
	if len(o.Prompts) == 1 {
		title = "Customization Question"
	}
	out := []ggui.Widget{widget.Column(
		boldLine(title),
		widget.Text("Answer questions to get access to more channels and roles.").Size(12).LineHeight(16.0/12).Color(hintColor),
	).Stretch()}
	pick := func(p backend.Prompt, option backend.ID) ggui.Action {
		return func(u ggui.UI) {
			before := o.Chosen
			next := o
			next.Chosen = o.Pick(p, option)
			u.Set(got, loaded[backend.Onboarding]{got: next})
			s := m.session
			m.port.Post(func(u ggui.UI) {
				u.Async(next.Chosen, func(ctx context.Context, chosen []backend.ID) (struct{}, error) {
					ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
					defer cancel()
					return struct{}{}, s.SetOnboarding(ctx, g.ID, o, chosen)
				}, func(u ggui.UI, _ struct{}, err error) {
					if err == nil || m.session != s {
						return
					}
					m.complain(u, "Your answer was not saved", err)
					// What Discord still has.
					if now := u.Peek(got); slices.Equal(now.got.Chosen, next.Chosen) {
						now.got.Chosen = before
						u.Set(got, now)
					}
				})
			})
		}
	}
	for _, p := range o.Prompts {
		cards := make([]ggui.Widget, len(p.Options))
		for i, opt := range p.Options {
			on := slices.Contains(o.Chosen, opt.ID)
			parts := []ggui.Widget{}
			if opt.Emoji.Name != "" || opt.Emoji.ID.Valid() {
				parts = append(parts, emojiGlyph(opt.Emoji, 24))
			}
			text := []ggui.Widget{widget.Text(opt.Title).Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).Color(strongColor).NoWrap().Ellipsis()}
			if opt.Description != "" {
				text = append(text, widget.Text(opt.Description).Size(12).LineHeight(16.0/12).Color(hintColor).NoWrap().Ellipsis())
			}
			parts = append(parts, widget.Expanded(widget.Column(text...).Gap(2).Stretch()))
			box := widget.Box(ui.ButtonWith(widget.Row(parts...).Gap(12).Align(widget.AlignCenter), pick(p, opt.ID)).
				Variant(bareRow).Start().Pad(13, 17).Radius(12).Selected(on).Name("Option "+opt.Title)).Radius(12).Fill(promptFill).Border(1, theme.Border)
			cards[i] = box
			if on {
				// What is chosen has its check over its corner.
				box.Fill(promptChosen).Border(1, blurple)
				check := widget.Box(widget.Center(lucide.Check.Icon().Size(12).Color(color.White))).Size(20, 20).Radius(10).Fill(blurple)
				cards[i] = widget.Stack(box).Over(widget.Transform(widget.Align(check).Right().Top()).Offset(ggui.Pt(9, -9)), ggui.EdgeInsets{})
			}
		}
		// Two cards beside each other, as in Discord.
		grid := make([]ggui.Widget, 0, (len(cards)+1)/2)
		for i := 0; i < len(cards); i += 2 {
			right := ggui.Widget(widget.EmptyBox())
			if i+1 < len(cards) {
				right = cards[i+1]
			}
			grid = append(grid, widget.Row(widget.Expanded(cards[i]), widget.Expanded(right)).Gap(8))
		}
		hint := "Choose all that apply."
		if p.Single {
			hint = "Choose one."
		}
		if p.Required {
			hint += " Required."
		}
		out = append(out, widget.Box(widget.Column(
			boldLine(p.Title),
			widget.Column(grid...).Gap(8).Stretch(),
			widget.Text(hint).Size(12).LineHeight(16.0/12).Color(hintColor),
		).Gap(16).Stretch()).Pad(16).Radius(8).Fill(theme.Card).Border(1, theme.Border))
	}
	return widget.Column(out...).Gap(16).Stretch()
}

// promptFill is the ground of an answer to a question, and promptChosen of
// one that is chosen.
var (
	promptFill   = color.NRGBA{0x99, 0x99, 0x99, 20}
	promptChosen = color.NRGBA{0x58, 0x65, 0xf2, 31}
)

// browseChannels lists the server's channels under their categories, to
// tick those to have listed, with a field that narrows them down.
func browseChannels(m *Model, g backend.Guild) ggui.Widget {
	query := ggui.State("")
	type shown struct {
		guild    backend.Guild
		channels []backend.Channel
		query    string
	}
	list := ggui.Derived(func(r ggui.Read) shown {
		r.Get(m.Guilds)
		return shown{m.guildNow(g.ID), r.Get(m.Channels), strings.ToLower(strings.TrimSpace(r.Get(query)))}
	}).WithEqual(func(a, b shown) bool {
		return a.query == b.query && a.guild == b.guild && slices.Equal(a.channels, b.channels)
	})
	search := inField(12, 12, lucide.Search.Icon().Size(16).Color(theme.Fg),
		widget.Expanded(widget.TextInput(query).Name("Search Channels").Placeholder("Search Channels").Style(ggui.TextStyle{Size: 16})))
	top := []ggui.Widget{widget.Expanded(search)}
	if g.May.Has(backend.MayManageChannels) {
		top = append(top, ui.ButtonWith(widget.Row(lucide.Plus.Icon().Size(20), widget.Text("Create").Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).NoWrap()).
			Gap(4).Align(widget.AlignCenter), func(u ggui.UI) { m.newChannelDialog(u, g.ID, 0) }).Size(ui.ButtonLarge).Name("Create a channel"))
	}
	rows := ggui.View(list, func(s shown) ggui.Widget {
		var out, group []ggui.Widget
		every := listsAll(s.guild, s.channels)
		var in backend.Channel
		flush := func() {
			if len(group) == 0 {
				return
			}
			parts := make([]ggui.Widget, 0, 2*len(group))
			for i, row := range group {
				if i > 0 {
					parts = append(parts, ui.Divider())
				}
				parts = append(parts, row)
			}
			name := "Uncategorized"
			if in.ID.Valid() {
				name = in.Name
			}
			head := []ggui.Widget{widget.Expanded(widget.Text(name).Size(20).LineHeight(1.2).Weight(ggui.WeightMedium).Color(strongColor).NoWrap().Ellipsis())}
			if in.ID.Valid() {
				id, on := in.ID, in.Followed
				head = append(head, widget.Text("Follow Category").Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).Color(strongColor).NoWrap(), widget.EmptyBox().Width(24),
					toggle("Follow "+name, ggui.Bind(func(ggui.Read) bool { return on }, func(u ggui.UI, v bool) { m.followChannel(u, g.ID, id, v) }), nil))
			}
			out = append(out,
				widget.Padding(widget.Box(widget.Row(head...).Align(widget.AlignCenter)).Height(24), 16, 0, 8, 0),
				widget.Box(widget.Column(parts...).Stretch()).Radius(8).Fill(panelFill).Border(1, theme.Border).Clip())
			group = nil
		}
		for _, c := range s.channels {
			switch {
			case c.Kind == backend.KindCategory:
				flush()
				in = c
				continue
			case c.Kind == backend.KindThread || !c.Kind.Opens():
				continue
			case s.query != "" && !strings.Contains(strings.ToLower(c.Name), s.query):
				continue
			}
			fixed := in.Followed && c.ParentID == in.ID
			group = append(group, m.browsedRow(g, c, every || fixed || c.Followed, fixed))
		}
		flush()
		if len(out) == 0 {
			return widget.Padding(widget.Text("No channel is named so.").Size(14).Color(theme.MutedFg), 16, 0)
		}
		if s.query == "" {
			out = append([]ggui.Widget{chooseNote(m)}, out...)
		}
		return widget.Column(out...).Stretch()
	})
	return widget.Column(widget.Padding(widget.Row(top...).Gap(16).Align(widget.AlignCenter), 16, 32, 0, 16),
		widget.Expanded(widget.Scroll(widget.Padding(rows, 0, 32, 32, 16)))).Stretch()
}

// firstLine is a text up to where its first line ends.
func firstLine(s string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(s), "\n")
	return line
}

// welcomeCard is the welcome of a guide, and how far the picture of who says
// it looks over its edge.
func welcomeCard(m *Model, g backend.Guild, guide backend.Guide, fill color.Color) (ggui.Widget, float64) {
	// Discord writes the reader's name where the welcome asks for it.
	var me backend.User
	ggui.RunAction(func(u ggui.UI) { me = u.Peek(m.Me) })
	var words []widget.TextSpan
	for i, text := range strings.Split(guide.Welcome, "[@username]") {
		if i > 0 {
			words = append(words, widget.Span("@"+me.Name).Weight(ggui.WeightSemibold))
		}
		words = append(words, widget.Span(text))
	}
	said := ggui.Widget(widget.RichText(words...).Size(16).LineHeight(1.25).Weight(ggui.WeightMedium))
	by := guide.WelcomeBy
	if !by.ID.Valid() {
		return widget.Box(said).Pad(16).Radius(8).Fill(fill), 0
	}
	who := []ggui.Widget{widget.Flexible(widget.Text(by.Name).Style(line18).Weight(ggui.WeightSemibold).Color(strongColor).NoWrap().Ellipsis())}
	if g.Owned && by.ID == me.ID {
		who = append(who, ui.Tooltip(glyph("crown", 12).Color(theme.Var("crown")), "Server Owner"))
	}
	box := widget.Box(widget.Column(
		widget.Padding(widget.Row(who...).Gap(4).Align(widget.AlignCenter), 4, 0, 10, 58), said,
	).Stretch()).Pad(0, 16, 16, 16).Radius(8).Fill(fill)
	return widget.Stack(widget.Padding(box, 20, 0, 0, 0)).
		Over(widget.Align(widget.Padding(picture(by.AvatarURL, by.Name, 48, 24), 0, 0, 0, 20)).Left().Top()), 20
}

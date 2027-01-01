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
// and to its channels and roles, where it has them.
func pageRows(m *Model, g backend.Guild, shownKey ggui.Source[string]) []ggui.Widget {
	var rows []ggui.Widget
	row := func(key, name string, icon ggui.Widget, act ggui.Action) {
		shown := ggui.Equal(shownKey, key)
		rows = append(rows, listRow(name, shown, false, widget.Row(
			widget.Box(widget.Center(icon)).Size(20, m.shape.rowHeight()), widget.Expanded(widget.Text(name).Size(textSize).Weight(ggui.WeightMedium).NoWrap().Ellipsis()),
		).Gap(8).Align(widget.AlignCenter), act).Pad(0, 8))
	}
	own := g.ID.Valid() && g.ID != backend.Home
	if own && g.BoostBar && g.Boosts > 0 {
		rows = append(rows, boostBar(m, g.Boosts))
	}
	if g.Guided {
		row(guideKey, "Server Guide", glyph("guide", 20), m.OpenGuide)
	}
	if own {
		// Events open over the channel, as Discord's do: the row is never
		// the one shown.
		row("events", "Events", glyph("events", 20), func(u ggui.UI) { m.eventsDialog(u, g.ID) })
	}
	if g.Community {
		row(rolesKey, "Channels & Roles", glyph("browse", 20), m.OpenRoles)
	}
	if own {
		row(boostsKey, "Server Boosts", glyph("boost", 20), m.OpenBoosts)
	}
	if len(rows) > 0 {
		rows = append(rows, widget.Padding(ui.Divider(), 9, 8, 0, 8))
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
			widget.Box(widget.Row(icon, headerTitle(ggui.Const(title))).Gap(8).Align(widget.AlignCenter)).Height(headerHeight).Pad(0, 16),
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

// centered keeps a page's column to the width Discord gives it.
func centered(w ggui.Widget) ggui.Widget {
	return widget.Scroll(widget.Padding(widget.Center(widget.Box(w).MaxWidth(pageWidth)), 16, 16, 32, 16))
}

// guidePage is Discord's Server Guide: the server, a welcome, what to do
// first and what is worth reading.
func guidePage(m *Model) ggui.Widget {
	return pageOf(m, "Server Guide", lucide.Signpost.Icon().Size(20).Color(subtleColor),
		func(ctx context.Context, s backend.Session, id backend.ID) (backend.Guide, error) {
			return s.Guide(ctx, id)
		},
		func(g backend.Guild, got *ggui.StateValue[loaded[backend.Guide]]) ggui.Widget {
			return ggui.View(got, func(s loaded[backend.Guide]) ggui.Widget {
				if note, ok := pageNote(s, "the server guide"); ok {
					return note
				}
				return centered(guideBody(m, g, s.got))
			})
		})
}

func guideBody(m *Model, g backend.Guild, guide backend.Guide) ggui.Widget {
	var banner ggui.Widget = widget.Box(widget.EmptyBox()).Height(160).Radius(16).Fill(blurple)
	if g.BannerURL != "" {
		banner = widget.Box(widget.Column(widget.AsyncImage(g.BannerURL).Loader(loadImage).Height(160).Fit(ggui.FitCover).
			Placeholder(widget.Box(widget.EmptyBox()).Height(160).Fill(theme.Muted)).Alt("Server banner")).Stretch()).Radius(16).Clip()
	}
	head := []ggui.Widget{
		widget.Box(picture(g.IconURL, g.Name, 72, 20)).Pad(4).Radius(24).Fill(theme.Bg),
		widget.Expanded(widget.Text(g.Name).Size(28).Weight(ggui.WeightSemibold).Color(strongColor).NoWrap().Ellipsis()),
	}
	var to backend.Channel
	ggui.RunAction(func(u ggui.UI) { to = inviteTarget(u.Peek(m.Channels), 0) })
	if to.ID.Valid() {
		head = append(head, ui.Button("Invite", func(u ggui.UI) { m.inviteDialog(u, to) }).Secondary().Name("Invite to the server"))
	}
	out := []ggui.Widget{banner, widget.Row(head...).Gap(16).Align(widget.AlignCenter)}
	heading := func(text string) ggui.Widget {
		return widget.Padding(widget.Text(text).Size(20).Weight(ggui.WeightSemibold).Color(strongColor), 12, 0, 0, 0)
	}
	card := func(name string, act ggui.Action, parts ...ggui.Widget) ggui.Widget {
		return ui.ButtonWith(widget.Row(parts...).Gap(12).Align(widget.AlignCenter), act).
			Secondary().Start().Pad(12, 16).Radius(8).Name(name)
	}
	if guide.Welcome != "" {
		by := []ggui.Widget{}
		if guide.WelcomeBy.ID.Valid() {
			by = append(by, picture(guide.WelcomeBy.AvatarURL, guide.WelcomeBy.Name, 40, 20))
		}
		text := []ggui.Widget{}
		if guide.WelcomeBy.ID.Valid() {
			text = append(text, widget.Text(guide.WelcomeBy.Name).Size(14).Weight(ggui.WeightSemibold).Color(strongColor))
		}
		// Discord writes the reader's name where the welcome asks for it.
		var me backend.User
		ggui.RunAction(func(u ggui.UI) { me = u.Peek(m.Me) })
		text = append(text, widget.Text(strings.ReplaceAll(guide.Welcome, "[@username]", "@"+me.Name)).Size(16))
		out = append(out, widget.Box(widget.Row(append(by, widget.Expanded(widget.Column(text...).Gap(2).Stretch()))...).Gap(12).Align(widget.AlignStart)).
			Pad(16).Radius(8).Fill(theme.Card).Border(1, theme.Border))
	}
	if len(guide.Actions) > 0 {
		out = append(out, heading("Get Started"))
		for _, a := range guide.Actions {
			var mark ggui.Widget = lucide.Circle.Icon().Size(22).Color(theme.MutedFg)
			if a.Done {
				mark = lucide.CircleCheck.Icon().Size(22).Color(rgb(0x23a55a))
			}
			parts := []ggui.Widget{}
			if a.Emoji.Name != "" || a.Emoji.ID.Valid() {
				parts = append(parts, emojiGlyph(a.Emoji, 36))
			}
			parts = append(parts, widget.Expanded(widget.Column(
				widget.Text(a.Title).Size(16).Weight(ggui.WeightSemibold).Color(strongColor),
				widget.Text("#"+m.channelName(a.ChannelID)).Size(12).Color(theme.MutedFg).NoWrap().Ellipsis(),
			).Gap(2).Stretch()), mark)
			out = append(out, card(a.Title, func(u ggui.UI) { m.SelectChannel(u, a.ChannelID) }, parts...))
		}
	}
	if len(guide.Resources) > 0 {
		out = append(out, heading("Resources"))
		for _, r := range guide.Resources {
			text := []ggui.Widget{widget.Text(r.Title).Size(16).Weight(ggui.WeightSemibold).Color(strongColor)}
			if r.Description != "" {
				text = append(text, widget.Text(r.Description).Size(14).Color(theme.MutedFg))
			}
			out = append(out, card(r.Title, func(u ggui.UI) { m.SelectChannel(u, r.ChannelID) },
				lucide.BookOpen.Icon().Size(24).Color(theme.MutedFg),
				widget.Expanded(widget.Column(text...).Gap(2).Stretch()),
				lucide.ChevronRight.Icon().Size(18).Color(theme.MutedFg)))
		}
	}
	return widget.Column(out...).Gap(8).Stretch()
}

// channelsAndRolesPage is Discord's Channels & Roles: the server's questions, and
// its channels to look through.
func channelsAndRolesPage(m *Model) ggui.Widget {
	return pageOf(m, "Channels & Roles", glyph("browse", 20).Color(subtleColor),
		func(ctx context.Context, s backend.Session, id backend.ID) (backend.Onboarding, error) {
			return s.Onboarding(ctx, id)
		},
		func(g backend.Guild, got *ggui.StateValue[loaded[backend.Onboarding]]) ggui.Widget {
			customize := ggui.View(got, func(s loaded[backend.Onboarding]) ggui.Widget {
				if note, ok := pageNote(s, "the server's questions"); ok {
					return widget.Box(note).Height(160)
				}
				return centered(customizeBody(m, g, got, s.got))
			})
			return widget.Padding(ui.Tabs(ggui.State(0),
				ui.Tab("Customize", customize),
				ui.Tab("Browse Channels", browseChannels(m)),
			).Line(), 8, 0, 0, 0)
		})
}

// customizeBody is the server's questions with what the account chose.
// Choosing tells Discord at once, as in Discord.
func customizeBody(m *Model, g backend.Guild, got *ggui.StateValue[loaded[backend.Onboarding]], o backend.Onboarding) ggui.Widget {
	out := []ggui.Widget{widget.Column(
		widget.Text("Customization Questions").Size(16).Weight(ggui.WeightSemibold).Color(strongColor),
		widget.Text("Answer questions to get access to more channels and roles.").Size(12).Color(theme.MutedFg),
	).Gap(2).Stretch()}
	if len(o.Prompts) == 0 {
		out = append(out, widget.Text("This server asks nothing.").Size(14).Color(theme.MutedFg))
	}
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
			text := []ggui.Widget{widget.Text(opt.Title).Size(16).Weight(ggui.WeightMedium).Color(strongColor).NoWrap().Ellipsis()}
			if opt.Description != "" {
				text = append(text, widget.Text(opt.Description).Size(12).Color(theme.MutedFg).NoWrap().Ellipsis())
			}
			parts = append(parts, widget.Expanded(widget.Column(text...).Gap(2).Stretch()))
			edge := color.Color(theme.Border)
			if on {
				parts = append(parts, lucide.CircleCheck.Icon().Size(20).Color(blurple))
				edge = blurple
			}
			cards[i] = widget.Box(ui.ButtonWith(widget.Row(parts...).Gap(12).Align(widget.AlignCenter), pick(p, opt.ID)).
				Ghost().Start().Pad(12, 12).Radius(8).Selected(on).Name("Option "+opt.Title)).Radius(8).Fill(theme.Bg).Border(1, edge)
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
			widget.Text(p.Title).Size(16).Weight(ggui.WeightSemibold).Color(strongColor),
			widget.Column(grid...).Gap(8).Stretch(),
			widget.Text(hint).Size(12).Color(theme.MutedFg),
		).Gap(12).Stretch()).Pad(16).Radius(8).Fill(theme.Card).Border(1, theme.Border))
	}
	return widget.Column(out...).Gap(16).Stretch()
}

// browseChannels lists the server's channels under their categories, with
// a field that narrows them down. One opens when tapped.
func browseChannels(m *Model) ggui.Widget {
	query := ggui.State("")
	type shown struct {
		channels []backend.Channel
		query    string
	}
	list := ggui.Combine(m.Channels, query, func(chs []backend.Channel, q string) shown {
		return shown{chs, strings.ToLower(strings.TrimSpace(q))}
	}).WithEqual(func(a, b shown) bool { return a.query == b.query && slices.Equal(a.channels, b.channels) })
	search := widget.Box(widget.Row(
		lucide.Search.Icon().Size(16).Color(theme.MutedFg),
		widget.Expanded(widget.TextInput(query).Name("Search Channels").Placeholder("Search Channels").Style(ggui.TextStyle{Size: 16})),
	).Gap(8).Align(widget.AlignCenter)).Height(40).Pad(0, 12).Radius(8).Fill(theme.Bg).Border(1, theme.Border)
	rows := ggui.View(list, func(s shown) ggui.Widget {
		var out, group []ggui.Widget
		heading := "Uncategorized"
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
			out = append(out,
				widget.Padding(widget.Text(heading).Size(18).Weight(ggui.WeightSemibold).Color(strongColor), 8, 0, 0, 0),
				widget.Box(widget.Column(parts...).Stretch()).Radius(8).Border(1, theme.Border).Clip())
			group = nil
		}
		for _, c := range s.channels {
			switch {
			case c.Kind == backend.KindCategory:
				flush()
				heading = c.Name
				continue
			case c.Kind == backend.KindThread || !c.Kind.Opens():
				continue
			case s.query != "" && !strings.Contains(strings.ToLower(c.Name), s.query):
				continue
			}
			text := []ggui.Widget{widget.Row(
				channelIcon(c.Kind).Size(18).Color(theme.MutedFg),
				widget.Flexible(widget.Text(c.Name).Size(16).Weight(ggui.WeightSemibold).Color(strongColor).NoWrap().Ellipsis()),
			).Gap(8).Align(widget.AlignCenter)}
			if c.Topic != "" {
				text = append(text, widget.Text(firstLine(c.Topic)).Size(12).Color(theme.MutedFg).NoWrap().Ellipsis())
			}
			group = append(group, ui.ButtonWith(widget.Row(
				widget.Expanded(widget.Column(text...).Gap(2).Stretch()),
				lucide.ChevronRight.Icon().Size(16).Color(theme.MutedFg),
			).Gap(8).Align(widget.AlignCenter), func(u ggui.UI) { m.SelectChannel(u, c.ID) }).
				Ghost().Start().Pad(10, 12).Radius(0).Name("Browse "+c.Name))
		}
		flush()
		if len(out) == 0 {
			return widget.Padding(widget.Text("No channel is named so.").Size(14).Color(theme.MutedFg), 16, 0)
		}
		return widget.Column(out...).Gap(8).Stretch()
	})
	return widget.Scroll(widget.Padding(widget.Column(search, rows).Gap(8).Stretch(), 16, 16, 32, 16))
}

// firstLine is a text up to where its first line ends.
func firstLine(s string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(s), "\n")
	return line
}

package app

import (
	"context"
	"image/color"
	"slices"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/icons"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// withCommunity is a page for a server that is a community, or for one that
// is not: once that changes the window opens anew, as its pages are others.
func withCommunity(m *Model, guild backend.ID, is bool, next string, page ggui.Widget) ggui.Widget {
	return ggui.Component(func(b ggui.Build) ggui.Widget {
		now := ggui.Map(m.Guilds, func(gs []backend.Guild) bool {
			return slices.ContainsFunc(gs, func(g backend.Guild) bool { return g.ID == guild && g.Community })
		})
		b.Watch(now, func(u ggui.UI, on bool) ggui.Cleanup {
			if on != is {
				m.port.Post(func(u ggui.UI) {
					m.shutSettings(u)
					m.serverSettingsAt(u, guild, next)
				})
			}
			return nil
		})
		return page
	})
}

// communityPage offers to make a server a community.
func communityPage(m *Model, guild backend.ID) ggui.Widget {
	point := func(icon *icons.Glyph, ink color.Color, title string, note ...widget.TextSpan) ggui.Widget {
		return widget.Expanded(widget.Box(widget.Column(
			widget.Row(widget.Box(widget.Center(icon.Icon().Size(24).Color(ink))).Size(40, 40).Radius(20).Fill(theme.Sidebar)),
			widget.Padding(boldLine(title), 16, 0, 8, 0),
			saidText(note...),
		).Stretch()).Pad(16).MinHeight(190).Radius(8).Fill(theme.Bg))
	}
	middle := func(text string, size, line float64, weight ggui.FontWeight, ink color.Color) ggui.Widget {
		return widget.Row(widget.Expanded(widget.Text(text).Size(size).LineHeight(line / size).Weight(weight).Color(ink).Align(.5)))
	}
	return widget.Column(
		widget.Column(
			widget.Box(widget.Center(glyph("towers", 120).Color(blurple))).Height(236),
			widget.Padding(middle("Are you building a Community?", 24, 32, ggui.WeightSemibold, strongColor), 20, 0, 8, 0),
			middle("Convert to a Community Server to access additional administrative tools that help you moderate and grow your server.", 16, 20, ggui.WeightRegular, theme.Fg),
			widget.Padding(widget.Center(ui.Button("Enable Community", func(u ggui.UI) { m.communityDialog(u, guild) }).Size(ui.ButtonLarge).Name("Enable Community server")), 16, 0, 0, 0),
		).Stretch(),
		thinRule(),
		widget.Column(
			middle("Community Servers are larger spaces where people with shared interests can come together.", 14, 18, ggui.WeightRegular, theme.Fg),
			middle("Enabling Community does not make your server visible on Server Discovery.", 14, 18, ggui.WeightRegular, theme.Fg),
		).Gap(8).Stretch(),
		widget.Row(
			point(lucide.TrendingUp, rgb(0x3d9e60), "Grow your community", widget.Span("Apply to be in "), widget.Span("Server Discovery").Weight(ggui.WeightSemibold).Color(strongColor),
				widget.Span(" so more people can find your server directly on Discord.")),
			point(lucide.ChartLine, blurple, "Keep members engaged", widget.Span("Access tools like "), widget.Span("Server Insights").Weight(ggui.WeightSemibold).Color(strongColor),
				widget.Span(" that can better help you moderate and keep your server engaged.")),
			point(lucide.Info, rgb(0xf0585a), "Stay informed", widget.Span("Get direct updates about new features built for communities from Discord.")),
		).Gap(16).Align(widget.AlignStart),
	).Gap(32).Stretch()
}

// communityDialog makes a server a community, in the steps of Discord.
func (m *Model) communityDialog(u ggui.UI, guild backend.ID) {
	const start, safe, basics, defaults, last = 0, 1, 2, 3, 4
	const width = 480.0
	var shown ggui.OverlayHandle
	step, agreed, busy := ggui.State(start), ggui.State(false), ggui.State(false)
	// The channel to be made has an ID of its own among those to choose.
	const fresh backend.ID = 1
	rules, updates := ggui.State(fresh), ggui.State(backend.ID(0))
	finish := func(u ggui.UI) {
		c := backend.CommunityStart{Rules: u.Peek(rules), Updates: u.Peek(updates)}
		c.NewRules, c.NewUpdates = c.Rules == fresh, c.Updates == fresh
		if c.NewRules {
			c.Rules = 0
		}
		if c.NewUpdates {
			c.Updates = 0
		}
		u.Set(busy, true)
		m.attempt(func(ctx context.Context, s backend.Session) error { return s.EnableCommunity(ctx, guild, c) }, func(u ggui.UI, err error) {
			u.Set(busy, false)
			if err != nil {
				m.complain(u, "The server was not changed", err)
				return
			}
			shown.Dismiss()
		})
	}
	small := func(spans ...widget.TextSpan) ggui.Widget {
		return widget.RichText(spans...).Size(14).LineHeight(18.0 / 14).Color(subtleColor)
	}
	// point is a thing that is turned on, with what it does.
	point := func(note string, title ...widget.TextSpan) ggui.Widget {
		return widget.Row(
			widget.Padding(glyph("circle-check", 18).Color(rgb(0x45a366)), 1, 0, 0, 0),
			widget.Expanded(widget.Column(
				widget.RichText(title...).Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).Color(strongColor),
				widget.Text(note).Size(12).LineHeight(16.0/12).Color(subtleColor),
			).Gap(4).Stretch()),
		).Gap(8).Align(widget.AlignStart)
	}
	heading := func(title string) ggui.Widget {
		return widget.Text(title).Size(20).LineHeight(1.2).Weight(ggui.WeightSemibold).Color(strongColor)
	}
	choose := func(name string, chosen *ggui.StateValue[backend.ID]) ggui.Widget {
		ids, names := []backend.ID{fresh, 0}, map[backend.ID]string{fresh: "Create one for me", 0: "None"}
		for _, c := range m.session.Channels(guild) {
			if c.Kind == backend.KindText {
				ids = append(ids, c.ID)
				names[c.ID] = "#" + c.Name
			}
		}
		return tallSelect(ui.Select(chosen).Options(ids).Name(name).Format(func(id backend.ID) string { return names[id] }))
	}
	page := func(at int) (body ggui.Widget, next string) {
		switch at {
		case safe:
			return widget.Column(heading("Keep your community safe"),
				widget.Padding(widget.Text("To ensure user safety, Community Servers must have the following moderation settings enabled.").Size(16).LineHeight(1.25).Color(theme.Fg), 8, 0, 24, 0),
				point("To minimize spam, members of the server must have a verified email before they can send messages. This does not apply to members with roles.", widget.Span("Verified email required")),
				widget.Padding(point("Discord will automatically scan and delete media sent in this server that contain explicit content (excludes age-restricted channels).", widget.Span("Explicit Media Content Filter")), 12, 0, 0, 0),
			).Stretch(), "Enable"
		case basics:
			return widget.Column(heading("Set up the basics"),
				widget.Padding(widget.Text("Tell us which channel has your server rules and which channel we should send announcements to!").Size(16).LineHeight(1.25).Color(theme.Fg), 8, 0, 24, 0),
				fieldLabel("Rules or Guidelines Channel"),
				widget.Padding(small(widget.Span("Optionally select a channel for your server rules or guidelines, or choose None.")), 4, 0, 8, 0),
				choose("Rules or Guidelines Channel", rules),
				widget.Padding(fieldLabel("Community Updates Channel"), 16, 0, 4, 0),
				small(widget.Span("This is the channel where Discord will send relevant updates for Community admins and moderators. As some info might be sensitive, we recommend selecting a role-restricted channel.")),
				widget.Padding(widget.Column(choose("Community Updates Channel", updates)).Stretch(), 8, 0, 4, 0),
				widget.Text("Optional Without a moderator channel, raid alerts and lockdown notices won't be delivered.").Size(12).LineHeight(16.0/12).Color(hintColor),
			).Stretch(), "Next"
		case defaults:
			return widget.Column(heading("Update default settings"),
				widget.Padding(point("Because Community Servers tend to have a lot of people talking at once, defaulting Server Notifications for members to Mentions Only can help reduce members leaving. Members can always override this option.",
					widget.Span("Set default settings to Mentions Only")), 24, 0, 12, 0),
				point("This will remove the following permissions from the @everyone role: Administrator, Manage Server, Manage Channels, Manage Roles, Kick Members, Ban Members, Manage Messages, and Mention @everyone, @here, and All Roles.",
					widget.Span("Disable risky permissions for "), widget.Span("@everyone").Weight(ggui.WeightBold)),
			).Stretch(), "Enable"
		}
		return widget.Column(heading("One last step"),
			widget.Padding(fieldLabel("Follow the rules"), 24, 0, 4, 0),
			small(widget.Span("By setting your server as a Community Server, you agree that your server complies with our "),
				help("Community Server Guidelines", "360035969312"), widget.Span(". Learn more about "), help("Community Servers", "360047132851"), widget.Span(".")),
			widget.Padding(ggui.View(agreed, func(on bool) ggui.Widget {
				return ui.ButtonWith(widget.Row(checkMark(on), widget.Text("I agree and understand").Size(16).LineHeight(1.25).Color(strongColor)).Gap(12).Align(widget.AlignCenter),
					ggui.SetTo(agreed, !on)).Variant(bareRow).Start().Pad(0).Name("I agree and understand").Selected(on)
			}), 12, 0, 0, 0),
		).Stretch(), "Finish Setup"
	}
	shut := ui.ButtonWith(lucide.X.Icon().Size(20).Color(subtleColor), func(ggui.UI) { shown.Dismiss() }).Ghost().Pad(0).Radius(8).Name("Close")
	box := ggui.View(step, func(at int) ggui.Widget {
		var inner ggui.Widget
		if at == start {
			half := func(b *ui.ButtonWidget) ggui.Widget { return widget.Expanded(b.Size(ui.ButtonLarge)) }
			inner = widget.Column(
				widget.Box(widget.Center(glyph("towers", 104).Color(rgb(0x45a366)))).Height(152),
				widget.Padding(widget.Row(widget.Expanded(widget.Text("Enable Community").Size(24).LineHeight(1.25).Weight(ggui.WeightSemibold).Color(strongColor).Align(.5))), 16, 0, 8, 0),
				widget.Row(widget.Expanded(widget.Text("Community Servers are larger spaces built around shared interests. Enabling Community requires setting up safety settings, an Updates channel, and moderation settings.").
					Size(16).LineHeight(1.25).Color(theme.Fg).Align(.5))),
				widget.Padding(widget.Row(half(ui.Button("Cancel", func(ggui.UI) { shown.Dismiss() }).Secondary()), half(ui.Button("Get Started", ggui.SetTo(step, safe)))).Gap(8), 32, 0, 0, 0),
			).Stretch()
			inner = widget.Box(widget.Padding(inner, 24, 32, 32, 32)).
				Gradient(ggui.LinearGradient(1.2, ggui.GradientStop{Offset: 0, Color: color.NRGBA{0x24, 0x80, 0x46, 0xb4}},
					ggui.GradientStop{Offset: .5, Color: color.NRGBA{0x24, 0x80, 0x46, 0}}))
		} else {
			body, next := page(at)
			act := ggui.Action(ggui.SetTo(step, at+1))
			go_ := ui.Button(next, act).Size(ui.ButtonLarge).Name(next)
			if at == last {
				go_ = ui.Button(next, finish).Size(ui.ButtonLarge).Name(next).
					BindDisabled(ggui.Derived(func(r ggui.Read) bool { return r.Get(busy) || !r.Get(agreed) }))
			}
			inner = widget.Column(
				widget.Padding(widget.Row(widget.Stack(widget.EmptyBox().Size(120, 8).Radius(4).Fill(stopLine)).
					Over(widget.Align(widget.EmptyBox().Size(24*float64(at), 8).Radius(4).Fill(blurple)).Left())), 24, 24, 24, 24),
				widget.Flexible(widget.Scroll(widget.Padding(body, 0, 24))),
				widget.Padding(widget.Row(
					ui.ButtonWith(widget.Text("Back").Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).NoWrap(), ggui.SetTo(step, at-1)).Variant(plainLook).Pad(0).Name("Back"),
					widget.Spacer(), go_,
				).Align(widget.AlignCenter), 24),
			).Stretch()
		}
		return widget.Stack(widget.Box(widget.HugY(inner)).Width(width).Radius(12).Clip().Fill(theme.Card).Border(1, theme.Border).Shadow(liftShadow...)).
			Over(widget.Align(widget.Box(shut).Size(40, 40)).At(1, 0), ggui.EdgeInsets{Top: 9, Right: 9})
	})
	shown = present(u, "Enable Community", box)
}

// tongues are the languages a server can be in, as Discord names them.
var tongues = [][2]string{
	{"id", "Indonesian"}, {"da", "Danish"}, {"de", "German"}, {"en-GB", "English, UK"}, {"en-US", "English"}, {"es-ES", "Spanish"},
	{"es-419", "Spanish, LATAM"}, {"fr", "French"}, {"hr", "Croatian"}, {"it", "Italian"}, {"lt", "Lithuanian"}, {"hu", "Hungarian"},
	{"nl", "Dutch"}, {"no", "Norwegian"}, {"pl", "Polish"}, {"pt-BR", "Portuguese, Brazilian"}, {"ro", "Romanian, Romania"}, {"fi", "Finnish"},
	{"sv-SE", "Swedish"}, {"vi", "Vietnamese"}, {"tr", "Turkish"}, {"cs", "Czech"}, {"el", "Greek"}, {"bg", "Bulgarian"}, {"ru", "Russian"},
	{"uk", "Ukrainian"}, {"hi", "Hindi"}, {"th", "Thai"}, {"zh-CN", "Chinese, China"}, {"ja", "Japanese"}, {"zh-TW", "Chinese, Taiwan"}, {"ko", "Korean"},
}

// communitySettings are what only a community has to set.
func communitySettings(m *Model, guild backend.ID) ggui.Widget {
	return guildForm(m, guild, func(now *ggui.StateValue[backend.GuildSettings]) ggui.Widget {
		row := func(title, note string, control ggui.Widget) ggui.Widget {
			return widget.Row(widget.Expanded(widget.Column(fieldLabel(title), widget.Text(note).Style(plain18).Color(subtleColor)).Gap(4).Stretch()),
				widget.Box(widget.Column(control).Stretch()).Width(248)).Gap(24).Align(widget.AlignStart)
		}
		codes, names := []string{}, map[string]string{}
		for _, t := range tongues {
			codes, names[t[0]] = append(codes, t[0]), t[1]
		}
		rooms := []backend.ChannelKind{backend.KindText, backend.KindAnnouncement}
		rules := of(now, func(g backend.GuildSettings) backend.ID { return g.Rules }, func(g *backend.GuildSettings, v backend.ID) { g.Rules = v })
		updates := of(now, func(g backend.GuildSettings) backend.ID { return g.Updates }, func(g *backend.GuildSettings, v backend.ID) { g.Updates = v })
		safety := of(now, func(g backend.GuildSettings) backend.ID { return g.Safety }, func(g *backend.GuildSettings, v backend.ID) { g.Safety = v })
		language := of(now, func(g backend.GuildSettings) string { return g.Language }, func(g *backend.GuildSettings, v string) { g.Language = v })
		about := of(now, func(g backend.GuildSettings) string { return g.Description }, func(g *backend.GuildSettings, v string) { g.Description = v })
		return widget.Column(
			widget.Padding(pageTitle("Community Settings", ""), 0, 0, 8, 0),
			row("Rules or guidelines channel", "Please select the channel that hosts your rules. This channel will by default start from the top and will feature a special header.",
				channelSelect(m, guild, "Rules or guidelines channel", "None", rules, rooms...)),
			thinRule(),
			row("Community Updates Channel", "This is the channel where Discord will send relevant updates for Community admins and moderators. As some info might be sensitive, we recommend selecting a role-restricted channel.",
				widget.Column(channelSelect(m, guild, "Community Updates Channel", "None", updates, rooms...),
					widget.Text("Optional Without a moderator channel, raid alerts and lockdown notices won't be delivered.").Size(12).LineHeight(16.0/12).Color(hintColor)).Gap(8).Stretch()),
			thinRule(),
			row("Safety Notifications Channel", "This is the channel where Discord will send you important safety updates about your server. As some info might be sensitive, we recommend selecting a role-restricted channel.",
				channelSelect(m, guild, "Safety Notifications Channel", "Select...", safety, rooms...)),
			thinRule(),
			row("Server Primary Language", "This helps Discord customize features for you and your members.",
				tallSelect(ui.Select(language).Options(codes).Name("Server Primary Language").Format(func(c string) string { return names[c] }))),
			thinRule(),
			row("Server Description", "Describe your community. This description will be displayed in external embeds of this server's invite link.",
				areaBox(about, "Server Description", "Tell the world a bit about this server.", 104, 120)),
			thinRule(),
			widget.Row(
				widget.Expanded(widget.Column(fieldLabel("Disable Community"), widget.Text("This will remove specific features for Community Servers, like Server Discovery and Server Insights.").Style(plain18).Color(subtleColor)).Gap(4).Stretch()),
				ui.Button("Disable Community", func(u ggui.UI) {
					m.confirm(u, "Disable Community?", []widget.TextSpan{widget.Span("This will remove specific features for Community Servers, like Server Discovery and Server Insights.")}, "Disable", func(ggui.UI) {
						m.do("The server was not changed", func(ctx context.Context, s backend.Session) error { return s.DisableCommunity(ctx, guild) },
							nil)
					})
				}).Variant(dangerOutline).Size(ui.ButtonLarge).Name("Disable Community"),
			).Gap(24).Align(widget.AlignCenter),
		).Gap(24).Stretch()
	})
}

package app

import (
	"context"
	"image/color"
	"slices"
	"time"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/platform"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// sideRowOf is a choice of a dialog with its control at the right.
func sideRowOf(text, control ggui.Widget) ggui.Widget {
	return widget.Row(widget.Expanded(text), control).Gap(24).Align(widget.AlignStart)
}

// inList is whether id is in the list field leads to, or with without, that
// it is not.
func (m *Model) inList(field func(*backend.Privacy) *[]backend.ID, id backend.ID, without bool) ggui.Binding[bool] {
	return ggui.Bind(
		func(r ggui.Read) bool {
			p := r.Get(m.Privacy)
			return slices.Contains(*field(&p), id) != without
		},
		func(u ggui.UI, v bool) {
			m.SetPrivacy(u, func(p *backend.Privacy) {
				list := field(p)
				*list = slices.DeleteFunc(*list, func(at backend.ID) bool { return at == id })
				if v != without {
					*list = append(*list, id)
				}
			})
		})
}

// serverPrivacyDialog is what the members of one server may do.
func (m *Model) serverPrivacyDialog(u ggui.UI, g backend.Guild) {
	m.loadPrivacy(u)
	unknown := ggui.Map(m.Privacy, func(p backend.Privacy) bool { return !p.Known })
	row := func(title string, note []widget.TextSpan, on ggui.Binding[bool]) ggui.Widget {
		return sideRowOf(labelOf(title, noteOf(note...)), toggle(title, on, unknown))
	}
	rows := []ggui.Widget{
		row("Direct Messages", plain("Allow DMs from other members in this server"),
			m.inList(func(p *backend.Privacy) *[]backend.ID { return &p.NoDMs }, g.ID, true)),
		row("Message requests", learnMore("Filter messages from server members you may not know.", "7924992471191"),
			m.inList(func(p *backend.Privacy) *[]backend.ID { return &p.Unfiltered }, g.ID, true)),
		row("Share my activity", plain("Share activity information from games and connected apps I use, including when and how I engage."),
			m.inList(func(p *backend.Privacy) *[]backend.ID { return &p.Hidden }, g.ID, true)),
		row("Activity joining", learnMore("Allow users to join your activity in this server.", "7931156448919"),
			m.inList(func(p *backend.Privacy) *[]backend.ID { return &p.NoJoining }, g.ID, true)),
	}
	if g.Community {
		rows = append(rows, widget.RichText(widget.Span("Learn about enhanced safety measures in Community Servers "),
			web("here", "https://discord.com/safety/360043709612-our-policies"), widget.Span(".")).Size(14).LineHeight(18.0/14).Color(theme.Fg))
	}
	var shown ggui.OverlayHandle
	shown = modal{title: "Privacy Settings\u2014" + g.Name, width: 400, body: widget.Column(rows...).Gap(16).Stretch(),
		buttons: []*ui.ButtonWidget{ui.Button("Done", func(ggui.UI) { shown.Dismiss() })}}.show(u)
}

// serverNotifyDialog is all the account chose to be told of in a server.
func (m *Model) serverNotifyDialog(u ggui.UI, id backend.ID) {
	m.loadPrivacy(u)
	g := m.guildNow(id)
	now := ggui.Derived(func(r ggui.Read) backend.Guild {
		r.Get(m.Guilds)
		return m.guildNow(id)
	})
	muted := ggui.Map(now, func(g backend.Guild) bool { return g.Muted })
	notices := ggui.State(m.session.Notices(id))
	notice := func(field func(*backend.Notices) *bool) ggui.Binding[bool] {
		return ggui.Bind(func(r ggui.Read) bool {
			n := r.Get(notices)
			return *field(&n)
		}, func(u ggui.UI, v bool) {
			old := u.Peek(notices)
			n := old
			*field(&n) = v
			u.Set(notices, n)
			m.attempt(func(ctx context.Context, s backend.Session) error { return s.SetNotices(ctx, id, old, n) }, func(u ggui.UI, err error) {
				if err != nil {
					u.Set(notices, old)
					m.complain(u, "That setting was not saved", err)
				}
			})
		})
	}
	line := func() ggui.Widget { return widget.Box(ui.Divider()).Height(2) }
	parts := []ggui.Widget{
		sideRowOf(label("Mute "+g.Name, "Muting a server prevents unread indicators and notifications from appearing unless you are mentioned."),
			toggle("Mute "+g.Name, ggui.Bind(func(r ggui.Read) bool { return r.Get(muted) },
				func(u ggui.UI, v bool) { m.SetMuted(u, id, 0, backend.Mute{On: v}) }), nil)),
		ggui.If(muted, func() ggui.Widget { return widget.Padding(m.muteFor(id, now), 20, 0, 0, 0) }),
		widget.EmptyBox().Height(20), line(), widget.EmptyBox().Height(30),
		label("Server Notification Settings", ""), widget.EmptyBox().Height(16),
		m.levelChoice(id, now), widget.EmptyBox().Height(36), line(),
	}
	if g.Community && g.May&keeps != 0 {
		unknown := ggui.Map(m.Privacy, func(p backend.Privacy) bool { return !p.Known })
		parts = append(parts, widget.EmptyBox().Height(20),
			label("Community Activity Alerts", "Receive notifications for DM or join activity that exceeds usual numbers for your server."), widget.EmptyBox().Height(8),
			sideRowOf(label("In-app alerts", "A global bar that appears across the top of Discord when you are using it, regardless of what channel or server you're in at the time."),
				toggle("In-app alerts", m.inList(func(p *backend.Privacy) *[]backend.ID { return &p.NoAlertBar }, id, true), unknown)), widget.EmptyBox().Height(12),
			sideRowOf(label("Push notifications", "Sends to mobile or desktop devices when you are not using Discord."),
				toggle("Push notifications", m.inList(func(p *backend.Privacy) *[]backend.ID { return &p.NoAlertPush }, id, true), unknown)),
			widget.EmptyBox().Height(38), line())
	}
	strong := func(s string) widget.TextSpan { return widget.Span(s).Weight(ggui.WeightSemibold) }
	title := func(spans ...widget.TextSpan) ggui.Widget {
		return widget.Padding(widget.RichText(spans...).Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).Color(strongColor), 2, 0)
	}
	noLights := notice(func(n *backend.Notices) *bool { return &n.NoHighlights })
	mobile := notice(func(n *backend.Notices) *bool { return &n.Mobile })
	parts = append(parts, widget.EmptyBox().Height(20),
		sideRowOf(title(widget.Span("Suppress "), strong("@everyone"), widget.Span(" and "), strong("@here")),
			toggle("Suppress @everyone and @here", notice(func(n *backend.Notices) *bool { return &n.NoEveryone }), nil)),
		widget.EmptyBox().Height(16), line(), widget.EmptyBox().Height(16),
		sideRowOf(title(widget.Span("Suppress All Role @mentions")), toggle("Suppress All Role @mentions", notice(func(n *backend.Notices) *bool { return &n.NoRoles }), nil)),
		widget.EmptyBox().Height(16), line(), widget.EmptyBox().Height(16),
		// A muted server has none, and tells no phone.
		sideRowOf(label("Suppress Highlights", "Highlights provide occasional updates when your friends are chatting in busy servers, and more."),
			toggle("Suppress Highlights", ggui.Bind(func(r ggui.Read) bool { return r.Get(muted) || r.Get(noLights) }, func(u ggui.UI, v bool) { u.Set(noLights, v) }), muted)),
		widget.EmptyBox().Height(4),
		widget.RichText(web("Learn more about Highlights", helpURL+"/hc/en-us/articles/5304469213079")).Size(14).LineHeight(18.0/14),
		widget.EmptyBox().Height(16), line(), widget.EmptyBox().Height(16),
		sideRowOf(title(widget.Span("Mute New Events")), toggle("Mute New Events", notice(func(n *backend.Notices) *bool { return &n.NoEvents }), nil)),
		widget.EmptyBox().Height(16), line(), widget.EmptyBox().Height(16),
		sideRowOf(title(widget.Span("Mobile Push Notifications")),
			toggle("Mobile Push Notifications", ggui.Bind(func(r ggui.Read) bool { return !r.Get(muted) && r.Get(mobile) }, func(u ggui.UI, v bool) { u.Set(mobile, v) }), muted)),
		widget.EmptyBox().Height(30),
		m.notifyOverrides(id, now),
	)
	var shown ggui.OverlayHandle
	head := widget.Column(
		widget.Box(widget.Align(widget.Text("Notification Settings").Size(20).LineHeight(1.2).Weight(ggui.WeightSemibold).Color(strongColor)).Left()).Height(72).Pad(0, 24),
		ui.Divider()).Stretch()
	shown = modal{title: "Notification Settings", width: 480, head: head, body: widget.Column(parts...).Stretch(), over: 12, line: true,
		buttons: []*ui.ButtonWidget{ui.Button("Done", func(ggui.UI) { shown.Dismiss() })}}.show(u)
}

// muteFor is for how long a muted server is.
func (m *Model) muteFor(id backend.ID, now ggui.Readable[backend.Guild]) ggui.Widget {
	offered, names := make([]time.Duration, 0, len(muteTimes)), map[time.Duration]string{}
	for _, t := range muteTimes {
		offered, names[t.d] = append(offered, t.d), t.label
	}
	return setting("Mute duration", "", tallSelect(ui.Select(ggui.Bind(func(r ggui.Read) time.Duration {
		// Discord does not say what was chosen, but until when it lasts:
		// it was the shortest that reaches there.
		until := r.Get(now).MutedUntil
		if until.IsZero() {
			return 0
		}
		left := until.Sub(m.Now())
		for _, t := range muteTimes {
			if t.d >= left-time.Minute {
				return t.d
			}
		}
		return 0
	}, func(u ggui.UI, d time.Duration) { m.SetMuted(u, id, 0, backend.Mute{On: true, For: d}) })).
		Options(offered).Format(func(d time.Duration) string { return names[d] }).Name("Mute duration")))
}

// levelChoice is which messages of a server the account is told of.
func (m *Model) levelChoice(id backend.ID, now ggui.Readable[backend.Guild]) ggui.Widget {
	return ggui.View(ggui.Map(now, func(g backend.Guild) [2]any { return [2]any{g.Notify, g.Muted} }), func(at [2]any) ggui.Widget {
		level, muted := at[0].(backend.Notify), at[1].(bool)
		if level == backend.NotifyDefault {
			level = backend.NotifyAll
		}
		rows := make([]ggui.Widget, 0, 3)
		for _, n := range []backend.Notify{backend.NotifyAll, backend.NotifyMentions, backend.NotifyNothing} {
			text := []widget.TextSpan{widget.Span(n.String())}
			if n == backend.NotifyMentions {
				text = []widget.TextSpan{widget.Span("Only "), widget.Span("@mentions").Weight(ggui.WeightSemibold)}
			}
			row := ui.ButtonWith(widget.Row(radioMark(n == level), widget.RichText(text...).Size(16).LineHeight(1.25).Weight(ggui.WeightRegular).Color(theme.Fg)).Gap(12).Align(widget.AlignCenter),
				func(u ggui.UI) { m.SetNotify(u, id, 0, n) }).Variant(bareLook).Pad(0).Radius(4).Start().Name(n.String()).Selected(n == level)
			rows = append(rows, row.Disabled(muted))
		}
		out := ggui.Widget(widget.Column(rows...).Gap(16))
		if muted {
			out = widget.Opacity(out, .5)
		}
		return out
	})
}

// notifyOverrides are the channels of a server with levels of their own.
func (m *Model) notifyOverrides(id backend.ID, now ggui.Readable[backend.Guild]) ggui.Widget {
	// Those that were picked, and are not set to anything yet.
	picked, pick := ggui.State([]backend.ID(nil)).WithEqual(slices.Equal), ggui.State(backend.ID(0))
	type shown struct {
		guild    backend.Guild
		channels []backend.Channel
		picked   []backend.ID
	}
	all := ggui.Derived(func(r ggui.Read) shown {
		r.Get(m.Channels)
		s := shown{guild: r.Get(now), picked: r.Get(picked)}
		for _, c := range m.session.Channels(id) {
			if c.Kind != backend.KindThread && (c.Kind == backend.KindCategory || c.Kind.Opens()) {
				s.channels = append(s.channels, c)
			}
		}
		return s
	}).WithEqual(func(a, b shown) bool {
		return a.guild == b.guild && slices.Equal(a.channels, b.channels) && slices.Equal(a.picked, b.picked)
	})
	return ggui.View(all, func(s shown) ggui.Widget {
		names, held, in := map[backend.ID]string{}, map[backend.ID]int{}, map[backend.ID]backend.ID{}
		for _, c := range s.channels {
			names[c.ID], in[c.ID] = c.Name, c.ParentID
			held[c.ParentID]++
		}
		var offered []backend.ID
		var rows []ggui.Widget
		for _, c := range s.channels {
			if c.Kind == backend.KindCategory && held[c.ID] == 0 {
				continue
			}
			offered = append(offered, c.ID)
			if c.Muted || c.Notify != backend.NotifyDefault || slices.Contains(s.picked, c.ID) {
				under := "No Category"
				switch {
				case c.Kind == backend.KindCategory:
					under = countOf(held[c.ID], "channel")
				case names[c.ParentID] != "":
					under = "in " + names[c.ParentID]
				}
				rows = append(rows, m.overrideRow(s.guild, c, under, func(u ggui.UI) {
					u.Set(picked, slices.DeleteFunc(slices.Clone(u.Peek(picked)), func(at backend.ID) bool { return at == c.ID }))
				}))
			}
		}
		if len(rows) == 0 {
			rows = append(rows, widget.Box(widget.Center(widget.Opacity(widget.Text("Add a channel to override its default notification settings").
				Size(14).LineHeight(18.0/14).Weight(ggui.WeightSemibold).Color(theme.Fg), .6))).Height(58).Radius(3).Border(1, theme.Border).Dashed(4, 4))
		}
		head := func(s string) ggui.Widget {
			return widget.Box(widget.Align(widget.Text(s).Size(14).LineHeight(18.0/14).Weight(ggui.WeightMedium).Color(theme.Fg)).At(.5, 0)).Width(overrideCell)
		}
		box := ui.Combobox(ggui.Bind(func(r ggui.Read) backend.ID { return r.Get(pick) }, func(u ggui.UI, c backend.ID) {
			if c.Valid() && !slices.Contains(u.Peek(picked), c) {
				u.Set(picked, append(slices.Clone(u.Peek(picked)), c))
			}
		})).Options(offered).Name("Select a channel or category\u2026").Placeholder("Select a channel or category\u2026").Format(func(c backend.ID) string {
			if up := names[in[c]]; up != "" {
				return names[c] + "  " + up
			}
			return names[c]
		})
		return widget.Column(
			setting("Select a channel or category\u2026", "Add a channel to override its default notification settings", tallSelect(box)),
			widget.EmptyBox().Height(30),
			widget.Padding(widget.Row(widget.Expanded(widget.Text("Channel or Category").Size(14).LineHeight(18.0/14).Weight(ggui.WeightMedium).Color(theme.Fg)),
				head("All"), head("Mentions"), head("Nothing"), head("Mute")).Align(widget.AlignStart), 0, 0, 8, 8),
			widget.Column(rows...).Gap(8).Stretch(),
		).Stretch()
	})
}

// overrideCell is how wide the cell of a level is.
const overrideCell = 75

func (m *Model) overrideRow(g backend.Guild, c backend.Channel, under string, forget ggui.Action) ggui.Widget {
	level := c.Notify
	if level == backend.NotifyDefault {
		level = max(g.Notify, backend.NotifyAll)
	}
	cell := func(name string, on, off bool, act ggui.Action) ggui.Widget {
		box := ggui.Widget(ui.ButtonWith(checkMark(on), act).Variant(bareLook).Pad(0).Radius(4).Name(name).Selected(on).Disabled(off))
		if off {
			box = widget.Opacity(box, .5)
		}
		return widget.Box(widget.Center(box)).Size(overrideCell, 36)
	}
	at := func(n backend.Notify, name string) ggui.Widget {
		return cell(name+" for "+c.Name, !g.Muted && level == n, g.Muted, func(u ggui.UI) { m.SetNotify(u, g.ID, c.ID, n) })
	}
	mark := ggui.Widget(widget.EmptyBox().Width(20))
	if c.Kind != backend.KindCategory {
		mark = markOf(c, 20, channelColor)
	} else {
		mark = lucide.Folder.Icon().Size(20).Color(channelColor)
	}
	over := ggui.State(false)
	fill := ggui.Map(over, func(on bool) color.Color {
		if on {
			return rowTint
		}
		return color.Transparent
	})
	row := widget.Box(widget.Row(
		widget.Expanded(widget.Row(widget.Opacity(mark, .6), widget.Flexible(widget.Column(
			widget.Text(c.Name).Size(16).LineHeight(1.25).Weight(ggui.WeightSemibold).Color(strongColor).NoWrap().Ellipsis(),
			widget.Opacity(widget.Text(under).Size(12).LineHeight(16.0/12).Color(theme.Fg).NoWrap().Ellipsis(), .6),
		).Stretch())).Gap(14).Align(widget.AlignCenter)),
		at(backend.NotifyAll, "All messages"), at(backend.NotifyMentions, "Only @mentions"), at(backend.NotifyNothing, "Nothing"),
		cell("Mute "+c.Name, c.Muted, false, func(u ggui.UI) { m.SetMuted(u, g.ID, c.ID, backend.Mute{On: !c.Muted}) }),
	).Align(widget.AlignCenter)).Height(56).Pad(0, 0, 0, 10).Radius(8).BindFill(fill)
	shut := ui.ButtonWith(lucide.CircleX.Icon().Size(16).Color(subtleColor), func(u ggui.UI) {
		forget(u)
		if c.Notify != backend.NotifyDefault {
			m.SetNotify(u, g.ID, c.ID, backend.NotifyDefault)
		}
		if c.Muted {
			m.SetMuted(u, g.ID, c.ID, backend.Mute{})
		}
	}).Variant(bareLook).Pad(0).Radius(8).Name("Remove notification override for " + c.Name)
	return widget.Within(widget.Stack(row).Over(widget.Align(dimmed(shut, 0, over)).At(1, 0), ggui.EdgeInsets{Top: -8, Right: -8})).
		OnHover(func(in bool) { ggui.RunAction(ggui.SetTo(over, in)) })
}

// reportRaidDialog tells Discord that a server is being raided.
func (m *Model) reportRaidDialog(u ggui.UI, guild backend.ID) {
	kinds := []string{"Spamming channels", "Spamming DMs", "Spamming mentions", "Nothing yet, but suspicious new members", "Changing server and channel settings"}
	rows := make([]ggui.Widget, len(kinds))
	for i, kind := range kinds {
		on := ggui.State(false)
		rows[i] = ggui.View(on, func(v bool) ggui.Widget {
			return ui.ButtonWith(widget.Row(checkMark(v), widget.Text(kind).Size(16).LineHeight(1.25).Weight(ggui.WeightRegular).Color(strongColor)).Gap(12).Align(widget.AlignCenter),
				ggui.SetTo(on, !v)).Variant(bareLook).Pad(0).Radius(4).Start().Name(kind).Selected(v)
		})
	}
	var shown ggui.OverlayHandle
	shown = modal{
		title: "Report a Raid", width: 480,
		under: widget.RichText(widget.Span("Which behavior best describes how this raid is currently disrupting your server? "),
			web("Learn more about raids", helpURL+"/hc/en-us/articles/10989121220631")).Size(16).LineHeight(1.25).Color(subtleColor),
		body: widget.Padding(widget.Column(rows...).Gap(16), 7, 0, 3, 0),
		buttons: []*ui.ButtonWidget{
			ui.Button("Cancel", func(ggui.UI) { shown.Dismiss() }).Secondary(),
			ui.Button("Submit", func(ggui.UI) {
				shown.Dismiss()
				m.do("The raid was not reported", func(ctx context.Context, s backend.Session) error { return s.ReportRaid(ctx, guild) }, nil)
			}),
		},
	}.show(u)
}

// openSecurity opens the Security Actions of a server with what is paused
// now.
func (m *Model) openSecurity(_ ggui.UI, guild backend.ID) {
	var got backend.Pauses
	m.attempt(func(ctx context.Context, s backend.Session) (err error) {
		got, err = s.Pauses(ctx, guild)
		return err
	}, func(u ggui.UI, err error) {
		if err != nil {
			m.complain(u, "The server was not read", err)
			return
		}
		m.securityDialog(u, guild, got, nil)
	})
}

// openApps leads to the directory of apps.
func openApps(ggui.UI) { _ = platform.OpenURL("https://discord.com/discovery/applications") }

// fullInsights is how many members a server has before there is more to say
// of it.
const fullInsights = 500

// insightsPage leads to what Discord counts of a community, on a site of
// its own.
func insightsPage(g backend.Guild) ggui.Widget {
	said := func(s string) *widget.TextWidget {
		return widget.Text(s).Size(14).LineHeight(18.0 / 14).Color(theme.Fg)
	}
	out := []ggui.Widget{
		pageTitle("Server Insights", ""), widget.EmptyBox().Height(8),
		said("We\u2019ve put together a bunch of helpful data to help you better run your community. Learn how active your community is, where new members are coming from, and much more. " +
			"Use what you learn to make informed decisions to improve your server\u2019s engagement!"),
		widget.EmptyBox().Height(14),
		said("Analytics about Announcement Channels, Server Discovery, and Welcome Screen also live here."),
	}
	if g.Members < fullInsights {
		blue := rgb(0x5865f2)
		out = append(out, widget.EmptyBox().Height(8), widget.Box(widget.Row(lucide.Info.Icon().Size(16).Color(linkColor),
			widget.Expanded(said("Looks like your server isn\u2019t quite ready to see full insights. You will only have access to Announcement Channels and Welcome Screen analytics.").Color(strongColor))).
			Gap(8).Align(widget.AlignStart)).Pad(12).Radius(8).Border(1, color.NRGBA{blue.R, blue.G, blue.B, 0x85}).Fill(color.NRGBA{blue.R, blue.G, blue.B, 0x14}))
	}
	return widget.Column(append(out, widget.EmptyBox().Height(24), widget.Center(widget.Box(widget.Column(
		said("Server Insights is hosted on a separate website so that it\u2019s easier to share links and browse cross platform.").Align(.5),
		widget.Center(ui.Button("Go to Server Insights", func(ggui.UI) { _ = platform.OpenURL("https://discord.com/developers/servers/" + g.ID.String()) }).Size(ui.ButtonLarge)),
	).Gap(20).Stretch()).Width(458).Pad(32, 54).Radius(8).Fill(theme.Bg)))...).Stretch()
}

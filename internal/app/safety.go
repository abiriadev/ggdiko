package app

import (
	"context"
	"fmt"
	"image/color"
	"math/bits"
	"slices"
	"time"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// The Safety Setup of a server, which saves each thing as it is changed. A
// community has its settings in four parts, AutoMod among them, and any
// other in one page.

// liveSettings are a server's settings on a page that saves each change at
// once.
type liveSettings struct {
	m     *Model
	guild backend.ID
	now   *ggui.StateValue[backend.GuildSettings]
}

// liveForm is a page of settings that are saved as they are changed.
func liveForm(m *Model, guild backend.ID, build func(liveSettings) ggui.Widget) ggui.Widget {
	return ggui.Component(func(ggui.Build) ggui.Widget {
		l := liveSettings{m, guild, ggui.State(backend.GuildSettings{})}
		got := ggui.State(loaded[bool]{loading: true})
		ggui.RunAction(func(ggui.UI) {
			var v backend.GuildSettings
			m.attempt(func(ctx context.Context, s backend.Session) (err error) {
				v, err = s.GuildSettings(ctx, guild)
				return err
			}, func(u ggui.UI, err error) {
				next := loaded[bool]{got: true}
				if err != nil {
					next.err = err.Error()
				}
				u.Set(l.now, v)
				u.Set(got, next)
			})
		})
		return ggui.View(got, func(st loaded[bool]) ggui.Widget {
			if note, ok := pageNote(st, "the settings"); ok {
				return note
			}
			return build(l)
		})
	})
}

// set saves a change, and takes it back if Discord does not take it.
func (l liveSettings) set(u ggui.UI, change func(*backend.GuildSettings)) {
	was := u.Peek(l.now)
	next := was
	change(&next)
	u.Set(l.now, next)
	l.m.attempt(func(ctx context.Context, s backend.Session) error { return s.SetGuildSettings(ctx, l.guild, was, next) }, func(u ggui.UI, err error) {
		if err != nil {
			u.Set(l.now, was)
			l.m.say(u, toastBad, "Something went wrong when enabling alerts. Please try again later.")
		}
	})
}

// liveOf is a part of such settings, to bind a control to.
func liveOf[T any](l liveSettings, get func(backend.GuildSettings) T, set func(*backend.GuildSettings, T)) ggui.Binding[T] {
	return ggui.Bind(func(r ggui.Read) T { return get(r.Get(l.now)) }, func(u ggui.UI, v T) {
		l.set(u, func(s *backend.GuildSettings) { set(s, v) })
	})
}

// grade is one of several steps to choose from, the stricter the higher,
// with what it means and the color it is marked with.
type grade struct {
	value       int
	label, note string
	mark        color.Color
	// off is one that cannot be chosen.
	off bool
}

// grades is the chosen of some steps, which opens the list of them all to
// choose another: a row, with Change at its end.
func grades(name string, chosen ggui.Binding[int], all ...grade) ggui.Widget {
	open := ggui.State(false)
	row := func(g grade, ground color.Color, marked bool, end ggui.Widget) ggui.Widget {
		var line ggui.Widget = widget.EmptyBox()
		if marked && g.mark != nil {
			line = widget.EmptyBox().Width(3).Fill(g.mark)
		}
		return widget.Stack(widget.Box(widget.Row(
			widget.Expanded(widget.Column(
				widget.Text(g.label).Style(line18).Color(strongColor),
				widget.Text(g.note).Size(14).LineHeight(18.0/14).Color(subtleColor),
			).Stretch()), end,
		).Gap(8).Align(widget.AlignCenter)).Pad(12, 12, 12, 14).Radius(8).Fill(ground).Border(1, theme.Border)).
			Over(widget.Box(widget.Row(line).Stretch()).Radius(8).Clip())
	}
	now := ggui.Derived(func(r ggui.Read) int {
		v := r.Get(chosen)
		return max(slices.IndexFunc(all, func(g grade) bool { return g.value == v }), 0)
	})
	change := widget.Text("Change").Style(line18).Color(brandInk).NoWrap()
	head := ggui.View(now, func(at int) ggui.Widget {
		return ui.ButtonWith(row(all[at], theme.Card, true, change), func(u ggui.UI) { u.Set(open, !u.Peek(open)) }).
			Variant(bareLook).Start().Pad(0).Radius(8).Name("Change " + name)
	})
	list := ggui.If(open, func() ggui.Widget {
		return ggui.View(now, func(at int) ggui.Widget {
			rows := make([]ggui.Widget, len(all))
			for i, g := range all {
				ground, dot := ggui.Widget(nil), ggui.Widget(widget.Box(widget.EmptyBox()).Size(20, 20).Radius(10).Border(2, subtleColor))
				fill := color.Color(theme.Card)
				if i == at {
					fill = overlayFill
					dot = widget.Box(widget.Center(widget.EmptyBox().Size(10, 10).Radius(5).Fill(strongColor))).Size(20, 20).Radius(10).Border(2, strongColor)
				}
				if g.off {
					rows[i] = widget.Opacity(row(g, color.Transparent, false, dot), .3)
					continue
				}
				ground = row(g, fill, true, dot)
				rows[i] = ui.ButtonWith(ground, func(u ggui.UI) {
					if i != at {
						u.Set(chosen, g.value)
					}
					u.Set(open, false)
				}).Variant(bareLook).Start().Pad(0).Radius(8).Name(name + ": " + g.label)
			}
			return widget.Padding(widget.Column(rows...).Gap(8).Stretch(), 12)
		})
	})
	return widget.Box(widget.Column(head, list).Stretch()).Radius(8).Fill(rowTint)
}

// verifications are who may write in a server.
var verifications = []grade{
	{0, "None", "Unrestricted", nil, false},
	{1, "Low", "Must have a verified email on their Discord account.", rgb(0x3d9e60), false},
	{2, "Medium", "Must also be registered on Discord for longer than 5 minutes.", rgb(0xfdb833), false},
	{3, "High", "Must also be a member of this server for longer than 10 minutes.", rgb(0xd36f34), false},
	{4, "Highest", "Must have a verified phone on their Discord account.", theme.Destructive, false},
}

// filters are whose pictures are looked at. A community has those of all
// looked at, and no choice.
func filters(community bool) []grade {
	some, none := "Messages from server members without a role will be filtered for sensitive image-based media.", "Messages will not be filtered for sensitive image-based media."
	if community {
		some = "This option is not available for Community Servers."
		none = some
	}
	return []grade{
		{2, "Filter messages from all members", "All messages will be filtered for sensitive image-based media.", theme.Destructive, false},
		{1, "Filter messages from server members without roles", some, rgb(0xfdb833), community},
		{0, "Do not filter", none, nil, community},
	}
}

// filterSetting is whose pictures Discord looks at.
func filterSetting(l liveSettings) ggui.Widget {
	return widget.Column(
		widget.Column(boldLine("Sensitive content filters"),
			saidText(widget.Span("Choose if server members can share image-based media detected by Discord\u2019s sensitive content filters. "+
				"This setting will apply to channels that are not age-restricted. "), help("Learn more", "18210995019671"))).Gap(4).Stretch(),
		ggui.View(ggui.Map(l.now, func(s backend.GuildSettings) bool { return s.Community }), func(community bool) ggui.Widget {
			return grades("Sensitive content filters",
				liveOf(l, func(s backend.GuildSettings) int { return s.Filter }, func(s *backend.GuildSettings, v int) { s.Filter = v }), filters(community)...)
		}),
	).Gap(12).Stretch()
}

// safetyPage is who may write in a server and what is looked at there.
func safetyPage(m *Model, g backend.Guild) ggui.Widget {
	if g.Community {
		return ggui.Component(func(ggui.Build) ggui.Widget { return safetyParts(m, g) })
	}
	return liveForm(m, g.ID, func(l liveSettings) ggui.Widget {
		row := func(title, note string, on ggui.Binding[bool], held bool) ggui.Widget {
			off := ggui.State(held)
			return widget.Row(widget.Expanded(widget.Column(fieldLabel(title), widget.Text(note).Style(plain18).Color(subtleColor)).Gap(4).Stretch()),
				toggle(title, on, off)).Gap(24).Align(widget.AlignStart)
		}
		own := ggui.Map(l.now, func(s backend.GuildSettings) bool { return s.OwnFactor })
		factor := ggui.View(own, func(own bool) ggui.Widget {
			parts := []ggui.Widget{row("Require 2FA for moderator actions",
				"Moderators must have two-factor authentication enabled to ban, kick, or timeout members and delete messages. Only the server owner can change this setting if they have 2FA enabled.",
				l.twoFactor(), !g.Owned || !own)}
			if g.Owned && !own {
				parts = append(parts, widget.Box(widget.Row(lucide.Info.Icon().Size(20).Color(linkColor),
					widget.Expanded(widget.Text("In order to change this setting, you must have 2FA enabled on your account.").Style(plain18).Color(theme.Fg))).
					Gap(8).Align(widget.AlignCenter)).Pad(8).Radius(8).Border(1, theme.Border).Fill(theme.Card))
			}
			return widget.Column(parts...).Gap(12).Stretch()
		})
		return widget.Column(pageTitle("Safety Setup", ""), ruled(24,
			widget.Column(
				widget.Column(boldLine("Verification Level"),
					saidText(widget.Span("Members of the server must meet the following criteria before they can send messages in text channels or initiate a direct message conversation. "+
						"If a member has an assigned role and server onboarding is not enabled, this does not apply. "),
						widget.Span("We recommend setting a verification level for a Community Server.").Weight(ggui.WeightSemibold))).Gap(4).Stretch(),
				grades("Verification Level", l.verification(), verifications...),
			).Gap(12).Stretch(),
			factor,
			row("Restrict member prune to admins", "Only administrators and the server owner can prune inactive members when this setting is enabled.", l.prune(), !g.Owned),
			filterSetting(l),
			widget.Column(widget.Row(widget.Expanded(alertsText(m, g, l, true)), alertsToggle(l)).Gap(16).Align(widget.AlignStart), alertsChannel(m, g, l)).Gap(16).Stretch(),
		)).Gap(24).Stretch()
	})
}

func (l liveSettings) verification() ggui.Binding[int] {
	return liveOf(l, func(s backend.GuildSettings) int { return s.Verification }, func(s *backend.GuildSettings, v int) { s.Verification = v })
}

func (l liveSettings) twoFactor() ggui.Binding[bool] {
	return liveOf(l, func(s backend.GuildSettings) bool { return s.TwoFactor }, func(s *backend.GuildSettings, v bool) { s.TwoFactor = v })
}

func (l liveSettings) prune() ggui.Binding[bool] {
	return liveOf(l, func(s backend.GuildSettings) bool { return s.PruneAdmins }, func(s *backend.GuildSettings, v bool) { s.PruneAdmins = v })
}

// alertsGoTo is the channel the alerts of a server are written to.
func alertsGoTo(s backend.GuildSettings) backend.ID {
	if s.Safety.Valid() {
		return s.Safety
	}
	return s.Updates
}

// alertsText is what the alerts are, and where they go or that they have
// no place yet.
func alertsText(m *Model, g backend.Guild, l liveSettings, open bool) ggui.Widget {
	to := ggui.Map(l.now, alertsGoTo)
	return widget.Column(boldLine("Activity Alerts"),
		widget.Text("Receive notifications for DM or join activity that exceeds usual numbers for your server. Each notification will contain information about the activity, including time period and approximate number of joins or DMs.").Style(line18).Color(theme.Fg),
		ggui.View(to, func(id backend.ID) ggui.Widget {
			if !id.Valid() {
				return widget.Text("Select a channel to turn on Activity Alerts.").Style(line18).Color(subtleColor)
			}
			if open {
				return ggui.Empty()
			}
			return widget.Row(chipOf(glyph("hash", 16).Color(subtleColor), m.nameOfChannel(g.ID, id)))
		})).Gap(4).Stretch()
}

// chipOf is a small word on a ground of its own, after its icon.
func chipOf(icon ggui.Widget, text string) ggui.Widget {
	return widget.Padding(widget.Box(widget.Row(icon, widget.Text(text).Size(12).LineHeight(16.0/12).Weight(ggui.WeightMedium).Color(subtleColor).NoWrap()).
		Gap(4).Align(widget.AlignCenter)).Height(24).Pad(0, 8).Radius(12).Fill(thin(0x9595a2, 0x29)), 4, 0, 0, 0)
}

func alertsToggle(l liveSettings) ggui.Widget {
	on := liveOf(l, func(s backend.GuildSettings) bool { return s.Alerts && alertsGoTo(s).Valid() }, func(s *backend.GuildSettings, v bool) { s.Alerts = v })
	return toggle("Activity Alerts", on, ggui.Map(l.now, func(s backend.GuildSettings) bool { return !alertsGoTo(s).Valid() }))
}

func alertsChannel(m *Model, g backend.Guild, l liveSettings) ggui.Widget {
	to := liveOf(l, alertsGoTo, func(s *backend.GuildSettings, v backend.ID) { s.Safety = v })
	return widget.Column(fieldLabel("Safety Notifications Channel"), channelSelect(m, g.ID, "Safety Notifications Channel", "Select", to, backend.KindText),
		widget.Text("Anyone with access to this text channel will be able to see the notifications.").Style(plain18).Color(subtleColor)).Gap(8).Stretch()
}

// safetyPart is one of the parts of a community's Safety Setup.
type safetyPart int

const (
	safetyAll safetyPart = iota
	safetyRaids
	safetySpam
	safetyAuto
	safetyPermits
)

// safetyParts lists the parts with how much of each is on, and has each
// changed on a page of its own.
func safetyParts(m *Model, g backend.Guild) ggui.Widget {
	at := ggui.State(safetyAll)
	risky := func() int {
		if m.session == nil {
			return 0
		}
		return bits.OnesCount64(uint64(m.session.Everyone(g.ID).Permissions & backend.RiskyPermissions))
	}
	return liveForm(m, g.ID, func(l liveSettings) ggui.Widget {
		return ggui.View(at, func(part safetyPart) ggui.Widget {
			if part == safetyAll {
				return safetyOverview(m, g, l, at, risky)
			}
			back := func(u ggui.UI) {
				if m.leaving != nil {
					u.Set(m.leaving.now, nil)
				}
				u.Set(at, safetyAll)
			}
			cards := func(title string, list ...ggui.Widget) ggui.Widget {
				return widget.Column(pageTitle(title, ""), widget.Padding(widget.Column(list...).Gap(8).Stretch(), 8, 0, 0, 0)).Stretch()
			}
			var body ggui.Widget
			switch part {
			case safetyRaids:
				body = cards("Raid Protection and CAPTCHA", alertsCard(m, g, l),
					alwaysOn("CAPTCHA suspicious accounts before they are able to join", ""),
					alwaysOn("CAPTCHA all accounts before they can join during a suspected raid", ""))
			case safetySpam:
				body = cards("DM and Spam Protection", verificationCard(l),
					alwaysOn("Hide DMs from suspicious users", "Send suspicious DMs to a separate Spam Inbox. Members can send a scam report or move it back to Inbox."),
					alwaysOn("Filter DMs from unknown users", "Filter DMs from unknown users to Message Requests Inbox. Members must approve the request before they are able to respond."),
					alwaysOn("Warn members before they visit outbound links", ""),
					alwaysOn("Hide all messages from and delete suspected spammers", ""))
			case safetyAuto:
				body = ggui.Component(func(ggui.Build) ggui.Widget { return newAutoMod(m, g).page() })
			case safetyPermits:
				body = cards("Permissions", factorCard(g, l),
					safetyCard("Restrict member prune to admins", "Only administrators and the server owner can prune inactive members when this setting is enabled.", nil,
						toggle("Restrict member prune to admins", l.prune(), ggui.State(!g.Owned))),
					riskyCard(m, g, risky))
			}
			return widget.Column(
				widget.Row(ui.ButtonWith(widget.Row(lucide.ArrowLeft.Icon().Size(24), widget.Text("Back").Style(line18).Weight(ggui.WeightSemibold)).Gap(4).Align(widget.AlignCenter), back).
					Variant(quietWords).Pad(0).Radius(4).Name("Back")),
				widget.Padding(body, 32, 0, 0, 0)).Stretch()
		})
	})
}

// least60 gives a small button the width it has at least, however short its
// word is.
func least60(b *ui.ButtonWidget) ggui.Widget { return widget.Box(b).MinWidth(60) }

// quietWords is a button of words that light up under the pointer.
var quietWords = ui.NewVariant("quiet-words", func(*theme.Theme) ui.ButtonStyle {
	return ui.ButtonStyle{Label: subtleColor, HoverLabel: strongColor}
})

func safetyOverview(m *Model, g backend.Guild, l liveSettings, at *ggui.StateValue[safetyPart], risky func() int) ggui.Widget {
	rules := ggui.State(loaded[[]backend.AutoRule]{loading: true}).WithEqual(func(a, b loaded[[]backend.AutoRule]) bool { return false })
	auto := &autoMod{m: m, guild: g, rules: rules}
	ggui.RunAction(auto.load)
	count := func(list ...bool) string {
		on := 0
		for _, v := range list {
			if v {
				on++
			}
		}
		return fmt.Sprintf("%d of %d enabled", on, len(list))
	}
	row := func(part safetyPart, title, mark string, from, to color.Color, note ggui.Source[string]) ggui.Widget {
		return widget.Padding(widget.Row(
			widget.Box(widget.Center(glyph(mark, 20).Color(color.White))).Size(40, 40).Radius(20).
				Gradient(ggui.LinearGradient(1.57, ggui.GradientStop{Offset: 0, Color: from}, ggui.GradientStop{Offset: 1, Color: to})),
			widget.Expanded(widget.Column(boldLine(title), ggui.View(note, func(s string) ggui.Widget {
				return widget.Text(s).Size(12).LineHeight(16.0 / 12).Weight(ggui.WeightMedium).Color(theme.Fg)
			})).Stretch()),
			least60(ui.Button("Edit", ggui.SetTo(at, part)).Secondary().Size(ui.ButtonSmall).Name("Edit "+title)),
		).Gap(16).Align(widget.AlignCenter), 16)
	}
	of := func(list func(backend.GuildSettings) []bool) ggui.Source[string] {
		return ggui.Map(l.now, func(s backend.GuildSettings) string { return count(list(s)...) })
	}
	line := func() ggui.Widget { return widget.Padding(thinRule(), 0, 16) }
	return widget.Column(pageTitle("Safety Setup", ""), widget.Padding(widget.Box(widget.Column(
		row(safetyRaids, "Raid Protection and CAPTCHA", "shield", rgb(0xf9c940), rgb(0xf08a32),
			of(func(s backend.GuildSettings) []bool { return []bool{s.Alerts && alertsGoTo(s).Valid(), true, true} })), line(),
		row(safetySpam, "DM and Spam Protection", "chat", rgb(0x55d98c), rgb(0x3ba5d8), ggui.State(count(true, true, true, true, true))), line(),
		row(safetyAuto, "AutoMod", "tools", rgb(0x7a5cf5), rgb(0xe858a8), ggui.Map(rules, func(st loaded[[]backend.AutoRule]) string {
			if st.loading || st.err != "" {
				return ""
			}
			on, all := auto.tally(st.got)
			return fmt.Sprintf("%d of %d enabled", on, all)
		})), line(),
		row(safetyPermits, "Permissions", "shield-user", rgb(0xf57f9a), rgb(0xee5a78),
			of(func(s backend.GuildSettings) []bool { return []bool{s.TwoFactor, s.PruneAdmins, risky() == 0} })),
	).Stretch()).Radius(8).Fill(theme.Card).Border(1, theme.Border), 32, 0, 0, 0)).Stretch()
}

// safetyCard is a setting on a card: what it does, and its control.
func safetyCard(title, note string, more ggui.Widget, control ggui.Widget) ggui.Widget {
	text := []ggui.Widget{boldLine(title)}
	if note != "" {
		text = append(text, widget.Text(note).Style(line18).Color(theme.Fg))
	}
	if more != nil {
		text = append(text, more)
	}
	return widget.Box(widget.Row(widget.Expanded(widget.Column(text...).Gap(4).Stretch()), control).Gap(48).Align(widget.AlignStart)).
		Pad(16).Radius(8).Fill(theme.Card).Border(1, theme.Border)
}

// alwaysOn is what Discord does for every community.
func alwaysOn(title, note string) ggui.Widget {
	return safetyCard(title, note, nil, ui.Tooltip(toggle(title, ggui.State(true), ggui.State(true)), "This feature is on by default"))
}

// alertsCard is the alerts of a community, which opens to choose the
// channel they go to.
func alertsCard(m *Model, g backend.Guild, l liveSettings) ggui.Widget {
	open := ggui.State(false)
	face := widget.Padding(widget.Row(widget.Expanded(alertsText(m, g, l, false)), widget.EmptyBox().Width(48)).Gap(48).Align(widget.AlignStart), 16)
	return widget.Box(widget.Column(
		widget.Stack(ui.ButtonWith(face, func(u ggui.UI) { u.Set(open, !u.Peek(open)) }).Variant(bareLook).Start().Pad(0).Radius(8).Name("Expand Activity Alerts")).
			Over(widget.Align(alertsToggle(l)).At(1, 0), ggui.EdgeInsets{Top: 16, Right: 16}),
		ggui.If(open, func() ggui.Widget { return widget.Padding(alertsChannel(m, g, l), 0, 16, 16, 16) }),
	).Stretch()).Radius(8).Fill(theme.Card).Border(1, theme.Border)
}

// verificationCard is who may write in a community, changed in a dialog.
func verificationCard(l liveSettings) ggui.Widget {
	return ggui.View(l.verification(), func(at int) ggui.Widget {
		mark := "mail"
		if at == 4 {
			mark = "mobile"
		}
		at = max(0, min(at, len(verifications)-1))
		card := safetyCard("Verification Level",
			"Members of the server must meet the following criteria before they can send messages. If a member has an assigned role and server onboarding is not enabled, this does not apply.",
			widget.Row(chipOf(glyph(mark, 16).Color(subtleColor), verifications[at].label)), lucide.ChevronRight.Icon().Size(24).Color(subtleColor))
		return ui.ButtonWith(card, func(ggui.UI) { l.m.port.Post(func(u ggui.UI) { verificationDialog(u, l) }) }).Variant(bareLook).Start().Pad(0).Radius(8).Name("Verification Level")
	})
}

func verificationDialog(u ggui.UI, l liveSettings) {
	chosen := ggui.State(max(u.Peek(l.now).Verification, 1))
	var rows []ggui.Widget
	for i, v := range verifications[1:] {
		rows = append(rows, ggui.View(ggui.Equal(chosen, i+1), func(on bool) ggui.Widget {
			return ui.ButtonWith(widget.Row(radioMark(on), widget.Expanded(widget.Column(
				widget.Text(v.label).Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).Color(strongColor),
				widget.Text(v.note).Style(plain18).Color(subtleColor),
			).Gap(4).Stretch())).Gap(12).Align(widget.AlignStart), ggui.SetTo(chosen, i+1)).Variant(bareLook).Start().Pad(0).Radius(8).Name(v.label).Selected(on)
		}))
	}
	var shown ggui.OverlayHandle
	shown = modal{title: "Verification Level", width: 480,
		under: widget.Text("Members of the server must meet the following criteria before they can send messages. If a member has an assigned role and server onboarding is not enabled, this does not apply.").Size(16).LineHeight(1.25).Color(subtleColor),
		body:  widget.Column(rows...).Gap(16).Stretch(),
		buttons: []*ui.ButtonWidget{ui.Button("Cancel", func(ggui.UI) { shown.Dismiss() }).Secondary(), ui.Button("Save", func(u ggui.UI) {
			shown.Dismiss()
			if v := u.Peek(chosen); v != u.Peek(l.now).Verification {
				l.set(u, func(s *backend.GuildSettings) { s.Verification = v })
			}
		})}}.show(u)
}

// radioMark is the ring of one of several to choose from.
func radioMark(on bool) ggui.Widget {
	if on {
		return widget.Box(widget.Center(widget.EmptyBox().Size(8, 8).Radius(4).Fill(color.White))).Size(20, 20).Radius(10).Fill(blurple)
	}
	return widget.EmptyBox().Size(20, 20).Radius(10).Border(1, thin(0x97979f, 0xa3))
}

// factorCard asks those who moderate for a second factor. Only an owner
// who has one may.
func factorCard(g backend.Guild, l liveSettings) ggui.Widget {
	return ggui.View(ggui.Map(l.now, func(s backend.GuildSettings) bool { return s.OwnFactor }), func(own bool) ggui.Widget {
		may := g.Owned && own
		control := toggle("Require 2FA for moderator actions", l.twoFactor(), ggui.State(!may))
		note, why := "Moderators must have two-factor authentication enabled to ban, kick, or timeout members and delete messages.", ""
		switch {
		case g.Owned && !own:
			note, why = note+" To change this setting, first enable 2FA on your account here.", "To change this setting, first enable 2FA on your account."
		case !may:
			note, why = note+" Only the server owner can change this setting if they have 2FA enabled.", "This setting can only be changed by a server owner with 2FA enabled on their account."
		}
		if why != "" {
			control = ui.Tooltip(control, why)
		}
		return safetyCard("Require 2FA for moderator actions", note, nil, control)
	})
}

// riskyCard is how much everyone may do that should be for a few.
func riskyCard(m *Model, g backend.Guild, risky func() int) ggui.Widget {
	again := ggui.State(0)
	return ggui.View(again, func(int) ggui.Widget {
		n := risky()
		mark := ggui.Widget(glyph("circle-check", 24).Color(rgb(0x45a366)))
		if n > 0 {
			mark = lucide.CircleX.Icon().Size(24).Color(theme.Destructive)
		}
		card := safetyCard("Remove risky permissions from @everyone", fmt.Sprintf("@everyone currently has %d risky permissions enabled", n), nil, mark)
		if n == 0 {
			return card
		}
		return ui.ButtonWith(card, func(ggui.UI) {
			m.port.Post(func(u ggui.UI) { m.riskyDialog(u, g, func(u ggui.UI) { u.Set(again, u.Peek(again)+1) }) })
		}).Variant(bareLook).Start().Pad(0).Radius(8).Name("Remove risky permissions from @everyone")
	})
}

// riskyDialog takes the risky permissions from everyone.
func (m *Model) riskyDialog(u ggui.UI, g backend.Guild, after ggui.Action) {
	s := m.session
	if s == nil {
		return
	}
	everyone := s.Everyone(g.ID)
	var has []ggui.Widget
	for _, p := range backend.AllPermissions {
		if p.Bit&backend.RiskyPermissions&everyone.Permissions != 0 {
			has = append(has, widget.Row(lucide.X.Icon().Size(16).Color(theme.Destructive), widget.Expanded(widget.Text(p.Name).Style(line18).Color(strongColor))).Gap(8).Align(widget.AlignCenter))
		}
	}
	m.ask(u, question{title: "Remove Risky Permissions", note: "With one easy click you can disable risky permissions for the @everyone role.",
		body: widget.Column(has...).Gap(8).Stretch(), button: "Remove risky permissions",
		held: func(ggui.Read) bool { return false },
		submit: func(ggui.UI) func(context.Context, backend.Session) error {
			return func(ctx context.Context, s backend.Session) error {
				e := everyone.Edit()
				e.Permissions &^= backend.RiskyPermissions
				return s.EditRole(ctx, g.ID, everyone.ID, e)
			}
		},
		after: func(u ggui.UI) { time.AfterFunc(300*time.Millisecond, func() { m.port.Post(after) }) },
	})
}

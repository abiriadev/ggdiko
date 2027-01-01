package app

import (
	"time"

	"context"
	"slices"
	"strings"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// Prefs are the user's choices as they are now.
func (m *Model) Prefs() ggui.Source[Prefs] {
	return ggui.Derived(func(r ggui.Read) Prefs {
		p := Prefs{
			Theme: r.Get(m.ThemeMode), TextScale: r.Get(m.TextScale),
			OpenFolders: r.Get(m.OpenFolders), HideMembers: !r.Get(m.ShowMembers), SideWidth: r.Get(m.SideWidth), ChatWidth: r.Get(m.ChatWide),
			NoNotifications: !r.Get(m.Notify), QuietNotifications: !r.Get(m.NotifySound), ShareSound: r.Get(m.ShareSound),
			NoBadge: !r.Get(m.Badge), Sound: r.Get(m.Sound),
			SkinTone: r.Get(m.SkinTone), EmojiUses: r.Get(m.EmojiUses), Trusted: r.Get(m.Trusted), WebTold: r.Get(m.WebTold), Left: r.Get(m.Left),
		}
		for id, on := range r.Get(m.HideMuted) {
			if on {
				p.HideMuted = append(p.HideMuted, uint64(id))
			}
		}
		slices.Sort(p.HideMuted)
		for id, on := range r.Get(m.VoiceOpen) {
			if on {
				p.VoiceOpen = append(p.VoiceOpen, uint64(id))
			}
		}
		slices.Sort(p.VoiceOpen)
		p.LiveHidden, p.ChoseChannels, p.OrderTold = r.Get(m.LiveHidden), r.Get(m.ChoseChannels), r.Get(m.OrderTold)
		for id, on := range r.Get(m.Folded) {
			if on {
				p.Folded = append(p.Folded, uint64(id))
			}
		}
		slices.Sort(p.Folded)
		for id, off := range r.Get(m.NoNews) {
			if off {
				p.NoNews = append(p.NoNews, uint64(id))
			}
		}
		slices.Sort(p.NoNews)
		for k, h := range r.Get(m.Heard) {
			if p.Heard == nil {
				p.Heard = map[string]Heard{}
			}
			p.Heard[k.String()] = h
		}
		p.setShape(r.Get(m.Shape))
		return p
	}).WithEqual(Prefs.equal)
}

// UsePrefs takes up the choices of an earlier run.
func (m *Model) UsePrefs(u ggui.UI, p Prefs) {
	u.Set(m.ThemeMode, p.Theme)
	u.Set(m.TextScale, p.TextScale)
	// What Discord keeps for the account stays as it told it.
	shape := p.shape()
	shape.opts = u.Peek(m.Shape).opts
	if shape.opts.Known {
		shape.layOut(shape.opts.Compact)
	}
	u.Set(m.Shape, shape)
	u.Set(m.Badge, !p.NoBadge)
	u.Set(m.Sound, p.Sound)
	m.tellSound(u)
	u.Set(m.OpenFolders, p.OpenFolders)
	u.Set(m.ShowMembers, !p.HideMembers)
	u.Set(m.SideWidth, p.SideWidth)
	u.Set(m.ChatWide, p.ChatWidth)
	u.Set(m.Notify, !p.NoNotifications)
	u.Set(m.NotifySound, !p.QuietNotifications)
	u.Set(m.ShareSound, p.ShareSound)
	u.Set(m.SkinTone, p.SkinTone)
	u.Set(m.EmojiUses, p.EmojiUses)
	u.Set(m.Trusted, p.Trusted)
	u.Set(m.WebTold, p.WebTold)
	u.Set(m.Left, p.Left)
	hidden := map[backend.ID]bool{}
	for _, id := range p.HideMuted {
		hidden[backend.ID(id)] = true
	}
	u.Set(m.HideMuted, hidden)
	open := map[backend.ID]bool{}
	for _, id := range p.VoiceOpen {
		open[backend.ID(id)] = true
	}
	u.Set(m.VoiceOpen, open)
	u.Set(m.LiveHidden, p.LiveHidden)
	u.Set(m.ChoseChannels, p.ChoseChannels)
	u.Set(m.OrderTold, p.OrderTold)
	folded := map[backend.ID]bool{}
	for _, id := range p.Folded {
		folded[backend.ID(id)] = true
	}
	u.Set(m.Folded, folded)
	quiet := map[backend.ID]bool{}
	for _, id := range p.NoNews {
		quiet[backend.ID(id)] = true
	}
	u.Set(m.NoNews, quiet)
	heard := map[heardKey]Heard{}
	for s, h := range p.Heard {
		if k, ok := parseHeard(s); ok {
			heard[k] = Heard{More: min(max(h.More, -100), 100), Muted: h.Muted}
		}
	}
	u.Set(m.Heard, heard)
	m.tellHeard(u)
}

// tellHeard has the session let others be heard as chosen.
func (m *Model) tellHeard(u ggui.UI) {
	if m.session == nil {
		return
	}
	for k, h := range u.Peek(m.Heard) {
		m.session.SetTalkerSound(k.user, k.screen, h.sound())
	}
}

// tellSound has the session's calls sound as chosen.
func (m *Model) tellSound(u ggui.UI) {
	if m.session == nil {
		return
	}
	p := u.Peek(m.Sound)
	choice := backend.SoundChoice{Mic: p.Mic, Speaker: p.Speaker, Volume: p.Volume, MicVolume: p.MicVolume, KeepEcho: p.KeepEcho, KeepNoise: p.KeepNoise}
	if choice.Volume <= 0 {
		choice.Volume = 1
	}
	m.session.SetSound(choice)
}

// soundField is one choice about the sound of calls, to bind a control
// to.
func soundField[T any](m *Model, get func(SoundPrefs) T, set func(*SoundPrefs, T)) ggui.Binding[T] {
	return ggui.Bind(
		func(r ggui.Read) T { return get(r.Get(m.Sound)) },
		func(u ggui.UI, v T) {
			p := u.Peek(m.Sound)
			set(&p, v)
			u.Set(m.Sound, p)
			m.tellSound(u)
		},
	)
}

// useOptions takes up the choices Discord keeps for the account: they
// shape the client as its own choices do.
func (m *Model) useOptions(u ggui.UI, o backend.Options) {
	u.Set(m.Options, o)
	shape := u.Peek(m.Shape)
	shape.opts = o
	if o.Known {
		// How messages are laid out is one choice, kept by Discord.
		shape.layOut(o.Compact)
	}
	u.Set(m.Shape, shape)
}

// SetOptions changes the choices Discord keeps for the account. They show
// at once, and go back if Discord refuses.
func (m *Model) SetOptions(u ggui.UI, change func(*backend.Options)) {
	old := u.Peek(m.Options)
	now := old
	change(&now)
	if now == old || m.session == nil {
		return
	}
	m.useOptions(u, now)
	m.do("That setting was not saved", func(ctx context.Context, s backend.Session) error {
		err := s.SetOptions(ctx, now)
		if err != nil {
			m.port.Post(func(u ggui.UI) { m.useOptions(u, s.Options()) })
		}
		return err
	}, nil)
}

// ownStatusName is what the account itself is told of how it shows: to the
// others one that hides is offline.
func ownStatusName(s backend.Status) string {
	if s == backend.StatusInvisible {
		return "Invisible"
	}
	return statusName(s)
}

// SetStatus changes how the account shows to others, for a while or, with
// 0, for good.
func (m *Model) SetStatus(_ ggui.UI, status backend.Status, lasts time.Duration) {
	m.do("Your status was not changed", func(ctx context.Context, s backend.Session) error { return s.SetStatus(ctx, status, lasts) }, nil)
}

// SetCustomStatus changes the line under the account's name, or with ""
// takes it away.
func (m *Model) SetCustomStatus(_ ggui.UI, text string) {
	m.do("Your status was not changed", func(ctx context.Context, s backend.Session) error { return s.SetCustomStatus(ctx, text) }, nil)
}

// customStatusDialog asks for the line under the account's name.
func (m *Model) customStatusDialog(u ggui.UI) {
	text := ggui.State(u.Peek(m.Self).Custom)
	var dialog ggui.OverlayHandle
	set := func(u ggui.UI) {
		dialog.Dismiss()
		m.SetCustomStatus(u, strings.TrimSpace(u.Peek(text)))
	}
	dialog = u.Present(ui.Dialog("Custom Status", lineField(ui.TextField(text).Name("Custom status").Placeholder("What are you up to?").
		Filter(func(s string) string { return cutTo(s, 128) }).
		OnSubmit(func(string) { ggui.RunAction(set) }))).
		Footer(
			ui.Button("Clear", func(u ggui.UI) {
				dialog.Dismiss()
				m.SetCustomStatus(u, "")
			}).Outline(),
			ui.Button("Save", set).Name("Save status"),
		))
}

// cutTo keeps the first n characters of text.
func cutTo(text string, n int) string {
	if r := []rune(text); len(r) > n {
		return string(r[:n])
	}
	return text
}

// accountPanel floats across the foot of the rail and the channels: the
// call the account is in, and the account.
func accountPanel(m *Model) ggui.Widget {
	return widget.Padding(widget.Box(widget.Column(
		callBar(m),
		// The account's nameplate lies behind its bar, as in Discord. The
		// bar is made again only when the plate is another.
		ggui.View(ggui.Map(m.Me, func(u backend.User) backend.User {
			return backend.User{Nameplate: u.Nameplate, PlateColor: u.PlateColor}
		}), func(u backend.User) ggui.Widget {
			return nameplated(accountBar(m), u, nil, accountPlate)
		}),
	).Stretch()).Radius(8).Clip().Fill(panelFill).Border(1, barLine), 0, m.shape.room(), m.shape.room(), m.shape.room())
}

// accountBar is the signed-in account: its menu and the way to the
// settings.
func accountBar(m *Model) ggui.Widget {
	// Under the name is how the account shows, and under the pointer the
	// name it is found by.
	over := ggui.State(false)
	line := ggui.Derived(func(r ggui.Read) string {
		switch s := r.Get(m.Self); {
		case r.Get(over):
			return r.Get(m.Me).Username
		case r.Get(m.Call).State != backend.CallNone:
			return inVoice
		case s.Custom != "":
			return s.Custom
		default:
			return ownStatusName(s.Status)
		}
	})
	avatar := func() ggui.Widget {
		return ggui.View(m.Me, func(u backend.User) ggui.Widget {
			return ggui.View(m.Self, func(s backend.Self) ggui.Widget {
				return speakingRing(m, withStatus(face(u, 32), s.Status, panelFill))
			})
		})
	}
	open := ggui.State(false)
	card := ggui.If(open, func() ggui.Widget { return accountCard(m, ggui.SetTo(open, false)) })
	menu := widget.Popup(ui.ButtonWith(widget.Row(
		avatar(),
		widget.Expanded(widget.Padding(widget.Column(
			ggui.View(m.Me, func(u backend.User) ggui.Widget {
				return styledName(u.Name, u.Style(), nameType{size: 16, line: 18.0 / 16, weight: ggui.WeightMedium, lines: 1})
			}),
			widget.Switcher(line, func(s string) ggui.Widget {
				text := widget.Text(s).Size(12).LineHeight(13.0 / 12).Weight(ggui.WeightMedium).Color(subtleColor).NoWrap().Ellipsis()
				if s == inVoice {
					return widget.Row(voiceMark(12), widget.Flexible(text)).Gap(4).Align(widget.AlignCenter)
				}
				return text
			}).Slide(0, 8).Duration(220*time.Millisecond),
		).Gap(2).Stretch(), 0, 0, 1, 0)),
	).Gap(8).Align(widget.AlignCenter), ggui.SetTo(open, true)).Variant(nameLook).Start().Pad(4).Radius(4).Name("Account"), card).
		BindOpen(open).Side(widget.PopupTop).AlignOffset(-m.shape.room() - 1).Gap(13)
	return widget.Box(widget.Row(
		widget.Expanded(widget.Within(menu).OnHover(func(in bool) { ggui.RunAction(ggui.SetTo(over, in)) })),
		soundToggles(m),
		ui.ContextMenuFunc(ui.Tooltip(
			ui.ButtonWith(glyph("gear", 20), m.openSettings).Variant(panelTool).Size(tool32).Name("Settings"),
			"User Settings",
		), m.settingsEntries),
	).Gap(8).Align(widget.AlignCenter)).Height(56).Pad(0, m.shape.room()+4, 0, m.shape.room()-1)
}

// speakingRing is around the account's own picture while it speaks in a
// call.
func speakingRing(m *Model, face ggui.Widget) ggui.Widget {
	speaks := ggui.Derived(func(r ggui.Read) bool {
		r.Get(m.Voices)
		c := r.Get(m.Call)
		return m.session != nil && c.State == backend.CallOn &&
			slices.ContainsFunc(m.session.Talkers(c.Channel), func(t backend.Talker) bool { return t.User.ID == m.self && t.Speaking })
	})
	return widget.Stack(face).Over(widget.Align(ggui.If(speaks, func() ggui.Widget {
		return widget.EmptyBox().Size(32, 32).Radius(16).Border(2, statusOnline)
	})).Left().Top())
}

// settingsEntries is the menu of the way to the settings: their pages, as
// in Discord.
func (m *Model) settingsEntries() []ui.MenuEntry {
	var entries []ui.MenuEntry
	group := ""
	for _, p := range m.userPages() {
		if p.group != group {
			group = p.group
			entries = append(entries, ui.MenuSeparator())
			if group != noGroup {
				entries = append(entries, ui.MenuLabel(group))
			}
		}
		entries = append(entries, m.posted(p.name, func(u ggui.UI) {
			m.openSettings(u)
			u.Set(m.settingsAt, p.name)
		}).Leading(p.icon().Size(20)))
	}
	return append(entries, ui.MenuSeparator(), m.posted("Log Out", m.Logout).Leading(menuGlyph("leave")).Destructive())
}

// mindPrompts are what Discord asks for a custom status with, one at a
// time.
var mindPrompts = []string{
	"What's on your mind?", "What have you been playing?", "What have you been listening to?", "What have you been watching?",
	"What are you currently obsessed with?", "Shower thought?", "Today I learned...", "What\u2019s your hot take?", "Best dad joke?",
	"Best emoji to describe your day?", "What\u2019s the most useless talent you have?", "What video game item would you be?",
	"What have you been reading?", "Last song stuck in your head?", "Most used emoji lately?", "Best thing you ate this week?",
	"What fictional world would you live in?", "What's your username origin story?", "If your life had a theme song...",
	"Favorite collectible?", "Most satisfying game mechanic?", "Favorite NPC companion?", "Food you\u2019re craving now?",
	"Pick a mythical creature as a pet", "Latest hobby?", "Favorite anime lately?", "Just ranked up in...", "Choose your character class",
	"Hit a high score in...", "Just finished playing...", "Just finished reading...", "Can\u2019t wait for...",
}

// accountCard opens over the account's bar, as Discord's does: the
// account's own small profile, the way to change it, how it shows to
// others, and the other accounts kept here.
func accountCard(m *Model, shut ggui.Action) ggui.Widget {
	prompt := mindPrompts[uint64(m.Now().Unix())%uint64(len(mindPrompts))]
	state := ggui.State(profileState{loading: true}).WithEqual(func(a, b profileState) bool { return false })
	note := ggui.State("")
	if s := m.session; s != nil {
		m.port.Post(func(u ggui.UI) {
			u.Set(state, profileState{loading: true, profile: backend.Profile{User: u.Peek(m.Me)}})
			m.loadProfile(s, backend.Home, u.Peek(m.Me), state, note, false)
		})
	}
	then := func(do ggui.Action) ggui.Action {
		return func(u ggui.UI) {
			shut(u)
			m.port.Post(do)
		}
	}
	// line is a row of the card's boxes: an icon, what it does, and a mark
	// that more opens from it.
	line := func(icon ggui.Widget, label string, more bool) ggui.Widget {
		parts := []ggui.Widget{
			widget.Box(widget.Center(icon)).Size(16, 16),
			widget.Expanded(widget.Text(label).Size(14).LineHeight(16.0 / 14).Weight(ggui.WeightMedium).NoWrap().Ellipsis()),
		}
		if more {
			parts = append(parts, lucide.ChevronRight.Icon().Size(16))
		}
		return widget.Row(parts...).Gap(8).Align(widget.AlignCenter)
	}
	// One is for a while, but for the first, which is what comes after.
	status := func(s backend.Status, note string) ui.MenuEntry {
		var whiles []ui.MenuEntry
		for _, w := range []struct {
			name string
			long time.Duration
		}{
			{"For 15 Minutes", 15 * time.Minute}, {"For 1 Hour", time.Hour}, {"For 8 Hours", 8 * time.Hour},
			{"For 24 Hours", 24 * time.Hour}, {"For 3 Days", 72 * time.Hour}, {"Forever", 0},
		} {
			whiles = append(whiles, ui.MenuItem(w.name, func(u ggui.UI) { m.SetStatus(u, s, w.long) }))
		}
		e := ui.Submenu(ownStatusName(s), whiles...).Leading(widget.Center(statusMark(s, 10, 0, theme.Popover)))
		if note != "" {
			e = told(e, note)
		}
		return e
	}
	// What opens menus is made once: the card is drawn again as the
	// profile arrives, and a menu drawn again closes.
	how := ggui.View(m.Self, func(self backend.Self) ggui.Widget {
		menu := ui.MenuWith(line(statusMark(self.Status, 12, 0, panelFill), ownStatusName(self.Status), true),
			ui.MenuItem("Online", func(u ggui.UI) { m.SetStatus(u, backend.StatusOnline, 0) }).
				Leading(widget.Center(statusMark(backend.StatusOnline, 10, 0, theme.Popover))),
			ui.MenuSeparator(),
			status(backend.StatusIdle, ""),
			status(backend.StatusDND, "You will not receive desktop notifications"),
			status(backend.StatusInvisible, "You will appear offline"),
		).Name("Status").Width(300)
		menu.Popup().Side(widget.PopupRight).Align(widget.PopupStart).Gap(4)
		menu.Trigger().Variant(rowQuiet).Start().Pad(8, 8).Radius(8)
		return menu
	})
	accounts := ggui.View(m.Accounts, func(accounts []Account) ggui.Widget {
		var entries []ui.MenuEntry
		for _, a := range accounts {
			if a.ID != m.self {
				entries = append(entries, ui.MenuItem(a.Name+" ("+a.Username+")", then(func(u ggui.UI) { m.SwitchAccount(u, a.ID) })).
					Leading(picture(a.AvatarURL, a.Name, 20, 10)))
			}
		}
		if len(entries) > 0 {
			entries = append(entries, ui.MenuSeparator())
		}
		entries = append(entries,
			ui.MenuItem("Add Account", then(m.AddAccount)).Leading(lucide.UserPlus.Icon().Size(16)),
			ui.MenuItem("Sign Out", then(m.Logout)).Leading(lucide.LogOut.Icon().Size(16)),
		)
		menu := ui.MenuWith(line(lucide.CircleUser.Icon().Size(16), "Switch Accounts", true), entries...).
			Name("Switch Account").Width(240)
		menu.Trigger().Variant(rowQuiet).Start().Pad(8, 8).Radius(8)
		return menu
	})
	row := func(icon ggui.Widget, label string, do ggui.Action) ggui.Widget {
		return ui.ButtonWith(line(icon, label, false), do).Variant(rowQuiet).Start().Pad(8, 8).Radius(8).Name(label)
	}
	edit := row(glyph("pencil", 16), "Edit Profile", then(m.openProfiles))
	copyID := row(lucide.IdCard.Icon().Size(16), "Copy User ID", func(u ggui.UI) {
		ggui.CurrentClipboard().Write(m.self.String())
		shut(u)
	})
	return ggui.View(state, func(st profileState) ggui.Widget {
		look := m.profileLook(st.profile)
		whole := then(func(u ggui.UI) { m.ShowProfile(u, u.Peek(m.Me)) })
		opens := func(w ggui.Widget) ggui.Widget {
			return widget.Pointer(w).Cursor(ggui.CursorShapePointer).OnTap(whole)
		}
		head := widget.Stack(widget.Column(
			profileBanner(st.profile, popoutBanner),
			widget.EmptyBox().Height(popoutHeader-popoutBanner),
		).Stretch()).Over(ggui.View(m.Self, func(self backend.Self) ggui.Widget {
			// Discord tells an account nothing of its own presence.
			mine := st
			mine.profile.Status, mine.loading, mine.err = self.Status, false, ""
			mine.profile.Doing = backend.Doing{Says: self.Custom}
			saying := popoutSaying(m, mine, look)
			if self.Custom == "" {
				saying = bubble(look, ggui.Sz(popoutWidth, popoutHeader), 187, ggui.Pt(105, 98), popoutDots[:],
					ui.ButtonWith(widget.Row(
						glyph("plus-circle", 16).Color(theme.Fg),
						widget.Flexible(widget.Text(prompt).Size(14).LineHeight(18.0/14).Italic().Color(theme.MutedFg).NoWrap().Ellipsis()),
					).Gap(4).Align(widget.AlignCenter), then(m.customStatusDialog)).Variant(bareLook).Pad(0).Name("Set a status"))
			}
			return widget.Stack(saying).
				Over(widget.Align(&overhang{BoxWidget: widget.Box(widget.Padding(opens(profileFace(m, mine, popoutFace, popoutRing, 16)), 61-popoutRing, 0, 0, 16-popoutRing))}).Left().Top())
		}))
		box := func(rows ...ggui.Widget) ggui.Widget {
			between := widget.Padding(ui.Divider(), 8, 0)
			for i := len(rows) - 1; i > 0; i-- {
				rows = slices.Insert(rows, i, ggui.Widget(between))
			}
			return widget.Box(widget.Column(rows...).Stretch()).Pad(8).Radius(8).Fill(look.glass()).Border(1, look.edge())
		}
		card := smallCard{m: m, st: st, look: look, opens: opens, shut: shut}
		parts := append([]ggui.Widget{card.names()}, card.tells()...)
		parts = append(parts, box(edit, how), box(accounts, copyID))
		body := widget.Padding(widget.Column(parts...).Gap(12).Stretch(), 4, 16, 16, 16)
		return look.framed([]ggui.Widget{head, widget.EmptyBox().Height(8), widget.Flexible(widget.Scroll(body))}, profileEffect(m, st.profile.Effect, popoutWidth))
	})
}

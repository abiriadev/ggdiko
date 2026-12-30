package app

import (
	"context"
	"strconv"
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
		return Prefs{
			Theme: r.Get(m.ThemeMode), TextScale: r.Get(m.TextScale),
			OpenFolders: r.Get(m.OpenFolders), HideMembers: !r.Get(m.ShowMembers),
			NoNotifications: !r.Get(m.Notify), QuietNotifications: !r.Get(m.NotifySound),
		}
	}).WithEqual(Prefs.equal)
}

// UsePrefs takes up the choices of an earlier run.
func (m *Model) UsePrefs(u ggui.UI, p Prefs) {
	u.Set(m.ThemeMode, p.Theme)
	u.Set(m.TextScale, p.TextScale)
	u.Set(m.OpenFolders, p.OpenFolders)
	u.Set(m.ShowMembers, !p.HideMembers)
	u.Set(m.Notify, !p.NoNotifications)
	u.Set(m.NotifySound, !p.QuietNotifications)
}

// SetStatus changes how the account shows to others.
func (m *Model) SetStatus(_ ggui.UI, status backend.Status) {
	m.do("Your status was not changed", func(ctx context.Context, s backend.Session) error { return s.SetStatus(ctx, status) }, nil)
}

// SetCustomStatus changes the line under the account's name, or with ""
// takes it away.
func (m *Model) SetCustomStatus(_ ggui.UI, text string) {
	m.do("Your status was not changed", func(ctx context.Context, s backend.Session) error { return s.SetCustomStatus(ctx, text) }, nil)
}

// openSettings shows what can be chosen about the client itself.
func (m *Model) openSettings(u ggui.UI) {
	percent := func(s float64) string { return strconv.Itoa(int(s*100+0.5)) + "%" }
	u.Present(ui.Dialog("Settings", widget.Column(
		ui.Field("Theme", ui.ThemeMode(m.ThemeMode).Name("Theme")),
		ui.Field("Text size", ui.ToggleGroup(m.TextScale).Options(textScales).Format(percent).Name("Text size")),
		ui.Caption("The text you read here changes as you choose."),
		ui.Switch(m.Notify, "Notify me of new messages"),
		ui.Switch(m.NotifySound, "Play a sound with notifications"),
		ui.Caption("Which messages those are follows your settings on Discord. Do Not Disturb silences them all."),
	).Gap(16).Stretch()).Width(480))
}

// customStatusDialog asks for the line under the account's name.
func (m *Model) customStatusDialog(u ggui.UI) {
	text := ggui.State(u.Peek(m.Self).Custom)
	var dialog ggui.OverlayHandle
	set := func(u ggui.UI) {
		dialog.Dismiss()
		m.SetCustomStatus(u, strings.TrimSpace(u.Peek(text)))
	}
	dialog = u.Present(ui.Dialog("Custom Status", ui.TextField(text).Name("Custom status").Placeholder("What are you up to?").
		Filter(func(s string) string { return cutTo(s, 128) }).
		OnSubmit(func(string) { ggui.RunAction(set) })).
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
// calls that ask for the account, the call it is in, and the account.
func accountPanel(m *Model) ggui.Widget {
	return widget.Padding(widget.Box(widget.Column(
		ringCards(m),
		callBar(m),
		accountBar(m),
	).Stretch()).Radius(10).Clip().Fill(panelFill).Border(1, theme.Border), 0, 8, 8, 8)
}

// accountBar is the signed-in account: its menu and the way to the
// settings.
func accountBar(m *Model) ggui.Widget {
	name := ggui.Map(m.Me, func(u backend.User) string { return u.Name })
	line := ggui.Combine(m.Me, m.Self, func(u backend.User, s backend.Self) string {
		if s.Custom != "" {
			return s.Custom
		}
		return u.Username
	})
	avatar := func() ggui.Widget {
		return ggui.View(m.Me, func(u backend.User) ggui.Widget {
			return ggui.View(m.Self, func(s backend.Self) ggui.Widget {
				return withStatus(picture(u.AvatarURL, u.Name, 32, 16), s.Status, panelFill)
			})
		})
	}
	status := func(label string, s backend.Status) ui.MenuEntry {
		return ui.MenuItem(label, func(u ggui.UI) { m.SetStatus(u, s) }).
			Leading(widget.Center(widget.EmptyBox().Size(10, 10).Radius(5).Fill(statusColor(s))))
	}
	face := func() ggui.Widget {
		return widget.Row(
			avatar(),
			widget.Expanded(widget.Column(
				widget.TextOf(name).Weight(ggui.WeightSemibold).Color(strongColor).NoWrap().Ellipsis(),
				ui.CaptionOf(line).NoWrap().Ellipsis(),
			).Stretch()),
		).Gap(8).Align(widget.AlignCenter)
	}
	menu := ggui.View(m.Accounts, func(accounts []Account) ggui.Widget {
		menu := ui.MenuWith(
			face(),
			status("Online", backend.StatusOnline),
			status("Idle", backend.StatusIdle),
			status("Do Not Disturb", backend.StatusDND),
			status("Invisible", backend.StatusInvisible),
			ui.MenuSeparator(),
			ui.MenuItem("Set Custom Status", func(ggui.UI) { m.port.Post(m.customStatusDialog) }).Leading(lucide.Pencil.Icon().Size(16)),
			ui.MenuItem("View Profile", func(ggui.UI) {
				m.port.Post(func(u ggui.UI) { m.ShowProfile(u, u.Peek(m.Me)) })
			}).Leading(lucide.CircleUser.Icon().Size(16)),
			ui.MenuSeparator(),
			accountEntry(m, accounts, m.self),
			ui.MenuItem("Sign Out", m.Logout).Leading(lucide.LogOut.Icon().Size(16)),
		).Name("Account").Width(220)
		menu.Trigger().Ghost().Start().Pad(4, 6)
		return menu
	})
	return widget.Box(widget.Row(
		widget.Expanded(menu),
		ui.Tooltip(
			ui.ButtonWith(lucide.Settings.Icon().Size(18).Color(theme.MutedFg), m.openSettings).Ghost().Size(ui.ButtonIcon).Name("Settings"),
			"Settings",
		),
	).Gap(4).Align(widget.AlignCenter)).Pad(8)
}

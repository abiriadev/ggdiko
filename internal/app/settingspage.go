package app

import (
	"image/color"
	"strconv"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/icons"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// The pages of the settings, by the names Discord gives them.
const (
	pageAccount       = "My Account"
	pageAppearance    = "Appearance"
	pageAccessibility = "Accessibility"
	pageNotifications = "Notifications"
	pageTime          = "Language & Time"
)

const (
	settingsWidth   = 920
	settingsHeight  = 600
	settingsSidebar = 216
)

// openSettings shows what can be chosen about the client itself, laid out
// as Discord's settings are: the pages down the side, the shown one beside
// them.
func (m *Model) openSettings(u ggui.UI) {
	page := ggui.State(pageAccount)
	var dialog ggui.OverlayHandle
	close := func(ggui.UI) { dialog.Dismiss() }

	row := func(name string, icon *icons.Widget) ggui.Widget {
		shown := ggui.Map(page, func(p string) bool { return p == name })
		return listRow(name, shown, false, widget.Row(
			icon.Size(18),
			widget.Expanded(widget.Text(name).Size(15).NoWrap().Ellipsis()),
		).Gap(10).Align(widget.AlignCenter), ggui.SetTo(page, name)).Pad(6, 8)
	}
	heading := func(text string) ggui.Widget {
		return widget.Padding(widget.Text(text).Size(12).Weight(ggui.WeightSemibold).Color(channelColor).NoWrap(), 14, 8, 4, 8)
	}
	logOut := ui.ButtonWith(widget.Row(
		lucide.LogOut.Icon().Size(18),
		widget.Expanded(widget.Text("Log Out").Size(15).NoWrap()),
	).Gap(10).Align(widget.AlignCenter), func(u ggui.UI) {
		dialog.Dismiss()
		m.Logout(u)
	}).Variant(rowDanger).Start().Radius(8).Pad(6, 8).Name("Log Out")
	side := widget.Box(widget.Column(
		settingsFace(m),
		widget.Expanded(widget.Scroll(widget.Column(
			heading("User Settings"),
			row(pageAccount, lucide.CircleUser.Icon()),
			heading("App Settings"),
			row(pageAppearance, lucide.Palette.Icon()),
			row(pageAccessibility, lucide.Accessibility.Icon()),
			row(pageNotifications, lucide.Bell.Icon()),
			row(pageTime, lucide.Languages.Icon()),
			widget.Padding(ui.Divider(), 8, 8),
			logOut,
		).Gap(2).Stretch())),
	).Stretch()).Width(settingsSidebar)

	header := widget.Row(
		widget.Expanded(widget.TextOf(page).Size(20).Weight(ggui.WeightSemibold).Color(strongColor).NoWrap()),
		ui.Tooltip(ui.ButtonWith(lucide.X.Icon().Size(18).Color(subtleColor), close).
			Ghost().Size(ui.ButtonIcon).Name("Close settings"), "Close (Esc)"),
	).Align(widget.AlignCenter)
	body := ggui.View(page, func(p string) ggui.Widget {
		var parts []ggui.Widget
		switch p {
		case pageAppearance:
			parts = m.appearancePage()
		case pageAccessibility:
			parts = m.accessibilityPage()
		case pageNotifications:
			parts = m.notificationsPage()
		case pageTime:
			parts = m.timePage()
		default:
			parts = m.accountPage(close)
		}
		return widget.Scroll(widget.Padding(widget.Column(parts...).Gap(24).Stretch(), 4, 12, 16, 0))
	})
	content := widget.Row(
		side,
		ui.Divider().Vertical(),
		widget.Expanded(widget.Padding(widget.Column(header, widget.Expanded(body)).Gap(16).Stretch(), 0, 0, 0, 20)),
	).Gap(8).Stretch()
	dialog = u.Present(ui.Dialog("", widget.Box(content).Height(settingsHeight)).
		Name("Settings").Width(settingsWidth).CloseButton(false))
}

// rowDanger is a row of the settings that cannot be taken back.
var rowDanger = ui.NewVariant("row-danger", func(t *theme.Theme) ui.ButtonStyle {
	return ui.ButtonStyle{Hover: t.Accent, Label: t.Destructive, HoverLabel: t.Destructive}
})

// settingsFace is the account over the pages of the settings.
func settingsFace(m *Model) ggui.Widget {
	return ggui.View(m.Me, func(me backend.User) ggui.Widget {
		return widget.Padding(widget.Row(
			picture(me.AvatarURL, me.Name, 36, 18),
			widget.Expanded(widget.Column(
				widget.Text(me.Name).Size(15).Weight(ggui.WeightMedium).Color(strongColor).NoWrap().Ellipsis(),
				ui.Caption(me.Username).NoWrap().Ellipsis(),
			).Stretch()),
		).Gap(10).Align(widget.AlignCenter), 4, 8, 6, 8)
	})
}

// setting is one choice of a page: what it is, what it does, and the
// control that makes it.
func setting(title, note string, control ggui.Widget) ggui.Widget {
	parts := []ggui.Widget{widget.Text(title).Size(16).Weight(ggui.WeightMedium).Color(strongColor)}
	if note != "" {
		parts = append(parts, widget.Text(note).Size(14).Color(theme.MutedFg))
	}
	if control != nil {
		parts = append(parts, widget.Padding(control, 6, 0, 0, 0))
	}
	return widget.Column(parts...).Gap(4).Stretch()
}

// switchSetting is a choice to turn on or off, with the switch at its end.
func switchSetting(title, note string, on ggui.Binding[bool]) ggui.Widget {
	return widget.Row(
		widget.Expanded(setting(title, note, nil)),
		ui.Switch(on, "").Name(title),
	).Gap(16).Align(widget.AlignCenter)
}

// shapeField is one choice of the client's shape, to bind a control to.
func shapeField[T any](m *Model, get func(Shape) T, set func(*Shape, T)) ggui.Binding[T] {
	return ggui.Bind(
		func(r ggui.Read) T { return get(r.Get(m.Shape)) },
		func(u ggui.UI, v T) {
			s := u.Peek(m.Shape)
			set(&s, v)
			u.Set(m.Shape, s)
		},
	)
}

func pixels(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) + "px" }

func (m *Model) appearancePage() []ggui.Widget {
	density := shapeField(m, func(s Shape) Density { return s.Density }, func(s *Shape, v Density) { s.Density = v })
	compact := shapeField(m, func(s Shape) bool { return s.Compact }, func(s *Shape, v bool) { s.Compact = v })
	avatars := shapeField(m, func(s Shape) bool { return s.CompactAvatars }, func(s *Shape, v bool) { s.CompactAvatars = v })
	font := shapeField(m, func(s Shape) float64 { return s.FontSize }, func(s *Shape, v float64) { s.FontSize = v })
	gap := shapeField(m, func(s Shape) float64 { return s.GroupGap }, func(s *Shape, v float64) { s.GroupGap = v })
	percent := func(s float64) string { return strconv.Itoa(int(s*100+0.5)) + "%" }
	display := func(compact bool) string {
		if compact {
			return "Compact"
		}
		return "Cozy"
	}
	swatches := make([]ggui.Widget, len(themeChoices))
	for i, c := range themeChoices {
		swatches[i] = themeSwatch(m, c)
	}
	return []ggui.Widget{
		setting("Theme", "Adjust the color of the interface for better visibility.", widget.Row(swatches...).Gap(12)),
		setting("UI Density", "Adjust the space between server, channel, and member lists.",
			ui.ToggleGroup(density).Options(densities).Format(Density.String).Name("UI Density")),
		setting("Message Display", "Cozy is modern, beautiful, and easy on your eyes. Compact fits more messages on screen at one time.",
			ui.ToggleGroup(compact).Options([]bool{false, true}).Format(display).Name("Message Display")),
		switchSetting("Show avatars in Compact mode", "", avatars),
		setting("Chat Font Scaling", "", ui.ToggleGroup(font).Options(fontSizes).Format(pixels).Name("Chat Font Scaling")),
		setting("Space Between Message Groups", "", ui.ToggleGroup(gap).Options(groupGaps).Format(pixels).Name("Space Between Message Groups")),
		setting("Zoom Level", "The size of every text in the client.",
			ui.ToggleGroup(m.TextScale).Options(textScales).Format(percent).Name("Zoom Level")),
	}
}

// themeSwatch is one theme to choose, as a disc of its color; the one
// chosen has a ring.
func themeSwatch(m *Model, c ThemeChoice) ggui.Widget {
	var face ggui.Widget
	if c == ThemeSystem {
		face = widget.Box(widget.Center(lucide.RefreshCw.Icon().Size(20).Color(looks[ThemeDark].text))).
			Size(44, 44).Radius(22).Fill(looks[ThemeDark].chat).Border(1, theme.Border)
	} else {
		face = widget.EmptyBox().Size(44, 44).Radius(22).Fill(looks[c].chat).Border(1, theme.Border)
	}
	ring := ggui.Map(m.ThemeMode, func(now ThemeChoice) color.Color {
		if now == c {
			return blurple
		}
		return color.RGBA{}
	})
	disc := widget.Box(widget.Box(face).Pad(2).Radius(24).Fill(theme.Popover)).Pad(2).Radius(26).BindFill(ring)
	chosen := ggui.Map(m.ThemeMode, func(now ThemeChoice) bool { return now == c })
	return ui.Tooltip(
		ui.ButtonWith(disc, ggui.SetTo(m.ThemeMode, c)).Ghost().Pad(0).Radius(26).Name(c.String()+" theme").BindSelected(chosen),
		c.String(),
	)
}

func (m *Model) accessibilityPage() []ggui.Widget {
	names := shapeField(m, func(s Shape) bool { return !s.PlainNames }, func(s *Shape, v bool) { s.PlainNames = !v })
	send := shapeField(m, func(s Shape) bool { return s.SendButton }, func(s *Shape, v bool) { s.SendButton = v })
	return []ggui.Widget{
		switchSetting("Show role colors in names", "The colors of roles in the list of members.", names),
		switchSetting("Show Send Message button", "Enter sends a message with or without the button.", send),
	}
}

func (m *Model) notificationsPage() []ggui.Widget {
	return []ggui.Widget{
		switchSetting("Enable Desktop Notifications",
			"Which messages you are notified of follows your settings on Discord. Do Not Disturb silences them all.", m.Notify),
		switchSetting("Play a sound with notifications", "", m.NotifySound),
	}
}

func (m *Model) timePage() []ggui.Widget {
	hour24 := shapeField(m, func(s Shape) bool { return s.Hour24 }, func(s *Shape, v bool) { s.Hour24 = v })
	format := func(v bool) string {
		if v {
			return "24-hour"
		}
		return "12-hour"
	}
	return []ggui.Widget{
		setting("Time Format", "How the times of messages are written.",
			ui.ToggleGroup(hour24).Options([]bool{false, true}).Format(format).Name("Time Format")),
	}
}

// accountPage is the account signed in: who it is, and how it shows to
// others.
func (m *Model) accountPage(close ggui.Action) []ggui.Widget {
	card := ggui.View(m.Me, func(me backend.User) ggui.Widget {
		return widget.Box(widget.Row(
			ggui.View(m.Self, func(s backend.Self) ggui.Widget {
				return withStatus(picture(me.AvatarURL, me.Name, 64, 32), s.Status, theme.Card)
			}),
			widget.Expanded(widget.Column(
				widget.Text(me.Name).Size(20).Weight(ggui.WeightSemibold).Color(strongColor).NoWrap().Ellipsis(),
				widget.Text(me.Username).Size(14).Color(theme.MutedFg).NoWrap().Ellipsis(),
			).Gap(2).Stretch()),
			ui.Button("View Profile", func(u ggui.UI) {
				close(u)
				m.port.Post(func(u ggui.UI) { m.ShowProfile(u, u.Peek(m.Me)) })
			}).Name("View my profile"),
		).Gap(16).Align(widget.AlignCenter)).Pad(16).Radius(8).Fill(theme.Card).Border(1, theme.Border)
	})
	status := ggui.Bind(
		func(r ggui.Read) backend.Status { return r.Get(m.Self).Status },
		func(u ggui.UI, s backend.Status) { m.SetStatus(u, s) },
	)
	statusName := func(s backend.Status) string {
		switch s {
		case backend.StatusOnline:
			return "Online"
		case backend.StatusIdle:
			return "Idle"
		case backend.StatusDND:
			return "Do Not Disturb"
		}
		return "Invisible"
	}
	custom := ggui.Map(m.Self, func(s backend.Self) string {
		if s.Custom == "" {
			return "None set."
		}
		return s.Custom
	})
	return []ggui.Widget{
		card,
		setting("Status", "How you show to others.",
			ui.ToggleGroup(status).Options([]backend.Status{backend.StatusOnline, backend.StatusIdle, backend.StatusDND, backend.StatusInvisible}).
				Format(statusName).Name("Status")),
		widget.Row(
			widget.Expanded(widget.Column(
				widget.Text("Custom Status").Size(16).Weight(ggui.WeightMedium).Color(strongColor),
				widget.TextOf(custom).Size(14).Color(theme.MutedFg),
			).Gap(4).Stretch()),
			ui.Button("Edit", func(u ggui.UI) {
				close(u)
				m.port.Post(m.customStatusDialog)
			}).Outline().Name("Edit custom status"),
		).Gap(16).Align(widget.AlignCenter),
	}
}

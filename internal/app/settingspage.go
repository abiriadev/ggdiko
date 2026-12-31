package app

import (
	"image/color"
	"slices"
	"strconv"
	"strings"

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
	pageAccount       = "Account"
	pageNotifications = "Notifications"
	pageVoice         = "Voice & Video"
	pageAppearance    = "Appearance"
	pageAccessibility = "Accessibility"
	pageTime          = "Language & Time"
)

// The sizes of the settings, as Discord's own window of them is measured.
const (
	settingsMargin  = 40
	settingsRadius  = 12
	settingsSidebar = 252
	settingsColumn  = 696
)

// settingsPage is one page of a window of settings: where it stands in
// the list, the words it is found by, and what it shows.
type settingsPage struct {
	name  string
	group string
	icon  func() *icons.Widget
	finds string
	// body makes the page, given the way to close the window.
	body func(shut ggui.Action) ggui.Widget
}

// userPages are the pages of the client's own settings.
func (m *Model) userPages() []settingsPage {
	sections := func(make func() []ggui.Widget) func(ggui.Action) ggui.Widget {
		return func(ggui.Action) ggui.Widget { return sectioned(make()...) }
	}
	return []settingsPage{
		{pageAccount, "", lucide.CircleUser.Icon, "account info display name username status custom status online idle do not disturb invisible",
			func(shut ggui.Action) ggui.Widget { return sectioned(m.accountPage(shut)...) }},
		{pageProfiles, "", lucide.IdCard.Icon, "profiles display name pronouns avatar banner about me bio nickname decoration nameplate theme nitro",
			func(ggui.Action) ggui.Widget { return m.profilesPage() }},
		{pageNotifications, "", lucide.Bell.Icon, "notifications desktop sounds", sections(m.notificationsPage)},
		{pageVoice, "", lucide.Mic.Icon, "voice video screen share sound audio", sections(m.voicePage)},
		{pageAppearance, "Experience", lucide.Palette.Icon, "appearance theme light ash dark onyx device messages avatars chat box send message button",
			sections(m.appearancePage)},
		{pageAccessibility, "Experience", lucide.Accessibility.Icon,
			"accessibility text size chat font zoom density compact spacious message display space between message groups role colors",
			sections(m.accessibilityPage)},
		{pageTime, "Experience", lucide.Languages.Icon, "language time format 12-hour 24-hour clock", sections(m.timePage)},
	}
}

// sectioned lays the sections of a page out down a column of the width
// Discord gives it, ruled off from one another.
func sectioned(sections ...ggui.Widget) ggui.Widget {
	parts := make([]ggui.Widget, 0, 2*len(sections))
	for i, s := range sections {
		if i > 0 {
			parts = append(parts, widget.Padding(ui.Divider(), 40, 0))
		}
		parts = append(parts, s)
	}
	column := widget.Box(widget.Column(parts...).Stretch()).MaxWidth(settingsColumn)
	return widget.Scroll(widget.Padding(widget.Align(column).At(0.5, 0), 56, 24, 64, 24))
}

// openSettings shows what can be chosen about the client itself.
func (m *Model) openSettings(u ggui.UI) {
	m.settingsWindow(u, settingsFace(m), m.userPages(), func(shut ggui.Action) ggui.Widget {
		return ui.ButtonWith(widget.Row(
			lucide.LogOut.Icon().Size(20),
			widget.Expanded(widget.Text("Log Out").Size(16).NoWrap()),
		).Gap(8).Align(widget.AlignCenter), func(u ggui.UI) {
			shut(u)
			m.Logout(u)
		}).Variant(rowDanger).Start().Radius(8).Pad(8).Name("Log Out")
	})
}

// openProfiles opens the settings at the page the profile is changed on.
func (m *Model) openProfiles(u ggui.UI) {
	m.openSettings(u)
	u.Set(m.settingsAt, pageProfiles)
}

// settingsWindow shows pages of settings in a window like Discord's: the
// pages down the side under head with a field to find one by, the shown
// page beside them under its name. last, if any, makes the row under the
// pages: the way out that cannot be taken back.
func (m *Model) settingsWindow(u ggui.UI, head ggui.Widget, all []settingsPage, last func(shut ggui.Action) ggui.Widget) {
	if len(all) == 0 {
		return
	}
	page := ggui.State(all[0].name)
	m.settingsAt = page
	query := ggui.State("")
	var shown ggui.OverlayHandle
	shut := func(ggui.UI) { shown.Dismiss() }

	row := func(p settingsPage) ggui.Widget {
		on := ggui.Equal(page, p.name)
		return listRow(p.name, on, false, widget.Row(
			p.icon().Size(20),
			widget.Expanded(widget.Text(p.name).Size(16).NoWrap().Ellipsis()),
		).Gap(8).Align(widget.AlignCenter), ggui.SetTo(page, p.name)).Pad(8)
	}
	pages := ggui.View(query, func(q string) ggui.Widget {
		q = strings.ToLower(strings.TrimSpace(q))
		var rows []ggui.Widget
		group := all[0].group
		for _, p := range all {
			if q != "" && !strings.Contains(p.finds, q) && !strings.Contains(strings.ToLower(p.name), q) {
				continue
			}
			if p.group != group {
				group = p.group
				rows = append(rows, widget.Padding(ui.Divider(), 8, 0))
				if group != "" {
					rows = append(rows, widget.Padding(widget.Text(group).Size(14).Weight(ggui.WeightMedium).Color(channelColor).NoWrap(), 0, 8, 6, 8))
				}
			}
			rows = append(rows, row(p))
		}
		if len(rows) == 0 {
			return widget.Padding(widget.Text("No settings found.").Size(14).Color(theme.MutedFg), 8)
		}
		if q == "" && last != nil {
			rows = append(rows, widget.Padding(ui.Divider(), 8, 0), last(shut))
		}
		return widget.Column(rows...).Stretch()
	})
	find := widget.Box(widget.Row(
		lucide.Search.Icon().Size(18).Color(subtleColor),
		widget.Expanded(widget.TextInput(query).Lines(1).Name("Search settings").Placeholder("Search").
			Style(ggui.TextStyle{Size: 16})),
	).Gap(10).Align(widget.AlignCenter)).Height(40).Pad(0, 12).Radius(8).Border(1, theme.Border)
	side := widget.Box(widget.Column(
		widget.Padding(head, 8, 8, 16, 8),
		find,
		widget.Expanded(widget.Scroll(widget.Padding(pages, 12, 0, 16, 0))),
	).Stretch()).Width(settingsSidebar).Pad(16, 16, 0, 16)

	header := widget.Box(widget.Row(
		widget.Expanded(widget.TextOf(page).Size(16).Weight(ggui.WeightMedium).Color(strongColor).NoWrap()),
		ui.Tooltip(ui.ButtonWith(lucide.X.Icon().Size(20).Color(subtleColor), shut).
			Ghost().Size(ui.ButtonIcon).Name("Close settings"), "Close"),
	).Align(widget.AlignCenter)).Height(headerHeight).Pad(0, 8, 0, 16)
	body := ggui.View(page, func(name string) ggui.Widget {
		for _, p := range all {
			if p.name == name {
				return p.body(shut)
			}
		}
		return ggui.Empty()
	})
	window := widget.Box(widget.Row(
		side,
		ui.Divider().Vertical(),
		widget.Expanded(widget.Column(header, ui.Divider(), widget.Expanded(body)).Stretch()),
	).Stretch()).Radius(settingsRadius).Clip().Fill(theme.Bg).Border(1, theme.Border)
	// From the client's own port: a window opened from a button would
	// close with it, as soon as what the button is drawn from changes.
	m.port.Post(func(u ggui.UI) {
		shown = u.Present(ggui.NewOverlay(ggui.OverlaySpec{
			Layer: ggui.LayerModal, Modal: true, TrapFocus: true, DismissOnEsc: true, DismissOnScrim: true,
			Scrim: color.RGBA{A: 0xb3},
			Build: func(func()) ggui.Widget { return widget.Padding(window, settingsMargin) },
		}))
	})
}

// rowDanger is a row of the settings that cannot be taken back.
var rowDanger = ui.NewVariant("row-danger", func(t *theme.Theme) ui.ButtonStyle {
	return ui.ButtonStyle{Hover: t.Accent, Label: t.Destructive, HoverLabel: t.Destructive}
})

// settingsFace is the account over the pages of the settings.
func settingsFace(m *Model) ggui.Widget {
	return ggui.View(m.Me, func(me backend.User) ggui.Widget {
		return widget.Row(
			picture(me.AvatarURL, me.Name, 48, 24),
			widget.Expanded(widget.Column(
				widget.Text(me.Name).Size(16).Weight(ggui.WeightMedium).Color(strongColor).NoWrap().Ellipsis(),
				widget.Text(me.Username).Size(14).Color(channelColor).NoWrap().Ellipsis(),
			).Gap(2).Stretch()),
		).Gap(12).Align(widget.AlignCenter)
	})
}

// section is a part of a page under its heading.
func section(title string, settings ...ggui.Widget) ggui.Widget {
	parts := append([]ggui.Widget{
		widget.Padding(widget.Text(title).Size(24).Weight(ggui.WeightMedium).Color(strongColor), 0, 0, 4, 0),
	}, settings...)
	return widget.Column(parts...).Gap(28).Stretch()
}

// label is what a setting is and, under it, what it does.
func label(title, note string) ggui.Widget {
	parts := []ggui.Widget{widget.Text(title).Size(16).Weight(ggui.WeightMedium).Color(strongColor)}
	if note != "" {
		parts = append(parts, widget.Text(note).Size(14).Color(theme.MutedFg))
	}
	return widget.Column(parts...).Gap(4).Stretch()
}

// setting is one choice of a page, with the control that makes it under
// its name.
func setting(title, note string, control ggui.Widget) ggui.Widget {
	return widget.Column(label(title, note), control).Gap(8).Stretch()
}

// switchSetting is a choice to turn on or off, with the switch at its end.
func switchSetting(title, note string, on ggui.Binding[bool]) ggui.Widget {
	return widget.Row(
		widget.Expanded(label(title, note)),
		ui.Switch(on, "").Name(title),
	).Gap(16).Align(widget.AlignStart)
}

// stops is a slider over the values offered and no others, with each
// written over it, as Discord's are.
func stops(name string, value ggui.Binding[float64], offered []float64, write func(float64) string) ggui.Widget {
	at := ggui.Bind(
		func(r ggui.Read) float64 { return float64(max(slices.Index(offered, r.Get(value)), 0)) },
		func(u ggui.UI, i float64) { u.Set(value, offered[int(i+0.5)]) },
	)
	marks := make([]ggui.Widget, 0, 2*len(offered))
	for i, v := range offered {
		if i > 0 {
			marks = append(marks, widget.Spacer())
		}
		marks = append(marks, widget.Text(write(v)).Size(12).Weight(ggui.WeightMedium).Color(theme.MutedFg).NoWrap())
	}
	return widget.Column(
		widget.Row(marks...),
		ui.Slider(at, 0, float64(len(offered)-1)).Step(1).LargeStep(1).Name(name),
	).Gap(8).Stretch()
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
	device := ggui.Bind(
		func(r ggui.Read) bool { return r.Get(m.ThemeMode) == ThemeSystem },
		func(u ggui.UI, on bool) {
			if on {
				u.Set(m.ThemeMode, ThemeSystem)
			} else if u.Peek(m.ThemeMode) == ThemeSystem {
				u.Set(m.ThemeMode, ThemeDark)
			}
		},
	)
	swatches := make([]ggui.Widget, len(themeChoices))
	for i, c := range themeChoices {
		swatches[i] = themeSwatch(m, c)
	}
	compact := ggui.Map(m.Shape, func(s Shape) bool { return s.Compact })
	avatars := shapeField(m, func(s Shape) bool { return !s.Compact || s.CompactAvatars }, func(s *Shape, v bool) { s.CompactAvatars = v })
	send := shapeField(m, func(s Shape) bool { return s.SendButton }, func(s *Shape, v bool) { s.SendButton = v })
	return []ggui.Widget{
		section("Theme",
			switchSetting("Same as Device Theme", "Match your device's light or dark mode.", device),
			widget.Column(
				widget.Text("Default Themes").Size(16).Weight(ggui.WeightSemibold).Color(strongColor),
				widget.Row(swatches...).Gap(8),
			).Gap(16).Stretch(),
		),
		section("Messages",
			widget.Row(
				widget.Expanded(label("Show user avatars", "To hide avatars, go to Accessibility and select Compact under Chat Message Display.")),
				ui.Switch(avatars, "").Name("Show user avatars").BindDisabled(ggui.Map(compact, func(c bool) bool { return !c })),
			).Gap(16).Align(widget.AlignStart),
		),
		section("Chat Box",
			switchSetting("Show send message button", "", send),
		),
	}
}

// themeSwatch is one theme to choose, as a tile of its color; the one
// chosen has a ring and a check.
func themeSwatch(m *Model, c ThemeChoice) ggui.Widget {
	const size, radius = 48, 8
	var face ggui.Widget
	if c == ThemeSystem {
		face = widget.Box(widget.Center(lucide.RefreshCw.Icon().Size(22).Color(looks[ThemeLight].text))).
			Size(size, size).Radius(radius).Fill(looks[ThemeLight].chat).Border(1, theme.Border)
	} else {
		face = widget.EmptyBox().Size(size, size).Radius(radius).Fill(looks[c].chat).Border(1, theme.Border)
	}
	chosen := ggui.Equal(m.ThemeMode, c)
	ring := ggui.Map(chosen, func(on bool) color.Color {
		if on {
			return blurple
		}
		return color.RGBA{}
	})
	check := ggui.If(chosen, func() ggui.Widget {
		return widget.Align(widget.Box(widget.Center(lucide.Check.Icon().Size(12).Color(color.White))).
			Size(18, 18).Radius(9).Fill(blurple)).Right().Top()
	})
	tile := widget.Stack(widget.Padding(widget.Box(face).Pad(2).Radius(radius+2).BindFill(ring), 4)).Over(check)
	return ui.Tooltip(
		ui.ButtonWith(tile, ggui.SetTo(m.ThemeMode, c)).Ghost().Pad(0).Radius(radius+6).Name(c.String()+" theme").BindSelected(chosen),
		c.String(),
	)
}

func (m *Model) accessibilityPage() []ggui.Widget {
	font := shapeField(m, func(s Shape) float64 { return s.FontSize }, func(s *Shape, v float64) { s.FontSize = v })
	density := shapeField(m, func(s Shape) Density { return s.Density }, func(s *Shape, v Density) { s.Density = v })
	compact := shapeField(m, func(s Shape) bool { return s.Compact }, func(s *Shape, v bool) { s.Compact = v })
	gap := shapeField(m, func(s Shape) float64 { return s.GroupGap }, func(s *Shape, v float64) { s.GroupGap = v })
	plain := shapeField(m, func(s Shape) bool { return s.PlainNames }, func(s *Shape, v bool) { s.PlainNames = v })
	percent := func(s float64) string { return strconv.Itoa(int(s*100+0.5)) + "%" }
	display := func(compact bool) string {
		if compact {
			return "Compact"
		}
		return "Default"
	}
	roles := func(plain bool) string {
		if plain {
			return "Don't show role colors"
		}
		return "Show role colors in names"
	}
	return []ggui.Widget{
		section("Text Readability",
			setting("Text size in chat", "Adjust the size of the chat font.", stops("Text size in chat", font, fontSizes, pixels)),
			setting("Zoom level", "Adjust the size of all text.", stops("Zoom level", m.TextScale, textScales, percent)),
		),
		section("Visual Density",
			setting("UI Density", "Adjust the space between server, channel, and member lists.",
				ui.Radios(density).Options(densities).Format(Density.String).Gap(16).Name("UI Density")),
			setting("Chat Message Display", "Change the appearance of chat messages.",
				ui.Radios(compact).Options([]bool{false, true}).Format(display).Gap(16).Name("Chat Message Display")),
			setting("Space Between Message Groups", "Adjust the spacing between message groups.",
				stops("Space Between Message Groups", gap, groupGaps, pixels)),
		),
		section("Color & Contrast",
			setting("Role Colors", "Choose how you would like role colors to be displayed.",
				ui.Radios(plain).Options([]bool{false, true}).Format(roles).Gap(16).Name("Role Colors")),
		),
	}
}

func (m *Model) voicePage() []ggui.Widget {
	return []ggui.Widget{
		section("Screen Share",
			switchSetting("Share sound with your screen",
				"Sends everything this computer plays along with the picture, the voices of the call included: "+
					"those who watch may hear themselves. Works on Windows, and on Linux with PipeWire or PulseAudio.", m.ShareSound),
		),
	}
}

func (m *Model) notificationsPage() []ggui.Widget {
	quiet := ggui.Bind(
		func(r ggui.Read) bool { return !r.Get(m.NotifySound) },
		func(u ggui.UI, v bool) { u.Set(m.NotifySound, !v) },
	)
	return []ggui.Widget{
		section("Overview",
			switchSetting("Enable Desktop Notifications",
				"Which messages you are notified of follows your settings on Discord. Do Not Disturb silences them all.", m.Notify),
		),
		section("Sounds",
			switchSetting("Disable All Notification Sounds", "", quiet),
		),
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
		setting("Time format", "", ui.Radios(hour24).Options([]bool{false, true}).Format(format).Gap(16).Name("Time format")),
	}
}

// accountPage is the account signed in: who it is, and how it shows to
// others.
func (m *Model) accountPage(shut ggui.Action) []ggui.Widget {
	fact := func(name string, value ggui.Widget, more ...ggui.Widget) ggui.Widget {
		parts := append([]ggui.Widget{
			widget.Expanded(widget.Text(name).Size(16).Weight(ggui.WeightMedium).Color(strongColor)),
			value,
		}, more...)
		return widget.Box(widget.Row(parts...).Gap(16).Align(widget.AlignCenter)).MinHeight(40)
	}
	said := func(read func(backend.User) string) ggui.Widget {
		return widget.TextOf(ggui.Map(m.Me, read)).Size(16).NoWrap()
	}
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
			return "You haven't set a custom status yet."
		}
		return s.Custom
	})
	return []ggui.Widget{
		section("Account Info",
			fact("Display Name", said(func(u backend.User) string { return u.Name }),
				ui.Button("View Profile", func(u ggui.UI) {
					shut(u)
					m.port.Post(func(u ggui.UI) { m.ShowProfile(u, u.Peek(m.Me)) })
				}).Secondary().Name("View my profile")),
			fact("Username", said(func(u backend.User) string { return u.Username })),
		),
		section("Status",
			setting("Online Status", "How you show to others.",
				ui.Radios(status).Options([]backend.Status{backend.StatusOnline, backend.StatusIdle, backend.StatusDND, backend.StatusInvisible}).
					Format(statusName).Gap(16).Name("Online Status")),
			fact("Custom Status", widget.TextOf(custom).Size(16).NoWrap().Ellipsis(),
				ui.Button("Edit", func(u ggui.UI) {
					shut(u)
					m.port.Post(m.customStatusDialog)
				}).Secondary().Name("Edit custom status")),
		),
	}
}

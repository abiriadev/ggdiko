package app

import (
	"context"
	"image/color"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/layout"
	"github.com/ironpark/ggui/platform"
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
	pageMessaging     = "Messaging Permissions"
	pageSystem        = "System"
	pageActivity      = "Activity Privacy"
	pageDeveloper     = "Developer"
	pageData          = "Data & Privacy"
	pageApps          = "Connected Apps"
	pageDevices       = "Logged-in Devices"
)

// The sizes of the settings, as Discord's own window of them is measured.
const (
	settingsMargin  = 40
	settingsRadius  = 12
	settingsSidebar = 252
	settingsColumn  = 696
	settingsTop     = 64 // over the first section of a page
	settingsRule    = 89 // from one section to the next
)

// noGroup is the group under the others, which has no name.
const noGroup = " "

// sectionPart is a section of a page, with its name.
type sectionPart struct {
	*widget.ColumnWidget
	title string
}

// settingsPage is one page of a window of settings: where it stands in
// the list, the words it is found by, and what it shows.
type settingsPage struct {
	name  string
	group string
	icon  func() *icons.Widget
	mark  string // the page's own mark, in place of the icon
	finds string
	// under is the page this one is a part of, and is listed as.
	under string
	// body makes the page, given the way to close the window.
	body func(shut ggui.Action) ggui.Widget
}

// userPages are the pages of the client's own settings.
func (m *Model) userPages() []settingsPage {
	sections := func(make func() []ggui.Widget) func(ggui.Action) ggui.Widget {
		return func(ggui.Action) ggui.Widget { return sectioned(make()...) }
	}
	pages := []settingsPage{
		{pageAccount, "", lucide.CircleUser.Icon, "user", "account info display name username status custom status online idle do not disturb invisible", "",
			func(shut ggui.Action) ggui.Widget { return sectioned(m.accountPage(shut)...) }},
		{pageDevices, "", lucide.CircleUser.Icon, "", "logged-in devices sessions", pageAccount, sections(m.devicesPage)},
		{pageData, "", lucide.Shield.Icon, "shield", "data privacy personalize sponsored content clips profile share", "", sections(m.dataPage)},
		{pageMessaging, "", lucide.MessageCircle.Icon, "messaging", "messaging permissions direct messages dm server members friend requests blocked accounts unblock privacy", "",
			sections(m.messagingPage)},
		{pageNotifications, "", lucide.Bell.Icon, "bell", "notifications desktop sounds badge unread", "", sections(m.notificationsPage)},
		{pageVoice, "Experience", lucide.Mic.Icon, "mic", "voice video screen share sound audio", "", sections(m.voicePage)},
		{pageAppearance, "Experience", lucide.Palette.Icon, "palette", "appearance theme light ash dark onyx device messages avatars chat box send message button images videos links " +
			"embeds previews reactions spoiler emoticons emoji preview", "",
			sections(m.appearancePage)},
		{pageAccessibility, "Experience", lucide.Accessibility.Icon, "access",
			"accessibility text size chat font zoom density compact spacious message display space between message groups role colors " +
				"underline links reduced motion gifs animated emoji stickers", "",
			sections(m.accessibilityPage)},
		{pageSystem, "Experience", lucide.Keyboard.Icon, "keyboard", "system keybinds keyboard shortcuts", "", sections(m.systemPage)},
		{pageTime, "Experience", lucide.Languages.Icon, "", "language time format auto 12-hour 24-hour clock", "", sections(m.timePage)},
		{pageActivity, "Games & Apps", lucide.Gamepad2.Icon, "activity", "activity privacy share game status", "", sections(m.activityPage)},
		{pageApps, "Games & Apps", lucide.Link.Icon, "", "connected apps connections authorized permissions deauthorize", "", sections(m.appsPage)},
		{pageDeveloper, noGroup, lucide.Code.Icon, "", "developer mode id copy", "", sections(m.developerPage)},
	}
	return pages
}

// sectionsPage is a page of sections that the window's list names, and
// goes to.
type sectionsPage struct {
	*widget.ScrollWidget
	titles []string
	offset *ggui.StateValue[float64]
	sizes  []*ggui.StateValue[ggui.Size]
	// whole is the size of all of it, and view of what is seen at once.
	whole, view *ggui.StateValue[ggui.Size]
}

// top is where a section begins, in the page.
func (p *sectionsPage) top(r ggui.Read, i int) float64 {
	out := 0.0
	for _, size := range p.sizes[:i] {
		out += r.Get(size).H + settingsRule
	}
	return out
}

// at is the section in sight.
func (p *sectionsPage) at(r ggui.Read) int {
	down, now := r.Get(p.offset), 0
	if down > 0 && down >= r.Get(p.whole).H-r.Get(p.view).H-1 {
		// The last ones may be too short to come to the top.
		return len(p.sizes) - 1
	}
	for i := range p.sizes {
		if p.top(r, i) <= down+settingsRule {
			now = i
		}
	}
	return now
}

// sectioned lays the sections of a page out down a column of the width
// Discord gives it, ruled off from one another.
func sectioned(sections ...ggui.Widget) ggui.Widget {
	parts := make([]ggui.Widget, 0, 2*len(sections))
	page := &sectionsPage{offset: ggui.State(0.0), whole: ggui.State(ggui.Size{}), view: ggui.State(ggui.Size{})}
	for i, s := range sections {
		if i > 0 {
			parts = append(parts, widget.Padding(ui.Divider(), 48, 0, 40, 0))
		}
		title := ""
		if part, ok := s.(sectionPart); ok {
			s, title = part.ColumnWidget, part.title
		}
		size := ggui.State(ggui.Size{})
		page.titles, page.sizes = append(page.titles, title), append(page.sizes, size)
		parts = append(parts, widget.Measured(s, size))
	}
	column := widget.Box(widget.Column(parts...).Stretch()).MaxWidth(settingsColumn)
	page.ScrollWidget = widget.Scroll(widget.Measured(
		widget.Padding(widget.Align(column).At(0.5, 0), settingsTop, 24, 80, 24), page.whole)).BindOffset(page.offset)
	return page
}

// openSettings shows what can be chosen about the client itself.
func (m *Model) openSettings(u ggui.UI) {
	m.loadPrivacy(u)
	m.settingsWindow(u, settingsFace(m, func(ggui.UI) { m.port.Post(m.openProfiles) }), m.userPages(), func(shut ggui.Action) ggui.Widget {
		return ui.ButtonWith(widget.Row(
			lucide.LogOut.Icon().Size(20),
			widget.Expanded(widget.Text("Log Out").Size(16).NoWrap()),
		).Gap(8).Align(widget.AlignCenter), func(u ggui.UI) {
			shut(u)
			m.Logout(u)
		}).Variant(rowDanger).Start().Radius(8).Pad(8).Name("Log Out")
	})
}

// openVoice opens the settings at the page about voice.
func (m *Model) openVoice(u ggui.UI) {
	m.openSettings(u)
	u.Set(m.settingsAt, pageVoice)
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
	// A page that is part of another is listed as that one.
	part := map[string]string{}
	for _, p := range all {
		if p.under != "" {
			part[p.name] = p.under
		}
	}
	main := ggui.Map(page, func(name string) string { return cmp(part[name], name) })
	var shown ggui.OverlayHandle
	shut := func(ggui.UI) { shown.Dismiss() }

	// inside is the shown page's own sections, which are listed under it.
	inside := ggui.State((*sectionsPage)(nil))
	row := func(p settingsPage) ggui.Widget {
		on := ggui.Equal(main, p.name)
		mark := ggui.Widget(p.icon().Size(20))
		if p.mark != "" {
			mark = glyph(p.mark, 20)
		}
		main := widget.Box(listRow(p.name, on, false, widget.Row(
			mark,
			widget.Expanded(widget.Text(p.name).Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).NoWrap().Ellipsis()),
		).Gap(8).Align(widget.AlignCenter), ggui.SetTo(page, p.name)).BindVariant(ggui.Map(on, func(on bool) *ui.ButtonVariant {
			if on {
				return settingsPageOn
			}
			return settingsPageOff
		})).Pad(8)).Height(36)
		return widget.Column(main, ggui.If(on, func() ggui.Widget {
			return ggui.View(inside, func(now *sectionsPage) ggui.Widget {
				if now == nil || len(now.titles) < 2 || now.titles[0] == "" {
					return ggui.Empty()
				}
				return sectionList(now)
			})
		})).Stretch()
	}
	pages := ggui.View(query, func(q string) ggui.Widget {
		q = strings.ToLower(strings.TrimSpace(q))
		var rows []ggui.Widget
		group := all[0].group
		for _, p := range all {
			if p.under != "" {
				continue
			}
			if q != "" && !strings.Contains(p.finds, q) && !strings.Contains(strings.ToLower(p.name), q) {
				continue
			}
			if p.group != group {
				group = p.group
				rows = append(rows, widget.Padding(ui.Divider(), 4, 0))
				if group != "" && group != noGroup {
					rows = append(rows, widget.Padding(widget.Text(group).Style(line18).Color(theme.MutedFg).NoWrap(), 4, 8))
				}
			}
			rows = append(rows, row(p))
		}
		if len(rows) == 0 {
			return widget.Padding(widget.Text("No settings found.").Size(14).Color(theme.MutedFg), 8)
		}
		if q == "" && last != nil {
			if group != noGroup {
				rows = append(rows, widget.Padding(ui.Divider(), 4, 0))
			}
			rows = append(rows, last(shut))
		}
		return widget.Column(rows...).Gap(4).Stretch()
	})
	find := inField(11, 12, lucide.Search.Icon().Size(16).Color(theme.Fg),
		widget.Expanded(widget.TextInput(query).Name("Search settings").Placeholder("Search").
			Style(ggui.TextStyle{Size: 16})))
	side := widget.Box(widget.Column(
		widget.Padding(head, 8, 24, 16, 24),
		widget.Padding(find, 0, 16),
		widget.Expanded(sideScroll(widget.Scroll(widget.Padding(pages, 12, 16, 16, 16)))),
	).Stretch()).Width(settingsSidebar-1).Pad(16, 0, 0, 0)

	header := widget.Box(widget.Row(
		widget.Expanded(ggui.View(page, func(name string) ggui.Widget {
			title := widget.Text(name).Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).NoWrap()
			over := part[name]
			if over == "" {
				return title
			}
			return widget.Row(
				ui.ButtonWith(widget.Row(
					lucide.ArrowLeft.Icon().Size(16),
					widget.Text(over).Size(16).LineHeight(1.25).Weight(ggui.WeightRegular).NoWrap(),
				).Gap(16).Align(widget.AlignCenter), ggui.SetTo(page, over)).Variant(sectionDim).Pad(0).Radius(4).Name("Back to "+over),
				widget.Text("/").Size(16).Color(subtleColor), title,
			).Gap(8).Align(widget.AlignCenter)
		})),
		ui.Tooltip(ui.ButtonWith(lucide.X.Icon().Size(20).Color(subtleColor), shut).
			Variant(headerIcon).Size(tool32).Name("Close settings"), "Close"),
	).Align(widget.AlignCenter)).Height(headerHeight).Pad(0, 8, 0, 16)
	body := ggui.View(page, func(name string) ggui.Widget {
		for _, p := range all {
			if p.name == name {
				body := p.body(shut)
				parts, _ := body.(*sectionsPage)
				m.port.Post(ggui.SetTo(inside, parts))
				if parts != nil {
					return widget.Measured(parts.ScrollWidget, parts.view)
				}
				return body
			}
		}
		return ggui.Empty()
	})
	window := widget.Box(widget.Row(
		side,
		widget.EmptyBox().Width(1).Fill(barLine),
		widget.Expanded(widget.Box(widget.Column(header, widget.EmptyBox().Height(1).Fill(barLine), widget.Expanded(wideBar(body))).Stretch()).Fill(panelFill)),
	).Stretch()).Radius(settingsRadius).Clip().Fill(theme.Bg).Border(1, theme.Border)
	// From the client's own port: a window opened from a button would
	// close with it, as soon as what the button is drawn from changes.
	m.port.Post(func(u ggui.UI) {
		shown = u.Present(ggui.NewOverlay(ggui.OverlaySpec{
			Layer: ggui.LayerModal, Modal: true, TrapFocus: true, DismissOnEsc: true, DismissOnScrim: true,
			Scrim: windowScrim,
			Build: func(func()) ggui.Widget { return widget.Padding(window, settingsMargin) },
		}))
	})
}

// sectionList is the names of a page's sections under its own, down a line
// that is lit beside the one in sight.
func sectionList(p *sectionsPage) ggui.Widget {
	const pitch = 36
	now := ggui.Derived(p.at)
	rows := make([]ggui.Widget, len(p.titles))
	for i, title := range p.titles {
		ink := ggui.Map(now, func(at int) *ui.ButtonVariant {
			if at == i {
				return sectionLit
			}
			return sectionDim
		})
		rows[i] = widget.Box(ui.ButtonWith(widget.Text(title).Size(16).LineHeight(1.25).Weight(ggui.WeightRegular).NoWrap().Ellipsis(), func(u ggui.UI) {
			top := 0.0
			for _, size := range p.sizes[:i] {
				top += u.Peek(size).H + settingsRule
			}
			u.Set(p.offset, top)
		}).BindVariant(ink).Start().Pad(8, 0).Radius(4).Name("Section " + title)).Height(pitch)
	}
	high := float64(pitch * len(rows))
	return widget.Stack(widget.Padding(widget.Column(rows...).Stretch(), 0, 0, 0, 36)).
		Over(widget.Align(widget.EmptyBox().Size(2, high-16).Radius(1).Fill(rowTint)).Left(), ggui.EdgeInsets{Left: 17}).
		Over(ggui.View(now, func(at int) ggui.Widget {
			return widget.Align(widget.Padding(widget.EmptyBox().Size(2, 20).Radius(1).Fill(strongColor), float64(pitch*at+8), 0, 0, 17)).At(0, 0)
		}))
}

// The looks of a page's name in the list, which are fainter than those of
// a channel, and of a section's name under it.
var (
	settingsPageOff = buttonLook("settings-page", func(t *theme.Theme) ui.ButtonStyle {
		return ui.ButtonStyle{Hover: mutedFill, Label: t.MutedFg, HoverLabel: strongColor}
	})
	settingsPageOn = buttonLook("settings-page-shown", func(*theme.Theme) ui.ButtonStyle {
		return ui.ButtonStyle{Fill: hoveredFill, Hover: hoveredFill, Label: strongColor, HoverLabel: strongColor}
	})
	sectionDim = buttonLook("section-dim", func(t *theme.Theme) ui.ButtonStyle {
		return ui.ButtonStyle{Label: theme.MutedFg.In(t), HoverLabel: strongColor.In(t)}
	})
	sectionLit = buttonLook("section-lit", func(t *theme.Theme) ui.ButtonStyle {
		return ui.ButtonStyle{Label: strongColor.In(t), HoverLabel: strongColor.In(t)}
	})
)

// rowDanger is a row of the settings that cannot be taken back.
var rowDanger = buttonLook("row-danger", func(t *theme.Theme) ui.ButtonStyle {
	return ui.ButtonStyle{Hover: dangerTint, Label: t.Destructive, HoverLabel: t.Destructive}
})

// settingsFace is the account over the pages of the settings, with the way
// to its profile.
func settingsFace(m *Model, edit ggui.Action) ggui.Widget {
	return ggui.View(m.Me, func(me backend.User) ggui.Widget {
		return ui.ButtonWith(widget.Row(
			face(me, 48),
			widget.Expanded(widget.Column(
				widget.Text(me.Name).Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).Color(strongColor).NoWrap().Ellipsis(),
				widget.Row(widget.Text("Edit Profiles").Size(14).LineHeight(18.0/14).Weight(ggui.WeightRegular).Color(theme.MutedFg).NoWrap(), glyph("pencil", 12).Color(theme.MutedFg)).Gap(4).Align(widget.AlignCenter),
			).Gap(2).Stretch()),
		).Gap(12).Align(widget.AlignCenter), edit).Ghost().Start().Pad(0).Radius(8).Name("Edit Profiles")
	})
}

// sectionShort is what the list calls a section whose heading is longer.
var sectionShort = map[string]string{
	"Direct Message (DM) Permissions": "Direct Messages",
	"Friend Request Permissions":      "Friend Requests",
}

// section is a part of a page under its heading.
func section(title string, settings ...ggui.Widget) ggui.Widget {
	return sectionNoted(title, "", settings...)
}

// sectionNoted is a section with a line under its heading.
func sectionNoted(title, note string, settings ...ggui.Widget) ggui.Widget {
	if note == "" {
		return sectionNamed(title, nil, settings...)
	}
	return sectionNamed(title, widget.Text(note).Size(14).LineHeight(18.0/14).Color(subtleColor), settings...)
}

func sectionNamed(title string, note ggui.Widget, settings ...ggui.Widget) ggui.Widget {
	parts := append([]ggui.Widget{
		widget.Padding(widget.Text(title).Size(24).LineHeight(32.0/24).Weight(ggui.WeightMedium).Color(strongColor), 0, 0, 5, 0),
	}, settings...)
	if note != nil {
		parts[0] = widget.Column(parts[0], note).Stretch()
	}
	return sectionPart{widget.Column(parts...).Gap(24).Stretch(), cmp(sectionShort[title], title)}
}

// label is what a setting is and, under it, what it does.
func label(title, note string) ggui.Widget {
	if note == "" {
		return labelOf(title, nil)
	}
	return labelOf(title, widget.Text(note).Size(14).LineHeight(18.0/14).Color(subtleColor))
}

func labelOf(title string, note ggui.Widget) ggui.Widget {
	parts := []ggui.Widget{widget.Text(title).Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).Color(strongColor)}
	if note != nil {
		parts = append(parts, note)
	}
	return widget.Column(parts...).Gap(4).Stretch()
}

// setting is one choice of a page, with the control that makes it under
// its name.
func setting(title, note string, control ggui.Widget) ggui.Widget {
	return widget.Column(label(title, note), control).Gap(8).Stretch()
}

// radioList is the values to choose one of, one under the other.
func radioList[T comparable](name string, value ggui.Binding[T], offered []T, write func(T) string) ggui.Widget {
	return widget.Padding(theme.Override(func(t *theme.Tokens) { t.ControlGap, t.InputBorder = layout.Px(12), thin(0x97979f, 0x70) },
		bodyText(ui.Radios(value).Options(offered).Format(write).Gap(16).Name(name))), 8, 0, 4, 0)
}

// bodyText gives a control the size of the text of the settings.
func bodyText(control ggui.Widget) ggui.Widget {
	return widget.Styled(control).Size(16).LineHeight(1.25)
}

// tallSelect gives a list that opens the height Discord's have.
func tallSelect(control ggui.Widget) ggui.Widget {
	return theme.Override(func(t *theme.Tokens) {
		t.FieldPad = ggui.EdgeInsets{Top: 10, Right: 12, Bottom: 10, Left: 12}
		t.IconSize = layout.Px(20)
	}, bodyText(control))
}

// barSlider is a slider with the line and the knob of Discord's.
func barSlider(control ggui.Widget) ggui.Widget {
	// A token takes a color, not the name of one: they are looked up first.
	var line, ring color.Color = color.Transparent, color.White
	return ggui.WithEnv(func(env ggui.Env) ggui.Env {
		line, ring = ggui.ResolveColor(stopLine, env), ggui.ResolveColor(knobLine, env)
		return env
	}, theme.Override(func(t *theme.Tokens) { t.Muted, t.Ring = line, ring }, control))
}

// legend heads some settings that are of one kind.
func legend(text string) ggui.Widget {
	return widget.Padding(widget.Text(text).Size(16).LineHeight(1.75).Weight(ggui.WeightSemibold).Color(strongColor), 3, 0, 0, 0)
}

// related leads to a page with more of what this one is about.
func (m *Model) related(page, mark, note string) ggui.Widget {
	return widget.Column(
		widget.Text("Related Settings").Size(16).LineHeight(1.25).Weight(ggui.WeightSemibold).Color(channelColor),
		ui.ButtonWith(widget.Row(
			widget.Box(widget.Center(glyph(mark, 24))).Size(48, 48).Radius(8).Fill(thin(0x97979f, 0x14)),
			widget.Expanded(label(page, note)),
			lucide.ChevronRight.Icon().Size(24),
		).Gap(12).Align(widget.AlignCenter), ggui.SetTo(m.settingsAt, page)).Variant(bareRow).Start().Pad(0).Radius(8).Name("Go to "+page),
	).Gap(24).Stretch()
}

// chosen is a choice made from a list that opens, at its end.
func chosen[T comparable](title, note string, value ggui.Binding[T], offered []T, write func(T) string) ggui.Widget {
	const wide = 248
	return widget.Box(widget.Row(
		widget.Expanded(label(title, note)),
		widget.Box(tallSelect(ui.Select(value).Options(offered).Format(write).Name(title).MinWidth(wide))).Width(wide),
	).Gap(16).Align(rowAlign(note))).MinHeight(40)
}

// rowAlign is how a control stands beside a label: beside its first line,
// or in the middle of one that is but a line.
func rowAlign(note string) widget.CrossAlign {
	if note == "" {
		return widget.AlignCenter
	}
	return widget.AlignStart
}

// switchSetting is a choice to turn on or off, with the switch at its end.
func switchSetting(title, note string, on ggui.Binding[bool]) ggui.Widget {
	return toggleRow(title, note, toggle(title, on, nil))
}

// toggleRow lays a choice out beside its switch.
func toggleRow(title, note string, control ggui.Widget) ggui.Widget {
	text := label(title, note)
	if note != "" {
		text = widget.Padding(text, 0, 60, 0, 0)
	}
	return widget.Box(widget.Row(widget.Expanded(text), control).Gap(16).Align(rowAlign(note))).MinHeight(32)
}

// toggle is a switch in Discord's shape: longer than ggui's, which lies
// over it unseen but for the ring of the keyboard and takes the presses.
func toggle(name string, on ggui.Binding[bool], off ggui.Readable[bool]) ggui.Widget {
	return ggui.Component(func(ggui.Build) ggui.Widget { return toggleDrawn(name, on, off) })
}

func toggleDrawn(name string, on ggui.Binding[bool], off ggui.Readable[bool]) ggui.Widget {
	const wide, high, thumb = 48, 24, 16
	slide := ggui.TweenOf(ggui.Map(on, func(on bool) float64 {
		if on {
			return 1
		}
		return 0
	}), 120*time.Millisecond)
	track := widget.EmptyBox().Size(wide, high).Radius(high/2).Border(1, theme.InputBorder).
		BindFill(ggui.Map(on, func(on bool) color.Color {
			if on {
				return theme.Primary
			}
			return offFill
		}))
	knob := widget.Transform(widget.EmptyBox().Size(thumb, thumb).Radius(thumb / 2).Fill(color.White)).
		BindOffset(ggui.Map(slide, func(at float64) ggui.Point { return ggui.Pt(4+at*(wide-thumb-8), 0) }))
	control := ui.Switch(on, "").Name(name)
	face := ggui.Widget(widget.Stack(track).Over(widget.Align(knob).Left()))
	if off != nil {
		control.BindDisabled(off)
		face = widget.Opacity(face, 1).BindOpacity(ggui.Map(off, func(off bool) float64 {
			if off {
				return .5
			}
			return 1
		}))
	}
	// Its colors are taken from it, so that its ring alone is seen.
	unseen := theme.Override(func(t *theme.Tokens) {
		t.ControlSize = layout.Px(20)
		t.Primary, t.PrimaryFg, t.InputBorder, t.Fg = color.Transparent, color.Transparent, color.Transparent, color.Transparent
	}, control)
	return widget.Box(widget.Stack(face).Over(widget.Center(unseen), ggui.EdgeInsets{})).Size(wide, high)
}

// stops is a slider over the values offered and no others, with each
// written over it where it is, as Discord's are.
func stops(name string, value ggui.Binding[float64], offered []float64, write func(float64) string) ggui.Widget {
	low, high := offered[0], offered[len(offered)-1]
	key := (high - low) / 100 // what an arrow moves a slider of no steps by
	at := ggui.Bind(
		func(r ggui.Read) float64 { return r.Get(value) },
		func(u ggui.UI, v float64) {
			now := max(slices.Index(offered, u.Peek(value)), 0)
			switch by := v - offered[now]; {
			case math.Abs(by-key) < key/1e6:
				now = min(now+1, len(offered)-1)
			case math.Abs(by+key) < key/1e6:
				now = max(now-1, 0)
			default:
				for i, o := range offered {
					if math.Abs(o-v) < math.Abs(offered[now]-v) {
						now = i
					}
				}
			}
			u.Set(value, offered[now])
		},
	)
	const knob, labelled = 7.5, 60.0
	ticks := widget.Stack(widget.EmptyBox().Height(24))
	marks := widget.Stack(widget.EmptyBox().Height(16))
	for _, v := range offered {
		part := (v - low) / (high - low)
		ticks.Over(widget.Align(widget.EmptyBox().Size(2, 24).Radius(1).Fill(stopLine)).At(part, 0), ggui.EdgeInsets{Left: knob - 1, Right: knob - 1})
		// A name stands over the middle of its mark, but for those at the
		// ends, which stay in.
		side, place := 0.5, (knob+part*(settingsColumn-2*knob)-labelled/2)/(settingsColumn-labelled)
		if place < 0 {
			side, place = 0, 0
		} else if place > 1 {
			side, place = 1, 1
		}
		ink := ggui.Map(value, func(now float64) color.Color {
			if now == v {
				return theme.Fg
			}
			return subtleColor
		})
		marks.Over(widget.Align(widget.Box(widget.Text(write(v)).Size(12).LineHeight(16.0/12).Weight(ggui.WeightMedium).
			BindColor(ink).NoWrap().Align(side)).Width(labelled)).At(place, 0), ggui.EdgeInsets{})
	}
	slider := barSlider(ui.Slider(at, low, high).Step(0).LargeStep(high - low).Name(name))
	return widget.Column(marks, ticks.Over(slider, ggui.EdgeInsets{})).Gap(8).Stretch()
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
	spoilers := shapeField(m, func(s Shape) bool { return s.OpenSpoilers }, func(s *Shape, v bool) { s.OpenSpoilers = v })
	preview := shapeField(m, func(s Shape) bool { return !s.PlainDraft }, func(s *Shape, v bool) { s.PlainDraft = !v })
	spoiled := func(open bool) string {
		if open {
			return "Always"
		}
		return "On click"
	}
	return []ggui.Widget{
		section("Theme",
			switchSetting("Same as Device Theme", "Match your device's light or dark mode.", device),
			widget.Column(
				widget.Padding(widget.Text("Default Themes").Size(16).LineHeight(1.75).Weight(ggui.WeightSemibold).Color(theme.Fg), 3, 0, 0, 0),
				widget.Row(swatches...).Gap(8),
			).Gap(21).Stretch(),
			m.related(pageAccessibility, "access", "Change text size, message spacing, role colors, and more"),
		),
		section("Messages",
			widget.Column(
				legend("Show images, videos, and lolcats..."),
				widget.Column(
					switchSetting("When posted as links to chat", "", optionField(m, func(o *backend.Options) *bool { return &o.Linked })),
					switchSetting("When uploaded directly to Discord", "", optionField(m, func(o *backend.Options) *bool { return &o.Uploaded })),
				).Gap(32).Stretch(),
			).Gap(17).Stretch(),
			switchSetting("Show embeds and link previews", "", optionField(m, func(o *backend.Options) *bool { return &o.Embeds })),
			switchSetting("Show emoji reactions", "", optionField(m, func(o *backend.Options) *bool { return &o.Reactions })),
			chosen("Show spoiler content", "", spoilers, []bool{false, true}, spoiled),
			toggleRow("Show user avatars", "To hide avatars, go to Accessibility and select Compact under Chat Message Display.",
				toggle("Show user avatars", avatars, ggui.Map(compact, func(c bool) bool { return !c }))),
		),
		section("Chat Box",
			switchSetting("Preview emoji and mentions as you type", "", preview),
			switchSetting("Automatically convert emoticons in your messages to emoji",
				"For example, when you type :) Discord will convert it to \U0001F642",
				optionField(m, func(o *backend.Options) *bool { return &o.Emoticons })),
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
			Size(size, size).Radius(radius).Fill(color.White).Border(1, subtleColor)
	} else {
		// Two are shown a little lighter than they are.
		fill := color.Color(looks[c].chat)
		switch c {
		case ThemeLight:
			fill = color.White
		case ThemeDark:
			fill = rgb(0x1d1d21)
		}
		face = widget.EmptyBox().Size(size, size).Radius(radius).Fill(fill).Border(1, subtleColor)
	}
	chosen := ggui.Equal(m.ThemeMode, c)
	ring := ggui.Map(chosen, func(on bool) color.Color {
		if on {
			return blurple
		}
		return color.RGBA{}
	})
	check := ggui.If(chosen, func() ggui.Widget {
		return widget.Align(widget.Box(widget.Center(lucide.Check.Icon().Size(16).Color(color.White))).
			Size(22, 22).Radius(11).Fill(blurple)).Right().Top()
	})
	tile := widget.Stack(face).
		Over(widget.EmptyBox().Radius(radius+2).Border(4, color.Transparent).BindBorderColor(ring), ggui.EdgeInsets{Top: -2, Right: -2, Bottom: -2, Left: -2}).
		Over(check, ggui.EdgeInsets{Top: -8, Right: -8})
	return ui.Tooltip(
		ui.ButtonWith(tile, ggui.SetTo(m.ThemeMode, c)).Ghost().Pad(0).Radius(radius).Name(c.String()+" theme").BindSelected(chosen),
		c.String(),
	)
}

func (m *Model) accessibilityPage() []ggui.Widget {
	font := shapeField(m, func(s Shape) float64 { return s.FontSize }, func(s *Shape, v float64) { s.FontSize = v })
	density := shapeField(m, func(s Shape) Density { return s.Density }, func(s *Shape, v Density) { s.Density = v })
	// How messages are laid out is kept by Discord, for its other clients.
	compact := ggui.Bind(
		func(r ggui.Read) bool { return r.Get(m.Shape).Compact },
		func(u ggui.UI, v bool) {
			s := u.Peek(m.Shape)
			s.layOut(v)
			u.Set(m.Shape, s)
			m.SetOptions(u, func(o *backend.Options) { o.Compact = v })
		},
	)
	gap := shapeField(m, func(s Shape) float64 { return s.GroupGap }, func(s *Shape, v float64) { s.GroupGap = v })
	// 0 is the colors in the names, 1 beside them, 2 nowhere.
	roleColors := shapeField(m, func(s Shape) int {
		switch {
		case !s.PlainNames:
			return 0
		case s.RoleDots:
			return 1
		}
		return 2
	}, func(s *Shape, v int) { s.PlainNames, s.RoleDots = v != 0, v == 1 })
	underline := shapeField(m, func(s Shape) bool { return s.UnderlineLinks }, func(s *Shape, v bool) { s.UnderlineLinks = v })
	still := shapeField(m, func(s Shape) bool { return s.StillMotion }, func(s *Shape, v bool) { s.StillMotion = v })
	stickers := ggui.Bind(
		func(r ggui.Read) backend.Animate { return r.Get(m.Options).Stickers },
		func(u ggui.UI, v backend.Animate) { m.SetOptions(u, func(o *backend.Options) { o.Stickers = v }) },
	)
	animates := func(a backend.Animate) string {
		switch a {
		case backend.AnimateTouched:
			return "Animate on interaction"
		case backend.AnimateNever:
			return "Never animate"
		}
		return "Always animate"
	}
	percent := func(s float64) string { return strconv.Itoa(int(s*100+0.5)) + "%" }
	display := func(compact bool) string {
		if compact {
			return "Compact"
		}
		return "Default"
	}
	roles := func(v int) string {
		return [...]string{"In names", "Next to names", "Don't show role colors"}[v]
	}
	text := section("Text Readability",
		setting("Text size in chat", "Adjust the size of the chat font.", stops("Text size in chat", font, fontSizes, pixels)),
		setting("Zoom level", "Adjust the size of all text.", stops("Zoom level", m.TextScale, textScales, percent)),
		switchSetting("Always underline links", "Make links stand out more.", underline),
	).(sectionPart)
	text.ColumnWidget = widget.Column(m.looksLike(), text.ColumnWidget).Gap(48).Stretch()
	return []ggui.Widget{
		text,
		section("Visual Density",
			setting("UI Density", "Adjust the space between server, channel, and member lists.",
				radioList("UI Density", density, densities, Density.String)),
			setting("Chat Message Display", "Change the appearance of chat messages.",
				radioList("Chat Message Display", compact, []bool{false, true}, display)),
			setting("Space Between Message Groups", "Adjust the spacing between message groups.",
				stops("Space Between Message Groups", gap, groupGaps, pixels)),
		),
		section("Color & Contrast",
			chosen("Role Colors", "Choose how you would like role colors to be displayed.", roleColors, []int{0, 1, 2}, roles),
			m.related(pageAppearance, "palette", "Change your app theme"),
		),
		section("Reduced Motion",
			switchSetting("Enable Reduced Motion", "Reduce the amount and intensity of animations, hover effects, and other moving effects.", still),
			switchSetting("Play GIFs when Discord is focused", "One that does not play by itself plays under the pointer.",
				optionField(m, func(o *backend.Options) *bool { return &o.GIFs })),
			switchSetting("Play animated emoji", "", optionField(m, func(o *backend.Options) *bool { return &o.Emoji })),
			setting("Play sticker animations", "",
				radioList("Play sticker animations", stickers, []backend.Animate{backend.AnimateAlways, backend.AnimateTouched, backend.AnimateNever}, animates)),
		),
	}
}

// devices are what this computer hears and is heard with.
type devices struct{ mics, speakers []backend.SoundDevice }

// soundDevices asks for the devices there are now, which come a little
// later.
func (m *Model) soundDevices() *ggui.StateValue[devices] {
	found := ggui.State(devices{}).WithEqual(func(a, b devices) bool {
		return slices.Equal(a.mics, b.mics) && slices.Equal(a.speakers, b.speakers)
	})
	if session := m.session; session != nil {
		m.port.Post(func(u ggui.UI) {
			u.Async(struct{}{}, func(ctx context.Context, _ struct{}) (devices, error) {
				mics, speakers, err := session.SoundDevices(ctx)
				return devices{mics, speakers}, err
			}, func(u ggui.UI, d devices, err error) {
				if err == nil {
					u.Set(found, d)
				}
			})
		})
	}
	return found
}

// deviceNames are the devices to choose from, by their IDs in order and
// with their names. The first is the system's own.
func deviceNames(list []backend.SoundDevice) (ids []string, names map[string]string) {
	ids, names = []string{""}, map[string]string{"": "Default"}
	for _, dev := range list {
		if dev.Default {
			names[""] = "Default (" + cmp(dev.Name, "system") + ")"
		}
		ids = append(ids, dev.ID)
		names[dev.ID] = cmp(dev.Name, dev.ID)
	}
	return ids, names
}

// The choices about the sound of a call, to bind a control to.
func (m *Model) micChoice() ggui.Binding[string] {
	return soundField(m, func(p SoundPrefs) string { return p.Mic }, func(p *SoundPrefs, v string) { p.Mic = v })
}

func (m *Model) speakerChoice() ggui.Binding[string] {
	return soundField(m, func(p SoundPrefs) string { return p.Speaker }, func(p *SoundPrefs, v string) { p.Speaker = v })
}

func (m *Model) loudness() ggui.Binding[float64] {
	return soundField(m, func(p SoundPrefs) float64 {
		if p.Volume <= 0 {
			return 100
		}
		return math.Round(p.Volume * 100)
	}, func(p *SoundPrefs, v float64) { p.Volume = max(v, 1) / 100 })
}

// micLoudness is how loud the microphone is sent, in percent.
func (m *Model) micLoudness() ggui.Binding[float64] {
	return soundField(m, func(p SoundPrefs) float64 {
		if p.MicVolume <= 0 {
			return 100
		}
		return math.Round(p.MicVolume * 100)
	}, func(p *SoundPrefs, v float64) { p.MicVolume = max(v, 1) / 100 })
}

func (m *Model) voicePage() []ggui.Widget {
	// The devices are asked for as the page opens.
	found := m.soundDevices()
	pick := func(name string, chosen ggui.Binding[string], list func(devices) []backend.SoundDevice) ggui.Widget {
		return ggui.View(found, func(d devices) ggui.Widget {
			ids, names := deviceNames(list(d))
			return tallSelect(ui.Select(chosen).Options(ids).Name(name).Format(func(id string) string {
				// One chosen earlier may be gone now.
				return cmp(names[id], "Unavailable device")
			}))
		})
	}
	mic, speaker := m.micChoice(), m.speakerChoice()
	echo := soundField(m, func(p SoundPrefs) bool { return !p.KeepEcho }, func(p *SoundPrefs, v bool) { p.KeepEcho = !v })
	slide := func(name string, volume ggui.Binding[float64]) ggui.Widget {
		loud := ggui.Map(volume, func(v float64) string { return strconv.Itoa(int(v)) + "%" })
		return setting(name, "", widget.Row(
			widget.Expanded(barSlider(ui.Slider(volume, 0, 200).Step(1).LargeStep(10).Name(name))),
			widget.Box(widget.Align(widget.TextOf(loud).Size(14).Color(theme.MutedFg).NoWrap()).Right()).Width(48),
		).Gap(12).Align(widget.AlignCenter))
	}
	return []ggui.Widget{
		section("Voice",
			widget.Row(
				widget.Expanded(setting("Microphone", "", pick("Microphone", mic, func(d devices) []backend.SoundDevice { return d.mics }))),
				widget.Expanded(setting("Speaker", "", pick("Speaker", speaker, func(d devices) []backend.SoundDevice { return d.speakers }))),
			).Gap(16).Align(widget.AlignStart),
			widget.Text("A device chosen here is used from the next call on.").Style(line18).Color(subtleColor),
			slide("Microphone Volume", m.micLoudness()),
			slide("Speaker Volume", m.loudness()),
			switchSetting("Echo Cancellation", "", echo),
			switchSetting("Noise Suppression", "Takes the noise around you out of what your microphone picks up.", m.noiseChoice()),
		),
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
				"If you're looking for per-channel or per-server notifications, right-click the desired server icon and select Notification Settings.", m.Notify),
		),
		section("Sounds",
			switchSetting("Disable All Notification Sounds", "", quiet),
		),
		section("Badges",
			switchSetting("Enable Unread Message Badge", "Shows a red badge on the app icon when you have unread messages.", m.Badge),
		),
	}
}

// optionField is one of the choices Discord keeps for the account, to
// bind a switch to. What it means for others is told by then.
func optionField(m *Model, field func(*backend.Options) *bool, then ...func(*backend.Options)) ggui.Binding[bool] {
	return ggui.Bind(
		func(r ggui.Read) bool {
			o := r.Get(m.Options)
			return *field(&o)
		},
		func(u ggui.UI, v bool) {
			m.SetOptions(u, func(o *backend.Options) {
				*field(o) = v
				for _, then := range then {
					then(o)
				}
			})
		},
	)
}

func (m *Model) messagingPage() []ggui.Widget {
	page := []ggui.Widget{
		section("Spam Filters",
			setting("Automatically filter suspected spam messages",
				"Discord can filter out some messages that contain spam. These messages go to your Spam inbox.",
				radioList("Automatically filter suspected spam messages", privacyField(m, func(p *backend.Privacy) *backend.SpamFilter { return &p.Spam }),
					[]backend.SpamFilter{backend.SpamAll, backend.SpamOthers, backend.SpamNone}, func(f backend.SpamFilter) string {
						switch f {
						case backend.SpamAll:
							return "Filter all spam"
						case backend.SpamOthers:
							return "Filter messages from non-friends (Recommended)"
						}
						return "Don't filter spam"
					}))),
		section("Direct Message (DM) Permissions",
			switchSetting("Direct Messages",
				"Allow DMs from other server members, in the servers you join from now on.",
				optionField(m, func(o *backend.Options) *bool { return &o.ServerDMs })),
		),
		sectionNoted("Friend Request Permissions", "Control who can send you friend requests and how they appear.",
			widget.Column(
				legend("Allow Friend Requests from..."),
				widget.Column(
					switchSetting("Everyone", "", optionField(m, func(o *backend.Options) *bool { return &o.AskAnyone }, func(o *backend.Options) {
						if o.AskAnyone {
							o.AskFriendsOf, o.AskMembers = true, true
						}
					})),
					switchSetting("Friend of friends", "", optionField(m, func(o *backend.Options) *bool { return &o.AskFriendsOf }, askSome)),
					switchSetting("Server members", "Server members can only send you friend requests from servers where you also allow Direct Messages.",
						optionField(m, func(o *backend.Options) *bool { return &o.AskMembers }, askSome)),
				).Gap(32).Stretch(),
			).Gap(17).Stretch(),
			m.privacySwitch("Show personalized messages",
				plain("Show personalized messages on incoming friend requests. If you accept, the message will still appear in your DMs."),
				privacyField(m, func(p *backend.Privacy) *bool { return &p.AskNotes })),
		),
	}
	// Discord has this part where there is somebody in it.
	var away [3]bool
	ggui.RunAction(func(u ggui.UI) {
		for _, c := range u.Peek(m.Contacts) {
			away[unheardOf(c)] = true
		}
	})
	if away[blocked] || away[ignored] {
		page = append(page, sectionNamed("Ignore & Block",
			widget.RichText(
				widget.Span("You\u2019re in control. To compare your options for reducing unwanted interactions, "),
				widget.Span("explore our feature guide").Color(linkColor).Name("explore our feature guide").OnTap(func() { _ = platform.OpenURL(awayGuide) }),
			).Size(14).LineHeight(18.0/14).Color(subtleColor),
			awayList(m, blocked, "Blocked accounts", "Unblock", func(u ggui.UI, who backend.User) { m.SetRelation(u, who.ID, backend.RelationNone) }),
			awayList(m, ignored, "Ignored accounts", "Unignore", func(_ ggui.UI, who backend.User) { m.setIgnored(who, false) }),
		))
	}
	return page
}

// looksLike shows two messages as the settings beside it have them.
func (m *Model) looksLike() ggui.Widget {
	preview := ggui.View(ggui.Derived(func(r ggui.Read) lookOf { return lookOf{r.Get(m.Shape), r.Get(m.Me)} }), func(l lookOf) ggui.Widget {
		m.shape = l.shape
		// The names there have the color of a role.
		l.me.Color = 0xdd80f4
		said := func(id backend.ID, text string, reactions ...backend.Reaction) ggui.Widget {
			return messageRow(m, backend.Message{ID: id, Author: l.me, Content: text, Time: m.Now(), Reactions: reactions}, rowShape{head: true})
		}
		words := widget.Column(
			said(1, "what happened to all the beans",
				backend.Reaction{Emoji: backend.Emoji{Name: "\U0001F331"}, Count: 3, Me: true},
				backend.Reaction{Emoji: backend.Emoji{Name: "\U0001F9E1"}, Count: 1}),
			said(2, "here's a link https://discord.com/accessibility"),
		).Stretch()
		var side ggui.Widget = widget.Column(
			withStatus(face(l.me, 32), backend.StatusIdle, panelFill),
			withStatus(face(l.me, 32), backend.StatusDND, panelFill),
			withStatus(face(l.me, 32), backend.StatusOnline, panelFill),
			widget.Padding(ui.Button("Example Button", func(ggui.UI) {}), 14, 0, 0, 0),
		).Gap(6).Align(widget.AlignEnd)
		side = widget.Padding(side, 16, 0, 0, 0)
		return widget.Padding(widget.Row(widget.Expanded(words), side).Gap(24).Align(widget.AlignStart), 8, 32, 24, 8)
	})
	return widget.Column(
		widget.Text("Preview").Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).Color(theme.MutedFg),
		// A window that is not tall has it scroll, which keeps what it is the
		// look of in sight.
		widget.Box(capped(thinBar(widget.Scroll(ggui.Inert(preview))), ggui.Map(m.window, func(s ggui.Size) float64 { return s.H/4 - 2 }))).Radius(8).Border(1, theme.InputBorder).Clip(),
	).Gap(8).Stretch()
}

// lookOf is what the preview of the settings shows.
type lookOf struct {
	shape Shape
	me    backend.User
}

// askSome keeps the choice of everyone true to the other two, once one of
// them is made.
func askSome(o *backend.Options) {
	o.AskAnyone = o.AskAnyone && o.AskFriendsOf && o.AskMembers
}

func (m *Model) developerPage() []ggui.Widget {
	return []ggui.Widget{
		switchSetting("Developer Mode", "Developer Mode exposes context menu items helpful for people writing apps using the Discord API.",
			optionField(m, func(o *backend.Options) *bool { return &o.Developer })),
	}
}

// pairedKeys names two shortcuts that go one way and the other, by the
// first of them.
var pairedKeys = map[string]string{
	"Previous channel":                      "Navigate between channels",
	"Previous unread channel":               "Navigate between unread channels",
	"Previous unread channel with mentions": "Navigate between unread channels with mentions",
	"Back in the history of channels":       "Navigate forward and backward in page history",
	"Previous server":                       "Navigate between servers",
}

// systemPage lists the keys the client answers to.
func (m *Model) systemPage() []ggui.Widget {
	var groups []ggui.Widget
	for _, group := range shortcuts {
		var rows []ggui.Widget
		for i := 0; i < len(group.keys); i++ {
			k := group.keys[i]
			about, caps := k.about, k.caps()
			if both := pairedKeys[about]; both != "" && i+1 < len(group.keys) {
				i++
				about = both
				caps = widget.Column(caps, group.keys[i].caps()).Gap(4).Align(widget.AlignEnd)
			}
			if len(rows) > 0 {
				rows = append(rows, widget.EmptyBox().Height(1).Fill(thin(0x97979f, 0x1f)))
			}
			rows = append(rows, widget.Padding(widget.Row(
				widget.Expanded(widget.Text(about).Size(16).LineHeight(1.25)), caps,
			).Gap(12).Align(widget.AlignCenter), 16))
		}
		groups = append(groups, widget.Column(
			widget.Text(group.title).Size(20).LineHeight(1.2).Weight(ggui.WeightMedium).Color(strongColor),
			widget.Box(widget.Column(rows...).Stretch()).Radius(12).Clip().Fill(theme.Popover).Border(1, thin(0x97979f, 0x0a)),
		).Gap(8).Stretch())
	}
	page := []ggui.Widget{widget.Text("Default Keybinds").Size(24).LineHeight(32.0 / 24).Weight(ggui.WeightMedium).Color(strongColor)}
	return []ggui.Widget{sectionPart{widget.Column(append(page, groups...)...).Gap(36).Stretch(), "Default Keybinds"}}
}

// keyCaps draws the keys of a shortcut, each on a cap of its own.
func keyCaps(chord string) ggui.Widget {
	var caps []ggui.Widget
	keys := strings.Split(chord, "+")
	if chord == "+" {
		keys = []string{chord}
	}
	for _, key := range keys {
		if key == "" {
			continue
		}
		var face ggui.Widget = widget.Text(strings.ToUpper(key)).Size(12).LineHeight(1).Weight(ggui.WeightSemibold).Color(strongColor).NoWrap()
		switch key {
		case "Up":
			face = lucide.ArrowUp.Icon().Size(12).Color(strongColor)
		case "Down":
			face = lucide.ArrowDown.Icon().Size(12).Color(strongColor)
		case "Left":
			face = lucide.ArrowLeft.Icon().Size(12).Color(strongColor)
		case "Right":
			face = lucide.ArrowRight.Icon().Size(12).Color(strongColor)
		}
		caps = append(caps, widget.Box(face).
			Pad(4.5, 7).Radius(4).Fill(thin(0x97979f, 0x14)).Border(1, theme.Border))
	}
	return widget.Wrap(caps...).Gap(4)
}

func (m *Model) timePage() []ggui.Widget {
	const auto, hour12, hour24 = "Auto", "12-hour", "24-hour"
	clock := shapeField(m, func(s Shape) string {
		switch {
		case s.Hour24:
			return hour24
		case s.Hour12:
			return hour12
		}
		return auto
	}, func(s *Shape, v string) { s.Hour24, s.Hour12 = v == hour24, v == hour12 })
	return []ggui.Widget{
		setting("Time format", "", radioList("Time format", clock, []string{auto, hour12, hour24}, func(v string) string { return v })),
	}
}

// accountPage is the account signed in: who it is, and how it shows to
// others.
func (m *Model) accountPage(shut ggui.Action) []ggui.Widget {
	fact := func(name string, value ggui.Widget, more ...ggui.Widget) ggui.Widget {
		parts := append([]ggui.Widget{
			widget.Expanded(widget.Text(name).Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).Color(strongColor)),
			value,
		}, more...)
		return widget.Box(widget.Row(parts...).Gap(16).Align(widget.AlignCenter)).Height(48)
	}
	said := func(read func(backend.User) string) ggui.Widget {
		return widget.TextOf(ggui.Map(m.Me, read)).Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).NoWrap()
	}
	status := ggui.Bind(
		func(r ggui.Read) backend.Status { return r.Get(m.Self).Status },
		func(u ggui.UI, s backend.Status) { m.SetStatus(u, s, 0) },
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
				}).Secondary().Size(ui.ButtonLarge).Name("View my profile")),
			fact("Username", said(func(u backend.User) string { return u.Username })),
		),
		section("Password & Security", m.devicesRow()),
		section("Status",
			setting("Online Status", "How you show to others.",
				radioList("Online Status", status, []backend.Status{backend.StatusOnline, backend.StatusIdle, backend.StatusDND, backend.StatusInvisible}, statusName)),
			fact("Custom Status", widget.TextOf(custom).Size(16).NoWrap().Ellipsis(),
				widget.Box(ui.Button("Edit", func(u ggui.UI) {
					shut(u)
					m.port.Post(m.customStatusDialog)
				}).Secondary().Size(ui.ButtonLarge).Name("Edit custom status")).Width(100)),
		),
	}
}

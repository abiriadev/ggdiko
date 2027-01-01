package app

import (
	"image/color"
	"math"
	"slices"
	"sync/atomic"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/layout"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
)

// Theme is the client's look in one of Discord's themes, with every text
// scale times its usual size. choice is one of the four with colors of
// their own: see ThemeChoice.Resolve.
func Theme(choice ThemeChoice, scale float64) *theme.Theme {
	p, ok := looks[choice]
	if !ok {
		choice = ThemeDark
		p = looks[choice]
	}
	t := theme.Preset{Base: theme.BaseZinc, Accent: theme.AccentIndigo}.For(choice != ThemeLight).Derive(func(t *theme.Tokens) {
		t.Bg, t.Fg = p.chat, p.text
		t.Card, t.CardFg = p.raised, p.text
		t.Popover, t.PopoverFg = p.floating, p.text
		// Discord dims what is behind a dialog well.
		t.Scrim = color.NRGBA{A: 0xb8}
		if choice == ThemeLight {
			t.Scrim = color.NRGBA{A: 0x85}
		}
		t.PanelPad = ggui.Insets(8)
		t.PanelShadow, t.PanelContact = p.shadow(), ggui.ShadowStyle{}
		t.OverlayShadow, t.OverlayContact = p.shadow(), ggui.ShadowStyle{}
		t.TooltipDelay = 0
		t.Primary, t.PrimaryFg, t.PrimaryHover = blurple, badgeText, blurpleHover
		if choice != ThemeLight {
			// The blue that a browser lays under what is selected.
			t.Selection = color.NRGBA{0x00, 0x41, 0xc6, 0xcc}
		}
		t.Secondary, t.SecondaryFg = veil(p.subtleVeil), p.strong
		t.Muted, t.MutedFg = p.field, p.muted
		t.Accent, t.AccentFg = veil(p.subtleVeil), p.strong
		t.Destructive, t.DestructiveFg = p.dangerText, badgeText
		t.Border, t.InputBorder = veil(p.border), veil(p.inputBorder)
		t.Input = p.input
		// What has the keyboard has a full line around it, 4 wide, which
		// ggui draws as a line of 1 and a halo of 3.
		t.Ring, t.RingAlpha = focusRing, 1
		t.Sidebar, t.SidebarFg = p.sidebar, p.muted
		t.SidebarPrimary, t.SidebarPrimaryFg = blurple, badgeText
		t.SidebarAccent, t.SidebarAccentFg = veil(p.strongVeil), p.strong
		t.SidebarBorder, t.SidebarRing = veil(p.border), focusRing
		t.Radius = layout.Px(8)
		t.ControlSize = layout.Px(20)
	})
	for name, c := range p.own() {
		t = t.SetColor(theme.Var(name), c)
	}
	at := slices.Index([]ThemeChoice{ThemeLight, ThemeAsh, ThemeDark, ThemeOnyx}, choice)
	for name, inks := range codeInks {
		t = t.SetColor(theme.Var(name), rgb(inks[max(at, 0)]))
	}
	dark, light := color.NRGBA{A: 0x3d}, color.NRGBA{}
	if choice == ThemeLight {
		dark, light = color.NRGBA{}, color.NRGBA{A: 0x1f}
	}
	t = t.SetColor(theme.Var("shade-dark"), dark).SetColor(theme.Var("shade-light"), light)
	for name, c := range veiled[choice].own() {
		t = t.SetColor(theme.Var(name), c)
	}
	return p.floats(p.buttons(t)).Set(ggui.TextScaleKey, scale)
}

// windowScrim dims the client behind a dialog. ggui paints what is behind
// an overlay without asking the theme, where theme.Scrim would be that of
// ggui's own theme, a tenth of black: so this is told which it is.
var windowScrim = &scrimInk{}

type scrimInk struct{ light atomic.Bool }

func (i *scrimInk) RGBA() (r, g, b, a uint32) { return i.shade().RGBA() }

func (i *scrimInk) shade() color.NRGBA {
	if i.light.Load() {
		return color.NRGBA{A: 0x85}
	}
	return color.NRGBA{A: 0xb8}
}

// line18 is Discord's line of small text: 14 on 18.
var line18 = ggui.TextStyle{Size: 14, LineHeight: 18.0 / 14, Weight: ggui.WeightMedium}

// shadow is the shadow of menus, tooltips and cards: wider and fainter in
// the light.
func (p look) shadow() ggui.ShadowStyle {
	if p.sidebar == looks[ThemeLight].sidebar {
		return ggui.ShadowStyle{Offset: ggui.Pt(0, 12), Blur: 36, Color: color.NRGBA{A: 0x1f}}
	}
	return ggui.ShadowStyle{Offset: ggui.Pt(0, 12), Blur: 24, Color: color.NRGBA{A: 0x3d}}
}

// The tints Discord lays over any ground: rowTint under the pointer. The
// stopped ones are of the microphone and the speaker while they are off.
var (
	rowTint      = color.NRGBA{0x94, 0x94, 0x9c, 0x1f}
	stoppedTint  = color.NRGBA{0xd2, 0x2d, 0x39, 0x1f}
	stoppedHover = color.NRGBA{0xd2, 0x2d, 0x39, 0x3d}
)

// ThemeChoice is which of Discord's themes the client is drawn in.
type ThemeChoice string

const (
	// ThemeSystem is dark or light as the desktop is.
	ThemeSystem ThemeChoice = "system"
	ThemeLight  ThemeChoice = "light"
	ThemeAsh    ThemeChoice = "ash"
	ThemeDark   ThemeChoice = "dark"
	ThemeOnyx   ThemeChoice = "onyx"
)

// themeChoices are the themes in the order Discord offers them.
var themeChoices = []ThemeChoice{ThemeLight, ThemeAsh, ThemeDark, ThemeOnyx, ThemeSystem}

// Resolve is the theme with colors of its own that c stands for, given
// whether the desktop is dark.
func (c ThemeChoice) Resolve(systemDark bool) ThemeChoice {
	if c != ThemeSystem {
		return c
	}
	if systemDark {
		return ThemeDark
	}
	return ThemeLight
}

// String is the theme's name as Discord has it.
func (c ThemeChoice) String() string {
	switch c {
	case ThemeLight:
		return "Light"
	case ThemeAsh:
		return "Ash"
	case ThemeDark:
		return "Dark"
	case ThemeOnyx:
		return "Onyx"
	}
	return "Sync with computer"
}

// look is the colors of one of Discord's themes.
type look struct {
	chat, sidebar           color.RGBA // the page of messages; the rail and the channels
	raised, floating, field color.RGBA // cards in the page; menus and dialogs; the composer
	panel                   color.RGBA // the account's panel, over the channels
	text, strong, muted     color.RGBA // what is read; headings and the shown row; the rest
	subtle, channel         color.RGBA // icons of the headers; a channel with nothing new
	// Discord's grays that are let through, by how much: what is quiet, what
	// is under the pointer, and what is pressed or shown; then the lines
	// around a card, around a field, and around a button.
	subtleVeil, normalVeil, strongVeil float64
	border, inputBorder, buttonBorder  float64
	link, danger                       color.RGBA
	dangerText                         color.RGBA // what is said of a danger, as in a menu
	brand, good                        color.RGBA // text of the brand color, and of what went well
	input                              color.RGBA // the ground of a field, let through
	spoiler, spoilerOver               color.RGBA // hides a spoiler, under the pointer
	mention, mentionText               color.RGBA // a mention's chip
	mentioned, mentionedBar            color.RGBA // a message that mentions the account, and the line down its edge
	marked, rowHover                   color.RGBA // the message jumped to; the one under the pointer
	reactedText                        color.RGBA // the count of a reaction the account gave
	thumb, wideThumb                   color.RGBA // of a list's scrollbar; of that of the messages and of a page
	hint                               color.RGBA // what a search field says while it is empty
	crown                              color.RGBA // the mark of a server's owner
	notice                             color.RGBA // what a notice in a channel says
	dayInk                             color.RGBA // the date where a day begins
	stamp, quoteBar                    color.RGBA // the time of a message; the bar of a quote and the line up from a reply
	overlay                            color.RGBA // a bar that floats over the messages
	brandInk                           color.RGBA // words in the brand's color
	textBrand                          color.RGBA // the same where they are to press
	alarm, alarmText                   color.RGBA // the bar of changes not saved, once one tries to leave them
}

// veils are the colors of a theme that let through what they lie on.
type veils struct {
	code, codeLine   color.NRGBA // the ground of code, and the line around it
	cardLine         color.NRGBA // the line around a card in the page
	barLine          color.NRGBA // the line around the bar of a message's buttons, and around a button
	hovered          color.NRGBA // a reaction or a button under the pointer
	mentionedHovered color.NRGBA // a message that mentions the account, under the pointer
	markedHovered    color.NRGBA // the message jumped to, under the pointer
	slideLine        color.NRGBA // the line of a slider, and the marks on it
	knobLine         color.NRGBA // the line around a slider's knob
	toastGood        color.NRGBA // over the ground of a toast that tells of something done
	toastBad         color.NRGBA // and of one that tells of what went wrong
	rule             color.NRGBA // the line between the parts of a page of settings
	online, members  color.NRGBA // the dots before how many of a server are online, and are in it
	warnLine         color.NRGBA // the line around a notice that warns
	liftLine         color.NRGBA // the line around a card that floats
	offLine, offLit  color.NRGBA // the line around a switch that is off, and under the pointer
	onLine           color.NRGBA // and around one that is on
	offFill          color.NRGBA // the ground of a switch that is off
	offKnob          color.NRGBA // and its knob
	ground, lit      color.NRGBA // a server's card without a color of its own, and where it is lit
}

// veiled are what the themes lay over their grounds, read from Discord's
// stylesheets on 2026-12-31.
var veiled = map[ThemeChoice]veils{
	ThemeLight: {
		code: thin(0x4d66e6, 0x0a), codeLine: thin(0x9696a0, 0x66), cardLine: thin(0x97979e, 0x47), barLine: thin(0x9696a0, 0x33),
		hovered: thin(0x9595a2, 0x29), mentionedHovered: thin(0xf7a500, 0x1f), markedHovered: thin(0x5a64f0, 0x33),
		slideLine: thin(0x97979f, 0x8a), knobLine: thin(0x97979f, 0x66),
		toastGood: thin(0x008442, 0x1f), toastBad: thin(0xd6293a, 0x1f), rule: thin(0x97979f, 0x85),
		online: thin(0x01783e, 0xff), members: thin(0x5f606a, 0xff), ground: thin(0x70717a, 0xff), lit: thin(0xc3c4ce, 0xff),
		warnLine: thin(0xf7a400, 0x5c), liftLine: thin(0x000000, 0x14),
		offLine: thin(0x000000, 0x29), offLit: thin(0x000000, 0x70), onLine: thin(0x97979e, 0x47),
		offFill: thin(0x000000, 0x05), offKnob: thin(0x62636d, 0xff),
	},
	ThemeAsh:  ashVeils,
	ThemeDark: darkVeils,
	ThemeOnyx: {
		code: thin(0x5966f2, 0x14), codeLine: thin(0x96969f, 0x3d), cardLine: thin(0x9696a0, 0x33), barLine: thin(0x9595a2, 0x29),
		hovered: thin(0x9696a0, 0x33), mentionedHovered: thin(0xff9900, 0x0a), markedHovered: thin(0x5a63ef, 0x1f),
		slideLine: thin(0x97979f, 0x5e), knobLine: thin(0xffffff, 0xff),
		toastGood: thin(0x008442, 0x1f), toastBad: thin(0xd6293a, 0x1f), rule: thin(0x96969f, 0x70),
		online: thin(0x3d9e60, 0xff), members: thin(0x9d9ea5, 0xff), ground: thin(0x000000, 0xff), lit: thin(0x4a4a4a, 0xff),
		warnLine: thin(0xf8a400, 0xb8), liftLine: thin(0xffffff, 0x14),
		offLine: thin(0x9696a0, 0x33), offLit: thin(0x9696a0, 0x66), onLine: thin(0x9696a0, 0x33),
		offFill: thin(0x000000, 0x1f), offKnob: thin(0xffffff, 0xff),
	},
}

var darkVeils = veils{
	code: thin(0x5966f2, 0x14), codeLine: thin(0x9696a0, 0x33), cardLine: thin(0x94949c, 0x1f), barLine: thin(0x999999, 0x0a),
	hovered: thin(0x9595a2, 0x29), mentionedHovered: thin(0xff9900, 0x0a), markedHovered: thin(0x5a63ef, 0x1f),
	slideLine: thin(0x97979f, 0x55), knobLine: thin(0xffffff, 0xff),
	toastGood: thin(0x008442, 0x1f), toastBad: thin(0xd6293a, 0x1f), rule: thin(0x96969f, 0x70),
	online: thin(0x3d9e60, 0xff), members: thin(0x9d9ea5, 0xff), ground: thin(0x121214, 0xff), lit: thin(0x575759, 0xff),
	warnLine: thin(0xf9a200, 0x52), liftLine: thin(0xffffff, 0x14),
	offLine: thin(0x9696a0, 0x33), offLit: thin(0x9696a0, 0x66), onLine: thin(0x94949c, 0x1f),
	offFill: thin(0x000000, 0x1f), offKnob: thin(0xffffff, 0xff),
}

// ashVeils are those of Dark but for the toasts and a server's card.
var ashVeils = func() veils {
	v := darkVeils
	v.toastGood, v.toastBad = thin(0x008746, 0x33), thin(0xd22d37, 0x33)
	v.ground, v.lit = thin(0x2c2d32, 0xff), thin(0x76777d, 0xff)
	return v
}()

func (v veils) own() map[string]color.NRGBA {
	return map[string]color.NRGBA{
		"code": v.code, "code-line": v.codeLine, "card-line": v.cardLine, "bar-line": v.barLine, "hovered": v.hovered,
		"mentioned-hovered": v.mentionedHovered, "marked-hovered": v.markedHovered,
		"slide-line": v.slideLine, "knob-line": v.knobLine, "toast-good": v.toastGood, "toast-bad": v.toastBad,
		"rule": v.rule, "online-ink": v.online, "member-ink": v.members, "card-ground": v.ground, "card-lit": v.lit, "warn-line": v.warnLine, "lift-line": v.liftLine,
		"off-line": v.offLine, "off-lit": v.offLit, "on-line": v.onLine, "off-fill": v.offFill, "off-knob": v.offKnob,
	}
}

// thin is the color 0xRRGGBB let through by all but a of 255.
func thin(c uint32, a uint8) color.NRGBA {
	return color.NRGBA{uint8(c >> 16), uint8(c >> 8), uint8(c), a}
}

// own are the colors the theme has no token for, by the names the
// variables below go by.
func (p look) own() map[string]color.RGBA {
	placeholder := rgb(0x6c6d76)
	if p.chat.R > 0x80 {
		placeholder = rgb(0x84858d)
	}
	return map[string]color.RGBA{
		"link": p.link, "spoiler": p.spoiler, "spoiler-over": p.spoilerOver, "mention-text": p.mentionText, "mention": p.mention,
		"mentioned": p.mentioned, "mentioned-bar": p.mentionedBar, "marked": p.marked, "strong": p.strong,
		"subtle": p.subtle, "channel": p.channel, "row-hover": p.rowHover, "panel": p.panel,
		"stopped": p.danger, "brand": p.brand, "good": p.good,
		"thumb": p.thumb, "wide-thumb": p.wideThumb, "crown": p.crown, "placeholder": placeholder, "hint": p.hint,
		"reacted-text": p.reactedText, "stamp": p.stamp, "day-ink": p.dayInk, "notice": p.notice, "quote-bar": p.quoteBar, "overlay": p.overlay,
		"brand-ink": p.brandInk, "text-brand": p.textBrand, "alarm": p.alarm, "alarm-text": p.alarmText,
	}
}

// veil is Discord's gray over whatever is under it, let through but for a.
func veil(a float64) color.Color {
	return color.NRGBA{0x97, 0x97, 0x9f, uint8(math.Round(a * 255))}
}

// buttons gives the buttons the looks and the sizes of Discord's: 32 tall
// with text of 14, or in a dialog, where they are ButtonLarge, 40 with text
// of 16; and a faint line around each.
func (p look) buttons(t *theme.Theme) *theme.Theme {
	edge := color.NRGBA{0xff, 0xff, 0xff, 0x14}
	t = ui.ButtonPrimary.Restyle(t, func(t *theme.Theme) ui.ButtonStyle {
		return ui.ButtonStyle{Fill: t.Primary, Hover: t.PrimaryHover, Label: t.PrimaryFg, Border: edge}
	})
	t = ui.ButtonDestructive.Restyle(t, func(*theme.Theme) ui.ButtonStyle {
		return ui.ButtonStyle{Fill: badgeFill, Hover: rgb(0xa9232e), Label: badgeText, Border: edge}
	})
	quiet := func(*theme.Theme) ui.ButtonStyle {
		return ui.ButtonStyle{Fill: veil(p.subtleVeil), Hover: veil(p.normalVeil), Label: p.strong, Border: veil(p.buttonBorder)}
	}
	t = ui.ButtonSecondary.Restyle(t, quiet)
	t = ui.ButtonOutline.Restyle(t, quiet)
	t = ui.ButtonGhost.Restyle(t, func(t *theme.Theme) ui.ButtonStyle {
		return ui.ButtonStyle{Hover: veil(p.subtleVeil), Label: t.Fg, HoverLabel: p.strong}
	})
	t = ui.ButtonLarge.Restyle(t, func(*theme.Theme) ui.ButtonSize {
		return ui.ButtonSize{Pad: ggui.Insets(8, 16), Height: 40, TextSize: 16, LineHeight: 1.25, Radius: 8, Gap: 4, IconSize: 20, IconPad: 12}
	})
	small := func(*theme.Theme) ui.ButtonSize {
		return ui.ButtonSize{Pad: ggui.Insets(6, 12), Height: 32, TextSize: 14, LineHeight: 18.0 / 14, Radius: 8, Gap: 4, IconSize: 16, IconPad: 8}
	}
	return ui.ButtonSmall.Restyle(ui.ButtonDefault.Restyle(t, small), small)
}

// looks are Discord's design tokens as its web client defines them for each
// theme (read from its stylesheets on 2026-12-30), with the translucent
// ones laid over the ground they are used on.
var looks = map[ThemeChoice]look{
	ThemeLight: {
		chat: rgb(0xfbfbfb), sidebar: rgb(0xf3f3f4), raised: rgb(0xffffff),
		floating: rgb(0xffffff), field: rgb(0xffffff), panel: rgb(0xfbfbfb),
		text: rgb(0x2e2e34), strong: rgb(0x28282d), muted: rgb(0x6c6d76),
		subtle: rgb(0x595a63), channel: rgb(0x666770),
		link: rgb(0x006dd4), danger: rgb(0xd22d39), dangerText: rgb(0xb92733),
		spoiler: rgb(0x8f9097), spoilerOver: rgb(0x70717a), mention: rgb(0xd4d7f9), mentionText: rgb(0x2e3c88),
		mentioned: rgb(0xfaf4e7), mentionedBar: rgb(0x945300), marked: rgb(0xe0e2f9),
		rowHover: rgb(0xeeeeef), crown: rgb(0x945300), hint: rgb(0x696a73), thumb: rgb(0x8b8c94), wideThumb: rgb(0x8f9097), reactedText: rgb(0x273478),
		subtleVeil: 0.12, normalVeil: 0.16, strongVeil: 0.24,
		border: 0.28, inputBorder: 0.4, buttonBorder: 0.2,
		brand: rgb(0x525fe0), good: rgb(0x01713a), input: color.RGBA{A: 5},
		notice: rgb(0x666770), dayInk: rgb(0x6c6d76), stamp: rgb(0x70717a), quoteBar: rgb(0xc5c6ca), overlay: rgb(0xffffff),
		brandInk: rgb(0x5865f2), textBrand: rgb(0x525fe0), alarm: rgb(0xffdedd), alarmText: rgb(0x690917),
	},
	ThemeAsh: {
		chat: rgb(0x323339), sidebar: rgb(0x2c2d32), raised: rgb(0x393a41),
		floating: rgb(0x3c3d45), field: rgb(0x393a41), panel: rgb(0x36373e),
		text: rgb(0xf3f3f4), strong: rgb(0xffffff), muted: rgb(0xabacb2),
		subtle: rgb(0xc5c6ca), channel: rgb(0x999aa1),
		link: rgb(0x76aff6), danger: rgb(0xda3e44), dangerText: rgb(0xffa09b),
		spoiler: rgb(0x7d7e87), spoilerOver: rgb(0x9d9ea5), mention: rgb(0x3b3e65), mentionText: rgb(0xcdd7ff),
		mentioned: rgb(0x413c34), mentionedBar: rgb(0xfcb529), marked: rgb(0x373a56),
		rowHover: rgb(0x3d3e45), crown: rgb(0xfcb529), hint: rgb(0xa4a5ab), thumb: rgb(0x767780), wideThumb: rgb(0x7d7e87), reactedText: rgb(0xdfe4ff),
		subtleVeil: 0.12, normalVeil: 0.16, strongVeil: 0.2,
		border: 0.12, inputBorder: 0.2, buttonBorder: 0.04,
		brand: rgb(0x94a8ff), good: rgb(0x7ecb94), input: color.RGBA{A: 20},
		notice: rgb(0x999aa1), dayInk: rgb(0xabacb2), stamp: rgb(0x9d9ea5), quoteBar: rgb(0x595a63), overlay: rgb(0x3f4048),
		brandInk: rgb(0x8ca0fd), textBrand: rgb(0x94a8ff), alarm: rgb(0x730e1b), alarmText: rgb(0xffdedd),
	},
	ThemeDark: {
		chat: rgb(0x1a1a1e), sidebar: rgb(0x121214), raised: rgb(0x242429),
		floating: rgb(0x28282d), field: rgb(0x222327), panel: rgb(0x202024),
		text: rgb(0xefeff1), strong: rgb(0xfbfbfb), muted: rgb(0x96979e),
		subtle: rgb(0xabacb2), channel: rgb(0x81828a),
		link: rgb(0x4d96ee), danger: rgb(0xda3e44), dangerText: rgb(0xf87e7a),
		spoiler: rgb(0x666770), spoilerOver: rgb(0x84858d), mention: rgb(0x282b50), mentionText: rgb(0xa9bbff),
		mentioned: rgb(0x2a241b), mentionedBar: rgb(0xea9800), marked: rgb(0x232540),
		rowHover: rgb(0x28282d), crown: rgb(0xea9800), hint: rgb(0x8f9097), thumb: rgb(0x5f606a), wideThumb: rgb(0x666770), reactedText: rgb(0xb9c8ff),
		subtleVeil: 0.12, normalVeil: 0.16, strongVeil: 0.2,
		border: 0.12, inputBorder: 0.2, buttonBorder: 0.04,
		brand: rgb(0x798df9), good: rgb(0x5eb479), input: color.RGBA{A: 31},
		notice: rgb(0x81828a), dayInk: rgb(0x96979e), stamp: rgb(0x81828a), quoteBar: rgb(0x474851), overlay: rgb(0x2c2d32),
		brandInk: rgb(0x8ca0fd), textBrand: rgb(0x798df9), alarm: rgb(0x4f000f), alarmText: rgb(0xffc0bd),
	},
	ThemeOnyx: {
		chat: rgb(0x000000), sidebar: rgb(0x000000), raised: rgb(0x0a0a0c),
		floating: rgb(0x121214), field: rgb(0x101013), panel: rgb(0x000000),
		text: rgb(0xd4d5d8), strong: rgb(0xdcdcdf), muted: rgb(0x81828a),
		subtle: rgb(0x96979e), channel: rgb(0x7a7b83),
		link: rgb(0x2781e7), danger: rgb(0xda3e44), dangerText: rgb(0xeb5f5e),
		spoiler: rgb(0x595a63), spoilerOver: rgb(0x767780), mention: rgb(0x15183a), mentionText: rgb(0x8ca0fd),
		mentioned: rgb(0x130d00), mentionedBar: rgb(0xce8100), marked: rgb(0x0e1027),
		rowHover: rgb(0x121213), crown: rgb(0xce8100), hint: rgb(0x7d7e87), thumb: rgb(0x595a63), wideThumb: rgb(0x595a63), reactedText: rgb(0x9aadff),
		subtleVeil: 0.12, normalVeil: 0.2, strongVeil: 0.24,
		border: 0.2, inputBorder: 0.24, buttonBorder: 0.16,
		brand: rgb(0x6374f4), good: rgb(0x41a063), input: color.RGBA{A: 31},
		notice: rgb(0x7a7b83), dayInk: rgb(0x81828a), stamp: rgb(0x73747d), quoteBar: rgb(0x383940), overlay: rgb(0x17181b),
		brandInk: rgb(0x8ca0fd), textBrand: rgb(0x6374f4), alarm: rgb(0x230004), alarmText: rgb(0xffa09b),
	},
}

// blurple is Discord's own color, the same in every theme, and focusRing
// the line around what has the keys.
var (
	focusRing    = rgb(0x00b0f4)
	blurple      = rgb(0x5865f2)
	blurpleHover = rgb(0x4452bb)
)

// stoppedInk is the mark of a microphone or a speaker that is off.
var stoppedInk = theme.Var("stopped")

// provideLook puts child under a theme of Theme's. A theme only keeps the
// scale of text: what draws text looks for it in the environment.
func provideLook(look ggui.Readable[*theme.Theme], child ggui.Widget) ggui.Widget {
	return theme.Provide(look, ggui.WithEnv(func(env ggui.Env) ggui.Env {
		if scale, ok := theme.Of(env).Get(ggui.TextScaleKey); ok {
			env = env.With(ggui.TextScaleKey, scale)
		}
		// Discord's menus and cards are there at once, and its thumb is
		// a line of 4 in the middle of a bar of 8.
		return env.With(ggui.PopupDurationKey, 0).With(ggui.ScrollStyleKey, barOf("thumb", 4))
	}, child))
}

// barOf is a scrollbar with a thumb of wide and half as much on each side.
func barOf(thumb string, wide float64) ggui.ScrollStyle {
	ink := theme.Var(thumb)
	return ggui.ScrollStyle{Color: ink, HoverColor: ink, Thickness: wide, HoverThickness: wide, Margin: wide / 2}
}

// wideBar gives the scrolls in child the bar of 16 that Discord has beside
// the messages and the pages of the settings. Its lists have one of 8.
func wideBar(child ggui.Widget) ggui.Widget {
	return ggui.WithEnv(func(env ggui.Env) ggui.Env {
		return env.With(ggui.ScrollStyleKey, barOf("wide-thumb", 8))
	}, child)
}

// thinBar is the bar of a list again, for what is inside a wideBar.
func thinBar(child ggui.Widget) ggui.Widget {
	return ggui.WithEnv(func(env ggui.Env) ggui.Env {
		return env.With(ggui.ScrollStyleKey, barOf("thumb", 4))
	}, child)
}

var (
	// linkColor is the color of an address in a message: the theme's
	// primary is too dark to read as text on the dark page.
	linkColor = theme.Var("link")
	// ruleColor is the line between the parts of a page of settings, and
	// alarmFill and alarmText the bar of changes one tried to leave.
	ruleColor            = theme.Var("rule")
	alarmFill, alarmText = theme.Var("alarm"), theme.Var("alarm-text")
	// spoilerColor hides a spoiler: its text and its background alike.
	spoilerColor = theme.Var("spoiler")
	// spoilerOver is that of a covered file under the pointer.
	spoilerOver = theme.Var("spoiler-over")
	// brandColor and goodColor are text of the brand's color, and text that
	// says something went well.
	brandColor = theme.Var("brand")
	goodColor  = theme.Var("good")
	// dropFill marks where what is dragged would go, and dropTint the
	// folder that would take it.
	dropFill = color.RGBA{0x3d, 0x9e, 0x60, 0xff}
	dropTint = color.NRGBA{0x00, 0x85, 0x44, 0x47}
	// mutedFill is Discord's faintest gray, under what is quiet, and
	// dangerTint is under the pointer on what cannot be taken back.
	mutedFill  = thin(0x999999, 0x14)
	dangerTint = thin(0xcc3333, 0x14)
	// slotFill is the place that what is dragged has left.
	slotFill = color.NRGBA{0x95, 0x95, 0xa2, 0x29}
	// inputFill is the ground of a field.
	inputFill = theme.Input
	// stopLine is the line of a slider and the marks on it, and knobLine the
	// line around its knob.
	stopLine = theme.Var("slide-line")
	knobLine = theme.Var("knob-line")
	// mentionColor and mentionFill draw a mention's chip.
	mentionColor = theme.Var("mention-text")
	mentionFill  = thin(0x5864f2, 0x3d)
	// mentionedFill tints a message that mentions the account.
	mentionedFill = thin(0xf2a600, 0x14)
	// markedFill tints the message just jumped to.
	markedFill = thin(0x5764f3, 0x29)
	// strongColor is the text of headings, names and the shown row.
	strongColor = theme.Var("strong")
	// doingColor is of the icon of what an account is doing.
	doingColor = rgb(0x45a366)
	// rowHover tints the message under the pointer.
	rowHover = thin(0x94949c, 0x1f)
	// panelFill is the account's panel, which floats over the channels.
	panelFill = theme.Var("panel")
	// placeholderColor is of the words in an empty message field.
	placeholderColor = theme.Var("placeholder")
	// mentionedBar is the line down the edge of a message that mentions the
	// account.
	mentionedBar = theme.Var("mentioned-bar")
	// quoteBar is the bar down the side of a quote, and the line from an
	// answer up to what it answers.
	quoteBar   = theme.Var("quote-bar")
	replySpine = quoteBar
	// pollTile is the ground of the picture in a closed poll's card, and of
	// a reaction: a gray that is let through.
	pollTile = thin(0x94949c, 0x1f)
	// timeFill is the ground of a moment in a message.
	timeFill = thin(0x97979f, 0x33)
	// cardButtonFill is the ground of a button in a card.
	cardButtonFill = thin(0x97979f, 0x1f)
	// answerFill is the ground of a poll's answer, and pollWinner the bar of
	// the one that won.
	answerFill = thin(0x97979f, 0x14)
	pollWinner = thin(0x3ca05f, 0x33)
	// tagFill is the ground of a server's tag.
	tagFill = thin(0x97979f, 0x3d)
	// dayLine is the line where a day begins, freshLine that where what
	// is new does.
	dayLine   = thin(0x9696a0, 0x33)
	freshLine = rgb(0xd22d39)
	// dayInk is the date on that line.
	dayInk = theme.Var("day-ink")
	// noticeColor is what a notice says; joinedColor and leftColor mark
	// those of someone who came and who left.
	noticeColor = theme.Var("notice")
	joinedColor = rgb(0x23a55a)
	leftColor   = rgb(0xda3e44)
	// stampColor is the time of a message.
	stampColor = theme.Var("stamp")
	// overlayFill is a bar that floats over the messages.
	overlayFill = theme.Var("overlay")
	// cardLine is the line around a card in the page, and barLine that
	// around the bar of a message's buttons.
	cardLine = theme.Var("card-line")
	barLine  = theme.Var("bar-line")
	// warnLine is around a notice that warns, and liftLine around a card
	// that floats.
	warnLine = theme.Var("warn-line")
	liftLine = theme.Var("lift-line")
	// offFill, offLine and offKnob draw a switch that is off, whose line is
	// offLit under the pointer, and onLine is around one that is on.
	offFill = theme.Var("off-fill")
	offLine = theme.Var("off-line")
	offLit  = theme.Var("off-lit")
	offKnob = theme.Var("off-knob")
	onLine  = theme.Var("on-line")
	// hoveredFill is a reaction or a button of a card under the pointer.
	hoveredFill = theme.Var("hovered")
	// mentionedHovered and markedHovered are the messages tinted by
	// mentionedFill and markedFill, under the pointer.
	mentionedHovered = theme.Var("mentioned-hovered")
	markedHovered    = theme.Var("marked-hovered")
	// subtleColor is the icons of the headers and the composer, and the
	// counts of reactions.
	subtleColor = theme.Var("subtle")
	// crownColor is the mark of a server's owner.
	crownColor = theme.Var("crown")
	// hintColor is what a search field says while it is empty.
	hintColor = theme.Var("hint")
	// channelColor is the name of a channel with nothing new in it.
	channelColor = theme.Var("channel")
	// codeFill is the ground of code, and codeLine the line around it.
	codeFill = theme.Var("code")
	codeLine = theme.Var("code-line")
	// reactionEdge is around a reaction under the pointer.
	reactionEdge = thin(0x94949c, 0x0a)
	// reactedColor is the count of a reaction the account gave.
	reactedColor = theme.Var("reacted-text")
)

// onlineInk and memberInk are the dots before how many of a server are
// online, and how many are in it.
var onlineInk, memberInk = theme.Var("online-ink"), theme.Var("member-ink")

// Colors that are the same in every theme.
var (
	// badgeFill and badgeText draw a count of mentions.
	badgeFill = rgb(0xd22d39)
	badgeText = rgb(0xffffff)
	// The dots of the four statuses.
	statusOnline  = rgb(0x3d9e60)
	statusVoice   = rgb(0x45a366)
	statusIdle    = rgb(0xfdb833)
	statusDND     = rgb(0xda3e44)
	statusOffline = rgb(0x80848e)
)

// rgb is the color 0xRRGGBB.
func rgb(c uint32) color.RGBA {
	return color.RGBA{uint8(c >> 16), uint8(c >> 8), uint8(c), 0xff}
}

// successButton is a bot's button for going ahead.
var successButton = buttonLook("success", func(*theme.Theme) ui.ButtonStyle {
	return ui.ButtonStyle{Fill: rgb(0x008545), Hover: rgb(0x006c37), Label: badgeText, HoverLabel: badgeText, Border: color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0x14}}
})

// buttonLook is a variant of buttons. Its colors are those of the theme a
// button is drawn under, and not their names: ggui looks a name up when it
// lays a button out, so one whose look changes as it is drawn, as a tab
// does that was just chosen, would go without its fill until the next time
// something moves.
func buttonLook(name string, style func(*theme.Theme) ui.ButtonStyle) *ui.ButtonVariant {
	return ui.NewVariant(name, func(t *theme.Theme) ui.ButtonStyle {
		s := style(t)
		for _, c := range []*color.Color{&s.Fill, &s.Hover, &s.Label, &s.HoverLabel, &s.Border, &s.Ring, &s.FocusBorder} {
			if named, ok := (*c).(theme.Color); ok {
				*c = named.In(t)
			}
		}
		return s
	})
}

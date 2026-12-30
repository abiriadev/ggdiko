package app

import (
	"image/color"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/layout"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
)

// Theme is the client's look, with every text scale times its usual size.
// Its colors are those of Discord's own client, dark and light.
func Theme(dark bool, scale float64) *theme.Theme {
	p := lightPalette
	if dark {
		p = darkPalette
	}
	t := theme.Preset{Base: theme.BaseZinc, Accent: theme.AccentIndigo}.For(dark).Derive(func(t *theme.Tokens) {
		t.Bg, t.Fg = p.chat, p.text
		t.Card, t.CardFg = p.raised, p.text
		t.Popover, t.PopoverFg = p.floating, p.text
		t.Primary, t.PrimaryFg, t.PrimaryHover = blurple, badgeText, blurpleHover
		t.Secondary, t.SecondaryFg = p.button, p.text
		t.Muted, t.MutedFg = p.field, p.muted
		t.Accent, t.AccentFg = p.hover, p.strong
		t.Destructive, t.DestructiveFg = p.danger, badgeText
		t.Border, t.InputBorder = p.border, p.inputBorder
		t.Ring = p.link
		t.Sidebar, t.SidebarFg = p.sidebar, p.muted
		t.SidebarPrimary, t.SidebarPrimaryFg = blurple, badgeText
		t.SidebarAccent, t.SidebarAccentFg = p.selected, p.strong
		t.SidebarBorder, t.SidebarRing = p.border, p.link
		t.Radius = layout.Px(8)
	})
	for name, c := range ownColors {
		v := c.light
		if dark {
			v = c.dark
		}
		t = t.SetColor(theme.Var(name), v)
	}
	return t.Set(ggui.TextScaleKey, scale)
}

// look is the colors of one of Discord's themes that the theme's own
// tokens are set from.
type look struct {
	chat, sidebar           color.RGBA // the page of messages; the rail and the channels
	raised, floating, field color.RGBA // cards in the page; menus and dialogs; the composer
	button, hover, selected color.RGBA // a quiet button; a row under the pointer; the shown row
	text, strong, muted     color.RGBA // what is read; headings and the shown row; the rest
	border, inputBorder     color.RGBA
	link, danger            color.RGBA
}

// The values are Discord's design tokens as its web client defines them
// (read from its stylesheets on 2026-12-30), with the translucent ones laid
// over the ground they are used on.
var (
	darkPalette = look{
		chat: rgb(0x1a1a1e), sidebar: rgb(0x121214),
		raised: rgb(0x242429), floating: rgb(0x28282d), field: rgb(0x222327),
		button: rgb(0x29292d), hover: rgb(0x222224), selected: rgb(0x2c2c30),
		text: rgb(0xefeff1), strong: rgb(0xfbfbfb), muted: rgb(0x96979e),
		border: rgb(0x29292d), inputBorder: rgb(0x393a3f),
		link: rgb(0x4d96ee), danger: rgb(0xda3e44),
	}
	lightPalette = look{
		chat: rgb(0xfbfbfb), sidebar: rgb(0xf3f3f4),
		raised: rgb(0xffffff), floating: rgb(0xffffff), field: rgb(0xffffff),
		button: rgb(0xefeff0), hover: rgb(0xe8e8e9), selected: rgb(0xdddde0),
		text: rgb(0x2e2e34), strong: rgb(0x28282d), muted: rgb(0x6c6d76),
		border: rgb(0xdfdfe1), inputBorder: rgb(0xd5d5d9),
		link: rgb(0x006dd4), danger: rgb(0xd6363f),
	}
	// blurple is Discord's own color, the same on both pages.
	blurple      = rgb(0x5865f2)
	blurpleHover = rgb(0x4654c0)
)

// provideLook puts child under a theme of Theme's. A theme only keeps the
// scale of text: what draws text looks for it in the environment.
func provideLook(look ggui.Readable[*theme.Theme], child ggui.Widget) ggui.Widget {
	return theme.Provide(look, ggui.WithEnv(func(env ggui.Env) ggui.Env {
		if scale, ok := theme.Of(env).Get(ggui.TextScaleKey); ok {
			env = env.With(ggui.TextScaleKey, scale)
		}
		return env
	}, child))
}

type colorPair struct{ light, dark color.RGBA }

// ownColors are the colors the theme has no token for.
var ownColors = map[string]colorPair{
	"link":          {lightPalette.link, darkPalette.link},
	"spoiler":       {rgb(0x8f9097), rgb(0x666770)},
	"mention-text":  {rgb(0x2e3c88), rgb(0xa9bbff)},
	"mention":       {rgb(0xd4d7f9), rgb(0x292c51)},
	"mentioned":     {rgb(0xfaf4e7), rgb(0x2b251c)},
	"mentioned-bar": {rgb(0xbb7300), rgb(0xfdb833)},
	"marked":        {rgb(0xe1e3fa), rgb(0x242640)},
	"strong":        {lightPalette.strong, darkPalette.strong},
	"subtle":        {rgb(0x595a63), rgb(0xabacb2)},
	"channel":       {rgb(0x666770), rgb(0x81828a)},
	"row-hover":     {rgb(0xefeff0), rgb(0x29292d)},
	"panel":         {rgb(0xfbfbfb), rgb(0x202024)},
	"code":          {rgb(0xf4f5fa), rgb(0x1f202f)},
	"reacted-text":  {rgb(0x273478), rgb(0xb9c8ff)},
}

var (
	// linkColor is the color of an address in a message: the theme's
	// primary is too dark to read as text on the dark page.
	linkColor = theme.Var("link")
	// spoilerColor hides a spoiler: its text and its background alike.
	spoilerColor = theme.Var("spoiler")
	// mentionColor and mentionFill draw a mention's chip.
	mentionColor = theme.Var("mention-text")
	mentionFill  = theme.Var("mention")
	// mentionedFill tints a message that mentions the account.
	mentionedFill = theme.Var("mentioned")
	// markedFill tints the message just jumped to.
	markedFill = theme.Var("marked")
	// strongColor is the text of headings, names and the shown row.
	strongColor = theme.Var("strong")
	// rowHover tints the message under the pointer.
	rowHover = theme.Var("row-hover")
	// panelFill is the account's panel, which floats over the channels.
	panelFill = theme.Var("panel")
	// mentionedBar is the line down the edge of a message that mentions the
	// account.
	mentionedBar = theme.Var("mentioned-bar")
	// subtleColor is the icons of the headers and the composer, and the
	// counts of reactions.
	subtleColor = theme.Var("subtle")
	// channelColor is the name of a channel with nothing new in it.
	channelColor = theme.Var("channel")
	// codeFill is the ground of code.
	codeFill = theme.Var("code")
	// reactedColor is the count of a reaction the account gave.
	reactedColor = theme.Var("reacted-text")
)

// Colors that are the same on a light and a dark page.
var (
	// badgeFill and badgeText draw a count of mentions.
	badgeFill = rgb(0xd22d39)
	badgeText = rgb(0xffffff)
	// The dots of the four statuses.
	statusOnline  = rgb(0x3d9e60)
	statusIdle    = rgb(0xf0b232)
	statusDND     = rgb(0xf23f43)
	statusOffline = rgb(0x80848e)
)

// rgb is the color 0xRRGGBB.
func rgb(c uint32) color.RGBA {
	return color.RGBA{uint8(c >> 16), uint8(c >> 8), uint8(c), 0xff}
}

// successButton is a bot's button for going ahead.
var successButton = ui.NewVariant("success", func(*theme.Theme) ui.ButtonStyle {
	return ui.ButtonStyle{Fill: rgb(0x248046), Hover: rgb(0x1a6334), Label: badgeText, HoverLabel: badgeText}
})

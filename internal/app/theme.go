package app

import (
	"image/color"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
)

// Theme is the client's look, with every text scale times its usual size.
func Theme(dark bool, scale float64) *theme.Theme {
	t := theme.Preset{Base: theme.BaseZinc, Accent: theme.AccentIndigo}.For(dark)
	for name, c := range ownColors {
		v := c.light
		if dark {
			v = c.dark
		}
		t = t.SetColor(theme.Var(name), v)
	}
	return t.Set(ggui.TextScaleKey, scale)
}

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
	"link":         {rgb(0x0b57d0), rgb(0x58a6ff)},
	"spoiler":      {rgb(0xb5bac1), rgb(0x1e1f22)},
	"mention-text": {rgb(0x3c45a5), rgb(0xc9cdfb)},
	"mention":      {rgb(0xdfe2fb), rgb(0x3c4270)},
	"mentioned":    {rgb(0xfdf3d3), rgb(0x443b21)},
	"marked":       {rgb(0xe0e4ff), rgb(0x2c3055)},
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
)

// Colors that are the same on a light and a dark page.
var (
	// badgeFill and badgeText draw a count of mentions.
	badgeFill = rgb(0xda373c)
	badgeText = rgb(0xffffff)
	// The dots of the four statuses.
	statusOnline  = rgb(0x23a55a)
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

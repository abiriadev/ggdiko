package app

import (
	"image/color"

	"github.com/ironpark/ggui/ui/theme"
)

// Theme is the client's look: dark, as Discord is by default.
func Theme() *theme.Theme {
	return theme.Preset{Base: theme.BaseZinc, Accent: theme.AccentIndigo}.Dark()
}

// linkColor is the color of an address in a message: the theme's primary is
// too dark to read as text on the dark page.
var linkColor = color.RGBA{0x58, 0xa6, 0xff, 0xff}

// Colors of message formatting the theme has no token for.
var (
	// spoilerColor hides a spoiler: its text and its background alike.
	spoilerColor = color.RGBA{0x1e, 0x1f, 0x22, 0xff}
	// mentionColor and mentionFill draw a mention's chip.
	mentionColor = color.RGBA{0xc9, 0xcd, 0xfb, 0xff}
	mentionFill  = color.RGBA{0x3c, 0x42, 0x70, 0xff}
	// badgeFill and badgeText draw a count of mentions.
	badgeFill = color.RGBA{0xda, 0x37, 0x3c, 0xff}
	badgeText = color.RGBA{0xff, 0xff, 0xff, 0xff}
	// The dots of the four statuses.
	statusOnline  = color.RGBA{0x23, 0xa5, 0x5a, 0xff}
	statusIdle    = color.RGBA{0xf0, 0xb2, 0x32, 0xff}
	statusDND     = color.RGBA{0xf2, 0x3f, 0x43, 0xff}
	statusOffline = color.RGBA{0x80, 0x84, 0x8e, 0xff}
	// mentionedFill tints a message that mentions the account.
	mentionedFill = color.RGBA{0x44, 0x3b, 0x21, 0xff}
	// markedFill tints the message just jumped to.
	markedFill = color.RGBA{0x2c, 0x30, 0x55, 0xff}
)

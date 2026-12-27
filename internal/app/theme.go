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

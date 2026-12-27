package app

import "github.com/ironpark/ggui/ui/theme"

// Theme is the client's look: dark, as Discord is by default.
func Theme() *theme.Theme {
	return theme.Preset{Base: theme.BaseZinc, Accent: theme.AccentIndigo}.Dark()
}

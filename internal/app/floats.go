package app

import (
	"github.com/ironpark/ggui/ui/theme"
)

// floats is where a theme takes on Discord's menus and tooltips: it waits
// for https://github.com/ironpark/ggui/pull/100 and
// https://github.com/ironpark/ggui/pull/101.
func (p look) floats(t *theme.Theme) *theme.Theme { return t }

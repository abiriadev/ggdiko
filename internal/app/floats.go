package app

import (
	"time"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/layout"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
)

// floats gives a theme Discord's menus and tooltips, and its hand over
// whatever can be pressed.
func (p look) floats(t *theme.Theme) *theme.Theme {
	return t.Set(ui.MenuStyleKey, p.menus()).Set(ui.TooltipStyleKey, p.tooltips()).Set(ui.ControlCursorKey, ggui.CursorShapePointer)
}

// menus is how Discord draws its menus: rows of 34, or 36 with an icon of
// 20, whose separators stay between the rows' edges.
func (p look) menus() ui.MenuStyle {
	text := line18
	text.Color = p.strong
	return ui.MenuStyle{
		Border: veil(p.border), Text: text, Icon: p.subtle,
		Description: ggui.TextStyle{Size: 12, LineHeight: 16.0 / 12, Color: p.muted},
		Highlight:   veil(p.subtleVeil), Destructive: p.dangerText,
		RowPad: ggui.Insets(8), RowRadius: layout.Px(2), IconSize: layout.Px(20), IconGap: layout.Px(8),
		InsetSeparator: true, SeparatorColor: veil(p.border), SeparatorGap: layout.Px(8),
		Marks: ui.MenuMarksControl, SubmenuGap: 4,
	}
}

// tooltips is how Discord draws its tooltips.
func (p look) tooltips() ui.TooltipStyle {
	text := line18
	text.Color = p.text
	return ui.TooltipStyle{
		Fill: p.raised, Text: text, Border: veil(p.border), Shadow: p.shadow(),
		Pad: ggui.Insets(8, 12), Radius: layout.Px(8), Gap: layout.Px(11), Arrow: layout.Px(8),
		Motion: tooltipMotion,
	}
}

// tooltipMotion is how a tooltip comes and goes: at once, nearly, and
// where it stands. There is one, as two styles are equal only if they have
// the same.
var tooltipMotion = &ui.TooltipMotion{Duration: 80 * time.Millisecond, InPlace: true}

// told puts what a setting is now under its entry in a menu.
func told(e ui.SubmenuEntry, now string) ui.SubmenuEntry { return e.Description(now) }

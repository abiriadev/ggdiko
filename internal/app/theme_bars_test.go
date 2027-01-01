package app

import (
	"image/color"
	"testing"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/ui/theme"
)

// What is behind a dialog is dimmed as much as the theme has it, and not as
// ggui's own theme would.
func TestWindowScrim(t *testing.T) {
	h := ready(t, ggui.Sz(1000, 700))
	for _, c := range []struct {
		theme ThemeChoice
		want  color.NRGBA
	}{{ThemeLight, color.NRGBA{A: 0x85}}, {ThemeAsh, color.NRGBA{A: 0xb8}}, {ThemeDark, color.NRGBA{A: 0xb8}}, {ThemeOnyx, color.NRGBA{A: 0xb8}}} {
		h.p.Set(h.m.ThemeMode, c.theme)
		h.p.Frame()
		if got := windowScrim.shade(); got != c.want {
			t.Errorf("%s: the scrim is %v; want %v", c.theme, got, c.want)
		}
		if got := Theme(c.theme, 1).Scrim; got != color.Color(c.want) {
			t.Errorf("%s: the theme's scrim is %v; want %v", c.theme, got, c.want)
		}
	}
}

// The bar beside the messages is twice as thick as that of a list, and
// both have a color in each theme.
func TestScrollbars(t *testing.T) {
	thin, wide := barOf("thumb", 4), barOf("wide-thumb", 8)
	if thin.Thickness+2*thin.Margin != 8 || wide.Thickness+2*wide.Margin != 16 {
		t.Errorf("the bars take %v and %v; want 8 and 16", thin.Thickness+2*thin.Margin, wide.Thickness+2*wide.Margin)
	}
	for _, c := range []ThemeChoice{ThemeLight, ThemeAsh, ThemeDark, ThemeOnyx} {
		for _, name := range []string{"thumb", "wide-thumb"} {
			if _, _, _, a := theme.Var(name).In(Theme(c, 1)).RGBA(); a != 0xffff {
				t.Errorf("%s has no %s", c, name)
			}
		}
	}
}

package app

import (
	"image/color"
	"testing"
)

// The colors are as the web client computed them for the same two.
func TestThemedLook(t *testing.T) {
	near := func(what string, got, want color.RGBA) {
		t.Helper()
		off := func(a, b uint8) bool { return max(a, b)-min(a, b) > 2 }
		if off(got.R, want.R) || off(got.G, want.G) || off(got.B, want.B) {
			t.Errorf("%s is %v, want %v", what, got, want)
		}
	}
	top, bottom := rgb(0xffe0c2), rgb(0xffb067)
	near("what is behind", betweenColors(top, bottom, true), rgb(0xffca99))
	near("the button", buttonColor(top), rgb(0x6a5339))
	near("what is raised", highColor(top, bottom, true), rgb(0xfff6ee))
	for _, c := range []struct {
		top, bottom uint32
		light       bool
		want        uint32
	}{{0x6e3acf, 0x3a49cf, false, 0xbd99ff}, {0x6e3acf, 0x3a49cf, true, 0x000e80}} {
		near("the tint", profileTint(rgb(c.top), rgb(c.bottom), c.light), rgb(c.want))
	}
	l := themedLook(top, bottom, 1)
	if !l.light {
		t.Error("a pale profile is written on in light")
	}
	near("the top of the card", l.card[0], rgb(0xfff2e6))
	near("the foot of the card", l.card[1], rgb(0xffdfc2))
	near("the foot of the ground", l.ground[1], rgb(0xffd0a5))
	if themedLook(rgb(0x990000), rgb(0x330000), 1).light {
		t.Error("a dark profile is written on in dark")
	}
}

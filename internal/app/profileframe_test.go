package app

import (
	"testing"

	"github.com/ironpark/ggui"
)

// The sizes Discord's own profile and its editor were measured at.
func TestSpanProfile(t *testing.T) {
	for _, c := range []struct {
		room   ggui.Size
		styles bool
		want   profileSpan
	}{
		{ggui.Size{W: 1280, H: 1260}, true, profileSpan{1184, 800, 16, 48, 400}},
		{ggui.Size{W: 1280, H: 900}, true, profileSpan{1184, 800, 16, 48, 400}},
		{ggui.Size{W: 1280, H: 750}, true, profileSpan{1184, 750, 0, 48, 400}},
		{ggui.Size{W: 1000, H: 900}, true, profileSpan{1000, 800, 0, 32, 345.345}},
		{ggui.Size{W: 1280, H: 713}, false, profileSpan{962, 713, 0, 48, 400}},
		{ggui.Size{W: 1000, H: 600}, false, profileSpan{904, 600, 0, 32, 400}},
		{ggui.Size{W: 800, H: 850}, false, profileSpan{800, 754, 0, 32, 364}},
	} {
		if got := spanProfile(c.room, c.styles); got != c.want {
			t.Errorf("spanProfile(%v, %v) = %v, want %v", c.room, c.styles, got, c.want)
		}
	}
}

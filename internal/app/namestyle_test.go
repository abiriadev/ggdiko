package app

import (
	"testing"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// Each font of a name is there to be read, and has the room between its
// letters that Discord gives it.
func TestNameFontsLoad(t *testing.T) {
	for id, name := range nameFontNames {
		if nameFont(id) == nil {
			t.Errorf("font %d, %s, does not load", id, name)
		}
	}
	for _, c := range nameFontChoices {
		if _, ok := nameFontNames[c.id]; !ok && c.id != plainNameFont {
			t.Errorf("%s is offered and has no font", c.name)
		}
	}
	for _, gone := range []int{0, 1, 2, 5, 9, plainNameFont, 99} {
		if nameFont(gone) != nil {
			t.Errorf("font %d is not the client's own", gone)
		}
	}
}

func TestNameColorsStayLegible(t *testing.T) {
	dark, light := rgb(0x121214), rgb(0xffffff)
	for _, c := range []uint32{0x000080, 0x300000, 0x691ded, 0xffffff, 0xffe047, 0x808080} {
		for _, ground := range []uint32{0x121214, 0xffffff} {
			got := legible(rgb(c), rgb(ground), 3)
			if by := contrast(got, rgb(ground)); by < 3 {
				t.Errorf("%06x on %06x is %v, %.1f apart", c, ground, got, by)
			}
		}
	}
	// One that can be read is left as it is.
	if c := rgb(0x24e36d); legible(c, dark, 3) != c {
		t.Error("a bright color is changed on a dark ground")
	}
	if c := rgb(0x900007); legible(c, light, 3) != c {
		t.Error("a dark color is changed on a light ground")
	}
	for _, c := range []uint32{0, 0xffffff, 0x24e36d, 0xda0149, 0x1c98eb, 0x7f7f80} {
		if got := fromHSL(hsl(rgb(c))); got != rgb(c) {
			t.Errorf("%06x comes back as %v", c, got)
		}
	}
}

// A row of the list of members is 40 tall, and 42 with a second line, as
// in Discord.
func TestMemberRowHeights(t *testing.T) {
	h := ready(t, desktop)
	row := func(name string) float64 {
		n, ok := h.p.Find("Profile of " + name)
		if !ok {
			t.Fatalf("no row of %s", name)
		}
		return n.Rect.Size.H
	}
	h.wait("the members", func() bool { _, ok := h.p.Find("Profile of Marlow"); return ok })
	if got := row("June"); got != 40 {
		t.Errorf("a row of one line is %v tall", got)
	}
	if got := row("Marlow"); got != 42 {
		t.Errorf("a row of two lines is %v tall", got)
	}
}

func TestDoingLine(t *testing.T) {
	if doingLine(backend.Doing{}, true) != nil {
		t.Error("a line of nothing")
	}
	h := ready(t, desktop)
	h.wait("what Marlow plays", func() bool { return h.has("Go") })
	for _, want := range []string{"Go", "+1", "\u2022"} {
		if !h.has(want) {
			t.Errorf("no %q in the list", want)
		}
	}
	if h.has("Playing Go") {
		t.Error("the list says Playing before the game, which Discord leaves to the icon")
	}
}

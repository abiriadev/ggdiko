package app

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/ggstaxx/ggfx"
	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// namePictures are what w looks like at each of the times after it is
// shown.
func namePictures(t *testing.T, w ggui.Widget, still bool, look string, times ...time.Duration) [][]byte {
	t.Helper()
	const wide, tall, scale = 260, 60, 2
	p := ggui.NewProbe(widget.Box(widget.Center(w)).Size(wide, tall).Fill(rgb(0x121214)), ggui.Sz(wide, tall))
	defer p.Close()
	p.SetScale(scale)
	p.SetReducedMotion(still)
	var out [][]byte
	was := time.Duration(0)
	for i, at := range times {
		p.Advance(at - was)
		was = at
		p.Frame()
		img := ggfx.NewImage(wide*scale, tall*scale)
		p.Draw(img)
		pic := image.NewRGBA(img.Bounds())
		img.ReadPixels(pic.Pix)
		img.Deallocate()
		out = append(out, pic.Pix)
		if dir := os.Getenv("GGDIKO_RENDER_DIR"); dir != "" && !still {
			f, err := os.Create(filepath.Join(dir, "moving-"+look+"-"+strconv.Itoa(i)+".png"))
			if err != nil {
				t.Fatal(err)
			}
			if err := png.Encode(f, pic); err != nil {
				t.Fatal(err)
			}
			f.Close()
		}
	}
	return out
}

// The effects that move on a profile do, and come back to where they
// began; none does for one who asks for less motion.
func TestNamesMove(t *testing.T) {
	// Each at its beginning, where it is furthest off, and after a cycle.
	for _, e := range []struct {
		id    int
		name  string
		at    time.Duration
		cycle time.Duration
	}{
		{nameNeon, "neon", 640 * time.Millisecond, 4 * time.Second},
		{nameToon, "toon", 1000 * time.Millisecond, 4 * time.Second},
		{namePop, "pop", 1400 * time.Millisecond, 4 * time.Second},
		{namePrism, "prism", 700 * time.Millisecond, 2 * time.Second},
		{nameGummy, "gummy", 300 * time.Millisecond, 0},
	} {
		style := backend.NameStyle{Font: 10, Effect: e.id, Colors: []uint32{0xf42098, 0x24e36d, 0x5865f2}}
		name := func() ggui.Widget { return styledName("Marlow", style, nameType{size: 32, lines: 1, moves: true}) }
		got := namePictures(t, name(), false, e.name, 0, e.at, e.cycle)
		if bytes.Equal(got[0], got[1]) {
			t.Errorf("%s stands still", e.name)
		}
		if e.cycle > 0 && !bytes.Equal(got[0], got[2]) {
			t.Errorf("%s is not where it began after %v", e.name, e.cycle)
		}
		if got := namePictures(t, name(), true, e.name, 0, e.at); !bytes.Equal(got[0], got[1]) {
			t.Errorf("%s moves for one who asks for less motion", e.name)
		}
	}
}

// The colors of a gradient role stand still until the pointer is over the
// name, and then run on, with a glow around it.
func TestRoleGradientMoves(t *testing.T) {
	over := ggui.State(false)
	name := func() ggui.Widget {
		return theme.With(Theme(ThemeDark, 1), nameLabel(backend.User{Name: "Marlow", Color: 0xff5fa2, Color2: 0x5865f2}, 32, ggui.WeightMedium, false, false, over))
	}
	rest := namePictures(t, name(), false, "role-rest", 0, 700*time.Millisecond)
	if !bytes.Equal(rest[0], rest[1]) {
		t.Error("a gradient moves with no pointer over it")
	}
	over = ggui.State(true)
	lit := namePictures(t, name(), false, "role", 0, 700*time.Millisecond)
	if bytes.Equal(rest[0], lit[0]) {
		t.Error("no glow under the pointer")
	}
	if bytes.Equal(lit[0], lit[1]) {
		t.Error("the gradient stands still under the pointer")
	}
}

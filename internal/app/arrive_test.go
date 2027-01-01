package app

import (
	"image"
	"image/color"
	"testing"
	"time"

	"github.com/ggstaxx/ggfx"
	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/widget"
)

// A dialog comes from a little small and from nothing, and is whole after a
// quarter of a second.
func TestDialogArrives(t *testing.T) {
	const side = 100
	p := ggui.NewProbe(widget.Box(widget.EmptyBox()).Size(side, side).Fill(color.Black), ggui.Sz(side, side))
	defer p.Close()
	p.SetReducedMotion(false)
	look := func() (middle, edge uint8) {
		img := ggfx.NewImage(side, side)
		defer img.Deallocate()
		p.Draw(img)
		out := image.NewRGBA(img.Bounds())
		img.ReadPixels(out.Pix)
		return out.RGBAAt(side/2, side/2).R, out.RGBAAt(12, side/2).R
	}
	p.Advance(0)
	p.Do(func(u ggui.UI) {
		arrive(u, ggui.OverlaySpec{Layer: ggui.LayerModal, Build: func(func()) ggui.Widget {
			return widget.Center(widget.EmptyBox().Size(80, 80).Fill(color.White))
		}})
	})
	was := uint8(0)
	p.Advance(0)
	between := false
	for range 15 {
		p.Advance(time.Second / 60)
		now, _ := look()
		if now < was {
			t.Errorf("it goes from %d back to %d", was, now)
		}
		between = between || now > 0x10 && now < 0xf0
		was = now
	}
	if _, edge := look(); was != 0xff || edge != 0xff {
		t.Errorf("after a quarter of a second its middle is %d and its edge %d", was, edge)
	}
	if !between {
		t.Error("it is there at once")
	}
}

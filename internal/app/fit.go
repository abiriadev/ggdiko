package app

import (
	"math"

	"github.com/ironpark/ggui"
)

// fitContent lays child out as wide as it is with nothing in it broken to
// a new line, but no wider than most or its room: what CSS calls
// fit-content. ggui's Hug ends at the longest line of a text that breaks,
// which leaves the text no room to its right.
func fitContent(child ggui.Widget, most float64) ggui.Widget {
	return ggui.Custom(func(m *ggui.Mount) *fitNode {
		return &fitNode{child: m.Slot(child), most: most}
	})
}

type fitNode struct {
	child ggui.ChildSlot
	most  float64
}

// Layout implements ggui.CustomNode.
func (n *fitNode) Layout(lc *ggui.Layout, c ggui.Constraints) ggui.Size {
	const unbroken = 1 << 14
	free := ggui.Constraints{MaxW: unbroken, MaxH: c.MaxH}
	natural := lc.Measure(n.child, free.Hugging(ggui.AxisX))
	w := min(math.Ceil(natural.W), n.most, c.MaxW)
	size := lc.Measure(n.child, ggui.Constraints{MinW: w, MaxW: w, MaxH: c.MaxH})
	lc.Place(n.child, ggui.Point{})
	return c.Constrain(size)
}

// Paint implements ggui.CustomNode.
func (n *fitNode) Paint(pc *ggui.Paint) { pc.Child(n.child) }

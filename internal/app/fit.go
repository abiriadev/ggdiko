package app

import (
	"math"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/widget"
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

// hung lays child out by px less wide than it is and lets it hang that far
// out of its place to the left: in a line of text, over the edge of it.
func hung(child ggui.Widget, by float64) ggui.Widget {
	return ggui.Custom(func(m *ggui.Mount) *hungNode {
		return &hungNode{child: m.Slot(child), by: by}
	})
}

type hungNode struct {
	child ggui.ChildSlot
	by    float64
}

// Layout implements ggui.CustomNode.
func (n *hungNode) Layout(lc *ggui.Layout, c ggui.Constraints) ggui.Size {
	c.MaxW += n.by
	size := lc.Measure(n.child, c.Hugging(ggui.AxisX))
	lc.Place(n.child, ggui.Pt(-n.by, 0))
	return ggui.Sz(max(0, size.W-n.by), size.H)
}

// Paint implements ggui.CustomNode.
func (n *hungNode) Paint(pc *ggui.Paint) { pc.Child(n.child) }

// oversized is child in the size given whatever its room is, reaching past
// it by reach on all sides, and says it is narrower by short. The icon of
// a menu's row is the one place for a widget in a menu, and ggui keeps what
// it lays out there to an icon's size: this is a box that does not mind.
func oversized(child ggui.Widget, size ggui.Size, reach, short float64) ggui.Widget {
	return &oversizedBox{BoxWidget: widget.Box(child), size: size, reach: reach, short: short}
}

type oversizedBox struct {
	*widget.BoxWidget
	size         ggui.Size
	reach, short float64
}

// Layout measures the box.
func (b *oversizedBox) Layout(_ ggui.Constraints, env ggui.Env) ggui.Size {
	ggui.MeasureWidget(b.BoxWidget, ggui.Tight(b.painted()), env)
	return ggui.Sz(b.size.W-b.short, b.size.H)
}

func (b *oversizedBox) painted() ggui.Size { return ggui.Sz(b.size.W+2*b.reach, b.size.H+2*b.reach) }

// Paint paints it in its own size.
func (b *oversizedBox) Paint(dst *ggui.Canvas, r ggui.Rect) {
	dst.Paint(b.BoxWidget, ggui.Rct(r.Origin.Sub(ggui.Pt(b.reach, b.reach)), b.painted()))
}

// gridCell is a cell of a cssGrid: how many of its twelve columns it
// spans, what is in it, and the widest things in that which cannot be
// broken to a new line.
type gridCell struct {
	span        int
	body, words ggui.Widget
}

// gridColumns is how many columns a cssGrid has.
const gridColumns = 12

// cssGrid lays rows of cells out as a grid of twelve columns with gap
// between them does in CSS where each column is as wide as what is in it
// asks for ("auto"). The columns are the same in all rows.
func cssGrid(rows [][]gridCell, gap float64) ggui.Widget {
	return ggui.Custom(func(m *ggui.Mount) *gridNode {
		n := &gridNode{gap: gap}
		for _, row := range rows {
			slots := make([]gridSlot, len(row))
			for i, c := range row {
				slots[i] = gridSlot{c.span, m.Slot(c.body), m.Slot(c.words)}
			}
			n.rows = append(n.rows, slots)
		}
		return n
	})
}

type gridSlot struct {
	span        int
	body, words ggui.ChildSlot
}

type gridNode struct {
	rows [][]gridSlot
	gap  float64
}

// Layout implements ggui.CustomNode.
func (n *gridNode) Layout(lc *ggui.Layout, c ggui.Constraints) ggui.Size {
	const unbroken = 1 << 14
	free := ggui.Constraints{MaxW: unbroken, MaxH: c.MaxH}.Hugging(ggui.AxisX)
	var asks []gridAsk
	for _, row := range n.rows {
		at := 0
		for _, cell := range row {
			most := math.Ceil(lc.Measure(cell.body, free).W)
			asks = append(asks, gridAsk{at, cell.span, min(most, math.Ceil(lc.Measure(cell.words, free).W)), most})
			at += cell.span
		}
	}
	widths := gridWidths(asks, n.gap, c.MinW, c.MaxW)
	whole := n.gap * (gridColumns - 1)
	for _, w := range widths {
		whole += w
	}
	y := 0.0
	for r, row := range n.rows {
		if r > 0 {
			y += n.gap
		}
		x, h, at := 0.0, 0.0, 0
		for _, cell := range row {
			w := spanned(widths, at, cell.span, n.gap)
			h = max(h, lc.Measure(cell.body, ggui.Constraints{MinW: w, MaxW: w, MaxH: c.MaxH}).H)
			lc.Place(cell.body, ggui.Pt(x, y))
			x, at = x+w+n.gap, at+cell.span
		}
		y += h
	}
	return c.Constrain(ggui.Sz(whole, y))
}

// Paint implements ggui.CustomNode.
func (n *gridNode) Paint(pc *ggui.Paint) {
	for _, row := range n.rows {
		for _, cell := range row {
			pc.Child(cell.body)
		}
	}
}

// gridAsk is what a cell asks of the columns from at on: room for its
// longest word, and at most what it takes with nothing in it broken.
type gridAsk struct {
	at, span    int
	least, most float64
}

func spanned(widths [gridColumns]float64, at, span int, gap float64) float64 {
	sum := gap * float64(span-1)
	for _, w := range widths[at : at+span] {
		sum += w
	}
	return sum
}

// gridWidths are the widths of the columns of a cssGrid: first what the
// longest words need, then evenly more until each has what it asks for,
// and what is left of least evenly to all.
func gridWidths(asks []gridAsk, gap, least, most float64) [gridColumns]float64 {
	// Those that span fewer columns are asked first; the others then add
	// evenly to theirs what they still lack.
	meet := func(want func(gridAsk) float64) (widths [gridColumns]float64) {
		for span := 1; span <= gridColumns; span++ {
			next := widths
			for _, a := range asks {
				if a.span != span {
					continue
				}
				lack := (want(a) - spanned(widths, a.at, span, gap)) / float64(span)
				for i := a.at; i < a.at+span; i++ {
					next[i] = max(next[i], widths[i]+lack)
				}
			}
			widths = next
		}
		return widths
	}
	widths := meet(func(a gridAsk) float64 { return a.least })
	limits := meet(func(a gridAsk) float64 { return a.most })
	room := max(least, min(most, spanned(limits, 0, gridColumns, gap))) - spanned(widths, 0, gridColumns, gap)
	for room > 0.01 {
		growing := 0
		step := room
		for i := range widths {
			if lack := limits[i] - widths[i]; lack > 0.01 {
				growing++
				step = min(step, lack)
			}
		}
		if growing == 0 {
			for i := range widths {
				widths[i] += room / gridColumns
			}
			break
		}
		step = min(step, room/float64(growing))
		for i := range widths {
			if limits[i]-widths[i] > 0.01 {
				widths[i] += step
			}
		}
		room -= step * float64(growing)
	}
	return widths
}

// capped lays child out no taller than most, which may change under it.
func capped(child ggui.Widget, most ggui.Source[float64]) ggui.Widget {
	return ggui.Custom(func(m *ggui.Mount) *cappedNode {
		return &cappedNode{child: m.Slot(child), most: most}
	})
}

type cappedNode struct {
	child ggui.ChildSlot
	most  ggui.Source[float64]
}

// Layout implements ggui.CustomNode.
func (n *cappedNode) Layout(lc *ggui.Layout, c ggui.Constraints) ggui.Size {
	c.MaxH = max(c.MinH, min(c.MaxH, lc.Get(n.most)))
	size := lc.Measure(n.child, c)
	lc.Place(n.child, ggui.Point{})
	return size
}

// Paint implements ggui.CustomNode.
func (n *cappedNode) Paint(pc *ggui.Paint) { pc.Child(n.child) }

// narrowed lays child out no wider than most makes of its room, at the left
// of it, and with fill as wide as that where it is to fill the room.
func narrowed(child ggui.Widget, fill bool, most func(room float64) float64) ggui.Widget {
	return ggui.Custom(func(m *ggui.Mount) *narrowedNode {
		return &narrowedNode{child: m.Slot(child), fill: fill, most: most}
	})
}

type narrowedNode struct {
	child ggui.ChildSlot
	fill  bool
	most  func(room float64) float64
}

// Layout implements ggui.CustomNode.
func (n *narrowedNode) Layout(lc *ggui.Layout, c ggui.Constraints) ggui.Size {
	within := c
	within.MinW, within.MaxW = 0, min(c.MaxW, n.most(c.MaxW))
	if n.fill && c.MinW == c.MaxW {
		within.MinW = within.MaxW
	}
	size := lc.Measure(n.child, within)
	lc.Place(n.child, ggui.Point{})
	return c.Constrain(size)
}

// Paint implements ggui.CustomNode.
func (n *narrowedNode) Paint(pc *ggui.Paint) { pc.Child(n.child) }

// measured is child, and leaves in width how wide its room is before it is
// laid out there.
func measured(width *float64, child ggui.Widget) ggui.Widget {
	return ggui.Custom(func(m *ggui.Mount) *measuredNode {
		return &measuredNode{child: m.Slot(child), width: width}
	})
}

type measuredNode struct {
	child ggui.ChildSlot
	width *float64
}

// Layout implements ggui.CustomNode.
func (n *measuredNode) Layout(lc *ggui.Layout, c ggui.Constraints) ggui.Size {
	*n.width = c.MaxW
	size := lc.Measure(n.child, c)
	lc.Place(n.child, ggui.Point{})
	return size
}

// Paint implements ggui.CustomNode.
func (n *measuredNode) Paint(pc *ggui.Paint) { pc.Child(n.child) }

// tallRow is a row of a list that knows how tall it was laid out.
type tallRow struct {
	*widget.BoxWidget
	height float64
	laid   bool
}

func tall(row ggui.Widget) *tallRow { return &tallRow{BoxWidget: widget.Box(row)} }

func (t *tallRow) Layout(c ggui.Constraints, env ggui.Env) ggui.Size {
	size := t.BoxWidget.Layout(c, env)
	t.height, t.laid = size.H, true
	return size
}

// onlyDrawn is a widget that is to be seen and nothing else: it takes no
// pointer and its words are not told to who cannot see it.
type onlyDrawn struct{ *widget.BoxWidget }

func (o onlyDrawn) Paint(dst *ggui.Canvas, r ggui.Rect) { o.BoxWidget.Paint(dst.Inert(), r) }

// grounded lays a list that scrolls out at the foot of its room while its
// rows do not fill it, as a chat begins at its composer. rows are the ones
// the list has now.
func grounded(list ggui.Widget, rows func() []*tallRow) ggui.Widget {
	return ggui.Custom(func(m *ggui.Mount) *groundedNode {
		return &groundedNode{list: m.Slot(list), rows: rows}
	})
}

type groundedNode struct {
	list ggui.ChildSlot
	rows func() []*tallRow
}

// Layout implements ggui.CustomNode.
func (n *groundedNode) Layout(lc *ggui.Layout, c ggui.Constraints) ggui.Size {
	// ggui's list paints rows it has not laid out where it has no width at
	// all, which ends the program (ironpark/ggui#118).
	given := c
	c.MaxW = max(c.MaxW, 1)
	size := given.Constrain(lc.Measure(n.list, c))
	tall := 0.0
	for _, r := range n.rows() {
		if !r.laid {
			// Not laid out, as it is out of view: the list is longer.
			tall = size.H
			break
		}
		tall += r.height
	}
	if tall = math.Ceil(tall); tall < size.H {
		lc.Measure(n.list, ggui.Constraints{MinW: size.W, MaxW: max(size.W, 1), MinH: tall, MaxH: tall})
		lc.Place(n.list, ggui.Pt(0, size.H-tall))
		return size
	}
	lc.Place(n.list, ggui.Point{})
	return size
}

// Paint implements ggui.CustomNode.
func (n *groundedNode) Paint(pc *ggui.Paint) { pc.Child(n.list) }

// under is child with back behind it, as large as it.
func under(child, back ggui.Widget) ggui.Widget {
	return ggui.Custom(func(m *ggui.Mount) *underNode {
		return &underNode{child: m.Slot(child), back: m.Slot(back)}
	})
}

type underNode struct{ child, back ggui.ChildSlot }

// Layout implements ggui.CustomNode.
func (n *underNode) Layout(lc *ggui.Layout, c ggui.Constraints) ggui.Size {
	size := lc.Measure(n.child, c)
	lc.Measure(n.back, ggui.Tight(size))
	lc.Place(n.back, ggui.Point{})
	lc.Place(n.child, ggui.Point{})
	return size
}

// Paint implements ggui.CustomNode.
func (n *underNode) Paint(pc *ggui.Paint) {
	pc.Child(n.back)
	pc.Child(n.child)
}

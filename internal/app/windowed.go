package app

import (
	"math"
	"slices"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/widget"
)

// windowStep is how far a list is scrolled before other rows of it are
// made: the rows there are reach at least as far past both edges of what
// is in view.
const windowStep = 400.0

// rowHeights are how tall the rows of a list are and the gap between them,
// known before any is made.
type rowHeights[T any] struct {
	of  func(T) float64
	gap float64
}

// tops are where each row begins, and then where the list ends.
func (h rowHeights[T]) tops(items []T) []float64 {
	out := make([]float64, len(items)+1)
	y := 0.0
	for i, it := range items {
		out[i] = y
		y += h.of(it) + h.gap
	}
	out[len(items)] = max(0, y-h.gap)
	return out
}

// rowWindow is the part of a list that is made, and the room the rest
// takes over it and under it.
type rowWindow struct {
	first, last  int
	above, below float64
}

// windowOf is that part for a view of height at offset into the list.
func windowOf[T any](h rowHeights[T], items []T, offset, height float64) rowWindow {
	tops := h.tops(items)
	n := len(items)
	from := math.Floor(offset/windowStep-1) * windowStep
	to := math.Ceil((offset+height)/windowStep+1) * windowStep
	// The rows are in order: the first that ends in the window, and the
	// first after it that begins past its end.
	w := rowWindow{}
	for w.first < n && tops[w.first]+h.of(items[w.first]) <= from {
		w.first++
	}
	for w.last = w.first; w.last < n && tops[w.last] < to; w.last++ {
	}
	if w.first == w.last {
		w.above = tops[n]
		return w
	}
	w.above = tops[w.first]
	w.below = tops[n] - tops[w.last-1] - h.of(items[w.last-1])
	return w
}

// windowed is a list in a scrolled view that makes only the rows near what
// is in view: a server may have hundreds of channels, and each row that is
// made is laid out and drawn. Unlike ggui's VirtualList it knows the height
// of every row beforehand, so that a row that was never made can be found.
// at says how far into the list the view begins, and how tall that is.
func windowed[T comparable](src ggui.Source[[]T], h rowHeights[T], key func(T) string, at func(ggui.Read) (offset, height float64),
	build func(T) ggui.Widget) ggui.Widget {
	win := ggui.Derived(func(r ggui.Read) rowWindow {
		offset, height := at(r)
		return windowOf(h, r.Get(src), offset, height)
	})
	rows := ggui.Derived(func(r ggui.Read) []T {
		items, w := r.Get(src), r.Get(win)
		return items[min(w.first, len(items)):min(w.last, len(items))]
	}).WithEqual(slices.Equal)
	room := func(of func(rowWindow) float64) ggui.Widget {
		return ggui.View(ggui.Map(win, of), func(high float64) ggui.Widget { return widget.EmptyBox().Height(high) })
	}
	return widget.Column(
		room(func(w rowWindow) float64 { return w.above }),
		widget.EachKeyed(rows, key, func(_ ggui.Build, _ string, item ggui.Source[T]) ggui.Widget {
			return ggui.View(item, func(it T) ggui.Widget { return widget.Box(build(it)).Height(h.of(it)) })
		}).Gap(h.gap).Stretch(),
		room(func(w rowWindow) float64 { return w.below }),
	).Stretch()
}

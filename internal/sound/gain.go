package sound

import (
	"math"
	"sync/atomic"

	"github.com/ggstaxx/ggau"
)

// gain passes sound on louder or quieter, cut off where it is too loud.
type gain struct {
	ggau.Sink
	by  atomic.Uint64 // the bits of a float64
	buf []float32
}

func (g *gain) set(v float64) { g.by.Store(math.Float64bits(v)) }

// WriteBlock implements ggau.Sink.
func (g *gain) WriteBlock(b ggau.Block) error {
	by := float32(math.Float64frombits(g.by.Load()))
	if by == 1 {
		return g.Sink.WriteBlock(b)
	}
	g.buf = g.buf[:0]
	for _, v := range b.Samples {
		g.buf = append(g.buf, min(max(v*by, -1), 1))
	}
	b.Samples = g.buf
	return g.Sink.WriteBlock(b)
}

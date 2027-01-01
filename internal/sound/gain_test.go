package sound

import (
	"slices"
	"testing"

	"github.com/ggstaxx/ggau"
)

type kept struct{ got []float32 }

func (k *kept) Start(ggau.Format) error { return nil }
func (k *kept) Close() error            { return nil }
func (k *kept) WriteBlock(b ggau.Block) error {
	k.got = slices.Clone(b.Samples)
	return nil
}

func TestGain(t *testing.T) {
	to := &kept{}
	g := &gain{Sink: to}
	in := []float32{.25, -.5, .75}
	for _, c := range []struct {
		by   float64
		want []float32
	}{{1, in}, {2, []float32{.5, -1, 1}}, {0, []float32{0, 0, 0}}} {
		g.set(c.by)
		if err := g.WriteBlock(ggau.Block{Samples: in}); err != nil {
			t.Fatal(err)
		}
		// Zero and its negative are equal.
		if !slices.Equal(to.got, c.want) {
			t.Errorf("by %v it is %v, want %v", c.by, to.got, c.want)
		}
	}
	if !slices.Equal(in, []float32{.25, -.5, .75}) {
		t.Error("what it was given was changed")
	}
}

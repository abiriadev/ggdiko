package app

import (
	"context"
	"math"
	"sync/atomic"
	"time"

	"github.com/ggstaxx/ggvd/videoview"
	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/video"
)

// loopRest is how long a silent video plays on without being painted, as one
// that is scrolled out of view is, or whose window is hidden.
const loopRest = time.Second

// loopView plays the video at url silently, over and over, over what stands
// for it until then. When it cannot be played, instead is shown.
func loopView(m *Model, url, name string, still ggui.Widget, instead func() ggui.Widget) ggui.Widget {
	type now struct{ seen, failed bool }
	return ggui.Component(func(b ggui.Build) ggui.Widget {
		if m.unplayable[url] {
			return instead()
		}
		port, is := b.Port(), ggui.State(now{})
		var p *video.Player
		var rolling atomic.Bool
		p = video.Open(context.Background(), func(ctx context.Context) (video.File, error) { return openVideo(ctx, url) }, video.Options{
			Loop: true,
			Changed: func() {
				port.Post(func(u ggui.UI) {
					switch s := p.State(); s.Status {
					case video.Failed:
						u.Set(is, now{failed: true})
					case video.Playing:
						u.Set(is, now{seen: true})
					}
				})
			},
		})
		rolling.Store(true)
		painted := new(atomic.Int64)
		painted.Store(time.Now().UnixNano())
		ctx, cancel := context.WithCancel(context.Background())
		b.OnCleanup(func() {
			cancel()
			p.Close()
		})
		go func() {
			tick := time.NewTicker(loopRest)
			defer tick.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-tick.C:
					if rolling.Load() && time.Since(time.Unix(0, painted.Load())) > 2*loopRest {
						rolling.Store(false)
						p.Pause()
					}
				}
			}
		}()
		return ggui.View(is, func(s now) ggui.Widget {
			if s.failed {
				return instead()
			}
			if !s.seen {
				return still
			}
			return widget.Stack(still).Expand().Over(ggui.Custom(func(mount *ggui.Mount) *loopRoom {
				return &loopRoom{p: p, painted: painted, rolling: &rolling, child: mount.Slot(p.Picture.View(videoview.Options{Fit: ggui.FitCover, Alt: name}))}
			}))
		})
	})
}

// loopRoom tells a player how large its pictures are drawn, and that they
// are.
type loopRoom struct {
	p       *video.Player
	painted *atomic.Int64
	rolling *atomic.Bool
	child   ggui.ChildSlot
}

// Layout implements ggui.CustomNode.
func (n *loopRoom) Layout(lc *ggui.Layout, c ggui.Constraints) ggui.Size {
	room := c.Max()
	lc.Measure(n.child, ggui.Tight(room))
	lc.Place(n.child, ggui.Point{})
	return room
}

// Paint implements ggui.CustomNode.
func (n *loopRoom) Paint(pc *ggui.Paint) {
	c, r := pc.Canvas(), pc.Rect()
	if c != nil && !c.Visible(r).Empty() {
		n.painted.Store(time.Now().UnixNano())
		n.p.Fit(int(math.Ceil(r.Size.W*c.Scale())), int(math.Ceil(r.Size.H*c.Scale())))
		if !n.rolling.Swap(true) {
			n.p.Play()
		}
	}
	pc.Child(n.child)
}

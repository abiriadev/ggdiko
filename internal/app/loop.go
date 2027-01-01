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

// loopSleep is how long one that rests is held open. A long history has
// many, and each holds its file and its pictures.
var loopSleep = 10 * time.Second

// loopView plays the video at url silently, over and over, over what stands
// for it until then. When it cannot be played, instead is shown. It is
// opened as it comes into view, and closed a while after it has left it.
func loopView(m *Model, url, name string, still, instead func() ggui.Widget) ggui.Widget {
	return ggui.Component(func(b ggui.Build) ggui.Widget {
		port, awake := b.Port(), ggui.State(false)
		rouse := func(on bool) func() {
			return func() { port.Post(ggui.SetTo(awake, on)) }
		}
		return ggui.View(awake, func(on bool) ggui.Widget {
			if on {
				return rollingLoop(m, url, name, still, instead, rouse(false))
			}
			return ggui.Custom(func(mount *ggui.Mount) *loopSleeper {
				return &loopSleeper{child: mount.Slot(still()), seen: rouse(true)}
			})
		})
	})
}

// loopSleeper stands for a video that is not open, and tells when it is to
// be seen.
type loopSleeper struct {
	child ggui.ChildSlot
	seen  func()
	told  bool
}

// Layout implements ggui.CustomNode.
func (n *loopSleeper) Layout(lc *ggui.Layout, c ggui.Constraints) ggui.Size {
	size := lc.Measure(n.child, c)
	lc.Place(n.child, ggui.Point{})
	return size
}

// Paint implements ggui.CustomNode.
func (n *loopSleeper) Paint(pc *ggui.Paint) {
	if c := pc.Canvas(); !n.told && c != nil && !c.Visible(pc.Rect()).Empty() {
		n.told = true
		n.seen()
	}
	pc.Child(n.child)
}

// rollingLoop is such a video while it is open. sleep is called once it has
// rested for loopSleep.
func rollingLoop(m *Model, url, name string, still, instead func() ggui.Widget, sleep func()) ggui.Widget {
	type now struct{ seen, failed bool }
	return ggui.Component(func(b ggui.Build) ggui.Widget {
		if m.unplayable[url] {
			return instead()
		}
		port, is := b.Port(), ggui.State(now{})
		var p *video.Player
		var rolling, seen atomic.Bool
		painted := new(atomic.Int64)
		painted.Store(time.Now().UnixNano())
		ctx, cancel := context.WithCancel(context.Background())
		p = video.Open(context.Background(), func(ctx context.Context) (video.File, error) { return openVideo(ctx, url) }, video.Options{
			Loop: true,
			Changed: func() {
				port.Post(func(u ggui.UI) {
					switch s := p.State(); s.Status {
					case video.Failed:
						cancel()
						u.Set(is, now{failed: true})
					case video.Playing:
						if !seen.Swap(true) {
							painted.Store(time.Now().UnixNano())
						}
						u.Set(is, now{seen: true})
					}
				})
			},
		})
		rolling.Store(true)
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
					// One that is on its way yet is not painted, in view or
					// not: it has longer.
					switch rests := time.Since(time.Unix(0, painted.Load())); {
					case rests > loopSleep && (seen.Load() || rests > 6*loopSleep):
						sleep()
						return
					case rolling.Load() && seen.Load() && rests > 2*loopRest:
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
				return still()
			}
			return widget.Stack(still()).Expand().Over(ggui.Custom(func(mount *ggui.Mount) *loopRoom {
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

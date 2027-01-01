package app

import (
	"image/color"
	"math"

	"github.com/ggstaxx/ggvd/videoview"
	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"
)

// closeUp is how near a large screen is looked at: how many times larger it
// is, and which point of it, in parts of its size, is in the middle.
type closeUp struct{ by, x, y float64 }

var wholeScreen = closeUp{1, .5, .5}

const (
	// The buttons go by closeStep, and a notch of the wheel, which is
	// wheelNotch long, makes it closeWheel times larger.
	closestUp  = 5.0
	closeStep  = .25
	closeWheel = 1.1
	wheelNotch = 100.0

	// The map of a screen that is looked at closely.
	zoomMapWidth  = 213.0
	zoomMapHeight = 120.0
)

func (z closeUp) near() bool { return z.by > 1 }

// held is z with nothing past the edges of the screen in view.
func (z closeUp) held() closeUp {
	z.by = min(max(z.by, 1), closestUp)
	half := .5 / z.by
	z.x, z.y = min(max(z.x, half), 1-half), min(max(z.y, half), 1-half)
	return z
}

// zoomed is z made to be by times as large as whole, with what is at a part of the view, the
// pointer, staying there.
func (z closeUp) zoomed(by float64, at ggui.Point) closeUp {
	to := z
	to.by = min(max(by, 1), closestUp)
	to.x += (at.X - .5) * (1/z.by - 1/to.by)
	to.y += (at.Y - .5) * (1/z.by - 1/to.by)
	return to.held()
}

// moved is z with the screen dragged by parts of the view.
func (z closeUp) moved(by ggui.Point) closeUp {
	z.x -= by.X / z.by
	z.y -= by.Y / z.by
	return z.held()
}

// offset is where the screen lies for it, scaled about the middle of room.
func (z closeUp) offset(room ggui.Size) ggui.Point {
	return ggui.Pt((.5-z.x)*z.by*room.W, (.5-z.y)*z.by*room.H)
}

// partNode tells where in itself the pointer does something, in parts of
// its size from its top left.
type partNode struct {
	child ggui.ChildSlot
	rect  ggui.Rect
	last  ggui.Point
}

// inParts is child with what happens when it is pressed at a point, dragged
// by some, and when a wheel turns over a point by some notches. takes says
// whether it takes the press, which goes to what is around it otherwise.
func inParts(child ggui.Widget, takes func() bool, press, drag func(ggui.UI, ggui.Point), wheel func(ggui.UI, ggui.Point, float64)) ggui.Widget {
	return ggui.Custom(func(m *ggui.Mount) *partNode {
		n := &partNode{child: m.Slot(child)}
		handle := ggui.Handlers{CaptureDrag: true, Pointer: func(u ggui.UI, ev ggui.PointerEvent) bool {
			if !takes() {
				return false
			}
			switch ev.Kind {
			case ggui.PointerDown:
				if ev.Button != ggui.MouseButtonLeft {
					return false
				}
				n.last = ev.Pos
				if press != nil {
					press(u, n.part(ev.Pos.Sub(n.rect.Origin)))
				}
			case ggui.PointerDrag:
				by := ev.Pos.Sub(n.last)
				n.last = ev.Pos
				drag(u, n.part(by))
			case ggui.PointerUp, ggui.PointerTap:
			default:
				return false
			}
			return true
		}}
		if wheel != nil {
			handle.Scroll = func(ev ggui.ScrollEvent) bool {
				by := ev.Scroll.Y
				if ev.Pixels {
					by /= wheelNotch
				}
				ggui.RunAction(func(u ggui.UI) { wheel(u, n.part(ev.Pos.Sub(n.rect.Origin)), by) })
				return true
			}
		}
		m.Handle(handle)
		return n
	})
}

func (n *partNode) part(p ggui.Point) ggui.Point {
	if n.rect.Size.W <= 0 || n.rect.Size.H <= 0 {
		return ggui.Pt(.5, .5)
	}
	return ggui.Pt(p.X/n.rect.Size.W, p.Y/n.rect.Size.H)
}

// Layout implements ggui.CustomNode.
func (n *partNode) Layout(lc *ggui.Layout, c ggui.Constraints) ggui.Size {
	size := lc.Measure(n.child, c)
	lc.Place(n.child, ggui.Point{})
	return size
}

// Paint implements ggui.CustomNode.
func (n *partNode) Paint(pc *ggui.Paint) {
	n.rect = pc.Rect()
	pc.Child(n.child)
}

// zoomScreen is a large screen that the wheel zooms under the pointer and
// that is dragged while it is near.
func zoomScreen(screen ggui.Widget, zoom *ggui.StateValue[closeUp], wake *wakeful) ggui.Widget {
	room := ggui.State(ggui.Size{})
	view := widget.Transform(screen).BindScale(ggui.Map(zoom, func(z closeUp) float64 { return z.by })).
		BindOffset(ggui.Combine(zoom, room, closeUp.offset))
	near := func() (near bool) {
		ggui.RunAction(func(u ggui.UI) { near = u.Peek(zoom).near() })
		return near
	}
	return widget.Measured(inParts(widget.Box(view).Clip(), near, nil,
		func(u ggui.UI, by ggui.Point) { u.Set(zoom, u.Peek(zoom).moved(by)) },
		func(u ggui.UI, at ggui.Point, by float64) {
			wake.poke()
			z := u.Peek(zoom)
			u.Set(zoom, z.zoomed(z.by*math.Pow(closeWheel, by), at))
		}), room)
}

// zoomTools are in the corner of a large screen: a button to look nearer,
// and once it is near a map of the screen with the ways to zoom. They go
// with the other controls while the pointer rests, but not from under it.
func zoomTools(video *videoview.Video, zoom *ggui.StateValue[closeUp], wake *wakeful) ggui.Widget {
	type state struct{ near, awake bool }
	now := ggui.Combine(zoom, wake.on, func(z closeUp, awake bool) state { return state{awake && z.near(), awake} })
	step := func(by float64) ggui.Action {
		return func(u ggui.UI) {
			z := u.Peek(zoom)
			u.Set(zoom, z.zoomed(z.by+by, ggui.Pt(.5, .5)))
		}
	}
	tool := func(icon ggui.Widget, look *ui.ButtonVariant, name string, do ggui.Action) ggui.Widget {
		return ui.Tooltip(widget.Box(ui.ButtonWith(icon, do).Variant(look).Size(stageSmall).Pad(0).Name(name)).Size(32, 32), name)
	}
	return widget.Within(ggui.View(now, func(s state) ggui.Widget {
		switch {
		case !s.awake:
			return ggui.Empty()
		case !s.near:
			return tool(lucide.ZoomIn.Icon().Size(16), overTile, "Zoom In", step(closeStep))
		}
		frame := ggui.View(zoom, func(z closeUp) ggui.Widget {
			w, h := zoomMapWidth/z.by, zoomMapHeight/z.by
			return widget.Padding(widget.Align(widget.EmptyBox().Size(w, h).Radius(4).Border(2, theme.Primary)).Left().Top(),
				z.y*zoomMapHeight-h/2, 0, 0, z.x*zoomMapWidth-w/2)
		})
		look := func(u ggui.UI, z closeUp) { u.Set(zoom, z.held()) }
		little := widget.Box(inParts(widget.Stack(wholly(video.View(videoview.Options{}))).Expand().Over(frame),
			func() bool { return true },
			func(u ggui.UI, at ggui.Point) { look(u, closeUp{u.Peek(zoom).by, at.X, at.Y}) },
			func(u ggui.UI, by ggui.Point) {
				z := u.Peek(zoom)
				look(u, closeUp{z.by, z.x + by.X, z.y + by.Y})
			}, nil)).Size(zoomMapWidth, zoomMapHeight).Radius(8).Clip().Fill(color.Black)
		much := ggui.Bind(func(r ggui.Read) float64 { return r.Get(zoom).by },
			func(u ggui.UI, v float64) { u.Set(zoom, u.Peek(zoom).zoomed(v, ggui.Pt(.5, .5))) })
		return widget.Box(widget.Column(
			widget.Semantics(little, ggui.RoleImage, "Map of the screen"),
			widget.Row(
				tool(lucide.ZoomOut.Icon().Size(16), overTile, "Zoom Out", step(-closeStep)),
				widget.Expanded(ui.Slider(much, 1, closestUp).Step(.05).LargeStep(1).Name("Zoom")),
				tool(lucide.ZoomIn.Icon().Size(16), overTile, "Zoom In", step(closeStep)),
			).Gap(8).Align(widget.AlignCenter),
		).Gap(8)).Width(221).Pad(4).Radius(12).Fill(color.NRGBA{A: 0xb8})
	})).OnHover(wake.hold)
}

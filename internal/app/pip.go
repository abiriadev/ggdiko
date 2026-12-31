package app

import (
	"image/color"
	"math"
	"strconv"

	"github.com/ggstaxx/ggvd/videoview"
	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

var (
	floatTool = ui.NewVariant("float-tool", func(*theme.Theme) ui.ButtonStyle {
		return ui.ButtonStyle{Label: color.White, HoverLabel: stageInk}
	})
	floatShadow = ggui.ShadowStyle{Offset: ggui.Pt(0, 8), Blur: 16, Color: color.NRGBA{A: 0x3d}}
)

// While the page of a call does not show, the screen that was watched
// there floats in a corner of the window, as in Discord's web client.
const (
	floatLeast = 320.0
	floatMost  = 960.0
	// How far it is from the sides of the window, its top and its foot.
	floatSide = 80.0
	floatTop  = 80.0
	floatFoot = 132.0
)

// floatPlace is the corner the floating screen is in, and how wide it is.
type floatPlace struct {
	left, top bool
	width     float64
}

func (p floatPlace) size() ggui.Size { return ggui.Sz(p.width, p.width*9/16) }

// origin is where in a window it lies.
func (p floatPlace) origin(room ggui.Size) ggui.Point {
	at := ggui.Pt(room.W-floatSide-p.width, room.H-floatFoot-p.size().H)
	if p.left {
		at.X = floatSide
	}
	if p.top {
		at.Y = floatTop
	}
	return at
}

// dropped is the corner it goes to when it is let go of, moved by some.
func (p floatPlace) dropped(room ggui.Size, by ggui.Point) floatPlace {
	at := p.origin(room)
	p.left = at.X+by.X+p.width/2 < room.W/2
	p.top = at.Y+by.Y+p.size().H/2 < room.H/2
	return p
}

// resized is it with the corner that faces the window's middle dragged.
func (p floatPlace) resized(room ggui.Size, by ggui.Point) floatPlace {
	if !p.left {
		by.X = -by.X
	}
	most := max(floatLeast, min(floatMost, room.W-2*floatSide, (room.H-floatTop-floatFoot)*16/9))
	p.width = math.Round(min(max(p.width+by.X, floatLeast), most))
	return p
}

// floating is the screen that floats: whose it is, in the call of which
// channel.
type floating struct {
	user    backend.ID
	own     bool
	guild   backend.ID
	channel backend.ID
}

// floats says which screen floats now, if any.
func (m *Model) floats() ggui.Source[floating] {
	return ggui.Derived(func(r ggui.Read) floating {
		c := r.Get(m.Call)
		if c.State != backend.CallOn || r.Get(m.CallFull) || r.Get(m.Page) == PageChat && r.Get(m.Channel) == c.Channel {
			return floating{}
		}
		out := floating{guild: c.Guild, channel: c.Channel}
		switch at := r.Get(m.StageFocus); {
		case len(c.Watching) > 0:
			out.user = c.Watching[0]
			for _, id := range c.Watching {
				if at.screen && at.user == id {
					out.user = id
				}
			}
		case c.Sharing:
			out.user, out.own = m.self, true
		default:
			return floating{}
		}
		return out
	})
}

// openCall shows the page of a call.
func (m *Model) openCall(u ggui.UI, guild, channel backend.ID) {
	if m.session == nil {
		return
	}
	m.showGuild(u, guild)
	m.showChannel(u, channel)
}

// withFloating lays the floating screen over the client, and the calls
// that ask for the account.
func withFloating(m *Model, client ggui.Widget) ggui.Widget {
	room := ggui.State(ggui.Size{})
	pane := ggui.View(m.floats(), func(f floating) ggui.Widget {
		if !f.user.Valid() || m.session == nil {
			return ggui.Empty()
		}
		video := m.session.Screen(f.user)
		if video == nil {
			return ggui.Empty()
		}
		return floatingScreen(m, f, video, room)
	})
	return widget.Measured(widget.Stack(client).Over(pane).Over(ringCards(m)), room)
}

func floatingScreen(m *Model, f floating, video *videoview.Video, room *ggui.StateValue[ggui.Size]) ggui.Widget {
	who := m.talkerOf(f)
	over, by := ggui.State(false), ggui.State(ggui.Point{})
	where := ggui.Derived(func(r ggui.Read) ggui.Point {
		at, by := r.Get(m.FloatAt).origin(r.Get(room)), r.Get(by)
		return ggui.Pt(math.Round(at.X+by.X), math.Round(at.Y+by.Y))
	})
	var from ggui.Point
	picture := widget.Pointer(widget.Box(wholly(video.View(videoview.Options{Alt: "Floating screen of " + who.Name}))).Fill(color.Black)).
		OnDown(func(ev ggui.PointerEvent) { from = ev.Pos }).
		OnDrag(func(ev ggui.PointerEvent) {
			ggui.RunAction(ggui.SetTo(by, ggui.Pt(ev.Pos.X-from.X, ev.Pos.Y-from.Y)))
		}).
		OnUp(func(ggui.PointerEvent) {
			ggui.RunAction(func(u ggui.UI) {
				u.Set(m.FloatAt, u.Peek(m.FloatAt).dropped(u.Peek(room), u.Peek(by)))
				u.Set(by, ggui.Point{})
			})
		})
	tool := func(icon ggui.Widget, name string, do ggui.Action) ggui.Widget {
		return ui.Tooltip(ui.ButtonWith(icon, do).Variant(floatTool).Size(stageIcon).Pad(0).Name(name), name)
	}
	stop := tool(glyph("screen-stop", 24), "Stop Watching", func(u ggui.UI) { m.StopWatching(u, f.user) })
	if f.own {
		stop = tool(glyph("screen-stop", 24), "Stop Streaming", m.ToggleShare)
	}
	bar := func(w ggui.Widget) ggui.Widget { return widget.Box(w).Height(56).Pad(0, 16) }
	head := widget.Box(bar(widget.Row(widget.Flexible(ui.Tooltip(ui.ButtonWith(widget.Row(
		lucide.ArrowLeft.Icon().Size(20),
		widget.Flexible(widget.Text(m.channelName(f.channel)).Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).NoWrap().Ellipsis()),
	).Gap(8).Align(widget.AlignCenter), func(u ggui.UI) { m.openCall(u, f.guild, f.channel) }).Variant(floatTool).Pad(0).Name("Back to the call"), "Back to the call")),
	).Align(widget.AlignCenter))).Gradient(ggui.LinearGradient(math.Pi/2, ggui.Stops(color.NRGBA{A: 0xb3}, color.NRGBA{})...))
	foot := widget.Box(bar(widget.Row(
		widget.Expanded(widget.Text(who.Name).Size(16).LineHeight(1.25).Color(color.White).NoWrap().Ellipsis()),
		ggui.View(m.Voices, func(int) ggui.Widget {
			n := len(m.screenInfo(f.user).Viewers)
			if n == 0 {
				return ggui.Empty()
			}
			return widget.Row(glyph("eye", 20).Color(color.White), widget.Text(strconv.Itoa(n)).Size(14).Color(color.White).NoWrap()).Gap(4).Align(widget.AlignCenter)
		}),
		stop,
	).Gap(16).Align(widget.AlignCenter))).Gradient(ggui.LinearGradient(math.Pi/2, ggui.Stops(color.NRGBA{}, color.NRGBA{A: 0xb3})...))
	// It is made again only when it is in another corner: under a drag it
	// stays the widget that is dragged.
	corner := ggui.Map(m.FloatAt, func(p floatPlace) floatPlace { p.width = 0; return p })
	return ggui.View(corner, func(p floatPlace) ggui.Widget {
		var start floatPlace
		var held ggui.Point
		grip := widget.Pointer(widget.EmptyBox().Size(20, 20)).Cursor(gripCursor(p)).
			OnDown(func(ev ggui.PointerEvent) {
				ggui.RunAction(func(u ggui.UI) { start, held = u.Peek(m.FloatAt), ev.Pos })
			}).
			OnDrag(func(ev ggui.PointerEvent) {
				ggui.RunAction(func(u ggui.UI) {
					u.Set(m.FloatAt, start.resized(u.Peek(room), ggui.Pt(ev.Pos.X-held.X, ev.Pos.Y-held.Y)))
				})
			})
		at := widget.Align(widget.Semantics(grip, ggui.RoleSeparator, "Resize the floating screen"))
		if at = at.Bottom(); !p.top {
			at = at.Top()
		}
		if at = at.Right(); !p.left {
			at = at.Left()
		}
		stack := widget.Stack(picture).Expand().
			Over(widget.Align(ggui.If(over, func() ggui.Widget { return widget.Column(head).Stretch() })).Top()).
			Over(widget.Align(ggui.If(over, func() ggui.Widget { return widget.Column(foot).Stretch() })).Bottom()).
			Over(at)
		card := widget.Box(widget.Within(widget.Box(stack).Radius(8).Clip()).OnHover(func(in bool) { ggui.RunAction(ggui.SetTo(over, in)) })).
			BindWidth(ggui.Map(m.FloatAt, func(p floatPlace) float64 { return p.width })).
			BindHeight(ggui.Map(m.FloatAt, func(p floatPlace) float64 { return p.size().H })).Radius(8).Border(1, color.NRGBA{A: 0x99}).Shadow(floatShadow)
		return widget.Align(widget.Transform(card).BindOffset(where)).Left().Top()
	})
}

// gripCursor is the pointer over the corner that resizes.
func gripCursor(p floatPlace) ggui.CursorShape {
	if p.left == p.top {
		return ggui.CursorShapeNWSEResize
	}
	return ggui.CursorShapeNESWResize
}

// talkerOf is the account whose screen floats.
func (m *Model) talkerOf(f floating) backend.User {
	for _, t := range m.session.Talkers(f.channel) {
		if t.User.ID == f.user {
			return t.User
		}
	}
	return backend.User{ID: f.user}
}

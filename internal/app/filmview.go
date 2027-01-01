package app

import (
	"image/color"
	"math"
	"slices"
	"strconv"
	"time"

	"github.com/ggstaxx/ggvd/videoview"
	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// filmSize are the sizes of the bar over a video. Each is from the edge it
// is at.
type filmSize struct {
	side float64
	// foot is how far the middle of the buttons is from the bottom, button
	// and icon how large they are, and gap the room between them.
	foot, button, icon, gap float64
	// line is how far the top of the line of time is from the bottom, and
	// thick how thick it is: twice that under the pointer, if it is thin.
	line, thick, head float64
	scrim             float64
	text              float64
	volume            float64
}

var (
	filmSmall = filmSize{side: 4, foot: 16, button: 24, icon: 18, gap: 4, line: 38, thick: 2, head: 8, scrim: 48, text: 12, volume: 48}
	filmLarge = filmSize{side: 20, foot: 36, button: 32, icon: 24, gap: 8, line: 72, thick: 4, head: 12, scrim: 121, text: 14, volume: 100}
	filmWhole = filmSize{side: 20, foot: 40, button: 40, icon: 32, gap: 8, line: 82, thick: 6, head: 16, scrim: 136, text: 16, volume: 100}
)

// filmLook is how a video is shown.
type filmLook struct {
	filmSize
	// w and h are its shape, and radius that of its corners.
	w, h, radius float64
	// fits has the poster whole, on black, where it is cut to its place
	// otherwise.
	fits bool
	// skips are the buttons that go some way in it, speed the one for how
	// fast it plays and larger the one that opens the viewer.
	skips, speed bool
	larger       ggui.Action
	// shy hides the slider of the volume until the pointer is at it, and
	// floats has it over the button.
	shy, floats bool
	// linked is a video from elsewhere, which has the player Discord had
	// before.
	linked bool
	// whole is a player that fills its room.
	whole bool
}

// The least room that a video of a message by itself takes.
const (
	filmMinWidth  = 240
	filmMinHeight = 180
	// filmFloats is how wide a video is at least for the slider of its
	// volume to be in its bar.
	filmFloats = 400
)

var (
	filmShade = color.NRGBA{A: 0xeb}
	filmGroup = color.NRGBA{0x58, 0x65, 0xf2, 0x29}
	filmEdge  = color.NRGBA{0x58, 0x65, 0xf2, 0x52}
	filmEnd   = rgb(0x7487f8)
	// filmTool is a button on a video.
	filmTool = buttonLook("film-tool", func(*theme.Theme) ui.ButtonStyle {
		return ui.ButtonStyle{Hover: filmGroup, Label: color.White, HoverLabel: color.White}
	})
)

// attachedFilm is a video that was sent as a file, in the place of a message
// that is w by h, alone or in a mosaic.
func attachedFilm(m *Model, msg backend.Message, a backend.Attachment, w, h float64, inMosaic bool) ggui.Widget {
	f := m.filmOf(msg.ID, a.Name, a.URL, a.Picture, a.Length)
	look := filmLook{filmSize: filmSmall, w: w, h: h, radius: 8, fits: true, skips: true, speed: true}
	if inMosaic {
		look.radius, look.fits, look.skips, look.shy = 3, false, false, true
	} else {
		look.w, look.h = max(w, filmMinWidth), max(h, filmMinHeight)
		if a.Picture.Height > a.Picture.Width {
			look.shy, look.floats, look.speed = true, true, false
		}
	}
	items := mediaOf(msg)
	for i, it := range items {
		if it.link == a.URL {
			look.larger = func(u ggui.UI) {
				f.pause(u)
				items := slices.Clone(items)
				items[i].from = u.Peek(f.at)
				m.showMedia(u, msg, items, i)
			}
		}
	}
	return filmView(f, look)
}

// linkedFilm is a video that a link leads to, w by h.
func linkedFilm(m *Model, msg backend.Message, e backend.Embed, w, h float64) ggui.Widget {
	f := m.filmOf(msg.ID, "", e.VideoURL, e.Image, 0)
	return filmView(f, filmLook{w: w, h: h, radius: 4, linked: true})
}

// filmView is a video: its poster with the button that plays it, and then
// the player.
func filmView(f *film, look filmLook) ggui.Widget {
	return ggui.Component(func(b ggui.Build) ggui.Widget {
		f.shows(b)
		size := ggui.State(ggui.Sz(look.w, look.h))
		face := filmFace(f, look, size)
		shaped := widget.Box(widget.AspectRatio(look.w/look.h, widget.Measured(face, size))).MaxWidth(look.w).Radius(look.radius).Clip()
		return filmInput(f, shaped)
	})
}

// filmLarger is a video in the viewer, which plays at once.
func filmLarger(f *film, w, h float64) ggui.Widget {
	return ggui.Component(func(b ggui.Build) ggui.Widget {
		f.shows(b)
		b.Port().Post(func(u ggui.UI) {
			if !u.Peek(f.begun) {
				f.play(u)
			}
		})
		look := filmLook{filmSize: filmLarge, w: w, h: h, fits: true, speed: true}
		size := ggui.State(ggui.Sz(w, h))
		return filmInput(f, widget.Box(widget.Measured(filmFace(f, look, size), size)).Size(w, h).Radius(8).Clip())
	})
}

// filmFull is a video that has the whole screen.
func filmFull(f *film) ggui.Widget {
	return ggui.Component(func(b ggui.Build) ggui.Widget {
		f.shows(b)
		look := filmLook{filmSize: filmWhole, fits: true, skips: true, speed: true, whole: true}
		size := ggui.State(ggui.Sz(1280, 720))
		return filmInput(f, widget.Box(widget.Measured(filmFace(f, look, size), size)).Fill(color.Black))
	})
}

// filmInput follows the pointer and the keys on a video.
func filmInput(f *film, face ggui.Widget) ggui.Widget {
	return widget.Within(face).
		OnHover(func(now bool) {
			ggui.RunAction(func(u ggui.UI) {
				u.Set(f.over, now)
				f.stir(u)
			})
		}).
		OnFocus(func(now bool) { ggui.RunAction(ggui.SetTo(f.near, now)) }).
		OnKey(func(ev ggui.KeyEvent) bool { return f.key(ev) })
}

// filmFace is what is drawn of a video in its place, of which size follows
// the size.
func filmFace(f *film, look filmLook, size ggui.Readable[ggui.Size]) ggui.Widget {
	fit := ggui.FitCover
	if look.fits {
		fit = ggui.FitContain
	}
	under := widget.Stack(widget.EmptyBox()).Expand()
	if !look.whole {
		under = under.Over(posterOf(f.poster, f.name, look.w, look.h, fit))
	}
	moving := ggui.View(ggui.Derived(func(r ggui.Read) *videoview.Video {
		if p := r.Get(f.player); p != nil && r.Get(f.seen) {
			return p.Picture
		}
		return nil
	}), func(v *videoview.Video) ggui.Widget {
		if v == nil {
			return ggui.Empty()
		}
		// It is whole, on black, also where its poster was cut.
		return widget.Box(ggui.Custom(func(m *ggui.Mount) *filmRoom {
			return &filmRoom{f: f, child: m.Slot(v.View(videoview.Options{Fit: ggui.FitContain, Alt: cmp(f.name, "Video")}))}
		})).Fill(color.Black)
	})
	press := widget.Pointer(widget.EmptyBox()).OnTap(f.toggle).OnMove(func(ggui.PointerEvent) { ggui.RunAction(f.stir) })
	begun := ggui.View(f.begun, func(on bool) ggui.Widget {
		if !on {
			return filmStart(f)
		}
		bar := filmBar
		if look.linked {
			bar = linkedBar
		}
		return widget.Stack(press).Expand().
			Over(widget.Align(filmWaits(f)).Top().Left(), ggui.EdgeInsets{Top: 8, Left: 8}).
			Over(widget.Center(filmPop(f))).
			Over(bar(f, look, size))
	})
	return widget.Box(under.Over(moving).Over(begun)).Fill(color.Black)
}

// filmRoom tells the player how large its pictures are drawn.
type filmRoom struct {
	f     *film
	child ggui.ChildSlot
}

// Layout implements ggui.CustomNode.
func (n *filmRoom) Layout(lc *ggui.Layout, c ggui.Constraints) ggui.Size {
	room := c.Max()
	lc.Measure(n.child, ggui.Tight(room))
	lc.Place(n.child, ggui.Point{})
	return room
}

// Paint implements ggui.CustomNode.
func (n *filmRoom) Paint(pc *ggui.Paint) {
	if c, r := pc.Canvas(), pc.Rect(); n.f.last != nil && c != nil {
		n.f.last.Fit(int(math.Ceil(r.Size.W*c.Scale())), int(math.Ceil(r.Size.H*c.Scale())))
	}
	pc.Child(n.child)
}

// posterOf is the first picture of a video, in a place w by h.
func posterOf(p backend.Picture, name string, w, h float64, fit ggui.ImageFit) ggui.Widget {
	url := p.URL
	if p.Width > 0 && p.Height > 0 {
		scale := min(1, max(w*2/float64(p.Width), h*2/float64(p.Height)))
		url = backend.Resized(url, int(float64(p.Width)*scale), int(float64(p.Height)*scale))
	}
	return widget.AsyncImage(url).Loader(loadImage).Fit(fit).Alt(name).
		Placeholder(widget.EmptyBox().Fill(theme.Muted)).Fallback(widget.EmptyBox().Fill(color.Black))
}

// filmStart is the button on a video that was not played yet: all of it
// plays.
func filmStart(f *film) ggui.Widget {
	return ggui.Component(func(ggui.Build) ggui.Widget {
		over := ggui.State(false)
		shade := ggui.TweenOf(ggui.Map(over, func(is bool) float64 {
			if is {
				return .8
			}
			return .6
		}), 250*time.Millisecond)
		// The mark is as thin as the disc it is on.
		disc := widget.Opacity(widget.Stack(widget.EmptyBox().Size(48, 48).Radius(24).Fill(color.Black)).
			Over(widget.Center(widget.Padding(glyph("play", 24).Color(color.White), 0, 0, 0, 2))), .6).BindOpacity(shade)
		all := ui.ButtonWith(widget.Stack(widget.EmptyBox()).Expand().Over(widget.Center(disc)), f.toggle).
			Variant(bareRow).Pad(0).Name("Play " + cmp(f.name, "video"))
		return widget.Within(all).OnHover(func(on bool) { ggui.RunAction(ggui.SetTo(over, on)) })
	})
}

// filmPop is the mark that comes up and goes when a video is played or held.
func filmPop(f *film) ggui.Widget {
	return ggui.View(f.pop, func(n int) ggui.Widget {
		if n == 0 {
			return ggui.Empty()
		}
		return ggui.Component(func(b ggui.Build) ggui.Widget {
			to := ggui.State(0.0)
			at := ggui.TweenOf(to, time.Second).Easing(ggui.EaseOut)
			b.Port().Post(ggui.SetTo(to, 1))
			disc := widget.Box(widget.Center(glyph(f.mark, 24).Color(color.White))).Size(48, 48).Radius(24).Fill(color.NRGBA{A: 0x99})
			return onlyDrawn{widget.Box(widget.Opacity(widget.Transform(disc).BindScale(ggui.Map(at, func(v float64) float64 {
				return 1 + .5*max(v-.1, 0)/.9
			})), 0).BindOpacity(ggui.Map(at, func(v float64) float64 {
				if v < .1 {
					return v / .1
				}
				return max(1-(v-.1)/.9, 0)
			})))}
		})
	})
}

// filmWaits says that the video waits for more of its file.
func filmWaits(f *film) ggui.Widget {
	return ggui.If(f.waiting, func() ggui.Widget { return onlyDrawn{widget.Box(ui.Spinner().Size(24).Name("Loading the video"))} })
}

// filmShown is whether the bar of a video is up.
func filmShown(f *film) ggui.Readable[bool] {
	return ggui.Derived(func(r ggui.Read) bool {
		if r.Get(f.ended) || r.Get(f.open) {
			return true
		}
		return (r.Get(f.over) || r.Get(f.near)) && !(r.Get(f.idle) && r.Get(f.on))
	})
}

// ease is a share that goes to 1 while what it follows holds, and back.
func ease(on ggui.Readable[bool], d time.Duration) *ggui.TweenValue[float64] {
	return ggui.TweenOf(ggui.Map(on, func(is bool) float64 {
		if is {
			return 1
		}
		return 0
	}), d).Easing(ggui.EaseOut)
}

// filmBar is the bar of a video: the line of its time over its buttons, over
// a shade at the foot of the picture.
func filmBar(f *film, look filmLook, size ggui.Readable[ggui.Size]) ggui.Widget {
	up := filmShown(f)
	share := ease(up, 150*time.Millisecond)
	shade := ggui.Custom(func(*ggui.Mount) *filmShadeNode { return &filmShadeNode{look.scrim} })
	// The whole time takes room that seven buttons leave only from here on.
	full := float64(filmMinWidth)
	if look.skips && look.speed && look.larger != nil {
		full += 30
	}
	wide := ggui.Map(size, func(s ggui.Size) [3]bool {
		return [3]bool{s.W < filmMinWidth, s.W < filmFloats && !look.whole, s.W < full}
	})
	buttons := ggui.View(wide, func(narrow [3]bool) ggui.Widget { return filmButtons(f, look, narrow[0], narrow[1], narrow[2]) })
	row := widget.Align(widget.Padding(
		widget.Box(widget.Transform(buttons).BindOffset(ggui.Map(share, func(v float64) ggui.Point { return ggui.Pt(0, 8*(1-v)) }))).Height(look.button),
		0, look.side, look.foot-look.button/2, look.side)).Bottom()
	// The line can be pressed a little over and under it.
	const reach = 6
	line := widget.Align(widget.Padding(widget.Box(filmLine(f, look)).Height(look.thick+2*reach),
		0, look.side, look.line-look.thick-reach, look.side)).Bottom()
	all := widget.Opacity(widget.Stack(shade).Expand().Over(row).Over(line), 0).BindOpacity(share)
	return ggui.If(ggui.Derived(func(r ggui.Read) bool { return r.Get(up) || r.Get(share) > 0 }), func() ggui.Widget { return all })
}

// filmShadeNode darkens the foot of a picture for what lies on it.
type filmShadeNode struct{ tall float64 }

// Layout implements ggui.CustomNode.
func (n *filmShadeNode) Layout(_ *ggui.Layout, c ggui.Constraints) ggui.Size { return c.Max() }

// Paint implements ggui.CustomNode.
func (n *filmShadeNode) Paint(pc *ggui.Paint) {
	r := pc.Rect()
	tall := min(n.tall, r.Size.H)
	r.Origin.Y += r.Size.H - tall
	r.Size.H = tall
	pc.Canvas().FillGradientRect(r, ggui.LinearGradient(math.Pi/2,
		ggui.GradientStop{Offset: 0, Color: color.NRGBA{}},
		ggui.GradientStop{Offset: .45, Color: color.NRGBA{A: 0xad}},
		ggui.GradientStop{Offset: 1, Color: filmShade}))
}

// filmLine is the line of a video's time, which goes to another.
func filmLine(f *film, look filmLook) ggui.Widget {
	at, held := ggui.State(-1.0), ggui.State(false)
	s := &slideOf{width: endless, height: endless, inset: 0}
	s.down = func(u ggui.UI) {
		u.Set(held, true)
		f.hold(u)
	}
	s.up = func(u ggui.UI) {
		u.Set(held, false)
		f.release(u)
	}
	s.to = func(u ggui.UI, share float64) {
		u.Set(at, share)
		f.move(u, share)
	}
	grown := ease(ggui.Map(at, func(v float64) bool { return v >= 0 }), 100*time.Millisecond)
	s.draw = func(pc *ggui.Paint, r ggui.Rect) {
		c, over, big := pc.Canvas(), pc.Get(grown), pc.Get(held)
		thick := look.thick
		if thick < 4 {
			thick += (4 - thick) * over
		}
		line := func(share float64, paint func(ggui.Rect)) {
			if share > 0 {
				paint(ggui.Rct(ggui.Pt(r.Origin.X, r.Center().Y-thick/2), ggui.Sz(r.Size.W*min(share, 1), thick)))
			}
		}
		flat := func(r ggui.Rect) { c.FillRoundRect(r, thick/2, filmGroup) }
		done, length := 0.0, pc.Get(f.length)
		if length > 0 {
			done = min(float64(pc.Get(f.at))/float64(length), 1)
		}
		line(1, flat)
		line(max(pc.Get(f.loaded), done), flat)
		line(done, func(r ggui.Rect) {
			c.FillGradientRoundRect(r, thick/2, ggui.LinearGradient(0, ggui.Stops(blurple, filmEnd)...))
		})
		radius := look.head / 2 * (1 + .15*over)
		if big {
			radius = look.head / 2 * 1.3
		}
		middle := ggui.Pt(r.Origin.X+min(max(r.Size.W*done, radius), r.Size.W-radius), r.Center().Y)
		c.FillCircle(middle, radius+2, blurple)
		c.FillCircle(middle, radius, color.White)
	}
	line := s.view().
		OnMove(func(ev ggui.PointerEvent) {
			ggui.RunAction(func(u ggui.UI) {
				u.Set(at, s.share(ev.Pos))
				f.stir(u)
			})
		}).
		OnExit(func() { ggui.RunAction(ggui.SetTo(at, -1)) })
	tip := ggui.View(ggui.Derived(func(r ggui.Read) string {
		if length, share := r.Get(f.length), r.Get(at); share >= 0 && length > 0 {
			return callTime(time.Duration(share * float64(length)))
		}
		return ""
	}), func(text string) ggui.Widget {
		if text == "" {
			return ggui.Empty()
		}
		return widget.Box(widget.Text(text).Size(12).LineHeight(16.0/12).Color(color.White).NoWrap()).Pad(4, 8).Radius(8).
			Fill(filmShade).Border(1, filmEdge).Shadow(ggui.ShadowStyle{Offset: ggui.Pt(0, 12), Blur: 24, Color: color.NRGBA{A: 0x3d}})
	})
	return widget.Semantics(widget.Stack(line).Over(afloat(tip, func(lc *ggui.Layout, room, size ggui.Size) ggui.Point {
		x := room.W*max(lc.Get(at), 0) - size.W/2
		return ggui.Pt(min(max(x, 0), max(room.W-size.W, 0)), -size.H-8)
	}), ggui.EdgeInsets{}), ggui.RoleSlider, "Place in "+cmp(f.name, "the video"))
}

// filmClock tells the time of a video. A press on it has it tell the time
// that is left.
func filmClock(f *film, look filmLook, short bool) ggui.Widget {
	word := func(src ggui.Source[string], ink color.Color) ggui.Widget {
		return widget.TextOf(src).Size(look.text).LineHeight(16.0 / 12).Color(ink).NoWrap()
	}
	now := ggui.Derived(func(r ggui.Read) string {
		at, length := r.Get(f.at), r.Get(f.length)
		if r.Get(f.left) {
			return "-" + callTime(max(length-at, 0))
		}
		return callTime(at)
	})
	parts := []ggui.Widget{word(now, color.White)}
	if !short {
		parts = append(parts, word(ggui.State("/"), color.NRGBA{0xff, 0xff, 0xff, 0x99}),
			word(ggui.Map(f.length, func(d time.Duration) string { return callTime(d) }), color.White))
	}
	return ui.ButtonWith(widget.Padding(widget.Row(parts...).Gap(4), 0, 4), func(u ggui.UI) { u.Set(f.left, !u.Peek(f.left)) }).
		Variant(bareRow).Pad(0).Name("Time")
}

// filmButtons is the row of the buttons of a video. In a narrow one some are
// left out, and the slider of the volume is over its button.
func filmButtons(f *film, look filmLook, narrow, floats, short bool) ggui.Widget {
	floats = floats || look.floats
	tool := func(icon ggui.Widget, name, key string, do ggui.Action) ggui.Widget {
		b := ui.ButtonWith(widget.Box(widget.Center(icon)).Size(look.button, look.button), func(u ggui.UI) {
			f.stir(u)
			do(u)
		}).Variant(filmTool).Pad(0).Radius(8).Name(name)
		t := ui.Tooltip(b, name).Delay(1500 * time.Millisecond)
		if key != "" {
			t.Shortcut(key)
		}
		return t
	}
	icon := func(w ggui.Widget) ggui.Widget { return w }
	play := ggui.View(ggui.Derived(func(r ggui.Read) [2]bool { return [2]bool{r.Get(f.on), r.Get(f.ended)} }), func(now [2]bool) ggui.Widget {
		switch {
		case now[0]:
			return tool(glyph("pause", look.icon).Color(color.White), "Pause", "K", f.toggle)
		case now[1]:
			return tool(lucide.RotateCcw.Icon().Size(look.icon).Color(color.White), "Play again", "K", f.toggle)
		}
		return tool(glyph("play", look.icon).Color(color.White), "Play", "K", f.toggle)
	})
	left := []ggui.Widget{play}
	if look.skips && !narrow {
		ten := func(turn ggui.Widget) ggui.Widget {
			return widget.Stack(turn).Over(widget.Center(widget.Text("10").Size(look.icon * .36).LineHeight(1).Weight(ggui.WeightBold).Color(color.White).NoWrap()))
		}
		left = append(left,
			tool(ten(lucide.RotateCcw.Icon().Size(look.icon).Color(color.White)), "Rewind 10 seconds", "J", f.skip(-filmStep)),
			tool(ten(lucide.RotateCw.Icon().Size(look.icon).Color(color.White)), "Skip ahead 10 seconds", "L", f.skip(filmStep)))
	}
	left = append(left, icon(filmVolume(f, look, floats, tool)), filmClock(f, look, short))
	var right []ggui.Widget
	if look.speed && !narrow {
		right = append(right, filmSpeed(f, look))
	}
	if look.larger != nil && !narrow {
		right = append(right, tool(lucide.Maximize2.Icon().Size(look.icon-2).Color(color.White), "Open in media viewer", "", look.larger))
	}
	right = append(right, ggui.View(f.isFull, func(on bool) ggui.Widget {
		mark, name := lucide.Maximize.Icon(), "Toggle full screen"
		if on {
			mark = lucide.Minimize.Icon()
		}
		return tool(mark.Size(look.icon).Color(color.White), name, "F", func(u ggui.UI) { f.fill(u, !on) })
	}))
	return widget.Row(
		widget.Expanded(widget.Align(widget.Row(left...).Gap(look.gap).Align(widget.AlignCenter)).Left()),
		widget.Row(right...).Gap(look.gap).Align(widget.AlignCenter),
	).Align(widget.AlignCenter)
}

// filmVolume silences a video, with the slider for how loud it is beside the
// button or over it.
func filmVolume(f *film, look filmLook, floats bool, tool func(ggui.Widget, string, string, ggui.Action) ggui.Widget) ggui.Widget {
	level := f.m.mediaLevel()
	over, near, held := ggui.State(false), ggui.State(false), ggui.State(false)
	type loud struct {
		mark, name string
	}
	button := ggui.View(ggui.Derived(func(r ggui.Read) loud {
		switch v := r.Get(level); {
		case r.Get(f.muted) || v <= 0:
			return loud{"sound-off", "Unmute"}
		case v < .5:
			return loud{"sound-low", "Mute"}
		}
		return loud{"sound", "Mute"}
	}), func(now loud) ggui.Widget {
		return tool(glyph(now.mark, look.icon).Color(color.White), now.name, "M", f.hush)
	})
	width := look.volume
	if floats {
		width = 120
	}
	const head = 16
	s := &slideOf{width: width, height: 24, inset: 0, down: ggui.SetTo(held, true), up: ggui.SetTo(held, false)}
	s.to = func(u ggui.UI, v float64) {
		u.Set(f.muted, false)
		u.Set(level, v)
		f.sound(u)
		f.stir(u)
	}
	s.draw = func(pc *ggui.Paint, r ggui.Rect) {
		c, v := pc.Canvas(), pc.Get(level)
		if pc.Get(f.muted) {
			v = 0
		}
		line := func(w, thick float64, ink color.Color) {
			c.FillRoundRect(ggui.Rct(ggui.Pt(r.Origin.X, r.Center().Y-thick/2), ggui.Sz(w, thick)), thick/2, ink)
		}
		x := head/2 + (r.Size.W-head)*v
		line(r.Size.W, 4, color.NRGBA{0x58, 0x65, 0xf2, 0x3d})
		line(x, 6, blurple)
		c.FillCircle(ggui.Pt(r.Origin.X+x, r.Center().Y), head/2+2, filmEdge)
		c.FillCircle(ggui.Pt(r.Origin.X+x, r.Center().Y), head/2, color.White)
	}
	slider := func() ggui.Widget {
		return widget.Semantics(widget.Box(s.view()).Size(width, 24), ggui.RoleSlider, "Volume")
	}
	hovered := func(w ggui.Widget) ggui.Widget {
		return widget.Within(w).OnHover(func(now bool) { ggui.RunAction(ggui.SetTo(over, now)) })
	}
	out := ggui.Derived(func(r ggui.Read) bool { return r.Get(over) || r.Get(near) || r.Get(held) })
	switch {
	case floats:
		card := ggui.If(out, func() ggui.Widget {
			// What is between the two keeps it up as well.
			return widget.Within(widget.Padding(widget.Box(slider()).Pad(12).Radius(12).Fill(filmShade).Border(1, filmEdge), 0, 0, 8, 0)).
				OnHover(func(now bool) { ggui.RunAction(ggui.SetTo(near, now)) })
		})
		return hovered(widget.Stack(button).Over(afloat(card, func(_ *ggui.Layout, room, size ggui.Size) ggui.Point {
			return ggui.Pt((room.W-size.W)/2, -size.H)
		}), ggui.EdgeInsets{}))
	case look.shy:
		return hovered(widget.Row(button, ggui.If(out, func() ggui.Widget { return widget.Padding(slider(), 0, 8) })).Align(widget.AlignCenter))
	}
	return widget.Padding(widget.Row(button, widget.Padding(slider(), 0, 8)).Align(widget.AlignCenter), 0, 2, 0, 0)
}

// filmRates are how fast a video can be played.
var filmRates = []float64{.5, .75, 1, 1.25, 1.5, 1.75, 2}

func rateName(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) + "x" }

// filmSpeed is the button for how fast a video plays, which is on it when it
// is not as fast as it is.
func filmSpeed(f *film, look filmLook) ggui.Widget {
	return ggui.View(f.rate, func(rate float64) ggui.Widget {
		var face ggui.Widget = lucide.Gauge.Icon().Size(look.icon).Color(color.White)
		wide := look.button
		if rate != 1 {
			wide = 32
			face = widget.Box(widget.Center(widget.Text(rateName(rate)).Size(10).LineHeight(1.2).Weight(ggui.WeightSemibold).Color(color.White).NoWrap())).
				Size(32, 14).Radius(4).Fill(blurple)
		}
		pop := ui.PopoverWith(widget.Box(widget.Center(face)).Size(wide, look.button), ggui.If(f.open, func() ggui.Widget { return filmRateCard(f) })).
			BindOpen(f.open).Name("Playback speed").Side(widget.PopupTop).Align(widget.PopupEnd).Width(292).Pad(16, 16, 12, 16)
		pop.Trigger().Variant(filmTool).Pad(0).Radius(8)
		return ui.Tooltip(pop, "Playback speed").Delay(1500 * time.Millisecond)
	})
}

// filmRateCard chooses how fast a video plays.
func filmRateCard(f *film) ggui.Widget {
	n := len(filmRates) - 1
	s := &slideOf{width: 260, height: 24, inset: 16}
	s.to = func(u ggui.UI, share float64) { f.pace(filmRates[int(math.Round(share*float64(n)))])(u) }
	s.draw = func(pc *ggui.Paint, r ggui.Rect) {
		c, way := pc.Canvas(), r.Size.W-2*s.inset
		x := func(i int) float64 { return r.Origin.X + s.inset + way*float64(i)/float64(n) }
		at := 0
		for i, v := range filmRates {
			if pc.Get(f.rate) == v {
				at = i
			}
			c.FillRoundRect(ggui.Rct(ggui.Pt(x(i)-1, r.Origin.Y), ggui.Sz(2, 24)), 1, filmEdge)
		}
		c.FillRoundRect(ggui.Rct(ggui.Pt(r.Origin.X+s.inset, r.Center().Y-2), ggui.Sz(way, 4)), 2, filmEdge)
		c.FillRoundRect(ggui.Rct(ggui.Pt(r.Origin.X+s.inset, r.Center().Y-2), ggui.Sz(x(at)-x(0), 4)), 2, blurple)
		c.FillCircle(ggui.Pt(x(at), r.Center().Y), 8, color.White)
	}
	marks := make([]ggui.Widget, len(filmRates))
	for i, v := range filmRates {
		ink := ggui.Map(f.rate, func(now float64) color.Color {
			if now == v {
				return strongColor
			}
			return subtleColor
		})
		marks[i] = widget.Expanded(widget.Center(widget.Text(rateName(v)).Size(12).LineHeight(16.0 / 12).Weight(ggui.WeightMedium).BindColor(ink).NoWrap()))
	}
	return widget.Column(
		widget.Center(widget.Text("Playback speed").Size(16).LineHeight(1.25).Weight(ggui.WeightSemibold).Color(strongColor).NoWrap()),
		widget.Row(marks...),
		widget.Semantics(s.view(), ggui.RoleSlider, "Playback speed"),
	).Gap(8).Stretch()
}

// linkedBar is the bar of a video that a link leads to, the one Discord had
// for all.
func linkedBar(f *film, _ filmLook, _ ggui.Readable[ggui.Size]) ggui.Widget {
	up := ggui.Derived(func(r ggui.Read) bool { return !r.Get(f.on) || filmShownNow(f, r) })
	return ggui.If(up, func() ggui.Widget {
		t := track{f.m, cmp(f.name, "the video"), f.at, f.length, f.muted, ggui.Map(f.loaded, func(v float64) bool { return v >= 1 }), f.hold, f.release, f.sound, f.move}
		button := func(icon ggui.Widget, name string, do ggui.Action) ggui.Widget {
			return ui.ButtonWith(widget.Box(widget.Center(icon)).Size(32, 32), do).Variant(bareRow).Pad(0).Name(name)
		}
		play := ggui.View(ggui.Derived(func(r ggui.Read) [2]bool { return [2]bool{r.Get(f.on), r.Get(f.ended)} }), func(now [2]bool) ggui.Widget {
			switch {
			case now[0]:
				return button(glyph("pause", 24).Color(barInk), "Pause", f.toggle)
			case now[1]:
				return button(lucide.RotateCcw.Icon().Size(20).Color(barInk), "Play again", f.toggle)
			}
			return button(glyph("play", 24).Color(barInk), "Play", f.toggle)
		})
		bar := widget.Box(widget.Row(
			play,
			widget.Padding(barClock(t), 0, 4, 0, 8),
			widget.Expanded(widget.Padding(seekBar(t), 0, 3)),
			volumeView(t, 32, 24, steady(barInk)),
			button(lucide.Maximize.Icon().Size(20).Color(barInk), "Full screen", func(u ggui.UI) { f.fill(u, !u.Peek(f.isFull)) }),
		).Align(widget.AlignCenter)).Height(32).Fill(color.NRGBA{A: 0x99})
		return widget.Align(bar).Bottom()
	})
}

func filmShownNow(f *film, r ggui.Read) bool {
	return (r.Get(f.over) || r.Get(f.near)) && !r.Get(f.idle)
}

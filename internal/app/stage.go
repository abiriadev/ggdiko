package app

import (
	"context"
	"fmt"
	"image/color"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ggstaxx/ggvd/videoview"
	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// The page of a voice channel is black, whatever the theme, as Discord's
// is.
var (
	stageGroup = color.RGBA{0x0a, 0x0a, 0x0c, 0xff}
	stageEdge  = color.NRGBA{0x97, 0x97, 0x9f, 0x29}
	stageInk   = color.RGBA{0xdc, 0xdc, 0xdf, 0xff}
	stageQuiet = color.RGBA{0x96, 0x97, 0x9e, 0xff}
	stageFaint = color.RGBA{0x7a, 0x7b, 0x83, 0xff}
	stageRed   = color.RGBA{0xda, 0x3e, 0x44, 0xff}
	// stageVeil is the ground of what is written over a tile, and
	// screenFill that of a screen with no picture.
	stageVeil  = color.NRGBA{A: 0x8f}
	screenFill = color.RGBA{0x1e, 0x1f, 0x22, 0xff}

	inviteGradient = ggui.LinearGradient(math.Pi/2, ggui.Stops(color.RGBA{0x2a, 0x12, 0x3a, 0xff}, color.RGBA{0x10, 0x10, 0x14, 0xff})...)

	// stageTool is a button of the bar, stageBare one with no ground, and
	// stageStopped the microphone while it is off.
	stageTool = ui.NewVariant("stage-tool", func(*theme.Theme) ui.ButtonStyle {
		return ui.ButtonStyle{Hover: color.NRGBA{0xff, 0xff, 0xff, 0x1a}, Label: color.White, HoverLabel: color.White}
	})
	stageBare = ui.NewVariant("stage-bare", func(*theme.Theme) ui.ButtonStyle {
		return ui.ButtonStyle{Label: stageQuiet, HoverLabel: stageInk}
	})
	stageStopped = ui.NewVariant("stage-stopped", func(*theme.Theme) ui.ButtonStyle {
		return ui.ButtonStyle{Fill: color.NRGBA{0xd6, 0x29, 0x3a, 0x1f}, Hover: color.NRGBA{0xd6, 0x29, 0x3a, 0x33}, Label: stageRed, HoverLabel: stageRed}
	})
	// stageSharing is the button that shares while a screen is shared.
	stageSharing = ui.NewVariant("stage-sharing", func(*theme.Theme) ui.ButtonStyle {
		return ui.ButtonStyle{Fill: color.RGBA{0x0e, 0x24, 0x17, 0xff}, Hover: color.RGBA{0x14, 0x33, 0x20, 0xff}, Label: statusOnline, HoverLabel: statusOnline}
	})
	// stageLeave is the way out of a call.
	stageLeave = ui.NewVariant("stage-leave", func(*theme.Theme) ui.ButtonStyle {
		return ui.ButtonStyle{Fill: badgeFill, Hover: color.RGBA{0xa9, 0x23, 0x2e, 0xff}, Label: color.White, HoverLabel: color.White}
	})
	// stageAnswer takes a call that rings, or goes into one.
	stageAnswer = ui.NewVariant("stage-answer", func(*theme.Theme) ui.ButtonStyle {
		return ui.ButtonStyle{Fill: statusOnline, Hover: color.RGBA{0x33, 0x85, 0x50, 0xff}, Label: color.White, HoverLabel: color.White}
	})
	// overTile is a button over a tile.
	overTile = ui.NewVariant("tile-button", func(*theme.Theme) ui.ButtonStyle {
		return ui.ButtonStyle{Fill: stageVeil, Hover: color.NRGBA{A: 0xb8}, Label: color.White, HoverLabel: color.White, Border: stageEdge}
	})
	// rowPill hides the row of those in the call, or shows it.
	rowPill = ui.NewVariant("row-pill", func(*theme.Theme) ui.ButtonStyle {
		return ui.ButtonStyle{Fill: color.RGBA{0x2c, 0x2d, 0x32, 0xff}, Hover: color.RGBA{0x3a, 0x3b, 0x42, 0xff}, Label: color.White, HoverLabel: color.White}
	})
	stageJoin = ui.NewVariant("stage-join", func(*theme.Theme) ui.ButtonStyle {
		return ui.ButtonStyle{Fill: color.White, Hover: color.RGBA{0xe6, 0xe6, 0xea, 0xff}, Label: color.Black, HoverLabel: color.Black}
	})
	stageSmall = ui.NewVariant("stage-small", func(*theme.Theme) ui.ButtonSize { return square(32, 8) })
	stageLarge = ui.NewVariant("stage-large", func(*theme.Theme) ui.ButtonSize { return square(40, 8) })
	stageArrow = ui.NewVariant("stage-arrow", func(*theme.Theme) ui.ButtonSize {
		return ui.ButtonSize{Height: 40, Pad: ggui.Insets(0, 2), Radius: 8}
	})
	stageIcon = ui.NewVariant("stage-icon", func(*theme.Theme) ui.ButtonSize { return square(24, 4) })
)

// stageIdle is how long the pointer rests before the controls of a call go
// out of the way, and stageFade how long they take.
const (
	stageIdle = 2 * time.Second
	stageFade = 200 * time.Millisecond
)

// wakeful says whether the controls of a call show: while the pointer
// moves over it, or is on one of them.
type wakeful struct {
	on    *ggui.StateValue[bool]
	port  ggui.Port
	last  time.Time
	armed bool
	held  bool
}

func (w *wakeful) poke() {
	w.last = time.Now()
	if w.armed {
		return
	}
	w.armed = true
	ggui.RunAction(ggui.SetTo(w.on, true))
	w.arm(stageIdle)
}

func (w *wakeful) arm(d time.Duration) {
	time.AfterFunc(d, func() {
		w.port.Post(func(u ggui.UI) {
			if left := stageIdle - time.Since(w.last); left > 0 || w.held {
				w.arm(max(left, 100*time.Millisecond))
				return
			}
			w.armed = false
			u.Set(w.on, false)
		})
	})
}

// hold keeps the controls while the pointer is on them.
func (w *wakeful) hold(over bool) {
	w.held = over
	w.poke()
}

// planned is what the call of the shown channel shows now.
func (m *Model) planned() *ggui.DerivedValue[stagePlan] {
	return ggui.Derived(func(r ggui.Read) stagePlan {
		r.Get(m.Voices)
		call, channel := r.Get(m.Call), r.Get(m.Channel)
		s := stageNow{
			focus: r.Get(m.StageFocus), rowShown: r.Get(m.StageRow), everyone: r.Get(m.ShowSilent),
			asked: r.Get(m.watchAsked), alone: r.Get(m.Current).CanInvite,
			spoke: m.spoke, at: time.Now(), me: m.self,
		}
		if m.session == nil || call.State == backend.CallNone || call.Channel != channel {
			return stagePlan{}
		}
		s.talkers = m.session.Talkers(channel)
		s.watched = func(id backend.ID) bool { return m.session.Screen(id) != nil }
		s.ratio = m.screenRatio
		return planStage(s)
	}).WithEqual(stagePlan.equal)
}

// screenRatio is the shape of a screen that shows, or 0 where it is not
// known yet.
func (m *Model) screenRatio(user backend.ID) float64 {
	if m.session == nil {
		return 0
	}
	if v := m.session.Screen(user); v != nil {
		if w, h := v.Size(); h > 0 {
			return float64(w) / float64(h)
		}
	}
	if i := m.session.ScreenInfo(user); i.Height > 0 {
		return float64(i.Width) / float64(i.Height)
	}
	return 0
}

// focusTile makes a tile large, or with the one that is large shares the
// page among all again.
func (m *Model) focusTile(u ggui.UI, t tileOf) {
	t.strip = false
	if u.Peek(m.StageFocus) == t {
		t = tileOf{}
	}
	u.Set(m.StageFocus, t)
}

// voiceStage is the talk of a channel: from outside who is in it and the
// way in, and inside those in it and the screens they share. whole is
// whether it is a page of its own, with a header.
func voiceStage(m *Model, whole bool) ggui.Widget {
	in := ggui.Derived(func(r ggui.Read) bool {
		c := r.Get(m.Call)
		return c.State != backend.CallNone && c.Channel == r.Get(m.Channel)
	})
	return ggui.View(in, func(in bool) ggui.Widget {
		if !in {
			return outsideStage(m, whole)
		}
		return callStage(m, whole)
	})
}

// callStage is the call the account is in.
func callStage(m *Model, whole bool) ggui.Widget {
	return ggui.Component(func(b ggui.Build) ggui.Widget {
		wake := &wakeful{on: ggui.State(true), port: b.Port()}
		plan := m.planned()
		shown := ggui.TweenOf(ggui.Map(wake.on, func(on bool) float64 {
			if on {
				return 1
			}
			return 0
		}), stageFade)
		crowded := ggui.Map(plan, stagePlan.crowded)
		// The tiles are made in as many places as there may be need of.
		places := ggui.Map(plan, func(p stagePlan) int {
			n := 16
			for n < len(p.tiles)+len(p.row) {
				n *= 2
			}
			return n
		})
		tiles := ggui.View(places, func(n int) ggui.Widget {
			return ggui.If(crowded, func() ggui.Widget {
				return widget.Scroll(tileRoom(m, plan, wake, n))
			}).Else(func() ggui.Widget { return tileRoom(m, plan, wake, n) })
		})
		shade := func(angle float64) ggui.Widget {
			stops := []ggui.GradientStop{}
			for _, s := range [][2]float64{{0, 1}, {.19, .737}, {.34, .541}, {.47, .382}, {.565, .278}, {.65, .194}, {.73, .126}, {.802, .075}, {.861, .042}, {.91, .021}, {.952, .008}, {1, 0}} {
				stops = append(stops, ggui.GradientStop{Offset: s[0], Color: color.NRGBA{A: uint8(s[1] * 255)}})
			}
			return widget.EmptyBox().Height(160).Gradient(ggui.LinearGradient(angle, stops...))
		}
		slid := func(w ggui.Widget, by float64) ggui.Widget {
			return widget.Transform(w).BindOffset(ggui.Map(shown, func(v float64) ggui.Point { return ggui.Pt(0, by*(1-v)) }))
		}
		held := func(w ggui.Widget) ggui.Widget { return widget.Within(w).OnHover(wake.hold) }
		stack := widget.Stack(widget.Pointer(widget.Box(widget.EmptyBox()).Fill(color.Black)).OnMove(func(ggui.PointerEvent) { wake.poke() })).Expand().
			Over(tiles).
			Over(widget.Align(widget.Opacity(shade(math.Pi/2), 1).BindOpacity(shown)).Top()).
			Over(widget.Align(widget.Opacity(shade(-math.Pi/2), 1).BindOpacity(shown)).Bottom())
		if whole {
			stack = stack.Over(widget.Align(slid(widget.Opacity(held(stageHeader(m, plan)), 1).BindOpacity(shown), -8)).Top())
		}
		stack = stack.Over(widget.Align(slid(widget.Opacity(widget.Padding(held(stageControls(m, plan)), 0, 16, 16, 16), 1).BindOpacity(shown), 8)).Bottom())
		if whole {
			stack = stack.Over(widget.Align(callNews(m)).Right().Top(), ggui.EdgeInsets{Top: 48, Right: 12})
		}
		return widget.Box(stack).Fill(color.Black).Clip()
	})
}

// tilePlaces lays out the tiles of a call. Each tile is made in a place of
// its own and stays there while it is shown, wherever it is moved to, so
// that a menu that is open on it stays open.
type tilePlaces struct {
	plan  ggui.Source[stagePlan]
	seats ggui.Source[[]tileOf]
	slots []ggui.ChildSlot
	pill  ggui.ChildSlot
	// row is who was in the row last, and seen the places that are drawn.
	row    []tileOf
	seen   []int
	pilled bool
}

func tileRoom(m *Model, plan ggui.Source[stagePlan], wake *wakeful, places int) ggui.Widget {
	var before []tileOf
	seats := ggui.Derived(func(r ggui.Read) []tileOf {
		before = kept(before, r.Get(plan).all(), places)
		return before
	}).WithEqual(slices.Equal)
	return ggui.Custom(func(mt *ggui.Mount) *tilePlaces {
		p := &tilePlaces{plan: plan, seats: seats}
		for i := range places {
			seat := ggui.Map(seats, func(s []tileOf) tileOf { return s[i] })
			p.slots = append(p.slots, mt.Slot(ggui.View(seat, func(t tileOf) ggui.Widget {
				switch t {
				case tileOf{}:
					return ggui.Empty()
				case inviteSeat:
					return inviteTile(m)
				}
				return callTile(m, plan, t, wake)
			})))
		}
		p.pill = mt.Slot(rowToggle(m, wake))
		return p
	})
}

// kept gives each tile a place: the one it had, or a free one.
func kept(before []tileOf, tiles []stageTile, places int) []tileOf {
	out := make([]tileOf, places)
	copy(out, before)
	for i, t := range out {
		if !slices.ContainsFunc(tiles, func(s stageTile) bool { return s.tileOf == t }) {
			out[i] = tileOf{}
		}
	}
	for _, t := range tiles {
		if !slices.Contains(out, t.tileOf) {
			if free := slices.Index(out, tileOf{}); free >= 0 {
				out[free] = t.tileOf
			}
		}
	}
	return out
}

func (p *tilePlaces) Layout(lc *ggui.Layout, c ggui.Constraints) ggui.Size {
	lc.Present()
	plan, seats := lc.Get(p.plan), lc.Get(p.seats)
	page := ggui.Sz(c.MaxW, c.MaxH)
	p.seen, p.pilled = p.seen[:0], false
	put := func(t tileOf, r ggui.Rect) {
		if at := slices.Index(seats, t); at >= 0 {
			lc.Measure(p.slots[at], ggui.Tight(r.Size))
			lc.Place(p.slots[at], r.Origin)
			p.seen = append(p.seen, at)
		}
	}
	switch {
	case plan.focused:
		row := plan.rowShown && page.H > stripRoom
		big := focusRect(page, plan.ratio, row)
		put(plan.tiles[0].tileOf, big)
		under := page.H - stripFoot - stripHeight + 8
		if row {
			wanted := make([]tileOf, len(plan.row))
			for i, t := range plan.row {
				wanted[i] = t.tileOf
			}
			rects := rowRects(page, len(wanted))
			p.row = seated(p.row, wanted, len(rects))
			for i, t := range p.row {
				put(t, rects[i])
			}
		} else {
			under = page.H - 32 - 32 - max(0, 72-(page.H-big.Size.H)/2) - 0.2
		}
		if page.H > stripRoom {
			size := lc.Measure(p.pill, ggui.Loose(page))
			lc.Place(p.pill, ggui.Pt((page.W-size.W)/2, under))
			p.pilled = true
		}
	case plan.crowded():
		rects, height := crowdRects(page.W, len(plan.tiles))
		for i, t := range plan.tiles {
			put(t.tileOf, rects[i])
		}
		page.H = max(height, c.MinH)
	default:
		for i, r := range gridRects(page, len(plan.tiles)) {
			put(plan.tiles[i].tileOf, r)
		}
	}
	return c.Constrain(page)
}

func (p *tilePlaces) Paint(pc *ggui.Paint) {
	for _, i := range p.seen {
		pc.Child(p.slots[i])
	}
	if p.pilled {
		pc.Child(p.pill)
	}
}

// rowToggle hides the row of those in the call, or shows it again.
func rowToggle(m *Model, wake *wakeful) ggui.Widget {
	shown := ggui.TweenOf(ggui.Map(wake.on, func(on bool) float64 {
		if on {
			return 1
		}
		return 0
	}), stageFade)
	return widget.Within(widget.Opacity(ggui.View(m.StageRow, func(on bool) ggui.Widget {
		name, arrow := "Show Members", lucide.ChevronUp
		if on {
			name, arrow = "Hide Members", lucide.ChevronDown
		}
		return ui.Tooltip(widget.Box(ui.ButtonWith(widget.Row(arrow.Icon().Size(24), glyph("members", 24)).Gap(2), ggui.SetTo(m.StageRow, !on)).
			Variant(rowPill).Pad(4).Radius(16).Name(name)).Size(60, 32), name)
	}), 1).BindOpacity(shown)).OnHover(wake.hold)
}

// callTile is one tile of a call: a press makes it large, and its menu is
// that of who is on it.
func callTile(m *Model, plan ggui.Source[stagePlan], id tileOf, wake *wakeful) ggui.Widget {
	var last stageTile
	tile := ggui.Derived(func(r ggui.Read) stageTile {
		p := r.Get(plan)
		for _, t := range p.all() {
			if t.tileOf == id {
				last = t
			}
		}
		return last
	})
	now := func() (t stageTile) {
		ggui.RunAction(func(u ggui.UI) { t = u.Peek(tile) })
		return t
	}
	entries := func() []ui.MenuEntry {
		if t := now(); t.screen {
			return m.screenEntries(t)
		}
		return m.talkerEntries(m.callChannel(), now().talker, true)
	}
	hover, open, zoom := ggui.State(false), ggui.State(false), ggui.State(wholeScreen)
	drawn := ggui.View(tile, func(t stageTile) ggui.Widget {
		if t.screen {
			return screenFace(m, t, wake, zoom)
		}
		return talkerFace(m, t, wake.on)
	})
	edge := 12.0
	if id.strip {
		edge = 4
	}
	// A large screen has the ways to look at it closely in place of its
	// menu, which the pointer's other button opens still.
	type corner struct{ shown, large bool }
	more := ggui.View(ggui.Derived(func(r ggui.Read) corner {
		t := r.Get(tile)
		if t.screen && t.large && !t.strip && (t.own || t.watched) {
			return corner{large: true}
		}
		return corner{shown: r.Get(hover) || r.Get(open)}
	}), func(c corner) ggui.Widget {
		if c.large && m.session != nil {
			if video := m.session.Screen(now().user); video != nil {
				return zoomTools(video, zoom, wake)
			}
		}
		if !c.shown {
			return ggui.Empty()
		}
		menu := ui.MenuWith(lucide.Ellipsis.Icon().Size(16), entries()...).Name("Options for " + tileName(now()))
		menu.Popup().BindOpen(open)
		menu.Trigger().Variant(overTile).Size(stageSmall).Pad(0)
		return ui.Tooltip(widget.Box(menu).Size(32, 32), "Options")
	})
	press := widget.Pointer(drawn).Cursor(ggui.CursorShapePointer).OnMove(func(ggui.PointerEvent) { wake.poke() }).
		OnTap(func(u ggui.UI) {
			if t := u.Peek(tile); t.screen && !t.watched {
				m.WatchScreen(u, t.user)
				return
			}
			m.focusTile(u, id)
		})
	return ui.ContextMenuFunc(widget.Within(
		widget.Stack(widget.Semantics(press, ggui.RoleButton, "Call tile, "+tileName(now()))).
			Over(widget.Align(more).Right().Bottom(), ggui.EdgeInsets{Right: edge, Bottom: edge}),
	).OnHover(func(over bool) { ggui.RunAction(ggui.SetTo(hover, over)) }), entries)
}

func tileName(t stageTile) string {
	if t.screen {
		return "screen of " + t.talker.User.Name
	}
	return t.talker.User.Name
}

// callChannel is the channel of the call the account is in.
func (m *Model) callChannel() (id backend.ID) {
	ggui.RunAction(func(u ggui.UI) { id = u.Peek(m.Call).Channel })
	return id
}

// wholly has w take all the room there is.
func wholly(w ggui.Widget) ggui.Widget {
	return widget.Column(widget.Expanded(w)).Stretch()
}

// tilePill is a dark ground for what is written over a tile.
func tilePill(parts ...ggui.Widget) ggui.Widget {
	return widget.Box(widget.Row(parts...).Gap(4).Align(widget.AlignCenter)).Height(32).Pad(0, 8).Radius(8).Fill(stageVeil)
}

// tileFrame puts over a tile's ground what is written at its foot, which
// is cut where the tile is narrow.
func tileFrame(ground ggui.Widget, t stageTile, foot ggui.Widget, corner ggui.Widget) ggui.Widget {
	edge := 12.0
	if t.strip {
		edge = 4
	}
	stack := widget.Stack(ground).Expand()
	if foot != nil {
		stack = stack.Over(widget.Align(widget.Row(widget.Flexible(foot))).Left().Bottom(), ggui.EdgeInsets{Left: edge, Right: edge, Bottom: edge})
	}
	if corner != nil {
		stack = stack.Over(widget.Align(corner).Right().Top(), ggui.EdgeInsets{Top: 8, Right: 8})
	}
	if t.strip && t.large {
		mark := "phone"
		if t.screen {
			mark = "watching"
		}
		stack = stack.Over(widget.Box(widget.Center(glyph(mark, 32).Color(color.White))).Fill(color.NRGBA{A: 0x99}))
	}
	if t.talker.Speaking && !t.screen {
		stack = stack.Over(widget.Box(wholly(widget.Box(widget.EmptyBox()).Radius(6).Border(1, color.Black))).Pad(2).Radius(8).Border(2, statusOnline))
	}
	return widget.Box(stack).Radius(8).Clip()
}

// tileLabel is a name on a tile.
func tileLabel(t stageTile) *widget.TextWidget {
	size, line := 16.0, 20.0
	if t.strip {
		size, line = 14, 18
	}
	return callName(t.talker.User, size, line, ggui.WeightRegular, color.White)
}

// callName is a name in a call: in the font the account chose, without its
// colors.
func callName(u backend.User, size, line float64, weight ggui.FontWeight, ink color.Color) *widget.TextWidget {
	text := widget.Text(u.Name).Size(size).LineHeight(line / size).Weight(weight).Color(ink).NoWrap().Ellipsis()
	if font := nameFont(u.NameFont); font != nil {
		text = text.Font(font).Tracking(nameTracking[u.NameFont])
	}
	return text
}

// talkerFace is one account on its tile.
func talkerFace(m *Model, t stageTile, awake ggui.Source[bool]) ggui.Widget {
	mine := m.heardAs(heardKey{user: t.talker.User.ID}).muted
	mark := ""
	switch {
	case t.talker.Deafened:
		mark = "headset-off"
	case t.talker.Muted:
		mark = "mic-off"
	}
	ink := color.Color(color.White)
	if t.talker.ServerMuted || t.talker.ServerDeafened {
		ink = color.RGBA{0xf1, 0x6b, 0x72, 0xff}
	}
	// With the pointer at rest only what is off stays.
	type state struct{ awake, mine bool }
	now := ggui.Derived(func(r ggui.Read) state { return state{r.Get(awake), r.Get(mine)} })
	foot := ggui.View(now, func(s state) ggui.Widget {
		var parts []ggui.Widget
		if s.mine {
			parts = append(parts, widget.Semantics(glyph("mic-mine", 16).Color(color.White), ggui.RoleImage, mutedByYou))
		} else if mark != "" {
			parts = append(parts, glyph(mark, 16).Color(ink))
		}
		if s.awake {
			parts = append(parts, widget.Flexible(tileLabel(t)))
		}
		if len(parts) == 0 {
			return ggui.Empty()
		}
		return tilePill(parts...)
	})
	return tileFrame(callGround(m, t.talker.User, widget.Center(face(t.talker.User, 80))), t, foot, nil)
}

// screenFace is a shared screen on its tile: its picture, or the way to
// watch it.
func screenFace(m *Model, t stageTile, wake *wakeful, zoom *ggui.StateValue[closeUp]) ggui.Widget {
	who := t.talker.User
	var video *videoview.Video
	if m.session != nil {
		video = m.session.Screen(who.ID)
	}
	var ground ggui.Widget
	switch {
	case video != nil:
		title := "Screen of " + who.Name
		if t.own {
			title = "Your screen"
		}
		if t.strip {
			title += ", small"
		}
		ground = widget.Box(wholly(video.View(videoview.Options{Alt: title}))).Fill(color.Black)
		if t.large && !t.strip {
			ground = zoomScreen(ground, zoom, wake)
		}
	case t.asked:
		ground = widget.Box(widget.Center(ui.Spinner().Size(24).Name("Loading the screen of " + who.Name))).Fill(screenFill)
	default:
		label, size, line, pad := "Watch Stream", 16.0, 20.0, 16.0
		if t.strip {
			label, size, line, pad = "Watch", 14, 18, 12
		}
		watch := ui.ButtonWith(widget.Text(label).Size(size).LineHeight(line/size).Weight(ggui.WeightMedium).NoWrap(),
			func(u ggui.UI) { m.WatchScreen(u, who.ID) }).
			Variant(overTile).Pad((map[bool]float64{true: 7, false: 10})[t.strip], pad).Radius(8).Name("Watch the screen of " + who.Name)
		ground = widget.Box(widget.Stack(screenPreview(m, who)).Expand().Over(widget.Center(watch))).Fill(screenFill)
	}
	foot := ggui.If(wake.on, func() ggui.Widget {
		return tilePill(glyph("watching", 16).Color(color.White), widget.Flexible(tileLabel(t)))
	})
	var corner ggui.Widget
	if !t.large && video != nil {
		corner = liveBadge()
		if !t.strip && video != nil {
			corner = ggui.View(wake.on, func(on bool) ggui.Widget {
				if on {
					return ggui.View(m.Voices, func(int) ggui.Widget { return qualityPill(m.screenInfo(who.ID), true) })
				}
				return liveBadge()
			})
		}
	}
	return tileFrame(ground, t, foot, corner)
}

func (m *Model) screenInfo(user backend.ID) backend.ScreenInfo {
	if m.session == nil {
		return backend.ScreenInfo{}
	}
	return m.session.ScreenInfo(user)
}

// screenPreview is the still picture of a screen that is not watched,
// faint behind the way to watch it.
func screenPreview(m *Model, who backend.User) ggui.Widget { return screenStill(m, who, .15) }

// screenStill is the still picture of a screen, or nothing where there is
// none.
func screenStill(m *Model, who backend.User, much float64) ggui.Widget {
	s := m.session
	if s == nil {
		return widget.EmptyBox()
	}
	return ggui.Component(func(b ggui.Build) ggui.Widget {
		url := ggui.State("")
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		b.OnCleanup(cancel)
		port := b.Port()
		go func() {
			// Not for a pointer that only passes over.
			select {
			case <-ctx.Done():
				return
			case <-time.After(150 * time.Millisecond):
			}
			// Without one, or without a way to it, the tile stays gray.
			if at, err := s.ScreenPreview(ctx, who.ID); err == nil && at != "" {
				port.Post(func(u ggui.UI) { u.Set(url, at) })
			}
		}()
		return ggui.View(url, func(at string) ggui.Widget {
			if at == "" {
				return widget.EmptyBox()
			}
			return widget.Opacity(wholly(widget.AsyncImage(at).Loader(loadImage).Fit(ggui.FitCover).Alt("Preview of the screen of "+who.Name)), much)
		})
	})
}

// inviteTile offers company to one who is alone.
func inviteTile(m *Model) ggui.Widget {
	return widget.Box(widget.Center(ui.ButtonWith(widget.Row(
		glyph("invite", 20), widget.Text("Invite to Voice").Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).NoWrap(),
	).Gap(8).Align(widget.AlignCenter), m.inviteToCall).Variant(overTile).Pad(10, 16).Radius(8).Name("Invite to Voice"))).
		Radius(8).Gradient(inviteGradient)
}

func (m *Model) inviteToCall(u ggui.UI) { m.inviteDialog(u, u.Peek(m.Current)) }

// liveBadge marks one who shares a screen.
func liveBadge() ggui.Widget {
	return widget.Box(widget.Text("LIVE").Size(12).LineHeight(16.0/12).Weight(ggui.WeightSemibold).Color(color.White).NoWrap()).
		Height(16).Pad(0, 8).Radius(8).Fill(badgeFill)
}

// qualityPill says how a screen is sent, before that it is live. On a tile
// it is in capitals, and over the call not.
func qualityPill(i backend.ScreenInfo, tile bool) ggui.Widget {
	if i.Height == 0 {
		return liveBadge()
	}
	about := fmt.Sprintf("%dp", i.Height)
	if i.Rate > 0 {
		about += fmt.Sprintf(" %dFPS", i.Rate)
	}
	shown := about
	if tile {
		shown = strings.ToUpper(about)
	}
	part := func(text string, ink, fill color.Color, k ggui.Corners, pad ...float64) ggui.Widget {
		return widget.Box(widget.Text(text).Size(14).LineHeight(15.0 / 14).Weight(ggui.WeightSemibold).Color(ink).NoWrap()).
			Height(16).Pad(pad...).Corners(k).Fill(fill)
	}
	return ui.Tooltip(widget.Semantics(widget.Row(
		part(shown, color.RGBA{0xc9, 0xca, 0xce, 0xff}, color.RGBA{0x4f, 0x50, 0x5a, 0xff}, ggui.Corners{TopLeft: 8, BottomLeft: 8}, 0, 6, 0, 6),
		part("LIVE", color.White, badgeFill, ggui.Corners{TopRight: 8, BottomRight: 8}, 0, 6, 0, 6),
	), ggui.RoleText, "Streaming quality "+about), "Streaming quality")
}

// stageHeader is over a call: the channel, with the line over it, and what
// is large; and at the right who watches that, how it is sent, and the way
// to what is written.
func stageHeader(m *Model, plan ggui.Source[stagePlan]) ggui.Widget {
	type heading struct {
		name   string
		status string
		may    bool
	}
	head := ggui.Derived(func(r ggui.Read) heading {
		r.Get(m.Voices)
		c := r.Get(m.Current)
		h := heading{name: c.Name}
		if m.session != nil {
			room := m.session.Room(c.ID)
			h.status, h.may = room.Status, room.May.Has(backend.MaySetVoiceStatus)
		}
		return h
	})
	seen := ggui.Map(plan, func(p stagePlan) backend.User {
		if p.focused && p.tiles[0].screen {
			return p.tiles[0].talker.User
		}
		return backend.User{}
	})
	left := ggui.View(head, func(h heading) ggui.Widget {
		return widget.Row(
			glyph("voice", 20).Color(stageFaint),
			widget.Flexible(widget.Text(h.name).Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).Color(stageInk).NoWrap().Ellipsis()),
			ggui.View(seen, func(who backend.User) ggui.Widget {
				if !who.ID.Valid() {
					return ggui.Empty()
				}
				return widget.Row(
					widget.EmptyBox().Size(4, 4).Radius(2).Fill(stageFaint),
					picture(who.AvatarURL, who.Name, 24, 12),
					widget.Text(who.Name+"\u2019s Screen").Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).Color(stageInk).NoWrap(),
				).Gap(8).Align(widget.AlignCenter)
			}),
		).Gap(8).Align(widget.AlignCenter)
	})
	right := ggui.View(seen, func(who backend.User) ggui.Widget {
		if !who.ID.Valid() {
			return ggui.Empty()
		}
		return ggui.View(m.Voices, func(int) ggui.Widget {
			info := m.screenInfo(who.ID)
			return widget.Row(spectators(info.Viewers), qualityPill(info, false)).Gap(16).Align(widget.AlignCenter)
		})
	})
	line := widget.Box(widget.Row(widget.Expanded(left), right, chatToggle(m)).Gap(16).Align(widget.AlignCenter)).Height(headerHeight).Pad(0, 16)
	status := ggui.View(head, func(h heading) ggui.Widget {
		if h.status == "" {
			return ggui.Empty()
		}
		text := widget.Text(h.status).Size(12).LineHeight(16.0 / 12).Color(stageFaint).NoWrap().Ellipsis()
		if !h.may {
			return text
		}
		return ui.ButtonWith(text, func(u ggui.UI) { m.statusDialog(u, u.Peek(m.Current)) }).Variant(stageBare).Pad(0).Name("Edit the status " + h.status)
	})
	return widget.Stack(widget.Column(line, widget.EmptyBox().Height(8)).Stretch()).Over(widget.Align(status).Left().Top(), ggui.EdgeInsets{Left: 44, Top: 40, Right: 16})
}

// spectators are the faces of those who watch a screen, with their names
// in a card under the pointer.
func spectators(who []backend.User) ggui.Widget {
	if len(who) == 0 {
		return ggui.Empty()
	}
	const most = 3
	var faces, names []ggui.Widget
	for i, u := range who {
		if i < most {
			faces = append(faces, picture(u.AvatarURL, u.Name, 24, 12))
		}
		names = append(names, widget.Row(picture(u.AvatarURL, u.Name, 24, 12),
			widget.Flexible(callName(u, 14, 18, ggui.WeightSemibold, strongColor))).Gap(8).Align(widget.AlignCenter))
	}
	if n := len(who) - most; n > 0 {
		faces = append(faces, widget.Box(widget.Center(widget.Text("+"+strconv.Itoa(n)).Size(12).Weight(ggui.WeightSemibold).Color(stageInk).NoWrap())).
			Size(24, 24).Radius(12).Fill(screenFill))
	}
	title := "Spectators \u2014 " + strconv.Itoa(len(who))
	card := widget.Column(widget.Text(title).Size(14).LineHeight(18.0/14).Weight(ggui.WeightMedium).Color(strongColor).NoWrap(),
		widget.Box(widget.Scroll(widget.Column(names...).Gap(8).Stretch())).MaxHeight(300)).Gap(8).Stretch()
	return ui.HoverCard(widget.Semantics(widget.Row(faces...).Gap(-2), ggui.RoleText, countOf(len(who), "spectator")), card).
		Delay(0).CloseDelay(150 * time.Millisecond).Side(widget.PopupBottom).Width(200)
}

// chatToggle shows what is written in the channel beside the call, with a
// count of what came while it was hidden.
func chatToggle(m *Model) ggui.Widget {
	type chat struct {
		on    bool
		fresh int
	}
	return ggui.View(ggui.Combine(m.VoiceChat, m.VoiceNews, func(on bool, n int) chat { return chat{on, n} }), func(c chat) ggui.Widget {
		name := "Show Chat"
		if c.on {
			name = "Hide Chat"
		}
		button := ui.Tooltip(ui.ButtonWith(glyph("chat", 24), func(u ggui.UI) { m.showVoiceChat(u, !c.on) }).
			Variant(stageBare).Size(stageIcon).Pad(0).Name(name), name)
		if c.on || c.fresh == 0 {
			return button
		}
		return widget.Stack(button).Over(nudged(widget.Align(widget.Box(mentionBadge(c.fresh)).Pad(2).Radius(10).Fill(color.Black)).Right().Bottom(), 6, 5))
	})
}

// The least widths of a call with room at its foot for all its buttons, and
// for the one that invites.
const (
	barWhole  = 584.0
	barInvite = 684.0
)

// stageControls are at the foot of a call.
func stageControls(m *Model, plan ggui.Source[stagePlan]) ggui.Widget {
	type state struct {
		call    backend.CallState
		muted   bool
		sharing bool
		invites bool
		// watched is the screen that is large, when it is another's.
		watched backend.ID
		focused bool
		// whole and asks are whether there is room for all the buttons,
		// and for the one that invites.
		whole, asks bool
	}
	room := ggui.State(ggui.Size{})
	now := ggui.Derived(func(r ggui.Read) state {
		c, p, w := r.Get(m.Call), r.Get(plan), r.Get(room).W
		s := state{call: c.State, muted: c.Muted, sharing: c.Sharing, invites: r.Get(m.Current).CanInvite, focused: p.focused,
			whole: w == 0 || w >= barWhole, asks: w == 0 || w >= barInvite}
		if p.focused && p.tiles[0].screen && !p.tiles[0].own {
			s.watched = p.tiles[0].user
		}
		return s
	})
	return widget.Measured(ggui.View(now, func(s state) ggui.Widget {
		if s.call == backend.CallJoining {
			return widget.Box(widget.Center(widget.Text("Connecting...").Size(14).Color(stageInk))).Height(50)
		}
		var start, end []ggui.Widget
		if s.invites && s.asks {
			tip := "Invite"
			if s.watched.Valid() || s.sharing {
				tip = "Invite to Stream"
			}
			start = append(start, ui.Tooltip(ui.ButtonWith(glyph("invite", 24), m.inviteToCall).Variant(stageBare).Size(stageIcon).Pad(0).Name(tip), tip))
		}
		if s.watched.Valid() {
			end = append(end, screenVolume(m, s.watched))
		}
		end = append(end, ggui.View(m.CallFull, func(full bool) ggui.Widget {
			name, icon := "Full Screen", lucide.Maximize
			if full {
				name, icon = "Exit Full Screen", lucide.Minimize
			}
			return ui.Tooltip(ui.ButtonWith(icon.Icon().Size(24), func(u ggui.UI) { m.setCallFull(u, !full) }).
				Variant(stageBare).Size(stageIcon).Pad(0).Name(name), name)
		}))
		group := func(buttons ...ggui.Widget) ggui.Widget {
			return widget.Box(widget.Row(buttons...).Gap(8).Align(widget.AlignCenter)).Height(50).Pad(4).Radius(12).Fill(stageGroup).Border(1, stageEdge)
		}
		look, icon, tip := stageTool, "mic", "Mute"
		if s.muted {
			look, icon, tip = stageStopped, "mic-off", "Unmute"
		}
		mute := widget.Row(
			ui.Tooltip(callToggle("Mute", s.muted, glyph(icon, 20), glyph(icon, 20), m.ToggleMute).Variant(look).Size(stageLarge), tip),
			soundMenu(m, true, look, stageArrow),
		).Gap(1).Align(widget.AlignCenter)
		share := ggui.Widget(ui.Tooltip(widget.Box(shareToggle(m, s.sharing, s.call, 20).Radius(8)).Size(40, 40), shareLabel(s.sharing)))
		if s.sharing {
			// What else can be done with one's screen is beside it.
			other := ui.MenuWith(lucide.ChevronDown.Icon().Size(16), m.sharingEntries()...).Name("Stream Options")
			other.Popup().Side(widget.PopupTop)
			other.Trigger().Variant(stageSharing).Size(stageArrow)
			share = widget.Row(share, other).Gap(1).Align(widget.AlignCenter)
		}
		more := ui.MenuWith(lucide.Ellipsis.Icon().Size(20), m.stageEntries(plan)...).Width(240).Name("More Options")
		more.Popup().Side(widget.PopupTop)
		more.Trigger().Variant(stageTool).Size(stageLarge).Pad(0)
		leaves, way, does := "Disconnect", ggui.Widget(glyph("hang-up", 20)), ggui.Action(m.LeaveCall)
		name := "Leave the voice channel"
		if s.watched.Valid() {
			leaves, way = "Stop Watching", glyph("screen-stop", 20)
			name, does = leaves, func(u ggui.UI) { m.StopWatching(u, s.watched) }
		}
		middle := ggui.Empty()
		if s.whole {
			middle = widget.Padding(group(share, ui.Tooltip(widget.Box(more).Size(40, 40), "More Options")), 0, 0, 0, 12)
		}
		return widget.Box(widget.Row(
			widget.Expanded(widget.Align(widget.Row(start...)).Left()),
			widget.Row(group(mute), middle),
			ui.Tooltip(widget.Box(ui.ButtonWith(way, does).Variant(stageLeave).Pad(0).Radius(12).Name(name)).Size(66, 50), leaves),
			widget.Expanded(widget.Align(widget.Row(end...).Gap(20).Align(widget.AlignCenter)).Right()),
		).Gap(12).Align(widget.AlignCenter)).Height(50)
	}), room)
}

// screenVolume is how loud the screen that is large is.
func screenVolume(m *Model, user backend.ID) ggui.Widget {
	how := m.heardAs(heardKey{user, true})
	mark := ggui.Map(how.muted, func(off bool) string {
		if off {
			return "off"
		}
		return "on"
	})
	icon := ggui.View(mark, func(s string) ggui.Widget {
		if s == "off" {
			return lucide.VolumeX.Icon().Size(24)
		}
		return lucide.Volume2.Icon().Size(24)
	})
	// The loudness opens over the button, which itself mutes.
	name := ggui.Map(how.muted, func(off bool) string {
		if off {
			return "Unmute the stream"
		}
		return "Mute the stream"
	})
	button := ui.ButtonWith(icon, func(u ggui.UI) { u.Set(how.muted, !u.Peek(how.muted)) }).
		BindName(name).Variant(stageBare).Size(stageIcon).Pad(0)
	card := widget.Box(widget.Align(ui.Slider(how.volume, 0, 200).Step(1).LargeStep(10).Name("Stream Volume").Vertical())).Height(88)
	return ui.HoverCard(button, card).Delay(0).CloseDelay(150 * time.Millisecond).Side(widget.PopupTop).Width(48).Name("Volume")
}

// outsideStage is a voice channel the account is not in: who is, under the
// way in, over a glow.
func outsideStage(m *Model, whole bool) ggui.Widget {
	type seen struct {
		channel backend.ID
		voices  int
		// row is how many tiles fit beside each other, three at most.
		row    int
		height float64
	}
	area := ggui.State(ggui.Size{})
	src := ggui.Derived(func(r ggui.Read) seen {
		a := r.Get(area)
		return seen{r.Get(m.Channel), r.Get(m.Voices), min(max(int((a.W-32+8)/168), 1), 3), a.H}
	})
	middle := ggui.View(src, func(s seen) ggui.Widget {
		if m.session == nil {
			return ggui.Empty()
		}
		talkers := m.session.Talkers(s.channel)
		var tiles []ggui.Widget
		for _, t := range talkers {
			tiles = append(tiles, widget.Box(callGround(m, t.User, widget.Center(picture(t.User.AvatarURL, t.User.Name, 40, 20)))).
				Size(160, 90).Radius(8).Clip())
		}
		parts := []ggui.Widget{}
		// What is under the tiles, and with them, to have it in the middle.
		tall := 138.0
		if len(tiles) > 0 {
			tall += float64((len(tiles)+s.row-1)/s.row)*98 + 12
			var rows []ggui.Widget
			for line := range slices.Chunk(tiles, s.row) {
				rows = append(rows, widget.Row(line...).Gap(8))
			}
			parts = append(parts, widget.Padding(widget.Column(rows...).Gap(8).Align(widget.AlignCenter), 0, 0, 12, 0))
		}
		return widget.Padding(widget.Column(append(parts,
			widget.Text(m.channelName(s.channel)).Size(32).LineHeight(1.25).Weight(ggui.WeightSemibold).Color(stageInk),
			widget.Text(whoTalks(talkers)).Size(14).LineHeight(18.0/14).Color(color.RGBA{0xc4, 0xc5, 0xca, 0xff}),
			widget.EmptyBox().Height(8),
			ui.ButtonWith(widget.Text("Join Voice").Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).NoWrap(),
				func(u ggui.UI) { m.JoinCall(u, s.channel) }).Variant(stageJoin).Pad(10, 16).Radius(8).Name("Join Voice"),
		)...).Gap(8).Align(widget.AlignCenter), max((s.height-tall)/2, stageBar), 16, 16, 16)
	})
	glow := ggui.RadialGradient(ggui.Stops(color.RGBA{0x5c, 0x6a, 0xdc, 0xff}, color.RGBA{0x3e, 0x46, 0xb4, 0xff},
		color.RGBA{0x2a, 0x2d, 0x7e, 0xff}, color.RGBA{0x1a, 0x1a, 0x48, 0xff}, color.RGBA{0x12, 0x12, 0x18, 0xff})...).Center(.5, 1.1).Radius(1.05)
	stack := widget.Stack(widget.EmptyBox()).Expand().Over(widget.Scroll(widget.Center(middle)))
	if whole {
		stack = stack.Over(widget.Align(stageHeader(m, ggui.Const(stagePlan{}))).Top())
	}
	return widget.Measured(widget.Box(stack).Gradient(glow), area)
}

// whoTalks says who is in a voice channel, in a line.
func whoTalks(talkers []backend.Talker) string {
	switch n := len(talkers); n {
	case 0:
		return "No one is currently in voice"
	case 1:
		return talkers[0].User.Name + " is currently in voice"
	case 2:
		return talkers[0].User.Name + " and " + talkers[1].User.Name + " are currently in voice"
	case 3:
		return talkers[0].User.Name + ", " + talkers[1].User.Name + ", and 1 other are currently in voice"
	default:
		return fmt.Sprintf("%s, %s, and %d others are currently in voice", talkers[0].User.Name, talkers[1].User.Name, n-2)
	}
}

// callScreens is the call of the shown direct message, over what is
// written there: the faces of those in it, or the talk with its screens
// once one is shared.
func callScreens(m *Model) ggui.Widget {
	type state struct{ goes, in, screens, rings bool }
	now := ggui.Derived(func(r ggui.Read) (s state) {
		call, channel := r.Get(m.Call), r.Get(m.Channel)
		r.Get(m.Voices)
		if k := r.Get(m.Current).Kind; m.session == nil || k != backend.KindDM && k != backend.KindGroupDM {
			return s
		}
		talkers := m.session.Talkers(channel)
		s.in = call.State != backend.CallNone && call.Channel == channel
		s.goes = s.in || len(talkers) > 0
		s.screens = call.State == backend.CallOn && s.in && slices.ContainsFunc(talkers, func(t backend.Talker) bool { return t.Sharing })
		s.rings = slices.ContainsFunc(r.Get(m.Rings), func(c backend.Ring) bool { return c.Channel == channel })
		return s
	})
	return ggui.View(now, func(s state) ggui.Widget {
		switch {
		case !s.goes:
			return ggui.Empty()
		case s.screens:
			return widget.Box(voiceStage(m, false)).Height(callScreensHeight)
		}
		foot := stageControls(m, m.planned())
		if !s.in {
			foot = callWays(m, s.rings)
		}
		return widget.Box(widget.Column(widget.Expanded(widget.Center(callFaces(m))), foot).Stretch()).
			Height(callFacesHeight).Pad(16).Fill(color.Black)
	})
}

// callFaces are those in the call of a direct message, side by side.
func callFaces(m *Model) ggui.Widget {
	return ggui.View(ggui.Combine(m.Voices, m.Channel, func(_ int, c backend.ID) backend.ID { return c }).WithEqual(func(a, b backend.ID) bool { return false }),
		func(channel backend.ID) ggui.Widget {
			var faces []ggui.Widget
			for _, t := range m.session.Talkers(channel) {
				pic := ggui.Widget(face(t.User, 80))
				if t.Speaking {
					pic = widget.Stack(pic).Over(widget.EmptyBox().Size(80, 80).Radius(40).Border(3, statusOnline))
				}
				faces = append(faces, ui.ContextMenuFunc(ui.Tooltip(widget.Semantics(pic, ggui.RoleImage, t.User.Name+" in the call"), t.User.Name),
					func() []ui.MenuEntry { return m.talkerEntries(channel, t, false) }))
			}
			return widget.Row(faces...).Gap(16)
		})
}

// callWays are the ways into a call the account is not in, and out of its
// ringing.
func callWays(m *Model, rings bool) ggui.Widget {
	button := func(icon ggui.Widget, look *ui.ButtonVariant, name string, do func(ggui.UI, backend.ID)) ggui.Widget {
		return ui.Tooltip(widget.Box(ui.ButtonWith(icon, func(u ggui.UI) { do(u, u.Peek(m.Channel)) }).
			Variant(look).Pad(0).Radius(12).Name(name)).Size(66, 50), name)
	}
	ways := []ggui.Widget{button(glyph("phone", 20), stageAnswer, "Join Call", m.JoinCall)}
	if rings {
		ways = append(ways, button(lucide.X.Icon().Size(20), stageLeave, "Dismiss", m.DeclineCall))
	}
	return widget.Center(widget.Row(ways...).Gap(12))
}

// callFacesHeight is how tall a call of a direct message is while nobody
// shares a screen.
const callFacesHeight = 192

// callScreensHeight is how tall the screens of a call are over the
// messages of a direct message.
const callScreensHeight = 420

// How wide what is written beside a call is: chatWidth where the call
// keeps callRoom beside it, and where that leaves less than chatLeast it
// lies over the call.
const (
	chatWidth = 480.0
	chatLeast = 450.0
	callRoom  = 550.0
)

// chatRoom is how wide what is written beside a call may be in a page,
// and whether it lies over the call.
func chatRoom(page, wide float64) (width float64, over bool) {
	if width = min(max(wide, chatLeast), page-callRoom); width >= chatLeast {
		return width, false
	}
	return min(chatLeast, page), true
}

// voicePage is a voice channel: its call, and beside it, once asked for,
// what is written there.
func voicePage(m *Model, chat ggui.Widget) ggui.Widget {
	room := ggui.State(ggui.Size{})
	type side struct{ on, over bool }
	width := ggui.Derived(func(r ggui.Read) float64 {
		w, _ := chatRoom(r.Get(room).W, r.Get(m.ChatWide))
		return w
	})
	at := ggui.Derived(func(r ggui.Read) side {
		_, over := chatRoom(r.Get(room).W, r.Get(m.ChatWide))
		on := r.Get(m.VoiceChat)
		return side{on, on && over}
	})
	beside := ggui.Derived(func(r ggui.Read) float64 {
		if s := r.Get(at); !s.on || s.over {
			return 0
		}
		return r.Get(width) + 8
	})
	pane := ggui.View(at, func(s side) ggui.Widget {
		if !s.on {
			return ggui.Empty()
		}
		head := widget.Box(widget.Row(
			glyph("chat", 20).Color(channelColor),
			widget.Expanded(widget.TextOf(ggui.Map(m.Current, func(c backend.Channel) string { return c.Name })).
				Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).Color(strongColor).NoWrap().Ellipsis()),
			ui.Tooltip(ui.ButtonWith(lucide.X.Icon().Size(20), func(u ggui.UI) { m.showVoiceChat(u, false) }).
				Variant(toolLook).Size(tool32).Name("Close Chat"), "Close"),
		).Gap(8).Align(widget.AlignCenter)).Height(headerHeight).Pad(0, 8, 0, 16)
		round := ggui.Corners{TopLeft: 12}
		if s.over {
			round.TopRight = 12
		}
		card := widget.Box(widget.Box(widget.Column(head, ui.Divider(), widget.Expanded(chat)).Stretch()).Corners(round).Clip()).
			BindWidth(width).Corners(round).Fill(theme.Bg).Border(1, theme.Border)
		if s.over {
			return card.Shadow(floatShadow)
		}
		return widget.Row(chatHandle(m, width, room), card).Stretch()
	})
	call := widget.Box(widget.EmptyBox()).BindWidth(beside)
	return widget.Measured(widget.Stack(widget.Row(widget.Expanded(voiceStage(m, true)), call).Stretch()).
		Over(widget.Align(pane).Right()), room)
}

// chatHandle is between a call and what is written beside it, and is
// dragged to share the page out otherwise.
func chatHandle(m *Model, width ggui.Source[float64], room ggui.Source[ggui.Size]) ggui.Widget {
	to := func(u ggui.UI, w float64) {
		w, _ = chatRoom(u.Peek(room).W, w)
		u.Set(m.ChatWide, w)
	}
	from, start := 0.0, 0.0
	grip := widget.Pointer(widget.Column(widget.Expanded(widget.EmptyBox().Width(8)))).Cursor(ggui.CursorShapeEWResize).
		OnDown(func(ev ggui.PointerEvent) {
			ggui.RunAction(func(u ggui.UI) { from, start = u.Peek(width), ev.Pos.X })
		}).
		OnDrag(func(ev ggui.PointerEvent) { ggui.RunAction(func(u ggui.UI) { to(u, from+start-ev.Pos.X) }) })
	return widget.Semantics(widget.Focus(grip).OnKey(func(key ggui.KeyboardKey) {
		by := map[ggui.KeyboardKey]float64{ggui.KeyArrowLeft: 10, ggui.KeyArrowRight: -10}[key]
		if by != 0 {
			ggui.RunAction(func(u ggui.UI) { to(u, u.Peek(width)+by) })
		}
	}), ggui.RoleSeparator, "Resize Chat")
}

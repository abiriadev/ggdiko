package app

import (
	"context"
	"math"
	"math/rand/v2"
	"slices"
	"time"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// railDrag is what is dragged along the rail: a server, or with a
// folder's ID the whole folder.
type railDrag struct {
	guild  backend.ID
	folder int64
}

// railSpot is an entry of the rail that something is dropped on: a
// server, or with no server the button of a folder.
type railSpot struct {
	guild  backend.ID
	folder int64
}

// railDrop is where on an entry something is dropped: over its upper
// edge, on it, or over its lower edge.
type railDrop int

const (
	dropBefore railDrop = iota
	dropInto
	dropAfter
)

// railHover is where a drag is over the rail right now.
type railHover struct {
	spot  railSpot
	where railDrop
}

// railOf is the rail as the backend keeps it.
func railOf(guilds []backend.Guild) []backend.RailEntry {
	entries := railEntries(guilds)
	out := make([]backend.RailEntry, len(entries))
	for i, e := range entries {
		out[i].Folder = e.folder
		for _, g := range e.guilds {
			out[i].Guilds = append(out[i].Guilds, g.ID)
		}
	}
	return out
}

// arrangeRail is the rail after something was dragged to a spot, as
// Discord arranges it: a server dropped on a server makes a folder of
// the two, one dropped on a folder joins it, and one dropped at an edge
// goes beside. It says false where nothing changes.
func arrangeRail(entries []backend.RailEntry, drag railDrag, to railSpot, where railDrop, newID func() int64) ([]backend.RailEntry, bool) {
	out := make([]backend.RailEntry, len(entries))
	for i, e := range entries {
		out[i] = backend.RailEntry{Folder: e.Folder, Guilds: slices.Clone(e.Guilds)}
	}
	// What is dragged leaves its place.
	var moved backend.RailEntry
	if drag.folder != 0 {
		i := slices.IndexFunc(out, func(e backend.RailEntry) bool { return e.Folder.ID == drag.folder })
		if i < 0 || to.folder == drag.folder || slices.Contains(out[i].Guilds, to.guild) {
			return nil, false
		}
		moved = out[i]
		out = slices.Delete(out, i, i+1)
	} else {
		i := slices.IndexFunc(out, func(e backend.RailEntry) bool { return slices.Contains(e.Guilds, drag.guild) })
		if i < 0 || to.guild == drag.guild {
			return nil, false
		}
		out[i].Guilds = slices.DeleteFunc(out[i].Guilds, func(id backend.ID) bool { return id == drag.guild })
		moved = backend.RailEntry{Guilds: []backend.ID{drag.guild}}
	}
	at := slices.IndexFunc(out, func(e backend.RailEntry) bool {
		if to.guild.Valid() {
			return slices.Contains(e.Guilds, to.guild)
		}
		return e.Folder.ID != 0 && e.Folder.ID == to.folder
	})
	if at < 0 {
		return nil, false
	}
	beside := func() {
		if where != dropBefore {
			at++
		}
		out = slices.Insert(out, at, moved)
	}
	target := &out[at]
	switch {
	case drag.folder != 0:
		// A folder holds no folders: it goes beside.
		beside()
	case !to.guild.Valid() && where == dropInto:
		target.Guilds = append(target.Guilds, drag.guild)
	case !to.guild.Valid():
		beside()
	case target.Folder.ID != 0:
		// Beside a server of a folder is in that folder.
		i := slices.Index(target.Guilds, to.guild)
		if where != dropBefore {
			i++
		}
		target.Guilds = slices.Insert(target.Guilds, i, drag.guild)
	case where == dropInto:
		target.Folder = backend.Folder{ID: newID()}
		target.Guilds = append(target.Guilds, drag.guild)
	default:
		beside()
	}
	// A folder left empty is gone.
	out = slices.DeleteFunc(out, func(e backend.RailEntry) bool { return len(e.Guilds) == 0 })
	if slices.EqualFunc(out, entries, func(a, b backend.RailEntry) bool {
		return a.Folder == b.Folder && slices.Equal(a.Guilds, b.Guilds)
	}) {
		return nil, false
	}
	return out, true
}

// newFolderID is an ID for a new folder, as Discord's client makes one
// up.
func newFolderID() int64 { return int64(rand.Uint32()) | 1 }

// Arrange keeps a new order of the servers and their folders.
func (m *Model) Arrange(_ ggui.UI, entries []backend.RailEntry) {
	m.do("The servers were not rearranged", func(ctx context.Context, s backend.Session) error {
		return s.Arrange(ctx, entries)
	}, nil)
}

// dropOnRail arranges the rail after a drop.
func (m *Model) dropOnRail(u ggui.UI, drag railDrag, to railSpot, where railDrop) {
	if next, ok := arrangeRail(railOf(u.Peek(m.Guilds)), drag, to, where, newFolderID); ok {
		m.Arrange(u, next)
	}
}

// moveOnRail puts an entry of the rail first or last.
func (m *Model) moveOnRail(u ggui.UI, drag railDrag, last bool) {
	entries := railOf(u.Peek(m.Guilds))
	if len(entries) == 0 {
		return
	}
	end, where := entries[0], dropBefore
	if last {
		end, where = entries[len(entries)-1], dropAfter
	}
	to := railSpot{folder: end.Folder.ID}
	if to.folder == 0 {
		to.guild = end.Guilds[0]
	}
	m.dropOnRail(u, drag, to, where)
}

// moveMenu offers to put an entry of the rail first or last.
func (m *Model) moveMenu(drag railDrag) ui.MenuEntry {
	return ui.Submenu("Move to...",
		ui.MenuItem("First in List", func(u ggui.UI) { m.moveOnRail(u, drag, false) }),
		ui.MenuItem("Last in List", func(u ggui.UI) { m.moveOnRail(u, drag, true) }),
	)
}

// SetFolder gives a folder another name and color.
func (m *Model) SetFolder(u ggui.UI, f backend.Folder) {
	entries := railOf(u.Peek(m.Guilds))
	for i := range entries {
		if entries[i].Folder.ID == f.ID {
			entries[i].Folder = f
			m.Arrange(u, entries)
			return
		}
	}
}

// railZone makes an entry of the rail something to drag, and a place to
// drop what is dragged: at its edges to go beside it, and where joins is
// set on its middle to join it. A mark shows where a drop would go. The
// face is what follows the pointer, an empty slot staying in its place,
// and size how wide and tall the entry is.
func railZone(m *Model, over *ggui.StateValue[railHover], spot railSpot, drag railDrag, joins bool, size float64, face, child ggui.Widget) ggui.Widget {
	where := func(d widget.Dropped[railDrag]) railDrop {
		switch y := d.Pos.Y / max(d.Size.H, 1); {
		case y > 0.8:
			return dropAfter
		case !joins, y < 0.35:
			return dropBefore
		}
		return dropInto
	}
	held := ggui.State(false)
	shown := ggui.View(held, func(held bool) ggui.Widget {
		if !held {
			return child
		}
		return widget.Box(widget.Center(widget.EmptyBox().Size(guildIconSize, guildIconSize).Radius(guildIconRadius).
			Fill(slotFill).Border(1, rowTint).Dashed(3, 3))).Size(size, size)
	})
	source := widget.DragSource(shown, drag).Preview(face).
		OnDragStart(func() { ggui.RunAction(ggui.SetTo(held, true)) }).
		OnDragEnd(func(bool) { ggui.RunAction(ggui.SetTo(held, false)) })
	zone := widget.DropZone(source, func(d widget.Dropped[railDrag]) {
		ggui.RunAction(func(u ggui.UI) {
			u.Set(over, railHover{})
			m.dropOnRail(u, d.Value, spot, where(d))
		})
	}).Accept(func(v railDrag) bool { return v != drag }).OnOver(func(d widget.Dropped[railDrag]) {
		ggui.RunAction(ggui.SetTo(over, railHover{spot, where(d)}))
	}).OnHover(func(on bool) {
		if on {
			return
		}
		ggui.RunAction(func(u ggui.UI) {
			if u.Peek(over).spot == spot {
				u.Set(over, railHover{})
			}
		})
	})
	at := ggui.Map(over, func(h railHover) int {
		if h.spot != spot {
			return -1
		}
		return int(h.where)
	})
	mark := ggui.View(at, func(w int) ggui.Widget {
		if w < 0 {
			return ggui.Empty()
		}
		// A line across the gap, and beside what would take it a dot.
		line := dropLine(0x47)
		switch railDrop(w) {
		case dropBefore:
			return nudged(widget.Column(line, widget.Spacer()).Stretch(), 0, -6)
		case dropAfter:
			return nudged(widget.Column(widget.Spacer(), line).Stretch(), 0, 6)
		}
		return widget.Align(line.Size(16, 16).Radius(8)).Left()
	})
	// They begin 4 from the window's edge.
	out := 4 - (m.shape.railWidth()-size)/2
	return widget.Stack(zone).Over(mark, ggui.EdgeInsets{Left: out, Right: out})
}

// shaken is something that shakes a little for as long as it is shown.
type shaken struct {
	*widget.BoxWidget
	began time.Time
	still bool // less motion is asked for
}

// shaking has child shake, as what would take a server dropped on it does.
func shaking(child ggui.Widget) ggui.Widget { return &shaken{BoxWidget: widget.Box(child)} }

func (s *shaken) Layout(c ggui.Constraints, env ggui.Env) ggui.Size {
	s.still = env.ReducedMotion()
	return s.BoxWidget.Layout(c, env)
}

func (s *shaken) Paint(dst *ggui.Canvas, r ggui.Rect) {
	if s.still {
		dst.Paint(s.BoxWidget, r)
		return
	}
	now, _ := ggui.PacedDecorative(time.Second / 60)
	if s.began.IsZero() {
		s.began = now
	}
	turn := shakeTurn(now.Sub(s.began).Seconds())
	about := r.Origin.Add(ggui.Pt(r.Size.W/2, r.Size.H*.3))
	dst.TransformBounds(r, ggui.Affine{}.Rotate(turn*math.Pi/180).About(about), func(dst *ggui.Canvas) { dst.Paint(s.BoxWidget, r) })
}

// shakeTurn is how many degrees what shakes is turned by after t seconds.
func shakeTurn(t float64) float64 {
	return keyed(phase(t, .2), cssEase, keyframe{0, 0}, keyframe{.25, 2}, keyframe{.75, -2}, keyframe{1, 0})
}

var cssEase = ggui.CubicBezier(.25, .1, .25, 1)

// roleColors are the colors offered at a tap, 0 being none.
var roleColors = []uint32{0, 0x1abc9c, 0x2ecc71, 0x3498db, 0x9b59b6, 0xe91e63, 0xf1c40f, 0xe67e22, 0xe74c3c, 0x95a5a6}

// folderDialog is Discord's Folder Settings: a folder's name and color.
func (m *Model) folderDialog(u ggui.UI, f backend.Folder) {
	name, tint := ggui.State(f.Name), ggui.State(f.Color)
	var dialog ggui.OverlayHandle
	swatches := make([]ggui.Widget, len(roleColors))
	for i, c := range roleColors {
		label := "No color"
		if c != 0 {
			label = "Color " + colorText(c)
		}
		swatches[i] = ui.ButtonWith(roleDot(c), ggui.SetTo(tint, c)).Ghost().Size(ui.ButtonIconSmall).Name(label).
			BindSelected(ggui.Equal(tint, c))
	}
	label := func(text string) ggui.Widget { return widget.Text(text).Size(14).Weight(ggui.WeightMedium) }
	at := new(ggui.FocusRef)
	dialog = u.Present(ui.Dialog("Folder Settings", widget.Column(
		label("Folder Name"),
		reached(at, widget.Box(at.Attach(widget.TextInput(name).Name("Folder Name").Placeholder("Server Folder").Style(ggui.TextStyle{Size: 16}))).
			MinHeight(40).Pad(8, 12).Radius(8).Fill(theme.Bg).Border(1, theme.Border)),
		label("Folder Color"),
		widget.Wrap(swatches...).Gap(4),
	).Gap(8).Stretch()).Name("Folder Settings").Width(440).
		Footer(widget.Row(
			widget.Spacer(),
			ui.Button("Cancel", func(ggui.UI) { dialog.Dismiss() }).Ghost(),
			ui.Button("Done", func(u ggui.UI) {
				f.Name, f.Color = cutTo(u.Peek(name), 32), u.Peek(tint)
				m.SetFolder(u, f)
				dialog.Dismiss()
			}).Name("Save folder"),
		).Gap(8)))
}

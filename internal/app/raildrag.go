package app

import (
	"context"
	"math/rand/v2"
	"slices"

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
// set on its middle to join it. A mark shows where a drop would go.
func railZone(m *Model, over *ggui.StateValue[railHover], spot railSpot, drag railDrag, joins bool, child ggui.Widget) ggui.Widget {
	where := func(d widget.Dropped[railDrag]) railDrop {
		switch y := d.Pos.Y / max(d.Size.H, 1); {
		case !joins && d.Before(), joins && y < 0.28:
			return dropBefore
		case !joins, y > 0.72:
			return dropAfter
		}
		return dropInto
	}
	zone := widget.DropZone(widget.DragSource(child, drag), func(d widget.Dropped[railDrag]) {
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
		line := widget.EmptyBox().Height(3).Radius(2).Fill(blurple)
		switch {
		case w == int(dropBefore):
			return widget.Column(line, widget.Spacer()).Stretch()
		case w == int(dropAfter):
			return widget.Column(widget.Spacer(), line).Stretch()
		case w == int(dropInto):
			return widget.EmptyBox().Radius(guildIconRadius).Border(2, blurple)
		}
		return ggui.Empty()
	})
	return widget.Stack(zone).Over(mark, ggui.EdgeInsets{})
}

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
			BindSelected(ggui.Map(tint, func(now uint32) bool { return now == c }))
	}
	label := func(text string) ggui.Widget { return widget.Text(text).Size(14).Weight(ggui.WeightMedium) }
	dialog = u.Present(ui.Dialog("Folder Settings", widget.Column(
		label("Folder Name"),
		widget.Box(widget.TextInput(name).Name("Folder Name").Placeholder("Server Folder").Style(ggui.TextStyle{Size: 16})).
			MinHeight(40).Pad(8, 12).Radius(8).Fill(theme.Bg).Border(1, theme.Border),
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

package app

import (
	"context"
	"image/color"
	"slices"
	"time"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// channelDrag is a channel, or a category with its channels, being dragged
// along the list of channels.
type channelDrag struct {
	id   backend.ID
	kind backend.ChannelKind
}

// MoveChannel moves a channel of the shown server into a category, after
// another channel of it or with none first.
func (m *Model) MoveChannel(u ggui.UI, channel, parent, after backend.ID) {
	guild := u.Peek(m.Guild)
	m.do("The channel was not moved", func(ctx context.Context, s backend.Session) error {
		return s.MoveChannel(ctx, guild, channel, parent, after)
	}, nil)
}

// alike is whether two kinds are ordered among each other: Discord keeps
// the channels to talk in under those to write in, and the categories
// apart.
func alike(a, b backend.ChannelKind) bool {
	if a == backend.KindCategory || b == backend.KindCategory {
		return a == b
	}
	return a.Speaks() == b.Speaks()
}

// dropSpot is where something dragged onto a row of the list would go: to
// the place of the channel or category ref, in the category parent. It goes
// before what it was dragged up to and after what it was dragged down to.
// The rows are those in the list, without threads. These are the rules of
// Discord's client, which takes a drop only where it leaves the kinds
// apart.
func dropSpot(rows []backend.Channel, moved, onto backend.ID) (ref, parent backend.ID, ok bool) {
	// The channels in no category are headed as if they were in one.
	rows = slices.Insert(slices.Clone(rows), 0, backend.Channel{Kind: backend.KindCategory})
	find := func(id backend.ID) int {
		return slices.IndexFunc(rows, func(c backend.Channel) bool { return c.ID == id })
	}
	from, to := find(moved), find(onto)
	if from < 1 || to < 1 {
		return 0, 0, false
	}
	kind, on := rows[from].Kind, rows[to]
	// near is the closest of the dragged one's kind from the row on, that
	// way.
	near := func(way int) (backend.ID, bool) {
		for i := to; i >= 0 && i < len(rows); i += way {
			if alike(rows[i].Kind, kind) {
				return rows[i].ID, true
			}
		}
		return 0, false
	}
	var next *backend.Channel
	if to+1 < len(rows) {
		next = &rows[to+1]
	}
	ends := next == nil || next.Kind == backend.KindCategory
	speaks := kind.Speaks()
	switch {
	case to == from, alike(kind, on.Kind) && (kind != backend.KindCategory || to < from):
		return on.ID, on.ParentID, true
	case kind == backend.KindCategory:
		// Down, onto the last row of a category: under all of it.
		ref, _ = near(-1)
		return ref, 0, to > from && ends && ref != moved
	case to < from && on.Kind == backend.KindCategory:
		// Up onto a category: to the end of the one over it.
		over := rows[to-1]
		ref, _ = near(1)
		switch {
		case over.Kind == backend.KindCategory:
			return ref, over.ID, true
		case alike(over.Kind, kind), speaks:
			return ref, over.ParentID, true
		}
		return 0, 0, false
	case to < from:
		// Up onto the other kind: only what is written in goes over what
		// is talked in, where none is between.
		ref, _ = near(1)
		over := rows[to-1]
		return ref, on.ParentID, !speaks && !over.Kind.Speaks()
	case on.Kind == backend.KindCategory:
		// Down onto a category: first in it.
		ref, _ = near(-1)
		return ref, on.ID, ends || alike(next.Kind, kind) || !speaks
	}
	// Down onto the other kind.
	ref, _ = near(-1)
	return ref, on.ParentID, speaks && (ends || next.Kind.Speaks())
}

// moveSpot puts what is at one place of a list at another.
func moveSpot(list []backend.Channel, moved, ref backend.ID) []backend.Channel {
	find := func(id backend.ID) int {
		return slices.IndexFunc(list, func(c backend.Channel) bool { return c.ID == id })
	}
	from, to := find(moved), find(ref)
	if from < 0 || to < 0 || from == to {
		return list
	}
	c := list[from]
	return slices.Insert(slices.Delete(slices.Clone(list), from, from+1), to, c)
}

// rearranged is the order of a server's channels after one was dropped
// where dropSpot says. It is nil where nothing changes.
func rearranged(channels []backend.Channel, moved, ref, parent backend.ID) []backend.Place {
	return reordered(channels, moved, parent, func(list []backend.Channel) []backend.Channel { return moveSpot(list, moved, ref) })
}

// sentTo is the order after a channel was put first or last of its kind in a
// category, or a category first or last of all. It is nil where nothing
// changes.
func sentTo(channels []backend.Channel, moved, parent backend.ID, last bool) []backend.Place {
	return reordered(channels, moved, parent, func(list []backend.Channel) []backend.Channel {
		if len(list) == 0 {
			return list
		}
		if last {
			return moveSpot(list, moved, list[len(list)-1].ID)
		}
		return moveSpot(list, moved, list[0].ID)
	})
}

// reordered is the order after move put a channel elsewhere among the
// channels, or a category among the categories.
func reordered(channels []backend.Channel, moved, parent backend.ID, move func([]backend.Channel) []backend.Channel) []backend.Place {
	var categories, rest []backend.Channel
	var was []backend.Place
	for _, c := range channels {
		switch c.Kind {
		case backend.KindThread:
			continue
		case backend.KindCategory:
			categories = append(categories, c)
		default:
			rest = append(rest, c)
		}
		was = append(was, backend.Place{ID: c.ID, Parent: c.ParentID})
	}
	if slices.ContainsFunc(categories, func(c backend.Channel) bool { return c.ID == moved }) {
		categories = move(categories)
	} else {
		rest = slices.Clone(move(rest))
		for i := range rest {
			if rest[i].ID == moved {
				rest[i].ParentID = parent
			}
		}
	}
	var out []backend.Place
	for _, in := range append([]backend.Channel{{}}, categories...) {
		if in.ID.Valid() {
			out = append(out, backend.Place{ID: in.ID})
		}
		for _, speaks := range []bool{false, true} {
			for _, c := range rest {
				if c.ParentID == in.ID && c.Kind.Speaks() == speaks {
					out = append(out, backend.Place{ID: c.ID, Parent: in.ID})
				}
			}
		}
	}
	if slices.Equal(out, was) {
		return nil
	}
	return out
}

// mayOrder is whether the account may move channels into a category of a
// server, or out of it, or with no category those in none.
func (m *Model) mayOrder(u ggui.UI, category backend.ID) bool {
	if !category.Valid() {
		return m.guildNow(u.Peek(m.Guild)).May.Has(backend.MayManageChannels)
	}
	return slices.ContainsFunc(u.Peek(m.Channels), func(c backend.Channel) bool { return c.ID == category && c.CanManage })
}

// spotOf is dropSpot for the shown list, for one who may do that. Before
// says that it goes over the row.
func (m *Model) spotOf(moved channelDrag, onto backend.ID) (ref, parent backend.ID, before, ok bool) {
	if m.listed == nil {
		return 0, 0, false, false
	}
	ggui.RunAction(func(u ggui.UI) {
		rows := m.listed(u)
		if ref, parent, ok = dropSpot(rows, moved.id, onto); !ok {
			return
		}
		ok = m.mayOrder(u, parent)
		at := func(id backend.ID) int {
			return slices.IndexFunc(rows, func(c backend.Channel) bool { return c.ID == id })
		}
		before = at(onto) <= at(moved.id)
	})
	return ref, parent, before, ok
}

// dropChannel puts a dragged channel or category where it was let go. One
// that was as open as the category it leaves may be made as open as the
// one it comes into, which is asked.
func (m *Model) dropChannel(u ggui.UI, moved channelDrag, onto backend.ID) {
	ref, parent, _, ok := m.spotOf(moved, onto)
	if !ok || m.session == nil {
		return
	}
	m.reorder(u, moved.id, parent, rearranged(m.session.Channels(u.Peek(m.Guild)), moved.id, ref, parent))
}

// reorder puts the channels of the shown server in another order, if it is
// one, after a channel came into the category parent.
func (m *Model) reorder(u ggui.UI, moved, parent backend.ID, order []backend.Place) {
	if order == nil {
		return
	}
	guild := u.Peek(m.Guild)
	save := func() {
		m.do("The channel was not moved", func(ctx context.Context, s backend.Session) error {
			return s.MoveChannels(ctx, guild, order)
		}, nil)
	}
	c, to, ask := m.unlike(u, moved, parent)
	if !ask {
		save()
		return
	}
	var shown ggui.OverlayHandle
	name := c.Name
	if !c.Kind.Speaks() {
		name = "#" + name
	}
	shown = modal{
		title: "Sync permissions?", width: 400, sure: true,
		under: widget.RichText(
			widget.Span("Would you like to sync "), widget.Span(name).Weight(ggui.WeightSemibold),
			widget.Span(" permissions with "), widget.Span(to.Name).Weight(ggui.WeightSemibold), widget.Span("?"),
		).Size(16).LineHeight(1.25).Color(subtleColor),
		stacked: true,
		buttons: []*ui.ButtonWidget{
			ui.Button("Keep Current Permissions", func(ggui.UI) { shown.Dismiss(); save() }).Secondary(),
			ui.Button("Sync Permissions", func(ggui.UI) {
				shown.Dismiss()
				for i := range order {
					order[i].Sync = order[i].ID == c.ID
				}
				save()
			}).Destructive(),
		},
	}.show(u)
}

// unlike is a channel and the category it comes into, and whether the two
// say otherwise who may do what where it said the same as the one it
// leaves.
func (m *Model) unlike(u ggui.UI, channel, parent backend.ID) (c, to backend.Channel, ask bool) {
	for _, o := range u.Peek(m.Channels) {
		switch o.ID {
		case channel:
			c = o
		case parent:
			to = o
		}
	}
	if !parent.Valid() || c.ParentID == parent || c.Kind == backend.KindCategory || !c.CanPermit || !to.CanPermit {
		return c, to, false
	}
	same := func(a, b backend.ID) bool {
		x, y := m.session.Overwrites(a), m.session.Overwrites(b)
		holds := func(in, all []backend.Overwrite) bool {
			return !slices.ContainsFunc(in, func(o backend.Overwrite) bool {
				return (o.Allow != 0 || o.Deny != 0) && !slices.ContainsFunc(all, func(p backend.Overwrite) bool {
					return p.ID == o.ID && p.Allow == o.Allow && p.Deny == o.Deny
				})
			})
		}
		return holds(x, y) && holds(y, x)
	}
	return c, to, !same(channel, parent) && (!c.ParentID.Valid() || same(channel, c.ParentID))
}

// dropLine is the line that shows where a drop would go, across the gap
// beside a row.
func dropLine(shade uint8) *widget.BoxWidget {
	return widget.EmptyBox().Height(4).Radius(2).Fill(dropFill).
		Shadow(ggui.ShadowStyle{Blur: 3, Color: color.NRGBA{A: shade}})
}

// dropMark is a line that shows where what is dragged would go, in the
// middle of the gap over a row or under it.
func dropMark(before bool) ggui.Widget {
	if before {
		return nudged(widget.Column(dropLine(0x66), widget.Spacer()).Stretch(), 0, -3)
	}
	return nudged(widget.Column(widget.Spacer(), dropLine(0x66)).Stretch(), 0, 3)
}

// fixedOrder is why a channel stays where it is, as a dialog that says so,
// or nil if it may be moved: only some of the channels are listed, or it is
// pinned over them.
func (m *Model) fixedOrder(c backend.Channel) ggui.Action {
	switch {
	case m.guildNow(c.GuildID).Follows:
		return func(u ggui.UI) {
			if !u.Peek(m.OrderTold) {
				m.orderDialog(u)
			}
		}
	case c.Top:
		return func(u ggui.UI) { m.pinnedDialog(u, c) }
	}
	return nil
}

// orderDialog says that channels are moved only where all are shown, and
// leads to where that is chosen.
func (m *Model) orderDialog(u ggui.UI) {
	var shown ggui.OverlayHandle
	never := ggui.State(false)
	leave := func(u ggui.UI) {
		shown.Dismiss()
		if u.Peek(never) {
			u.Set(m.OrderTold, true)
		}
	}
	shown = modal{
		title: "Trying to reorder channels?", width: 480, sure: true,
		under: widget.RichText(
			widget.Span("Turn on "), widget.Span("Show All Channels").Weight(ggui.WeightSemibold),
			widget.Span(" in your server menu. You can reorder channels when this view is enabled."),
		).Size(16).LineHeight(1.25).Color(subtleColor),
		beside: widget.Row(checkBox("Don't show again", never, nil), widget.Text("Don't show again").Size(16).LineHeight(1.25).Color(theme.MutedFg)).
			Gap(12).Align(widget.AlignCenter),
		buttons: []*ui.ButtonWidget{
			ui.Button("Cancel", leave).Secondary(),
			ui.Button("Take Me There", func(u ggui.UI) {
				leave(u)
				m.port.Post(ggui.SetTo(m.serverMenuOpen, true))
			}),
		},
	}.show(u)
}

// pinnedDialog says that a pinned channel is not moved, and unpins it.
func (m *Model) pinnedDialog(u ggui.UI, c backend.Channel) {
	var shown ggui.OverlayHandle
	shown = modal{
		title: "Trying to reorder a pinned channel?", width: 400, sure: true,
		under: widget.Text("Unpin this channel before reordering. Pinning is only for you, but channel order applies to everyone.").
			Size(16).LineHeight(1.25).Color(subtleColor),
		buttons: []*ui.ButtonWidget{
			ui.Button("Cancel", func(ggui.UI) { shown.Dismiss() }).Secondary(),
			ui.Button("Unpin Channel", func(ggui.UI) {
				shown.Dismiss()
				m.pinChannel(c, false)
			}),
		},
	}.show(u)
}

// channelZone makes the row of a channel, or a category's heading, something
// to drag, for one who may move channels there, and a place to drop
// another. What is not of the dragged one's kind is dim meanwhile.
func channelZone(m *Model, c backend.Channel, row ggui.Widget) ggui.Widget {
	if c.Kind == backend.KindThread {
		return row
	}
	may := c.CanManage
	if c.Kind != backend.KindCategory {
		ggui.RunAction(func(u ggui.UI) { may = m.mayOrder(u, c.ParentID) })
	}
	if !may {
		return row
	}
	if why := m.fixedOrder(c); why != nil {
		// Nothing takes this, and nothing is seen of it: what is dragged
		// stays, and it is said why.
		return widget.DragSource(row, struct{}{}).Preview(ggui.Empty()).OnDragStart(func() { m.port.Post(why) })
	}
	over := m.chanOver
	self := channelDrag{c.ID, c.Kind}
	dimmed := ggui.Map(m.chanHeld, func(held channelDrag) float64 {
		if held.id.Valid() && c.Kind != backend.KindCategory && !alike(held.kind, c.Kind) {
			return .3
		}
		return 1
	})
	source := widget.DragSource(ggui.Widget(widget.Opacity(row, 1).BindOpacity(dimmed)), self).
		OnDragStart(func() { ggui.RunAction(ggui.SetTo(m.chanHeld, self)) }).
		OnDragEnd(func(bool) {
			ggui.RunAction(func(u ggui.UI) {
				u.Set(m.chanHeld, channelDrag{})
				u.Set(over, 0)
			})
		})
	zone := widget.DropZone(source, func(d widget.Dropped[channelDrag]) {
		ggui.RunAction(func(u ggui.UI) {
			u.Set(over, 0)
			m.dropChannel(u, d.Value, c.ID)
		})
	}).OnHover(func(on bool) {
		ggui.RunAction(func(u ggui.UI) {
			if on {
				u.Set(over, c.ID)
			} else if u.Peek(over) == c.ID {
				u.Set(over, 0)
			}
		})
	})
	mark := ggui.View(ggui.Combine(over, m.chanHeld, func(at backend.ID, held channelDrag) int {
		if at != c.ID || !held.id.Valid() {
			return 0
		}
		switch _, _, before, ok := m.spotOf(held, c.ID); {
		case !ok:
			return 0
		case before:
			return -1
		}
		return 1
	}), func(side int) ggui.Widget {
		if side == 0 {
			return ggui.Empty()
		}
		return dropMark(side < 0)
	})
	return widget.Stack(zone).Over(mark, ggui.EdgeInsets{})
}

// How near an edge of the list a drag scrolls it, and how fast, in pixels
// a second.
const (
	dragEdge  = 24.0
	dragSpeed = 480.0
)

// dragEdges scroll the list while a channel is held near its top or its
// bottom. What is under them is still dropped on.
func dragEdges(s *waitScroll, list ggui.Widget) ggui.Widget {
	edge := func(way float64) ggui.Widget {
		var last time.Time
		// A zone that refuses is asked every frame a drag is over it, and
		// passed over for the row beneath.
		return widget.DropZone(widget.EmptyBox().Height(dragEdge), func(widget.Dropped[channelDrag]) {}).
			Accept(func(channelDrag) bool {
				now := ggui.FrameTime()
				passed := now.Sub(last).Seconds()
				if passed > .1 {
					passed = 1.0 / 60
				}
				last = now
				ggui.RunAction(func(u ggui.UI) { s.to.JumpTo(max(0, u.Peek(s.offset)+way*dragSpeed*passed)) })
				return false
			})
	}
	return widget.Stack(list).
		Over(widget.Align(widget.Column(edge(-1)).Stretch()).Top(), ggui.EdgeInsets{Top: s.cover}).
		Over(widget.Align(widget.Column(edge(1)).Stretch()).Bottom())
}

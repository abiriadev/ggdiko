package app

import (
	"context"
	"image/color"
	"slices"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// channelDrag is a channel being dragged along the list of channels.
type channelDrag struct{ id backend.ID }

// channelHover is where a dragged channel is over the list right now.
type channelHover struct {
	id    backend.ID
	where railDrop
}

// MoveChannel moves a channel of the shown server into a category, after
// another channel of it or with none first.
func (m *Model) MoveChannel(u ggui.UI, channel, parent, after backend.ID) {
	guild := u.Peek(m.Guild)
	m.do("The channel was not moved", func(ctx context.Context, s backend.Session) error {
		return s.MoveChannel(ctx, guild, channel, parent, after)
	}, nil)
}

// channelTarget is where a channel dropped on another goes: into that
// one's category, after it, or dropped on its upper half after the one
// before it. Dropped on a category it goes first in it.
func channelTarget(channels []backend.Channel, moved, onto backend.ID, before bool) (parent, after backend.ID, ok bool) {
	at := slices.IndexFunc(channels, func(c backend.Channel) bool { return c.ID == onto })
	if at < 0 || moved == onto || channels[at].Kind == backend.KindThread {
		return 0, 0, false
	}
	to := channels[at]
	if to.Kind == backend.KindCategory {
		return to.ID, 0, true
	}
	if !before {
		return to.ParentID, to.ID, true
	}
	for _, c := range slices.Backward(channels[:at]) {
		if c.ParentID == to.ParentID && c.ID != moved && c.Kind != backend.KindThread && c.Kind != backend.KindCategory {
			return to.ParentID, c.ID, true
		}
	}
	return to.ParentID, 0, true
}

// dropLine is the line that shows where a drop would go, across the gap
// beside a row.
func dropLine(shade uint8) *widget.BoxWidget {
	return widget.EmptyBox().Height(4).Radius(2).Fill(dropFill).
		Shadow(ggui.ShadowStyle{Blur: 3, Color: color.NRGBA{A: shade}})
}

// channelDropMark shows where a channel would go: above the row, or under it,
// as it does for a category, which it would be the first of.
func channelDropMark(where railDrop) ggui.Widget {
	if where == dropBefore {
		return nudged(widget.Column(dropLine(0x66), widget.Spacer()).Stretch(), 0, -2)
	}
	return nudged(widget.Column(widget.Spacer(), dropLine(0x66)).Stretch(), 0, 2)
}

// channelZone makes a channel's row something to drag, for one who may
// change the channel, and a place to drop another: on its upper half to
// go before it, on its lower after. A category's heading takes a channel
// into the category.
func channelZone(m *Model, c backend.Channel, row ggui.Widget) ggui.Widget {
	if !c.CanManage || c.Kind == backend.KindThread {
		return row
	}
	over := m.chanOver
	where := func(d widget.Dropped[channelDrag]) railDrop {
		switch {
		case c.Kind == backend.KindCategory:
			return dropInto
		case d.Before():
			return dropBefore
		}
		return dropAfter
	}
	var inner ggui.Widget = row
	if c.Kind != backend.KindCategory {
		inner = widget.DragSource(row, channelDrag{c.ID})
	}
	zone := widget.DropZone(inner, func(d widget.Dropped[channelDrag]) {
		ggui.RunAction(func(u ggui.UI) {
			u.Set(over, channelHover{})
			if parent, after, ok := channelTarget(u.Peek(m.Channels), d.Value.id, c.ID, where(d) == dropBefore); ok {
				m.MoveChannel(u, d.Value.id, parent, after)
			}
		})
	}).Accept(func(v channelDrag) bool { return v.id != c.ID }).OnOver(func(d widget.Dropped[channelDrag]) {
		ggui.RunAction(ggui.SetTo(over, channelHover{c.ID, where(d)}))
	}).OnHover(func(on bool) {
		if on {
			return
		}
		ggui.RunAction(func(u ggui.UI) {
			if u.Peek(over).id == c.ID {
				u.Set(over, channelHover{})
			}
		})
	})
	at := ggui.Map(over, func(h channelHover) int {
		if h.id != c.ID {
			return -1
		}
		return int(h.where)
	})
	mark := ggui.View(at, func(w int) ggui.Widget {
		if w < 0 {
			return ggui.Empty()
		}
		return channelDropMark(railDrop(w))
	})
	return widget.Stack(zone).Over(mark, ggui.EdgeInsets{})
}

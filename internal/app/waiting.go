package app

import (
	"image/color"
	"slices"
	"strings"
	"unicode"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// waiting is a row of a list with something in it for the account to
// read: where it is in the list, and whether that mentions the account.
type waiting struct {
	top, bottom float64
	mention     bool
}

// unseen are the nearest rows that wait above what is in view and below
// it, one that mentions the account before any other.
type unseen struct {
	above, below       waiting
	anyAbove, anyBelow bool
}

// outOfView finds them for a view of height at offset, whose first cover
// are under something else.
func outOfView(rows []waiting, offset, height, cover float64) unseen {
	var out unseen
	if height <= 0 {
		return out
	}
	for _, w := range rows {
		switch {
		case w.bottom <= offset+cover:
			// The last is the nearest.
			if !out.anyAbove || w.mention || !out.above.mention {
				out.above, out.anyAbove = w, true
			}
		case w.top >= offset+height:
			if !out.anyBelow || w.mention && !out.below.mention {
				out.below, out.anyBelow = w, true
			}
		}
	}
	return out
}

// waitScroll is a scrolled list that says, over its edges, that something
// waits out of view. A tap goes there.
type waitScroll struct {
	offset *ggui.StateValue[float64]
	size   *ggui.StateValue[ggui.Size]
	to     widget.ScrollController
	// words are what it says, cover how much of its top is under a header,
	// and foot the room under the lower one.
	words       string
	cover, foot float64
}

func newWaitScroll(words string, offset *ggui.StateValue[float64]) *waitScroll {
	return &waitScroll{words: words, offset: offset, size: ggui.State(ggui.Size{})}
}

// over puts what is said over list, whose waiting rows are rows.
func (s *waitScroll) over(list *widget.ScrollWidget, rows ggui.Source[[]waiting]) ggui.Widget {
	at := ggui.Derived(func(r ggui.Read) unseen {
		return outOfView(r.Get(rows), r.Get(s.offset), r.Get(s.size).H, s.cover)
	})
	bar := func(any func(unseen) bool, which func(unseen) waiting, name string) ggui.Widget {
		return ggui.If(ggui.Map(at, any), func() ggui.Widget {
			return ggui.View(ggui.Map(at, func(u unseen) bool { return which(u).mention }), func(mention bool) ggui.Widget {
				look, high := waitBar, 26.0
				shade := ggui.ShadowStyle{Offset: ggui.Pt(0, 2), Blur: 6, Color: color.NRGBA{0, 0, 0, 0x3d}}
				if mention {
					look, high = waitBarMention, 24
					shade = ggui.ShadowStyle{Offset: ggui.Pt(0, 4), Blur: 8, Color: color.NRGBA{0, 0, 0, 0x29}}
				}
				text := widget.Text(s.words).Size(12).LineHeight(16.0 / 12).Weight(ggui.WeightSemibold).NoWrap()
				jump := ui.ButtonWith(text, func(u ggui.UI) {
					// The row comes to the middle.
					w := which(u.Peek(at))
					s.to.ScrollTo((w.top + w.bottom - u.Peek(s.size).H) / 2)
				}).Variant(look).Pad(0).Radius(12).Name(name)
				return widget.Box(widget.Column(widget.Expanded(jump)).Stretch()).Height(high).
					Radius(12).Shadow(shade)
			})
		})
	}
	above := bar(func(u unseen) bool { return u.anyAbove }, func(u unseen) waiting { return u.above }, "Unread above")
	below := bar(func(u unseen) bool { return u.anyBelow }, func(u unseen) waiting { return u.below }, "Unread below")
	return widget.Stack(widget.Measured(sideScroll(list.Controller(&s.to).BindOffset(s.offset)), s.size)).
		Over(widget.Align(widget.Column(above).Stretch()).Top(), ggui.EdgeInsets{Left: 8, Right: 8, Top: 8 + s.cover}).
		Over(widget.Align(widget.Column(below).Stretch()).Bottom(), ggui.EdgeInsets{Left: 8, Right: 8, Bottom: 8 + s.foot})
}

var (
	waitBar = buttonLook("wait-bar", func(t *theme.Theme) ui.ButtonStyle {
		return ui.ButtonStyle{Fill: overlayFill, Hover: overlayFill, Border: t.InputBorder, Label: strongColor, HoverLabel: strongColor}
	})
	waitBarMention = buttonLook("wait-bar-mention", func(*theme.Theme) ui.ButtonStyle {
		return ui.ButtonStyle{Fill: badgeFill, Hover: badgeFill, Label: color.White, HoverLabel: color.White}
	})
)

// waitingRows are the channels that wait in a list that begins under lead.
func waitingRows(rows ggui.Source[[]sideRow], h rowHeights[sideRow], lead ggui.Source[ggui.Size]) ggui.Source[[]waiting] {
	return ggui.Derived(func(r ggui.Read) []waiting {
		var out []waiting
		over, items := r.Get(lead).H, r.Get(rows)
		if over == 0 {
			return nil // not laid out yet
		}
		for i, top := range h.tops(items)[:len(items)] {
			row := items[i]
			if c := row.channel; row.part == sideNone && !row.talker.User.ID.Valid() && c.Kind != backend.KindCategory && (c.Mentions > 0 || c.Unread && !c.Muted && !c.Kind.Speaks()) {
				out = append(out, waiting{over + top, over + top + h.of(row), c.Mentions > 0})
			}
		}
		return out
	}).WithEqual(slices.Equal)
}

// waitingGuilds are the entries of the rail that mention the account.
func (m *Model) waitingGuilds() ggui.Source[[]waiting] {
	return ggui.Derived(func(r ggui.Read) []waiting {
		var out []waiting
		y, gap := 0.0, m.shape.railGap()
		add := func(size float64, mentions int) {
			if mentions > 0 {
				out = append(out, waiting{y, y + size, true})
			}
			y += size + gap
		}
		add(guildIconSize, r.Get(m.HomeUnread))
		y += 1 + gap // the line under it
		open := r.Get(m.OpenFolders)
		for _, e := range railEntries(r.Get(m.Guilds)) {
			mentions := 0
			for _, g := range e.guilds {
				mentions += g.Mentions
			}
			switch {
			case e.folder.ID == 0:
				add(guildIconSize, mentions)
			case !slices.Contains(open, e.folder.ID):
				add(folderSize, mentions)
			default:
				y += folderSize + 4
				for _, g := range e.guilds {
					add(guildIconSize, g.Mentions)
				}
				y += 4
			}
		}
		return out
	}).WithEqual(slices.Equal)
}

// shownRow is where the shown row of a list is, once both are there.
type shownRow struct {
	key         string
	top, bottom float64
	height      float64
}

// followShown keeps the shown row of a list in view: as another is shown,
// the list is scrolled no more than that takes, and to its top where the
// shown page has no row in it. A list that is come back to, kept, stays as
// it was left. cover is how much of its top is under a header.
func followShown(list ggui.Widget, rows ggui.Source[[]sideRow], h rowHeights[sideRow], shown ggui.Source[string],
	lead, view ggui.Source[ggui.Size], offset *ggui.StateValue[float64], cover float64, kept, home bool) ggui.Widget {
	const pad = 8
	at := ggui.Derived(func(r ggui.Read) shownRow {
		key, over, height := r.Get(shown), r.Get(lead).H, r.Get(view).H
		if over == 0 || height == 0 {
			return shownRow{}
		}
		items := r.Get(rows)
		i := slices.IndexFunc(items, func(row sideRow) bool { return row.key() == key })
		if i < 0 {
			if home && !strings.ContainsFunc(key, unicode.IsLetter) {
				return shownRow{} // a conversation that is not listed yet
			}
			return shownRow{key: key}
		}
		top := over + h.tops(items)[i]
		return shownRow{key, top, top + h.of(items[i]), height}
	}).WithEqual(func(a, b shownRow) bool { return a.key == b.key && (a.height == 0) == (b.height == 0) })
	last := ""
	return ggui.Component(func(b ggui.Build) ggui.Widget {
		b.Watch(at, func(u ggui.UI, s shownRow) ggui.Cleanup {
			if s.key == "" || s.key == last {
				return nil
			}
			last = s.key
			if kept {
				kept = false
				return nil
			}
			now := u.Peek(offset)
			switch {
			case s.height == 0 && home:
				u.Set(offset, 0)
			case s.height == 0:
			case s.top-pad-cover < now:
				u.Set(offset, max(0, s.top-pad-cover))
			case s.bottom+pad > now+s.height:
				u.Set(offset, s.bottom+pad-s.height)
			}
			return nil
		})
		return list
	})
}

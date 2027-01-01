package app

import (
	"context"
	"slices"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/emoji"
)

// keptExpressions are the emoji and stickers the account keeps, and known
// whether they were read.
type keptExpressions struct {
	known bool
	backend.Expressions
}

// pointedAt is an emoji or a sticker under the pointer, if any.
type pointedAt struct {
	emoji   backend.Emoji
	sticker backend.Sticker
}

// keyOf is what an emoji is kept under: its ID, or the first name of a
// Unicode one, whatever its tone.
func keyOf(e backend.Emoji) string {
	if e.ID.Valid() {
		return e.ID.String()
	}
	plain, ok := emoji.Untoned(e.Name)
	if !ok {
		return ""
	}
	return plain.Codes[0]
}

// loadKept reads the favorites anew. What is read while one is changed may
// not have that yet, and is read again.
func (m *Model) loadKept(ggui.UI) {
	var got backend.Expressions
	asked := m.keptEver
	m.attempt(func(ctx context.Context, s backend.Session) (err error) {
		got, err = s.FavoriteExpressions(ctx)
		return err
	}, func(u ggui.UI, err error) {
		switch {
		case err != nil:
			// Nobody asked for them by name: the pickers go without.
		case m.keptEver != asked:
			if m.keptOnWay == 0 {
				m.loadKept(u)
			}
		default:
			u.Set(m.Kept, keptExpressions{true, got})
		}
	})
}

// wantKept reads the favorites where that was not done.
func (m *Model) wantKept(u ggui.UI) {
	if !u.Peek(m.Kept).known {
		m.loadKept(u)
	}
}

func (m *Model) changeKept(u ggui.UI, what string, now func(backend.Expressions) backend.Expressions, tell func(context.Context, backend.Session) error) {
	old := u.Peek(m.Kept)
	u.Set(m.Kept, keptExpressions{old.known, now(old.Expressions)})
	m.keptOnWay++
	m.keptEver++
	m.attempt(tell, func(u ggui.UI, err error) {
		m.keptOnWay--
		if err != nil {
			m.complain(u, "Your favorite "+what+" were not changed", err)
		}
		if m.keptOnWay == 0 && (err != nil || !u.Peek(m.Kept).known) {
			m.loadKept(u)
		}
	})
}

// KeepEmoji adds an emoji to the favorites, or takes it out.
func (m *Model) KeepEmoji(u ggui.UI, e backend.Emoji, keep bool) {
	key := keyOf(e)
	if key == "" {
		return
	}
	m.changeKept(u, "emoji", func(x backend.Expressions) backend.Expressions {
		x.Emoji = backend.Kept(x.Emoji, key, keep)
		return x
	}, func(ctx context.Context, s backend.Session) error { return s.KeepEmoji(ctx, key, keep) })
}

// KeepSticker does so with a sticker.
func (m *Model) KeepSticker(u ggui.UI, st backend.Sticker, keep bool) {
	m.changeKept(u, "stickers", func(x backend.Expressions) backend.Expressions {
		x.Stickers = backend.Kept(x.Stickers, st.ID, keep)
		return x
	}, func(ctx context.Context, s backend.Session) error { return s.KeepSticker(ctx, st.ID, keep) })
}

func (m *Model) keepsEmoji(u ggui.UI, e backend.Emoji) bool {
	return slices.Contains(u.Peek(m.Kept).Emoji, keyOf(e))
}

// keepEntry is the entry of a menu that makes an emoji or a sticker a
// favorite, or no longer one.
func (m *Model) keepEntry(at pointedAt) []ui.MenuEntry {
	var kept keptExpressions
	ggui.RunAction(func(u ggui.UI) { kept = u.Peek(m.Kept) })
	what, on, act := "", false, func(ggui.UI, bool) {}
	switch {
	case at.sticker.ID.Valid():
		what, on = "Sticker", slices.Contains(kept.Stickers, at.sticker.ID)
		act = func(u ggui.UI, keep bool) { m.KeepSticker(u, at.sticker, keep) }
	case at.emoji.Name != "" && keyOf(at.emoji) != "":
		what, on = "Emoji", slices.Contains(kept.Emoji, keyOf(at.emoji))
		act = func(u ggui.UI, keep bool) { m.KeepEmoji(u, at.emoji, keep) }
	default:
		return nil
	}
	if on {
		return []ui.MenuEntry{ui.MenuItem("Unfavorite "+what, func(u ggui.UI) { act(u, false) }).Leading(lucide.Star.Icon().Size(menuIcon))}
	}
	return []ui.MenuEntry{ui.MenuItem("Favorite "+what, func(u ggui.UI) { act(u, true) }).Leading(glyph("star", menuIcon))}
}

// pointable is an emoji or a sticker of a message, whose menu offers to keep
// it where the pointer is over it.
func (m *Model) pointable(at pointedAt, w ggui.Widget) ggui.Widget {
	return widget.Within(w).OnHover(func(over bool) {
		if over {
			m.pointed = at
			ggui.RunAction(m.wantKept)
		} else if m.pointed == at {
			m.pointed = pointedAt{}
		}
	})
}

// keptEmoji are the favorite emoji, of those there are here.
func keptEmoji(keys []string, custom []emojiGroup) []pickerEmoji {
	var out []pickerEmoji
	for _, key := range keys {
		if e, ok := emojiCalled(key, custom); ok {
			out = append(out, e)
		}
	}
	return out
}

// keptStickers are the favorite stickers, of those there are here.
func keptStickers(ids []backend.ID, shelves []stickerShelf) stickerShelf {
	out := stickerShelf{name: favored, kept: true}
	for _, id := range ids {
		for _, sh := range shelves {
			if at := slices.IndexFunc(sh.stickers, func(st backend.Sticker) bool { return st.ID == id }); at >= 0 {
				out.stickers = append(out.stickers, sh.stickers[at])
				if sh.locked {
					out.shut = append(out.shut, id)
				}
			}
		}
	}
	return out
}

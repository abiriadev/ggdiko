package app

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

const (
	// stickerSize is a sticker in a message, and stickerCell one in the
	// picker.
	stickerSize    = 160.0
	stickerCell    = 100.0
	stickerColumns = 3
	gifColumns     = 2
	gifHeight      = 110.0
	// searchDelay is how long typing must rest before a search is sent.
	searchDelay = 350 * time.Millisecond
)

// SendSticker sends a sticker to the open channel, as an answer if one
// was being written. The draft stays as it is.
func (m *Model) SendSticker(u ggui.UI, st backend.Sticker) {
	m.deliver(u, backend.Outgoing{Sticker: st.ID}, "")
}

// SendGIF sends a GIF the same way.
func (m *Model) SendGIF(u ggui.UI, g backend.GIF) {
	m.deliver(u, backend.Outgoing{Content: g.URL}, "")
}

// stickerView draws a sticker, or names one that cannot be drawn.
func stickerView(st backend.Sticker, size float64) ggui.Widget {
	named := widget.Box(widget.Center(widget.Column(
		lucide.Sticker.Icon().Size(24).Color(theme.MutedFg),
		ui.Caption(st.Name),
	).Gap(4).Align(widget.AlignCenter))).Size(size, size).Radius(8).Fill(theme.Muted)
	if st.URL == "" {
		return named
	}
	if st.Lottie {
		return lottieView(st, size, named)
	}
	return widget.AsyncImage(st.URL).Loader(loadImage).Size(size, size).Fit(ggui.FitContain).Alt(st.Name).
		Placeholder(widget.EmptyBox().Size(size, size)).Fallback(named)
}

// justItsPicture reports whether a message's text is only the address of
// the picture under it, which then need not be read.
func justItsPicture(msg backend.Message) bool {
	return len(msg.Embeds) == 1 && msg.Embeds[0].URL != "" && msg.Embeds[0].URL == strings.TrimSpace(msg.Content) &&
		msg.Embeds[0].Image.URL != "" && msg.Embeds[0].Equal(backend.Embed{
		URL: msg.Embeds[0].URL, Image: msg.Embeds[0].Image, Video: msg.Embeds[0].Video, Color: msg.Embeds[0].Color,
	})
}

// found is what a picker shows: what was asked for, or why it is not there.
type found[T any] struct {
	list []T
	note string
}

func foundOf[T any](list []T, err error, none string) found[T] {
	switch {
	case err != nil:
		return found[T]{note: "Could not be loaded: " + err.Error()}
	case len(list) == 0:
		return found[T]{note: none}
	}
	return found[T]{list: list}
}

// pictureGrid lays out what was found in rows of cells, or says the note.
func pictureGrid[T any](src ggui.Source[found[T]], columns int, height float64, cell func(T) ggui.Widget) ggui.Widget {
	return widget.Box(ggui.View(src, func(f found[T]) ggui.Widget {
		if f.note != "" {
			return widget.Center(ui.Caption(f.note))
		}
		var rows [][]T
		for at := 0; at < len(f.list); at += columns {
			rows = append(rows, f.list[at:min(at+columns, len(f.list))])
		}
		at := make([]int, len(rows))
		for i := range at {
			at[i] = i
		}
		// Only the rows in sight are made, and so only their pictures loaded.
		return widget.Scroll(widget.VirtualList(ggui.State(at), func(i int) string { return strconv.Itoa(i) },
			func(_ ggui.Build, _ string, row ggui.Source[int]) ggui.Widget {
				return ggui.View(row, func(i int) ggui.Widget {
					cells := make([]ggui.Widget, columns)
					for c := range cells {
						cells[c] = widget.Expanded(ggui.Empty())
						if c < len(rows[i]) {
							cells[c] = widget.Expanded(cell(rows[i][c]))
						}
					}
					return widget.Padding(widget.Row(cells...).Gap(8), 0, 0, 8, 0)
				})
			}).ItemExtent(height + 8))
	})).Height(pickerHeight)
}

// stickerPicker shows the stickers of the open server. Those of others
// are for accounts that pay.
func stickerPicker(m *Model, pick func(ggui.UI, backend.Sticker)) ggui.Widget {
	return ggui.Component(func(b ggui.Build) ggui.Widget {
		list := ggui.State(found[backend.Sticker]{note: "Loading..."}).WithEqual(never[found[backend.Sticker]])
		b.Watch(m.Guild, func(u ggui.UI, guild backend.ID) ggui.Cleanup {
			s := m.session
			if s == nil {
				return nil
			}
			return u.Async(guild, s.Stickers, func(u ggui.UI, got []backend.Sticker, err error) {
				u.Set(list, foundOf(got, err, "This place has no stickers."))
			})
		})
		return widget.Box(widget.Column(
			ui.Caption("Stickers of This Server"),
			pictureGrid(list, stickerColumns, stickerCell, func(st backend.Sticker) ggui.Widget {
				return ui.ButtonWith(widget.Center(stickerView(st, stickerCell-12)), func(u ggui.UI) { pick(u, st) }).
					Ghost().Pad(6).Name("Sticker " + st.Name)
			}),
		).Gap(8).Stretch()).Width(pickerWidth)
	})
}

// gifPicker searches for GIFs, showing the popular ones at first.
func gifPicker(m *Model, pick func(ggui.UI, backend.GIF)) ggui.Widget {
	return ggui.Component(func(b ggui.Build) ggui.Widget {
		query := ggui.State("")
		list := ggui.State(found[backend.GIF]{note: "Loading..."}).WithEqual(never[found[backend.GIF]])
		b.Watch(query, func(u ggui.UI, q string) ggui.Cleanup {
			s := m.session
			if s == nil {
				return nil
			}
			return u.Async(strings.TrimSpace(q), func(ctx context.Context, q string) ([]backend.GIF, error) {
				if q != "" {
					select {
					case <-ctx.Done():
						return nil, ctx.Err()
					case <-time.After(searchDelay):
					}
				}
				return s.GIFs(ctx, q)
			}, func(u ggui.UI, got []backend.GIF, err error) {
				u.Set(list, foundOf(got, err, "No GIFs found."))
			})
		})
		return widget.Box(widget.Column(
			ui.TextField(query).Placeholder("Search GIFs").Name("Search GIFs"),
			pictureGrid(list, gifColumns, gifHeight, func(g backend.GIF) ggui.Widget {
				picture := widget.AsyncImage(g.Preview.URL).Loader(loadImage).Height(gifHeight).Fit(ggui.FitCover).Alt(g.Title).
					Placeholder(widget.EmptyBox().Height(gifHeight).Fill(theme.Muted)).
					Fallback(widget.Box(widget.Center(ui.Caption(g.Title))).Height(gifHeight).Fill(theme.Muted))
				return ui.ButtonWith(widget.Box(picture).Height(gifHeight).Radius(8).Clip(), func(u ggui.UI) { pick(u, g) }).
					Ghost().Pad(0).Radius(8).Name("GIF " + g.Title)
			}),
		).Gap(8).Stretch()).Width(pickerWidth)
	})
}

// never has a state take every value it is set to: what the pickers find
// cannot be compared.
func never[T any](_, _ T) bool { return false }

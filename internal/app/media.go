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
	stickerCell    = 98.0
	stickerColumns = 4
	gifColumns     = 2
	gifWidth       = 230.0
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
func pictureGrid[T any](src ggui.Source[found[T]], columns int, height, gap float64, cell func(T) ggui.Widget) ggui.Widget {
	return ggui.View(src, func(f found[T]) ggui.Widget {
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
					return widget.Padding(widget.Row(cells...).Gap(gap), 0, 0, gap, 0)
				})
			}).ItemExtent(height + gap))
	})
}

// stickerPicker is the tab stickers are chosen from: those of the open
// server, to search by name, with the one the pointer is over at the foot.
// Those of other servers are for accounts that pay.
func stickerPicker(m *Model, pick func(ggui.UI, backend.Sticker)) ggui.Widget {
	return ggui.Component(func(b ggui.Build) ggui.Widget {
		query := ggui.State("")
		all := ggui.State(found[backend.Sticker]{note: "Loading..."}).WithEqual(never[found[backend.Sticker]])
		over := ggui.State(backend.Sticker{})
		// from is the server of each sticker that is not the shown one's.
		from := ggui.State(map[backend.ID]string{}).WithEqual(never[map[backend.ID]string])
		b.Watch(m.Guild, func(u ggui.UI, guild backend.ID) ggui.Cleanup {
			s := m.session
			if s == nil {
				return nil
			}
			return u.Async(guild, s.Stickers, func(u ggui.UI, got []backend.Sticker, err error) {
				// With Nitro the stickers of the other servers follow.
				if err == nil && s.Premium() {
					names := map[backend.ID]string{}
					for _, set := range s.StickerSets() {
						if set.Guild == guild {
							continue
						}
						for _, st := range set.Stickers {
							names[st.ID] = set.Name
						}
						got = append(got, set.Stickers...)
					}
					u.Set(from, names)
				}
				u.Set(all, foundOf(got, err, "This place has no stickers."))
			})
		})
		list := ggui.Derived(func(r ggui.Read) found[backend.Sticker] {
			f, q := r.Get(all), strings.ToLower(strings.TrimSpace(r.Get(query)))
			if q == "" || f.note != "" {
				return f
			}
			var hits []backend.Sticker
			for _, st := range f.list {
				if strings.Contains(strings.ToLower(st.Name), q) {
					hits = append(hits, st)
				}
			}
			return foundOf(hits, nil, "No stickers found.")
		}).WithEqual(never[found[backend.Sticker]])
		place := ggui.Map(m.Guild, func(id backend.ID) string { return m.guildNow(id).Name })
		foot := ggui.View(over, func(st backend.Sticker) ggui.Widget {
			if st.Name == "" {
				return pickerInspector(lucide.Sticker.Icon().Size(24).Color(theme.MutedFg), "Pick a sticker", "")
			}
			named := ggui.Combine(place, from, func(name string, others map[backend.ID]string) string {
				if other := others[st.ID]; other != "" {
					return other
				}
				return name
			})
			return ggui.View(named, func(name string) ggui.Widget { return pickerInspector(stickerView(st, 28), st.Name, name) })
		})
		return widget.Column(
			pickerSearch(query, "Search stickers", "Find the perfect sticker"),
			widget.Padding(ggui.View(place, func(name string) ggui.Widget {
				if name == "" {
					name = "This Server"
				}
				return pickerHeading(lucide.Sticker.Icon(), name)
			}), 0, 16, 8, 16),
			widget.Expanded(widget.Padding(pictureGrid(list, stickerColumns, stickerCell, 12, func(st backend.Sticker) ggui.Widget {
				return widget.Within(
					ui.ButtonWith(widget.Center(stickerView(st, stickerCell-8)), func(u ggui.UI) { pick(u, st) }).
						Ghost().Pad(4).Radius(4).Name("Sticker " + st.Name),
				).OnHover(func(on bool) {
					if on {
						ggui.RunAction(ggui.SetTo(over, st))
					}
				})
			}), 0, 8, 0, 16)),
			ui.Divider(),
			foot,
		).Stretch()
	})
}

// gifPicker is the tab GIFs are searched in, showing the popular ones at
// first.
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
		return widget.Column(
			pickerSearch(query, "Search GIFs", "Search GIFs"),
			widget.Expanded(widget.Box(widget.Padding(pictureGrid(list, gifColumns, gifHeight, 12, func(g backend.GIF) ggui.Widget {
				picture := widget.AsyncImage(g.Preview.URL).Loader(loadImage).Size(gifWidth, gifHeight).Fit(ggui.FitCover).Alt(g.Title).
					Placeholder(widget.EmptyBox().Size(gifWidth, gifHeight).Fill(theme.Muted)).
					Fallback(widget.Box(widget.Center(ui.Caption(g.Title))).Size(gifWidth, gifHeight).Fill(theme.Muted))
				return ui.ButtonWith(widget.Box(picture).Size(gifWidth, gifHeight).Radius(5).Clip(), func(u ggui.UI) { pick(u, g) }).
					Ghost().Pad(0).Radius(5).Name("GIF " + g.Title)
			}), 12, 4, 0, 12)).Fill(theme.Bg)),
		).Stretch()
	})
}

// never has a state take every value it is set to: what the pickers find
// cannot be compared.
func never[T any](_, _ T) bool { return false }

package app

import (
	"context"
	"maps"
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
	draw := func(plays bool) ggui.Widget {
		if st.Lottie {
			return lottieView(st, size, named, !plays)
		}
		load := loadImage
		if !plays {
			load = loadStill
		}
		return widget.AsyncImage(st.URL).Loader(load).Size(size, size).Fit(ggui.FitContain).Alt(st.Name).
			Placeholder(widget.EmptyBox().Size(size, size)).Fallback(named)
	}
	switch moves().Stickers {
	case backend.AnimateTouched:
		return touched(draw)
	case backend.AnimateNever:
		return draw(false)
	}
	return draw(true)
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

// stickerShelf is the stickers of one server, as the picker heads them.
type stickerShelf struct {
	guild      backend.ID
	name, icon string
	stickers   []backend.Sticker
}

// stickerRow is one row of the sticker picker: the heading of a server's
// stickers, or some of them.
type stickerRow struct {
	Key        string
	Heading    bool
	Name, Icon string
	Folded     bool
	Stickers   []backend.Sticker
}

// stickerPicker is the tab stickers are chosen from: those of the open
// server, to search by name, with the one the pointer is over at the foot.
// Those of other servers are for accounts that pay; each server's are
// under its picture and name, with the servers down a rail, as in Discord.
func stickerPicker(m *Model, pick func(ggui.UI, backend.Sticker)) ggui.Widget {
	return ggui.Component(func(b ggui.Build) ggui.Widget {
		type shelves struct {
			note string
			list []stickerShelf
		}
		query := ggui.State("")
		all := ggui.State(shelves{note: "Loading..."}).WithEqual(never[shelves])
		over := ggui.State(backend.Sticker{})
		folded := ggui.State(map[string]bool(nil)).WithEqual(maps.Equal[map[string]bool])
		b.Watch(m.Guild, func(u ggui.UI, guild backend.ID) ggui.Cleanup {
			s := m.session
			if s == nil {
				return nil
			}
			return u.Async(guild, s.Stickers, func(u ggui.UI, got []backend.Sticker, err error) {
				if err != nil {
					u.Set(all, shelves{note: sentence(err)})
					return
				}
				var out []stickerShelf
				shelf := func(id backend.ID, name string, list []backend.Sticker) {
					if len(list) == 0 {
						return
					}
					g := m.guildNow(id)
					out = append(out, stickerShelf{id, cmpOr(cmpOr(g.Name, name), "This Server"), g.IconURL, list})
				}
				shelf(guild, "", got)
				// With Nitro the stickers of the other servers follow.
				if s.Premium() {
					for _, set := range s.StickerSets() {
						if set.Guild != guild {
							shelf(set.Guild, set.Name, set.Stickers)
						}
					}
				}
				if len(out) == 0 {
					u.Set(all, shelves{note: "This place has no stickers."})
					return
				}
				u.Set(all, shelves{list: out})
			})
		})
		rows := ggui.Derived(func(r ggui.Read) []stickerRow {
			q, away := strings.ToLower(strings.TrimSpace(r.Get(query))), r.Get(folded)
			var out []stickerRow
			cut := func(key string, list []backend.Sticker) {
				for at := 0; at < len(list); at += stickerColumns {
					out = append(out, stickerRow{Key: key + "/" + strconv.Itoa(at), Stickers: list[at:min(at+stickerColumns, len(list))]})
				}
			}
			var hits []backend.Sticker
			for _, sh := range r.Get(all).list {
				if q != "" {
					for _, st := range sh.stickers {
						if strings.Contains(strings.ToLower(st.Name), q) {
							hits = append(hits, st)
						}
					}
					continue
				}
				key := sh.guild.String()
				out = append(out, stickerRow{Key: key, Heading: true, Name: sh.name, Icon: sh.icon, Folded: away[key]})
				if !away[key] {
					cut(key, sh.stickers)
				}
			}
			cut("found", hits)
			return out
		}).WithEqual(never[[]stickerRow])
		note := ggui.Derived(func(r ggui.Read) string {
			switch f := r.Get(all); {
			case f.note != "":
				return f.note
			case len(r.Get(rows)) == 0:
				return "No stickers found."
			}
			return ""
		})
		// from names the server of the sticker under the pointer.
		from := func(r ggui.Read, id backend.ID) string {
			for _, sh := range r.Get(all).list {
				for _, st := range sh.stickers {
					if st.ID == id {
						return sh.name
					}
				}
			}
			return ""
		}
		foot := ggui.View(over, func(st backend.Sticker) ggui.Widget {
			if st.Name == "" {
				return pickerInspector(lucide.Sticker.Icon().Size(24).Color(theme.MutedFg), "Pick a sticker", "")
			}
			named := ggui.Derived(func(r ggui.Read) string { return from(r, st.ID) })
			return ggui.View(named, func(name string) ggui.Widget { return pickerInspector(stickerView(st, 28), st.Name, name) })
		})
		const gap = 12.0
		list := widget.VirtualList(rows, func(r stickerRow) string { return r.Key },
			func(_ ggui.Build, _ string, row ggui.Source[stickerRow]) ggui.Widget {
				return ggui.View(row, func(row stickerRow) ggui.Widget {
					if row.Heading {
						return widget.Box(widget.Align(pickerHeading(serverMark(row.Icon, row.Name, 16), row.Name, row.Folded, func(u ggui.UI) {
							u.Set(folded, toggled(u.Peek(folded), row.Key))
						})).Left().Bottom()).Height(36).Pad(0, 4, 6, 4)
					}
					cells := make([]ggui.Widget, stickerColumns)
					for c := range cells {
						cells[c] = widget.Expanded(ggui.Empty())
						if c < len(row.Stickers) {
							st := row.Stickers[c]
							cells[c] = widget.Expanded(widget.Within(
								ui.ButtonWith(widget.Center(stickerView(st, stickerCell-8)), func(u ggui.UI) { pick(u, st) }).
									Ghost().Pad(4).Radius(4).Name("Sticker " + st.Name),
							).OnHover(func(on bool) {
								if on {
									ggui.RunAction(ggui.SetTo(over, st))
								}
							}))
						}
					}
					return widget.Padding(widget.Row(cells...).Gap(gap), 0, 0, gap, 0)
				})
			}).EstimatedExtent(stickerCell + gap)
		// The rail goes to a server's stickers.
		rail := ggui.View(rows, func(rows []stickerRow) ggui.Widget {
			var marks []ggui.Widget
			for _, row := range rows {
				if !row.Heading {
					continue
				}
				marks = append(marks, ui.Tooltip(
					ui.ButtonWith(serverMark(row.Icon, row.Name, 28), func(ggui.UI) { list.ScrollToKey(row.Key) }).
						Ghost().Size(ui.ButtonIcon).Name("Go to the stickers of "+row.Name),
					row.Name,
				))
			}
			return widget.Box(widget.Scroll(widget.Column(marks...).Gap(4).Align(widget.AlignCenter))).Width(pickerRail).Pad(4, 0).Fill(theme.Bg)
		})
		return widget.Column(
			pickerSearch(query, "Search stickers", "Find the perfect sticker"),
			widget.Expanded(widget.Row(
				rail,
				widget.Expanded(widget.Stack(widget.Padding(widget.Scroll(list), 0, 8, 0, 8)).Over(
					ggui.View(note, func(note string) ggui.Widget {
						if note == "" {
							return ggui.Empty()
						}
						return widget.Center(ui.Caption(note))
					}), ggui.EdgeInsets{},
				)),
			).Stretch()),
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

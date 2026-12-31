package app

import (
	"context"
	"maps"
	"slices"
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

// stickerView draws a sticker, or names one that cannot be drawn. It moves
// when the account has them move.
func stickerView(st backend.Sticker, size float64) ggui.Widget {
	draw := stickerDrawn(st, size)
	switch moves().Stickers {
	case backend.AnimateTouched:
		return touched(draw)
	case backend.AnimateNever:
		return draw(false)
	}
	return draw(true)
}

// stickerChoice draws a sticker to choose, which moves only under the
// pointer: as in Discord, and a picker full of moving ones is dear to draw.
func stickerChoice(st backend.Sticker, size float64) ggui.Widget {
	draw := stickerDrawn(st, size)
	if moves().Stickers == backend.AnimateNever || st.Still == "" && !st.Lottie {
		return draw(false)
	}
	return touched(draw)
}

// stickerDrawn is what draws a sticker, moving or still.
func stickerDrawn(st backend.Sticker, size float64) func(plays bool) ggui.Widget {
	named := widget.Box(widget.Center(widget.Column(
		lucide.Sticker.Icon().Size(24).Color(theme.MutedFg),
		ui.Caption(st.Name),
	).Gap(4).Align(widget.AlignCenter))).Size(size, size).Radius(8).Fill(theme.Muted)
	return func(plays bool) ggui.Widget {
		if st.URL == "" {
			return named
		}
		if st.Lottie {
			return lottieView(st, size, named, !plays)
		}
		// Twice the points, for a dense screen.
		from := func(url string, load widget.ImageLoader) *widget.AsyncImageWidget {
			return widget.AsyncImage(backend.StickerAt(url, int(2*size))).Loader(load).Size(size, size).Fit(ggui.FitContain).Alt(st.Name)
		}
		still := from(cmpOr(st.Still, st.URL), loadStill).Placeholder(widget.EmptyBox().Size(size, size)).Fallback(named)
		if !plays {
			return still
		}
		if st.Still == "" {
			return from(st.URL, loadImage).Placeholder(widget.EmptyBox().Size(size, size)).Fallback(named)
		}
		return from(st.URL, loadImage).Placeholder(still).Fallback(still)
	}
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
	// From are the names of the servers the stickers are of.
	From [stickerColumns]string
}

// Equal reports whether two rows show the same.
func (a stickerRow) Equal(b stickerRow) bool {
	return a.Key == b.Key && a.Heading == b.Heading && a.Name == b.Name && a.Icon == b.Icon && a.Folded == b.Folded &&
		a.From == b.From && slices.Equal(a.Stickers, b.Stickers)
}

// stickerOver is the sticker the pointer is over, and the server it is of.
type stickerOver struct {
	sticker backend.Sticker
	from    string
}

func sameShelves(a, b []stickerShelf) bool {
	return slices.EqualFunc(a, b, func(a, b stickerShelf) bool {
		return a.guild == b.guild && a.name == b.name && a.icon == b.icon && slices.Equal(a.stickers, b.stickers)
	})
}

// stickerShelves are the stickers the account may send, by server: those of
// the server it is in and, with Nitro, those of the others after them.
func (m *Model) stickerShelves(guild backend.ID) []stickerShelf {
	if m.session == nil {
		return nil
	}
	sets := map[backend.ID]backend.StickerSet{}
	for _, set := range m.session.StickerSets() {
		sets[set.Guild] = set
	}
	var out []stickerShelf
	add := func(id backend.ID, g backend.Guild) {
		if set := sets[id]; len(set.Stickers) > 0 {
			out = append(out, stickerShelf{id, cmpOr(cmpOr(set.Name, g.Name), "This Server"), g.IconURL, set.Stickers})
		}
	}
	add(guild, m.guildNow(guild))
	if m.session.Premium() {
		for _, g := range m.guilds {
			if g.ID != guild {
				add(g.ID, g)
			}
		}
	}
	return out
}

// stickerPicker is the tab stickers are chosen from: those of the open
// server, to search by name, with the one the pointer is over at the foot.
// Those of other servers are for accounts that pay; each server's are
// under its picture and name, with the servers down a rail, as in Discord.
func stickerPicker(m *Model, pick func(ggui.UI, backend.Sticker)) ggui.Widget {
	return ggui.Component(func(b ggui.Build) ggui.Widget {
		query := ggui.State("")
		over := ggui.State(stickerOver{})
		folded := ggui.State(map[string]bool(nil)).WithEqual(maps.Equal[map[string]bool])
		// Discord tells of every server's stickers as the session starts,
		// so they are there at once.
		all := ggui.Derived(func(r ggui.Read) []stickerShelf {
			r.Get(m.Changes)
			return m.stickerShelves(r.Get(m.Guild))
		}).WithEqual(sameShelves)
		rows := ggui.Derived(func(r ggui.Read) []stickerRow {
			q, away := strings.ToLower(strings.TrimSpace(r.Get(query))), r.Get(folded)
			var out []stickerRow
			cut := func(key string, list []backend.Sticker, from func(int) string) {
				for at := 0; at < len(list); at += stickerColumns {
					row := stickerRow{Key: key + "/" + strconv.Itoa(at), Stickers: list[at:min(at+stickerColumns, len(list))]}
					for c := range row.Stickers {
						row.From[c] = from(at + c)
					}
					out = append(out, row)
				}
			}
			var hits []backend.Sticker
			var of []string
			for _, sh := range r.Get(all) {
				if q != "" {
					for _, st := range sh.stickers {
						if strings.Contains(strings.ToLower(st.Name), q) {
							hits, of = append(hits, st), append(of, sh.name)
						}
					}
					continue
				}
				key := sh.guild.String()
				out = append(out, stickerRow{Key: key, Heading: true, Name: sh.name, Icon: sh.icon, Folded: away[key]})
				if !away[key] {
					cut(key, sh.stickers, func(int) string { return sh.name })
				}
			}
			cut("found", hits, func(i int) string { return of[i] })
			return out
		}).WithEqual(func(a, b []stickerRow) bool { return slices.EqualFunc(a, b, stickerRow.Equal) })
		note := ggui.Derived(func(r ggui.Read) string {
			switch {
			case len(r.Get(all)) == 0:
				return "This place has no stickers."
			case len(r.Get(rows)) == 0:
				return "No stickers found."
			}
			return ""
		})
		foot := ggui.View(over, func(o stickerOver) ggui.Widget {
			if o.sticker.Name == "" {
				return pickerInspector(lucide.Sticker.Icon().Size(24).Color(theme.MutedFg), "Pick a sticker", "")
			}
			return pickerInspector(stickerDrawn(o.sticker, 28)(false), o.sticker.Name, o.from)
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
								ui.ButtonWith(widget.Center(stickerChoice(st, stickerCell-8)), func(u ggui.UI) { pick(u, st) }).
									Ghost().Pad(4).Radius(4).Name("Sticker " + st.Name),
							).OnHover(func(on bool) {
								if on {
									ggui.RunAction(ggui.SetTo(over, stickerOver{st, row.From[c]}))
								}
							}))
						}
					}
					return widget.Padding(widget.Row(cells...).Gap(gap), 0, 0, gap, 0)
				})
			}).EstimatedExtent(stickerCell + gap)
		// The rail goes to a server's stickers.
		rail := pickerRailOf(all, func(sh stickerShelf) string { return sh.guild.String() }, func(sh stickerShelf) ggui.Widget {
			return railButton(serverMark(sh.icon, sh.name, 28), "Go to the stickers of "+sh.name, sh.name,
				func(ggui.UI) { list.ScrollToKey(sh.guild.String()) })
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

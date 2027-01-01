package app

import (
	"context"
	"image/color"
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
	stickerHead    = 48.0
	gifColumns     = 2
	gifWidth       = 230.0
	gifHeight      = 110.0
	gifGap         = 12.0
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
// the picture under it, which then need not be read. That of a video is
// shown, as in Discord, but for a GIF that is one.
func justItsPicture(msg backend.Message) bool {
	file := ""
	if len(msg.Embeds) == 1 && msg.Embeds[0].GIF.URL != "" {
		file = msg.Embeds[0].VideoURL
	}
	return len(msg.Embeds) == 1 && msg.Embeds[0].URL != "" && msg.Embeds[0].URL == strings.TrimSpace(msg.Content) &&
		msg.Embeds[0].Image.URL != "" && msg.Embeds[0].Equal(backend.Embed{
		URL: msg.Embeds[0].URL, Image: msg.Embeds[0].Image, Video: msg.Embeds[0].Video, VideoURL: file,
		VideoWidth: msg.Embeds[0].VideoWidth, VideoHeight: msg.Embeds[0].VideoHeight, Color: msg.Embeds[0].Color,
		GIF: msg.Embeds[0].GIF,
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

// stickerShelf is the stickers of one server, as the picker heads them.
type stickerShelf struct {
	guild      backend.ID
	name, icon string
	stickers   []backend.Sticker
	// locked is whether it takes Nitro to send them here.
	locked bool
	// kept is whether they are the favorites, of whatever server, and shut
	// are those of them that take Nitro.
	kept bool
	shut []backend.ID
}

// key is what the shelf is called in the list.
func (s stickerShelf) key() string {
	if s.kept {
		return favored
	}
	return s.guild.String()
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
	// Locked, Lead and End are as those of pickerRow.
	Locked, Lead, End bool
	// Shut are the stickers that take Nitro in a row that does not.
	Shut [stickerColumns]bool
}

// high is the height of the row.
func (r stickerRow) high() float64 {
	switch {
	case r.End:
		return lockedEnd
	case r.Lead:
		return lockedLead + 1 + stickerHead
	case r.Heading:
		return stickerHead
	}
	return stickerCell + pickerGap
}

// Equal reports whether two rows show the same.
func (a stickerRow) Equal(b stickerRow) bool {
	return a.Key == b.Key && a.Heading == b.Heading && a.Name == b.Name && a.Icon == b.Icon && a.Folded == b.Folded &&
		a.From == b.From && a.Locked == b.Locked && a.Lead == b.Lead && a.End == b.End && a.Shut == b.Shut && slices.Equal(a.Stickers, b.Stickers)
}

// stickerOver is the sticker the pointer is over, and the server it is of.
type stickerOver struct {
	sticker backend.Sticker
	from    string
}

func sameShelves(a, b []stickerShelf) bool {
	return slices.EqualFunc(a, b, func(a, b stickerShelf) bool {
		return a.guild == b.guild && a.name == b.name && a.icon == b.icon && a.locked == b.locked && a.kept == b.kept && slices.Equal(a.stickers, b.stickers) && slices.Equal(a.shut, b.shut)
	})
}

// stickerShelves are the stickers of the account's servers: those of the
// server it is in, and after them those of the others, which without Nitro
// are locked.
func (m *Model) stickerShelves(guild backend.ID) []stickerShelf {
	if m.session == nil {
		return nil
	}
	sets := map[backend.ID]backend.StickerSet{}
	for _, set := range m.session.StickerSets() {
		sets[set.Guild] = set
	}
	var out []stickerShelf
	add := func(id backend.ID, g backend.Guild, locked bool) {
		if set := sets[id]; len(set.Stickers) > 0 {
			out = append(out, stickerShelf{guild: id, name: cmpOr(cmpOr(set.Name, g.Name), "This Server"), icon: g.IconURL, stickers: set.Stickers, locked: locked})
		}
	}
	add(guild, m.guildNow(guild), false)
	for _, g := range m.guilds {
		if g.ID != guild {
			add(g.ID, g, !m.session.Premium())
		}
	}
	return out
}

// shelfOf is the name of the server that a sticker is of.
func shelfOf(shelves []stickerShelf, id backend.ID) string {
	for _, sh := range shelves {
		if !sh.kept && slices.ContainsFunc(sh.stickers, func(st backend.Sticker) bool { return st.ID == id }) {
			return sh.name
		}
	}
	return ""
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
			shelves := m.stickerShelves(r.Get(m.Guild))
			if kept := keptStickers(r.Get(m.Kept).Stickers, shelves); len(kept.stickers) > 0 {
				shelves = append([]stickerShelf{kept}, shelves...)
			}
			return shelves
		}).WithEqual(sameShelves)
		ggui.RunAction(m.loadKept)
		rows := ggui.Derived(func(r ggui.Read) []stickerRow {
			q, away := strings.ToLower(strings.TrimSpace(r.Get(query))), r.Get(folded)
			var out []stickerRow
			cut := func(key string, list []backend.Sticker, locked bool, from func(int) string) {
				for at := 0; at < len(list); at += stickerColumns {
					row := stickerRow{Key: key + "/" + strconv.Itoa(at), Locked: locked, Stickers: list[at:min(at+stickerColumns, len(list))]}
					for c := range row.Stickers {
						row.From[c] = from(at + c)
					}
					out = append(out, row)
				}
			}
			// What is found, and where: of what may be sent, and of the rest.
			var hits [2][]backend.Sticker
			var of [2][]string
			led := false
			shelves := r.Get(all)
			for _, sh := range shelves {
				in := 0
				if sh.locked {
					in = 1
				}
				if sh.kept && q != "" {
					continue
				}
				if q != "" {
					for _, st := range sh.stickers {
						if strings.Contains(strings.ToLower(st.Name), q) {
							hits[in], of[in] = append(hits[in], st), append(of[in], sh.name)
						}
					}
					continue
				}
				key := sh.key()
				out = append(out, stickerRow{Key: key, Heading: true, Name: sh.name, Icon: sh.icon, Folded: away[key],
					Locked: sh.locked, Lead: sh.locked && !led})
				led = led || sh.locked
				if !away[key] {
					at := len(out)
					cut(key, sh.stickers, sh.locked, func(i int) string {
						if sh.kept {
							return shelfOf(shelves, sh.stickers[i].ID)
						}
						return sh.name
					})
					for i := range out[at:] {
						for c, st := range out[at+i].Stickers {
							out[at+i].Shut[c] = slices.Contains(sh.shut, st.ID)
						}
					}
				}
			}
			cut("found", hits[0], false, func(i int) string { return of[0][i] })
			if len(hits[1]) > 0 {
				led = true
				out = append(out, stickerRow{Key: "nitro", Heading: true, Name: "Available with Nitro", Folded: away["nitro"], Locked: true, Lead: true})
				if !away["nitro"] {
					cut("more", hits[1], true, func(i int) string { return of[1][i] })
				}
			}
			if led {
				out = append(out, stickerRow{Key: "locked/end", Locked: true, End: true})
			}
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
		foot := ggui.View(ggui.Derived(func(r ggui.Read) stickerOver {
			o := r.Get(over)
			for _, row := range r.Get(rows) {
				if o.sticker.Name != "" {
					break
				}
				// Before the pointer is over any, it is the first.
				if len(row.Stickers) > 0 {
					o = stickerOver{row.Stickers[0], row.From[0]}
				}
			}
			return o
		}), func(o stickerOver) ggui.Widget {
			if o.sticker.Name == "" {
				return pickerInspector(widget.EmptyBox(), "", "", false)
			}
			return ggui.View(ggui.Map(m.Kept, func(k keptExpressions) bool { return slices.Contains(k.Stickers, o.sticker.ID) }), func(kept bool) ggui.Widget {
				return pickerInspector(stickerDrawn(o.sticker, 28)(false), o.sticker.Name, o.from, kept)
			})
		})
		list := widget.VirtualList(rows, func(r stickerRow) string { return r.Key },
			func(_ ggui.Build, _ string, row ggui.Source[stickerRow]) ggui.Widget {
				return ggui.View(row, func(row stickerRow) ggui.Widget {
					if row.End {
						return lockedLast()
					}
					if row.Heading {
						mark := serverFace(row.Icon, row.Name, 16, 3)
						switch row.Key {
						case "nitro":
							mark = lucide.Gem.Icon().Size(16).Color(theme.Fg)
						case favored:
							mark = glyph("star", 16).Color(theme.Fg)
						}
						head := widget.Box(widget.Align(pickerHeading(mark, row.Name, row.Folded, func(u ggui.UI) {
							u.Set(folded, toggled(u.Peek(folded), row.Key))
						})).Left().Top()).Height(stickerHead).Pad(7, 8, 0, 8)
						if row.Locked {
							return onLocked(head, stickerHead, row.Lead)
						}
						return head
					}
					cells := make([]ggui.Widget, stickerColumns)
					for c := range cells {
						cells[c] = widget.Expanded(ggui.Empty())
						if c < len(row.Stickers) {
							st := row.Stickers[c]
							act := func(u ggui.UI) { pick(u, st) }
							face := stickerChoice(st, stickerCell-2)
							if row.Shut[c] {
								face = lockOver(face, stickerCell-2, 4)
							}
							if row.Locked || row.Shut[c] {
								act = func(ggui.UI) { m.port.Post(func(u ggui.UI) { nitroOffer(u, true) }) }
							}
							cells[c] = widget.Expanded(widget.Within(ui.ContextMenuFunc(
								ui.ButtonWith(widget.Center(face), act).
									Variant(cellLook).Pad(1).Radius(4).Name("Sticker "+st.Name),
								func() []ui.MenuEntry { return m.keepEntry(pointedAt{sticker: st}) },
							)).OnHover(func(on bool) {
								if on {
									ggui.RunAction(ggui.SetTo(over, stickerOver{st, row.From[c]}))
								}
							}))
						}
					}
					if row.Locked {
						return onLocked(widget.Padding(widget.Row(cells...).Gap(pickerGap), 0, 2, pickerGap, 8), row.high(), false)
					}
					return widget.Padding(widget.Row(cells...).Gap(pickerGap), 0, 8, pickerGap, 8)
				})
			}).EstimatedExtent(stickerCell + pickerGap)
		// The rail lights the server whose stickers are in sight, and goes
		// to another's.
		scrolled := ggui.State(0.0)
		lit := ggui.Derived(func(r ggui.Read) string {
			rows := r.Get(rows)
			heights, heads := make([]float64, len(rows)), make([]bool, len(rows))
			for i, row := range rows {
				heights[i], heads[i] = row.high(), row.Heading
			}
			if len(rows) == 0 {
				return ""
			}
			return rows[partAt(r.Get(scrolled), heights, heads)].Key
		})
		rail := pickerRailOf(all, 8, stickerShelf.key, func(sh stickerShelf) ggui.Widget {
			if sh.kept {
				on := ggui.Equal(lit, favored)
				return railButton(ggui.View(on, func(on bool) ggui.Widget {
					return groupMark(railMark{heading: favored}, 24, map[bool]color.Color{true: strongColor, false: subtleColor}[on])
				}), "the favorite stickers", favored, on, func(ggui.UI) { list.ScrollToKey(favored) })
			}
			face := ggui.Widget(serverFace(sh.icon, sh.name, 32, 8))
			if sh.locked {
				face = lockBadge(face)
			}
			return railButton(face, "the stickers of "+sh.name, sh.name, ggui.Equal(lit, sh.guild.String()),
				func(ggui.UI) { list.ScrollToKey(sh.guild.String()) })
		})
		return widget.Column(
			pickerSearch(m, query, "Search stickers", "Find the perfect sticker", nil),
			widget.Expanded(pickerBody(rail, widget.Stack(widget.Scroll(list).BindOffset(scrolled)).Over(
				ggui.View(note, func(note string) ggui.Widget {
					if note == "" {
						return ggui.Empty()
					}
					return widget.Center(widget.Text(note).Size(16).Color(theme.MutedFg))
				}), ggui.EdgeInsets{},
			).Over(nitroFloat("sticker", ggui.Derived(func(r ggui.Read) bool {
				at, top, in := r.Get(scrolled), 0.0, false
				for _, row := range r.Get(rows) {
					if row.Lead {
						in = at >= top+lockedLead
					}
					if row.End {
						return in && top+lockedEnd > at+pickerSight
					}
					top += row.high()
				}
				return false
			})), ggui.EdgeInsets{}), foot)),
		).Stretch()
	})
}

// gifTile is where a GIF stands in the picker's two columns, each as wide
// as the other and as tall as its own picture.
type gifTile struct {
	gif    backend.GIF
	column int
	top    float64
	height float64
}

// gifTiles puts each GIF under the shorter column.
func gifTiles(list []backend.GIF) (tiles []gifTile, height float64) {
	var ends [gifColumns]float64
	for _, g := range list {
		tall := gifHeight
		if w, h := g.Preview.Width, g.Preview.Height; w > 0 && h > 0 {
			tall = min(max(gifWidth*float64(h)/float64(w), 40), 480)
		}
		at := 0
		for c := range ends {
			if ends[c] < ends[at] {
				at = c
			}
		}
		tiles = append(tiles, gifTile{g, at, ends[at], tall})
		ends[at] += tall + gifGap
	}
	return tiles, slices.Max(ends[:])
}

// gifPicker is the tab GIFs are chosen from: at first what is searched
// for most, each over one of what it finds, and then what was found.
func gifPicker(m *Model, pick func(ggui.UI, backend.GIF)) ggui.Widget {
	return ggui.Component(func(b ggui.Build) ggui.Widget {
		// of is the list that is shown in the place of what a search finds.
		type listOf int
		const (
			searched listOf = iota
			popular
			favorites
		)
		type asked struct {
			query string
			of    listOf
		}
		query, of := ggui.State(""), ggui.State(searched)
		ask := ggui.Derived(func(r ggui.Read) asked { return asked{strings.TrimSpace(r.Get(query)), r.Get(of)} })
		ggui.RunAction(m.loadFavorites)
		list := ggui.State(found[backend.GIF]{note: "Loading..."}).WithEqual(never[found[backend.GIF]])
		offered := ggui.State(found[backend.GIFCategory]{note: "Loading..."}).WithEqual(never[found[backend.GIFCategory]])
		ggui.RunAction(func(u ggui.UI) {
			if s := m.session; s != nil {
				u.Async(struct{}{}, func(ctx context.Context, _ struct{}) ([]backend.GIFCategory, error) { return s.GIFCategories(ctx) },
					func(u ggui.UI, got []backend.GIFCategory, err error) {
						u.Set(offered, foundOf(got, err, "No GIFs found."))
					})
			}
		})
		b.Watch(ask, func(u ggui.UI, a asked) ggui.Cleanup {
			s := m.session
			if s == nil || a.of == favorites || a.query == "" && a.of == searched {
				return nil
			}
			u.Set(list, found[backend.GIF]{note: "Loading..."})
			return u.Async(a.query, func(ctx context.Context, q string) ([]backend.GIF, error) {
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
		back := ui.ButtonWith(lucide.ArrowLeft.Icon().Size(20), func(u ggui.UI) {
			u.Set(query, "")
			u.Set(of, searched)
		}).Variant(headerIcon).Size(tool24).Name("Back to the categories")
		head := ggui.View(ggui.Map(ask, func(a asked) int {
			switch {
			case a.of == favorites:
				return 3
			case a.of == popular:
				return 2
			case a.query != "":
				return 1
			}
			return 0
		}), func(at int) ggui.Widget {
			switch at {
			case 2, 3:
				title := "Trending GIFs"
				if at == 3 {
					title = "Favorites"
				}
				return widget.Column(widget.Padding(widget.Box(widget.Row(back,
					widget.Text(title).Size(16).LineHeight(1.25).Weight(ggui.WeightSemibold).Color(strongColor)).Gap(12).Align(widget.AlignCenter)).Height(40), 0, 16, 12, 16),
					ui.Divider()).Stretch()
			case 1:
				return pickerSearch(m, query, "Search GIFs", "Search Klipy", []ggui.Widget{back})
			}
			return pickerSearch(m, query, "Search GIFs", "Search Klipy", nil)
		})
		body := ggui.View(ggui.Map(ask, func(a asked) listOf {
			if a.query != "" && a.of == searched {
				return popular
			}
			return a.of
		}), func(shown listOf) ggui.Widget {
			switch shown {
			case popular:
				return gifResults(m, list, pick)
			case favorites:
				kept := ggui.Map(m.Favorites, func(f favoriteGIFs) found[backend.GIF] {
					if !f.known {
						return found[backend.GIF]{note: "Loading..."}
					}
					return found[backend.GIF]{list: f.list}
				})
				return ggui.View(ggui.Map(m.Favorites, func(f favoriteGIFs) bool { return f.known && len(f.list) == 0 }), func(none bool) ggui.Widget {
					if none {
						return noFavorites()
					}
					return gifResults(m, kept, pick)
				})
			}
			return gifCategories(m, offered, func(u ggui.UI, c backend.GIFCategory) {
				if c.Name == "" {
					u.Set(of, popular)
				} else {
					u.Set(query, c.Name)
				}
			}, ggui.SetTo(of, favorites))
		})
		return widget.Column(head, widget.Expanded(widget.Box(body).Fill(theme.Bg))).Stretch()
	})
}

// gifNote says why there is nothing in the GIF tab.
func gifNote(note string) ggui.Widget {
	return widget.Center(widget.Text(note).Size(16).Color(theme.MutedFg))
}

// gifPicture is a GIF in its tile.
func gifPicture(url, title string, height float64) ggui.Widget {
	return widget.Box(widget.AsyncImage(url).Loader(loadImage).Size(gifWidth, height).Fit(ggui.FitCover).Alt(title).
		Placeholder(widget.EmptyBox().Size(gifWidth, height).Fill(theme.Muted)).
		Fallback(widget.Box(widget.Center(ui.Caption(title))).Size(gifWidth, height).Fill(theme.Muted))).Size(gifWidth, height).Radius(5).Clip()
}

// gifCategories are the searches offered, two in a row, each named over a
// dimmed picture, after the account's favorites.
func gifCategories(m *Model, offered ggui.Source[found[backend.GIFCategory]], open func(ggui.UI, backend.GIFCategory), favorites ggui.Action) ggui.Widget {
	return ggui.View(offered, func(f found[backend.GIFCategory]) ggui.Widget {
		if f.note != "" {
			return gifNote(f.note)
		}
		tile := func(preview string, label ggui.Widget, said string, act ggui.Action) ggui.Widget {
			var under ggui.Widget = widget.EmptyBox().Size(gifWidth, gifHeight).Radius(5).Fill(theme.Muted)
			if preview != "" {
				under = gifPicture(preview, "", gifHeight)
			}
			return ui.ButtonWith(widget.Stack(under).Over(
				widget.Box(widget.Center(label)).Size(gifWidth, gifHeight).Radius(5).Fill(color.NRGBA{A: 0x99}), ggui.EdgeInsets{},
			), act).Variant(bareRow).Pad(0).Radius(5).Name(said)
		}
		first := ggui.Map(m.Favorites, func(f favoriteGIFs) string {
			if len(f.list) == 0 {
				return ""
			}
			return f.list[0].Preview.URL
		})
		cells := []ggui.Widget{ggui.View(first, func(preview string) ggui.Widget {
			return tile(preview, widget.Row(glyph("star", 20).Color(color.White),
				widget.Text("Favorites").Size(16).LineHeight(1.25).Weight(ggui.WeightSemibold).Color(color.White).NoWrap()).Gap(4).Align(widget.AlignCenter), "Favorite GIFs", favorites)
		})}
		var rows []ggui.Widget
		for i, c := range f.list {
			name := widget.Text(cmpOr(c.Name, "Trending GIFs")).Size(16).LineHeight(1.25).Weight(ggui.WeightSemibold).Color(color.White).NoWrap()
			label := widget.Row(name)
			if c.Name == "" {
				label = widget.Row(glyph("trending", 20).Color(color.White), name).Gap(4).Align(widget.AlignCenter)
			}
			said := "GIFs of " + c.Name
			if c.Name == "" {
				said = "Trending GIFs"
			}
			cells = append(cells, tile(c.Preview, label, said, func(u ggui.UI) { open(u, c) }))
			if len(cells) == gifColumns || i == len(f.list)-1 {
				rows = append(rows, widget.Row(cells...).Gap(gifGap))
				cells = nil
			}
		}
		return widget.Scroll(widget.Padding(widget.Column(rows...).Gap(gifGap), gifGap))
	})
}

// gifResults are the GIFs found, in two columns. Only the pictures in
// sight are loaded.
func gifResults(m *Model, list ggui.Source[found[backend.GIF]], pick func(ggui.UI, backend.GIF)) ggui.Widget {
	return ggui.View(list, func(f found[backend.GIF]) ggui.Widget {
		if f.note != "" {
			return gifNote(f.note)
		}
		scrolled := ggui.State(0.0)
		tiles, _ := gifTiles(f.list)
		var columns [gifColumns][]ggui.Widget
		for _, t := range tiles {
			near := ggui.Map(scrolled, func(at float64) bool { return t.top < at+2*pickerHeight && t.top+t.height > at-pickerHeight })
			face := ggui.View(near, func(near bool) ggui.Widget {
				if !near {
					return widget.EmptyBox().Size(gifWidth, t.height)
				}
				return gifPicture(t.gif.Preview.URL, t.gif.Title, t.height)
			})
			columns[t.column] = append(columns[t.column], starred(m, t.gif, true, ui.ButtonWith(face, func(u ggui.UI) { pick(u, t.gif) }).
				Variant(bareRow).Pad(0).Radius(5).Name("GIF "+t.gif.Title)))
		}
		sides := make([]ggui.Widget, gifColumns)
		for c := range sides {
			sides[c] = widget.Box(widget.Column(columns[c]...).Gap(gifGap)).Width(gifWidth)
		}
		return widget.Scroll(widget.Padding(widget.Row(sides...).Gap(gifGap).Align(widget.AlignStart), gifGap)).BindOffset(scrolled)
	})
}

// never has a state take every value it is set to: what the pickers find
// cannot be compared.
func never[T any](_, _ T) bool { return false }

package app

import (
	"context"
	"image/color"
	"slices"
	"time"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/platform"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

const (
	// emojiCardWidth is how wide the card of an emoji is, and emojiCardRow
	// how many others of its server it shows in a row, of two.
	emojiCardWidth = 288
	emojiCardRow   = 6
	// customEmojiHelp tells of the emoji of servers.
	customEmojiHelp = "https://support.discord.com/hc/en-us/articles/360036479811-Custom-Emojis"
	nitroPage       = "https://discord.com/nitro"
)

// livelyEmoji is an emoji in a message: its name shows under the pointer,
// and a tap tells more of it.
func livelyEmoji(m *Model, e backend.Emoji, pic ggui.Widget) ggui.Widget {
	if m == nil || m.session == nil {
		return pic
	}
	open := ggui.State(false)
	pressable := m.pointable(pointedAt{emoji: e}, widget.Pointer(pic).Cursor(ggui.CursorShapePointer).OnTap(ggui.SetTo(open, true)))
	named := hoverPop(m, pressable, 0, popDelay, func(func()) ggui.Widget { return tipCard(pictureOf(e, 48), emojiCode(e), "Click to learn more") })
	card := ggui.View(open, func(on bool) ggui.Widget {
		if !on {
			return ggui.Empty()
		}
		return emojiCard(m, e)
	})
	return widget.Popup(named, card).BindOpen(open).Side(widget.PopupRight).Align(widget.PopupCenter).Gap(8)
}

// tipCard is a tooltip with a picture beside its two lines, and the arrow
// of a tooltip under it.
func tipCard(pic ggui.Widget, title, under string) ggui.Widget {
	return tipBox(widget.Row(
		pic,
		widget.Column(
			widget.Text(title).Style(line18).NoWrap(),
			widget.Text(under).Style(line18).Weight(ggui.WeightRegular).Color(subtleColor).NoWrap(),
		),
	).Gap(8).Align(widget.AlignCenter))
}

// tipBox is a tooltip of what is not only words.
func tipBox(what ggui.Widget) ggui.Widget {
	box := widget.Box(what).Pad(8, 12).Radius(8).Fill(theme.Popover).Border(1, theme.Border).Shadow(liftShadow...)
	return widget.Column(box, widget.EmptyBox().Height(tipGap)).Align(widget.AlignCenter)
}

// tipGap is the room between such a tooltip and what it is of.
const tipGap = 11

// expression is a custom emoji or a sticker, as its card tells of it.
type expression struct {
	id backend.ID
	// noun is what it is called, title its name as shown, and help the
	// words of the card of one whose server is not to be known.
	noun, title string
	help        []widget.TextSpan
	draw        func(size float64) ggui.Widget
}

// expressionFrom is where one is from: a server the account is in or one
// that lets anyone in, and none if that is not to be known.
type expressionFrom struct {
	place  backend.Discovered
	joined bool
	// pack is the pack of Discord's own that a sticker is of.
	pack   string
	others []expression
}

func expressionOf(e backend.Emoji) expression {
	return expression{e.ID, "emoji", emojiCode(e), []widget.TextSpan{
		widget.Span("Learn more").Color(linkColor).OnTap(func() { _ = platform.OpenURL(customEmojiHelp) }),
		widget.Span(" about using custom emoji."),
	}, func(size float64) ggui.Widget { return pictureOf(e, size) }}
}

// emojiCard tells of an emoji: its name, where it is from and who may use
// it.
func emojiCard(m *Model, e backend.Emoji) ggui.Widget {
	it := expressionOf(e)
	if !e.ID.Valid() {
		return emojiCardBox(expressionHead(it, widget.Span("A default emoji. You can use this emoji everywhere on Discord.")))
	}
	return expressionCard(m, it, m.homeOfEmoji(e.ID), func(ctx context.Context, s backend.Session) (expressionFrom, error) {
		place, others, err := s.EmojiSource(ctx, e.ID)
		from := expressionFrom{place: place}
		for _, o := range others {
			from.others = append(from.others, expressionOf(o))
		}
		return from, err
	})
}

func expressionOfSticker(st backend.Sticker) expression {
	return expression{st.ID, "sticker", st.Name, []widget.TextSpan{
		widget.Span("Learn more").Color(linkColor).OnTap(func() { _ = platform.OpenURL(nitroPage) }),
		widget.Span(" about using custom stickers."),
	}, func(size float64) ggui.Widget { return stickerView(st, size) }}
}

// stickerCard tells of a sticker as emojiCard does of an emoji.
func stickerCard(m *Model, st backend.Sticker) ggui.Widget {
	var home backend.Guild
	for _, set := range m.session.StickerSets() {
		if slices.ContainsFunc(set.Stickers, func(o backend.Sticker) bool { return o.ID == st.ID }) {
			for _, g := range m.guilds {
				if g.ID == set.Guild {
					home = g
				}
			}
		}
	}
	return expressionCard(m, expressionOfSticker(st), home, func(ctx context.Context, s backend.Session) (expressionFrom, error) {
		got, err := s.StickerSource(ctx, st.ID)
		from := expressionFrom{place: got.Place, pack: got.Pack}
		for _, o := range got.Others {
			from.others = append(from.others, expressionOfSticker(o))
		}
		return from, err
	})
}

// livelySticker is a sticker in a message: its name shows under the
// pointer, and a tap tells more of it.
func livelySticker(m *Model, st backend.Sticker, pic ggui.Widget) ggui.Widget {
	if m == nil || m.session == nil || !st.ID.Valid() {
		return pic
	}
	open := ggui.State(false)
	pressable := m.pointable(pointedAt{sticker: st}, widget.Pointer(pic).Cursor(ggui.CursorShapePointer).OnTap(ggui.SetTo(open, true)))
	named := hoverPop(m, pressable, 0, popDelay, func(func()) ggui.Widget {
		return tipBox(widget.Column(
			widget.Row(widget.SVGFrom(art("sticker")).Size(12, 12).Color(strongColor), widget.Text(st.Name).Style(line18).NoWrap()).Gap(8).Align(widget.AlignCenter),
			widget.Text("Click to learn more").Style(line18).Weight(ggui.WeightRegular).Color(subtleColor).NoWrap(),
		).Align(widget.AlignCenter))
	})
	card := ggui.View(open, func(on bool) ggui.Widget {
		if !on {
			return ggui.Empty()
		}
		return stickerCard(m, st)
	})
	return widget.Popup(named, card).BindOpen(open).Side(widget.PopupRight).Align(widget.PopupCenter).Gap(8)
}

// expressionCard tells of an emoji or a sticker. home is the server of the
// account it is of, if any, and source asks where else it is from.
func expressionCard(m *Model, it expression, home backend.Guild, source func(context.Context, backend.Session) (expressionFrom, error)) ggui.Widget {
	var here backend.ID
	ggui.RunAction(func(u ggui.UI) { here = u.Peek(m.Guild) })
	premium := m.session.Premium()
	return ggui.Component(func(b ggui.Build) ggui.Widget {
		got := ggui.State(loaded[expressionFrom]{loading: true}).WithEqual(func(a, b loaded[expressionFrom]) bool { return false })
		s := m.session
		if home.ID.Valid() {
			ggui.RunAction(ggui.SetTo(got, loaded[expressionFrom]{got: expressionFrom{joined: true, place: backend.Discovered{
				ID: home.ID, Name: home.Name, IconURL: home.IconURL, Discoverable: home.Discoverable,
			}}}))
		}
		ggui.RunAction(func(u ggui.UI) {
			u.Async(home.ID, func(ctx context.Context, home backend.ID) (expressionFrom, error) {
				ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
				defer cancel()
				if home.Valid() {
					place, err := s.GuildCard(ctx, home)
					return expressionFrom{joined: true, place: place}, err
				}
				return source(ctx, s)
			}, func(u ggui.UI, from expressionFrom, err error) {
				if err != nil && home.ID.Valid() {
					return // what is known of it stays
				}
				if err != nil {
					from = expressionFrom{}
				}
				u.Set(got, loaded[expressionFrom]{got: from})
			})
		})
		return ggui.View(got, func(now loaded[expressionFrom]) ggui.Widget {
			from := now.got
			switch {
			case now.loading:
				return emojiCardBox(widget.Box(widget.Center(ui.Spinner().Size(24).Name("Loading"))).Height(64))
			case from.pack != "":
				return emojiCardBox(expressionHead(it, widget.Span("This is a "), widget.Span(from.pack).Weight(ggui.WeightBold), widget.Span(" sticker.")))
			case !from.place.ID.Valid():
				return emojiCardBox(expressionHead(it, append([]widget.TextSpan{
					widget.Span("This " + it.noun + " is from a server that is either invite-only or unavailable. "),
				}, it.help...)...))
			}
			this := "This " + it.noun + " is from "
			want := "Want to use this " + it.noun + " everywhere? "
			var words string
			switch {
			case from.joined && from.place.ID == here && premium:
				words = this + "this server. You can use it everywhere."
			case from.joined && from.place.ID == here:
				words = this + "this server. Get Nitro to use it everywhere."
			case from.joined && premium:
				words = this + "one of your servers. Type its name in the chat bar to use it."
			case from.joined:
				words = this + "one of your servers. Get Nitro to use it everywhere."
			case premium:
				words = want + "Join the server."
			default:
				words = want + "Get Nitro and join the server."
			}
			top := []ggui.Widget{expressionHead(it, widget.Span(words))}
			if !premium {
				fill, ink := color.Color(color.White), color.Color(color.Black)
				if it.noun == "sticker" {
					fill, ink = rgb(0x008545), color.White
				}
				top = append(top, widget.Box(ui.ButtonWith(widget.Center(widget.Row(
					lucide.Gem.Icon().Size(16).Color(ink),
					widget.Text("Get Nitro").Style(line18).Color(ink).NoWrap(),
				).Gap(4).Align(widget.AlignCenter)), func(ggui.UI) { _ = platform.OpenURL(nitroPage) }).
					Variant(bareRow).Pad(0).Radius(8).Name("Get Nitro")).Height(32).Radius(8).Fill(fill))
			}
			return emojiCardBox(widget.Column(top...).Gap(16).Stretch(), expressionHome(it, from))
		})
	})
}

// homeOfEmoji is the server of the account an emoji is of, or none.
func (m *Model) homeOfEmoji(id backend.ID) backend.Guild {
	for _, g := range m.guilds {
		if slices.ContainsFunc(m.session.Emojis(g.ID), func(e backend.Emoji) bool { return e.ID == id }) {
			return g
		}
	}
	return backend.Guild{}
}

// expressionHead is an emoji or a sticker with its name and what is said of
// it.
func expressionHead(it expression, words ...widget.TextSpan) ggui.Widget {
	return widget.Row(
		widget.Padding(it.draw(48), 4, 0, 0, 0),
		widget.Expanded(widget.Column(
			widget.Text(it.title).Size(16).LineHeight(1.25).Weight(ggui.WeightSemibold).NoWrap().Ellipsis(),
			widget.RichText(words...).Style(line18).Weight(ggui.WeightRegular),
		).Stretch()),
	).Gap(10).Align(widget.AlignStart)
}

// expressionHome is the server one is from.
func expressionHome(it expression, from expressionFrom) ggui.Widget {
	d := from.place
	small := func(text string) *widget.TextWidget {
		return widget.Text(text).Size(12).LineHeight(16.0 / 12).Weight(ggui.WeightRegular).NoWrap()
	}
	var line []ggui.Widget
	if d.Online > 0 {
		line = append(line, small(grouped(d.Online)+" Online"))
	}
	add := func(w ggui.Widget) {
		if len(line) > 0 {
			line = append(line, widget.EmptyBox().Size(4, 4).Radius(2).Fill(cardLine))
		}
		line = append(line, w)
	}
	switch {
	case !from.joined:
		add(widget.Pointer(small("Join Server").Color(linkColor)).Cursor(ggui.CursorShapePointer).OnTap(func(ggui.UI) {
			_ = platform.OpenURL("https://discord.com/servers/" + d.ID.String())
		}))
	case d.Discoverable:
		add(small("Discoverable Server"))
	default:
		add(small("Private Server"))
	}
	head := "This " + it.noun + " is from"
	if !from.joined {
		head = "Get this " + it.noun + " from"
	}
	parts := []ggui.Widget{
		widget.Text(head).Style(line18).Color(subtleColor).NoWrap(),
		widget.Row(
			serverFace(d.IconURL, d.Name, 32, 8),
			widget.Expanded(widget.Column(
				widget.Text(d.Name).Size(16).LineHeight(1.25).Weight(ggui.WeightSemibold).Color(strongColor).NoWrap().Ellipsis(),
				widget.Row(line...).Gap(8).Align(widget.AlignCenter),
			).Stretch()),
		).Gap(10).Align(widget.AlignCenter),
	}
	others := slices.DeleteFunc(slices.Clone(from.others), func(o expression) bool { return o.id == it.id })
	if others = others[:min(len(others), 2*emojiCardRow)]; len(others) > 0 && !from.joined {
		parts = append(parts, showMore(it.noun, others))
	}
	return widget.Column(parts...).Gap(8).Stretch()
}

// showMore shows more of what the server of one has, once that is asked for.
func showMore(noun string, others []expression) ggui.Widget {
	label := "Show More Emoji"
	if noun == "sticker" {
		label = "Show More Stickers"
	}
	open := ggui.State(false)
	head := ui.ButtonWith(widget.Row(
		widget.Text(label).Size(12).LineHeight(16.0/12).Weight(ggui.WeightRegular).Color(subtleColor).NoWrap(),
		ggui.View(open, func(on bool) ggui.Widget {
			if on {
				return lucide.ChevronDown.Icon().Size(16).Color(subtleColor)
			}
			return lucide.ChevronRight.Icon().Size(16).Color(subtleColor)
		}),
	).Gap(4).Align(widget.AlignCenter), func(u ggui.UI) { u.Set(open, !u.Peek(open)) }).Variant(bareRow).Pad(0).Start().Name(label)
	return widget.Column(widget.Align(head).Left(), ggui.If(open, func() ggui.Widget {
		var rows []ggui.Widget
		for row := range slices.Chunk(others, emojiCardRow) {
			pics := make([]ggui.Widget, len(row))
			for i, o := range row {
				pics[i] = ui.Tooltip(o.draw(32), o.title)
			}
			rows = append(rows, widget.Row(pics...).Gap(12))
		}
		return widget.Padding(widget.Column(rows...).Gap(8), 8, 0, 0, 0)
	})).Stretch()
}

// emojiCardBox is a card of one part, or of two of which the second is a
// shade darker.
func emojiCardBox(top ggui.Widget, more ...ggui.Widget) ggui.Widget {
	parts := []ggui.Widget{widget.Padding(top, 16)}
	for _, w := range more {
		parts = append(parts, widget.Box(w).Pad(16).Fill(theme.Card))
	}
	return widget.Box(widget.Column(parts...).Stretch()).Width(emojiCardWidth).Radius(8).Clip().Fill(theme.Popover).Shadow(liftShadow...)
}

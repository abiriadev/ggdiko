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
	pressable := widget.Pointer(pic).Cursor(ggui.CursorShapePointer).OnTap(ggui.SetTo(open, true))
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
	box := widget.Box(widget.Row(
		pic,
		widget.Column(
			widget.Text(title).Style(line18).NoWrap(),
			widget.Text(under).Style(line18).Weight(ggui.WeightRegular).Color(subtleColor).NoWrap(),
		),
	).Gap(8).Align(widget.AlignCenter)).Pad(8, 12).Radius(8).Fill(theme.Popover).Border(1, theme.Border).Shadow(dialogShadow)
	return widget.Column(box, widget.EmptyBox().Height(tipGap)).Align(widget.AlignCenter)
}

// tipGap is the room between such a tooltip and what it is of.
const tipGap = 11

// emojiFrom is where a custom emoji is from: a server the account is in or
// one that lets anyone in, and none if that is not to be known.
type emojiFrom struct {
	place  backend.Discovered
	joined bool
	others []backend.Emoji
}

// emojiCard tells of an emoji: its name, where it is from and who may use
// it.
func emojiCard(m *Model, e backend.Emoji) ggui.Widget {
	if !e.ID.Valid() {
		return emojiCardBox(emojiHead(e, widget.Span("A default emoji. You can use this emoji everywhere on Discord.")))
	}
	var here backend.ID
	ggui.RunAction(func(u ggui.UI) { here = u.Peek(m.Guild) })
	premium := m.session.Premium()
	home := m.homeOfEmoji(e.ID)
	return ggui.Component(func(b ggui.Build) ggui.Widget {
		got := ggui.State(loaded[emojiFrom]{loading: true}).WithEqual(func(a, b loaded[emojiFrom]) bool { return false })
		s := m.session
		if home.ID.Valid() {
			ggui.RunAction(ggui.SetTo(got, loaded[emojiFrom]{got: emojiFrom{joined: true, place: backend.Discovered{
				ID: home.ID, Name: home.Name, IconURL: home.IconURL, Discoverable: home.Discoverable,
			}}}))
		}
		ggui.RunAction(func(u ggui.UI) {
			u.Async(home.ID, func(ctx context.Context, home backend.ID) (emojiFrom, error) {
				ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
				defer cancel()
				if home.Valid() {
					place, err := s.GuildCard(ctx, home)
					return emojiFrom{joined: true, place: place}, err
				}
				place, others, err := s.EmojiSource(ctx, e.ID)
				return emojiFrom{place: place, others: others}, err
			}, func(u ggui.UI, from emojiFrom, err error) {
				if err != nil && home.ID.Valid() {
					return // what is known of it stays
				}
				if err != nil {
					from = emojiFrom{}
				}
				u.Set(got, loaded[emojiFrom]{got: from})
			})
		})
		return ggui.View(got, func(now loaded[emojiFrom]) ggui.Widget {
			from := now.got
			switch {
			case now.loading:
				return emojiCardBox(widget.Box(widget.Center(ui.Spinner().Size(24).Name("Loading"))).Height(64))
			case !from.place.ID.Valid():
				return emojiCardBox(emojiHead(e,
					widget.Span("This emoji is from a server that is either invite-only or unavailable. "),
					widget.Span("Learn more").Color(linkColor).OnTap(func() { _ = platform.OpenURL(customEmojiHelp) }),
					widget.Span(" about using custom emoji."),
				))
			}
			var words string
			switch {
			case from.joined && from.place.ID == here && premium:
				words = "This emoji is from this server. You can use this emoji everywhere on Discord."
			case from.joined && from.place.ID == here:
				words = "This emoji is from this server. Get Nitro to use it everywhere."
			case from.joined && premium:
				words = "This emoji is from one of your servers. You can use this emoji everywhere on Discord."
			case from.joined:
				words = "This emoji is from one of your servers. Get Nitro to use it everywhere."
			case premium:
				words = "Want to use this emoji everywhere? Join the server."
			default:
				words = "Want to use this emoji everywhere? Get Nitro and join the server."
			}
			top := []ggui.Widget{emojiHead(e, widget.Span(words))}
			if !premium {
				top = append(top, widget.Box(ui.ButtonWith(widget.Center(widget.Row(
					lucide.Gem.Icon().Size(16).Color(color.Black),
					widget.Text("Get Nitro").Style(line18).Color(color.Black).NoWrap(),
				).Gap(4).Align(widget.AlignCenter)), func(ggui.UI) { _ = platform.OpenURL(nitroPage) }).
					Variant(bareRow).Pad(0).Radius(8).Name("Get Nitro")).Height(32).Radius(8).Fill(color.White))
			}
			return emojiCardBox(widget.Column(top...).Gap(16).Stretch(), emojiHome(m, from))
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

// emojiHead is an emoji with its name and what is said of it.
func emojiHead(e backend.Emoji, words ...widget.TextSpan) ggui.Widget {
	return widget.Row(
		widget.Padding(pictureOf(e, 48), 4, 0, 0, 0),
		widget.Expanded(widget.Column(
			widget.Text(emojiCode(e)).Size(16).LineHeight(1.25).Weight(ggui.WeightSemibold).NoWrap().Ellipsis(),
			widget.RichText(words...).Style(line18).Weight(ggui.WeightRegular),
		).Stretch()),
	).Gap(10).Align(widget.AlignStart)
}

// emojiHome is the server an emoji is from.
func emojiHome(m *Model, from emojiFrom) ggui.Widget {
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
	parts := []ggui.Widget{
		widget.Text("This emoji is from").Style(line18).Color(subtleColor).NoWrap(),
		widget.Row(
			picture(d.IconURL, d.Name, 32, 8),
			widget.Expanded(widget.Column(
				widget.Text(d.Name).Size(16).LineHeight(1.25).Weight(ggui.WeightSemibold).Color(strongColor).NoWrap().Ellipsis(),
				widget.Row(line...).Gap(8).Align(widget.AlignCenter),
			).Stretch()),
		).Gap(10).Align(widget.AlignCenter),
	}
	if others := from.others[:min(len(from.others), 2*emojiCardRow)]; len(others) > 0 {
		for row := range slices.Chunk(others, emojiCardRow) {
			pics := make([]ggui.Widget, len(row))
			for i, e := range row {
				pics[i] = ui.Tooltip(pictureOf(e, 32), emojiCode(e))
			}
			parts = append(parts, widget.Row(pics...).Gap(12))
		}
	}
	return widget.Column(parts...).Gap(8).Stretch()
}

// emojiCardBox is a card of one part, or of two of which the second is a
// shade darker.
func emojiCardBox(top ggui.Widget, more ...ggui.Widget) ggui.Widget {
	parts := []ggui.Widget{widget.Padding(top, 16)}
	for _, w := range more {
		parts = append(parts, widget.Box(w).Pad(16).Fill(theme.Card))
	}
	return widget.Box(widget.Column(parts...).Stretch()).Width(emojiCardWidth).Radius(8).Clip().Fill(theme.Popover).Shadow(dialogShadow)
}

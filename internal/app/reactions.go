package app

import (
	"context"
	"fmt"
	"image/color"
	"slices"
	"strconv"
	"time"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// reactionsView is the row of a message's reactions: each a chip with
// its count, lit when the account is among them, that a tap toggles.
func reactionsView(m *Model, msg backend.Message) ggui.Widget {
	chips := make([]ggui.Widget, len(msg.Reactions))
	for i, r := range msg.Reactions {
		emoji := r.Emoji
		var fill, border, ink color.Color = pollTile, color.Transparent, subtleColor
		if r.Me {
			fill, border, ink = mentionFill, blurple, reactedColor
		}
		chip := widget.Box(widget.Row(
			reactionPicture(emoji),
			widget.Text(fmt.Sprint(r.Count)).Size(16).LineHeight(1).Weight(ggui.WeightSemibold).Color(ink).NoWrap(),
		).Gap(6).Align(widget.AlignCenter)).Pad(0, 6).Height(reactionHeight).Radius(8).Fill(fill).Border(1, border)
		button := ui.ButtonWith(chip, func(u ggui.UI) { m.ToggleReaction(u, msg, emoji) }).
			Ghost().Pad(0).Radius(8).Name(fmt.Sprintf("%s %d", emojiName(emoji), r.Count))
		if m == nil {
			chips[i] = button
			continue
		}
		chips[i] = hoverPop(m, button, 8, func(shut func()) ggui.Widget {
			return reactedCard(m, msg, r, func() {
				shut()
				m.port.Post(func(u ggui.UI) { m.reactionsDialog(u, msg, i) })
			})
		})
	}
	if m != nil && !msg.Private {
		more := pickerButton(m, glyph("emoji", 18), "Add another reaction", nil, tabEmoji, picks{emoji: func(u ggui.UI, e backend.Emoji) {
			m.ToggleReaction(u, msg, e)
		}}).Side(widget.PopupRight)
		more.Trigger().Variant(moreReactions).Size(moreReactionsSize)
		chips = append(chips, ui.Tooltip(more, "Add Reaction"))
	}
	return widget.Padding(widget.Wrap(chips...).Gap(4).RunGap(4), 2, 0, 2, 0)
}

const (
	// reactionHeight is how tall a reaction under a message is.
	reactionHeight = 30
	// reactedWidth is the most the card about one is wide.
	reactedWidth = 320
	// popDelay is how long the pointer rests before what is under it is
	// told of, and popLinger how long that stays after it left.
	popDelay  = 400 * time.Millisecond
	popLinger = 120 * time.Millisecond
)

// moreReactions and moreReactionsSize are how the button after the
// reactions looks, which adds one.
var (
	moreReactions = ui.NewVariant("more-reactions", func(t *theme.Theme) ui.ButtonStyle {
		return ui.ButtonStyle{Fill: pollTile, Hover: hoveredFill.In(t), Label: subtleColor, HoverLabel: strongColor}
	})
	moreReactionsSize = ui.NewVariant("more-reactions", func(*theme.Theme) ui.ButtonSize {
		return ui.ButtonSize{Height: reactionHeight, Pad: ggui.Insets(0, 8), Radius: 8, IconSize: 18}
	})
)

// hoverPop shows a card over anchor while the pointer rests on either, gap
// apart. It is ggui's HoverCard but as wide as what it holds. build is
// given what closes it.
func hoverPop(m *Model, anchor ggui.Widget, gap float64, build func(shut func()) ggui.Widget) ggui.Widget {
	open := ggui.State(false)
	over, turn := false, 0
	shut := func() {
		over = false
		ggui.RunAction(ggui.SetTo(open, false))
	}
	hover := func(now bool) {
		over = now
		turn++
		at, wait := turn, popLinger
		if now {
			wait = popDelay
		}
		port := m.port
		time.AfterFunc(wait, func() {
			port.Post(func(u ggui.UI) {
				if turn == at {
					u.Set(open, over)
				}
			})
		})
	}
	card := ggui.View(open, func(on bool) ggui.Widget {
		if !on {
			return ggui.Empty()
		}
		return widget.Within(build(shut)).OnHover(hover)
	})
	// A press is about something else than what is told of.
	return widget.Popup(widget.Within(anchor).OnHover(hover).OnDown(func(ggui.PointerEvent) {
		turn++
		shut()
	}), card).BindOpen(open).Modal(false).FocusOnOpen(false).
		MatchAnchorWidth(false).Side(widget.PopupTop).Align(widget.PopupCenter).Gap(gap)
}

// reactors asks who reacted to a message with an emoji, and is what is
// known of it: no names and no error until the answer is there.
func reactors(m *Model, msg backend.Message, e backend.Emoji) *ggui.StateValue[loaded[[]backend.User]] {
	got := ggui.State(loaded[[]backend.User]{loading: true}).WithEqual(func(a, b loaded[[]backend.User]) bool { return false })
	s := m.session
	ggui.RunAction(func(u ggui.UI) {
		u.Async(e, func(ctx context.Context, e backend.Emoji) ([]backend.User, error) {
			ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
			defer cancel()
			return s.Reactors(ctx, msg.ChannelID, msg.ID, e)
		}, func(u ggui.UI, users []backend.User, err error) {
			next := loaded[[]backend.User]{got: users}
			if err != nil {
				next.err = "Could not load who reacted: " + err.Error()
			}
			u.Set(got, next)
		})
	})
	return got
}

// reactedCard says who gave a reaction, to one whose pointer rests on it.
func reactedCard(m *Model, msg backend.Message, r backend.Reaction, all func()) ggui.Widget {
	return ggui.Component(func(ggui.Build) ggui.Widget {
		return ggui.View(reactors(m, msg, r.Emoji), func(got loaded[[]backend.User]) ggui.Widget {
			spans := reactedWords(emojiCode(r.Emoji), names(got.got), r.Count)
			if got.loading || got.err != "" {
				spans = []widget.TextSpan{widget.Span(emojiCode(r.Emoji))}
			} else if len(spans) > 1 {
				spans[len(spans)-1] = spans[len(spans)-1].Color(linkColor).OnTap(all)
			}
			return fitContent(widget.Box(widget.Row(
				pictureOf(r.Emoji, 48),
				widget.Flexible(widget.RichText(spans...).Style(line18).Weight(ggui.WeightRegular)),
			).Gap(12).Align(widget.AlignCenter)).Pad(16).Radius(4).Fill(theme.Popover).Border(1, theme.Border).Shadow(dialogShadow), reactedWidth)
		})
	})
}

func names(users []backend.User) []string {
	out := make([]string, len(users))
	for i, u := range users {
		out[i] = u.Name
	}
	return out
}

// reactedNamed is how many of those who reacted are named.
const reactedNamed = 3

// reactedWords is who gave a reaction, of count in all. How many are not
// named is the last span, if there are any.
func reactedWords(code string, who []string, count int) []widget.TextSpan {
	text := code + " reacted by "
	who = who[:min(len(who), reactedNamed)]
	rest := count - len(who)
	switch {
	case len(who) == 0:
		return []widget.TextSpan{widget.Span(code + " "), widget.Span(countOf(count, "reaction"))}
	case rest > 0:
		for _, name := range who {
			text += name + ", "
		}
		return []widget.TextSpan{widget.Span(text + "and "), widget.Span(countOf(rest, "other"))}
	case len(who) == 1:
		text += who[0]
	case len(who) == 2:
		text += who[0] + " and " + who[1]
	default:
		text += who[0] + ", " + who[1] + ", and " + who[2]
	}
	return []widget.TextSpan{widget.Span(text)}
}

// reactionsDialog lists who reacted to a message: its reactions on the
// left, and on the right those who gave the chosen one.
func (m *Model) reactionsDialog(u ggui.UI, msg backend.Message, at int) {
	if m.session == nil || len(msg.Reactions) == 0 {
		return
	}
	may := m.rightsTo(msg)
	chosen := ggui.State(min(max(at, 0), len(msg.Reactions)-1))
	tabs := make([]ggui.Widget, len(msg.Reactions))
	for i, r := range msg.Reactions {
		fill := ggui.Map(chosen, func(now int) color.Color {
			if now == i {
				return veil(0.16)
			}
			return color.Transparent
		})
		tabs[i] = ui.Tooltip(widget.Box(ui.ButtonWith(widget.Box(widget.Row(
			pictureOf(r.Emoji, 24),
			widget.Text(strconv.Itoa(r.Count)).Size(14).LineHeight(18.0/14).Weight(ggui.WeightSemibold).NoWrap(),
		).Gap(8).Align(widget.AlignCenter)).Height(32).Pad(0, 8), ggui.SetTo(chosen, i)).Variant(bareRow).Start().Pad(0).Radius(8).
			BindSelected(ggui.Equal(chosen, i)).Name("Reactions "+emojiName(r.Emoji))).Radius(8).BindFill(fill), emojiCode(r.Emoji)).Side(widget.PopupLeft)
	}
	who := ggui.View(chosen, func(i int) ggui.Widget {
		return ggui.Component(func(ggui.Build) ggui.Widget {
			emoji := msg.Reactions[i].Emoji
			got := reactors(m, msg, emoji)
			take := func(who backend.User) ggui.Action {
				return func(ggui.UI) {
					m.do("The reaction was not removed", func(ctx context.Context, s backend.Session) error {
						if who.ID == m.self {
							return s.Unreact(ctx, msg.ChannelID, msg.ID, emoji)
						}
						return s.UnreactOf(ctx, msg.ChannelID, msg.ID, emoji, who.ID)
					}, func(u ggui.UI) {
						now := u.Peek(got)
						now.got = slices.DeleteFunc(slices.Clone(now.got), func(x backend.User) bool { return x.ID == who.ID })
						u.Set(got, now)
					})
				}
			}
			return ggui.View(got, func(now loaded[[]backend.User]) ggui.Widget {
				switch {
				case now.loading:
					return widget.Center(ui.Spinner().Size(24).Name("Loading reactions"))
				case now.err != "":
					return widget.Padding(widget.Text(now.err).Style(line18).Color(theme.Destructive), 16)
				}
				rows := make([]ggui.Widget, len(now.got))
				for i, who := range now.got {
					over := ggui.State(false)
					parts := []ggui.Widget{
						picture(who.AvatarURL, who.Name, 32, 16),
						widget.Expanded(widget.Column(
							widget.Text(who.Name).Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).Color(strongColor).NoWrap().Ellipsis(),
							widget.Text(who.Username).Size(12).LineHeight(14.0/12).Color(subtleColor).NoWrap().Ellipsis(),
						).Stretch()),
					}
					if may.clear || who.ID == m.self {
						parts = append(parts, widget.Opacity(ui.ButtonWith(lucide.X.Icon().Size(16), take(who)).Variant(barButton).
							Pad(8).Radius(8).Name("Remove the reaction of "+who.Name), 0).BindOpacity(ggui.Map(over, func(on bool) float64 {
							if on {
								return 1
							}
							return 0
						})))
					}
					rows[i] = widget.Within(widget.Box(widget.Row(parts...).Gap(10).Align(widget.AlignCenter)).Height(reactorRow)).
						OnHover(func(on bool) { ggui.RunAction(ggui.SetTo(over, on)) })
				}
				return widget.Scroll(widget.Padding(widget.Column(rows...).Stretch(), 14, 42, 14, 16))
			})
		})
	})
	modal{title: "Reactions", flush: true, more: widget.Flexible(widget.Padding(widget.Column(
		ui.Divider(),
		widget.Flexible(widget.Box(widget.Row(
			widget.Box(widget.Scroll(widget.Padding(widget.Column(tabs...).Gap(8).Stretch(), 16, 24))).Width(121),
			widget.Padding(ui.Divider().Vertical(), 16, 0),
			widget.Expanded(who),
		).Stretch()).Height(reactionsHeight)),
	).Stretch(), 24, 0, 0, 0))}.show(u)
}

const (
	// reactorRow is how tall the row of one who reacted is.
	reactorRow = 48
	// reactionsHeight is how tall the dialog is under its heading, where
	// the window has the room.
	reactionsHeight = 725
)

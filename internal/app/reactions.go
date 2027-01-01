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
	var chips []ggui.Widget
	for _, g := range givenTo(msg) {
		if m == nil {
			chips = append(chips, reactionChip(m, msg, g, false))
			continue
		}
		if !g.super {
			chips = append(chips, reactionChip(m, msg, g, false))
			continue
		}
		light := ggui.Map(m.ThemeMode, func(now ThemeChoice) bool { return now == ThemeLight })
		chips = append(chips, ggui.View(light, func(light bool) ggui.Widget { return reactionChip(m, msg, g, light) }))
	}
	if m != nil && !msg.Private && msg.ChannelID.Valid() {
		more := pickerButton(m, glyph("emoji", 18), "Add another reaction", nil, tabEmoji, picks{reaction: true, emoji: func(u ggui.UI, e backend.Emoji) {
			m.ToggleReaction(u, msg, e)
		}}).Side(widget.PopupRight)
		more.Trigger().Variant(moreReactions).Size(moreReactionsSize)
		chips = append(chips, ui.Tooltip(more, "Add Reaction"))
	}
	return widget.Padding(widget.Wrap(chips...).Gap(4).RunGap(4), 2, 0, 2, 0)
}

// reactionChip is one of them. m is nil where it is only a picture of one,
// and light is whether the page is.
func reactionChip(m *Model, msg backend.Message, g given, light bool) ggui.Widget {
	fill, border, ink := ggui.Const[color.Color](pollTile), ggui.Const[color.Color](color.Transparent), ggui.Const[color.Color](subtleColor)
	over := ggui.State(false)
	under := func(at, still color.Color) ggui.Source[color.Color] {
		return ggui.Map(over, func(on bool) color.Color {
			if on {
				return at
			}
			return still
		})
	}
	look, colored := superLookOf(g.colors, light)
	colored = colored && g.super
	switch {
	case colored:
		fill, ink = ggui.Const[color.Color](through(look.ground, look.alpha)), ggui.Const[color.Color](look.ink)
		border = under(reactionEdge, color.Transparent)
		if g.me {
			border = ggui.Const[color.Color](look.ground)
		}
	case g.me:
		fill, border, ink = ggui.Const[color.Color](mentionFill), ggui.Const[color.Color](blurple), ggui.Const[color.Color](reactedColor)
	case m != nil:
		fill, border, ink = under(hoveredFill, pollTile), under(reactionEdge, color.Transparent), under(strongColor, subtleColor)
	}
	var chip ggui.Widget = widget.Box(widget.Row(
		reactionPicture(g.emoji),
		widget.Box(widget.Text(strconv.Itoa(g.count)).Size(16).LineHeight(1).Weight(ggui.WeightSemibold).BindColor(ink).NoWrap().Align(.5)).MinWidth(12),
	).Gap(6).Align(widget.AlignCenter)).Pad(0, 6).Height(reactionHeight).Radius(8).BindFill(fill).Border(1, color.Transparent).BindBorderColor(border)
	name, press := fmt.Sprintf("%s %d", emojiName(g.emoji), g.count), func(u ggui.UI) { m.ToggleReaction(u, msg, g.emoji) }
	if g.super {
		name = fmt.Sprintf("%s %s", emojiName(g.emoji), countOf(g.count, "super reaction"))
		// Super reactions are not given or taken back here yet.
		press = func(u ggui.UI) { m.reactionsDialog(u, msg, g.emoji, true) }
		if colored {
			chip = glow(chip, 8, look.ink)
		}
	}
	button := ui.ButtonWith(chip, press).Variant(bareRow).Pad(0).Radius(8).Name(name)
	if m == nil {
		return button
	}
	out := m.pointable(pointedAt{emoji: g.emoji}, button)
	jolt, wait := func() {}, popDelay
	if g.super {
		out, jolt = trembling(button)
		wait = superPopDelay
	}
	out = widget.Within(out).OnHover(func(on bool) {
		ggui.RunAction(ggui.SetTo(over, on))
		if on {
			jolt()
		}
	})
	return hoverPop(m, out, 8, wait, func(shut func()) ggui.Widget {
		return reactedCard(m, msg, g, func() {
			shut()
			m.port.Post(func(u ggui.UI) { m.reactionsDialog(u, msg, g.emoji, g.super) })
		})
	})
}

const (
	// reactionHeight is how tall a reaction under a message is.
	reactionHeight = 30
	// reactedWidth is the most the card about one is wide.
	reactedWidth = 320
	// popDelay is how long the pointer rests before what is under it is
	// told of, and popLinger how long that stays after it left.
	popDelay      = 500 * time.Millisecond
	superPopDelay = 750 * time.Millisecond
	popLinger     = 200 * time.Millisecond
)

// moreReactions and moreReactionsSize are how the button after the
// reactions looks, which adds one.
var (
	moreReactions = buttonLook("more-reactions", func(t *theme.Theme) ui.ButtonStyle {
		return ui.ButtonStyle{Fill: pollTile, Hover: hoveredFill.In(t), Label: subtleColor, HoverLabel: strongColor}
	})
	moreReactionsSize = ui.NewVariant("more-reactions", func(*theme.Theme) ui.ButtonSize {
		return ui.ButtonSize{Height: reactionHeight, Pad: ggui.Insets(0, 8), Radius: 8, IconSize: 18}
	})
)

// hoverPop shows a card over anchor while the pointer rests on either, gap
// apart, once it did for delay. It is ggui's HoverCard but as wide as what
// it holds. build is given what closes it.
func hoverPop(m *Model, anchor ggui.Widget, gap float64, delay time.Duration, build func(shut func()) ggui.Widget) ggui.Widget {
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
			wait = delay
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

// reactors asks who gave a reaction to a message, and is what is
// known of it: no names and no error until the answer is there.
func reactors(m *Model, msg backend.Message, g given) *ggui.StateValue[loaded[[]backend.User]] {
	got := ggui.State(loaded[[]backend.User]{loading: true}).WithEqual(func(a, b loaded[[]backend.User]) bool { return false })
	s := m.session
	ggui.RunAction(func(u ggui.UI) {
		u.Async(g, func(ctx context.Context, g given) ([]backend.User, error) {
			ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
			defer cancel()
			return s.Reactors(ctx, msg.ChannelID, msg.ID, g.emoji, g.super)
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
func reactedCard(m *Model, msg backend.Message, g given, all func()) ggui.Widget {
	return ggui.Component(func(ggui.Build) ggui.Widget {
		return ggui.View(reactors(m, msg, g), func(got loaded[[]backend.User]) ggui.Widget {
			spans := reactedWords(emojiCode(g.emoji), names(got.got), g.count, g.super)
			if got.loading || got.err != "" {
				spans = []widget.TextSpan{widget.Span(emojiCode(g.emoji))}
			} else if len(spans) > 1 {
				spans[len(spans)-1] = spans[len(spans)-1].Color(linkColor).OnTap(all)
			}
			var body ggui.Widget = widget.Row(
				pictureOf(g.emoji, 48),
				widget.Flexible(widget.RichText(spans...).Style(line18).Weight(ggui.WeightRegular)),
			).Gap(12).Align(widget.AlignCenter)
			if g.super && !g.me && !m.session.Premium() {
				body = widget.Column(body, superOffer()).Gap(12).Stretch()
			}
			return fitContent(widget.Box(body).Pad(16).Radius(4).Fill(theme.Popover).Border(1, theme.Border).Shadow(liftShadow...), reactedWidth)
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
func reactedWords(code string, who []string, count int, super bool) []widget.TextSpan {
	text, what := code+" reacted by ", "reaction"
	if super {
		text, what = code+" Super reacted by ", "super reaction"
	}
	who = who[:min(len(who), reactedNamed)]
	rest := count - len(who)
	switch {
	case len(who) == 0:
		return []widget.TextSpan{widget.Span(code + " "), widget.Span(countOf(count, what))}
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
// left, and on the right those who gave the chosen one, at first the one
// with the emoji, or the one given most.
func (m *Model) reactionsDialog(u ggui.UI, msg backend.Message, emoji backend.Emoji, super bool) {
	if m.session == nil || len(msg.Reactions) == 0 {
		return
	}
	may := m.rightsTo(msg)
	all, light := byCount(givenTo(msg)), u.Peek(m.ThemeMode) == ThemeLight
	chosen := ggui.State(max(0, slices.IndexFunc(all, func(g given) bool { return g.emoji.Same(emoji) && g.super == super })))
	tabs := make([]ggui.Widget, len(all))
	for i, g := range all {
		on, off := color.Color(veil(0.16)), color.Color(color.Transparent)
		count := widget.Text(strconv.Itoa(g.count)).Size(14).LineHeight(18.0 / 14).Weight(ggui.WeightSemibold).NoWrap()
		tab := widget.Box(ui.ButtonWith(widget.Box(widget.Row(pictureOf(g.emoji, 24), count).Gap(8).Align(widget.AlignCenter)).
			Height(32).Pad(0, 8), ggui.SetTo(chosen, i)).Variant(bareRow).Start().Pad(0).Radius(8).
			BindSelected(ggui.Equal(chosen, i)).Name(g.called()))
		if look, ok := superLookOf(g.colors, light); g.super && ok {
			on, off = through(look.ground, look.alpha), through(look.ground, .024)
			count.Color(look.ink)
			tab.Border(1, color.Transparent).BindBorderColor(ggui.Map(chosen, func(now int) color.Color {
				if now == i {
					return through(look.ground, .22)
				}
				return through(look.ground, .05)
			}))
		}
		fill := ggui.Map(chosen, func(now int) color.Color {
			if now == i {
				return on
			}
			return off
		})
		tabs[i] = ui.Tooltip(tab.Radius(8).BindFill(fill), emojiCode(g.emoji)).Side(widget.PopupLeft)
	}
	who := ggui.View(chosen, func(i int) ggui.Widget {
		return ggui.Component(func(ggui.Build) ggui.Widget {
			emoji, super := all[i].emoji, all[i].super
			got := reactors(m, msg, all[i])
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
					if (may.clear || who.ID == m.self) && !super {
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
				if super {
					return widget.Column(
						widget.Box(widget.Column(
							widget.Row(pictureOf(emoji, 32)).Justify(widget.JustifyCenter),
							widget.Text(emojiCode(emoji)).Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).Align(0.5).NoWrap().Ellipsis(),
						).Gap(8).Stretch()).Pad(32, 0).Height(superHeading),
						widget.Expanded(widget.Scroll(widget.Padding(widget.Column(rows...).Stretch(), 14, 42, 14, 16))),
					).Stretch()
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
	// superHeading is how tall the emoji and its name are over those who
	// gave a super reaction.
	superHeading = 124
	// reactionsHeight is how tall the dialog is under its heading, where
	// the window has the room.
	reactionsHeight = 725
)

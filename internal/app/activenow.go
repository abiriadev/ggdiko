package app

import (
	"fmt"
	"time"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

const activeNowWidth = 360

// activeNow is what the friends are doing, or that none is doing a thing.
// What one says of itself is no such thing.
func activeNow(m *Model) ggui.Widget {
	busy := ggui.Map(m.Contacts, func(cs []backend.Contact) []backend.Contact {
		var out []backend.Contact
		for _, c := range cs {
			if isFriend(c) && c.Now.Name != "" && c.Status != backend.StatusOffline {
				out = append(out, c)
			}
		}
		return out
	})
	body := ggui.View(busy, func(cs []backend.Contact) ggui.Widget {
		if len(cs) == 0 {
			return widget.Box(widget.Column(
				widget.Text("It's quiet for now...").Size(16).LineHeight(1.25).Weight(ggui.WeightSemibold).Color(strongColor).Align(0.5),
				widget.Text("When a friend starts an activity\u2014like playing a game or hanging out on voice\u2014we\u2019ll show it here!").
					Size(14).LineHeight(18.0/14).Color(subtleColor).Align(0.5),
			).Gap(4).Stretch()).Pad(16).Radius(8).Fill(panelFill)
		}
		cards := make([]ggui.Widget, len(cs))
		for i, c := range cs {
			cards[i] = activeCard(m, c)
		}
		return widget.Padding(widget.Column(cards...).Gap(16).Stretch(), 3, 0, 0, 0)
	})
	return widget.Box(widget.Scroll(widget.Padding(widget.Column(
		widget.Text("Active Now").Size(20).LineHeight(1.2).Weight(ggui.WeightSemibold).Color(strongColor),
		body,
	).Gap(8).Stretch(), 15, 16, 14, 16))).Width(activeNowWidth)
}

// activeLook is the ground of a friend's card, which is lit under the
// pointer.
var activeLook = ui.NewVariant("active-card", func(t *theme.Theme) ui.ButtonStyle {
	return ui.ButtonStyle{Fill: panelFill.In(t), Hover: t.Secondary, Label: t.Fg, HoverLabel: t.Fg, Border: t.Border}
})

// activeCard is a friend and for how long it does what it does, over what
// that is. It opens what can be done: to write to it, and its profile.
func activeCard(m *Model, c backend.Contact) ggui.Widget {
	now := c.Now
	if now.Kind == backend.DoingPlay {
		now.Picture = "" // the game's own, not that of the moment
	}
	cardOf := withPictures(m, []backend.Activity{now}, func(list []backend.Activity) ggui.Widget {
		a := list[0]
		art := func(size, radius float64) ggui.Widget {
			if a.Picture == "" {
				return widget.EmptyBox().Size(size, size)
			}
			return picture(a.Picture, a.Name, size, radius)
		}
		quiet := func(text string, size float64) *widget.TextWidget {
			return widget.Text(text).Size(size).LineHeight((size + 4) / size).Color(theme.MutedFg).NoWrap().Ellipsis()
		}
		var since ggui.Widget
		under := quiet("1 Person", 12)
		switch {
		case a.Kind == backend.DoingPlay && !a.Since.IsZero():
			since = tickingText(ggui.Now, func(now time.Time) string { return a.Name + playedFor(now.Sub(a.Since)) },
				func(s string) *widget.TextWidget { return quiet(s, 14) })
		case a.Kind == backend.DoingPlay:
			since = quiet(a.Name, 14)
		case a.Kind == backend.DoingWatch && a.Head == "Watching":
			since, under = quiet("Watching "+a.Name, 14), quiet(a.Details, 12)
		default:
			since, under = quiet(a.Head, 14), quiet(a.Details, 12)
		}
		head := widget.Box(widget.Row(
			withStatus(face(c.User, 32), c.Status, panelFill),
			widget.Expanded(widget.Column(
				widget.Text(c.User.Name).Size(16).LineHeight(1.25).Weight(ggui.WeightSemibold).Color(strongColor).NoWrap().Ellipsis(),
				since,
			).Stretch()),
			art(24, 4),
		).Gap(12).Align(widget.AlignCenter)).Height(69).Pad(3, 16, 0, 16).Fill(thin(0x97979f, 0x14))
		what := widget.Box(widget.Row(
			widget.Padding(art(32, 0), 0, 0, 4, 0),
			widget.Expanded(widget.Column(
				widget.Text(a.Name).Size(14).LineHeight(18.0/14).Weight(ggui.WeightSemibold).Color(strongColor).NoWrap().Ellipsis(),
				under,
			).Stretch()),
			picture(c.User.AvatarURL, c.User.Name, 24, 12),
		).Gap(12).Align(widget.AlignCenter)).Height(68).Pad(0, 16)
		return widget.Box(widget.Column(head, what).Stretch()).Radius(15).Clip()
	})
	open := ggui.State(false)
	card := ui.ButtonWith(cardOf, ggui.SetTo(open, true)).Variant(activeLook).Start().Pad(0).Radius(16).Name("Activity of " + c.User.Name)
	does := func(do func(ggui.UI)) ggui.Action {
		return func(u ggui.UI) {
			u.Set(open, false)
			m.port.Post(do)
		}
	}
	return widget.Popup(card, ggui.If(open, func() ggui.Widget {
		entry := func(name string, face ggui.Widget, do ggui.Action) ggui.Widget {
			return widget.Box(widget.Column(widget.Expanded(ui.ButtonWith(face, do).Ghost().Start().Pad(0, 8).Radius(4).Name(name))).Stretch()).Height(34)
		}
		return widget.Box(widget.Column(
			entry("Message", widget.Text("Message").Size(14).Weight(ggui.WeightMedium).Color(strongColor).NoWrap(),
				does(func(u ggui.UI) { m.MessageUser(u, c.User.ID) })),
			widget.Padding(ui.Divider(), 7, 8),
			entry("Profile of "+c.User.Name, widget.Row(
				withStatus(face(c.User, 24), c.Status, theme.Popover),
				widget.Flexible(widget.Text(c.User.Name).Size(14).Weight(ggui.WeightMedium).Color(theme.MutedFg).NoWrap().Ellipsis()),
			).Gap(8).Align(widget.AlignCenter), does(func(u ggui.UI) { m.ShowProfile(u, c.User) })),
		).Stretch()).Width(144).Pad(8).Radius(8).Fill(theme.Popover).Border(1, theme.Border)
	})).BindOpen(open).Side(widget.PopupLeft).Gap(8)
}

// playedFor is how long a game has been played, after its name.
func playedFor(d time.Duration) string {
	switch {
	case d < time.Minute:
		return " - just now"
	case d < time.Hour:
		return fmt.Sprintf(" \u2013 %dm", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf(" \u2013 %dh", int(d.Hours()))
	}
	return fmt.Sprintf(" \u2013 %dd", int(d.Hours()/24))
}

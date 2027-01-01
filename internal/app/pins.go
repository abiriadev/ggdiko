package app

import (
	"math"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/markup"
)

// The sizes of the lists that open from the header, as Discord's are.
const (
	pinsWidth        = 420.0
	threadsMinHeight = 351.0
)

// pinsHeight is how tall the lists of pins and threads may be, less head:
// up to four fifths of the window.
func (m *Model) pinsHeight(head float64) ggui.Source[float64] {
	return ggui.Map(m.window, func(s ggui.Size) float64 { return math.Round(s.H*.8) - head })
}

// threadsWidth is how wide the list of threads is: some of the window.
func (m *Model) threadsWidth() ggui.Source[float64] {
	return ggui.Map(m.window, func(s ggui.Size) float64 { return math.Round(min(600, max(480, s.W*.35))) })
}

// pinsState is what the pins panel has to show.
type pinsState struct {
	loading bool
	err     string
	msgs    []backend.Message
}

// pinsButton is the header's button that lists the pinned messages of
// the shown channel. They are asked for each time it opens.
func pinsButton(m *Model) ggui.Widget {
	open := m.pinsOpen
	// A dot at its foot says that some were not looked at yet.
	fresh := ggui.If(ggui.Map(m.Current, func(c backend.Channel) bool { return c.NewPins }), func() ggui.Widget {
		return widget.Box(widget.EmptyBox().Size(8, 8).Radius(4).Fill(blurple)).Pad(2).Radius(6).Fill(theme.Bg)
	})
	icon := widget.Stack(glyph("pin", 20)).Over(fresh, ggui.EdgeInsets{Left: 9, Top: 9, Right: -1, Bottom: -1})
	popover := ui.PopoverWith(icon, ggui.If(open, func() ggui.Widget {
		return pinsPanel(m, func(u ggui.UI, id backend.ID) {
			u.Set(open, false)
			// On the client's own port: work begun from the panel's
			// would be given up as the panel closes.
			m.port.Post(func(u ggui.UI) { m.JumpTo(u, id) })
		})
	})).BindOpen(open).Name("Pinned Messages").Align(widget.PopupEnd).AlignOffset(-1).Gap(8).Width(pinsWidth + 2).Pad(0)
	popover.Trigger().BindVariant(litWhile(open, toolLook)).Size(tool32)
	return ui.Tooltip(popover, "Pinned Messages")
}

// pinsPanel lists the pins. show is told the one to go to.
func pinsPanel(m *Model, show func(ggui.UI, backend.ID)) ggui.Widget {
	return ggui.Component(func(ggui.Build) ggui.Widget {
		state := ggui.State(pinsState{loading: true}).WithEqual(func(a, b pinsState) bool { return false })
		ggui.RunAction(func(u ggui.UI) {
			m.Pins(u, func(u ggui.UI, msgs []backend.Message, err error) {
				next := pinsState{msgs: msgs}
				if err != nil {
					next.err = "Could not load the pins: " + err.Error()
				}
				u.Set(state, next)
			})
		})
		head := widget.Box(widget.Row(
			glyph("pin", 24).Color(subtleColor),
			widget.Text("Pinned Messages").Size(20).Weight(ggui.WeightSemibold).Color(strongColor).NoWrap(),
		).Gap(8).Align(widget.AlignCenter)).Height(56).Pad(0, 16)
		body := ggui.View(state, func(s pinsState) ggui.Widget {
			switch {
			case s.loading:
				return widget.Padding(widget.Row(ui.Spinner().Size(14).Name("Loading pins"), ui.Caption("Loading...")).Gap(8), 16)
			case s.err != "":
				return widget.Padding(widget.Text(s.err).Size(13).Color(theme.Destructive), 16)
			case len(s.msgs) == 0:
				// As Discord's: that there are none, and how one is made.
				// Discord's picture of it: a glum face with a pin in it.
				face := widget.SVGFrom(art("no-pins"))
				return widget.Column(
					widget.Padding(widget.Column(
						widget.Center(widget.Box(face).Size(120, 120)),
						widget.Text("This channel doesn't have any\npinned messages... yet.").Size(16).Weight(ggui.WeightMedium).Align(0.5),
					).Gap(20).Stretch(), 16, 8, 32, 8),
					widget.Box(widget.Column(
						widget.Text("Protip:").Size(14).Weight(ggui.WeightSemibold).Color(goodColor).Align(0.5),
						widget.Text("Users with the 'Pin Messages' permission can pin a message from its context menu.").
							Size(14).LineHeight(16.0/14).Color(subtleColor).Align(0.5),
					).Stretch()).Pad(26, 16).Fill(rowTint),
				).Stretch()
			}
			cards := make([]ggui.Widget, len(s.msgs))
			for i, msg := range s.msgs {
				cards[i] = pinCard(m, msg, func(u ggui.UI) { show(u, msg.ID) })
			}
			return capped(widget.Scroll(widget.Padding(widget.Column(cards...).Gap(8).Stretch(), 8, 12, 8, 8)), m.pinsHeight(57))
		})
		return widget.Box(widget.Column(head, ui.Divider(), body).Stretch()).Radius(8).Clip().Fill(theme.Card)
	})
}

// quietMessage is a message as it is shown away from its channel: the face,
// the name and when, and what it says.
func quietMessage(m *Model, msg backend.Message) ggui.Widget {
	parts := []ggui.Widget{widget.Row(
		widget.Flexible(widget.Text(msg.Author.Name).Size(16).LineHeight(22.0/16).Weight(ggui.WeightMedium).Color(nameInk(msg.Author)).NoWrap().Ellipsis()),
		widget.Text(m.stamp(msg.Time)).Size(12).Weight(ggui.WeightMedium).Color(theme.MutedFg).NoWrap(),
	).Gap(8).Align(widget.AlignCenter)}
	if msg.Content != "" && !justItsPicture(msg) {
		body := &bodyBuilder{m: m, msg: msg, size: 16}
		parts = append(parts, body.blocks(markup.Parse(msg.Content), 0, !msg.Edited.IsZero()))
	}
	parts = append(append(parts, messageExtras(m, msg)...), messageFoot(m, msg)...)
	return widget.Row(
		widget.Padding(face(msg.Author, 40), 2, 0, 0, 0),
		widget.Expanded(widget.Column(parts...).Stretch()),
	).Gap(16).Align(widget.AlignStart)
}

// pinCard is one of the pinned messages. While the pointer is over it, it
// has the way to the message, and what takes the pin off for those who may.
func pinCard(m *Model, msg backend.Message, show ggui.Action) ggui.Widget {
	hover := ggui.State(false)
	card := widget.Box(quietMessage(m, msg)).Pad(16, 16, 16, 12).Radius(8).Fill(theme.Popover).Border(1, cardLine)
	tools := ggui.View(hover, func(over bool) ggui.Widget {
		shown := 0.0
		if over {
			shown = 1
		}
		solid := func(b ggui.Widget) ggui.Widget { return widget.Box(b).Radius(8).Fill(theme.Card) }
		row := []ggui.Widget{solid(ui.Button("Jump", show).Secondary().Size(ui.ButtonSmall).Name("Jump to message"))}
		if m.mayPin(msg.ChannelID) {
			row = append(row, solid(ui.ButtonWith(lucide.X.Icon().Size(16), func(ggui.UI) {
				// On the client's own port: the panel closes under it.
				m.port.Post(func(u ggui.UI) { m.askPin(u, msg, false) })
			}).Secondary().Size(tool32).Name("Unpin Message")))
		}
		return widget.Opacity(widget.Row(row...).Gap(8), shown)
	})
	return widget.Within(widget.Stack(card).Over(widget.Align(tools).At(1, 0), ggui.EdgeInsets{Top: 9, Right: 9})).
		OnHover(func(over bool) { ggui.RunAction(ggui.SetTo(hover, over)) })
}

// mayPin is whether the account may pin messages in the shown channel, if
// channel is that. Anyone may in a direct message.
func (m *Model) mayPin(channel backend.ID) bool {
	may := false
	ggui.RunAction(func(u ggui.UI) {
		cur := u.Peek(m.Current)
		may = cur.ID == channel && (cur.CanPin || cur.Kind == backend.KindDM || cur.Kind == backend.KindGroupDM)
	})
	return may
}

// mayWrite is whether the account may write in the shown channel, if
// channel is that.
func (m *Model) mayWrite(channel backend.ID) bool {
	may := false
	ggui.RunAction(func(u ggui.UI) {
		cur := u.Peek(m.Current)
		may = cur.ID == channel && !cur.ReadOnly
	})
	return may
}

// askPin pins a message, or takes the pin off, once that is confirmed.
func (m *Model) askPin(u ggui.UI, msg backend.Message, pin bool) {
	var shown ggui.OverlayHandle
	d := modal{title: "Unpin Message", sure: true}
	say, yes := "You sure you want to remove this pinned message?", "Remove it please!"
	if pin {
		d.title, yes = "Pin It. Pin It Good.", "Oh yeah. Pin it"
		say = "Hey, just double checking that you want to pin this message to the current channel for posterity and greatness?"
		if c := u.Peek(m.Current); c.ID == msg.ChannelID && c.Kind != backend.KindDM && c.Kind != backend.KindGroupDM {
			say = "Hey, just double checking that you want to pin this message to #" + c.Name + " for posterity and greatness?"
		}
	}
	d.under = widget.Text(say).Size(16).LineHeight(1.25).Color(subtleColor)
	d.body = quotedMessage(m, msg)
	act := ui.Button(yes, func(u ggui.UI) {
		shown.Dismiss()
		m.PinMessage(u, msg, pin)
	})
	if !pin {
		act = act.Destructive()
	}
	d.buttons = []*ui.ButtonWidget{ui.Button("Cancel", func(ggui.UI) { shown.Dismiss() }).Secondary(), act}
	shown = d.show(u)
}

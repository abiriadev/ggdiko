package app

import (
	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

const (
	pinsWidth     = 400.0
	pinsMaxHeight = 420.0
)

// pinsState is what the pins panel has to show.
type pinsState struct {
	loading bool
	err     string
	msgs    []backend.Message
}

// pinsButton is the header's button that lists the pinned messages of
// the shown channel. They are asked for each time it opens.
func pinsButton(m *Model) ggui.Widget {
	open := ggui.State(false)
	popover := ui.PopoverWith(lucide.Pin.Icon().Size(20).Color(theme.MutedFg), ggui.If(open, func() ggui.Widget {
		return pinsPanel(m, func(u ggui.UI, id backend.ID) {
			u.Set(open, false)
			// On the client's own port: work begun from the panel's
			// would be given up as the panel closes.
			m.port.Post(func(u ggui.UI) { m.JumpTo(u, id) })
		})
	})).BindOpen(open).Name("Pinned Messages").Title("Pinned Messages").Align(widget.PopupEnd).Width(pinsWidth)
	popover.Trigger().Ghost().Size(ui.ButtonIconSmall)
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
		return ggui.View(state, func(s pinsState) ggui.Widget {
			switch {
			case s.loading:
				return widget.Padding(widget.Row(ui.Spinner().Size(14).Name("Loading pins"), ui.Caption("Loading...")).Gap(8), 12, 0)
			case s.err != "":
				return widget.Padding(widget.Text(s.err).Size(13).Color(theme.Destructive), 12, 0)
			case len(s.msgs) == 0:
				return widget.Padding(ui.Caption("This channel has no pinned messages."), 12, 0)
			}
			cards := make([]ggui.Widget, len(s.msgs))
			for i, msg := range s.msgs {
				cards[i] = messageCard(m, msg, func(u ggui.UI) { show(u, msg.ID) })
			}
			return widget.Box(widget.Scroll(widget.Column(cards...).Gap(8).Stretch())).MaxHeight(pinsMaxHeight)
		})
	})
}

// messageCard is a message shown away from its channel: who wrote it,
// when, and what, with a button that goes to it.
func messageCard(m *Model, msg backend.Message, show ggui.Action) ggui.Widget {
	header := widget.Row(
		picture(msg.Author.AvatarURL, msg.Author.Name, 20, 10),
		widget.Text(msg.Author.Name).Weight(ggui.WeightSemibold).Size(14).NoWrap(),
		widget.Expanded(ui.Caption(m.stamp(msg.Time)).NoWrap()),
		ui.Button("Jump", show).Outline().Size(ui.ButtonSmall).Name("Jump to message"),
	).Gap(8).Align(widget.AlignCenter)
	parts := []ggui.Widget{header}
	if msg.Content != "" && !justItsPicture(msg) {
		parts = append(parts, messageBody(m, msg))
	}
	parts = append(parts, messageExtras(m, msg)...)
	return widget.Box(widget.Column(parts...).Gap(6).Stretch()).Pad(10).Radius(8).Fill(theme.Muted)
}

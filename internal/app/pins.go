package app

import (
	"image/color"
	"math"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// The sizes of the lists that open from the header, as Discord's are.
const (
	pinsWidth     = 420.0
	threadsWidth  = 480.0
	pinsMaxHeight = 480.0
)

// protipColor is the green of the word that begins Discord's tips.
var protipColor = color.RGBA{0x45, 0xa3, 0x66, 0xff}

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
	popover := ui.PopoverWith(lucide.Pin.Icon().Size(20).Color(subtleColor), ggui.If(open, func() ggui.Widget {
		return pinsPanel(m, func(u ggui.UI, id backend.ID) {
			u.Set(open, false)
			// On the client's own port: work begun from the panel's
			// would be given up as the panel closes.
			m.port.Post(func(u ggui.UI) { m.JumpTo(u, id) })
		})
	})).BindOpen(open).Name("Pinned Messages").Align(widget.PopupEnd).Width(pinsWidth).Pad(0)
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
		head := widget.Box(widget.Row(
			lucide.Pin.Icon().Size(24).Color(subtleColor),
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
				face := widget.Stack(
					widget.Align(widget.EmptyBox().Size(90, 90).Radius(45).Fill(theme.MutedFg.Alpha(.3))).Left().Bottom(),
				).Over(widget.Align(lucide.FaceSlightlyFrowning.Icon().Size(108).Color(theme.Card)).Left().Bottom(), ggui.EdgeInsets{Left: -9, Bottom: -9}).
					Over(widget.Align(widget.Transform(lucide.Pin.Icon().Size(48).Color(theme.MutedFg)).Rotate(math.Pi/4)).Right().Top(),
						ggui.EdgeInsets{Right: 22, Top: 4})
				return widget.Column(
					widget.Padding(widget.Column(
						widget.Center(widget.Box(face).Size(120, 120)),
						widget.Text("This channel doesn't have any\npinned messages... yet.").Size(16).Weight(ggui.WeightMedium).Align(0.5),
					).Gap(20).Stretch(), 16, 16, 32, 16),
					widget.Box(widget.Column(
						widget.Text("Protip:").Size(14).Weight(ggui.WeightSemibold).Color(protipColor).Align(0.5),
						widget.Text("Users with the 'Pin Messages' permission can pin a message from its context menu.").
							Size(14).Color(theme.MutedFg).Align(0.5),
					).Stretch()).Pad(26, 16).Fill(color.NRGBA{151, 151, 159, 31}),
				).Stretch()
			}
			cards := make([]ggui.Widget, len(s.msgs))
			for i, msg := range s.msgs {
				cards[i] = searchCard(m, msg, func(u ggui.UI) { show(u, msg.ID) })
			}
			return widget.Box(widget.Scroll(widget.Padding(widget.Column(cards...).Gap(8).Stretch(), 16))).MaxHeight(pinsMaxHeight)
		})
		return widget.Box(widget.Column(head, ui.Divider(), body).Stretch()).Radius(8).Clip().Fill(theme.Card)
	})
}

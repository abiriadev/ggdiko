package app

import (
	"image/color"
	"time"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"
)

// toastKind is what a toast tells of, which gives it its colors.
type toastKind int

const (
	toastPlain toastKind = iota
	toastGood
	// toastSent tells of a message passed on.
	toastSent
	toastBad
)

// toast is a line that comes up for a moment under the headers. Nothing in
// it can be pressed, and what is under it still can.
type toast struct {
	text string
	kind toastKind
}

// How a toast comes and goes, as in Discord: it is there for three seconds,
// and the next waits for it to be gone.
const (
	toastLasts = 3 * time.Second
	toastMoves = 300 * time.Millisecond
	toastWidth = 280.0
	// toastTop is under the title bar and a page's header.
	toastTop = titleHeight + 1 + headerHeight + 1 + 8
)

var (
	toastGoodFill = theme.Var("toast-good")
	toastBadFill  = theme.Var("toast-bad")
	toastGoodLine = rgb(0x34995b)
	toastBadLine  = rgb(0xe24d50)
)

// say shows a toast, once those said before it are gone.
func (m *Model) say(u ggui.UI, kind toastKind, text string) {
	m.toasts = append(m.toasts, toast{text, kind})
	if len(m.toasts) == 1 {
		m.nextToast(u)
	}
}

// complain says that something did not go well, and why.
func (m *Model) complain(u ggui.UI, failed string, err error) {
	m.say(u, toastBad, failed+": "+err.Error())
}

func (m *Model) nextToast(u ggui.UI) {
	here := ggui.State(true)
	shown := u.Present(ggui.NewOverlay(ggui.OverlaySpec{
		Layer: ggui.LayerNotice,
		Build: func(func()) ggui.Widget {
			card := widget.Transition(m.toasts[0].card()).Fade().Slide(0, -44).Duration(toastMoves).Easing(ggui.EaseLinear)
			return widget.Padding(widget.Align(widget.Presence(here, card)).At(.5, 0), toastTop, 8, 8, 8)
		},
	}))
	time.AfterFunc(toastLasts, func() { m.port.Post(ggui.SetTo(here, false)) })
	time.AfterFunc(toastLasts+toastMoves, func() {
		m.port.Post(func(u ggui.UI) {
			shown.Dismiss()
			if m.toasts = m.toasts[1:]; len(m.toasts) > 0 {
				m.nextToast(u)
			}
		})
	})
}

func (t toast) card() ggui.Widget {
	lines := 2
	var mark string
	var ink, tint, line color.Color = nil, color.Transparent, theme.InputBorder
	ground := overlayFill
	switch t.kind {
	case toastSent:
		mark, ink = "forward", goodColor
	case toastGood:
		mark, ink, tint, line, ground = "circle-check", goodColor, toastGoodFill, toastGoodLine, panelFill
	case toastBad:
		// Discord cuts after two lines too, but ours say why.
		lines = 4
		mark, ink, tint, line, ground = "circle-alert", theme.Destructive, toastBadFill, toastBadLine, panelFill
	}
	parts := []ggui.Widget{widget.Flexible(widget.Text(t.text).Size(16).LineHeight(1.25).Color(strongColor).MaxLines(lines).Ellipsis())}
	if mark != "" {
		parts = append([]ggui.Widget{glyph(mark, 20).Color(ink)}, parts...)
	}
	inner := widget.Box(widget.HugX(widget.Row(parts...).Gap(8).Align(widget.AlignCenter))).Pad(12).Radius(12).Fill(tint).Border(1, line)
	return widget.Semantics(widget.Box(widget.Box(inner).Radius(12).Fill(ground).Shadow(liftShadow...)).MaxWidth(toastWidth), ggui.RoleStatus, t.text)
}

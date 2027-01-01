package app

import (
	"math"
	"time"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"
)

// modalWidth is how wide Discord's usual dialog is.
const modalWidth = 480.0

// modal is a dialog laid out as Discord's: a heading of 20 with a line
// under it if there is one, a button in the corner that closes, the body,
// and at the foot the buttons, which share the width.
type modal struct {
	title string
	// head stands in the place of the title, which then only names the
	// dialog.
	head ggui.Widget
	// under is the line below the title, and body what the dialog is
	// about; either may be nil.
	under, body ggui.Widget
	// more goes under the body from edge to edge, as a list does.
	more ggui.Widget
	// buttons are the ones at the foot, the last the one to go ahead with.
	buttons []*ui.ButtonWidget
	width   float64
	// beside stands at the left of the buttons, which then are no wider
	// than they need.
	beside ggui.Widget
	// sure has the last button take the keys, so that Enter goes ahead: a
	// question that is answered by its buttons alone.
	sure bool
	// quiet leaves out the button that closes.
	quiet bool
	// stacked has the buttons one over the other.
	stacked bool
	// near has the body right under the heading, as a text that goes with
	// it is.
	near bool
	// over is the room over the body, where it is not the usual.
	over float64
	// line draws a line over the buttons, for a body that scrolls.
	line bool
	// flush has more reach the lower edge.
	flush bool
	// foot stands under the line in place of the buttons.
	foot ggui.Widget
	// tall has the dialog as high as one gets, whatever is in it.
	tall bool
}

// show opens the dialog.
func (d modal) show(u ggui.UI) ggui.OverlayHandle {
	var shown ggui.OverlayHandle
	// The title leaves room for the button that closes.
	right := 0.0
	if !d.quiet {
		right = 36
	}
	head := []ggui.Widget{widget.Padding(widget.Text(d.title).Size(20).LineHeight(1.2).Weight(ggui.WeightSemibold).Color(strongColor), 0, right, 0, 0)}
	if d.under != nil {
		head = append(head, d.under)
	}
	parts := []ggui.Widget{widget.Padding(widget.Column(head...).Gap(8).Stretch(), 24, 24, 0, 24)}
	if d.head != nil {
		parts[0] = d.head
	}
	if d.body != nil {
		over := 24.0
		if d.near {
			over = 16
		}
		if d.over > 0 {
			over = d.over
		}
		under := 0.0
		if d.line {
			under = 20
		}
		// It scrolls where the window has no room for the whole.
		parts = append(parts, widget.Flexible(widget.Scroll(widget.Padding(d.body, over, 24, under, 24))))
	}
	if d.more != nil {
		parts = append(parts, d.more)
	}
	if d.foot != nil {
		parts = append(parts, ui.Divider(), widget.Padding(d.foot, 24))
	} else if len(d.buttons) > 0 {
		gap := 24.0
		if d.line {
			parts = append(parts, ui.Divider())
			gap = 16
			if d.over > 0 {
				gap = 24
			}
		}
		buttons, wide := make([]ggui.Widget, len(d.buttons)), make([]ggui.Widget, len(d.buttons))
		for i, b := range d.buttons {
			buttons[i] = b.Size(ui.ButtonLarge)
			if d.sure && i == len(d.buttons)-1 {
				buttons[i] = widget.AutoFocus(buttons[i])
			}
			wide[i] = widget.Expanded(buttons[i])
		}
		var foot ggui.Widget = widget.Row(wide...).Gap(8)
		if d.beside != nil {
			foot = widget.Row(widget.Expanded(d.beside), widget.Row(buttons...).Gap(8)).Gap(8).Align(widget.AlignCenter)
		}
		if d.stacked {
			foot = widget.Column(buttons...).Gap(8).Stretch()
		}
		parts = append(parts, widget.Padding(foot, gap, 24, 24, 24))
	} else if !d.flush {
		parts = append(parts, widget.EmptyBox().Height(24))
	}
	width := d.width
	if width == 0 {
		width = modalWidth
	}
	var inner ggui.Widget = widget.Column(parts...).Stretch()
	if !d.tall {
		inner = widget.HugY(inner)
	}
	var box ggui.Widget = widget.Box(inner).MaxHeight(800).Width(width).Radius(12).Clip().Fill(theme.Card).
		Border(1, theme.Border).Shadow(liftShadow...)
	if !d.quiet {
		shut := ui.ButtonWith(lucide.X.Icon().Size(20).Color(subtleColor), func(ggui.UI) { shown.Dismiss() }).
			Ghost().Pad(0).Radius(8).Name("Close")
		box = widget.Stack(box).Over(widget.Align(widget.Box(shut).Size(40, 40)).At(1, 0), ggui.EdgeInsets{Top: 9, Right: 9})
	}
	shown = arrive(u, ggui.OverlaySpec{
		Layer: ggui.LayerModal, Modal: true, TrapFocus: true, DismissOnEsc: true, DismissOnScrim: true,
		Scrim: windowScrim,
		Build: func(func()) ggui.Widget {
			return widget.Padding(widget.Center(widget.Semantics(box, ggui.RoleDialog, d.title)), 56, 24)
		},
	})
	return shown
}

// arrive shows a dialog the way Discord's come: from nothing and a little
// small, on a spring. It goes at once.
func arrive(u ggui.UI, spec ggui.OverlaySpec) ggui.OverlayHandle {
	build := spec.Build
	spec.Build = func(shut func()) ggui.Widget {
		return widget.Transition(build(shut)).Fade().Scale(.9).Duration(arriveTime).Easing(arriving)
	}
	return u.Present(ggui.NewOverlay(spec))
}

// arriveTime is when what is left of the spring is not seen any more.
const arriveTime = 200 * time.Millisecond

// arriving is Discord's spring, of tension 1000 and friction 48, over
// arriveTime.
func arriving(at float64) float64 {
	if at >= 1 {
		return 1
	}
	const fades = 48.0 / 2
	t, swings := at*arriveTime.Seconds(), math.Sqrt(1000-fades*fades)
	return 1 - math.Exp(-fades*t)*(math.Cos(swings*t)+fades/swings*math.Sin(swings*t))
}

// liftShadow is the shadow under what floats: one of the two is clear in
// each theme, for a light one is wider and fainter.
var liftShadow = []ggui.ShadowStyle{
	{Offset: ggui.Pt(0, 12), Blur: 24, Color: theme.Var("shade-dark")},
	{Offset: ggui.Pt(0, 12), Blur: 36, Color: theme.Var("shade-light")},
}

// confirm asks before something is done that cannot be taken back, or is
// not to be done by mistake.
func (m *Model) confirm(u ggui.UI, title string, text []widget.TextSpan, button string, act ggui.Action) {
	var shown ggui.OverlayHandle
	shown = modal{
		title: title, near: true, sure: true, body: widget.RichText(text...).Size(16).LineHeight(1.25),
		buttons: []*ui.ButtonWidget{
			ui.Button("Cancel", func(ggui.UI) { shown.Dismiss() }).Secondary(),
			ui.Button(button, func(ggui.UI) {
				shown.Dismiss()
				// What a button in the dialog waits for ends with it.
				m.port.Post(act)
			}).Destructive(),
		},
	}.show(u)
}

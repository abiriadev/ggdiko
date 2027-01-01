package app

import (
	"slices"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/ui/chat"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// messageKeys takes the keys for the list of messages, which Tab gets to as
// to a button: they go from message to message, and act on the one they are
// at. That one is OnMessage.
func messageKeys(m *Model) ggui.Widget {
	region := widget.Focus(widget.EmptyBox().Size(1, 1)).OnFocus(func(on bool) {
		ggui.RunAction(func(u ggui.UI) {
			if !on {
				u.Set(m.OnMessage, 0)
				return
			}
			if m.byKeys = true; !u.Peek(m.OnMessage).Valid() {
				m.stepMessage(u, 0)
			}
		})
	})
	return widget.Semantics(widget.Within(m.messagesAt.Attach(region)).OnKey(func(ev ggui.KeyEvent) bool {
		taken := false
		ggui.RunAction(func(u ggui.UI) { taken = m.messageKey(u, ev) })
		return taken
	}), ggui.RoleGroup, "Messages by keyboard")
}

// stepMessage goes by messages down the list, and by none to the last.
func (m *Model) stepMessage(u ggui.UI, by int) {
	msgs := u.Peek(m.Messages)
	if len(msgs) == 0 {
		return
	}
	at := slices.IndexFunc(msgs, func(msg backend.Message) bool { return msg.ID == u.Peek(m.OnMessage) })
	if at < 0 || by == 0 {
		at = len(msgs) - 1
	} else {
		at = min(max(at+by, 0), len(msgs)-1)
	}
	u.Set(m.OnMessage, msgs[at].ID)
	if m.transcript != nil {
		m.transcript.ScrollToMessage(msgs[at].ID.String(), chat.ScrollAlignNearest)
	}
}

// messageKey does what a key does to the message the keys are at, and
// reports whether it does something.
func (m *Model) messageKey(u ggui.UI, ev ggui.KeyEvent) bool {
	msgs := u.Peek(m.Messages)
	at := slices.IndexFunc(msgs, func(msg backend.Message) bool { return msg.ID == u.Peek(m.OnMessage) })
	if ev.Kind != ggui.KeyPress || at < 0 {
		return false
	}
	msg := msgs[at]
	may := m.rightsTo(msg)
	said := msg.Content
	if msg.System != "" {
		said = msg.System
	}
	plain := ev.Mods == (ggui.Mods{})
	shifted := ev.Mods == (ggui.Mods{Shift: true})
	// What opens over the client waits for the key to be done with.
	later := func(act ggui.Action) { m.port.Post(act) }
	switch {
	case ev.Key == ggui.KeyC && ev.Mods.Cmd():
		ggui.CurrentClipboard().Write(said)
	case ev.Key == ggui.KeyEnter && ev.Mods == (ggui.Mods{Alt: true}):
		m.MarkUnread(u, msg)
	case (ev.Key == ggui.KeyEqual || ev.Key == ggui.KeyNumpadAdd) && (plain || shifted):
		if open := m.pickers[msg.ID]; may.react && open != nil {
			later(ggui.SetTo(open, true))
		}
	case ev.Key == ggui.KeyBackspace && (plain || shifted):
		switch {
		case may.remove && shifted:
			m.DeleteMessage(u, msg)
		case may.remove:
			later(func(u ggui.UI) { m.confirmDelete(u, msg, true) })
		}
	case !plain:
		return false
	case ev.Key == ggui.KeyArrowUp:
		m.stepMessage(u, -1)
	case ev.Key == ggui.KeyArrowDown:
		m.stepMessage(u, 1)
	case ev.Key == ggui.KeyEscape:
		m.composer.Focus()
	case ev.Key == ggui.KeyE && may.edit:
		m.StartEdit(u, msg)
	case ev.Key == ggui.KeyP && may.pin:
		later(func(u ggui.UI) { m.askPin(u, msg, !msg.Pinned) })
	case ev.Key == ggui.KeyR && may.reply:
		m.StartReply(u, msg)
	case ev.Key == ggui.KeyF && msg.System == "":
		later(func(u ggui.UI) { m.forwardDialog(u, msg) })
	case ev.Key == ggui.KeyS && said != "" && canSpeak():
		speak(msg.Author.Name + " said " + plainText(m, msg, said))
	case slices.Contains([]ggui.KeyboardKey{ggui.KeyE, ggui.KeyP, ggui.KeyR, ggui.KeyF, ggui.KeyS}, ev.Key):
		// Not for this message, and no word to write either.
	default:
		return false
	}
	return true
}

// keyRing is the line around the message the keys are at.
func keyRing(m *Model, msg backend.Message, row ggui.Widget) ggui.Widget {
	at := ggui.Map(m.OnMessage, func(now backend.ID) bool { return now == msg.ID })
	return widget.Stack(row).Over(ggui.If(at, func() ggui.Widget {
		return widget.EmptyBox().Corners(ggui.Corners{TopRight: 8, BottomRight: 8}).Border(4, rgb(0x00b0f4))
	}), ggui.EdgeInsets{Top: -4, Bottom: -4})
}

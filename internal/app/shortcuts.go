package app

import (
	"slices"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// shortcut is one of the client's keyboard shortcuts: Discord's own,
// with "cmd" for the key that is Ctrl outside macOS.
type shortcut struct {
	chord, about string
	do           func(*Model) ggui.Action
}

// shortcutGroup is some shortcuts under a heading.
type shortcutGroup struct {
	title string
	keys  []shortcut
}

// shortcuts are the keys the client answers to wherever the focus is, in
// the groups Discord's own list has them in. It is filled as the program
// starts: the list names itself.
var shortcuts []shortcutGroup

func init() {
	shortcuts = []shortcutGroup{
		{"Navigation", []shortcut{
			{"cmd+k", "Quick Switcher", func(m *Model) ggui.Action { return m.OpenSwitcher }},
			{"alt+up", "Previous channel", func(m *Model) ggui.Action { return m.stepChannel(-1, false) }},
			{"alt+down", "Next channel", func(m *Model) ggui.Action { return m.stepChannel(1, false) }},
			{"alt+shift+up", "Previous unread channel", func(m *Model) ggui.Action { return m.stepChannel(-1, true) }},
			{"alt+shift+down", "Next unread channel", func(m *Model) ggui.Action { return m.stepChannel(1, true) }},
			{"cmd+alt+up", "Previous server", func(m *Model) ggui.Action { return m.stepGuild(-1) }},
			{"cmd+alt+down", "Next server", func(m *Model) ggui.Action { return m.stepGuild(1) }},
		}},
		{"Chat", []shortcut{
			{"shift+escape", "Mark server as read", func(m *Model) ggui.Action {
				return func(u ggui.UI) {
					var ids []backend.ID
					for _, c := range u.Peek(m.Channels) {
						ids = append(ids, c.ID)
					}
					m.MarkAllRead(u, ids...)
				}
			}},
			{"cmd+shift+u", "Upload a file", func(m *Model) ggui.Action { return m.ChooseFiles }},
			{"cmd+u", "Show or hide the member list", func(m *Model) ggui.Action {
				return func(u ggui.UI) { u.Toggle(m.ShowMembers) }
			}},
		}},
		{"Miscellaneous", []shortcut{
			{"cmd+slash", "Keyboard shortcuts", func(m *Model) ggui.Action { return m.shortcutsDialog }},
		}},
	}
}

// withShortcuts makes child answer to the client's shortcuts.
func withShortcuts(m *Model, child ggui.Widget) ggui.Widget {
	var w *widget.ShortcutWidget
	for _, group := range shortcuts {
		for _, k := range group.keys {
			do := k.do(m)
			run := func() { ggui.RunAction(do) }
			if w == nil {
				w = widget.Shortcut(child, ggui.MustChord(k.chord), run)
				continue
			}
			w.Add(ggui.MustChord(k.chord), run)
		}
	}
	return w
}

// stepChannel shows the channel after the shown one in the list, or
// before it; unread, the next one with something unread.
func (m *Model) stepChannel(by int, unread bool) ggui.Action {
	return func(u ggui.UI) {
		if u.Peek(m.Page) != PageChat {
			return
		}
		chs := slices.DeleteFunc(slices.Clone(u.Peek(m.Channels)), func(c backend.Channel) bool {
			// A voice channel is joined by a tap, not passed through.
			return !c.Kind.Opens() || c.Kind.Speaks()
		})
		at := slices.IndexFunc(chs, func(c backend.Channel) bool { return c.ID == u.Peek(m.Channel) })
		if len(chs) == 0 {
			return
		}
		for i := 1; i <= len(chs); i++ {
			c := chs[((at+by*i)%len(chs)+len(chs))%len(chs)]
			if !unread || c.Unread {
				m.SelectChannel(u, c.ID)
				return
			}
		}
	}
}

// stepGuild shows the server after the shown one in the rail, or before
// it, the direct messages among them.
func (m *Model) stepGuild(by int) ggui.Action {
	return func(u ggui.UI) {
		ids := []backend.ID{backend.Home}
		for _, g := range u.Peek(m.Guilds) {
			ids = append(ids, g.ID)
		}
		at := slices.Index(ids, u.Peek(m.Guild))
		m.SelectGuild(u, ids[((at+by)%len(ids)+len(ids))%len(ids)])
	}
}

// shortcutsDialog lists the client's keyboard shortcuts.
func (m *Model) shortcutsDialog(u ggui.UI) {
	var rows []ggui.Widget
	for _, group := range shortcuts {
		rows = append(rows, widget.Padding(
			widget.Text(group.title).Size(12).Weight(ggui.WeightSemibold).Color(theme.MutedFg), 8, 0, 0, 0))
		for _, k := range group.keys {
			rows = append(rows, widget.Row(
				widget.Expanded(widget.Text(k.about).Size(14)),
				widget.Box(widget.Text(ggui.MustChord(k.chord).Label()).Size(12).Weight(ggui.WeightSemibold)).
					Pad(3, 8).Radius(4).Fill(theme.Muted).Border(1, theme.Border),
			).Gap(12).Align(widget.AlignCenter))
		}
	}
	u.Present(ui.Dialog("Keyboard Shortcuts", widget.Box(widget.Scroll(widget.Column(rows...).Gap(8).Stretch())).MaxHeight(420)).
		Name("Keyboard Shortcuts").Width(480))
}

// runShortcut runs the shortcut a key press is, if it is one, for a
// widget that takes the key before the shortcuts hear of it.
func runShortcut(m *Model, ev ggui.KeyEvent) bool {
	for _, group := range shortcuts {
		for _, k := range group.keys {
			if ev.Is(ggui.MustChord(k.chord)) {
				ggui.RunAction(k.do(m))
				return true
			}
		}
	}
	return false
}

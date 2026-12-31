package app

import (
	"runtime"
	"slices"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/platform"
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
	// On macOS the arrows with Option move over words.
	back, forward := "alt+left", "alt+right"
	if runtime.GOOS == "darwin" {
		back, forward = "cmd+[", "cmd+]"
	}
	shortcuts = []shortcutGroup{
		{"Navigation", []shortcut{
			{"alt+up", "Previous channel", func(m *Model) ggui.Action { return m.stepChannel(-1, anyChannel) }},
			{"alt+down", "Next channel", func(m *Model) ggui.Action { return m.stepChannel(1, anyChannel) }},
			{"alt+shift+up", "Previous unread channel", func(m *Model) ggui.Action { return m.stepChannel(-1, unreadChannel) }},
			{"alt+shift+down", "Next unread channel", func(m *Model) ggui.Action { return m.stepChannel(1, unreadChannel) }},
			{"cmd+alt+shift+up", "Previous unread channel with mentions", func(m *Model) ggui.Action { return m.stepChannel(-1, mentionedChannel) }},
			{"cmd+alt+shift+down", "Next unread channel with mentions", func(m *Model) ggui.Action { return m.stepChannel(1, mentionedChannel) }},
			{back, "Back in the history of channels", func(m *Model) ggui.Action { return m.stepHistory(-1) }},
			{forward, "Forward in the history of channels", func(m *Model) ggui.Action { return m.stepHistory(1) }},
			{"cmd+alt+up", "Previous server", func(m *Model) ggui.Action { return m.stepGuild(-1) }},
			{"cmd+alt+down", "Next server", func(m *Model) ggui.Action { return m.stepGuild(1) }},
			{"cmd+alt+right", "Toggle between last server and DMs", func(m *Model) ggui.Action { return m.toggleHome }},
			{"cmd+k", "Quick Switcher", func(m *Model) ggui.Action { return m.OpenSwitcher }},
			{"cmd+shift+n", "Create or join a server", func(m *Model) ggui.Action { return m.newServerDialog }},
		}},
		{"Voice and Video", []shortcut{
			{"cmd+shift+m", "Toggle mute", func(m *Model) ggui.Action { return m.ToggleMute }},
			{"cmd+shift+d", "Toggle deafen", func(m *Model) ggui.Action { return m.ToggleDeafen }},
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
			{"cmd+shift+t", "Create a private group", func(m *Model) ggui.Action { return m.newMessageDialog }},
			{"cmd+p", "Toggle pins popout", func(m *Model) ggui.Action { return m.toggle(m.pinsOpen) }},
			{"cmd+i", "Toggle inbox popout", func(m *Model) ggui.Action { return m.toggle(m.inboxOpen) }},
			{"cmd+e", "Toggle emoji picker", func(m *Model) ggui.Action { return m.togglePicker(m.emojiOpen) }},
			{"cmd+g", "Toggle GIF picker", func(m *Model) ggui.Action { return m.togglePicker(m.gifsOpen) }},
			{"cmd+s", "Toggle sticker picker", func(m *Model) ggui.Action { return m.togglePicker(m.stickersOpen) }},
			{"cmd+shift+l", "Copy channel link", func(m *Model) ggui.Action { return m.copyChannelLink }},
			{"cmd+shift+u", "Upload a file", func(m *Model) ggui.Action { return m.ChooseFiles }},
			{"cmd+u", "Show or hide the member list", func(m *Model) ggui.Action {
				return func(u ggui.UI) { u.Toggle(m.ShowMembers) }
			}},
		}},
		{"Miscellaneous", []shortcut{
			{"cmd+shift+h", "Get help", func(*Model) ggui.Action {
				return func(ggui.UI) { _ = platform.OpenURL(helpURL) }
			}},
			{"cmd+f", "Search", func(m *Model) ggui.Action {
				return func(u ggui.UI) {
					if u.Peek(m.Page) == PageChat && u.Peek(m.Channel).Valid() {
						m.searchAt.Focus()
					}
				}
			}},
			{"cmd+slash", "Show Keyboard Shortcuts List", func(m *Model) ggui.Action { return m.shortcutsDialog }},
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

// Which channels stepChannel stops at.
func anyChannel(backend.Channel) bool         { return true }
func unreadChannel(c backend.Channel) bool    { return c.Unread }
func mentionedChannel(c backend.Channel) bool { return c.Mentions > 0 }

// stepChannel shows the channel after the shown one in the list, or
// before it, that is wanted.
func (m *Model) stepChannel(by int, wanted func(backend.Channel) bool) ggui.Action {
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
			if wanted(c) {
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

// place is a channel shown, and the server it was shown in.
type place struct{ guild, channel backend.ID }

// historyKept is how many of the places shown are gone back through.
const historyKept = 100

// visit takes down a place as it is shown. One gone back to is where the
// history is already; any other ends what was ahead of it.
func (m *Model) visit(at place) {
	if at.guild.Valid() && at.guild != backend.Home {
		m.lastGuild = at.guild
	}
	if len(m.been) > 0 {
		if m.been[m.beenAt] == at {
			return
		}
		m.been = m.been[:m.beenAt+1]
	}
	m.been = append(m.been, at)
	if over := len(m.been) - historyKept; over > 0 {
		m.been = slices.Delete(m.been, 0, over)
	}
	m.beenAt = len(m.been) - 1
}

// stepHistory shows the place shown before this one, or the one gone back
// from, passing over what is there no more.
func (m *Model) stepHistory(by int) ggui.Action {
	return func(u ggui.UI) {
		if m.session == nil {
			return
		}
		for i := m.beenAt + by; i >= 0 && i < len(m.been); i += by {
			to := m.been[i]
			if !slices.ContainsFunc(m.session.Channels(to.guild), func(c backend.Channel) bool { return c.ID == to.channel && c.Kind.Opens() }) {
				continue
			}
			m.beenAt = i
			m.lastChannel[to.guild] = to.channel
			if u.Peek(m.Guild) == to.guild {
				m.showChannel(u, to.channel)
			} else {
				m.showGuild(u, to.guild)
			}
			return
		}
	}
}

// toggleHome goes to the direct messages, and from them back to the server
// last shown.
func (m *Model) toggleHome(u ggui.UI) {
	if u.Peek(m.Guild) != backend.Home {
		m.SelectGuild(u, backend.Home)
	} else if slices.ContainsFunc(u.Peek(m.Guilds), func(g backend.Guild) bool { return g.ID == m.lastGuild }) {
		m.SelectGuild(u, m.lastGuild)
	}
}

// toggle opens what the header of a channel or the title bar opens.
func (m *Model) toggle(open *ggui.StateValue[bool]) ggui.Action {
	return func(u ggui.UI) { u.Toggle(open) }
}

// togglePicker opens the composer's panel at one of its tabs, where there
// is a composer, and closes it at the others.
func (m *Model) togglePicker(open *ggui.StateValue[bool]) ggui.Action {
	return func(u ggui.UI) {
		on := !u.Peek(open)
		if cur := u.Peek(m.Current); on && (u.Peek(m.Page) != PageChat || !cur.ID.Valid() || cur.ReadOnly || cur.Kind == backend.KindForum) {
			return
		}
		for _, each := range []*ggui.StateValue[bool]{m.gifsOpen, m.stickersOpen, m.emojiOpen} {
			u.Set(each, on && each == open)
		}
	}
}

// copyChannelLink puts the link of the shown channel on the clipboard.
func (m *Model) copyChannelLink(u ggui.UI) {
	if at := u.Peek(m.Channel); at.Valid() && u.Peek(m.Page) == PageChat {
		ggui.CurrentClipboard().Write(channelLink(u.Peek(m.Guild), at))
	}
}

// channelLink is the address of a channel on Discord's site.
func channelLink(guild, channel backend.ID) string {
	in := guild.String()
	if guild == backend.Home {
		in = "@me"
	}
	return "https://discord.com/channels/" + in + "/" + channel.String()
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
	u.Present(ui.Dialog("Keyboard Shortcuts", widget.Box(widget.Scroll(widget.Padding(widget.Column(rows...).Gap(8).Stretch(), 0, 12, 0, 0))).MaxHeight(420)).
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

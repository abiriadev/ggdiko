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
	// do is nil for a key that is taken elsewhere, and only told of here;
	// one that is no single chord has what is said of it instead.
	do   func(*Model) ggui.Action
	said string
}

// shortcutGroup is some shortcuts under a heading.
type shortcutGroup struct {
	title string
	keys  []shortcut
	// note says when they work, where that is not always.
	note string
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
		{title: "Messages", note: "These shortcuts work when focused on a message.", keys: []shortcut{
			{"", "Edit Message", nil, "E"},
			{"", "Delete Message", nil, "Backspace"},
			{"", "Pin Message", nil, "P"},
			{"", "Add Reaction", nil, "+"},
			{"", "Reply", nil, "R"},
			{"", "Forward Message", nil, "F"},
			{"", "Speak Message", nil, "S"},
			{"cmd+c", "Copy Text", nil, ""},
			{"alt+enter", "Mark Unread", nil, ""},
			{"", "Focus text area", nil, "Esc"},
		}},
		{title: "Navigation", keys: []shortcut{
			{"cmd+alt+up", "Previous server", func(m *Model) ggui.Action { return m.stepGuild(-1) }, ""},
			{"cmd+alt+down", "Next server", func(m *Model) ggui.Action { return m.stepGuild(1) }, ""},
			{"alt+up", "Previous channel", func(m *Model) ggui.Action { return m.stepChannel(-1, anyChannel) }, ""},
			{"alt+down", "Next channel", func(m *Model) ggui.Action { return m.stepChannel(1, anyChannel) }, ""},
			{back, "Back in the history of channels", func(m *Model) ggui.Action { return m.stepHistory(-1) }, ""},
			{forward, "Forward in the history of channels", func(m *Model) ggui.Action { return m.stepHistory(1) }, ""},
			{"alt+shift+up", "Previous unread channel", func(m *Model) ggui.Action { return m.stepChannel(-1, unreadChannel) }, ""},
			{"alt+shift+down", "Next unread channel", func(m *Model) ggui.Action { return m.stepChannel(1, unreadChannel) }, ""},
			{"cmd+alt+shift+up", "Previous unread channel with mentions", func(m *Model) ggui.Action { return m.stepChannel(-1, mentionedChannel) }, ""},
			{"cmd+alt+shift+down", "Next unread channel with mentions", func(m *Model) ggui.Action { return m.stepChannel(1, mentionedChannel) }, ""},
			{"cmd+alt+shift+v", "Navigate to current call", func(m *Model) ggui.Action { return m.goToCall }, ""},
			{"cmd+alt+right", "Toggle between last server and DMs", func(m *Model) ggui.Action { return m.toggleHome }, ""},
			{"cmd+k", "Toggle QuickSwitcher", func(m *Model) ggui.Action { return m.OpenSwitcher }, ""},
			{"cmd+shift+n", "Create or join a server", func(m *Model) ggui.Action { return m.newServerDialog }, ""},
		}},
		{title: "Voice and Video", keys: []shortcut{
			{"cmd+shift+m", "Toggle mute", func(m *Model) ggui.Action { return m.ToggleMute }, ""},
			{"cmd+shift+d", "Toggle deafen", func(m *Model) ggui.Action { return m.ToggleDeafen }, ""},
			{"cmd+enter", "Answer incoming call", func(m *Model) ggui.Action { return m.answer }, ""},
			{"escape", "Decline incoming call", nil, ""},
			{"cmd+quote", "Start call in private message or group", func(m *Model) ggui.Action { return m.callHere }, ""},
		}},
		{title: "Chat", keys: []shortcut{
			{"shift+escape", "Mark server read", func(m *Model) ggui.Action {
				return func(u ggui.UI) {
					var ids []backend.ID
					for _, c := range u.Peek(m.Channels) {
						ids = append(ids, c.ID)
					}
					m.MarkAllRead(u, ids...)
				}
			}, ""},
			{"escape", "Mark channel as read", nil, ""},
			{"cmd+shift+t", "Create a private group", func(m *Model) ggui.Action { return m.newMessageDialog }, ""},
			{"cmd+alt+shift+n", "Create a thread", func(m *Model) ggui.Action { return m.threadHere }, ""},
			{"cmd+p", "Toggle pins popout", func(m *Model) ggui.Action { return m.toggle(m.pinsOpen) }, ""},
			{"cmd+i", "Toggle inbox popout", func(m *Model) ggui.Action { return m.toggle(m.inboxOpen) }, ""},
			{"cmd+e", "Toggle emoji picker", func(m *Model) ggui.Action { return m.togglePicker(m.emojiOpen) }, ""},
			{"cmd+g", "Toggle GIF picker", func(m *Model) ggui.Action { return m.togglePicker(m.gifsOpen) }, ""},
			{"cmd+s", "Toggle sticker picker", func(m *Model) ggui.Action { return m.togglePicker(m.stickersOpen) }, ""},
			{"", "Scroll chat up or down", nil, "Page Up+Page Down"},
			{"shift+pageup", "Jump to oldest unread message", func(m *Model) ggui.Action { return m.oldestUnread }, ""},
			{"", "Focus text area", nil, "Any Key"},
			{"cmd+shift+l", "Copy channel link", func(m *Model) ggui.Action { return m.copyChannelLink }, ""},
			{"cmd+shift+u", "Upload a file", func(m *Model) ggui.Action { return m.ChooseFiles }, ""},
			{"cmd+u", "Toggle channel member list or voice text chat", func(m *Model) ggui.Action {
				return func(u ggui.UI) {
					if u.Peek(m.Current).Kind.Speaks() {
						u.Toggle(m.VoiceChat)
						return
					}
					u.Toggle(m.ShowMembers)
				}
			}, ""},
		}},
		{title: "Miscellaneous", keys: []shortcut{
			{"cmd+shift+h", "Get help", func(*Model) ggui.Action {
				return func(ggui.UI) { _ = platform.OpenURL(helpURL) }
			}, ""},
			{"cmd+f", "Search", func(m *Model) ggui.Action { return m.FindHere }, ""},
			{"shift+f10", "Open context menu", nil, ""},
			{"cmd+slash", "Show Keyboard Shortcuts List", func(m *Model) ggui.Action { return m.shortcutsDialog }, ""},
		}},
	}
}

// withShortcuts makes child answer to the client's shortcuts.
func withShortcuts(m *Model, child ggui.Widget) ggui.Widget {
	var w *widget.ShortcutWidget
	for _, group := range shortcuts {
		for _, k := range group.keys {
			if k.do == nil {
				continue
			}
			do := k.do(m)
			run := func() {
				ggui.RunAction(func(u ggui.UI) {
					// Nothing is done unseen behind the loading screen.
					if !u.Peek(m.Lost) {
						do(u)
					}
				})
			}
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

// shortcutsDialog lists the client's keyboard shortcuts, each on a card.
func (m *Model) shortcutsDialog(u ggui.UI) {
	sections := make([]ggui.Widget, 0, 2*len(shortcuts))
	for _, group := range shortcuts {
		var cards []ggui.Widget
		for i := 0; i < len(group.keys); i++ {
			about, caps := group.keys[i].about, []ggui.Widget{group.keys[i].caps()}
			if both := pairedKeys[about]; both != "" && i+1 < len(group.keys) {
				// The two ways of one thing are on one card.
				i++
				about, caps = both, append(caps, group.keys[i].caps())
			}
			for j := range caps {
				caps[j] = widget.Padding(caps[j], 0, 0, 8, 0)
			}
			cards = append(cards, widget.Box(widget.Column(
				widget.Text(about).Size(14).LineHeight(18.0/14),
				widget.Column(caps...),
			).Gap(8)).Width(180).MinHeight(81).Pad(12).Radius(8).Fill(shortcutFill))
		}
		if len(sections) > 0 {
			sections = append(sections, ui.Divider())
		}
		title := ggui.Widget(widget.Text(group.title).Size(20).LineHeight(1.2).Weight(ggui.WeightSemibold).Color(strongColor))
		if group.note != "" {
			title = widget.Column(title, widget.Text(group.note).Size(14).LineHeight(18.0/14)).Gap(8)
		}
		sections = append(sections, widget.Padding(widget.Column(
			title,
			widget.Wrap(cards...).Gap(24),
		).Gap(16).Stretch(), 24, 8))
	}
	head := widget.Column(
		widget.Row(
			widget.Text("Keyboard Combos").Size(26).LineHeight(34.0/26).Color(strongColor).NoWrap(),
			shortcut{chord: "cmd+slash"}.caps(),
		).Gap(20).Align(widget.AlignCenter),
		widget.Text("Master these to be the greatest Discord Discord Revolution player").Size(16).LineHeight(1.25),
	).Gap(5).Stretch()
	box := widget.Box(widget.Column(
		widget.Padding(head, 20, 40),
		widget.Expanded(widget.Scroll(widget.Padding(widget.Column(sections...).Stretch(), 0, 16))),
	).Stretch()).Width(950).Radius(4).Clip().Fill(theme.Bg).Shadow(liftShadow...)
	u.Present(ggui.NewOverlay(ggui.OverlaySpec{
		Layer: ggui.LayerModal, Modal: true, TrapFocus: true, DismissOnEsc: true, DismissOnScrim: true,
		Scrim: windowScrim,
		Build: func(func()) ggui.Widget {
			return widget.Padding(widget.Center(widget.Semantics(box, ggui.RoleDialog, "Keyboard Combos")), 71, 24)
		},
	}))
}

// shortcutFill is the ground of a shortcut's card.
var shortcutFill = thin(0x999999, 0x14)

// caps draws the keys of a shortcut.
func (k shortcut) caps() ggui.Widget {
	if k.chord == "" {
		return keyCaps(k.said)
	}
	return keyCaps(ggui.MustChord(k.chord).Label())
}

// goToCall shows the channel of the call the account is in.
func (m *Model) goToCall(u ggui.UI) {
	call := u.Peek(m.Call)
	if call.State == backend.CallNone {
		return
	}
	if u.Peek(m.Guild) != call.Guild {
		m.lastChannel[call.Guild] = call.Channel
		m.SelectGuild(u, call.Guild)
		return
	}
	m.SelectChannel(u, call.Channel)
}

// answer takes the first call that asks for the account, and decline turns
// it down.
func (m *Model) answer(u ggui.UI) {
	if rings := u.Peek(m.Rings); len(rings) > 0 {
		m.JoinCall(u, rings[0].Channel)
	}
}

func (m *Model) decline(u ggui.UI) bool {
	rings := u.Peek(m.Rings)
	if len(rings) == 0 {
		return false
	}
	m.DeclineCall(u, rings[0].Channel)
	return true
}

// callHere starts the call of the shown direct message, or joins it.
func (m *Model) callHere(u ggui.UI) {
	c := u.Peek(m.Current)
	if u.Peek(m.Page) != PageChat || c.Kind != backend.KindDM && c.Kind != backend.KindGroupDM {
		return
	}
	if call := u.Peek(m.Call); call.State == backend.CallNone || call.Channel != c.ID {
		m.JoinCall(u, c.ID)
	}
}

// threadHere asks for a new thread in the shown channel.
func (m *Model) threadHere(u ggui.UI) {
	c := u.Peek(m.Current)
	if u.Peek(m.Page) == PageChat && (c.Kind == backend.KindText || c.Kind == backend.KindAnnouncement) && c.GuildID.Valid() && !c.ReadOnly {
		m.newThreadDialog(u, backend.Message{ChannelID: c.ID})
	}
}

// oldestUnread goes to the first message that is new in the shown channel.
func (m *Model) oldestUnread(u ggui.UI) {
	read := u.Peek(m.Fresh)
	if u.Peek(m.Page) != PageChat || !read.Valid() {
		return
	}
	for _, msg := range u.Peek(m.Messages) {
		if msg.ID > read {
			m.JumpTo(u, msg.ID)
			return
		}
	}
}

// runShortcut runs the shortcut a key press is, if it is one, for a
// widget that takes the key before the shortcuts hear of it.
func runShortcut(m *Model, ev ggui.KeyEvent) bool {
	for _, group := range shortcuts {
		for _, k := range group.keys {
			if k.do != nil && ev.Is(ggui.MustChord(k.chord)) {
				ggui.RunAction(k.do(m))
				return true
			}
		}
	}
	return false
}

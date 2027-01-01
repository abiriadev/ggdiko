package app

import (
	"context"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// directEntries are what the menu of a direct message offers, in the order
// of Discord's: in the list, or of the other in the conversation itself.
func (m *Model) directEntries(c backend.Channel, listed bool) []ui.MenuEntry {
	who := c.Peer
	entries := []ui.MenuEntry{
		ui.MenuItem("Mark As Read", func(u ggui.UI) { m.MarkAllRead(u, c.ID) }).Disabled(!c.Unread),
		ui.MenuSeparator(),
	}
	entries = append(entries, m.knowEntries(who, false)...)
	entries = append(entries, m.posted("Close DM", func(u ggui.UI) { m.closeDM(u, c) }), ui.MenuSeparator())
	entries = append(entries, m.standingEntries(who, 0)...)
	if listed {
		entries = append(entries, ui.MenuSeparator())
		entries = append(entries, m.muteEntries("@"+c.Name, c.Muted, c.MutedUntil, func(u ggui.UI, mute backend.Mute) { m.SetMuted(u, backend.Home, c.ID, mute) })...)
	}
	if !m.shape.opts.Developer {
		return entries
	}
	entries = m.withID(entries, "Copy User ID", who.ID)
	if listed {
		entries = append(entries, ui.MenuItem("Copy Channel ID", func(ggui.UI) { ggui.CurrentClipboard().Write(c.ID.String()) }).Leading(glyph("id", 20)))
	}
	return entries
}

// knowEntries are to see an account, to reach it, and to keep something
// about it: writes is whether to write to it is among them.
func (m *Model) knowEntries(who backend.User, writes bool) []ui.MenuEntry {
	entries := []ui.MenuEntry{m.posted("Profile", func(u ggui.UI) { m.ShowProfile(u, who) })}
	if writes {
		entries = append(entries, ui.MenuItem("Message", func(u ggui.UI) { m.MessageUser(u, who.ID) }))
	}
	// In a menu that leads to the direct messages only friends are called.
	_, friend := m.friend(who.ID)
	if !who.Bot && (friend || !writes) {
		entries = append(entries, ui.MenuItem("Start a Call", func(u ggui.UI) { m.callUser(who.ID) }))
	}
	entries = append(entries, m.noteEntry(who))
	if f, ok := m.friend(who.ID); ok {
		name := "Add Friend Nickname"
		if f.Nickname != "" {
			name = "Change Friend Nickname"
		}
		entries = append(entries, m.posted(name, func(u ggui.UI) { m.friendNickname(u, f) }))
	}
	return entries
}

// standingEntries are to have an account come to a server, and how it
// stands with this one.
func (m *Model) standingEntries(who backend.User, but backend.ID) []ui.MenuEntry {
	var entries []ui.MenuEntry
	if to := m.inviteOver(who, but); to != nil && m.relationWith(who.ID) != backend.RelationBlocked {
		entries = append(entries, to)
	}
	return append(entries, m.relationEntries(who)...)
}

// noteEntry leads to what the account noted of another.
func (m *Model) noteEntry(who backend.User) ui.MenuEntry {
	return m.posted(m.noteLabel(who.ID), func(u ggui.UI) { m.editNote(u, who) }).Description("Only visible to you")
}

// noteLabel tells to write a note, or to change the one that is known.
func (m *Model) noteLabel(who backend.ID) string {
	for key, kept := range m.profiles {
		if key.user == who && kept.profile.Note != "" {
			return "Edit Note"
		}
	}
	return "Add Note"
}

// editNote opens the profile of an account with its note ready to write.
func (m *Model) editNote(u ggui.UI, who backend.User) {
	m.ShowProfile(u, who)
	m.noteOf = who.ID
}

// friend is an account that is one.
func (m *Model) friend(who backend.ID) (found backend.Contact, ok bool) {
	ggui.RunAction(func(u ggui.UI) {
		for _, c := range u.Peek(m.Contacts) {
			if c.User.ID == who && isFriend(c) {
				found, ok = c, true
			}
		}
	})
	return found, ok
}

// friendNickname asks for the name this account has for a friend.
func (m *Model) friendNickname(u ggui.UI, f backend.Contact) {
	title := "Add Friend Nickname"
	if f.Nickname != "" {
		title = "Change Friend Nickname"
	}
	name := ggui.State(f.Nickname)
	focus := &ggui.FocusRef{}
	var shown ggui.OverlayHandle
	save := func(u ggui.UI) {
		now := u.Peek(name)
		shown.Dismiss()
		m.do("The nickname was not changed", func(ctx context.Context, s backend.Session) error {
			return s.SetFriendNickname(ctx, f.User.ID, now)
		}, nil)
	}
	input := widget.TextInput(name).Name("Friend Nickname").Placeholder(cmpOr(f.Called, f.User.Name)).Style(ggui.TextStyle{Size: 16}).
		Filter(func(s string) string { return firstLetters(s, 32) }).OnSubmit(func(string) { ggui.RunAction(save) })
	shown = modal{
		title: title,
		under: widget.Text("Find a friend faster with a personal nickname. It will only be visible to you in your direct messages.").
			Size(16).LineHeight(1.25).Color(subtleColor),
		body: widget.Column(
			widget.Text("Friend Nickname").Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).Color(strongColor),
			field(widget.AutoFocus(focus.Attach(input)), 40),
			widget.Align(ui.ButtonWith(widget.Text("Reset Friend Nickname").Size(14).LineHeight(18.0/14).Weight(ggui.WeightMedium).Color(linkColor).NoWrap(),
				func(u ggui.UI) {
					u.Set(name, "")
					focus.Focus()
				}).Ghost().Pad(0).Name("Reset Friend Nickname")).Left(),
		).Gap(8).Stretch(),
		buttons: []*ui.ButtonWidget{
			ui.Button("Cancel", func(ggui.UI) { shown.Dismiss() }).Secondary(),
			ui.Button("Save", save),
		},
	}.show(u)
}

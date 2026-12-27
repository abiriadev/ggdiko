package app

import (
	"log/slog"
	"strconv"
	"strings"

	"github.com/ironpark/ggui"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// noteID names a channel's notification. A channel has one at a time: a
// new message takes the place of the one before it.
func noteID(channel backend.ID) string { return "channel-" + channel.String() }

// notify tells the user of a new message, unless they are looking at it or
// asked for quiet.
func (m *Model) notify(u ggui.UI, ev backend.MessageCreated) {
	msg := ev.Message
	if m.notes == nil || !ev.Notify || !u.Peek(m.Notify) || u.Peek(m.Self).Status == backend.StatusDND || m.looking(u, msg.ChannelID) {
		return
	}
	n := ggui.Notification{
		ID: noteID(msg.ChannelID), Title: msg.Author.Name, Subtitle: m.placeName(ev.GuildID, msg.ChannelID), Body: noteBody(m, msg),
		Sound: u.Peek(m.NotifySound), Group: msg.ChannelID.String(),
	}
	if err := m.notes.Notify(n); err != nil {
		slog.Warn("showing a notification", "err", err)
		return
	}
	m.notified[msg.ChannelID] = ev.GuildID
}

// looking is whether a channel is in front of the user.
func (m *Model) looking(u ggui.UI, channel backend.ID) bool {
	return u.Peek(m.Focused) && u.Peek(m.Page) == PageChat && u.Peek(m.Channel) == channel
}

// placeName says where a message was written: nothing for a direct message
// between two, whose author says it all.
func (m *Model) placeName(guild, channel backend.ID) string {
	name := ""
	for _, c := range m.session.Channels(guild) {
		if c.ID != channel {
			continue
		}
		switch c.Kind {
		case backend.KindDM:
			return ""
		case backend.KindGroupDM:
			return c.Name
		case backend.KindThread:
			name = c.Name
		default:
			name = "#" + c.Name
		}
	}
	for _, g := range m.session.Guilds() {
		if g.ID == guild && name != "" {
			return name + ", " + g.Name
		} else if g.ID == guild {
			return g.Name
		}
	}
	return name
}

// noteBody is what a notification says of a message.
func noteBody(m *Model, msg backend.Message) string {
	if msg.System != "" {
		return msg.System
	}
	var lines []string
	for line := range strings.Lines(msg.Content) {
		if line = strings.TrimSpace(plainLine(m, line, msg.MentionName)); line != "" {
			lines = append(lines, line)
		}
	}
	if len(lines) == 0 {
		switch n := len(msg.Attachments); {
		case n == 1:
			return "Sent a file: " + msg.Attachments[0].Name
		case n > 1:
			return "Sent " + strconv.Itoa(n) + " files"
		case len(msg.Stickers) > 0:
			return "Sent a sticker: " + msg.Stickers[0].Name
		}
		return "Sent a message"
	}
	const most = 300
	body := strings.Join(lines, "\n")
	if short := cutTo(body, most); short != body {
		return short + "..."
	}
	return body
}

// withdraw takes a channel's notification back.
func (m *Model) withdraw(channel backend.ID) {
	if _, ok := m.notified[channel]; ok {
		delete(m.notified, channel)
		m.notes.RemoveNotification(noteID(channel))
	}
}

// withdrawRead takes a channel's notification back if the channel has been
// read, here or in another client.
func (m *Model) withdrawRead(channel backend.ID) {
	guild, ok := m.notified[channel]
	if !ok {
		return
	}
	for _, c := range m.session.Channels(guild) {
		if c.ID == channel && !c.Unread {
			m.withdraw(channel)
		}
	}
}

// openNote shows the channel of a notification that was clicked.
func (m *Model) openNote(u ggui.UI, id string) {
	for channel, guild := range m.notified {
		if noteID(channel) != id {
			continue
		}
		m.withdraw(channel)
		u.Set(m.Page, PageChat)
		m.SelectGuild(u, guild)
		m.SelectChannel(u, channel)
		if u.Peek(m.Channel) != channel {
			m.OpenThread(u, channel)
		}
		return
	}
}

// focus notes whether the window has the keyboard focus. What came to the
// shown channel meanwhile is read once it has.
func (m *Model) focus(u ggui.UI, on bool) {
	u.Set(m.Focused, on)
	if on {
		m.markRead(u)
	}
}

// Waiting counts what waits for the user: mentions, direct messages and
// friend requests.
func (m *Model) Waiting() ggui.Source[int] {
	return ggui.Derived(func(r ggui.Read) int {
		n := r.Get(m.HomeUnread)
		for _, g := range r.Get(m.Guilds) {
			n += g.Mentions
		}
		return n
	})
}

// badgeLabel is the count on the app's icon.
func badgeLabel(n int) string {
	switch {
	case n <= 0:
		return ""
	case n > 99:
		return "99+"
	}
	return strconv.Itoa(n)
}

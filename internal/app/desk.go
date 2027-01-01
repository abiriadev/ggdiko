package app

import (
	"maps"
	"time"

	"github.com/ironpark/ggui"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// desk is what is being written in a channel. Each channel has its own, as
// in Discord: what was begun in one waits there while another shows.
type desk struct {
	draft   string
	command backend.Command
	files   []backend.Upload
	sendAt  time.Time
	err     string

	replying      backend.Message
	ping, mayPing bool

	editing      backend.Message
	editDraft    string
	editedGuild  backend.ID
	editedPeople []backend.User
}

// bare reports whether nothing is on the desk.
func (d desk) bare() bool {
	return d.draft == "" && len(d.files) == 0 && d.sendAt.IsZero() && !d.replying.ID.Valid() && !d.editing.ID.Valid()
}

// turnDesk puts what is being written away for the channel from and takes up
// what was for the channel to.
func (m *Model) turnDesk(u ggui.UI, from, to backend.ID) {
	if from.Valid() {
		m.putDesk(from, desk{
			draft: u.Peek(m.Draft), command: m.command, files: u.Peek(m.Pending), sendAt: u.Peek(m.SendAt), err: u.Peek(m.SendErr),
			replying: u.Peek(m.Replying), ping: u.Peek(m.ReplyPing), mayPing: m.mayPing,
			editing: u.Peek(m.Editing), editDraft: u.Peek(m.EditDraft), editedGuild: m.editedGuild, editedPeople: m.editedPeople,
		})
	}
	d := m.desks[to]
	delete(m.desks, to)
	u.Set(m.Draft, d.draft)
	u.Set(m.Pending, d.files)
	u.Set(m.SendAt, d.sendAt)
	u.Set(m.SendErr, d.err)
	m.command = d.command
	m.mayPing = d.mayPing
	u.Set(m.ReplyPing, d.ping)
	u.Set(m.Replying, d.replying)
	m.edited, m.editedGuild, m.editedPeople = d.editing, d.editedGuild, d.editedPeople
	u.Set(m.EditDraft, d.editDraft)
	u.Set(m.Editing, d.editing)
}

// putDesk keeps what is being written in a channel that does not show.
func (m *Model) putDesk(channel backend.ID, d desk) {
	if d.bare() {
		delete(m.desks, channel)
		return
	}
	m.desks[channel] = d
}

// forgetOnDesks takes a message that is gone off the desks of the channels
// that do not show.
func (m *Model) forgetOnDesks(channel, message backend.ID) {
	d, ok := m.desks[channel]
	if !ok {
		return
	}
	if d.replying.ID == message {
		d.replying = backend.Message{}
	}
	if d.editing.ID == message {
		d.editing, d.editDraft = backend.Message{}, ""
	}
	m.putDesk(channel, d)
}

// LeftOff is where an account was and what it had not sent yet, for the next
// time the program opens.
type LeftOff struct {
	// Guild is the server shown, 0 the direct messages, and Friends whether
	// that was the friends.
	Guild   uint64 `json:"guild,omitempty"`
	Friends bool   `json:"friends,omitempty"`
	// Channels are the ones shown last by their servers, and Drafts what is
	// written in channels, with Discord's tokens in it.
	Channels map[uint64]uint64 `json:"channels,omitempty"`
	Drafts   map[uint64]string `json:"drafts,omitempty"`
}

func (l LeftOff) equal(o LeftOff) bool {
	return l.Guild == o.Guild && l.Friends == o.Friends && maps.Equal(l.Channels, o.Channels) && maps.Equal(l.Drafts, o.Drafts)
}

// keepPlace notes where the account is and what it has written.
func (m *Model) keepPlace(u ggui.UI) {
	if m.session == nil || !m.placed {
		return
	}
	now := LeftOff{
		Guild: uint64(u.Peek(m.Guild)), Friends: u.Peek(m.Page) == PageFriends,
		Channels: map[uint64]uint64{}, Drafts: map[uint64]string{},
	}
	for guild, channel := range m.lastChannel {
		now.Channels[uint64(guild)] = uint64(channel)
	}
	for channel, d := range m.desks {
		if !isBlank(d.draft) {
			now.Drafts[uint64(channel)] = expandMentions(d.draft, m.accepted)
		}
	}
	if draft := u.Peek(m.Draft); !isBlank(draft) && u.Peek(m.Channel).Valid() {
		now.Drafts[uint64(u.Peek(m.Channel))] = expandMentions(draft, m.accepted)
	}
	all, key := u.Peek(m.Left), uint64(m.self)
	if was, ok := all[key]; ok && was.equal(now) {
		return
	}
	all = maps.Clone(all)
	if all == nil {
		all = map[uint64]LeftOff{}
	}
	all[key] = now
	u.Set(m.Left, all)
}

// takePlace takes up where the account was the last time, and returns the
// server to show.
func (m *Model) takePlace(u ggui.UI, guilds []backend.Guild) backend.ID {
	left, ok := u.Peek(m.Left)[uint64(m.self)]
	for guild, channel := range left.Channels {
		m.lastChannel[backend.ID(guild)] = backend.ID(channel)
	}
	for channel, draft := range left.Drafts {
		m.desks[backend.ID(channel)] = desk{draft: draft}
	}
	for _, g := range guilds {
		if ok && uint64(g.ID) == left.Guild {
			return g.ID
		}
	}
	switch {
	case ok && left.Guild == 0 && !left.Friends:
		return backend.Home
	case ok || m.fromFriends || len(guilds) == 0:
		u.Set(m.Page, PageFriends)
		return backend.Home
	}
	return guilds[0].ID
}

// keepDraft notes what is written once the typing rests.
func (m *Model) keepDraft() {
	m.draftTurn++
	turn := m.draftTurn
	time.AfterFunc(time.Second, func() {
		m.port.Post(func(u ggui.UI) {
			if turn == m.draftTurn {
				m.keepPlace(u)
			}
		})
	})
}

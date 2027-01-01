package live

import (
	"encoding/json"
	"log/slog"
	"slices"

	"github.com/diamondburned/arikawa/v3/discord"
	"github.com/diamondburned/ningen/v3"
)

// unseen is what came to a channel and was not read: how much of it asks
// for the account, and the last of it. The library counts only mentions by
// name, and nothing at all where the account never read.
type unseen struct {
	count int
	last  discord.MessageID
}

// noteUnseen takes what waits as the session begins.
func (s *Session) noteUnseen(ready []byte) {
	type state struct {
		ID       discord.ChannelID `json:"id"`
		Type     int               `json:"read_state_type"`
		Mentions int               `json:"mention_count"`
	}
	var in struct {
		Read     json.RawMessage `json:"read_state"`
		Channels []struct {
			ID   discord.ChannelID `json:"id"`
			Last discord.MessageID `json:"last_message_id"`
		} `json:"private_channels"`
	}
	if err := json.Unmarshal(ready, &in); err != nil {
		slog.Warn("unread messages at sign-in", "err", err)
		return
	}
	var versioned struct {
		Entries []state `json:"entries"`
	}
	if json.Unmarshal(in.Read, &versioned) != nil {
		_ = json.Unmarshal(in.Read, &versioned.Entries) // which older sessions have
	}
	all := map[discord.ChannelID]unseen{}
	for _, e := range versioned.Entries {
		if e.Type == 0 && e.Mentions > 0 {
			all[e.ID] = unseen{count: e.Mentions}
		}
	}
	for _, c := range in.Channels {
		if u, ok := all[c.ID]; ok && c.Last.IsValid() {
			u.last = c.Last
			all[c.ID] = u
		}
	}
	s.mu.Lock()
	s.unseen = all
	s.mu.Unlock()
}

// tellUnseen counts a message that came.
func (s *Session) tellUnseen(msg discord.Message) {
	me := discord.UserID(s.Me().ID)
	if msg.Author.ID == me {
		return
	}
	named := slices.ContainsFunc(msg.Mentions, func(u discord.GuildUser) bool { return u.ID == me })
	if msg.GuildID.IsValid() && !named {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.unseen == nil {
		s.unseen = map[discord.ChannelID]unseen{}
	}
	u := s.unseen[msg.ChannelID]
	if s.readPast(msg.ChannelID, u) {
		u.count = 0
	}
	s.unseen[msg.ChannelID] = unseen{u.count + 1, msg.ID}
}

// readPast is whether a channel was read up to what was unseen.
func (s *Session) readPast(id discord.ChannelID, u unseen) bool {
	rs := s.state.ReadState.ReadState(id)
	return rs != nil && rs.LastMessageID >= u.last && (u.last.IsValid() || rs.MentionCount == 0)
}

// unseenIn is how much of a channel asks for the account since it was
// read.
func (s *Session) unseenIn(id discord.ChannelID) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	u, ok := s.unseen[id]
	if !ok || s.readPast(id, u) {
		return 0
	}
	return u.count
}

// unread is whether a direct message holds unread messages, and how many.
// A muted one is unread only for those that name the account.
func (s *Session) unread(c discord.Channel) (unread bool, count int) {
	state := s.state.ChannelIsUnread(c.ID, ningen.UnreadOpts{})
	if state == ningen.ChannelRead && s.state.ChannelIsMuted(c.ID, ningen.UnreadOpts{}) {
		return false, 0
	}
	if n := s.unseenIn(c.ID); n > 0 {
		return true, n
	}
	// Marked as unread, its messages were not counted.
	if state != ningen.ChannelRead {
		return true, 1
	}
	return false, 0
}

package live

import (
	"github.com/diamondburned/arikawa/v3/discord"
	"github.com/diamondburned/arikawa/v3/gateway"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// threadSaid is how much was said in a thread, and the last of it if that
// is known.
type threadSaid struct {
	count int
	last  *discord.Message
}

// noteSaid keeps what the events tell of what is said in threads: Discord
// gives no other way to ask for the last message of several.
func (s *Session) noteSaid(ev any) {
	thread := func(id discord.ChannelID, change func(*threadSaid)) {
		if !s.isThread(backend.ID(id)) {
			return
		}
		count := 0
		if ch, err := s.state.Cabinet.Channel(id); err == nil {
			count = ch.MessageCount
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		now, known := s.said[id]
		if !known {
			now.count = count
		}
		change(&now)
		if s.said == nil {
			s.said = map[discord.ChannelID]threadSaid{}
		}
		s.said[id] = now
	}
	told := func(ch discord.Channel) {
		thread(ch.ID, func(t *threadSaid) {
			t.count = ch.MessageCount
			if t.last != nil && ch.LastMessageID.IsValid() && t.last.ID != ch.LastMessageID {
				t.last = nil
			}
		})
	}
	said := func(msg discord.Message, more int) {
		if msg.Type == discord.ThreadStarterMessage || discord.Snowflake(msg.ID) == discord.Snowflake(msg.ChannelID) {
			return
		}
		thread(msg.ChannelID, func(t *threadSaid) { t.last, t.count = &msg, t.count+more })
	}
	gone := func(channel discord.ChannelID, ids ...discord.MessageID) {
		thread(channel, func(t *threadSaid) {
			for _, id := range ids {
				if discord.Snowflake(id) != discord.Snowflake(channel) {
					t.count = max(0, t.count-1)
				}
				if t.last != nil && t.last.ID == id {
					t.last = nil
				}
			}
		})
	}
	switch ev := ev.(type) {
	case *gateway.ReadyEvent:
		s.mu.Lock()
		s.said = nil
		s.mu.Unlock()
	case *gateway.ThreadListSyncEvent:
		for _, ch := range ev.Threads {
			told(ch)
		}
		for _, msg := range ev.MostRecentMessages {
			said(msg, 0)
		}
	case *gateway.ThreadCreateEvent:
		told(ev.Channel)
	case *gateway.ThreadUpdateEvent:
		told(ev.Channel)
	case *gateway.MessageCreateEvent:
		// The state has it in the thread's count only once Discord says so.
		said(ev.Message, 1)
	case *gateway.MessageUpdateEvent:
		if full, err := s.state.Cabinet.Message(ev.ChannelID, ev.ID); err == nil {
			thread(ev.ChannelID, func(t *threadSaid) {
				if t.last != nil && t.last.ID == ev.ID {
					t.last = full
				}
			})
		}
	case *gateway.MessageDeleteEvent:
		gone(ev.ChannelID, ev.ID)
	case *gateway.MessageDeleteBulkEvent:
		gone(ev.ChannelID, ev.IDs...)
	}
}

func (s *Session) ThreadNews(thread backend.ID) (backend.ThreadNews, bool) {
	ch, err := s.state.Cabinet.Channel(discord.ChannelID(thread))
	if err != nil {
		return backend.ThreadNews{}, false
	}
	s.mu.Lock()
	said, known := s.said[ch.ID]
	s.mu.Unlock()
	out := backend.ThreadNews{Count: ch.MessageCount, Time: thread.Time()}
	if known {
		out.Count = said.count
	}
	if ch.ThreadMetadata != nil {
		out.Archived = ch.ThreadMetadata.Archived
	}
	if ch.LastMessageID.IsValid() {
		out.Time = ch.LastMessageID.Time()
	}
	if said.last != nil {
		out.Last = s.message(*said.last)
		out.Time = said.last.ID.Time()
	}
	return out, true
}

package live

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	"github.com/diamondburned/arikawa/v3/api"
	"github.com/diamondburned/arikawa/v3/discord"
	"github.com/diamondburned/arikawa/v3/gateway"
	"github.com/diamondburned/arikawa/v3/utils/ws"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// What the flags of an account in a thread say it is told of.
const (
	threadAll      discord.ThreadMemberFlags = 1 << 1
	threadMentions discord.ThreadMemberFlags = 1 << 2
	threadNothing  discord.ThreadMemberFlags = 1 << 3
)

// threadSetting is what the account chose for a thread it is in. arikawa
// knows the flags alone.
type threadSetting struct {
	Flags  discord.ThreadMemberFlags `json:"flags"`
	Muted  bool                      `json:"muted"`
	Until  *gateway.UserMuteConfig   `json:"mute_config"`
	Joined time.Time                 `json:"join_timestamp"`
}

func (t threadSetting) notify() backend.Notify {
	switch {
	case t.Flags&threadNothing != 0:
		return backend.NotifyNothing
	case t.Flags&threadMentions != 0:
		return backend.NotifyMentions
	case t.Flags&threadAll != 0:
		return backend.NotifyAll
	}
	return backend.NotifyDefault
}

// muted is whether the thread is muted now, and until when unless that is
// for good.
func (t threadSetting) muted() (bool, time.Time) {
	until := mutedUntil(t.Until)
	return t.Muted && (until.IsZero() || until.After(time.Now())), until
}

// mutedUntil is when something muted no longer is, or zero for never.
func mutedUntil(c *gateway.UserMuteConfig) time.Time {
	if c == nil || c.SelectedTimeWindow == -1 || !c.EndTime.IsValid() {
		return time.Time{}
	}
	return c.EndTime.Time()
}

// threadMemberEvent is arikawa's event with what it leaves out.
type threadMemberEvent struct {
	gateway.ThreadMemberUpdateEvent
	threadSetting
}

func (e *threadMemberEvent) UnmarshalJSON(b []byte) error {
	if err := json.Unmarshal(b, &e.ThreadMemberUpdateEvent); err != nil {
		return err
	}
	return json.Unmarshal(b, &e.threadSetting)
}

func init() {
	gateway.OpUnmarshalers.Add(func() ws.Event { return new(threadMemberEvent) })
}

// noteThreads reads the settings of the threads the account is in as it
// signs in.
func (s *Session) noteThreads(ready []byte) {
	var in struct {
		Guilds []struct {
			Threads []struct {
				ID     discord.ChannelID `json:"id"`
				Member *threadSetting    `json:"member"`
			} `json:"threads"`
		} `json:"guilds"`
	}
	if err := json.Unmarshal(ready, &in); err != nil {
		slog.Warn("threads at sign-in", "err", err)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.threadSet = map[discord.ChannelID]threadSetting{}
	for _, g := range in.Guilds {
		for _, t := range g.Threads {
			if t.Member != nil {
				s.threadSet[t.ID] = *t.Member
			}
		}
	}
}

func (s *Session) noteThreadMember(ev *threadMemberEvent) {
	s.mu.Lock()
	if s.threadSet == nil {
		s.threadSet = map[discord.ChannelID]threadSetting{}
	}
	s.threadSet[ev.ID] = ev.threadSetting
	s.mu.Unlock()
	// ningen learns from arikawa's own event which threads the account is
	// in. This runs in one of its handlers, so it is told once that is over;
	// the event comes back here and says that the list changed.
	plain := ev.ThreadMemberUpdateEvent
	go s.state.State.Handler.Call(&plain)
}

func (s *Session) threadSettingOf(id discord.ChannelID) threadSetting {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.threadSet[id]
}

func (s *Session) isThread(id backend.ID) bool {
	c, err := s.state.Cabinet.Channel(discord.ChannelID(id))
	return err == nil && kindOf(c.Type) == backend.KindThread
}

// setThread changes what the account chose for a thread. Only one who is
// in it has a choice, so it joins first.
func (s *Session) setThread(ctx context.Context, id backend.ID, setting map[string]any) error {
	if !s.state.ThreadState.ThreadIsJoined(discord.ChannelID(id)) {
		if err := s.JoinThread(ctx, id, true); err != nil {
			return err
		}
	}
	return s.ask(ctx, nil, "PATCH", api.EndpointChannels+id.String()+"/thread-members/@me/settings", setting)
}

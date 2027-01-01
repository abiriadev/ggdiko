package live

import (
	"context"
	"time"

	"github.com/diamondburned/arikawa/v3/api"
	"github.com/diamondburned/arikawa/v3/discord"
	"github.com/diamondburned/arikawa/v3/gateway"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// pinTimes are when the latest pins of channels were pinned, and up to
// which the account has seen them, where that is later than Discord said
// as the session began. The session's mu is over it.
type pinTimes struct {
	last, seen map[discord.ChannelID]time.Time
}

// notePin keeps that a channel has a new pin, or one less.
func (s *Session) notePin(ev *gateway.ChannelPinsUpdateEvent) {
	s.mu.Lock()
	if s.pins.last == nil {
		s.pins.last = map[discord.ChannelID]time.Time{}
	}
	s.pins.last[ev.ChannelID] = ev.LastPin.Time()
	s.mu.Unlock()
	s.emit(backend.GuildsChanged{})
}

// newPins is whether a channel has pins the account has not looked at.
func (s *Session) newPins(c discord.Channel) bool { return s.unseenPins(c.ID, c.LastPinTime.Time()) }

func (s *Session) unseenPins(channel discord.ChannelID, last time.Time) bool {
	s.mu.Lock()
	now, told := s.pins.last[channel]
	seen := s.pins.seen[channel]
	s.mu.Unlock()
	if told {
		last = now
	}
	if rs := s.state.ReadState.ReadState(channel); rs != nil && rs.LastPinTimestamp.Time().After(seen) {
		seen = rs.LastPinTimestamp.Time()
	}
	return last.After(seen)
}

// seePins tells Discord that the account has looked at the pins of a
// channel, where some are new.
func (s *Session) seePins(ctx context.Context, channel discord.ChannelID) {
	c, err := s.state.Cabinet.Channel(channel)
	if err != nil || !s.newPins(*c) {
		return
	}
	s.mu.Lock()
	if s.pins.seen == nil {
		s.pins.seen = map[discord.ChannelID]time.Time{}
	}
	last, told := s.pins.last[channel]
	if !told {
		last = c.LastPinTime.Time()
	}
	s.pins.seen[channel] = last
	s.mu.Unlock()
	s.emit(backend.GuildsChanged{})
	_ = s.state.Client.WithContext(ctx).FastRequest("POST", api.EndpointChannels+channel.String()+"/pins/ack")
}

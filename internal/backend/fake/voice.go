package fake

import (
	"context"
	"errors"
	"slices"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// voices is what the session knows of voice channels and calls. The
// session's mutex guards it.
type voices struct {
	talkers map[backend.ID][]backend.Talker // by channel
	rings   []backend.ID
	call    backend.Call
	// JoinErr, when set, is what JoinCall returns.
	joinErr error
}

// SetTalkers puts accounts into a voice channel, or the call of a direct
// message, in place of those there.
func (s *Session) SetTalkers(channel backend.ID, talkers ...backend.Talker) {
	s.mu.Lock()
	if s.voices.talkers == nil {
		s.voices.talkers = map[backend.ID][]backend.Talker{}
	}
	s.voices.talkers[channel] = talkers
	guild := s.guildOfLocked(channel)
	s.mu.Unlock()
	s.emit(backend.VoiceChanged{GuildID: guild})
}

// Speak has an account in a voice channel begin or end to speak.
func (s *Session) Speak(channel, user backend.ID, on bool) {
	s.mu.Lock()
	for i, t := range s.voices.talkers[channel] {
		if t.User.ID == user {
			s.voices.talkers[channel][i].Speaking = on
		}
	}
	guild := s.guildOfLocked(channel)
	s.mu.Unlock()
	s.emit(backend.VoiceChanged{GuildID: guild})
}

// Ring has the call of a direct message ask for the account, or stop.
func (s *Session) Ring(channel backend.ID, on bool) {
	s.mu.Lock()
	s.voices.rings = slices.DeleteFunc(s.voices.rings, func(c backend.ID) bool { return c == channel })
	if on {
		s.voices.rings = append(s.voices.rings, channel)
	}
	s.mu.Unlock()
	s.emit(backend.CallChanged{})
}

// EndCall ends the call the account is in, as Discord does by itself.
func (s *Session) EndCall(err error) {
	s.hangUp()
	s.emit(backend.CallChanged{Err: err})
}

// SetJoinErr has JoinCall fail with err.
func (s *Session) SetJoinErr(err error) {
	s.mu.Lock()
	s.voices.joinErr = err
	s.mu.Unlock()
}

func (s *Session) guildOfLocked(channel backend.ID) backend.ID {
	for guild, list := range s.channels {
		for _, c := range list {
			if c.ID == channel {
				return guild
			}
		}
	}
	return backend.Home
}

func (s *Session) Talkers(channel backend.ID) []backend.Talker {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.voices.talkers[channel])
}

func (s *Session) Call() backend.Call {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.voices.call
}

func (s *Session) Rings() []backend.Ring {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]backend.Ring, 0, len(s.voices.rings))
	for _, channel := range s.voices.rings {
		ring := backend.Ring{Channel: channel}
		for _, t := range s.voices.talkers[channel] {
			ring.From = append(ring.From, t.User)
		}
		out = append(out, ring)
	}
	return out
}

// hangUp takes the account out of the call it is in, and reports the
// guild of that call.
func (s *Session) hangUp() backend.ID {
	s.mu.Lock()
	defer s.mu.Unlock()
	was := s.voices.call
	s.voices.call = backend.Call{Muted: was.Muted, Deafened: was.Deafened}
	if was.State == backend.CallNone {
		return backend.Home
	}
	s.voices.talkers[was.Channel] = slices.DeleteFunc(s.voices.talkers[was.Channel], func(t backend.Talker) bool { return t.User.ID == s.me.ID })
	return was.Guild
}

func (s *Session) JoinCall(ctx context.Context, channel backend.ID) error {
	if err := s.wait(ctx); err != nil {
		return err
	}
	s.mu.Lock()
	err := s.voices.joinErr
	s.mu.Unlock()
	if err != nil {
		s.emit(backend.CallChanged{Err: err})
		return err
	}
	left := s.hangUp()
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return errors.New("fake: session closed")
	}
	guild := s.guildOfLocked(channel)
	was := s.voices.call
	s.voices.call = backend.Call{
		State: backend.CallOn, Guild: guild, Channel: channel, Muted: was.Muted, Deafened: was.Deafened, Encrypted: true,
	}
	if s.voices.talkers == nil {
		s.voices.talkers = map[backend.ID][]backend.Talker{}
	}
	s.voices.talkers[channel] = append(s.voices.talkers[channel], backend.Talker{User: s.me, Muted: was.Muted, Deafened: was.Deafened})
	s.voices.rings = slices.DeleteFunc(s.voices.rings, func(c backend.ID) bool { return c == channel })
	s.mu.Unlock()
	s.emit(backend.CallChanged{})
	s.emit(backend.VoiceChanged{GuildID: left})
	s.emit(backend.VoiceChanged{GuildID: guild})
	return nil
}

func (s *Session) LeaveCall(context.Context) error {
	guild := s.hangUp()
	s.emit(backend.CallChanged{})
	s.emit(backend.VoiceChanged{GuildID: guild})
	return nil
}

func (s *Session) DeclineCall(_ context.Context, channel backend.ID) error {
	s.Ring(channel, false)
	return nil
}

func (s *Session) SetCallMuted(_ context.Context, muted bool) error {
	s.setCall(func(c *backend.Call) {
		c.Muted = muted
		if !muted {
			c.Deafened = false
		}
	})
	return nil
}

func (s *Session) SetCallDeafened(_ context.Context, deafened bool) error {
	s.setCall(func(c *backend.Call) { c.Deafened, c.Muted = deafened, c.Muted || deafened })
	return nil
}

func (s *Session) setCall(change func(*backend.Call)) {
	s.mu.Lock()
	change(&s.voices.call)
	call := s.voices.call
	for i, t := range s.voices.talkers[call.Channel] {
		if t.User.ID == s.me.ID {
			s.voices.talkers[call.Channel][i].Muted, s.voices.talkers[call.Channel][i].Deafened = call.Muted, call.Deafened
		}
	}
	s.mu.Unlock()
	s.emit(backend.CallChanged{})
	s.emit(backend.VoiceChanged{GuildID: call.Guild})
}

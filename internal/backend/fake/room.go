package fake

import (
	"context"
	"errors"
	"slices"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// heardAs names a sound of the others': the voice of an account, or the
// sound of the screens it shares.
type heardAs struct {
	user   backend.ID
	screen bool
}

// SetRoom says what is known of a voice channel. Without it the account
// may do everything there.
func (s *Session) SetRoom(channel backend.ID, r backend.VoiceRoom) {
	s.mu.Lock()
	if s.voices.rooms == nil {
		s.voices.rooms = map[backend.ID]backend.VoiceRoom{}
	}
	s.voices.rooms[channel] = r
	guild := s.guildOfLocked(channel)
	s.mu.Unlock()
	s.emit(backend.VoiceChanged{GuildID: guild})
}

func (s *Session) Room(channel backend.ID) backend.VoiceRoom {
	s.mu.Lock()
	defer s.mu.Unlock()
	if r, ok := s.voices.rooms[channel]; ok {
		return r
	}
	return backend.VoiceRoom{May: backend.MayAll}
}

func (s *Session) SetRoomStatus(ctx context.Context, channel backend.ID, status string) error {
	if err := s.wait(ctx); err != nil {
		return err
	}
	r := s.Room(channel)
	r.Status = status
	s.SetRoom(channel, r)
	return nil
}

// changeTalker changes an account wherever it is in a voice channel.
func (s *Session) changeTalker(ctx context.Context, guild, user backend.ID, change func(*backend.Talker)) error {
	if err := s.wait(ctx); err != nil {
		return err
	}
	found := false
	s.mu.Lock()
	for channel, in := range s.voices.talkers {
		if s.guildOfLocked(channel) != guild {
			continue
		}
		for i := range in {
			if in[i].User.ID == user {
				change(&in[i])
				found = true
			}
		}
	}
	s.mu.Unlock()
	if !found {
		return errors.New("fake: the account is in no voice channel")
	}
	s.emit(backend.VoiceChanged{GuildID: guild})
	return nil
}

func (s *Session) SetServerMuted(ctx context.Context, guild, user backend.ID, muted bool) error {
	return s.changeTalker(ctx, guild, user, func(t *backend.Talker) { t.Muted, t.ServerMuted = muted, muted })
}

func (s *Session) SetServerDeafened(ctx context.Context, guild, user backend.ID, deafened bool) error {
	return s.changeTalker(ctx, guild, user, func(t *backend.Talker) { t.Deafened, t.ServerDeafened = deafened, deafened })
}

func (s *Session) MoveTalker(ctx context.Context, guild, user, channel backend.ID) error {
	var who backend.Talker
	if err := s.changeTalker(ctx, guild, user, func(t *backend.Talker) { who = *t }); err != nil {
		return err
	}
	s.mu.Lock()
	for c, in := range s.voices.talkers {
		if s.guildOfLocked(c) == guild {
			s.voices.talkers[c] = slices.DeleteFunc(in, func(t backend.Talker) bool { return t.User.ID == user })
		}
	}
	if channel.Valid() {
		s.voices.talkers[channel] = append(s.voices.talkers[channel], who)
	}
	s.mu.Unlock()
	s.emit(backend.VoiceChanged{GuildID: guild})
	return nil
}

func (s *Session) SetTalkerSound(user backend.ID, screen bool, how backend.TalkerSound) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.voices.heard == nil {
		s.voices.heard = map[heardAs]backend.TalkerSound{}
	}
	s.voices.heard[heardAs{user, screen}] = how
}

// TalkerSound is how an account was last set to be heard.
func (s *Session) TalkerSound(user backend.ID, screen bool) backend.TalkerSound {
	s.mu.Lock()
	defer s.mu.Unlock()
	if how, ok := s.voices.heard[heardAs{user, screen}]; ok {
		return how
	}
	return backend.TalkerSound{Volume: 1}
}

// SetViewers says who watches the screen an account shares.
func (s *Session) SetViewers(user backend.ID, viewers ...backend.User) {
	s.mu.Lock()
	if s.voices.viewers == nil {
		s.voices.viewers = map[backend.ID][]backend.User{}
	}
	s.voices.viewers[user] = viewers
	s.mu.Unlock()
	s.emit(backend.CallChanged{})
}

func (s *Session) ScreenInfo(user backend.ID) backend.ScreenInfo {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.voices.screens[user] == nil {
		return backend.ScreenInfo{}
	}
	return backend.ScreenInfo{Viewers: slices.Clone(s.voices.viewers[user]), Width: 1280, Height: 720, Rate: 30}
}

func (s *Session) ScreenPreview(context.Context, backend.ID) (string, error) {
	return "demo:forest", nil
}

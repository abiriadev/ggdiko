package fake

import (
	"context"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// SetFolder puts guilds in a folder.
func (s *Session) SetFolder(f backend.Folder, guilds ...backend.ID) {
	s.mu.Lock()
	for i := range s.guilds {
		for _, id := range guilds {
			if s.guilds[i].ID == id {
				s.guilds[i].Folder = f
			}
		}
	}
	s.mu.Unlock()
	s.emit(backend.GuildsChanged{})
}

func (s *Session) SetMuted(ctx context.Context, guild, channel backend.ID, m backend.Mute) error {
	if err := s.wait(ctx); err != nil {
		return err
	}
	s.mu.Lock()
	if err := s.SendErr; err != nil {
		s.mu.Unlock()
		return err
	}
	for i := range s.guilds {
		if s.guilds[i].ID == guild && !channel.Valid() {
			s.guilds[i].Muted = m.On
		}
	}
	chs := s.channels[guild]
	for i := range chs {
		if chs[i].ID == channel {
			chs[i].Muted = m.On
		}
	}
	s.mu.Unlock()
	s.emit(backend.GuildsChanged{})
	return nil
}

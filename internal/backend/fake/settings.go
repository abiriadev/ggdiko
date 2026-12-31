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

func (s *Session) SetNotify(ctx context.Context, guild, channel backend.ID, n backend.Notify) error {
	if err := s.wait(ctx); err != nil {
		return err
	}
	s.mu.Lock()
	if err := s.SendErr; err != nil {
		s.mu.Unlock()
		return err
	}
	for i := range s.guilds {
		if s.guilds[i].ID == guild && !channel.Valid() && n != backend.NotifyDefault {
			s.guilds[i].Notify = n
		}
	}
	chs := s.channels[guild]
	for i := range chs {
		if chs[i].ID == channel {
			chs[i].Notify = n
		}
	}
	s.mu.Unlock()
	s.emit(backend.GuildsChanged{})
	return nil
}

func (s *Session) MarkUnread(ctx context.Context, channel, message backend.ID) error {
	if err := s.wait(ctx); err != nil {
		return err
	}
	s.mu.Lock()
	if err := s.SendErr; err != nil {
		s.mu.Unlock()
		return err
	}
	var before backend.ID
	for _, m := range s.messages[channel] {
		if m.ID < message {
			before = max(before, m.ID)
		}
	}
	s.read[channel] = before
	s.mu.Unlock()
	s.emit(backend.ReadChanged{ChannelID: channel})
	return nil
}

func (s *Session) Self() backend.Self {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.self
}

func (s *Session) SetStatus(ctx context.Context, status backend.Status) error {
	return s.setSelf(ctx, func(self *backend.Self) { self.Status = status })
}

func (s *Session) SetCustomStatus(ctx context.Context, text string) error {
	return s.setSelf(ctx, func(self *backend.Self) { self.Custom = text })
}

func (s *Session) setSelf(ctx context.Context, change func(*backend.Self)) error {
	if err := s.wait(ctx); err != nil {
		return err
	}
	s.mu.Lock()
	err := s.SendErr
	if err == nil {
		change(&s.self)
	}
	s.mu.Unlock()
	if err == nil {
		s.emit(backend.SelfChanged{})
	}
	return err
}

func (s *Session) Options() backend.Options {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.options.Known {
		// The demo shows the IDs of things, as one who writes a client would.
		o := backend.DefaultOptions()
		o.Developer = true
		return o
	}
	return s.options
}

func (s *Session) SetOptions(ctx context.Context, o backend.Options) error {
	if err := s.wait(ctx); err != nil {
		return err
	}
	o.Known = true
	s.mu.Lock()
	s.options = o
	s.mu.Unlock()
	s.emit(backend.OptionsChanged{})
	return nil
}

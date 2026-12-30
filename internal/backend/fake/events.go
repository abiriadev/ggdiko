package fake

import (
	"context"
	"slices"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// SetEvents gives a guild its events.
func (s *Session) SetEvents(guild backend.ID, list ...backend.GuildEvent) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.server(guild).events = list
}

func (s *Session) Events(ctx context.Context, guild backend.ID) ([]backend.GuildEvent, error) {
	if err := s.wait(ctx); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	out := slices.Clone(s.server(guild).events)
	slices.SortFunc(out, func(a, b backend.GuildEvent) int { return a.Start.Compare(b.Start) })
	return out, s.SendErr
}

func (s *Session) SetInterested(ctx context.Context, guild, event backend.ID, on bool) error {
	return s.manage(ctx, func() error {
		for i, e := range s.server(guild).events {
			if e.ID == event && e.Going != on {
				e.Going = on
				e.Interested += map[bool]int{true: 1, false: -1}[on]
				s.server(guild).events[i] = e
			}
		}
		return nil
	})
}

func (s *Session) CreateEvent(ctx context.Context, guild backend.ID, e backend.GuildEvent) error {
	return s.manage(ctx, func() error {
		e.ID, e.By = s.id(), s.me
		s.server(guild).events = append(s.server(guild).events, e)
		return nil
	})
}

func (s *Session) CancelEvent(ctx context.Context, guild, event backend.ID) error {
	return s.manage(ctx, func() error {
		sv := s.server(guild)
		sv.events = slices.DeleteFunc(sv.events, func(e backend.GuildEvent) bool { return e.ID == event })
		return nil
	})
}

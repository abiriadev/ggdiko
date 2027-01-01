package fake

import (
	"context"
	"slices"
	"time"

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

func (s *Session) CreateEvent(ctx context.Context, guild backend.ID, e backend.GuildEvent) (backend.ID, error) {
	var id backend.ID
	err := s.manage(ctx, func() error {
		id = s.id()
		e.ID, e.By, e.Cover = id, s.me, nil
		e.Going, e.Interested = true, 1
		s.server(guild).events = append(s.server(guild).events, e)
		return nil
	})
	return id, err
}

// event changes an event of a guild.
func (s *Session) event(ctx context.Context, guild, event backend.ID, change func(*backend.GuildEvent)) error {
	return s.manage(ctx, func() error {
		for i := range s.server(guild).events {
			if s.server(guild).events[i].ID == event {
				change(&s.server(guild).events[i])
			}
		}
		return nil
	})
}

func (s *Session) EditEvent(ctx context.Context, guild backend.ID, e backend.GuildEvent) error {
	return s.event(ctx, guild, e.ID, func(was *backend.GuildEvent) {
		was.Name, was.Description, was.Start, was.End = e.Name, e.Description, e.Start, e.End
		was.Channel, was.Where, was.Repeat = e.Channel, e.Where, e.Repeat
	})
}

func (s *Session) StartEvent(ctx context.Context, guild, event backend.ID) error {
	return s.event(ctx, guild, event, func(e *backend.GuildEvent) { e.Live = true })
}

func (s *Session) EndEvent(ctx context.Context, guild, event backend.ID) error {
	return s.CancelEvent(ctx, guild, event)
}

func (s *Session) EventPeople(ctx context.Context, guild, event backend.ID) ([]backend.User, error) {
	if err := s.wait(ctx); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []backend.User
	for _, e := range s.server(guild).events {
		if e.ID == event {
			if e.Going {
				out = append(out, s.me)
			}
			for _, u := range []backend.User{DemoFriend, {ID: 104, Name: "Rowan", Username: "rowan.w"}, {ID: 105, Name: "Hazel", Username: "hazel_b", AvatarURL: "demo:forest"}} {
				if len(out) < e.Interested {
					out = append(out, u)
				}
			}
		}
	}
	return out, s.SendErr
}

func (s *Session) CancelEvent(ctx context.Context, guild, event backend.ID) error {
	return s.manage(ctx, func() error {
		sv := s.server(guild)
		sv.events = slices.DeleteFunc(sv.events, func(e backend.GuildEvent) bool { return e.ID == event })
		return nil
	})
}

func (s *Session) SkipEvent(ctx context.Context, guild, event backend.ID, at time.Time) error {
	return s.event(ctx, guild, event, func(e *backend.GuildEvent) {
		if next := e.Coming(1); at.Equal(e.Start) && len(next) > 0 {
			e.Start = next[0]
			return
		}
		e.Skipped = append(e.Skipped, at)
	})
}

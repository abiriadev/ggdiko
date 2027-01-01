package fake

import (
	"context"
	"slices"
	"time"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// AskToMessage has an account ask to write to this one.
func (s *Session) AskToMessage(c backend.Channel, msgs ...backend.Message) {
	s.mu.Lock()
	c.GuildID = backend.Home
	s.requests = append(s.requests, c)
	s.messages[c.ID] = append(s.messages[c.ID], msgs...)
	s.mu.Unlock()
	s.emit(backend.GuildsChanged{})
}

func (s *Session) Requests() []backend.Channel {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.requests)
}

func (s *Session) RequestPreviews(ctx context.Context, channels []backend.ID) (map[backend.ID]backend.Message, error) {
	if err := s.wait(ctx); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[backend.ID]backend.Message{}
	for _, id := range channels {
		if msgs := s.messages[id]; len(msgs) > 0 {
			out[id] = msgs[len(msgs)-1]
		}
	}
	return out, nil
}

func (s *Session) AnswerRequest(ctx context.Context, channel backend.ID, accept bool) error {
	if err := s.wait(ctx); err != nil {
		return err
	}
	s.mu.Lock()
	if err := s.SendErr; err != nil {
		s.mu.Unlock()
		return err
	}
	if i := slices.IndexFunc(s.requests, func(c backend.Channel) bool { return c.ID == channel }); i >= 0 {
		c := s.requests[i]
		s.requests = slices.Delete(slices.Clone(s.requests), i, i+1)
		if accept {
			c.Spam = false
			s.channels[backend.Home] = append(s.channels[backend.Home], c)
		}
	}
	s.mu.Unlock()
	s.emit(backend.GuildsChanged{})
	return nil
}

func (s *Session) LastActivity(channel backend.ID) time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	if msgs := s.messages[channel]; len(msgs) > 0 {
		return msgs[len(msgs)-1].Time
	}
	return time.Time{}
}

func (s *Session) LeaveGroups(ctx context.Context, groups []backend.ID) error {
	if err := s.wait(ctx); err != nil {
		return err
	}
	s.mu.Lock()
	if err := s.SendErr; err != nil {
		s.mu.Unlock()
		return err
	}
	s.channels[backend.Home] = slices.DeleteFunc(slices.Clone(s.channels[backend.Home]), func(c backend.Channel) bool { return slices.Contains(groups, c.ID) })
	s.mu.Unlock()
	s.emit(backend.GuildsChanged{})
	return nil
}

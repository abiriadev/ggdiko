package fake

import (
	"context"
	"fmt"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// Invite is an invite the session made.
type Invite struct {
	Channel backend.ID
	Options backend.InviteOptions
	Link    string
}

// Invites are the invites made so far, the first one first.
func (s *Session) Invites() []Invite {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Invite(nil), s.invites...)
}

func (s *Session) CreateInvite(ctx context.Context, channel backend.ID, o backend.InviteOptions) (string, error) {
	if err := s.wait(ctx); err != nil {
		return "", err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.SendErr != nil {
		return "", s.SendErr
	}
	link := fmt.Sprintf("https://discord.gg/not-a-real-invite-%d", len(s.invites)+1)
	s.invites = append(s.invites, Invite{channel, o, link})
	return link, nil
}

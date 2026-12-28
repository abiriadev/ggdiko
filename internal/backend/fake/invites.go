package fake

import (
	"context"
	"fmt"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// MadeInvite is an invite the session made.
type MadeInvite struct {
	Channel backend.ID
	Options backend.InviteOptions
	Link    string
}

// InvitesMade are the invites made so far, the first one first.
func (s *Session) InvitesMade() []MadeInvite {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]MadeInvite(nil), s.invites...)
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
	s.invites = append(s.invites, MadeInvite{channel, o, link})
	return link, nil
}

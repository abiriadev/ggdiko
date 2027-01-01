package live

import (
	"context"
	"errors"
	"time"

	"github.com/diamondburned/arikawa/v3/api"
	"github.com/diamondburned/arikawa/v3/discord"
	"github.com/diamondburned/arikawa/v3/utils/httputil"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// canInvite is whether the account may make invites to a channel. A
// category is no place to arrive at.
func canInvite(c discord.Channel, may discord.Permissions) bool {
	return c.Type != discord.GuildCategory && may.Has(discord.PermissionCreateInstantInvite)
}

func (s *Session) CreateInvite(ctx context.Context, channel backend.ID, o backend.InviteOptions) (string, error) {
	var made discord.Invite
	body := map[string]any{"max_age": int(o.MaxAge / time.Second), "max_uses": o.MaxUses, "temporary": o.Temporary}
	if o.Guest {
		body["flags"] = 1
	}
	if len(o.Roles) > 0 {
		body["role_ids"] = o.Roles
	}
	err := s.state.Client.WithContext(ctx).RequestJSON(&made, "POST", api.EndpointChannels+channel.String()+"/invites", httputil.WithJSONBody(body))
	if err != nil {
		return "", err
	}
	if made.Code == "" {
		return "", errors.New("discord sent no invite")
	}
	return made.URL(), nil
}

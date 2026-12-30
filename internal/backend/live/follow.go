package live

import (
	"context"

	"github.com/diamondburned/arikawa/v3/api"
	"github.com/diamondburned/arikawa/v3/utils/httputil"

	"github.com/abiriadev/ggdiko/internal/backend"
)

func (s *Session) Follow(ctx context.Context, channel, target backend.ID) error {
	return s.state.Client.WithContext(ctx).FastRequest("POST", api.EndpointChannels+channel.String()+"/followers",
		httputil.WithJSONBody(map[string]any{"webhook_channel_id": target.String()}))
}

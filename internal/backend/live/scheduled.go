package live

import (
	"context"
	"time"

	"github.com/diamondburned/arikawa/v3/api"
	"github.com/diamondburned/arikawa/v3/discord"
	"github.com/diamondburned/arikawa/v3/utils/httputil"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// scheduledItem is a message to send later as Discord answers with it.
type scheduledItem struct {
	ID   discord.Snowflake `json:"scheduled_message_id"`
	At   time.Time         `json:"send_at_timestamp"`
	Args struct {
		ChannelID discord.ChannelID `json:"channel_id"`
		Content   string            `json:"content"`
	} `json:"create_args"`
}

func (it scheduledItem) scheduled() backend.Scheduled {
	return backend.Scheduled{ID: backend.ID(it.ID), ChannelID: backend.ID(it.Args.ChannelID), Content: it.Args.Content, At: it.At}
}

func (s *Session) Schedule(ctx context.Context, channel backend.ID, content string, at time.Time) (backend.Scheduled, error) {
	body := map[string]any{
		"channel_id": channel.String(), "content": content, "flags": 0, "attachments": []any{},
		"scheduled_timestamp": at.UTC().Format("2006-01-02T15:04:05.000Z"),
	}
	var it scheduledItem
	err := s.state.Client.WithContext(ctx).RequestJSON(&it, "POST", api.EndpointMe+"/scheduled-messages", httputil.WithJSONBody(body))
	if err != nil {
		return backend.Scheduled{}, err
	}
	return it.scheduled(), nil
}

func (s *Session) Scheduled(ctx context.Context) ([]backend.Scheduled, error) {
	var items []scheduledItem
	if err := s.state.Client.WithContext(ctx).RequestJSON(&items, "GET", api.EndpointMe+"/scheduled-messages"); err != nil {
		return nil, err
	}
	out := make([]backend.Scheduled, len(items))
	for i, it := range items {
		out[i] = it.scheduled()
	}
	return out, nil
}

func (s *Session) Unschedule(ctx context.Context, id backend.ID) error {
	return s.state.Client.WithContext(ctx).FastRequest("DELETE", api.EndpointMe+"/scheduled-messages/"+id.String())
}

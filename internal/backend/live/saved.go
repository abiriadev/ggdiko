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

// savedItem is a message kept for later as Discord answers with it.
type savedItem struct {
	Message *discord.Message `json:"message"`
	Data    struct {
		ChannelID discord.ChannelID `json:"channel_id"`
		MessageID discord.MessageID `json:"message_id"`
		GuildID   discord.GuildID   `json:"guild_id"`
		SavedAt   time.Time         `json:"saved_at"`
		DueAt     *time.Time        `json:"due_at"`
	} `json:"save_data"`
}

func (s *Session) saved(it savedItem) backend.Saved {
	out := backend.Saved{At: it.Data.SavedAt}
	if it.Data.DueAt != nil {
		out.Due = *it.Data.DueAt
	}
	if it.Message != nil {
		out.Message = s.message(*it.Message)
	}
	// A message that is gone is still known by where it was.
	out.Message.ID, out.Message.ChannelID = backend.ID(it.Data.MessageID), backend.ID(it.Data.ChannelID)
	if it.Data.GuildID.IsValid() {
		out.Message.GuildID = backend.ID(it.Data.GuildID)
	}
	return out
}

// unknownSaved is Discord's code for an account that never saved a
// message: it has none, which is no failure.
const unknownSaved = 10133

func (s *Session) Saved(ctx context.Context) ([]backend.Saved, error) {
	client := s.state.Client.WithContext(ctx)
	none := func(err error) bool {
		var status *httputil.HTTPError
		return errors.As(err, &status) && status.Code == unknownSaved
	}
	var marks struct {
		Results []savedItem `json:"results"`
	}
	if err := client.RequestJSON(&marks, "GET", api.EndpointMe+"/saved-messages/bookmarks?limit=25"); err != nil && !none(err) {
		return nil, err
	}
	var rest struct {
		Reminders []savedItem `json:"reminders"`
	}
	if err := client.RequestJSON(&rest, "GET", api.EndpointMe+"/saved-messages?bookmark_ids=true"); err != nil && !none(err) {
		return nil, err
	}
	out := make([]backend.Saved, 0, len(marks.Results)+len(rest.Reminders))
	for _, it := range append(rest.Reminders, marks.Results...) {
		out = append(out, s.saved(it))
	}
	return out, nil
}

func (s *Session) Save(ctx context.Context, channel, message backend.ID, due time.Time) (backend.Saved, error) {
	body := map[string]any{"source": "context_menu"}
	if !due.IsZero() {
		body["due_at"] = due.UTC().Format("2006-01-02T15:04:05.000Z")
	}
	var it savedItem
	err := s.state.Client.WithContext(ctx).RequestJSON(&it, "PUT",
		api.EndpointMe+"/saved-messages/"+channel.String()+"/"+message.String(), httputil.WithJSONBody(body))
	if err != nil {
		return backend.Saved{}, err
	}
	return s.saved(it), nil
}

func (s *Session) Unsave(ctx context.Context, channel, message backend.ID) error {
	return s.state.Client.WithContext(ctx).FastRequest("DELETE", api.EndpointMe+"/saved-messages/"+channel.String()+"/"+message.String())
}

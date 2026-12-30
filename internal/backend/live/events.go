package live

import (
	"context"
	"slices"
	"time"

	"github.com/diamondburned/arikawa/v3/api"
	"github.com/diamondburned/arikawa/v3/discord"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// How an event is held, and how far along it is, by Discord's numbers.
const (
	eventInVoice, eventElsewhere = 2, 3
	eventActive                  = 2
)

func (s *Session) Events(ctx context.Context, guild backend.ID) ([]backend.GuildEvent, error) {
	var list []struct {
		ID          discord.Snowflake `json:"id"`
		Name        string            `json:"name"`
		Description string            `json:"description"`
		Start       time.Time         `json:"scheduled_start_time"`
		End         *time.Time        `json:"scheduled_end_time"`
		Channel     discord.ChannelID `json:"channel_id"`
		Meta        *struct {
			Location string `json:"location"`
		} `json:"entity_metadata"`
		Count   int           `json:"user_count"`
		Status  int           `json:"status"`
		Image   string        `json:"image"`
		Creator *discord.User `json:"creator"`
	}
	if err := s.ask(ctx, &list, "GET", guildPath(guild)+"/scheduled-events?with_user_count=true", nil); err != nil {
		return nil, err
	}
	// Which of them the account is interested in is asked apart. Without
	// the answer the events still show.
	var mine []struct {
		Event discord.Snowflake `json:"guild_scheduled_event_id"`
	}
	_ = s.ask(ctx, &mine, "GET", api.EndpointUsers+"@me/scheduled-events?guild_ids="+guild.String(), nil)
	out := make([]backend.GuildEvent, len(list))
	for i, e := range list {
		ev := backend.GuildEvent{
			ID: backend.ID(e.ID), Name: e.Name, Description: e.Description, Start: e.Start, Channel: idOf(e.Channel),
			Interested: e.Count, Live: e.Status == eventActive,
			Going: slices.ContainsFunc(mine, func(m struct {
				Event discord.Snowflake `json:"guild_scheduled_event_id"`
			}) bool {
				return m.Event == e.ID
			}),
		}
		if e.End != nil {
			ev.End = *e.End
		}
		if e.Meta != nil {
			ev.Where = e.Meta.Location
		}
		if e.Image != "" {
			ev.ImageURL = cdn + "guild-events/" + e.ID.String() + "/" + e.Image + ".png?size=512"
		}
		if e.Creator != nil {
			ev.By = s.user(*e.Creator, discord.GuildID(guild))
		}
		out[i] = ev
	}
	slices.SortFunc(out, func(a, b backend.GuildEvent) int { return a.Start.Compare(b.Start) })
	return out, nil
}

func (s *Session) SetInterested(ctx context.Context, guild, event backend.ID, on bool) error {
	method := "DELETE"
	if on {
		method = "PUT"
	}
	return s.ask(ctx, nil, method, guildPath(guild)+"/scheduled-events/"+event.String()+"/users/@me", nil)
}

// eventBody is an event as Discord takes a new one.
func eventBody(e backend.GuildEvent) map[string]any {
	body := map[string]any{
		"name": e.Name, "description": e.Description, "privacy_level": 2,
		"scheduled_start_time": e.Start.UTC().Format(time.RFC3339),
	}
	if e.Channel.Valid() {
		body["entity_type"], body["channel_id"] = eventInVoice, e.Channel.String()
		return body
	}
	body["entity_type"], body["channel_id"] = eventElsewhere, nil
	body["entity_metadata"] = map[string]any{"location": e.Where}
	body["scheduled_end_time"] = e.End.UTC().Format(time.RFC3339)
	return body
}

func (s *Session) CreateEvent(ctx context.Context, guild backend.ID, e backend.GuildEvent) error {
	return s.ask(ctx, nil, "POST", guildPath(guild)+"/scheduled-events", eventBody(e))
}

func (s *Session) CancelEvent(ctx context.Context, guild, event backend.ID) error {
	return s.ask(ctx, nil, "DELETE", guildPath(guild)+"/scheduled-events/"+event.String(), nil)
}

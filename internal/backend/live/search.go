package live

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/diamondburned/arikawa/v3/api"
	"github.com/diamondburned/arikawa/v3/discord"
	"github.com/diamondburned/arikawa/v3/utils/httputil"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// searchTries is how often a search is asked while Discord says it is
// still indexing the place searched.
const searchTries = 4

// searchAnswer is Discord's answer to a search. While it has yet to index
// the server it answers with a code and when to ask again. arikawa's own
// type leaves those out, and would read them as nothing found.
type searchAnswer struct {
	Total      int                 `json:"total_results"`
	Messages   [][]json.RawMessage `json:"messages"`
	Code       int                 `json:"code"`
	Message    string              `json:"message"`
	RetryAfter float64             `json:"retry_after"`
}

func (s *Session) Search(ctx context.Context, q backend.SearchQuery) (backend.SearchPage, error) {
	client := s.state.Client.WithContext(ctx)
	data := api.SearchData{
		Offset: uint(q.Offset), Content: q.Content, Has: q.Has,
		AuthorID: discord.UserID(q.Author), Mentions: discord.UserID(q.Mentions),
	}
	where := api.EndpointGuilds + q.Guild.String()
	if q.Guild == backend.Home {
		where = api.EndpointChannels + q.Channel.String()
	} else {
		data.ChannelID = discord.ChannelID(q.Channel)
	}
	for try := 1; ; try++ {
		var ans searchAnswer
		if err := client.RequestJSON(&ans, "GET", where+"/messages/search", httputil.WithSchema(client, data)); err != nil {
			return backend.SearchPage{}, err
		}
		if ans.Code == 0 {
			return s.searchPage(ans, discord.GuildID(q.Guild))
		}
		if try == searchTries {
			return backend.SearchPage{}, errors.New(cmp.Or(ans.Message, "the index is not ready yet"))
		}
		wait := time.Duration(ans.RetryAfter * float64(time.Second))
		select {
		case <-time.After(max(wait, 500*time.Millisecond)):
		case <-ctx.Done():
			return backend.SearchPage{}, ctx.Err()
		}
	}
}

// searchPage reads the results. Each comes as a list, in which the match
// is marked and the others, if any, are what was said around it.
func (s *Session) searchPage(ans searchAnswer, guild discord.GuildID) (backend.SearchPage, error) {
	page := backend.SearchPage{Total: ans.Total}
	for _, around := range ans.Messages {
		for _, raw := range around {
			var mark struct {
				Hit bool `json:"hit"`
			}
			if json.Unmarshal(raw, &mark) != nil || !mark.Hit && len(around) > 1 {
				continue
			}
			var msg discord.Message
			if err := json.Unmarshal(raw, &msg); err != nil {
				return page, err
			}
			msg.GuildID = guild
			page.Messages = append(page.Messages, s.message(msg))
		}
	}
	return page, nil
}

func (s *Session) ChannelName(id backend.ID) string {
	ch, err := s.state.Cabinet.Channel(discord.ChannelID(id))
	if err != nil {
		return ""
	}
	if !ch.GuildID.IsValid() {
		return dmName(*ch)
	}
	return ch.Name
}

package live

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strconv"
	"time"

	"github.com/diamondburned/arikawa/v3/api"
	"github.com/diamondburned/arikawa/v3/discord"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// searchTries is how often a search is asked while Discord says it is
// still indexing the place searched.
const searchTries = 4

// rawAnswer is an answer kept as it came, to be looked at twice.
type rawAnswer struct{ json.RawMessage }

// notReady is how long Discord asks to wait for its index, zero when the
// answer is an answer, and the error to give up with.
func (r rawAnswer) notReady() (time.Duration, error) {
	var head struct {
		Code       int     `json:"code"`
		Message    string  `json:"message"`
		RetryAfter float64 `json:"retry_after"`
	}
	if json.Unmarshal(r.RawMessage, &head) != nil || head.Code == 0 {
		return 0, nil
	}
	return max(time.Duration(head.RetryAfter*float64(time.Second)), 500*time.Millisecond),
		errors.New(cmp.Or(head.Message, "the index is not ready yet"))
}

func (r rawAnswer) decode(out any) error { return json.Unmarshal(r.RawMessage, out) }

type searchAnswer struct {
	Total    int                 `json:"total_results"`
	Messages [][]json.RawMessage `json:"messages"`
	// Threads are the ones the messages are in.
	Threads []discord.Channel `json:"threads"`
}

func (s *Session) Search(ctx context.Context, q backend.SearchQuery) (backend.SearchPage, error) {
	query := url.Values{}
	set := func(key, value string, on bool) {
		if on {
			query.Set(key, value)
		}
	}
	set("content", q.Content, q.Content != "")
	set("has", q.Has, q.Has != "")
	set("author_id", q.Author.String(), q.Author.Valid())
	set("mentions", q.Mentions.String(), q.Mentions.Valid())
	set("author_type", q.AuthorType, q.AuthorType != "")
	set("pinned", q.Pinned, q.Pinned != "")
	set("min_id", q.After.String(), q.After.Valid())
	set("max_id", q.Before.String(), q.Before.Valid())
	for key, list := range map[string]string{"has": q.More.Has, "author_id": q.More.Authors, "mentions": q.More.Mentions, "author_type": q.More.AuthorTypes} {
		for _, v := range q.More.List(list) {
			query.Add(key, v)
		}
	}
	set("offset", strconv.Itoa(q.Offset), q.Offset > 0)
	set("sort_by", "relevance", q.Order == backend.SearchRelevant)
	set("sort_by", "timestamp", q.Order == backend.SearchOldest)
	set("sort_order", "asc", q.Order == backend.SearchOldest)
	path := api.EndpointGuilds + q.Guild.String()
	if q.Guild == backend.Home {
		path = api.EndpointChannels + q.Channel.String()
	} else {
		set("channel_id", q.Channel.String(), q.Channel.Valid())
		for _, v := range q.More.List(q.More.Channels) {
			query.Add("channel_id", v)
		}
	}
	var ans searchAnswer
	if err := s.askIndex(ctx, path+"/messages/search", query, &ans); err != nil {
		return backend.SearchPage{}, err
	}
	for _, c := range ans.Threads {
		c.GuildID = discord.GuildID(q.Guild)
		s.state.Cabinet.ChannelSet(&c, false)
	}
	return s.searchPage(ans, discord.GuildID(q.Guild))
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
		return s.dmName(*ch)
	}
	return ch.Name
}

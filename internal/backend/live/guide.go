package live

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/diamondburned/arikawa/v3/api"
	"github.com/diamondburned/arikawa/v3/discord"
	"github.com/diamondburned/arikawa/v3/utils/httputil"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// guideEmoji is an emoji as the guide and the onboarding write it.
type guideEmoji struct {
	ID       discord.EmojiID `json:"id"`
	Name     string          `json:"name"`
	Animated bool            `json:"animated"`
}

func (e *guideEmoji) emoji() backend.Emoji {
	if e == nil {
		return backend.Emoji{}
	}
	return backend.Emoji{ID: idOf(e.ID), Name: e.Name, Animated: e.Animated}
}

func (s *Session) Onboarding(ctx context.Context, guild backend.ID) (backend.Onboarding, error) {
	var ans struct {
		Prompts []struct {
			ID       discord.Snowflake `json:"id"`
			Title    string            `json:"title"`
			Single   bool              `json:"single_select"`
			Required bool              `json:"required"`
			Options  []struct {
				ID          discord.Snowflake `json:"id"`
				Title       string            `json:"title"`
				Description string            `json:"description"`
				Emoji       *guideEmoji       `json:"emoji"`
			} `json:"options"`
		} `json:"prompts"`
		Responses []discord.Snowflake `json:"responses"`
	}
	if err := s.state.Client.WithContext(ctx).RequestJSON(&ans, "GET", api.EndpointGuilds+guild.String()+"/onboarding"); err != nil {
		return backend.Onboarding{}, err
	}
	var out backend.Onboarding
	for _, p := range ans.Prompts {
		prompt := backend.Prompt{ID: backend.ID(p.ID), Title: p.Title, Single: p.Single, Required: p.Required}
		for _, o := range p.Options {
			prompt.Options = append(prompt.Options, backend.PromptOption{
				ID: backend.ID(o.ID), Title: o.Title, Description: o.Description, Emoji: o.Emoji.emoji(),
			})
		}
		out.Prompts = append(out.Prompts, prompt)
	}
	for _, id := range ans.Responses {
		out.Chosen = append(out.Chosen, backend.ID(id))
	}
	return out, nil
}

func (s *Session) SetOnboarding(ctx context.Context, guild backend.ID, o backend.Onboarding, chosen []backend.ID) error {
	// As the web client does: what is chosen, and when each question and
	// answer was seen, which is now.
	now := time.Now().UnixMilli()
	prompts, options := map[string]int64{}, map[string]int64{}
	for _, p := range o.Prompts {
		prompts[p.ID.String()] = now
		for _, opt := range p.Options {
			options[opt.ID.String()] = now
		}
	}
	ids := make([]string, len(chosen))
	for i, id := range chosen {
		ids[i] = id.String()
	}
	return s.state.Client.WithContext(ctx).FastRequest("POST", api.EndpointGuilds+guild.String()+"/onboarding-responses",
		httputil.WithJSONBody(map[string]any{
			"onboarding_responses": ids, "onboarding_prompts_seen": prompts, "onboarding_responses_seen": options,
		}))
}

func (s *Session) Guide(ctx context.Context, guild backend.ID) (backend.Guide, error) {
	client := s.state.Client.WithContext(ctx)
	var ans struct {
		Welcome struct {
			AuthorIDs []discord.UserID `json:"author_ids"`
			Message   string           `json:"message"`
		} `json:"welcome_message"`
		Actions []struct {
			ChannelID   discord.ChannelID `json:"channel_id"`
			Title       string            `json:"title"`
			Description string            `json:"description"`
			Emoji       *guideEmoji       `json:"emoji"`
		} `json:"new_member_actions"`
		Resources []struct {
			ChannelID   discord.ChannelID `json:"channel_id"`
			Title       string            `json:"title"`
			Description string            `json:"description"`
		} `json:"resource_channels"`
	}
	if err := client.RequestJSON(&ans, "GET", api.EndpointGuilds+guild.String()+"/new-member-welcome"); err != nil {
		return backend.Guide{}, err
	}
	// What the account did already. Not knowing is no failure.
	var did struct {
		Channels map[string]struct {
			Completed bool `json:"completed"`
		} `json:"channel_actions"`
	}
	_ = client.RequestJSON(&did, "GET", api.EndpointGuilds+guild.String()+"/new-member-actions")
	out := backend.Guide{Welcome: ans.Welcome.Message}
	if len(ans.Welcome.AuthorIDs) > 0 {
		if m, err := s.state.Cabinet.Member(discord.GuildID(guild), ans.Welcome.AuthorIDs[0]); err == nil {
			out.WelcomeBy = s.user(m.User, discord.GuildID(guild))
		}
	}
	for _, a := range ans.Actions {
		out.Actions = append(out.Actions, backend.GuideAction{
			ChannelID: backend.ID(a.ChannelID), Title: a.Title, Description: a.Description, Emoji: a.Emoji.emoji(),
			Done: did.Channels[strconv.FormatUint(uint64(a.ChannelID), 10)].Completed,
		})
	}
	for _, r := range ans.Resources {
		out.Resources = append(out.Resources, backend.GuideResource{ChannelID: backend.ID(r.ChannelID), Title: r.Title, Description: r.Description})
	}
	return out, nil
}

func (s *Session) CreateGuild(ctx context.Context, name string, template backend.GuildTemplate) (backend.ID, error) {
	var made struct {
		ID discord.GuildID `json:"id"`
	}
	client := s.state.Client.WithContext(ctx)
	if template != backend.TemplateBlank {
		// A server from a template is made at the template: the code is
		// not looked at where a blank one is made.
		body := map[string]any{"name": name, "icon": nil}
		if err := client.RequestJSON(&made, "POST", api.EndpointGuilds+"templates/"+string(template), httputil.WithJSONBody(body)); err != nil {
			return 0, err
		}
		return backend.ID(made.ID), nil
	}
	// As the web client asks for a server of one's own.
	body := map[string]any{
		"name": name, "icon": nil, "channels": []any{}, "system_channel_id": nil, "guild_template_code": string(template),
	}
	if err := client.RequestJSON(&made, "POST", strings.TrimSuffix(api.EndpointGuilds, "/"), httputil.WithJSONBody(body)); err != nil {
		return 0, err
	}
	return backend.ID(made.ID), nil
}

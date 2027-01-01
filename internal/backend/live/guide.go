package live

import (
	"context"
	"reflect"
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

// onboardingAnswer is a server's onboarding as Discord tells it.
type onboardingAnswer struct {
	Prompts []struct {
		ID       discord.Snowflake `json:"id"`
		Title    string            `json:"title"`
		Single   bool              `json:"single_select"`
		Required bool              `json:"required"`
		Joining  bool              `json:"in_onboarding"`
		Kind     int               `json:"type"`
		Options  []struct {
			ID          discord.Snowflake   `json:"id"`
			Title       string              `json:"title"`
			Description string              `json:"description"`
			Emoji       *guideEmoji         `json:"emoji"`
			Roles       []discord.RoleID    `json:"role_ids"`
			Channels    []discord.ChannelID `json:"channel_ids"`
		} `json:"options"`
	} `json:"prompts"`
	Responses []discord.Snowflake `json:"responses"`
	Channels  []discord.ChannelID `json:"default_channel_ids"`
	Enabled   bool                `json:"enabled"`
	Mode      int                 `json:"mode"`
}

func (a onboardingAnswer) prompts() []backend.Prompt {
	var out []backend.Prompt
	for _, p := range a.Prompts {
		prompt := backend.Prompt{ID: backend.ID(p.ID), Title: p.Title, Single: p.Single, Required: p.Required, Joining: p.Joining, Kind: p.Kind}
		for _, o := range p.Options {
			prompt.Options = append(prompt.Options, backend.PromptOption{
				ID: backend.ID(o.ID), Title: o.Title, Description: o.Description, Emoji: o.Emoji.emoji(),
				Channels: idsOf(o.Channels), Roles: idsOf(o.Roles),
			})
		}
		out = append(out, prompt)
	}
	return out
}

func idsOf[T ~uint64](ids []T) []backend.ID {
	var out []backend.ID
	for _, id := range ids {
		out = append(out, backend.ID(id))
	}
	return out
}

func (s *Session) Onboarding(ctx context.Context, guild backend.ID) (backend.Onboarding, error) {
	var ans onboardingAnswer
	if err := s.ask(ctx, &ans, "GET", guildPath(guild)+"/onboarding", nil); err != nil {
		return backend.Onboarding{}, err
	}
	if !ans.Enabled {
		// They are kept, and nobody is asked them.
		return backend.Onboarding{}, nil
	}
	return backend.Onboarding{Prompts: ans.prompts(), Chosen: idsOf(ans.Responses)}, nil
}

func (s *Session) Newcomers(ctx context.Context, guild backend.ID) (backend.Newcomers, error) {
	var ans onboardingAnswer
	if err := s.ask(ctx, &ans, "GET", guildPath(guild)+"/onboarding", nil); err != nil {
		return backend.Newcomers{}, err
	}
	out := backend.Newcomers{Enabled: ans.Enabled, Mode: ans.Mode, Channels: idsOf(ans.Channels), Prompts: ans.prompts()}
	var w welcomeAnswer
	if err := s.ask(ctx, &w, "GET", guildPath(guild)+"/new-member-welcome", nil); err != nil {
		return backend.Newcomers{}, err
	}
	out.Guided, out.Guide = w.Enabled, s.guide(guild, w)
	return out, nil
}

// onboardingBody and welcomeBody are what Discord is sent of how a server
// greets those new to it.
func onboardingBody(n backend.Newcomers) map[string]any {
	prompts := []any{}
	for _, p := range n.Prompts {
		options := []any{}
		for _, o := range p.Options {
			options = append(options, map[string]any{
				"id": o.ID.String(), "title": o.Title, "description": o.Description, "channel_ids": idWords(o.Channels), "role_ids": idWords(o.Roles),
				"emoji_id": idOrNull(o.Emoji.ID), "emoji_name": wordOrNull(o.Emoji.Name), "emoji_animated": o.Emoji.Animated,
			})
		}
		prompts = append(prompts, map[string]any{
			"id": p.ID.String(), "title": p.Title, "single_select": p.Single, "required": p.Required,
			"in_onboarding": p.Joining, "type": p.Kind, "options": options,
		})
	}
	return map[string]any{"prompts": prompts, "default_channel_ids": idWords(n.Channels), "enabled": n.Enabled, "mode": n.Mode}
}

func welcomeBody(n backend.Newcomers) map[string]any {
	by, actions, resources := []string{}, []any{}, []any{}
	if n.Guide.WelcomeBy.ID.Valid() {
		by = append(by, n.Guide.WelcomeBy.ID.String())
	}
	for _, a := range n.Guide.Actions {
		kind := 0
		if a.Talk {
			kind = 1
		}
		actions = append(actions, map[string]any{"channel_id": a.ChannelID.String(), "action_type": kind, "title": a.Title, "description": a.Description,
			"emoji": map[string]any{"id": idOrNull(a.Emoji.ID), "name": wordOrNull(a.Emoji.Name), "animated": a.Emoji.Animated}, "icon": wordOrNull(a.Icon)})
	}
	for _, r := range n.Guide.Resources {
		resources = append(resources, map[string]any{"channel_id": r.ChannelID.String(), "title": r.Title, "description": r.Description, "icon": wordOrNull(r.Icon)})
	}
	return map[string]any{"enabled": n.Guided, "welcome_message": map[string]any{"author_ids": by, "message": n.Guide.Welcome},
		"new_member_actions": actions, "resource_channels": resources}
}

func idWords(ids []backend.ID) []string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = id.String()
	}
	return out
}

func wordOrNull(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func (s *Session) SetNewcomers(ctx context.Context, guild backend.ID, was, now backend.Newcomers) error {
	if body := onboardingBody(now); !reflect.DeepEqual(onboardingBody(was), body) {
		if err := s.ask(ctx, nil, "PUT", guildPath(guild)+"/onboarding", body); err != nil {
			return err
		}
	}
	if body := welcomeBody(now); !reflect.DeepEqual(welcomeBody(was), body) {
		return s.ask(ctx, nil, "PUT", guildPath(guild)+"/new-member-welcome", body)
	}
	return nil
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

// welcomeAnswer is a server's guide as Discord tells it.
type welcomeAnswer struct {
	Enabled bool `json:"enabled"`
	Welcome struct {
		AuthorIDs []discord.UserID `json:"author_ids"`
		Message   string           `json:"message"`
	} `json:"welcome_message"`
	Actions []struct {
		ChannelID   discord.ChannelID `json:"channel_id"`
		Kind        int               `json:"action_type"`
		Title       string            `json:"title"`
		Description string            `json:"description"`
		Emoji       *guideEmoji       `json:"emoji"`
		Icon        string            `json:"icon"`
	} `json:"new_member_actions"`
	Resources []struct {
		ChannelID   discord.ChannelID `json:"channel_id"`
		Title       string            `json:"title"`
		Description string            `json:"description"`
		Icon        string            `json:"icon"`
	} `json:"resource_channels"`
}

func (s *Session) guide(guild backend.ID, ans welcomeAnswer) backend.Guide {
	out := backend.Guide{Welcome: ans.Welcome.Message}
	if len(ans.Welcome.AuthorIDs) > 0 {
		out.WelcomeBy.ID = backend.ID(ans.Welcome.AuthorIDs[0])
		if m, err := s.state.Cabinet.Member(discord.GuildID(guild), ans.Welcome.AuthorIDs[0]); err == nil {
			out.WelcomeBy = s.user(m.User, discord.GuildID(guild))
		}
	}
	for _, a := range ans.Actions {
		out.Actions = append(out.Actions, backend.GuideAction{
			ChannelID: backend.ID(a.ChannelID), Title: a.Title, Description: a.Description, Emoji: a.Emoji.emoji(), Talk: a.Kind == 1, Icon: a.Icon,
		})
	}
	for _, r := range ans.Resources {
		out.Resources = append(out.Resources, backend.GuideResource{ChannelID: backend.ID(r.ChannelID), Title: r.Title, Description: r.Description, Icon: r.Icon})
	}
	return out
}

func (s *Session) Guide(ctx context.Context, guild backend.ID) (backend.Guide, error) {
	var ans welcomeAnswer
	if err := s.ask(ctx, &ans, "GET", guildPath(guild)+"/new-member-welcome", nil); err != nil {
		return backend.Guide{}, err
	}
	// What the account did already. Not knowing is no failure.
	var did struct {
		Channels map[string]struct {
			Completed bool `json:"completed"`
		} `json:"channel_actions"`
	}
	_ = s.ask(ctx, &did, "GET", guildPath(guild)+"/new-member-actions", nil)
	out := s.guide(guild, ans)
	for i, a := range out.Actions {
		out.Actions[i].Done = did.Channels[a.ChannelID.String()].Completed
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

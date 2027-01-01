package live

import (
	"context"
	"slices"

	"github.com/diamondburned/arikawa/v3/api"
	"github.com/diamondburned/arikawa/v3/discord"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// noteGroup takes in who came into a group or left it from the message
// that says so: the library has no name for the events of it.
func (s *Session) noteGroup(msg discord.Message) {
	came := msg.Type == discord.RecipientAddMessage
	if !came && msg.Type != discord.RecipientRemoveMessage || len(msg.Mentions) == 0 {
		return
	}
	s.changeGroup(msg.ChannelID, msg.Mentions[0].User, came)
}

// changeGroup has an account among those of a group, or not any more.
func (s *Session) changeGroup(channel discord.ChannelID, who discord.User, in bool) {
	ch, err := s.state.Cabinet.Channel(channel)
	if err != nil || ch.Type != discord.GroupDM || backend.ID(who.ID) == s.Me().ID {
		return
	}
	had := slices.ContainsFunc(ch.DMRecipients, func(u discord.User) bool { return u.ID == who.ID })
	if had == in {
		return
	}
	now := *ch
	now.DMRecipients = slices.DeleteFunc(slices.Clone(ch.DMRecipients), func(u discord.User) bool { return u.ID == who.ID })
	if in {
		now.DMRecipients = append(now.DMRecipients, who)
	}
	if err := s.state.Cabinet.ChannelSet(&now, true); err != nil {
		return
	}
	s.emit(backend.GuildsChanged{})
	s.emit(backend.MembersChanged{GuildID: backend.Home})
}

func (s *Session) AddToGroup(ctx context.Context, channel backend.ID, users []backend.ID) error {
	for _, u := range users {
		if err := s.ask(ctx, nil, "PUT", api.EndpointChannels+channel.String()+"/recipients/"+u.String(), nil, from(`{}`)); err != nil {
			return err
		}
	}
	return nil
}

func (s *Session) EditGroup(ctx context.Context, channel backend.ID, e backend.GroupEdit) error {
	body := map[string]any{}
	if e.Name != nil {
		body["name"] = *e.Name
	}
	if e.Icon != nil {
		body["icon"] = inline(*e.Icon)
	}
	return s.ask(ctx, nil, "PATCH", api.EndpointChannels+channel.String(), body)
}

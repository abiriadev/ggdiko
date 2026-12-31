package live

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/diamondburned/arikawa/v3/api"
	"github.com/diamondburned/arikawa/v3/discord"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// commandsAge is how long the commands of a place are kept before Discord
// is asked again.
const commandsAge = 5 * time.Minute

// The index lists the commands of a place. arikawa does not know it, and
// what it knows of a command drops what has to be sent back.
type commandIndex struct {
	Applications []struct {
		ID          discord.AppID       `json:"id"`
		Name        string              `json:"name"`
		Icon        string              `json:"icon"`
		BotID       discord.UserID      `json:"bot_id"`
		Permissions *commandPermissions `json:"permissions"`
	} `json:"applications"`
	Commands []json.RawMessage `json:"application_commands"`
}

type commandPermissions struct {
	User     *bool           `json:"user"`
	Roles    map[string]bool `json:"roles"`
	Channels map[string]bool `json:"channels"`
}

type rawCommand struct {
	ID          discord.CommandID   `json:"id"`
	App         discord.AppID       `json:"application_id"`
	Guild       discord.GuildID     `json:"guild_id"`
	Type        discord.CommandType `json:"type"`
	Version     string              `json:"version"`
	Name        string              `json:"name"`
	NameDefault string              `json:"name_default"`
	Description string              `json:"description"`
	Options     []rawOption         `json:"options"`
	Needs       *string             `json:"default_member_permissions"`
	Contexts    []int               `json:"contexts"`
	Permissions *commandPermissions `json:"permissions"`
	NSFW        bool                `json:"nsfw"`

	raw json.RawMessage
}

type rawOption struct {
	Type         discord.CommandOptionType `json:"type"`
	Name         string                    `json:"name"`
	NameDefault  string                    `json:"name_default"`
	Description  string                    `json:"description"`
	Required     bool                      `json:"required"`
	Choices      []rawChoice               `json:"choices"`
	Autocomplete bool                      `json:"autocomplete"`
	MaxLength    int                       `json:"max_length"`
	ChannelTypes []discord.ChannelType     `json:"channel_types"`
	Options      []rawOption               `json:"options"`
}

type rawChoice struct {
	Name  string          `json:"name"`
	Value json.RawMessage `json:"value"` // a string or a number
}

func (c rawChoice) choice() backend.Choice {
	var text string
	if json.Unmarshal(c.Value, &text) != nil {
		text = string(c.Value)
	}
	return backend.Choice{Label: c.Name, Value: text}
}

func choices(raw []rawChoice) []backend.Choice {
	var out []backend.Choice
	for _, c := range raw {
		out = append(out, c.choice())
	}
	return out
}

// leaf is a command as it is run: one that has subcommands is as many.
type leaf struct {
	command *rawCommand
	// path are the subcommand's group, if any, and the subcommand.
	path    []rawOption
	options []rawOption
}

func (l leaf) name() string {
	name := l.command.Name
	for _, o := range l.path {
		name += " " + o.Name
	}
	return name
}

func (c *rawCommand) leaves() []leaf {
	var out []leaf
	var walk func(path, options []rawOption)
	walk = func(path, options []rawOption) {
		nested := false
		for _, o := range options {
			if o.Type == discord.SubcommandOptionType || o.Type == discord.SubcommandGroupOptionType {
				nested = true
				walk(append(slices.Clone(path), o), o.Options)
			}
		}
		if !nested {
			out = append(out, leaf{c, path, options})
		}
	}
	walk(nil, c.Options)
	return out
}

var fieldKinds = map[discord.CommandOptionType]backend.FieldKind{
	discord.StringOptionType: backend.FieldText, discord.IntegerOptionType: backend.FieldInteger, discord.NumberOptionType: backend.FieldNumber,
	discord.BooleanOptionType: backend.FieldBool, discord.UserOptionType: backend.FieldUser, discord.ChannelOptionType: backend.FieldChannel,
	discord.RoleOptionType: backend.FieldRole, discord.MentionableOptionType: backend.FieldMentionable, discord.AttachmentOptionType: backend.FieldFile,
}

func (o rawOption) field() backend.Field {
	kind, ok := fieldKinds[o.Type]
	if !ok {
		kind = backend.FieldFile // one the client cannot fill in
	}
	f := backend.Field{
		ID: cmp.Or(o.NameDefault, o.Name), Label: o.Name, Description: o.Description, Kind: kind,
		Required: o.Required, MaxLength: o.MaxLength, Complete: o.Autocomplete, Max: 1,
	}
	if len(o.Choices) > 0 {
		f.Kind, f.Choices = backend.FieldChoice, choices(o.Choices)
	}
	for _, t := range o.ChannelTypes {
		f.ChannelKinds = append(f.ChannelKinds, kindOf(t))
	}
	return f
}

// placeCommands are the commands of a place as they were last asked for.
type placeCommands struct {
	at     time.Time
	leaves []leaf
	list   []backend.Command
}

// commandPlace is what the commands of a channel are kept by: its guild,
// or itself for a direct message.
func (s *Session) commandPlace(channel backend.ID) backend.ID {
	if guild := s.guildOf(channel); guild.IsValid() {
		return backend.ID(guild)
	}
	return channel
}

func (s *Session) Commands(ctx context.Context, channel backend.ID) ([]backend.Command, error) {
	place, guild := s.commandPlace(channel), s.guildOf(channel)
	if guild.IsValid() && !s.state.HasPermissions(discord.ChannelID(s.parentOf(channel)), discord.PermissionUseSlashCommands) {
		return nil, nil
	}
	s.mu.Lock()
	kept, ok := s.commands[place]
	s.mu.Unlock()
	if !ok || time.Since(kept.at) > commandsAge {
		var err error
		if kept, err = s.askCommands(ctx, channel, guild); err != nil {
			return nil, err
		}
		s.mu.Lock()
		s.commands[place] = kept
		s.mu.Unlock()
	}
	var out []backend.Command
	for i, l := range kept.leaves {
		if s.mayUse(l.command, channel, guild) {
			out = append(out, kept.list[i])
		}
	}
	return out, nil
}

// parentOf is the channel whose permissions hold for a channel: for a
// thread the one it is in.
func (s *Session) parentOf(channel backend.ID) backend.ID {
	if c, err := s.state.Cabinet.Channel(discord.ChannelID(channel)); err == nil && slices.Contains(threadTypes, c.Type) {
		return idOf(c.ParentID)
	}
	return channel
}

func (s *Session) askCommands(ctx context.Context, channel backend.ID, guild discord.GuildID) (placeCommands, error) {
	client := s.state.Client.WithContext(ctx)
	path := api.EndpointChannels + channel.String()
	if guild.IsValid() {
		path = api.EndpointGuilds + guild.String()
	}
	out := placeCommands{at: time.Now()}
	known := map[discord.CommandID]bool{}
	for _, path := range []string{path, api.EndpointMe} { // the place's, then the account's own
		var index commandIndex
		if err := client.RequestJSON(&index, "GET", path+"/application-command-index"); err != nil {
			return placeCommands{}, err
		}
		for _, raw := range index.Commands {
			c := &rawCommand{raw: raw}
			if err := json.Unmarshal(raw, c); err != nil || c.Type != discord.ChatInputCommand && c.Type != discord.MessageCommand || known[c.ID] {
				continue
			}
			known[c.ID] = true
			app, icon := "", ""
			for _, a := range index.Applications {
				if a.ID != c.App {
					continue
				}
				app = a.Name
				if a.Icon != "" {
					icon = "https://cdn.discordapp.com/app-icons/" + a.ID.String() + "/" + a.Icon + ".png?size=64"
				}
				if c.Permissions == nil {
					c.Permissions = a.Permissions
				}
			}
			for _, l := range c.leaves() {
				cmd := backend.Command{ID: backend.ID(c.ID), Name: l.name(), Description: c.Description, App: app, AppIconURL: icon, OnMessage: c.Type == discord.MessageCommand}
				if n := len(l.path); n > 0 {
					cmd.Description = l.path[n-1].Description
				}
				for _, o := range l.options {
					cmd.Fields = append(cmd.Fields, o.field())
				}
				out.leaves, out.list = append(out.leaves, l), append(out.list, cmd)
			}
		}
	}
	return out, nil
}

// mayUse is whether the account may use a command in a channel. Discord
// checks again: this keeps the ones it would refuse out of the list.
func (s *Session) mayUse(c *rawCommand, channel backend.ID, guild discord.GuildID) bool {
	const inGuild, withBot, elsewhere = 0, 1, 2
	if !guild.IsValid() {
		// Which of the two a direct message is depends on whether it is
		// with the bot whose command it is.
		return len(c.Contexts) == 0 || slices.Contains(c.Contexts, withBot) || slices.Contains(c.Contexts, elsewhere)
	}
	if len(c.Contexts) > 0 && !slices.Contains(c.Contexts, inGuild) {
		return false
	}
	parent := s.parentOf(channel)
	may := func(p discord.Permissions) bool { return s.state.HasPermissions(discord.ChannelID(parent), p) }
	if may(discord.PermissionAdministrator) {
		return true
	}
	if p := c.Permissions; p != nil {
		allowed, said := p.Channels[parent.String()]
		if !said {
			// The guild's ID less one stands for all channels.
			allowed, said = p.Channels[strconv.FormatUint(uint64(guild)-1, 10)]
		}
		if said && !allowed {
			return false
		}
		if p.User != nil {
			return *p.User
		}
		held := []string{guild.String()}
		if me, err := s.state.Cabinet.Member(guild, discord.UserID(s.me.ID)); err == nil {
			held = append(held, ids(me.RoleIDs)...)
		}
		refused := false
		for _, role := range held {
			if on, said := p.Roles[role]; said && on {
				return true
			} else if said {
				refused = true
			}
		}
		if refused {
			return false
		}
	}
	if c.Needs == nil {
		return true
	}
	needs, err := strconv.ParseUint(*c.Needs, 10, 64)
	// Needing nothing at all is Discord's for administrators only.
	return err == nil && needs != 0 && may(discord.Permissions(needs))
}

// commandData is a command filled in, as Discord takes it. focused names
// the field to complete, if any.
func (s *Session) commandData(channel backend.ID, c backend.Command, answers backend.Answers, focused string) (discord.AppID, map[string]any, error) {
	s.mu.Lock()
	kept := s.commands[s.commandPlace(channel)]
	s.mu.Unlock()
	i := slices.IndexFunc(kept.leaves, func(l leaf) bool { return backend.ID(l.command.ID) == c.ID && l.name() == c.Name })
	if i < 0 {
		return 0, nil, errors.New("this command is not there any more")
	}
	l := kept.leaves[i]
	options := []any{}
	for _, o := range l.options {
		id := cmp.Or(o.NameDefault, o.Name)
		answer := answers[id]
		if id != focused && (len(answer) == 0 || answer[0] == "") {
			continue
		}
		text := strings.Join(answer, "")
		option := map[string]any{"type": o.Type, "name": id, "value": text}
		if id == focused {
			option["focused"] = true
		} else if value, err := optionValue(o.Type, text); err != nil && focused == "" {
			return 0, nil, fmt.Errorf("%s: %w", o.Name, err)
		} else if err == nil {
			option["value"] = value
		}
		options = append(options, option)
	}
	for _, o := range slices.Backward(l.path) {
		options = []any{map[string]any{"type": o.Type, "name": cmp.Or(o.NameDefault, o.Name), "options": options}}
	}
	data := map[string]any{
		"version": l.command.Version, "id": l.command.ID.String(), "name": cmp.Or(l.command.NameDefault, l.command.Name),
		"type": l.command.Type, "options": options, "application_command": l.command.raw, "attachments": []any{},
	}
	if l.command.Guild.IsValid() {
		data["guild_id"] = l.command.Guild.String()
	}
	return l.command.App, data, nil
}

// optionValue is an answer as the type of value its option takes.
func optionValue(t discord.CommandOptionType, text string) (any, error) {
	switch t {
	case discord.IntegerOptionType:
		// A bot's choice may be written 4.0.
		n, err := strconv.ParseInt(strings.TrimSuffix(strings.TrimSpace(text), ".0"), 10, 64)
		if err != nil {
			return nil, errors.New("not a whole number")
		}
		return n, nil
	case discord.NumberOptionType:
		n, err := strconv.ParseFloat(strings.TrimSpace(text), 64)
		if err != nil || n-n != 0 { // neither infinite nor NaN
			return nil, errors.New("not a number")
		}
		return n, nil
	case discord.BooleanOptionType:
		return text == "true", nil
	}
	return text, nil
}

func (s *Session) RunCommand(ctx context.Context, channel backend.ID, c backend.Command, answers backend.Answers) error {
	app, data, err := s.commandData(channel, c, answers, "")
	if err != nil {
		return err
	}
	return s.runCommand(ctx, channel, app, data, "slash_ui")
}

func (s *Session) RunOnMessage(ctx context.Context, msg backend.Message, c backend.Command) error {
	app, data, err := s.commandData(msg.ChannelID, c, nil, "")
	if err != nil {
		return err
	}
	data["target_id"] = msg.ID.String()
	return s.runCommand(ctx, msg.ChannelID, app, data, "context_menu")
}

func (s *Session) runCommand(ctx context.Context, channel backend.ID, app discord.AppID, data map[string]any, from string) error {
	_, err := s.interact(ctx, discord.CommandInteractionType, backend.ID(app), channel, data, map[string]any{"analytics_location": from})
	if err != nil && !errors.Is(err, backend.ErrNoAnswer) {
		// The bot may have changed the command: ask again the next time.
		place := s.commandPlace(channel)
		s.mu.Lock()
		delete(s.commands, place)
		s.mu.Unlock()
	}
	return err
}

func (s *Session) Complete(ctx context.Context, channel backend.ID, c backend.Command, answers backend.Answers, field string) ([]backend.Choice, error) {
	app, data, err := s.commandData(channel, c, answers, field)
	if err != nil {
		return nil, err
	}
	delete(data, "attachments")
	got, err := s.interact(ctx, discord.AutocompleteInteractionType, backend.ID(app), channel, data, nil)
	return choices(got.choices), err
}

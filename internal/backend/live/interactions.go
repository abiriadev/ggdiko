package live

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/diamondburned/arikawa/v3/api"
	"github.com/diamondburned/arikawa/v3/discord"
	"github.com/diamondburned/arikawa/v3/gateway"
	"github.com/diamondburned/arikawa/v3/utils/httputil"
	"github.com/diamondburned/arikawa/v3/utils/ws"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// answerWait is how long to wait for a bot. Discord gives one three
// seconds and then says that it failed.
var answerWait = 15 * time.Second

// completionsEvent carries the completions of a command's option. arikawa
// does not know it.
type completionsEvent struct {
	Nonce   string      `json:"nonce"`
	Choices []rawChoice `json:"choices"`
}

func (*completionsEvent) Op() ws.OpCode { return 0 }
func (*completionsEvent) EventType() ws.EventType {
	return "APPLICATION_COMMAND_AUTOCOMPLETE_RESPONSE"
}

func init() {
	gateway.OpUnmarshalers.Add(func() ws.Event { return new(completionsEvent) })
}

// answer is what came of an interaction.
type answer struct {
	err error
	// completes is whether the answer carries completions.
	completes bool
	choices   []rawChoice
}

// interact sends an interaction and waits for what comes of it, which the
// gateway tells by the interaction's nonce.
func (s *Session) interact(ctx context.Context, kind discord.InteractionDataType, app, channel backend.ID, data any, more map[string]any) (answer, error) {
	done := make(chan answer, 4)
	s.mu.Lock()
	// A snowflake of now, as the web client makes one.
	s.lastNonce = max(s.lastNonce+1, uint64(time.Now().UnixMilli()-1420070400000)<<22)
	nonce := strconv.FormatUint(s.lastNonce, 10)
	s.waiting[nonce] = done
	body := map[string]any{
		"type": kind, "nonce": nonce, "session_id": s.sessionID,
		"application_id": app.String(), "channel_id": channel.String(), "data": data,
	}
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.waiting, nonce)
		s.mu.Unlock()
	}()
	if guild := s.guildOf(channel); guild.IsValid() {
		body["guild_id"] = guild.String()
	}
	for k, v := range more {
		body[k] = v
	}
	if err := s.state.Client.WithContext(ctx).FastRequest("POST", api.Endpoint+"interactions", httputil.WithJSONBody(body)); err != nil {
		return answer{}, err
	}
	timeout := time.NewTimer(answerWait)
	defer timeout.Stop()
	for {
		select {
		case got := <-done:
			// Completions come after an event that only says they went well.
			if got.err == nil && kind == discord.AutocompleteInteractionType && !got.completes {
				continue
			}
			return got, got.err
		case <-timeout.C:
			return answer{}, backend.ErrNoAnswer
		case <-ctx.Done():
			return answer{}, ctx.Err()
		}
	}
}

// answered hands what came of an interaction to who waits for it.
func (s *Session) answered(nonce string, a answer) {
	s.mu.Lock()
	done := s.waiting[nonce]
	s.mu.Unlock()
	select {
	case done <- a:
	default: // no one waits for it, or no longer
	}
}

func (s *Session) guildOf(channel backend.ID) discord.GuildID {
	if c, err := s.state.Cabinet.Channel(discord.ChannelID(channel)); err == nil {
		return c.GuildID
	}
	return 0
}

// noteInteraction takes up what the gateway says of an interaction.
func (s *Session) noteInteraction(ev any) {
	switch ev := ev.(type) {
	case *gateway.InteractionSuccessEvent:
		s.answered(ev.Nonce, answer{})
	case *gateway.InteractionFailureEvent:
		err := backend.ErrInteraction
		switch {
		case ev.ReasonCode == gateway.InteractionFailureTimeout:
			err = backend.ErrNoAnswer
		case ev.ReasonCode >= gateway.InteractionFailureActivityLaunchUnknownApplication:
			// Every reason from here on is about opening an activity.
			err = backend.ErrActivity
		}
		s.answered(ev.Nonce, answer{err: err})
	case *completionsEvent:
		s.answered(ev.Nonce, answer{completes: true, choices: ev.Choices})
	case *gateway.InteractionModalCreateEvent:
		s.answered(ev.Nonce, answer{})
		s.mu.Lock()
		s.forms[backend.ID(ev.ID)] = ev
		s.mu.Unlock()
		s.emit(backend.FormOpened{Form: form(ev)})
	}
}

func (s *Session) Interact(ctx context.Context, msg backend.Message, c backend.Component, values []string) error {
	kind := discord.ButtonComponentType
	data := map[string]any{"custom_id": c.CustomID}
	if c.Kind == backend.ComponentSelect {
		kind = selectTypes[c.Field.Kind]
		data["values"] = append([]string{}, values...)
		data["type"] = kind
	}
	data["component_type"] = kind
	_, err := s.interact(ctx, discord.ComponentInteractionType, msg.App, msg.ChannelID, data,
		map[string]any{"message_id": msg.ID.String(), "message_flags": msg.Flags})
	return err
}

var selectTypes = map[backend.FieldKind]discord.ComponentType{
	backend.FieldChoice: discord.StringSelectComponentType, backend.FieldUser: discord.UserSelectComponentType,
	backend.FieldRole: discord.RoleSelectComponentType, backend.FieldMentionable: discord.MentionableSelectComponentType,
	backend.FieldChannel: discord.ChannelSelectComponentType,
}

func componentEmoji(e *discord.ComponentEmoji) backend.Emoji {
	if e == nil {
		return backend.Emoji{}
	}
	return backend.Emoji{ID: idOf(e.ID), Name: e.Name, Animated: e.Animated}
}

// componentsOf converts a message's components.
func componentsOf[T discord.Component](list []T) []backend.Component {
	var out []backend.Component
	for _, c := range list {
		out = append(out, component(c))
	}
	return out
}

func component(c discord.Component) backend.Component {
	if field, disabled, ok := selectField(c); ok {
		return backend.Component{Kind: backend.ComponentSelect, CustomID: field.ID, Field: field, Disabled: disabled}
	}
	switch c := c.(type) {
	case *discord.ActionRowComponent:
		return backend.Component{Kind: backend.ComponentRow, Items: componentsOf(*c)}
	case *discord.ButtonComponent:
		out := backend.Component{
			Kind: backend.ComponentButton, CustomID: string(c.CustomID), Label: c.Label,
			Emoji: componentEmoji(c.Emoji), Disabled: c.Disabled, URL: string(c.LinkURL()),
		}
		switch c.Style {
		case discord.PrimaryButtonStyle():
			out.Style = backend.ButtonPrimary
		case discord.SuccessButtonStyle():
			out.Style = backend.ButtonSuccess
		case discord.DangerButtonStyle():
			out.Style = backend.ButtonDanger
		case discord.PremiumButtonStyle():
			out.Style = backend.ButtonPremium
		}
		if out.URL != "" {
			out.Style = backend.ButtonLink
		}
		return out
	case *discord.TextDisplayComponent:
		return backend.Component{Kind: backend.ComponentText, Text: c.Content}
	case *discord.SectionComponent:
		out := backend.Component{Kind: backend.ComponentSection, Items: componentsOf(c.Components)}
		if c.Accessory != nil {
			out.Side = []backend.Component{component(c.Accessory)}
		}
		return out
	case *discord.ThumbnailComponent:
		return backend.Component{Kind: backend.ComponentMedia, Files: []backend.Attachment{media(c.Media, c.Description, c.Spoiler)}}
	case *discord.MediaGalleryComponent:
		out := backend.Component{Kind: backend.ComponentMedia}
		for _, item := range c.Items {
			out.Files = append(out.Files, media(item.Media, item.Description, item.Spoiler))
		}
		return out
	case *discord.FileComponent:
		file := media(c.File, c.Name, c.Spoiler)
		file.Size, file.Picture, file.Video = int64(c.Size), backend.Picture{}, false
		return backend.Component{Kind: backend.ComponentFile, Files: []backend.Attachment{file}}
	case *discord.SeparatorComponent:
		return backend.Component{Kind: backend.ComponentSeparator, Line: c.Divider, Wide: c.Spacing == discord.SeparatorComponentSpacingLargePadding}
	case *discord.CheckpointCardComponent:
		return checkpoint(c.Data)
	case *discord.ContainerComponent:
		return backend.Component{
			Kind: backend.ComponentContainer, Items: componentsOf(c.Components),
			Color: uint32(max(c.AccentColor, 0)) & 0xffffff, Spoiler: c.Spoiler,
		}
	}
	return backend.Component{}
}

func media(m discord.UnfurledMediaitem, name string, spoiler bool) backend.Attachment {
	out := attachment(discord.Attachment{
		Filename: name, URL: m.URL, Proxy: cmp.Or(m.ProxyURL, m.URL), ContentType: m.ContentType,
		Width: uint(m.Width), Height: uint(m.Height),
	})
	out.Spoiler = spoiler
	return out
}

// atLeastOne is how many may be chosen, where Discord's word for one of
// one is nothing.
func atLeastOne(limits [2]int) (int, int) {
	if limits == [2]int{} {
		return 1, 1
	}
	return limits[0], limits[1]
}

func ids[T ~uint64](list []T) []string {
	var out []string
	for _, id := range list {
		out = append(out, strconv.FormatUint(uint64(id), 10))
	}
	return out
}

// selectField is what a menu asks for, if c is one.
func selectField(c discord.Component) (field backend.Field, disabled, ok bool) {
	var limits [2]int
	switch c := c.(type) {
	case *discord.StringSelectComponent:
		field = backend.Field{ID: string(c.CustomID), Kind: backend.FieldChoice, Placeholder: c.Placeholder, Required: c.Required}
		for _, o := range c.Options {
			field.Choices = append(field.Choices, backend.Choice{Label: o.Label, Value: o.Value, Description: o.Description, Emoji: componentEmoji(o.Emoji)})
			if o.Default {
				field.Values = append(field.Values, o.Value)
			}
		}
		limits, disabled = c.ValueLimits, c.Disabled
	case *discord.UserSelectComponent:
		field = backend.Field{ID: string(c.CustomID), Kind: backend.FieldUser, Placeholder: c.Placeholder, Required: c.Required, Values: ids(c.DefaultUsers)}
		limits, disabled = c.ValueLimits, c.Disabled
	case *discord.RoleSelectComponent:
		field = backend.Field{ID: string(c.CustomID), Kind: backend.FieldRole, Placeholder: c.Placeholder, Required: c.Required, Values: ids(c.DefaultRoles)}
		limits, disabled = c.ValueLimits, c.Disabled
	case *discord.MentionableSelectComponent:
		field = backend.Field{ID: string(c.CustomID), Kind: backend.FieldMentionable, Placeholder: c.Placeholder, Required: c.Required}
		limits, disabled = c.ValueLimits, c.Disabled
	case *discord.ChannelSelectComponent:
		field = backend.Field{ID: string(c.CustomID), Kind: backend.FieldChannel, Placeholder: c.Placeholder, Required: c.Required, Values: ids(c.DefaultChannels)}
		for _, t := range c.ChannelTypes {
			field.ChannelKinds = append(field.ChannelKinds, kindOf(t))
		}
		limits, disabled = c.ValueLimits, c.Disabled
	default:
		return backend.Field{}, false, false
	}
	field.Min, field.Max = atLeastOne(limits)
	return field, disabled, true
}

// form converts a form's questions.
func form(ev *gateway.InteractionModalCreateEvent) backend.Form {
	out := backend.Form{ID: backend.ID(ev.ID), Title: ev.Title, App: ev.Application.Name}
	for _, c := range ev.Components {
		switch c := c.(type) {
		case *discord.ActionRowComponent:
			for _, item := range *c {
				out.Fields = append(out.Fields, question(item))
			}
		case *discord.LabelComponent:
			f := question(c.Component)
			f.Label, f.Description = c.Label, c.Description
			out.Fields = append(out.Fields, f)
		case *discord.TextDisplayComponent:
			out.Fields = append(out.Fields, backend.Field{Kind: backend.FieldNote, Label: c.Content})
		}
	}
	return out
}

// question is what one component of a form asks for.
func question(c discord.Component) backend.Field {
	if f, _, ok := selectField(c); ok {
		return f
	}
	switch c := c.(type) {
	case *discord.TextInputComponent:
		f := backend.Field{
			ID: string(c.CustomID), Kind: backend.FieldText, Label: c.Label, Placeholder: c.Placeholder, Required: c.Required,
			Lines: c.Style == discord.TextInputParagraphStyle, MaxLength: c.LengthLimits[1],
		}
		if c.Value != "" {
			f.Values = []string{c.Value}
		}
		return f
	case *discord.RadioGroupComponent:
		f := backend.Field{ID: string(c.CustomID), Kind: backend.FieldChoice, Required: c.Required, Max: 1}
		for _, o := range c.Options {
			f.Choices = append(f.Choices, backend.Choice{Label: o.Label, Value: o.Value, Description: o.Description})
			if o.Default {
				f.Values = []string{o.Value}
			}
		}
		return f
	case *discord.CheckboxGroupComponent:
		f := backend.Field{ID: string(c.CustomID), Kind: backend.FieldChoice, Required: c.Required}
		f.Min, f.Max = atLeastOne(c.ValueLimits)
		for _, o := range c.Options {
			f.Choices = append(f.Choices, backend.Choice{Label: o.Label, Value: o.Value, Description: o.Description})
			if o.Default {
				f.Values = append(f.Values, o.Value)
			}
		}
		return f
	case *discord.CheckboxComponent:
		return backend.Field{ID: string(c.CustomID), Kind: backend.FieldBool, Values: []string{strconv.FormatBool(c.Default)}}
	case *discord.FileUploadComponent:
		return backend.Field{ID: string(c.CustomID), Kind: backend.FieldFile, Required: c.Required}
	}
	return backend.Field{Kind: backend.FieldNote, Label: "(ggdiko cannot show this question)"}
}

func (s *Session) SubmitForm(ctx context.Context, f backend.Form, answers backend.Answers) error {
	s.mu.Lock()
	ev := s.forms[f.ID]
	s.mu.Unlock()
	if ev == nil {
		return errors.New("this form is no longer open")
	}
	var components []any
	for _, c := range ev.Components {
		switch c := c.(type) {
		case *discord.ActionRowComponent:
			var items []any
			for _, item := range *c {
				items = append(items, reply(item, answers))
			}
			components = append(components, map[string]any{"type": c.Type(), "components": items})
		case *discord.LabelComponent:
			components = append(components, map[string]any{"type": c.Type(), "component": reply(c.Component, answers)})
		}
	}
	_, err := s.interact(ctx, discord.ModalInteractionType, backend.ID(ev.Application.ID), backend.ID(ev.ChannelID),
		map[string]any{"id": ev.ID.String(), "custom_id": ev.CustomID, "components": components}, nil)
	if err == nil {
		s.mu.Lock()
		delete(s.forms, f.ID)
		s.mu.Unlock()
	}
	return err
}

// reply is the answer to one component of a form.
func reply(c discord.Component, answers backend.Answers) map[string]any {
	id := question(c).ID
	values := append([]string{}, answers[id]...)
	first := strings.Join(values[:min(len(values), 1)], "")
	out := map[string]any{"type": c.Type(), "custom_id": id}
	switch c.(type) {
	case *discord.TextInputComponent:
		out["value"] = first
	case *discord.RadioGroupComponent:
		out["value"] = nil
		if first != "" {
			out["value"] = first
		}
	case *discord.CheckboxComponent:
		out["value"] = first == "true"
	default:
		out["values"] = values
	}
	return out
}

func (s *Session) Roles(guild backend.ID) []backend.Role {
	roles, _ := s.state.Cabinet.Roles(discord.GuildID(guild))
	held := make([]discord.RoleID, len(roles))
	for i, r := range roles {
		held[i] = r.ID
	}
	return s.heldRoles(discord.GuildID(guild), slices.DeleteFunc(held, func(id discord.RoleID) bool {
		return backend.ID(id) == guild // @everyone
	}))
}

package fake

import (
	"context"
	"slices"
	"strings"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// Interaction is something the account did with a bot.
type Interaction struct {
	// Name is the custom ID of what was pressed, the command that was run
	// with its slash, or the title of the form that was filled in.
	Name    string
	Values  []string
	Answers backend.Answers
}

// Interactions are what the account did with bots, the first one first.
func (s *Session) Interactions() []Interaction {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.interactions)
}

// SetCommands sets the commands every channel of a guild has.
func (s *Session) SetCommands(guild backend.ID, commands ...backend.Command) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.commands[guild] = commands
}

// PutRoles sets the roles of a guild, the highest first.
func (s *Session) PutRoles(guild backend.ID, roles ...backend.Role) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.roles[guild] = roles
}

// SetForm has a button open a form.
func (s *Session) SetForm(customID string, f backend.Form) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.forms[customID] = f
}

func (s *Session) Roles(guild backend.ID) []backend.Role {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.roles[guild])
}

func (s *Session) guildOf(channel backend.ID) backend.ID {
	for guild, chs := range s.channels {
		if slices.ContainsFunc(chs, func(c backend.Channel) bool { return c.ID == channel }) {
			return guild
		}
	}
	return backend.Home
}

func (s *Session) Commands(ctx context.Context, channel backend.ID) ([]backend.Command, error) {
	if err := s.wait(ctx); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.commands[s.guildOf(channel)]), s.SendErr
}

// interacted notes an interaction, or says why it fails.
func (s *Session) interacted(ctx context.Context, i Interaction) error {
	if err := s.wait(ctx); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.SendErr != nil {
		return s.SendErr
	}
	s.interactions = append(s.interactions, i)
	return nil
}

func (s *Session) Interact(ctx context.Context, msg backend.Message, c backend.Component, values []string) error {
	if err := s.interacted(ctx, Interaction{Name: c.CustomID, Values: values}); err != nil {
		return err
	}
	s.mu.Lock()
	form, opens := s.forms[c.CustomID]
	s.mu.Unlock()
	if opens {
		s.emit(backend.FormOpened{Form: form})
		return nil
	}
	text := "You pressed " + c.Label + "."
	if c.Kind == backend.ComponentSelect {
		text = "You chose " + strings.Join(values, ", ") + "."
	}
	s.Receive(msg.ChannelID, backend.Message{Author: msg.Author, App: msg.App, Private: true, Content: text})
	return nil
}

func (s *Session) SubmitForm(ctx context.Context, f backend.Form, answers backend.Answers) error {
	return s.interacted(ctx, Interaction{Name: f.Title, Answers: answers})
}

func (s *Session) RunOnMessage(ctx context.Context, msg backend.Message, c backend.Command) error {
	return s.interacted(ctx, Interaction{Name: c.Name, Values: []string{msg.ID.String()}})
}

func (s *Session) RunCommand(ctx context.Context, channel backend.ID, c backend.Command, answers backend.Answers) error {
	if err := s.interacted(ctx, Interaction{Name: "/" + c.Name, Answers: answers}); err != nil {
		return err
	}
	text := "Done."
	for _, f := range c.Fields {
		if a := answers[f.ID]; len(a) > 0 {
			text += "\n" + f.Label + ": " + strings.Join(a, ", ")
		}
	}
	s.Receive(channel, backend.Message{
		Author: DemoBot, App: DemoBot.ID, Content: text, Used: backend.CommandUse{User: s.Me(), Command: c.Name},
	})
	return nil
}

// Complete offers what begins with what is typed among a few teas.
func (s *Session) Complete(ctx context.Context, _ backend.ID, _ backend.Command, answers backend.Answers, field string) ([]backend.Choice, error) {
	if err := s.wait(ctx); err != nil {
		return nil, err
	}
	var out []backend.Choice
	for _, name := range []string{"Assam", "Darjeeling", "Earl Grey", "Genmaicha", "Gyokuro"} {
		if strings.HasPrefix(strings.ToLower(name), strings.ToLower(strings.Join(answers[field], ""))) {
			out = append(out, backend.Choice{Label: name, Value: "tea-" + strings.ToLower(strings.Fields(name)[0])})
		}
	}
	return out, nil
}

// seedBots gives the demo a bot to try: messages with buttons and menus,
// commands and a form.
func seedBots(s *Session, say func(backend.Message)) {
	s.PutRoles(DemoGuild, backend.Role{ID: 7, Name: "maintainers", Color: 0x3498db, Hoist: true, Below: true, Permissions: backend.MayManageChannels | backend.MayKick}, backend.Role{ID: 8, Name: "tea club", Color: 0x3ba5d9, Color2: 0xf47fff | 1<<24, Icon: "\U0001F375", Mentionable: true, Below: true})
	button := func(id, label string, style backend.ButtonStyle) backend.Component {
		return backend.Component{Kind: backend.ComponentButton, CustomID: id, Label: label, Style: style}
	}
	row := func(items ...backend.Component) backend.Component {
		return backend.Component{Kind: backend.ComponentRow, Items: items}
	}
	menu := func(f backend.Field) backend.Component {
		return backend.Component{Kind: backend.ComponentSelect, CustomID: f.ID, Field: f}
	}
	text := func(t string) backend.Component { return backend.Component{Kind: backend.ComponentText, Text: t} }

	full := button("full", "Full", backend.ButtonSecondary)
	full.Disabled = true
	docs := button("", "Rules", backend.ButtonLink)
	docs.URL = "https://example.com/rules"
	join := button("join", "Join", backend.ButtonPrimary)
	join.Emoji = backend.Emoji{Name: "\U0001F375"}
	say(backend.Message{
		Author: DemoBot, App: DemoBot.ID, Content: "**Tea at four.** Who is coming?",
		Used: backend.CommandUse{User: DemoFriend, Command: "event"},
		Components: []backend.Component{
			row(join, button("maybe", "Maybe", backend.ButtonSecondary), button("accept", "Bring cake", backend.ButtonSuccess),
				button("decline", "Decline", backend.ButtonDanger), full, docs),
			row(menu(backend.Field{ID: "tea", Kind: backend.FieldChoice, Placeholder: "Pick a tea", Min: 1, Max: 1, Choices: []backend.Choice{
				{Label: "Assam", Value: "assam", Description: "Strong"}, {Label: "Sencha", Value: "sencha", Description: "Green"}}})),
			row(menu(backend.Field{ID: "guests", Kind: backend.FieldUser, Placeholder: "Bring someone", Min: 1, Max: 3})),
		},
	})
	say(backend.Message{Author: DemoBot, App: DemoBot.ID, Components: []backend.Component{{
		Kind: backend.ComponentContainer, Color: 0x57f287, Items: []backend.Component{
			{Kind: backend.ComponentSection, Items: []backend.Component{text("### Garden report\nThe mint is **out of control**, says <@101>.")},
				Side: []backend.Component{{Kind: backend.ComponentMedia, Files: []backend.Attachment{{
					Name: "garden", URL: "https://example.com/garden.png", Picture: backend.Picture{URL: "demo:forest", Width: 256, Height: 256}}}}}},
			{Kind: backend.ComponentSeparator, Line: true},
			{Kind: backend.ComponentSection, Items: []backend.Component{text("Seen something else? Try </remind:9002>.")},
				Side: []backend.Component{button("report", "Report", backend.ButtonSecondary)}},
		},
	}}, Mentions: []backend.Mention{{Kind: backend.MentionUser, ID: DemoFriend.ID, Name: DemoFriend.Name}}})

	s.SetForm("report", backend.Form{ID: 1, Title: "Garden report", App: DemoBot.Name, Fields: []backend.Field{
		{Kind: backend.FieldNote, Label: "Thank you for looking."},
		{ID: "what", Label: "What did you see?", Kind: backend.FieldText, Required: true, Placeholder: "A hedgehog", MaxLength: 40},
		{ID: "more", Label: "Tell us more", Kind: backend.FieldText, Lines: true},
		{ID: "where", Label: "Where?", Description: "All that apply", Kind: backend.FieldChoice, Min: 1, Max: 2, Choices: []backend.Choice{
			{Label: "Beds", Value: "beds"}, {Label: "Pond", Value: "pond"}}},
	}})
	s.SetCommands(DemoGuild,
		backend.Command{ID: 9001, Name: "tea", Description: "Put the kettle on", App: DemoBot.Name},
		backend.Command{ID: 9002, Name: "remind", Description: "Remind someone of something", App: DemoBot.Name, Fields: []backend.Field{
			{ID: "what", Label: "what", Description: "What to remind of", Kind: backend.FieldText, Required: true},
			{ID: "when", Label: "when", Description: "When", Kind: backend.FieldChoice, Required: true, Max: 1, Choices: []backend.Choice{
				{Label: "In an hour", Value: "1h"}, {Label: "Tomorrow", Value: "1d"}}},
			{ID: "who", Label: "who", Description: "You, unless you say who", Kind: backend.FieldUser, Max: 1},
		}},
		backend.Command{ID: 9003, Name: "brew add", Description: "Add a tea to the list", App: DemoBot.Name, Fields: []backend.Field{
			{ID: "name", Label: "name", Description: "Which tea", Kind: backend.FieldText, Required: true, Complete: true},
		}},
	)
}

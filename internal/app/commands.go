package app

import (
	"context"
	"slices"
	"strings"

	"github.com/ironpark/ggui"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// commandList is the commands of a channel, as far as they are known.
type commandList struct {
	channel backend.ID
	loading bool
	// list are those written in the composer, and onMessage those run on a
	// message from its menu. known is whether they were told of.
	list, onMessage []backend.Command
	known           bool
}

// loadCommands asks for the shown channel's commands, once a draft begins
// with a slash.
func (m *Model) loadCommands(u ggui.UI) {
	id := u.Peek(m.Channel)
	if now := u.Peek(m.Commands); now.channel == id && (now.loading || now.known) {
		return
	}
	u.Set(m.Commands, commandList{channel: id, loading: true})
	var list []backend.Command
	m.attempt(func(ctx context.Context, s backend.Session) (err error) {
		list, err = s.Commands(ctx, id)
		return err
	}, func(u ggui.UI, err error) {
		// Without them a slash is a plain message's, as on Discord.
		if u.Peek(m.Commands).channel == id {
			got := commandList{channel: id, known: err == nil}
			for _, c := range list {
				if c.OnMessage {
					got.onMessage = append(got.onMessage, c)
				} else {
					got.list = append(got.list, c)
				}
			}
			u.Set(m.Commands, got)
		}
	})
}

// isCommand reports whether a draft may be a command: Discord takes one
// only at the start of a message, on one line.
func isCommand(draft string) bool {
	return strings.HasPrefix(draft, "/") && !strings.Contains(draft, "\n")
}

// suggestCommands finds the commands a draft may be the start of.
func suggestCommands(draft string, commands []backend.Command) []Suggestion {
	query := strings.ToLower(draft[1:])
	var first, rest []Suggestion
	for i := range commands {
		c := &commands[i]
		name := strings.ToLower(c.Name)
		s := Suggestion{Text: "/" + c.Name, Token: "/" + c.Name, IconURL: c.AppIconURL, Detail: c.Description, Command: c}
		if c.App != "" {
			s.Detail += " (" + c.App + ")"
		}
		switch {
		case strings.HasPrefix(name, query):
			first = append(first, s)
		case strings.Contains(name, query):
			rest = append(rest, s)
		}
	}
	// The commands of an app stand together.
	out := append(first, rest...)
	place := map[string]int{}
	for i, s := range out {
		if _, ok := place[s.Command.App]; !ok {
			place[s.Command.App] = i
		}
	}
	slices.SortStableFunc(out, func(a, b Suggestion) int { return place[a.Command.App] - place[b.Command.App] })
	return out[:min(len(out), maxCommands)]
}

// maxCommands is how many commands the composer offers at once.
const maxCommands = 60

// commandIn is the command a draft names, the longest one that fits: of
// those with the same name the one that was picked.
func commandIn(draft string, commands []backend.Command, picked backend.Command) (backend.Command, bool) {
	draft = strings.TrimSpace(draft)
	if draft == "/"+picked.Name && slices.ContainsFunc(commands, func(c backend.Command) bool { return c.ID == picked.ID && c.Name == picked.Name }) {
		return picked, true
	}
	var best backend.Command
	for _, c := range commands {
		name := "/" + c.Name
		if (draft == name || len(c.Fields) > 0 && strings.HasPrefix(draft, name+" ")) && len(c.Name) > len(best.Name) {
			best = c
		}
	}
	return best, best.ID.Valid()
}

// StartCommand runs a command, once its fields are filled in if it has
// any.
func (m *Model) StartCommand(u ggui.UI, c backend.Command) {
	id := u.Peek(m.Channel)
	u.Set(m.Draft, "")
	u.Set(m.SendErr, "")
	run := func(ctx context.Context, s backend.Session, answers backend.Answers) error {
		return s.RunCommand(ctx, id, c, answers)
	}
	if len(c.Fields) == 0 {
		m.attempt(func(ctx context.Context, s backend.Session) error { return run(ctx, s, nil) }, func(u ggui.UI, err error) {
			if err != nil && u.Peek(m.Channel) == id {
				u.Set(m.SendErr, "/"+c.Name+": "+sentence(err))
			}
		})
		return
	}
	m.present(u, sheet{
		title: "/" + c.Name, note: c.Description, fields: c.Fields, button: "Run", submit: run,
		complete: func(ctx context.Context, s backend.Session, answers backend.Answers, field string) ([]backend.Choice, error) {
			return s.Complete(ctx, id, c, answers, field)
		},
	})
}

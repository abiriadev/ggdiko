package app

import (
	"context"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// completeDelay is how long typing pauses before a bot is asked to
// complete it.
const completeDelay = 300 * time.Millisecond

// attempt runs work apart from the UI and tells after how it went, unless
// the session has changed meanwhile.
func (m *Model) attempt(work func(context.Context, backend.Session) error, after func(ggui.UI, error)) {
	s := m.session
	if s == nil {
		return
	}
	m.port.Post(func(u ggui.UI) {
		u.Async(struct{}{}, func(ctx context.Context, _ struct{}) (struct{}, error) {
			ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
			defer cancel()
			return struct{}{}, work(ctx, s)
		}, func(u ggui.UI, _ struct{}, err error) {
			if m.session == s {
				after(u, err)
			}
		})
	})
}

// sentence is an error as it is told to the user.
func sentence(err error) string {
	text := err.Error()
	r, size := utf8.DecodeRuneInString(text)
	return string(unicode.ToUpper(r)) + strings.TrimSuffix(text[size:], ".") + "."
}

// sheet is a dialog that asks for the fields of a command, a form or a
// menu.
type sheet struct {
	title, note string
	fields      []backend.Field
	button      string
	submit      func(context.Context, backend.Session, backend.Answers) error
	// complete, if set, completes what is typed in a field.
	complete func(context.Context, backend.Session, backend.Answers, string) ([]backend.Choice, error)
	// after and extra are as a question's.
	after  ggui.Action
	extra  func(dismiss func()) []*ui.ButtonWidget
	danger bool
}

// filling is a sheet being filled in.
type filling struct {
	m     *Model
	sheet sheet
	// values are what is in each field, and picked the values behind the
	// completions that were taken, by field and label.
	values map[string]*ggui.StateValue[[]string]
	picked map[string]map[string]string
}

// answers are the fields that have something in them.
func (f *filling) answers(get func(*ggui.StateValue[[]string]) []string) backend.Answers {
	out := backend.Answers{}
	for id, state := range f.values {
		values := slices.DeleteFunc(slices.Clone(get(state)), func(v string) bool { return v == "" })
		for i, v := range values {
			if value, ok := f.picked[id][v]; ok {
				values[i] = value
			}
		}
		if len(values) > 0 {
			out[id] = values
		}
	}
	return out
}

// present shows a sheet.
func (m *Model) present(u ggui.UI, sh sheet) {
	f := &filling{m: m, sheet: sh, values: map[string]*ggui.StateValue[[]string]{}, picked: map[string]map[string]string{}}
	var parts []ggui.Widget
	// A file can only be asked for in vain: one that may be left out is.
	sh.fields = slices.DeleteFunc(slices.Clone(sh.fields), func(field backend.Field) bool {
		return field.Kind == backend.FieldFile && !field.Required
	})
	for _, field := range sh.fields {
		if field.Kind != backend.FieldNote {
			f.values[field.ID] = ggui.State(slices.Clone(field.Values)).WithEqual(slices.Equal[[]string])
		}
	}
	for _, field := range sh.fields {
		parts = append(parts, f.field(u, field))
	}
	m.ask(u, question{
		title: sh.title, note: sh.note, body: widget.Column(parts...).Gap(20).Stretch(), button: sh.button, after: sh.after, extra: sh.extra, danger: sh.danger,
		held: func(r ggui.Read) bool {
			answers := f.answers(func(s *ggui.StateValue[[]string]) []string { return r.Get(s) })
			_, missing := backend.Missing(sh.fields, answers)
			return missing || !enough(sh.fields, answers)
		},
		submit: func(u ggui.UI) func(context.Context, backend.Session) error {
			answers := f.answers(func(s *ggui.StateValue[[]string]) []string { return u.Peek(s) })
			return func(ctx context.Context, s backend.Session) error { return sh.submit(ctx, s, answers) }
		},
	})
}

// question is a dialog with something to fill in and a button that sends
// it off.
type question struct {
	title, note string
	// body scrolls when it is taller than there is room.
	body   ggui.Widget
	width  float64
	button string
	// held is whether there is nothing to send yet.
	held func(ggui.Read) bool
	// submit reads what was filled in and returns the work.
	submit func(ggui.UI) func(context.Context, backend.Session) error
	// after, if set, runs once it went well.
	after ggui.Action
	// extra, if set, are more buttons, given a way to close the dialog.
	extra func(dismiss func()) []*ui.ButtonWidget
	// danger colors the button as one to think twice about.
	danger bool
}

// ask shows a question. It stays until it was taken, with what went wrong
// if it was not.
func (m *Model) ask(u ggui.UI, q question) {
	busy, failed := ggui.State(false), ggui.State("")
	problem := ggui.View(failed, func(text string) ggui.Widget {
		if text == "" {
			return ggui.Empty()
		}
		return widget.Padding(widget.Text(text).Style(plain18).Color(theme.Destructive), 8, 0, 0, 0)
	})
	d := modal{title: q.title, width: max(q.width, 480), body: widget.Column(q.body, problem).Stretch()}
	if q.note != "" {
		d.under = widget.Text(q.note).Size(16).LineHeight(1.25).Color(subtleColor)
	}
	held := ggui.Derived(func(r ggui.Read) bool { return r.Get(busy) || q.held(r) })
	var dialog ggui.OverlayHandle
	send := func(u ggui.UI) {
		work := q.submit(u)
		u.Set(busy, true)
		u.Set(failed, "")
		m.attempt(work, func(u ggui.UI, err error) {
			u.Set(busy, false)
			if err != nil {
				u.Set(failed, sentence(err))
				return
			}
			dialog.Dismiss()
			if q.after != nil {
				q.after(u)
			}
		})
	}
	d.buttons = []*ui.ButtonWidget{ui.Button("Cancel", func(ggui.UI) { dialog.Dismiss() }).Secondary()}
	if q.extra != nil {
		d.buttons = append(d.buttons, q.extra(func() { dialog.Dismiss() })...)
	}
	button := ui.Button(q.button, send).BindDisabled(held)
	if q.danger {
		button = button.Destructive()
	}
	d.buttons = append(d.buttons, button)
	dialog = d.show(u)
}

// enough reports whether each field that was answered with several values
// has as many as it asks for.
func enough(fields []backend.Field, answers backend.Answers) bool {
	return !slices.ContainsFunc(fields, func(f backend.Field) bool {
		n := len(answers[f.ID])
		return f.Several() && (n > f.Max || n < f.Min && (f.Required || n > 0))
	})
}

func (f *filling) field(u ggui.UI, field backend.Field) ggui.Widget {
	if field.Kind == backend.FieldNote {
		return markupBlocks(&bodyBuilder{m: f.m}, field.Label)
	}
	name := field.Label
	if name == "" {
		name = f.sheet.title
	}
	input := f.input(u, field, name)
	if field.Label == "" {
		return input
	}
	var offers ggui.Widget
	if field.Complete && f.sheet.complete != nil {
		offers = f.offers(field)
	}
	head := ggui.Widget(fieldLabel(field.Label))
	if field.Required {
		head = needed(field.Label)
	}
	parts := []ggui.Widget{head}
	if field.Description != "" {
		parts = []ggui.Widget{widget.Column(head, widget.Text(field.Description).Style(plain18).Color(subtleColor)).Gap(4).Stretch()}
	}
	if field.Lines {
		input = bodyText(input)
	} else {
		input = tallSelect(input)
	}
	parts = append(parts, input)
	if offers != nil {
		parts = append(parts, offers)
	}
	return widget.Column(parts...).Gap(8).Stretch()
}

// one is the first of several values, as a single one.
func one(values *ggui.StateValue[[]string]) ggui.Binding[string] {
	return ggui.Bind(func(r ggui.Read) string { return strings.Join(r.Get(values)[:min(1, len(r.Get(values)))], "") },
		func(u ggui.UI, v string) {
			if v == "" {
				u.Set(values, nil)
				return
			}
			u.Set(values, []string{v})
		})
}

func choiceValues(choices []backend.Choice) []string {
	out := make([]string, len(choices))
	for i, c := range choices {
		out[i] = c.Value
	}
	return out
}

// choiceLabel names a choice by its value, with its note.
func choiceLabel(choices []backend.Choice) func(string) string {
	return func(value string) string {
		for _, c := range choices {
			if c.Value != value {
				continue
			}
			label := c.Label
			if c.Emoji.Name != "" && !c.Emoji.ID.Valid() {
				label = c.Emoji.Name + " " + label
			}
			if c.Description != "" {
				label += " - " + c.Description
			}
			return label
		}
		return value
	}
}

func (f *filling) input(u ggui.UI, field backend.Field, name string) ggui.Widget {
	values := f.values[field.ID]
	placeholder := field.Placeholder
	switch field.Kind {
	case backend.FieldFile:
		return ui.Caption("ggdiko cannot send files to apps yet.")
	case backend.FieldBool:
		options := []string{"true", "false"}
		if !field.Required && len(field.Values) == 0 {
			options = append([]string{""}, options...)
		}
		return ui.Select(one(values)).Options(options).Name(name).Placeholder("Choose").Format(func(v string) string {
			return map[string]string{"true": "Yes", "false": "No", "": "Not set"}[v]
		})
	case backend.FieldText, backend.FieldInteger, backend.FieldNumber:
		text := ui.TextField(one(values)).Name(name).Placeholder(placeholder)
		if field.MaxLength > 0 {
			text = text.Filter(func(s string) string { return cutTo(s, field.MaxLength) })
		}
		if field.Lines {
			return litField(100, text.Lines(4).Ghost())
		}
		return lineField(text)
	}
	choices := field.Choices
	if field.Kind != backend.FieldChoice {
		choices = f.m.known(u, field)
	}
	if placeholder == "" {
		placeholder = "Choose"
	}
	if field.Several() {
		return ui.ComboboxMultiple(values).Options(choiceValues(choices)).Format(choiceLabel(choices)).Name(name).Placeholder(placeholder)
	}
	if field.Kind == backend.FieldChoice {
		options := choiceValues(choices)
		if !field.Required {
			options = append([]string{""}, options...)
		}
		named := choiceLabel(choices)
		return ui.Select(one(values)).Options(options).Name(name).Placeholder(placeholder).Format(func(v string) string {
			if v == "" {
				return "Not set"
			}
			return named(v)
		})
	}
	box := ui.Combobox(one(values)).Options(choiceValues(choices)).Format(choiceLabel(choices)).Name(name).Placeholder(placeholder)
	if !field.Required {
		box = box.ClearButton(true).ClearTo("")
	}
	return box
}

// known are the accounts, roles or channels of the shown server that the
// client knows, to choose from.
func (m *Model) known(u ggui.UI, field backend.Field) []backend.Choice {
	var out []backend.Choice
	if field.Kind == backend.FieldUser || field.Kind == backend.FieldMentionable {
		seen := map[backend.ID]bool{}
		for _, who := range append(people(u.Peek(m.Members), u.Peek(m.Messages)), u.Peek(m.Me)) {
			if who.ID.Valid() && !seen[who.ID] {
				seen[who.ID] = true
				out = append(out, backend.Choice{Label: "@" + who.Name, Value: who.ID.String(), Description: who.Username})
			}
		}
	}
	if (field.Kind == backend.FieldRole || field.Kind == backend.FieldMentionable) && m.session != nil {
		for _, role := range m.session.Roles(u.Peek(m.Guild)) {
			out = append(out, backend.Choice{Label: "@" + role.Name, Value: role.ID.String(), Description: "role"})
		}
	}
	if field.Kind == backend.FieldChannel {
		for _, c := range u.Peek(m.Channels) {
			if len(field.ChannelKinds) == 0 || slices.Contains(field.ChannelKinds, c.Kind) {
				out = append(out, backend.Choice{Label: c.Title(), Value: c.ID.String()})
			}
		}
	}
	return out
}

// offers are what the bot offers for what is typed in a text field.
func (f *filling) offers(field backend.Field) ggui.Widget {
	offers := ggui.State([]backend.Choice(nil)).WithEqual(slices.Equal[[]backend.Choice])
	values := f.values[field.ID]
	f.picked[field.ID] = map[string]string{}
	return ggui.Component(func(b ggui.Build) ggui.Widget {
		asked := 0
		b.Watch(ggui.Debounced(values, completeDelay), func(u ggui.UI, now []string) ggui.Cleanup {
			asked++
			turn := asked
			if len(now) > 0 && f.picked[field.ID][now[0]] != "" {
				u.Set(offers, nil) // it was just taken
				return nil
			}
			answers := f.answers(func(s *ggui.StateValue[[]string]) []string { return u.Peek(s) })
			var got []backend.Choice
			f.m.attempt(func(ctx context.Context, s backend.Session) (err error) {
				got, err = f.sheet.complete(ctx, s, answers, field.ID)
				return err
			}, func(u ggui.UI, err error) {
				// An answer to what was typed before is of no use, and a
				// bot that has none leaves the field as it is.
				if err == nil && turn == asked {
					u.Set(offers, got[:min(len(got), maxSuggestions)])
				}
			})
			return nil
		})
		return ggui.View(offers, func(list []backend.Choice) ggui.Widget {
			rows := make([]ggui.Widget, len(list))
			for i, c := range list {
				rows[i] = ui.Button(c.Label, func(u ggui.UI) {
					f.picked[field.ID][c.Label] = c.Value
					u.Set(values, []string{c.Label})
					u.Set(offers, nil)
				}).Outline().Size(ui.ButtonSmall).Name("Use " + c.Label)
			}
			return widget.Wrap(rows...).Gap(6).RunGap(6)
		})
	})
}

// openForm shows the form a bot asked to fill in.
func (m *Model) openForm(u ggui.UI, form backend.Form) {
	m.present(u, sheet{
		title: form.Title, note: "This goes to " + cmp(form.App, "the app") + ". Do not share passwords or other secrets.",
		fields: form.Fields, button: "Submit",
		submit: func(ctx context.Context, s backend.Session, answers backend.Answers) error {
			return s.SubmitForm(ctx, form, answers)
		},
	})
}

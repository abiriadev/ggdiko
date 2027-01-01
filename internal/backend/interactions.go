package backend

import (
	"errors"
	"reflect"
	"slices"
	"strings"
)

// ComponentKind says what a Component is.
type ComponentKind int

const (
	// ComponentUnknown is one the client has no way to show.
	ComponentUnknown ComponentKind = iota
	// ComponentRow puts its Items side by side.
	ComponentRow
	ComponentButton
	// ComponentSelect is a menu to choose from, as its Field says.
	ComponentSelect
	ComponentText
	// ComponentSection is its Items with the Side beside them.
	ComponentSection
	ComponentMedia
	ComponentFile
	ComponentSeparator
	// ComponentContainer is a card around its Items.
	ComponentContainer
	// ComponentCheckpoint is the card of someone's year on Discord.
	ComponentCheckpoint
)

// ButtonStyle is how a bot asks a button to look.
type ButtonStyle int

const (
	ButtonSecondary ButtonStyle = iota
	ButtonPrimary
	ButtonSuccess
	ButtonDanger
	// ButtonLink opens the button's URL in place of telling the bot.
	ButtonLink
	// ButtonPremium sells something, which the client does not.
	ButtonPremium
)

// Component is a part of a bot's message: something to press, or a piece
// of its layout.
type Component struct {
	Kind ComponentKind
	// CustomID is what the bot knows a button or a menu by.
	CustomID string
	Label    string
	Emoji    Emoji
	Style    ButtonStyle
	URL      string
	Disabled bool
	// Field is what a menu asks for.
	Field Field
	Text  string
	Items []Component
	// Side holds the one button or picture beside a section, if any.
	Side []Component
	// Files are the pictures of a gallery, or the one file.
	Files []Attachment
	// Color is a container's accent as 0xRRGGBB, or 0 for none.
	Color   uint32
	Spoiler bool
	// Line is whether a separator draws one, and Wide whether it leaves
	// more room.
	Line, Wide bool
	Checkpoint *Checkpoint
}

// Checkpoint is the recap of someone's year that Discord makes a card of.
type Checkpoint struct {
	// Palette is the number of its colors, which for a card of 2025 is that
	// of its picture.
	Palette int
	// Old is what only a card of 2025 has, which shows its Stats another way.
	Old *CheckpointOld
	// Figure is the addresses of the pictures that lie on each other, the
	// lowest first, or none.
	Figure []string
	// Stats is nil on a card of the figure alone.
	Stats *CheckpointStats
}

// CheckpointOld is the picture on a card of 2025, what lies behind it, and
// how much Discord was used, with how many tenths of all used it less.
type CheckpointOld struct {
	Picture, Texture string
	Level, Tenths    int
}

// CheckpointStats is what was done in that year.
type CheckpointStats struct {
	VoiceMinutes, Messages, Emojis, DaysPlayed int
	// Server and Game are the names of the ones spent the most time in, or
	// "", and ServerDays how many days the first was.
	ServerID           ID
	Server, ServerIcon string
	ServerDays         int
	Game, GameIcon     string
	// Emoji is the one sent the most, if any.
	Emoji Emoji
}

// Equal reports whether two components show the same.
func (c Component) Equal(o Component) bool { return reflect.DeepEqual(c, o) }

// Text is what the message says: its content, or for a message laid out
// with components what is written in them.
func (m Message) Text() string {
	if m.Content != "" {
		return m.Content
	}
	return TextOf(m.Components)
}

// TextOf is what is written in components, a line for each.
func TextOf(components []Component) string {
	var parts []string
	for _, c := range components {
		if c.Kind == ComponentText {
			parts = append(parts, c.Text)
		} else if text := TextOf(c.Items); text != "" {
			parts = append(parts, text)
		}
	}
	return strings.Join(parts, "\n")
}

// FieldKind says what a Field takes.
type FieldKind int

const (
	FieldText FieldKind = iota
	FieldInteger
	FieldNumber
	// FieldBool takes "true" or "false".
	FieldBool
	// FieldChoice takes the values of its Choices.
	FieldChoice
	// The next ones take IDs.
	FieldUser
	FieldRole
	FieldMentionable // an account or a role
	FieldChannel
	// FieldFile takes a file, which the client cannot send.
	FieldFile
	// FieldNote takes nothing: its Label is there to read.
	FieldNote
)

// Choice is something to choose in a Field.
type Choice struct {
	Label, Value, Description string
	Emoji                     Emoji
}

// Field is something a bot asks for: an option of a command, a question of
// a form, or the menu of a message.
type Field struct {
	// ID is what the answer goes by.
	ID          string
	Label       string
	Description string
	Kind        FieldKind
	Required    bool
	Placeholder string
	// Values are the answer to begin with.
	Values  []string
	Choices []Choice
	// Min and Max are how many may be chosen, where Max over 1 allows
	// several.
	Min, Max int
	// MaxLength is how long a text may be, or 0 for any length.
	MaxLength int
	// Lines is whether a text may have several.
	Lines bool
	// Complete is whether the bot offers completions as one types.
	Complete bool
	// ChannelKinds, if any, are the kinds of channel to choose from.
	ChannelKinds []ChannelKind
}

// Several reports whether the field takes more than one value.
func (f Field) Several() bool { return f.Max > 1 }

// Answers are what was put in fields, by their IDs. A field left alone has
// no entry.
type Answers map[string][]string

// Command is something a bot does when asked with a slash and its name.
type Command struct {
	ID ID
	// Name has the names of a subcommand after the command's: "tag add".
	Name        string
	Description string
	App         string
	AppIconURL  string
	Fields      []Field
	// OnMessage is true for one that is run on a message, from the
	// message's menu, rather than written in the composer.
	OnMessage bool
}

// Missing is the first field that must have an answer and has none.
func Missing(fields []Field, answers Answers) (Field, bool) {
	i := slices.IndexFunc(fields, func(f Field) bool {
		return f.Required && f.Kind != FieldNote && strings.TrimSpace(strings.Join(answers[f.ID], "")) == ""
	})
	if i < 0 {
		return Field{}, false
	}
	return fields[i], true
}

// CommandUse is who asked a bot for the message, and with which command.
type CommandUse struct {
	User    User
	Command string
}

// Form is a set of questions a bot asks in a window of its own.
type Form struct {
	ID     ID
	Title  string
	App    string
	Fields []Field
}

// FormOpened says a bot answered what the account did with a form.
type FormOpened struct{ Form Form }

func (FormOpened) event() {}

var (
	// ErrNoAnswer is a bot that did not answer in time.
	ErrNoAnswer = errors.New("the app did not respond")
	// ErrInteraction is a bot, or Discord, that could not do it.
	ErrInteraction = errors.New("this interaction failed")
	// ErrActivity is a bot that answered by opening an activity.
	ErrActivity = errors.New("this opens an activity, which ggdiko cannot show")
)

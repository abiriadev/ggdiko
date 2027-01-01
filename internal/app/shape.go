package app

import (
	"os"
	"slices"
	"strings"
	"sync/atomic"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// Density is how much room the client's parts leave around themselves.
type Density string

const (
	DensityCompact  Density = "compact"
	DensityDefault  Density = "default"
	DensitySpacious Density = "spacious"
)

// densities are the densities in the order Discord offers them.
var densities = []Density{DensityCompact, DensityDefault, DensitySpacious}

// String is the density's name as Discord has it.
func (d Density) String() string {
	switch d {
	case DensityCompact:
		return "Compact"
	case DensitySpacious:
		return "Spacious"
	}
	return "Default"
}

// Shape is the choices about the client's appearance that change how it is
// laid out, where a theme only changes its colors. The client is built
// again when one changes.
type Shape struct {
	Density Density
	// Compact puts each message on a line with its time and its author,
	// without pictures; CompactAvatars brings small ones back.
	Compact        bool
	CompactAvatars bool
	// FontSize is the size of what is said in a chat.
	FontSize float64
	// GroupGap is the room between one author's run of messages and the
	// next.
	GroupGap float64
	// Hour24 writes times on a clock of 24 hours and Hour12 on one of 12.
	// With neither, it is the clock of the place the computer is set to.
	Hour24, Hour12 bool
	// SendButton shows a button that sends, beside the composer.
	SendButton bool
	// PlainNames leaves the colors of roles out of names, and RoleDots
	// then shows them as dots beside the names.
	PlainNames bool
	RoleDots   bool
	// OpenSpoilers shows what is marked as a spoiler without a tap.
	OpenSpoilers bool
	// UnderlineLinks draws a line under every link.
	UnderlineLinks bool
	// PlainStyles leaves out the fonts, effects and colors of names.
	PlainStyles bool
	// PlainDraft leaves emoji and mentions as they are typed, rather than
	// showing what they will be.
	PlainDraft bool
	// StillMotion asks for less movement: no animation of the client's
	// own.
	StillMotion bool
	// DarkSide draws what is around the chat in Ash where the theme is
	// Light.
	DarkSide bool
	// opts are the choices Discord keeps for the account, which shape the
	// client as well. They are not kept on this computer.
	opts backend.Options
}

// chat is a size of text in the chat that is usually of size: all of them
// keep to that of what is said.
func (s Shape) chat(size float64) float64 { return size * s.FontSize / 16 }

// styleOf is how the name on a profile is drawn.
func (s Shape) styleOf(p backend.Profile) backend.NameStyle {
	if s.PlainStyles {
		return backend.NameStyle{}
	}
	return p.NameStyle
}

// The sizes of text and the gaps between groups that Discord offers.
var (
	fontSizes = []float64{12, 14, 15, 16, 18, 20, 24}
	groupGaps = []float64{0, 4, 8, 16, 24}
)

// playing is what moves by itself, as the shown client's shape has it. It
// is read where a picture is drawn far from the model: an emoji in a
// line of text, a sticker in a list.
var playing atomic.Pointer[backend.Options]

// moves is what the account lets move by itself.
func moves() backend.Options {
	if o := playing.Load(); o != nil {
		return *o
	}
	return backend.DefaultOptions()
}

// defaultShape is how Discord looks until something is chosen.
var defaultShape = Shape{Density: DensityDefault, FontSize: 16, GroupGap: 16, opts: backend.DefaultOptions()}

// The sizes below are Discord's, read from its stylesheets for each
// density.

// layOut has each message on a line with its author, or not. The room
// between runs of messages goes with it, unless another was chosen.
func (s *Shape) layOut(compact bool) {
	switch {
	case compact && !s.Compact && s.GroupGap == defaultShape.GroupGap:
		s.GroupGap = 0
	case !compact && s.Compact && s.GroupGap == 0:
		s.GroupGap = defaultShape.GroupGap
	}
	s.Compact = compact
}

// pad is the room at the sides of the rail's icons and of a message.
func (s Shape) pad() float64 {
	switch s.Density {
	case DensityCompact:
		return 12
	case DensitySpacious:
		return 20
	}
	return 16
}

// room is between things that belong together, as an icon and its name,
// and at the sides of rows and of the panels at the foot of the window.
func (s Shape) room() float64 {
	switch s.Density {
	case DensityCompact:
		return 6
	case DensitySpacious:
		return 10
	}
	return 8
}

// railWidth is how wide the column of servers is.
func (s Shape) railWidth() float64 { return guildIconSize + 2*s.pad() }

// railGap is the room between two of its entries.
func (s Shape) railGap() float64 { return s.room() }

// rowHeight is how tall the row of a channel is, the room around it left
// out.
func (s Shape) rowHeight() float64 {
	switch s.Density {
	case DensityCompact:
		return 28
	case DensitySpacious:
		return 36
	}
	return 32
}

// messageInset is where a message's text starts: the avatar and the room
// after it.
func (s Shape) messageInset() float64 { return avatarSize + s.pad() }

// rowPad is the room over and under the name in a row of the channels or
// of the members.
func (s Shape) rowPad() float64 {
	switch s.Density {
	case DensityCompact:
		return 3
	case DensitySpacious:
		return 7
	}
	return 5
}

// directHeight is how tall the row of a direct message is.
func (s Shape) directHeight() float64 {
	switch s.Density {
	case DensityCompact:
		return 38
	case DensitySpacious:
		return 48
	}
	return 42
}

// listTop is the room over the first channel.
func (s Shape) listTop() float64 {
	if s.Density == DensityCompact {
		return 8
	}
	return 12
}

// categoryGap is the room over a category of channels.
func (s Shape) categoryGap() float64 {
	if s.Density == DensityCompact {
		return 8
	}
	return 16
}

// membersWidth is how wide the list of members is.
func (s Shape) membersWidth() float64 {
	switch s.Density {
	case DensityCompact:
		return 256
	case DensitySpacious:
		return 268
	}
	return 264
}

// clock is the layout a time of day is written in.
func (s Shape) clock() string {
	if s.Hour24 || !s.Hour12 && placeHour24 {
		return "15:04"
	}
	return "3:04 PM"
}

// placeHour24 is whether the place the computer is set to has a clock of
// 24 hours. Tests set it.
var placeHour24 = func() bool {
	for _, name := range []string{"LC_ALL", "LC_TIME", "LANG"} {
		if locale := os.Getenv(name); locale != "" {
			return usesHour24(locale)
		}
	}
	return false
}()

// usesHour24 is whether the place of a locale, as "de_DE.UTF-8", writes
// times on a clock of 24 hours. One without a place is taken for American,
// as the words of the client are.
func usesHour24(locale string) bool {
	locale, _, _ = strings.Cut(locale, ".")
	_, place, _ := strings.Cut(locale, "_")
	place, _, _ = strings.Cut(place, "@")
	return place != "" && !slices.Contains([]string{
		"AU", "BD", "CA", "CO", "EG", "IN", "JO", "KR", "MX", "MY", "NZ", "PH", "PK", "SA", "US",
	}, place) || locale == "fr_CA"
}

package backend

import (
	"context"
	"slices"
	"time"
)

// MayMakeEvents is the permission to plan events in a server, and
// MayManageEvents the one to change and cancel those of others.
const (
	MayMakeEvents   Permissions = 1 << 44
	MayManageEvents Permissions = 1 << 33
)

// GuildEvent is an event a server has planned.
type GuildEvent struct {
	ID          ID
	Name        string
	Description string
	Start, End  time.Time
	// Channel is the voice channel it is held in, or zero for one held
	// elsewhere, which Where names.
	Channel ID
	Where   string
	// Interested counts those who said they are, and Going is whether the
	// account is one of them.
	Interested int
	Going      bool
	// Live is true while the event goes on.
	Live     bool
	ImageURL string
	By       User
	// Repeat is how often it comes again, and Skipped are the starts of
	// those of a series that were called off.
	Repeat  EventRepeat
	Skipped []time.Time
	// Cover is a picture to put over it, for one that is made or changed.
	Cover []byte
}

// EventRepeat is how often an event comes again. What day that is on
// follows from when it starts.
type EventRepeat int

const (
	RepeatNever EventRepeat = iota
	RepeatWeekly
	RepeatFortnightly
	// RepeatMonthly is on the same weekday of the month: the second
	// Friday of each, say.
	RepeatMonthly
	RepeatYearly
	RepeatDaily
	// RepeatWorkdays is from Monday to Friday.
	RepeatWorkdays
	// RepeatOther is a rule that is none of these, which only other
	// clients make.
	RepeatOther
)

// NthWeekday is which of its weekday in the month a day is, from 1.
func NthWeekday(at time.Time) int { return (at.Day()-1)/7 + 1 }

// Coming are the next n starts of a series after the one it is at, but
// for those called off.
func (e GuildEvent) Coming(n int) []time.Time {
	var out []time.Time
	at := e.Start
	for range 400 {
		if len(out) >= n {
			break
		}
		switch e.Repeat {
		case RepeatWeekly:
			at = at.AddDate(0, 0, 7)
		case RepeatFortnightly:
			at = at.AddDate(0, 0, 14)
		case RepeatDaily:
			at = at.AddDate(0, 0, 1)
		case RepeatWorkdays:
			for at = at.AddDate(0, 0, 1); at.Weekday() == time.Saturday || at.Weekday() == time.Sunday; {
				at = at.AddDate(0, 0, 1)
			}
		case RepeatYearly:
			at = at.AddDate(1, 0, 0)
		case RepeatMonthly:
			// A month without a fifth of the day is passed over.
			for at = at.AddDate(0, 0, 28); NthWeekday(at) != NthWeekday(e.Start); {
				at = at.AddDate(0, 0, 7)
			}
		default:
			return nil
		}
		// Discord keeps the fraction of a second of one and not of the other.
		if !slices.ContainsFunc(e.Skipped, func(t time.Time) bool { return t.Unix() == at.Unix() }) {
			out = append(out, at)
		}
	}
	return out
}

// Planner is what the events of a server take.
type Planner interface {
	// Events are the events of a server that are planned or going on, the
	// soonest first.
	Events(ctx context.Context, guild ID) ([]GuildEvent, error)
	SetInterested(ctx context.Context, guild, event ID, on bool) error
	// CreateEvent plans an event, and returns its ID: in a voice channel,
	// or elsewhere, which needs an end.
	CreateEvent(ctx context.Context, guild ID, e GuildEvent) (ID, error)
	// EditEvent changes one to what e says, but for who made it and who
	// is interested.
	EditEvent(ctx context.Context, guild ID, e GuildEvent) error
	// StartEvent has an event begin now, and EndEvent has one that goes
	// on be over.
	StartEvent(ctx context.Context, guild, event ID) error
	EndEvent(ctx context.Context, guild, event ID) error
	// EventPeople are those interested in an event, as many as Discord
	// tells at once.
	EventPeople(ctx context.Context, guild, event ID) ([]User, error)
	CancelEvent(ctx context.Context, guild, event ID) error
	// SkipEvent calls off the one of a series that would start at a time.
	SkipEvent(ctx context.Context, guild, event ID, at time.Time) error
}

package backend

import (
	"context"
	"time"
)

// MayManageEvents is the permission to make and cancel a server's events.
const MayManageEvents Permissions = 1 << 33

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
}

// Planner is what the events of a server take.
type Planner interface {
	// Events are the events of a server that are planned or going on, the
	// soonest first.
	Events(ctx context.Context, guild ID) ([]GuildEvent, error)
	SetInterested(ctx context.Context, guild, event ID, on bool) error
	// CreateEvent plans an event: in a voice channel, or elsewhere, which
	// needs an end.
	CreateEvent(ctx context.Context, guild ID, e GuildEvent) error
	CancelEvent(ctx context.Context, guild, event ID) error
}

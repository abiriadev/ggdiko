package backend

import "time"

// InviteOptions is how long an invite lasts, and what it gives.
type InviteOptions struct {
	// MaxAge is when the invite expires, counted from when it is made, or
	// 0 for never. Discord takes at most thirty days.
	MaxAge time.Duration
	// MaxUses is how many accounts can join with it, or 0 for any number.
	// Discord takes at most 100.
	MaxUses int
	// Temporary has who comes with it put out again once they leave
	// Discord, unless they were given a role by then.
	Temporary bool
	// Guest lets one into a voice channel alone, for as long as one stays
	// there.
	Guest bool
	// Roles are given to who comes with it.
	Roles []ID
}

// DefaultInvite is what Discord's own client makes at first.
var DefaultInvite = InviteOptions{MaxAge: 30 * 24 * time.Hour}

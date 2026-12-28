package backend

import "time"

// InviteOptions is how long an invite lasts.
type InviteOptions struct {
	// MaxAge is when the invite expires, counted from when it is made, or
	// 0 for never. Discord takes at most seven days.
	MaxAge time.Duration
	// MaxUses is how many accounts can join with it, or 0 for any number.
	// Discord takes at most 100.
	MaxUses int
}

// DefaultInvite is what Discord makes when it is asked for nothing else.
var DefaultInvite = InviteOptions{MaxAge: 24 * time.Hour}

package backend

import "context"

// Talker is an account in a voice channel or a call.
type Talker struct {
	User User
	// Muted is whether nobody hears the account, and Deafened whether it
	// hears nobody: by its own choice or the server's.
	Muted, Deafened bool
	// Speaking is known only of those in the call the account is in.
	Speaking bool
}

// CallState is how far the account is into a voice channel or call.
type CallState int

const (
	// CallNone is being in no call.
	CallNone CallState = iota
	// CallJoining is on the way in: Discord is asked, or the voice server
	// is being reached.
	CallJoining
	// CallOn is being in it: the others hear the account, and it them.
	CallOn
)

// Call is the voice channel or call the account is in, if any.
type Call struct {
	State CallState
	// Guild is Home for a call in a direct message.
	Guild, Channel ID
	// Muted and Deafened are the account's own choices, which stay from
	// one call to the next.
	Muted, Deafened bool
	// Encrypted is whether the sound is encrypted from end to end, so
	// that Discord cannot hear it.
	Encrypted bool
	// Problem says, when not empty, what is wrong with a call that goes
	// on: no microphone, say.
	Problem string
}

// Ring is a call in a direct message that asks for the account.
type Ring struct {
	Channel ID
	// From are those already in the call.
	From []User
}

// VoiceChanged says who is in the voice channels of a guild, or with Home
// in the calls of direct messages, differs from before; or who speaks.
type VoiceChanged struct{ GuildID ID }

// CallChanged says Call or Rings differ from before. Err, when set, is
// why the call ended by itself.
type CallChanged struct{ Err error }

func (VoiceChanged) event() {}
func (CallChanged) event()  {}

// Caller is the part of a Session for voice channels and calls. An
// account is in one at a time.
type Caller interface {
	// Talkers are those in a voice channel, or in the call of a direct
	// message.
	Talkers(channel ID) []Talker
	// Call is the one the account is in, or on its way into.
	Call() Call
	// Rings are the calls asking for the account now.
	Rings() []Ring
	// JoinCall joins a voice channel, or the call of a direct message,
	// which it starts and rings the others for if there is none. It
	// leaves the call the account was in. It returns once the others can
	// be heard; how it goes arrives as CallChanged.
	JoinCall(ctx context.Context, channel ID) error
	// LeaveCall leaves the call the account is in.
	LeaveCall(ctx context.Context) error
	// DeclineCall ends the ringing of a call for the account.
	DeclineCall(ctx context.Context, channel ID) error
	// SetCallMuted has the others no longer hear the account, and
	// SetCallDeafened the account hear nobody, which also mutes it.
	SetCallMuted(ctx context.Context, muted bool) error
	SetCallDeafened(ctx context.Context, deafened bool) error
}

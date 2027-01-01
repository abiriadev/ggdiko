package backend

import (
	"context"
	"errors"
	"time"

	"github.com/ggstaxx/ggvd/videoview"
)

// Talker is an account in a voice channel or a call.
type Talker struct {
	User User
	// Muted is whether nobody hears the account, and Deafened whether it
	// hears nobody: by its own choice or the server's.
	Muted, Deafened bool
	// ServerMuted and ServerDeafened are whether it is the server's.
	ServerMuted, ServerDeafened bool
	// Speaking is known only of those in the call the account is in.
	Speaking bool
	// Sharing is whether the account shares its screen.
	Sharing bool
	// Doing is what the account is doing besides.
	Doing Doing
	// Below is whether this account ranks above it in the server.
	Below bool
}

// VoiceRoom is what is known of a voice channel besides who is in it.
type VoiceRoom struct {
	// Status is the line its members wrote over it, or "".
	Status string
	// Since is when the talk that goes on in it began, or zero.
	Since time.Time
	// May is what the account may do there.
	May Permissions
}

// ScreenInfo is what is known of a screen that shows: who watches it, and
// how large it is sent and how many times a second, zeros where that is
// not known.
type ScreenInfo struct {
	Viewers             []User
	Width, Height, Rate int
}

// TalkerSound is how one account is heard: how loud, 1 being as it
// comes, and whether at all.
type TalkerSound struct {
	Volume float64
	Muted  bool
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
	// Sharing is whether the account shares its screen in the call, and
	// Watching whose screens it watches.
	Sharing  bool
	Watching []ID
}

// Seat is where in the voice channels of the servers an account is.
type Seat struct {
	Guild, Channel ID
	// Name is that of the channel, and Stage whether it is a stage.
	Name  string
	Stage bool
	// Sharing is whether the account shares its screen there.
	Sharing bool
	// Connects is whether this account may come in.
	Connects bool
}

// Voiced is what goes on in the voice channels of a server, as its icon
// is marked.
type Voiced int

const (
	// VoicedNot is nobody talking where the account could hear them.
	VoicedNot Voiced = iota
	// VoicedTalk is somebody in a voice channel, and VoicedScreen
	// somebody who shares a screen there.
	VoicedTalk
	VoicedScreen
)

// CallLine is how the connection of a call goes.
type CallLine struct {
	// Pings are the last answers of the voice server, the oldest first.
	Pings []Ping
	// Code is what those in the call can compare to know that nobody
	// else hears it: 30 digits, or "" where it is not encrypted from end
	// to end. Discord calls it the voice privacy code.
	Code string
}

// Ping is how long the voice server took to answer at a time.
type Ping struct {
	At   time.Time
	Took time.Duration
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

// SoundDevice is a microphone or a speaker of the computer.
type SoundDevice struct {
	ID, Name string
	// Default is whether the system uses it where none is chosen.
	Default bool
}

// SoundChoice is how calls sound: the devices by their IDs, "" for the
// system's own, how loud the others are, 1 being as they come, and whether
// the echo of the speaker is left in the microphone, and the noise around.
type SoundChoice struct {
	Mic, Speaker string
	Volume       float64
	// MicVolume is how loud the microphone is sent, 0 for as it is.
	MicVolume float64
	KeepEcho  bool
	KeepNoise bool
}

// Caller is the part of a Session for voice channels and calls. An
// account is in one at a time.
type Caller interface {
	// Talkers are those in a voice channel, or in the call of a direct
	// message.
	Talkers(channel ID) []Talker
	// SeatOf is the voice channel of a server that an account is in, and
	// false where it is in none that this one sees.
	SeatOf(user ID) (Seat, bool)
	// Voiced is what goes on in the voice channels of a server that the
	// account sees and has not muted.
	Voiced(guild ID) Voiced
	// Call is the one the account is in, or on its way into.
	Call() Call
	// CallLine is how the connection of that one goes.
	CallLine() CallLine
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
	// SoundDevices lists the microphones and the speakers of the
	// computer.
	SoundDevices(ctx context.Context) (mics, speakers []SoundDevice, err error)
	// SetSound chooses how calls sound. The loudness and the noise are
	// followed at once, the devices by the next call.
	SetSound(choice SoundChoice)
	// SetTalkerSound chooses how an account is heard in every call from
	// now on, or with screen the sound of the screens it shares. Nobody
	// else is told.
	SetTalkerSound(user ID, screen bool, how TalkerSound)

	// Room is what is known of a voice channel.
	Room(channel ID) VoiceRoom
	// SetRoomStatus writes the line over a voice channel, or with ""
	// takes it away.
	SetRoomStatus(ctx context.Context, channel ID, status string) error
	// SetServerMuted has nobody in a server hear an account, and
	// SetServerDeafened the account hear nobody there.
	SetServerMuted(ctx context.Context, guild, user ID, muted bool) error
	SetServerDeafened(ctx context.Context, guild, user ID, deafened bool) error
	// MoveTalker moves an account to another voice channel of a server,
	// or with none takes it out of the one it is in.
	MoveTalker(ctx context.Context, guild, user, channel ID) error

	// ShareScreen shares a screen or a window with the call the account
	// is in: which, the system asks the user where it can.
	// ErrNothingChosen is the user choosing none. With sound, what the
	// computer plays goes with the picture, where the system can record
	// that; where it cannot, the screen is shared without.
	ShareScreen(ctx context.Context, sound bool) error
	// StopSharing ends it.
	StopSharing(ctx context.Context) error
	// WatchScreen begins to watch the screen an account shares in the
	// call the account is in, and StopWatching ends that.
	WatchScreen(ctx context.Context, user ID) error
	StopWatching(ctx context.Context, user ID) error
	// Screen is where a screen shows that is watched, or the account's
	// own while it is shared. Nil is neither.
	Screen(user ID) *videoview.Video
	// ScreenInfo is what is known of the screen an account shares.
	ScreenInfo(user ID) ScreenInfo
	// ScreenPreview is the address of a still picture of the screen an
	// account shares in any voice channel, or "".
	ScreenPreview(ctx context.Context, user ID) (string, error)
}

// ErrNothingChosen says that the user was asked what to share, and chose
// nothing.
var ErrNothingChosen = errors.New("nothing was chosen to share")

package backend

import (
	"reflect"
	"slices"
	"time"
)

// SpamFilter is which direct messages Discord keeps back as spam.
type SpamFilter int

const (
	SpamNone SpamFilter = iota + 1
	// SpamOthers is what is from those who are no friends.
	SpamOthers
	SpamAll
)

// Audience is who besides the friends of the account sees something of it.
type Audience int

const (
	// AudienceServers is every server it is in, and AudienceSmall those of
	// up to 200 members.
	AudienceServers Audience = iota + 1
	AudienceSmall
	AudienceFriends
)

// Privacy is what the account lets Discord and others know of it.
type Privacy struct {
	// Known is whether Discord told.
	Known bool
	Spam  SpamFilter
	// Improve and Personal let Discord use what it knows of the account to
	// make itself better, and to fit itself to the account. Ads and
	// PartnerAds are for what it is paid to show: by what the account does
	// on Discord, and by what others know of it.
	Improve, Personal, Ads, PartnerAds bool
	// Clips lets others have the account's voice in their clips.
	Clips bool
	// Profile is who sees all of the account's profile.
	Profile Audience
	// The Push ones tell friends of a changed profile, of the account
	// coming online, of its stream, and of its status.
	PushProfile, PushOnline, PushStream, PushStatus bool
	// Activity is who sees what the account plays in the servers it joins
	// from now on, and Hidden the servers that do not see it.
	Activity Audience
	Hidden   []ID
	// AskNotes shows what those write who ask to be friends.
	AskNotes bool
	// JoinFriends and JoinVoice let friends, and those in a voice channel
	// with the account, join its game without asking.
	JoinFriends, JoinVoice bool
}

// Equal is whether both say the same.
func (p Privacy) Equal(o Privacy) bool {
	same := slices.Equal(p.Hidden, o.Hidden)
	p.Hidden, o.Hidden = nil, nil
	return same && reflect.DeepEqual(p, o)
}

// Device is where the account is signed in.
type Device struct {
	ID                string
	OS, Client, Place string
	Used              time.Time
}

// Grant is an app the account let in, and what it may do.
type Grant struct {
	// App is the app itself, and Bot its account, if it has one.
	ID, App, Bot      ID
	Name, Icon, About string
	Terms, Policy     string // the addresses of its rules, if any
	Scopes            []string
	At                time.Time
}

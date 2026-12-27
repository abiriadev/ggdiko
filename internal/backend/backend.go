// Package backend is what the UI knows of Discord: plain values and one
// interface. The UI never imports a Discord library, so it runs the same
// against the live session (package live) and the in-memory one the tests
// and the demo mode use (package fake).
package backend

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"time"
)

// ID is a Discord snowflake. The zero ID names nothing.
type ID uint64

func (id ID) String() string { return strconv.FormatUint(uint64(id), 10) }

// Valid reports whether id names something.
func (id ID) Valid() bool { return id != 0 }

// Time is when the snowflake was made, which for a message is when it was
// sent.
func (id ID) Time() time.Time {
	const discordEpoch = 1420070400000
	return time.UnixMilli(int64(id>>22) + discordEpoch)
}

// User is an account as shown beside a message.
type User struct {
	ID ID
	// Name is the name to show: the server nickname, else the display
	// name, else the username.
	Name      string
	Username  string
	AvatarURL string
	Bot       bool
}

// Guild is a server.
type Guild struct {
	ID      ID
	Name    string
	IconURL string
	// Unread is true while some channel of the guild is, and Mentions
	// adds up theirs.
	Unread   bool
	Mentions int
}

// ChannelKind says what a channel is for.
type ChannelKind int

const (
	KindText ChannelKind = iota
	KindCategory
	KindVoice
	KindAnnouncement
	KindForum
	KindStage
	KindThread
	KindDM
	KindGroupDM
	KindOther
)

// Readable reports whether a channel of this kind holds messages the
// client can show.
func (k ChannelKind) Readable() bool {
	switch k {
	case KindText, KindAnnouncement, KindThread, KindDM, KindGroupDM:
		return true
	}
	return false
}

// Home is the ID that stands for no guild: Channels(Home) lists the
// account's direct messages.
const Home ID = 0

// Channel is a channel of a guild, or with a zero GuildID a direct message.
type Channel struct {
	ID       ID
	GuildID  ID
	ParentID ID // the category, if any
	// Name is the channel's name; for a direct message, who it is with.
	Name     string
	Topic    string
	Kind     ChannelKind
	Position int
	// IconURL is the picture of a direct message: the other account's, or
	// the group's.
	IconURL string
	// Unread is true while the channel holds a message the account has
	// not read. Mentions counts the unread ones that mention the account;
	// in a direct message every one does.
	Unread   bool
	Mentions int
}

// Title is how a channel is addressed: #name in a guild, @name for a
// direct message, the bare name for a group.
func (c Channel) Title() string {
	switch c.Kind {
	case KindDM:
		return "@" + c.Name
	case KindGroupDM:
		return c.Name
	}
	return "#" + c.Name
}

// MentionKind says what a Mention names.
type MentionKind int

const (
	MentionUser MentionKind = iota
	MentionRole
	MentionChannel
)

// Mention is the name behind a mention token in a message's content:
// <@id>, <@&id> or <#id>.
type Mention struct {
	Kind MentionKind
	ID   ID
	Name string
}

// Reply is the message another one answers, as far as it is shown above
// the answer.
type Reply struct {
	// ID is zero for a message that answers none.
	ID      ID
	Author  User
	Content string
	// Gone is true when the answered message was deleted, or Discord did
	// not say what it was.
	Gone bool
}

// Outgoing is a message to send.
type Outgoing struct {
	Content string
	// Nonce comes back on the message's MessageCreated.
	Nonce string
	// ReplyTo, when valid, is the message this one answers.
	ReplyTo ID
}

// Message is one message of a channel.
type Message struct {
	ID        ID
	ChannelID ID
	Author    User
	Content   string
	Time      time.Time
	Edited    time.Time // zero unless edited
	// Nonce is what Send was given, on the echo of a message this client
	// sent.
	Nonce string
	// Mentions names the mention tokens in Content, as far as the session
	// knows them.
	Mentions []Mention
	// MentionsMe is true for a message that mentions the account: by
	// name, through a role, or with @everyone.
	MentionsMe bool
	// Reply is the message this one answers, if any.
	Reply Reply
}

// Equal reports whether two messages show the same.
func (m Message) Equal(o Message) bool {
	return m.ID == o.ID && m.ChannelID == o.ChannelID && m.Author == o.Author &&
		m.Content == o.Content && m.Time.Equal(o.Time) && m.Edited.Equal(o.Edited) &&
		m.Nonce == o.Nonce && m.MentionsMe == o.MentionsMe && m.Reply == o.Reply &&
		slices.Equal(m.Mentions, o.Mentions)
}

// MentionName is the name of the mention of kind and id in the message,
// if the session knew it.
func (m Message) MentionName(kind MentionKind, id ID) (string, bool) {
	for _, mn := range m.Mentions {
		if mn.Kind == kind && mn.ID == id {
			return mn.Name, true
		}
	}
	return "", false
}

// Event is something the session heard. The concrete types are below.
type Event interface{ event() }

// MessageCreated is a new message in a channel.
type MessageCreated struct{ Message Message }

// MessageUpdated is an edit. Only the fields Discord sent are trustworthy;
// the session fills the rest from what it knows.
type MessageUpdated struct{ Message Message }

// MessageDeleted is a message taken away.
type MessageDeleted struct{ ChannelID, ID ID }

// GuildsChanged says Guilds or some guild's Channels differ from before.
type GuildsChanged struct{}

// ReadChanged says a channel's Unread or Mentions, and so maybe its
// guild's, differ from before.
type ReadChanged struct{ ChannelID ID }

// ConnState is how the session's connection is doing.
type ConnState int

const (
	Connecting ConnState = iota
	Connected
	Reconnecting
	// LoggedOut is final: Discord refused the token.
	LoggedOut
)

// ConnChanged is a change of ConnState.
type ConnChanged struct{ State ConnState }

func (MessageCreated) event() {}
func (MessageUpdated) event() {}
func (MessageDeleted) event() {}
func (GuildsChanged) event()  {}
func (ReadChanged) event()    {}
func (ConnChanged) event()    {}

// ErrBadToken is what a Connector returns when Discord refuses the token.
var ErrBadToken = errors.New("discord refused the token")

// Session is one signed-in account. Its methods are safe to call from any
// goroutine; the ones taking a context may block on the network.
type Session interface {
	// Me is the account signed in.
	Me() User
	// Guilds lists the servers in the order the user keeps them.
	Guilds() []Guild
	// Channels lists the channels of a guild the account can see, sorted
	// as Discord shows them: channels with no category first, then each
	// category followed by its channels. Channels(Home) lists the direct
	// messages, the one with the latest message first.
	Channels(guild ID) []Channel
	// Messages returns up to limit messages of a channel, oldest first:
	// the latest ones, or with a valid before the ones just before it.
	Messages(ctx context.Context, channel ID, before ID, limit int) ([]Message, error)
	// Send posts a message to a channel. The message also arrives as a
	// MessageCreated carrying the nonce.
	Send(ctx context.Context, channel ID, out Outgoing) (Message, error)
	// Edit replaces the content of one of the account's messages. The
	// change also arrives as a MessageUpdated.
	Edit(ctx context.Context, channel, message ID, content string) (Message, error)
	// Delete takes a message away. That also arrives as a MessageDeleted.
	Delete(ctx context.Context, channel, message ID) error
	// MarkRead records that the account has read a channel up to a
	// message. It does not block: Discord is told in the background.
	MarkRead(channel, message ID)
	// Subscribe has fn called with every event, on a goroutine of the
	// session's, in order. The returned func ends it.
	Subscribe(fn func(Event)) (cancel func())
	// Close ends the session.
	Close() error
}

// Connector signs in with a token. It returns once the session has its
// first state, or with ErrBadToken, or with the context's error.
type Connector func(ctx context.Context, token string) (Session, error)

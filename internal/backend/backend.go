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
	"strings"
	"time"
)

// ID is a Discord snowflake. The zero ID names nothing.
type ID uint64

func (id ID) String() string { return strconv.FormatUint(uint64(id), 10) }

// Valid reports whether id names something.
func (id ID) Valid() bool { return id != 0 }

// Time is when the snowflake was made, which for a message is when it was
// sent.
func (id ID) Time() time.Time { return time.UnixMilli(int64(id>>22) + discordEpoch) }

// IDAt is the first snowflake made at a time.
func IDAt(t time.Time) ID { return ID(t.UnixMilli()-discordEpoch) << 22 }

// discordEpoch is when snowflakes count from, in Unix milliseconds.
const discordEpoch = 1420070400000

// User is an account as shown beside a message.
type User struct {
	ID ID
	// Name is the name to show: the server nickname, else the display
	// name, else the username.
	Name      string
	Username  string
	AvatarURL string
	Bot       bool
	// System is the account Discord itself speaks from.
	System bool
	// VerifiedBot is a bot that Discord has verified.
	VerifiedBot bool
	// Color is the color of the name in the server it is shown in, as
	// 0xRRGGBB, or 0 for none. RoleIcon is the picture of the highest
	// role there that has one: an address, or an emoji, or "".
	Color    uint32
	RoleIcon string
	// RoleIconName is the name of the role whose picture that is.
	RoleIconName string
	// NewHere is whether the account came to that server within the last
	// days, which Discord marks.
	NewHere bool
	// NameFont is the font the account chose for its display name, by
	// Discord's number, or 0 for the usual one. NameEffect is the effect
	// it is drawn with, also by its number, and NameColors the colors of
	// that, each 0xRRGGBB plus 1<<24, the rest 0.
	NameFont, NameEffect int
	NameColors           [5]uint32
	// Tag is the server tag worn beside the name, a few letters, and
	// TagBadge the address of its little picture. Both may be "".
	Tag, TagBadge string
	// TagGuild is the server whose tag it is.
	TagGuild ID
	// Color2 and Color3 are the further colors of a role that is a
	// gradient of two, or of three, or 0. They go with Color.
	Color2, Color3 uint32
	// Decoration is the address of the frame worn around the avatar,
	// and Nameplate that of the picture behind the name in lists. Both
	// may be "".
	Decoration, Nameplate string
	// PlateColor is the color the nameplate lies on, on a dark client and
	// on a light one, as 0xRRGGBB.
	PlateColor [2]uint32
}

// Status is whether an account is around.
type Status int

const (
	StatusOffline Status = iota
	StatusOnline
	StatusIdle
	StatusDND
	// StatusInvisible is only the account's own: others see it offline.
	StatusInvisible
	// StatusPhone is online, but from nowhere but a phone.
	StatusPhone
)

// Online is whether an account is online, wherever from.
func (s Status) Online() bool { return s == StatusOnline || s == StatusPhone }

// Member is an account as a channel's member list shows it.
type Member struct {
	User   User
	Status Status
	// Activity is what the member is doing, as one line: "Playing Go".
	Activity string
	// Color is the color of the member's name as 0xRRGGBB, or 0 for none.
	Color uint32
	// Doing is the same in its parts.
	Doing Doing
	// Boosting is since when the member boosts the server, or zero, and
	// Owner whether it is the owner of one that shows so.
	Boosting time.Time
	Owner    bool
}

// MemberRow is one row of a member list: a heading when Section is not
// empty, with Count members under it, and a member otherwise.
type MemberRow struct {
	Section string
	// SectionIcon is the picture of the role a section is of: an address,
	// or an emoji, or "".
	SectionIcon string
	Count       int
	Member      Member
}

// MemberList is who can see a channel, as far as the session has been
// told: Discord sends a large server's list a part at a time.
type MemberList struct {
	Rows []MemberRow
	// Online and Total count the whole list, not only the rows held.
	Online, Total int
}

// Equal reports whether two lists show the same.
func (l MemberList) Equal(o MemberList) bool {
	return l.Online == o.Online && l.Total == o.Total && slices.Equal(l.Rows, o.Rows)
}

// Folder is a group the user keeps servers in. The zero ID is no folder.
type Folder struct {
	ID   int64
	Name string
	// Color is 0xRRGGBB, or 0 for none.
	Color uint32
}

// RailEntry is one place in the row of servers: a folder with its
// servers, or with a zero folder one server on its own.
type RailEntry struct {
	Folder Folder
	Guilds []ID
}

// Mute is a change of whether a server or a channel is muted.
type Mute struct {
	On bool
	// For is how long, or 0 for good.
	For time.Duration
}

// MentionFilter is which mentions to list: those of everyone and of roles
// beside those of the account itself, and those of one server when it is
// given.
type MentionFilter struct {
	Everyone, Roles bool
	Guild           ID
}

// Notify is which messages of a channel or a server the account is told
// of.
type Notify int

const (
	// NotifyDefault is, for a channel, what its server is set to.
	NotifyDefault Notify = iota
	NotifyAll
	NotifyMentions
	NotifyNothing
)

// String names the setting as Discord does.
func (n Notify) String() string {
	switch n {
	case NotifyAll:
		return "All Messages"
	case NotifyMentions:
		return "Only @mentions"
	case NotifyNothing:
		return "Nothing"
	}
	return "Use Server Default"
}

// Notices are what the account does not want to be told of in a server.
type Notices struct {
	// NoEveryone and NoRoles are for a mention of everyone and of a role,
	// NoHighlights for what friends talk about, and NoEvents for an event
	// that was planned.
	NoEveryone, NoRoles, NoHighlights, NoEvents bool
	// Mobile is whether a phone is told of anything.
	Mobile bool
}

// Guild is a server.
type Guild struct {
	ID      ID
	Name    string
	IconURL string
	// BannerURL is the picture over the server's channels, if it has one.
	BannerURL string
	// Community is true for a server that is one, Asks for one that has
	// Discord's "Channels & Roles", with questions for its members, and
	// Guided for one with a guide for those new to it. Onboards is whether
	// its Onboarding is on at all.
	Community, Asks, Guided, Onboards bool
	// InvitesPaused is whether nobody can come in for now, and Secured
	// whether that or the direct messages were paused until some time.
	InvitesPaused, Secured bool
	// Rules is the channel the rules are in, if the server has one.
	Rules ID
	// Planned counts its events, and Live is the first that goes on.
	Planned int
	Live    LiveEvent
	// Follows is whether the account lists only the channels it follows.
	Follows bool
	// Discoverable is whether the server can be found in Discord's
	// directory: what is said in it may then be shown on the web.
	Discoverable bool
	// Folder is the one it is kept in. The servers of a folder follow one
	// another.
	Folder Folder
	// Boosts is how many boosts the server has, BoostLevel what they come
	// to, and BoostBar whether it shows them over its channels.
	Boosts, BoostLevel int
	// Members is how many are in the server, or zero if that is not told,
	// and Joined when the account came to it.
	Members  int
	Joined   time.Time
	BoostBar bool
	// Muted is true while the account has muted the server, until
	// MutedUntil when that is not zero.
	Muted      bool
	MutedUntil time.Time
	// Notify is which messages of the server the account is told of:
	// never NotifyDefault.
	Notify Notify
	// Owned is true for a server of the account's own, which it cannot
	// leave.
	Owned bool
	// Unread is true while some channel of the guild is, and Mentions
	// adds up theirs. A muted one is unread only for its mentions.
	Unread   bool
	Mentions int
	// May is what the account may do in the server as a whole.
	May Permissions
}

// LiveEvent is an event that goes on in a server: in a voice channel, or
// elsewhere.
type LiveEvent struct {
	ID      ID
	Name    string
	Channel ID
	Where   string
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
	case KindText, KindAnnouncement, KindThread, KindDM, KindGroupDM, KindVoice, KindStage:
		return true
	}
	return false
}

// Speaks reports whether a channel of this kind is one to talk in. It
// has messages too: what is written beside the talk.
func (k ChannelKind) Speaks() bool { return k == KindVoice || k == KindStage }

// Opens reports whether a channel of this kind has a page to show: its
// messages, or a forum's posts.
func (k ChannelKind) Opens() bool { return k.Readable() || k == KindForum }

// Home is the ID that stands for no guild: Channels(Home) lists the
// account's direct messages.
const Home ID = 0

// Channel is a channel of a guild, or with a zero GuildID a direct message.
type Channel struct {
	ID       ID
	GuildID  ID
	ParentID ID // the category, if any, or the channel a thread is in
	// Name is the channel's name; for a direct message, who it is with.
	Name     string
	Topic    string
	Kind     ChannelKind
	Position int
	// IconURL is the picture of a direct message: the other account's, or
	// the group's.
	IconURL string
	// Status is how the other account of a direct message is doing. A
	// group is online while any of the others is, and has no other.
	Status Status
	// Muted is true while the account has muted the channel itself.
	Muted bool
	// MutedUntil is when that ends, or zero when it was muted for good.
	MutedUntil time.Time
	// Notify is which of its messages the account is told of.
	Notify Notify
	// Slowmode, when not zero, is how long one must wait between
	// messages there.
	Slowmode time.Duration
	// UserLimit, when not zero, is how many may be in a voice channel.
	UserLimit int
	// Peer is the other account of a direct message, and Activity what it
	// is doing, with Doing the same in its parts.
	Peer     User
	Activity string
	Doing    Doing
	// Members is how many a group has, the account among them, and Faces
	// the pictures of two of the others, for a group with none of its own.
	// With are the names of three of them.
	Members int
	Faces   [2]string
	With    [3]string
	// Spam is whether Discord takes a message request for spam.
	Spam bool
	// Named is whether a group's name is its own, rather than made of
	// who is in it.
	Named bool
	// CanInvite is whether the account may make invites to the channel.
	CanInvite bool
	// CanManage is whether it may change the channel, and CanPermit
	// whether it may change who can do what there.
	CanManage, CanPermit bool
	// CanPin is whether it may pin messages there, CanClear whether it may
	// delete those of others and what they reacted with, and NoReactions
	// is true where it may not add a reaction that is not there.
	CanPin, CanClear, NoReactions bool
	// ReadOnly is true where the account may read but not write, and
	// CanWebhook where it may make webhooks, which following another
	// server's announcements into the channel takes.
	ReadOnly, CanWebhook bool
	// NewPins is whether it has pins the account has not looked at.
	NewPins bool
	// Followed is whether the account follows the channel: in a server it
	// lists only some of, those and what is in such a category show.
	Followed bool
	// Top is whether the account keeps the channel over the others, and
	// Resource whether the server's guide leads to it.
	Top, Resource bool
	// Event is the name of the event that goes on in a voice channel.
	Event string
	// Private is true where not everyone in the server may come.
	Private bool
	// Joined is whether the account is in a thread.
	Joined bool
	// Rules is true for the channel of a server that its rules are in.
	Rules bool
	// Post is true for a thread that is a forum's post, and OwnerID is
	// who began a thread.
	Post    bool
	OwnerID ID
	// Locked is true for a thread that only those who manage it may open
	// again, and CanClose whether the account may close it. CanManage is
	// whether it may lock and delete it.
	Locked, CanClose bool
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
	case KindGroupDM, KindThread, KindVoice, KindStage:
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

// Picture is a remote image and the size Discord says it has; either
// side is zero when it did not say.
type Picture struct {
	URL string
	// Moving is the same picture as an animated GIF, or "" when it is not
	// known to move. It may turn out not to be there: URL is.
	Moving        string
	Width, Height int
}

// Attachment is a file sent with a message.
type Attachment struct {
	ID   ID
	Name string
	// Description is what its sender said of it to those who do not see
	// it.
	Description string
	// URL is the file itself.
	URL         string
	ContentType string
	Size        int64
	// Picture is set for an image or a video: a copy on Discord's media
	// proxy, which resizes it on request (see Resized).
	Picture Picture
	Video   bool
	// Spoiler hides the file until the reader asks for it.
	Spoiler bool
	// Length is how long a voice message is, and Waveform how loud it is
	// from its start to its end, a byte for each part. Both are empty for
	// other files.
	Length   time.Duration
	Waveform string
}

// EmbedField is one titled value of an embed.
type EmbedField struct {
	Name, Value string
	Inline      bool
}

// Expressions are emoji and stickers that an account keeps: an emoji of a
// server by its ID, and a Unicode one by its first name, as in "heart".
type Expressions struct {
	Emoji    []string
	Stickers []ID
}

// Kept is a list of favorites with one as the last, or without it.
func Kept[T comparable](list []T, one T, keep bool) []T {
	out := slices.DeleteFunc(slices.Clone(list), func(o T) bool { return o == one })
	if keep {
		out = append(out, one)
	}
	return out
}

// Embed is a card under a message: the preview of a link, or what a bot
// composed.
type Embed struct {
	Provider string
	// ProviderURL, AuthorURL and URL are where the site's name, the
	// author's and the title lead, or "".
	ProviderURL string
	Author      string
	AuthorURL   string
	Title       string
	URL         string
	Description string
	Footer      string
	// AuthorIcon and FooterIcon are the little pictures before the two, or
	// "".
	AuthorIcon, FooterIcon string
	// Time stands after the footer, if it is not zero.
	Time time.Time
	// Color is the card's accent as 0xRRGGBB, or 0 for none.
	Color uint32
	// Image is the card's large picture and Thumbnail its small one. A
	// card of nothing but an Image is a picture's or a video's preview.
	Image     Picture
	Thumbnail Picture
	Video     bool
	// GIF is the GIF that an embed shows, as a favorite keeps it, or the
	// zero one.
	GIF GIF
	// VideoWidth and VideoHeight are how large the video is, or 0.
	VideoWidth, VideoHeight int
	// VideoURL is the file of the video, or "" for one that only plays on
	// the page it is from.
	VideoURL string
	// More are the pictures beside Image, for a link to several.
	More   []Picture
	Fields []EmbedField
	// Components are what the preview is made of in the place of all that.
	Components []Component
	// Notice is how a word of Discord's own about the account is told. Its
	// heading, words, time and link are the card's.
	Notice AccountNotice
}

// AccountNotice is what is particular to a card in which Discord tells the
// account of itself.
type AccountNotice struct {
	Kind NoticeKind
	// Mark is the sign before the heading: "default", "danger" or "".
	Mark string
	// Danger is whether the foot of the card is a warning's.
	Danger bool
	// Details and Link are what the foot offers: to see the violation told
	// of, and to follow the card's link.
	Details, Link bool
}

// NoticeKind is which of Discord's cards about the account one is.
type NoticeKind int

const (
	NoNotice NoticeKind = iota
	// PolicyNotice tells that Discord's rules were broken.
	PolicyNotice
	// SystemNotice tells whatever it says.
	SystemNotice
)

// Equal reports whether two embeds show the same.
func (e Embed) Equal(o Embed) bool {
	return e.ProviderURL == o.ProviderURL && e.AuthorURL == o.AuthorURL && e.AuthorIcon == o.AuthorIcon &&
		e.FooterIcon == o.FooterIcon && e.Time.Equal(o.Time) && slices.Equal(e.More, o.More) &&
		e.Provider == o.Provider && e.Author == o.Author && e.Title == o.Title && e.URL == o.URL &&
		e.Description == o.Description && e.Footer == o.Footer && e.Color == o.Color &&
		e.Image == o.Image && e.Thumbnail == o.Thumbnail && e.Video == o.Video && e.GIF == o.GIF &&
		e.Notice == o.Notice && e.VideoWidth == o.VideoWidth && e.VideoURL == o.VideoURL && e.VideoHeight == o.VideoHeight && slices.Equal(e.Fields, o.Fields) &&
		slices.EqualFunc(e.Components, o.Components, Component.Equal)
}

// MovingFace is the address of an account's or a server's picture that
// moves, for one that has such: Discord's CDN serves it as a GIF beside the
// still one. Other addresses are returned as they are.
func MovingFace(url string) string {
	file, query, _ := strings.Cut(url, "?")
	at := strings.LastIndexByte(file, '/') + 1
	name, still := strings.CutSuffix(file[at:], ".png")
	if !still || !strings.HasPrefix(name, "a_") || !strings.HasPrefix(file, "https://cdn.discordapp.com/") {
		return url
	}
	url = file[:at] + name + ".gif"
	if query != "" {
		url += "?" + query
	}
	return url
}

// MovingFrame is the address of the frame worn around a picture as it
// moves. Other addresses are returned as they are.
func MovingFrame(url string) string {
	if !strings.HasPrefix(url, "https://cdn.discordapp.com/avatar-decoration-presets/") {
		return url
	}
	return strings.Replace(url, "passthrough=false", "passthrough=true", 1)
}

// Resized is the address of a picture on Discord's media proxy scaled to
// about width by height. Addresses elsewhere are returned as they are.
func Resized(url string, width, height int) string {
	if width <= 0 || height <= 0 || !(strings.HasPrefix(url, "https://media.discordapp.net/") || strings.HasPrefix(url, "https://images-ext-")) {
		return url
	}
	sep := "?"
	if strings.Contains(url, "?") {
		sep = "&"
	}
	return url + sep + "width=" + strconv.Itoa(width) + "&height=" + strconv.Itoa(height)
}

// Emoji is a reaction's picture: a Unicode emoji in Name, or with a valid
// ID one of a server's own, which Name names.
type Emoji struct {
	ID       ID
	Name     string
	Animated bool
}

// Same reports whether two emoji are one: a custom emoji is known by its
// ID, however it is named or drawn.
func (e Emoji) Same(o Emoji) bool {
	if e.ID.Valid() || o.ID.Valid() {
		return e.ID == o.ID
	}
	return e.Name == o.Name
}

// Reaction is how many accounts answered a message with an emoji.
type Reaction struct {
	Emoji Emoji
	Count int
	// Me is true when the account is one of them.
	Me bool
	// Supers is how many super reactions there are besides, and MySuper
	// whether one is the account's.
	Supers  int
	MySuper bool
	// Colors are the first of the emoji's colors, as "#rrggbb", which color
	// its super reactions.
	Colors [3]string
}

// Tally is reactions with one more or one less, as ev tells it.
func Tally(all []Reaction, ev Reacted) []Reaction {
	all = slices.Clone(all)
	at := slices.IndexFunc(all, func(r Reaction) bool { return r.Emoji.Same(ev.Emoji) })
	if at < 0 {
		if !ev.Added {
			return all
		}
		at = len(all)
		all = append(all, Reaction{Emoji: ev.Emoji})
	}
	r := &all[at]
	count, mine, by := &r.Count, &r.Me, -1
	if ev.Super {
		count, mine = &r.Supers, &r.MySuper
	}
	if ev.Added {
		by = 1
		if ev.Super && ev.Colors != ([3]string{}) {
			r.Colors = ev.Colors
		}
	}
	*count = max(*count+by, 0)
	if ev.Mine {
		*mine = ev.Added
	}
	if r.Count+r.Supers == 0 {
		return slices.Delete(all, at, at+1)
	}
	return all
}

// Reply is the message another one answers, as far as it is shown above
// the answer.
type Reply struct {
	// ID is zero for a message that answers none.
	ID      ID
	Author  User
	Content string
	// Mentions names the mention tokens in Content, as a message's do.
	Mentions []Mention
	// Edited is when the answered message was last edited, or zero.
	Edited time.Time
	// Gone is true when the answered message was deleted, or Discord did
	// not say what it was.
	Gone bool
	// Pinged is true when the answer mentions the author of what it
	// answers, as it does unless its author turned that off.
	Pinged bool
	// Attached is true when the answered message has files or cards, and
	// Sticker when it has a sticker: what stands for it where it has no
	// words.
	Attached, Sticker bool
}

// Equal reports whether two replies show the same.
func (r Reply) Equal(o Reply) bool {
	return r.ID == o.ID && r.Author == o.Author && r.Content == o.Content && r.Gone == o.Gone && r.Pinged == o.Pinged && r.Edited.Equal(o.Edited) &&
		r.Attached == o.Attached && r.Sticker == o.Sticker && slices.Equal(r.Mentions, o.Mentions)
}

// PollResult is what Discord says in a channel when a poll there has
// closed.
type PollResult struct {
	// Poll is the message that asked. Question is empty for a message
	// that is no such notice.
	Poll     ID
	Question string
	// Winner is the answer with the most votes, with its emoji; empty
	// when none won.
	Winner      string
	WinnerEmoji Emoji
	// WinnerVotes of Total were for it.
	WinnerVotes, Total int
}

// Outgoing is a message to send.
type Outgoing struct {
	Content string
	// Nonce comes back on the message's MessageCreated.
	Nonce string
	// ReplyTo, when valid, is the message this one answers.
	ReplyTo ID
	// Quiet leaves whoever is answered untold.
	Quiet bool
	// Files are sent with the message as its attachments.
	Files []Upload
	// Sticker, when valid, is sent with the message. Files are not then.
	Sticker ID
	// Poll, when not nil, is asked with the message. Nothing else is
	// sent with it then.
	Poll *NewPoll
}

// Poll is a question a message asks, with answers to vote for.
type Poll struct {
	Question string
	Answers  []PollAnswer
	// Multi is true where more than one answer may be voted for.
	Multi bool
	// Ends is when the voting ends, and Closed is true once it has and
	// the votes are counted.
	Ends   time.Time
	Closed bool
}

// PollAnswer is one answer of a poll, with how many voted for it.
type PollAnswer struct {
	ID    int
	Text  string
	Emoji Emoji
	Votes int
	// Me is true when the account voted for it.
	Me bool
}

// Asked reports whether there is a poll at all.
func (p Poll) Asked() bool { return p.Question != "" || len(p.Answers) > 0 }

// Votes adds up the votes of a poll.
func (p Poll) Votes() int {
	n := 0
	for _, a := range p.Answers {
		n += a.Votes
	}
	return n
}

func (p Poll) Equal(o Poll) bool {
	return p.Question == o.Question && p.Multi == o.Multi && p.Closed == o.Closed && p.Ends.Equal(o.Ends) && slices.Equal(p.Answers, o.Answers)
}

// NewPoll is a poll to ask: its question, the answers, each with an
// emoji or without, and how long it stays open.
type NewPoll struct {
	Question string
	Answers  []PollAnswer
	Hours    int
	Multi    bool
}

// The limits of a poll.
const (
	MaxPollQuestion = 300
	MaxPollAnswer   = 55
	MaxPollAnswers  = 10
)

// Upload is a file to send with a message.
type Upload struct {
	Name string
	Data []byte
	// Description is what a picture shows, for those who do not see it,
	// and Spoiler covers the file until it is asked for.
	Description string
	Spoiler     bool
}

// MaxUploadSize is the largest file Discord takes from an account that
// pays for nothing, and MaxUploads how many one message carries.
const (
	MaxUploadSize = 10 << 20
	MaxUploads    = 10
)

// Notice is what a notice in a channel is about.
type Notice int

const (
	NoticeOther Notice = iota
	NoticeJoin
	NoticeLeave
	NoticeBoost
	NoticePin
	NoticeCall
	NoticeEdit
	NoticeThread
)

// Message is one message of a channel.
type Message struct {
	ID        ID
	ChannelID ID
	// GuildID is the server the message is in, where it is known: 0 for
	// one of a direct message.
	GuildID ID
	Author  User
	Content string
	// System, when not empty, makes the message a notice about the
	// channel in place of something its author wrote ("Ann pinned a
	// message."): the whole sentence, the author's name included.
	System string
	// Notice is what such a notice is about.
	Notice Notice
	// About is the message such a notice tells of, if it is known.
	About ID
	// Greet is the sticker that the account may greet someone who joined
	// with, or has no ID where it may not.
	Greet  Sticker
	Time   time.Time
	Edited time.Time // zero unless edited
	// Nonce is what Send was given, on the echo of a message this client
	// sent.
	Nonce string
	// Mentions names the mention tokens in Content, as far as the session
	// knows them.
	Mentions []Mention
	// Pinned is true for a message pinned to its channel.
	Pinned bool
	// MentionsMe is true for a message that mentions the account: by
	// name, through a role, or with @everyone.
	MentionsMe bool
	// Reply is the message this one answers, if any.
	Reply       Reply
	Attachments []Attachment
	Stickers    []Sticker
	Embeds      []Embed
	Reactions   []Reaction
	// Thread is the thread that was started from this message, if any.
	Thread ThreadRef
	// Components are the buttons and menus of a bot's message, or its
	// whole layout.
	Components []Component
	// App is the bot's application, for telling it what was pressed, and
	// Flags what Discord marks the message with.
	App   ID
	Flags uint64
	// Starter is whether it stands, first in a thread, for the message the
	// thread was begun from.
	Starter bool
	// Used is the command that asked for the message, if one did.
	Used CommandUse
	// Private is true for a message only this account sees, and Waiting
	// while the bot has yet to write it.
	Private, Waiting bool
	// Poll is the question the message asks, if it asks one.
	Poll Poll
	// PollResult, with a Question, makes the message Discord's notice
	// that a poll has closed. System says the same in words.
	PollResult PollResult
	// Forwarded says the message passes another on: its content and what
	// comes with it are that one's, which may be of another channel.
	Forwarded bool
	// Origin is where a forwarded message is from, as far as is known.
	Origin Origin
}

// silentFlag is what Discord marks a message with that was sent without a
// notification.
const silentFlag = 1 << 12

// Silent reports whether the message was sent without a notification.
func (m Message) Silent() bool { return m.Flags&silentFlag != 0 }

// Origin is the message a forward passes on.
type Origin struct {
	GuildID, ChannelID, MessageID ID
	// Time is when it was sent.
	Time time.Time
}

// Equal reports whether two messages show the same.
func (m Message) Equal(o Message) bool {
	return m.ID == o.ID && m.ChannelID == o.ChannelID && m.Author == o.Author &&
		m.Content == o.Content && m.System == o.System && m.Notice == o.Notice && m.About == o.About && m.Greet == o.Greet && m.Time.Equal(o.Time) && m.Edited.Equal(o.Edited) &&
		m.Nonce == o.Nonce && m.Pinned == o.Pinned && m.MentionsMe == o.MentionsMe && m.Reply.Equal(o.Reply) && m.Thread == o.Thread &&
		slices.Equal(m.Mentions, o.Mentions) && slices.Equal(m.Attachments, o.Attachments) && slices.Equal(m.Stickers, o.Stickers) &&
		slices.EqualFunc(m.Embeds, o.Embeds, Embed.Equal) && slices.EqualFunc(m.Components, o.Components, Component.Equal) &&
		m.App == o.App && m.Flags == o.Flags && m.Used == o.Used && m.Private == o.Private && m.Waiting == o.Waiting && m.Forwarded == o.Forwarded && m.Origin == o.Origin && slices.Equal(m.Reactions, o.Reactions) && m.Poll.Equal(o.Poll) && m.PollResult == o.PollResult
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

// SearchPageSize is how many messages one page of a search holds.
const SearchPageSize = 25

// SearchQuery is what to look for: in a guild, or with Guild Home in the
// one direct message Channel. Every filter that is set must hold.
type SearchQuery struct {
	Guild ID
	// Channel, when valid, keeps to one channel of the guild.
	Channel  ID
	Content  string
	Author   ID
	Mentions ID
	// Has asks for messages with something: "image", "link", "file"...
	Has string
	// AuthorType asks for who wrote it: "user", "bot" or "webhook".
	AuthorType string
	// Pinned, "true" or "false", asks whether it is pinned.
	Pinned string
	// After and Before keep to the messages between two IDs, which are
	// also moments. Zero is no bound.
	After, Before ID
	// Order is which results come first.
	Order SearchOrder
	// Offset is how many results to skip.
	Offset int
	// More are further values of the filters above, as Discord's search
	// takes several of each: a message by any of the authors, in any of
	// the channels, that mentions any of those named, and has every kind
	// of thing asked for.
	More SearchMore
}

// GuildTemplate is one of the templates Discord's client makes a server
// from: its code.
type GuildTemplate string

const (
	TemplateBlank      GuildTemplate = "2TffvPucqHkN"
	TemplateFriends    GuildTemplate = "hgM48av5Q69A"
	TemplateStudyGroup GuildTemplate = "FbwUwRp4j8Es"
	TemplateSchoolClub GuildTemplate = "Ctg7PUHcQmZu"
	TemplateGaming     GuildTemplate = "hvtBQMfw6uSJ"
	TemplateLocal      GuildTemplate = "64UDvRNCC52Y"
	TemplateCreators   GuildTemplate = "6exdzMgjZgah"
)

// MaxGuildName is how long Discord lets a server's name be.
const MaxGuildName = 100

// Scheduled is a message Discord is to send later.
type Scheduled struct {
	ID, ChannelID ID
	Content       string
	At            time.Time
}

// Saved is a message the account kept for later: a bookmark, or with Due
// a reminder to come back to it then.
type Saved struct {
	Message Message
	At, Due time.Time
}

// SearchMore is what a search's filters hold beyond their first value.
// It is a comparable value, so that queries can be told apart with ==:
// each list is written with commas between its values.
type SearchMore struct {
	Authors, Mentions, Channels, Has, AuthorTypes string
}

// Add puts one more value at the end of a list of SearchMore.
func (SearchMore) Add(list, value string) string {
	if list == "" {
		return value
	}
	return list + "," + value
}

// List is the values of a list of SearchMore.
func (SearchMore) List(list string) []string {
	if list == "" {
		return nil
	}
	return strings.Split(list, ",")
}

// SearchOrder is how what a search found is ordered.
type SearchOrder int

const (
	SearchNewest SearchOrder = iota
	SearchOldest
	// SearchRelevant puts first what matches the words best.
	SearchRelevant
)

// SearchPage is one page of what a search found, the latest first.
type SearchPage struct {
	Messages []Message
	// Total is about how many messages match in all.
	Total int
}

// Event is something the session heard. The concrete types are below.
type Event interface{ event() }

// MessageCreated is a new message in a channel.
type MessageCreated struct {
	Message Message
	// GuildID is the server the channel is in, or Home.
	GuildID ID
	// Notify is whether the account's settings on Discord ask to be told
	// of the message. It takes no account of its status.
	Notify bool
}

// MessageUpdated is an edit. Only the fields Discord sent are trustworthy;
// the session fills the rest from what it knows.
type MessageUpdated struct{ Message Message }

// Reacted is one reaction given to a message, or taken back. It is told
// apart from an edit because Discord tells it of any message, also of one
// the session no longer keeps.
type Reacted struct {
	ChannelID, MessageID ID
	Emoji                Emoji
	// Mine is whether the account is the one who reacted.
	Mine bool
	// Added is false for a reaction taken back.
	Added bool
	// Super is true for a super reaction, whose emoji has Colors.
	Super  bool
	Colors [3]string
}

// ReactionsCleared is every reaction of a message taken away, or with a
// valid Emoji every one with that emoji.
type ReactionsCleared struct {
	ChannelID, MessageID ID
	Emoji                Emoji
	// All is true when no emoji was named.
	All bool
}

// MessageDeleted is a message taken away.
type MessageDeleted struct{ ChannelID, ID ID }

// TypingStarted says someone began typing in a channel. Nothing says they
// stopped: it lapses after about ten seconds, or with their message.
type TypingStarted struct {
	ChannelID ID
	User      User
}

// MembersChanged says the member lists of a guild's channels, or with
// Home those of the direct messages, differ from before.
type MembersChanged struct{ GuildID ID }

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

func (MessageCreated) event()   {}
func (MessageUpdated) event()   {}
func (MessageDeleted) event()   {}
func (Reacted) event()          {}
func (ReactionsCleared) event() {}
func (GuildsChanged) event()    {}
func (ReadChanged) event()      {}
func (TypingStarted) event()    {}
func (MembersChanged) event()   {}
func (ConnChanged) event()      {}

// ErrBadToken is what a Connector returns when Discord refuses the token.
var ErrBadToken = errors.New("discord refused the token")

// Session is one signed-in account. Its methods are safe to call from any
// goroutine; the ones taking a context may block on the network.
type Session interface {
	Manager
	Admin
	Dresser
	Planner
	Caller
	// Me is the account signed in.
	Me() User
	// Self is how the account shows itself to others.
	Self() Self
	// SetStatus changes how the account shows, for as long as lasts says
	// or, with 0, for good; then it is online again. SetCustomStatus
	// changes the line it says about itself. Either arrives as a
	// SelfChanged.
	SetStatus(ctx context.Context, status Status, lasts time.Duration) error
	SetCustomStatus(ctx context.Context, text string) error
	// Options are the choices Discord keeps for the account, and
	// SetOptions changes those that differ. A change arrives as an
	// OptionsChanged.
	Options() Options
	SetOptions(ctx context.Context, o Options) error
	// Privacy is what the account lets Discord and others know of it, and
	// SetPrivacy changes what differs from old.
	Privacy(ctx context.Context) (Privacy, error)
	SetPrivacy(ctx context.Context, old, now Privacy) error
	// Devices are where the account is signed in, this client first.
	Devices(ctx context.Context) ([]Device, error)
	// Grants are the apps the account let in, the last one first, and
	// Revoke shuts one out again.
	Grants(ctx context.Context) ([]Grant, error)
	Revoke(ctx context.Context, grant ID) error
	// Connected are the accounts elsewhere that the account is connected
	// with. ShowConnected puts one on its profile or takes it off, and
	// Disconnect lets go of it.
	Connected(ctx context.Context) ([]Connection, error)
	ShowConnected(ctx context.Context, c Connection, shown bool) error
	Disconnect(ctx context.Context, c Connection) error
	// Guilds lists the servers in the order the user keeps them.
	Guilds() []Guild
	// LeaveGuild takes the account out of a server.
	LeaveGuild(ctx context.Context, guild ID) error
	// Channels lists the channels of a guild the account can see, sorted
	// as Discord shows them: channels with no category first, then each
	// category followed by its channels. Channels(Home) lists the direct
	// messages, the one with the latest message first.
	Channels(guild ID) []Channel
	// Messages returns up to limit messages of a channel, oldest first:
	// the latest ones, or with a valid before the ones just before it.
	Messages(ctx context.Context, channel ID, before ID, limit int) ([]Message, error)
	// MessagesAfter are those that came just after one, oldest first.
	MessagesAfter(ctx context.Context, channel, after ID, limit int) ([]Message, error)
	// Send posts a message to a channel. The message also arrives as a
	// MessageCreated carrying the nonce.
	Send(ctx context.Context, channel ID, out Outgoing) (Message, error)
	// Edit replaces the content of one of the account's messages. The
	// change also arrives as a MessageUpdated.
	Edit(ctx context.Context, channel, message ID, content string) (Message, error)
	// SetFiles has a message of the account's keep these of its files, with
	// what they say of themselves and whether they are covered, and lose
	// the others.
	SetFiles(ctx context.Context, channel, message ID, files []Attachment) error
	// HideEmbeds takes the previews off a message, for everyone.
	HideEmbeds(ctx context.Context, message Message) error
	// Greet answers the notice that someone joined with the sticker that is
	// its Greet.
	Greet(ctx context.Context, notice Message) error
	// Delete takes a message away. That also arrives as a MessageDeleted.
	Delete(ctx context.Context, channel, message ID) error
	// React adds the account's reaction to a message, and Unreact takes
	// it back. The change also arrives as a MessageUpdated.
	React(ctx context.Context, channel, message ID, emoji Emoji) error
	Unreact(ctx context.Context, channel, message ID, emoji Emoji) error
	// Saved are the messages the account kept for later, the reminders
	// first. Save keeps one, as a reminder when due is not zero, and
	// Unsave lets it go.
	Saved(ctx context.Context) ([]Saved, error)
	Save(ctx context.Context, channel, message ID, due time.Time) (Saved, error)
	Unsave(ctx context.Context, channel, message ID) error
	// MoveChannel moves a channel of a server into a category, or with
	// a zero parent out of any, after another channel there, or first
	// with a zero after. It arrives as a GuildsChanged.
	MoveChannel(ctx context.Context, guild, channel, parent, after ID) error
	// Arrange keeps the order of the account's servers and the folders
	// they are in. It arrives as a GuildsChanged.
	Arrange(ctx context.Context, entries []RailEntry) error
	// Discover lists the servers open to all that fit a query, and says
	// how many there are in all.
	Discover(ctx context.Context, q DiscoverQuery) (DiscoverFound, error)
	// GuildCard is what Discord tells anyone of a server that shows
	// itself: the one behind a tag, say.
	GuildCard(ctx context.Context, guild ID) (Discovered, error)
	// Invited is the server an invite leads to, without going there; the
	// zero value if it leads nowhere, or no longer.
	Invited(ctx context.Context, code string) (Discovered, error)
	// StickerSource is where a sticker is from.
	StickerSource(ctx context.Context, sticker ID) (StickerHome, error)
	// EmojiSource is the server a custom emoji is from, with its emoji, if
	// anyone may join that; the zero Discovered otherwise.
	EmojiSource(ctx context.Context, emoji ID) (Discovered, []Emoji, error)
	// CreateGuild makes a server of the account's own from one of
	// Discord's templates, and answers with its ID. It arrives as a
	// GuildsChanged.
	CreateGuild(ctx context.Context, name string, template GuildTemplate) (ID, error)
	// Onboarding is what a server asks to give out channels and roles,
	// with what the account chose; SetOnboarding chooses again. Guide is
	// its guide for those new to it.
	Onboarding(ctx context.Context, guild ID) (Onboarding, error)
	SetOnboarding(ctx context.Context, guild ID, o Onboarding, chosen []ID) error
	Guide(ctx context.Context, guild ID) (Guide, error)
	// Schedule has Discord send a message to a channel later, Scheduled
	// are the ones waiting to be sent, and Unschedule gives one up.
	Schedule(ctx context.Context, channel ID, content string, at time.Time) (Scheduled, error)
	Scheduled(ctx context.Context) ([]Scheduled, error)
	Unschedule(ctx context.Context, id ID) error
	// Vote votes for answers of a message's poll, by their IDs, in place
	// of what the account voted before: none takes its vote back.
	Vote(ctx context.Context, channel, message ID, answers []int) error
	// Forward passes a message on to another channel, as it is.
	Forward(ctx context.Context, to ID, msg Message) error
	// Reactors are those who reacted to a message with an emoji.
	Reactors(ctx context.Context, channel, message ID, emoji Emoji, super bool) ([]User, error)
	// UnreactOf takes back the reaction of someone else.
	UnreactOf(ctx context.Context, channel, message ID, emoji Emoji, user ID) error
	// ClearReactions takes everyone's reactions with an emoji off a
	// message, or with the zero Emoji all there are. It arrives as a
	// ReactionsCleared.
	ClearReactions(ctx context.Context, channel, message ID, emoji Emoji) error
	// Pins are the pinned messages of a channel, the latest pinned first.
	// Asking for them is to look at them: none is new after that.
	Pins(ctx context.Context, channel ID) ([]Message, error)
	// Mentions are the latest messages that mention the account, the
	// latest first, wherever they are.
	Mentions(ctx context.Context, which MentionFilter) ([]Message, error)
	// ForgetMention takes a message out of those.
	ForgetMention(ctx context.Context, message ID) error
	// Pin pins a message to its channel, or takes it down again. The
	// change also arrives as a MessageUpdated.
	Pin(ctx context.Context, channel, message ID, pinned bool) error
	// Search looks for messages.
	Search(ctx context.Context, q SearchQuery) (SearchPage, error)
	// Threads asks for a page of a channel's threads, or a forum's posts.
	Threads(ctx context.Context, channel ID, ask ThreadAsk) (ThreadPage, error)
	// ForumLook is how a forum asks for its posts to be shown.
	ForumLook(forum ID) ForumLook
	// ThreadNews is what is known of a thread now, and false for one that
	// is not. It changes with GuildsChanged and with the messages there.
	ThreadNews(thread ID) (ThreadNews, bool)
	// Thread is a thread as the list of channels has it, also one that is
	// not listed, and false for one that is not known.
	Thread(id ID) (Channel, bool)
	// Tags are the tags a forum offers.
	Tags(forum ID) []Tag
	// ShowThread lists a thread among its guild's channels from now on,
	// whether or not the account is in it. It reports whether the session
	// knows the thread.
	ShowThread(id ID) bool
	// StartThread starts a thread in a channel and lists it.
	StartThread(ctx context.Context, channel ID, n NewThread) (ID, error)
	// JoinThread puts the account in a thread, or takes it out, which
	// also ends its listing.
	JoinThread(ctx context.Context, id ID, join bool) error
	// CloseThread puts a thread away until someone writes in it again,
	// and LockThread keeps all but those who manage it from that.
	CloseThread(ctx context.Context, id ID) error
	LockThread(ctx context.Context, id ID, lock bool) error
	// Follow has what an announcement channel publishes posted in target,
	// a channel of a server the account may make webhooks in.
	Follow(ctx context.Context, channel, target ID) error
	// FollowSome has the account list only the channels of a server that
	// it follows, or all of them. FollowChannels follows some, or not; a
	// server all of whose channels were listed then lists some. They
	// arrive as a GuildsChanged.
	FollowSome(ctx context.Context, guild ID, on bool) error
	FollowChannels(ctx context.Context, guild ID, on bool, channels ...ID) error
	// PinChannel keeps a channel over the others, or not.
	PinChannel(ctx context.Context, guild, channel ID, on bool) error
	// SetMuted mutes a channel, or without one a whole guild, or ends
	// that. The change arrives as a GuildsChanged.
	SetMuted(ctx context.Context, guild, channel ID, m Mute) error
	// Interact tells a bot that a button of its message was pressed, or
	// what was chosen in a menu, and waits for it to answer. What it does
	// arrives as events: a message, a change of one, or a FormOpened.
	Interact(ctx context.Context, msg Message, c Component, values []string) error
	// SubmitForm answers a form.
	SubmitForm(ctx context.Context, form Form, answers Answers) error
	// Commands are the commands the account may use in a channel.
	Commands(ctx context.Context, channel ID) ([]Command, error)
	// RunCommand uses one, and waits for the bot as Interact does.
	RunCommand(ctx context.Context, channel ID, c Command, answers Answers) error
	// RunOnMessage uses one that is run on a message.
	RunOnMessage(ctx context.Context, msg Message, c Command) error
	// Complete asks the bot to complete what is typed in a field.
	Complete(ctx context.Context, channel ID, c Command, answers Answers, field string) ([]Choice, error)
	// Roles are the roles of a guild, the highest first.
	Roles(guild ID) []Role
	// CreateInvite makes an invite that leads to a channel of a guild and
	// returns its link. One like it that is still good may be returned
	// instead.
	CreateInvite(ctx context.Context, channel ID, o InviteOptions) (string, error)
	// ChannelName is the name of a channel or thread, or "" if the
	// session does not know it.
	ChannelName(channel ID) string
	// Contacts are the accounts this one has a relation to, by name.
	Contacts() []Contact
	// Profile asks for an account's profile, as the guild knows it, or
	// with Home as anyone does.
	Profile(ctx context.Context, guild, user ID) (Profile, error)
	// Glimpse is what the session already knows of an account as the
	// guild has it, without asking: its roles, when it joined, whether it
	// is around. A profile is shown with it until Discord's answer is
	// here. Its User is the zero one where the session knows none.
	Glimpse(guild, user ID) Profile
	// SetNote replaces the account's private note about another.
	SetNote(ctx context.Context, user ID, note string) error
	// Befriend asks the account with a username to be a friend, with a note
	// to it that may be empty. An answer of Discord's that says why not is a
	// Refused.
	Befriend(ctx context.Context, username, note string) error
	// SetRelation asks another account to be a friend or accepts that it
	// asked (RelationFriend), blocks it (RelationBlocked), or ends what
	// there is (RelationNone). The change arrives as a RelationsChanged.
	SetRelation(ctx context.Context, user ID, r Relation) error
	// SetFriendNickname has a friend go by another name in the direct
	// messages of this account, or by its own again with "".
	SetFriendNickname(ctx context.Context, user ID, name string) error
	// SetIgnored has the account hear less of another, or as before. The
	// change arrives as a RelationsChanged.
	SetIgnored(ctx context.Context, user ID, on bool) error
	// OpenDM is the direct message channel with another account, made if
	// there is none.
	OpenDM(ctx context.Context, user ID) (ID, error)
	// Requests are the direct messages of accounts that this one has not
	// taken up yet, the latest first. They are not among the channels.
	Requests() []Channel
	// RequestPreviews reads the last message of each of those asked for.
	RequestPreviews(ctx context.Context, channels []ID) (map[ID]Message, error)
	// AnswerRequest takes a request up as a direct message, or turns it
	// down.
	AnswerRequest(ctx context.Context, channel ID, accept bool) error
	// LastActivity is when a direct message last had a message.
	LastActivity(channel ID) time.Time
	// LeaveGroups leaves groups without a word in any of them.
	LeaveGroups(ctx context.Context, groups []ID) error
	// CloseDM takes a direct message off the list, or leaves a group.
	CloseDM(ctx context.Context, channel ID) error
	// OpenGroup makes a group direct message with several accounts.
	OpenGroup(ctx context.Context, users []ID) (ID, error)
	// AddToGroup has more accounts in a group, and EditGroup changes its
	// name or its picture.
	AddToGroup(ctx context.Context, channel ID, users []ID) error
	EditGroup(ctx context.Context, channel ID, e GroupEdit) error
	// Emojis are the custom emoji of a guild, none for Home.
	Emojis(guild ID) []Emoji
	// Stickers are the stickers of a guild, none for Home.
	Stickers(ctx context.Context, guild ID) ([]Sticker, error)
	// Premium reports whether the account has Nitro, and so may use the
	// emoji and stickers of one server in another, and animated emoji.
	Premium() bool
	// StickerSets are the stickers of every server the account is in that
	// has some, as far as the session knows them without asking.
	StickerSets() []StickerSet
	// GIFs searches for GIFs, or with no query gives the popular ones.
	GIFs(ctx context.Context, query string) ([]GIF, error)
	// GIFCategories are the searches for GIFs Discord offers, the first
	// the popular ones, whose Name is "".
	GIFCategories(ctx context.Context) ([]GIFCategory, error)
	// FavoriteGIFs are those the account keeps, the last one first, and
	// KeepGIF adds one to them or takes it out.
	FavoriteGIFs(ctx context.Context) ([]GIF, error)
	KeepGIF(ctx context.Context, g GIF, keep bool) error
	// FavoriteExpressions are the emoji and the stickers the account keeps,
	// and KeepEmoji and KeepSticker add one to them, as the last, or take
	// it out.
	FavoriteExpressions(ctx context.Context) (Expressions, error)
	KeepEmoji(ctx context.Context, key string, keep bool) error
	KeepSticker(ctx context.Context, sticker ID, keep bool) error
	// Members is a channel's member list as the session holds it now. It
	// does not block: what Discord has yet to send arrives later, with a
	// MembersChanged.
	Members(channel ID) MemberList
	// Typing tells a channel the account is typing in it, for about ten
	// seconds.
	Typing(ctx context.Context, channel ID) error
	// MarkRead records that the account has read a channel up to a
	// message. It does not block: Discord is told in the background.
	MarkRead(channel, message ID)
	// MarkAllRead marks channels read up to their latest messages.
	MarkAllRead(channels []ID)
	// MarkUnread makes a message, and those after it, unread again.
	MarkUnread(ctx context.Context, channel, message ID) error
	// SetNotify sets which messages the account is told of: those of a
	// channel, or of the whole guild when channel is zero.
	SetNotify(ctx context.Context, guild, channel ID, n Notify) error
	// Notices is what else the account is told of in a server, and
	// SetNotices changes what differs from old.
	Notices(guild ID) Notices
	SetNotices(ctx context.Context, guild ID, old, now Notices) error
	// LastRead is the message the account has read a channel up to, or 0
	// when that is not known.
	LastRead(channel ID) ID
	// Latest is when the last message of a channel was written, or zero.
	Latest(channel ID) time.Time
	// Subscribe has fn called with every event, on a goroutine of the
	// session's, in order. The returned func ends it.
	Subscribe(fn func(Event)) (cancel func())
	// Close ends the session.
	Close() error
}

// Connector signs in with a token. It returns once the session has its
// first state, or with ErrBadToken, or with the context's error.
type Connector func(ctx context.Context, token string) (Session, error)

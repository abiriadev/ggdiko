package backend

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"
)

// Relation is what another account is to this one.
type Relation int

const (
	RelationNone Relation = iota
	RelationFriend
	RelationBlocked
	// RelationIncoming is an account that asked to be a friend, and
	// RelationOutgoing one that was asked.
	RelationIncoming
	RelationOutgoing
)

// Contact is an account this one has a relation to.
type Contact struct {
	// User has the nickname for its name, if this account gave it one:
	// Nickname, where Called is what it is called without.
	User     User
	Nickname string
	Called   string
	// Ignored is whether the account chose to hear less of them, which
	// they are not told. It may ignore one it is nothing else to.
	Ignored  bool
	Relation Relation
	Status   Status
	Activity string
	Doing    Doing
	// Now is the first of what it plays, hears or watches, or the zero one:
	// its own words are none.
	Now Activity
}

// SortContacts orders contacts by name.
func SortContacts(cs []Contact) {
	names := make(map[ID]string, len(cs))
	for _, c := range cs {
		names[c.User.ID] = strings.ToLower(c.User.Name)
	}
	slices.SortFunc(cs, func(a, b Contact) int {
		return cmp.Or(strings.Compare(names[a.User.ID], names[b.User.ID]), cmp.Compare(a.User.ID, b.User.ID))
	})
}

// Role is a role of a server's.
type Role struct {
	ID   ID
	Name string
	// Color is 0xRRGGBB, or 0 for none.
	Color uint32
	// Permissions are what it lets its members do.
	Permissions Permissions
	// Hoist lists its members apart, and Mentionable lets anyone mention
	// it.
	Hoist, Mentionable bool
	// Managed is true for the role of a bot or the like, which cannot be
	// given or deleted.
	Managed bool
	// Below is whether the account ranks above it, and so may change it.
	Below bool
	// Color2 and Color3 are the further colors of a gradient, or 0.
	Color2, Color3 uint32
	// Icon is the role's picture: an address, or an emoji, or "".
	Icon string
}

// Profile is what an account tells about itself, and what is known of it.
type Profile struct {
	User     User
	Bio      string
	Pronouns string
	// Banner is the address of the picture across the top of the profile,
	// if it has one, and Accent the color to have there without one, as
	// 0xRRGGBB plus 1<<24 to tell black from none.
	Banner string
	Accent uint32
	// Status and Activity are whether it is around and what it is doing,
	// as far as this account hears of it.
	Status   Status
	Activity string
	// Doing is the same in its parts, and Activities all of it.
	Doing      Doing
	Activities []Activity
	// Nick is its nickname in the server it is seen from, if any.
	Nick string
	// Main is its name where no server gives it another.
	Main string
	// Joined is when it joined the server it is seen from, or zero.
	Joined time.Time
	// Roles are its roles there, the highest first.
	Roles []Role
	// Below is whether this account ranks above it there, and so may
	// moderate it.
	Below bool
	// TimedOut is until when it may not write there, or zero.
	TimedOut time.Time
	// Mutual are the servers both accounts are in, and MutualFriends
	// counts the friends they share.
	Mutual        []MutualGuild
	MutualFriends int
	// Friends are the friends they share, where Discord names them.
	Friends []User
	// Note is what this account noted down about it, for itself alone.
	Note string
	// Theme are the two colors of a profile that has a theme, each as
	// 0xRRGGBB plus 1<<24, or zeros.
	Theme [2]uint32
	// Badges are the badges Discord shows on the profile.
	Badges []Badge
	// Private is whether the account keeps its profile to its friends,
	// so that some of it is left out here.
	Private bool
	// Discrim is the four digits after a bot's name, or "".
	Discrim string
	// Connections are the accounts elsewhere it shows on its profile.
	Connections []Connection
	// NameStyle is how it has its name drawn, if it chose so.
	NameStyle NameStyle
	// FriendsSince is when the two became friends, or zero.
	FriendsSince time.Time
	// Effect is the moving picture laid over the profile, by the ID of
	// what was bought, or zero: Showcase tells what it is.
	Effect ID
	// Widgets are what the account put on its board.
	Widgets []Widget
}

// WidgetKind is what a widget of a profile's board shows.
type WidgetKind int

const (
	// WidgetFavorite is the one game the account likes best, WidgetCurrent
	// those it plays now, WidgetPlayed those it likes and WidgetWanted
	// those it wants to play.
	WidgetFavorite WidgetKind = iota
	WidgetCurrent
	WidgetPlayed
	WidgetWanted
)

// Widget is a card of a profile's board.
type Widget struct {
	Kind  WidgetKind
	Games []WidgetGame
}

// WidgetGame is a game on a widget, with what the account says of it: in
// its words, and in tags as Discord names them, "looking_for_tips".
type WidgetGame struct {
	Game    ID
	Comment string
	Tags    []string
}

// Game is a game as Discord knows it: its icon, and its cover, which is
// three wide to four high.
type Game struct {
	ID                      ID
	Name, IconURL, CoverURL string
}

// ProfileEffect is a moving picture laid over a profile: its layers, the
// lowest first, and the one still picture that stands for them.
type ProfileEffect struct {
	Name     string
	StillURL string
	Layers   []EffectLayer
}

// EffectLayer is a picture of an effect: shown from Start on for Length,
// and if it loops again after each Pause.
type EffectLayer struct {
	URL                  string
	Start, Length, Pause time.Duration
	Loop                 bool
}

// Connection is an account elsewhere shown on a profile.
type Connection struct {
	// Kind is the service as Discord names it: "github", "domain",
	// "spotify" and so on.
	Kind string
	// Name is the account's name there, and ID what the service knows
	// it by.
	Name, ID string
	Verified bool
	// Shown is whether others see it on the profile.
	Shown bool
}

// Style is the look of the account's name.
func (u User) Style() NameStyle {
	st := NameStyle{Font: u.NameFont, Effect: u.NameEffect}
	for _, c := range u.NameColors {
		if c != 0 {
			st.Colors = append(st.Colors, c&0xffffff)
		}
	}
	return st
}

// NameStyle is the look an account gave its display name: one of
// Discord's fonts and effects by their numbers, and the effect's colors
// as 0xRRGGBB. The zero value is the plain name.
type NameStyle struct {
	Font, Effect int
	Colors       []uint32
}

// Equal reports whether the two draw a name the same.
func (s NameStyle) Equal(o NameStyle) bool {
	return s.Font == o.Font && s.Effect == o.Effect && slices.Equal(s.Colors, o.Colors)
}

// MutualGuild is a server two accounts are both in.
type MutualGuild struct {
	ID            ID
	Name, IconURL string
	// Nick is the other account's nickname there, if it has one.
	Nick string
}

// Badge is a badge of a profile: what it says, and its picture. Key is
// what its BadgeCard goes by.
type Badge struct {
	Key, Name, IconURL string
}

// BadgeCard is what a badge tells of itself under the pointer.
type BadgeCard struct {
	// Of is what the badge is of, where Title is how far one got in it:
	// "Server Boosting" and "Gold".
	Of, Title string
	// Says is a line about it, such as since when.
	Says string
	// Picture is the address of its large picture.
	Picture string
}

// RelationsChanged says Contacts differ from before.
type RelationsChanged struct{}

func (RelationsChanged) event() {}

// Self is how the account shows itself to others.
type Self struct {
	Status Status
	// Custom is the line it wrote about itself, if any.
	Custom string
}

// SelfChanged says Self differs from before.
type SelfChanged struct{}

func (SelfChanged) event() {}

// MembersNamed says how a guild knows some of its members: by which name
// and picture. Messages read before may show them otherwise.
type MembersNamed struct {
	GuildID ID
	Users   []User
}

func (MembersNamed) event() {}

// Named is the message with the accounts in it shown as in users, by ID.
func (m Message) Named(users map[ID]User) Message {
	show := func(who *User) {
		if u, ok := users[who.ID]; ok {
			who.Name, who.AvatarURL, who.NewHere = u.Name, u.AvatarURL, u.NewHere
			who.Color, who.Color2, who.Color3 = u.Color, u.Color2, u.Color3
			who.RoleIcon, who.RoleIconName = u.RoleIcon, u.RoleIconName
			if u.Decoration != "" {
				who.Decoration = u.Decoration
			}
		}
	}
	show(&m.Author)
	show(&m.Reply.Author)
	show(&m.Used.User)
	cloned := false
	for i, mn := range m.Mentions {
		u, ok := users[mn.ID]
		if mn.Kind != MentionUser || !ok || u.Name == mn.Name {
			continue
		}
		if !cloned {
			m.Mentions, cloned = slices.Clone(m.Mentions), true
		}
		m.Mentions[i].Name = u.Name
	}
	return m
}

// OwnProfile is the account's own profile as it can be changed: the one
// it has everywhere, or what a server has in place of parts of that.
type OwnProfile struct {
	// Name is the display name, or in a server the nickname.
	Name          string
	Pronouns, Bio string
	// AvatarURL and BannerURL are "" for none: in a server, for none of
	// the server's own.
	AvatarURL, BannerURL string
	// Accent is the color in place of a banner, and Theme the two colors
	// of the profile, each as 0xRRGGBB plus 1<<24, or 0 for none.
	Accent uint32
	Theme  [2]uint32
	// Decoration, Nameplate and Effect are what the account wears, by the
	// ID of what was bought, or zero.
	Decoration, Nameplate, Effect ID
	// Style is how its name is drawn.
	Style NameStyle
}

// ProfileEdit changes an OwnProfile: what is nil stays as it is. A
// picture of no bytes takes the picture away, a color of 0 the color, a
// zero ID what is worn, and a zero style the style.
type ProfileEdit struct {
	Decoration, Nameplate *ID
	Style                 *NameStyle
	Name, Pronouns, Bio   *string
	Avatar, Banner        *[]byte
	Accent                *uint32
	Theme                 *[2]uint32
}

// CollectibleKind is what something bought in Discord's shop is.
type CollectibleKind int

const (
	CollectibleDecoration CollectibleKind = iota
	CollectibleEffect
	CollectibleNameplate
)

// Collectible is something the account bought to wear.
type Collectible struct {
	ID      ID // of what was bought
	Kind    CollectibleKind
	Name    string
	Picture string
	// Color is the color a nameplate lies on, as User.PlateColor.
	Color [2]uint32
	// At is when it was bought.
	At time.Time
}

// ServerTag is the tag of one of the account's servers, which the account
// can wear beside its name.
type ServerTag struct {
	// Guild is the server, and Name and IconURL what it is known by.
	Guild         ID
	Name, IconURL string
	// Text is the few letters of the tag, and Badge the address of its
	// little picture.
	Text, Badge string
}

// Showcase looks up what profiles show by ID.
type Showcase interface {
	// Games are the games with the IDs, those Discord knows, in no order.
	Games(ctx context.Context, ids []ID) ([]Game, error)
	// Effect is the effect of a profile bought as id.
	Effect(ctx context.Context, id ID) (ProfileEffect, error)
	// BadgeCards are what an account's badges tell of themselves, by the
	// Key of each.
	BadgeCards(ctx context.Context, user ID) (map[string]BadgeCard, error)
	// Recent is what an account did lately, the latest first.
	Recent(ctx context.Context, user ID) ([]Activity, error)
}

// Dresser is how an account changes how it looks to others.
type Dresser interface {
	Showcase
	// ServerTags are the tags the account can wear, in the order it keeps
	// its servers.
	ServerTags() []ServerTag
	// WearTag puts the tag of a server on in place of the one worn, and
	// with Home takes it off. It arrives as a SelfChanged.
	WearTag(ctx context.Context, guild ID) error
	// OwnProfile reads the account's profile: everywhere for Home, else in
	// a server.
	OwnProfile(ctx context.Context, guild ID) (OwnProfile, error)
	EditProfile(ctx context.Context, guild ID, e ProfileEdit) error
	// Collectibles are what the account bought to wear.
	Collectibles(ctx context.Context) ([]Collectible, error)
}

// Animate is when stickers move.
type Animate int

const (
	AnimateAlways Animate = iota
	// AnimateTouched moves them while the pointer is over them.
	AnimateTouched
	AnimateNever
)

// Options are the choices Discord keeps for the account, the same in each
// of its clients.
type Options struct {
	// Known is whether Discord told them: without it they are its
	// defaults.
	Known bool
	// Uploaded and Linked show pictures and videos in a chat: those sent
	// as files, and those a link leads to.
	Uploaded, Linked bool
	// Embeds shows the cards of links, and Reactions the emoji under
	// messages.
	Embeds, Reactions bool
	// GIFs and Emoji let those move by themselves; Stickers says when
	// stickers do.
	GIFs, Emoji bool
	Stickers    Animate
	// Emoticons turns a typed :) into an emoji as it is sent.
	Emoticons bool
	// Compact puts each message on a line, as IRC does.
	Compact bool
	// TTS lets /tts messages be spoken.
	TTS bool
	// Developer offers the IDs of things in their menus.
	Developer bool
	// ServerDMs lets members of a newly joined server write to the
	// account directly.
	ServerDMs bool
	// AskAnyone, AskFriendsOf and AskMembers are who may send the account
	// friend requests: everyone, friends of its friends, and those who
	// share a server with it. The first holds only with the other two.
	AskAnyone, AskFriendsOf, AskMembers bool
	// Activity shares what the account plays.
	Activity bool
}

// DefaultOptions are those of a new account.
func DefaultOptions() Options {
	return Options{
		Uploaded: true, Linked: true, Embeds: true, Reactions: true, GIFs: true, Emoji: true, Emoticons: true, TTS: true,
		ServerDMs: true, Activity: true, AskAnyone: true, AskFriendsOf: true, AskMembers: true,
	}
}

// OptionsChanged says Options differ from before.
type OptionsChanged struct{}

func (OptionsChanged) event() {}

// Refused is an error that says to the user, in Discord's words, why
// something asked for was not done.
type Refused string

func (r Refused) Error() string { return string(r) }

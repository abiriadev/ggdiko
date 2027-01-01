package backend

import (
	"context"
	"time"
)

// GuildSettings is what a server is set to beyond its name and picture.
type GuildSettings struct {
	Description string
	// SystemChannel is where Discord writes of those who come, and the
	// four after it are what it writes there.
	SystemChannel                             ID
	Welcome, WelcomeReplies, BoostNotes, Tips bool
	// MentionsOnly is true if those who chose nothing are told only of
	// their mentions.
	MentionsOnly bool
	// IdleChannel is the voice channel that those idle for IdleAfter are
	// moved to, if any.
	IdleChannel ID
	IdleAfter   time.Duration
	// Verification is what an account needs to write, from 0, nothing,
	// to 4, a phone. Filter is whose pictures are checked: 0 nobody's,
	// 1 of those without roles, 2 everybody's.
	Verification, Filter int
	// NoFeed hides what the members play from the server.
	NoFeed bool
	// BoostBar shows the progress of the boosts over the channels.
	BoostBar bool
	// Boosts and BoostLevel are read only.
	Boosts, BoostLevel int
	// Community is read only here: see EnableCommunity. What follows is for
	// communities only: where the rules are, where Discord writes to those
	// who run the server, and what of it on their safety, and the language
	// the server is in, as "en-US".
	Community              bool
	Rules, Updates, Safety ID
	Language               string
	// Alerts tells the channel of Safety, or that of Updates, when many
	// come or write at once.
	Alerts bool
	// TwoFactor asks those who moderate for a second factor, which only an
	// owner who has one can change: OwnFactor is whether this account has.
	TwoFactor, OwnFactor bool
	// PruneAdmins leaves the pruning of members to administrators.
	PruneAdmins bool
	// Widget is whether the server can be embedded in a page, and
	// WidgetChannel where its invite leads.
	Widget        bool
	WidgetChannel ID
}

// CommunityStart is what a server that becomes a community is asked: where
// its rules are and where Discord writes to those who run it, and whether
// to make a channel for either.
type CommunityStart struct {
	Rules, Updates       ID
	NewRules, NewUpdates bool
}

// RiskyPermissions are what everyone in a community may not do.
const RiskyPermissions = MayAdminister | MayManageServer | MayManageChannels | MayManageRoles | MayKick | MayBan |
	MayMentionEveryone | MayManageEmoji | MayManageEvents | MayTimeOut | 1<<13 | 1<<43 | MayMakeEvents // messages, making emoji and events

// Pauses are until when a server lets nobody in by invites, and until when
// its members cannot write to one another that are no friends. Zero is for
// what is not paused.
type Pauses struct{ Invites, Messages time.Time }

// Sound is a sound of a server's soundboard.
type Sound struct {
	ID    ID
	Name  string
	Emoji string
	By    User
	URL   string
}

// MemberRecord is a member as the server's settings list them.
type MemberRecord struct {
	User            User
	Joined, Created time.Time
	// Invite is the code the member came by, if Discord knows.
	Invite string
	Roles  []Role
}

// Webhook writes to a channel for a program that has its URL.
type Webhook struct {
	ID        ID
	Name      string
	Channel   ID
	AvatarURL string
	URL       string
	By        User
}

// App is a bot or other integration a server has.
type App struct {
	ID      ID
	Name    string
	IconURL string
	By      User
	Added   time.Time
}

// AutoKind is what a rule of AutoMod looks for.
type AutoKind int

const (
	AutoWords    AutoKind = 1
	AutoSpam     AutoKind = 3
	AutoFlagged  AutoKind = 4
	AutoMentions AutoKind = 5
	// AutoNames looks at what the members call themselves.
	AutoNames AutoKind = 6
)

// AutoRule is a rule of AutoMod.
type AutoRule struct {
	ID      ID
	Name    string
	Kind    AutoKind
	Enabled bool
	// Words and Patterns are looked for by rules of words and of names, and
	// Allow let through by those and by an AutoFlagged one.
	Words, Patterns, Allow []string
	// Profanity, Sexual and Slurs are what an AutoFlagged rule flags.
	Profanity, Sexual, Slurs bool
	// Mentions is how many an AutoMentions rule lets a message have.
	Mentions int
	// Raids has it look for raids of mentions too.
	Raids bool
	// Block stops the message, or with AutoNames all the member would do,
	// Alert tells a channel of it, and Timeout silences its author for so
	// long. Message is what the author of a blocked one is told.
	Block   bool
	Message string
	Alert   ID
	Timeout time.Duration
	// PassRoles and PassChannels are what the rule passes over.
	PassRoles, PassChannels []ID
}

// TemplateLink is the template made of a server, by whose code others
// make servers like it.
type TemplateLink struct {
	Code, Name, Description string
	Uses                    int
	// Stale is true if the server changed since.
	Stale bool
}

// URL is the link that makes a server from the template.
func (t TemplateLink) URL() string { return "https://discord.new/" + t.Code }

// Admin is what the settings of a server do beyond Manager.
type Admin interface {
	GuildSettings(ctx context.Context, guild ID) (GuildSettings, error)
	// SetGuildSettings changes what differs between was and now.
	SetGuildSettings(ctx context.Context, guild ID, was, now GuildSettings) error
	// SetGuildProfile sends what of a server's card differs.
	SetGuildProfile(ctx context.Context, guild ID, was, now GuildProfile) error
	// EnableCommunity makes a server a community, and DisableCommunity ends
	// that.
	EnableCommunity(ctx context.Context, guild ID, c CommunityStart) error
	DisableCommunity(ctx context.Context, guild ID) error
	// DeleteGuild ends a server of the account's own, for good.
	DeleteGuild(ctx context.Context, guild ID) error

	// ServerRules are what members agree to before they write, and
	// whether they are asked to.
	ServerRules(ctx context.Context, guild ID) (rules []string, on bool, err error)
	SetServerRules(ctx context.Context, guild ID, rules []string, on bool) error
	// Newcomers is how a community greets those new to it.
	Newcomers(ctx context.Context, guild ID) (Newcomers, error)
	SetNewcomers(ctx context.Context, guild ID, was, now Newcomers) error

	AddSticker(ctx context.Context, guild ID, name, emoji, filename string, picture []byte) error
	EditSticker(ctx context.Context, guild, sticker ID, name string) error
	DeleteSticker(ctx context.Context, guild, sticker ID) error

	Sounds(ctx context.Context, guild ID) ([]Sound, error)
	AddSound(ctx context.Context, guild ID, name, emoji, filename string, sound []byte) error
	DeleteSound(ctx context.Context, guild, sound ID) error

	// SearchMembers lists the members whose names start with query, or the
	// newest without one.
	SearchMembers(ctx context.Context, guild ID, query string) ([]MemberRecord, error)
	// PruneCount is how many members without roles were not seen for so
	// many days, and Prune removes them.
	PruneCount(ctx context.Context, guild ID, days int) (int, error)
	Prune(ctx context.Context, guild ID, days int) (int, error)

	Webhooks(ctx context.Context, guild ID) ([]Webhook, error)
	CreateWebhook(ctx context.Context, channel ID, name string) error
	EditWebhook(ctx context.Context, webhook ID, name string, channel ID) error
	DeleteWebhook(ctx context.Context, webhook ID) error
	Apps(ctx context.Context, guild ID) ([]App, error)
	RemoveApp(ctx context.Context, guild, app ID) error

	AutoRules(ctx context.Context, guild ID) ([]AutoRule, error)
	// SaveAutoRule makes a rule without an ID, and changes one with.
	SaveAutoRule(ctx context.Context, guild ID, r AutoRule) error
	DeleteAutoRule(ctx context.Context, guild, rule ID) error

	// Template is the server's template, the zero one if it has none.
	Template(ctx context.Context, guild ID) (TemplateLink, error)
	// SaveTemplate makes the template, or changes its name; SyncTemplate
	// brings it up to the server as it is now.
	SaveTemplate(ctx context.Context, guild ID, name, description string) error
	SyncTemplate(ctx context.Context, guild ID) error
	DeleteTemplate(ctx context.Context, guild ID) error
}

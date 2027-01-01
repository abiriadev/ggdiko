package backend

import (
	"context"
	"time"
)

// Permissions are things an account may do, a bit for each, as Discord
// numbers them.
type Permissions uint64

// The permissions the client itself asks about.
const (
	MayKick           Permissions = 1 << 1
	MayBan            Permissions = 1 << 2
	MayAdminister     Permissions = 1 << 3
	MayManageChannels Permissions = 1 << 4
	MayManageServer   Permissions = 1 << 5
	MaySeeAuditLog    Permissions = 1 << 7
	MaySeeInsights    Permissions = 1 << 19
	// MayShare is to share a screen, or a camera, in a call.
	MayShare Permissions = 1 << 9
	MayView  Permissions = 1 << 10
	// MayWrite is to send messages.
	MayWrite Permissions = 1 << 11
	// MayMentionEveryone is to tell everyone, or any role, at once.
	MayMentionEveryone Permissions = 1 << 17
	MayConnect         Permissions = 1 << 20
	MayMuteOthers      Permissions = 1 << 22
	MayDeafenOthers    Permissions = 1 << 23
	MayMoveOthers      Permissions = 1 << 24
	MayRenameSelf      Permissions = 1 << 26
	MayRenameOthers    Permissions = 1 << 27
	MayManageRoles     Permissions = 1 << 28
	MayManageEmoji     Permissions = 1 << 30
	MayTimeOut         Permissions = 1 << 40
	// MaySetVoiceStatus is to write the line over a voice channel.
	MaySetVoiceStatus Permissions = 1 << 48
	// MayAll is what the owner and administrators may do.
	MayAll Permissions = 1<<63 - 1
)

// Has reports whether p has every permission of want.
func (p Permissions) Has(want Permissions) bool { return p&want == want }

// With is p with some permissions given or taken.
func (p Permissions) With(which Permissions, on bool) Permissions {
	if on {
		return p | which
	}
	return p &^ which
}

// Permission describes one of Permissions: what it is called, among which
// others, and what it lets one do.
type Permission struct {
	Bit               Permissions
	Name, Group, Note string
}

// PermissionsIn are the permissions a channel of a kind can say otherwise
// about. A category says it for all the channels in it.
func PermissionsIn(kind ChannelKind) []Permission {
	switch {
	case kind == KindCategory:
		return categoryPermissions
	case kind.Speaks():
		return voicePermissions
	}
	return textPermissions
}

// ChannelEdit is what can be changed about a channel, or is asked for a
// new one.
type ChannelEdit struct {
	Name string
	// Kind is only for a new channel.
	Kind ChannelKind
	// Parent is the category, or zero for none.
	Parent ID
	Topic  string
	// Slow is how long one waits between messages.
	Slow time.Duration
	// Adult keeps the channel for those of age.
	Adult bool
	// Spoiler has those who come confirm that they want to see it.
	Spoiler bool
	// HideAfter is how long a thread stays in the list with nothing said
	// in it: this one, or those made in the channel.
	HideAfter time.Duration
	// Bitrate, in bits a second, Limit, how many can be in it or 0, Region,
	// where it is served from or "", and HD, for cameras in 720p at least,
	// are of a voice channel alone.
	Bitrate, Limit int
	Region         string
	HD             bool
	// Private, for a new channel, hides it from all but the roles in For.
	Private bool
	For     []ID
}

// RoleEdit is what can be changed about a role.
type RoleEdit struct {
	Name        string
	Color       uint32
	Permissions Permissions
	Hoist       bool
	Mentionable bool
}

// Edit is how a role is set up now.
func (r Role) Edit() RoleEdit {
	return RoleEdit{Name: r.Name, Color: r.Color, Permissions: r.Permissions, Hoist: r.Hoist, Mentionable: r.Mentionable}
}

// Overwrite is what a channel says otherwise about what a role, or one
// member, may do there.
type Overwrite struct {
	// ID is the role's or the member's. The server's own ID stands for
	// everyone.
	ID          ID
	Name        string
	Member      bool
	Allow, Deny Permissions
}

// Invite is an invite to a server.
type Invite struct {
	Code string
	// Channel is the name of the channel it leads to, and ChannelID which
	// one that is.
	Channel   string
	ChannelID ID
	By        User
	// Uses counts who came by it, and MaxUses is how many can, or 0.
	Uses, MaxUses int
	// Expires is when it ends, or zero for never.
	Expires time.Time
}

// Link is the address that leads to the server.
func (i Invite) Link() string { return "https://discord.gg/" + i.Code }

// Ban is an account kept out of a server.
type Ban struct {
	User   User
	Reason string
}

// Place is where a channel is to stand: after the one before it in a list
// of them, in a category or, with no Parent, in none.
type Place struct {
	ID, Parent ID
	// Sync gives a channel that comes into a category its permissions.
	Sync bool
}

// AuditEntry is something done to a server, as its audit log keeps it, or
// several things alike that were done one after another.
type AuditEntry struct {
	// ID is of the first of them, and Last of the last.
	ID, Last ID
	// By is who did it, or the zero User if the log does not say.
	By User
	// Action is Discord's number for it: see AuditKind.
	Action int
	// Text says what was done.
	Text []AuditWord
	// Changes are the details, a line each.
	Changes []AuditChange
}

// AuditWord is a part of what an audit log says.
type AuditWord struct {
	Text string
	// Strong is for a name or a value, which stands out.
	Strong bool
	// At is a moment, in place of Text, and Dot a color to show, as
	// 0xRRGGBB with a bit over it that tells it from none.
	At  time.Time
	Dot uint32
}

// AuditChange is a detail of something that was done. No is its number,
// which Discord counts with those it does not tell of. List is under it: the
// roles that were given, the permissions, or what became of each answer.
type AuditChange struct {
	No   int
	Text []AuditWord
	List []AuditPart
}

// AuditPart is a part of a detail. Signed ones are marked with Act, as the
// entry itself is, and deeper ones tell more of the one before.
type AuditPart struct {
	Text   []AuditWord
	Act    AuditAct
	Signed bool
	Deeper bool
}

// AuditAct is whether something was changed, made or ended.
type AuditAct int

const (
	AuditChanged AuditAct = iota
	AuditMade
	AuditEnded
)

// AuditTarget is what something was done to.
type AuditTarget int

const (
	AuditAll AuditTarget = iota
	AuditServer
	AuditChannel
	AuditMember
	AuditRole
	AuditOnboarding
	AuditIntegration
	AuditInvite
	AuditWebhook
	AuditEmoji
	AuditSticker
	AuditStage
	AuditEvent
	AuditThread
	AuditCommand
	AuditAutoMod
	AuditHome
	AuditSound
	AuditMessage
	AuditBlocked
)

// AuditAction is a kind of thing that is done, for the list to choose one
// from.
type AuditAction struct {
	ID   int // Discord's number: see AuditKind
	Name string
}

// AuditFilter is which entries of an audit log to read: those of a member,
// and of an action by Discord's number, where they are set.
type AuditFilter struct {
	By     ID
	Action int
}

// AuditPageSize is how many entries one page of an audit log holds.
const AuditPageSize = 50

// Manager is the part of a Session that runs a server. Discord refuses
// what the account may not do; Guild.May and the like tell beforehand.
// Changes arrive as a GuildsChanged unless said otherwise.
type Manager interface {
	RenameGuild(ctx context.Context, guild ID, name string) error
	// SetGuildIcon replaces the picture of a guild, with nothing in it by
	// none.
	SetGuildIcon(ctx context.Context, guild ID, picture []byte) error

	// ChannelSettings is how a channel is set up now, as far as the client
	// keeps it: without the region and the picture of a voice channel, and
	// what threads in a channel have for HideAfter. ReadChannel asks for
	// all of it.
	ChannelSettings(channel ID) ChannelEdit
	ReadChannel(ctx context.Context, channel ID) (ChannelEdit, error)
	CreateChannel(ctx context.Context, guild ID, e ChannelEdit) (ID, error)
	// EditChannel changes what differs between was and now.
	EditChannel(ctx context.Context, channel ID, was, now ChannelEdit) error
	DeleteChannel(ctx context.Context, channel ID) error
	// MoveChannels puts the channels of a guild the account sees, all of
	// them and the categories, in an order.
	MoveChannels(ctx context.Context, guild ID, order []Place) error
	// Overwrites is what a channel says otherwise, everyone first.
	Overwrites(channel ID) []Overwrite
	// SetOverwrite replaces one, or with nothing in it takes it away.
	SetOverwrite(ctx context.Context, channel ID, o Overwrite) error

	// Everyone is the role all members of a guild have.
	Everyone(guild ID) Role
	// RoleCounts is how many members of a guild have each role.
	RoleCounts(ctx context.Context, guild ID) (map[ID]int, error)
	CreateRole(ctx context.Context, guild ID, e RoleEdit) (ID, error)
	EditRole(ctx context.Context, guild, role ID, e RoleEdit) error
	DeleteRole(ctx context.Context, guild, role ID) error
	// MoveRoles puts the roles the account ranks above, all of them, in
	// an order, the highest first.
	MoveRoles(ctx context.Context, guild ID, order []ID) error

	// Invites are the invites to a guild that are still good.
	Invites(ctx context.Context, guild ID) ([]Invite, error)
	RevokeInvite(ctx context.Context, code string) error
	// Pauses tells what a server has paused, and SetPauses pauses it, for a
	// day at most.
	Pauses(ctx context.Context, guild ID) (Pauses, error)
	SetPauses(ctx context.Context, guild ID, p Pauses) error
	// ReportRaid tells Discord that the server is being raided.
	ReportRaid(ctx context.Context, guild ID) error

	// Nickname is the account's own in a guild, or "".
	Nickname(guild ID) string
	// SetNickname gives a member one, or with "" takes it away. The
	// change also arrives as a MembersNamed.
	SetNickname(ctx context.Context, guild, user ID, nick string) error
	// SetRoles replaces the roles of a member.
	SetRoles(ctx context.Context, guild, user ID, roles []ID) error
	// TimeOut keeps a member from writing and speaking for a while, or
	// with 0 ends that.
	TimeOut(ctx context.Context, guild, user ID, d time.Duration) error
	Kick(ctx context.Context, guild, user ID, reason string) error
	// Ban keeps an account out, and deletes what it wrote in the last
	// while.
	Ban(ctx context.Context, guild, user ID, reason string, wrote time.Duration) error
	Unban(ctx context.Context, guild, user ID) error
	Bans(ctx context.Context, guild ID) ([]Ban, error)

	// AuditLog is a page of what was done to a guild, the latest first:
	// what was done before the entry before, or the latest. It tells
	// whether there may be more.
	AuditLog(ctx context.Context, guild, before ID, which AuditFilter) (list []AuditEntry, more bool, err error)

	AddEmoji(ctx context.Context, guild ID, name string, picture []byte) error
	RenameEmoji(ctx context.Context, guild, emoji ID, name string) error
	DeleteEmoji(ctx context.Context, guild, emoji ID) error
}

package backend

import (
	"context"
	"slices"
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
	// MayShare is to share a screen, or a camera, in a call.
	MayShare Permissions = 1 << 9
	MayView  Permissions = 1 << 10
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

// Permission describes one of Permissions.
type Permission struct {
	Bit   Permissions
	Name  string
	Group string
	// In is which channels can say otherwise than the roles do.
	In Reach
}

// Reach is the kinds of channel a permission has a meaning in.
type Reach int

const (
	// ReachServer is a permission for the whole server alone.
	ReachServer Reach = iota
	ReachChannels
	ReachText
	ReachVoice
)

// AllPermissions lists the permissions a role can have, by group.
var AllPermissions = []Permission{
	{MayAdminister, "Administrator", "General", ReachServer},
	{MayView, "View Channels", "General", ReachChannels},
	{MayManageChannels, "Manage Channels", "General", ReachChannels},
	{MayManageRoles, "Manage Roles", "General", ReachChannels},
	{MayManageServer, "Manage Server", "General", ReachServer},
	{MaySeeAuditLog, "View Audit Log", "General", ReachServer},
	{1 << 29, "Manage Webhooks", "General", ReachChannels},
	{MayManageEmoji, "Manage Emoji and Stickers", "General", ReachServer},
	{1 << 33, "Manage Events", "General", ReachServer},
	{1 << 0, "Create Invites", "Members", ReachChannels},
	{MayRenameSelf, "Change Nickname", "Members", ReachServer},
	{MayRenameOthers, "Manage Nicknames", "Members", ReachServer},
	{MayKick, "Kick Members", "Members", ReachServer},
	{MayBan, "Ban Members", "Members", ReachServer},
	{MayTimeOut, "Time Out Members", "Members", ReachServer},
	{1 << 11, "Send Messages", "Text", ReachText},
	{1 << 38, "Send Messages in Threads", "Text", ReachText},
	{1 << 35, "Create Public Threads", "Text", ReachText},
	{1 << 36, "Create Private Threads", "Text", ReachText},
	{1 << 34, "Manage Threads", "Text", ReachText},
	{1 << 14, "Embed Links", "Text", ReachText},
	{1 << 15, "Attach Files", "Text", ReachText},
	{1 << 6, "Add Reactions", "Text", ReachText},
	{1 << 18, "Use External Emoji", "Text", ReachText},
	{1 << 37, "Use External Stickers", "Text", ReachText},
	{MayMentionEveryone, "Mention Everyone and All Roles", "Text", ReachText},
	{1 << 13, "Manage Messages", "Text", ReachText},
	{1 << 16, "Read Message History", "Text", ReachText},
	{1 << 31, "Use App Commands", "Text", ReachText},
	{MayConnect, "Connect", "Voice", ReachVoice},
	{1 << 21, "Speak", "Voice", ReachVoice},
	{1 << 9, "Share Screen and Video", "Voice", ReachVoice},
	{1 << 22, "Mute Members", "Voice", ReachVoice},
	{1 << 23, "Deafen Members", "Voice", ReachVoice},
	{1 << 24, "Move Members", "Voice", ReachVoice},
}

// PermissionsIn are the permissions a channel of a kind can say otherwise
// about. A category says it for all the channels in it.
func PermissionsIn(kind ChannelKind) []Permission {
	return slices.DeleteFunc(slices.Clone(AllPermissions), func(p Permission) bool {
		voice := kind == KindVoice || kind == KindStage
		switch p.In {
		case ReachServer:
			return true
		case ReachText:
			return kind == KindStage
		case ReachVoice:
			return !voice && kind != KindCategory
		}
		return false
	})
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
	// HideAfter, for a thread alone, is how long it stays in the list with
	// nothing said in it.
	HideAfter time.Duration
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
	Code    string
	Channel string
	By      User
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

// AuditEntry is something done to a server, as its audit log keeps it.
type AuditEntry struct {
	ID ID
	// By is who did it, or the zero User if the log does not say.
	By User
	// Text says what, to go after the name: "created the channel #tea".
	Text string
	// Changes are the details, a line each.
	Changes []string
	Reason  string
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

	// ChannelSettings is how a channel is set up now.
	ChannelSettings(channel ID) ChannelEdit
	CreateChannel(ctx context.Context, guild ID, e ChannelEdit) (ID, error)
	EditChannel(ctx context.Context, channel ID, e ChannelEdit) error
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
	CreateRole(ctx context.Context, guild ID, e RoleEdit) error
	EditRole(ctx context.Context, guild, role ID, e RoleEdit) error
	DeleteRole(ctx context.Context, guild, role ID) error
	// MoveRoles puts the roles the account ranks above, all of them, in
	// an order, the highest first.
	MoveRoles(ctx context.Context, guild ID, order []ID) error

	// Invites are the invites to a guild that are still good.
	Invites(ctx context.Context, guild ID) ([]Invite, error)
	RevokeInvite(ctx context.Context, code string) error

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
	// the first page, or with a valid before what came before that.
	AuditLog(ctx context.Context, guild, before ID) ([]AuditEntry, error)

	AddEmoji(ctx context.Context, guild ID, name string, picture []byte) error
	RenameEmoji(ctx context.Context, guild, emoji ID, name string) error
	DeleteEmoji(ctx context.Context, guild, emoji ID) error
}

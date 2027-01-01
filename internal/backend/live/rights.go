package live

import (
	"slices"

	"github.com/diamondburned/arikawa/v3/discord"
	"github.com/diamondburned/ningen/v3"
)

// rights are what the account may do in one server, looked up once to be
// asked about each of its channels. The state's own answer copies the
// server and all of its roles anew for every channel: over the channels of
// a hundred servers that took seconds, each time anything was read.
type rights struct {
	s      *Session
	guild  discord.Guild
	member discord.Member
	// roles are the ones that count: everyone's and those the account has.
	roles []discord.Role
	known bool
}

func (s *Session) rights(guild discord.GuildID) rights {
	out := rights{s: s}
	g, err := s.state.Cabinet.Guild(guild)
	if err != nil {
		return out
	}
	me, err := s.state.Cabinet.Me()
	if err != nil {
		return out
	}
	member, err := s.state.Cabinet.Member(guild, me.ID)
	if err != nil {
		return out
	}
	roles, err := s.state.Cabinet.Roles(guild)
	if err != nil {
		return out
	}
	out.guild, out.member, out.known = *g, *member, true
	out.roles = slices.DeleteFunc(roles, func(r discord.Role) bool {
		return r.ID != discord.RoleID(guild) && !slices.Contains(member.RoleIDs, r.ID)
	})
	return out
}

// in is what the account may do in a channel of the server. ok is false
// when that is not known.
func (r rights) in(c discord.Channel) (may discord.Permissions, ok bool) {
	if r.known {
		return discord.CalcOverrides(r.guild, c, r.member, r.roles), true
	}
	// The state asks Discord for what it lacks, and keeps the answer.
	me, err := r.s.state.Cabinet.Me()
	if err != nil {
		return 0, false
	}
	may, err = r.s.state.Permissions(c.ID, me.ID)
	return may, err == nil
}

// permissionPin is that to pin messages, which the library does not name.
const permissionPin discord.Permissions = 1 << 51

func (r rights) has(c discord.Channel, wanted discord.Permissions) bool {
	may, ok := r.in(c)
	return ok && may.Has(wanted)
}

// seen are the channels of the kinds given that the account may view, of
// all those of a server.
func (r rights) seen(all []discord.Channel, kinds []discord.ChannelType) []discord.Channel {
	var out []discord.Channel
	for _, c := range all {
		if slices.Contains(kinds, c.Type) && r.has(c, discord.PermissionViewChannel) {
			out = append(out, c)
		}
	}
	return out
}

// unreadIn is unread for a channel of a server that the account is known to
// see.
func (s *Session) unreadIn(c discord.Channel) (unread bool, mentions int) {
	rs := s.state.ReadState.ReadState(c.ID)
	if rs == nil || !rs.LastMessageID.IsValid() {
		n := s.unseenIn(c.ID)
		return n > 0, n
	}
	if rs.MentionCount > 0 {
		return true, rs.MentionCount
	}
	// Whether it is muted is looked up only for one with something new.
	if rs.LastMessageID >= s.state.LastMessage(c.ID) || s.state.ChannelIsMuted(c.ID, ningen.UnreadOpts{}) {
		return false, 0
	}
	return true, 0
}

// private is whether everyone in a server is kept out of one of its
// channels: out of sight, or of a channel to talk in, out of the talk.
func private(c discord.Channel) bool {
	out := discord.PermissionViewChannel
	if c.Type == discord.GuildVoice || c.Type == discord.GuildStageVoice {
		out |= discord.PermissionConnect
	}
	for _, o := range c.Overwrites {
		if discord.GuildID(o.ID) == c.GuildID && o.Type == discord.OverwriteRole {
			return o.Deny&out != 0
		}
	}
	return false
}

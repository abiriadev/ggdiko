package live

import (
	"slices"

	"github.com/diamondburned/arikawa/v3/discord"
	"github.com/diamondburned/arikawa/v3/gateway"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// suppressNotifications marks a message sent with @silent.
const suppressNotifications discord.MessageFlags = 1 << 12

// foreign is whether a message is from someone the account hears: not
// itself, nor someone it has blocked.
func (s *Session) foreign(msg *discord.Message) bool {
	me, err := s.state.Cabinet.Me()
	return err == nil && msg.Author.ID != me.ID && !s.state.UserIsBlocked(msg.Author.ID)
}

// mentionsMe is whether a message mentions the account: by name, by a
// role it has or with everyone, where the server's settings do not leave
// the last two out. One's own may, as Discord has it.
func (s *Session) mentionsMe(msg *discord.Message) bool {
	me, err := s.state.Cabinet.Me()
	if err != nil {
		return false
	}
	if slices.ContainsFunc(msg.Mentions, func(u discord.GuildUser) bool { return u.ID == me.ID }) {
		return true
	}
	if !msg.GuildID.IsValid() {
		return msg.MentionEveryone
	}
	settings := s.state.MutedState.GuildSettings(msg.GuildID)
	if msg.MentionEveryone && !settings.SuppressEveryone {
		return true
	}
	if len(msg.MentionRoleIDs) == 0 || settings.SuppressRoles {
		return false
	}
	member, err := s.state.Cabinet.Member(msg.GuildID, me.ID)
	return err == nil && slices.ContainsFunc(msg.MentionRoleIDs, func(id discord.RoleID) bool { return slices.Contains(member.RoleIDs, id) })
}

// notifies is whether a new message is one to tell the user of, by the
// settings they have on Discord. ningen has a rule for it too, which knows
// neither roles, categories and threads nor silent messages.
func (s *Session) notifies(msg *discord.Message) bool {
	if msg.Flags&suppressNotifications != 0 || !s.foreign(msg) {
		return false
	}
	muted := s.state.MutedState
	mentioned := s.mentionsMe(msg)
	// A thread goes by the settings of the channel it is in, but for what
	// was chosen for itself.
	id := msg.ChannelID
	chosen := backend.NotifyDefault
	if ch, err := s.state.Cabinet.Channel(id); err == nil && kindOf(ch.Type) == backend.KindThread {
		if ch.ThreadMember == nil && !mentioned {
			return false
		}
		set := s.threadSettingOf(id)
		if quiet, _ := set.muted(); quiet {
			return false
		}
		chosen = set.notify()
		id = ch.ParentID
	}
	if muted.Channel(id) || muted.Category(id) {
		return false
	}
	level := muted.ChannelOverrides(id).Notifications
	if msg.GuildID.IsValid() {
		if muted.Guild(msg.GuildID, false) {
			return false
		}
		if level == gateway.GuildDefaults {
			level = muted.GuildSettings(msg.GuildID).Notifications
		}
		if level == gateway.GuildDefaults {
			level = gateway.AllNotifications
			if g, err := s.state.Cabinet.Guild(msg.GuildID); err == nil && g.Notification == discord.OnlyMentions {
				level = gateway.OnlyMentions
			}
		}
	}
	switch chosen {
	case backend.NotifyAll:
		return true
	case backend.NotifyMentions:
		return mentioned
	case backend.NotifyNothing:
		return false
	}
	switch level {
	case gateway.NoNotifications:
		return false
	case gateway.OnlyMentions:
		return mentioned
	}
	return true
}

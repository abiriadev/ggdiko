package live

import (
	"context"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/diamondburned/arikawa/v3/discord"
	"github.com/diamondburned/arikawa/v3/gateway"

	"github.com/abiriadev/ggdiko/internal/backend"
)

const (
	// memberDelay gathers the members a page of messages needs into one
	// request.
	memberDelay = 200 * time.Millisecond
	// memberBatch is how many members Discord lets one request name.
	memberBatch = 100
)

// asMember shows an account as a guild knows it: by its nickname and its
// picture there, where it has them.
func asMember(who backend.User, guild discord.GuildID, nick string, avatar discord.Hash) backend.User {
	if nick != "" {
		who.Name = nick
	}
	if avatar != "" {
		m := discord.Member{User: discord.User{ID: discord.UserID(who.ID)}, Avatar: avatar}
		who.AvatarURL = sized(m.AvatarURLWithType(discord.PNGImage, guild), 128)
	}
	return who
}

// wearing gives an account the frame it wears in a server alone, where
// it has one: that goes before the one it wears everywhere.
func wearing(who backend.User, d *discord.AvatarDecoration) backend.User {
	if url := decorationURL(d); url != "" {
		who.Decoration = url
	}
	return who
}

// member converts a member of a guild.
func (s *Session) member(m discord.Member, guild discord.GuildID) backend.User {
	return wearing(asMember(s.user(m.User, 0), guild, m.Nick, m.Avatar), m.AvatarDecoration)
}

// guildOfMessage is the guild of a message. Discord names it only in events, not
// in the pages of a channel's history.
func (s *Session) guildOfMessage(msg discord.Message) discord.GuildID {
	if msg.GuildID.IsValid() {
		return msg.GuildID
	}
	return s.guildOf(backend.ID(msg.ChannelID))
}

// wantMembers asks for those a message shows that the state does not know
// as members yet: history tells of accounts, not of their nicknames and
// pictures in the guild. They arrive as a MembersNamed.
func (s *Session) wantMembers(msg discord.Message) {
	if !msg.GuildID.IsValid() {
		return
	}
	var ids []discord.UserID
	if !msg.WebhookID.IsValid() {
		ids = append(ids, msg.Author.ID)
	}
	if ref := msg.ReferencedMessage; ref != nil && !ref.WebhookID.IsValid() {
		ids = append(ids, ref.Author.ID)
	}
	if msg.Interaction != nil {
		ids = append(ids, msg.Interaction.User.ID)
	}
	for _, u := range msg.Mentions {
		ids = append(ids, u.ID)
	}
	// A bot names accounts in its cards, which Discord tells nothing of.
	for _, m := range mentionPattern.FindAllStringSubmatch(embedText(msg.Embeds), 20) {
		if raw, err := strconv.ParseUint(m[2], 10, 64); err == nil && strings.HasPrefix(m[1], "@") && m[1] != "@&" {
			ids = append(ids, discord.UserID(raw))
		}
	}
	ids = slices.DeleteFunc(ids, func(id discord.UserID) bool {
		_, err := s.state.Cabinet.Member(msg.GuildID, id)
		return !id.IsValid() || err == nil
	})
	if len(ids) == 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.asked == nil {
		s.asked = map[discord.GuildID]map[discord.UserID]bool{}
	}
	asked := s.asked[msg.GuildID]
	if asked == nil {
		asked = map[discord.UserID]bool{}
		s.asked[msg.GuildID] = asked
	}
	for _, id := range ids {
		// One who has left is never told of, and is asked for but once.
		if asked[id] {
			continue
		}
		asked[id] = true
		if s.unsent == nil {
			s.unsent = map[discord.GuildID][]discord.UserID{}
			time.AfterFunc(memberDelay, s.askMembers)
		}
		s.unsent[msg.GuildID] = append(s.unsent[msg.GuildID], id)
	}
}

// askMembers sends off what wantMembers gathered.
func (s *Session) askMembers() {
	s.mu.Lock()
	unsent := s.unsent
	s.unsent = nil
	s.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	for guild, ids := range unsent {
		for batch := range slices.Chunk(ids, memberBatch) {
			err := s.state.SendGateway(ctx, &gateway.RequestGuildMembersCommand{GuildIDs: []discord.GuildID{guild}, UserIDs: batch})
			if err == nil {
				continue
			}
			// While the connection is down: they are asked for again with
			// the next message that wants them.
			slog.Debug("asking for members", "err", err)
			s.mu.Lock()
			for _, id := range batch {
				delete(s.asked[guild], id)
			}
			s.mu.Unlock()
		}
	}
}

// newHere reports whether a member came to a guild within a week, for the
// first time, and the guild itself is older than that.
func newHere(m discord.Member, guild discord.GuildID, now time.Time) bool {
	const week = 7 * 24 * time.Hour
	return m.Joined.IsValid() && now.Sub(m.Joined.Time()) <= week && now.Sub(guild.Time()) >= week &&
		!m.User.Bot && m.Flags&discord.MemberFlagsDidRejoin == 0
}

// named announces how a guild knows some of its members.
func (s *Session) named(guild discord.GuildID, members ...discord.Member) {
	ev := backend.MembersNamed{GuildID: backend.ID(guild)}
	for _, m := range members {
		who := s.dressed(s.member(m, guild), guild, m.RoleIDs)
		who.NewHere = newHere(m, guild, time.Now())
		ev.Users = append(ev.Users, who)
	}
	s.emit(ev)
}

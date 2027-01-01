package live

import (
	"cmp"
	"context"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/diamondburned/arikawa/v3/discord"
	"github.com/diamondburned/arikawa/v3/gateway"
	"github.com/diamondburned/arikawa/v3/utils/ws"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// A thread has a member list of its own: those who are in it. Discord tells
// it to who subscribes to it, as its web client does with the thread shown.
type (
	threadPeopleCommand struct {
		GuildID    discord.GuildID     `json:"guild_id"`
		Typing     bool                `json:"typing"`
		Threads    bool                `json:"threads"`
		Activities bool                `json:"activities"`
		Lists      []discord.ChannelID `json:"thread_member_lists"`
	}
	threadPeopleEvent struct {
		GuildID  discord.GuildID   `json:"guild_id"`
		ThreadID discord.ChannelID `json:"thread_id"`
		Members  []threadPerson    `json:"members"`
	}
	threadPerson struct {
		UserID   discord.UserID    `json:"user_id"`
		Member   *discord.Member   `json:"member"`
		Presence *discord.Presence `json:"presence"`
	}
)

func (*threadPeopleCommand) Op() ws.OpCode           { return 14 }
func (*threadPeopleCommand) EventType() ws.EventType { return "" }
func (*threadPeopleEvent) Op() ws.OpCode             { return 0 }
func (*threadPeopleEvent) EventType() ws.EventType   { return "THREAD_MEMBER_LIST_UPDATE" }

func init() {
	gateway.OpUnmarshalers.Add(func() ws.Event { return new(threadPeopleEvent) })
}

// noteThreadPeople takes up who is in a thread. Who comes and goes while it
// is open is told without what the list needs of them, so that is asked for
// again.
func (s *Session) noteThreadPeople(ev any) {
	switch ev := ev.(type) {
	case *gateway.ReadyEvent:
		s.mu.Lock()
		s.threadPeople, s.askedPeople = nil, 0
		s.mu.Unlock()
	case *threadPeopleEvent:
		s.mu.Lock()
		if s.threadPeople == nil {
			s.threadPeople = map[discord.ChannelID][]threadPerson{}
		}
		s.threadPeople[ev.ThreadID] = ev.Members
		s.mu.Unlock()
		s.emit(backend.MembersChanged{GuildID: backend.ID(ev.GuildID)})
	case *gateway.ThreadMembersUpdateEvent:
		s.mu.Lock()
		again := s.askedPeople == ev.ID
		s.mu.Unlock()
		if again {
			go s.askThreadPeople(ev.GuildID, ev.ID)
		}
	}
}

func (s *Session) askThreadPeople(guild discord.GuildID, thread discord.ChannelID) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	err := s.state.SendGateway(ctx, &threadPeopleCommand{GuildID: guild, Typing: true, Threads: true, Activities: true, Lists: []discord.ChannelID{thread}})
	if err != nil {
		slog.Warn("members of a thread", "err", err)
	}
}

// threadMembers is the member list of a thread. It is asked for when the
// thread is not the one last asked for; the answer comes as an event.
func (s *Session) threadMembers(ch discord.Channel) backend.MemberList {
	s.mu.Lock()
	people, ask := s.threadPeople[ch.ID], s.askedPeople != ch.ID
	s.askedPeople = ch.ID
	s.mu.Unlock()
	if ask {
		go s.askThreadPeople(ch.GuildID, ch.ID)
	}
	roles, _ := s.state.Cabinet.Roles(ch.GuildID)
	var owner discord.UserID
	if g, err := s.state.Cabinet.Guild(ch.GuildID); err == nil && crowned(roles) {
		owner = g.OwnerID
	}
	// They are under the highest of their roles that has a heading, as in
	// the list of a channel, and those away under one of their own.
	groups := map[string][]backend.Member{}
	for _, p := range people {
		m := p.Member
		if m == nil {
			known, err := s.state.Cabinet.Member(ch.GuildID, p.UserID)
			if err != nil {
				continue
			}
			m = known
		}
		in := backend.Member{User: s.dressed(s.member(*m, ch.GuildID), ch.GuildID, m.RoleIDs), Color: nameColor(roles, m.RoleIDs), Owner: m.User.ID == owner}
		if p.Presence != nil {
			in.Status, in.Activity, in.Doing = statusOf(p.Presence.Status), activityLine(p.Presence.Activities), doingOf(p.Presence.Activities)
		} else {
			in.Status = backend.StatusOffline
		}
		if since := m.BoostedSince; since.IsValid() {
			in.Boosting = since.Time()
		}
		under := "offline"
		if in.Status != backend.StatusOffline {
			under = headingOf(roles, m.RoleIDs)
		}
		groups[under] = append(groups[under], in)
	}
	slices.SortFunc(roles, func(a, b discord.Role) int { return cmp.Compare(b.Position, a.Position) })
	order := make([]string, 0, len(roles)+2)
	for _, r := range roles {
		order = append(order, r.ID.String())
	}
	out := backend.MemberList{}
	for _, id := range append(order, "online", "offline") {
		in := groups[id]
		if len(in) == 0 {
			continue
		}
		slices.SortStableFunc(in, func(a, b backend.Member) int {
			return strings.Compare(strings.ToLower(a.User.Name), strings.ToLower(b.User.Name))
		})
		name, icon := s.groupName(ch.GuildID, id)
		out.Rows = append(out.Rows, backend.MemberRow{Section: name, SectionIcon: icon, Count: len(in)})
		for _, m := range in {
			out.Rows = append(out.Rows, backend.MemberRow{Member: m})
		}
		out.Total += len(in)
		if id != "offline" {
			out.Online += len(in)
		}
	}
	return out
}

// headingOf names the group of the member list someone who is there is in.
func headingOf(roles []discord.Role, held []discord.RoleID) string {
	under, highest := "online", -1
	for _, r := range roles {
		if r.Hoist && r.Position > highest && slices.Contains(held, r.ID) {
			under, highest = r.ID.String(), r.Position
		}
	}
	return under
}

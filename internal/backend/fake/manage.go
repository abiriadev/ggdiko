package fake

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// server is what a guild has beside its channels and roles.
type server struct {
	everyone   backend.Role
	settings   map[backend.ID]backend.ChannelEdit // by channel
	overwrites map[backend.ID][]backend.Overwrite // by channel
	invites    []backend.Invite
	bans       []backend.Ban
	audit      []backend.AuditEntry // the latest first
	nick       string
	admin      admin
	events     []backend.GuildEvent
}

// server is a guild's. The lock is held.
func (s *Session) server(guild backend.ID) *server {
	if s.servers == nil {
		s.servers = map[backend.ID]*server{}
	}
	sv := s.servers[guild]
	if sv == nil {
		sv = &server{
			everyone:   backend.Role{ID: guild, Name: "@everyone", Below: true, Permissions: backend.MayView | 1<<11 | 1<<16},
			settings:   map[backend.ID]backend.ChannelEdit{},
			overwrites: map[backend.ID][]backend.Overwrite{},
		}
		s.servers[guild] = sv
	}
	return sv
}

// SetInvites and SetBans replace a guild's invites and bans.
func (s *Session) SetInvites(guild backend.ID, list ...backend.Invite) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.server(guild).invites = list
}

func (s *Session) SetBans(guild backend.ID, list ...backend.Ban) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.server(guild).bans = list
}

// manage does work under the lock, unless SendErr is set, and then tells
// that the guilds changed.
func (s *Session) manage(ctx context.Context, work func() error, also ...backend.Event) error {
	if err := s.wait(ctx); err != nil {
		return err
	}
	s.mu.Lock()
	err := s.SendErr
	if err == nil {
		err = work()
	}
	s.mu.Unlock()
	if err == nil {
		s.emit(backend.GuildsChanged{})
		for _, ev := range also {
			s.emit(ev)
		}
	}
	return err
}

func (s *Session) RenameGuild(ctx context.Context, guild backend.ID, name string) error {
	return s.manage(ctx, func() error {
		for i := range s.guilds {
			if s.guilds[i].ID == guild {
				s.guilds[i].Name = name
			}
		}
		return nil
	})
}

// channel finds a channel. The lock is held.
func (s *Session) channel(id backend.ID) (*backend.Channel, error) {
	for _, chs := range s.channels {
		for i := range chs {
			if chs[i].ID == id {
				return &chs[i], nil
			}
		}
	}
	return nil, errors.New("fake: unknown channel")
}

func (s *Session) ChannelSettings(channel backend.ID) backend.ChannelEdit {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, err := s.channel(channel)
	if err != nil {
		return backend.ChannelEdit{}
	}
	e := s.server(c.GuildID).settings[channel]
	e.Name, e.Topic, e.Kind, e.Parent = c.Name, c.Topic, c.Kind, c.ParentID
	if e.Kind == backend.KindThread && e.HideAfter == 0 {
		e.HideAfter = 3 * 24 * time.Hour
	}
	return e
}

func (s *Session) ReadChannel(ctx context.Context, channel backend.ID) (backend.ChannelEdit, error) {
	e := s.ChannelSettings(channel)
	if e.Kind.Speaks() && e.Bitrate == 0 {
		e.Bitrate = 64000
	}
	if !e.Kind.Speaks() && e.Kind != backend.KindCategory && e.HideAfter == 0 {
		e.HideAfter = 3 * 24 * time.Hour
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return e, s.SendErr
}

// place puts a guild's channels in the order they are listed in. The lock
// is held.
func (s *Session) place(guild backend.ID) {
	var out []backend.Channel
	all := s.channels[guild]
	known := func(id backend.ID) bool {
		return slices.ContainsFunc(all, func(c backend.Channel) bool { return c.ID == id })
	}
	for _, c := range all {
		if c.Kind != backend.KindCategory && !known(c.ParentID) {
			out = append(out, c)
		}
	}
	for _, top := range all {
		if top.Kind != backend.KindCategory {
			continue
		}
		out = append(out, top)
		for _, c := range all {
			if c.ParentID == top.ID {
				out = append(out, c)
			}
		}
	}
	for _, c := range all { // threads
		if !slices.ContainsFunc(out, func(o backend.Channel) bool { return o.ID == c.ID }) {
			out = append(out, c)
		}
	}
	s.channels[guild] = out
}

func (s *Session) CreateChannel(ctx context.Context, guild backend.ID, e backend.ChannelEdit) (id backend.ID, err error) {
	err = s.manage(ctx, func() error {
		s.nextID++
		id = s.nextID
		s.channels[guild] = append(s.channels[guild], backend.Channel{
			ID: id, GuildID: guild, ParentID: e.Parent, Name: e.Name, Topic: e.Topic, Kind: e.Kind,
			CanInvite: e.Kind != backend.KindCategory, CanManage: true, CanPermit: true,
		})
		sv := s.server(guild)
		sv.settings[id] = e
		if e.Private {
			sv.overwrites[id] = []backend.Overwrite{{ID: guild, Deny: backend.MayView}}
			for _, role := range e.For {
				sv.overwrites[id] = append(sv.overwrites[id], backend.Overwrite{ID: role, Allow: backend.MayView})
			}
		}
		s.place(guild)
		return nil
	})
	return id, err
}

func (s *Session) EditChannel(ctx context.Context, channel backend.ID, _, e backend.ChannelEdit) error {
	return s.manage(ctx, func() error {
		c, err := s.channel(channel)
		if err != nil {
			return err
		}
		c.Name, c.Topic, c.ParentID = e.Name, e.Topic, e.Parent
		if t, ok := s.threads[channel]; ok {
			t.Channel.Name = e.Name
			s.threads[channel] = t
		}
		s.server(c.GuildID).settings[channel] = e
		s.place(c.GuildID)
		return nil
	})
}

func (s *Session) DeleteChannel(ctx context.Context, channel backend.ID) error {
	return s.manage(ctx, func() error {
		c, err := s.channel(channel)
		if err != nil {
			return err
		}
		guild := c.GuildID
		s.channels[guild] = slices.DeleteFunc(slices.Clone(s.channels[guild]), func(c backend.Channel) bool { return c.ID == channel })
		s.place(guild)
		return nil
	})
}

func (s *Session) Overwrites(channel backend.ID) []backend.Overwrite {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, err := s.channel(channel)
	if err != nil {
		return nil
	}
	out := []backend.Overwrite{{ID: c.GuildID, Name: "everyone"}}
	for _, o := range s.server(c.GuildID).overwrites[channel] {
		if o.ID == c.GuildID {
			o.Name = "everyone"
			out[0] = o
			continue
		}
		for _, r := range s.roles[c.GuildID] {
			if r.ID == o.ID {
				o.Name = r.Name
			}
		}
		out = append(out, o)
	}
	return out
}

func (s *Session) SetOverwrite(ctx context.Context, channel backend.ID, o backend.Overwrite) error {
	return s.manage(ctx, func() error {
		c, err := s.channel(channel)
		if err != nil {
			return err
		}
		sv := s.server(c.GuildID)
		list := slices.DeleteFunc(slices.Clone(sv.overwrites[channel]), func(old backend.Overwrite) bool { return old.ID == o.ID })
		if o.Allow != 0 || o.Deny != 0 {
			list = append(list, o)
		}
		sv.overwrites[channel] = list
		return nil
	})
}

func (s *Session) Everyone(guild backend.ID) backend.Role {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.server(guild).everyone
}

func (s *Session) RoleCounts(ctx context.Context, guild backend.ID) (map[backend.ID]int, error) {
	return look(ctx, s, guild, func(a *admin) map[backend.ID]int {
		out := map[backend.ID]int{}
		for _, r := range s.roles[guild] {
			out[r.ID] = 0
		}
		for _, m := range a.records {
			for _, r := range m.Roles {
				out[r.ID]++
			}
		}
		return out
	})
}

func edited(r backend.Role, e backend.RoleEdit) backend.Role {
	r.Name, r.Color, r.Permissions, r.Hoist, r.Mentionable = e.Name, e.Color, e.Permissions, e.Hoist, e.Mentionable
	return r
}

func (s *Session) CreateRole(ctx context.Context, guild backend.ID, e backend.RoleEdit) (made backend.ID, err error) {
	err = s.manage(ctx, func() error {
		s.nextID++
		made = s.nextID
		s.roles[guild] = append(slices.Clone(s.roles[guild]), edited(backend.Role{ID: made, Below: true}, e))
		return nil
	})
	return made, err
}

func (s *Session) EditRole(ctx context.Context, guild, role backend.ID, e backend.RoleEdit) error {
	return s.manage(ctx, func() error {
		if role == guild {
			sv := s.server(guild)
			sv.everyone = edited(sv.everyone, e)
			return nil
		}
		roles := slices.Clone(s.roles[guild])
		for i := range roles {
			if roles[i].ID == role {
				roles[i] = edited(roles[i], e)
			}
		}
		s.roles[guild] = roles
		return nil
	})
}

func (s *Session) DeleteRole(ctx context.Context, guild, role backend.ID) error {
	return s.manage(ctx, func() error {
		s.roles[guild] = slices.DeleteFunc(slices.Clone(s.roles[guild]), func(r backend.Role) bool { return r.ID == role })
		return nil
	})
}

func (s *Session) Invites(ctx context.Context, guild backend.ID) (out []backend.Invite, err error) {
	if err := s.wait(ctx); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.server(guild).invites), s.SendErr
}

func (s *Session) RevokeInvite(ctx context.Context, code string) error {
	return s.manage(ctx, func() error {
		for _, sv := range s.servers {
			sv.invites = slices.DeleteFunc(slices.Clone(sv.invites), func(i backend.Invite) bool { return i.Code == code })
		}
		return nil
	})
}

// member changes the profile of a member. The lock is held.
func (s *Session) member(user backend.ID, change func(*backend.Profile)) error {
	p, ok := s.profiles[user]
	if !ok {
		return errors.New("fake: unknown member")
	}
	change(&p)
	s.profiles[user] = p
	return nil
}

func (s *Session) SetRoles(ctx context.Context, guild, user backend.ID, roles []backend.ID) error {
	return s.manage(ctx, func() error {
		return s.member(user, func(p *backend.Profile) {
			p.Roles = nil
			for _, r := range s.roles[guild] {
				if slices.Contains(roles, r.ID) {
					p.Roles = append(p.Roles, r)
				}
			}
		})
	})
}

func (s *Session) TimeOut(ctx context.Context, guild, user backend.ID, d time.Duration) error {
	return s.manage(ctx, func() error {
		return s.member(user, func(p *backend.Profile) {
			p.TimedOut = time.Time{}
			if d > 0 {
				p.TimedOut = s.now().Add(d)
			}
		})
	})
}

// leave takes an account out of a guild. The lock is held.
func (s *Session) leave(guild, user backend.ID) {
	list := s.members[guild]
	list.Rows = slices.DeleteFunc(slices.Clone(list.Rows), func(r backend.MemberRow) bool { return r.Section == "" && r.Member.User.ID == user })
	s.members[guild] = list
}

func (s *Session) Kick(ctx context.Context, guild, user backend.ID, reason string) error {
	err := s.manage(ctx, func() error { s.leave(guild, user); return nil })
	if err == nil {
		s.emit(backend.MembersChanged{GuildID: guild})
	}
	return err
}

func (s *Session) Ban(ctx context.Context, guild, user backend.ID, reason string, wrote time.Duration) error {
	err := s.manage(ctx, func() error {
		who, ok := s.known(func(u backend.User) bool { return u.ID == user })
		if !ok {
			return errors.New("fake: unknown user")
		}
		s.leave(guild, user)
		sv := s.server(guild)
		sv.bans = append(slices.Clone(sv.bans), backend.Ban{User: who, Reason: reason})
		return nil
	})
	if err == nil {
		s.emit(backend.MembersChanged{GuildID: guild})
	}
	return err
}

func (s *Session) Unban(ctx context.Context, guild, user backend.ID) error {
	return s.manage(ctx, func() error {
		sv := s.server(guild)
		sv.bans = slices.DeleteFunc(slices.Clone(sv.bans), func(b backend.Ban) bool { return b.User.ID == user })
		return nil
	})
}

func (s *Session) Bans(ctx context.Context, guild backend.ID) ([]backend.Ban, error) {
	if err := s.wait(ctx); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.server(guild).bans), s.SendErr
}

func (s *Session) SetGuildIcon(ctx context.Context, guild backend.ID, picture []byte) error {
	return s.manage(ctx, func() error {
		for i := range s.guilds {
			if s.guilds[i].ID == guild {
				s.guilds[i].IconURL = ""
				if len(picture) > 0 {
					s.guilds[i].IconURL = "demo:sunset"
				}
			}
		}
		return nil
	})
}

func (s *Session) MoveChannels(ctx context.Context, guild backend.ID, order []backend.Place) error {
	return s.manage(ctx, func() error {
		all := s.channels[guild]
		var out []backend.Channel
		for _, p := range order {
			for _, c := range all {
				if c.ID == p.ID {
					c.ParentID = p.Parent
					out = append(out, c)
					if sv := s.server(guild); p.Sync {
						sv.overwrites[c.ID] = slices.Clone(sv.overwrites[p.Parent])
					}
				}
			}
		}
		for _, c := range all { // threads
			if !slices.ContainsFunc(order, func(p backend.Place) bool { return p.ID == c.ID }) {
				out = append(out, c)
			}
		}
		s.channels[guild] = out
		s.place(guild)
		return nil
	})
}

func (s *Session) MoveRoles(ctx context.Context, guild backend.ID, order []backend.ID) error {
	return s.manage(ctx, func() error {
		var above, below []backend.Role
		for _, r := range s.roles[guild] {
			if !r.Below {
				above = append(above, r)
			}
		}
		for _, id := range order {
			for _, r := range s.roles[guild] {
				if r.ID == id && r.Below {
					below = append(below, r)
				}
			}
		}
		s.roles[guild] = append(above, below...)
		return nil
	})
}

func (s *Session) Nickname(guild backend.ID) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.server(guild).nick
}

func (s *Session) SetNickname(ctx context.Context, guild, user backend.ID, nick string) error {
	var who backend.User
	err := s.manage(ctx, func() error {
		var ok bool
		if who, ok = s.known(func(u backend.User) bool { return u.ID == user }); !ok {
			return errors.New("fake: unknown user")
		}
		if user == s.me.ID {
			s.server(guild).nick = nick
		}
		who.Name = nick
		if nick == "" {
			who.Name = who.Username
		}
		if p, ok := s.profiles[user]; ok {
			p.User.Name, p.Nick = who.Name, nick
			s.profiles[user] = p
		}
		users := map[backend.ID]backend.User{user: who}
		for _, c := range s.channels[guild] {
			msgs := slices.Clone(s.messages[c.ID])
			for i := range msgs {
				msgs[i] = msgs[i].Named(users)
			}
			s.messages[c.ID] = msgs
		}
		list := s.members[guild]
		list.Rows = slices.Clone(list.Rows)
		for i, row := range list.Rows {
			if row.Section == "" && row.Member.User.ID == user {
				list.Rows[i].Member.User = who
			}
		}
		s.members[guild] = list
		return nil
	})
	if err == nil {
		s.emit(backend.MembersNamed{GuildID: guild, Users: []backend.User{who}})
		s.emit(backend.MembersChanged{GuildID: guild})
	}
	return err
}

// SetAuditLog replaces a guild's audit log, the latest entry first.
func (s *Session) SetAuditLog(guild backend.ID, list ...backend.AuditEntry) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, e := range list {
		for i := range e.Changes {
			e.Changes[i].No = i + 1
		}
	}
	s.server(guild).audit = list
}

func (s *Session) AuditLog(ctx context.Context, guild, before backend.ID, which backend.AuditFilter) ([]backend.AuditEntry, bool, error) {
	if err := s.wait(ctx); err != nil {
		return nil, false, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []backend.AuditEntry
	for _, e := range s.server(guild).audit {
		if before.Valid() && e.ID >= before || which.By.Valid() && e.By.ID != which.By || which.Action != 0 && e.Action != which.Action {
			continue
		}
		if len(out) == backend.AuditPageSize {
			return out, true, s.SendErr
		}
		out = append(out, e)
	}
	return out, false, s.SendErr
}

func (s *Session) AddEmoji(ctx context.Context, guild backend.ID, name string, picture []byte) error {
	return s.manage(ctx, func() error {
		s.nextID++
		if s.emojis == nil {
			s.emojis = map[backend.ID][]backend.Emoji{}
		}
		s.emojis[guild] = append(slices.Clone(s.emojis[guild]), backend.Emoji{ID: s.nextID, Name: name})
		return nil
	})
}

func (s *Session) RenameEmoji(ctx context.Context, guild, emoji backend.ID, name string) error {
	return s.manage(ctx, func() error {
		s.emojis[guild] = slices.Clone(s.emojis[guild])
		for i := range s.emojis[guild] {
			if s.emojis[guild][i].ID == emoji {
				s.emojis[guild][i].Name = name
			}
		}
		return nil
	})
}

func (s *Session) DeleteEmoji(ctx context.Context, guild, emoji backend.ID) error {
	return s.manage(ctx, func() error {
		s.emojis[guild] = slices.DeleteFunc(slices.Clone(s.emojis[guild]), func(e backend.Emoji) bool { return e.ID == emoji })
		return nil
	})
}

func (s *Session) MoveChannel(ctx context.Context, guild, channel, parent, after backend.ID) error {
	return s.manage(ctx, func() error {
		all := s.channels[guild]
		at := slices.IndexFunc(all, func(c backend.Channel) bool { return c.ID == channel })
		if at < 0 {
			return errors.New("no such channel")
		}
		c := all[at]
		c.ParentID = parent
		all = slices.Delete(slices.Clone(all), at, at+1)
		// After the one named, or before the first of the category.
		to := slices.IndexFunc(all, func(o backend.Channel) bool { return o.ID == after }) + 1
		if after == 0 {
			to = slices.IndexFunc(all, func(o backend.Channel) bool { return o.Kind != backend.KindCategory && o.ParentID == parent })
			if to < 0 {
				to = len(all)
			}
		}
		s.channels[guild] = slices.Insert(all, to, c)
		s.place(guild)
		return nil
	})
}

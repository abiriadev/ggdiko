package fake

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// SetGroup says who is in a group beside the account.
func (s *Session) SetGroup(channel backend.ID, others ...backend.User) {
	s.mu.Lock()
	s.groups[channel] = slices.Clone(others)
	for i := range s.channels[backend.Home] {
		c := &s.channels[backend.Home][i]
		if c.ID != channel {
			continue
		}
		c.Members, c.Faces, c.With, c.Status = len(others)+1, [2]string{}, [3]string{}, backend.StatusOffline
		names := make([]string, len(others))
		for j, u := range others {
			names[j] = u.Name
			if j < len(c.With) {
				c.With[j] = u.Name
			}
			if j < len(c.Faces) {
				c.Faces[j] = u.AvatarURL
			}
			if s.statusOf(u.ID) == backend.StatusOnline {
				c.Status = backend.StatusOnline
			}
		}
		if !c.Named {
			c.Name = strings.Join(names, ", ")
		}
	}
	s.mu.Unlock()
	s.emit(backend.GuildsChanged{})
	s.emit(backend.MembersChanged{GuildID: backend.Home})
}

// statusOf is how an account is in the member lists. It is called with the
// session locked.
func (s *Session) statusOf(user backend.ID) backend.Status {
	for _, list := range s.members {
		for _, row := range list.Rows {
			if row.Section == "" && row.Member.User.ID == user {
				return row.Member.Status
			}
		}
	}
	return backend.StatusOffline
}

// groupMembers is the member list of a group, if the channel is one. It is
// called with the session locked.
func (s *Session) groupMembers(c backend.Channel) (backend.MemberList, bool) {
	others, ok := s.groups[c.ID]
	if !ok {
		return backend.MemberList{}, false
	}
	in := []backend.Member{{User: s.me, Status: backend.StatusOnline, Owner: c.OwnerID == s.me.ID}}
	for _, u := range others {
		in = append(in, backend.Member{User: u, Status: s.statusOf(u.ID), Owner: c.OwnerID == u.ID})
	}
	return backend.GroupMembers(in), true
}

func (s *Session) AddToGroup(ctx context.Context, channel backend.ID, users []backend.ID) error {
	if err := s.wait(ctx); err != nil {
		return err
	}
	s.mu.Lock()
	if err := s.SendErr; err != nil {
		s.mu.Unlock()
		return err
	}
	others, ok := s.groups[channel]
	others = slices.Clone(others)
	for _, id := range users {
		if who, found := s.known(func(u backend.User) bool { return u.ID == id }); found {
			others = append(others, who)
		}
	}
	s.mu.Unlock()
	if !ok {
		return errors.New("fake: no such group")
	}
	s.SetGroup(channel, others...)
	return nil
}

func (s *Session) EditGroup(ctx context.Context, channel backend.ID, e backend.GroupEdit) error {
	if err := s.wait(ctx); err != nil {
		return err
	}
	s.mu.Lock()
	if err := s.SendErr; err != nil {
		s.mu.Unlock()
		return err
	}
	for i := range s.channels[backend.Home] {
		c := &s.channels[backend.Home][i]
		if c.ID != channel {
			continue
		}
		if e.Name != nil {
			c.Name, c.Named = *e.Name, *e.Name != ""
		}
		if e.Icon != nil {
			c.IconURL = ""
			if len(*e.Icon) > 0 {
				c.IconURL = "demo:sunset"
			}
		}
	}
	others := s.groups[channel]
	s.mu.Unlock()
	s.SetGroup(channel, others...)
	return nil
}

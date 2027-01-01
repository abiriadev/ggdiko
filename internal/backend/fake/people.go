package fake

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// SetContacts replaces the account's friends, requests and blocks.
func (s *Session) SetContacts(cs ...backend.Contact) {
	s.mu.Lock()
	s.contacts = cs
	s.mu.Unlock()
	s.emit(backend.RelationsChanged{})
}

// SetProfile gives an account a profile. One without is known by name.
func (s *Session) SetProfile(p backend.Profile) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.profiles == nil {
		s.profiles = map[backend.ID]backend.Profile{}
	}
	s.profiles[p.User.ID] = p
}

func (s *Session) Contacts() []backend.Contact {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.contactReads++
	out := slices.Clone(s.contacts)
	backend.SortContacts(out)
	return out
}

// ContactReads is how often the contacts were read.
func (s *Session) ContactReads() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.contactReads
}

// known finds an account among all the session holds. The lock is held.
func (s *Session) known(match func(backend.User) bool) (backend.User, bool) {
	for _, c := range s.contacts {
		if match(c.User) {
			return c.User, true
		}
	}
	for _, list := range s.members {
		for _, row := range list.Rows {
			if row.Section == "" && match(row.Member.User) {
				return row.Member.User, true
			}
		}
	}
	for _, msgs := range s.messages {
		for _, m := range msgs {
			if match(m.Author) {
				return m.Author, true
			}
		}
	}
	return backend.User{}, false
}

func (s *Session) Profile(ctx context.Context, guild, user backend.ID) (backend.Profile, error) {
	if err := s.wait(ctx); err != nil {
		return backend.Profile{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.profileAsks++
	if s.SendErr != nil {
		return backend.Profile{}, s.SendErr
	}
	if p, ok := s.profiles[user]; ok {
		p.Main = cmp.Or(p.Main, p.User.Name)
		if guild == backend.Home {
			p.Joined, p.Roles, p.User.Name, p.Nick = time.Time{}, nil, p.Main, ""
		}
		return p, nil
	}
	who, ok := s.known(func(u backend.User) bool { return u.ID == user })
	if !ok {
		return backend.Profile{}, errors.New("fake: unknown user")
	}
	return backend.Profile{User: who}, nil
}

func (s *Session) Glimpse(guild, user backend.ID) backend.Profile {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.profiles[user]
	if !ok || guild == backend.Home {
		return backend.Profile{}
	}
	// What a member list and its roles tell, and no more.
	return backend.Profile{User: p.User, Nick: p.Nick, Joined: p.Joined, Roles: p.Roles, Status: p.Status, Activity: p.Activity}
}

func (s *Session) SetNote(ctx context.Context, user backend.ID, note string) error {
	p, err := s.Profile(ctx, 0, user)
	if err != nil {
		return err
	}
	s.mu.Lock()
	if full, ok := s.profiles[user]; ok {
		p = full
	}
	s.mu.Unlock()
	p.Note = note
	s.SetProfile(p)
	return nil
}

func (s *Session) Befriend(ctx context.Context, username, _ string) error {
	if err := s.wait(ctx); err != nil {
		return err
	}
	s.mu.Lock()
	who, ok := s.known(func(u backend.User) bool { return u.Username == username })
	s.mu.Unlock()
	if !ok {
		return errors.New("fake: unknown user")
	}
	return s.SetRelation(ctx, who.ID, backend.RelationFriend)
}

func (s *Session) SetFriendNickname(ctx context.Context, user backend.ID, name string) error {
	if err := s.wait(ctx); err != nil {
		return err
	}
	s.mu.Lock()
	contacts := slices.Clone(s.contacts)
	for i, c := range contacts {
		if c.User.ID == user {
			c.Called = cmp.Or(c.Called, c.User.Name)
			c.Nickname, c.User.Name = name, cmp.Or(name, c.Called)
			contacts[i] = c
		}
	}
	for i, c := range s.channels[backend.Home] {
		if c.Peer.ID == user {
			s.channels[backend.Home][i].Name = cmp.Or(name, c.Peer.Name)
		}
	}
	s.mu.Unlock()
	s.SetContacts(contacts...)
	s.emit(backend.GuildsChanged{})
	return nil
}

func (s *Session) SetIgnored(ctx context.Context, user backend.ID, on bool) error {
	if err := s.wait(ctx); err != nil {
		return err
	}
	s.mu.Lock()
	contacts := slices.Clone(s.contacts)
	at := slices.IndexFunc(contacts, func(c backend.Contact) bool { return c.User.ID == user })
	if at < 0 {
		who, ok := s.known(func(u backend.User) bool { return u.ID == user })
		if !ok {
			s.mu.Unlock()
			return errors.New("fake: unknown user")
		}
		at, contacts = len(contacts), append(contacts, backend.Contact{User: who})
	}
	contacts[at].Ignored = on
	s.mu.Unlock()
	s.SetContacts(contacts...)
	return nil
}

func (s *Session) SetRelation(ctx context.Context, user backend.ID, r backend.Relation) error {
	if err := s.wait(ctx); err != nil {
		return err
	}
	s.mu.Lock()
	if err := s.SendErr; err != nil {
		s.mu.Unlock()
		return err
	}
	who, ok := s.known(func(u backend.User) bool { return u.ID == user })
	if !ok {
		s.mu.Unlock()
		return errors.New("fake: unknown user")
	}
	next := backend.Contact{User: who, Relation: r}
	contacts := slices.Clone(s.contacts)
	at := slices.IndexFunc(contacts, func(c backend.Contact) bool { return c.User.ID == user })
	if at >= 0 {
		next.Status, next.Activity = contacts[at].Status, contacts[at].Activity
	}
	// Asking for a friend is a request, unless they asked first.
	if r == backend.RelationFriend && (at < 0 || contacts[at].Relation != backend.RelationIncoming) {
		next.Relation = backend.RelationOutgoing
	}
	switch {
	case at >= 0 && r == backend.RelationNone:
		contacts = slices.Delete(contacts, at, at+1)
	case at >= 0:
		contacts[at] = next
	case r != backend.RelationNone:
		contacts = append(contacts, next)
	}
	s.mu.Unlock()
	s.SetContacts(contacts...)
	return nil
}

func (s *Session) OpenDM(ctx context.Context, user backend.ID) (backend.ID, error) {
	if err := s.wait(ctx); err != nil {
		return 0, err
	}
	s.mu.Lock()
	if err := s.SendErr; err != nil {
		s.mu.Unlock()
		return 0, err
	}
	who, ok := s.known(func(u backend.User) bool { return u.ID == user })
	for _, c := range s.channels[backend.Home] {
		if c.Kind == backend.KindDM && c.Name == who.Name {
			s.mu.Unlock()
			return c.ID, nil
		}
	}
	s.nextID++
	id := s.nextID
	s.mu.Unlock()
	if !ok {
		return 0, errors.New("fake: unknown user")
	}
	s.AddDM(backend.Channel{ID: id, Name: who.Name, Kind: backend.KindDM, IconURL: who.AvatarURL})
	return id, nil
}

func (s *Session) CloseDM(ctx context.Context, channel backend.ID) error {
	if err := s.wait(ctx); err != nil {
		return err
	}
	s.mu.Lock()
	if err := s.SendErr; err != nil {
		s.mu.Unlock()
		return err
	}
	s.channels[backend.Home] = slices.DeleteFunc(slices.Clone(s.channels[backend.Home]), func(c backend.Channel) bool { return c.ID == channel })
	s.mu.Unlock()
	s.emit(backend.GuildsChanged{})
	return nil
}

func (s *Session) OpenGroup(ctx context.Context, users []backend.ID) (backend.ID, error) {
	if err := s.wait(ctx); err != nil {
		return 0, err
	}
	s.mu.Lock()
	if err := s.SendErr; err != nil {
		s.mu.Unlock()
		return 0, err
	}
	var names []string
	var in []backend.User
	for _, id := range users {
		if who, ok := s.known(func(u backend.User) bool { return u.ID == id }); ok {
			names, in = append(names, who.Name), append(in, who)
		}
	}
	s.nextID++
	id := s.nextID
	s.mu.Unlock()
	if len(names) != len(users) {
		return 0, errors.New("fake: unknown user")
	}
	s.AddDM(backend.Channel{ID: id, Name: strings.Join(names, ", "), Kind: backend.KindGroupDM, OwnerID: s.me.ID})
	s.SetGroup(id, in...)
	return id, nil
}

// ProfileAsks counts how many times a profile was asked for.
func (s *Session) ProfileAsks() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.profileAsks
}

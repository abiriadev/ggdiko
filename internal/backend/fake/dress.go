package fake

import (
	"context"
	"errors"
	"slices"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// dress is how the account looks: everywhere under Home, and in servers.
type dress struct {
	profiles map[backend.ID]backend.OwnProfile
	bought   []backend.Collectible
	tags     []backend.ServerTag
	games    []backend.Game
	effects  map[backend.ID]backend.ProfileEffect
}

// SetGames says which games there are.
func (s *Session) SetGames(games ...backend.Game) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.dress.games = games
}

// SetEffect says what the profile effect with an ID is.
func (s *Session) SetEffect(id backend.ID, e backend.ProfileEffect) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.dress.effects == nil {
		s.dress.effects = map[backend.ID]backend.ProfileEffect{}
	}
	s.dress.effects[id] = e
}

func (s *Session) Games(ctx context.Context, ids []backend.ID) ([]backend.Game, error) {
	if err := s.wait(ctx); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []backend.Game
	for _, g := range s.dress.games {
		if slices.Contains(ids, g.ID) {
			out = append(out, g)
		}
	}
	return out, nil
}

func (s *Session) Effect(ctx context.Context, id backend.ID) (backend.ProfileEffect, error) {
	if err := s.wait(ctx); err != nil {
		return backend.ProfileEffect{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.dress.effects[id]
	if !ok {
		return e, errors.New("fake: no such effect")
	}
	return e, nil
}

// SetServerTags gives the account servers whose tags it can wear.
func (s *Session) SetServerTags(tags ...backend.ServerTag) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.dress.tags = tags
}

func (s *Session) ServerTags() []backend.ServerTag {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.dress.tags)
}

func (s *Session) WearTag(ctx context.Context, guild backend.ID) error {
	return s.manage(ctx, func() error {
		if guild == backend.Home {
			s.me.Tag, s.me.TagBadge, s.me.TagGuild = "", "", 0
			return nil
		}
		for _, t := range s.dress.tags {
			if t.Guild == guild {
				s.me.Tag, s.me.TagBadge, s.me.TagGuild = t.Text, t.Badge, t.Guild
				return nil
			}
		}
		return errors.New("fake: the server has no tag")
	}, backend.SelfChanged{})
}

// SetCollectibles gives the account things to wear.
func (s *Session) SetCollectibles(list ...backend.Collectible) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.dress.bought = list
}

// ownProfile is the account's profile somewhere. The lock is held.
func (s *Session) ownProfile(guild backend.ID) backend.OwnProfile {
	if p, ok := s.dress.profiles[guild]; ok {
		return p
	}
	if guild.Valid() {
		return backend.OwnProfile{}
	}
	return backend.OwnProfile{Name: s.me.Name, AvatarURL: s.me.AvatarURL, Pronouns: "she/her", Bio: "Keeps the lodge."}
}

func (s *Session) OwnProfile(ctx context.Context, guild backend.ID) (backend.OwnProfile, error) {
	if err := s.wait(ctx); err != nil {
		return backend.OwnProfile{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ownProfile(guild), s.SendErr
}

func (s *Session) EditProfile(ctx context.Context, guild backend.ID, e backend.ProfileEdit) error {
	return s.manage(ctx, func() error {
		p := s.ownProfile(guild)
		text := func(to *string, from *string) {
			if from != nil {
				*to = *from
			}
		}
		text(&p.Name, e.Name)
		text(&p.Pronouns, e.Pronouns)
		text(&p.Bio, e.Bio)
		picture := func(to *string, from *[]byte, demo string) {
			if from == nil {
				return
			}
			*to = ""
			if len(*from) > 0 {
				*to = demo
			}
		}
		picture(&p.AvatarURL, e.Avatar, "demo:ocean")
		picture(&p.BannerURL, e.Banner, "demo:forest")
		if e.Accent != nil {
			p.Accent = *e.Accent
		}
		if e.Theme != nil {
			p.Theme = *e.Theme
		}
		if s.dress.profiles == nil {
			s.dress.profiles = map[backend.ID]backend.OwnProfile{}
		}
		s.dress.profiles[guild] = p
		if !guild.Valid() {
			if p.Name != "" {
				s.me.Name = p.Name
			}
			s.me.AvatarURL = p.AvatarURL
		}
		return nil
	}, backend.SelfChanged{})
}

func (s *Session) Collectibles(ctx context.Context) ([]backend.Collectible, error) {
	if err := s.wait(ctx); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]backend.Collectible(nil), s.dress.bought...), s.SendErr
}

func (s *Session) Wear(ctx context.Context, kind backend.CollectibleKind, id backend.ID) error {
	return s.manage(ctx, func() error {
		p := s.ownProfile(backend.Home)
		picture := ""
		for _, c := range s.dress.bought {
			if c.ID == id && c.Kind == kind {
				picture = c.Picture
			}
		}
		switch kind {
		case backend.CollectibleDecoration:
			p.Decoration, s.me.Decoration = id, picture
		case backend.CollectibleNameplate:
			p.Nameplate, s.me.Nameplate = id, picture
		}
		if s.dress.profiles == nil {
			s.dress.profiles = map[backend.ID]backend.OwnProfile{}
		}
		s.dress.profiles[backend.Home] = p
		return nil
	}, backend.SelfChanged{})
}

package fake

import (
	"context"
	"errors"
	"maps"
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
	badges   map[backend.ID]map[string]backend.BadgeCard
	recent   map[backend.ID][]backend.Activity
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
		wear := func(to *backend.ID, look *string, id *backend.ID, kind backend.CollectibleKind) {
			if id == nil {
				return
			}
			*to = *id
			if guild.Valid() {
				return
			}
			*look = ""
			for _, c := range s.dress.bought {
				if c.ID == *id && c.Kind == kind {
					*look = c.Picture
				}
			}
		}
		wear(&p.Decoration, &s.me.Decoration, e.Decoration, backend.CollectibleDecoration)
		wear(&p.Nameplate, &s.me.Nameplate, e.Nameplate, backend.CollectibleNameplate)
		if e.Style != nil {
			p.Style = *e.Style
		}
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

// SetBadgeCards sets what the badges of an account tell of themselves.
func (s *Session) SetBadgeCards(user backend.ID, cards map[string]backend.BadgeCard) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.dress.badges == nil {
		s.dress.badges = map[backend.ID]map[string]backend.BadgeCard{}
	}
	s.dress.badges[user] = cards
}

func (s *Session) BadgeCards(ctx context.Context, user backend.ID) (map[string]backend.BadgeCard, error) {
	if err := s.wait(ctx); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return maps.Clone(s.dress.badges[user]), nil
}

// SetRecent sets what an account did lately.
func (s *Session) SetRecent(user backend.ID, did ...backend.Activity) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.dress.recent == nil {
		s.dress.recent = map[backend.ID][]backend.Activity{}
	}
	s.dress.recent[user] = did
}

func (s *Session) Recent(ctx context.Context, user backend.ID) ([]backend.Activity, error) {
	if err := s.wait(ctx); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.dress.recent[user]), nil
}

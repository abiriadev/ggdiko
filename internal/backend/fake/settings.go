package fake

import (
	"context"
	"slices"
	"time"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// SetFolder puts guilds in a folder.
func (s *Session) SetFolder(f backend.Folder, guilds ...backend.ID) {
	s.mu.Lock()
	for i := range s.guilds {
		for _, id := range guilds {
			if s.guilds[i].ID == id {
				s.guilds[i].Folder = f
			}
		}
	}
	s.mu.Unlock()
	s.emit(backend.GuildsChanged{})
}

// choose sets what the account chose for a thread, which it joins for it.
func (s *Session) choose(ctx context.Context, thread backend.ID, change func(*backend.Channel)) error {
	if err := s.wait(ctx); err != nil {
		return err
	}
	if err := s.setThread(thread, func(c *backend.Channel) { c.Joined = true; change(c) }); err != nil {
		return err
	}
	s.emit(backend.GuildsChanged{})
	return nil
}

func (s *Session) isThread(id backend.ID) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ok := s.threads[id]
	return ok
}

func (s *Session) SetMuted(ctx context.Context, guild, channel backend.ID, m backend.Mute) error {
	until := time.Time{}
	if m.On && m.For > 0 {
		until = time.Now().Add(m.For)
	}
	if s.isThread(channel) {
		return s.choose(ctx, channel, func(c *backend.Channel) { c.Muted, c.MutedUntil = m.On, until })
	}
	if err := s.wait(ctx); err != nil {
		return err
	}
	s.mu.Lock()
	if err := s.SendErr; err != nil {
		s.mu.Unlock()
		return err
	}
	for i := range s.guilds {
		if s.guilds[i].ID == guild && !channel.Valid() {
			s.guilds[i].Muted, s.guilds[i].MutedUntil = m.On, until
		}
	}
	chs := s.channels[guild]
	for i := range chs {
		if chs[i].ID == channel {
			chs[i].Muted, chs[i].MutedUntil = m.On, until
		}
	}
	s.mu.Unlock()
	s.emit(backend.GuildsChanged{})
	return nil
}

// Notices is what else the account is told of in a server.
func (s *Session) Notices(guild backend.ID) backend.Notices {
	s.mu.Lock()
	defer s.mu.Unlock()
	if n, ok := s.notices[guild]; ok {
		return n
	}
	return backend.Notices{Mobile: true}
}

func (s *Session) SetNotices(ctx context.Context, guild backend.ID, _, now backend.Notices) error {
	if err := s.wait(ctx); err != nil {
		return err
	}
	s.mu.Lock()
	if err := s.SendErr; err != nil {
		s.mu.Unlock()
		return err
	}
	if s.notices == nil {
		s.notices = map[backend.ID]backend.Notices{}
	}
	s.notices[guild] = now
	s.mu.Unlock()
	s.emit(backend.GuildsChanged{})
	return nil
}

func (s *Session) SetNotify(ctx context.Context, guild, channel backend.ID, n backend.Notify) error {
	if s.isThread(channel) {
		return s.choose(ctx, channel, func(c *backend.Channel) { c.Notify = n })
	}
	if err := s.wait(ctx); err != nil {
		return err
	}
	s.mu.Lock()
	if err := s.SendErr; err != nil {
		s.mu.Unlock()
		return err
	}
	for i := range s.guilds {
		if s.guilds[i].ID == guild && !channel.Valid() && n != backend.NotifyDefault {
			s.guilds[i].Notify = n
		}
	}
	chs := s.channels[guild]
	for i := range chs {
		if chs[i].ID == channel {
			chs[i].Notify = n
		}
	}
	s.mu.Unlock()
	s.emit(backend.GuildsChanged{})
	return nil
}

func (s *Session) MarkUnread(ctx context.Context, channel, message backend.ID) error {
	if err := s.wait(ctx); err != nil {
		return err
	}
	s.mu.Lock()
	if err := s.SendErr; err != nil {
		s.mu.Unlock()
		return err
	}
	var before backend.ID
	for _, m := range s.messages[channel] {
		if m.ID < message {
			before = max(before, m.ID)
		}
	}
	s.read[channel] = before
	s.mu.Unlock()
	s.emit(backend.ReadChanged{ChannelID: channel})
	return nil
}

func (s *Session) Self() backend.Self {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.self
}

func (s *Session) SetStatus(ctx context.Context, status backend.Status, _ time.Duration) error {
	return s.setSelf(ctx, func(self *backend.Self) { self.Status = status })
}

func (s *Session) SetCustomStatus(ctx context.Context, text string) error {
	return s.setSelf(ctx, func(self *backend.Self) { self.Custom = text })
}

func (s *Session) setSelf(ctx context.Context, change func(*backend.Self)) error {
	if err := s.wait(ctx); err != nil {
		return err
	}
	s.mu.Lock()
	err := s.SendErr
	if err == nil {
		change(&s.self)
	}
	s.mu.Unlock()
	if err == nil {
		s.emit(backend.SelfChanged{})
	}
	return err
}

func (s *Session) Options() backend.Options {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.options.Known {
		// The demo shows the IDs of things, as one who writes a client would.
		o := backend.DefaultOptions()
		o.Developer = true
		return o
	}
	return s.options
}

func (s *Session) SetOptions(ctx context.Context, o backend.Options) error {
	if err := s.wait(ctx); err != nil {
		return err
	}
	o.Known = true
	s.mu.Lock()
	s.options = o
	s.mu.Unlock()
	s.emit(backend.OptionsChanged{})
	return nil
}

// demoPrivacy is what an account lets others know of it that changed
// nothing.
var demoPrivacy = backend.Privacy{
	Known: true, Spam: backend.SpamOthers, Improve: true, Personal: true, Ads: true, PartnerAds: true, Clips: true,
	Profile: backend.AudienceServers, PushProfile: true, PushOnline: true, PushStream: true, PushStatus: true,
	Activity: backend.AudienceServers, AskNotes: true, JoinFriends: true, JoinVoice: true,
}

func (s *Session) Privacy(ctx context.Context) (backend.Privacy, error) {
	if err := s.wait(ctx); err != nil {
		return backend.Privacy{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.privacy.Known {
		return demoPrivacy, nil
	}
	return s.privacy, nil
}

func (s *Session) SetPrivacy(ctx context.Context, _, now backend.Privacy) error {
	if err := s.wait(ctx); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.SendErr != nil {
		return s.SendErr
	}
	s.privacy = now
	return nil
}

func (s *Session) Devices(ctx context.Context) ([]backend.Device, error) {
	if err := s.wait(ctx); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.devices), nil
}

func (s *Session) Grants(ctx context.Context) ([]backend.Grant, error) {
	if err := s.wait(ctx); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.grants), nil
}

func (s *Session) Revoke(ctx context.Context, grant backend.ID) error {
	if err := s.wait(ctx); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.grants = slices.DeleteFunc(s.grants, func(g backend.Grant) bool { return g.ID == grant })
	return nil
}

func (s *Session) Connected(ctx context.Context) ([]backend.Connection, error) {
	if err := s.wait(ctx); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.connected), nil
}

func (s *Session) ShowConnected(ctx context.Context, c backend.Connection, shown bool) error {
	return s.changeConnected(ctx, func(all []backend.Connection) []backend.Connection {
		for i := range all {
			if all[i].Kind == c.Kind && all[i].ID == c.ID {
				all[i].Shown = shown
			}
		}
		return all
	})
}

func (s *Session) Disconnect(ctx context.Context, c backend.Connection) error {
	return s.changeConnected(ctx, func(all []backend.Connection) []backend.Connection {
		return slices.DeleteFunc(all, func(o backend.Connection) bool { return o.Kind == c.Kind && o.ID == c.ID })
	})
}

func (s *Session) changeConnected(ctx context.Context, change func([]backend.Connection) []backend.Connection) error {
	if err := s.wait(ctx); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.SendErr != nil {
		return s.SendErr
	}
	s.connected = change(slices.Clone(s.connected))
	return nil
}

// demoAccount is what the account of the demo is signed in with and has
// let in.
func (s *Session) demoAccount(at time.Time) {
	s.devices = []backend.Device{
		{ID: "a", OS: "Linux", Client: "Discord Client", Place: "Harbor Town, Northland", Used: at},
		{ID: "b", OS: "Android", Client: "Discord Android", Place: "Harbor Town, Northland", Used: at.Add(-13 * time.Hour)},
		{ID: "c", OS: "Windows", Client: "Chrome", Place: "Old Mill, Northland", Used: at.AddDate(0, 0, -5)},
	}
	s.grants = []backend.Grant{
		{ID: 8801, App: 8811, Bot: 8812, Name: "Card Table", About: "Card games for a server with an hour to spare.",
			Terms: "https://example.com/terms", Policy: "https://example.com/privacy",
			Scopes: []string{"applications.commands", "rpc.activities.write", "identify"}, At: at.AddDate(0, -5, 0)},
		{ID: 8802, App: 8821, Name: "Tea Timer", Scopes: []string{"identify", "email"}, At: at.AddDate(-1, -2, 0)},
	}
	s.connected = []backend.Connection{{Kind: "github", ID: "77", Name: "margot-tea", Verified: true, Shown: true}}
}

func (s *Session) FollowSome(ctx context.Context, guild backend.ID, on bool) error {
	return s.manage(ctx, func() error { s.follows(guild, on); return nil })
}

func (s *Session) FollowChannels(ctx context.Context, guild backend.ID, on bool, channels ...backend.ID) error {
	return s.manage(ctx, func() error {
		s.follows(guild, true)
		for i, c := range s.channels[guild] {
			if slices.Contains(channels, c.ID) {
				s.channels[guild][i].Followed = on
			}
		}
		return nil
	})
}

func (s *Session) PinChannel(ctx context.Context, guild, channel backend.ID, on bool) error {
	return s.manage(ctx, func() error {
		for i, c := range s.channels[guild] {
			if c.ID == channel {
				s.channels[guild][i].Top, s.channels[guild][i].Followed = on, c.Followed || on
			}
		}
		return nil
	})
}

// follows has only the followed channels of a guild listed, or all.
func (s *Session) follows(guild backend.ID, on bool) {
	for i := range s.guilds {
		if s.guilds[i].ID == guild {
			s.guilds[i].Follows = on
		}
	}
}

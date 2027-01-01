package fake

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// admin is what the settings of a guild keep.
type admin struct {
	settings  backend.GuildSettings
	rules     []string
	rulesOn   bool
	sounds    []backend.Sound
	hooks     []backend.Webhook
	apps      []backend.App
	auto      []backend.AutoRule
	template  backend.TemplateLink
	records   []backend.MemberRecord
	profile   *backend.GuildProfile // once it was set
	pauses    backend.Pauses
	newcomers backend.Newcomers // but for the questions and the guide
}

// SetAdmin fills what a guild's settings show: its sounds, webhooks, apps,
// rules of AutoMod and members.
func (s *Session) SetAdmin(guild backend.ID, settings backend.GuildSettings, sounds []backend.Sound, hooks []backend.Webhook,
	apps []backend.App, auto []backend.AutoRule, records []backend.MemberRecord) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a := &s.server(guild).admin
	a.settings, a.sounds, a.hooks, a.apps, a.auto, a.records = settings, sounds, hooks, apps, auto, records
}

// Admin is what a guild's settings hold now, for tests.
func (s *Session) Admin(guild backend.ID) (backend.GuildSettings, []backend.Webhook, []backend.AutoRule, backend.TemplateLink) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a := s.server(guild).admin
	return a.settings, slices.Clone(a.hooks), slices.Clone(a.auto), a.template
}

// look reads something of a guild's settings as a request would.
func look[T any](ctx context.Context, s *Session, guild backend.ID, get func(a *admin) T) (T, error) {
	var zero T
	if err := s.wait(ctx); err != nil {
		return zero, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.SendErr != nil {
		return zero, s.SendErr
	}
	return get(&s.server(guild).admin), nil
}

// id makes an ID. The lock is held.
func (s *Session) id() backend.ID {
	s.nextID++
	return s.nextID
}

func (s *Session) GuildSettings(ctx context.Context, guild backend.ID) (backend.GuildSettings, error) {
	return look(ctx, s, guild, func(a *admin) backend.GuildSettings {
		out := a.settings
		for _, g := range s.guilds {
			if g.ID == guild {
				out.Community = g.Community
			}
		}
		return out
	})
}

func (s *Session) SetGuildSettings(ctx context.Context, guild backend.ID, _, now backend.GuildSettings) error {
	return s.manage(ctx, func() error {
		s.server(guild).admin.settings = now
		return nil
	})
}

func (s *Session) SetGuildProfile(ctx context.Context, guild backend.ID, _, now backend.GuildProfile) error {
	return s.manage(ctx, func() error {
		for i := range s.guilds {
			if s.guilds[i].ID != guild {
				continue
			}
			s.guilds[i].Name = now.Name
			if now.NewIcon {
				s.guilds[i].IconURL = ""
				if len(now.Icon) > 0 {
					s.guilds[i].IconURL = "demo:sunset"
				}
			}
		}
		now.Icon, now.NewIcon = nil, false
		s.server(guild).admin.profile = &now
		return nil
	})
}

func (s *Session) setCommunity(ctx context.Context, guild backend.ID, on bool) error {
	return s.manage(ctx, func() error {
		for i := range s.guilds {
			if s.guilds[i].ID == guild {
				s.guilds[i].Community = on
			}
		}
		return nil
	})
}

func (s *Session) EnableCommunity(ctx context.Context, guild backend.ID, c backend.CommunityStart) error {
	s.mu.Lock()
	a := &s.server(guild).admin.settings
	a.Rules, a.Updates, a.MentionsOnly = c.Rules, c.Updates, true
	s.mu.Unlock()
	return s.setCommunity(ctx, guild, true)
}

func (s *Session) DisableCommunity(ctx context.Context, guild backend.ID) error {
	return s.setCommunity(ctx, guild, false)
}

func (s *Session) Newcomers(ctx context.Context, guild backend.ID) (backend.Newcomers, error) {
	return look(ctx, s, guild, func(a *admin) backend.Newcomers {
		out := a.newcomers
		out.Prompts, out.Guide = s.onboarding[guild].Prompts, s.guides[guild]
		for _, g := range s.guilds {
			if g.ID == guild {
				out.Guided = g.Guided
			}
		}
		return out
	})
}

func (s *Session) SetNewcomers(ctx context.Context, guild backend.ID, _, now backend.Newcomers) error {
	return s.manage(ctx, func() error {
		s.server(guild).admin.newcomers = now
		o := s.onboarding[guild]
		o.Prompts = now.Prompts
		if s.onboarding == nil {
			s.onboarding = map[backend.ID]backend.Onboarding{}
		}
		if s.guides == nil {
			s.guides = map[backend.ID]backend.Guide{}
		}
		s.onboarding[guild], s.guides[guild] = o, now.Guide
		for i := range s.guilds {
			if s.guilds[i].ID == guild {
				s.guilds[i].Guided, s.guilds[i].Onboards = now.Guided, now.Enabled
			}
		}
		return nil
	})
}

func (s *Session) DeleteGuild(ctx context.Context, guild backend.ID) error {
	return s.manage(ctx, func() error {
		s.guilds = slices.DeleteFunc(s.guilds, func(g backend.Guild) bool { return g.ID == guild })
		return nil
	})
}

func (s *Session) ServerRules(ctx context.Context, guild backend.ID) ([]string, bool, error) {
	type rules struct {
		list []string
		on   bool
	}
	r, err := look(ctx, s, guild, func(a *admin) rules { return rules{slices.Clone(a.rules), a.rulesOn} })
	return r.list, r.on, err
}

func (s *Session) SetServerRules(ctx context.Context, guild backend.ID, rules []string, on bool) error {
	return s.manage(ctx, func() error {
		a := &s.server(guild).admin
		a.rules, a.rulesOn = slices.Clone(rules), on && len(rules) > 0
		return nil
	})
}

func (s *Session) AddSticker(ctx context.Context, guild backend.ID, name, _, _ string, _ []byte) error {
	return s.manage(ctx, func() error {
		s.stickers[guild] = append(s.stickers[guild], backend.Sticker{ID: s.id(), Name: name, URL: "demo:sunset"})
		return nil
	})
}

func (s *Session) EditSticker(ctx context.Context, guild, sticker backend.ID, name string) error {
	return s.manage(ctx, func() error {
		for i := range s.stickers[guild] {
			if s.stickers[guild][i].ID == sticker {
				s.stickers[guild][i].Name = name
			}
		}
		return nil
	})
}

func (s *Session) DeleteSticker(ctx context.Context, guild, sticker backend.ID) error {
	return s.manage(ctx, func() error {
		s.stickers[guild] = slices.DeleteFunc(s.stickers[guild], func(st backend.Sticker) bool { return st.ID == sticker })
		return nil
	})
}

func (s *Session) Sounds(ctx context.Context, guild backend.ID) ([]backend.Sound, error) {
	return look(ctx, s, guild, func(a *admin) []backend.Sound { return slices.Clone(a.sounds) })
}

func (s *Session) AddSound(ctx context.Context, guild backend.ID, name, emoji, _ string, _ []byte) error {
	return s.manage(ctx, func() error {
		a := &s.server(guild).admin
		a.sounds = append(a.sounds, backend.Sound{ID: s.id(), Name: name, Emoji: emoji, By: s.me})
		return nil
	})
}

func (s *Session) DeleteSound(ctx context.Context, guild, sound backend.ID) error {
	return s.manage(ctx, func() error {
		a := &s.server(guild).admin
		a.sounds = slices.DeleteFunc(a.sounds, func(x backend.Sound) bool { return x.ID == sound })
		return nil
	})
}

func (s *Session) SearchMembers(ctx context.Context, guild backend.ID, query string) ([]backend.MemberRecord, error) {
	return look(ctx, s, guild, func(a *admin) []backend.MemberRecord {
		query = strings.ToLower(query)
		var out []backend.MemberRecord
		for _, r := range a.records {
			if strings.HasPrefix(strings.ToLower(r.User.Name), query) || strings.HasPrefix(strings.ToLower(r.User.Username), query) {
				out = append(out, r)
			}
		}
		return out
	})
}

// prunable are the members a prune removes: those without roles. The lock
// is held.
func prunable(a *admin) int {
	n := 0
	for _, r := range a.records {
		if len(r.Roles) == 0 {
			n++
		}
	}
	return n
}

func (s *Session) PruneCount(ctx context.Context, guild backend.ID, _ int) (int, error) {
	return look(ctx, s, guild, prunable)
}

func (s *Session) Prune(ctx context.Context, guild backend.ID, _ int) (int, error) {
	n := 0
	err := s.manage(ctx, func() error {
		a := &s.server(guild).admin
		n = prunable(a)
		a.records = slices.DeleteFunc(a.records, func(r backend.MemberRecord) bool { return len(r.Roles) == 0 })
		return nil
	})
	return n, err
}

func (s *Session) Webhooks(ctx context.Context, guild backend.ID) ([]backend.Webhook, error) {
	return look(ctx, s, guild, func(a *admin) []backend.Webhook { return slices.Clone(a.hooks) })
}

func (s *Session) CreateWebhook(ctx context.Context, channel backend.ID, name string) error {
	return s.manage(ctx, func() error {
		c, err := s.channel(channel)
		if err != nil {
			return err
		}
		a := &s.server(c.GuildID).admin
		id := s.id()
		a.hooks = append(a.hooks, backend.Webhook{ID: id, Name: name, Channel: channel, By: s.me,
			URL: "https://discord.com/api/webhooks/" + id.String() + "/demo"})
		return nil
	})
}

// hook finds a webhook. The lock is held.
func (s *Session) hook(id backend.ID) (*admin, int) {
	for _, sv := range s.servers {
		if i := slices.IndexFunc(sv.admin.hooks, func(w backend.Webhook) bool { return w.ID == id }); i >= 0 {
			return &sv.admin, i
		}
	}
	return nil, -1
}

func (s *Session) EditWebhook(ctx context.Context, webhook backend.ID, name string, channel backend.ID) error {
	return s.manage(ctx, func() error {
		a, i := s.hook(webhook)
		if a == nil {
			return errors.New("fake: unknown webhook")
		}
		a.hooks[i].Name, a.hooks[i].Channel = name, channel
		return nil
	})
}

func (s *Session) DeleteWebhook(ctx context.Context, webhook backend.ID) error {
	return s.manage(ctx, func() error {
		if a, i := s.hook(webhook); a != nil {
			a.hooks = slices.Delete(a.hooks, i, i+1)
		}
		return nil
	})
}

func (s *Session) Apps(ctx context.Context, guild backend.ID) ([]backend.App, error) {
	return look(ctx, s, guild, func(a *admin) []backend.App { return slices.Clone(a.apps) })
}

func (s *Session) RemoveApp(ctx context.Context, guild, app backend.ID) error {
	return s.manage(ctx, func() error {
		a := &s.server(guild).admin
		a.apps = slices.DeleteFunc(a.apps, func(x backend.App) bool { return x.ID == app })
		return nil
	})
}

func (s *Session) AutoRules(ctx context.Context, guild backend.ID) ([]backend.AutoRule, error) {
	return look(ctx, s, guild, func(a *admin) []backend.AutoRule { return slices.Clone(a.auto) })
}

func (s *Session) SaveAutoRule(ctx context.Context, guild backend.ID, r backend.AutoRule) error {
	return s.manage(ctx, func() error {
		a := &s.server(guild).admin
		if i := slices.IndexFunc(a.auto, func(x backend.AutoRule) bool { return x.ID == r.ID }); i >= 0 {
			a.auto[i] = r
			return nil
		}
		r.ID = s.id()
		a.auto = append(a.auto, r)
		return nil
	})
}

func (s *Session) DeleteAutoRule(ctx context.Context, guild, rule backend.ID) error {
	return s.manage(ctx, func() error {
		a := &s.server(guild).admin
		a.auto = slices.DeleteFunc(a.auto, func(x backend.AutoRule) bool { return x.ID == rule })
		return nil
	})
}

func (s *Session) Template(ctx context.Context, guild backend.ID) (backend.TemplateLink, error) {
	return look(ctx, s, guild, func(a *admin) backend.TemplateLink { return a.template })
}

func (s *Session) SaveTemplate(ctx context.Context, guild backend.ID, name, description string) error {
	return s.manage(ctx, func() error {
		t := &s.server(guild).admin.template
		if t.Code == "" {
			t.Code = "demoTemplate"
		}
		t.Name, t.Description = name, description
		return nil
	})
}

func (s *Session) SyncTemplate(ctx context.Context, guild backend.ID) error {
	return s.manage(ctx, func() error {
		s.server(guild).admin.template.Stale = false
		return nil
	})
}

func (s *Session) DeleteTemplate(ctx context.Context, guild backend.ID) error {
	return s.manage(ctx, func() error {
		s.server(guild).admin.template = backend.TemplateLink{}
		return nil
	})
}

// demoAdmin is what the demo's server shows in its settings.
func (s *Session) demoAdmin(at time.Time) {
	day := 24 * time.Hour
	s.SetAdmin(DemoGuild,
		backend.GuildSettings{Language: "en-US", Rules: DemoRandom,
			Description: "A lodge for those who build toolkits.", SystemChannel: DemoGeneral,
			Welcome: true, WelcomeReplies: true, BoostNotes: true, Tips: true, MentionsOnly: true,
			IdleAfter: 5 * time.Minute, Verification: 1, Filter: 2, Boosts: 3, BoostLevel: 1,
		},
		[]backend.Sound{{ID: 9101, Name: "kettle", Emoji: "\U0001FAD6", By: DemoFriend}},
		[]backend.Webhook{{ID: 9201, Name: "Release notes", Channel: DemoGeneral, By: DemoFriend,
			URL: "https://discord.com/api/webhooks/9201/demo"}},
		[]backend.App{{ID: 9301, Name: "Clyde", By: DemoFriend, Added: at.Add(-40 * day)}},
		[]backend.AutoRule{
			{ID: 9401, Name: "Block Mention Spam", Kind: backend.AutoMentions, Enabled: true, Mentions: 20, Block: true},
			{ID: 9402, Name: "No spoilers", Kind: backend.AutoWords, Enabled: false, Words: []string{"spoiler*"}, Block: true, Alert: DemoGeneral},
		},
		[]backend.MemberRecord{
			{User: s.me, Joined: at.Add(-200 * day), Created: at.Add(-900 * day), Roles: s.roles[DemoGuild]},
			{User: DemoFriend, Joined: at.Add(-90 * day), Created: at.Add(-1500 * day), Invite: "maple", Roles: s.roles[DemoGuild]},
			{User: backend.User{ID: 104, Name: "Rowan", Username: "rowan.w"}, Joined: at.Add(-3 * day), Created: at.Add(-400 * day), Invite: "maple"},
			{User: backend.User{ID: 105, Name: "Hazel", Username: "hazel"}, Joined: at.Add(-1 * day), Created: at.Add(-30 * day), Invite: "maple"},
		},
	)
}

func (s *Session) Pauses(ctx context.Context, guild backend.ID) (backend.Pauses, error) {
	return look(ctx, s, guild, func(a *admin) backend.Pauses { return a.pauses })
}

func (s *Session) SetPauses(ctx context.Context, guild backend.ID, p backend.Pauses) error {
	return s.manage(ctx, func() error {
		s.server(guild).admin.pauses = p
		return nil
	})
}

// ReportRaid is taken and nothing comes of it.
func (s *Session) ReportRaid(ctx context.Context, _ backend.ID) error {
	return s.manage(ctx, func() error { return nil })
}

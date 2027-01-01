package live

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"slices"
	"time"

	"github.com/diamondburned/arikawa/v3/api"
	"github.com/diamondburned/arikawa/v3/discord"
	"github.com/diamondburned/arikawa/v3/gateway"
	"github.com/diamondburned/arikawa/v3/utils/httputil"
	"github.com/diamondburned/arikawa/v3/utils/ws"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// What the flags of an account's settings say of the channels it lists: of
// a server, that it lists those it follows alone, and of a channel, that
// it follows it.
const (
	guildFollows   = 1 << 14
	channelFollows = 1 << 12
	channelTop     = 1 << 11
)

const (
	// guideResource marks a channel the guide of a server leads to.
	guideResource discord.ChannelFlags = 1 << 7
	// guideDone marks a member who did all that the guide asks.
	guideDone discord.MemberFlags = 1 << 6
)

// listFlags are the flags of the account's settings for a server and its
// channels, which arikawa leaves out.
type listFlags struct {
	Guild discord.GuildID `json:"guild_id"`
	Flags int             `json:"flags"`
	// What the account is not told of.
	NoEveryone bool  `json:"suppress_everyone"`
	NoRoles    bool  `json:"suppress_roles"`
	NoEvents   bool  `json:"mute_scheduled_events"`
	Highlights int   `json:"notify_highlights"`
	Mobile     *bool `json:"mobile_push"`
	Channels   []struct {
		ID    discord.ChannelID `json:"channel_id"`
		Flags int               `json:"flags"`
	} `json:"channel_overrides"`
}

func (l listFlags) of(channel discord.ChannelID) int {
	for _, c := range l.Channels {
		if c.ID == channel {
			return c.Flags
		}
	}
	return 0
}

// guildParts is what of a server arikawa leaves out and may change.
type guildParts struct {
	Paused *struct {
		Invites  time.Time `json:"invites_disabled_until"`
		Messages time.Time `json:"dms_disabled_until"`
	} `json:"incidents_data"`
	Bar *bool `json:"premium_progress_bar_enabled"`
}

// guildUpdateEvent is arikawa's event with what it leaves out.
type guildUpdateEvent struct {
	gateway.GuildUpdateEvent
	parts guildParts
}

func (e *guildUpdateEvent) UnmarshalJSON(b []byte) error {
	if err := json.Unmarshal(b, &e.GuildUpdateEvent); err != nil {
		return err
	}
	return json.Unmarshal(b, &e.parts)
}

func (s *Session) noteGuild(ev *guildUpdateEvent) {
	s.mu.Lock()
	s.notePaused(ev.ID, ev.parts)
	if ev.parts.Bar != nil {
		if s.boostBars == nil {
			s.boostBars = map[discord.GuildID]bool{}
		}
		s.boostBars[ev.ID] = *ev.parts.Bar
	}
	s.mu.Unlock()
	// arikawa keeps the server as its own event has it, which comes back
	// here and says that it changed.
	plain := ev.GuildUpdateEvent
	go s.state.Session.Handler.Call(&plain)
}

// notePaused keeps until when what of a server is paused. It is called with
// the lock held.
func (s *Session) notePaused(guild discord.GuildID, parts guildParts) {
	if s.paused == nil {
		s.paused = map[discord.GuildID]backend.Pauses{}
	}
	delete(s.paused, guild)
	if parts.Paused != nil {
		s.paused[guild] = backend.Pauses(*parts.Paused)
	}
}

// guildSettingsEvent is arikawa's event with what it leaves out.
type guildSettingsEvent struct {
	gateway.UserGuildSettingsUpdateEvent
	flags listFlags
}

func (e *guildSettingsEvent) UnmarshalJSON(b []byte) error {
	if err := json.Unmarshal(b, &e.UserGuildSettingsUpdateEvent); err != nil {
		return err
	}
	return json.Unmarshal(b, &e.flags)
}

func init() {
	gateway.OpUnmarshalers.Add(func() ws.Event { return new(guildSettingsEvent) }, func() ws.Event { return new(guildUpdateEvent) })
}

// noteListing reads what shapes the channel lists as the account signs in:
// the events of its servers and the channels it follows.
func (s *Session) noteListing(ready []byte) {
	var in struct {
		Guilds []struct {
			ID     discord.GuildID               `json:"id"`
			Events []discord.GuildScheduledEvent `json:"guild_scheduled_events"`
			guildParts
			Properties guildParts `json:"properties"`
		} `json:"guilds"`
		Settings json.RawMessage `json:"user_guild_settings"`
	}
	if err := json.Unmarshal(ready, &in); err != nil {
		slog.Warn("channel lists at sign-in", "err", err)
		return
	}
	// The settings are a list, or are in one that has a version too.
	var flags []listFlags
	if list := bytes.TrimSpace(in.Settings); len(list) > 0 && list[0] == '{' {
		var versioned struct {
			Entries []listFlags `json:"entries"`
		}
		_ = json.Unmarshal(list, &versioned)
		flags = versioned.Entries
	} else if len(list) > 0 {
		_ = json.Unmarshal(list, &flags)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.planned, s.listFlags = map[discord.GuildID][]discord.GuildScheduledEvent{}, map[discord.GuildID]listFlags{}
	for _, g := range in.Guilds {
		s.planned[g.ID] = g.Events
		if g.Paused == nil {
			g.Paused = g.Properties.Paused
		}
		s.notePaused(g.ID, g.guildParts)
	}
	for _, f := range flags {
		s.listFlags[f.Guild] = f
	}
}

func (s *Session) noteGuildSettings(ev *guildSettingsEvent) {
	s.mu.Lock()
	if s.listFlags == nil {
		s.listFlags = map[discord.GuildID]listFlags{}
	}
	s.listFlags[ev.flags.Guild] = ev.flags
	s.mu.Unlock()
	// ningen learns from arikawa's own event what is muted: see
	// noteThreadMember. It comes back here and says that the list changed.
	plain := ev.UserGuildSettingsUpdateEvent
	go s.state.State.Handler.Call(&plain)
}

// highlightsOff is what notify_highlights is when there are to be none, and
// highlightsOn when there are.
const highlightsOff, highlightsOn = 1, 2

func (s *Session) Notices(guild backend.ID) backend.Notices {
	s.mu.Lock()
	defer s.mu.Unlock()
	f := s.listFlags[discord.GuildID(guild)]
	return backend.Notices{NoEveryone: f.NoEveryone, NoRoles: f.NoRoles, NoEvents: f.NoEvents, NoHighlights: f.Highlights == highlightsOff,
		Mobile: f.Mobile == nil || *f.Mobile}
}

func (s *Session) SetNotices(ctx context.Context, guild backend.ID, old, now backend.Notices) error {
	change := map[string]any{}
	set := func(name string, a, b bool) {
		if a != b {
			change[name] = b
		}
	}
	set("suppress_everyone", old.NoEveryone, now.NoEveryone)
	set("suppress_roles", old.NoRoles, now.NoRoles)
	set("mute_scheduled_events", old.NoEvents, now.NoEvents)
	set("mobile_push", old.Mobile, now.Mobile)
	if old.NoHighlights != now.NoHighlights {
		change["notify_highlights"] = highlightsOn
		if now.NoHighlights {
			change["notify_highlights"] = highlightsOff
		}
	}
	if len(change) == 0 {
		return nil
	}
	return s.state.Client.WithContext(ctx).FastRequest("PATCH", api.EndpointMe+"/guilds/"+guild.String()+"/settings", httputil.WithJSONBody(change))
}

// notePlanned keeps an event that was made or changed, and forgets one that
// is over or gone.
func (s *Session) notePlanned(e discord.GuildScheduledEvent, gone bool) {
	s.mu.Lock()
	if s.planned == nil {
		s.planned = map[discord.GuildID][]discord.GuildScheduledEvent{}
	}
	list := slices.DeleteFunc(slices.Clone(s.planned[e.GuildID]), func(was discord.GuildScheduledEvent) bool { return was.ID == e.ID })
	if !gone && e.Status <= eventActive {
		list = append(list, e)
	}
	s.planned[e.GuildID] = list
	s.mu.Unlock()
	s.emit(backend.GuildsChanged{})
}

// plannedIn are the events of a server the account can see, by when they
// start: one in a voice channel is only for those who see that.
func (s *Session) plannedIn(guild discord.GuildID) []discord.GuildScheduledEvent {
	s.mu.Lock()
	list := slices.Clone(s.planned[guild])
	s.mu.Unlock()
	if len(list) == 0 {
		return nil
	}
	rights := s.rights(guild)
	list = slices.DeleteFunc(list, func(e discord.GuildScheduledEvent) bool {
		if !e.ChannelID.IsValid() {
			return false
		}
		c, err := s.state.Cabinet.Channel(e.ChannelID)
		return err != nil || len(rights.seen([]discord.Channel{*c}, shownTypes)) == 0
	})
	slices.SortFunc(list, func(a, b discord.GuildScheduledEvent) int { return a.StartTime.Time().Compare(b.StartTime.Time()) })
	return list
}

// listing fills in what a server's channel list begins with.
func (s *Session) listing(out *backend.Guild, g discord.Guild, channels []discord.Channel) {
	has := func(f discord.GuildFeature) bool { return slices.Contains(g.Features, f) }
	out.Onboards = out.Community && has("GUILD_ONBOARDING")
	out.Asks = out.Community && has("GUILD_ONBOARDING_HAS_PROMPTS")
	s.mu.Lock()
	out.Follows = s.listFlags[g.ID].Flags&guildFollows != 0
	paused, now := s.paused[g.ID], time.Now()
	s.mu.Unlock()
	out.InvitesPaused = has("INVITES_DISABLED") || paused.Invites.After(now)
	out.Secured = paused.Invites.After(now) || paused.Messages.After(now)
	events := s.plannedIn(g.ID)
	out.Planned = len(events)
	for _, e := range events {
		if e.Status == eventActive {
			out.Live = backend.LiveEvent{ID: backend.ID(e.ID), Name: e.Name, Channel: idOf(e.ChannelID)}
			if e.EntityMetadata != nil {
				out.Live.Where = e.EntityMetadata.Location
			}
			break
		}
	}
	// The guide is for those who just came, until they did what it asks,
	// unless it leads to channels worth reading.
	out.Guided = out.Onboards && has("GUILD_SERVER_GUIDE")
	if out.Guided && !slices.ContainsFunc(channels, func(c discord.Channel) bool { return c.Flags&guideResource != 0 }) {
		done := false
		if m, err := s.state.Cabinet.Member(g.ID, discord.UserID(s.me.ID)); err == nil {
			done = m.Flags&guideDone != 0
		}
		out.Guided = !done && time.Since(out.Joined) < 7*24*time.Hour
	}
}

// followed are the flags of a server's channels, and live the names of the
// events that go on in them.
func (s *Session) followed(guild discord.GuildID) (flags map[discord.ChannelID]int, live map[discord.ChannelID]string) {
	flags, live = map[discord.ChannelID]int{}, map[discord.ChannelID]string{}
	for _, e := range s.plannedIn(guild) {
		if e.Status == eventActive && e.ChannelID.IsValid() && live[e.ChannelID] == "" {
			live[e.ChannelID] = e.Name
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, c := range s.listFlags[guild].Channels {
		flags[c.ID] = c.Flags
	}
	return flags, live
}

// with is a flag among others, or not.
func with(flags, flag int, on bool) int {
	if on {
		return flags | flag
	}
	return flags &^ flag
}

func (s *Session) FollowSome(ctx context.Context, guild backend.ID, on bool) error {
	s.mu.Lock()
	flags := s.listFlags[discord.GuildID(guild)].Flags
	s.mu.Unlock()
	return s.changeListing(ctx, guild, map[string]any{"flags": with(flags, guildFollows, on)})
}

func (s *Session) FollowChannels(ctx context.Context, guild backend.ID, on bool, channels ...backend.ID) error {
	s.mu.Lock()
	was := s.listFlags[discord.GuildID(guild)]
	s.mu.Unlock()
	overrides := map[string]any{}
	for _, id := range channels {
		overrides[id.String()] = map[string]any{"flags": with(was.of(discord.ChannelID(id)), channelFollows, on)}
	}
	change := map[string]any{"channel_overrides": overrides}
	if was.Flags&guildFollows == 0 {
		// To leave one out is to list only some from now on.
		change["flags"] = with(was.Flags, guildFollows, true)
	}
	return s.changeListing(ctx, guild, change)
}

func (s *Session) PinChannel(ctx context.Context, guild, channel backend.ID, on bool) error {
	s.mu.Lock()
	flags := s.listFlags[discord.GuildID(guild)].of(discord.ChannelID(channel))
	s.mu.Unlock()
	flags = with(flags, channelTop, on)
	if on {
		flags |= channelFollows // as Discord's own client does
	}
	return s.changeListing(ctx, guild, map[string]any{"channel_overrides": map[string]any{channel.String(): map[string]any{"flags": flags}}})
}

func (s *Session) changeListing(ctx context.Context, guild backend.ID, change map[string]any) error {
	return s.state.Client.WithContext(ctx).FastRequest("PATCH", api.EndpointMe+"/guilds/"+guild.String()+"/settings", httputil.WithJSONBody(change))
}

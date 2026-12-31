package live

import (
	"context"
	"log/slog"
	"net/url"
	"time"

	"github.com/diamondburned/arikawa/v3/api"
	"github.com/diamondburned/arikawa/v3/discord"
	"github.com/diamondburned/arikawa/v3/gateway"
	"github.com/diamondburned/arikawa/v3/utils/ws"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/sound"
)

// room is what Discord says of a voice channel: the line over it, and
// when the talk in it began.
type room struct {
	status string
	since  time.Time
}

// What the gateway says of voice channels, which arikawa does not know:
// a change of either, and both for a whole guild once they are asked for.
type (
	voiceStartEvent struct {
		ID      discord.ChannelID `json:"id"`
		GuildID discord.GuildID   `json:"guild_id"`
		Start   *float64          `json:"voice_start_time"` // in seconds
	}
	voiceStatusEvent struct {
		ID      discord.ChannelID `json:"id"`
		GuildID discord.GuildID   `json:"guild_id"`
		Status  string            `json:"status"`
	}
	channelInfoEvent struct {
		GuildID  discord.GuildID `json:"guild_id"`
		Channels []struct {
			ID     discord.ChannelID `json:"id"`
			Status string            `json:"status"`
			Start  *float64          `json:"voice_start_time"`
		} `json:"channels"`
	}
	channelInfoCommand struct {
		GuildID discord.GuildID `json:"guild_id"`
		Fields  []string        `json:"fields"`
	}
)

const opChannelInfo = 43

func (*voiceStartEvent) Op() ws.OpCode              { return 0 }
func (*voiceStartEvent) EventType() ws.EventType    { return "VOICE_CHANNEL_START_TIME_UPDATE" }
func (*voiceStatusEvent) Op() ws.OpCode             { return 0 }
func (*voiceStatusEvent) EventType() ws.EventType   { return "VOICE_CHANNEL_STATUS_UPDATE" }
func (*channelInfoEvent) Op() ws.OpCode             { return 0 }
func (*channelInfoEvent) EventType() ws.EventType   { return "CHANNEL_INFO" }
func (*channelInfoCommand) Op() ws.OpCode           { return opChannelInfo }
func (*channelInfoCommand) EventType() ws.EventType { return "" }

func init() {
	gateway.OpUnmarshalers.Add(
		func() ws.Event { return new(voiceStartEvent) },
		func() ws.Event { return new(voiceStatusEvent) },
		func() ws.Event { return new(channelInfoEvent) },
	)
}

func started(at *float64) time.Time {
	if at == nil || *at <= 0 {
		return time.Time{}
	}
	return time.UnixMilli(int64(*at * 1000))
}

// noteRoom takes up what the gateway says of voice channels.
func (s *Session) noteRoom(ev any) {
	var guild discord.GuildID
	set := func(id discord.ChannelID, change func(*room)) {
		if s.calls.rooms == nil {
			s.calls.rooms = map[discord.ChannelID]room{}
		}
		r := s.calls.rooms[id]
		change(&r)
		s.calls.rooms[id] = r
	}
	s.mu.Lock()
	switch ev := ev.(type) {
	case *voiceStartEvent:
		guild = ev.GuildID
		set(ev.ID, func(r *room) { r.since = started(ev.Start) })
	case *voiceStatusEvent:
		guild = ev.GuildID
		set(ev.ID, func(r *room) { r.status = ev.Status })
	case *channelInfoEvent:
		guild = ev.GuildID
		for _, c := range ev.Channels {
			set(c.ID, func(r *room) { *r = room{c.Status, started(c.Start)} })
		}
	default:
		s.mu.Unlock()
		return
	}
	s.mu.Unlock()
	s.emit(backend.VoiceChanged{GuildID: idOf(guild)})
}

// wantRooms asks for what is known of a guild's voice channels, once: the
// changes come by themselves after that.
func (s *Session) wantRooms(guild discord.GuildID) {
	s.mu.Lock()
	if s.calls.roomsOf[guild] || s.sessionID == "" {
		s.mu.Unlock()
		return
	}
	if s.calls.roomsOf == nil {
		s.calls.roomsOf = map[discord.GuildID]bool{}
	}
	s.calls.roomsOf[guild] = true
	s.mu.Unlock()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := s.state.SendGateway(ctx, &channelInfoCommand{GuildID: guild, Fields: []string{"status", "voice_start_time"}}); err != nil {
			slog.Debug("asking for the voice channels", "err", err)
			s.mu.Lock()
			delete(s.calls.roomsOf, guild)
			s.mu.Unlock()
		}
	}()
}

func (s *Session) Room(channel backend.ID) backend.VoiceRoom {
	ch, err := s.state.Cabinet.Channel(discord.ChannelID(channel))
	if err != nil || !ch.GuildID.IsValid() {
		return backend.VoiceRoom{}
	}
	s.wantRooms(ch.GuildID)
	var may backend.Permissions
	if p, known := s.rights(ch.GuildID).in(*ch); known {
		if may = backend.Permissions(p); may.Has(backend.MayAdminister) {
			may = backend.MayAll // the library's all lacks the newer ones
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.calls.rooms[ch.ID]
	return backend.VoiceRoom{Status: r.status, Since: r.since, May: may}
}

func (s *Session) SetRoomStatus(ctx context.Context, channel backend.ID, status string) error {
	return s.ask(ctx, nil, "PUT", api.EndpointChannels+channel.String()+"/voice-status", map[string]any{"status": status})
}

func (s *Session) SetServerMuted(ctx context.Context, guild, user backend.ID, muted bool) error {
	return s.ask(ctx, nil, "PATCH", memberPath(guild, user), map[string]any{"mute": muted})
}

func (s *Session) SetServerDeafened(ctx context.Context, guild, user backend.ID, deafened bool) error {
	return s.ask(ctx, nil, "PATCH", memberPath(guild, user), map[string]any{"deaf": deafened})
}

func (s *Session) MoveTalker(ctx context.Context, guild, user, channel backend.ID) error {
	var to any
	if channel.Valid() {
		to = channel.String()
	}
	return s.ask(ctx, nil, "PATCH", memberPath(guild, user), map[string]any{"channel_id": to})
}

func (s *Session) SetTalkerSound(user backend.ID, screen bool, how backend.TalkerSound) {
	key := uint64(user)
	if screen {
		key |= streamSound
	}
	heard := sound.Heard{Volume: how.Volume, Muted: how.Muted}
	s.mu.Lock()
	if s.calls.heard == nil {
		s.calls.heard = map[uint64]sound.Heard{}
	}
	s.calls.heard[key] = heard
	out := s.calls.sound
	s.mu.Unlock()
	if out != nil {
		out.SetHeard(key, heard)
	}
}

// setViewers notes who watches the stream of a key.
func (s *Session) setViewers(key string, viewers []discord.UserID) {
	s.mu.Lock()
	st := s.calls.streams[key]
	if st != nil {
		st.viewers = viewers
	}
	s.mu.Unlock()
	if st != nil {
		s.emit(backend.CallChanged{})
	}
}

func (s *Session) ScreenInfo(user backend.ID) backend.ScreenInfo {
	var out backend.ScreenInfo
	var viewers []discord.UserID
	s.mu.Lock()
	now := s.calls.now
	if st := s.calls.streams[streamKey(now.Guild, now.Channel, discord.UserID(user))]; st != nil {
		out.Width, out.Height, out.Rate, viewers = st.width, st.height, st.rate, st.viewers
	}
	guild := discord.GuildID(0)
	if now.Guild != backend.Home {
		guild = discord.GuildID(now.Guild)
	}
	states := make([]discord.VoiceState, len(viewers))
	for i, id := range viewers {
		states[i] = s.calls.states[guild][id]
		states[i].UserID, states[i].ChannelID = id, discord.ChannelID(now.Channel)
	}
	s.mu.Unlock()
	for _, vs := range states {
		out.Viewers = append(out.Viewers, s.talker(guild, vs, false).User)
	}
	return out
}

// streamOf is the key of the screen an account shares, or "".
func (s *Session) streamOf(user discord.UserID) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	for guild, states := range s.calls.states {
		if vs, ok := states[user]; ok && vs.SelfStream && vs.ChannelID.IsValid() {
			in := backend.Home
			if guild.IsValid() {
				in = backend.ID(guild)
			}
			return streamKey(in, backend.ID(vs.ChannelID), user)
		}
	}
	return ""
}

func (s *Session) ScreenPreview(ctx context.Context, user backend.ID) (string, error) {
	key := s.streamOf(discord.UserID(user))
	if key == "" {
		return "", nil
	}
	var ans struct {
		URL string `json:"url"`
	}
	err := s.ask(ctx, &ans, "GET", api.Endpoint+"streams/"+url.PathEscape(key)+"/preview", nil)
	return ans.URL, err
}

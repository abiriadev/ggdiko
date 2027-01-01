package live

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/diamondburned/arikawa/v3/api"
	"github.com/diamondburned/arikawa/v3/discord"
	"github.com/diamondburned/arikawa/v3/gateway"
	"github.com/diamondburned/arikawa/v3/utils/httputil"
	"github.com/diamondburned/arikawa/v3/utils/ws"
	"github.com/ggstaxx/ggau"
	"github.com/gorilla/websocket"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/sound"
	"github.com/abiriadev/ggdiko/internal/voice"
)

// The events of a call in a direct message, which arikawa does not know.
type (
	callCreateEvent struct {
		ChannelID   discord.ChannelID    `json:"channel_id"`
		Ringing     []discord.UserID     `json:"ringing"`
		VoiceStates []discord.VoiceState `json:"voice_states"`
	}
	callUpdateEvent struct {
		ChannelID discord.ChannelID `json:"channel_id"`
		Ringing   []discord.UserID  `json:"ringing"`
	}
	callDeleteEvent struct {
		ChannelID discord.ChannelID `json:"channel_id"`
	}
	// voiceServerEvent is arikawa's VoiceServerUpdateEvent with the
	// channel, which a call outside a guild is named by.
	voiceServerEvent struct {
		Token     string            `json:"token"`
		GuildID   discord.GuildID   `json:"guild_id"`
		ChannelID discord.ChannelID `json:"channel_id"`
		Endpoint  string            `json:"endpoint"`
	}
)

func (*callCreateEvent) Op() ws.OpCode           { return 0 }
func (*callCreateEvent) EventType() ws.EventType { return "CALL_CREATE" }
func (*callUpdateEvent) Op() ws.OpCode           { return 0 }
func (*callUpdateEvent) EventType() ws.EventType { return "CALL_UPDATE" }
func (*callDeleteEvent) Op() ws.OpCode           { return 0 }
func (*callDeleteEvent) EventType() ws.EventType { return "CALL_DELETE" }

// voiceStateCommand tells Discord which voice channel the account is in,
// or with no channel that it is in none. It is arikawa's
// UpdateVoiceStateCommand with what the web client adds.
type voiceStateCommand struct {
	GuildID   discord.GuildID   `json:"guild_id"`
	ChannelID discord.ChannelID `json:"channel_id"`
	SelfMute  bool              `json:"self_mute"`
	SelfDeaf  bool              `json:"self_deaf"`
	SelfVideo bool              `json:"self_video"`
	Flags     int               `json:"flags"`
}

func (*voiceStateCommand) Op() ws.OpCode           { return 4 }
func (*voiceStateCommand) EventType() ws.EventType { return "" }

func init() {
	gateway.OpUnmarshalers.Add(
		func() ws.Event { return new(callCreateEvent) },
		func() ws.Event { return new(callUpdateEvent) },
		func() ws.Event { return new(callDeleteEvent) },
	)
}

// callSound is the microphone and speaker of a call: a *sound.Call.
type callSound interface {
	Hear(user uint64, sequence uint16, timestamp uint32, opus []byte, arrived time.Time)
	Forget(user uint64)
	SetHeard(user uint64, how sound.Heard)
	SetMuted(bool)
	SetDeafened(bool)
	SetVolume(float64)
	SetMicVolume(float64)
	SetKeepNoise(bool)
	Close() error
}

// voiceConn is the connection to a voice server: a *voice.Conn.
type voiceConn interface {
	Send(timestamp uint32, opus []byte) error
	Rest() error
	Encrypted() bool
	Pings() []voice.Ping
	Code() string
	Done() <-chan struct{}
	Err() error
	Close() error
}

// engine is the one sound engine of the program, made when first called.
var engine = sync.OnceValue(func() *ggau.Engine { return ggau.New(ggau.Config{}) })

// openSound opens the sound of a call, connectVoice reaches its voice
// server, and dialVoice opens the websocket of one as the browser would.
// Tests replace them.
var (
	connectVoice = func(ctx context.Context, cfg voice.Config) (voiceConn, error) {
		conn, err := voice.Connect(ctx, cfg)
		if err != nil {
			return nil, err // not a nil *voice.Conn in an interface
		}
		return conn, nil
	}
	openSound = func(ctx context.Context, cfg sound.Config) (callSound, error) {
		cfg.Engine = engine()
		return sound.Open(ctx, cfg)
	}
	dialVoice = func(ctx context.Context, url string) (*websocket.Conn, error) {
		dialer := newDialer()
		conn, _, err := dialer.DialContext(ctx, url, http.Header{
			"User-Agent": {browserUserAgent()}, "Origin": {"https://discord.com"},
		})
		return conn, err
	}
	voiceServerWait = 15 * time.Second
)

// calls is what a session knows of voice channels and calls. The
// session's mutex guards it.
type calls struct {
	// states are who is in which voice channel, by guild; those of the
	// calls in direct messages are under no guild.
	states map[discord.GuildID]map[discord.UserID]discord.VoiceState
	// rings are who each call in a direct message asks for.
	rings    map[discord.ChannelID][]discord.UserID
	speaking map[discord.UserID]bool

	now             backend.Call
	muted, deafened bool
	// choice is how calls sound.
	choice backend.SoundChoice
	// epoch grows with every call joined or left: work begun for an
	// earlier one is dropped.
	epoch  int
	server chan *voiceServerEvent // where a joining call waits for its server
	conn   voiceConn
	sound  callSound
	// streams are the shared screens the account has to do with, by key:
	// its own, and those it watches.
	streams map[string]*stream
	// rooms is what is known of the voice channels, asked for once for
	// each guild; roomsOf are those guilds.
	rooms   map[discord.ChannelID]room
	roomsOf map[discord.GuildID]bool
	// heard is how the accounts are heard that were set apart, by the
	// numbers a callSound knows them by.
	heard map[uint64]sound.Heard
}

// noteCall takes up what the gateway says of voice channels and calls.
func (s *Session) noteCall(ev any) {
	switch ev := ev.(type) {
	case *gateway.ReadyEvent:
		s.mu.Lock()
		s.calls.states, s.calls.rings = nil, nil
		s.calls.rooms, s.calls.roomsOf = nil, nil
		s.mu.Unlock()
		// Ready has the guilds whole, as the session asks for it; with
		// another set of capabilities they would come after it.
		for _, g := range ev.Guilds {
			s.setVoiceStates(g.ID, 0, g.VoiceStates)
		}
	case *gateway.ReadySupplementalEvent:
		for _, g := range ev.Guilds {
			s.setVoiceStates(g.ID, 0, g.VoiceStates)
		}
	case *gateway.GuildCreateEvent:
		s.setVoiceStates(ev.ID, 0, ev.VoiceStates)
	case *gateway.VoiceStateUpdateEvent:
		// Discord writes null for the guild of a call outside any, which
		// arikawa reads as a guild of its own.
		guild := ev.GuildID
		if !guild.IsValid() {
			guild = 0
		}
		s.mu.Lock()
		in := s.calls.states[guild]
		if in == nil {
			if s.calls.states == nil {
				s.calls.states = map[discord.GuildID]map[discord.UserID]discord.VoiceState{}
			}
			in = map[discord.UserID]discord.VoiceState{}
			s.calls.states[guild] = in
		}
		if ev.ChannelID.IsValid() {
			in[ev.UserID] = ev.VoiceState
		} else {
			delete(in, ev.UserID)
			delete(s.calls.speaking, ev.UserID)
		}
		// The account's own, of this session: it was moved, or taken out.
		mine := backend.ID(ev.UserID) == s.me.ID && ev.SessionID == s.sessionID && s.calls.now.State == backend.CallOn
		epoch := s.calls.epoch
		moved := mine && ev.ChannelID.IsValid() && backend.ID(ev.ChannelID) != s.calls.now.Channel
		if moved {
			s.calls.now.Channel = backend.ID(ev.ChannelID)
		}
		s.mu.Unlock()
		if mine && !ev.ChannelID.IsValid() {
			s.dropCall(epoch, nil, false)
		}
		if moved {
			s.emit(backend.CallChanged{})
		}
		s.emit(backend.VoiceChanged{GuildID: backend.ID(guild)})
	case *gateway.VoiceServerUpdateEvent:
		s.voiceServer(&voiceServerEvent{Token: ev.Token, GuildID: ev.GuildID, Endpoint: ev.Endpoint})
	case *callCreateEvent:
		s.setVoiceStates(0, ev.ChannelID, ev.VoiceStates)
		s.setRing(ev.ChannelID, ev.Ringing)
	case *callUpdateEvent:
		s.setRing(ev.ChannelID, ev.Ringing)
	case *callDeleteEvent:
		s.setVoiceStates(0, ev.ChannelID, nil)
		s.setRing(ev.ChannelID, nil)
	}
}

// setVoiceStates replaces who is in the voice channels of a guild, or
// with a channel who is in that one alone.
func (s *Session) setVoiceStates(guild discord.GuildID, channel discord.ChannelID, states []discord.VoiceState) {
	s.mu.Lock()
	if s.calls.states == nil {
		s.calls.states = map[discord.GuildID]map[discord.UserID]discord.VoiceState{}
	}
	in := s.calls.states[guild]
	if in == nil || !channel.IsValid() {
		in = map[discord.UserID]discord.VoiceState{}
		s.calls.states[guild] = in
	}
	for user, vs := range in {
		if vs.ChannelID == channel {
			delete(in, user)
		}
	}
	for _, vs := range states {
		if vs.ChannelID.IsValid() {
			in[vs.UserID] = vs
		}
	}
	s.mu.Unlock()
	s.emit(backend.VoiceChanged{GuildID: idOf(guild)})
}

func (s *Session) setRing(channel discord.ChannelID, ringing []discord.UserID) {
	s.mu.Lock()
	if s.calls.rings == nil {
		s.calls.rings = map[discord.ChannelID][]discord.UserID{}
	}
	if len(ringing) == 0 {
		delete(s.calls.rings, channel)
	} else {
		s.calls.rings[channel] = ringing
	}
	s.mu.Unlock()
	s.emit(backend.CallChanged{})
}

// talker is how an account in a voice channel shows.
func (s *Session) talker(guild discord.GuildID, vs discord.VoiceState, speaking bool) backend.Talker {
	out := backend.Talker{
		User:  backend.User{ID: backend.ID(vs.UserID), Name: "Someone"},
		Muted: vs.Mute || vs.SelfMute, Deafened: vs.Deaf || vs.SelfDeaf, Speaking: speaking,
		ServerMuted: vs.Mute, ServerDeafened: vs.Deaf,
		Sharing: vs.SelfStream,
	}
	if p, err := s.state.PresenceStore.Presence(guild, vs.UserID); err == nil && p != nil {
		out.Doing = doingOf(p.Activities)
	}
	switch {
	case backend.ID(vs.UserID) == s.me.ID && !guild.IsValid():
		out.User = s.me
	case vs.Member != nil && vs.Member.User.ID.IsValid():
		out.User = s.member(*vs.Member, guild)
		out.Below = s.aboveMember(guild, vs.UserID, vs.Member.RoleIDs)
	case guild.IsValid():
		if m, err := s.state.Cabinet.Member(guild, vs.UserID); err == nil {
			out.User = s.member(*m, guild)
			out.Below = s.aboveMember(guild, vs.UserID, m.RoleIDs)
		}
	default:
		if ch, err := s.state.Cabinet.Channel(vs.ChannelID); err == nil {
			for _, u := range ch.DMRecipients {
				if u.ID == vs.UserID {
					out.User = s.user(u, 0)
				}
			}
		}
	}
	return out
}

func (s *Session) Talkers(channel backend.ID) []backend.Talker {
	guild := discord.GuildID(idOf(s.guildOf(channel)))
	s.mu.Lock()
	var in []discord.VoiceState
	for _, vs := range s.calls.states[guild] {
		if backend.ID(vs.ChannelID) == channel {
			in = append(in, vs)
		}
	}
	speaking := map[discord.UserID]bool{}
	if s.calls.now.Channel == channel {
		for user, on := range s.calls.speaking {
			speaking[user] = on
		}
	}
	s.mu.Unlock()
	out := make([]backend.Talker, 0, len(in))
	for _, vs := range in {
		out = append(out, s.talker(guild, vs, speaking[vs.UserID]))
	}
	slices.SortFunc(out, func(a, b backend.Talker) int {
		if a.User.Name != b.User.Name {
			if a.User.Name < b.User.Name {
				return -1
			}
			return 1
		}
		return int(a.User.ID>>32) - int(b.User.ID>>32)
	})
	return out
}

func (s *Session) SeatOf(user backend.ID) (backend.Seat, bool) {
	at := map[discord.GuildID]discord.VoiceState{}
	s.mu.Lock()
	for guild, states := range s.calls.states {
		if vs, ok := states[discord.UserID(user)]; ok && guild.IsValid() && vs.ChannelID.IsValid() {
			at[guild] = vs
		}
	}
	s.mu.Unlock()
	var out backend.Seat
	for guild, vs := range at {
		c, err := s.state.Cabinet.Channel(vs.ChannelID)
		if err != nil || out.Sharing && !vs.SelfStream {
			continue
		}
		may := s.rights(guild)
		if !may.has(*c, discord.PermissionViewChannel) {
			continue
		}
		out = backend.Seat{
			Guild: backend.ID(guild), Channel: backend.ID(c.ID), Name: c.Name, Stage: c.Type == discord.GuildStageVoice,
			Sharing: vs.SelfStream, Connects: may.has(*c, discord.PermissionConnect),
		}
	}
	return out, out.Channel.Valid()
}

func (s *Session) Voiced(guild backend.ID) backend.Voiced {
	id := discord.GuildID(idOf(guild))
	if guild == backend.Home {
		return backend.VoicedNot
	}
	at := map[discord.ChannelID]backend.Voiced{}
	s.mu.Lock()
	for user, vs := range s.calls.states[id] {
		what := backend.VoicedTalk
		if vs.SelfStream {
			what = backend.VoicedScreen
		}
		if what > at[vs.ChannelID] && !s.unheard(user) {
			at[vs.ChannelID] = what
		}
	}
	s.mu.Unlock()
	if len(at) == 0 {
		return backend.VoicedNot
	}
	var idle discord.ChannelID
	if g, err := s.state.Cabinet.Guild(id); err == nil {
		idle = g.AFKChannelID
	}
	may, out := s.rights(id), backend.VoicedNot
	for channel, what := range at {
		c, err := s.state.Cabinet.Channel(channel)
		if what <= out || channel == idle || err != nil || c.Type != discord.GuildVoice ||
			s.state.MutedState.Channel(channel) || !may.has(*c, discord.PermissionViewChannel) {
			continue
		}
		out = what
	}
	return out
}

func (s *Session) Call() backend.Call {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.calls.now
	out.Muted, out.Deafened = s.calls.muted || s.calls.deafened, s.calls.deafened
	out.Encrypted = s.calls.conn != nil && s.calls.conn.Encrypted()
	for _, st := range s.calls.streams {
		switch {
		case st.conn == nil:
		case backend.ID(st.user) == s.me.ID:
			out.Sharing = st.share != nil
		default:
			out.Watching = append(out.Watching, backend.ID(st.user))
		}
	}
	slices.Sort(out.Watching)
	return out
}

func (s *Session) CallLine() (out backend.CallLine) {
	s.mu.Lock()
	conn := s.calls.conn
	s.mu.Unlock()
	if conn == nil {
		return out
	}
	for _, p := range conn.Pings() {
		out.Pings = append(out.Pings, backend.Ping(p))
	}
	out.Code = conn.Code()
	return out
}

func (s *Session) Rings() []backend.Ring {
	me := discord.UserID(s.me.ID)
	s.mu.Lock()
	var channels []discord.ChannelID
	for channel, ringing := range s.calls.rings {
		if slices.Contains(ringing, me) && s.calls.states[0][me].ChannelID != channel {
			channels = append(channels, channel)
		}
	}
	s.mu.Unlock()
	slices.Sort(channels)
	out := make([]backend.Ring, 0, len(channels))
	for _, channel := range channels {
		ring := backend.Ring{Channel: backend.ID(channel)}
		for _, t := range s.Talkers(ring.Channel) {
			ring.From = append(ring.From, t.User)
		}
		out = append(out, ring)
	}
	return out
}

// voiceServer hears where the sound of a call is to go.
func (s *Session) voiceServer(ev *voiceServerEvent) {
	if ev.Endpoint == "" {
		return // the server is gone, and another will be named
	}
	s.mu.Lock()
	server := s.calls.server
	s.mu.Unlock()
	if server != nil {
		select {
		case server <- ev:
		default:
		}
	}
}

func (s *Session) JoinCall(ctx context.Context, channel backend.ID) error {
	ch, err := s.state.Cabinet.Channel(discord.ChannelID(channel))
	if err != nil {
		return err
	}
	// Discord moves the account from the call it is in; only this end of
	// it is taken down.
	s.mu.Lock()
	epoch := s.calls.epoch
	s.mu.Unlock()
	s.dropCall(epoch, nil, true)

	me := discord.UserID(s.me.ID)
	server := make(chan *voiceServerEvent, 1)
	s.mu.Lock()
	s.calls.epoch++
	epoch = s.calls.epoch
	s.calls.server = server
	s.calls.now = backend.Call{State: backend.CallJoining, Guild: idOf(ch.GuildID), Channel: channel}
	alone := true
	for user, vs := range s.calls.states[discord.GuildID(idOf(ch.GuildID))] {
		if vs.ChannelID == ch.ID && user != me {
			alone = false
		}
	}
	session := s.sessionID
	s.mu.Unlock()
	s.emit(backend.CallChanged{})
	fail := func(err error) error {
		s.dropCall(epoch, err, false)
		return err
	}

	if err := s.sendVoiceState(ctx); err != nil {
		return fail(err)
	}
	wait := time.NewTimer(voiceServerWait)
	defer wait.Stop()
	var at *voiceServerEvent
	select {
	case at = <-server:
	case <-ctx.Done():
		return fail(ctx.Err())
	case <-wait.C:
		return fail(errors.New("no voice server was named: the channel may be full"))
	}

	serverID := uint64(ch.GuildID)
	if !ch.GuildID.IsValid() {
		serverID = uint64(ch.ID)
	}
	conn, err := connectVoice(ctx, voice.Config{
		Endpoint: at.Endpoint, Token: at.Token, SessionID: session,
		UserID: uint64(me), ServerID: serverID, ChannelID: uint64(ch.ID),
		Dial: dialVoice,
		Audio: func(user uint64, f voice.Frame, arrived time.Time) {
			s.mu.Lock()
			out := s.calls.sound
			s.mu.Unlock()
			if out != nil {
				out.Hear(user, f.Sequence, f.Timestamp, f.Payload, arrived)
			}
		},
		Left: func(user uint64) {
			s.mu.Lock()
			out := s.calls.sound
			s.mu.Unlock()
			if out != nil {
				out.Forget(user)
			}
		},
		Log: slog.New(warnings{slog.Default().Handler()}).With("part", "voice"),
	})
	if err != nil {
		return fail(err)
	}
	s.mu.Lock()
	if s.calls.epoch != epoch {
		s.mu.Unlock()
		conn.Close()
		return errors.New("the call was left")
	}
	s.calls.conn = conn
	s.calls.now.State = backend.CallOn
	muted, deafened := s.calls.muted || s.calls.deafened, s.calls.deafened
	s.mu.Unlock()
	s.emit(backend.CallChanged{})
	go s.watchCall(epoch, conn)

	// The sound is opened last: the devices can take seconds, and a call
	// without them still shows who is there.
	s.mu.Lock()
	chosen := s.calls.choice
	s.mu.Unlock()
	out, err := openSound(ctx, sound.Config{
		Mic: chosen.Mic, Speaker: chosen.Speaker, Volume: chosen.Volume, MicVolume: chosen.MicVolume, KeepEcho: chosen.KeepEcho, KeepNoise: chosen.KeepNoise,
		Me:       uint64(me),
		Send:     func(timestamp uint32, opus []byte) { conn.Send(timestamp, opus) },
		Rest:     func() { conn.Rest() },
		Speaking: func(user uint64, on bool) { s.spoke(epoch, discord.UserID(user), on) },
	})
	s.mu.Lock()
	switch {
	case s.calls.epoch != epoch:
		s.mu.Unlock()
		if out != nil {
			out.Close()
		}
		return errors.New("the call was left")
	case errors.Is(err, ggau.ErrNoDevice):
		s.calls.now.Problem = "No sound: no microphone or speaker was found."
	case err != nil:
		slog.Warn("the sound of the call", "err", err)
		s.calls.now.Problem = "No sound: " + err.Error()
	default:
		out.SetMuted(muted)
		out.SetDeafened(deafened)
		s.calls.sound = out
		for user, how := range s.calls.heard {
			out.SetHeard(user, how)
		}
	}
	s.mu.Unlock()
	s.emit(backend.CallChanged{})

	if !ch.GuildID.IsValid() && alone {
		// A call just made is silent for the others until it rings.
		if err := s.state.Client.WithContext(ctx).FastRequest("POST", api.EndpointChannels+ch.ID.String()+"/call/ring",
			httputil.WithJSONBody(map[string]any{"recipients": nil})); err != nil {
			slog.Warn("ringing", "err", err)
			s.mu.Lock()
			if s.calls.epoch == epoch {
				// Discord lets an account ring its friends, and those it
				// shares a group with.
				s.calls.now.Problem = "The call does not ring for the others: " + err.Error()
			}
			s.mu.Unlock()
			s.emit(backend.CallChanged{})
		}
	}
	return nil
}

// sendVoiceState tells Discord of the call the account is in now, and
// whether it is muted there.
func (s *Session) sendVoiceState(ctx context.Context) error {
	s.mu.Lock()
	now := s.calls.now
	cmd := &voiceStateCommand{
		ChannelID: discord.ChannelID(now.Channel),
		SelfMute:  s.calls.muted || s.calls.deafened, SelfDeaf: s.calls.deafened, Flags: 2,
	}
	if now.Guild != backend.Home {
		cmd.GuildID = discord.GuildID(now.Guild)
	}
	s.mu.Unlock()
	return s.state.SendGateway(ctx, cmd)
}

// watchCall ends the call when its connection ends by itself, and says
// when the encryption from end to end has come about.
func (s *Session) watchCall(epoch int, conn voiceConn) {
	tick := time.NewTicker(500 * time.Millisecond)
	defer tick.Stop()
	encrypted := false
	for {
		select {
		case <-conn.Done():
			var closed *voice.CloseError
			s.dropCall(epoch, conn.Err(), errors.As(conn.Err(), &closed) && closed.Moved())
			return
		case <-tick.C:
			if now := conn.Encrypted(); now != encrypted {
				encrypted = now
				s.emit(backend.CallChanged{})
			}
		}
	}
}

// spoke notes that an account began or ended to speak.
func (s *Session) spoke(epoch int, user discord.UserID, on bool) {
	s.mu.Lock()
	if s.calls.epoch != epoch {
		s.mu.Unlock()
		return
	}
	if s.calls.speaking == nil {
		s.calls.speaking = map[discord.UserID]bool{}
	}
	s.calls.speaking[user] = on
	guild := s.calls.now.Guild
	s.mu.Unlock()
	s.emit(backend.VoiceChanged{GuildID: guild})
}

// dropCall takes down the call of an epoch, if it is still the one: its
// connection and its sound. Discord is told, unless it is quiet: then
// Discord knows, or is about to hear of another call.
func (s *Session) dropCall(epoch int, err error, quiet bool) {
	s.mu.Lock()
	if s.calls.epoch != epoch || s.calls.now.State == backend.CallNone {
		s.mu.Unlock()
		return
	}
	s.calls.epoch++
	conn, out, guild := s.calls.conn, s.calls.sound, s.calls.now.Guild
	streams := s.calls.streams
	s.calls.conn, s.calls.sound, s.calls.server, s.calls.speaking, s.calls.streams = nil, nil, nil, nil, nil
	s.calls.now = backend.Call{}
	s.mu.Unlock()
	// The screens go with the call: Discord ends them as it hears that
	// the call was left.
	for _, st := range streams {
		s.closeStream(st, out)
	}
	if out != nil {
		out.Close()
	}
	if conn != nil {
		conn.Close()
	}
	if !quiet {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		if err := s.sendVoiceState(ctx); err != nil {
			slog.Warn("leaving the call", "err", err)
		}
		cancel()
	}
	s.emit(backend.CallChanged{Err: err})
	s.emit(backend.VoiceChanged{GuildID: guild})
}

func (s *Session) LeaveCall(context.Context) error {
	s.mu.Lock()
	epoch := s.calls.epoch
	s.mu.Unlock()
	s.dropCall(epoch, nil, false)
	return nil
}

func (s *Session) DeclineCall(ctx context.Context, channel backend.ID) error {
	return s.state.Client.WithContext(ctx).FastRequest("POST", api.EndpointChannels+channel.String()+"/call/stop-ringing",
		httputil.WithJSONBody(struct{}{}))
}

func (s *Session) SetCallMuted(ctx context.Context, muted bool) error {
	s.mu.Lock()
	s.calls.muted = muted
	if !muted {
		s.calls.deafened = false // one who speaks also hears
	}
	s.mu.Unlock()
	return s.callSet(ctx)
}

func (s *Session) SetCallDeafened(ctx context.Context, deafened bool) error {
	s.mu.Lock()
	s.calls.deafened = deafened
	s.mu.Unlock()
	return s.callSet(ctx)
}

func (s *Session) SoundDevices(ctx context.Context) (mics, speakers []backend.SoundDevice, err error) {
	list := func(kind ggau.DeviceKind) ([]backend.SoundDevice, error) {
		l, err := engine().Devices(ctx, kind)
		if err != nil {
			return nil, err
		}
		out := make([]backend.SoundDevice, len(l.Devices))
		for i, d := range l.Devices {
			out[i] = backend.SoundDevice{ID: d.ID, Name: d.Name, Default: d.Default}
		}
		return out, nil
	}
	if mics, err = list(ggau.Input); err != nil {
		return nil, nil, err
	}
	speakers, err = list(ggau.Output)
	return mics, speakers, err
}

func (s *Session) SetSound(choice backend.SoundChoice) {
	s.mu.Lock()
	s.calls.choice = choice
	out := s.calls.sound
	s.mu.Unlock()
	if out == nil {
		return
	}
	out.SetMicVolume(choice.MicVolume)
	out.SetKeepNoise(choice.KeepNoise)
	if choice.Volume > 0 {
		out.SetVolume(choice.Volume)
	}
}

// callSet has the call follow whether the account is muted or deafened.
func (s *Session) callSet(ctx context.Context) error {
	s.mu.Lock()
	out, in := s.calls.sound, s.calls.now.State != backend.CallNone
	muted, deafened := s.calls.muted || s.calls.deafened, s.calls.deafened
	s.mu.Unlock()
	if out != nil {
		out.SetMuted(muted)
		out.SetDeafened(deafened)
	}
	s.emit(backend.CallChanged{})
	if !in {
		return nil
	}
	return s.sendVoiceState(ctx)
}

// warnings passes on the warnings and errors of a log, and drops the
// rest: the DAVE session tells of every step it takes.
type warnings struct{ slog.Handler }

func (w warnings) Enabled(ctx context.Context, level slog.Level) bool {
	return level >= slog.LevelWarn && w.Handler.Enabled(ctx, level)
}

func (w warnings) WithAttrs(attrs []slog.Attr) slog.Handler {
	return warnings{w.Handler.WithAttrs(attrs)}
}
func (w warnings) WithGroup(name string) slog.Handler { return warnings{w.Handler.WithGroup(name)} }

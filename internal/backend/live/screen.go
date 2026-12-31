package live

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"time"

	"github.com/diamondburned/arikawa/v3/discord"
	"github.com/diamondburned/arikawa/v3/gateway"
	"github.com/diamondburned/arikawa/v3/utils/ws"
	"github.com/ggstaxx/ggvd"
	"github.com/ggstaxx/ggvd/videoview"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/screen"
	"github.com/abiriadev/ggdiko/internal/sound"
	"github.com/abiriadev/ggdiko/internal/voice"
)

// A screen that is shared is a stream of its own beside the call: Discord
// names a voice server for it, and whoever shares or watches connects to
// that as to a call. Arikawa knows none of it.
type (
	streamCreateEvent struct {
		Key      string            `json:"stream_key"`
		ServerID discord.Snowflake `json:"rtc_server_id"`
		Paused   bool              `json:"paused"`
		Viewers  []discord.UserID  `json:"viewer_ids"`
	}
	streamServerEvent struct {
		Key      string `json:"stream_key"`
		Token    string `json:"token"`
		Endpoint string `json:"endpoint"`
	}
	streamUpdateEvent struct {
		Key     string           `json:"stream_key"`
		Viewers []discord.UserID `json:"viewer_ids"`
	}
	streamDeleteEvent struct {
		Key    string `json:"stream_key"`
		Reason string `json:"reason"`
	}

	// streamCreateCommand begins to share in the call of a channel.
	streamCreateCommand struct {
		Type      string            `json:"type"`
		GuildID   *discord.GuildID  `json:"guild_id"`
		ChannelID discord.ChannelID `json:"channel_id"`
		Region    *string           `json:"preferred_region"`
	}
	// streamKeyCommand is what the other commands of a stream say: which.
	streamKeyCommand struct {
		op  ws.OpCode
		Key string `json:"stream_key"`
	}
	streamPauseCommand struct {
		Key    string `json:"stream_key"`
		Paused bool   `json:"paused"`
	}
)

const (
	opStreamCreate = 18
	opStreamDelete = 19
	opStreamWatch  = 20
	opStreamPause  = 22
)

func (*streamCreateEvent) Op() ws.OpCode           { return 0 }
func (*streamCreateEvent) EventType() ws.EventType { return "STREAM_CREATE" }
func (*streamServerEvent) Op() ws.OpCode           { return 0 }
func (*streamServerEvent) EventType() ws.EventType { return "STREAM_SERVER_UPDATE" }
func (*streamUpdateEvent) Op() ws.OpCode           { return 0 }
func (*streamUpdateEvent) EventType() ws.EventType { return "STREAM_UPDATE" }
func (*streamDeleteEvent) Op() ws.OpCode           { return 0 }
func (*streamDeleteEvent) EventType() ws.EventType { return "STREAM_DELETE" }

func (*streamCreateCommand) Op() ws.OpCode           { return opStreamCreate }
func (*streamCreateCommand) EventType() ws.EventType { return "" }
func (c *streamKeyCommand) Op() ws.OpCode            { return c.op }
func (*streamKeyCommand) EventType() ws.EventType    { return "" }
func (*streamPauseCommand) Op() ws.OpCode            { return opStreamPause }
func (*streamPauseCommand) EventType() ws.EventType  { return "" }

func init() {
	gateway.OpUnmarshalers.Add(
		func() ws.Event { return new(streamCreateEvent) },
		func() ws.Event { return new(streamServerEvent) },
		func() ws.Event { return new(streamUpdateEvent) },
		func() ws.Event { return new(streamDeleteEvent) },
	)
}

// streamConn is the connection to the voice server of a stream: a
// *voice.Conn.
type streamConn interface {
	voiceConn
	SetVideo(on bool, width, height, frameRate int) error
	SendPicture(timestamp uint32, picture []byte) (bool, error)
	AskKey(user uint64)
}

// screenViewer decodes and shows a screen that is watched: a
// *screen.Viewer.
type screenViewer interface {
	Show(data []byte, key bool)
	Close()
}

// What a stream is made of. Tests replace them.
var (
	connectStream = func(ctx context.Context, cfg voice.Config) (streamConn, error) {
		conn, err := voice.Connect(ctx, cfg)
		if err != nil {
			return nil, err
		}
		return conn, nil
	}
	pickScreen = screen.Pick
	// openLoopback records what the computer plays.
	openLoopback = func(ctx context.Context, send func(uint32, []byte)) (io.Closer, error) {
		return sound.Loopback(ctx, engine(), send)
	}
	newViewer = func(ask func()) (screenViewer, *videoview.Video, error) {
		v, err := screen.NewViewer(ask)
		if err != nil {
			return nil, nil, err
		}
		return v, v.Video, nil
	}
)

// stream is a shared screen the account has to do with: its own, or one
// it watches.
type stream struct {
	key  string
	user discord.UserID
	// Where one that is being set up waits for what Discord says of it.
	created chan *streamCreateEvent
	server  chan *streamServerEvent
	ended   chan string // why Discord ended it

	conn   streamConn
	video  *videoview.Video
	viewer screenViewer  // of one that is watched
	share  *screen.Share // of the account's own
	sound  io.Closer     // what the computer plays, sent with the account's own

	viewers             []discord.UserID
	width, height, rate int // as the one who shares says
}

// streamSound tells the sound of a shared screen from the voice of the
// account that shares it, where the sounds of a call are kept by account.
const streamSound = 1 << 63

// streamKey names the screen an account shares in a call.
func streamKey(guild backend.ID, channel backend.ID, user discord.UserID) string {
	if guild == backend.Home {
		return fmt.Sprintf("call:%d:%d", channel, user)
	}
	return fmt.Sprintf("guild:%d:%d:%d", guild, channel, user)
}

// noteStream takes up what the gateway says of shared screens.
func (s *Session) noteStream(ev any) {
	var key string
	var tell func(*stream)
	switch ev := ev.(type) {
	case *streamCreateEvent:
		key, tell = ev.Key, func(st *stream) { offer(st.created, ev) }
		s.setViewers(ev.Key, ev.Viewers)
	case *streamUpdateEvent:
		s.setViewers(ev.Key, ev.Viewers)
		return
	case *streamServerEvent:
		if ev.Endpoint == "" {
			return // another is to be named
		}
		key, tell = ev.Key, func(st *stream) { offer(st.server, ev) }
	case *streamDeleteEvent:
		key, tell = ev.Key, func(st *stream) { offer(st.ended, ev.Reason) }
		defer s.endStream(ev.Key, false)
	default:
		return
	}
	s.mu.Lock()
	st := s.calls.streams[key]
	s.mu.Unlock()
	if st != nil {
		tell(st)
	}
}

func offer[T any](to chan T, v T) {
	select {
	case to <- v:
	default:
	}
}

// whyEnded puts what Discord says of a stream it ended into words.
func whyEnded(reason string) error {
	switch reason {
	case "stream_full":
		return errors.New("too many are watching already")
	case "unauthorized":
		return errors.New("the account may not do that here")
	case "safety_guild_rate_limited":
		return errors.New("too many screens were shared here lately")
	case "user_requested", "stream_ended":
		return errors.New("the screen is no longer shared")
	}
	return fmt.Errorf("it was ended by Discord (%s)", strings.ReplaceAll(reason, "_", " "))
}

// openStream sets up the stream of a key: it has Discord name its voice
// server, with the command, and connects to it.
func (s *Session) openStream(ctx context.Context, st *stream, cmds ...ws.Event) error {
	st.created, st.server, st.ended = make(chan *streamCreateEvent, 1), make(chan *streamServerEvent, 1), make(chan string, 1)
	s.mu.Lock()
	if s.calls.now.State != backend.CallOn {
		s.mu.Unlock()
		return errors.New("the account is in no call")
	}
	if s.calls.streams == nil {
		s.calls.streams = map[string]*stream{}
	}
	if s.calls.streams[st.key] != nil {
		s.mu.Unlock()
		return nil
	}
	s.calls.streams[st.key] = st
	epoch, session, me := s.calls.epoch, s.sessionID, discord.UserID(s.me.ID)
	s.mu.Unlock()
	fail := func(err error) error {
		s.endStream(st.key, true)
		return err
	}
	for _, cmd := range cmds {
		if err := s.state.SendGateway(ctx, cmd); err != nil {
			return fail(err)
		}
	}
	wait := time.NewTimer(voiceServerWait)
	defer wait.Stop()
	var made *streamCreateEvent
	var at *streamServerEvent
	for made == nil || at == nil {
		select {
		case made = <-st.created:
		case at = <-st.server:
		case reason := <-st.ended:
			return fail(whyEnded(reason))
		case <-ctx.Done():
			return fail(ctx.Err())
		case <-wait.C:
			return fail(errors.New("no server was named for the screen"))
		}
	}
	watched := uint64(st.user)
	conn, err := connectStream(ctx, voice.Config{
		Endpoint: at.Endpoint, Token: at.Token, SessionID: session, UserID: uint64(me),
		// The group whose keys encrypt a stream is named one less than
		// the stream's server.
		ServerID: uint64(made.ServerID), ChannelID: uint64(made.ServerID) - 1,
		Dial: dialVoice, Video: true,
		Picture: func(user uint64, p voice.Picture) {
			if st.viewer != nil && user == watched {
				st.viewer.Show(p.Data, p.Key)
			}
		},
		Audio: func(user uint64, f voice.Frame, arrived time.Time) {
			s.mu.Lock()
			out := s.calls.sound
			s.mu.Unlock()
			if out != nil && user == watched {
				out.Hear(user|streamSound, f.Sequence, f.Timestamp, f.Payload, arrived)
			}
		},
		Sized: func(user uint64, width, height, rate int) {
			if user != watched {
				return
			}
			s.mu.Lock()
			st.width, st.height, st.rate = width, height, rate
			s.mu.Unlock()
			s.emit(backend.CallChanged{})
		},
		KeyWanted: func() {
			s.mu.Lock()
			share := st.share
			s.mu.Unlock()
			if share != nil {
				share.KeyFrame()
			}
		},
		Log: slog.New(warnings{slog.Default().Handler()}).With("part", "screen"),
	})
	if err != nil {
		return fail(err)
	}
	s.mu.Lock()
	if s.calls.epoch != epoch || s.calls.streams[st.key] != st {
		s.mu.Unlock()
		conn.Close()
		return errors.New("the call was left")
	}
	st.conn = conn
	s.mu.Unlock()
	go func() {
		<-conn.Done()
		s.endStream(st.key, true)
	}()
	return nil
}

// endStream takes down the stream of a key, if there is one. Discord is
// told, unless it is quiet: then Discord knows.
func (s *Session) endStream(key string, tell bool) {
	s.mu.Lock()
	st := s.calls.streams[key]
	delete(s.calls.streams, key)
	out := s.calls.sound
	s.mu.Unlock()
	if st == nil {
		return
	}
	s.closeStream(st, out)
	if tell {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		s.state.SendGateway(ctx, &streamKeyCommand{op: opStreamDelete, Key: key})
		cancel()
	}
	s.emit(backend.CallChanged{})
}

func (s *Session) closeStream(st *stream, out callSound) {
	if st.share != nil {
		st.share.Close()
	}
	if st.sound != nil {
		st.sound.Close()
	}
	if st.conn != nil {
		st.conn.Close()
	}
	if st.viewer != nil {
		st.viewer.Close()
	}
	if out != nil && st.viewer != nil {
		out.Forget(uint64(st.user) | streamSound)
	}
}

func (s *Session) ShareScreen(ctx context.Context, withSound bool) error {
	s.mu.Lock()
	now, me := s.calls.now, discord.UserID(s.me.ID)
	s.mu.Unlock()
	if now.State != backend.CallOn {
		return errors.New("the account is in no call")
	}
	key := streamKey(now.Guild, now.Channel, me)
	s.mu.Lock()
	sharing := s.calls.streams[key] != nil
	s.mu.Unlock()
	if sharing {
		return nil
	}
	// What to share is asked first: nothing is said to Discord of a
	// screen the user then does not choose.
	source, err := pickScreen(ctx)
	if errors.Is(err, screen.ErrCancelled) {
		return backend.ErrNothingChosen
	}
	if err != nil {
		return err
	}
	st := &stream{key: key, user: me, video: videoview.New()}
	create := &streamCreateCommand{Type: "call", ChannelID: discord.ChannelID(now.Channel)}
	if now.Guild != backend.Home {
		guild := discord.GuildID(now.Guild)
		create.Type, create.GuildID = "guild", &guild
	}
	if err := s.openStream(ctx, st, create, &streamPauseCommand{Key: key}); err != nil {
		source.Close()
		return err
	}
	conn := st.conn
	if conn == nil { // it was being shared already
		source.Close()
		return nil
	}
	var stills stillClock
	share := screen.Start(screen.ShareConfig{
		Source: source,
		Size: func(width, height int) {
			if err := conn.SetVideo(true, width, height, screen.Rate); err != nil {
				slog.Warn("sharing the screen", "err", err)
			}
			s.mu.Lock()
			st.width, st.height, st.rate = width, height, screen.Rate
			s.mu.Unlock()
			s.emit(backend.CallChanged{})
		},
		Send: func(timestamp uint32, data []byte, _ bool) bool {
			sent, err := conn.SendPicture(timestamp, data)
			return sent && err == nil
		},
		Preview: func(frame *ggvd.Frame) {
			st.video.Show(frame)
			if still := stills.due(frame); still != nil {
				go s.sendStill(key, still)
			}
		},
	})
	s.mu.Lock()
	if s.calls.streams[key] != st {
		s.mu.Unlock()
		share.Close()
		return errors.New("the call was left")
	}
	st.share = share
	s.mu.Unlock()
	if withSound {
		// What the computer plays goes over the stream's own connection.
		// A screen is still worth sharing where that cannot be recorded.
		loop, err := openLoopback(ctx, func(timestamp uint32, opus []byte) { _ = conn.Send(timestamp, opus) })
		if err != nil {
			slog.Warn("sharing the screen without its sound", "err", err)
		} else {
			s.mu.Lock()
			if s.calls.streams[key] == st {
				st.sound, loop = loop, nil
			}
			s.mu.Unlock()
			if loop != nil { // the sharing ended meanwhile
				loop.Close()
			}
		}
	}
	go func() {
		// What is shared may end by itself: its window was closed.
		<-share.Done()
		if err := share.Err(); err != nil {
			slog.Warn("sharing the screen ended", "err", err)
		}
		s.endStream(key, true)
	}()
	s.emit(backend.CallChanged{})
	return nil
}

func (s *Session) StopSharing(context.Context) error {
	s.mu.Lock()
	now, me := s.calls.now, discord.UserID(s.me.ID)
	s.mu.Unlock()
	s.endStream(streamKey(now.Guild, now.Channel, me), true)
	return nil
}

func (s *Session) WatchScreen(ctx context.Context, user backend.ID) error {
	s.mu.Lock()
	now := s.calls.now
	s.mu.Unlock()
	if now.State != backend.CallOn {
		return errors.New("the account is in no call")
	}
	if user == s.me.ID {
		return nil
	}
	key := streamKey(now.Guild, now.Channel, discord.UserID(user))
	st := &stream{key: key, user: discord.UserID(user)}
	var err error
	st.viewer, st.video, err = newViewer(func() {
		s.mu.Lock()
		conn := st.conn
		s.mu.Unlock()
		if conn != nil {
			conn.AskKey(uint64(user))
		}
	})
	if err != nil {
		if errors.Is(err, ggvd.ErrUnavailable) {
			return fmt.Errorf("this machine cannot play the video: %w", err)
		}
		return err
	}
	if err := s.openStream(ctx, st, &streamKeyCommand{op: opStreamWatch, Key: key}); err != nil {
		st.viewer.Close()
		return err
	}
	if st.conn == nil { // it was being watched already
		st.viewer.Close()
		return nil
	}
	s.emit(backend.CallChanged{})
	return nil
}

func (s *Session) StopWatching(_ context.Context, user backend.ID) error {
	s.mu.Lock()
	now := s.calls.now
	s.mu.Unlock()
	s.endStream(streamKey(now.Guild, now.Channel, discord.UserID(user)), true)
	return nil
}

func (s *Session) Screen(user backend.ID) *videoview.Video {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, st := range s.calls.streams {
		if backend.ID(st.user) == user && st.conn != nil {
			return st.video
		}
	}
	return nil
}

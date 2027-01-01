package live

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ggstaxx/ggvd"
	"github.com/ggstaxx/ggvd/auto"
	"github.com/ggstaxx/ggvd/ggvdtest"
	"github.com/ggstaxx/ggvd/videoview"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/screen"
	"github.com/abiriadev/ggdiko/internal/sound"
	"github.com/abiriadev/ggdiko/internal/voice"
)

// fakeVoice stands for the voice server and the sound of a call.
type fakeVoice struct {
	mu     sync.Mutex
	cfg    voice.Config
	sound  sound.Config
	sent   [][]byte
	rests  int
	heard  []uint64
	left   []uint64
	muted  bool
	deaf   bool
	noisy  bool
	closed int
	done   chan struct{}
	err    error
	failed error // why the next connection fails
	noMic  error // why the sound does not open
	each   map[uint64]sound.Heard
}

func (f *fakeVoice) Send(_ uint32, opus []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = append(f.sent, opus)
	return nil
}

func (f *fakeVoice) Rest() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.rests++
	return nil
}
func (f *fakeVoice) Encrypted() bool       { return true }
func (f *fakeVoice) Code() string          { return strings.Repeat("12345", 6) }
func (f *fakeVoice) Pings() []voice.Ping   { return []voice.Ping{{Took: 40 * time.Millisecond}} }
func (f *fakeVoice) SetMicVolume(float64)  {}
func (f *fakeVoice) SetKeepNoise(on bool)  { f.mu.Lock(); f.noisy = on; f.mu.Unlock() }
func (f *fakeVoice) Done() <-chan struct{} { return f.done }
func (f *fakeVoice) Err() error            { f.mu.Lock(); defer f.mu.Unlock(); return f.err }
func (f *fakeVoice) Close() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closed++
	return nil
}

func (f *fakeVoice) Hear(user uint64, _ uint16, _ uint32, _ []byte, _ time.Time) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.heard = append(f.heard, user)
}

func (f *fakeVoice) Forget(user uint64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.left = append(f.left, user)
}
func (f *fakeVoice) SetMuted(m bool)   { f.mu.Lock(); f.muted = m; f.mu.Unlock() }
func (f *fakeVoice) SetVolume(float64) {}
func (f *fakeVoice) SetHeard(user uint64, how sound.Heard) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.each == nil {
		f.each = map[uint64]sound.Heard{}
	}
	f.each[user] = how
}

func (f *fakeVoice) SetDeafened(d bool) { f.mu.Lock(); f.deaf = d; f.mu.Unlock() }

// end has the voice server end the call.
func (f *fakeVoice) end(err error) {
	f.mu.Lock()
	f.err = err
	f.mu.Unlock()
	close(f.done)
}

func (f *fakeVoice) get(read func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	read()
}

// withFakeVoice has calls go to a fakeVoice in place of a voice server
// and the sound devices.
func withFakeVoice(t *testing.T) *fakeVoice {
	f := &fakeVoice{done: make(chan struct{})}
	connect, open, wait := connectVoice, openSound, voiceServerWait
	t.Cleanup(func() { connectVoice, openSound, voiceServerWait = connect, open, wait })
	voiceServerWait = 300 * time.Millisecond
	connectVoice = func(_ context.Context, cfg voice.Config) (voiceConn, error) {
		f.mu.Lock()
		defer f.mu.Unlock()
		if f.failed != nil {
			return nil, f.failed
		}
		f.cfg, f.done, f.err = cfg, make(chan struct{}), nil
		return f, nil
	}
	openSound = func(_ context.Context, cfg sound.Config) (callSound, error) {
		f.mu.Lock()
		defer f.mu.Unlock()
		if f.noMic != nil {
			return nil, f.noMic
		}
		f.sound = cfg
		return f, nil
	}
	return f
}

func (m *mockDiscord) lastVoiceState() map[string]any {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.voiceStates) == 0 {
		return nil
	}
	return m.voiceStates[len(m.voiceStates)-1]
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); !ok(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("it did not come about: %s", what)
		}
	}
}

func talkerNames(s backend.Session, channel backend.ID) (names []string) {
	for _, t := range s.Talkers(channel) {
		name := t.User.Name
		if t.Muted {
			name += " (muted)"
		}
		if t.Speaking {
			name += " (speaking)"
		}
		names = append(names, name)
	}
	return names
}

func TestVoiceChannel(t *testing.T) {
	f := withFakeVoice(t)
	marlow := map[string]any{"user": map[string]any{"id": "101", "username": "marlow", "global_name": "Marlow"}, "roles": []string{}}
	m, s := connectTweaked(t, func(ready map[string]any) {
		guild := ready["guilds"].([]any)[0].(map[string]any)
		guild["voice_states"] = []any{map[string]any{"user_id": "101", "channel_id": voiceID, "session_id": "theirs", "self_mute": true, "member": marlow}}
	})
	var mu sync.Mutex
	var ended []error
	s.Subscribe(func(ev backend.Event) {
		if ev, ok := ev.(backend.CallChanged); ok && ev.Err != nil {
			mu.Lock()
			ended = append(ended, ev.Err)
			mu.Unlock()
		}
	})
	const channel = backend.ID(1004)
	ctx := context.Background()

	// Who was there when the session began, and who comes and goes.
	if got := talkerNames(s, channel); !slices.Equal(got, []string{"Marlow (muted)"}) {
		t.Fatalf("in the channel: %v", got)
	}
	clyde := map[string]any{"user": map[string]any{"id": "102", "username": "clyde"}, "roles": []string{}, "nick": "Clyde"}
	m.dispatch("VOICE_STATE_UPDATE", map[string]any{"guild_id": guildID, "channel_id": voiceID, "user_id": "102", "session_id": "c", "member": clyde})
	eventually(t, "the newcomer", func() bool { return slices.Equal(talkerNames(s, channel), []string{"Clyde", "Marlow (muted)"}) })
	m.dispatch("VOICE_STATE_UPDATE", map[string]any{"guild_id": guildID, "channel_id": nil, "user_id": "102", "session_id": "c", "member": clyde})
	eventually(t, "the leaving", func() bool { return len(s.Talkers(channel)) == 1 })

	if err := s.JoinCall(ctx, channel); err != nil {
		t.Fatal(err)
	}
	if st := m.lastVoiceState(); st["guild_id"] != guildID || st["channel_id"] != voiceID || st["self_mute"] != false || st["self_deaf"] != false {
		t.Errorf("told Discord %v", st)
	}
	f.get(func() {
		if c := f.cfg; c.Endpoint != "voice.test:443" || c.Token != "voice-token" || c.SessionID != "session" || c.UserID != 100 || c.ServerID != 1000 || c.ChannelID != 1004 {
			t.Errorf("reached the voice server with %+v", c)
		}
	})
	if c := s.Call(); c.State != backend.CallOn || c.Guild != 1000 || c.Channel != channel || !c.Encrypted || c.Problem != "" {
		t.Errorf("the call is %+v", c)
	}
	eventually(t, "the account among the others", func() bool { return len(s.Talkers(channel)) == 2 })

	// Sound goes both ways, and who speaks is shown.
	f.cfg.Audio(101, voice.Frame{Sequence: 1, Payload: []byte{1}}, time.Now())
	f.sound.Send(960, []byte{2})
	f.sound.Rest()
	f.sound.Speaking(101, true)
	f.get(func() {
		if !slices.Equal(f.heard, []uint64{101}) || len(f.sent) != 1 || f.rests != 1 {
			t.Errorf("heard %v, sent %d, rested %d", f.heard, len(f.sent), f.rests)
		}
	})
	if got := talkerNames(s, channel); !slices.Contains(got, "Marlow (muted) (speaking)") {
		t.Errorf("while one speaks: %v", got)
	}
	f.cfg.Left(101)
	f.get(func() {
		if !slices.Equal(f.left, []uint64{101}) {
			t.Errorf("forgot %v", f.left)
		}
	})

	// Muted, deafened, and back.
	if err := s.SetCallMuted(ctx, true); err != nil {
		t.Fatal(err)
	}
	eventually(t, "muted", func() bool {
		st := m.lastVoiceState()
		return st["self_mute"] == true && st["self_deaf"] == false && st["channel_id"] == voiceID
	})
	s.SetCallDeafened(ctx, true)
	eventually(t, "deafened", func() bool { st := m.lastVoiceState(); return st["self_mute"] == true && st["self_deaf"] == true })
	f.get(func() {
		if !f.muted || !f.deaf {
			t.Errorf("the sound is muted %t, deafened %t", f.muted, f.deaf)
		}
	})
	if c := s.Call(); !c.Muted || !c.Deafened {
		t.Errorf("the call is %+v", c)
	}
	s.SetCallMuted(ctx, false)
	eventually(t, "hearing again", func() bool { st := m.lastVoiceState(); return st["self_mute"] == false && st["self_deaf"] == false })
	f.get(func() {
		if f.muted || f.deaf {
			t.Errorf("the sound is muted %t, deafened %t", f.muted, f.deaf)
		}
	})

	// The voice server ends it: Discord is told the account is out.
	f.end(errors.New("connection lost"))
	eventually(t, "the end", func() bool { return s.Call().State == backend.CallNone && m.lastVoiceState()["channel_id"] == nil })
	mu.Lock()
	if len(ended) != 1 || ended[0].Error() != "connection lost" {
		t.Errorf("ended with %v", ended)
	}
	mu.Unlock()
	f.get(func() {
		if f.closed != 2 { // the connection and the sound
			t.Errorf("closed %d times", f.closed)
		}
	})

	// Left by choice, and joined with no sound devices.
	f.noMic = errors.New("no devices")
	if err := s.JoinCall(ctx, channel); err != nil {
		t.Fatal(err)
	}
	if c := s.Call(); c.State != backend.CallOn || c.Problem != "No sound: no devices" {
		t.Errorf("the call is %+v", c)
	}
	s.LeaveCall(ctx)
	eventually(t, "the leaving", func() bool { return s.Call().State == backend.CallNone && m.lastVoiceState()["channel_id"] == nil })

	// Taken out by somebody: nothing more to tell Discord.
	f.noMic = nil
	if err := s.JoinCall(ctx, channel); err != nil {
		t.Fatal(err)
	}
	m.mu.Lock()
	told := len(m.voiceStates)
	m.mu.Unlock()
	f.end(&voice.CloseError{Code: 4014})
	eventually(t, "the end", func() bool { return s.Call().State == backend.CallNone })
	m.mu.Lock()
	if len(m.voiceStates) != told {
		t.Errorf("told Discord %v after being taken out", m.voiceStates[told:])
	}
	m.mu.Unlock()

	// No voice server, and one that cannot be reached.
	m.mu.Lock()
	m.noVoiceServer = true
	m.mu.Unlock()
	if err := s.JoinCall(ctx, channel); err == nil || s.Call().State != backend.CallNone {
		t.Errorf("with no voice server: %v, %+v", err, s.Call())
	}
	m.mu.Lock()
	m.noVoiceServer = false
	m.mu.Unlock()
	f.failed = errors.New("refused")
	if err := s.JoinCall(ctx, channel); err == nil || err.Error() != "refused" || s.Call().State != backend.CallNone {
		t.Errorf("with a voice server that refuses: %v, %+v", err, s.Call())
	}
}

func TestCallInDirectMessage(t *testing.T) {
	f := withFakeVoice(t)
	m, s := connectMock(t)
	var rung, stopped []string
	var mu sync.Mutex
	refuse := false
	m.handle("POST /api/v9/channels/{id}/call/ring", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if refuse {
			http.Error(w, `{"message":"Missing Permissions","code":50013}`, http.StatusForbidden)
			return
		}
		rung = append(rung, r.PathValue("id"))
		w.WriteHeader(http.StatusNoContent)
	})
	m.handle("POST /api/v9/channels/{id}/call/stop-ringing", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		stopped = append(stopped, r.PathValue("id"))
		mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	})
	const dm = backend.ID(3001)
	ctx := context.Background()

	// A call rings, and is turned down.
	theirs := map[string]any{"user_id": "101", "channel_id": "3001", "session_id": "theirs"}
	m.dispatch("CALL_CREATE", map[string]any{"channel_id": "3001", "message_id": "9", "region": "here", "ringing": []string{meID}, "voice_states": []any{theirs}})
	eventually(t, "the ringing", func() bool { return len(s.Rings()) == 1 })
	if r := s.Rings()[0]; r.Channel != dm || len(r.From) != 1 || r.From[0].Name != "Marlow" {
		t.Errorf("rung by %+v", r)
	}
	if err := s.DeclineCall(ctx, dm); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	if !slices.Equal(stopped, []string{"3001"}) {
		t.Errorf("stopped the ringing of %v", stopped)
	}
	mu.Unlock()
	m.dispatch("CALL_UPDATE", map[string]any{"channel_id": "3001", "message_id": "9", "region": "here", "ringing": []string{}})
	eventually(t, "the quiet", func() bool { return len(s.Rings()) == 0 })

	// Joined after all: the voice server knows the call by its channel,
	// and nobody is rung, since somebody is there.
	if err := s.JoinCall(ctx, dm); err != nil {
		t.Fatal(err)
	}
	if st := m.lastVoiceState(); st["guild_id"] != nil || st["channel_id"] != "3001" {
		t.Errorf("told Discord %v", st)
	}
	f.get(func() {
		if f.cfg.ServerID != 3001 || f.cfg.ChannelID != 3001 {
			t.Errorf("reached the voice server with %+v", f.cfg)
		}
	})
	eventually(t, "both in the call", func() bool { return slices.Equal(talkerNames(s, dm), []string{"June", "Marlow"}) })
	if c := s.Call(); c.Guild != backend.Home || c.Channel != dm {
		t.Errorf("the call is %+v", c)
	}
	mu.Lock()
	if len(rung) != 0 {
		t.Errorf("rang %v", rung)
	}
	mu.Unlock()
	s.LeaveCall(ctx)
	m.dispatch("CALL_DELETE", map[string]any{"channel_id": "3001"})
	eventually(t, "the call gone", func() bool { return len(s.Talkers(dm)) == 0 })

	// A call the account starts rings for the others.
	if err := s.JoinCall(ctx, dm); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	if !slices.Equal(rung, []string{"3001"}) {
		t.Errorf("rang %v", rung)
	}
	refuse = true
	mu.Unlock()
	s.LeaveCall(ctx)
	eventually(t, "the call left", func() bool { return len(s.Talkers(dm)) == 0 })
	// One that may not ring says so.
	if err := s.JoinCall(ctx, dm); err != nil {
		t.Fatal(err)
	}
	if c := s.Call(); c.State != backend.CallOn || c.Problem == "" {
		t.Errorf("the call is %+v", c)
	}
}

// fakeStream stands for the voice server of a shared screen, and for what
// shows one.
type fakeStream struct {
	*fakeVoice
	video  []string // what was said of the account's video
	sent   int      // pictures
	keys   []uint64 // whose key pictures were asked for
	shown  int
	closed bool // the viewer
}

func (f *fakeStream) SetVideo(on bool, w, h, rate int) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.video = append(f.video, fmt.Sprint(on, " ", w, "x", h, " ", rate))
	return nil
}

func (f *fakeStream) SendPicture(uint32, []byte) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent++
	return true, nil
}
func (f *fakeStream) AskKey(user uint64) { f.mu.Lock(); f.keys = append(f.keys, user); f.mu.Unlock() }
func (f *fakeStream) Show([]byte, bool)  { f.mu.Lock(); f.shown++; f.mu.Unlock() }

// viewer is the fakeStream as what shows a screen, which is closed apart
// from its connection.
type viewer struct{ *fakeStream }

func (v viewer) Close() { v.mu.Lock(); v.closed = true; v.mu.Unlock() }

func (m *mockDiscord) saidOfStreams() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.streams)
}

func TestScreens(t *testing.T) {
	withFakeVoice(t)
	connect, pick, view := connectStream, pickScreen, newViewer
	t.Cleanup(func() { connectStream, pickScreen, newViewer = connect, pick, view })
	var mu sync.Mutex
	var streams []*fakeStream
	var asks []func()
	last := func() *fakeStream { mu.Lock(); defer mu.Unlock(); return streams[len(streams)-1] }
	connectStream = func(_ context.Context, cfg voice.Config) (streamConn, error) {
		f := &fakeStream{fakeVoice: &fakeVoice{cfg: cfg, done: make(chan struct{})}}
		mu.Lock()
		streams = append(streams, f)
		mu.Unlock()
		return f, nil
	}
	newViewer = func(ask func()) (screenViewer, *videoview.Video, error) {
		mu.Lock()
		asks = append(asks, ask)
		mu.Unlock()
		// What it shows goes to the stream made next.
		return lateViewer{func() screenViewer { return viewer{last()} }}, videoview.New(), nil
	}
	var chosen error
	pickScreen = func(context.Context) (ggvd.Source, error) {
		if chosen != nil {
			return nil, chosen
		}
		return ggvdtest.NewSource(320, 240, 30), nil
	}

	marlow := map[string]any{"user": map[string]any{"id": "101", "username": "marlow", "global_name": "Marlow"}, "roles": []string{}}
	m, s := connectTweaked(t, func(ready map[string]any) {
		guild := ready["guilds"].([]any)[0].(map[string]any)
		guild["voice_states"] = []any{map[string]any{"user_id": "101", "channel_id": voiceID, "session_id": "theirs", "self_stream": true, "member": marlow}}
	})
	const channel = backend.ID(1004)
	ctx := context.Background()
	theirs, mine := "guild:"+guildID+":"+voiceID+":101", "guild:"+guildID+":"+voiceID+":"+meID

	if got := s.Talkers(channel); len(got) != 1 || !got[0].Sharing {
		t.Fatalf("in the channel: %+v", got)
	}
	// Outside the call there is nothing to watch or to share.
	if err := s.WatchScreen(ctx, 101); err == nil {
		t.Error("a screen was watched from outside its call")
	}
	if err := s.ShareScreen(ctx, false); err == nil {
		t.Error("a screen was shared with no call")
	}
	if err := s.JoinCall(ctx, channel); err != nil {
		t.Fatal(err)
	}

	// Watching: Discord is asked, names a server, and that is reached as
	// the call's is, with the keys of a group of its own.
	if err := s.WatchScreen(ctx, 101); err != nil {
		t.Fatal(err)
	}
	if got := m.saidOfStreams(); !slices.Equal(got, []string{"20 " + theirs}) {
		t.Errorf("told Discord %v", got)
	}
	f := last()
	if c := f.cfg; c.Endpoint != "stream.test:443" || c.Token != "stream-token" || c.SessionID != "session" || c.UserID != 100 || c.ServerID != 7001 || c.ChannelID != 7000 || !c.Video {
		t.Errorf("reached the server of the screen with %+v", c)
	}
	if c := s.Call(); !slices.Equal(c.Watching, []backend.ID{101}) || c.Sharing || s.Screen(101) == nil {
		t.Errorf("the call is %+v", c)
	}
	// Who watches is told by the gateway, how large it is by the one who
	// shares.
	m.dispatch("STREAM_UPDATE", map[string]any{"stream_key": theirs, "region": "seoul", "paused": false, "viewer_ids": []string{meID, "101"}})
	eventually(t, "who watches", func() bool { return len(s.ScreenInfo(101).Viewers) == 2 })
	f.cfg.Sized(102, 640, 480, 5)
	f.cfg.Sized(101, 1920, 1080, 60)
	if got := s.ScreenInfo(101); got.Viewers[1].Name != "Marlow" || got.Width != 1920 || got.Height != 1080 || got.Rate != 60 {
		t.Errorf("the screen is %+v", got)
	}
	// Its pictures are shown, and no other's; a key picture is asked of
	// the one who shares.
	f.cfg.Picture(101, voice.Picture{Data: []byte{1}, Key: true})
	f.cfg.Picture(102, voice.Picture{Data: []byte{1}})
	mu.Lock()
	asks[0]()
	mu.Unlock()
	f.get(func() {
		if f.shown != 1 || !slices.Equal(f.keys, []uint64{101}) {
			t.Errorf("shown %d, key pictures asked of %v", f.shown, f.keys)
		}
	})
	// Watching twice changes nothing.
	if err := s.WatchScreen(ctx, 101); err != nil || len(m.saidOfStreams()) != 1 {
		t.Errorf("watched again: %v, %v", err, m.saidOfStreams())
	}
	if err := s.StopWatching(ctx, 101); err != nil {
		t.Fatal(err)
	}
	eventually(t, "no longer watched", func() bool {
		return len(s.Call().Watching) == 0 && s.Screen(101) == nil && slices.Contains(m.saidOfStreams(), "19 "+theirs)
	})
	f.get(func() {
		if f.closed == false || f.fakeVoice.closed != 1 {
			t.Errorf("the viewer closed: %v, the connection %d times", f.closed, f.fakeVoice.closed)
		}
	})

	// One that is full says so.
	m.mu.Lock()
	m.fullStreams = []string{theirs}
	m.mu.Unlock()
	if err := s.WatchScreen(ctx, 101); err == nil || !strings.Contains(err.Error(), "too many") {
		t.Errorf("watching a full one: %v", err)
	}
	if len(s.Call().Watching) != 0 {
		t.Errorf("the call is %+v", s.Call())
	}

	// Sharing: nothing is said when the user chooses nothing.
	chosen = screen.ErrCancelled
	before := len(m.saidOfStreams())
	if err := s.ShareScreen(ctx, false); !errors.Is(err, backend.ErrNothingChosen) || len(m.saidOfStreams()) != before {
		t.Errorf("choosing nothing: %v", err)
	}
	chosen = nil
	if enc, err := auto.NewEncoder(ggvd.EncoderConfig{Width: 64, Height: 64}); err != nil {
		t.Skipf("no H.264 here: %v", err)
	} else {
		enc.Close()
	}
	// With sound: what the computer plays is sent over the screen's own
	// connection, and its recording ends with the sharing.
	loop := &loopback{}
	wasLoop := openLoopback
	t.Cleanup(func() { openLoopback = wasLoop })
	openLoopback = func(_ context.Context, send func(uint32, []byte)) (io.Closer, error) {
		send(960, []byte{1, 2, 3})
		return loop, nil
	}
	if err := s.ShareScreen(ctx, true); err != nil {
		t.Fatal(err)
	}
	eventually(t, "Discord told", func() bool {
		return slices.Equal(m.saidOfStreams()[before:], []string{"18 " + mine, "22 " + mine})
	})
	f = last()
	eventually(t, "pictures sent", func() bool { f.mu.Lock(); defer f.mu.Unlock(); return f.sent > 3 })
	f.get(func() {
		if !slices.Equal(f.video, []string{"true 320x240 30"}) {
			t.Errorf("said of the video: %v", f.video)
		}
	})
	if c := s.Call(); !c.Sharing || s.Screen(100) == nil {
		t.Errorf("the call is %+v", c)
	}
	// Leaving the call ends the sharing with it.
	s.LeaveCall(ctx)
	eventually(t, "the end", func() bool { return s.Call().State == backend.CallNone && s.Screen(100) == nil })
	f.get(func() {
		if f.fakeVoice.closed != 1 {
			t.Errorf("the connection of the screen closed %d times", f.fakeVoice.closed)
		}
		if len(f.fakeVoice.sent) != 1 || !bytes.Equal(f.fakeVoice.sent[0], []byte{1, 2, 3}) {
			t.Errorf("sound sent over the screen's connection: %v", f.fakeVoice.sent)
		}
	})
	if !loop.closed.Load() {
		t.Error("the sound of the screen is still recorded")
	}
}

// loopback stands for the recording of what the computer plays.
type loopback struct{ closed atomic.Bool }

func (l *loopback) Close() error { l.closed.Store(true); return nil }

// lateViewer is a viewer that is known only when first used.
type lateViewer struct{ of func() screenViewer }

func (l lateViewer) Show(data []byte, key bool) { l.of().Show(data, key) }
func (l lateViewer) Close()                     { l.of().Close() }

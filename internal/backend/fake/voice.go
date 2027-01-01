package fake

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/ggstaxx/ggvd"
	"github.com/ggstaxx/ggvd/ggvdtest"
	"github.com/ggstaxx/ggvd/videoview"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// voices is what the session knows of voice channels and calls. The
// session's mutex guards it.
type voices struct {
	talkers map[backend.ID][]backend.Talker // by channel
	rings   []backend.ID
	call    backend.Call
	sound   backend.SoundChoice
	// JoinErr, when set, is what JoinCall returns.
	joinErr error
	// screens are the shared screens that show: the account's own, and
	// those it watches.
	screens map[backend.ID]*videoview.Video
	// shareErr, when set, is what ShareScreen returns.
	shareErr error
	// shareSound is whether the screen was last shared with sound.
	shareSound bool
	// shareTries counts how often a screen was to be shared.
	shareTries int
	rooms      map[backend.ID]backend.VoiceRoom
	heard      map[heardAs]backend.TalkerSound
	viewers    map[backend.ID][]backend.User // of the screens, by who shares
}

// SetTalkers puts accounts into a voice channel, or the call of a direct
// message, in place of those there.
func (s *Session) SetTalkers(channel backend.ID, talkers ...backend.Talker) {
	s.mu.Lock()
	if s.voices.talkers == nil {
		s.voices.talkers = map[backend.ID][]backend.Talker{}
	}
	s.voices.talkers[channel] = talkers
	guild := s.guildOfLocked(channel)
	s.mu.Unlock()
	s.emit(backend.VoiceChanged{GuildID: guild})
}

// Speak has an account in a voice channel begin or end to speak.
func (s *Session) Speak(channel, user backend.ID, on bool) {
	s.mu.Lock()
	for i, t := range s.voices.talkers[channel] {
		if t.User.ID == user {
			s.voices.talkers[channel][i].Speaking = on
		}
	}
	guild := s.guildOfLocked(channel)
	s.mu.Unlock()
	s.emit(backend.VoiceChanged{GuildID: guild})
}

// Ring has the call of a direct message ask for the account, or stop.
func (s *Session) Ring(channel backend.ID, on bool) {
	s.mu.Lock()
	s.voices.rings = slices.DeleteFunc(s.voices.rings, func(c backend.ID) bool { return c == channel })
	if on {
		s.voices.rings = append(s.voices.rings, channel)
	}
	s.mu.Unlock()
	s.emit(backend.CallChanged{})
}

// EndCall ends the call the account is in, as Discord does by itself.
func (s *Session) EndCall(err error) {
	s.hangUp()
	s.emit(backend.CallChanged{Err: err})
}

// SetJoinErr has JoinCall fail with err.
func (s *Session) SetJoinErr(err error) {
	s.mu.Lock()
	s.voices.joinErr = err
	s.mu.Unlock()
}

func (s *Session) guildOfLocked(channel backend.ID) backend.ID {
	for guild, list := range s.channels {
		for _, c := range list {
			if c.ID == channel {
				return guild
			}
		}
	}
	return backend.Home
}

func (s *Session) Talkers(channel backend.ID) []backend.Talker {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.voices.talkers[channel])
}

func (s *Session) SeatOf(user backend.ID) (backend.Seat, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for channel, talkers := range s.voices.talkers {
		guild := s.guildOfLocked(channel)
		if guild == backend.Home {
			continue
		}
		for _, t := range talkers {
			if t.User.ID != user {
				continue
			}
			at := slices.IndexFunc(s.channels[guild], func(c backend.Channel) bool { return c.ID == channel })
			c := s.channels[guild][at]
			return backend.Seat{Guild: guild, Channel: channel, Name: c.Name, Stage: c.Kind == backend.KindStage, Sharing: t.Sharing, Connects: true}, true
		}
	}
	return backend.Seat{}, false
}

func (s *Session) Voiced(guild backend.ID) (out backend.Voiced) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for channel, talkers := range s.voices.talkers {
		if guild == backend.Home || s.guildOfLocked(channel) != guild {
			continue
		}
		for _, t := range talkers {
			out = max(out, backend.VoicedTalk)
			if t.Sharing {
				out = backend.VoicedScreen
			}
		}
	}
	return out
}

func (s *Session) Call() backend.Call {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.voices.call
	out.Watching = slices.Clone(out.Watching)
	return out
}

// CallLine is a made-up connection, its answers slower now and then.
func (s *Session) CallLine() backend.CallLine {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.voices.call.State != backend.CallOn {
		return backend.CallLine{}
	}
	out := backend.CallLine{Code: "482913750662841097731546208893"}
	for i := range 60 {
		took := 38 + i*7%11
		if i%17 == 9 {
			took += 30
		}
		out.Pings = append(out.Pings, backend.Ping{At: time.Now().Add(time.Duration(i-59) * 5 * time.Second), Took: time.Duration(took) * time.Millisecond})
	}
	return out
}

func (s *Session) Rings() []backend.Ring {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]backend.Ring, 0, len(s.voices.rings))
	for _, channel := range s.voices.rings {
		ring := backend.Ring{Channel: channel}
		for _, t := range s.voices.talkers[channel] {
			ring.From = append(ring.From, t.User)
		}
		out = append(out, ring)
	}
	return out
}

// hangUp takes the account out of the call it is in, and reports the
// guild of that call.
func (s *Session) hangUp() backend.ID {
	s.mu.Lock()
	defer s.mu.Unlock()
	was := s.voices.call
	s.voices.call = backend.Call{Muted: was.Muted, Deafened: was.Deafened}
	s.voices.screens = nil
	if was.State == backend.CallNone {
		return backend.Home
	}
	s.voices.talkers[was.Channel] = slices.DeleteFunc(s.voices.talkers[was.Channel], func(t backend.Talker) bool { return t.User.ID == s.me.ID })
	return was.Guild
}

func (s *Session) JoinCall(ctx context.Context, channel backend.ID) error {
	if err := s.wait(ctx); err != nil {
		return err
	}
	s.mu.Lock()
	err := s.voices.joinErr
	s.mu.Unlock()
	if err != nil {
		s.emit(backend.CallChanged{Err: err})
		return err
	}
	left := s.hangUp()
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return errors.New("fake: session closed")
	}
	guild := s.guildOfLocked(channel)
	was := s.voices.call
	s.voices.call = backend.Call{
		State: backend.CallOn, Guild: guild, Channel: channel, Muted: was.Muted, Deafened: was.Deafened, Encrypted: true,
	}
	if s.voices.talkers == nil {
		s.voices.talkers = map[backend.ID][]backend.Talker{}
	}
	s.voices.talkers[channel] = append(s.voices.talkers[channel], backend.Talker{User: s.me, Muted: was.Muted, Deafened: was.Deafened})
	s.voices.rings = slices.DeleteFunc(s.voices.rings, func(c backend.ID) bool { return c == channel })
	s.mu.Unlock()
	s.emit(backend.CallChanged{})
	s.emit(backend.VoiceChanged{GuildID: left})
	s.emit(backend.VoiceChanged{GuildID: guild})
	return nil
}

func (s *Session) LeaveCall(context.Context) error {
	guild := s.hangUp()
	s.emit(backend.CallChanged{})
	s.emit(backend.VoiceChanged{GuildID: guild})
	return nil
}

func (s *Session) DeclineCall(_ context.Context, channel backend.ID) error {
	s.Ring(channel, false)
	return nil
}

func (s *Session) SetCallMuted(_ context.Context, muted bool) error {
	s.setCall(func(c *backend.Call) {
		c.Muted = muted
		if !muted {
			c.Deafened = false
		}
	})
	return nil
}

func (s *Session) SetCallDeafened(_ context.Context, deafened bool) error {
	s.setCall(func(c *backend.Call) { c.Deafened, c.Muted = deafened, c.Muted || deafened })
	return nil
}

func (s *Session) setCall(change func(*backend.Call)) {
	s.mu.Lock()
	change(&s.voices.call)
	call := s.voices.call
	for i, t := range s.voices.talkers[call.Channel] {
		if t.User.ID == s.me.ID {
			s.voices.talkers[call.Channel][i].Muted, s.voices.talkers[call.Channel][i].Deafened = call.Muted, call.Deafened
		}
	}
	s.mu.Unlock()
	s.emit(backend.CallChanged{})
	s.emit(backend.VoiceChanged{GuildID: call.Guild})
}

// SetSharing has an account in a voice channel begin or end to share its
// screen.
func (s *Session) SetSharing(channel, user backend.ID, on bool) {
	s.mu.Lock()
	for i, t := range s.voices.talkers[channel] {
		if t.User.ID == user {
			s.voices.talkers[channel][i].Sharing = on
		}
	}
	if !on {
		delete(s.voices.screens, user)
		s.voices.call.Watching = slices.DeleteFunc(s.voices.call.Watching, func(u backend.ID) bool { return u == user })
	}
	guild := s.guildOfLocked(channel)
	s.mu.Unlock()
	s.emit(backend.CallChanged{})
	s.emit(backend.VoiceChanged{GuildID: guild})
}

// SetShareErr has ShareScreen fail with err.
func (s *Session) SetShareErr(err error) {
	s.mu.Lock()
	s.voices.shareErr = err
	s.mu.Unlock()
}

// testScreen is a screen with a made-up picture on it, the nth.
func testScreen(n int) *videoview.Video {
	frame := ggvd.NewFrame(ggvd.FormatBGRX, 640, 360)
	ggvdtest.Draw(frame, n)
	video := videoview.New()
	video.Show(frame)
	return video
}

// show puts a screen where the account sees it. The lock is held.
func (s *Session) show(user backend.ID) {
	if s.voices.screens == nil {
		s.voices.screens = map[backend.ID]*videoview.Video{}
	}
	s.voices.screens[user] = testScreen(len(s.voices.screens) * 40)
}

// ShareTries is how often a screen was to be shared.
func (s *Session) ShareTries() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.voices.shareTries
}

func (s *Session) ShareScreen(ctx context.Context, sound bool) error {
	if err := s.wait(ctx); err != nil {
		return err
	}
	s.mu.Lock()
	s.voices.shareSound = sound
	s.voices.shareTries++
	call, err := s.voices.call, s.voices.shareErr
	if err == nil && call.State != backend.CallOn {
		err = errors.New("fake: in no call")
	}
	if err != nil {
		s.mu.Unlock()
		return err
	}
	s.show(s.me.ID)
	s.mu.Unlock()
	s.setCall(func(c *backend.Call) { c.Sharing = true })
	s.SetSharing(call.Channel, s.me.ID, true)
	return nil
}

func (s *Session) StopSharing(context.Context) error {
	s.mu.Lock()
	call := s.voices.call
	s.mu.Unlock()
	s.setCall(func(c *backend.Call) { c.Sharing = false })
	s.SetSharing(call.Channel, s.me.ID, false)
	return nil
}

func (s *Session) WatchScreen(ctx context.Context, user backend.ID) error {
	if err := s.wait(ctx); err != nil {
		return err
	}
	s.mu.Lock()
	call := s.voices.call
	sharing := slices.ContainsFunc(s.voices.talkers[call.Channel], func(t backend.Talker) bool { return t.User.ID == user && t.Sharing })
	if call.State != backend.CallOn || !sharing {
		s.mu.Unlock()
		return errors.New("fake: no such screen")
	}
	if !slices.Contains(call.Watching, user) {
		s.show(user)
		s.voices.call.Watching = append(s.voices.call.Watching, user)
		slices.Sort(s.voices.call.Watching)
	}
	s.mu.Unlock()
	s.emit(backend.CallChanged{})
	return nil
}

func (s *Session) StopWatching(_ context.Context, user backend.ID) error {
	s.mu.Lock()
	delete(s.voices.screens, user)
	s.voices.call.Watching = slices.DeleteFunc(s.voices.call.Watching, func(u backend.ID) bool { return u == user })
	s.mu.Unlock()
	s.emit(backend.CallChanged{})
	return nil
}

func (s *Session) Screen(user backend.ID) *videoview.Video {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.voices.screens[user]
}

// SharedSound reports whether the screen was last shared with sound.
func (s *Session) SharedSound() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.voices.shareSound
}

func (s *Session) SoundDevices(context.Context) (mics, speakers []backend.SoundDevice, err error) {
	return []backend.SoundDevice{{ID: "mic-1", Name: "Built-in Microphone", Default: true}, {ID: "mic-2", Name: "Headset Microphone"}},
		[]backend.SoundDevice{{ID: "out-1", Name: "Built-in Speakers", Default: true}, {ID: "out-2", Name: "Headset"}}, nil
}

func (s *Session) SetSound(choice backend.SoundChoice) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.voices.sound = choice
}

// Sound is how calls were last told to sound.
func (s *Session) Sound() backend.SoundChoice {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.voices.sound
}

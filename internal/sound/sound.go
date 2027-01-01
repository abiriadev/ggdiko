// Package sound is the microphone and the speaker of a call: it turns
// what is said into Opus frames to send, and plays the frames of the
// others. Where the frames go and come from is not its business.
package sound

import (
	"bytes"
	"context"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ggstaxx/ggau"
	"github.com/ggstaxx/ggau/voice"
	"github.com/ggstaxx/ggau/voice/denoise"
)

// Config is what the sound of a call is opened with.
type Config struct {
	Engine *ggau.Engine
	// Send is given each frame of the microphone while somebody speaks
	// into it, with the time of its first sample at 48 kHz, and Rest is
	// called when they stop. Both are called on one goroutine.
	Send func(timestamp uint32, opus []byte)
	Rest func()
	// Speaking is told when an account begins or ends to speak. Me is
	// the account at the microphone.
	Speaking func(user uint64, on bool)
	Me       uint64
	// Mic and Speaker are the devices by their IDs, "" for the system's
	// own. Volume is how loud the others are, 0 or 1 for as they come.
	// KeepEcho leaves the echo of the speaker in the microphone.
	Mic, Speaker string
	Volume       float64
	KeepEcho     bool
	// MicVolume is how loud the microphone is sent, 0 or 1 for as it is.
	MicVolume float64
	// KeepNoise leaves the noise around it in the microphone.
	KeepNoise bool
}

const (
	// speech is how likely it must be that somebody speaks for the
	// microphone to be sent, and hang for how many frames of 20 ms it is
	// sent on after.
	speech = 0.35
	hang   = 20
	// quiet is how long after its last frame an account still counts as
	// speaking.
	quiet = 300 * time.Millisecond
)

// silent is the Opus frame a client sends when it stops.
var silent = []byte{0xf8, 0xff, 0xfe}

// Call is the sound of one call. Its methods may be called from any
// goroutine.
type Call struct {
	cfg     Config
	session *ggau.Session
	mic     *ggau.Recorder
	clean   *denoise.Denoiser
	gain    *gain
	stop    chan struct{}
	once    sync.Once

	// Of the microphone, used by the recorder's goroutine alone: whether
	// it is being sent, and how many frames ago somebody last spoke.
	sending bool
	since   int
	muted   atomic.Bool

	mu       sync.Mutex
	deafened bool
	volume   float64
	heard    map[uint64]*talker
	// each is how those are heard whom the account set apart.
	each map[uint64]Heard
}

// Heard is how one account is heard: how loud, 1 being as it comes, and
// whether at all.
type Heard struct {
	Volume float64
	Muted  bool
}

// talker is one of the others.
type talker struct {
	in       *voice.Receiver
	out      *ggau.Player
	last     time.Time // when its last frame of sound came
	speaking bool
}

// Open opens the microphone and the speaker. It can take seconds.
func Open(ctx context.Context, cfg Config) (*Call, error) {
	echo := ggau.EchoPreferred
	if cfg.KeepEcho {
		echo = ggau.EchoOff
	}
	session, err := cfg.Engine.OpenSession(ctx, ggau.SessionConfig{Input: cfg.Mic, Output: cfg.Speaker, Echo: echo})
	if err != nil {
		return nil, err
	}
	c := &Call{cfg: cfg, session: session, stop: make(chan struct{}), heard: map[uint64]*talker{}, since: hang, volume: 1}
	if cfg.Volume > 0 {
		c.volume = cfg.Volume
	}
	c.gain = &gain{Sink: voice.NewSender(voice.SenderConfig{}, c.said)}
	c.SetMicVolume(cfg.MicVolume)
	c.clean = denoise.New(c.gain)
	c.clean.SetEnabled(!cfg.KeepNoise)
	if c.mic, err = session.Record(ctx, c.clean); err != nil {
		session.Close()
		return nil, err
	}
	go c.watch()
	return c, nil
}

// said takes a frame of the microphone, and sends it on while somebody
// speaks.
func (c *Call) said(p voice.Packet) {
	// Counted in frames, not by the clock: the sound may come in bursts.
	if c.clean.Speech() >= speech && !c.muted.Load() {
		c.since = 0
	} else if c.since < hang {
		c.since++
	}
	switch on := c.since < hang; {
	case on:
		if !c.sending {
			c.sending = true
			c.cfg.Speaking(c.cfg.Me, true)
		}
		c.cfg.Send(p.Timestamp, p.Payload)
	case c.sending:
		c.sending = false
		c.cfg.Rest()
		c.cfg.Speaking(c.cfg.Me, false)
	}
}

// Hear plays a frame of another account that arrived at a time.
func (c *Call) Hear(user uint64, sequence uint16, timestamp uint32, opus []byte, arrived time.Time) {
	c.mu.Lock()
	t := c.heard[user]
	if t == nil {
		t = &talker{in: voice.NewReceiver(voice.ReceiverConfig{Channels: 2})}
		volume, muted := c.level(user)
		t.out = c.session.NewPlayer(t.in, ggau.WithMuted(muted), ggau.WithVolume(volume))
		t.out.Play()
		c.heard[user] = t
	}
	began, ended := false, false
	if bytes.Equal(opus, silent) {
		ended, t.speaking = t.speaking, false
	} else {
		// By this clock, which watch reads too, not by the arrival's.
		t.last = time.Now()
		began, t.speaking = !t.speaking, true
	}
	c.mu.Unlock()
	t.in.Push(voice.Packet{Sequence: sequence, Timestamp: timestamp, Payload: opus}, arrived)
	if began || ended {
		c.cfg.Speaking(user, began)
	}
}

// watch notices who stopped without saying so.
func (c *Call) watch() {
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-c.stop:
			return
		case now := <-tick.C:
			var ended []uint64
			c.mu.Lock()
			for user, t := range c.heard {
				if t.speaking && now.Sub(t.last) > quiet {
					t.speaking = false
					ended = append(ended, user)
				}
			}
			c.mu.Unlock()
			for _, user := range ended {
				c.cfg.Speaking(user, false)
			}
		}
	}
}

// Forget ends the playing of an account that left.
func (c *Call) Forget(user uint64) {
	c.mu.Lock()
	t := c.heard[user]
	delete(c.heard, user)
	c.mu.Unlock()
	if t != nil {
		t.out.Close()
		if t.speaking {
			c.cfg.Speaking(user, false)
		}
	}
}

// SetMuted has the microphone give silence, so that nothing is sent.
func (c *Call) SetMuted(muted bool) {
	c.muted.Store(muted)
	c.session.SetMuted(muted)
}

// SetDeafened has nobody be heard.
func (c *Call) SetDeafened(deafened bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.deafened = deafened
	for user, t := range c.heard {
		_, muted := c.level(user)
		t.out.SetMuted(muted)
	}
}

// level is how an account is played. The lock is held.
func (c *Call) level(user uint64) (volume float64, muted bool) {
	how, set := c.each[user]
	if !set {
		return c.volume, c.deafened
	}
	return c.volume * how.Volume, c.deafened || how.Muted
}

// SetHeard changes how one account is heard, now and when it speaks
// later.
func (c *Call) SetHeard(user uint64, how Heard) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.each == nil {
		c.each = map[uint64]Heard{}
	}
	c.each[user] = how
	if t := c.heard[user]; t != nil {
		volume, muted := c.level(user)
		t.out.SetVolume(volume)
		t.out.SetMuted(muted)
	}
}

// SetVolume changes how loud the others are, 1 being as they come.
func (c *Call) SetVolume(v float64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.volume = v
	for user, t := range c.heard {
		volume, _ := c.level(user)
		t.out.SetVolume(volume)
	}
}

// Done is closed when the sound ended, by Close or because the devices
// are gone, and Err says which.
// SetMicVolume changes how loud the microphone is sent, 0 or 1 being as it
// is.
func (c *Call) SetMicVolume(v float64) {
	if v <= 0 {
		v = 1
	}
	c.gain.set(v)
}

// SetKeepNoise leaves the noise around the microphone in its sound, or
// takes it out.
func (c *Call) SetKeepNoise(keep bool) { c.clean.SetEnabled(!keep) }

func (c *Call) Done() <-chan struct{} { return c.session.Done() }

func (c *Call) Err() error { return c.session.Err() }

// Close ends the sound.
func (c *Call) Close() error {
	c.once.Do(func() { close(c.stop) })
	return c.session.Close()
}

// Loopback records what the computer plays, in stereo, and gives it to
// send as Opus frames: the sound of a shared screen. It is all the
// speaker plays, the voices of a call included. Where the system cannot
// record that, the error is ggau.ErrUnsupported.
func Loopback(ctx context.Context, engine *ggau.Engine, send func(timestamp uint32, opus []byte)) (*ggau.Recorder, error) {
	sender := voice.NewSender(voice.SenderConfig{Channels: 2}, func(p voice.Packet) { send(p.Timestamp, p.Payload) })
	return engine.Record(ctx, sender, ggau.RecordConfig{Source: ggau.Playback, Format: ggau.Format{SampleRate: 48000, Channels: 2}})
}

package app

import (
	"context"
	"errors"
	"io"
	"math"
	"strings"
	"sync"
	"time"

	"github.com/ggstaxx/ggau"
	"github.com/ironpark/ggui"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/sound"
)

// playEngine plays the files of messages. Tests replace it.
var playEngine = sync.OnceValue(func() *ggau.Engine { return ggau.New(ggau.Config{}) })

// loadSound reads the whole of a file with a sound. Tests replace it.
var loadSound = func(ctx context.Context, url string) ([]byte, error) {
	if strings.HasPrefix(url, "demo:") {
		return nil, errors.New("the demo has no such sound")
	}
	body, err := fetch(ctx, url)
	if err != nil {
		return nil, err
	}
	defer body.Close()
	data, err := io.ReadAll(io.LimitReader(body, soundMost+1))
	if err == nil && len(data) > soundMost {
		err = errors.New("it is too large")
	}
	return data, err
}

const (
	// soundMost is the largest file that is played, as it is held whole.
	soundMost = 200 << 20
	// soundTick is how often what shows the place in a sound moves.
	soundTick = 33 * time.Millisecond
	// soundRest is how long a voice message that came to its end shows so.
	soundRest = 500 * time.Millisecond
)

// speeds are those a voice message is played at, in turn.
var speeds = []float64{.75, 1, 1.5, 2}

// tune is the sound of one file: where it is, and what plays it.
type tune struct {
	m     *Model
	file  backend.Attachment
	voice bool

	// on is whether it plays, begun whether it was played since it was last
	// at its end, and loaded whether the file is here.
	on, begun, loaded, muted *ggui.StateValue[bool]
	// at is the place in it, and length how long it is, or 0 when that is
	// not known.
	at, length *ggui.StateValue[time.Duration]

	data    []byte
	loading bool
	// held is whether its place is being dragged while it plays.
	held   bool
	player *ggau.Player
	rate   float64
	// stop ends the following of the player.
	stop context.CancelFunc
}

// soundOf is the sound of a file, kept while its channel is shown.
func (m *Model) soundOf(a backend.Attachment) *tune {
	if p, ok := m.sounds[a.ID]; ok {
		return p
	}
	p := &tune{
		m: m, file: a, voice: a.Waveform != "",
		on: ggui.State(false), begun: ggui.State(false), loaded: ggui.State(false), muted: ggui.State(false),
		at: ggui.State(time.Duration(0)), length: ggui.State(a.Length),
	}
	if m.sounds == nil {
		m.sounds = map[backend.ID]*tune{}
	}
	m.sounds[a.ID] = p
	return p
}

// hush ends all the sounds of files.
func (m *Model) hush() {
	for _, p := range m.sounds {
		p.drop()
	}
	clear(m.sounds)
}

// mediaLevel is how loud the files of messages are played, from 0 to 1 as
// it is heard.
func (m *Model) mediaLevel() ggui.Binding[float64] {
	return soundField(m, func(p SoundPrefs) float64 { return 1 - p.Quiet }, func(p *SoundPrefs, v float64) { p.Quiet = 1 - min(max(v, 0), 1) })
}

// amplitude is how much of a sound is played to have it heard at level: the
// range that is heard is taken as 50 dB.
func amplitude(level float64) float64 {
	if level <= 0 {
		return 0
	}
	return math.Pow(10, 50*(min(level, 1)-1)/20)
}

// toggle plays the sound or holds it where it is.
func (p *tune) toggle(u ggui.UI) {
	if u.Peek(p.on) {
		p.pause(u)
		return
	}
	u.Set(p.on, true)
	u.Set(p.begun, true)
	if p.voice {
		// One voice message is heard at a time.
		for _, o := range p.m.sounds {
			if o != p && o.voice && u.Peek(o.on) {
				o.pause(u)
			}
		}
	}
	p.load(u, p.start)
}

func (p *tune) pause(u ggui.UI) {
	u.Set(p.on, false)
	p.drop()
}

// drop lets go of the player. Where it was is kept in at.
func (p *tune) drop() {
	if p.stop != nil {
		p.stop()
		p.stop = nil
	}
	if p.player != nil {
		p.player.Close()
		p.player = nil
	}
}

// load has the file here, and then does what comes after.
func (p *tune) load(u ggui.UI, after ggui.Action) {
	if p.data != nil {
		after(u)
		return
	}
	if p.loading {
		return // it goes on where that ends
	}
	p.loading = true
	url := p.file.URL
	p.m.port.Post(func(u ggui.UI) {
		u.Async(struct{}{}, func(ctx context.Context, _ struct{}) ([]byte, error) { return loadSound(ctx, url) },
			func(u ggui.UI, data []byte, err error) {
				p.loading = false
				if err != nil {
					p.fail(u, err)
					return
				}
				p.data = data
				u.Set(p.loaded, true)
				after(u)
			})
	})
}

func (p *tune) fail(u ggui.UI, err error) {
	p.pause(u)
	u.Set(p.begun, false)
	p.m.complain(u, p.file.Name+" cannot be played", err)
}

// start plays the file from where it is, if it is still to play.
func (p *tune) start(u ggui.UI) {
	if !u.Peek(p.on) || p.held || p.m.sounds[p.file.ID] != p {
		return
	}
	src, err := sound.OpenFile(p.data)
	if err != nil {
		p.fail(u, err)
		return
	}
	if sized, ok := src.(ggau.Sized); ok {
		if n, known := sized.Frames(); known && n > 0 {
			u.Set(p.length, time.Duration(float64(n)/float64(src.Format().SampleRate)*float64(time.Second)))
		}
	}
	p.rate = 1
	if p.voice {
		p.rate = u.Peek(p.m.VoiceSpeed)
	}
	p.drop()
	level := amplitude(u.Peek(p.m.mediaLevel()))
	engine := playEngine()
	engine.SetOutput(u.Peek(p.m.Sound).Speaker)
	player := engine.NewPlayer(sound.AtSpeed(src, p.rate), ggau.WithVolume(level), ggau.WithMuted(u.Peek(p.muted)))
	p.player = player
	if at := u.Peek(p.at); at > 0 {
		if err := player.Seek(p.played(at)); err != nil {
			u.Set(p.at, 0) // it can only be played from its start
		}
	}
	player.Play()
	ctx, cancel := context.WithCancel(context.Background())
	p.stop = cancel
	go func() {
		tick := time.NewTicker(soundTick)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-player.Done():
				p.m.port.Post(func(u ggui.UI) { p.ended(u, player) })
				return
			case <-tick.C:
				p.m.port.Post(func(u ggui.UI) {
					if p.player == player {
						u.Set(p.at, time.Duration(float64(player.Position())*p.rate))
					}
				})
			}
		}
	}()
}

// played is a place in the sound as the player counts it, which plays it at
// some speed.
func (p *tune) played(at time.Duration) time.Duration {
	return time.Duration(float64(at) / p.rate)
}

// ended is called when a player is done.
func (p *tune) ended(u ggui.UI, player *ggau.Player) {
	if p.player != player {
		return
	}
	if err := player.Err(); err != nil && !errors.Is(err, io.EOF) {
		p.fail(u, err)
		return
	}
	u.Set(p.at, u.Peek(p.length))
	p.pause(u)
	rest := time.Duration(0)
	if p.voice {
		rest = soundRest
	}
	time.AfterFunc(rest, func() {
		p.m.port.Post(func(u ggui.UI) {
			if !u.Peek(p.on) && !p.held && u.Peek(p.at) == u.Peek(p.length) {
				u.Set(p.at, 0)
				u.Set(p.begun, false)
			}
		})
	})
}

// move goes to a place in the sound, a share of it from 0 to 1. While that
// is held it is not heard.
func (p *tune) move(u ggui.UI, share float64) {
	if length := u.Peek(p.length); length > 0 {
		u.Set(p.at, time.Duration(min(max(share, 0), 1)*float64(length)))
		u.Set(p.begun, true)
	}
}

func (p *tune) hold(ggui.UI) {
	p.held = true
	p.drop()
}

func (p *tune) release(u ggui.UI) {
	if p.held = false; u.Peek(p.on) {
		p.load(u, p.start)
	}
}

// sound has the player as loud as chosen.
func (p *tune) sound(u ggui.UI) {
	if p.player != nil {
		p.player.SetMuted(u.Peek(p.muted))
		p.player.SetVolume(amplitude(u.Peek(p.m.mediaLevel())))
	}
}

// faster goes to the next of the speeds of voice messages.
func (p *tune) faster(u ggui.UI) {
	now, next := u.Peek(p.m.VoiceSpeed), speeds[0]
	for i, v := range speeds {
		if v == now {
			next = speeds[(i+1)%len(speeds)]
		}
	}
	u.Set(p.m.VoiceSpeed, next)
	for _, o := range p.m.sounds {
		if o.voice && o.player != nil {
			o.start(u)
		}
	}
}

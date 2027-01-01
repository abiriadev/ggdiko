// Package video plays the video files of messages: from a server, as they
// arrive, with their sound, in a picture that ggui shows.
//
// Nothing of it runs on the UI thread. A player has a goroutine that reads,
// decodes and makes the pictures as small as they are shown, and another
// that shows each at its time.
package video

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ggstaxx/ggau"
	"github.com/ggstaxx/ggvd"
	"github.com/ggstaxx/ggvd/auto"
	"github.com/ggstaxx/ggvd/demux"
	"github.com/ggstaxx/ggvd/videoview"

	"github.com/abiriadev/ggdiko/internal/sound"
)

// ErrFormat is of a file that is no video, or one in a format that nothing
// here decodes.
var ErrFormat = errors.New("not a video that can be played")

// File is a file to play. ReadAt fails after Close, also one that waits.
type File interface {
	io.ReaderAt
	io.Closer
	Size() int64
}

// Status is what a player does.
type Status uint8

const (
	// Loading is before the first picture.
	Loading Status = iota
	Playing
	Paused
	Ended
	// Failed is the end of a player, for the reason in State.Err.
	Failed
)

// State is where a player is.
type State struct {
	Status Status
	// Waiting says that it would play, and waits for more of the file.
	Waiting bool
	// At is the place in the video, and Length how long that is, or 0 when
	// it is not known.
	At, Length time.Duration
	// Loaded is how much of the file is here, from 0 to 1.
	Loaded float64
	// Width and Height are the size of the pictures as they are to be
	// shown, whatever they are made smaller to.
	Width, Height int
	// Sound says that the video has sound that can be heard.
	Sound bool
	Err   error
}

// Options are the settings of a player.
type Options struct {
	// Engine plays the sound. Without it there is none.
	Engine func() *ggau.Engine
	// Volume is how loud it is, and Rate how fast, or 0 for as it is.
	Volume float64
	Muted  bool
	Rate   float64
	// From is where to begin, and Paused to stay there.
	From   time.Duration
	Paused bool
	// Loop begins anew at the end, for ever.
	Loop bool
	// Width and Height are the size in pixels that the video is shown in
	// at most, or 0 for as large as it is. See Fit.
	Width, Height int
	// Changed is called after the state has changed, from any goroutine. A
	// player that loops does not call it for the place alone.
	Changed func()
}

// Player plays one file.
type Player struct {
	// Picture shows the video.
	Picture *videoview.Video

	o      Options
	ctx    context.Context
	cancel context.CancelFunc
	// wake tells the player that want has changed.
	wake chan struct{}
	done chan struct{}
	room atomic.Uint64 // the width and the height it is shown in

	mu    sync.Mutex
	state State
	want  want
}

// want is what the player is asked for.
type want struct {
	playing bool
	rate    float64
	volume  float64
	muted   bool
	// seek is where to go, if it is 0 or more.
	seek time.Duration
}

const (
	// early is how many pictures are decoded before their time.
	early = 4
	// beat is how often the place in the video is told.
	beat = 33 * time.Millisecond
	// patience is how long the last picture may stay before the player
	// waits, and with it the sound.
	patience = 250 * time.Millisecond
	// deaf is how long a sound may not move before the video goes on
	// without it, as where there is nothing to hear it with.
	deaf = 1500 * time.Millisecond
)

// Open plays the file that open gives. The player ends with ctx, or when it
// is closed.
func Open(ctx context.Context, open func(context.Context) (File, error), o Options) *Player {
	if o.Rate <= 0 {
		o.Rate = 1
	}
	ctx, cancel := context.WithCancel(ctx)
	p := &Player{
		Picture: videoview.New(), o: o, ctx: ctx, cancel: cancel,
		wake: make(chan struct{}, 1), done: make(chan struct{}),
		want: want{playing: !o.Paused, rate: o.Rate, volume: o.Volume, muted: o.Muted, seek: max(o.From, 0)},
	}
	p.Fit(o.Width, o.Height)
	go func() {
		defer close(p.done)
		defer cancel()
		if err := p.run(open); err != nil && ctx.Err() == nil {
			p.tell(func(s *State) { s.Status, s.Waiting, s.Err = Failed, false, err })
		}
	}()
	return p
}

// State is where the player is now.
func (p *Player) State() State {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.state
}

// tell changes the state.
func (p *Player) tell(change func(*State)) {
	p.mu.Lock()
	was := p.state
	change(&p.state)
	now := p.state
	p.mu.Unlock()
	if p.o.Loop {
		was.At, was.Loaded = now.At, now.Loaded
	}
	if was != now && p.o.Changed != nil {
		p.o.Changed()
	}
}

func (p *Player) ask(change func(*want)) {
	p.mu.Lock()
	change(&p.want)
	p.mu.Unlock()
	select {
	case p.wake <- struct{}{}:
	default:
	}
}

// Play plays on, or from the start after the end.
func (p *Player) Play() { p.ask(func(w *want) { w.playing = true }) }

// Pause holds the video where it is.
func (p *Player) Pause() { p.ask(func(w *want) { w.playing = false }) }

// Seek goes to a place in the video.
func (p *Player) Seek(at time.Duration) { p.ask(func(w *want) { w.seek = max(at, 0) }) }

// SetRate plays the video that much as fast as it is.
func (p *Player) SetRate(rate float64) { p.ask(func(w *want) { w.rate = rate }) }

// SetVolume sets how loud the video is, from 0 to 1, and whether it is heard
// at all.
func (p *Player) SetVolume(volume float64, muted bool) {
	p.ask(func(w *want) { w.volume, w.muted = volume, muted })
}

// Fit tells the size in pixels that the video is shown in. Pictures that
// are larger are made smaller before they come to the UI thread, which
// takes them to the GPU.
func (p *Player) Fit(width, height int) {
	p.room.Store(uint64(uint32(max(width, 0)))<<32 | uint64(uint32(max(height, 0))))
}

// Close ends the player, and returns at once. Picture keeps what it shows.
func (p *Player) Close() { p.cancel() }

// Done is closed when nothing of the player runs any more.
func (p *Player) Done() <-chan struct{} { return p.done }

// clock tells the time of the video: that of its sound while there is one,
// and that of the machine otherwise.
type clock struct {
	at      time.Duration // where it stood at since
	since   time.Time
	rate    float64
	running bool
	// sound is the player of the sound, or nil. heard is whether the clock
	// goes by it now, moved when it was seen to move last, and place where
	// it was then.
	sound *ggau.Player
	heard bool
	moved time.Time
	place time.Duration
}

func (c *clock) now() time.Duration {
	if !c.running {
		return c.at
	}
	if c.heard {
		return max(time.Duration(float64(c.sound.Position())*c.rate), c.at)
	}
	return c.at + time.Duration(float64(time.Since(c.since))*c.rate)
}

// stop holds the clock.
func (c *clock) stop() {
	c.at = c.now()
	c.running = false
	if c.sound != nil {
		c.sound.Pause()
	}
}

// start lets the clock go on from where it is.
func (c *clock) start() {
	c.since, c.running = time.Now(), true
	c.heard = false
	if c.sound == nil {
		return
	}
	if length, known := c.sound.Duration(); known && time.Duration(float64(length)*c.rate) <= c.at || c.sound.Err() != nil {
		return // the sound is over before the pictures are
	}
	c.sound.Play()
	c.heard, c.moved, c.place = true, c.since, c.sound.Position()
}

// seek holds the clock at a place.
func (c *clock) seek(to time.Duration) {
	c.running, c.at = false, to
	if c.sound != nil {
		c.sound.Pause()
		if err := c.sound.Seek(time.Duration(float64(to) / c.rate)); err != nil {
			c.drop()
		}
	}
}

// drop goes on without the sound.
func (c *clock) drop() {
	c.at = c.now()
	c.since, c.heard = time.Now(), false
	if c.sound != nil {
		go c.sound.Close()
		c.sound = nil
	}
}

// check finds whether the sound has ended, or does not play at all.
func (c *clock) check() {
	if !c.running || !c.heard {
		return
	}
	select {
	case <-c.sound.Done():
		if c.sound.Err() != nil {
			c.drop()
			return
		}
		c.at = c.now()
		c.since, c.heard = time.Now(), false
		return
	default:
	}
	if at := c.sound.Position(); at != c.place {
		c.place, c.moved = at, time.Now()
	} else if time.Since(c.moved) > deaf {
		c.drop()
	}
}

// picture is a picture that is ready to be shown.
type picture struct {
	frame *ggvd.Frame
	at    time.Duration
}

// reel is the decoding of a file from some place on.
type reel struct {
	cancel context.CancelFunc
	out    chan picture
	err    error // once out is closed
}

func (r *reel) end() {
	r.cancel()
	for p := range r.out {
		p.frame.Release()
	}
}

// run plays the file. It returns when the player is closed, or with the
// reason why it cannot be played.
func (p *Player) run(open func(context.Context) (File, error)) error {
	in, err := open(p.ctx)
	if err != nil {
		return err
	}
	defer in.Close()
	stop := context.AfterFunc(p.ctx, func() { in.Close() })
	defer stop()
	file, err := demux.Open(in, in.Size())
	if errors.Is(err, demux.ErrFormat) {
		return fmt.Errorf("%w: %w", ErrFormat, err)
	}
	if err != nil {
		return err
	}
	track, ok := file.First(demux.Video)
	codec, known := track.VideoCodec()
	if !ok || !known {
		return fmt.Errorf("%w: %q", ErrFormat, track.Codec)
	}
	length := file.Duration()
	width, height := track.Width, track.Height
	if track.Rotation%180 != 0 {
		width, height = height, width
	}

	p.mu.Lock()
	now := p.want
	p.want.seek = -1
	p.mu.Unlock()
	if length > 0 {
		now.seek = min(now.seek, length)
	}
	c := &clock{rate: now.rate, at: now.seek}
	defer func() {
		if c.sound != nil {
			c.sound.Close()
		}
	}()
	// listen has the sound ready at the rate of the clock.
	listen := func() {
		if c.sound != nil {
			c.sound.Close()
			c.sound = nil
		}
		if p.o.Engine == nil || p.o.Loop {
			return
		}
		src, err := soundOf(in, in.Size(), file)
		if err != nil {
			return // it plays in silence
		}
		c.sound = p.o.Engine().NewPlayer(sound.AtSpeed(src, c.rate), ggau.WithVolume(now.volume), ggau.WithMuted(now.muted))
	}
	listen()
	c.seek(now.seek)
	p.tell(func(s *State) {
		s.Width, s.Height, s.Length, s.At, s.Sound = width, height, length, now.seek, c.sound != nil
		s.Loaded = loaded(in)
	})

	play := func(from time.Duration) *reel {
		ctx, cancel := context.WithCancel(p.ctx)
		r := &reel{cancel: cancel, out: make(chan picture, early-1)}
		go func() {
			defer close(r.out)
			r.err = p.decode(ctx, file, track, codec, from, r.out)
		}()
		return r
	}
	r := play(now.seek)
	defer func() { r.end() }()

	var (
		next   picture // what is to be shown next
		over   bool    // no more pictures come
		first  = true  // the first picture since a seek is still to be shown
		ended  bool
		shown  = now.seek // the time of the picture that is shown
		status = func() Status {
			switch {
			case ended:
				return Ended
			case now.playing:
				return Playing
			}
			return Paused
		}
	)
	defer func() {
		if next.frame != nil {
			next.frame.Release()
		}
	}()
	show := func() error {
		err := p.Picture.Show(next.frame)
		next.frame.Release()
		shown = next.at
		next = picture{}
		return err
	}
	seek := func(to time.Duration) {
		r.end()
		if next.frame != nil {
			next.frame.Release()
			next = picture{}
		}
		if length > 0 {
			to = min(to, length)
		}
		c.seek(to)
		over, first, ended, shown = false, true, false, to
		r = play(to)
	}
	timer := time.NewTimer(beat)
	defer timer.Stop()
	for {
		// What is due is done, until there is something to wait for.
		c.check()
		at, wait, waiting := c.now(), beat, false
		switch {
		case first && next.frame != nil:
			if err := show(); err != nil {
				return err
			}
			first = false
			if now.playing {
				c.start()
			}
			continue
		case first && over:
			// A seek to the end: what is there stays.
			first = false
			if now.playing {
				c.start()
			}
			continue
		case first:
			waiting = now.playing
		case c.running && next.frame != nil:
			if due := next.at - at; due <= 0 {
				// One that is late for the one after it is left out.
				if due < -beat && !over {
					select {
					case after, ok := <-r.out:
						if !ok {
							over = true
						} else {
							next.frame.Release()
							next = after
							continue
						}
					default:
					}
				}
				if err := show(); err != nil {
					return err
				}
				continue
			} else {
				wait = min(wait, time.Duration(float64(due)/c.rate))
			}
		case over && next.frame == nil && r.err != nil:
			return r.err
		case c.running && over:
			if at >= length {
				c.stop()
				c.at, ended, now.playing = length, true, false
				if length == 0 {
					c.at, length = shown, shown
				}
				p.mu.Lock()
				p.want.playing = false
				p.mu.Unlock()
				continue
			}
		case c.running && at > shown+patience:
			// The pictures do not come as fast as they are shown.
			c.stop()
			waiting = true
		case now.playing && !c.running && !ended:
			if next.frame != nil || over {
				c.start()
				continue
			}
			waiting = true
		}
		p.tell(func(s *State) {
			s.At, s.Waiting, s.Length, s.Loaded, s.Sound = at, waiting, length, loaded(in), c.sound != nil
			if !first || s.Status != Loading {
				s.Status = status()
			}
		})

		out := r.out
		if next.frame != nil || over {
			out = nil
		}
		timer.Reset(wait)
		tick := timer.C
		if !c.running && !waiting {
			tick = nil
		}
		select {
		case <-p.ctx.Done():
			return nil
		case <-tick:
		case got, ok := <-out:
			if next = got; !ok {
				if over = true; r.err != nil && first {
					return r.err
				}
			}
		case <-p.wake:
			p.mu.Lock()
			was := now
			now = p.want
			p.want.seek = -1
			p.mu.Unlock()
			if c.sound != nil && (now.volume != was.volume || now.muted != was.muted) {
				c.sound.SetVolume(now.volume)
				c.sound.SetMuted(now.muted)
			}
			if now.rate != was.rate && now.rate > 0 {
				at := c.now()
				c.stop()
				c.rate = now.rate
				listen()
				c.seek(at)
				if now.playing && !first {
					c.start()
				}
			}
			switch {
			case now.seek >= 0:
				if length > 0 && now.seek >= length && !now.playing {
					// It stays what it was: the end, or a pause there.
					seek(length)
					break
				}
				seek(now.seek)
			case now.playing && ended:
				seek(0)
			case now.playing && !c.running && !first:
				c.start()
			case !now.playing && c.running:
				c.stop()
			}
		}
	}
}

// loaded is how much of a file is here.
func loaded(f File) float64 {
	if r, ok := f.(interface{ Loaded() float64 }); ok {
		return r.Loaded()
	}
	return 1
}

// decode puts out the pictures of a track, from the one that is shown at a
// place on.
func (p *Player) decode(ctx context.Context, file *demux.File, track demux.Track, codec ggvd.Codec, from time.Duration, out chan<- picture) error {
	dec, err := auto.NewDecoder(codec, auto.DecoderOptions{Reorder: track.Reorder, MaxWidth: 4096, MaxHeight: 4096})
	if err != nil {
		return err
	}
	defer dec.Close()
	in := file.Reader(track.ID)
	if err := in.Seek(from); err != nil {
		return err
	}
	var (
		pool, turned ggvd.Pool
		shift, last  time.Duration
		count        int
		// before is the last picture that is not after from.
		before *ggvd.Frame
	)
	defer func() {
		if before != nil {
			before.Release()
		}
	}()
	// put makes a picture as large as it is shown, and sends it.
	put := func(f *ggvd.Frame) error {
		defer f.Release()
		w, h := p.size(f.Width, f.Height, track.Rotation)
		made := pool.Get(f.Format, w, h)
		if err := ggvd.Scale(made, f); err != nil {
			made.Release()
			return err
		}
		if track.Rotation != 0 {
			if track.Rotation != 180 {
				w, h = h, w
			}
			t := turned.Get(f.Format, w, h)
			err := ggvd.Turn(t, made, track.Rotation)
			made.Release()
			if err != nil {
				t.Release()
				return err
			}
			made = t
		}
		count++
		select {
		case out <- picture{made, f.PTS + shift}:
			return nil
		case <-ctx.Done():
			made.Release()
			return ctx.Err()
		}
	}
	take := func(f *ggvd.Frame) error {
		last = max(last, f.PTS)
		if count == 0 && shift == 0 {
			if f.PTS <= from {
				if before != nil {
					before.Release()
				}
				before = f
				return nil
			}
			if before != nil {
				b := before
				before = nil
				if err := put(b); err != nil {
					f.Release()
					return err
				}
			}
		}
		return put(f)
	}
	refused := 0
	for ctx.Err() == nil {
		packet, err := in.Next()
		if errors.Is(err, io.EOF) {
			if late, ok := dec.(ggvd.Flusher); ok {
				for {
					f, err := late.Flush()
					if err != nil || f == nil {
						break
					}
					if err := take(f); err != nil {
						return err
					}
				}
			}
			if before != nil {
				b := before
				before = nil
				if err := put(b); err != nil {
					return err
				}
			}
			if !p.o.Loop || count == 0 {
				if count == 0 && refused > 0 {
					return fmt.Errorf("%w: none of its pictures is decoded", ErrFormat)
				}
				return nil
			}
			shift += max(file.Duration(), last+time.Millisecond)
			if err := in.Seek(0); err != nil {
				return err
			}
			continue
		}
		if err != nil {
			return err
		}
		f, err := dec.Decode(packet)
		if errors.Is(err, ggvd.ErrKeyFrameNeeded) {
			// What is damaged is left out.
			refused++
			continue
		}
		if err != nil {
			return fmt.Errorf("%w: %w", ErrFormat, err)
		}
		if f == nil {
			continue
		}
		if err := take(f); err != nil {
			return err
		}
	}
	return ctx.Err()
}

// size is how large a picture of w by h pixels is made before it is turned.
func (p *Player) size(w, h, rotation int) (int, int) {
	room := p.room.Load()
	rw, rh := int(room>>32), int(uint32(room))
	if rotation%180 != 0 {
		rw, rh = rh, rw
	}
	if rw == 0 || rh == 0 {
		return w, h
	}
	k := min(float64(rw)/float64(w), float64(rh)/float64(h))
	if k > .9 {
		return w, h // it is not worth it
	}
	return max(int(math.Round(float64(w)*k)), 1), max(int(math.Round(float64(h)*k)), 1)
}

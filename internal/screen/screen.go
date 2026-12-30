// Package screen is the screen of a call: it captures and encodes the one
// that is shared, and decodes and shows the ones that are watched. The
// work is ggvd's; the network is not here.
package screen

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"sync"
	"time"

	"github.com/ggstaxx/ggvd"
	"github.com/ggstaxx/ggvd/auto"
	"github.com/ggstaxx/ggvd/portal"
	"github.com/ggstaxx/ggvd/sckit"
	"github.com/ggstaxx/ggvd/videoview"
	"github.com/ggstaxx/ggvd/wgc"
	"github.com/ggstaxx/ggvd/wlcapture"
)

// ErrCancelled says that the user was asked what to share and chose
// nothing.
var ErrCancelled = portal.ErrCancelled

// Pick opens what to share. On Linux the desktop asks the user which
// screen or window; elsewhere it is the main display.
func Pick(ctx context.Context) (ggvd.Source, error) {
	switch runtime.GOOS {
	case "darwin":
		return sckit.Open(sckit.Options{Cursor: true, FrameRate: Rate})
	case "windows":
		return wgc.Open(wgc.Options{Cursor: true})
	}
	src, err := portal.Open(ctx, portal.Options{Cursor: true})
	if err == nil || !errors.Is(err, ggvd.ErrUnavailable) {
		return src, err
	}
	// A desktop without the dialog: the first output of the compositor.
	out, other := wlcapture.Open(wlcapture.Options{Cursor: true})
	if other != nil {
		return nil, fmt.Errorf("%w; %w", err, other)
	}
	return out, nil
}

const (
	// Rate is the most pictures a second that are sent.
	Rate = 30
	// most is the most bits a second.
	most = 6_000_000
	// still is how long a screen on which nothing moves goes without a
	// picture sent.
	still = time.Second
	// previewEvery is how often the one who shares is shown what.
	previewEvery = 200 * time.Millisecond
)

// ShareConfig is what a Share is made with.
type ShareConfig struct {
	// Source is what is shared. The Share closes it.
	Source ggvd.Source
	// Size is called before the first picture, and when the size of the
	// pictures changes, as that of a window does.
	Size func(width, height int)
	// Send takes one picture: H.264, each unit after a start code, to be
	// shown at the timestamp, in 1/90000 of a second. It reports whether
	// the picture went out: after one that did not, the next is a key
	// picture.
	Send func(timestamp uint32, data []byte, key bool) bool
	// Preview is called a few times a second with the picture of what is
	// shared, to show to the one who shares. The frame is not its to
	// keep.
	Preview func(frame *ggvd.Frame)
}

// Share is a screen being shared.
type Share struct {
	cfg  ShareConfig
	stop context.CancelFunc
	done chan struct{}

	mu    sync.Mutex
	err   error
	last  *ggvd.Frame // the picture of the screen now, the Share's own
	fresh bool        // it was not sent yet
	key   bool        // the next picture is to be a key picture
}

// Start begins to share.
func Start(cfg ShareConfig) *Share {
	ctx, stop := context.WithCancel(context.Background())
	s := &Share{cfg: cfg, stop: stop, done: make(chan struct{})}
	got := make(chan struct{}, 1)
	go s.capture(ctx, got)
	go s.encode(ctx, got)
	return s
}

// Done is closed when the sharing has ended, and Err says why if it was
// not Close.
func (s *Share) Done() <-chan struct{} { return s.done }

func (s *Share) Err() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.err
}

// Close ends the sharing.
func (s *Share) Close() {
	s.stop()
	<-s.done
}

// KeyFrame has the next picture be one that needs none before it.
func (s *Share) KeyFrame() {
	s.mu.Lock()
	s.key = true
	s.mu.Unlock()
}

func (s *Share) fail(err error) {
	s.mu.Lock()
	if s.err == nil {
		s.err = err
	}
	s.mu.Unlock()
	s.stop()
}

// capture keeps the picture of the screen as it is now.
func (s *Share) capture(ctx context.Context, got chan<- struct{}) {
	for {
		frame, err := s.cfg.Source.ReadFrame(ctx)
		if err != nil {
			if ctx.Err() == nil {
				s.fail(err)
			}
			return
		}
		s.mu.Lock()
		last, err := kept(s.last, frame)
		if err == nil {
			s.last, s.fresh = last, true
		}
		s.mu.Unlock()
		frame.Release()
		if err != nil {
			s.fail(err)
			return
		}
		select {
		case got <- struct{}{}:
		default:
		}
	}
}

// kept copies a frame into one of the Share's own, of even width and
// height as encoders want, which is into if that fits.
func kept(into, frame *ggvd.Frame) (*ggvd.Frame, error) {
	if !frame.InMemory() || !frame.Format.IsRGB() {
		rgb := ggvd.NewFrame(ggvd.FormatBGRX, frame.Width, frame.Height)
		if err := ggvd.Convert(rgb, frame); err != nil {
			return nil, err
		}
		frame = rgb
	}
	width, height := frame.Width&^1, frame.Height&^1
	if width == 0 || height == 0 {
		return nil, fmt.Errorf("screen: a picture of %dx%d", frame.Width, frame.Height)
	}
	if into == nil || into.Width != width || into.Height != height || into.Format != frame.Format {
		into = ggvd.NewFrame(frame.Format, width, height)
	}
	from, to := frame.Planes[0], into.Planes[0]
	for y := range height {
		copy(to.Data[y*to.Stride:][:4*width], from.Data[y*from.Stride:])
	}
	into.PTS, into.Color = frame.PTS, frame.Color
	return into, nil
}

// encode sends the picture of the screen when it has changed, and now
// and then while it has not.
func (s *Share) encode(ctx context.Context, got <-chan struct{}) {
	defer close(s.done)
	defer s.cfg.Source.Close()
	var enc ggvd.Encoder
	defer func() {
		if enc != nil {
			enc.Close()
		}
	}()
	var width, height int
	var sent, shown time.Time
	began := time.Now()
	tick := time.NewTicker(time.Second / Rate)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		s.mu.Lock()
		frame, key := s.last, s.key
		due := frame != nil && (s.fresh || key || time.Since(sent) >= still)
		if !due {
			s.mu.Unlock()
			if frame == nil {
				// Nothing was captured yet: wait for the first.
				select {
				case <-ctx.Done():
					return
				case <-got:
				}
			}
			continue
		}
		s.fresh, s.key = false, false
		if frame.Width != width || frame.Height != height {
			if enc != nil {
				enc.Close()
			}
			width, height = frame.Width, frame.Height
			var err error
			enc, err = auto.NewEncoder(ggvd.EncoderConfig{
				Width: width, Height: height, FrameRate: Rate, Content: ggvd.ContentScreen,
				Bitrate: min(most, ggvd.DefaultBitrate(width, height, Rate)),
			})
			if err != nil {
				s.mu.Unlock()
				s.fail(err)
				return
			}
			if s.cfg.Size != nil {
				s.cfg.Size(width, height)
			}
		} else if key {
			enc.ForceKeyFrame()
		}
		// The frame is the Share's, and capture writes it under the lock:
		// it is held while the encoder reads.
		packet, err := enc.Encode(frame)
		if s.cfg.Preview != nil && time.Since(shown) >= previewEvery {
			shown = time.Now()
			s.cfg.Preview(frame)
		}
		s.mu.Unlock()
		if err != nil {
			s.fail(err)
			return
		}
		if len(packet.Data) == 0 {
			continue
		}
		sent = time.Now()
		stamp := uint32(sent.Sub(began) * 90000 / time.Second)
		if !s.cfg.Send(stamp, packet.Data, packet.Key) {
			s.KeyFrame()
		}
	}
}

// Viewer decodes the pictures of one screen that is watched, and shows
// them.
type Viewer struct {
	// Video is where the pictures show.
	Video *videoview.Video

	ask  func()
	in   chan picture
	stop chan struct{}
	done chan struct{}
}

type picture struct {
	data []byte
	key  bool
}

// NewViewer makes a viewer. ask is called when it needs a key picture:
// one was lost, or could not be decoded.
func NewViewer(ask func()) (*Viewer, error) {
	dec, err := auto.NewDecoder(ggvd.H264, auto.DecoderOptions{})
	if err != nil {
		return nil, err
	}
	v := &Viewer{
		Video: videoview.New(), ask: ask,
		in: make(chan picture, 2*Rate), stop: make(chan struct{}), done: make(chan struct{}),
	}
	go v.run(dec)
	return v, nil
}

// Show takes the next picture: H.264, each unit after a start code. The
// data is the viewer's to keep. It does not wait: a viewer that cannot
// keep up drops pictures, and asks for a key picture to go on from.
func (v *Viewer) Show(data []byte, key bool) {
	select {
	case v.in <- picture{data, key}:
	default:
		// Behind by two seconds: start over from a key picture.
		for {
			select {
			case <-v.in:
				continue
			default:
			}
			break
		}
		v.in <- picture{nil, false}
	}
}

// Close ends the viewer.
func (v *Viewer) Close() {
	close(v.stop)
	<-v.done
}

func (v *Viewer) run(dec ggvd.Decoder) {
	defer close(v.done)
	defer dec.Close()
	waiting := true // for a key picture
	var asked time.Time
	ask := func() {
		waiting = true
		if time.Since(asked) > time.Second {
			asked = time.Now()
			v.ask()
		}
	}
	for {
		var p picture
		select {
		case <-v.stop:
			return
		case p = <-v.in:
		}
		if p.data == nil || waiting && !p.key {
			ask()
			continue
		}
		frame, err := dec.Decode(ggvd.Packet{Data: p.data, Key: p.key})
		if err != nil {
			ask()
			continue
		}
		waiting = false
		if frame != nil {
			v.Video.Show(frame)
			frame.Release()
		}
	}
}

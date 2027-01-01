package sound

import (
	"context"
	"errors"
	"io"
	"math"

	"github.com/ggstaxx/ggau"
)

// AtSpeed is src played rate times as fast, at the pitch it has. Its frames
// are counted as they are played: one of src is at rate times less.
func AtSpeed(src ggau.Source, rate float64) ggau.Source {
	if rate == 1 {
		return src
	}
	hop := src.Format().SampleRate / 50
	return &speedy{src: src, rate: rate, channels: src.Format().Channels, hop: hop, reach: hop / 2}
}

// speedy puts out pieces of its source, a hop of frames each, taken further
// apart or closer together than they are put out. Each begins where the
// source is most like what would have followed the piece before, within
// reach of its place, and fades in over that.
type speedy struct {
	src        ggau.Source
	rate       float64
	channels   int
	hop, reach int

	// in holds the frames of the source from base on, and ended is whether
	// those are its last.
	in    []float32
	base  int
	ended bool
	// at is where in the source the next piece belongs, and follow where
	// the last one ended. begun is whether there was one.
	at     float64
	follow int
	begun  bool
	// out is what is made and not yet read.
	out, buf []float32
}

// Format implements ggau.Source.
func (s *speedy) Format() ggau.Format { return s.src.Format() }

// Frames implements ggau.Sized.
func (s *speedy) Frames() (int64, bool) {
	if sized, ok := s.src.(ggau.Sized); ok {
		n, known := sized.Frames()
		return int64(math.Ceil(float64(n) / s.rate)), known
	}
	return 0, false
}

// CanSeek implements ggau.Seeker.
func (s *speedy) CanSeek() bool {
	seeker, ok := s.src.(ggau.Seeker)
	return ok && seeker.CanSeek()
}

// SeekFrame implements ggau.Seeker.
func (s *speedy) SeekFrame(ctx context.Context, frame int64) error {
	seeker, ok := s.src.(ggau.Seeker)
	if !ok {
		return errors.ErrUnsupported
	}
	to := int64(float64(frame) * s.rate)
	if err := seeker.SeekFrame(ctx, to); err != nil {
		return err
	}
	s.in, s.out, s.ended, s.begun = s.in[:0], nil, false, false
	s.base, s.at = int(to), float64(to)
	return nil
}

// ReadFrames implements ggau.Source.
func (s *speedy) ReadFrames(ctx context.Context, dst []float32) (int, error) {
	n := 0
	for n < len(dst) {
		if len(s.out) == 0 {
			if err := s.step(ctx); err != nil {
				return n / s.channels, err
			}
		}
		took := copy(dst[n:], s.out)
		s.out, n = s.out[took:], n+took
	}
	return n / s.channels, nil
}

// step makes the next piece.
func (s *speedy) step(ctx context.Context) error {
	want := int(s.at)
	if err := s.fill(ctx, max(want+s.reach, s.follow)+s.hop); err != nil {
		return err
	}
	if s.ended && want >= s.base+len(s.in)/s.channels {
		return io.EOF
	}
	from := want
	if s.begun {
		from = s.best(want)
	}
	if s.buf == nil {
		s.buf = make([]float32, s.hop*s.channels)
	}
	for i := range s.hop {
		share := float32(1)
		if s.begun {
			share = float32(.5 - .5*math.Cos(math.Pi*(float64(i)+.5)/float64(s.hop)))
		}
		for c := range s.channels {
			v := s.sample(from+i, c) * share
			if share < 1 {
				v += s.sample(s.follow+i, c) * (1 - share)
			}
			s.buf[i*s.channels+c] = v
		}
	}
	s.out, s.begun = s.buf, true
	s.follow = from + s.hop
	s.at += float64(s.hop) * s.rate
	// What is behind all that can still be asked for is let go.
	if keep := min(s.follow, int(s.at)-s.reach) - s.base; keep > 8*s.hop {
		keep = min(keep, len(s.in)/s.channels)
		s.in = append(s.in[:0], s.in[keep*s.channels:]...)
		s.base += keep
	}
	return nil
}

// best is where within reach of want the source is most like what follows
// the last piece.
func (s *speedy) best(want int) int {
	const skip = 4 // enough to tell, at a quarter of the work each way
	best, most := want, math.Inf(-1)
	for d := -s.reach; d <= s.reach; d += skip {
		if want+d < s.base {
			continue
		}
		like, power := 0.0, 1e-9
		for i := 0; i < s.hop; i += skip {
			a, b := float64(s.sample(want+d+i, 0)), float64(s.sample(s.follow+i, 0))
			like += a * b
			power += a * a
		}
		if like /= math.Sqrt(power); like > most {
			best, most = want+d, like
		}
	}
	return best
}

// sample is one of the source at a frame, silent outside of it.
func (s *speedy) sample(frame, channel int) float32 {
	if i := (frame-s.base)*s.channels + channel; i >= 0 && i < len(s.in) {
		return s.in[i]
	}
	return 0
}

// fill reads the source until it has the frames before end.
func (s *speedy) fill(ctx context.Context, end int) error {
	for !s.ended && s.base+len(s.in)/s.channels < end {
		at := len(s.in)
		s.in = append(s.in, make([]float32, 2*s.hop*s.channels)...)
		n, err := s.src.ReadFrames(ctx, s.in[at:])
		s.in = s.in[:at+n*s.channels]
		if errors.Is(err, io.EOF) {
			s.ended = true
		} else if err != nil {
			return err
		}
	}
	return nil
}

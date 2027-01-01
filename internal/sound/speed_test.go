package sound

import (
	"context"
	"errors"
	"io"
	"math"
	"testing"

	"github.com/ggstaxx/ggau"
)

// tone is a second of a sine of 440 Hz.
func tone(t *testing.T) ggau.Source {
	t.Helper()
	samples := make([]float32, 48000)
	for i := range samples {
		samples[i] = float32(math.Sin(2 * math.Pi * 440 * float64(i) / 48000))
	}
	clip, err := ggau.NewClip(samples, ggau.Format{SampleRate: 48000, Channels: 1})
	if err != nil {
		t.Fatal(err)
	}
	return clip.Source()
}

func readAll(t *testing.T, src ggau.Source) []float32 {
	t.Helper()
	var all []float32
	buf := make([]float32, 700)
	for {
		n, err := src.ReadFrames(context.Background(), buf)
		all = append(all, buf[:n]...)
		if errors.Is(err, io.EOF) {
			return all
		} else if err != nil {
			t.Fatal(err)
		}
	}
}

// A sound at another speed is that much shorter or longer, as loud, and of
// the same pitch.
func TestAtSpeed(t *testing.T) {
	for _, rate := range []float64{.75, 1, 1.5, 2} {
		got := readAll(t, AtSpeed(tone(t), rate))
		if want := 48000 / rate; math.Abs(float64(len(got))-want) > 1000 {
			t.Errorf("at %v: %d frames, want about %v", rate, len(got), want)
		}
		crossed, power := 0, 0.0
		part := got[4800:24000]
		for i := 1; i < len(part); i++ {
			if part[i-1] < 0 && part[i] >= 0 {
				crossed++
			}
			power += float64(part[i] * part[i])
		}
		if hz := float64(crossed) / .4; math.Abs(hz-440) > 8 {
			t.Errorf("at %v: %v Hz, want 440", rate, hz)
		}
		if loud := math.Sqrt(power / float64(len(part))); math.Abs(loud-math.Sqrt2/2) > .05 {
			t.Errorf("at %v: as loud as %v", rate, loud)
		}
	}
}

// Where a sound is moved to is counted as it is played.
func TestAtSpeedSeeks(t *testing.T) {
	src := AtSpeed(tone(t), 2)
	if err := src.(ggau.Seeker).SeekFrame(context.Background(), 12000); err != nil {
		t.Fatal(err)
	}
	if got := len(readAll(t, src)); got < 11000 || got > 13000 {
		t.Errorf("%d frames are left at half of it, want about 12000", got)
	}
}

func TestOpenFile(t *testing.T) {
	if _, err := OpenFile([]byte("hello there")); !errors.Is(err, ErrFormat) {
		t.Errorf("text opens with %v", err)
	}
	if _, err := OpenFile(nil); !errors.Is(err, ErrFormat) {
		t.Errorf("nothing opens with %v", err)
	}
}

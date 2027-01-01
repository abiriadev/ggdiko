package video

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ggstaxx/ggau"
	"github.com/ggstaxx/ggau/ggautest"
	"github.com/ggstaxx/ggvd"
	"github.com/ggstaxx/ggvd/demux"
)

// The files in testdata are two seconds of a picture of 160x120 at 15
// pictures a second, with a tone.

// server serves the files in testdata, and counts what it is asked for.
func server(t *testing.T, parts bool) (base string, asked *atomic.Int64) {
	t.Helper()
	asked = new(atomic.Int64)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		if !parts {
			r.Header.Del("Range")
		}
		http.ServeFile(w, r, "testdata/"+r.URL.Path[1:])
	}))
	t.Cleanup(s.Close)
	return s.URL + "/", asked
}

func opener(url string) func(context.Context) (File, error) {
	return func(ctx context.Context) (File, error) { return Fetch(ctx, http.DefaultClient, url) }
}

// until waits for a state.
func until(t *testing.T, p *Player, what string, is func(State) bool) State {
	t.Helper()
	end := time.Now().Add(20 * time.Second)
	for {
		s := p.State()
		if errors.Is(s.Err, ggvd.ErrUnavailable) {
			t.Skip(s.Err)
		}
		if is(s) {
			return s
		}
		if time.Now().After(end) {
			t.Fatalf("it is not %s: %+v", what, s)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func start(t *testing.T, name string, o Options) *Player {
	t.Helper()
	base, _ := server(t, true)
	p := Open(context.Background(), opener(base+name), o)
	t.Cleanup(func() {
		p.Close()
		select {
		case <-p.Done():
		case <-time.After(10 * time.Second):
			t.Error("the player does not end")
		}
	})
	return p
}

func TestPlayToTheEnd(t *testing.T) {
	for _, name := range []string{"bframes.mp4", "vp8.webm", "vp9.webm"} {
		t.Run(name, func(t *testing.T) {
			p := start(t, name, Options{})
			s := until(t, p, "playing", func(s State) bool { return s.Status == Playing && s.At > 0 })
			if s.Width != 160 || s.Height != 120 || s.Length < 1900*time.Millisecond || s.Length > 2200*time.Millisecond {
				t.Errorf("it is %dx%d, %v long", s.Width, s.Height, s.Length)
			}
			if w, h := p.Picture.Size(); w != 160 || h != 120 {
				t.Errorf("a picture of %dx%d", w, h)
			}
			begun := time.Now()
			s = until(t, p, "ended", func(s State) bool { return s.Status == Ended })
			if s.At != s.Length || time.Since(begun) < time.Second {
				t.Errorf("it ended at %v of %v, %v after it began", s.At, s.Length, time.Since(begun))
			}
			p.Play()
			until(t, p, "playing again", func(s State) bool { return s.Status == Playing && s.At < time.Second })
		})
	}
}

func TestPauseAndSeek(t *testing.T) {
	p := start(t, "bframes.mp4", Options{Paused: true, From: time.Second})
	until(t, p, "paused", func(s State) bool { return s.Status == Paused && s.At == time.Second })
	time.Sleep(100 * time.Millisecond)
	if s := p.State(); s.At != time.Second || s.Waiting {
		t.Errorf("it went on while paused: %+v", s)
	}
	p.Seek(500 * time.Millisecond)
	until(t, p, "at the place sought", func(s State) bool { return s.Status == Paused && s.At == 500*time.Millisecond })
	p.Play()
	until(t, p, "playing", func(s State) bool { return s.Status == Playing && s.At > 600*time.Millisecond })
	p.Pause()
	at := until(t, p, "paused", func(s State) bool { return s.Status == Paused }).At
	p.Seek(time.Hour)
	s := until(t, p, "at the end", func(s State) bool { return s.At == s.Length })
	if at >= s.Length {
		t.Errorf("paused at %v", at)
	}
}

func TestLoopNeverEnds(t *testing.T) {
	p := start(t, "bframes.mp4", Options{Loop: true, Rate: 4})
	until(t, p, "playing", func(s State) bool { return s.At > 0 })
	until(t, p, "beyond its end, and playing", func(s State) bool { return s.At > 2*s.Length && s.Status == Playing })
}

// TestSmaller has pictures made no larger than they are shown.
func TestSmaller(t *testing.T) {
	p := start(t, "vp9.webm", Options{Width: 80, Height: 80, Paused: true})
	until(t, p, "paused", func(s State) bool { return s.Status == Paused })
	if w, h := p.Picture.Size(); w != 80 || h != 60 {
		t.Errorf("a picture of %dx%d", w, h)
	}
}

// TestSoundLeads has the pictures follow the sound, and go on without one
// that does not move.
func TestSoundLeads(t *testing.T) {
	for _, name := range []string{"bframes.mp4", "vp8.webm", "vp9.webm"} {
		t.Run(name, func(t *testing.T) {
			world := ggautest.NewWorld()
			engine := world.AsyncEngine(ggau.Config{})
			defer engine.Close()
			p := start(t, name, Options{Engine: func() *ggau.Engine { return engine }, Volume: 1})
			until(t, p, "playing with sound", func(s State) bool { return s.Status == Playing && s.Sound })
			for range 10 {
				world.Advance(50 * time.Millisecond)
				time.Sleep(10 * time.Millisecond)
			}
			s := until(t, p, "where the sound is", func(s State) bool { return s.At > 300*time.Millisecond })
			if s.At > 600*time.Millisecond {
				t.Errorf("it is at %v after half a second of sound", s.At)
			}
			heard := world.Speaker("").Take()
			if loud := slices.Max(heard); loud < .02 {
				t.Errorf("the sound is no louder than %v", loud)
			}
			// Nobody hears it any more.
			until(t, p, "ended", func(s State) bool { return s.Status == Ended })
		})
	}
}

// TestPackedSeek compares the sound of a WebM file from some place on with
// what it is when it is played up to there.
func TestPackedSeek(t *testing.T) {
	for _, name := range []string{"vp8.webm", "vp9.webm"} {
		data, err := os.ReadFile("testdata/" + name)
		if err != nil {
			t.Fatal(err)
		}
		in := bytes.NewReader(data)
		file, err := demux.Open(in, int64(len(data)))
		if err != nil {
			t.Fatal(err)
		}
		src, err := soundOf(in, int64(len(data)), file)
		if err != nil {
			t.Fatal(err)
		}
		read := func(frames int) []float32 {
			out := make([]float32, frames*src.Format().Channels)
			for n := 0; n < len(out); {
				got, err := src.ReadFrames(context.Background(), out[n:])
				n += got * src.Format().Channels
				if err != nil {
					t.Fatalf("%s: %v after %d of %d", name, err, n, len(out))
				}
			}
			return out
		}
		whole := read(src.Format().SampleRate * 3 / 2)
		at := src.Format().SampleRate
		if err := src.(ggau.Seeker).SeekFrame(context.Background(), int64(at)); err != nil {
			t.Fatal(err)
		}
		part := read(at / 4)
		// The tone is the same at any place but for where in its wave it
		// is, so the two are compared moved against each other.
		best, where := float32(1), 0
		for d := -1000; d <= 1000; d++ {
			off := float32(0)
			for i := 0; i < len(part); i += 7 {
				v := part[i] - whole[at*src.Format().Channels+i+d]
				off = max(off, v, -v)
			}
			if off < best {
				best, where = off, d
			}
		}
		t.Logf("%s: they differ by %v, %d frames apart", name, best, where)
		if best > .05 {
			t.Errorf("%s: the sound after a seek is another", name)
		}
	}
}

func TestRemote(t *testing.T) {
	for _, parts := range []bool{true, false} {
		base, asked := server(t, parts)
		want := make([]byte, 5<<20+123)
		for i := range want {
			want[i] = byte(i * 7 / 3)
		}
		name := t.TempDir() + "/big"
		if err := os.WriteFile(name, want, 0o644); err != nil {
			t.Fatal(err)
		}
		big := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			asked.Add(1)
			if !parts {
				r.Header.Del("Range")
			}
			http.ServeFile(w, r, name)
		}))
		defer big.Close()
		f, err := Fetch(context.Background(), http.DefaultClient, big.URL)
		if err != nil {
			t.Fatal(err)
		}
		if f.Size() != int64(len(want)) {
			t.Errorf("%d bytes of %d", f.Size(), len(want))
		}
		end := make([]byte, 100)
		if _, err := f.ReadAt(end, f.Size()-100); err != nil || !bytes.Equal(end, want[len(want)-100:]) {
			t.Errorf("the end is another: %v", err)
		}
		if n := asked.Load(); n > 2 {
			t.Errorf("%d requests for the start and the end", n)
		}
		got, err := io.ReadAll(io.NewSectionReader(f, 0, f.Size()))
		if err != nil || !bytes.Equal(got, want) {
			t.Errorf("parts %v: the file is another: %v", parts, err)
		}
		if f.Loaded() != 1 {
			t.Errorf("parts %v: %v of it is here", parts, f.Loaded())
		}
		f.Close()
		if _, err := f.ReadAt(end, 0); err == nil && parts {
			t.Error("it is read after Close")
		}
		if _, err := Fetch(context.Background(), http.DefaultClient, base+"none"); err == nil {
			t.Error("a file that is not there is opened")
		}
	}
}

func TestNoVideo(t *testing.T) {
	base, _ := server(t, true)
	p := Open(context.Background(), opener(base+"../player.go"), Options{})
	defer p.Close()
	s := until(t, p, "failed", func(s State) bool { return s.Status == Failed })
	if s.Err == nil {
		t.Error("it failed for no reason")
	}
}

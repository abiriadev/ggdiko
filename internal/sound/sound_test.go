package sound

import (
	"context"
	"math"
	"sync"
	"testing"
	"time"

	"github.com/ggstaxx/ggau"
	"github.com/ggstaxx/ggau/ggautest"
)

// vowels is a voice saying vowels, in bursts with pauses between, as the
// noise reduction takes for speech.
func vowels(n int) []float32 {
	const rate = 48000
	formants := [][3]float64{{730, 1090, 2440}, {270, 2290, 3010}, {300, 870, 2240}, {530, 1840, 2480}}
	x := make([]float32, n)
	var phase float64
	var y [3][2]float64
	for i := range x {
		s := float64(i) / rate
		phase += (120 + 25*math.Sin(2*math.Pi*0.7*s)) / rate
		var v float64
		if phase >= 1 {
			phase--
			v = 1
		}
		var sum float64
		for k, f := range formants[int(s*4)%len(formants)] {
			r := math.Exp(-math.Pi * 90 / rate)
			o := v + 2*r*math.Cos(2*math.Pi*f/rate)*y[k][0] - r*r*y[k][1]
			y[k][1], y[k][0] = y[k][0], o
			sum += o / float64(k+1)
		}
		x[i] = float32(0.02 * sum * max(0, math.Sin(2*math.Pi*2*s)))
	}
	return x
}

func loud(x []float32) float64 {
	var sum float64
	for _, v := range x {
		sum += float64(v) * float64(v)
	}
	return math.Sqrt(sum / float64(max(1, len(x))))
}

func TestCall(t *testing.T) {
	const me, other = 1, 7
	w := ggautest.NewWorld()
	eng := w.Engine(ggau.Config{})
	defer eng.Close()

	var mu sync.Mutex
	type frame struct {
		at   uint32
		opus []byte
	}
	var sent []frame
	rests := 0
	speaking := map[uint64][]bool{}
	c, err := Open(context.Background(), Config{
		Engine: eng, Me: me,
		Send: func(at uint32, opus []byte) {
			mu.Lock()
			sent = append(sent, frame{at, append([]byte(nil), opus...)})
			mu.Unlock()
		},
		Rest: func() { mu.Lock(); rests++; mu.Unlock() },
		Speaking: func(user uint64, on bool) {
			mu.Lock()
			speaking[user] = append(speaking[user], on)
			mu.Unlock()
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	say := func(samples []float32) {
		for i := 0; i+960 <= len(samples); i += 960 {
			w.Microphone("").Feed(samples[i : i+960])
			w.Advance(20 * time.Millisecond)
		}
	}

	// Silence is not sent; speech is, and what follows it for a moment.
	say(make([]float32, 48000))
	mu.Lock()
	if len(sent) != 0 || len(speaking[me]) != 0 {
		t.Errorf("of silence %d frames were sent", len(sent))
	}
	mu.Unlock()
	say(vowels(3 * 48000))
	say(make([]float32, 48000))
	mu.Lock()
	frames := append([]frame(nil), sent...)
	// The made-up voice is not speech all the way through, so it may be
	// sent in more than one stretch; each ends with a rest.
	if got := speaking[me]; len(frames) < 50 || len(frames) > 185 || rests == 0 || len(got) != 2*rests || !got[0] || got[len(got)-1] {
		t.Errorf("of three seconds of speech %d frames were sent, with %d rests; the account spoke: %v", len(frames), rests, got)
	}
	mu.Unlock()
	for i := 1; i < len(frames); i++ {
		if step := frames[i].at - frames[i-1].at; step == 0 || step%960 != 0 {
			t.Fatalf("frame %d comes %d samples after the one before", i, step)
		}
	}

	// What another said is played, and they show as speaking until they
	// stop, with or without the frame that says so.
	w.Speaker("").Take()
	now := w.Now()
	for i, f := range frames {
		c.Hear(other, uint16(i), uint32(i)*960, f.opus, now)
		now = now.Add(20 * time.Millisecond)
		w.Microphone("").Feed(make([]float32, 960))
		w.Advance(20 * time.Millisecond)
	}
	if got := loud(w.Speaker("").Take()); got < 0.003 {
		t.Errorf("the other is played at %.4f", got)
	}
	c.Hear(other, uint16(len(frames)), uint32(len(frames))*960, silent, now)
	mu.Lock()
	if got := speaking[other]; len(got) != 2 || !got[0] || got[1] {
		t.Errorf("the other spoke: %v", got)
	}
	mu.Unlock()

	// Set apart, one account alone is not heard, and the volume of all
	// goes with its own.
	c.SetHeard(other, Heard{Volume: 0.5, Muted: true})
	if out := c.heard[other].out; !out.Muted() || out.Volume() != 0.5 {
		t.Errorf("muted, the other is played at %v, muted %v", out.Volume(), out.Muted())
	}
	c.SetVolume(2)
	c.SetHeard(other, Heard{Volume: 0.5})
	if out := c.heard[other].out; out.Muted() || out.Volume() != 1 {
		t.Errorf("no longer muted, the other is played at %v, muted %v", out.Volume(), out.Muted())
	}

	// Deafened, nothing is played.
	c.SetDeafened(true)
	for i, f := range frames[:50] {
		c.Hear(other, uint16(1000+i), f.at+1<<20, f.opus, now)
		now = now.Add(20 * time.Millisecond)
		w.Advance(20 * time.Millisecond)
	}
	say(make([]float32, 9600))
	w.Speaker("").Take()
	say(make([]float32, 9600))
	if got := loud(w.Speaker("").Take()); got > 0.0005 {
		t.Errorf("deafened, the other is played at %.4f", got)
	}
	// Muted, nothing is sent.
	c.SetMuted(true)
	mu.Lock()
	before := len(sent)
	mu.Unlock()
	say(vowels(48000))
	mu.Lock()
	if len(sent) != before {
		t.Errorf("muted, %d frames were sent", len(sent)-before)
	}
	mu.Unlock()
	c.Forget(other)
	mu.Lock()
	if got := speaking[other]; got[len(got)-1] {
		t.Errorf("one who left still speaks: %v", got)
	}
	mu.Unlock()
}

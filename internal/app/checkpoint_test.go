package app

import (
	"image"
	"image/color"
	"testing"
	"time"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/backend/fake"
)

// The card of someone's year says what they did the most, and leaves out
// what there was none of.
func TestCheckpointCard(t *testing.T) {
	h := ready(t, desktop)
	say := func(c backend.Checkpoint) {
		h.s.Receive(fake.DemoGeneral, backend.Message{Author: fake.DemoFriend, Components: []backend.Component{{Kind: backend.ComponentCheckpoint, Checkpoint: &c}}})
	}
	say(backend.Checkpoint{Palette: 2, Figure: []string{"https://example.com/figure.png"}, Stats: &backend.CheckpointStats{
		VoiceMinutes: 47039, Messages: 58710, Server: "Maple Lodge", ServerDays: 222, Emojis: 1466, Emoji: backend.Emoji{Name: "\U0001F1EA"}, DaysPlayed: 38, Game: "Kite Club",
	}})
	for _, text := range []string{"783h", "58,710", "222d", "1,466", ":regional_indicator_e:", "38d", "Kite Club", "CHECKPOINT"} {
		h.see(text)
	}
	h.p.Settle(300 * time.Millisecond)
	h.shot("checkpoint", desktop)
	say(backend.Checkpoint{Palette: 3, Old: &backend.CheckpointOld{Level: 74120, Tenths: 9}, Stats: &backend.CheckpointStats{
		VoiceMinutes: 2340, Messages: 68243, Server: "Maple Lodge", Emojis: 1480,
	}})
	for _, text := range []string{"74K", "68.24K", "39h", "1.48K", "No Reactions", "No Games"} {
		h.see(text)
	}
	h.p.Settle(300 * time.Millisecond)
	h.shot("checkpoint-old", desktop)
	say(backend.Checkpoint{Stats: &backend.CheckpointStats{VoiceMinutes: 42, Messages: 1}})
	for _, text := range []string{"42m", "No top server", "0 emojis", "No games"} {
		h.see(text)
	}
	h.p.Settle(300 * time.Millisecond)
	h.shot("checkpoint-little", desktop)
}

// The sums are those of a browser: white leaves the color, black ends it,
// and what is clear shows it.
func TestBurned(t *testing.T) {
	pic := image.NewNRGBA(image.Rect(0, 0, 4, 1))
	for x, c := range []color.NRGBA{{255, 255, 255, 255}, {0, 0, 0, 255}, {0, 0, 0, 0}, {128, 128, 128, 255}} {
		pic.SetNRGBA(x, 0, c)
	}
	out := burned(pic, color.RGBA{204, 102, 255, 255})
	for x, want := range []color.NRGBA{{204, 102, 255, 255}, {0, 0, 255, 255}, {204, 102, 255, 255}, {153, 0, 255, 255}} {
		if got := out.At(x, 0); got != want {
			t.Errorf("pixel %d is %v, want %v", x, got, want)
		}
	}
}

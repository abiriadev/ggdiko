package app

import (
	"bytes"
	"context"
	"encoding/binary"
	"math"
	"testing"
	"time"

	"github.com/ggstaxx/ggau"
	"github.com/ggstaxx/ggau/ggautest"
	"github.com/ironpark/ggui"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/backend/fake"
)

// hum is a WAV file of a low tone, length long.
func hum(length time.Duration) []byte {
	const rate = 8000
	n := int(length.Seconds() * rate)
	var b bytes.Buffer
	put := func(v any) { _ = binary.Write(&b, binary.LittleEndian, v) }
	b.WriteString("RIFF")
	put(uint32(36 + 2*n))
	b.WriteString("WAVEfmt ")
	put(uint32(16))
	put([]uint16{1, 1})
	put([]uint32{rate, 2 * rate})
	put([]uint16{2, 16})
	b.WriteString("data")
	put(uint32(2 * n))
	for i := range n {
		put(int16(8000 * math.Sin(2*math.Pi*220*float64(i)/rate)))
	}
	return b.Bytes()
}

// onSpeaker has the files of messages play in a made up world, and all be
// a tone that long.
func onSpeaker(t *testing.T, length time.Duration) *ggautest.World {
	t.Helper()
	world := ggautest.NewWorld()
	engine := world.Engine(ggau.Config{})
	oldEngine, oldLoad := playEngine, loadSound
	playEngine = func() *ggau.Engine { return engine }
	loadSound = func(context.Context, string) ([]byte, error) { return hum(length), nil }
	t.Cleanup(func() {
		playEngine, loadSound = oldEngine, oldLoad
		engine.Close()
	})
	return world
}

func TestVoiceMessage(t *testing.T) {
	world := onSpeaker(t, 10*time.Second)
	h := ready(t, desktop)
	t.Cleanup(h.m.hush)
	wave := make([]byte, 100)
	for i := range wave {
		wave[i] = byte(127 + 120*math.Sin(float64(i)/5))
	}
	h.s.Receive(fake.DemoGeneral, backend.Message{Author: fake.DemoFriend, Attachments: []backend.Attachment{
		{ID: 9001, Name: "voice-message.ogg", ContentType: "audio/ogg", Size: 20000, Length: 10 * time.Second, Waveform: string(wave)}}})
	h.named("Play voice message")
	h.see("0:10")
	h.p.Settle(time.Second)
	h.shot("voice-message", desktop)
	h.p.Tap("Play voice message")
	h.named("Pause voice message")
	sound := h.m.sounds[9001]
	h.wait("the player", func() bool { return sound.player != nil })
	h.p.Settle(time.Second)
	world.Advance(4 * time.Second)
	h.wait("the place in it", func() bool { return h.p.Read(sound.at) > 3*time.Second })
	h.see("0:06")
	h.shot("voice-playing", desktop)
	// Faster, it goes on from there.
	h.p.Tap("Playback speed")
	h.wait("the speed", func() bool { return h.p.Read(h.m.VoiceSpeed) == 1.5 })
	world.Advance(2 * time.Second)
	h.wait("the place at that speed", func() bool { at := h.p.Read(sound.at); return at > 6500*time.Millisecond && at < 7500*time.Millisecond })
	world.Advance(5 * time.Second)
	h.named("Play voice message")
	h.see("0:10") // from the start again
}

func TestAudioFile(t *testing.T) {
	world := onSpeaker(t, 12*time.Second)
	h := ready(t, desktop)
	t.Cleanup(h.m.hush)
	h.s.Receive(fake.DemoGeneral, backend.Message{Author: fake.DemoFriend, Attachments: []backend.Attachment{
		{ID: 9002, Name: "song.mp3", ContentType: "audio/mpeg", Size: 12432}}})
	h.named("Play song.mp3")
	h.p.Settle(time.Second)
	h.shot("audio", desktop)
	h.p.Tap("Play song.mp3")
	h.named("Pause song.mp3")
	h.see("0:12")
	sound := h.m.sounds[9002]
	h.wait("the player", func() bool { return sound.player != nil })
	world.Advance(3 * time.Second)
	h.see("0:03")
	// A press on the line goes there.
	bar, ok := h.p.FindSemantics(ggui.RoleSlider, "Place in song.mp3")
	if !ok {
		t.Fatal("no line to seek with")
	}
	h.p.Move(bar.Rect.Center())
	h.p.Settle(time.Second)
	h.shot("audio-pointed", desktop)
	h.p.Click(bar.Rect.Center())
	h.see("0:06")
	h.wait("it to go on", func() bool { return sound.player != nil })
	world.Advance(2 * time.Second)
	h.see("0:08")
	// How loud it is comes with the pointer over the button.
	_, volume := h.p.Find("Control volume")
	if !volume {
		t.Fatal("no button for the volume")
	}
	node, _ := h.p.FindSemantics(ggui.RoleButton, "Control volume")
	h.p.Move(node.Rect.Center())
	h.wait("the slider", func() bool { return h.sees(ggui.RoleSlider, "Volume of sounds") })
	h.shot("audio-volume", desktop)
	slider, _ := h.p.FindSemantics(ggui.RoleSlider, "Volume of sounds")
	h.p.Move(ggui.Pt(slider.Rect.Center().X, slider.Rect.Origin.Y+slider.Rect.Size.H-20))
	h.p.Click(ggui.Pt(slider.Rect.Center().X, slider.Rect.Origin.Y+slider.Rect.Size.H-20))
	if got := h.p.Read(h.m.Sound).Quiet; got < .7 || got > .95 {
		t.Errorf("it is quieter by %v", got)
	}
	h.p.Tap("Pause song.mp3")
	h.named("Play song.mp3")
}

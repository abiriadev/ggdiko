package app

import (
	"testing"
	"time"

	"github.com/ironpark/ggui"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/backend/fake"
)

func TestConnectionCard(t *testing.T) {
	h := inCall(t, desktop)
	h.p.Tap("Voice Connected")
	h.wait("the connection", func() bool { return h.has("Last ping: 39 ms") || h.has("End-to-end encrypted") })
	h.shot("call-connection", desktop)
	h.p.Tap("Privacy")
	h.wait("the code", func() bool { return h.has("Voice Privacy Code") && h.has("Copy the code") })
	h.shot("call-privacy", desktop)
	h.p.Tap("Copy the code")
	h.wait("the word of it", func() bool { return h.has("Copied the code") })
	if got := ggui.CurrentClipboard().Read(); len(got) != 30 {
		t.Errorf("copied %q", got)
	}
}

func TestNoiseChoice(t *testing.T) {
	h := inCall(t, desktop)
	h.p.Tap("Noise Suppression options")
	h.wait("the choice", func() bool { return h.has("Noise Suppression") })
	h.shot("call-noise", desktop)
	h.p.Set(h.m.noiseChoice(), false)
	h.wait("the noise to be kept", func() bool { return h.s.Sound().KeepNoise })
}

func TestSharingRow(t *testing.T) {
	h := inCall(t, desktop)
	h.p.Do(h.m.ToggleShare)
	h.wait("the row", func() bool { return h.has("Go Live") })
	h.p.Tap("End the stream")
	h.wait("the end", func() bool { return !h.s.Call().Sharing && !h.has("Go Live") })
}

func TestPings(t *testing.T) {
	line := func(ms ...int) (l backend.CallLine) {
		for _, n := range ms {
			l.Pings = append(l.Pings, backend.Ping{Took: time.Duration(n) * time.Millisecond})
		}
		return l
	}
	l := line(40, 61)
	if a, b := averagePing(l), lastPing(l); a != "51 ms" || b != "61 ms" {
		t.Errorf("average %s, last %s", a, b)
	}
	if got := pingScale(line(12, 130).Pings); got != 150 {
		t.Errorf("the graph goes up to %v", got)
	}
}

// The rail marks a server somebody talks in, and in another way the one of
// the call.
func TestVoiceMarks(t *testing.T) {
	h := ready(t, desktop)
	h.wait("the mark", func() bool { return h.has("Somebody shares a screen") })
	h.shot("rail-voiced", desktop)
	h.s.SetTalkers(fake.DemoVoice, crowd(2)...)
	h.wait("a speaker in its place", func() bool { return h.has("Somebody is in voice") && !h.has("Somebody shares a screen") })
	h.s.SetTalkers(fake.DemoVoice)
	h.wait("no mark", func() bool { return !h.has("Somebody is in voice") })
	h.p.Do(func(u ggui.UI) { h.m.JoinCall(u, fake.DemoVoice) })
	h.wait("the own mark", func() bool { return h.has("In voice here") })
}

// The arrow beside the microphone on a call's page has both devices.
func TestCallSoundMenu(t *testing.T) {
	h := inCall(t, desktop)
	var last ggui.SemNode
	h.wait("the arrows", func() bool {
		n := 0
		for _, s := range h.p.Semantics().All() {
			if s.Role == ggui.RoleButton && s.Name == "Input Options" && s.Rect.Size.W > 0 {
				last = s
				n++
			}
		}
		return n == 2
	})
	h.p.Click(last.Rect.Center())
	h.wait("the menu", func() bool {
		return h.has("Input Device") && h.has("Output Device") && h.has("Input Volume") && h.has("Output Volume")
	})
	h.shot("call-sound-menu", desktop)
	h.p.Set(h.m.micLoudness(), 150)
	h.wait("the microphone louder", func() bool { return h.s.Sound().MicVolume == 1.5 })
}

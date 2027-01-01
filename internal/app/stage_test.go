package app

import (
	"fmt"
	"image"
	"image/color"
	"testing"
	"time"

	"github.com/ironpark/ggui"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/backend/fake"
)

// inCall shows the page of the demo's voice channel, in its call.
func inCall(t *testing.T, size ggui.Size) *harness {
	t.Helper()
	h := ready(t, size)
	h.p.Do(func(u ggui.UI) { h.m.JoinCall(u, fake.DemoVoice) })
	h.wait("the call", func() bool { return h.p.Read(h.m.Call).State == backend.CallOn })
	h.p.Do(func(u ggui.UI) { h.m.SelectChannel(u, fake.DemoVoice) })
	h.wait("the page", func() bool { return h.has("Leave the voice channel") })
	return h
}

// tile presses the tile of a name.
func (h *harness) tile(name string, button ggui.MouseButton) {
	h.t.Helper()
	h.press("Call tile, "+name, button)
}

// press presses what is a button by what is told of it alone.
func (h *harness) press(name string, button ggui.MouseButton) {
	h.t.Helper()
	h.wait(name, func() bool { return h.sees(ggui.RoleButton, name) })
	n, _ := h.p.FindSemantics(ggui.RoleButton, name)
	// Beside its middle, where a screen has the button to watch it.
	h.p.ClickButton(ggui.Pt(n.Rect.Origin.X+n.Rect.Size.W/2, n.Rect.Origin.Y+n.Rect.Size.H/4), button)
	if button == ggui.MouseButtonRight {
		h.p.Advance(time.Second)
	}
}

func crowd(n int) []backend.Talker {
	names := []string{"Marlow", "Rowan", "Hazel", "Clover", "Wren", "Sorrel", "Linden", "Bramble", "Thistle", "Juniper"}
	faces := []string{"demo:marlow", "demo:forest", "", "demo:sea", ""}
	out := make([]backend.Talker, n)
	for i := range out {
		name := names[i%len(names)]
		if i >= len(names) {
			name += fmt.Sprint(" ", i/len(names)+1)
		}
		out[i] = backend.Talker{User: backend.User{ID: backend.ID(3000 + i), Name: name, AvatarURL: faces[i%len(faces)]}, Muted: i%3 == 1, Speaking: i%5 == 0}
	}
	return out
}

func TestStageShapes(t *testing.T) {
	h := inCall(t, desktop)
	for _, n := range []int{1, 2, 5, 9, 25, 40} {
		h.s.SetTalkers(fake.DemoVoice, crowd(n)...)
		h.wait("the tiles", func() bool { return h.has("Call tile, Marlow") && (n < 2 || h.has("Call tile, Rowan")) })
		h.shot(fmt.Sprintf("stage-%d", n), desktop)
	}
	// One is made large, over a row of the others, which can be hidden.
	h.s.SetTalkers(fake.DemoVoice, crowd(20)...)
	h.tile("Hazel", ggui.MouseButtonLeft)
	h.wait("the row", func() bool { return h.has("Hide Members") && h.p.Read(h.m.StageFocus).user == 3002 })
	h.shot("stage-focus", desktop)
	h.p.Tap("Hide Members")
	h.wait("no row", func() bool { return h.has("Show Members") && !h.has("Call tile, Rowan") })
	h.shot("stage-focus-alone", desktop)
	h.tile("Hazel", ggui.MouseButtonLeft)
	h.wait("the grid", func() bool { return !h.has("Show Members") && h.has("Call tile, Rowan") })
}

func TestTalkerMenu(t *testing.T) {
	h := inCall(t, desktop)
	h.tile("Rowan", ggui.MouseButtonRight)
	h.wait("the menu", func() bool {
		return h.has("User Volume") && h.has("Server Mute") && h.has("Show Non-Video Participants")
	})
	h.shot("stage-menu", desktop)
	if h.has("Mention") {
		t.Error("the menu of a tile has a mention")
	}
	n, ok := h.p.FindSemantics(ggui.RoleSlider, "User Volume")
	if !ok {
		t.Fatal("no slider")
	}
	// A press on the slider is of the slider, and leaves the menu open.
	h.p.Click(ggui.Pt(n.Rect.Origin.X+n.Rect.Size.W*3/4, n.Rect.Origin.Y+n.Rect.Size.H/2))
	h.wait("louder", func() bool { v := h.s.TalkerSound(104, false).Volume; return v > 1.4 && v < 1.6 })
	if !h.has("User Volume") {
		t.Fatal("the slider closes the menu")
	}
	h.p.Tap("Server Mute")
	h.wait("muted by the server", func() bool {
		return h.s.Talkers(fake.DemoVoice)[1].ServerMuted || h.s.Talkers(fake.DemoVoice)[0].ServerMuted
	})
	h.p.Key("escape")
	h.p.Set(h.m.heardAs(heardKey{user: 104}).muted, true)
	h.wait("muted here", func() bool { return h.s.TalkerSound(104, false).Muted })
	h.wait("the mark of it", func() bool { return h.has(mutedByYou) })
	h.shot("stage-muted-here", desktop)
	if got := h.p.Read(h.m.Prefs()).Heard["104"]; !got.Muted || got.More < 40 {
		t.Errorf("kept as %+v", got)
	}
	h.tile("Rowan", ggui.MouseButtonRight)
	h.wait("the menu", func() bool { return h.has("Disconnect") })
	h.p.Tap("Disconnect")
	h.wait("the one put out", func() bool { return len(h.s.Talkers(fake.DemoVoice)) == 2 && !h.has("Call tile, Rowan") })
}

func TestRoomStatus(t *testing.T) {
	h := inCall(t, desktop)
	h.s.SetRoom(fake.DemoVoice, backend.VoiceRoom{Since: h.m.Now().Add(-29*time.Minute - 41*time.Second), May: backend.MayAll})
	h.wait("the way to set one", func() bool { return h.has("Set a channel status") })
	h.p.Scroll(ggui.Pt(200, 400), ggui.Pt(0, -600))
	h.p.Tap("Set a channel status")
	h.wait("the dialog", func() bool { return h.has("What are we chatting about?") })
	h.p.Text("trying on hats")
	h.shot("stage-status", desktop)
	h.p.Tap("Set Status")
	h.wait("the status", func() bool {
		return h.s.Room(fake.DemoVoice).Status == "trying on hats" && h.has("Edit the status trying on hats")
	})
	h.shot("stage-status-set", desktop)
}

func TestCallNews(t *testing.T) {
	h := inCall(t, desktop)
	h.receive(fake.DemoVoice, "is this on?")
	h.wait("the message beside the call", func() bool { return h.has("is this on?") && h.p.Read(h.m.VoiceNews) == 1 })
	h.shot("stage-news", desktop)
	h.press("New messages, show chat", ggui.MouseButtonLeft)
	h.wait("the chat", func() bool {
		return h.has("Hide Chat") && h.p.Read(h.m.VoiceNews) == 0 && len(h.p.Read(h.m.CallNews)) == 0
	})
}

func TestSpectators(t *testing.T) {
	h := inCall(t, desktop)
	h.p.Tap("Watch the screen of Marlow")
	h.wait("the screen", func() bool { return h.has("Screen of Marlow") })
	h.s.SetViewers(fake.DemoFriend.ID, fake.DemoMe, backend.User{ID: 104, Name: "Rowan"})
	h.wait("who watches", func() bool { return h.has("2 spectators") && h.has("Streaming quality 720p 30FPS") })
	h.shot("stage-watching", desktop)
}

func TestDominant(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 60, 60))
	for y := range 60 {
		for x := range 60 {
			c := color.NRGBA{0x20, 0x60, 0xa0, 0xff}
			switch {
			case y < 15:
				c = color.NRGBA{0xff, 0xff, 0xff, 0xff} // white does not count
			case y < 20:
				c = color.NRGBA{0xe0, 0x30, 0x30, 0xff}
			case y < 30:
				c = color.NRGBA{0, 0xff, 0, 0} // nor what is seen through
			}
			img.SetNRGBA(x, y, c)
		}
	}
	if got := dominant(img); got.R > 0x28 || got.B < 0x98 {
		t.Errorf("mostly %v", got)
	}
	if got := dominant(image.NewNRGBA(image.Rect(0, 0, 4, 4))); got != screenFill {
		t.Errorf("of nothing %v", got)
	}
}

func TestHeardKey(t *testing.T) {
	for _, k := range []heardKey{{104, false}, {104, true}} {
		if got, ok := parseHeard(k.String()); !ok || got != k {
			t.Errorf("%v came back as %v", k, got)
		}
	}
	if _, ok := parseHeard("x"); ok {
		t.Error("a name is taken for an account")
	}
}

// TestStageBar has the bar of a narrow call keep only what it must, and
// that of a call with a shared screen the choices for it.
func TestStageBar(t *testing.T) {
	h := inCall(t, desktop)
	if !h.has("More Options") || !h.has("Share Your Screen") {
		t.Error("a wide call lacks buttons")
	}
	h.p.Do(h.m.ToggleShare)
	h.wait("the screen", func() bool { return h.has("Stream Options") })
	h.shot("stage-sharing-bar", desktop)
	h.p.Tap("Stream Options")
	h.wait("the choices", func() bool { return h.has("Change Stream") })

	h = inCall(t, ggui.Sz(900, 700))
	h.wait("the narrow bar", func() bool { return h.has("Leave the voice channel") && !h.has("More Options") })
	h.shot("stage-narrow", ggui.Sz(900, 700))
}

// The color of a picture is to the step what quantize.js makes of it, which
// is where these are from.
func TestForemost(t *testing.T) {
	for i, want := range []color.RGBA{
		{148, 220, 156, 255}, {179, 28, 116, 255}, {210, 60, 77, 255}, {153, 169, 205, 255}, {82, 103, 192, 255}, {159, 184, 29, 255},
		{49, 204, 176, 255}, {130, 205, 74, 255}, {156, 13, 228, 255}, {213, 135, 76, 255}, {187, 63, 125, 255}, {108, 24, 191, 255},
	} {
		seed := uint32(i + 1)
		x := seed * 7919
		next := func() uint32 { x = x*1103515245 + 12345; return x >> 16 & 0x7fff }
		img := image.NewNRGBA(image.Rect(0, 0, 80, 80))
		var base [6][3]uint32
		for i := range base {
			for ch := range 3 {
				base[i][ch] = next() % 220
			}
		}
		for p := range 80 * 80 {
			c := base[next()%(seed%6+1)]
			r := uint8(c[0] + next()%(5*seed%37+1))
			g := uint8(c[1] + next()%(3*seed%31+1))
			b := uint8(c[2] + next()%(7*seed%35+1))
			img.SetNRGBA(p%80, p/80, color.NRGBA{r, g, b, 255})
		}
		if got, _ := foremost(img); got != want {
			t.Errorf("of picture %d: %v, want %v", seed, got, want)
		}
	}
}

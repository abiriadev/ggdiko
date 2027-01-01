package app

import (
	"errors"
	"testing"
	"time"

	"github.com/ironpark/ggui"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/backend/fake"
)

func (h *harness) sees(role ggui.Role, name string) bool {
	_, ok := h.p.FindSemantics(role, name)
	return ok
}

// has reports whether a text, or a widget of a name, is there.
func (h *harness) has(what string) bool {
	if _, ok := h.p.FindText(what); ok {
		return true
	}
	_, ok := h.p.Find(what)
	return ok
}

func TestVoiceChannel(t *testing.T) {
	h := ready(t, desktop)
	// Who is in the voice channel is listed under it.
	h.wait("those in the voice channel", func() bool { return h.has("Marlow") && h.has("Rowan") })
	if h.has("Leave call") {
		t.Fatal("a call is shown before any was joined")
	}

	// A voice channel is joined where the page stays, and shown once it is
	// pressed again: those in it on tiles.
	// The channel is far down the list: bring it up from under the
	// account's panel first.
	h.p.Scroll(ggui.Pt(200, 400), ggui.Pt(0, -300))
	h.p.Tap("General")
	h.wait("the call", func() bool { return h.p.Read(h.m.Call).State == backend.CallOn })
	if got := h.p.Read(h.m.Channel); got == fake.DemoVoice {
		t.Fatal("joining a voice channel leaves the page")
	}
	h.p.Tap("General")
	if got := h.s.Call(); got.Channel != fake.DemoVoice || h.p.Read(h.m.Channel) != fake.DemoVoice {
		t.Fatalf("in the call of %v, showing %v", got.Channel, h.p.Read(h.m.Channel))
	}
	h.wait("the page", func() bool { return h.has("Leave the voice channel") && !h.has("Welcome to General!") })
	h.shot("voice-page", desktop)
	// What is written there shows once asked for.
	h.p.Tap("Show Chat")
	h.wait("the chat", func() bool { return h.has("Welcome to General!") && h.has("Hide Chat") })
	h.p.Do(func(u ggui.UI) { u.Set(h.m.Draft, "can you hear me?") })
	h.p.Do(h.m.Send)
	h.wait("the message", func() bool { return h.has("can you hear me?") })
	h.wait("the call bar", func() bool {
		return h.has("Voice Connected") && h.m.callPlace(h.s.Call()) == "General / Maple Lodge" && h.has("June")
	})
	h.shot("voice", desktop)

	// Mute, and deafen, which mutes too; to unmute is to hear again.
	h.p.Tap("Mute")
	h.wait("muted", func() bool { return h.s.Call().Muted && h.has("Unmute") })
	h.p.Tap("Deafen")
	h.wait("deafened", func() bool { c := h.s.Call(); return c.Muted && c.Deafened && h.has("Undeafen") })
	h.p.Tap("Unmute")
	h.wait("hearing again", func() bool { c := h.s.Call(); return !c.Muted && !c.Deafened && h.has("Mute") && h.has("Deafen") })

	// Somebody comes, and somebody speaks.
	h.s.SetTalkers(fake.DemoVoice, append(h.s.Talkers(fake.DemoVoice), backend.Talker{User: backend.User{ID: 105, Name: "Hazel"}})...)
	h.wait("the newcomer", func() bool { return h.has("Hazel") })

	// What is written lies over a call this narrow: it is put away.
	h.p.Tap("Close Chat")
	h.wait("no chat", func() bool { return h.has("Show Chat") && !h.has("Welcome to General!") })

	// One there shares a screen: it is watched, and no longer.
	h.wait("a screen to watch", func() bool { return h.has("Watch the screen of Marlow") })
	h.p.Tap("Watch the screen of Marlow")
	h.wait("the screen", func() bool {
		return h.has("Stop Watching") && h.has("Screen of Marlow") && h.s.Screen(fake.DemoFriend.ID) != nil
	})
	if h.has("Watch the screen of Marlow") {
		t.Error("a screen that is watched is still offered")
	}
	// The account shares its own, unless the user chooses nothing.
	h.s.SetShareErr(backend.ErrNothingChosen)
	h.p.Tap("Share Your Screen")
	// Under load the asking takes a while: what is set below is for the next.
	h.wait("the asking to end", func() bool { return h.s.ShareTries() == 1 && !h.m.shareAsked.Load() })
	h.p.Settle(300 * time.Millisecond)
	if h.s.Call().Sharing || h.has("could not be shared") {
		t.Error("choosing nothing shares, or is told of as a failure")
	}
	h.s.SetShareErr(nil)
	h.p.Tap("Share Your Screen")
	h.wait("the account's screen", func() bool { return h.s.Call().Sharing && h.has("Your screen, small") })
	h.shot("screens", desktop)
	// Its own screen does not take from the one that is large, and can be
	// the large one itself.
	if !h.has("Screen of Marlow") || h.has("Your screen") {
		t.Error("the account's own screen takes from the one that is watched")
	}
	h.tile("screen of June", ggui.MouseButtonLeft)
	h.wait("the own screen large", func() bool {
		return h.has("Your screen") && h.has("Screen of Marlow, small") && !h.has("Screen of Marlow")
	})
	h.tile("screen of Marlow", ggui.MouseButtonLeft)
	h.wait("the other large again", func() bool { return h.has("Screen of Marlow") })
	h.p.Tap("Stop Streaming")
	h.wait("no longer shared", func() bool { return !h.s.Call().Sharing && !h.has("Your screen, small") })
	h.p.Tap("Stop Watching")
	h.wait("no longer watched", func() bool { return len(h.s.Call().Watching) == 0 && h.has("Watch the screen of Marlow") })
	// The one who shares stops.
	h.s.SetSharing(fake.DemoVoice, fake.DemoFriend.ID, false)
	h.wait("no screen", func() bool { return !h.has("Watch the screen of Marlow") })

	h.p.Tap("Leave call")
	h.wait("the call left", func() bool { return h.s.Call().State == backend.CallNone && !h.has("Voice Connected") })
	// The page stays, with the way back in.
	h.p.Tap("Join Voice")
	h.wait("the call", func() bool { return h.s.Call().State == backend.CallOn && !h.has("Join Voice") })
	h.p.Tap("Leave the voice channel")
	h.wait("the call left", func() bool { return h.s.Call().State == backend.CallNone && h.has("Join Voice") })
	h.shot("voice-out", desktop)

	// One that cannot be joined says why, and one that ends by itself too.
	h.s.SetJoinErr(errors.New("the channel is full"))
	h.p.Tap("Join Voice")
	h.wait("why not", func() bool { return h.has("The call could not be joined: the channel is full") })
	h.s.SetJoinErr(nil)
	h.p.Tap("Join Voice")
	h.wait("the call", func() bool { return h.p.Read(h.m.Call).State == backend.CallOn })
	h.s.EndCall(errors.New("connection lost"))
	h.wait("the end", func() bool { return h.has("The call ended: connection lost") && !h.has("Voice Connected") })
}

func TestCallInDirectMessage(t *testing.T) {
	h := ready(t, desktop)
	// A call rings whatever is shown.
	h.s.SetTalkers(fake.DemoDMFriend, backend.Talker{User: fake.DemoFriend})
	h.s.Ring(fake.DemoDMFriend, true)
	h.wait("the ringing", func() bool { return h.has("Incoming Call...") })
	h.shot("ring", desktop)
	h.p.Tap("Decline the call of Marlow")
	h.wait("no ringing", func() bool { return !h.has("Incoming Call...") && len(h.s.Rings()) == 0 })

	h.s.Ring(fake.DemoDMFriend, true)
	h.wait("the ringing", func() bool { return h.has("Incoming Call...") })
	h.p.Tap("Answer the call of Marlow")
	h.wait("the call", func() bool {
		return h.s.Call().Channel == fake.DemoDMFriend && !h.has("Incoming Call...") && h.has("Voice Connected")
	})
	h.p.Tap("Leave call")
	h.wait("the call left", func() bool { return h.s.Call().State == backend.CallNone })

	// The conversation has a button to call, which becomes the one to leave.
	h.p.Do(func(u ggui.UI) { h.m.SelectGuild(u, backend.Home) })
	h.p.Do(func(u ggui.UI) { h.m.SelectChannel(u, fake.DemoDMFriend) })
	h.shot("dm-call", desktop)
	h.wait("the button", func() bool { return h.sees(ggui.RoleButton, "Start Voice Call") })
	h.p.Tap("Start Voice Call")
	h.wait("the call", func() bool { return h.s.Call().Channel == fake.DemoDMFriend && h.has("Marlow") })
	h.p.Do(func(u ggui.UI) { h.m.SelectGuild(u, fake.DemoGuild) })
	if h.sees(ggui.RoleButton, "Start Voice Call") {
		t.Error("a channel of a server has a button to call")
	}
}

// The setting sends what the computer plays with a shared screen.
func TestShareSound(t *testing.T) {
	h := ready(t, desktop)
	h.p.Tap("Settings")
	h.page(pageVoice)
	h.named("Share sound with your screen")
	// It is further down the page than the window shows.
	h.p.Scroll(ggui.Pt(desktop.W-300, desktop.H/2), ggui.Pt(0, -30))
	h.p.Settle(300 * time.Millisecond)
	h.p.Tap("Share sound with your screen")
	h.wait("the setting", func() bool { return h.p.Read(h.m.ShareSound) && h.p.Read(h.m.Prefs()).ShareSound })
	h.shot("settings-voice", desktop)
	h.p.Key("escape")
	h.p.Do(func(u ggui.UI) { h.m.openChannel(u, h.channelNamed("General")) })
	h.wait("the call", func() bool { return h.s.Call().State == backend.CallOn })
	h.p.Do(h.m.ToggleShare)
	h.wait("the screen with its sound", func() bool { return h.s.Call().Sharing && h.s.SharedSound() })
}

// TestVoiceRows has a voice channel show who is in it and how, how many may
// be, and how long the account has been.
func TestVoiceRows(t *testing.T) {
	h := ready(t, ggui.Sz(1100, 1000))
	h.s.SetTalkers(fake.DemoVoice,
		backend.Talker{User: fake.DemoFriend, Speaking: true, Sharing: true},
		backend.Talker{User: backend.User{ID: 104, Name: "Rowan"}, Muted: true, Deafened: true},
		backend.Talker{User: backend.User{ID: 105, Name: "Hazel"}, Muted: true, ServerMuted: true})
	h.wait("the newcomer", func() bool { return h.has("Hazel") })
	// Marlow plays something too, so that is what the members say of them,
	// with the voice in the count.
	h.wait("who talks among the members", func() bool { return h.has("+2") })
	if h.has(inVoice) {
		t.Error("in voice is told before what Marlow plays")
	}
	h.p.Do(func(u ggui.UI) { h.m.JoinCall(u, fake.DemoVoice) })
	h.wait("the call", func() bool { return h.p.Read(h.m.Call).State == backend.CallOn })
	h.wait("the account in voice", func() bool { return h.has(inVoice) })
	h.shot("voice-rows", ggui.Sz(1100, 1000))
	if h.p.Read(h.m.callSince).IsZero() {
		t.Error("when the account came into the call is not kept")
	}
	// The channel's row is one button, whose clock is read on its own.
	p := ggui.NewProbe(callTimer(h.m), ggui.Sz(100, 40))
	defer p.Close()
	clock := func() int {
		for i := range 60 {
			if _, ok := p.FindText(callTime(time.Duration(i) * time.Second)); ok {
				return i
			}
		}
		return -1
	}
	first := clock()
	if first < 0 {
		t.Fatal("no clock")
	}
	h.wait("the time to pass", func() bool { return clock() > first })
	h.p.Do(h.m.LeaveCall)
	h.wait("the call left", func() bool { return h.p.Read(h.m.Call).State == backend.CallNone })
	if !h.p.Read(h.m.callSince).IsZero() {
		t.Error("the time of a call that was left is kept")
	}
}

func TestCallTime(t *testing.T) {
	for d, want := range map[time.Duration]string{
		0: "0:00", 61500 * time.Millisecond: "1:01", 3600 * time.Second: "1:00:00", 3725 * time.Second: "1:02:05",
	} {
		if got := callTime(d); got != want {
			t.Errorf("callTime(%v) = %q, want %q", d, got, want)
		}
	}
}

// A second press while the system asks what to share does not ask again.
func TestShareAskedOnce(t *testing.T) {
	h := ready(t, desktop)
	h.p.Do(func(u ggui.UI) { h.m.JoinCall(u, fake.DemoVoice) })
	h.wait("the call", func() bool { return h.p.Read(h.m.Call).State == backend.CallOn })
	h.p.Do(func(u ggui.UI) {
		h.m.ToggleShare(u)
		h.m.ToggleShare(u)
	})
	h.wait("the screen shared", func() bool { return h.p.Read(h.m.Call).Sharing && !h.m.shareAsked.Load() })
	h.p.Settle(300 * time.Millisecond)
	if n := h.s.ShareTries(); n != 1 {
		t.Errorf("asked %d times", n)
	}
	// Once it has ended, it is asked again.
	h.p.Do(h.m.ToggleShare)
	h.wait("no longer shared", func() bool { return !h.p.Read(h.m.Call).Sharing })
	h.p.Do(h.m.ToggleShare)
	h.wait("the screen shared again", func() bool { return h.p.Read(h.m.Call).Sharing && h.s.ShareTries() == 2 })
}

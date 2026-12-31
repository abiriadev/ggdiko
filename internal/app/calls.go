package app

import (
	"context"
	"errors"
	"image/color"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

func equalRings(a, b []backend.Ring) bool {
	return slices.EqualFunc(a, b, func(x, y backend.Ring) bool { return x.Channel == y.Channel && slices.Equal(x.From, y.From) })
}

// JoinCall joins a voice channel, or the call of a direct message, which
// it starts if there is none.
func (m *Model) JoinCall(_ ggui.UI, channel backend.ID) {
	m.do("The call could not be joined", func(ctx context.Context, s backend.Session) error { return s.JoinCall(ctx, channel) }, nil)
}

// LeaveCall leaves the call the account is in.
func (m *Model) LeaveCall(ggui.UI) {
	m.do("The call could not be left", func(ctx context.Context, s backend.Session) error { return s.LeaveCall(ctx) }, nil)
}

// DeclineCall ends the ringing of a call.
func (m *Model) DeclineCall(_ ggui.UI, channel backend.ID) {
	m.do("The call still rings", func(ctx context.Context, s backend.Session) error { return s.DeclineCall(ctx, channel) }, nil)
}

// ToggleMute mutes the account in calls, or ends that, and ToggleDeafen
// has it hear nobody.
func (m *Model) ToggleMute(u ggui.UI) {
	muted := !u.Peek(m.Call).Muted
	m.do("The microphone was not changed", func(ctx context.Context, s backend.Session) error { return s.SetCallMuted(ctx, muted) }, nil)
}

func (m *Model) ToggleDeafen(u ggui.UI) {
	deafened := !u.Peek(m.Call).Deafened
	m.do("The sound was not changed", func(ctx context.Context, s backend.Session) error { return s.SetCallDeafened(ctx, deafened) }, nil)
}

// ToggleShare shares a screen with the call, which the system asks the
// user to choose, or ends the sharing.
func (m *Model) ToggleShare(u ggui.UI) {
	if u.Peek(m.Call).Sharing {
		m.do("The screen is still shared", func(ctx context.Context, s backend.Session) error { return s.StopSharing(ctx) }, nil)
		return
	}
	m.startShare(u)
}

// startShare asks for a screen and shares it. While it asks, another press
// does not ask again.
func (m *Model) startShare(u ggui.UI) {
	if !m.shareAsked.CompareAndSwap(false, true) {
		return
	}
	withSound := u.Peek(m.ShareSound)
	m.do("The screen could not be shared", func(ctx context.Context, s backend.Session) error {
		defer m.shareAsked.Store(false)
		// The dialog of the system waits for the user, however long.
		err := s.ShareScreen(context.WithoutCancel(ctx), withSound)
		if errors.Is(err, backend.ErrNothingChosen) {
			return nil
		}
		return err
	}, nil)
}

// WatchScreen begins to watch the screen an account shares in the call,
// which becomes the large one, and StopWatching ends that.
func (m *Model) WatchScreen(u ggui.UI, user backend.ID) {
	at := tileOf{user: user, screen: true}
	u.Set(m.watchAsked, user)
	u.Set(m.StageFocus, at)
	m.attempt(func(ctx context.Context, s backend.Session) error { return s.WatchScreen(ctx, user) }, func(u ggui.UI, err error) {
		if u.Peek(m.watchAsked) == user {
			u.Set(m.watchAsked, 0)
		}
		if err != nil {
			if u.Peek(m.StageFocus) == at {
				u.Set(m.StageFocus, tileOf{})
			}
			ui.Toast("The screen could not be watched", sentence(err)).Error().Show(u)
			return
		}
		m.awaitShape(user, 40)
	})
}

// awaitShape looks for the shape of a screen until its first picture is
// here, which nothing tells of.
func (m *Model) awaitShape(user backend.ID, tries int) {
	time.AfterFunc(250*time.Millisecond, func() {
		m.port.Post(func(u ggui.UI) {
			switch {
			case m.session == nil || m.session.Screen(user) == nil || tries == 0:
			case m.screenRatio(user) > 0:
				u.Set(m.Voices, u.Peek(m.Voices)+1)
			default:
				m.awaitShape(user, tries-1)
			}
		})
	})
}

func (m *Model) StopWatching(u ggui.UI, user backend.ID) {
	if u.Peek(m.StageFocus) == (tileOf{user: user, screen: true}) {
		u.Set(m.StageFocus, tileOf{})
	}
	m.do("The screen is still watched", func(ctx context.Context, s backend.Session) error { return s.StopWatching(ctx, user) }, nil)
}

// callChanged takes up a change of the account's call, or of who rings.
func (m *Model) callChanged(u ggui.UI, ev backend.CallChanged) {
	was := u.Peek(m.Call)
	now := m.session.Call()
	u.Set(m.Call, now)
	switch {
	case now.State != backend.CallOn:
		u.Set(m.callSince, time.Time{})
	case was.State != backend.CallOn || was.Channel != now.Channel:
		u.Set(m.callSince, time.Now())
	}
	u.Set(m.Voices, u.Peek(m.Voices)+1)
	if was.Channel != now.Channel || now.State == backend.CallNone {
		// What was chosen about one call is not of the next.
		u.Set(m.StageFocus, tileOf{})
		u.Set(m.CallNews, nil)
		m.spoke = map[backend.ID]time.Time{}
		m.setCallFull(u, false)
	}
	if ev.Err != nil && was.State == backend.CallOn && now.State == backend.CallNone {
		// One that fails on the way in is told of by JoinCall.
		ui.Toast("The call ended", sentence(ev.Err)).Error().Show(u)
	}
	before := u.Peek(m.Rings)
	rings := m.session.Rings()
	u.Set(m.Rings, rings)
	for _, r := range rings {
		if !slices.ContainsFunc(before, func(b backend.Ring) bool { return b.Channel == r.Channel }) {
			m.notifyRing(u, r)
		}
	}
}

// notifyRing tells of a call with a notification, when the window is not
// in front.
func (m *Model) notifyRing(u ggui.UI, r backend.Ring) {
	if m.notes == nil || !u.Peek(m.Notify) || u.Peek(m.Self).Status == backend.StatusDND || u.Peek(m.Focused) {
		return
	}
	n := ggui.Notification{
		ID: noteID(r.Channel), Title: "Incoming call", Body: ringNames(m, r),
		Sound: u.Peek(m.NotifySound), Group: r.Channel.String(),
	}
	if err := m.notes.Notify(n); err != nil {
		slog.Warn("showing a notification", "err", err)
		return
	}
	m.notified[r.Channel] = backend.Home
}

// ringNames says who a call is from.
func ringNames(m *Model, r backend.Ring) string {
	names := make([]string, len(r.From))
	for i, who := range r.From {
		names[i] = who.Name
	}
	if len(names) == 0 {
		return m.channelName(r.Channel)
	}
	return strings.Join(names, ", ")
}

// talkerRow is one who is in a voice channel, under it. Its list has it
// 32 apart from the next, and the last further from what follows.
func talkerRow(m *Model, channel backend.ID, t backend.Talker) ggui.Widget {
	who := t.User
	ink := color.Color(channelColor)
	pic := picture(who.AvatarURL, who.Name, 24, 12)
	if t.Speaking {
		// A ring lies on the picture of one who speaks, whose name is lit.
		ink = strongColor
		pic = widget.Stack(pic).Over(widget.EmptyBox().Radius(12).Border(2, statusOnline))
	}
	names := []ggui.Widget{widget.Flexible(callName(who, 14, 18, ggui.WeightMedium, ink))}
	if who.Tag != "" || who.Bot {
		names = append(names, authorTag(m, who))
	}
	parts := []ggui.Widget{pic, widget.Expanded(widget.Row(names...).Gap(4).Align(widget.AlignCenter))}
	marks := soundMarks(t)
	if t.Sharing {
		marks = []ggui.Widget{liveBadge()}
	}
	if icon := map[backend.DoingKind]string{backend.DoingPlay: "playing", backend.DoingListen: "music", backend.DoingWatch: "watching"}[t.Doing.Kind]; icon != "" {
		marks = append(marks, ui.Tooltip(glyph(icon, 16).Color(channelColor), t.Doing.Hint))
	}
	if len(marks) > 0 {
		parts = append(parts, widget.Row(marks...).Gap(4).Align(widget.AlignCenter))
	}
	open := ggui.State(false)
	card := ggui.If(open, func() ggui.Widget { return profilePopout(m, who, ggui.SetTo(open, false)) })
	row := widget.Popup(ui.ButtonWith(widget.Row(parts...).Gap(8).Align(widget.AlignCenter), ggui.SetTo(open, true)).
		Variant(rowQuiet).Start().Pad(3, 8).Radius(8).Name(who.Name), card).BindOpen(open).Side(widget.PopupRight).Gap(8)
	return ui.ContextMenuFunc(widget.Padding(widget.Align(widget.Column(widget.Box(row).Height(talkerHeight)).Stretch()).Top(), 0, 0, 0, 28),
		func() []ui.MenuEntry { return m.talkerEntries(channel, t, false) })
}

// talkerHeight is how tall the row of one in voice is.
const talkerHeight = 30.0

// callTint is behind the mark of a call that is on.
var callTint = color.NRGBA{0x00, 0x7f, 0x40, 0x14}

var (
	callTool = ui.NewVariant("call-tool", func(*theme.Theme) ui.ButtonStyle {
		return ui.ButtonStyle{Fill: rowTint, Hover: hoveredFill, Border: barLine, Label: strongColor, HoverLabel: strongColor}
	})
	callTall = ui.NewVariant("call-tall", func(*theme.Theme) ui.ButtonSize {
		return ui.ButtonSize{Height: 32, Radius: 8}
	})
)

// callBar is the call the account is in, over its name: where it is, and
// the buttons to mute, to deafen and to leave.
func callBar(m *Model) ggui.Widget {
	return ggui.View(m.Call, func(c backend.Call) ggui.Widget {
		if c.State == backend.CallNone {
			return ggui.Empty()
		}
		var tone color.Color = goodColor
		state := "Voice Connected"
		if c.State == backend.CallJoining {
			state, tone = "Connecting...", statusIdle
		}
		place := func() ggui.Widget {
			return widget.Text(m.callPlace(c)).Size(12).LineHeight(16.0 / 12).Weight(ggui.WeightMedium).Color(subtleColor).NoWrap().Ellipsis()
		}
		where := widget.Row(place()).Gap(4).Align(widget.AlignCenter)
		if c.Encrypted {
			where = widget.Row(
				ui.Tooltip(lucide.Lock.Icon().Size(12).Color(theme.MutedFg), "Encrypted from end to end"),
				widget.Expanded(place()),
			).Gap(4).Align(widget.AlignCenter)
		}
		lines := []ggui.Widget{
			widget.Text(state).Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).Color(tone).NoWrap().Ellipsis(),
			where,
		}
		if c.Problem != "" {
			lines = append(lines, widget.Text(c.Problem).Size(12).Color(theme.Destructive))
		}
		share := shareToggle(m, c.Sharing, c.State, 20).Size(callTall)
		if !c.Sharing {
			share = share.Variant(callTool)
		}
		return widget.Column(
			widget.Box(widget.Column(
				widget.Row(
					widget.Box(widget.Center(lucide.Rss.Icon().Size(18).Color(tone))).Size(32, 32).Radius(8).Fill(callTint),
					widget.Expanded(widget.Column(lines...).Stretch()),
					ui.Tooltip(ui.ButtonWith(glyph("hang-up", 20), m.LeaveCall).
						Variant(panelTool).Size(tool32).Name("Leave call"), "Disconnect"),
				).Gap(8).Align(widget.AlignCenter),
				// Discord has a row of wide buttons here: the screen is
				// the one this client has.
				widget.Row(widget.Expanded(ui.Tooltip(widget.Box(widget.Column(widget.Expanded(share)).Stretch()).Height(32), shareLabel(c.Sharing)))).Gap(6),
			).Gap(10).Stretch()).Pad(8, 12, 12, 12),
			ui.Divider(),
		).Stretch()
	})
}

// soundToggles are the microphone and the headphones beside the account's
// name, as Discord has them: they mute and deafen in calls.
func soundToggles(m *Model) ggui.Widget {
	type sound struct{ muted, deafened bool }
	now := ggui.Map(m.Call, func(c backend.Call) sound { return sound{c.Muted, c.Deafened} })
	return ggui.View(now, func(s sound) ggui.Widget {
		toggle := func(name string, on bool, yes, no string, do func(ggui.UI)) ggui.Widget {
			icon, look := no, soundTool
			if on {
				icon, look = yes, panelStopped
			}
			b := callToggle(name, on, glyph(icon, 20), glyph(icon, 20), do).Variant(look).Size(tool32Square)
			label := name
			if on {
				label = "Un" + strings.ToLower(name)
			}
			// Beside each is what opens its devices, the two one shape
			// with a line between them.
			return widget.Row(
				widget.Box(ui.Tooltip(b, label)).Corners(ggui.Corners{TopLeft: 8, BottomLeft: 8}).Clip(),
				widget.Box(soundMenu(m, name == "Mute", look)).Corners(ggui.Corners{TopRight: 8, BottomRight: 8}).Clip(),
			).Gap(1)
		}
		return widget.Row(
			toggle("Mute", s.muted, "mic-off", "mic", m.ToggleMute),
			toggle("Deafen", s.deafened, "headset-off", "headset", m.ToggleDeafen),
		).Gap(8)
	})
}

// callPlace names the channel of a call, with its server.
func (m *Model) callPlace(c backend.Call) string {
	if m.session == nil {
		return ""
	}
	name := m.channelName(c.Channel)
	if c.Guild == backend.Home {
		return name
	}
	for _, g := range m.guilds {
		if g.ID == c.Guild {
			return name + " / " + g.Name
		}
	}
	return name
}

// ringCards are the calls that ask for the account, each with the
// buttons to take it and to turn it down.
func ringCards(m *Model) ggui.Widget {
	return ggui.View(m.Rings, func(rings []backend.Ring) ggui.Widget {
		if len(rings) == 0 {
			return ggui.Empty()
		}
		cards := make([]ggui.Widget, 0, len(rings)+1)
		for _, r := range rings {
			cards = append(cards, widget.Box(widget.Row(
				lucide.PhoneIncoming.Icon().Size(18).Color(statusOnline),
				widget.Expanded(widget.Column(
					widget.Text("Incoming call").Size(13).Weight(ggui.WeightBold).NoWrap(),
					ui.Caption(ringNames(m, r)).NoWrap().Ellipsis(),
				).Stretch()),
				ui.Tooltip(ui.ButtonWith(lucide.Phone.Icon().Size(16), func(u ggui.UI) { m.JoinCall(u, r.Channel) }).
					Size(ui.ButtonIconSmall).Name("Answer the call of "+ringNames(m, r)), "Answer"),
				ui.Tooltip(ui.ButtonWith(lucide.PhoneOff.Icon().Size(16), func(u ggui.UI) { m.DeclineCall(u, r.Channel) }).
					Variant(ui.ButtonDestructive).Size(ui.ButtonIconSmall).Name("Decline the call of "+ringNames(m, r)), "Decline"),
			).Gap(8).Align(widget.AlignCenter)).Pad(8, 10))
		}
		cards = append(cards, ui.Divider())
		return widget.Column(cards...).Stretch()
	})
}

// callButton starts or joins the call of the shown direct message, or
// leaves it.
func callButton(m *Model) ggui.Widget {
	type place struct {
		channel backend.ID
		in      bool
	}
	at := ggui.Derived(func(r ggui.Read) place {
		c := r.Get(m.Current)
		if c.Kind != backend.KindDM && c.Kind != backend.KindGroupDM {
			return place{}
		}
		call := r.Get(m.Call)
		return place{channel: c.ID, in: call.State != backend.CallNone && call.Channel == c.ID}
	})
	return ggui.View(at, func(p place) ggui.Widget {
		switch {
		case !p.channel.Valid():
			return ggui.Empty()
		case p.in:
			return ui.Tooltip(ui.ButtonWith(lucide.PhoneOff.Icon().Size(20), m.LeaveCall).
				Variant(toolLook).Size(tool32).Name("Leave call"), "Leave call")
		}
		return ui.Tooltip(ui.ButtonWith(glyph("phone", 20), func(u ggui.UI) { m.JoinCall(u, p.channel) }).
			Variant(toolLook).Size(tool32).Name("Start Voice Call"), "Start Voice Call")
	})
}

func shareLabel(sharing bool) string {
	if sharing {
		return "Stop Streaming"
	}
	return "Share Your Screen"
}

// shareToggle shares a screen with the call, or ends that.
func shareToggle(m *Model, sharing bool, state backend.CallState, size float64) *ui.ButtonWidget {
	icon, look := "screen-share", stageTool
	if sharing {
		icon, look = "screen-stop", stageSharing
	}
	return ui.ButtonWith(glyph(icon, size), m.ToggleShare).Variant(look).Pad(0).Name(shareLabel(sharing)).
		Selected(sharing).Disabled(state != backend.CallOn)
}

// callToggle is a button that turns something of the call on and off.
func callToggle(name string, on bool, yes, no ggui.Widget, do func(ggui.UI)) *ui.ButtonWidget {
	icon, label := no, name
	if on {
		icon, label = yes, "Un"+strings.ToLower(name)
	}
	return ui.ButtonWith(icon, do).Name(label).Selected(on)
}

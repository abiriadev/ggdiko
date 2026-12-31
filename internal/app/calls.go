package app

import (
	"context"
	"errors"
	"fmt"
	"image/color"
	"log/slog"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ggstaxx/ggvd/videoview"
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
	withSound := u.Peek(m.ShareSound)
	m.do("The screen could not be shared", func(ctx context.Context, s backend.Session) error {
		// The dialog of the system waits for the user, however long.
		err := s.ShareScreen(context.WithoutCancel(ctx), withSound)
		if errors.Is(err, backend.ErrNothingChosen) {
			return nil
		}
		return err
	}, nil)
}

// WatchScreen begins to watch the screen an account shares in the call,
// and StopWatching ends that.
func (m *Model) WatchScreen(_ ggui.UI, user backend.ID) {
	m.do("The screen could not be watched", func(ctx context.Context, s backend.Session) error { return s.WatchScreen(ctx, user) }, nil)
}

func (m *Model) StopWatching(_ ggui.UI, user backend.ID) {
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

// Sidebar keys of those in a voice channel.
const talkerKey = "talker:"

// openTalker shows the profile of the one a sidebar key names.
func (m *Model) openTalker(u ggui.UI, key string) {
	channel, user, _ := strings.Cut(strings.TrimPrefix(key, talkerKey), ":")
	c, _ := strconv.ParseUint(channel, 10, 64)
	id, _ := strconv.ParseUint(user, 10, 64)
	for _, t := range m.session.Talkers(backend.ID(c)) {
		if uint64(t.User.ID) == id {
			m.ShowProfile(u, t.User)
		}
	}
}

// talkerRow is one who is in a voice channel, under it. Its list has it
// 32 apart from the next, and the last further from what follows.
func talkerRow(m *Model, channel backend.ID, t backend.Talker) ggui.Widget {
	pic := picture(t.User.AvatarURL, t.User.Name, 24, 12)
	look := rowQuiet
	if t.Speaking {
		// A ring lies on the picture of one who speaks, whose name is lit.
		look = rowUnread
		pic = widget.Stack(pic).Over(widget.EmptyBox().Radius(12).Border(2, statusOnline))
	}
	parts := []ggui.Widget{pic, widget.Expanded(widget.Text(t.User.Name).Size(14).LineHeight(18.0 / 14).Weight(ggui.WeightMedium).NoWrap().Ellipsis())}
	marks := soundMarks(t)
	if t.Sharing {
		marks = append(marks, liveBadge())
	}
	if len(marks) > 0 {
		parts = append(parts, widget.Row(marks...).Gap(4).Align(widget.AlignCenter))
	}
	key := talkerKey + channel.String() + ":" + t.User.ID.String()
	row := ui.ButtonWith(widget.Row(parts...).Gap(8).Align(widget.AlignCenter), func(u ggui.UI) { m.openTalker(u, key) }).
		Variant(look).Start().Pad(3, 8).Radius(8).Name(t.User.Name)
	return widget.Padding(widget.Align(widget.Column(widget.Box(row).Height(talkerHeight)).Stretch()).Top(), 0, 0, 0, 28)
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
		share := shareToggle(m, c, 20).Variant(callTool).Size(callTall)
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
				widget.Row(widget.Expanded(ui.Tooltip(share, shareLabel(c)))).Gap(6),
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

// liveBadge marks one who shares a screen.
func liveBadge() ggui.Widget {
	return widget.Box(widget.Text("LIVE").Size(10).Weight(ggui.WeightBold).Color(color.White).NoWrap()).
		Pad(1, 5).Radius(8).Fill(badgeFill)
}

func shareLabel(c backend.Call) string {
	if c.Sharing {
		return "Stop sharing"
	}
	return "Share your screen"
}

// shareToggle shares a screen with the call, or ends that.
func shareToggle(m *Model, c backend.Call, size float64) *ui.ButtonWidget {
	icon := lucide.ScreenShare.Icon().Size(size)
	if c.Sharing {
		icon = lucide.ScreenShareOff.Icon().Size(size)
	}
	return ui.ButtonWith(icon, m.ToggleShare).Name(shareLabel(c)).Selected(c.Sharing).Disabled(c.State != backend.CallOn)
}

// voiceStage is the talk of a channel beside its messages: the screens
// that are shared and watched, who is in it, each on a tile, and the way
// in or out.
func voiceStage(m *Model) ggui.Widget {
	type shown struct {
		channel backend.ID
		voices  int
		call    backend.Call
		invites bool
	}
	src := ggui.Derived(func(r ggui.Read) shown {
		return shown{r.Get(m.Channel), r.Get(m.Voices), r.Get(m.Call), r.Get(m.Current).CanInvite}
	})
	return ggui.View(src, func(s shown) ggui.Widget {
		if m.session == nil {
			return ggui.Empty()
		}
		talkers := m.session.Talkers(s.channel)
		in := s.call.State != backend.CallNone && s.call.Channel == s.channel
		me := m.session.Me().ID
		var screens, tiles []ggui.Widget
		for _, t := range talkers {
			if video := m.session.Screen(t.User.ID); t.Sharing && video != nil && in {
				screens = append(screens, widget.Expanded(screenView(m, t.User, video, t.User.ID == me)))
			}
		}
		// Beside screens, those in the call are small; alone or a few,
		// they are large, as Discord lays them out.
		width, height := tileSize(len(talkers))
		if !in {
			// From outside they are small, over the way in.
			width, height = 176, 99
		}
		if len(screens) > 0 {
			width, height = tileWidth/2, tileHeight/2+16
		}
		for _, t := range talkers {
			tiles = append(tiles, talkerTile(m, t, width, height))
			if t.Sharing && in && t.User.ID != me && m.session.Screen(t.User.ID) == nil {
				tiles = append(tiles, screenTile(m, t.User, width, height))
			}
		}
		var invite ggui.Action
		if s.invites {
			invite = func(u ggui.UI) { m.inviteDialog(u, u.Peek(m.Current)) }
		}
		if in && len(talkers) == 1 && len(screens) == 0 && invite != nil {
			// Alone, the tile beside one's own offers company.
			tiles = append(tiles, widget.Box(widget.Center(ui.ButtonWith(widget.Row(
				lucide.UserPlus.Icon().Size(16), widget.Text("Invite to Voice").Weight(ggui.WeightMedium),
			).Gap(8).Align(widget.AlignCenter), invite).Variant(stageQuiet).Name("Invite to Voice"))).
				Size(width, height).Radius(8).Gradient(inviteGradient))
		}
		var middle ggui.Widget = widget.Wrap(tiles...).Gap(8).RunGap(8).Align(widget.AlignCenter)
		var foot ggui.Widget = widget.EmptyBox().Height(50)
		switch {
		case !in:
			// From outside, the page says what the channel is and who is in
			// it, over the way in, as Discord's does.
			middle = widget.Column(
				middle,
				widget.EmptyBox().Height(12),
				widget.Text(m.channelName(s.channel)).Size(24).Weight(ggui.WeightBold).Color(color.White),
				widget.Text(whoTalks(talkers)).Size(14).Color(stageInk),
				widget.EmptyBox().Height(4),
				ui.ButtonWith(widget.Text("Join Voice").Weight(ggui.WeightMedium).Color(color.Black),
					func(u ggui.UI) { m.JoinCall(u, s.channel) }).Variant(stageButton).Name("Join Voice"),
			).Gap(8).Align(widget.AlignCenter)
		case s.call.State == backend.CallJoining:
			foot = widget.Box(widget.Center(widget.Text("Connecting...").Size(13).Color(stageInk))).Height(50)
		default:
			// Discord's controls: the sound, then what is shown, then the
			// way out.
			group := func(buttons ...ggui.Widget) ggui.Widget {
				return widget.Box(widget.Row(buttons...).Gap(4).Align(widget.AlignCenter)).Pad(4).Radius(12).Fill(stageGroup).Border(1, stageEdge)
			}
			control := func(b *ui.ButtonWidget, tip string) ggui.Widget {
				return ui.Tooltip(b.Variant(stageQuiet).Size(ui.ButtonIcon), tip)
			}
			mute, deafen := "Mute", "Deafen"
			if s.call.Muted {
				mute = "Unmute"
			}
			if s.call.Deafened {
				deafen = "Undeafen"
			}
			left := ggui.Widget(widget.EmptyBox().Width(40))
			if invite != nil {
				left = ui.Tooltip(ui.ButtonWith(lucide.UserPlus.Icon().Size(20).Color(stageInk), invite).
					Variant(stageQuiet).Size(ui.ButtonIcon).Name("Invite"), "Invite")
			}
			foot = widget.Row(
				left,
				widget.Spacer(),
				group(
					control(callToggle("Mute", s.call.Muted, lucide.MicOff.Icon().Size(20).Color(theme.Destructive), lucide.Mic.Icon().Size(20).Color(color.White), m.ToggleMute), mute),
					control(callToggle("Deafen", s.call.Deafened, lucide.HeadphoneOff.Icon().Size(20).Color(theme.Destructive), lucide.Headphones.Icon().Size(20).Color(color.White), m.ToggleDeafen), deafen),
				),
				group(control(shareToggle(m, s.call, 20), shareLabel(s.call))),
				ui.Tooltip(ui.ButtonWith(widget.Box(widget.Center(lucide.PhoneOff.Icon().Size(20).Color(color.White))).Size(66, 50), m.LeaveCall).
					Variant(stageLeave).Pad(0).Radius(12).Name("Leave the voice channel"), "Disconnect"),
				widget.Spacer(),
				widget.EmptyBox().Width(40),
			).Gap(8).Align(widget.AlignCenter)
		}
		// Over the tiles, at the right: what is written in the channel,
		// shown or hidden.
		chat := ggui.View(m.VoiceChat, func(on bool) ggui.Widget {
			name, icon := "Show Chat", lucide.MessageCircle
			if on {
				name, icon = "Hide Chat", lucide.MessageCircleOff
			}
			return ui.Tooltip(ui.ButtonWith(icon.Icon().Size(20).Color(stageInk), ggui.SetTo(m.VoiceChat, !on)).
				Variant(stageQuiet).Size(ui.ButtonIconSmall).Name(name), name)
		})
		rows := []ggui.Widget{
			widget.Padding(widget.Row(widget.Spacer(), chat), 8, 12, 0, 12),
			widget.Expanded(widget.Scroll(widget.Padding(widget.Center(middle), 16))),
		}
		if len(screens) > 0 {
			// The screens take the room, and those in the call a row
			// under them.
			rows = []ggui.Widget{
				widget.Padding(widget.Row(widget.Spacer(), chat), 8, 12, 0, 12),
				widget.Expanded(widget.Padding(widget.Column(screens...).Gap(12).Stretch(), 4, 12, 0, 12)),
				widget.Box(widget.Scroll(widget.Padding(widget.Row(tiles...).Gap(8), 12)).Horizontal()).Height(height + 24),
			}
		}
		rows = append(rows, widget.Padding(foot, 8, 16, 16, 16))
		return widget.Box(widget.Column(rows...).Stretch()).Fill(color.Black)
	})
}

// tileSize is how large the tiles of so many in a call are: 16 to 9,
// and smaller the more there are.
func tileSize(n int) (width, height float64) {
	switch {
	case n <= 2:
		return 440, 248
	case n <= 6:
		return 320, 180
	}
	return tileWidth, tileHeight
}

// The page of a voice channel is black, whatever the theme, as Discord's
// is.
var (
	stageGroup     = color.RGBA{0x1a, 0x1a, 0x1e, 0xff}
	stageEdge      = color.RGBA{0x2c, 0x2c, 0x32, 0xff}
	inviteGradient = ggui.LinearGradient(math.Pi/2, ggui.Stops(color.RGBA{0x2a, 0x12, 0x3a, 0xff}, color.RGBA{0x10, 0x10, 0x14, 0xff})...)
	// stageLeave is the way out of a call: red, as Discord's is.
	stageLeave = ui.NewVariant("stage-leave", func(*theme.Theme) ui.ButtonStyle {
		return ui.ButtonStyle{Fill: color.RGBA{0xd2, 0x2d, 0x39, 0xff}, Hover: color.RGBA{0xb4, 0x24, 0x2f, 0xff}, Label: color.White}
	})
	// stageQuiet is a button on the black of the stage.
	stageQuiet = ui.NewVariant("stage-quiet", func(*theme.Theme) ui.ButtonStyle {
		return ui.ButtonStyle{Fill: color.RGBA{0x1a, 0x1a, 0x1e, 0xff}, Hover: color.RGBA{0x30, 0x30, 0x38, 0xff}, Label: color.White}
	})
	stageInk    = color.RGBA{0xe3, 0xe3, 0xf0, 0xff}
	stageButton = ui.NewVariant("stage", func(*theme.Theme) ui.ButtonStyle {
		return ui.ButtonStyle{Fill: color.White, Hover: color.RGBA{0xe6, 0xe6, 0xea, 0xff}, Label: color.Black}
	})
	// tileColors are what a tile is filled with behind its face: one for
	// each account, always the same.
	tileColors = []color.RGBA{
		{0x3b, 0x5f, 0xa8, 0xff}, {0x8a, 0x5a, 0x44, 0xff}, {0x4a, 0x7a, 0x5c, 0xff}, {0x7a, 0x4a, 0x8c, 0xff},
		{0x9a, 0x6a, 0x2c, 0xff}, {0x3c, 0x7c, 0x8c, 0xff}, {0x94, 0x4a, 0x5c, 0xff}, {0x5c, 0x5c, 0x7c, 0xff},
	}
)

// whoTalks says who is in a voice channel, in a line.
func whoTalks(talkers []backend.Talker) string {
	switch n := len(talkers); n {
	case 0:
		return "No one is currently in voice"
	case 1:
		return talkers[0].User.Name + " is currently in voice"
	case 2:
		return talkers[0].User.Name + " and " + talkers[1].User.Name + " are currently in voice"
	case 3:
		return talkers[0].User.Name + ", " + talkers[1].User.Name + ", and 1 other are currently in voice"
	default:
		return fmt.Sprintf("%s, %s, and %d others are currently in voice", talkers[0].User.Name, talkers[1].User.Name, n-2)
	}
}

// callScreens is the talk of the shown channel when the account is in its
// call and a screen is shared there, and nothing otherwise.
func callScreens(m *Model) ggui.Widget {
	any := ggui.Derived(func(r ggui.Read) bool {
		call := r.Get(m.Call)
		r.Get(m.Voices)
		if m.session == nil || call.State != backend.CallOn || call.Channel != r.Get(m.Channel) {
			return false
		}
		return slices.ContainsFunc(m.session.Talkers(call.Channel), func(t backend.Talker) bool { return t.Sharing })
	})
	return ggui.View(any, func(on bool) ggui.Widget {
		if !on {
			return ggui.Empty()
		}
		return widget.Box(voiceStage(m)).Height(callScreensHeight)
	})
}

// callScreensHeight is how tall the screens of a call are over the
// messages of a direct message.
const callScreensHeight = 420

// screenView is a shared screen that shows: one that is watched, or the
// account's own.
func screenView(m *Model, who backend.User, video *videoview.Video, own bool) ggui.Widget {
	title, stop, do := "Screen of "+who.Name, "Stop watching the screen of "+who.Name, func(u ggui.UI) { m.StopWatching(u, who.ID) }
	if own {
		title, stop, do = "Your screen", "Stop sharing", func(u ggui.UI) { m.ToggleShare(u) }
	}
	return widget.Box(widget.Column(
		widget.Expanded(video.View(videoview.Options{Alt: title})),
		widget.Padding(widget.Row(
			liveBadge(),
			widget.Expanded(widget.Text(title).Size(13).NoWrap().Ellipsis()),
			ui.Tooltip(ui.ButtonWith(lucide.X.Icon().Size(14), do).Ghost().Size(ui.ButtonIconSmall).Name(stop), stop),
		).Gap(8).Align(widget.AlignCenter), 4, 8),
	).Stretch()).Radius(10).Fill(color.Black)
}

// screenTile is a screen that somebody shares and the account does not
// watch.
func screenTile(m *Model, who backend.User, width, height float64) ggui.Widget {
	watch := ui.ButtonWith(
		widget.Row(lucide.MonitorPlay.Icon().Size(16), widget.Text("Watch")).Gap(8).Align(widget.AlignCenter),
		func(u ggui.UI) { m.WatchScreen(u, who.ID) },
	).Name("Watch the screen of " + who.Name)
	if width < tileWidth {
		watch = watch.Size(ui.ButtonSmall)
	}
	return widget.Box(widget.Column(
		widget.Expanded(widget.Center(watch)),
		widget.Row(liveBadge(), widget.Text(who.Name).Size(13).NoWrap().Ellipsis()).Gap(6).Align(widget.AlignCenter),
	).Gap(6).Align(widget.AlignCenter)).Pad(8).Radius(12).Fill(theme.Card).Size(width, height)
}

// callToggle is a button that turns something of the call on and off.
func callToggle(name string, on bool, yes, no ggui.Widget, do func(ggui.UI)) *ui.ButtonWidget {
	icon, label := no, name
	if on {
		icon, label = yes, "Un"+strings.ToLower(name)
	}
	return ui.ButtonWith(icon, do).Name(label).Selected(on)
}

// talkerTile is one account on the page of a voice channel.
func talkerTile(m *Model, t backend.Talker, width, height float64) ggui.Widget {
	fill := tileColors[uint64(t.User.ID)%uint64(len(tileColors))]
	var ring color.Color = color.Black
	if t.Speaking {
		ring = statusOnline
	}
	size := float64(72)
	if width < tileWidth {
		size = 32
	}
	if width >= 320 {
		size = 80
	}
	// The name is in a dark pill at the tile's foot, and whether the
	// account is muted in the other corner, as in Discord.
	pill := func(w ggui.Widget) ggui.Widget {
		return widget.Box(w).Pad(4, 8).Radius(8).Fill(color.RGBA{0, 0, 0, 0x99})
	}
	foot := []ggui.Widget{pill(widget.Text(t.User.Name).Size(13).Color(color.White).NoWrap().Ellipsis()), widget.Spacer()}
	switch {
	case t.Deafened:
		foot = append(foot, pill(lucide.HeadphoneOff.Icon().Size(14).Color(color.White)))
	case t.Muted:
		foot = append(foot, pill(lucide.MicOff.Icon().Size(14).Color(color.White)))
	}
	return widget.Box(widget.Box(widget.Stack(
		widget.Center(face(t.User, size)),
	).Over(widget.Align(widget.Row(foot...).Gap(6).Align(widget.AlignCenter)).Bottom(), ggui.EdgeInsets{Left: 8, Right: 8, Bottom: 8})).
		Radius(8).Fill(fill).Size(width-4, height-4)).
		Pad(2).Radius(10).Fill(ring)
}

// The size of a tile on the page of a voice channel: 16 to 9.
const (
	tileWidth  = 240
	tileHeight = 135
)

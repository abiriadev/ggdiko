package app

import (
	"context"
	"image/color"
	"log/slog"
	"slices"
	"strconv"
	"strings"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// speaks reports whether a channel of the kind is one to talk in.
func speaks(k backend.ChannelKind) bool { return k == backend.KindVoice || k == backend.KindStage }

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

// callChanged takes up a change of the account's call, or of who rings.
func (m *Model) callChanged(u ggui.UI, ev backend.CallChanged) {
	was := u.Peek(m.Call)
	now := m.session.Call()
	u.Set(m.Call, now)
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

// talkerEntries are the rows under a voice channel: who is in it.
func talkerEntries(m *Model, c backend.Channel) []ui.SidebarEntry {
	if m.session == nil {
		return nil
	}
	var out []ui.SidebarEntry
	for _, t := range m.session.Talkers(c.ID) {
		var ring color.Color = theme.Card
		if t.Speaking {
			ring = statusOnline
		}
		face := widget.Box(picture(t.User.AvatarURL, t.User.Name, 24, 12)).Pad(2).Radius(14).Fill(ring)
		entry := ui.SidebarItem(talkerKey+c.ID.String()+":"+t.User.ID.String(), t.User.Name).
			Size(ui.SidebarSizeLarge).Leading(widget.Padding(face, 0, 0, 0, 16))
		switch {
		case t.Deafened:
			entry = entry.Action(lucide.HeadphoneOff.Icon().Size(14).Color(theme.MutedFg))
		case t.Muted:
			entry = entry.Action(lucide.MicOff.Icon().Size(14).Color(theme.MutedFg))
		}
		out = append(out, entry)
	}
	return out
}

// callBar is the call the account is in, over its name: where it is, and
// the buttons to mute, to deafen and to leave.
func callBar(m *Model) ggui.Widget {
	return ggui.View(m.Call, func(c backend.Call) ggui.Widget {
		if c.State == backend.CallNone {
			return ggui.Empty()
		}
		state, tone := "Voice connected", statusOnline
		if c.State == backend.CallJoining {
			state, tone = "Connecting...", statusIdle
		}
		where := widget.Row(ui.Caption(m.callPlace(c)).NoWrap().Ellipsis()).Gap(4).Align(widget.AlignCenter)
		if c.Encrypted {
			where = widget.Row(
				ui.Tooltip(lucide.Lock.Icon().Size(12).Color(theme.MutedFg), "Encrypted from end to end"),
				widget.Expanded(ui.Caption(m.callPlace(c)).NoWrap().Ellipsis()),
			).Gap(4).Align(widget.AlignCenter)
		}
		lines := []ggui.Widget{
			widget.Row(
				lucide.Signal.Icon().Size(14).Color(tone),
				widget.Text(state).Size(13).Weight(ggui.WeightBold).Color(tone).NoWrap(),
			).Gap(6).Align(widget.AlignCenter),
			where,
		}
		if c.Problem != "" {
			lines = append(lines, widget.Text(c.Problem).Size(12).Color(theme.Destructive))
		}
		toggle := func(name string, on bool, yes, no ggui.Widget, do func(ggui.UI)) ggui.Widget {
			icon, label := no, name
			if on {
				icon, label = yes, "Un"+strings.ToLower(name)
			}
			return ui.Tooltip(ui.ButtonWith(icon, do).Ghost().Size(ui.ButtonIconSmall).Name(label).Selected(on), label)
		}
		return widget.Column(
			widget.Box(widget.Column(
				widget.Row(
					widget.Expanded(widget.Column(lines...).Gap(2).Stretch()),
					ui.Tooltip(ui.ButtonWith(lucide.PhoneOff.Icon().Size(16), m.LeaveCall).
						Variant(ui.ButtonDestructive).Size(ui.ButtonIconSmall).Name("Leave call"), "Leave call"),
				).Gap(8).Align(widget.AlignCenter),
				widget.Row(
					toggle("Mute", c.Muted, lucide.MicOff.Icon().Size(16), lucide.Mic.Icon().Size(16), m.ToggleMute),
					toggle("Deafen", c.Deafened, lucide.HeadphoneOff.Icon().Size(16), lucide.Headphones.Icon().Size(16), m.ToggleDeafen),
				).Gap(4),
			).Gap(6).Stretch()).Pad(8, 10),
			ui.Divider(),
		).Stretch()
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
	for _, g := range m.session.Guilds() {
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
			return ui.Tooltip(ui.ButtonWith(lucide.PhoneOff.Icon().Size(18), m.LeaveCall).
				Ghost().Size(ui.ButtonIconSmall).Name("Leave call"), "Leave call")
		}
		return ui.Tooltip(ui.ButtonWith(lucide.Phone.Icon().Size(18), func(u ggui.UI) { m.JoinCall(u, p.channel) }).
			Ghost().Size(ui.ButtonIconSmall).Name("Call"), "Call")
	})
}

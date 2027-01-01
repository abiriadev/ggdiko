package app

import (
	"context"
	"fmt"
	"image/color"
	"time"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// inVoice is what is said of one who is in voice.
const inVoice = "In voice"

// voiceMark is what stands before it.
func voiceMark(size float64) ggui.Widget { return glyph("voice", size).Color(statusVoice) }

// inVoiceNow are those in the voice channels of the shown server.
func (m *Model) inVoiceNow() ggui.Source[map[backend.ID]bool] {
	return ggui.Derived(func(r ggui.Read) map[backend.ID]bool {
		r.Get(m.Voices)
		out := map[backend.ID]bool{}
		for _, c := range r.Get(m.Channels) {
			if m.session == nil || !c.Kind.Speaks() {
				continue
			}
			for _, t := range m.session.Talkers(c.ID) {
				out[t.User.ID] = true
			}
		}
		return out
	}).WithEqual(func(a, b map[backend.ID]bool) bool {
		if len(a) != len(b) {
			return false
		}
		for id := range a {
			if !b[id] {
				return false
			}
		}
		return true
	})
}

// voiceInfo is what a voice channel has at the end of its row: how many
// are in it of how many may be, or how long the talk there has gone on.
func voiceInfo(m *Model, r sideRow) ggui.Widget {
	c := r.channel
	switch {
	case c.UserLimit > 0:
		// The row stays while others come and go.
		return ggui.View(ggui.Map(m.Voices, func(int) int {
			if m.session == nil {
				return 0
			}
			return len(m.session.Talkers(c.ID))
		}), func(n int) ggui.Widget { return limitChip(n, c.UserLimit) })
	case r.busy && !r.room.Since.IsZero():
		return clockSince(m.Now, r.room.Since)
	case r.in:
		// Discord did not say yet since when: the account knows of itself.
		return callTimer(m)
	}
	return nil
}

// limitChip is how many are in a voice channel, and how many may be.
func limitChip(n, limit int) ggui.Widget {
	figure := func(n int) ggui.Widget {
		return widget.Text(fmt.Sprintf("%02d", n)).Size(12).LineHeight(16.0 / 12).Weight(ggui.WeightMedium).Color(subtleColor).NoWrap()
	}
	// The second half leans into the first.
	return widget.Box(widget.Row(
		widget.Box(widget.Align(figure(n)).Left()).Size(22, 18).Pad(0, 0, 0, 4),
		widget.SVGFrom(art("slant")).Size(6, 18).Color(theme.SidebarAccent),
		widget.Box(widget.Align(figure(limit)).Left()).Size(20, 18).Pad(0, 0, 0, 2).Fill(theme.SidebarAccent),
	)).Radius(10).Clip().Fill(panelFill).Border(1, theme.InputBorder)
}

// callTimer counts how long the account has been in its call.
func callTimer(m *Model) ggui.Widget {
	return ggui.View(m.callSince, func(since time.Time) ggui.Widget {
		if since.IsZero() {
			return ggui.Empty()
		}
		return clockSince(time.Now, since)
	})
}

// clockSince counts the time from a moment on.
func clockSince(clock func() time.Time, since time.Time) ggui.Widget {
	return ggui.Component(func(b ggui.Build) ggui.Widget {
		at := func() string { return callTime(max(clock().Sub(since), 0)) }
		now := ggui.State(at())
		ctx, stop := context.WithCancel(context.Background())
		b.OnCleanup(stop)
		port := b.Port()
		go func() {
			tick := time.NewTicker(time.Second)
			defer tick.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-tick.C:
					port.Post(func(u ggui.UI) { u.Set(now, at()) })
				}
			}
		}()
		return widget.TextOf(now).Size(12).Font(ggui.DefaultMonoFont()).Color(goodColor).NoWrap()
	})
}

// callTime writes a length of time as a clock does.
func callTime(d time.Duration) string {
	s := int(d / time.Second)
	if s >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", s/3600, s/60%60, s%60)
	}
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

// mutedByYou says of somebody that the account chose not to hear it.
const mutedByYou = "Muted by you"

// soundMarks are the marks of one who does not speak or does not hear, red
// where that is the server's doing. mine is that the account does not
// want to hear it.
func soundMarks(t backend.Talker, mine bool) []ggui.Widget {
	mark := func(name, label string, byServer bool) ggui.Widget {
		var ink color.Color = channelColor
		if byServer {
			ink, label = stoppedInk, "Server "+label
		}
		return ui.Tooltip(glyph(name, 16).Color(ink), label)
	}
	var out []ggui.Widget
	switch {
	case mine:
		out = append(out, mark("mic-mine", mutedByYou, false))
	case t.Muted:
		out = append(out, mark("mic-off", "Muted", t.ServerMuted))
	}
	if t.Deafened {
		out = append(out, mark("headset-off", "Deafened", t.ServerDeafened))
	}
	return out
}

// voiceBadge marks on the rail a server, or a folder of some, whose voice
// channels somebody talks in: in green the one whose call the account is
// in, else in the ground's color, and none of a muted one.
func voiceBadge(m *Model, guilds []backend.Guild, entry ggui.Widget) ggui.Widget {
	type mark struct {
		icon string
		own  bool
	}
	at := ggui.Combine(m.Call, m.Voiced, func(c backend.Call, voiced map[backend.ID]backend.Voiced) mark {
		most, live := backend.VoicedNot, false
		for _, g := range guilds {
			if c.State != backend.CallNone && c.Guild == g.ID {
				switch {
				case g.Live.ID.Valid() && g.Live.Channel == c.Channel:
					return mark{"events", true}
				case c.Sharing:
					return mark{"watching", true}
				}
				return mark{"voice", true}
			}
			if !g.Muted {
				live = live || g.Live.ID.Valid()
				most = max(most, voiced[g.ID])
			}
		}
		if live {
			return mark{icon: "events"}
		}
		return mark{icon: []string{"", "voice", "watching"}[most]}
	})
	badge := ggui.View(at, func(b mark) ggui.Widget {
		if b.icon == "" {
			return ggui.Empty()
		}
		ink, fill := color.Color(strongColor), color.Color(theme.Sidebar)
		label := "Somebody is in voice"
		switch b.icon {
		case "watching":
			label = "Somebody shares a screen"
		case "events":
			label = "An event goes on"
		}
		if b.own {
			ink, fill, label = color.White, statusOnline, "In voice here"
		}
		return widget.Semantics(widget.Box(widget.Box(widget.Center(glyph(b.icon, 12).Color(ink))).Size(16, 16).Radius(8).Fill(fill)).
			Pad(3).Radius(11).Fill(theme.Sidebar), ggui.RoleText, label)
	})
	return widget.Stack(entry).Over(nudged(widget.Align(badge).Right().Top(), 3, -3))
}

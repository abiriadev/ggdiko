package app

import (
	"context"
	"image/color"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/platform"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

var (
	callTool = ui.NewVariant("call-tool", func(*theme.Theme) ui.ButtonStyle {
		return ui.ButtonStyle{Fill: rowTint, Hover: hoveredFill, Border: barLine, Label: strongColor, HoverLabel: strongColor}
	})
	callTall = ui.NewVariant("call-tall", func(*theme.Theme) ui.ButtonSize {
		return ui.ButtonSize{Height: 32, Radius: 8}
	})
	callBare = ui.NewVariant("call-bare", func(*theme.Theme) ui.ButtonStyle {
		return ui.ButtonStyle{Label: strongColor, HoverLabel: strongColor}
	})
	callFlat = ui.NewVariant("call-flat", func(*theme.Theme) ui.ButtonSize { return ui.ButtonSize{Radius: 8} })
)

// callTint is behind the mark of a call that is on.
var callTint = color.NRGBA{0x00, 0x7f, 0x40, 0x14}

// callBar is the call the account is in, over its name: where it is and
// how it goes, and the buttons to share a screen and to leave.
func callBar(m *Model) ggui.Widget {
	return ggui.View(m.Call, func(c backend.Call) ggui.Widget {
		if c.State == backend.CallNone {
			return ggui.Empty()
		}
		share := shareToggle(m, c.Sharing, c.State, 20).Size(callTall)
		if !c.Sharing {
			share = share.Variant(callTool)
		}
		about := widget.Column(widget.Row(
			widget.Expanded(callState(m, c)),
			noiseButton(m),
			ui.Tooltip(ui.ButtonWith(glyph("hang-up", 20), m.LeaveCall).
				Variant(panelTool).Size(tool32).Name("Leave call"), "Disconnect"),
		).Gap(4).Align(widget.AlignCenter)).Stretch()
		if c.Problem != "" {
			about = widget.Column(about, widget.Text(c.Problem).Size(12).Color(theme.Destructive)).Gap(4).Stretch()
		}
		parts := []ggui.Widget{}
		if c.Sharing {
			parts = append(parts, sharingRow(m), ui.Divider())
		}
		return widget.Column(append(parts,
			widget.Box(widget.Column(
				about,
				// Discord has a row of wide buttons here: the screen is
				// the one this client has.
				widget.Row(widget.Expanded(ui.Tooltip(widget.Box(widget.Column(widget.Expanded(share)).Stretch()).Height(32), shareLabel(c.Sharing)))).Gap(8),
			).Gap(10).Stretch()).Pad(10, 12, 12, 12),
			ui.Divider(),
		)...).Stretch()
	})
}

// sharingRow says over the call that the account shares its screen, and
// ends it.
func sharingRow(m *Model) ggui.Widget {
	return widget.Box(widget.Row(
		widget.Box(widget.Center(glyph("watching", 20).Color(strongColor))).Size(32, 32).Radius(8).Fill(rowTint),
		widget.Expanded(widget.Text("Go Live").Size(16).LineHeight(18.0/16).Weight(ggui.WeightMedium).Color(strongColor).NoWrap()),
		ui.Tooltip(ui.ButtonWith(glyph("screen-stop", 20), m.ToggleShare).Variant(panelTool).Size(tool32).Name("End the stream"), "Stop Streaming"),
	).Gap(8).Align(widget.AlignCenter)).Height(56).Pad(0, 12)
}

// callState is the mark of a call, whether it is connected and where it
// is. It opens what is known of the connection.
func callState(m *Model, c backend.Call) ggui.Widget {
	return everySecond(m.callLine, func(line ggui.Source[backend.CallLine]) ggui.Widget { return callStateOf(m, c, line) })
}

func callStateOf(m *Model, c backend.Call, line ggui.Source[backend.CallLine]) ggui.Widget {
	var tone color.Color = goodColor
	state := "Voice Connected"
	if c.State == backend.CallJoining {
		state, tone = "Connecting...", statusIdle
	}
	over := ggui.State(false)
	said := ggui.Map(over, func(in bool) string {
		if in && c.State == backend.CallOn {
			return "Voice Details"
		}
		return state
	})
	mark := widget.Box(widget.Center(lucide.Rss.Icon().Size(18).Color(tone))).Size(32, 32).Radius(8).Fill(callTint)
	face := widget.Row(
		ggui.View(ggui.Map(line, func(l backend.CallLine) string { return lastPing(l) }), func(ms string) ggui.Widget {
			if ms == "" {
				return mark
			}
			return ui.Tooltip(mark, ms)
		}),
		widget.Expanded(widget.Column(
			widget.Switcher(said, func(s string) ggui.Widget {
				return widget.Text(s).Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).Color(tone).NoWrap().Ellipsis()
			}).Slide(0, 8).Duration(220*time.Millisecond),
			widget.Text(m.callPlace(c)).Size(12).LineHeight(16.0/12).Weight(ggui.WeightMedium).Color(subtleColor).NoWrap().Ellipsis(),
		).Stretch()),
	).Gap(8).Align(widget.AlignCenter)
	if c.State != backend.CallOn {
		return face
	}
	open := ggui.State(false)
	pop := ui.PopoverWith(face, ggui.If(open, func() ggui.Widget { return connectionCard(m, line) })).
		BindOpen(open).Name(state).Side(widget.PopupTop).Align(widget.PopupStart).Gap(16).Width(300).Pad(16)
	pop.Trigger().Variant(callBare).Size(callFlat).Start().Pad(0)
	return widget.Within(pop).OnHover(func(in bool) { ggui.RunAction(ggui.SetTo(over, in)) })
}

func (m *Model) callLine() backend.CallLine {
	if m.session == nil {
		return backend.CallLine{}
	}
	return m.session.CallLine()
}

// everySecond is a value that is read anew every second while w shows.
func everySecond[T any](read func() T, w func(ggui.Source[T]) ggui.Widget) ggui.Widget {
	return ggui.Component(func(b ggui.Build) ggui.Widget {
		now := ggui.State(read()).WithEqual(func(a, b T) bool { return false })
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
					port.Post(func(u ggui.UI) { u.Set(now, read()) })
				}
			}
		}()
		return w(now)
	})
}

// lastPing is how long the server took to answer last, or "".
func lastPing(l backend.CallLine) string {
	if len(l.Pings) == 0 {
		return ""
	}
	return millis(l.Pings[len(l.Pings)-1].Took)
}

func millis(d time.Duration) string {
	return strconv.Itoa(int(math.Round(float64(d)/float64(time.Millisecond)))) + " ms"
}

// averagePing is how long the server took on the average.
func averagePing(l backend.CallLine) string {
	if len(l.Pings) == 0 {
		return ""
	}
	var sum time.Duration
	for _, p := range l.Pings {
		sum += p.Took
	}
	return millis(sum / time.Duration(len(l.Pings)))
}

// Where Discord explains the connection of a call.
const (
	helpConnection = "https://support.discord.com/hc/en-us/articles/360045138471"
	helpEncryption = "https://support.discord.com/hc/en-us/articles/25968222946071"
)

// connectionCard is what is known of the connection of a call, and what to
// compare to know that nobody else hears it.
func connectionCard(m *Model, line ggui.Source[backend.CallLine]) ggui.Widget {
	at := ggui.State(0)
	tabs := ggui.View(at, func(now int) ggui.Widget {
		var tabs []ggui.Widget
		for i, name := range []string{"Connection", "Privacy"} {
			look, bar := inboxTabLook, widget.EmptyBox().Height(2)
			if i == now {
				look, bar = inboxTabShown, bar.Fill(brandColor).Radius(1)
			}
			tabs = append(tabs, widget.Column(
				ui.ButtonWith(widget.Text(name).Weight(ggui.WeightSemibold).NoWrap(), ggui.SetTo(at, i)).Name(name).Variant(look).Size(inboxTabSize).Pad(0).Selected(i == now),
				bar,
			).Stretch())
		}
		return widget.Column(widget.Row(tabs...).Gap(24), ui.Divider()).Stretch()
	})
	link := func(text, url string) widget.TextSpan {
		return widget.Span(text).Color(linkColor).OnTap(func() { _ = platform.OpenURL(url) })
	}
	small := func(spans ...widget.TextSpan) ggui.Widget {
		return widget.RichText(spans...).Size(12).LineHeight(16.0 / 12).Color(subtleColor)
	}
	secret := ggui.Map(line, func(l backend.CallLine) string { return l.Code })
	banner := ggui.View(secret, func(code string) ggui.Widget {
		if code == "" {
			return ggui.Empty()
		}
		return widget.Box(widget.Row(
			lucide.Lock.Icon().Size(12).Color(goodColor),
			widget.Text("End-to-end encrypted").Size(12).LineHeight(16.0/12).Weight(ggui.WeightMedium).Color(goodColor).NoWrap(),
		).Gap(4).Align(widget.AlignCenter)).Height(24).Pad(0, 8).Radius(8).Fill(callTint)
	})
	connection := func() ggui.Widget {
		return widget.Column(
			widget.Semantics(pingGraph(line), ggui.RoleImage, "Ping over time"),
			widget.Column(
				widget.Text(m.callServer()).Size(14).LineHeight(18.0/14).Weight(ggui.WeightSemibold).Color(strongColor).NoWrap().Ellipsis(),
				ggui.View(line, func(l backend.CallLine) ggui.Widget {
					return widget.Column(
						small(widget.Span("Average ping: "), widget.Span(cmp(averagePing(l), "...")).Weight(ggui.WeightBold)),
						small(widget.Span("Last ping: "), widget.Span(cmp(lastPing(l), "...")).Weight(ggui.WeightBold)),
					)
				}),
			).Gap(4).Stretch(),
			small(widget.Span("You may notice delayed audio at 250 ms or higher. If the problem persists, disconnect and try again. See our "),
				link("troubleshooting guide", helpConnection), widget.Span(" for more assistance.")),
			banner,
		).Gap(16).Stretch()
	}
	privacy := func() ggui.Widget {
		return ggui.View(secret, func(code string) ggui.Widget {
			if code == "" {
				return small(widget.Span("This call is not encrypted from end to end now, so there is no code to compare."))
			}
			return widget.Column(
				widget.Text("Voice Privacy Code").Size(14).LineHeight(18.0/14).Weight(ggui.WeightSemibold).Color(strongColor).NoWrap(),
				small(widget.Span("A new code is generated when people join or leave this call. "),
					link("Learn more about end-to-end encryption.", helpEncryption)),
				codeGrid(code),
				copyWide(code),
				ui.Divider(),
				small(widget.Span("Only you and your friends on this call can hear you. Nobody else \u2013 not even Wumpus \u2013 can listen in!")),
				banner,
			).Gap(16).Stretch()
		})
	}
	return widget.Column(tabs, ggui.View(at, func(i int) ggui.Widget {
		if i == 1 {
			return privacy()
		}
		return connection()
	})).Gap(16).Stretch()
}

// callServer names the server of the call, or who it is with.
func (m *Model) callServer() string {
	var c backend.Call
	ggui.RunAction(func(u ggui.UI) { c = u.Peek(m.Call) })
	place := m.callPlace(c)
	if _, server, ok := strings.Cut(place, " / "); ok {
		return server
	}
	return place
}

// codeGrid is a privacy code, five digits at a time in two rows of three.
func codeGrid(code string) ggui.Widget {
	var lines []ggui.Widget
	for row := 0; row < 2; row++ {
		var parts []ggui.Widget
		for i := row * 3; i < row*3+3 && 5*i+5 <= len(code); i++ {
			parts = append(parts, widget.Expanded(widget.Center(
				widget.Text(code[5*i:5*i+5]).Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).Font(ggui.DefaultMonoFont()).Color(color.White).NoWrap())))
		}
		lines = append(lines, widget.Row(parts...).Gap(8))
	}
	return widget.Semantics(widget.Box(widget.Column(lines[0],
		widget.EmptyBox().Height(1).Fill(stageEdge), lines[1]).Gap(16).Stretch()).Pad(16, 12).Radius(8).Fill(color.Black),
		ggui.RoleText, "Voice privacy code "+code)
}

// copyWide copies something, and says so for a while.
func copyWide(text string) ggui.Widget {
	done := ggui.State(false)
	return ggui.View(done, func(on bool) ggui.Widget {
		label := "Copy"
		if on {
			label = "Copied"
		}
		return ui.ButtonWith(widget.Center(widget.Text(label).Size(14).LineHeight(18.0/14).Weight(ggui.WeightMedium).NoWrap()), func(u ggui.UI) {
			ggui.CurrentClipboard().Write(text)
			u.Set(done, true)
		}).Variant(callTool).Size(callTall).Name(label + " the code")
	})
}

// graphLeaf draws the pings of a call over time.
type graphLeaf struct{ line ggui.Source[backend.CallLine] }

func pingGraph(line ggui.Source[backend.CallLine]) ggui.Widget {
	return ggui.Custom(func(*ggui.Mount) *graphLeaf { return &graphLeaf{line} })
}

func (g *graphLeaf) Layout(lc *ggui.Layout, c ggui.Constraints) ggui.Size {
	lc.Present()
	return ggui.Sz(268, 85)
}

// pingScale is the top of the graph: a whole fifty over all in it.
func pingScale(pings []backend.Ping) float64 {
	top := 100.0
	for _, p := range pings {
		if ms := float64(p.Took) / float64(time.Millisecond); ms > top {
			top = math.Ceil(ms/50) * 50
		}
	}
	return top
}

func (g *graphLeaf) Paint(pc *ggui.Paint) {
	const lead, foot = 30.0, 18.0
	r, dst, pings := pc.Rect(), pc.Canvas(), pc.Get(g.line).Pings
	dst.FillRoundRect(r, 8, color.Black)
	style := ggui.TextStyle{Size: 10, LineHeight: 1.2, Color: stageFaint}
	left, top := r.Origin.X+lead, r.Origin.Y+8
	wide, high := r.Size.W-lead-8, r.Size.H-foot-8
	most := pingScale(pings)
	for i := range 3 {
		y := top + high*float64(i)/2
		dst.StrokeLine(ggui.Pt(left, y), ggui.Pt(left+wide, y), 1, stageEdge)
		dst.DrawTextStyle(strconv.Itoa(int(most*float64(2-i)/2)), style, ggui.Pt(r.Origin.X+6, y-6))
	}
	if len(pings) == 0 {
		return
	}
	// Ten minutes at the most, and never less than one.
	first, last := pings[0].At, pings[len(pings)-1].At
	span := max(last.Sub(first), time.Minute)
	from := last.Add(-span)
	x := func(t time.Time) float64 { return left + wide*float64(t.Sub(from))/float64(span) }
	step := time.Minute
	for span/step > 4 {
		step *= 2
	}
	for t := from.Truncate(step).Add(step); !t.After(last); t = t.Add(step) {
		label := t.Format("15:04")
		if at := x(t); at+14 < r.Origin.X+r.Size.W {
			dst.DrawTextStyle(label, style, ggui.Pt(at-dst.TextStyleWidth(label, style)/2, r.Origin.Y+r.Size.H-foot+3))
		}
	}
	y := func(p backend.Ping) float64 {
		return top + high*(1-float64(p.Took)/float64(time.Millisecond)/most)
	}
	for i := 1; i < len(pings); i++ {
		dst.StrokeLine(ggui.Pt(x(pings[i-1].At), y(pings[i-1])), ggui.Pt(x(pings[i].At), y(pings[i])), 2, blurple)
	}
}

// noiseButton opens the choice whether the noise around the microphone is
// taken out of its sound.
func noiseButton(m *Model) ggui.Widget {
	clean := m.noiseChoice()
	open := ggui.State(false)
	icon := ggui.View(clean, func(on bool) ggui.Widget {
		if on {
			return glyph("noise", 20)
		}
		return glyph("noise-off", 20)
	})
	pop := ui.PopoverWith(icon, ggui.If(open, func() ggui.Widget {
		return widget.Column(
			widget.Row(widget.Expanded(widget.Text("Noise Suppression").Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).Color(strongColor).NoWrap()),
				toggle("Noise Suppression", clean, nil)).Align(widget.AlignCenter),
			widget.Text("Takes fans, keyboards and other noise around you out of what your microphone picks up. It happens on this computer.").
				Size(14).LineHeight(18.0/14).Color(subtleColor),
		).Gap(8).Stretch()
	})).BindOpen(open).Name("Noise Suppression options").Side(widget.PopupTop).Align(widget.PopupEnd).Width(280).Pad(16)
	pop.Trigger().Variant(panelTool).Size(tool32)
	return ui.Tooltip(pop, "Noise Suppression")
}

// noiseChoice is whether the noise is taken out of the microphone.
func (m *Model) noiseChoice() ggui.Binding[bool] {
	return soundField(m, func(p SoundPrefs) bool { return !p.KeepNoise }, func(p *SoundPrefs, v bool) { p.KeepNoise = !v })
}

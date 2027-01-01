package app

import (
	"fmt"
	"image/color"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// talkFaces is how many of those in a voice channel the card of a screen
// shows.
const talkFaces = 3

// talkCard is the card of the voice channel an account is in, or of the
// screen it shares there: on the small card of the account, with the way
// into the channel. It is nil where there is none, or none that Discord
// tells of.
func talkCard(m *Model, p backend.Profile, look profileLook, shut ggui.Action) (card ggui.Widget, sharing bool) {
	if m.session == nil || p.Status == backend.StatusOffline || p.Status == backend.StatusInvisible {
		return nil, false
	}
	seat, ok := m.session.SeatOf(p.User.ID)
	if !ok || p.Private && !seat.Sharing {
		return nil, false
	}
	var guild backend.Guild
	ggui.RunAction(func(ggui.UI) {
		for _, g := range m.guilds {
			if g.ID == seat.Guild {
				guild = g
			}
		}
	})
	away := func(do ggui.Action) ggui.Action {
		return func(u ggui.UI) {
			shut(u)
			m.port.Post(do)
		}
	}
	join := away(func(u ggui.UI) { m.JoinCall(u, seat.Channel) })
	kind, icon, open := "In voice", "voice", "Open Voice"
	label := "Join Voice"
	if seat.Stage {
		kind, icon, open, label = "In a stage", "stage", "Open Stage", "Join Stage"
	}
	quiet := color.Color(subtleColor)
	if look.themed {
		quiet = channelColor
	}
	small := func(text string, ink color.Color) *widget.TextWidget {
		return widget.Text(text).Size(12).LineHeight(16.0 / 12).Color(ink).NoWrap().Ellipsis()
	}
	// The name of the channel leads into it, where one may go.
	leads := func(w ggui.Widget) ggui.Widget {
		if !seat.Connects {
			return w
		}
		return widget.Pointer(w).Cursor(ggui.CursorShapePointer).OnTap(join)
	}
	talkers := m.session.Talkers(seat.Channel)

	var body ggui.Widget
	head := []ggui.Widget{widget.Flexible(small(kind, theme.Fg).Weight(ggui.WeightMedium))}
	if seat.Sharing {
		head = []ggui.Widget{widget.Flexible(small("Streaming", theme.Fg).Weight(ggui.WeightMedium)), liveBadge()}
		const width = popoutWidth - 32 - 2*9
		still := widget.Box(screenStill(m, p.User, 1)).Size(width, width*9.0/16).Radius(8).Clip().Fill(theme.Bg)
		var screen ggui.Widget = still
		if seat.Connects {
			over := ggui.State(false)
			screen = widget.Within(widget.Pointer(widget.Stack(still).Over(ggui.If(over, func() ggui.Widget {
				return widget.Center(widget.Box(widget.Text("Watch Stream").Size(14).LineHeight(18.0/14).Weight(ggui.WeightMedium).Color(color.White).NoWrap()).
					Pad(7, 16).Radius(8).Fill(color.NRGBA{A: 0x99}))
			}))).Cursor(ggui.CursorShapePointer).OnTap(away(func(u ggui.UI) { m.watchFrom(u, seat.Channel, p.User.ID) }))).
				OnHover(func(in bool) { ggui.RunAction(ggui.SetTo(over, in)) })
		}
		faces := make([]ggui.Widget, 0, talkFaces+1)
		for _, t := range talkers[:min(len(talkers), talkFaces)] {
			faces = append(faces, picture(t.User.AvatarURL, t.User.Name, 16, 8))
		}
		if more := len(talkers) - talkFaces; more > 0 {
			faces = append(faces, widget.Box(widget.Center(small(fmt.Sprintf("+%d", more), quiet))).Height(16).MinWidth(16).Pad(0, 4).Radius(8).Fill(theme.SidebarAccent))
		}
		body = widget.Column(screen, ui.Divider(), widget.Row(
			ui.Tooltip(serverFace(guild.IconURL, guild.Name, 16, 4), guild.Name),
			lucide.ChevronRight.Icon().Size(12).Color(quiet),
			widget.Expanded(widget.Row(glyph(icon, 12).Color(quiet), widget.Flexible(leads(small(seat.Name, quiet)))).Gap(2).Align(widget.AlignCenter)),
			widget.Row(faces...).Gap(-3),
		).Gap(4).Align(widget.AlignCenter)).Gap(8).Stretch()
	} else {
		lines := []ggui.Widget{
			widget.Row(glyph(icon, 12).Color(theme.Fg),
				widget.Flexible(leads(widget.Text(seat.Name).Size(14).LineHeight(18.0/14).Weight(ggui.WeightSemibold).NoWrap().Ellipsis()))).Gap(2).Align(widget.AlignCenter),
			small("in "+guild.Name, theme.Fg),
		}
		if room := m.session.Room(seat.Channel); room.Status != "" {
			lines = append(lines, widget.Padding(small(room.Status, quiet), 4, 0, 0, 0))
		}
		body = widget.Row(talkTile(talkers), widget.Expanded(widget.Column(lines...).Stretch())).Gap(8).Align(widget.AlignCenter)
	}
	rows := []ggui.Widget{widget.Row(head...).Gap(4).Align(widget.AlignCenter), body}
	if seat.Connects && p.User.ID != m.self {
		rows = append(rows, ggui.View(ggui.Map(m.Call, func(c backend.Call) bool {
			return c.State != backend.CallNone && c.Channel == seat.Channel
		}), func(there bool) ggui.Widget {
			name, act := label, join
			if there {
				name, act = open, away(func(u ggui.UI) { m.openCall(u, seat.Guild, seat.Channel) })
			}
			return widget.Padding(widget.Box(widget.Row(widget.Expanded(ui.ButtonWith(
				widget.Text(name).Size(14).LineHeight(18.0/14).Weight(ggui.WeightMedium).NoWrap(), act).Name(name).Secondary().Pad(0, 12).Radius(8))).Stretch()).Height(32), 4, 0, 0, 0)
		}))
	}
	return widget.Box(widget.Column(rows...).Gap(8).Stretch()).Pad(8).Radius(8).Fill(look.glass()).Border(1, look.edge()), seat.Sharing
}

// talkTile is a tile with the faces of up to four of those in a voice
// channel, strewn over it, the last of them a count where there are more.
func talkTile(talkers []backend.Talker) ggui.Widget {
	type spot struct{ x, y, size float64 }
	spots := [][]spot{
		{{15, 15, 28}},
		{{7, 7, 20}, {25, 25, 26}},
		{{10, 5, 18}, {31, 15, 22}, {5, 29, 24}},
		{{5, 5, 22}, {33, 7, 18}, {7, 33, 18}, {31, 31, 22}},
	}
	tile := widget.Stack(widget.EmptyBox().Size(58, 58))
	if len(talkers) > 0 {
		at := spots[min(len(talkers), len(spots))-1]
		more := len(talkers) - len(at) + 1
		// A count of two digits has the larger of the last two places.
		count := 1
		if more >= 10 {
			count = 3
		}
		for i, s := range at {
			var face ggui.Widget = picture(talkers[i].User.AvatarURL, talkers[i].User.Name, s.size, s.size/2)
			if len(talkers) > len(spots) && i == count {
				say := fmt.Sprintf("+%d", more)
				if more > 99 {
					say = ">99"
				}
				face = widget.Box(widget.Center(widget.Text(say).Size(11).Weight(ggui.WeightSemibold).NoWrap())).
					Size(s.size, s.size).Radius(s.size / 2).Fill(theme.Popover)
			}
			ring := widget.Box(face).Pad(2).Radius(s.size/2 + 2).Fill(theme.Popover)
			tile = tile.Over(widget.Align(widget.Padding(ring, s.y-2, 0, 0, s.x-2)).Left().Top())
		}
	}
	return widget.Box(tile).Size(60, 60).Radius(8).Fill(pollTile).Border(1, theme.Border)
}

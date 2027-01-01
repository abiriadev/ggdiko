package app

import (
	"time"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/platform"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// statusURL is where Discord tells how its servers are.
const statusURL = "https://discordstatus.com"

// Variables for the tests, which do not wait as long.
var (
	// lostAfter is how long the client stays as it was once the connection
	// is gone, and slowAfter how long the loading screen is there before it
	// offers help.
	lostAfter = 25 * time.Second
	slowAfter = 10 * time.Second
)

// loadingTip is a thing to know: the keys to press, if any, and what about
// them.
type loadingTip struct{ before, keys, after string }

var loadingTips = []loadingTip{
	{keys: "shift+esc", after: "to mark an entire server as read."},
	{keys: "cmd+k", after: "to quickly find a previous conversation or channel."},
	{keys: "alt+up", after: "to go to the channel above."},
	{before: "Drop a file on a channel to share it there."},
	{before: "Make roles with unique colors easier to read in Accessibility Settings."},
}

// loadingView is what fills the window until there is something to show,
// as in Discord: the mark, a thing to know, and where to look when it
// takes long.
func loadingView(m *Model) ggui.Widget {
	slow := ggui.State(false)
	tip := loadingTips[int(m.Now().Unix()/7)%len(loadingTips)]
	said := func(s string) ggui.Widget {
		return widget.Text(s).Size(16).LineHeight(1.25).Color(theme.Fg).Align(.5)
	}
	var line ggui.Widget = said(tip.before)
	if tip.keys != "" {
		line = widget.Center(widget.Row(keyCaps(tip.keys), widget.Flexible(said(tip.after))).Gap(4).Align(widget.AlignStart))
	}
	middle := widget.Box(widget.Column(
		widget.Padding(widget.Center(widget.Box(widget.Center(glyph("discord", 70).Color(strongColor))).Height(150)), 25, 0, 0, 0),
		widget.Text("Did you know").Size(16).LineHeight(4.0/3).Weight(ggui.WeightMedium).Color(subtleColor).Align(.5),
		line,
	).Gap(8).Stretch()).Width(300)
	help := ggui.If(slow, func() ggui.Widget {
		return widget.Padding(widget.Column(
			widget.Text("Connection problems?").Size(14).LineHeight(1).Color(theme.Fg).NoWrap(),
			ui.ButtonWith(widget.Text("Server Status").Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).NoWrap(),
				func(ggui.UI) { _ = platform.OpenURL(statusURL) }).Variant(textLink).Pad(0).Radius(0).Name("Server Status"),
		).Gap(8).Align(widget.AlignCenter), 0, 0, 32, 0)
	})
	view := widget.Stack(widget.EmptyBox()).Expand().
		Over(widget.EmptyBox().Fill(theme.Sidebar), ggui.EdgeInsets{}).
		Over(widget.Center(middle), ggui.EdgeInsets{}).
		Over(widget.Align(help).At(.5, 1), ggui.EdgeInsets{})
	return ggui.Component(func(b ggui.Build) ggui.Widget {
		wait := time.AfterFunc(slowAfter, func() { m.port.Post(func(u ggui.UI) { u.Set(slow, true) }) })
		b.OnCleanup(func() { wait.Stop() })
		return widget.Pointer(view).OnDown(func(ggui.PointerEvent) {})
	})
}

// connection takes up that the connection came or went. The client is left
// as it is for a while, and then the loading screen covers it.
func (m *Model) connection(u ggui.UI, now backend.ConnState) {
	was := u.Peek(m.Conn)
	u.Set(m.Conn, now)
	if now == backend.Connected {
		u.Set(m.Lost, false)
		if was != backend.Connected {
			// What was asked for while the connection was down never went
			// out: the members of the shown channel are asked for again.
			m.refreshMembers(u)
		}
		return
	}
	if was != backend.Connected {
		return
	}
	m.losses++
	loss := m.losses
	time.AfterFunc(lostAfter, func() {
		m.port.Post(func(u ggui.UI) {
			if m.losses == loss && u.Peek(m.Conn) != backend.Connected && u.Peek(m.Phase) == PhaseReady {
				u.Set(m.Lost, true)
			}
		})
	})
}

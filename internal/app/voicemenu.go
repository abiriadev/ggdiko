package app

import (
	order "cmp"
	"context"
	"image"
	"image/color"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// heardKey names a sound of the others': the voice of an account, or the
// sound of the screens it shares.
type heardKey struct {
	user   backend.ID
	screen bool
}

func (k heardKey) String() string {
	if k.screen {
		return k.user.String() + "/screen"
	}
	return k.user.String()
}

func parseHeard(s string) (heardKey, bool) {
	user, screen := strings.CutSuffix(s, "/screen")
	id, err := strconv.ParseUint(user, 10, 64)
	return heardKey{backend.ID(id), screen}, err == nil
}

// Heard is how one account is heard on this computer: its loudness in
// percent less 100, so that nothing said is as it comes, and whether it is
// not heard at all.
type Heard struct {
	More  float64 `json:"more,omitempty"`
	Muted bool    `json:"muted,omitempty"`
}

func (h Heard) sound() backend.TalkerSound {
	return backend.TalkerSound{Volume: (100 + h.More) / 100, Muted: h.Muted}
}

// hearing are the choices of how one account is heard, to bind controls to.
type hearing struct {
	volume ggui.Binding[float64]
	muted  ggui.Binding[bool]
}

func (m *Model) heardAs(k heardKey) hearing {
	set := func(u ggui.UI, change func(*Heard)) {
		all := maps.Clone(u.Peek(m.Heard))
		if all == nil {
			all = map[heardKey]Heard{}
		}
		h := all[k]
		change(&h)
		all[k] = h
		if h == (Heard{}) {
			delete(all, k)
		}
		u.Set(m.Heard, all)
		if m.session != nil {
			m.session.SetTalkerSound(k.user, k.screen, h.sound())
		}
	}
	return hearing{
		volume: ggui.Bind(func(r ggui.Read) float64 { return 100 + r.Get(m.Heard)[k].More },
			func(u ggui.UI, v float64) { set(u, func(h *Heard) { h.More = math.Round(v) - 100 }) }),
		muted: ggui.Bind(func(r ggui.Read) bool { return r.Get(m.Heard)[k].Muted },
			func(u ggui.UI, on bool) { set(u, func(h *Heard) { h.Muted = on }) }),
	}
}

// menuSlider is a slider with its name in the place of a menu's entry. A
// menu gives what leads an entry the room of an icon: this takes its own.
type menuSlider struct{ *widget.BoxWidget }

const menuSliderWidth = 182

func (s menuSlider) Layout(_ ggui.Constraints, env ggui.Env) ggui.Size {
	return s.BoxWidget.Layout(ggui.Tight(ggui.Sz(menuSliderWidth, 44)), env)
}

func sliderEntry(name string, value ggui.Binding[float64]) ui.MenuEntry {
	return ui.MenuItem("", nil).Name(name + " row").Leading(menuSlider{widget.Box(widget.Column(
		widget.Text(name).Size(14).LineHeight(18.0/14).Weight(ggui.WeightMedium).NoWrap(),
		ui.Slider(value, 0, 200).Step(1).LargeStep(10).Name(name),
	).Gap(6).Stretch())})
}

// silentEntry leaves those who show nothing out of the call's page.
func (m *Model) silentEntry() ui.MenuEntry {
	return ui.MenuCheck("Show Non-Video Participants", m.ShowSilent)
}

// talkerEntries are what the menu of one who is in a voice channel or a
// call offers, in the order of Discord's: in the list of channels, or on
// its tile.
func (m *Model) talkerEntries(channel backend.ID, t backend.Talker, tile bool) []ui.MenuEntry {
	who := t.User
	entries := []ui.MenuEntry{m.posted("Profile", func(u ggui.UI) { m.ShowProfile(u, who) })}
	if !tile {
		entries = append(entries, m.mentionEntry(who))
	}
	var call backend.Call
	ggui.RunAction(func(u ggui.UI) { call = u.Peek(m.Call) })
	if who.ID == m.self {
		entries = append(entries, ui.MenuSeparator(),
			ui.MenuItem("Mute", m.ToggleMute).Checked(call.Muted),
			ui.MenuItem("Deafen", m.ToggleDeafen).Checked(call.Deafened))
		if guild := m.guildOfTalk(channel); guild.Valid() && guild != backend.Home {
			entries = append(entries, m.posted("Edit Per-server Profile", func(u ggui.UI) { m.openServerProfile(u, guild) }))
		}
		if tile {
			entries = append(entries, ui.MenuSeparator(), m.silentEntry())
		}
		return m.withID(entries, "Copy User ID", who.ID)
	}
	how := m.heardAs(heardKey{user: who.ID})
	entries = append(entries,
		ui.MenuItem("Message", func(u ggui.UI) { m.MessageUser(u, who.ID) }))
	if !who.Bot {
		entries = append(entries, ui.MenuItem("Start a Call", func(u ggui.UI) { m.callUser(who.ID) }))
	}
	entries = append(entries,
		m.noteEntry(who),
		ui.MenuSeparator(),
		sliderEntry("User Volume", how.volume),
		ui.MenuSeparator(),
		ui.MenuCheck("Mute", how.muted))
	guild := m.guildNow(m.guildOfTalk(channel))
	if t.Below && guild.May.Has(backend.MayRenameOthers) {
		entries = append(entries, m.posted("Change Nickname", func(u ggui.UI) { m.nicknameDialog(u, guild, who, "", nil) }))
	}
	entries = append(entries, ui.MenuSeparator())
	if to := m.inviteOver(who, guild.ID); to != nil {
		entries = append(entries, to)
	}
	entries = append(entries, m.relationEntries(who)...)
	if tile {
		entries = append(entries, ui.MenuSeparator(), m.silentEntry())
	}
	if more := m.rulerEntries(guild, channel, t); len(more) > 0 {
		entries = append(append(entries, ui.MenuSeparator()), more...)
	}
	return m.withID(entries, "Copy User ID", who.ID)
}

// inviteOver is the choice of another server to invite an account to, or
// nil where there is none. Whether they are in it already is not known.
func (m *Model) inviteOver(who backend.User, but backend.ID) ui.MenuEntry {
	if m.session == nil || who.Bot {
		return nil
	}
	var to []ui.MenuEntry
	for _, g := range m.guilds {
		at := inviteTarget(m.session.Channels(g.ID), 0)
		if g.ID == but || !at.ID.Valid() {
			continue
		}
		to = append(to, ui.MenuItem(g.Name, func(ggui.UI) {
			m.do("The invite was not sent", func(ctx context.Context, s backend.Session) error {
				link, err := s.CreateInvite(ctx, at.ID, backend.DefaultInvite)
				if err != nil {
					return err
				}
				return sendTo(ctx, s, who.ID, link)
			}, nil)
		}))
	}
	if len(to) == 0 {
		return nil
	}
	return ui.Submenu("Invite to Server", to...)
}

// sendTo writes something to an account in its direct messages.
func sendTo(ctx context.Context, s backend.Session, who backend.ID, text string) error {
	dm, err := s.OpenDM(ctx, who)
	if err != nil {
		return err
	}
	_, err = s.Send(ctx, dm, backend.Outgoing{Content: text})
	return err
}

// guildOfTalk is the server of a voice channel, or Home.
func (m *Model) guildOfTalk(channel backend.ID) (guild backend.ID) {
	ggui.RunAction(func(u ggui.UI) {
		if c := u.Peek(m.Call); c.State != backend.CallNone && c.Channel == channel {
			guild = c.Guild
			return
		}
		guild = u.Peek(m.Guild)
	})
	return guild
}

// rulerEntries are what one who runs a server can do to another in a voice
// channel of it.
func (m *Model) rulerEntries(g backend.Guild, channel backend.ID, t backend.Talker) []ui.MenuEntry {
	if m.session == nil || !g.ID.Valid() || g.ID == backend.Home {
		return nil
	}
	who, may := t.User, m.session.Room(channel).May
	does := func(failed string, work func(context.Context, backend.Session) error) ggui.Action {
		return func(ggui.UI) { m.do(failed, work, nil) }
	}
	var entries []ui.MenuEntry
	if may.Has(backend.MayMoveOthers) {
		var to []ui.MenuEntry
		for _, c := range m.session.Channels(g.ID) {
			if c.Kind.Speaks() && c.ID != channel {
				to = append(to, ui.MenuItem(c.Name, does("They were not moved", func(ctx context.Context, s backend.Session) error {
					return s.MoveTalker(ctx, g.ID, who.ID, c.ID)
				})))
			}
		}
		if len(to) > 0 {
			entries = append(entries, ui.Submenu("Move to", to...), ui.MenuSeparator())
		}
	}
	if may.Has(backend.MayMuteOthers) {
		entries = append(entries, ui.MenuItem("Server Mute", does("They were not muted", func(ctx context.Context, s backend.Session) error {
			return s.SetServerMuted(ctx, g.ID, who.ID, !t.ServerMuted)
		})).Checked(t.ServerMuted).Destructive())
	}
	if may.Has(backend.MayDeafenOthers) {
		entries = append(entries, ui.MenuItem("Server Deafen", does("They were not deafened", func(ctx context.Context, s backend.Session) error {
			return s.SetServerDeafened(ctx, g.ID, who.ID, !t.ServerDeafened)
		})).Checked(t.ServerDeafened).Destructive())
	}
	if may.Has(backend.MayMoveOthers) {
		entries = append(entries, ui.MenuItem("Disconnect", does("They were not disconnected", func(ctx context.Context, s backend.Session) error {
			return s.MoveTalker(ctx, g.ID, who.ID, 0)
		})).Destructive())
	}
	if !t.Below {
		return entries
	}
	if g.May.Has(backend.MayTimeOut) && !who.Bot {
		var spans []ui.MenuEntry
		for _, d := range timeouts {
			spans = append(spans, ui.MenuItem("For "+span(d), does("That did not work", func(ctx context.Context, s backend.Session) error {
				return s.TimeOut(ctx, g.ID, who.ID, d)
			})))
		}
		entries = append(entries, ui.Submenu("Timeout "+who.Name, spans...))
	}
	none := func() {}
	if g.May.Has(backend.MayKick) {
		entries = append(entries, m.posted("Kick "+who.Name, func(u ggui.UI) { m.kickDialog(u, g, who, none) }).Destructive())
	}
	if g.May.Has(backend.MayBan) {
		entries = append(entries, m.posted("Ban "+who.Name, func(u ggui.UI) { m.banDialog(u, g, who, none) }).Destructive())
	}
	return entries
}

// callUser starts a call with an account, in its direct messages.
func (m *Model) callUser(who backend.ID) {
	m.do("The call could not be started", func(ctx context.Context, s backend.Session) error {
		c, err := s.OpenDM(ctx, who)
		if err != nil {
			return err
		}
		return s.JoinCall(ctx, c)
	}, nil)
}

// screenEntries are what the menu of a shared screen offers.
func (m *Model) screenEntries(t stageTile) []ui.MenuEntry {
	who := t.talker.User
	switch {
	case t.own:
		return append(m.sharingEntries(), ui.MenuSeparator(), m.silentEntry())
	case !t.watched:
		return []ui.MenuEntry{ui.MenuItem("Watch Stream", func(u ggui.UI) { m.WatchScreen(u, who.ID) })}
	}
	how := m.heardAs(heardKey{who.ID, true})
	return []ui.MenuEntry{
		ui.MenuItem("Stop Watching", func(u ggui.UI) { m.StopWatching(u, who.ID) }).Leading(glyph("screen-stop", 20)),
		ui.MenuSeparator(),
		ui.MenuCheck("Mute", how.muted),
		sliderEntry("Stream Volume", how.volume),
	}
}

// sharingEntries are what can be done with the screen the account shares.
func (m *Model) sharingEntries() []ui.MenuEntry {
	return []ui.MenuEntry{
		ui.MenuItem("Stop Streaming", m.ToggleShare).Leading(glyph("screen-stop", 20)).Destructive(),
		ui.MenuItem("Change Stream", m.changeShare).Leading(glyph("screen-share", 20)),
	}
}

// changeShare shares another screen in the place of the one that is.
func (m *Model) changeShare(u ggui.UI) {
	m.do("The screen is still shared", func(ctx context.Context, s backend.Session) error { return s.StopSharing(ctx) },
		func(u ggui.UI) { m.port.Post(m.startShare) })
}

// stageEntries are the "More Options" of a call.
func (m *Model) stageEntries(plan ggui.Source[stagePlan]) []ui.MenuEntry {
	var entries []ui.MenuEntry
	var at backend.Channel
	ggui.RunAction(func(u ggui.UI) { at = u.Peek(m.Current) })
	if at.CanInvite {
		entries = append(entries, m.posted("Invite to Voice", m.inviteToCall).Leading(glyph("invite", 20)), ui.MenuSeparator())
	}
	return append(entries,
		ui.MenuCheck("Grid View", ggui.Bind(func(r ggui.Read) bool { return !r.Get(plan).focused }, func(u ggui.UI, on bool) {
			to := tileOf{}
			if p := u.Peek(plan); !on && len(p.tiles) > 0 && !p.tiles[0].invite {
				to = p.tiles[0].tileOf
			}
			u.Set(m.StageFocus, to)
		})),
		m.silentEntry(),
		ui.MenuCheck("Show New Message Previews", ggui.Bind(func(r ggui.Read) bool { return !r.Get(m.NoNews)[at.ID] }, func(u ggui.UI, on bool) {
			off := maps.Clone(u.Peek(m.NoNews))
			if off == nil {
				off = map[backend.ID]bool{}
			}
			if off[at.ID] = !on; on {
				delete(off, at.ID)
				u.Set(m.CallNews, nil)
			}
			u.Set(m.NoNews, off)
		})),
		ui.MenuSeparator(),
		m.posted("Voice & Video Settings", m.openVoice).Leading(glyph("gear", 20)))
}

// showVoiceChat shows what is written in the voice channel beside the
// call, or hides it.
func (m *Model) showVoiceChat(u ggui.UI, on bool) {
	u.Set(m.VoiceChat, on)
	if on {
		u.Set(m.VoiceNews, 0)
		u.Set(m.CallNews, nil)
		m.markRead(u)
	}
}

// chatHidden is whether the shown channel is one of voice whose messages
// do not show.
func (m *Model) chatHidden(u ggui.UI) bool {
	return u.Peek(m.Current).Kind.Speaks() && !u.Peek(m.VoiceChat)
}

// How many of the latest messages show beside a call, and for how long
// after the last came.
const (
	newsMost = 3
	newsStay = 10 * time.Second
)

// tellNews takes up a message written in the shown voice channel while its
// messages are hidden.
func (m *Model) tellNews(u ggui.UI, msg backend.Message) {
	if msg.ChannelID != u.Peek(m.Channel) || !m.chatHidden(u) || msg.Author.ID == m.self {
		return
	}
	u.Set(m.VoiceNews, u.Peek(m.VoiceNews)+1)
	if u.Peek(m.NoNews)[msg.ChannelID] || u.Peek(m.Call).Channel != msg.ChannelID {
		return
	}
	news := append(slices.Clone(u.Peek(m.CallNews)), msg)
	u.Set(m.CallNews, news[max(0, len(news)-newsMost):])
	m.ageNews(newsStay)
}

// ageNews takes the messages beside the call away some time after the last
// of them came, but not from under the pointer.
func (m *Model) ageNews(d time.Duration) {
	m.newsAt = time.Now().Add(d)
	due := m.newsAt
	time.AfterFunc(d, func() {
		m.port.Post(func(u ggui.UI) {
			switch {
			case due != m.newsAt:
			case m.newsHeld:
				m.ageNews(newsStay)
			default:
				u.Set(m.CallNews, nil)
			}
		})
	})
}

// callNews are the latest messages of a call whose messages are hidden.
func callNews(m *Model) ggui.Widget {
	return ggui.View(m.CallNews, func(news []backend.Message) ggui.Widget {
		if len(news) == 0 {
			return ggui.Empty()
		}
		rows := make([]ggui.Widget, 0, len(news))
		for _, msg := range news {
			text := previewText(m, msg.Content)
			if text == "" {
				text = "Sent an attachment"
			}
			fill, edge := color.Color(stageGroup), color.Color(stageEdge)
			if msg.MentionsMe {
				fill, edge = color.RGBA{0x2c, 0x25, 0x12, 0xff}, color.RGBA{0x6b, 0x57, 0x1c, 0xff}
			}
			bubble := widget.Box(widget.Text(text).Size(14).LineHeight(18.0/14).Color(stageInk).NoWrap().Ellipsis()).
				Pad(6, 12).Radius(16).Fill(fill).Border(1, edge)
			rows = append(rows, widget.Align(widget.Row(widget.Flexible(bubble), picture(msg.Author.AvatarURL, msg.Author.Name, 32, 16)).
				Gap(8).Align(widget.AlignCenter)).Right())
		}
		return widget.Within(widget.Semantics(widget.Pointer(widget.Box(widget.Column(rows...).Gap(8).Stretch()).Width(304)).
			Cursor(ggui.CursorShapePointer).OnTap(func(u ggui.UI) { m.showVoiceChat(u, true) }), ggui.RoleButton, "New messages, show chat")).
			OnHover(func(over bool) { m.newsHeld = over })
	})
}

// setCallFull has the call take the whole screen, or gives it back.
func (m *Model) setCallFull(u ggui.UI, on bool) {
	if on == u.Peek(m.CallFull) {
		return
	}
	if w := ggui.CurrentWindow(); w != nil {
		w.SetFullscreen(on)
	}
	u.Set(m.CallFull, on)
	if !on {
		m.fullCall.Dismiss()
		return
	}
	m.fullCall = u.Present(ggui.NewOverlay(ggui.OverlaySpec{
		Layer: ggui.LayerModal, Modal: true, TrapFocus: true, DismissOnEsc: true,
		OnDismiss: func() { m.port.Post(func(u ggui.UI) { m.setCallFull(u, false) }) },
		Build:     func(func()) ggui.Widget { return voiceStage(m, true) },
	}))
}

// roomStatus is the line over a voice channel, with what it marks drawn as
// in a message.
func roomStatus(m *Model, status string, ink color.Color) *widget.RichTextWidget {
	return topicLine(m, status).Size(12).LineHeight(16.0 / 12).Color(ink)
}

// statusLimit is how long the status of a voice channel can be.
const statusLimit = 500

// statusDialog writes the line over a voice channel.
func (m *Model) statusDialog(u ggui.UI, c backend.Channel) {
	if m.session == nil {
		return
	}
	draft := ggui.State(m.session.Room(c.ID).Status)
	var shown ggui.OverlayHandle
	save := func(u ggui.UI) {
		text := strings.TrimSpace(u.Peek(draft))
		if len([]rune(text)) > statusLimit {
			text = string([]rune(text)[:statusLimit])
		}
		shown.Dismiss()
		m.do("The status was not set", func(ctx context.Context, s backend.Session) error { return s.SetRoomStatus(ctx, c.ID, text) }, nil)
	}
	emoji := pickerButton(m, glyph("emoji", 20).Color(subtleColor), "Pick an emoji", nil, tabEmoji, picks{emoji: func(u ggui.UI, e backend.Emoji) {
		text := e.Name
		if e.ID.Valid() {
			text = "<:" + e.Name + ":" + e.ID.String() + ">"
			if e.Animated {
				text = "<a" + text[1:]
			}
		}
		u.Set(draft, u.Peek(draft)+text)
	}})
	art := widget.Box(widget.Center(widget.Stack(
		widget.Box(widget.Center(glyph("chat", 64).Color(blurple))).Size(108, 108).Radius(54).Fill(color.NRGBA{0xff, 0xff, 0xff, 0x1f}),
	).Over(widget.Align(glyph("voice", 32).Color(color.White)).Right().Bottom()))).Height(148).
		Gradient(ggui.LinearGradient(math.Pi/2, ggui.Stops(color.NRGBA{0x58, 0x4a, 0xc8, 0xb0}, color.NRGBA{0x58, 0x4a, 0xc8, 0})...))
	line := func(text string, size, height float64, weight ggui.FontWeight, ink color.Color) ggui.Widget {
		return widget.Text(text).Size(size).LineHeight(height / size).Weight(weight).Color(ink).Align(0.5)
	}
	shown = modal{
		title: "Set Channel Status", width: modalWidth,
		head: widget.Column(art, widget.Padding(widget.Column(
			line("What are we chatting about?", 24, 32, ggui.WeightSemibold, strongColor),
			line("Let others know what you're up to in the voice channel!", 16, 20, ggui.WeightRegular, subtleColor),
		).Gap(8).Stretch(), 0, 32)).Stretch(),
		body: widget.Column(
			widget.Text("Status").Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).Color(strongColor),
			field(widget.Row(widget.Expanded(widget.AutoFocus(widget.TextInput(draft).Name("Status").Placeholder("Set a channel status").
				Style(ggui.TextStyle{Size: 16}).OnSubmit(func(string) { ggui.RunAction(save) }))), emoji).Align(widget.AlignCenter), 46),
		).Gap(8).Stretch(),
		buttons: []*ui.ButtonWidget{
			ui.Button("Cancel", func(ggui.UI) { shown.Dismiss() }).Secondary(),
			ui.Button("Set Status", save),
		},
	}.show(u)
}

// callGround is what a tile is filled with behind its face: the two colors
// of the account's profile where they are known, as a gradient, and else
// the color its picture is mostly of.
func callGround(m *Model, u backend.User, face ggui.Widget) ggui.Widget {
	for key, kept := range m.profiles {
		if t := kept.profile.Theme; key.user == u.ID && t[0] != 0 && t[1] != 0 {
			return widget.Box(face).Gradient(ggui.LinearGradient(math.Pi/2,
				ggui.Stops(blend(rgb(t[0]), tileBase, .2), blend(rgb(t[1]), tileBase, .6))...))
		}
	}
	url := u.AvatarURL
	if c, ok := pictureInks.Load(url); ok {
		return widget.Box(face).Fill(c.(color.RGBA))
	}
	ink := ggui.State(screenFill)
	ggui.RunAction(func(ui ggui.UI) {
		ui.Async(url, func(ctx context.Context, url string) (color.RGBA, error) {
			img, err := loadImage(ctx, url)
			if err != nil {
				return color.RGBA{}, err
			}
			return dominant(img), nil
		}, func(set ggui.UI, c color.RGBA, err error) {
			if err != nil {
				return
			}
			pictureInks.Store(url, c)
			set.Set(ink, c)
		})
	})
	return widget.Box(face).BindFill(ggui.Map(ink, func(c color.RGBA) color.Color { return c }))
}

// tileBase is what the colors of a profile are mixed into.
var tileBase = color.RGBA{0x24, 0x24, 0x29, 0xff}

// blend is so much of a color in another.
func blend(c, in color.RGBA, much float64) color.RGBA {
	mix := func(a, b uint8) uint8 { return uint8(math.Round(float64(a)*much + float64(b)*(1-much))) }
	return color.RGBA{mix(c.R, in.R), mix(c.G, in.G), mix(c.B, in.B), 0xff}
}

// pictureInks are the dominant colors of pictures, by their addresses.
var pictureInks sync.Map

// colorBox is a box of the color space, each channel in 32 steps, and the
// pixels in it. It may be larger than they are spread.
type colorBox struct {
	lo, hi [3]int
	px     [][3]uint8
}

func (b colorBox) volume() int {
	v := 1
	for ch := range 3 {
		v *= b.hi[ch] - b.lo[ch] + 1
	}
	return v
}

// split cuts a box in two across its longest side, on the larger half of
// where its middle pixel is. It follows quantize.js, which Discord has,
// to the step.
func (b colorBox) split() (colorBox, colorBox, bool) {
	ch := 0
	for i := range 3 {
		if b.hi[i]-b.lo[i] > b.hi[ch]-b.lo[ch] {
			ch = i
		}
	}
	lo, hi := b.lo[ch], b.hi[ch]
	px := slices.Clone(b.px)
	slices.SortStableFunc(px, func(x, y [3]uint8) int { return order.Compare(x[ch]>>3, y[ch]>>3) })
	first, last := int(px[0][ch]>>3), int(px[len(px)-1][ch]>>3)
	if first == last && lo == hi {
		return b, colorBox{}, false
	}
	middle := int(px[len(px)/2][ch] >> 3)
	cut := middle
	if left, right := middle-lo, hi-middle; left <= right {
		cut = min(hi-1, middle+right/2)
	} else {
		cut = max(lo, (2*middle-2-left)/2)
	}
	// Neither side is left empty, where that can be helped.
	cut = max(cut, first)
	if cut >= last && last > first {
		// Down to where something is above it.
		for cut >= last {
			cut--
		}
	}
	at := slices.IndexFunc(px, func(p [3]uint8) bool { return int(p[ch]>>3) > cut })
	if at < 0 {
		at = len(px)
	}
	one, two := colorBox{b.lo, b.hi, px[:at]}, colorBox{b.lo, b.hi, px[at:]}
	one.hi[ch], two.lo[ch] = cut, cut+1
	return one, two, len(two.px) > 0
}

// dominant is the color of the largest of the five groups the median cut
// makes of a picture, which is what Discord fills a tile with.
func dominant(img image.Image) color.RGBA {
	if c, ok := foremost(img); ok {
		return c
	}
	return screenFill
}

// foremost is that color, or false for a picture of which nothing counts:
// what is seen through and what is white do not.
func foremost(img image.Image) (color.RGBA, bool) {
	var px [][3]uint8
	b, n := img.Bounds(), 0
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if n++; n%10 != 1 {
				continue
			}
			c := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
			if c.A >= 125 && !(c.R > 250 && c.G > 250 && c.B > 250) {
				px = append(px, [3]uint8{c.R, c.G, c.B})
			}
		}
	}
	if len(px) == 0 {
		return color.RGBA{}, false
	}
	all := colorBox{lo: [3]int{31, 31, 31}, px: px}
	for _, p := range px {
		for ch := range 3 {
			all.lo[ch], all.hi[ch] = min(all.lo[ch], int(p[ch]>>3)), max(all.hi[ch], int(p[ch]>>3))
		}
	}
	boxes := []colorBox{all}
	// The one that counts most is split, until there are enough of them or
	// it cannot be.
	grow := func(to int, weight func(colorBox) int) {
		for len(boxes) < to {
			slices.SortStableFunc(boxes, func(x, y colorBox) int { return order.Compare(weight(y), weight(x)) })
			one, two, ok := boxes[0].split()
			if !ok {
				return
			}
			boxes[0] = one
			boxes = append(boxes, two)
		}
	}
	grow(4, func(b colorBox) int { return len(b.px) })
	byBoth := func(b colorBox) int { return len(b.px) * b.volume() }
	grow(5, byBoth)
	best := slices.MaxFunc(boxes, func(x, y colorBox) int { return order.Compare(byBoth(x), byBoth(y)) })
	var sum [3]int
	for _, p := range best.px {
		for ch := range 3 {
			sum[ch] += int(p[ch]>>3)*8 + 4 // the middle of its step
		}
	}
	n = len(best.px)
	return color.RGBA{uint8(sum[0] / n), uint8(sum[1] / n), uint8(sum[2] / n), 0xff}, true
}

// roomAt is what the row of a voice channel shows of it.
func (m *Model) roomAt(c backend.Channel) (backend.VoiceRoom, bool) {
	if !c.Kind.Speaks() || m.session == nil {
		return backend.VoiceRoom{}, false
	}
	return m.session.Room(c.ID), len(m.session.Talkers(c.ID)) > 0
}

// roomLine is what stands under the name of a voice channel: its status,
// or for those in it the way to set one, or nothing.
func roomLine(m *Model, c backend.Channel, room backend.VoiceRoom, in bool) ggui.Widget {
	switch {
	case room.Status != "":
		return roomStatus(m, room.Status, theme.MutedFg)
	case in && room.May.Has(backend.MaySetVoiceStatus):
		return widget.Row(
			ui.ButtonWith(widget.Row(widget.Text("Set a channel status").Size(12).LineHeight(16.0/12).Weight(ggui.WeightMedium).NoWrap(),
				lucide.Pencil.Icon().Size(12)).Gap(4).Align(widget.AlignCenter),
				func(ggui.UI) { m.port.Post(func(u ggui.UI) { m.statusDialog(u, c) }) }).
				Variant(rowTool).Pad(0).Name("Set a channel status"),
		)
	}
	return nil
}

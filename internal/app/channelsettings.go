package app

import (
	"context"
	"image/color"
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/icons"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// editChannel opens the settings of a channel or a category, over the whole
// window as those of a server.
func (m *Model) editChannel(_ ggui.UI, c backend.Channel) {
	if m.session == nil {
		return
	}
	g := m.guildNow(c.GuildID)
	what := "Channel"
	if c.Kind == backend.KindCategory {
		what = "Category"
	}
	var pages []fullPage
	add := func(may bool, name, mark string, body func() ggui.Widget) {
		if may {
			pages = append(pages, fullPage{settingsPage: settingsPage{name: name, group: noGroup, mark: mark, body: func(ggui.Action) ggui.Widget { return body() }}})
		}
	}
	add(true, "Overview", "info", func() ggui.Widget { return channelOverview(m, c) })
	add(c.CanPermit, "Permissions", "hash-lock", func() ggui.Widget { return permissionsPage(m, g, c) })
	if c.Kind != backend.KindCategory {
		add(true, "Invites", "invite", func() ggui.Widget {
			return refreshing(func(again ggui.Action) ggui.Widget { return inviteTable(m, c.GuildID, c.ID, again) })
		})
		add(g.May.Has(mayWebhooks), "Integrations", "puzzle", func() ggui.Widget { return integrationsOf(m, c.GuildID, c.ID) })
	}
	pages = append(pages, fullPage{danger: true, act: func(shut ggui.Action) ggui.Action {
		return func(u ggui.UI) { m.confirmDeleteChannel(u, c, shut) }
	}, settingsPage: settingsPage{name: "Delete " + what, group: noGroup + noGroup, mark: "trash"}})

	var mark ggui.Widget = glyph("folder", 12).Color(theme.MutedFg)
	if c.Kind != backend.KindCategory {
		mark = markOf(c, 12, theme.MutedFg)
	}
	head := []ggui.Widget{mark, widget.Flexible(widget.Text(c.Name).Style(line18).Color(theme.MutedFg).NoWrap().Ellipsis())}
	if c.Kind != backend.KindCategory && c.ParentID.Valid() {
		head = append(head, widget.Flexible(widget.Text(m.channelName(c.ParentID)).Size(12).LineHeight(16.0/12).Weight(ggui.WeightSemibold).Color(theme.Fg).NoWrap().Ellipsis()))
	}
	m.fullWindow(widget.Row(head...).Gap(4).Align(widget.AlignCenter), pages, "")
}

// mayWebhooks is to manage what writes to a channel for programs.
const mayWebhooks backend.Permissions = 1 << 29

// noted is a control with a line of small words below it.
func noted(control ggui.Widget, says ...widget.TextSpan) ggui.Widget {
	return widget.Column(control, widget.RichText(says...).Size(12).LineHeight(16.0/12).Color(subtleColor)).Gap(4).Stretch()
}

// hideAfterName is one of hideAfters as Discord writes it.
func hideAfterName(d time.Duration) string {
	switch d {
	case time.Hour:
		return "1 Hour"
	case 24 * time.Hour:
		return "24 Hours"
	case 7 * 24 * time.Hour:
		return "1 Week"
	}
	return "3 Days"
}

// regions are where Discord serves calls from, by the names it has for
// them, after the one that leaves it to Discord.
var regions = [][2]string{{"", "Automatic"}, {"brazil", "Brazil"}, {"hongkong", "Hong Kong"}, {"india", "India"}, {"japan", "Japan"}, {"rotterdam", "Rotterdam"},
	{"singapore", "Singapore"}, {"southafrica", "South Africa"}, {"south-korea", "South Korea"}, {"sydney", "Sydney"}, {"us-central", "US Central"},
	{"us-east", "US East"}, {"us-south", "US South"}, {"us-west", "US West"}}

// seen is who sees what is in a channel, and how.
type seen int

const (
	seenByAll seen = iota
	seenOnceAsked
	seenOfAge
)

// channelOverview is what a channel is called and how it works.
func channelOverview(m *Model, c backend.Channel) ggui.Widget {
	type edit = backend.ChannelEdit
	return savedForm(m, "the channel",
		func(ctx context.Context, s backend.Session) (edit, error) { return s.ReadChannel(ctx, c.ID) },
		func(a, b edit) bool { return reflect.DeepEqual(a, b) },
		func(ctx context.Context, s backend.Session, was, now edit) error {
			now.Name = strings.TrimSpace(now.Name)
			return s.EditChannel(ctx, c.ID, was, now)
		},
		func(now *ggui.StateValue[edit]) ggui.Widget {
			what := "Channel"
			if c.Kind == backend.KindCategory {
				what = "Category"
			}
			name := of(now, func(e edit) string { return e.Name }, func(e *edit, v string) { e.Name = channelName(c.Kind, v) })
			pick := pickerButton(m, glyph("emoji", 18).Color(subtleColor), "Add Emoji", nil, tabEmoji, picks{emoji: func(u ggui.UI, e backend.Emoji) {
				if !e.ID.Valid() {
					u.Set(name, cutTo(u.Peek(name)+e.Name, 100))
				}
			}})
			pick.Trigger().Variant(bareLook).Size(tool24)
			rows := []ggui.Widget{setting(what+" Name", "", inField(4, 12,
				widget.Expanded(widget.TextInput(name).Name(what+" Name").Filter(func(s string) string { return cutTo(s, 100) }).Style(ggui.TextStyle{Size: 16})), widget.Padding(pick, 0, 3, 0, 0)))}
			page := func() ggui.Widget {
				return widget.Column(widget.Text("Overview").Size(20).LineHeight(1.2).Weight(ggui.WeightMedium).Color(strongColor), widget.Column(rows...).Gap(24).Stretch()).Gap(24).Stretch()
			}
			if c.Kind == backend.KindCategory {
				return page()
			}
			if !c.Kind.Speaks() {
				topic := of(now, func(e edit) string { return e.Topic }, func(e *edit, v string) { e.Topic = v })
				rows = append(rows, setting("Channel Topic", "", topicField(m, topic)))
			}
			slow := slowModes
			var is time.Duration
			ggui.RunAction(func(u ggui.UI) { is = u.Peek(now).Slow })
			if !slices.Contains(slow, is) {
				slow = append(slices.Clone(slow), is)
			}
			rows = append(rows,
				setting("Slowmode", "", noted(
					tallSelect(ui.Select(of(now, func(e edit) time.Duration { return e.Slow }, func(e *edit, v time.Duration) { e.Slow = v })).Options(slow).Name("Slowmode").
						Format(func(d time.Duration) string {
							if d == 0 {
								return "Off"
							}
							return span(d)
						})),
					widget.Span("Members will be restricted to sending one message and creating one thread per this interval, unless they have the Bypass Slowmode permission."))),
				widget.Padding(setting("Content Visibility", "", widget.Padding(radioNotes("Content Visibility", of(now, func(e edit) seen {
					switch {
					case e.Adult:
						return seenOfAge
					case e.Spoiler:
						return seenOnceAsked
					}
					return seenByAll
				}, func(e *edit, v seen) { e.Adult, e.Spoiler = v == seenOfAge, v == seenOnceAsked }),
					choice[seen]{seenByAll, "Default", "Channel content is always visible."},
					choice[seen]{seenOnceAsked, "Spoiler Channel", "Mark this channel as containing spoilers, so that plot twists, heavy topics, or other sensitive discussions are hidden until users choose to view."},
					choice[seen]{seenOfAge, "Age-Restricted Channel", "Users will need to confirm they are of over the legal age to view in the content in this channel. Age-restricted channels are exempt from the explicit content filter."},
				), 8, 0, 4, 0)), 16, 0, 8, 0),
			)
			if !c.Kind.Speaks() {
				rows = append(rows, widget.Padding(setting("Hide After Inactivity", "", noted(
					tallSelect(ui.Select(of(now, func(e edit) time.Duration { return e.HideAfter }, func(e *edit, v time.Duration) { e.HideAfter = v })).
						Options(hideAfters).Name("Hide After Inactivity").Format(hideAfterName)),
					widget.Span("New threads will not show in the channel list after being inactive for the specified duration."))), 16, 0, 0, 0))
				return page()
			}
			// How much a call may take grows with the boosts of its server.
			most := [...]int{96, 128, 256, 384}[min(max(m.guildNow(c.GuildID).BoostLevel, 0), 3)]
			kbps := func(v float64) string { return strconv.Itoa(int(v)) + "kbps" }
			rate := of(now, func(e edit) float64 { return float64(e.Bitrate / 1000) }, func(e *edit, v float64) { e.Bitrate = int(v) * 1000 })
			limit := of(now, func(e edit) float64 { return float64(e.Limit) }, func(e *edit, v float64) { e.Limit = int(v) })
			codes, names := make([]string, len(regions)), map[string]string{}
			for i, r := range regions {
				codes[i], names[r[0]] = r[0], r[1]
			}
			rows = append(rows, widget.Padding(thinRule(), 24, 0),
				setting("Bitrate", "", noted(marked("Bitrate", rate, []float64{8, 64, float64(most)}, kbps),
					widget.Span("ALL THE BITS! Going above 64 kbps may adversely affect people on poor connections."))),
				setting("Video Quality", "", noted(radioList("Video Quality", of(now, func(e edit) bool { return e.HD }, func(e *edit, v bool) { e.HD = v }), []bool{false, true}, func(hd bool) string {
					if hd {
						return "720p"
					}
					return "Auto"
				}), widget.Span("Sets camera video quality for all channel participants. Choose "), widget.Span("Auto").Weight(ggui.WeightSemibold), widget.Span(" for optimal performance."))),
				setting("User Limit", "", noted(marked("User Limit", limit, []float64{0, 99}, func(v float64) string {
					if v == 0 {
						return "\u221e"
					}
					return strconv.Itoa(int(v))
				}), widget.Span("Limits the number of users that can connect to this voice channel. Users with the "), widget.Span("Move Members").Weight(ggui.WeightSemibold),
					widget.Span(" permission ignore this limit and can move other users into the channel."))),
				setting("Region Override", "Anyone in this channel will attempt to connect to the region you set, regardless of where they live. Regions affect voice and video quality. Leave it on Automatic and Discord will figure out what works best.",
					tallSelect(ui.Select(of(now, func(e edit) string { return e.Region }, func(e *edit, v string) { e.Region = v })).Options(codes).Name("Region Override").
						Format(func(code string) string { return cmp(names[code], code) }))),
			)
			return page()
		})
}

// topicField is the topic of a channel, with what gives its words a form. It
// has the keys as the page opens, as in Discord.
func topicField(m *Model, topic ggui.Binding[string]) ggui.Widget {
	const most = 1024
	focus := &ggui.FocusRef{}
	input := widget.TextInput(topic).Name("Channel Topic").Placeholder("Let everyone know how to use this channel!").
		Filter(func(s string) string { return cutTo(s, most) }).Style(ggui.TextStyle{Size: 16, LineHeight: 22.0 / 16})
	// put sets words around what is selected, which stays so.
	put := func(u ggui.UI, before, after string) {
		now := input.EditingState()
		from, to := min(now.Anchor, now.Caret), max(now.Anchor, now.Caret)
		next := now.Text[:from] + before + now.Text[from:to] + after + now.Text[to:]
		if len([]rune(next)) > most {
			return
		}
		u.Set(topic, next)
		focus.Focus()
		m.port.Post(func(ggui.UI) { input.Select(from+len(before), to+len(before)) })
	}
	line := func(i *icons.Widget) ggui.Widget { return i.Size(20).Color(subtleColor) }
	tools := []ggui.Widget{}
	for _, t := range []struct {
		name, mark string
		face       ggui.Widget
	}{
		{"Bold", "**", widget.Text("B").Size(20).LineHeight(1).Weight(ggui.WeightBlack).Color(subtleColor)},
		{"Italic", "*", line(lucide.Italic.Icon())}, {"Underline", "__", line(lucide.Underline.Icon())},
		{"Strikethrough", "~~", line(lucide.Strikethrough.Icon())}, {"Spoiler", "||", glyph("eye", 20).Color(subtleColor)},
	} {
		if t.name == "Spoiler" {
			tools = append(tools, widget.Padding(widget.EmptyBox().Size(1, 20).Fill(rowTint), 6))
		}
		tools = append(tools, ui.Tooltip(ui.ButtonWith(t.face, func(u ggui.UI) { put(u, t.mark, t.mark) }).Variant(bareLook).Size(tool32).Name(t.name), t.name))
	}
	pick := pickerButton(m, glyph("emoji", 20).Color(subtleColor), "Add Emoji to the topic", nil, tabEmoji, picks{emoji: func(u ggui.UI, e backend.Emoji) {
		put(u, emojiSuggestion(e).Token, "")
	}})
	pick.Trigger().Variant(bareLook).Size(tool32)
	left := widget.TextOf(ggui.Derived(func(r ggui.Read) string { return strconv.Itoa(most - len([]rune(r.Get(topic)))) })).
		Size(14).LineHeight(18.0 / 14).Weight(ggui.WeightSemibold).NoWrap()
	return widget.Column(
		widget.Box(widget.Row(widget.Expanded(widget.Row(tools...)), pick)).Height(32).Fill(thin(0x9595a2, 0x29)),
		widget.Stack(widget.Box(widget.Padding(widget.Row(widget.Expanded(hinted(hintColor, widget.AutoFocus(focus.Attach(input))))), 17, 15, 30, 15)).Height(202).Fill(inputFill).Border(1, thin(0x999999, 0x0a))).
			Over(widget.Align(left).At(1, 1), ggui.EdgeInsets{Right: 15, Bottom: 8}),
	).Stretch()
}

// marked is a slider over whole numbers with some of them written over it,
// the first and the last its ends.
func marked(name string, value ggui.Binding[float64], marks []float64, write func(float64) string) ggui.Widget {
	const knob = 7.5
	low, high := marks[0], marks[len(marks)-1]
	ticks, names := widget.Stack(widget.EmptyBox().Height(24)), widget.Stack(widget.EmptyBox().Height(16))
	for _, v := range marks {
		part := (v - low) / (high - low)
		ticks.Over(widget.Align(widget.EmptyBox().Size(2, 24).Radius(1).Fill(stopLine)).At(part, 0), ggui.EdgeInsets{Left: knob - 3.5, Right: knob - 3.5})
		var word ggui.Widget = widget.Text(write(v)).Size(12).LineHeight(16.0 / 12).Weight(ggui.WeightMedium).Color(subtleColor).NoWrap()
		if part > 0 && part < 1 {
			// It stands over the middle of its mark, not over the same part
			// of itself.
			const wide = 60
			word = widget.Transform(widget.Box(widget.Center(word)).Width(wide)).Offset(ggui.Pt((part-.5)*(wide-2*knob), 0))
		}
		names.Over(widget.Align(word).At(part, 0), ggui.EdgeInsets{})
	}
	return widget.Column(names, ticks.Over(barSlider(ui.Slider(value, low, high).Step(1).LargeStep(10).Name(name)), ggui.EdgeInsets{})).Gap(8).Stretch()
}

// hides is what a channel of a kind takes from everyone to be private.
func hides(kind backend.ChannelKind) backend.Permissions {
	if kind.Speaks() {
		return backend.MayView | backend.MayConnect
	}
	return backend.MayView
}

// saying is the overwrites that say something, in an order of their own, so
// that two lists that say the same are the same.
func saying(list []backend.Overwrite) []backend.Overwrite {
	out := slices.DeleteFunc(slices.Clone(list), func(o backend.Overwrite) bool { return o.Allow == 0 && o.Deny == 0 })
	for i := range out {
		out[i].Name = ""
	}
	slices.SortFunc(out, func(a, b backend.Overwrite) int {
		if a.ID < b.ID {
			return -1
		}
		return 1
	})
	return out
}

// setOverwrites has a channel say what now does in place of was.
func setOverwrites(ctx context.Context, s backend.Session, channel backend.ID, was, now []backend.Overwrite) error {
	old, next := saying(was), saying(now)
	for _, o := range next {
		if !slices.Contains(old, o) {
			if err := s.SetOverwrite(ctx, channel, o); err != nil {
				return err
			}
		}
	}
	for _, o := range old {
		if !slices.ContainsFunc(next, func(n backend.Overwrite) bool { return n.ID == o.ID }) {
			if err := s.SetOverwrite(ctx, channel, backend.Overwrite{ID: o.ID, Member: o.Member}); err != nil {
				return err
			}
		}
	}
	return nil
}

// overwrites is a list of them that is changed as a whole.
type overwrites struct {
	now *ggui.StateValue[[]backend.Overwrite]
}

func (l overwrites) at(list []backend.Overwrite, id backend.ID) int {
	return slices.IndexFunc(list, func(o backend.Overwrite) bool { return o.ID == id })
}

// change changes what is said about one, who is added if there was nothing.
func (l overwrites) change(u ggui.UI, who backend.Overwrite, do func(*backend.Overwrite)) {
	list := slices.Clone(u.Peek(l.now))
	i := l.at(list, who.ID)
	if i < 0 {
		i, list = len(list), append(list, who)
	}
	do(&list[i])
	u.Set(l.now, list)
}

// settingCard is a part of the page of permissions, in a frame.
func settingCard(fill color.Color, inner ggui.Widget) ggui.Widget {
	return widget.Box(inner).Radius(12).Fill(fill).Border(1, theme.Border).Clip()
}

// permissionsPage is who may do what in a channel, whatever their roles say.
func permissionsPage(m *Model, g backend.Guild, c backend.Channel) ggui.Widget {
	title, note, private, says := "Channel Permissions", "Use permissions to customize who can do what in this channel.", "Private Channel",
		"By making a channel private, only select members and roles will be able to view this channel."
	switch {
	case c.Kind == backend.KindCategory:
		title, note, private = "Category Settings", "Use permissions to customize who can do what in this category.", "Private Category"
		says = "By making a category private, only select members and roles will be able to view this category. Linked channels in this category will automatically match to this setting."
	case c.Kind.Speaks():
		says = "By making a channel private, only select members and roles will have access to view or connect to this channel."
	}
	open := ggui.State(false)
	return refreshing(func(reload ggui.Action) ggui.Widget {
		return savedForm(m, "the permissions",
			func(_ context.Context, s backend.Session) ([]backend.Overwrite, error) {
				return s.Overwrites(c.ID), nil
			},
			func(a, b []backend.Overwrite) bool { return slices.Equal(saying(a), saying(b)) },
			func(ctx context.Context, s backend.Session, was, now []backend.Overwrite) error {
				return setOverwrites(ctx, s, c.ID, was, now)
			},
			func(now *ggui.StateValue[[]backend.Overwrite]) ggui.Widget {
				list := overwrites{now}
				everyone := backend.Overwrite{ID: c.GuildID, Name: "everyone"}
				hidden := hides(c.Kind)
				shut := ggui.Bind(func(r ggui.Read) bool {
					all := r.Get(now)
					i := list.at(all, c.GuildID)
					return i >= 0 && all[i].Deny.Has(backend.MayView)
				}, func(u ggui.UI, on bool) {
					list.change(u, everyone, func(o *backend.Overwrite) { o.Allow, o.Deny = o.Allow.With(hidden, false), o.Deny.With(hidden, on) })
					// One who is not let in by the rank is not to lock
					// themselves out.
					if on && !g.May.Has(backend.MayAdminister) {
						me := u.Peek(m.Me)
						list.change(u, backend.Overwrite{ID: me.ID, Name: me.Name, Member: true}, func(o *backend.Overwrite) { o.Allow, o.Deny = o.Allow.With(hidden, true), o.Deny.With(hidden, false) })
					}
				})
				top := widget.Padding(widget.Column(
					widget.Row(glyph("lock", 20), widget.Expanded(widget.Text(private).Size(16).LineHeight(1.25).Weight(ggui.WeightSemibold)),
						toggle(private, shut, nil)).Gap(10).Align(widget.AlignCenter),
					widget.Padding(widget.Text(says).Size(12).LineHeight(16.0/12), 0, 0, 0, 4),
				).Gap(8).Stretch(), 16)
				who := ggui.View(shut, func(on bool) ggui.Widget {
					if !on {
						return settingCard(thin(0x999999, 0x14), top)
					}
					return settingCard(theme.Card, widget.Column(widget.Box(top).Fill(rowTint), whoSees(m, g, c, list)).Stretch())
				})
				parts := []ggui.Widget{pageTitle(title, ""), saidText(widget.Span(note)), widget.EmptyBox().Height(16)}
				if c.ParentID.Valid() && c.Kind != backend.KindCategory {
					parts = append(parts, syncCard(m, c, reload), widget.EmptyBox().Height(16))
				}
				caret := ggui.View(open, func(open bool) ggui.Widget {
					if open {
						return lucide.ChevronDown.Icon().Size(20).Color(strongColor)
					}
					return lucide.ChevronRight.Icon().Size(20).Color(strongColor)
				})
				parts = append(parts, who, widget.Padding(thinRule(), 40, 0, 31, 0),
					widget.Row(ui.ButtonWith(widget.Row(widget.Text("Advanced permissions").Size(20).LineHeight(1.2).Weight(ggui.WeightSemibold).Color(strongColor), caret).Gap(14).Align(widget.AlignCenter),
						func(u ggui.UI) { u.Toggle(open) }).Variant(bareLook).Pad(0).Name("Advanced permissions").BindSelected(open)),
					ggui.If(open, func() ggui.Widget { return widget.Padding(advanced(m, c, list), 24, 15, 0, 0) }))
				return widget.Column(parts...).Stretch()
			})
	})
}

// syncCard tells whether a channel has the permissions of its category, and
// gives them to it.
func syncCard(m *Model, c backend.Channel, reload ggui.Action) ggui.Widget {
	parent := m.channelName(c.ParentID)
	same := ggui.Map(m.Changes, func(int) bool {
		return m.session != nil && slices.Equal(saying(m.session.Overwrites(c.ID)), saying(m.session.Overwrites(c.ParentID)))
	})
	return ggui.View(same, func(same bool) ggui.Widget {
		text, button := "Permissions synced with category: ", ggui.Empty()
		var mark ggui.Widget = lucide.RefreshCw.Icon().Size(20).Color(rgb(0xd9a03c))
		if !same {
			text, mark = "Permissions not synced with category: ", glyph("circle-alert", 20).Color(rgb(0xd9a03c))
			button = ui.Button("Sync Now", func(u ggui.UI) { m.askSync(u, c, parent, reload) }).Secondary().Size(ui.ButtonSmall).Name("Sync Now")
		}
		return settingCard(theme.Card, widget.Padding(widget.Row(mark,
			widget.Expanded(widget.RichText(widget.Span(text), widget.Span(parent).Weight(ggui.WeightSemibold)).Size(16).LineHeight(1.25)), button,
		).Gap(10).Align(widget.AlignCenter), 16))
	})
}

// askSync gives a channel the permissions of its category, once that is
// confirmed.
func (m *Model) askSync(u ggui.UI, c backend.Channel, parent string, reload ggui.Action) {
	bold := func(text string) widget.TextSpan { return widget.Span(text).Weight(ggui.WeightSemibold) }
	var shown ggui.OverlayHandle
	shown = modal{
		title: "Sync permissions?", width: 400, stacked: true,
		under: widget.RichText(widget.Span("Would you like to sync "), bold(c.Name), widget.Span(" permissions with "), bold(parent), widget.Span("?")).
			Size(16).LineHeight(1.25).Color(subtleColor),
		buttons: []*ui.ButtonWidget{
			ui.Button("Keep Current Permissions", func(ggui.UI) { shown.Dismiss() }).Secondary(),
			ui.Button("Sync Permissions", func(ggui.UI) {
				shown.Dismiss()
				m.do("The permissions were not synced", func(ctx context.Context, s backend.Session) error {
					return setOverwrites(ctx, s, c.ID, s.Overwrites(c.ID), s.Overwrites(c.ParentID))
				}, reload)
			}).Destructive(),
		},
	}.show(u)
}

// whoSees lists the roles and the members that a private channel lets in.
func whoSees(m *Model, g backend.Guild, c backend.Channel, list overwrites) ggui.Widget {
	hidden := hides(c.Kind)
	small := func(text string) *widget.TextWidget {
		return widget.Text(text).Size(12).LineHeight(16.0 / 12).Color(theme.MutedFg).NoWrap()
	}
	head := func(text string) ggui.Widget {
		return widget.Padding(widget.Text(text).Size(14).LineHeight(18.0/14).Weight(ggui.WeightSemibold), 0, 0, 16, 0)
	}
	row := func(face ggui.Widget, name, what string, out ggui.Action) ggui.Widget {
		cross := ui.ButtonWith(glyph("circle-x", 16).Color(subtleColor), out).Variant(bareLook).Size(tool16).Name("Remove " + name).Disabled(out == nil)
		return widget.Padding(widget.Row(face, widget.Expanded(widget.Text(name).Size(14).LineHeight(18.0/14).NoWrap().Ellipsis()), small(what), cross).
			Gap(4).Align(widget.AlignCenter), 0, 0, 16, 0)
	}
	let := func(u ggui.UI, o backend.Overwrite, in bool) {
		list.change(u, o, func(o *backend.Overwrite) { o.Allow, o.Deny = o.Allow.With(hidden, in), o.Deny.With(hidden, false) })
	}
	return widget.Padding(widget.Column(
		widget.Row(
			widget.Expanded(widget.Text("Who can access this channel?").Size(14).LineHeight(18.0/14).Weight(ggui.WeightSemibold)),
			ui.Button("Add members or roles", func(u ggui.UI) {
				m.pickPeople(u, peoplePick{title: "Add members or roles", button: "Done", guild: c.GuildID, channel: c, roles: true,
					has: func(u ggui.UI, id backend.ID) bool {
						all := u.Peek(list.now)
						i := list.at(all, id)
						return i >= 0 && all[i].Allow.Has(backend.MayView)
					},
					let: func(u ggui.UI, all []backend.Overwrite) {
						for _, o := range all {
							let(u, o, true)
						}
					}})
			}).Size(ui.ButtonSmall).Name("Add members or roles"),
		).Gap(16).Align(widget.AlignCenter),
		widget.Padding(ggui.View(list.now, func(all []backend.Overwrite) ggui.Widget {
			roles, members := []ggui.Widget{thinRule(), widget.EmptyBox().Height(16), head("Roles")}, []ggui.Widget{thinRule(), widget.EmptyBox().Height(16), head("Members")}
			looks := map[backend.ID]backend.Role{}
			if m.session != nil {
				for _, r := range m.session.Roles(c.GuildID) {
					looks[r.ID] = r
				}
			}
			empty := len(roles)
			for _, o := range all {
				if !o.Allow.Has(backend.MayView) || o.ID == c.GuildID {
					continue
				}
				out := func(u ggui.UI) { let(u, o, false) }
				if o.Member {
					members = append(members, row(picture("", o.Name, 20, 10), o.Name, "Member", out))
				} else {
					roles = append(roles, row(shieldOf(looks[o.ID], 20), o.Name, "Role", out))
				}
			}
			if len(roles) == empty {
				roles = append(roles, widget.Padding(widget.Row(glyph("shield-user", 20).Color(theme.MutedFg), widget.Text("No Roles").Size(14).LineHeight(18.0/14).Color(theme.MutedFg)).
					Gap(4).Align(widget.AlignCenter), 0, 0, 16, 0))
			}
			if g.Owned {
				var me backend.User
				ggui.RunAction(func(u ggui.UI) { me = u.Peek(m.Me) })
				members = append(members, row(picture(me.AvatarURL, me.Name, 20, 10), me.Name, "Server Owner", nil))
			}
			if len(members) == empty {
				members = nil
			}
			return widget.Column(append(roles, members...)...).Stretch()
		}), 16, 8, 0, 0),
	).Stretch(), 16, 16, 8, 16)
}

// peoplePick asks for roles and members to let in.
type peoplePick struct {
	title, button string
	under         ggui.Widget
	guild         backend.ID
	channel       backend.Channel
	// roles offers the roles too, and the members only after an "@".
	roles bool
	has   func(u ggui.UI, id backend.ID) bool
	// let is told of the roles and the members that were picked, or add,
	// without roles, of the members.
	let func(u ggui.UI, all []backend.Overwrite)
	add func(u ggui.UI, all []backend.MemberRecord)
}

// pickPeople shows the dialog to pick roles and members in.
func (m *Model) pickPeople(u ggui.UI, p peoplePick) {
	if m.session == nil {
		return
	}
	query, picked := ggui.State(""), ggui.State([]backend.ID(nil)).WithEqual(slices.Equal[[]backend.ID])
	found := ggui.State([]backend.MemberRecord(nil)).WithEqual(func(a, b []backend.MemberRecord) bool { return false })
	known, records := map[backend.ID]backend.Overwrite{}, map[backend.ID]backend.MemberRecord{}
	asked := "-"
	seek := func(q string) {
		q, at := strings.TrimSpace(q), strings.HasPrefix(q, "@")
		q = strings.TrimPrefix(q, "@")
		if p.roles && !at || q == asked {
			return
		}
		asked = q
		var got []backend.MemberRecord
		m.attempt(func(ctx context.Context, s backend.Session) (err error) {
			got, err = s.SearchMembers(ctx, p.guild, q)
			return err
		}, func(u ggui.UI, err error) {
			if err == nil && asked == q {
				u.Set(found, got)
			}
		})
	}
	head := func(text string) ggui.Widget {
		return widget.Box(widget.Align(widget.Text(text).Size(14).LineHeight(18.0/14).Weight(ggui.WeightSemibold)).At(0, 1)).Height(26)
	}
	gap := widget.EmptyBox().Height(6)
	rows := ggui.View(ggui.Combine(query, found, func(q string, got []backend.MemberRecord) string { return q + "\n" + strconv.Itoa(len(got)) }), func(string) ggui.Widget {
		var out []ggui.Widget
		ggui.RunAction(func(u ggui.UI) {
			q := strings.ToLower(strings.TrimSpace(u.Peek(query)))
			if p.roles && !strings.HasPrefix(q, "@") {
				out = append(out, head("Roles"), gap)
				for _, r := range m.session.Roles(p.guild) {
					if p.has(u, r.ID) || !strings.Contains(strings.ToLower(r.Name), q) {
						continue
					}
					known[r.ID] = backend.Overwrite{ID: r.ID, Name: r.Name}
					out = append(out, pickRow(picked, r.ID, r.Name, widget.Row(shieldOf(r, 20),
						widget.Expanded(widget.Text(r.Name).Style(line18).NoWrap().Ellipsis()),
						widget.Text("Role").Size(12).LineHeight(16.0/12).Color(theme.MutedFg).NoWrap()).Gap(8).Align(widget.AlignCenter)))
				}
				return
			}
			out = append(out, head("Members"), gap)
			for _, r := range u.Peek(found) {
				if p.has(u, r.User.ID) {
					continue
				}
				records[r.User.ID] = r
				known[r.User.ID] = backend.Overwrite{ID: r.User.ID, Name: r.User.Name, Member: true}
				out = append(out, pickRow(picked, r.User.ID, r.User.Name, widget.Row(picture(r.User.AvatarURL, r.User.Name, 24, 12),
					widget.Flexible(widget.Text(r.User.Name).Size(14).LineHeight(18.0/14).NoWrap().Ellipsis()),
					widget.Flexible(widget.Text(r.User.Username).Size(14).LineHeight(18.0/14).Color(theme.MutedFg).NoWrap().Ellipsis())).Gap(8).Align(widget.AlignCenter)))
			}
		})
		return widget.Column(out...).Stretch()
	})
	hint, name := "Search members", "Search members"
	var body []ggui.Widget
	if p.roles {
		hint, name = "e.g. Moderators, @wumpus", "Search roles"
		var mark ggui.Widget = glyph("folder", 18)
		if p.channel.Kind != backend.KindCategory {
			mark = markOf(p.channel, 18, nil)
		}
		body = append(body, widget.Padding(widget.Row(mark, widget.Flexible(widget.Text(p.channel.Name).Size(20).LineHeight(1.2).NoWrap().Ellipsis())).
			Gap(4).Align(widget.AlignCenter).Justify(widget.JustifyCenter), 0, 0, 8, 0))
	}
	body = append(body, litField(36, widget.Padding(widget.Align(widget.AutoFocus(hinted(hintColor, widget.TextInput(query).Name(name).
		Placeholder(hint).Style(ggui.TextStyle{Size: 16}).OnChange(seek)))).At(0, .5), 0, 10)))
	if p.roles {
		body = append(body, widget.Padding(widget.Text("Add individual members by starting with @, or type a role name").Size(12).LineHeight(16.0/12), 4, 0, 0, 0))
	} else {
		seek("")
	}
	body = append(body, widget.Box(widget.Scroll(widget.Padding(rows, 12, 4, 8, 0))).Height(549))
	var shown ggui.OverlayHandle
	shown = modal{
		title: p.title, under: p.under, line: true, near: p.roles,
		body: widget.Column(body...).Stretch(),
		buttons: []*ui.ButtonWidget{
			ui.Button("Cancel", func(ggui.UI) { shown.Dismiss() }).Secondary(),
			ui.Button(p.button, func(u ggui.UI) {
				var all []backend.Overwrite
				var members []backend.MemberRecord
				for _, id := range u.Peek(picked) {
					all = append(all, known[id])
					if r, ok := records[id]; ok {
						members = append(members, r)
					}
				}
				shown.Dismiss()
				m.port.Post(func(u ggui.UI) {
					if p.roles {
						p.let(u, all)
					} else {
						p.add(u, members)
					}
				})
			}).BindDisabled(ggui.Map(picked, func(ids []backend.ID) bool { return !p.roles && len(ids) == 0 })),
		},
	}.show(u)
}

// shieldOf is the mark of a role in its color, of a size.
func shieldOf(r backend.Role, size float64) ggui.Widget {
	ink := color.Color(rgb(0x99aab5))
	if r.Color != 0 {
		ink = rgb(r.Color)
	}
	return glyph("shield-user", size).Color(ink)
}

// tool16 is a button no larger than its small icon.
var tool16 = ui.NewVariant("tool-16", func(*theme.Theme) ui.ButtonSize { return square(16, 8) })

// advanced is each permission of each role and member a channel says
// something about.
func advanced(m *Model, c backend.Channel, list overwrites) ggui.Widget {
	who, adding := ggui.State(c.GuildID), ggui.State(false)
	type entry struct {
		id   backend.ID
		name string
	}
	names := ggui.Map(list.now, func(all []backend.Overwrite) []entry {
		var out []entry
		for _, o := range all {
			if o.ID != c.GuildID {
				out = append(out, entry{o.ID, o.Name})
			}
		}
		// Everyone is the last, as the lowest role there is.
		return append(out, entry{c.GuildID, "@everyone"})
	}).WithEqual(slices.Equal[[]entry])
	side := widget.Column(
		widget.Box(widget.Row(
			widget.Expanded(widget.Text("Roles/Members").Style(line18).Color(theme.MutedFg)),
			widget.Popup(ui.ButtonWith(lucide.CirclePlus.Icon().Size(16).Color(theme.MutedFg), func(u ggui.UI) { u.Toggle(adding) }).Variant(bareLook).Size(tool16).Name("Add a role or member"),
				ggui.If(adding, func() ggui.Widget {
					return addOverwrite(m, c, list, func(u ggui.UI, id backend.ID) { u.Set(who, id); u.Set(adding, false) })
				})).BindOpen(adding).Side(widget.PopupBottom).Align(widget.PopupEnd).Gap(8),
		).Align(widget.AlignCenter)).Height(34).Pad(0, 8),
		ggui.View(names, func(all []entry) ggui.Widget {
			rows := make([]ggui.Widget, len(all))
			for i, e := range all {
				on := ggui.Equal(who, e.id)
				rows[i] = widget.Box(ui.ButtonWith(widget.Row(widget.Expanded(widget.Text(e.name).Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).NoWrap().Ellipsis())), ggui.SetTo(who, e.id)).
					Start().Pad(6, 8).Radius(8).Name("Permissions of " + e.name).BindSelected(on).BindVariant(ggui.Map(on, func(on bool) *ui.ButtonVariant {
					if on {
						return rowShown
					}
					return fullQuiet
				}))).Height(32)
			}
			return widget.Column(rows...).Stretch()
		}),
		widget.Padding(thinRule(), 20, 8, 14, 8),
		saidText(help("Need help with permissions?", "206029707")),
	).Stretch()
	form := ggui.View(who, func(id backend.ID) ggui.Widget {
		return permissionList(backend.PermissionsIn(c.Kind), nil, func(p backend.Permission) ggui.Widget {
			return threeWay(p.Name, ggui.Bind(func(r ggui.Read) say {
				all := r.Get(list.now)
				if i := list.at(all, id); i >= 0 {
					return sayOf(all[i], p.Bit)
				}
				return sayNothing
			}, func(u ggui.UI, v say) {
				list.change(u, backend.Overwrite{ID: id}, func(o *backend.Overwrite) {
					o.Allow, o.Deny = o.Allow.With(p.Bit, v == sayYes), o.Deny.With(p.Bit, v == sayNo)
				})
			}))
		})
	})
	return widget.Row(widget.Box(side).Width(209), widget.Expanded(form)).Gap(23).Align(widget.AlignStart)
}

// addOverwrite is the little list that a role or a member is added from.
func addOverwrite(m *Model, c backend.Channel, list overwrites, then func(ggui.UI, backend.ID)) ggui.Widget {
	query := ggui.State("")
	found := ggui.State([]backend.MemberRecord(nil)).WithEqual(func(a, b []backend.MemberRecord) bool { return false })
	asked := "-"
	seek := func(q string) {
		q = strings.TrimSpace(q)
		if q == asked {
			return
		}
		asked = q
		var got []backend.MemberRecord
		m.attempt(func(ctx context.Context, s backend.Session) (err error) {
			got, err = s.SearchMembers(ctx, c.GuildID, q)
			return err
		}, func(u ggui.UI, err error) {
			if err == nil && asked == q {
				u.Set(found, got)
			}
		})
	}
	seek("")
	rows := ggui.View(ggui.Combine(query, found, func(q string, got []backend.MemberRecord) string { return q + "\n" + strconv.Itoa(len(got)) }), func(string) ggui.Widget {
		var out []ggui.Widget
		ggui.RunAction(func(u ggui.UI) {
			q, now := strings.ToLower(strings.TrimSpace(u.Peek(query))), u.Peek(list.now)
			row := func(face ggui.Widget, o backend.Overwrite) {
				if list.at(now, o.ID) >= 0 {
					return
				}
				out = append(out, ui.ButtonWith(widget.Row(face, widget.Expanded(widget.Text(o.Name).Size(16).LineHeight(1.25).NoWrap().Ellipsis())).Gap(8).Align(widget.AlignCenter), func(u ggui.UI) {
					list.change(u, o, func(*backend.Overwrite) {})
					then(u, o.ID)
				}).Variant(bareRow).Start().Pad(4, 8).Radius(4).Name("Add "+o.Name))
			}
			if m.session != nil {
				for _, r := range m.session.Roles(c.GuildID) {
					if strings.Contains(strings.ToLower(r.Name), q) {
						row(widget.Box(widget.Center(shieldOf(r, 20))).Size(32, 32), backend.Overwrite{ID: r.ID, Name: r.Name})
					}
				}
			}
			for _, r := range u.Peek(found) {
				row(picture(r.User.AvatarURL, r.User.Name, 32, 16), backend.Overwrite{ID: r.User.ID, Name: r.User.Name, Member: true})
			}
		})
		return widget.Column(out...).Stretch()
	})
	return widget.Box(widget.Column(
		widget.Padding(widget.Column(label("Add:", ""), litField(40, widget.Padding(widget.Align(widget.AutoFocus(widget.TextInput(query).Name("Role/Member").Placeholder("Role/Member").
			Style(ggui.TextStyle{Size: 16}).OnChange(seek))).At(0, .5), 0, 12))).Gap(8).Stretch(), 12, 12, 8, 12),
		widget.Box(widget.Scroll(widget.Padding(rows, 4))).MaxHeight(208),
	).Stretch()).Width(250).Radius(8).Fill(theme.Bg).Shadow(liftShadow...).Clip()
}

// permissionList is permissions by what they are about, each with what it
// lets one do and a control, and a field to find some. beside, if any,
// stands beside the first heading.
func permissionList(all []backend.Permission, beside ggui.Widget, control func(backend.Permission) ggui.Widget) ggui.Widget {
	query := ggui.State("")
	return widget.Column(
		findField(query, "Search permissions"),
		ggui.View(query, func(q string) ggui.Widget {
			q = strings.ToLower(strings.TrimSpace(q))
			var groups, rows []ggui.Widget
			group := ""
			end := func() {
				if len(rows) == 0 {
					return
				}
				var head ggui.Widget = widget.Text(group).Size(20).LineHeight(1.2).Weight(ggui.WeightMedium).Color(strongColor)
				if len(groups) == 0 && beside != nil {
					head = widget.Row(widget.Expanded(head), beside).Gap(16).Align(widget.AlignStart)
				}
				groups = append(groups, widget.Column(head, widget.Column(rows...).Gap(24).Stretch()).Gap(12).Stretch())
				rows = nil
			}
			for _, p := range all {
				if q != "" && !strings.Contains(strings.ToLower(p.Name), q) {
					continue
				}
				if p.Group != group {
					end()
					group = p.Group
				}
				if len(rows) > 0 {
					rows = append(rows, thinRule())
				}
				rows = append(rows, widget.Row(widget.Expanded(label(p.Name, p.Note)), control(p)).Gap(24).Align(widget.AlignStart))
			}
			end()
			return widget.Column(groups...).Gap(40).Stretch()
		}),
	).Gap(24).Stretch()
}

// threeWay is Discord's control of a permission in a channel: no, as the
// roles say, or yes.
func threeWay(name string, value ggui.Binding[say]) ggui.Widget {
	sign := func(icon func() *icons.Widget) func(color.Color) ggui.Widget {
		return func(ink color.Color) ggui.Widget { return icon().Size(16).Color(ink) }
	}
	slash := func(ink color.Color) ggui.Widget {
		return widget.Center(widget.Transform(widget.EmptyBox().Size(2, 14).Radius(1).Fill(ink)).Rotate(math.Pi / 7))
	}
	now := ggui.Derived(func(r ggui.Read) say { return r.Get(value) })
	return ggui.View(now, func(now say) ggui.Widget {
		cells := make([]ggui.Widget, 3)
		for i, c := range []struct {
			v         say
			says      string
			icon      func(ink color.Color) ggui.Widget
			ink, fill color.Color
		}{
			{sayNo, "Deny", sign(lucide.X.Icon), theme.Destructive, rgb(0xd22d39)},
			{sayNothing, "Passthrough", slash, strongColor, theme.SidebarAccent},
			{sayYes, "Allow", sign(lucide.Check.Icon), rgb(0x5eb479), rgb(0x008545)},
		} {
			cell := widget.Box(widget.Center(c.icon(c.ink))).Height(26)
			if now == c.v {
				cell = widget.Box(widget.Center(c.icon(strongColor))).Height(26).Fill(c.fill)
				if c.v != sayNothing {
					cell = widget.Box(widget.Center(c.icon(color.White))).Height(26).Fill(c.fill)
				}
			}
			cells[i] = widget.Expanded(ui.ButtonWith(widget.Row(widget.Expanded(cell)), ggui.SetTo(value, c.v)).Variant(bareLook).Pad(0).Radius(0).
				Name(name + ", " + c.says).Selected(now == c.v))
		}
		return widget.Box(widget.Row(cells...)).Size(96, 28).Radius(8).Border(1, theme.Border).Clip()
	})
}

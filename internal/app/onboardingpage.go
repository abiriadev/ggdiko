package app

import (
	"context"
	"fmt"
	"image/color"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// The parts of the page about onboarding.
const (
	newcomersAll = iota
	newcomersChannels
	newcomersQuestions
	newcomersGuide
)

// The most Discord takes of each.
const (
	mostAnswers = 50
	mostTasks   = 5
)

// newcomersNow is how a server greets those new to it, as it is being
// changed.
type newcomersNow = *ggui.StateValue[backend.Newcomers]

// onboardingPage is how a community greets those new to it: what they see
// first, what they are asked, and the guide.
func onboardingPage(m *Model, g backend.Guild) ggui.Widget {
	return savedForm(m, "the onboarding",
		func(ctx context.Context, s backend.Session) (backend.Newcomers, error) { return s.Newcomers(ctx, g.ID) },
		func(a, b backend.Newcomers) bool { return reflect.DeepEqual(a, b) },
		func(ctx context.Context, s backend.Session, was, now backend.Newcomers) error {
			return s.SetNewcomers(ctx, g.ID, was, now)
		},
		func(now newcomersNow) ggui.Widget {
			begun := false
			ggui.RunAction(func(u ggui.UI) {
				n := u.Peek(now)
				begun = n.Enabled || n.Guided || len(n.Prompts) > 0 || len(n.Channels) > 0
			})
			shown, at := ggui.State(begun), ggui.State(newcomersAll)
			return ggui.View(shown, func(on bool) ggui.Widget {
				if !on {
					return onboardingOffer(ggui.SetTo(shown, true))
				}
				return ggui.View(at, func(part int) ggui.Widget {
					var body ggui.Widget
					switch part {
					case newcomersChannels:
						body = defaultChannels(m, g.ID, now)
					case newcomersQuestions:
						body = questionsEditor(m, now)
					case newcomersGuide:
						body = guideEditor(m, g.ID, now)
					default:
						return onboardingParts(m, g.ID, now, at)
					}
					return widget.Column(backButton(ggui.SetTo(at, newcomersAll)), body).Gap(32).Stretch()
				})
			})
		})
}

func backButton(act ggui.Action) ggui.Widget {
	return widget.Row(ui.ButtonWith(widget.Row(lucide.ArrowLeft.Icon().Size(16), widget.Text("Back").Style(line18).Weight(ggui.WeightMedium)).Gap(4).Align(widget.AlignCenter), act).
		Secondary().Size(ui.ButtonSmall).Name("Back"))
}

// onboardingOffer is what stands there before any of it was set up.
func onboardingOffer(begin ggui.Action) ggui.Widget {
	middle := func(text string, size, line float64, weight ggui.FontWeight, ink color.Color) ggui.Widget {
		return widget.Row(widget.Expanded(widget.Text(text).Size(size).LineHeight(line / size).Weight(weight).Color(ink).Align(.5)))
	}
	return widget.Column(
		widget.Box(widget.Center(glyph("guide", 120).Color(blurple))).Height(196),
		widget.Padding(middle("Welcome your new members with Onboarding!", 24, 30, ggui.WeightSemibold, strongColor), 12, 0, 8, 0),
		middle("Customize channels and roles for your new members. Give them the perfect starting experience.", 16, 20, ggui.WeightRegular, theme.Fg),
		widget.Padding(widget.Center(ui.Button("Check it out", begin).Size(ui.ButtonLarge)), 16, 0, 0, 0),
	).Stretch()
}

// openChannels are the channels of a server everyone in it may see, which can be
// given to those new to it.
func openChannels(m *Model, guild backend.ID) []backend.Channel {
	return slices.DeleteFunc(slices.Clone(m.session.Channels(guild)), func(c backend.Channel) bool {
		return c.Private || c.Kind == backend.KindCategory || c.Kind == backend.KindThread
	})
}

// onboardingParts lists the parts, with a way to change each.
func onboardingParts(m *Model, guild backend.ID, now newcomersNow, at *ggui.StateValue[int]) ggui.Widget {
	on := of(now, func(n backend.Newcomers) bool { return n.Enabled }, func(n *backend.Newcomers, v bool) { n.Enabled = v })
	guided := of(now, func(n backend.Newcomers) bool { return n.Guided }, func(n *backend.Newcomers, v bool) { n.Guided = v })
	row := func(mark, title string, note func(backend.Newcomers) string, part int, more ...ggui.Widget) ggui.Widget {
		parts := append([]ggui.Widget{
			widget.Box(widget.Center(glyph(mark, 24).Color(subtleColor))).Size(40, 40).Radius(20).Fill(theme.Sidebar),
			widget.EmptyBox().Width(8),
			widget.Expanded(widget.Column(boldLine(title), ggui.View(ggui.Map(now, note), func(s string) ggui.Widget {
				return widget.Text(s).Size(12).LineHeight(16.0 / 12).Color(theme.Fg)
			})).Gap(2).Stretch()),
		}, more...)
		parts = append(parts, widget.EmptyBox().Width(8), least60(ui.Button("Edit", ggui.SetTo(at, part)).Secondary().Size(ui.ButtonSmall).Name("Edit "+title)))
		return widget.Padding(widget.Box(widget.Row(parts...).Gap(8).Align(widget.AlignCenter)).MinHeight(40), 16)
	}
	open := openChannels(m, guild)
	given := func(n backend.Newcomers) int {
		got := 0
		for _, c := range open {
			if slices.Contains(n.Channels, c.ID) || slices.ContainsFunc(n.Prompts, func(p backend.Prompt) bool {
				return slices.ContainsFunc(p.Options, func(o backend.PromptOption) bool { return slices.Contains(o.Channels, c.ID) })
			}) {
				got++
			}
		}
		return got
	}
	title := ggui.View(on, func(on bool) ggui.Widget {
		text := "Onboarding is Disabled"
		if on {
			text = "Onboarding is Enabled"
		}
		return fieldLabel(text)
	})
	line := func() ggui.Widget { return widget.Padding(thinRule(), 0, 16) }
	return widget.Column(
		widget.Column(pageTitle("Onboarding", ""),
			widget.Text("Give your members a simple starting experience with custom channels, roles, and first steps.").Size(16).LineHeight(1.25).Color(theme.Fg)).Gap(8).Stretch(),
		widget.Box(widget.Column(
			widget.Box(widget.Row(widget.Expanded(widget.Column(title, widget.Text("Changes will not take effect until you save.").Style(plain18).Color(subtleColor)).Gap(4).Stretch()),
				toggle("Enable Onboarding", on, nil)).Align(widget.AlignStart)).Pad(12, 16).Fill(theme.Sidebar),
			row("hash", "Default Channels", func(n backend.Newcomers) string { return "You have " + countOf(len(n.Channels), "Default Channel") }, newcomersChannels),
			line(),
			row("members", "Questions", func(n backend.Newcomers) string {
				return fmt.Sprintf("%d of %d public channels are assignable through Questions and Default Channels.", given(n), len(open))
			}, newcomersQuestions),
			line(),
			row("guide", "Server Guide", func(n backend.Newcomers) string {
				if n.Guide.Welcome == "" {
					return "Tell new members what's special about your community and why you're excited to see them!"
				}
				return "Your Welcome Message, Banner, To Do tasks, and Resources are all set up"
			}, newcomersGuide, toggle("Enable Server Guide", guided, nil)),
		).Stretch()).Radius(8).Fill(theme.Bg).Clip(),
	).Gap(24).Stretch()
}

// partHead heads a part: what it is and what it is for.
func partHead(title string, note ...widget.TextSpan) ggui.Widget {
	return widget.Column(widget.Text(title).Size(20).LineHeight(1.2).Weight(ggui.WeightSemibold).Color(strongColor), saidText(note...)).Gap(8).Stretch()
}

// defaultChannels chooses what every member sees in the channel list.
func defaultChannels(m *Model, guild backend.ID, now newcomersNow) ggui.Widget {
	all := m.session.Channels(guild)
	open := openChannels(m, guild)
	turn := func(ids []backend.ID, on bool) ggui.Action {
		return func(u ggui.UI) {
			n := u.Peek(now)
			n.Channels = slices.DeleteFunc(slices.Clone(n.Channels), func(id backend.ID) bool { return slices.Contains(ids, id) })
			if on {
				n.Channels = append(n.Channels, ids...)
			}
			u.Set(now, n)
		}
	}
	list := ggui.View(ggui.Map(now, func(n backend.Newcomers) string { return fmt.Sprint(n.Channels) }), func(string) ggui.Widget {
		var chosen []backend.ID
		ggui.RunAction(func(u ggui.UI) { chosen = u.Peek(now).Channels })
		var out []ggui.Widget
		group := func(name string, parent backend.ID) {
			var rows []ggui.Widget
			var ids []backend.ID
			whole := true
			for _, c := range open {
				if c.ParentID != parent {
					continue
				}
				on := slices.Contains(chosen, c.ID)
				ids, whole = append(ids, c.ID), whole && on
				rows = append(rows, ui.ButtonWith(widget.Row(inked(c.Kind, 20, subtleColor),
					widget.Expanded(widget.Text(c.Name).Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).Color(strongColor).NoWrap().Ellipsis()), checkMark(on),
				).Gap(4).Align(widget.AlignCenter), turn([]backend.ID{c.ID}, !on)).Variant(guideCard).Start().Pad(12, 16).Radius(8).Selected(on).Name("Default channel "+c.Name))
			}
			if len(rows) == 0 {
				return
			}
			head := []ggui.Widget{widget.Expanded(widget.Text(name).Style(line18).Weight(ggui.WeightMedium).Color(subtleColor).NoWrap().Ellipsis())}
			if parent.Valid() {
				head = append(head, ui.ButtonWith(checkMark(whole), turn(ids, !whole)).Variant(bareRow).Pad(0).Radius(4).Selected(whole).Name("All of "+name))
			}
			out = append(out, widget.Column(append([]ggui.Widget{widget.Padding(widget.Row(head...).Align(widget.AlignCenter), 0, 16, 0, 0)}, rows...)...).Gap(8).Stretch())
		}
		group("Uncategorized", 0)
		for _, c := range all {
			if c.Kind == backend.KindCategory {
				group(c.Name, c.ID)
			}
		}
		return widget.Column(out...).Gap(24).Stretch()
	})
	return widget.Column(
		partHead("Default Channels", widget.Span("Set default channels every member will see in their channel list when they join. Members can add more channels using Customization Questions.")),
		widget.Box(list).MaxWidth(440),
	).Gap(24).Stretch()
}

// newID makes an ID for something Discord has not seen yet, as its client
// does: of the time.
func newID() backend.ID {
	const epoch = 1420070400000
	return backend.ID(uint64(time.Now().UnixMilli()-epoch)<<22 | uint64(time.Now().Nanosecond()/1000)&0xfff)
}

// questionsEditor changes what those who join are asked.
func questionsEditor(m *Model, now newcomersNow) ggui.Widget {
	edit := func(act func(*backend.Newcomers)) ggui.Action {
		return func(u ggui.UI) {
			n := u.Peek(now)
			n.Prompts = slices.Clone(n.Prompts)
			act(&n)
			u.Set(now, n)
		}
	}
	// The cards are made anew as anything but a title changes: the field
	// it is typed in is to keep the keyboard.
	shape := ggui.Map(now, func(n backend.Newcomers) string {
		ps := slices.Clone(n.Prompts)
		for i := range ps {
			ps[i].Title = ""
		}
		return fmt.Sprintf("%+v", ps)
	})
	return ggui.View(shape, func(string) ggui.Widget {
		var prompts []backend.Prompt
		ggui.RunAction(func(u ggui.UI) { prompts = u.Peek(now).Prompts })
		tick := func(name string, on bool, act ggui.Action) ggui.Widget {
			return ui.ButtonWith(widget.Row(checkMark(on), widget.Text(name).Size(16).LineHeight(1.25).Color(strongColor).NoWrap()).Gap(12).Align(widget.AlignCenter), act).
				Variant(bareRow).Pad(0).Selected(on).Name(name)
		}
		card := func(i, number int) ggui.Widget {
			p := prompts[i]
			name := fmt.Sprintf("Question %d", number)
			title := ggui.Bind(func(r ggui.Read) string {
				if ps := r.Get(now).Prompts; i < len(ps) {
					return ps[i].Title
				}
				return ""
			}, func(u ggui.UI, v string) { edit(func(n *backend.Newcomers) { n.Prompts[i].Title = cutTo(v, 100) })(u) })
			var cells []ggui.Widget
			for j, o := range p.Options {
				face := []ggui.Widget{}
				if o.Emoji.Name != "" || o.Emoji.ID.Valid() {
					face = append(face, emojiGlyph(o.Emoji, 24))
				}
				face = append(face, widget.Expanded(widget.Text(o.Title).Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).Color(strongColor).NoWrap().Ellipsis()))
				cells = append(cells, widget.Box(ui.ButtonWith(widget.Row(face...).Gap(12).Align(widget.AlignCenter), func(u ggui.UI) { m.answerDialog(u, now, i, j) }).
					Variant(bareRow).Start().Pad(13, 16).Radius(12).Name("Edit answer "+o.Title)).Radius(12).Fill(promptFill).Border(1, theme.Border))
			}
			if len(p.Options) < mostAnswers {
				cells = append(cells, widget.Box(ui.ButtonWith(widget.Row(glyph("plus-circle", 24).Color(subtleColor),
					widget.Text("Add an Answer").Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).Color(strongColor).NoWrap()).Gap(8).Align(widget.AlignCenter),
					func(u ggui.UI) { m.answerDialog(u, now, i, len(p.Options)) }).Variant(bareRow).Start().Pad(11, 16).Radius(12).Name("Add an Answer to "+name)).
					Radius(12).Border(1, theme.Border).Dashed(4, 4))
			}
			var grid []ggui.Widget
			for at := 0; at < len(cells); at += 2 {
				var right ggui.Widget = widget.EmptyBox()
				if at+1 < len(cells) {
					right = cells[at+1]
				}
				grid = append(grid, widget.Row(widget.Expanded(cells[at]), widget.Expanded(right)).Gap(8))
			}
			return widget.Box(widget.Column(
				boldLine(name),
				widget.Padding(tallSelect(ui.TextField(title).Name(name).Placeholder("Enter your question...")), 8, 0, 16, 0),
				widget.Text(fmt.Sprintf("Available Answers \u2014 %d of %d", len(p.Options), mostAnswers)).Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).Color(strongColor),
				widget.Padding(widget.Column(grid...).Gap(8).Stretch(), 8, 0, 20, 0),
				widget.Row(
					tick("Allow multiple answers", !p.Single, edit(func(n *backend.Newcomers) { n.Prompts[i].Single = !p.Single })),
					tick("Required", p.Required, edit(func(n *backend.Newcomers) { n.Prompts[i].Required = !p.Required })),
					widget.Spacer(),
					ui.ButtonWith(glyph("trash", 20).Color(subtleColor), edit(func(n *backend.Newcomers) { n.Prompts = slices.Delete(n.Prompts, i, i+1) })).
						Variant(bareLook).Size(tool32).Name("Delete "+name),
				).Gap(24).Align(widget.AlignCenter),
			).Stretch()).Pad(16).Radius(8).Fill(theme.Card).Border(1, theme.Border)
		}
		part := func(title, note string, joining bool) ggui.Widget {
			out := []ggui.Widget{widget.Column(boldLine(title), saidText(widget.Span(note))).Gap(8).Stretch()}
			number := 0
			for i, p := range prompts {
				if p.Joining == joining {
					number++
					out = append(out, card(i, number))
				}
			}
			out = append(out, widget.Box(ui.ButtonWith(widget.Row(glyph("plus-circle", 20).Color(linkColor), widget.Text("Add a Question").Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).Color(linkColor).NoWrap()).
				Gap(8).Align(widget.AlignCenter), edit(func(n *backend.Newcomers) {
				n.Prompts = append(n.Prompts, backend.Prompt{ID: newID(), Joining: joining})
			})).
				Variant(bareRow).Pad(15).Radius(8).Name("Add a Question: "+title)).Radius(8).Border(1, theme.Border).Dashed(4, 4))
			return widget.Column(out...).Gap(16).Stretch()
		}
		return widget.Column(
			partHead("Questions", widget.Span("Create questions to help members pick additional channels and roles. Their channel list will be customized based on their answers.")),
			part("Pre-join Questions", "Members will be asked these questions before they join your server. Use them to assign channels and important roles. Pre-join Questions will also be available on the Channels & Roles page.", true),
			part("Post-join Questions", "Members will be asked these questions on the Channels & Roles page, after they join your server.", false),
		).Gap(32).Stretch()
	})
}

// footed is a dialog whose foot has Remove at its left end, where there is
// something to remove, and Cancel and Save.
func footed(u ggui.UI, title, under string, body ggui.Widget, ready ggui.Readable[bool], remove, save ggui.Action) {
	var shown ggui.OverlayHandle
	shut := func(act ggui.Action) ggui.Action {
		return func(u ggui.UI) {
			act(u)
			shown.Dismiss()
		}
	}
	parts := []ggui.Widget{}
	if remove != nil {
		parts = append(parts, ui.ButtonWith(widget.Text("Remove").Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).Color(theme.Destructive).NoWrap(), shut(remove)).Variant(plainLook).Pad(0).Name("Remove"))
	}
	ends := []*ui.ButtonWidget{ui.Button("Cancel", func(ggui.UI) { shown.Dismiss() }).Secondary(),
		ui.Button("Save", shut(save)).BindDisabled(ggui.Map(ready, func(ok bool) bool { return !ok })).Name("Save")}
	d := modal{title: title, width: 480, body: body}
	if remove == nil {
		d.buttons = ends
	} else {
		d.foot = widget.Row(append(parts, widget.Spacer(), ends[0].Size(ui.ButtonLarge), ends[1].Size(ui.ButtonLarge))...).Gap(8).Align(widget.AlignCenter)
	}
	if under != "" {
		d.under = widget.Text(under).Size(16).LineHeight(1.25).Color(theme.Fg)
	}
	shown = d.show(u)
}

// answerDialog changes an answer to a question, or adds one.
func (m *Model) answerDialog(u ggui.UI, now newcomersNow, prompt, at int) {
	p := u.Peek(now).Prompts[prompt]
	o := backend.PromptOption{ID: newID()}
	fresh := at >= len(p.Options)
	if !fresh {
		o = p.Options[at]
	}
	title, about, emoji := ggui.State(o.Title), ggui.State(o.Description), ggui.State(o.Emoji)
	f := &filling{m: m, values: map[string]*ggui.StateValue[[]string]{}, picked: map[string]map[string]string{}}
	several := func(id, hint string, kind backend.FieldKind, had []backend.ID, kinds ...backend.ChannelKind) ggui.Widget {
		var words []string
		for _, id := range had {
			words = append(words, id.String())
		}
		f.values[id] = ggui.State(words).WithEqual(slices.Equal[[]string])
		return widget.Column(tallSelect(f.input(u, backend.Field{ID: id, Kind: kind, Max: 25, Placeholder: hint, ChannelKinds: kinds}, hint))).Stretch()
	}
	ids := func(u ggui.UI, id string) []backend.ID {
		var out []backend.ID
		for _, w := range u.Peek(f.values[id]) {
			if v, err := strconv.ParseUint(w, 10, 64); err == nil {
				out = append(out, backend.ID(v))
			}
		}
		return out
	}
	note := func(s string) ggui.Widget {
		return widget.Text(s).Size(12).LineHeight(16.0 / 12).Color(hintColor)
	}
	open := ggui.State(false)
	face := ggui.View(emoji, func(e backend.Emoji) ggui.Widget {
		if e.Name == "" && !e.ID.Valid() {
			return glyph("emoji", 24).Color(subtleColor)
		}
		return emojiGlyph(e, 24)
	})
	pick := pickerButton(m, face, "Pick an emoji", open, tabEmoji, picks{emoji: func(u ggui.UI, e backend.Emoji) { u.Set(emoji, e) }})
	pick.Trigger().Secondary().Size(ui.ButtonLarge).Pad(8)
	body := widget.Column(
		needed("1. Add an answer"),
		widget.Padding(tallSelect(ui.TextField(title).Name("Answer").Placeholder("Enter an answer...").Filter(func(s string) string { return cutTo(s, 50) })), 8, 0),
		tallSelect(ui.TextField(about).Name("Description").Placeholder("Enter a description... (optional)").Filter(func(s string) string { return cutTo(s, 100) })),
		widget.Padding(thinRule(), 16, 0),
		fieldLabel("2. Assign channels and/or roles"),
		widget.Padding(several("channels", "Enter channels...", backend.FieldChannel, o.Channels, backend.KindText, backend.KindAnnouncement, backend.KindForum, backend.KindVoice, backend.KindStage), 8, 0, 4, 0),
		note("@everyone must have View permission for channels used in answers"),
		widget.Padding(several("roles", "Enter roles...", backend.FieldRole, o.Roles), 8, 0, 4, 0),
		note("Members will receive all channels granted by these roles"),
		widget.Padding(thinRule(), 16, 0),
		fieldLabel("3. Pick an emoji"),
		widget.Padding(saidText(widget.Span("Optional, but why not add some fun?")), 4, 0, 8, 0),
		widget.Row(pick),
	).Stretch()
	put := func(u ggui.UI, change func([]backend.PromptOption) []backend.PromptOption) {
		n := u.Peek(now)
		n.Prompts = slices.Clone(n.Prompts)
		n.Prompts[prompt].Options = change(slices.Clone(n.Prompts[prompt].Options))
		u.Set(now, n)
	}
	var remove ggui.Action
	if !fresh {
		remove = func(u ggui.UI) {
			put(u, func(all []backend.PromptOption) []backend.PromptOption { return slices.Delete(all, at, at+1) })
		}
	}
	// What an answer gives is a channel or a role, or it would do nothing.
	ready := ggui.Derived(func(r ggui.Read) bool {
		return strings.TrimSpace(r.Get(title)) != "" && len(r.Get(f.values["channels"]))+len(r.Get(f.values["roles"])) > 0
	})
	number := 0
	for _, q := range u.Peek(now).Prompts[:prompt+1] {
		if q.Joining == p.Joining {
			number++
		}
	}
	footed(u, fmt.Sprintf("Question %d", number), p.Title, body, ready, remove, func(u ggui.UI) {
		o.Title, o.Description, o.Emoji = strings.TrimSpace(u.Peek(title)), strings.TrimSpace(u.Peek(about)), u.Peek(emoji)
		o.Channels, o.Roles = ids(u, "channels"), ids(u, "roles")
		put(u, func(all []backend.PromptOption) []backend.PromptOption {
			if fresh {
				return append(all, o)
			}
			all[at] = o
			return all
		})
	})
}

// mostResources is how many channels can be resource pages.
const mostResources = 7

// guideEditor changes the guide: its welcome, what to do first and the
// channels that are pages of it.
func guideEditor(m *Model, guild backend.ID, now newcomersNow) ggui.Widget {
	edit := func(name string, act ggui.Action) ggui.Widget {
		return ui.Tooltip(ui.ButtonWith(glyph("pencil", 16), act).Size(tool32).Name(name), "Edit")
	}
	// add is a dashed box that adds one more of something.
	add := func(name string, act ggui.Action) ggui.Widget {
		return widget.Box(ui.ButtonWith(widget.Row(widget.Spacer(), glyph("plus-circle", 16).Color(linkColor), widget.Text(name).Size(16).LineHeight(1.25).Color(linkColor).NoWrap(), widget.Spacer()).
			Gap(8).Align(widget.AlignCenter), act).Variant(bareRow).Pad(16).Radius(8).Name(name)).Radius(8).Border(2, theme.Border).Dashed(6, 4)
	}
	line := func(mark ggui.Widget, gap float64, title, note string, tint color.Color, tool ggui.Widget) ggui.Widget {
		lines := []ggui.Widget{boldLine(title)}
		if note != "" {
			lines = append(lines, widget.Text(note).Size(12).LineHeight(16.0/12).Weight(ggui.WeightMedium).Color(tint).NoWrap().Ellipsis())
		}
		var parts []ggui.Widget
		if mark != nil {
			parts = append(parts, widget.Box(widget.Center(mark)).Size(48, 48).Radius(24).Fill(theme.Sidebar))
		}
		parts = append(parts, widget.Expanded(widget.Column(lines...).Gap(gap).Stretch()))
		if tool != nil {
			parts = append(parts, tool)
		}
		return widget.Box(widget.Row(parts...).Gap(16).Align(widget.AlignCenter)).Pad(12, 16).Radius(12).Fill(theme.Bg)
	}
	point := func(text string) ggui.Widget {
		return widget.Row(widget.Padding(widget.EmptyBox().Size(5, 5).Radius(2.5).Fill(theme.Fg), 7, 11, 0, 0), widget.Expanded(saidText(widget.Span(text).Weight(ggui.WeightMedium)))).Align(widget.AlignStart)
	}
	return ggui.View(now, func(n backend.Newcomers) ggui.Widget {
		sign := []ggui.Widget{partHead("Welcome Sign", widget.Span("Tell new members what's special about your community and why you're excited to see them!").Weight(ggui.WeightMedium))}
		change := func(u ggui.UI) { m.signDialog(u, guild, now) }
		if n.Guide.Welcome == "" {
			sign = append(sign, widget.Padding(widget.Row(ui.Button("Set Up Welcome Sign", change).Name("Set Up Welcome Sign")), 16, 0, 0, 0))
		} else {
			// The pencil is over the card, faint until it is pointed at.
			card, _ := welcomeCard(m, m.guildNow(guild), n.Guide, theme.Card)
			over := ggui.State(false)
			pencil := widget.Opacity(widget.Pointer(ui.ButtonWith(glyph("pencil", 24), change).Size(tool32).Name("Edit Welcome Sign")).
				OnHover(func(in bool) { ggui.RunAction(ggui.SetTo(over, in)) }), 1).BindOpacity(ggui.Map(over, func(on bool) float64 {
				if on {
					return 1
				}
				return .5
			}))
			sign = append(sign, widget.Padding(widget.Stack(card).Over(widget.Align(pencil).Right().Top(), ggui.EdgeInsets{Top: 32, Right: 16}), 20, 0, 0, 0))
		}
		tasks := []ggui.Widget{
			partHead("New Member To Do's", widget.Span(fmt.Sprintf("Optionally add up to %d tasks for your new members to do. Get them to ", mostTasks)).Weight(ggui.WeightMedium),
				widget.Span("talk and engage in your channels.").Weight(ggui.WeightSemibold)),
			widget.Padding(saidText(widget.Span("Don't Do This: Too General").Weight(ggui.WeightMedium)), 12, 0, 0, 0),
			widget.Padding(widget.Box(widget.Row(
				widget.Box(widget.Center(lucide.X.Icon().Size(24).Color(theme.Destructive))).Size(48, 51).Radius(24).Fill(theme.Bg),
				widget.Expanded(widget.Column(boldLine("chat with the community"), widget.Text("in #general").Size(12).LineHeight(16.0/12).Weight(ggui.WeightMedium).Color(hintColor)).Stretch()),
			).Gap(8).Align(widget.AlignCenter)).Pad(8, 12).Radius(12).Border(2, theme.Border), 0, 0, 20, 0),
		}
		for i, a := range n.Guide.Actions {
			var mark ggui.Widget = glyph("hash", 24).Color(subtleColor)
			if a.Emoji.Name != "" || a.Emoji.ID.Valid() {
				mark = emojiGlyph(a.Emoji, 24)
			}
			tasks = append(tasks, line(mark, 0, a.Title, "in #"+m.channelName(a.ChannelID), theme.Fg, edit("Edit task "+a.Title, func(u ggui.UI) { m.taskDialog(u, guild, now, i) })))
		}
		if m.guildNow(guild).Rules.Valid() {
			tasks = append(tasks, line(glyph("rules", 22).Color(subtleColor), 0, "Read the rules", "", nil, nil))
		}
		if len(n.Guide.Actions) < mostTasks {
			tasks = append(tasks, add("Add a task", func(u ggui.UI) { m.taskDialog(u, guild, now, len(n.Guide.Actions)) }))
		}
		pages := []ggui.Widget{
			partHead("Resource Pages", widget.Span("Turn read-only channels into fancy resource pages in your Server Guide. They will no longer appear on the channel list unless you enable All Channels. Resources come with some perks:").Weight(ggui.WeightMedium)),
			widget.Padding(widget.Column(
				point("Members start at the top of pages instead of the bottom of a message thread"),
				point("Chat bars and avatars are removed so it looks cleaner"),
				point("All the content, embeds, media, and formatting will stay the same"),
			).Stretch(), 0, 0, 12, 0),
		}
		for i, r := range n.Guide.Resources {
			tool := edit("Edit resource "+r.Title, func(u ggui.UI) { m.resourceDialog(u, guild, now, i) })
			if m.readOnly(guild, r.ChannelID) {
				pages = append(pages, line(nil, 4, r.Title, r.Description, hintColor, tool))
				continue
			}
			pages = append(pages, widget.Column(
				widget.Box(line(nil, 4, r.Title, r.Description, hintColor, tool)).Radius(12).Border(2, theme.Destructive),
				widget.Text("Assigned channel must be readonly for @everyone").Size(12).LineHeight(16.0/12).Weight(ggui.WeightMedium).Color(theme.Destructive),
			).Gap(4).Stretch())
		}
		if len(n.Guide.Resources) < mostResources {
			pages = append(pages, add("Add a resource", func(u ggui.UI) { m.resourceDialog(u, guild, now, len(n.Guide.Resources)) }))
		}
		parts := []ggui.Widget{widget.Column(sign...).Stretch(), thinRule(), widget.Column(tasks...).Gap(12).Stretch(), thinRule(),
			widget.Padding(widget.Column(pages...).Gap(12).Stretch(), 0, 8, 0, 0)}
		if m.guildNow(guild).BannerURL == "" {
			// Discord has the banner for servers of level 2.
			parts = append(parts, thinRule(), widget.Column(
				widget.Row(widget.Text("Server Guide Banner").Size(20).LineHeight(1.2).Weight(ggui.WeightSemibold).Color(strongColor), boostPill(2)).Gap(8).Align(widget.AlignCenter),
				saidText(widget.Span("The recommended minimum size is 1920x480 and recommended aspect ratio is 4:1.")),
				boostUnlock(guild, "Server Guide Banner"), noPicture(),
			).Gap(16).Stretch())
		}
		return widget.Box(widget.Column(parts...).Gap(32).Stretch()).MaxWidth(364)
	})
}

// readOnly reports whether everyone in a server may see a channel of text and
// nobody without a role write in it.
func (m *Model) readOnly(guild, channel backend.ID) bool {
	var may backend.Permissions
	for _, c := range openChannels(m, guild) {
		if c.ID == channel && c.Kind == backend.KindText {
			may = m.session.Everyone(guild).Permissions | backend.MayView
		}
	}
	for _, o := range m.session.Overwrites(channel) {
		if o.ID == guild {
			may = may&^o.Deny | o.Allow
		}
	}
	return may.Has(backend.MayView) && !may.Has(backend.MayWrite)
}

// resourceDialog changes a channel that is a page of the guide, or adds one.
func (m *Model) resourceDialog(u ggui.UI, guild backend.ID, now newcomersNow, at int) {
	r, all := backend.GuideResource{}, u.Peek(now).Guide.Resources
	fresh := at >= len(all)
	if !fresh {
		r = all[at]
	}
	title, about, where := ggui.State(r.Title), ggui.State(r.Description), ggui.State(r.ChannelID)
	var ids []backend.ID
	names := map[backend.ID]string{}
	for _, c := range openChannels(m, guild) {
		used := slices.ContainsFunc(all, func(o backend.GuideResource) bool { return o.ChannelID == c.ID })
		if c.ID == r.ChannelID || !used && m.readOnly(guild, c.ID) {
			ids, names[c.ID] = append(ids, c.ID), "#"+c.Name
		}
	}
	body := widget.Column(
		questioned("1. Choose a resource channel", true, tallSelect(ui.Select(where).Options(ids).Name("Resource channel").Placeholder("Select...").Format(func(id backend.ID) string { return names[id] }))),
		widget.Padding(widget.Text("You can only select channels that are readonly for @everyone.").Size(12).LineHeight(16.0/12).Weight(ggui.WeightMedium).Color(hintColor), 8, 0, 0, 0),
		widget.Padding(thinRule(), 24, 0),
		questioned("2. Give this resource a name", true, tallSelect(ui.TextField(title).Name("Resource name").Placeholder("#rules might be Rules").
			Filter(func(s string) string { return cutTo(s, 30) }))),
		widget.Padding(thinRule(), 24, 0),
		questioned("3. Give this resource a description", false, areaBox(about, "Resource description", "Ex: Rules for the server", 89, 200)),
	).Stretch()
	put := func(u ggui.UI, change func([]backend.GuideResource) []backend.GuideResource) {
		n := u.Peek(now)
		n.Guide.Resources = change(slices.Clone(n.Guide.Resources))
		u.Set(now, n)
	}
	var remove ggui.Action
	if !fresh {
		remove = func(u ggui.UI) {
			put(u, func(all []backend.GuideResource) []backend.GuideResource { return slices.Delete(all, at, at+1) })
		}
	}
	ready := ggui.Derived(func(r ggui.Read) bool { return strings.TrimSpace(r.Get(title)) != "" && r.Get(where).Valid() })
	footed(u, "Edit resource", "", body, ready, remove, func(u ggui.UI) {
		r.Title, r.Description, r.ChannelID = strings.TrimSpace(u.Peek(title)), strings.TrimSpace(u.Peek(about)), u.Peek(where)
		put(u, func(all []backend.GuideResource) []backend.GuideResource {
			if fresh {
				return append(all, r)
			}
			all[at] = r
			return all
		})
	})
}

// signDialog sets the welcome of the guide and who says it.
func (m *Model) signDialog(u ggui.UI, guild backend.ID, now newcomersNow) {
	n := u.Peek(now)
	text, by := ggui.State(n.Guide.Welcome), ggui.State(n.Guide.WelcomeBy.ID)
	// Those the client knows: the account, who said it before, and the
	// members it has seen.
	var ids []backend.ID
	known := map[backend.ID]backend.User{}
	for _, who := range append([]backend.User{u.Peek(m.Me), n.Guide.WelcomeBy}, people(u.Peek(m.Members), nil)...) {
		if _, ok := known[who.ID]; !ok && who.ID.Valid() && !who.Bot {
			ids, known[who.ID] = append(ids, who.ID), who
		}
	}
	body := widget.Column(
		needed("Message Author"),
		widget.Padding(saidText(widget.Span("Members with permissions to manage the guild and roles.")), 4, 0, 8, 0),
		tallSelect(ui.Select(by).Options(ids).Name("Message Author").Placeholder("Select...").Format(func(id backend.ID) string { return known[id].Name })),
		widget.Padding(thinRule(), 20, 0),
		fieldLabel("Welcome Message"),
		widget.Padding(saidText(widget.Span("TIP:").Weight(ggui.WeightSemibold), widget.Span(" Use [@username] to mention the member by name.")), 4, 0, 8, 0),
		areaBox(text, "Welcome Message", "Hi [@username]! I made this server so that nerds like us could have a safe space to be ourselves.", 90, 300),
	).Stretch()
	var remove ggui.Action
	if n.Guide.Welcome != "" {
		remove = func(u ggui.UI) {
			n := u.Peek(now)
			n.Guide.Welcome, n.Guide.WelcomeBy = "", backend.User{}
			u.Set(now, n)
		}
	}
	ready := ggui.Derived(func(r ggui.Read) bool { return r.Get(by).Valid() && strings.TrimSpace(r.Get(text)) != "" })
	footed(u, "Set up welcome sign", "", body, ready, remove, func(u ggui.UI) {
		n := u.Peek(now)
		n.Guide.Welcome, n.Guide.WelcomeBy = strings.TrimSpace(u.Peek(text)), known[u.Peek(by)]
		u.Set(now, n)
	})
}

// taskDialog changes something to do for those new to the server, or adds
// it.
func (m *Model) taskDialog(u ggui.UI, guild backend.ID, now newcomersNow, at int) {
	a, fresh := backend.GuideAction{}, at >= len(u.Peek(now).Guide.Actions)
	if !fresh {
		a = u.Peek(now).Guide.Actions[at]
	}
	title, where, how := ggui.State(a.Title), ggui.State(a.ChannelID), ggui.State(0)
	if !fresh {
		how = ggui.State(1)
		if a.Talk {
			how = ggui.State(2)
		}
	}
	var ids []backend.ID
	names := map[backend.ID]string{}
	for _, c := range openChannels(m, guild) {
		if c.Kind != backend.KindVoice && c.Kind != backend.KindStage {
			ids, names[c.ID] = append(ids, c.ID), "#"+c.Name
		}
	}
	body := widget.Column(
		questioned("What should the new member do?", true, tallSelect(ui.TextField(title).Name("What should the new member do?").Placeholder("Ex: Post a photo of your pet").
			Filter(func(s string) string { return cutTo(s, 60) }))),
		widget.Padding(thinRule(), 20, 0),
		questioned("Where should they do it?", true, tallSelect(ui.Select(where).Options(ids).Name("Where should they do it?").Placeholder("Select...").Format(func(id backend.ID) string { return names[id] }))),
		widget.Padding(widget.Text("Channels must be viewable by @everyone").Size(12).LineHeight(16.0/12).Color(hintColor), 8, 0, 0, 0),
		widget.Padding(thinRule(), 20, 0),
		needed("This task is complete when:"),
		radioList("This task is complete when:", how, []int{1, 2}, func(v int) string {
			return map[int]string{1: "Member visits the channel", 2: "Member sends a message in the channel"}[v]
		}),
	).Stretch()
	put := func(u ggui.UI, change func([]backend.GuideAction) []backend.GuideAction) {
		n := u.Peek(now)
		n.Guide.Actions = change(slices.Clone(n.Guide.Actions))
		u.Set(now, n)
	}
	var remove ggui.Action
	name := "Edit task"
	if !fresh {
		remove = func(u ggui.UI) {
			put(u, func(all []backend.GuideAction) []backend.GuideAction { return slices.Delete(all, at, at+1) })
		}
	}
	ready := ggui.Derived(func(r ggui.Read) bool {
		return strings.TrimSpace(r.Get(title)) != "" && r.Get(where).Valid() && r.Get(how) > 0
	})
	footed(u, name, "", body, ready, remove, func(u ggui.UI) {
		a.Title, a.ChannelID, a.Talk = strings.TrimSpace(u.Peek(title)), u.Peek(where), u.Peek(how) == 2
		put(u, func(all []backend.GuideAction) []backend.GuideAction {
			if fresh {
				return append(all, a)
			}
			all[at] = a
			return all
		})
	})
}

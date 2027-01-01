package app

import (
	"context"
	"fmt"
	"slices"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/platform"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// unheard is why an account is not heard from.
type unheard int

const (
	heard unheard = iota
	blocked
	ignored
)

func (w unheard) String() string { return [...]string{"heard", "blocked", "ignored"}[w] }

// mark is the glyph that stands for it.
func (w unheard) mark() string {
	if w == blocked {
		return "ban"
	}
	return "eye-off"
}

// unheardIn is whether this account hears from another.
func unheardIn(cs []backend.Contact, id backend.ID) unheard {
	for _, c := range cs {
		if c.User.ID == id {
			return unheardOf(c)
		}
	}
	return heard
}

func unheardOf(c backend.Contact) unheard {
	switch {
	case c.Relation == backend.RelationBlocked:
		return blocked
	case c.Ignored:
		return ignored
	}
	return heard
}

// awayGuide tells of ignoring and blocking.
const awayGuide = "https://support.discord.com/hc/en-us/articles/28084948873623"

// awayList is a card of the accounts that are blocked or ignored, each with
// a button that ends that: five of them, and five more at a time.
func awayList(m *Model, why unheard, title, end string, act func(ggui.UI, backend.User)) ggui.Widget {
	most := ggui.State(5)
	type listed struct {
		all  []backend.Contact
		most int
	}
	now := ggui.Derived(func(r ggui.Read) listed {
		return listed{slices.DeleteFunc(slices.Clone(r.Get(m.Contacts)), func(c backend.Contact) bool { return unheardOf(c) != why }), r.Get(most)}
	}).WithEqual(func(a, b listed) bool { return a.most == b.most && slices.Equal(a.all, b.all) })
	return ggui.View(now, func(l listed) ggui.Widget {
		if len(l.all) == 0 {
			return ggui.Empty()
		}
		mark := widget.Box(widget.Center(glyph(why.mark(), 24))).Size(40, 40).Radius(20).Fill(theme.Accent)
		parts := []ggui.Widget{widget.Box(widget.Row(mark, widget.Expanded(widget.Column(
			widget.Text(title).Size(16).LineHeight(1.25).Weight(ggui.WeightSemibold).Color(strongColor),
			widget.Text(plural(len(l.all), "account", "accounts")).Size(16).LineHeight(1.25).Weight(ggui.WeightMedium),
		).Stretch())).Gap(8).Align(widget.AlignCenter)).Height(72).Pad(0, 16).Fill(theme.Secondary)}
		for i, c := range l.all[:min(l.most, len(l.all))] {
			if i > 0 {
				parts = append(parts, widget.Padding(widget.EmptyBox().Height(1).Fill(thin(0x97979f, 0x0a)), 0, 16))
			}
			names := []ggui.Widget{widget.Text(c.User.Name).Size(16).LineHeight(1.25).Weight(ggui.WeightSemibold).Color(strongColor).NoWrap().Ellipsis()}
			if c.User.Username != c.User.Name {
				names = append(names, widget.Text(c.User.Username).Size(14).LineHeight(18.0/14).Weight(ggui.WeightMedium).NoWrap().Ellipsis())
			}
			parts = append(parts, widget.Padding(widget.Row(
				face(c.User, 40), widget.Expanded(widget.Column(names...).Stretch()),
				ui.Button(end, func(u ggui.UI) { act(u, c.User) }).Secondary().Size(ui.ButtonLarge).Name(end+" "+c.User.Name),
			).Gap(8).Align(widget.AlignCenter), 16))
		}
		if rest := len(l.all) - l.most; rest > 0 {
			see := fmt.Sprintf("See %d more", min(5, rest))
			parts = append(parts, widget.Padding(widget.Center(ui.Button(see, ggui.SetTo(most, l.most+5)).Secondary().Size(ui.ButtonSmall)), 0, 0, 16, 0))
		}
		return widget.Box(widget.Column(parts...).Stretch()).Radius(8).Clip().Fill(theme.Sidebar)
	})
}

// unheardRow is a message of one who is not heard: nothing until the
// reader asks for those next to it, which the first of them tells of.
func unheardRow(m *Model, msg backend.Message, shape rowShape) ggui.Widget {
	plain := rowShape{head: shape.head || shape.runs > 0, op: shape.op, invites: shape.invites}
	row := ggui.If(shape.run, func() ggui.Widget {
		return widget.Box(messageRow(m, msg, plain)).Fill(rowHover)
	})
	if shape.runs == 0 {
		return row
	}
	hover := ggui.State(false)
	size := m.shape.FontSize
	what := "messages"
	if shape.runs == 1 {
		what = "message"
	}
	line := ggui.View(ggui.Combine(hover, shape.run, func(over, on bool) [2]bool { return [2]bool{over, on} }), func(now [2]bool) ggui.Widget {
		do, ink, icon := "Show", theme.MutedFg, theme.MutedFg
		if now[1] {
			do = "Hide"
		}
		if now[0] {
			ink, icon = linkColor, theme.Destructive
		}
		left, markWidth := m.shape.pad(), float64(avatarSize)
		gap := left
		if m.shape.Compact {
			gap, markWidth = 16, 18
			left += compactInset - 3.4 - gap - markWidth
		}
		text := widget.RichText(
			widget.Span(fmt.Sprintf("%d %s %s \u2014 ", shape.runs, shape.hidden, what)),
			widget.Span(do).Color(ink).Name(do).OnTap(func() { ggui.RunAction(ggui.SetTo(shape.run, !now[1])) }),
		).Size(size).LineHeight(lineSpace)
		row := widget.Padding(widget.Row(
			widget.Box(widget.Center(glyph(shape.hidden.mark(), 16).Color(icon))).Size(markWidth, size*lineSpace),
			widget.Expanded(text),
		).Gap(gap).Align(widget.AlignStart), 4, 24, 4, left)
		if now[0] || now[1] {
			return widget.Box(row).Fill(rowHover)
		}
		return row
	})
	return widget.Column(m.apart(widget.Within(line).OnHover(func(over bool) { ggui.RunAction(ggui.SetTo(hover, over)) }), shape), row).Stretch()
}

// ignoreEntry has the account hear less of another, or as before.
func (m *Model) ignoreEntry(who backend.User) ui.MenuEntry {
	var now unheard
	ggui.RunAction(func(u ggui.UI) { now = unheardIn(u.Peek(m.Contacts), who.ID) })
	if now == ignored {
		return ui.MenuItem("Unignore", func(ggui.UI) { m.setIgnored(who, false) })
	}
	return m.posted("Ignore", func(u ggui.UI) { m.confirmIgnore(u, who) })
}

// profileEntries are what the menu of a profile has: another view of it, if
// there is one, to share it, to have the account come to a server, to keep
// it away, and for who asks for the IDs of things to copy what there is of
// it.
func (m *Model) profileEntries(p backend.Profile, r backend.Relation, view ui.MenuEntry) []ui.MenuEntry {
	who := p.User
	var out []ui.MenuEntry
	if view != nil {
		out = append(out, view)
	}
	out = append(out, m.posted("Share Profile", func(u ggui.UI) { m.shareProfile(u, who, p.Status) }))
	if r != backend.RelationBlocked {
		var here backend.ID
		ggui.RunAction(func(u ggui.UI) { here = u.Peek(m.Guild) })
		if to := m.inviteOver(who, here); to != nil {
			out = append(out, to)
		}
	}
	out = append(out, ui.MenuSeparator())
	if r == backend.RelationBlocked {
		out = append(out, ui.MenuItem("Unblock", func(ggui.UI) { m.setBlocked(who, false) }))
	} else {
		out = append(out, m.ignoreEntry(who), m.posted("Block", func(u ggui.UI) { m.confirmBlock(u, who) }).Destructive())
	}
	if !m.shape.opts.Developer {
		return out
	}
	return append(out, ui.MenuSeparator(), ui.Submenu("Copy User Info", copyEntries(who, p.Banner)...))
}

func (m *Model) setIgnored(who backend.User, on bool) {
	done := who.Name + " unignored"
	if on {
		done = who.Name + " ignored"
	}
	m.do("That did not work", func(ctx context.Context, s backend.Session) error { return s.SetIgnored(ctx, who.ID, on) },
		func(u ggui.UI) { m.say(u, toastGood, done) })
}

// away is a dialog that tells what it is to have an account away.
type away struct {
	why                unheard
	title, under       string
	tells              [3][3]string // a glyph, what happens, and more of it
	after, other, hint string
	button             func(ggui.Action) *ui.ButtonWidget
	act, instead       ggui.Action
}

func (m *Model) confirmIgnore(u ggui.UI, who backend.User) {
	m.askAway(u, who, away{
		why: ignored, title: "Ignore " + who.Name + "?", under: "Get space without letting them know",
		tells: [3][3]string{
			{"circle-check", "Hide their profile and messages", "You can unhide them at any time"},
			{"circle-check", "Mute their notifications and activity", "You'll see less of them on Discord"},
			{"info", "They can still message you and see your activity", "They won't know you ignored them"},
		},
		after: "Not enough?", other: "Block instead", hint: "Stop direct contact and limit what they view",
		button:  func(act ggui.Action) *ui.ButtonWidget { return ui.Button("Ignore", act) },
		act:     func(ggui.UI) { m.setIgnored(who, true) },
		instead: func(u ggui.UI) { m.confirmBlock(u, who) },
	})
}

func (m *Model) confirmBlock(u ggui.UI, who backend.User) {
	m.askAway(u, who, away{
		why: blocked, title: "Block " + who.Name + "?", under: "Stop direct contact and limit what they view",
		tells: [3][3]string{
			{"circle-check", "Stop direct messages", "You can unhide past messages if you want"},
			{"circle-check", "Limit access to your profile and activity", "They won't see your mutual friends, bio, or status"},
			{"warning", "They can interact with you in GDMs and servers", "If you join a voice channel they're active in, we'll let you know"},
		},
		after: "Too much?", other: "Ignore instead", hint: "Get space from them without letting them know",
		button:  func(act ggui.Action) *ui.ButtonWidget { return ui.Button("Block", act).Destructive() },
		act:     func(ggui.UI) { m.setBlocked(who, true) },
		instead: func(u ggui.UI) { m.confirmIgnore(u, who) },
	})
}

func (m *Model) askAway(u ggui.UI, who backend.User, a away) {
	var shown ggui.OverlayHandle
	then := func(act ggui.Action) ggui.Action {
		return func(ggui.UI) {
			shown.Dismiss()
			m.port.Post(act)
		}
	}
	small := func(text string) *widget.TextWidget {
		return widget.Text(text).Size(12).LineHeight(16.0 / 12).Weight(ggui.WeightMedium).Color(theme.MutedFg)
	}
	parts := []ggui.Widget{
		widget.Center(awayFace(who, a.why, theme.Card)),
		widget.Padding(widget.Center(widget.Text(a.title).Size(24).LineHeight(32.0/24).Weight(ggui.WeightSemibold).Color(strongColor).Align(.5)), 16, 0, 0, 0),
		widget.Padding(widget.Center(widget.Text(a.under).Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).Align(.5)), 0, 0, 16, 0),
	}
	for i, t := range a.tells {
		if i > 0 {
			parts = append(parts, widget.EmptyBox().Height(1).Fill(thin(0x97979f, 0x0a)))
		}
		parts = append(parts, widget.Padding(widget.Row(
			glyph(t[0], 24).Color(theme.MutedFg),
			widget.Expanded(widget.Column(
				widget.Text(t[1]).Size(16).LineHeight(1.25).Weight(ggui.WeightSemibold).Color(strongColor), small(t[2]),
			).Gap(2).Stretch()),
		).Gap(16).Align(widget.AlignCenter), 16, 0))
	}
	parts = append(parts,
		widget.Padding(widget.Text(a.after).Size(14).LineHeight(18.0/14).Weight(ggui.WeightSemibold), 16, 0, 8, 0),
		widget.Box(widget.Row(
			widget.Expanded(widget.Column(
				widget.Text(a.other).Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).Color(strongColor), small(a.hint),
			).Gap(2).Stretch()),
			ui.Button("View details", then(a.instead)).Secondary().Size(ui.ButtonSmall).Radius(8),
		).Gap(16).Align(widget.AlignCenter)).Pad(16).Radius(8).Fill(theme.Bg).Border(1, theme.Border),
		widget.Padding(widget.Center(ui.ButtonWith(widget.Text("Explore feature guide").Size(14).LineHeight(18.0/14).Weight(ggui.WeightMedium).Color(linkColor).NoWrap(),
			func(ggui.UI) { _ = platform.OpenURL(awayGuide) }).
			Ghost().Pad(0).Name("Explore feature guide")), 8, 0, 0, 0),
	)
	sized := func(b ggui.Widget) ggui.Widget { return widget.Box(b).Size(100, 40) }
	box := widget.Box(widget.HugY(widget.Column(
		widget.Flexible(thinBar(widget.Scroll(widget.Padding(widget.Column(parts...).Stretch(), 28, 24, 20, 24)))),
		widget.Padding(widget.Align(widget.HugX(widget.Row(
			sized(ui.Button("Cancel", func(ggui.UI) { shown.Dismiss() }).Secondary().Size(ui.ButtonLarge)),
			sized(widget.AutoFocus(a.button(then(a.act)).Size(ui.ButtonLarge))),
		).Gap(12))).Right(), 16, 24),
	).Stretch())).Width(444).Radius(12).Clip().Fill(theme.Card).Border(1, theme.Border).Shadow(liftShadow...)
	shown = arrive(u, ggui.OverlaySpec{
		Layer: ggui.LayerModal, Modal: true, TrapFocus: true, DismissOnEsc: true, DismissOnScrim: true,
		Scrim: windowScrim,
		Build: func(func()) ggui.Widget {
			return widget.Padding(widget.Center(widget.Semantics(box, ggui.RoleDialog, a.title)), 24)
		},
	})
}

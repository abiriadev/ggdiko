package app

import (
	"context"
	"fmt"
	"image/color"
	"reflect"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/icons"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// The rules of AutoMod, as Discord has them: cards, of which one at a time
// opens where it stands to be changed in three steps.

// autoKind is a kind of rule, in Discord's words.
type autoKind struct {
	kind        backend.AutoKind
	title, note string
	mark        string
	// most is how many of it a server may have.
	most int
	// timeout is whether it can silence who it finds.
	timeout bool
}

var autoNames = autoKind{backend.AutoNames, "Block Words in Member Profile Names", "Block specific language in your member's usernames.", "uneasy", 1, false}

// autoKinds are the rules on what is written.
var autoKinds = []autoKind{
	{backend.AutoMentions, "Block Mention Spam", "Block messages with an excessive # of role and user mentions", "at", 1, true},
	{backend.AutoSpam, "Block Suspected Spam Content", "Monitor messages, Forum posts, and threads for potentially spammy content or activity. (Support for English only)", "uneasy", 1, false},
	{backend.AutoFlagged, "Block Commonly Flagged Words", "Flag messages that contain profanity and more. (Support for English only)", "lines", 1, false},
	{backend.AutoWords, "Block Custom Words", "Create your own filter to block specific language from your server.", "lines-plus", 6, true},
}

// fresh is a rule of the kind as Discord begins one.
func (k autoKind) fresh(community bool) backend.AutoRule {
	r := backend.AutoRule{Name: k.title, Kind: k.kind, Enabled: true, Block: true}
	if k.kind == backend.AutoMentions {
		r.Mentions, r.Raids = 20, community
	}
	return r
}

// What a rule may have at most.
const (
	mostWords, mostWordLength     = 1000, 60
	mostPatterns, mostPatternSize = 10, 260
)

// listed splits what was typed into the words of a rule: by commas or
// lines.
func listed(text string) []string {
	var out []string
	for _, w := range strings.FieldsFunc(text, func(r rune) bool { return r == ',' || r == '\n' }) {
		if w = strings.TrimSpace(w); w != "" {
			out = append(out, w)
		}
	}
	return out
}

// autoDraft is a rule as it is being changed, with its words as they are
// typed.
type autoDraft struct {
	rule                 backend.AutoRule
	words, allow, typing string
}

func draftOf(r backend.AutoRule) autoDraft {
	return autoDraft{rule: r, words: strings.Join(r.Words, ", "), allow: strings.Join(r.Allow, ", ")}
}

func sameDraft(a, b autoDraft) bool { return reflect.DeepEqual(a, b) }

// done is the rule that was made, or what keeps it from being saved.
func (d autoDraft) done() (backend.AutoRule, string) {
	r := d.rule
	r.Name = strings.TrimSpace(r.Name)
	r.Words, r.Allow = listed(d.words), listed(d.allow)
	if p := strings.TrimSpace(d.typing); p != "" {
		r.Patterns = append(slices.Clone(r.Patterns), p)
	}
	worded := r.Kind == backend.AutoWords || r.Kind == backend.AutoNames
	sized := func(list []string, most int, what string) string {
		for _, w := range list {
			if n := utf8.RuneCountInString(w); n > most {
				return fmt.Sprintf("%s has an invalid length. %s must be between 1 and %d characters.", w, what, most)
			}
		}
		return ""
	}
	wrong := ""
	switch {
	case r.Name == "":
		wrong = "Enter a rule name"
	case worded && len(r.Words) == 0 && len(r.Patterns) == 0:
		wrong = "Please enter at least one keyword or one regex pattern."
	case len(r.Words) > mostWords:
		wrong = fmt.Sprintf("Please enter no more than %d keywords.", mostWords)
	case len(r.Patterns) > mostPatterns:
		wrong = fmt.Sprintf("Please enter no more than %d regex patterns.", mostPatterns)
	case !r.Block && !r.Alert.Valid() && r.Timeout == 0:
		wrong = "Please add at least one action to this rule."
	}
	if wrong == "" {
		wrong = sized(append(slices.Clone(r.Words), r.Allow...), mostWordLength, "Keywords")
	}
	if wrong == "" {
		wrong = sized(r.Patterns, mostPatternSize, "Regex patterns")
	}
	return r, wrong
}

// autoEdit is the rule being changed: what it was and what it is now.
type autoEdit struct {
	was autoDraft
	now *ggui.StateValue[autoDraft]
}

// autoMod is the page of the rules while it is shown.
type autoMod struct {
	m     *Model
	guild backend.Guild
	// rules are those the server has.
	rules *ggui.StateValue[loaded[[]backend.AutoRule]]
	// edit is the one being changed, or nil, and wrong what keeps it from
	// being saved.
	edit  *ggui.StateValue[*autoEdit]
	wrong *ggui.StateValue[string]
	busy  *ggui.StateValue[bool]
	// tried is what could not be saved: what was wrong with it is said
	// until it is changed.
	tried autoDraft
}

func newAutoMod(m *Model, g backend.Guild) *autoMod {
	a := &autoMod{m: m, guild: g, busy: ggui.State(false), wrong: ggui.State(""),
		rules: ggui.State(loaded[[]backend.AutoRule]{loading: true}).WithEqual(func(a, b loaded[[]backend.AutoRule]) bool { return false }),
		edit:  ggui.State((*autoEdit)(nil))}
	ggui.RunAction(a.load)
	return a
}

func (a *autoMod) load(ggui.UI) {
	var v []backend.AutoRule
	a.m.attempt(func(ctx context.Context, s backend.Session) (err error) {
		v, err = s.AutoRules(ctx, a.guild.ID)
		return err
	}, func(u ggui.UI, err error) {
		next := loaded[[]backend.AutoRule]{got: v}
		if err != nil {
			next.err = err.Error()
		}
		u.Set(a.rules, next)
	})
}

// kinds are the rules offered, those on the members first.
func (a *autoMod) kinds() []autoKind {
	if a.guild.Community {
		return append([]autoKind{autoNames}, autoKinds...)
	}
	return autoKinds
}

// tally is how many of the rules, those not made yet with them, are on.
func (a *autoMod) tally(rules []backend.AutoRule) (on, all int) {
	for _, k := range a.kinds() {
		had := 0
		for _, r := range rules {
			if r.Kind == k.kind {
				had++
				if r.Enabled {
					on++
				}
			}
		}
		all += max(had, 1)
	}
	return on, all
}

// begin has a rule changed, once the changes to another are given up.
func (a *autoMod) begin(r backend.AutoRule) ggui.Action {
	start := func(u ggui.UI) {
		d := draftOf(r)
		e := &autoEdit{was: d, now: ggui.State(d).WithEqual(sameDraft)}
		u.Set(a.wrong, "")
		u.Set(a.edit, e)
		if a.m.leaving == nil {
			return
		}
		mistake := ggui.Combine(e.now, a.wrong, func(now autoDraft, wrong string) string {
			if sameDraft(now, a.tried) {
				return wrong
			}
			return ""
		})
		// What is changed is given up without a word when one leaves.
		u.Set(a.m.leaving.now, &unsaved{
			there: ggui.State(true), busy: a.busy, free: true, within: true, undo: "Cancel",
			say: ggui.Combine(e.now, mistake, func(now autoDraft, wrong string) string {
				switch {
				case wrong != "":
					return wrong
				case sameDraft(now, e.was):
					return fmt.Sprintf("Currently Editing \"%s\" Rule", r.Name)
				}
				return carefulWords
			}),
			bad:   ggui.Map(mistake, func(s string) bool { return s != "" }),
			reset: a.stop, save: a.save,
		})
	}
	return func(u ggui.UI) {
		e := u.Peek(a.edit)
		if e == nil || sameDraft(u.Peek(e.now), e.was) {
			start(u)
			return
		}
		a.sure(u, "Unsaved Changes", fmt.Sprintf("You have unsaved changes to the \"%s\" AutoMod rule. Are you sure you want to stop editing without saving?", e.was.rule.Name), start)
	}
}

// sure asks once more before something is lost.
func (a *autoMod) sure(u ggui.UI, title, note string, act ggui.Action) {
	a.m.port.Post(func(u ggui.UI) {
		var shown ggui.OverlayHandle
		shown = modal{title: title, width: 400, sure: true, under: widget.Text(note).Size(16).LineHeight(1.25).Color(subtleColor), buttons: []*ui.ButtonWidget{
			ui.Button("Cancel", func(ggui.UI) { shown.Dismiss() }).Secondary(),
			ui.Button("Confirm", func(u ggui.UI) {
				shown.Dismiss()
				act(u)
			}).Destructive(),
		}}.show(u)
	})
}

func (a *autoMod) stop(u ggui.UI) {
	u.Set(a.edit, nil)
	if a.m.leaving != nil {
		u.Set(a.m.leaving.now, nil)
	}
}

func (a *autoMod) save(u ggui.UI) {
	e := u.Peek(a.edit)
	if e == nil {
		return
	}
	r, wrong := u.Peek(e.now).done()
	a.tried = u.Peek(e.now)
	u.Set(a.wrong, wrong)
	if wrong != "" {
		return
	}
	u.Set(a.busy, true)
	a.m.attempt(func(ctx context.Context, s backend.Session) error { return s.SaveAutoRule(ctx, a.guild.ID, r) }, func(u ggui.UI, err error) {
		u.Set(a.busy, false)
		switch {
		case u.Peek(a.edit) != e:
		case err != nil:
			u.Set(a.wrong, sentence(err))
			return
		default:
			a.stop(u)
		}
		a.load(u)
	})
}

// remove takes a rule away, once it is sure.
func (a *autoMod) remove(r backend.AutoRule) ggui.Action {
	return func(u ggui.UI) {
		// A community is to keep the one on mentions.
		if r.Kind == backend.AutoMentions && a.guild.Community {
			a.m.port.Post(func(u ggui.UI) {
				var shown ggui.OverlayHandle
				shown = modal{title: "Cannot delete rule", width: 400, sure: true,
					under:   widget.Text("The Mention Spam AutoMod rule cannot be deleted from community servers. Please disable the rule instead.").Size(16).LineHeight(1.25).Color(subtleColor),
					buttons: []*ui.ButtonWidget{ui.Button("Okay", func(ggui.UI) { shown.Dismiss() })},
				}.show(u)
			})
			return
		}
		a.sure(u, "Remove Rule", fmt.Sprintf("Are you sure you want to remove the \"%s\" AutoMod rule?", r.Name), func(u ggui.UI) {
			a.m.do("The rule was not removed", func(ctx context.Context, s backend.Session) error { return s.DeleteAutoRule(ctx, a.guild.ID, r.ID) },
				func(u ggui.UI) {
					a.stop(u)
					a.load(u)
				})
		})
	}
}

// more is what the menu of a rule offers.
func (a *autoMod) more(r backend.AutoRule) []ui.MenuEntry {
	editing := peek(a.edit) != nil
	out := []ui.MenuEntry{ui.MenuItem("Edit Rule", a.begin(r)).Disabled(editing)}
	if r.ID.Valid() {
		out = append(out, ui.MenuItem("Delete Rule", a.remove(r)), ui.MenuSeparator(),
			ui.MenuItem("Copy AutoMod Rule ID", func(ggui.UI) { ggui.CurrentClipboard().Write(r.ID.String()) }).Leading(menuGlyph("id")))
	}
	return out
}

// page lists the rules offered with those the server has.
func (a *autoMod) page() ggui.Widget {
	heading := func(text string, over float64) ggui.Widget {
		return widget.Padding(widget.Text(text).Size(20).LineHeight(1.2).Color(strongColor), over, 0, 12, 0)
	}
	list := ggui.View(a.rules, func(st loaded[[]backend.AutoRule]) ggui.Widget {
		if note, ok := pageNote(st, "the rules"); ok {
			return note
		}
		return ggui.View(a.edit, func(e *autoEdit) ggui.Widget {
			var out []ggui.Widget
			if a.guild.Community {
				out = append(out, heading("Members", 0), widget.Column(a.cards(autoNames, st.got, e)...).Gap(8).Stretch(), heading("Content", 24))
			} else {
				out = append(out, heading("Content", 0))
			}
			var cards []ggui.Widget
			for _, k := range autoKinds {
				cards = append(cards, a.cards(k, st.got, e)...)
			}
			return widget.Column(append(out, widget.Column(cards...).Gap(8).Stretch())...).Stretch()
		})
	})
	return widget.Column(
		pageTitle("AutoMod", ""),
		widget.Padding(saidText(widget.Span("Give your mods a break while keeping your server safe! Set up filters to moderate content and automate a custom response when they\u2019re found, and AutoMod will make it happen.")), 8, 0),
		widget.RichText(help("Learn More", "4421269296535")).Style(line18),
		widget.Padding(list, 16, 0, 0, 0),
		widget.Padding(liveForm(a.m, a.guild.ID, filterSetting), 56, 0, 0, 0),
		// Room for the bar under what is changed.
		ggui.If(ggui.Map(a.edit, func(e *autoEdit) bool { return e != nil }), func() ggui.Widget { return widget.EmptyBox().Height(64) }),
	).Stretch()
}

// cards are the rules there are of a kind, and the way to another.
func (a *autoMod) cards(k autoKind, rules []backend.AutoRule, e *autoEdit) []ggui.Widget {
	var out []ggui.Widget
	for _, r := range rules {
		if r.Kind != k.kind {
			continue
		}
		if e != nil && e.was.rule.ID == r.ID {
			out = append(out, a.editor(k, e))
			continue
		}
		out = append(out, ui.ContextMenuFunc(a.card(k, r), func() []ui.MenuEntry { return a.more(r) }))
	}
	making := e != nil && !e.was.rule.ID.Valid() && e.was.rule.Kind == k.kind
	switch fresh := k.fresh(a.guild.Community); {
	case making:
		out = append(out, a.editor(k, e))
	case len(out) == 0:
		name := "Set Up"
		if k.most > 1 {
			name = "Create"
		}
		out = append(out, a.laid(k, k.title, "", k.note, autoChips(k.kind, true, true, k.timeout), 82,
			ui.Button(name, a.begin(fresh)).Size(ui.ButtonSmall).Name(name+" "+k.title), a.begin(fresh)))
	case len(out) < k.most && e == nil:
		out = append(out, ui.ButtonWith(widget.Box(widget.Center(widget.Row(
			glyph("plus-circle", 20).Color(linkColor),
			widget.Text("Create "+k.title).Size(16).LineHeight(1.25).Weight(ggui.WeightSemibold).Color(linkColor).NoWrap(),
		).Gap(4).Align(widget.AlignCenter))).Height(60).Radius(8).Border(2, theme.Border).Dashed(6, 4), a.begin(fresh)).
			Variant(bareLook).Start().Pad(0).Radius(8).Name("Create "+k.title))
	}
	return out
}

// card is a rule the server has.
func (a *autoMod) card(k autoKind, r backend.AutoRule) ggui.Widget {
	on := ggui.State(r.Enabled)
	turn := ggui.Bind(func(read ggui.Read) bool { return read.Get(on) }, func(u ggui.UI, v bool) {
		u.Set(on, v)
		next := r
		next.Enabled = v
		a.m.attempt(func(ctx context.Context, s backend.Session) error { return s.SaveAutoRule(ctx, a.guild.ID, next) }, func(u ggui.UI, err error) {
			if err != nil {
				u.Set(on, !v)
				a.m.complain(u, "The rule was not changed", err)
				return
			}
			st := u.Peek(a.rules)
			st.got = slices.Clone(st.got)
			for i := range st.got {
				if st.got[i].ID == r.ID {
					st.got[i].Enabled = v
				}
			}
			u.Set(a.rules, st)
		})
	})
	count := ""
	if k.kind == backend.AutoWords {
		count = "(" + countOf(len(r.Words), "word")
		if n := len(r.Patterns); n == 1 {
			count += ", 1 regex"
		} else if n > 1 {
			count += fmt.Sprintf(", %d regexes", n)
		}
		count += ")"
	}
	controls, wide := ggui.Widget(toggle("Enable "+r.Name, turn, nil)), 64.0
	// The one a community has from Discord is not to be taken away.
	if !(k.kind == backend.AutoMentions && a.guild.Community) {
		controls, wide = widget.Row(controls, a.dots(r)).Gap(8).Align(widget.AlignCenter), 80
	}
	return a.laid(k, r.Name, count, "", autoChips(k.kind, r.Block, r.Alert.Valid(), r.Timeout > 0), wide, controls, a.begin(r))
}

func (a *autoMod) dots(r backend.AutoRule) ggui.Widget {
	menu := ui.MenuWith(glyph("dots", 24).Color(subtleColor), a.more(r)...).Name("More options of " + r.Name)
	menu.Trigger().Variant(bareLook).Size(tool24)
	return widget.Box(ui.Tooltip(menu, "More")).Size(24, 24)
}

// laid is a card: what a rule is called and does, and its controls at the
// end, which take wide points. A press anywhere else opens it.
func (a *autoMod) laid(k autoKind, title, count, note string, does ggui.Widget, wide float64, controls ggui.Widget, open ggui.Action) ggui.Widget {
	head := widget.RichText(widget.Span(title), widget.Span(map[bool]string{true: " "}[count != ""]), widget.Span(count).Size(14).Weight(ggui.WeightRegular).Color(theme.MutedFg)).
		Size(16).LineHeight(1.25).Weight(ggui.WeightSemibold).Color(strongColor)
	text := []ggui.Widget{head}
	if note != "" {
		text = append(text, widget.Text(note).Size(14).LineHeight(20.0/14).Color(theme.Fg))
	}
	face := widget.Box(widget.Row(
		widget.Box(widget.Center(glyph(k.mark, 24).Color(strongColor))).Size(40, 40).Radius(20).Fill(rowTint),
		widget.Expanded(widget.Column(append(text, widget.Padding(does, 4, 0, 0, 0))...).Stretch()),
		widget.EmptyBox().Width(wide-16),
	).Gap(16).Align(widget.AlignCenter)).Pad(12, 16).Radius(8).Fill(theme.Card).Border(1, theme.Border)
	return widget.Stack(ui.ButtonWith(face, open).Variant(bareLook).Start().Pad(0).Radius(8).Name("Edit rule "+title)).
		Over(widget.Align(controls).At(1, .5), ggui.EdgeInsets{Right: 17})
}

// autoChips are what a rule does, or may do.
func autoChips(kind backend.AutoKind, block, alert, timeout bool) ggui.Widget {
	var out []ggui.Widget
	chip := func(on bool, icon ggui.Widget, text string) {
		if on {
			out = append(out, widget.Box(widget.Row(icon, widget.Text(text).Size(12).LineHeight(16.0/12).Weight(ggui.WeightMedium).Color(subtleColor).NoWrap()).
				Gap(5).Align(widget.AlignCenter)).Height(24).Pad(0, 8, 0, 7).Radius(12).Fill(thin(0x9595a2, 0x29)))
		}
	}
	if kind == backend.AutoNames {
		chip(block, glyph("chat-stop", 14).Color(theme.MutedFg), "block member interactions")
	} else {
		chip(block, glyph("circle-x", 14).Color(theme.MutedFg), "block message")
	}
	chip(alert, glyph("hash", 14).Color(theme.MutedFg), "send alert")
	chip(timeout, glyph("clock-stop", 14).Color(theme.MutedFg), "timeout member")
	return widget.Wrap(out...).Gap(4).RunGap(4)
}

// editor is a rule being changed: its name, and the three steps.
func (a *autoMod) editor(k autoKind, e *autoEdit) ggui.Widget {
	name := of(e.now, func(d autoDraft) string { return d.rule.Name }, func(d *autoDraft, v string) { d.rule.Name = v })
	on := of(e.now, func(d autoDraft) bool { return d.rule.Enabled }, func(d *autoDraft, v bool) { d.rule.Enabled = v })
	head := widget.Box(widget.Row(
		widget.Expanded(widget.Column(fieldLabel("Rule Name"), fieldBox(name, "Rule Name", "Enter a rule name", 100)).Gap(8).Stretch()),
		widget.EmptyBox().Width(32), toggle("Enable "+e.was.rule.Name, on, nil), widget.EmptyBox().Width(8), a.dots(e.was.rule),
	).Align(widget.AlignCenter)).Pad(12, 17, 12, 16)
	step := func(n string, title string, parts ...ggui.Widget) ggui.Widget {
		inner := append([]ggui.Widget{widget.Text(title).Size(16).LineHeight(1.25).Color(strongColor)}, parts...)
		return widget.Row(
			widget.Padding(widget.Box(widget.Center(widget.Text(n).Size(16).LineHeight(1).Weight(ggui.WeightSemibold).Color(strongColor))).Size(32, 32).Radius(16).Fill(thin(0x97979f, 0x29)), 6, 8, 0, 0),
			widget.Expanded(widget.Box(widget.Column(inner...).Stretch()).Pad(12).Radius(8).Border(1, theme.Border)),
		).Align(widget.AlignStart)
	}
	then := func(g *icons.Glyph) ggui.Widget {
		return widget.Row(widget.Expanded(widget.EmptyBox()), g.Icon().Size(24).Color(theme.Border), widget.Expanded(widget.EmptyBox()))
	}
	pass := "Allow certain roles or channels (optional)"
	if k.kind == backend.AutoNames {
		pass = "Allow certain roles (optional)"
	}
	return widget.Box(widget.Column(head, widget.Padding(widget.Column(
		a.looksFor(k, e, step), then(lucide.ArrowDown),
		step("2", "Choose a response", widget.Padding(a.responses(k, e), 8, 0, 0, 0)), then(lucide.X),
		step("3", pass, widget.Padding(a.passes(k, e), 8, 0, 4, 0),
			widget.Text("Pssst \u2014 members with Admin and Manage Server permissions are always excluded from filter rules.").Size(12).LineHeight(16.0/12).Color(theme.Fg)),
	).Stretch(), 0, 16, 16, 16)).Stretch()).Radius(8).Fill(theme.Card).Border(1, theme.Border)
}

func small12(text string) *widget.TextWidget {
	return widget.Text(text).Size(12).LineHeight(16.0 / 12).Color(theme.Fg)
}

// wordsField takes the words of a rule, and counts them.
func wordsField(text ggui.Binding[string], name string, high float64, most int) ggui.Widget {
	return widget.Stack(areaBoxAt(13, text, name, "Enter 1 or more words or phrases", high, most*(mostWordLength+2))).
		Over(widget.Align(ggui.View(ggui.Derived(func(r ggui.Read) int { return len(listed(r.Get(text))) }), func(n int) ggui.Widget {
			ink := color.Color(theme.MutedFg)
			if n > most {
				ink = theme.Destructive
			}
			return widget.Text(fmt.Sprintf("%d / %d", n, most)).Size(12).LineHeight(16.0 / 12).Color(ink).NoWrap()
		})).At(1, 1), ggui.EdgeInsets{Right: 12, Bottom: 9})
}

// folded is a part of a step that opens under its name.
func foldedPart(title string, open bool, inside func() ggui.Widget) ggui.Widget {
	shown := ggui.State(open)
	return widget.Box(widget.Column(
		ggui.View(shown, func(on bool) ggui.Widget {
			mark := lucide.ChevronDown
			if on {
				mark = lucide.ChevronUp
			}
			return ui.ButtonWith(widget.Box(widget.Row(widget.Expanded(widget.Text(title).Style(line18).Color(strongColor)), mark.Icon().Size(24).Color(subtleColor)).
				Align(widget.AlignCenter)).Height(40).Pad(0, 12), ggui.SetTo(shown, !on)).Variant(bareLook).Start().Pad(0).Radius(8).Name(title)
		}),
		ggui.If(shown, func() ggui.Widget { return widget.Padding(inside(), 0, 12, 12, 12) }),
	).Stretch()).Radius(8).Fill(panelFill)
}

// looksFor is the first step: what the rule looks for.
func (a *autoMod) looksFor(k autoKind, e *autoEdit, step func(n, title string, parts ...ggui.Widget) ggui.Widget) ggui.Widget {
	allow := func(most int) ggui.Widget {
		return foldedPart("Allow words and phrases (optional)", len(e.was.rule.Allow) > 0, func() ggui.Widget {
			return widget.Column(
				wordsField(of(e.now, func(d autoDraft) string { return d.allow }, func(d *autoDraft, v string) { d.allow = v }), "Allow words and phrases", 78, most),
				small12("Add words or phrases members are allowed to use, separated by a comma (cat, happy puppy, *cookie*)"),
			).Gap(3).Stretch()
		})
	}
	switch k.kind {
	case backend.AutoMentions:
		count := of(e.now, func(d autoDraft) int { return d.rule.Mentions }, func(d *autoDraft, v int) { d.rule.Mentions = min(max(v, 1), 50) })
		rows := []ggui.Widget{responseRow(glyph("at", 24).Color(theme.MutedFg), "Unique mentions (role + user) per message",
			[]ggui.Widget{said12("Limit the number of unique mentions in each message.", subtleColor)}, stepper("Mentions", count, 1, 50))}
		if a.guild.Community {
			raids := of(e.now, func(d autoDraft) bool { return d.rule.Raids }, func(d *autoDraft, v bool) { d.rule.Raids = v })
			rows = append(rows, responseRow(glyph("shield", 24).Color(theme.MutedFg), "Enable mention raid detection",
				[]ggui.Widget{said12("Allow automatic detection of mention raids in the server.", subtleColor)}, checkBox("Enable mention raid detection", raids, nil)))
		}
		return step("1", "Configure limits", widget.Padding(widget.Column(rows...).Gap(4).Stretch(), 8, 0, 0, 0))
	case backend.AutoSpam:
		return step("1", "If message is suspected of being spam...")
	case backend.AutoFlagged:
		row := func(title, note string, get func(*backend.AutoRule) *bool) ggui.Widget {
			on := of(e.now, func(d autoDraft) bool { return *get(&d.rule) }, func(d *autoDraft, v bool) { *get(&d.rule) = v })
			return ggui.View(on, func(v bool) ggui.Widget {
				return ui.ButtonWith(widget.Row(checkMark(v), widget.Expanded(widget.Column(
					widget.Text(title).Size(16).LineHeight(1.25).Color(strongColor),
					widget.Text(note).Style(plain18).Color(subtleColor),
				).Gap(4).Stretch())).Gap(12).Align(widget.AlignStart), func(u ggui.UI) { u.Set(on, !v) }).Variant(bareLook).Start().Pad(0).Radius(8).Name(title).Selected(v)
			})
		}
		return step("1", "Select the type of language",
			widget.Padding(widget.Column(
				row("Severe Profanity", "Extreme forms of swearing or cursing", func(r *backend.AutoRule) *bool { return &r.Profanity }),
				row("Insults & Slurs", "Personally insulting terms and terms that may be considered hate speech", func(r *backend.AutoRule) *bool { return &r.Slurs }),
				row("Sexual Content", "Terms that refer to sexually explicit behavior or activity", func(r *backend.AutoRule) *bool { return &r.Sexual }),
			).Gap(16).Stretch(), 16, 0, 20, 0), allow(mostWords))
	}
	return step("1", "Choose your words",
		widget.Padding(wordsField(of(e.now, func(d autoDraft) string { return d.words }, func(d *autoDraft, v string) { d.words = v }), "Choose your words", 78, mostWords), 8, 0, 3, 0),
		small12("Separate words or phrases with a comma (dog, cat, tiger) or new line. For each word, use * at the beginning, end, or both for partial matching."),
		widget.Padding(foldedPart("Use regex patterns for advanced matching (optional)", len(e.was.rule.Patterns) > 0, func() ggui.Widget { return a.patterns(e) }), 16, 0),
		allow(100))
}

// patterns are the regular expressions of a rule, each to take away, and a
// field for the next.
func (a *autoMod) patterns(e *autoEdit) ggui.Widget {
	now := ggui.Map(e.now, func(d autoDraft) []string { return d.rule.Patterns }).WithEqual(slices.Equal[[]string])
	typing := of(e.now, func(d autoDraft) string { return d.typing }, func(d *autoDraft, v string) {
		// Each line is one of its own.
		lines := strings.Split(v, "\n")
		for _, line := range lines[:len(lines)-1] {
			if line = strings.TrimSpace(line); line != "" {
				d.rule.Patterns = append(slices.Clone(d.rule.Patterns), line)
			}
		}
		d.typing = lines[len(lines)-1]
	})
	chips := ggui.View(now, func(list []string) ggui.Widget {
		var out []ggui.Widget
		for i, p := range list {
			out = append(out, widget.Box(widget.Row(
				widget.Text(p).Style(plain18).Color(strongColor),
				ui.ButtonWith(lucide.X.Icon().Size(14).Color(subtleColor), func(u ggui.UI) {
					d := u.Peek(e.now)
					d.rule.Patterns = slices.Delete(slices.Clone(d.rule.Patterns), i, i+1)
					u.Set(e.now, d)
				}).Variant(bareLook).Size(tool16).Name("Remove "+p),
			).Gap(4).Align(widget.AlignCenter)).Pad(3, 6, 3, 8).Radius(4).Fill(rowTint))
		}
		if len(out) == 0 {
			return ggui.Empty()
		}
		return widget.Padding(widget.Wrap(out...).Gap(4).RunGap(4), 0, 0, 4, 0)
	})
	said := ggui.If(ggui.Map(e.now, func(d autoDraft) bool { return d.typing == "" && len(d.rule.Patterns) == 0 }), func() ggui.Widget {
		return widget.Text("^b(a|@)d$\nw(o|0)rd(s|$)").Size(16).LineHeight(1.25).Color(hintColor)
	})
	field := widget.Box(widget.Column(chips, widget.Stack(widget.TextInput(typing).Lines(1).Name("Regex patterns").Style(ggui.TextStyle{Size: 16, LineHeight: 1.25})).
		Over(said, ggui.EdgeInsets{})).Stretch()).MinHeight(100).Pad(10, 12, 24, 12).Radius(4).Fill(theme.Sidebar).Border(1, theme.InputBorder)
	return widget.Column(
		widget.Stack(field).Over(widget.Align(ggui.View(now, func(list []string) ggui.Widget {
			return widget.Text(fmt.Sprintf("%d / %d", len(list), mostPatterns)).Size(12).LineHeight(16.0 / 12).Color(theme.MutedFg).NoWrap()
		})).At(1, 1), ggui.EdgeInsets{Right: 8, Bottom: 8}),
		widget.RichText(widget.Span("Use a new line for each regex pattern. Case-insensitive and global flags are applied by default (and other flags are not supported). Visit our "),
			help("Help Center", "10069840290711"), widget.Span(" for more info.")).Size(12).LineHeight(16.0/12).Color(theme.Fg),
	).Gap(3).Stretch()
}

func said12(text string, ink color.Color) ggui.Widget {
	return widget.Text(text).Size(12).LineHeight(16.0 / 12).Weight(ggui.WeightMedium).Color(ink)
}

// responseRow is a thing a rule does or is set to, with its control.
func responseRow(mark ggui.Widget, title string, notes []ggui.Widget, control ggui.Widget) ggui.Widget {
	return widget.Box(widget.Row(mark, widget.Expanded(widget.Column(
		append([]ggui.Widget{widget.Text(title).Size(14).LineHeight(18.0 / 14).Weight(ggui.WeightSemibold).Color(strongColor)}, notes...)...).Stretch()), control,
	).Gap(12).Align(widget.AlignCenter)).Pad(8, 12).MinHeight(50).Radius(8).Fill(rowTint)
}

// checkBox is a box to check by itself.
func checkBox(name string, on ggui.Binding[bool], act func(u ggui.UI, v bool)) ggui.Widget {
	if act == nil {
		act = func(u ggui.UI, v bool) { u.Set(on, v) }
	}
	return ggui.View(on, func(v bool) ggui.Widget {
		return ui.ButtonWith(checkMark(v), func(u ggui.UI) { act(u, !v) }).Variant(bareLook).Pad(0).Radius(4).Name(name).Selected(v)
	})
}

// stepper is a number to take one from or add one to.
func stepper(name string, value ggui.Binding[int], low, high int) ggui.Widget {
	by := func(g *icons.Glyph, label string, d, edge int) ggui.Widget {
		return ui.ButtonWith(g.Icon().Size(16).Color(subtleColor), func(u ggui.UI) { u.Set(value, min(max(u.Peek(value)+d, low), high)) }).
			Ghost().Pad(0).Size(square32).Name(label).BindDisabled(ggui.Equal(value, edge))
	}
	text := ggui.Bind(func(r ggui.Read) string { return fmt.Sprint(r.Get(value)) }, func(u ggui.UI, s string) {
		n := 0
		for _, c := range s {
			if c >= '0' && c <= '9' {
				n = min(n*10+int(c-'0'), high)
			}
		}
		u.Set(value, max(n, low))
	})
	return widget.Row(by(lucide.Minus, "Decrement", -1, low), widget.Box(litField(40, widget.Align(widget.TextInput(text).Name(name).
		Style(ggui.TextStyle{Size: 16}).MinWidth(20)).At(.5, .5))).Width(48), by(lucide.Plus, "Increment", 1, high)).Gap(4).Align(widget.AlignCenter)
}

var square32 = ui.NewVariant("square-32", func(*theme.Theme) ui.ButtonSize { return square(32, 8) })

// autoTimes are for how long a rule can silence a member.
var autoTimes = []time.Duration{time.Minute, 5 * time.Minute, 10 * time.Minute, time.Hour, 24 * time.Hour, 7 * 24 * time.Hour}

func autoTime(d time.Duration) string {
	switch d {
	case time.Minute:
		return "60 secs"
	case time.Hour:
		return "1 hour"
	case 24 * time.Hour:
		return "1 day"
	case 7 * 24 * time.Hour:
		return "1 week"
	}
	return countOf(int(d/time.Minute), "min")
}

// responses is the second step: what the rule does.
func (a *autoMod) responses(k autoKind, e *autoEdit) ggui.Widget {
	set := func(change func(*autoDraft)) ggui.Action {
		return func(u ggui.UI) {
			d := u.Peek(e.now)
			change(&d)
			u.Set(e.now, d)
		}
	}
	more := func(text string, bold, name string, act ggui.Action) ggui.Widget {
		ink := color.Color(theme.MutedFg)
		if bold != "" {
			ink = subtleColor
		}
		spans := []widget.TextSpan{widget.Span(text + " ")}
		if bold != "" {
			spans = append(spans, widget.Span(bold).Weight(ggui.WeightBold), widget.Span(" "))
		}
		spans = append(spans, widget.Span(name).Name(name).Weight(ggui.WeightSemibold).Color(linkColor).OnTap(func() { a.m.port.Post(act) }))
		return widget.RichText(spans...).Size(12).LineHeight(16.0 / 12).Weight(ggui.WeightMedium).Color(ink)
	}
	part := func(pick func(backend.AutoRule) any, build func(r backend.AutoRule) ggui.Widget) ggui.Widget {
		return ggui.View(ggui.Map(e.now, func(d autoDraft) any { return pick(d.rule) }), func(any) ggui.Widget { return build(peek(e.now).rule) })
	}
	var rows []ggui.Widget
	if k.kind == backend.AutoNames {
		rows = append(rows, responseRow(glyph("chat-stop", 24).Color(theme.MutedFg), "Block member interactions",
			[]ggui.Widget{said12("Prevents a member from using text, voice, or other interactions.", subtleColor)}, widget.Opacity(checkMark(true), .5)))
	} else {
		note := map[backend.AutoKind]string{backend.AutoMentions: "Block messages with an excessive # of unique mentions.",
			backend.AutoSpam: "Block messages with spam-like content from being posted."}[k.kind]
		if note == "" {
			note = "Block messages containing these words from being posted."
		}
		rows = append(rows, responseRow(glyph("circle-x", 24).Color(theme.MutedFg), "Block message",
			[]ggui.Widget{said12(note, subtleColor), more("A custom error message can be shown to members.", "", "Edit Custom Message", func(u ggui.UI) { a.messageDialog(u, e) })},
			checkBox("Block message", of(e.now, func(d autoDraft) bool { return d.rule.Block }, func(d *autoDraft, v bool) { d.rule.Block = v }), nil)))
	}
	rows = append(rows, part(func(r backend.AutoRule) any { return r.Alert }, func(r backend.AutoRule) ggui.Widget {
		notes := []ggui.Widget{said12("Sends an alert containing the flagged message to a chosen channel.", subtleColor)}
		if r.Alert.Valid() {
			notes = append(notes, more("Alert message will be sent to", "#"+a.m.nameOfChannel(a.guild.ID, r.Alert)+".", "Edit Channel", func(u ggui.UI) { a.alertDialog(u, e) }))
		}
		on := ggui.Map(e.now, func(d autoDraft) bool { return d.rule.Alert.Valid() })
		return responseRow(glyph("hash", 24).Color(theme.MutedFg), "Send alert", notes, ui.ButtonWith(checkMark(r.Alert.Valid()), func(u ggui.UI) {
			if u.Peek(on) {
				set(func(d *autoDraft) { d.rule.Alert = 0 })(u)
				return
			}
			a.m.port.Post(func(u ggui.UI) { a.alertDialog(u, e) })
		}).Variant(bareLook).Pad(0).Radius(4).Name("Send alert").Selected(r.Alert.Valid()))
	}))
	if k.timeout {
		rows = append(rows, part(func(r backend.AutoRule) any { return r.Timeout }, func(r backend.AutoRule) ggui.Widget {
			notes := []ggui.Widget{said12("Temporarily disables a member's ability to send messages or join voice channels.", subtleColor)}
			if r.Timeout > 0 {
				who := "Members who use blocked words will be timed out for:"
				if k.kind == backend.AutoMentions {
					who = "Members who exceed your set mention limit will be timed out for:"
				}
				notes = append(notes, more(who, autoTime(r.Timeout), "Edit Duration", func(u ggui.UI) { a.timeoutDialog(u, e) }))
			}
			may := a.guild.May.Has(backend.MayTimeOut)
			box := ggui.Widget(ui.ButtonWith(checkMark(r.Timeout > 0), func(u ggui.UI) {
				if u.Peek(e.now).rule.Timeout > 0 {
					set(func(d *autoDraft) { d.rule.Timeout = 0 })(u)
					return
				}
				a.m.port.Post(func(u ggui.UI) { a.timeoutDialog(u, e) })
			}).Variant(bareLook).Pad(0).Radius(4).Name("Timeout member").Selected(r.Timeout > 0).Disabled(!may))
			if !may {
				box = ui.Tooltip(box, "Timeout Members permission is required to configure this action.")
			}
			return responseRow(glyph("clock-stop", 24).Color(theme.MutedFg), "Timeout member", notes, box)
		}))
	}
	return widget.Column(rows...).Gap(4).Stretch()
}

// nameOfChannel is how a channel of a server is called.
func (m *Model) nameOfChannel(guild, id backend.ID) string {
	if m.session != nil {
		for _, c := range m.session.Channels(guild) {
			if c.ID == id {
				return c.Name
			}
		}
	}
	return "unknown"
}

// small is a dialog on what a rule does, which changes it once it is
// saved.
func (a *autoMod) small(u ggui.UI, title, note, button string, body ggui.Widget, held ggui.Readable[bool], save ggui.Action) {
	var shown ggui.OverlayHandle
	go_ := ui.Button(button, func(u ggui.UI) {
		shown.Dismiss()
		save(u)
	})
	if held != nil {
		go_.BindDisabled(held)
	}
	shown = modal{title: title, width: 480, under: widget.Text(note).Size(16).LineHeight(1.25).Color(subtleColor), body: body,
		buttons: []*ui.ButtonWidget{ui.Button("Cancel", func(ggui.UI) { shown.Dismiss() }).Secondary(), go_}}.show(u)
}

func (a *autoMod) change(e *autoEdit, change func(u ggui.UI, r *backend.AutoRule)) ggui.Action {
	return func(u ggui.UI) {
		d := u.Peek(e.now)
		change(u, &d.rule)
		u.Set(e.now, d)
	}
}

func (a *autoMod) messageDialog(u ggui.UI, e *autoEdit) {
	text := ggui.State(u.Peek(e.now).rule.Message)
	a.small(u, "Edit Custom Message", "Your custom message will be shown when AutoMod blocks a member's message. This is a chance to help members understand your server's guidelines!",
		"Edit", areaBox(text, "Custom message", "Enter your custom message", 89, 150), nil,
		a.change(e, func(u ggui.UI, r *backend.AutoRule) { r.Message = strings.TrimSpace(u.Peek(text)) }))
}

func (a *autoMod) alertDialog(u ggui.UI, e *autoEdit) {
	to := ggui.State(u.Peek(e.now).rule.Alert)
	a.small(u, "Send alert", "Choose a channel to post the alert message to. The alert will contain the flagged message contents, author, and channel it was originally posted to.",
		"Save", widget.Column(channelSelect(a.m, a.guild.ID, "Alert channel", "Select a text channel", to, backend.KindText),
			widget.Text("Anyone with access to this text channel will see the alert.").Style(plain18).Color(subtleColor)).Gap(8).Stretch(),
		ggui.Map(to, func(id backend.ID) bool { return !id.Valid() }),
		a.change(e, func(u ggui.UI, r *backend.AutoRule) { r.Alert = u.Peek(to) }))
}

func (a *autoMod) timeoutDialog(u ggui.UI, e *autoEdit) {
	now := u.Peek(e.now).rule.Timeout
	if now == 0 {
		now = time.Minute
	}
	span := ggui.State(now)
	a.small(u, "Timeout member", "Choose how long you want to timeout a member if they break this rule. Members in timeout are temporarily not allowed to chat, react in text channels, or connect to voice or Stage channels.",
		"Save", widget.Row(widget.Expanded(tallSelect(ui.Select(span).Options(autoTimes).Format(autoTime).Name("Duration")))), nil,
		a.change(e, func(u ggui.UI, r *backend.AutoRule) { r.Timeout = u.Peek(span) }))
}

// passes is the third step: whom and what the rule leaves alone.
func (a *autoMod) passes(k autoKind, e *autoEdit) ggui.Widget {
	names := map[backend.ID]string{}
	roles := map[backend.ID]bool{}
	var offered []backend.ID
	hint := "Enter roles..."
	if a.m.session != nil {
		if k.kind != backend.AutoNames {
			hint = "Search channels or roles"
			for _, c := range a.m.session.Channels(a.guild.ID) {
				if c.Kind != backend.KindThread {
					offered, names[c.ID] = append(offered, c.ID), "#"+c.Name
					if c.Kind == backend.KindCategory {
						names[c.ID] = c.Name
					}
				}
			}
		}
		for _, r := range a.m.session.Roles(a.guild.ID) {
			if r.ID != a.guild.ID {
				offered, names[r.ID], roles[r.ID] = append(offered, r.ID), "@"+r.Name, true
			}
		}
	}
	chosen := of(e.now, func(d autoDraft) []backend.ID { return append(slices.Clone(d.rule.PassChannels), d.rule.PassRoles...) }, func(d *autoDraft, v []backend.ID) {
		d.rule.PassChannels, d.rule.PassRoles = nil, nil
		for _, id := range v {
			if roles[id] {
				d.rule.PassRoles = append(d.rule.PassRoles, id)
			} else {
				d.rule.PassChannels = append(d.rule.PassChannels, id)
			}
		}
	})
	return widget.Row(widget.Expanded(tallSelect(ui.ComboboxMultiple(chosen).Options(offered).Name(hint).Placeholder(hint).Format(func(id backend.ID) string { return cmpOr(names[id], "Unknown") }))))
}

// peek reads a state outside of what is built from it.
func peek[T any](s ggui.Source[T]) T {
	var v T
	ggui.RunAction(func(u ggui.UI) { v = u.Peek(s) })
	return v
}

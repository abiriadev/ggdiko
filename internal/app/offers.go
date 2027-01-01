package app

import (
	"strings"
	"time"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/emoji"
)

// Offers are the completions of the word before the caret in a field that
// writes a message: the composer, or a message while it is edited.
type Offers struct {
	m *Model
	// draft is what the field writes, and input the field as last built.
	draft *ggui.StateValue[string]
	input *widget.TextInputWidget
	// commands is whether the slash commands are offered.
	commands bool

	// List are the completions, and At is the one chosen among them.
	List *ggui.DerivedValue[[]Suggestion]
	At   *ggui.StateValue[int]
	// scroll is how far down the list of them shows, and room how much of
	// it shows at once, where that is less than all.
	scroll *ggui.StateValue[float64]
	room   float64
	// caret is where the field has been seen to have its caret, and off
	// where the completions were dismissed.
	caret, off *ggui.StateValue[spot]
	// seen is the field as note has last seen it.
	seen widget.TextInputState
}

// spot is a place in a text.
type spot struct {
	text string
	at   int
}

func newOffers(m *Model, draft *ggui.StateValue[string], commands bool, room float64) *Offers {
	o := &Offers{m: m, draft: draft, commands: commands, room: room,
		At: ggui.State(0), scroll: ggui.State(0.0), caret: ggui.State(spot{}), off: ggui.State(spot{at: -1})}
	o.List = ggui.Derived(o.find)
	return o
}

// before is the draft up to the caret, and after the rest of it. Until the
// field has been seen with a text, its caret is at the end.
func (o *Offers) before(draft string, caret spot) (before, after string) {
	if caret.text != draft || caret.at > len(draft) {
		return draft, ""
	}
	return draft[:caret.at], draft[caret.at:]
}

func (o *Offers) find(r ggui.Read) []Suggestion {
	m, draft := o.m, r.Get(o.draft)
	before, _ := o.before(draft, r.Get(o.caret))
	if r.Get(o.off) == (spot{draft, len(before)}) {
		return nil
	}
	if o.commands && isCommand(draft) {
		if known := r.Get(m.Commands); known.channel == r.Get(m.Channel) && len(known.list) > 0 {
			if list := suggestCommands(draft, known.list); len(list) > 0 {
				return list
			}
		}
	}
	if word, _ := lastWord(before); !completes(word) {
		return nil
	}
	var custom []backend.Emoji
	for _, g := range m.emojiGroups(r.Get(m.Guild)) {
		custom = append(custom, g.emojis...)
	}
	members := r.Get(m.Members)
	out := suggest(before, people(members, r.Get(m.Messages)), r.Get(m.Channels), custom)
	for i, s := range out {
		for _, row := range members.Rows {
			if s.User.Valid() && row.Section == "" && row.Member.User.ID == s.User {
				out[i].Status = row.Member.Status
			}
		}
	}
	if guild := r.Get(m.Guild); guild != backend.Home && m.session != nil {
		var may backend.Permissions
		for _, g := range r.Get(m.Guilds) {
			if g.ID == guild {
				may = g.May
			}
		}
		out = append(out, suggestMany(before, m.session.Roles(guild), may.Has(backend.MayMentionEveryone))...)
	}
	return out
}

// note takes in where the field has its caret, which it is asked for
// whenever it has been drawn.
func (o *Offers) note() {
	if o.input == nil {
		return
	}
	now := o.input.EditingState()
	if !now.Focused || now == o.seen {
		return // it opens with its caret before all
	}
	o.seen = now
	// What is written meanwhile is in the state asked for then.
	o.m.port.Post(func(u ggui.UI) {
		draft, now := u.Peek(o.draft), o.input.EditingState()
		if at, ok := caretIn(draft, now.Text, now.Caret); ok {
			u.Set(o.caret, spot{draft, at})
		}
	})
}

// claims is which keys the field keeps from moving the focus: Tab, while
// it takes a completion.
func (o *Offers) claims(ev ggui.KeyEvent) bool {
	offered := false
	ggui.RunAction(func(u ggui.UI) { offered = len(u.Peek(o.List)) > 0 })
	return offered && ev.Key == ggui.KeyTab && ev.Mods == (ggui.Mods{})
}

// caretIn is where in a draft the caret is that a field has at a place of
// what it shows, where the mentions and emoji read otherwise than they are
// written. Between two of those it is not known.
func caretIn(draft, shown string, caret int) (int, bool) {
	switch {
	case strings.HasPrefix(draft, shown[:caret]):
		return caret, true
	case strings.HasSuffix(draft, shown[caret:]):
		return len(draft) - len(shown) + caret, true
	}
	return 0, false
}

// put writes text in the draft in place of what is between from and the
// caret, and has the caret after it.
func (o *Offers) put(u ggui.UI, from int, text string) {
	draft := u.Peek(o.draft)
	_, after := o.before(draft, u.Peek(o.caret))
	now := draft[:from] + text + after
	at := from + len(text)
	u.Set(o.draft, now)
	u.Set(o.caret, spot{now, at})
	u.Set(o.At, 0)
	u.Set(o.scroll, 0)
	if after != "" {
		o.m.port.Post(func(ggui.UI) {
			if o.input != nil {
				o.input.Select(at, at)
			}
		})
	}
}

// Accept completes the word before the caret with the completion at index
// i. It reports whether there was one.
func (o *Offers) Accept(u ggui.UI, i int) bool {
	m, list := o.m, u.Peek(o.List)
	if i < 0 || i >= len(list) {
		return false
	}
	s := list[i]
	if s.Command != nil {
		u.Set(o.At, 0)
		if len(s.Command.Fields) > 0 {
			m.StartCommand(u, *s.Command)
			return true
		}
		// Enter once more runs it.
		m.command = *s.Command
		u.Set(o.draft, s.Text)
		u.Set(o.off, spot{s.Text, len(s.Text)})
		u.Set(o.caret, spot{s.Text, len(s.Text)})
		return true
	}
	if s.Emoji.Name != "" {
		if plain, ok := emoji.Untoned(s.Emoji.Name); ok && !s.Emoji.ID.Valid() {
			s.Text = plain.Toned(u.Peek(m.SkinTone))
			s.Token, s.Emoji.Name = s.Text, s.Text
		}
		m.useEmoji(u, s.Emoji)
	}
	before, _ := o.before(u.Peek(o.draft), u.Peek(o.caret))
	_, at := lastWord(before)
	if s.Token != s.Text {
		m.accepted[s.Text] = s.Token
	}
	o.put(u, at, s.Text+" ")
	return true
}

// Move moves the choice by d, around the ends. It reports whether anything
// is offered.
func (o *Offers) Move(u ggui.UI, d int) bool {
	list := u.Peek(o.List)
	n := len(list)
	if n == 0 {
		return false
	}
	at := ((u.Peek(o.At)+d)%n + n) % n
	u.Set(o.At, at)
	// The row is kept in sight, and the heading with the first.
	top, tall, room := suggestTop(list, at)
	room = min(room, o.room-8)
	from := top
	if at == 0 {
		from = 0
	}
	u.Set(o.scroll, min(max(u.Peek(o.scroll), top+tall-room), from))
	return true
}

// Dismiss hides the completions until the draft or the caret changes. It
// reports whether any was offered.
func (o *Offers) Dismiss(u ggui.UI) bool {
	if len(u.Peek(o.List)) == 0 {
		return false
	}
	draft := u.Peek(o.draft)
	before, _ := o.before(draft, u.Peek(o.caret))
	u.Set(o.off, spot{draft, len(before)})
	return true
}

// Insert puts an emoji at the caret, as the picker does.
func (o *Offers) Insert(u ggui.UI, e backend.Emoji) {
	s := emojiSuggestion(e)
	if s.Token != s.Text {
		o.m.accepted[s.Text] = s.Token
	}
	before, _ := o.before(u.Peek(o.draft), u.Peek(o.caret))
	text := s.Text + " "
	if before != "" && !strings.HasSuffix(before, " ") && !strings.HasSuffix(before, "\n") {
		text = " " + text
	}
	o.put(u, len(before), text)
}

// key is what a key does while completions are offered: it chooses among
// them. It reports whether the key was taken.
func (o *Offers) key(ev ggui.KeyEvent) bool {
	taken := false
	run := func(act func(ggui.UI) bool) { ggui.RunAction(func(u ggui.UI) { taken = act(u) }) }
	switch ev.Key {
	case ggui.KeyArrowUp:
		run(func(u ggui.UI) bool { return o.Move(u, -1) })
	case ggui.KeyArrowDown:
		run(func(u ggui.UI) bool { return o.Move(u, 1) })
	case ggui.KeyEnter, ggui.KeyNumpadEnter, ggui.KeyTab:
		run(func(u ggui.UI) bool { return o.Accept(u, u.Peek(o.At)) })
	}
	return taken
}

// The measures of the completions of a message being edited.
const (
	editOffers     = 200.0 // tall, at the most
	editOffersWide = 430.0 // wide, at the least
	editOffersMost = 800.0
)

// over puts the completions over the field they are of, by the word they
// complete, as Discord has them while a message is edited.
func (o *Offers) over(field ggui.Widget) ggui.Widget {
	open := ggui.State(false)
	pop := widget.Popup(field, offersView(o)).BindOpen(open).Side(widget.PopupTop).Align(widget.PopupStart).
		Gap(8).Animated(false).Modal(false).FocusOnOpen(false).Key("edit offers")
	offered := ggui.Map(o.List, func(list []Suggestion) bool { return len(list) > 0 })
	return ggui.Component(func(b ggui.Build) ggui.Widget {
		b.Watch(offered, func(_ ggui.UI, on bool) ggui.Cleanup {
			if !on {
				o.m.port.Post(ggui.SetTo(open, false))
				return nil
			}
			// The field has drawn its caret by then.
			wait := time.AfterFunc(20*time.Millisecond, func() {
				o.m.port.Post(func(u ggui.UI) {
					if !u.Peek(offered) {
						return
					}
					if r, ok := o.input.CaretRect(); ok {
						pop.ShowAt(r.Origin)
					}
				})
			})
			return func() { wait.Stop() }
		})
		return pop
	})
}

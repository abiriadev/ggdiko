package app

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// maxSuggestions is how many completions the composer offers at once.
const maxSuggestions = 8

// Suggestion is a completion of the word being typed in the composer: an
// account after @, a channel after #.
type Suggestion struct {
	// Text is what the word becomes: "@name" or "#name". It is what the
	// draft shows; Token is what Discord is sent in its place.
	Text  string
	Token string
	// Detail tells apart two suggestions that read the same.
	Detail  string
	IconURL string
	Channel bool
}

// lastWord is the word the draft ends with, and where it begins. A draft
// that ends with a space is not in a word.
func lastWord(draft string) (word string, at int) {
	at = strings.LastIndexFunc(draft, unicode.IsSpace) + 1
	if at > 0 {
		// LastIndexFunc gave the start of the space's rune.
		_, size := utf8.DecodeRuneInString(draft[at-1:])
		at += size - 1
	}
	return draft[at:], at
}

// suggest finds the completions of a draft's last word among the
// accounts and channels the client knows of.
func suggest(draft string, people []backend.User, channels []backend.Channel) []Suggestion {
	word, _ := lastWord(draft)
	if len(word) < 1 || (word[0] != '@' && word[0] != '#') {
		return nil
	}
	query := strings.ToLower(word[1:])
	var first, rest []Suggestion // a name that begins with the query, then one that holds it
	add := func(s Suggestion, names ...string) {
		rank := 2
		for _, name := range names {
			name = strings.ToLower(name)
			switch {
			case strings.HasPrefix(name, query):
				rank = 0
			case strings.Contains(name, query) && rank > 1:
				rank = 1
			}
		}
		switch rank {
		case 0:
			first = append(first, s)
		case 1:
			rest = append(rest, s)
		}
	}
	if word[0] == '@' {
		seen := map[backend.ID]bool{}
		for _, u := range people {
			if seen[u.ID] || !u.ID.Valid() {
				continue
			}
			seen[u.ID] = true
			add(Suggestion{Text: "@" + u.Name, Token: "<@" + u.ID.String() + ">", Detail: u.Username, IconURL: u.AvatarURL}, u.Name, u.Username)
		}
	} else {
		for _, c := range channels {
			if c.Kind == backend.KindCategory || c.Kind == backend.KindDM || c.Kind == backend.KindGroupDM {
				continue
			}
			add(Suggestion{Text: "#" + c.Name, Token: "<#" + c.ID.String() + ">", Channel: true}, c.Name)
		}
	}
	out := append(first, rest...)
	return out[:min(len(out), maxSuggestions)]
}

// people are the accounts a mention may complete to: the members listed,
// then the authors of the shown messages, the latest first.
func people(members backend.MemberList, msgs []backend.Message) []backend.User {
	var out []backend.User
	for _, row := range members.Rows {
		if row.Section == "" {
			out = append(out, row.Member.User)
		}
	}
	for i := len(msgs) - 1; i >= 0; i-- {
		out = append(out, msgs[i].Author)
	}
	return out
}

// expandMentions puts Discord's tokens in place of the completions that
// were accepted into a draft, the longest first, so that "@ann" does not
// take the start of "@anna".
func expandMentions(content string, accepted map[string]string) string {
	if len(accepted) == 0 {
		return content
	}
	texts := make([]string, 0, len(accepted))
	for text := range accepted {
		texts = append(texts, text)
	}
	slices.SortFunc(texts, func(a, b string) int {
		if len(a) != len(b) {
			return len(b) - len(a)
		}
		return strings.Compare(a, b)
	})
	var b strings.Builder
	for i := 0; i < len(content); {
		matched := false
		for _, text := range texts {
			if !strings.HasPrefix(content[i:], text) {
				continue
			}
			// Only a whole word: "@ann" is not the start of "@annex".
			if rest := content[i+len(text):]; rest != "" {
				if r, _ := utf8.DecodeRuneInString(rest); unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' {
					continue
				}
			}
			b.WriteString(accepted[text])
			i += len(text)
			matched = true
			break
		}
		if !matched {
			_, size := utf8.DecodeRuneInString(content[i:])
			b.WriteString(content[i : i+size])
			i += size
		}
	}
	return b.String()
}

// AcceptSuggestion completes the draft's last word with the suggestion at
// index i. It reports whether there was one.
func (m *Model) AcceptSuggestion(u ggui.UI, i int) bool {
	list := u.Peek(m.Suggestions)
	if i < 0 || i >= len(list) {
		return false
	}
	s := list[i]
	draft := u.Peek(m.Draft)
	_, at := lastWord(draft)
	m.accepted[s.Text] = s.Token
	u.Set(m.Draft, draft[:at]+s.Text+" ")
	u.Set(m.SuggestAt, 0)
	return true
}

// MoveSuggestion moves the chosen suggestion by d, around the ends. It
// reports whether any is offered.
func (m *Model) MoveSuggestion(u ggui.UI, d int) bool {
	n := len(u.Peek(m.Suggestions))
	if n == 0 {
		return false
	}
	u.Set(m.SuggestAt, ((u.Peek(m.SuggestAt)+d)%n+n)%n)
	return true
}

// DismissSuggestions hides the suggestions until the draft changes. It
// reports whether any was offered.
func (m *Model) DismissSuggestions(u ggui.UI) bool {
	if len(u.Peek(m.Suggestions)) == 0 {
		return false
	}
	u.Set(m.suggestOff, u.Peek(m.Draft))
	return true
}

// suggestionsView is the list of completions above the composer.
func suggestionsView(m *Model) ggui.Widget {
	return ggui.View(m.Suggestions, func(list []Suggestion) ggui.Widget {
		if len(list) == 0 {
			return ggui.Empty()
		}
		rows := make([]ggui.Widget, len(list))
		for i, s := range list {
			var icon ggui.Widget = picture(s.IconURL, strings.TrimPrefix(s.Text, "@"), 20, 10)
			if s.Channel {
				icon = lucide.Hash.Icon().Size(16).Color(theme.MutedFg)
			}
			chosen := ggui.Map(m.SuggestAt, func(at int) bool { return at == i })
			row := widget.Row(
				icon,
				widget.Text(s.Text[1:]).NoWrap(),
				widget.Expanded(widget.Text(s.Detail).Size(12).Color(theme.MutedFg).NoWrap().Ellipsis()),
			).Gap(8).Align(widget.AlignCenter)
			rows[i] = ui.ButtonWith(widget.Box(row).Pad(2, 4), func(u ggui.UI) { m.AcceptSuggestion(u, i) }).
				Ghost().Pad(2).Name("Complete " + s.Text).BindSelected(chosen)
		}
		return widget.Box(widget.Column(rows...).Stretch()).Pad(4).Radius(8).
			Fill(theme.Popover).Border(1, theme.Border)
	})
}

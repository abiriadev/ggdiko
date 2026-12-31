package app

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/emoji"
)

// maxSuggestions is how many completions the composer offers at once.
const maxSuggestions = 8

// Suggestion is a completion of the word being typed in the composer: an
// account after @, a channel after #, an emoji after a colon.
type Suggestion struct {
	// Text is what the word becomes: "@name" or "#name". It is what the
	// draft shows; Token is what Discord is sent in its place.
	Text  string
	Token string
	// Detail tells apart two suggestions that read the same.
	Detail  string
	IconURL string
	Channel bool
	// Emoji is the emoji the suggestion is, if it is one.
	Emoji backend.Emoji
	// Command is the command the suggestion is, if it is one.
	Command *backend.Command
}

// minEmojiQuery is how much of an emoji's name is typed before the
// composer offers any: ":)" and "10:30" are not the start of one.
const minEmojiQuery = 2

// completes reports whether a draft's last word asks for completions.
func completes(word string) bool {
	if word == "" {
		return false
	}
	switch word[0] {
	case '@', '#':
		return true
	case ':':
		return len(word) > minEmojiQuery && !strings.ContainsFunc(word[1:], func(r rune) bool {
			return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_'
		})
	}
	return false
}

// emojiSuggestion is the completion that puts an emoji in the draft: a
// Unicode emoji as itself, a custom one by its name between colons, for
// which Discord is sent its token.
func emojiSuggestion(e backend.Emoji) Suggestion {
	if !e.ID.Valid() {
		return Suggestion{Text: e.Name, Token: e.Name, Emoji: e}
	}
	token := "<:" + e.Name + ":" + e.ID.String() + ">"
	if e.Animated {
		token = "<a:" + e.Name + ":" + e.ID.String() + ">"
	}
	return Suggestion{Text: ":" + e.Name + ":", Token: token, Emoji: e}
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
func suggest(draft string, people []backend.User, channels []backend.Channel, custom []backend.Emoji) []Suggestion {
	word, _ := lastWord(draft)
	if !completes(word) {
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
	switch word[0] {
	case ':':
		// The server's own emoji first, then Unicode's.
		for _, e := range custom {
			s := emojiSuggestion(e)
			s.Detail = "server emoji"
			add(s, e.Name)
		}
		out := append(first, rest...)
		for _, e := range emoji.Search(query, maxSuggestions) {
			s := emojiSuggestion(backend.Emoji{Name: e.Glyph})
			s.Detail = e.Name
			out = append(out, s)
		}
		return out[:min(len(out), maxSuggestions)]
	case '@':
		seen := map[backend.ID]bool{}
		for _, u := range people {
			if seen[u.ID] || !u.ID.Valid() {
				continue
			}
			seen[u.ID] = true
			add(Suggestion{Text: "@" + u.Name, Token: "<@" + u.ID.String() + ">", Detail: u.Username, IconURL: u.AvatarURL}, u.Name, u.Username)
		}
	default:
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
	if s.Command != nil {
		u.Set(m.SuggestAt, 0)
		if len(s.Command.Fields) > 0 {
			m.StartCommand(u, *s.Command)
			return true
		}
		// Enter once more runs it.
		m.command = *s.Command
		u.Set(m.Draft, s.Text)
		u.Set(m.suggestOff, s.Text)
		return true
	}
	draft := u.Peek(m.Draft)
	_, at := lastWord(draft)
	if s.Token != s.Text {
		m.accepted[s.Text] = s.Token
	}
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

// detailOf is the note beside a suggestion. An emoji's name is its label
// already.
func detailOf(s Suggestion) string {
	if s.Emoji.Name != "" && !s.Emoji.ID.Valid() {
		return ""
	}
	return s.Detail
}

// InsertEmoji puts an emoji at the end of the draft, as the picker does.
func (m *Model) InsertEmoji(u ggui.UI, e backend.Emoji) { m.insertEmoji(u, m.Draft, e) }

func (m *Model) insertEmoji(u ggui.UI, to *ggui.StateValue[string], e backend.Emoji) {
	s := emojiSuggestion(e)
	if s.Token != s.Text {
		m.accepted[s.Text] = s.Token
	}
	draft := u.Peek(to)
	if draft != "" && !strings.HasSuffix(draft, " ") && !strings.HasSuffix(draft, "\n") {
		draft += " "
	}
	u.Set(to, draft+s.Text+" ")
}

// shownAtoms are the atoms of the draft, where the client's shape has
// them shown as what they will be.
func (m *Model) shownAtoms(text string) []widget.TextAtom {
	if m.shape.PlainDraft {
		return nil
	}
	return m.draftAtoms(text)
}

// draftAtoms makes one thing in the composer of what will be sent as more
// than its letters: a mention is a chip, as a message shows it, and a
// server's emoji its picture. Those are the completions chosen from a
// list, for which the draft keeps the words that were put in, and
// Discord's own tokens, as the text of a message being edited has them.
func (m *Model) draftAtoms(text string) []widget.TextAtom {
	if text == "" || len(m.accepted) == 0 && !strings.Contains(text, "<") {
		return nil
	}
	size := m.shape.FontSize * lineSpace
	picture := func(word string, id backend.ID, animated bool) ggui.Widget {
		return widget.AsyncImage(emojiURL(id, animated)).Loader(loadImage).
			Size(size, size).Fit(ggui.FitContain).Alt(word).
			Placeholder(widget.EmptyBox().Size(size, size)).
			Fallback(widget.Text(word).Color(theme.MutedFg).NoWrap())
	}
	var out []widget.TextAtom
	for i := 0; i < len(text); {
		step := 1
		if text[i] == '<' {
			if token := discordToken.FindString(text[i:]); token != "" {
				atom := widget.TextAtom{Start: i, End: i + len(token), Color: mentionColor, Background: mentionFill}
				if id, animated, ok := emojiToken(token); ok {
					atom.Width, atom.Widget = size, picture(token, id, animated)
				} else {
					atom.Text = m.tokenName(token)
				}
				if atom.Text != "" || atom.Widget != nil {
					out = append(out, atom)
					i += len(token)
					continue
				}
			}
		}
		if c := text[i]; c == '@' || c == ':' || c == '#' {
			for token := range m.accepted {
				if len(token) > step && strings.HasPrefix(text[i:], token) {
					step = len(token)
				}
			}
		}
		if step > 1 {
			word := text[i : i+step]
			atom := widget.TextAtom{Start: i, End: i + step, Text: word, Color: mentionColor, Background: mentionFill}
			if id, animated, ok := emojiToken(m.accepted[word]); ok {
				atom.Width, atom.Widget = size, picture(word, id, animated)
			}
			out = append(out, atom)
		}
		i += step
	}
	return out
}

// discordToken is a token of Discord's at the start of a text: a mention
// of an account, a role or a channel, or a server's emoji.
var discordToken = regexp.MustCompile(`^<(?:@[!&]?\d+|#\d+|a?:\w+:\d+)>`)

// tokenName is what a mention's token reads as, or "" for one whose name
// is not known: the message being edited names the accounts and roles it
// mentions.
func (m *Model) tokenName(token string) string {
	body := token[1 : len(token)-1]
	kind, sigil := backend.MentionUser, "@"
	switch {
	case strings.HasPrefix(body, "#"):
		id, _ := strconv.ParseUint(body[1:], 10, 64)
		if name := m.channelName(backend.ID(id)); name != "unknown" {
			return "#" + name
		}
		return ""
	case strings.HasPrefix(body, "@&"):
		kind, body = backend.MentionRole, body[2:]
	default:
		body = strings.TrimPrefix(body[1:], "!")
	}
	n, _ := strconv.ParseUint(body, 10, 64)
	id := backend.ID(n)
	if name, ok := m.edited.MentionName(kind, id); ok {
		return sigil + name
	}
	if kind == backend.MentionRole {
		if m.session != nil {
			for _, role := range m.session.Roles(m.editedGuild) {
				if role.ID == id {
					return sigil + role.Name
				}
			}
		}
		return ""
	}
	for _, who := range m.editedPeople {
		if who.ID == id {
			return sigil + who.Name
		}
	}
	return ""
}

// emojiToken reads Discord's token of a server's emoji, "<:name:id>" or
// "<a:name:id>" for one that moves.
func emojiToken(token string) (id backend.ID, animated, ok bool) {
	rest, found := strings.CutPrefix(token, "<")
	rest, closed := strings.CutSuffix(rest, ">")
	if !found || !closed {
		return 0, false, false
	}
	rest, animated = strings.CutPrefix(rest, "a")
	parts := strings.Split(rest, ":")
	if len(parts) != 3 || parts[0] != "" {
		return 0, false, false
	}
	n, err := strconv.ParseUint(parts[2], 10, 64)
	if err != nil {
		return 0, false, false
	}
	return backend.ID(n), animated, true
}

// suggestionsView is the list of completions above the composer.
func suggestionsView(m *Model) ggui.Widget {
	return ggui.View(m.Suggestions, func(list []Suggestion) ggui.Widget {
		if len(list) == 0 {
			return ggui.Empty()
		}
		// What is offered is headed by what it matches, as in Discord.
		word := ggui.Map(m.Draft, func(draft string) string {
			word, _ := lastWord(draft)
			return word
		})
		kind := "Members"
		switch first := list[0]; {
		case first.Command != nil:
			kind = "Commands"
		case first.Channel:
			kind = "Channels"
		case first.Emoji.Name != "":
			kind = "Emoji"
		}
		rows := make([]ggui.Widget, 0, len(list)+1)
		rows = append(rows, widget.Padding(widget.TextOf(ggui.Map(word, func(w string) string {
			return kind + " matching " + w
		})).Size(12).Weight(ggui.WeightSemibold).Color(theme.MutedFg).NoWrap().Ellipsis(), 4, 8, 6, 8))
		for i, s := range list {
			var icon ggui.Widget = picture(s.IconURL, strings.TrimPrefix(s.Text, "@"), 24, 12)
			label := s.Text[1:]
			switch {
			case s.Command != nil:
				icon, label = picture(s.IconURL, cmp(s.Command.App, s.Text[1:]), 32, 8), s.Text
			case s.Channel:
				icon = lucide.Hash.Icon().Size(20).Color(theme.MutedFg)
			case s.Emoji.Name != "":
				icon = emojiGlyph(s.Emoji, 20)
				label = ":" + strings.ReplaceAll(cmp(s.Detail, s.Emoji.Name), " ", "_") + ":"
				if s.Emoji.ID.Valid() {
					label = s.Text
				}
			}
			chosen := ggui.Equal(m.SuggestAt, i)
			var row ggui.Widget
			if c := s.Command; c != nil {
				// A command has what it does under it, and whose it is
				// at the end.
				row = widget.Row(
					icon,
					widget.Expanded(widget.Column(
						widget.Text(label).Size(15).Weight(ggui.WeightMedium).Color(strongColor).NoWrap().Ellipsis(),
						widget.Text(c.Description).Size(12).Color(theme.MutedFg).NoWrap().Ellipsis(),
					).Gap(1).Stretch()),
					widget.Text(c.App).Size(12).Color(theme.MutedFg).NoWrap(),
				).Gap(10).Align(widget.AlignCenter)
			} else {
				row = widget.Row(
					icon,
					widget.Expanded(widget.Text(label).Size(15).Color(strongColor).NoWrap().Ellipsis()),
					widget.Text(detailOf(s)).Size(12).Color(theme.MutedFg).NoWrap(),
				).Gap(10).Align(widget.AlignCenter)
			}
			rows = append(rows, ui.ButtonWith(widget.Box(row).Pad(4, 6), func(u ggui.UI) { m.AcceptSuggestion(u, i) }).
				Ghost().Pad(2).Radius(4).Name("Complete "+s.Text).BindSelected(chosen))
		}
		return widget.Box(widget.Column(rows...).Stretch()).Pad(8).Radius(8).
			Fill(theme.Popover).Border(1, theme.Border)
	})
}

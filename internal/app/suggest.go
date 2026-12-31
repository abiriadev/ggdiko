package app

import (
	"image/color"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/emoji"
)

// maxSuggestions is how many accounts or channels the composer offers at
// once, and maxEmoji how many emoji.
const (
	maxSuggestions = 10
	maxEmoji       = 50
)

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
	Kind    backend.ChannelKind
	// Many is of those a mention tells at once: everyone, or a role with
	// the color it has.
	Many  bool
	Color uint32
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
		for _, e := range emoji.Search(query, maxEmoji) {
			s := emojiSuggestion(backend.Emoji{Name: e.Glyph})
			s.Detail = e.Codes[0]
			out = append(out, s)
		}
		return out[:min(len(out), maxEmoji)]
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
			over := ""
			for _, o := range channels {
				if c.ParentID.Valid() && o.ID == c.ParentID {
					over = o.Name
				}
			}
			add(Suggestion{Text: "#" + c.Name, Token: "<#" + c.ID.String() + ">", Channel: true, Kind: c.Kind, Detail: over}, c.Name)
		}
	}
	out := append(first, rest...)
	return out[:min(len(out), maxSuggestions)]
}

// suggestMany finds the mentions of many at once that a draft's last word
// may be the start of: everyone, those online, and the roles that can be
// mentioned. all is whether the account may tell everyone.
func suggestMany(draft string, roles []backend.Role, all bool) []Suggestion {
	word, _ := lastWord(draft)
	if !strings.HasPrefix(word, "@") {
		return nil
	}
	query := strings.ToLower(word[1:])
	var out []Suggestion
	if all {
		for _, s := range []Suggestion{
			{Text: "@everyone", Detail: "Notify everyone who has permission to view this channel."},
			{Text: "@here", Detail: "Notify everyone online who has permission to view this channel."},
		} {
			if strings.HasPrefix(s.Text[1:], query) {
				s.Token, s.Many = s.Text, true
				out = append(out, s)
			}
		}
	}
	for _, r := range roles {
		if (all || r.Mentionable) && strings.Contains(strings.ToLower(r.Name), query) {
			out = append(out, Suggestion{Text: "@" + r.Name, Token: "<@&" + r.ID.String() + ">", Many: true, Color: r.Color,
				Detail: "Notify users with this role who have permission to view this channel."})
		}
	}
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
	if s.Emoji.Name != "" {
		if plain, ok := emoji.Untoned(s.Emoji.Name); ok && !s.Emoji.ID.Valid() {
			s.Text = plain.Toned(u.Peek(m.SkinTone))
			s.Token, s.Emoji.Name = s.Text, s.Text
		}
		m.useEmoji(u, s.Emoji)
	}
	draft := u.Peek(m.Draft)
	_, at := lastWord(draft)
	if s.Token != s.Text {
		m.accepted[s.Text] = s.Token
	}
	u.Set(m.Draft, draft[:at]+s.Text+" ")
	u.Set(m.SuggestAt, 0)
	u.Set(m.suggestScroll, 0)
	return true
}

// MoveSuggestion moves the chosen suggestion by d, around the ends. It
// reports whether any is offered.
func (m *Model) MoveSuggestion(u ggui.UI, d int) bool {
	list := u.Peek(m.Suggestions)
	n := len(list)
	if n == 0 {
		return false
	}
	at := ((u.Peek(m.SuggestAt)+d)%n + n) % n
	u.Set(m.SuggestAt, at)
	// The row is kept in sight, and the heading with the first.
	top, tall, room := suggestTop(list, at)
	from := top
	if at == 0 {
		from = 0
	}
	u.Set(m.suggestScroll, min(max(u.Peek(m.suggestScroll), top+tall-room), from))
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

// The heights of the list of completions, as Discord's are measured.
const (
	suggestHead    = 43.0
	suggestLine    = 17.0 // between accounts and what tells many
	suggestHeight  = 490.0
	commandsHeight = 420.0
	commandHead    = 32.0
	commandGap     = 16.0 // between the commands of one app and another's
)

// rowTall is how tall the row of a completion is.
func (s Suggestion) rowTall() float64 {
	switch {
	case s.Command != nil:
		return 56
	case s.Emoji.Name != "":
		return 31
	case s.Channel, s.Many:
		return 36
	}
	return 40
}

// parted reports whether the completion at i begins a part of the list:
// what tells many, after the accounts, or the commands of another app.
func parted(list []Suggestion, i int) bool {
	if list[i].Command != nil {
		return i == 0 || list[i].Command.App != list[i-1].Command.App
	}
	return i > 0 && list[i].Many && !list[i-1].Many
}

// suggestTop is where in the list the row at i begins, how tall it is,
// and how much of the list shows at once.
func suggestTop(list []Suggestion, i int) (top, tall, room float64) {
	commands := list[0].Command != nil
	top, room = suggestHead, suggestHeight-8
	if commands {
		top, room = 8, commandsHeight
	}
	for j := 0; j <= i; j++ {
		if parted(list, j) {
			switch {
			case !commands:
				top += suggestLine
			case j == 0:
				top += commandHead
			default:
				top += commandGap + commandHead
			}
		}
		if j < i {
			top += list[j].rowTall()
		}
	}
	return top, list[i].rowTall(), room
}

// suggestionsView is the list of completions above the composer.
func suggestionsView(m *Model) ggui.Widget {
	return ggui.View(m.Suggestions, func(list []Suggestion) ggui.Widget {
		if len(list) == 0 {
			return ggui.Empty()
		}
		if list[0].Command != nil {
			return commandsView(m, list)
		}
		// What is offered is headed by what it matches, as in Discord.
		kind := "Members"
		switch first := list[0]; {
		case first.Channel:
			kind = "Text Channels"
		case first.Emoji.Name != "":
			kind = "Emoji"
		case first.Many:
			kind = "Roles"
		}
		head := ggui.Map(m.Draft, func(draft string) string {
			word, _ := lastWord(draft)
			if len(word) < 2 {
				return kind
			}
			return kind + " matching " + word
		})
		rows := []ggui.Widget{widget.Box(widget.Align(widget.TextOf(head).Style(line18).Color(subtleColor).NoWrap().Ellipsis()).Left()).Height(suggestHead).Pad(0, 8)}
		for i, s := range list {
			if parted(list, i) {
				rows = append(rows, widget.Padding(ui.Divider(), 8, 8))
			}
			label, gap := s.Text[1:], 8.0
			ink := color.Color(strongColor)
			var icon ggui.Widget
			switch {
			case s.Channel:
				icon = widget.Box(widget.Center(inked(s.Kind, 16, subtleColor))).Size(20, 20)
				gap = 4
			case s.Many:
				label = s.Text
				if s.Color != 0 {
					ink = rgb(s.Color)
				}
			case s.Emoji.Name != "":
				icon = emojiGlyph(s.Emoji, 20)
				label = ":" + cmp(s.Detail, s.Emoji.Name) + ":"
				if s.Emoji.ID.Valid() {
					label = s.Text
				}
			default:
				icon = picture(s.IconURL, label, 24, 12)
			}
			name := widget.Text(label).Size(16).LineHeight(1.25).Color(ink).NoWrap()
			var row ggui.Widget = widget.Expanded(name.Ellipsis())
			if s.Detail != "" && s.Emoji.Name == "" {
				row = widget.Expanded(widget.Row(name, widget.Expanded(
					widget.Text(s.Detail).Size(12).LineHeight(16.0/12).Color(subtleColor).NoWrap().Ellipsis().Align(1))).Gap(16).Align(widget.AlignCenter))
			}
			parts := []ggui.Widget{row}
			if icon != nil {
				parts = []ggui.Widget{icon, row}
			}
			rows = append(rows, suggestRow(m, s, i, widget.Row(parts...).Gap(gap).Align(widget.AlignCenter)))
		}
		// As high as what is in it, up to a point.
		top, tall, _ := suggestTop(list, len(list)-1)
		return widget.Padding(suggestPane(widget.Box(widget.Scroll(widget.Padding(widget.Column(rows...).Stretch(), 0, 8, 8, 8)).BindOffset(m.suggestScroll)).
			Height(min(top+tall+8, suggestHeight))), 0, 8)
	})
}

// suggestPane is what the completions stand on.
func suggestPane(list ggui.Widget) ggui.Widget {
	return widget.Box(list).Radius(5).Clip().Fill(theme.Card).Border(1, theme.Border)
}

// suggestRow is the row of the completion at i, which the pointer chooses
// as it comes over it, and a tap takes.
func suggestRow(m *Model, s Suggestion, i int, row ggui.Widget) ggui.Widget {
	button := ui.ButtonWith(widget.Box(row).Height(s.rowTall()).Pad(0, 8), func(u ggui.UI) { m.AcceptSuggestion(u, i) }).
		Variant(bareRow).Pad(0).Radius(3).Name("Complete " + s.Text).BindSelected(ggui.Equal(m.SuggestAt, i))
	fill := ggui.Map(m.SuggestAt, func(at int) color.Color {
		if at == i {
			return rowTint
		}
		return color.Transparent
	})
	return widget.Within(widget.Box(button).Radius(3).BindFill(fill)).OnHover(func(over bool) {
		if over {
			ggui.RunAction(ggui.SetTo(m.SuggestAt, i))
		}
	})
}

// commandsView is the list of commands above the composer: under the app
// each is of, with the apps in a rail beside them that a tap goes to.
func commandsView(m *Model, list []Suggestion) ggui.Widget {
	var rail, rows []ggui.Widget
	for i, s := range list {
		c := s.Command
		app := cmp(c.App, "Built-In")
		if parted(list, i) {
			if i > 0 {
				rows = append(rows, widget.EmptyBox().Height(commandGap))
			}
			rows = append(rows, widget.Box(widget.Row(
				picture(c.AppIconURL, app, 16, 8),
				widget.Text(app).Size(14).LineHeight(18.0/14).Weight(ggui.WeightSemibold).NoWrap().Ellipsis(),
			).Gap(4).Align(widget.AlignCenter)).Height(commandHead).Pad(0, 8))
			top, _, _ := suggestTop(list, i)
			rail = append(rail, ui.Tooltip(ui.ButtonWith(picture(c.AppIconURL, app, 32, 8), func(u ggui.UI) {
				u.Set(m.SuggestAt, i)
				u.Set(m.suggestScroll, top-commandHead)
			}).Variant(bareRow).Pad(0).Radius(8).Name("Commands of "+app), app))
		}
		rows = append(rows, suggestRow(m, s, i, widget.Row(
			widget.Expanded(widget.Column(
				widget.Text(s.Text).Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).Color(strongColor).NoWrap().Ellipsis(),
				widget.Text(c.Description).Size(12).LineHeight(16.0/12).Color(subtleColor).NoWrap().Ellipsis(),
			).Gap(4).Stretch()),
			widget.Text(app).Size(12).LineHeight(16.0/12).Color(subtleColor).NoWrap(),
		).Gap(16).Align(widget.AlignCenter)))
	}
	last := len(list) - 1
	top, tall, _ := suggestTop(list, last)
	height := min(top+tall+8, commandsHeight)
	return suggestPane(widget.Box(widget.Row(
		widget.Box(widget.Scroll(widget.Padding(widget.Column(rail...).Gap(8), 16, 8, 8, 8))).Width(48).Fill(theme.Sidebar),
		widget.Expanded(widget.Scroll(widget.Padding(widget.Column(rows...).Stretch(), 8)).BindOffset(m.suggestScroll)),
	).Stretch()).Height(height))
}

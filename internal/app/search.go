package app

import (
	"context"
	"errors"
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

const searchWidth = 340

// Search is what the search pane shows.
type Search struct {
	// Query is what was asked, with the offset of the last page asked for.
	Query   backend.SearchQuery
	Asked   bool // whether anything was
	Loading bool
	Err     string
	Total   int
	Msgs    []backend.Message // the latest first
}

// More reports whether there are results past the ones held.
func (s Search) More() bool { return s.Asked && s.Err == "" && len(s.Msgs) < s.Total }

// SubmitSearch looks for what is typed in the search field: in the shown
// server, or in the shown direct message.
func (m *Model) SubmitSearch(u ggui.UI) {
	guild, channel := u.Peek(m.Guild), u.Peek(m.Channel)
	q, err := parseSearch(u.Peek(m.SearchDraft), m.self, people(u.Peek(m.Members), u.Peek(m.Messages)), u.Peek(m.Channels))
	if err != nil {
		u.Set(m.Search, Search{Asked: true, Err: err.Error()})
		return
	}
	if q == (backend.SearchQuery{}) {
		u.Set(m.Search, Search{})
		return
	}
	q.Guild = guild
	if guild == backend.Home {
		if !channel.Valid() {
			return
		}
		q.Channel = channel
	}
	m.search(u, Search{Query: q})
}

// SearchMore asks for the next page of results.
func (m *Model) SearchMore(u ggui.UI) {
	cur := u.Peek(m.Search)
	if cur.Loading || !cur.More() {
		return
	}
	cur.Query.Offset += backend.SearchPageSize
	m.search(u, cur)
}

// search asks for the page of next.Query and adds it to next.
func (m *Model) search(_ ggui.UI, next Search) {
	if m.session == nil {
		return
	}
	next.Asked, next.Loading, next.Err = true, true, ""
	s := m.session
	m.searches++
	n := m.searches
	// On the client's port, so that the work outlives the pane.
	m.port.Post(func(u ggui.UI) {
		u.Set(m.Search, next)
		u.Async(next.Query, func(ctx context.Context, q backend.SearchQuery) (backend.SearchPage, error) {
			ctx, cancel := context.WithTimeout(ctx, time.Minute)
			defer cancel()
			return s.Search(ctx, q)
		}, func(u ggui.UI, page backend.SearchPage, err error) {
			if m.session != s || m.searches != n {
				return // another search has begun
			}
			next.Loading = false
			if err != nil {
				next.Err = "Could not search: " + err.Error()
			} else {
				next.Msgs, next.Total = append(slices.Clone(next.Msgs), page.Messages...), page.Total
				if len(page.Messages) == 0 {
					// Discord's total is a guess: this is the end.
					next.Total = len(next.Msgs)
				}
			}
			u.Set(m.Search, next)
		})
	})
}

// resetSearch forgets the results, which belong to one server.
func (m *Model) resetSearch(u ggui.UI) {
	m.searches++
	u.Set(m.SearchDraft, "")
	u.Set(m.Search, Search{})
}

// OpenMessage shows the channel a message is in, if it is another one of
// the shown server, and goes to the message.
func (m *Model) OpenMessage(u ggui.UI, msg backend.Message) {
	if u.Peek(m.Channel) != msg.ChannelID {
		m.SelectChannel(u, msg.ChannelID)
		if u.Peek(m.Channel) != msg.ChannelID && m.session != nil && m.session.ShowThread(msg.ChannelID) {
			m.OpenThread(u, msg.ChannelID)
		}
		if u.Peek(m.Channel) != msg.ChannelID {
			u.Set(m.SendErr, "That message is in a channel that cannot be opened here.")
			return
		}
	}
	m.JumpTo(u, msg.ID)
}

// searchHas are the values Discord takes after "has:".
var searchHas = []string{"link", "embed", "file", "image", "video", "sound", "sticker", "poll"}

// parseSearch reads a search as it is typed: words to look for, and
// filters among them, "from:ann in:general has:image mentions:me". A name
// with spaces is put in quotes.
func parseSearch(text string, me backend.ID, known []backend.User, channels []backend.Channel) (backend.SearchQuery, error) {
	var q backend.SearchQuery
	person := func(name string) (backend.ID, error) {
		name = strings.TrimPrefix(name, "@")
		if name == "me" {
			return me, nil
		}
		for _, u := range known {
			if strings.EqualFold(u.Username, name) || strings.EqualFold(u.Name, name) {
				return u.ID, nil
			}
		}
		if id, err := strconv.ParseUint(name, 10, 64); err == nil {
			return backend.ID(id), nil
		}
		return 0, errors.New("Nobody called \"" + name + "\" is known here.")
	}
	var words []string
	for _, w := range searchWords(text) {
		key, value, ok := strings.Cut(w, ":")
		if !ok || value == "" {
			words = append(words, w)
			continue
		}
		var err error
		switch strings.ToLower(key) {
		case "from":
			q.Author, err = person(value)
		case "mentions":
			q.Mentions, err = person(value)
		case "in":
			name := strings.TrimPrefix(value, "#")
			i := slices.IndexFunc(channels, func(c backend.Channel) bool { return c.Kind.Readable() && strings.EqualFold(c.Name, name) })
			if i < 0 {
				return q, errors.New("There is no channel called \"" + name + "\" here.")
			}
			q.Channel = channels[i].ID
		case "has":
			q.Has = strings.ToLower(value)
			if !slices.Contains(searchHas, q.Has) {
				return q, errors.New("\"has:\" takes one of " + strings.Join(searchHas, ", ") + ".")
			}
		default:
			// A colon in a word, as in an address.
			words = append(words, w)
		}
		if err != nil {
			return q, err
		}
	}
	q.Content = strings.Join(words, " ")
	return q, nil
}

// searchWords splits a search at its spaces, except those in quotes. The
// quotes after a filter's colon are dropped.
func searchWords(text string) []string {
	var out []string
	var word strings.Builder
	quoted, filter := false, false
	flush := func() {
		if word.Len() > 0 {
			out = append(out, word.String())
		}
		word.Reset()
	}
	for _, r := range text {
		switch {
		case r == '"':
			if !quoted {
				filter = strings.HasSuffix(word.String(), ":")
			}
			quoted = !quoted
			if !filter {
				word.WriteRune(r)
			}
		case !quoted && (r == ' ' || r == '\t' || r == '\n'):
			flush()
		default:
			word.WriteRune(r)
		}
	}
	flush()
	return out
}

func searchButton(m *Model) ggui.Widget {
	return ui.Tooltip(
		ui.ButtonWith(lucide.Search.Icon().Size(20).Color(theme.MutedFg), func(u ggui.UI) { u.Toggle(m.ShowSearch) }).
			Ghost().Size(ui.ButtonIconSmall).Name("Search").BindSelected(m.ShowSearch),
		"Search",
	)
}

// searchPane is the field to search with, and what it found.
func searchPane(m *Model) ggui.Widget {
	field := ui.TextField(m.SearchDraft).Name("Search messages").Key("search").
		Placeholder("Search, or from: in: has: mentions:").
		OnSubmit(func(string) { ggui.RunAction(m.SubmitSearch) })
	results := ggui.View(m.Search, func(s Search) ggui.Widget {
		note := func(text string) ggui.Widget { return widget.Padding(ui.Caption(text), 4, 16) }
		switch {
		case !s.Asked:
			return note("Type what to look for and press Enter.")
		case s.Err != "" && len(s.Msgs) == 0:
			return widget.Padding(widget.Text(s.Err).Size(13).Color(theme.Destructive), 4, 16)
		case s.Loading && len(s.Msgs) == 0:
			return widget.Padding(widget.Row(ui.Spinner().Size(14).Name("Searching"), ui.Caption("Searching...")).Gap(8), 4, 16)
		case len(s.Msgs) == 0:
			return note("Nothing was found.")
		}
		count := strconv.Itoa(s.Total) + " results"
		if s.Total == 1 {
			count = "1 result"
		}
		rows := []ggui.Widget{ui.Caption(count)}
		var in backend.ID
		for _, msg := range s.Msgs {
			if s.Query.Guild != backend.Home && msg.ChannelID != in {
				in = msg.ChannelID
				rows = append(rows, widget.Padding(ui.Caption("#"+m.channelName(in)).NoWrap().Ellipsis(), 4, 0, 0, 0))
			}
			rows = append(rows, messageCard(m, msg, func(u ggui.UI) { m.OpenMessage(u, msg) }))
		}
		if s.Err != "" {
			rows = append(rows, widget.Text(s.Err).Size(13).Color(theme.Destructive))
		}
		switch {
		case s.Loading:
			rows = append(rows, widget.Center(ui.Spinner().Size(16).Name("Searching")))
		case s.More() || s.Err != "":
			rows = append(rows, ui.Button("Show more", m.SearchMore).Outline())
		}
		return widget.Scroll(widget.Padding(widget.Column(rows...).Gap(8).Stretch(), 0, 16, 16, 16))
	})
	return widget.Row(
		ui.Divider().Vertical(),
		widget.Box(widget.Column(
			widget.Padding(field, 12, 16, 8, 16),
			widget.Expanded(results),
		).Stretch()).Width(searchWidth).Fill(theme.Card),
	).Stretch()
}

// channelName names a channel of the shown server.
func (m *Model) channelName(id backend.ID) string {
	if m.session != nil {
		if name := m.session.ChannelName(id); name != "" {
			return name
		}
	}
	return "unknown"
}

package app

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"image/color"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/icons"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// The sizes of the search, as Discord's are measured.
const (
	searchWidth      = 418 // beside the line at its edge
	searchFieldWidth = 244
	searchHintsWidth = 356
	searchHintRow    = 44
	searchHintLine   = 28
	searchHintsMost  = 573
	searchKept       = 5 // how many searches of a server are offered again
)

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

// Page is which page of the results is held, from one.
func (s Search) Page() int { return s.Query.Offset/backend.SearchPageSize + 1 }

// Pages is how many pages the results make.
func (s Search) Pages() int {
	return max((s.Total+backend.SearchPageSize-1)/backend.SearchPageSize, 1)
}

// SubmitSearch looks for what is typed in the search field: in the shown
// server, or in the shown direct message.
func (m *Model) SubmitSearch(u ggui.UI) {
	guild, channel := u.Peek(m.Guild), u.Peek(m.Channel)
	q, err := parseSearch(u.Peek(m.SearchDraft), m.self, people(u.Peek(m.Members), u.Peek(m.Messages)), u.Peek(m.Channels))
	if err != nil {
		u.Set(m.Search, Search{Asked: true, Err: err.Error()})
		u.Set(m.ShowSearch, true)
		u.Set(m.SearchHints, false)
		return
	}
	if q == (backend.SearchQuery{}) {
		m.CloseSearch(u)
		return
	}
	m.keepSearch(guild, strings.TrimSpace(u.Peek(m.SearchDraft)))
	// The order chosen is kept from one search to the next.
	q.Order = u.Peek(m.Search).Query.Order
	u.Set(m.ShowSearch, true)
	u.Set(m.SearchHints, false)
	q.Guild = guild
	if guild == backend.Home {
		if !channel.Valid() {
			return
		}
		q.Channel = channel
	}
	m.search(u, Search{Query: q})
}

// keepSearch notes what was searched for in a server, for the field to
// offer it again, the latest first.
func (m *Model) keepSearch(guild backend.ID, text string) {
	kept := slices.DeleteFunc(slices.Clone(m.searched[guild]), func(have string) bool { return have == text })
	kept = append([]string{text}, kept...)
	m.searched[guild] = kept[:min(len(kept), searchKept)]
}

// SearchPage asks for a page of the results, counted from one.
func (m *Model) SearchPage(u ggui.UI, page int) {
	cur := u.Peek(m.Search)
	if !cur.Asked || cur.Loading || page < 1 || page > cur.Pages() || page == cur.Page() {
		return
	}
	cur.Query.Offset = (page - 1) * backend.SearchPageSize
	m.search(u, cur)
}

// SearchSort asks for the results again in another order.
func (m *Model) SearchSort(u ggui.UI, order backend.SearchOrder) {
	cur := u.Peek(m.Search)
	if cur.Query.Order == order {
		return
	}
	cur.Query.Order, cur.Query.Offset = order, 0
	if !cur.Asked || cur.Query.Content == "" && cur.Query == (backend.SearchQuery{Guild: cur.Query.Guild, Channel: cur.Query.Channel, Order: order}) {
		u.Set(m.Search, cur)
		return
	}
	m.search(u, cur)
}

// CloseSearch forgets what was searched for and closes its pane.
func (m *Model) CloseSearch(u ggui.UI) {
	m.resetSearch(u)
	u.Set(m.ShowSearch, false)
	u.Set(m.SearchHints, false)
}

// search asks for the page of next.Query, which takes the place of what
// next holds.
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
				next.Msgs, next.Total = page.Messages, max(page.Total, next.Query.Offset+len(page.Messages))
				if len(page.Messages) == 0 {
					// Discord's total is a guess: this is the end.
					next.Total = next.Query.Offset
				}
			}
			u.Set(m.Search, next)
		})
	})
}

// searchLeft is a search that is left open in a server while another is
// shown.
type searchLeft struct {
	draft string
	of    Search
}

// turnSearch puts the search of a server, or of a direct message, in the
// place of that of the one shown before, which is there again when one comes
// back to it.
func (m *Model) turnSearch(u ggui.UI, place backend.ID) {
	if place == m.searchPlace {
		return
	}
	delete(m.searchesLeft, m.searchPlace)
	if u.Peek(m.ShowSearch) {
		m.searchesLeft[m.searchPlace] = searchLeft{u.Peek(m.SearchDraft), u.Peek(m.Search)}
	}
	m.searchPlace = place
	m.CloseSearch(u)
	left, ok := m.searchesLeft[place]
	if !ok {
		return
	}
	u.Set(m.SearchDraft, left.draft)
	u.Set(m.Search, left.of)
	u.Set(m.ShowSearch, true)
	if left.of.Loading {
		m.search(u, left.of) // the answer was not waited for
	}
}

// resetSearch forgets the results, which belong to one server.
func (m *Model) resetSearch(u ggui.UI) {
	m.searches++
	u.Set(m.SearchDraft, "")
	u.Set(m.Search, Search{})
	if u.Peek(m.SearchHints) {
		u.Set(m.SearchHints, false)
	}
	// The field is named after the new place and made again, and is not to
	// take the keyboard with it.
	m.composer.Focus()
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
var searchHas = []string{"image", "video", "link", "file", "embed", "sound", "poll", "sticker", "forward"}

// searchAuthors are those it takes after "authorType:".
var searchAuthors = []string{"user", "bot", "webhook"}

// searchDay is how a day is written in a search.
const searchDay = "2006-01-02"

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
			var id backend.ID
			if id, err = person(value); q.Author.Valid() && err == nil {
				q.More.Authors = q.More.Add(q.More.Authors, id.String())
			} else {
				q.Author = id
			}
		case "mentions":
			var id backend.ID
			if id, err = person(value); q.Mentions.Valid() && err == nil {
				q.More.Mentions = q.More.Add(q.More.Mentions, id.String())
			} else {
				q.Mentions = id
			}
		case "in":
			name := strings.TrimPrefix(value, "#")
			i := slices.IndexFunc(channels, func(c backend.Channel) bool { return c.Kind.Readable() && strings.EqualFold(c.Name, name) })
			if i < 0 {
				return q, errors.New("There is no channel called \"" + name + "\" here.")
			}
			if q.Channel.Valid() {
				q.More.Channels = q.More.Add(q.More.Channels, channels[i].ID.String())
			} else {
				q.Channel = channels[i].ID
			}
		case "has":
			kind := strings.ToLower(value)
			if !slices.Contains(searchHas, kind) {
				return q, errors.New("\"has:\" takes one of " + strings.Join(searchHas, ", "))
			}
			if kind == "forward" {
				kind = "snapshot" // as Discord has it
			}
			if q.Has != "" {
				q.More.Has = q.More.Add(q.More.Has, kind)
			} else {
				q.Has = kind
			}
		case "before", "after", "during", "on":
			day, wrong := time.ParseInLocation(searchDay, value, time.Local)
			if wrong != nil {
				return q, errors.New("\"" + key + ":\" takes a day, as 2026-12-31.")
			}
			// A day ends as the next one begins.
			from, to := backend.IDAt(day), backend.IDAt(day.AddDate(0, 0, 1))
			switch strings.ToLower(key) {
			case "before":
				q.Before = from
			case "after":
				q.After = to
			default:
				q.After, q.Before = from, to
			}
		case "authortype":
			kind := strings.ToLower(value)
			if !slices.Contains(searchAuthors, kind) {
				return q, errors.New("\"authorType:\" takes one of " + strings.Join(searchAuthors, ", "))
			}
			if q.AuthorType != "" {
				q.More.AuthorTypes = q.More.Add(q.More.AuthorTypes, kind)
			} else {
				q.AuthorType = kind
			}
		case "pinned":
			if q.Pinned = strings.ToLower(value); q.Pinned != "true" && q.Pinned != "false" {
				return q, errors.New("\"pinned:\" takes true or false")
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

// searchToken writes a filter as it is typed: the name in quotes if it
// has spaces.
func searchToken(key, value string) string {
	if strings.ContainsAny(value, " \t") {
		value = `"` + value + `"`
	}
	return key + ":" + value
}

// searchHint is one row of what the search field offers.
type searchHint struct {
	icon  string // the mark before it
	face  string // the picture of whom it names, and who that is
	who   string
	room  backend.ChannelKind // the kind of the channel it names, if in
	title string
	key   string // what is typed for it, as "from:"
	// detail is what follows: the value of the filter, or what it takes.
	detail string
	// text is what the field holds once the row is taken, and run whether
	// it is searched for at once.
	text string
	run  bool
	// more opens the dialog of filters instead.
	more bool
	// tall is whether the filter stands on a line of its own under the
	// title.
	tall bool
}

// name is how the row is said.
func (h searchHint) name() string {
	if h.title != "" && !h.run {
		return h.title
	}
	return strings.TrimSpace(h.key + " " + h.detail)
}

// searchHintGroup is some rows under a heading.
type searchHintGroup struct {
	title string
	rows  []searchHint
	// day is what the field holds before the day that is chosen from a
	// calendar, in place of rows.
	day string
	// kept is whether these are earlier searches, which can be forgotten.
	kept bool
	// first is whether Enter takes the first row.
	first bool
}

// tall is how high the group is, with its heading.
func (g searchHintGroup) tall() float64 {
	if g.day != "" {
		return 338
	}
	out := 0.0
	if g.title != "" {
		out = 29
	}
	for i, h := range g.rows {
		if i > 0 && g.title != "" || g.title != "" {
			out += 4
		}
		if h.tall {
			out += searchHintRow
		} else {
			out += searchHintLine
		}
	}
	return out
}

// searchHasNames says what each value after "has:" finds, and
// searchHasIcons are their marks.
var (
	searchHasNames = map[string]string{
		"link": "Link", "embed": "Embed", "file": "File", "image": "Image", "video": "Video",
		"sound": "Sound", "sticker": "Sticker", "poll": "Poll", "forward": "Forward",
	}
	searchHasIcons = map[string]*icons.Glyph{
		"link": lucide.Link, "embed": lucide.AppWindow, "file": lucide.File, "image": lucide.Image, "video": lucide.Video,
		"sound": lucide.Volume2, "forward": lucide.Forward, "bot": lucide.Bot, "webhook": lucide.Webhook,
		"from:": nil, "in:": lucide.Hash, "has:": lucide.Paperclip, "mentions:": lucide.AtSign,
		"more": lucide.SlidersHorizontal, "search": lucide.Search,
	}
)

// searchMark is the mark before a row of what the field offers.
func searchMark(name string) ggui.Widget {
	if icon := searchHasIcons[name]; icon != nil {
		return icon.Icon().Size(20).Color(subtleColor)
	}
	switch name {
	case "from:", "user":
		name = "user"
	}
	return glyph(name, 20).Color(subtleColor)
}

// searchHints is what the field offers for what is typed in it: the
// filters there are for an empty one, and for a word the search for it,
// and those and the channels it may name.
func searchHints(text string, home bool, known []backend.User, channels []backend.Channel) []searchHintGroup {
	cut := strings.LastIndexAny(text, " \t") + 1
	head, last := text[:cut], text[cut:]
	with := func(token string) string { return head + token + " " }
	has := func(s, part string) bool { return strings.Contains(strings.ToLower(s), strings.ToLower(part)) }
	users := func(title, key, part string, limit int, tall bool) searchHintGroup {
		g := searchHintGroup{title: title, first: !tall}
		seen := map[backend.ID]bool{}
		for _, who := range known {
			if len(g.rows) == limit {
				break
			}
			if seen[who.ID] || part != "" && !has(who.Name, part) && !has(who.Username, part) {
				continue
			}
			seen[who.ID] = true
			name := cmp(who.Username, who.Name)
			g.rows = append(g.rows, searchHint{
				icon: key + ":", face: who.AvatarURL, who: who.Name, title: who.Name, key: key + ":", detail: name,
				text: with(searchToken(key, name)), run: true, tall: tall,
			})
		}
		return g
	}
	rooms := func(part string, limit int, first bool) searchHintGroup {
		g := searchHintGroup{title: "In Channel", first: first}
		for _, c := range channels {
			if len(g.rows) == limit {
				break
			}
			if !c.Kind.Readable() || part != "" && !has(c.Name, part) {
				continue
			}
			g.rows = append(g.rows, searchHint{icon: "in:", room: c.Kind, key: "in:", detail: c.Name, text: with(searchToken("in", c.Name)), run: true})
		}
		return g
	}
	values := func(title, key, part string, all []string) searchHintGroup {
		g := searchHintGroup{title: title, first: true}
		for _, v := range all {
			if strings.HasPrefix(v, strings.ToLower(part)) {
				g.rows = append(g.rows, searchHint{icon: v, key: key + ":", detail: v, text: with(key + ":" + v), run: true})
			}
		}
		return g
	}
	key, value, filter := strings.Cut(last, ":")
	var out []searchHintGroup
	switch key = strings.ToLower(key); {
	case filter && key == "from":
		out = append(out, users("From User", "from", strings.Trim(value, `"@`), 10, false))
	case filter && key == "mentions":
		out = append(out, users("Mentions User", "mentions", strings.Trim(value, `"@`), 10, false))
	case filter && key == "in" && !home:
		out = append(out, rooms(strings.Trim(value, `"#`), 10, true))
	case filter && key == "has":
		out = append(out, values("Message Contains", "has", value, searchHas))
	case filter && key == "authortype":
		out = append(out, values("Author Type", "authorType", value, searchAuthors))
	case filter && key == "pinned":
		out = append(out, values("Pinned", "pinned", value, []string{"true", "false"}))
	case filter && value == "" && (key == "before" || key == "after" || key == "during" || key == "on"):
		return []searchHintGroup{{day: head + key + ":"}}
	case last == "":
		g := searchHintGroup{title: "Filters", rows: []searchHint{
			{title: "From a specific user", key: "from:", detail: "user"},
			{title: "Sent in a specific channel", key: "in:", detail: "channel"},
			{title: "Includes a specific type of data", key: "has:", detail: "link, embed or file"},
			{title: "Mentions a specific user", key: "mentions:", detail: "user"},
			{icon: "more", title: "More filters", detail: "dates, author type, and more", more: true, tall: true},
		}}
		for i, h := range g.rows {
			if !h.more {
				g.rows[i].icon, g.rows[i].text, g.rows[i].tall = h.key, text+h.key, true
			}
		}
		if home {
			g.rows = slices.Delete(g.rows, 1, 2)
		}
		return []searchHintGroup{g}
	default:
		out = append(out, searchHintGroup{rows: []searchHint{
			{icon: "search", key: "Search for", detail: strings.TrimSpace(text), text: text, run: true},
			{icon: "more", title: "Add search filters", more: true},
		}}, users("From User", "from", last, 3, true))
		if !home {
			out = append(out, rooms(last, 3, false))
		}
		out = append(out, users("Mentions User", "mentions", last, 3, true))
	}
	return slices.DeleteFunc(out, func(g searchHintGroup) bool { return len(g.rows) == 0 })
}

// FindHere opens the search with the shown channel to look in, as Ctrl+F
// does in a server.
func (m *Model) FindHere(u ggui.UI) {
	cur := u.Peek(m.Current)
	if u.Peek(m.Page) != PageChat || !cur.ID.Valid() {
		return
	}
	if u.Peek(m.SearchDraft) == "" && u.Peek(m.Guild) != backend.Home && cur.Kind != backend.KindThread {
		m.takeHint(u, searchHint{text: searchToken("in", cur.Name) + " "})
		return
	}
	m.searchAt.Focus()
}

// searchField is the field of the header to search with. What can be
// typed in it opens under it.
func searchField(m *Model, width ggui.Source[float64]) ggui.Widget {
	open := func(u ggui.UI) {
		u.Set(m.SearchHints, true)
		u.Set(m.hintAt, -1)
	}
	place := ggui.Derived(func(r ggui.Read) string {
		guild := r.Get(m.Guild)
		for _, g := range r.Get(m.Guilds) {
			if g.ID == guild {
				return "Search " + g.Name
			}
		}
		// A direct message is searched by the name of the other.
		if c := r.Get(m.Current); guild == backend.Home && c.Name != "" {
			if c.Kind == backend.KindDM && c.Peer.Username != "" {
				return "Search " + c.Peer.Username
			}
			return "Search " + c.Name
		}
		return "Search"
	})
	field := ggui.View(place, func(place string) ggui.Widget {
		input := ui.TextField(m.SearchDraft).Ghost().Name("Search").Key("search").Placeholder(place).
			Style(ggui.TextStyle{Size: 14, Weight: ggui.WeightMedium}).
			OnChange(func(string) { ggui.RunAction(open) }).
			OnKey(func(ev ggui.KeyEvent) bool {
				taken := false
				if ev.Kind == ggui.KeyPress {
					ggui.RunAction(func(u ggui.UI) { taken = m.searchKey(u, ev.Key) })
				}
				return taken
			}).
			OnSubmit(func(string) { ggui.RunAction(m.SubmitSearch) }).
			Atoms(searchChips)
		m.searchInput = input.Input()
		return hinted(hintColor, m.searchAt.Attach(input))
	})
	// The glass gives way to what clears the field once there is something.
	end := ggui.View(ggui.NotEqual(m.SearchDraft, ""), func(typed bool) ggui.Widget {
		if !typed {
			return widget.Padding(lucide.Search.Icon().Size(16).Color(subtleColor), 0, 4)
		}
		return widget.Box(ui.ButtonWith(lucide.X.Icon().Size(16).Color(theme.MutedFg), m.CloseSearch).
			Ghost().Pad(0).Radius(6).Name("Clear search")).Size(24, 24)
	})
	box := widget.Box(widget.Row(widget.Expanded(field), end).Align(widget.AlignCenter)).
		BindWidth(width).Height(32).Pad(0, 4, 0, 0).Radius(8).Border(1, theme.InputBorder).Fill(inputFill)
	anchor := widget.Within(box).
		OnFocus(func(in bool) {
			if in {
				ggui.RunAction(open)
			}
		}).
		OnDown(func(ggui.PointerEvent) { ggui.RunAction(open) })
	hints := ggui.If(m.SearchHints, func() ggui.Widget { return searchHintsView(m) })
	return widget.Popup(anchor, hints).BindOpen(m.SearchHints).Modal(false).FocusOnOpen(false).
		Side(widget.PopupBottom).Align(widget.PopupEnd).Gap(8)
}

// hintsNow is what the search field offers now.
func (m *Model) hintsNow(u ggui.UI) []searchHintGroup {
	guild, text := u.Peek(m.Guild), u.Peek(m.SearchDraft)
	return m.hintsOf(guild, text, people(u.Peek(m.Members), u.Peek(m.Messages)), u.Peek(m.Channels))
}

// hintsOf is what the search field offers for a text, with what was
// searched for before under the filters.
func (m *Model) hintsOf(guild backend.ID, text string, known []backend.User, channels []backend.Channel) []searchHintGroup {
	out := searchHints(text, guild == backend.Home, known, channels)
	if kept := m.searched[guild]; strings.TrimSpace(text) == "" && len(kept) > 0 {
		g := searchHintGroup{title: "History", kept: true}
		for _, was := range kept {
			g.rows = append(g.rows, searchHint{icon: "search", detail: was, text: was, run: true})
		}
		out = append(out, g)
	}
	return out
}

// searchKey has the arrows choose among what the field offers, and Enter
// take what is chosen.
func (m *Model) searchKey(u ggui.UI, key ggui.KeyboardKey) bool {
	if key == ggui.KeyEscape {
		// What is typed goes first, then what was found.
		switch {
		case u.Peek(m.SearchDraft) != "":
			u.Set(m.SearchDraft, "")
			u.Set(m.SearchHints, true)
			u.Set(m.hintAt, -1)
		case u.Peek(m.ShowSearch):
			m.CloseSearch(u)
		case u.Peek(m.SearchHints):
			u.Set(m.SearchHints, false)
			m.composer.Focus()
		default:
			// Nothing is offered any more: the typing goes on below.
			m.composer.Focus()
		}
		return true
	}
	if !u.Peek(m.SearchHints) {
		return false
	}
	groups := m.hintsNow(u)
	var rows []searchHint
	for _, g := range groups {
		rows = append(rows, g.rows...)
	}
	at := u.Peek(m.hintAt)
	if at < 0 && len(groups) > 0 && groups[0].first {
		at = 0
	}
	switch key {
	case ggui.KeyArrowDown:
		at++
	case ggui.KeyArrowUp:
		at--
	case ggui.KeyEnter, ggui.KeyNumpadEnter, ggui.KeyTab:
		if at < 0 || at >= len(rows) {
			return false
		}
		m.takeHint(u, rows[at])
		return true
	default:
		return false
	}
	if len(rows) == 0 {
		return false
	}
	u.Set(m.hintAt, (at+len(rows))%len(rows))
	return true
}

// takeHint does what a row the search field offers is for.
func (m *Model) takeHint(u ggui.UI, h searchHint) {
	u.Set(m.hintAt, -1)
	switch {
	case h.more:
		u.Set(m.SearchHints, false)
		m.port.Post(m.searchFilters)
	case h.run:
		u.Set(m.SearchDraft, h.text)
		m.SubmitSearch(u)
	default:
		// The value is typed next.
		u.Set(m.SearchDraft, h.text)
		m.searchAt.Focus()
		m.port.Post(func(ggui.UI) {
			if m.searchInput != nil {
				m.searchInput.Select(len(h.text), len(h.text))
			}
		})
	}
}

// searchHintsView is what opens under the search field.
func searchHintsView(m *Model) ggui.Widget {
	forgot := ggui.State(0)
	groups := ggui.Derived(func(r ggui.Read) []searchHintGroup {
		r.Get(forgot)
		return m.hintsOf(r.Get(m.Guild), r.Get(m.SearchDraft), people(r.Get(m.Members), r.Get(m.Messages)), r.Get(m.Channels))
	})
	row := func(h searchHint, at int, first bool) ggui.Widget {
		// Under a filter there is but the value of it to say.
		plain := func(text string) *widget.TextWidget {
			return widget.Text(text).Style(line18).NoWrap().Ellipsis()
		}
		key := widget.Span(h.key + " ").Weight(ggui.WeightSemibold)
		under := widget.RichText(key, widget.Span(h.detail).Weight(ggui.WeightMedium)).Size(14).LineHeight(18.0 / 14).Color(subtleColor).NoWrap().Ellipsis()
		if h.key == "" {
			under = widget.RichText(widget.Span(h.detail).Weight(ggui.WeightMedium)).Size(14).LineHeight(18.0 / 14).Color(subtleColor).NoWrap().Ellipsis()
		}
		mark := searchMark(h.icon)
		var words ggui.Widget
		switch {
		case h.tall && h.who != "":
			words = widget.Column(widget.Row(picture(h.face, h.who, 16, 8), widget.Flexible(plain(h.title).Color(strongColor))).Gap(4).Align(widget.AlignCenter), under)
		case h.tall:
			words = widget.Column(plain(h.title).Color(strongColor), under)
		case h.who != "":
			mark = picture(h.face, h.who, 20, 10)
			words = widget.Row(plain(h.title).Weight(ggui.WeightSemibold), widget.Flexible(plain(h.detail).Color(subtleColor))).Gap(4)
		case h.icon == "in:":
			words = widget.Row(plain("in:").Weight(ggui.WeightSemibold), widget.Padding(inked(h.room, 16, theme.Fg), 0, 2, 0, 4), widget.Flexible(plain(h.detail).Weight(ggui.WeightBold))).Align(widget.AlignCenter)
			if first {
				mark = widget.Center(inked(h.room, 20, subtleColor))
				words = plain(h.detail)
			}
		case h.key == "Search for":
			words = widget.RichText(widget.Span(h.key+" ").Weight(ggui.WeightMedium), widget.Span(h.detail).Weight(ggui.WeightBold)).Size(14).LineHeight(18.0 / 14).NoWrap().Ellipsis()
		case h.title != "":
			words = plain(h.title)
		case h.key == "":
			words = plain(h.detail).Weight(ggui.WeightBold)
		default:
			words = plain(h.detail)
		}
		height := float64(searchHintLine)
		if h.tall {
			height = searchHintRow
		}
		fill := ggui.Map(m.hintAt, func(now int) color.Color {
			if now == at || now < 0 && first && at == 0 {
				return rowTint
			}
			return color.Transparent
		})
		return widget.Within(widget.Box(ui.ButtonWith(widget.Row(widget.Box(widget.Center(mark)).Size(20, 20), widget.Expanded(words)).Gap(8).Align(widget.AlignCenter),
			func(u ggui.UI) { m.takeHint(u, h) }).Variant(bareRow).Start().Pad(0, 8).Radius(8).Name(h.name())).Height(height).Radius(8).BindFill(fill)).
			OnHover(func(over bool) {
				if over {
					ggui.RunAction(ggui.SetTo(m.hintAt, at))
				}
			})
	}
	return ggui.View(groups, func(groups []searchHintGroup) ggui.Widget {
		var parts []ggui.Widget
		height, at := 24.0, 0
		for i, g := range groups {
			if i > 0 {
				parts = append(parts, widget.Padding(ui.Divider(), 8, 0))
				height += 17
			}
			height += g.tall()
			if g.day != "" {
				parts = append(parts, widget.Padding(searchCalendar(m, g.day), 0, 29))
				continue
			}
			var rows []ggui.Widget
			if g.title != "" {
				head := []ggui.Widget{widget.Expanded(widget.Text(g.title).Size(12).LineHeight(16.0 / 12).Weight(ggui.WeightSemibold).Color(subtleColor))}
				if g.kept {
					head = append(head, ui.ButtonWith(glyph("trash", 20), func(u ggui.UI) {
						delete(m.searched, u.Peek(m.Guild))
						u.Set(forgot, u.Peek(forgot)+1)
						m.searchAt.Focus()
					}).Variant(headerIcon).Size(tool24).Name("Clear the history"))
				}
				rows = append(rows, widget.Box(widget.Row(head...).Align(widget.AlignCenter)).Height(29).Pad(0, 8))
			}
			for _, h := range g.rows {
				rows = append(rows, row(h, at, g.first))
				at++
			}
			gap := 4.0
			if g.title == "" {
				gap = 0
			}
			parts = append(parts, widget.Padding(widget.Column(rows...).Gap(gap).Stretch(), 0, 8))
		}
		return widget.Box(widget.Scroll(widget.Padding(widget.Column(parts...).Stretch(), 12, 0))).
			Width(searchHintsWidth).Height(min(height+2, searchHintsMost)).Radius(8).Clip().Fill(theme.Popover).Border(1, theme.Border)
	})
}

// searchCalendar is where the day of a filter is chosen. head is what the
// field holds before it.
func searchCalendar(m *Model, head string) ggui.Widget {
	day := ggui.Bind(func(ggui.Read) time.Time { return time.Time{} }, func(u ggui.UI, at time.Time) {
		if !at.IsZero() {
			m.takeHint(u, searchHint{text: head + at.Format(searchDay) + " ", run: true})
		}
	})
	return widget.Center(ui.Calendar(day).Name("The day").DisabledDate(func(at time.Time) bool { return at.After(m.Now()) }))
}

// searchFilters opens the filters of a search all in one place. What is
// chosen there is written into the field and searched for.
func (m *Model) searchFilters(u ggui.UI) {
	home := u.Peek(m.Guild) == backend.Home
	known, channels := people(u.Peek(m.Members), u.Peek(m.Messages)), u.Peek(m.Channels)
	was, _ := parseSearch(u.Peek(m.SearchDraft), m.self, known, channels)
	id := func(v backend.ID) string {
		if !v.Valid() {
			return ""
		}
		return v.String()
	}
	// Each filter takes several values, as Discord's do.
	all := func(first, more string) []string {
		if first == "" {
			return nil
		}
		return append([]string{first}, was.More.List(more)...)
	}
	from, in := ggui.State(all(id(was.Author), was.More.Authors)), ggui.State(all(id(was.Channel), was.More.Channels))
	has, mentions := ggui.State(all(was.Has, was.More.Has)), ggui.State(all(id(was.Mentions), was.More.Mentions))
	var who, where []string
	names := map[string]string{}
	for _, p := range known {
		who = append(who, p.ID.String())
		names[p.ID.String()] = cmp(p.Username, p.Name)
	}
	for _, c := range channels {
		if c.Kind.Readable() {
			where = append(where, c.ID.String())
			names[c.ID.String()] = c.Name
		}
	}
	named := func(v string) string { return names[v] }
	authors, pinned := ggui.State(all(was.AuthorType, was.More.AuthorTypes)), ggui.State([]string(nil))
	if was.Pinned != "" {
		pinned = ggui.State([]string{was.Pinned})
	}
	for i, kind := range u.Peek(has) {
		if kind == "snapshot" {
			u.Peek(has)[i] = "forward"
		}
	}
	// The days, each with whether it is that one, or before or after it.
	type day struct {
		how string
		at  time.Time
	}
	dates := []day(nil)
	for _, w := range searchWords(u.Peek(m.SearchDraft)) {
		key, value, _ := strings.Cut(w, ":")
		if at, err := time.ParseInLocation(searchDay, value, time.Local); err == nil && (key == "before" || key == "after" || key == "during" || key == "on") {
			if key == "on" {
				key = "during"
			}
			dates = append(dates, day{key, at})
		}
	}
	days := ggui.State(dates).WithEqual(slices.Equal[[]day])
	section := func(title, note string, field ggui.Widget) ggui.Widget {
		return widget.Column(
			widget.Text(title).Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).Color(strongColor),
			widget.Padding(widget.Text(note).Size(14).LineHeight(18.0/14).Color(subtleColor), 5, 0, 8, 0),
			field,
		).Stretch()
	}
	pick := func(value *ggui.StateValue[[]string], options []string, name, place string) ggui.Widget {
		return ui.ComboboxMultiple(value).Options(options).Format(named).Name(name).Placeholder(place)
	}
	kinds := func(value *ggui.StateValue[[]string], options []string, name, place string) ggui.Widget {
		return ui.ComboboxMultiple(value).Options(options).Name(name).Placeholder(place).Format(func(v string) string {
			return cmp(searchHasNames[v], capital(v))
		})
	}
	example := "ex. " + cmp(u.Peek(m.Me).Username, "someone")
	parts := []ggui.Widget{section("From", "Sent by any of the selected users", pick(from, who, "From", example))}
	if !home {
		place := "ex. a channel"
		if len(where) > 0 {
			place = "ex. " + names[where[0]]
		}
		parts = append(parts, section("In", "Sent in any of the selected channels", pick(in, where, "In", place)))
	}
	hows := []string{"before", "during", "after"}
	dateRows := ggui.View(days, func(list []day) ggui.Widget {
		var rows []ggui.Widget
		change := func(u ggui.UI, i int, to func(*day)) {
			now := slices.Clone(u.Peek(days))
			to(&now[i])
			u.Set(days, now)
		}
		for i, d := range list {
			n := strconv.Itoa(i + 1)
			how := ggui.Bind(func(ggui.Read) string { return d.how }, func(u ggui.UI, v string) { change(u, i, func(d *day) { d.how = v }) })
			at := ggui.Bind(func(ggui.Read) time.Time { return d.at }, func(u ggui.UI, v time.Time) {
				if !v.IsZero() {
					change(u, i, func(d *day) { d.at = v })
				}
			})
			rows = append(rows, widget.Row(
				widget.Box(ui.Select(how).Options(hows).Format(capital).Name("How date "+n+" counts").MinWidth(120)).Width(120),
				widget.Expanded(ui.DatePicker(at).Name("Date "+n).Format(func(t time.Time) string { return t.Format("Jan 2, 2006") })),
				ui.ButtonWith(glyph("trash", 24), func(u ggui.UI) {
					u.Set(days, slices.Delete(slices.Clone(u.Peek(days)), i, i+1))
				}).Variant(headerIcon).Size(tool32).Name("Remove date "+n),
			).Gap(8).Align(widget.AlignCenter))
		}
		rows = append(rows, ui.Button("Add date", func(u ggui.UI) {
			now := m.Now().Local()
			today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
			u.Set(days, append(slices.Clone(u.Peek(days)), day{"before", today}))
		}).Secondary().Size(ui.ButtonLarge).Leading(lucide.Plus.Icon().Size(20)).Name("Add date"))
		return widget.Column(rows...).Gap(12).Stretch()
	})
	parts = append(parts,
		section("Has", "Includes any of the selected types of data", kinds(has, searchHas, "Has", "Any content")),
		section("Mentions", "Mentions any of the selected users", pick(mentions, who, "Mentions", example)),
		section("Date", "When the message was sent", dateRows),
		section("Author Type", "Sent by any of the selected types of author", kinds(authors, searchAuthors, "Author Type", "ex. Bot")),
		section("Pinned", "If the message is pinned or not", kinds(pinned, []string{"true", "false"}, "Pinned", "ex. True")),
	)
	var dialog ggui.OverlayHandle
	lists := []*ggui.StateValue[[]string]{from, in, has, mentions, authors, pinned}
	clear := func(u ggui.UI) {
		for _, s := range lists {
			u.Set(s, nil)
		}
		u.Set(days, nil)
	}
	// written is what the field is to hold for what is chosen.
	written := func(get func(*ggui.StateValue[[]string]) []string, days []day) string {
		text := []string{}
		if was.Content != "" {
			text = append(text, was.Content)
		}
		for i, key := range []string{"from", "in", "has", "mentions", "authorType", "pinned"} {
			for _, value := range get(lists[i]) {
				text = append(text, searchToken(key, cmp(names[value], value)))
			}
		}
		for _, d := range days {
			text = append(text, d.how+":"+d.at.Format(searchDay))
		}
		return strings.Join(text, " ")
	}
	peek := func(s *ggui.StateValue[[]string]) []string { return u.Peek(s) }
	before := written(peek, dates)
	same := ggui.Derived(func(r ggui.Read) bool {
		return written(func(s *ggui.StateValue[[]string]) []string { return r.Get(s) }, r.Get(days)) == before
	})
	count := ggui.Derived(func(r ggui.Read) int {
		n := len(r.Get(days))
		for _, s := range lists {
			n += len(r.Get(s))
		}
		return n
	})
	apply := func(u ggui.UI) {
		text := written(func(s *ggui.StateValue[[]string]) []string { return u.Peek(s) }, u.Peek(days))
		dialog.Dismiss()
		u.Set(m.SearchDraft, text)
		m.SubmitSearch(u)
	}
	dialog = modal{title: "Filters",
		more: widget.Padding(widget.Column(ui.Divider(),
			widget.Box(widget.Scroll(widget.Padding(widget.Column(parts...).Gap(20).Stretch(), 24))).Height(438)).Stretch(), 24, 0, 0, 0),
		foot: widget.Row(
			ggui.View(count, func(n int) ggui.Widget {
				label := "Clear Filters"
				if n > 0 {
					label += " (" + strconv.Itoa(n) + ")"
				}
				return ui.Button(label, clear).Link().Size(ui.ButtonLarge).Pad(0).Name("Clear Filters").Disabled(n == 0)
			}),
			widget.Expanded(widget.EmptyBox()),
			ui.Button("Cancel", func(ggui.UI) { dialog.Dismiss() }).Secondary().Size(ui.ButtonLarge),
			ui.Button("Apply Filters", apply).Name("Apply Filters").BindDisabled(same).Size(ui.ButtonLarge),
		).Gap(8).Align(widget.AlignCenter),
	}.show(u)
}

// capital is a word with its first letter large.
func capital(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// grouped writes a count with commas between its thousands.
func grouped(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// searchCard is a message shown away from its channel, as a search or the
// pins do: as the channel shows it, in a frame. A tap on it does show.
func searchCard(m *Model, msg backend.Message, show ggui.Action, marks ...string) ggui.Widget {
	return briefMessage(m, msg, show, true, marks...)
}

// markFill is behind a word a search looked for, in what it found.
var markFill = color.NRGBA{0xfd, 0xb8, 0x33, 0x4d}

// markWords are the words a search looked for, in lower case, to pick
// out in what it found.
func markWords(content string) []string {
	var out []string
	for _, w := range strings.Fields(strings.ToLower(content)) {
		if w = strings.Trim(w, "\"'"); w != "" {
			out = append(out, w)
		}
	}
	return out
}

// briefMessage is a message as a list of them away from their channel
// shows it. framed, it has a frame of its own.
func briefMessage(m *Model, msg backend.Message, show ggui.Action, framed bool, marks ...string) ggui.Widget {
	hover := ggui.State(false)
	head := widget.Row(
		widget.Expanded(widget.Row(
			widget.Flexible(widget.Text(msg.Author.Name).Size(16).LineHeight(22.0/16).Weight(ggui.WeightMedium).Color(nameInk(msg.Author)).NoWrap().Ellipsis()),
			widget.Text(m.stamp(msg.Time)).Size(12).Color(theme.MutedFg).NoWrap(),
		).Gap(8).Align(widget.AlignCenter)),
		// The way to the message shows while the pointer is over it, as
		// in Discord.
		ggui.View(hover, func(over bool) ggui.Widget {
			shown := 0.0
			if over {
				shown = 1
			}
			return widget.Opacity(ui.ButtonWith(widget.Text("Jump").Size(12).LineHeight(16.0/12).Weight(ggui.WeightMedium), show).
				Variant(jumpLook).Pad(4).Radius(3).Name("Jump to message"), shown)
		}),
	).Gap(8).Align(widget.AlignCenter)
	// What it says follows the name as in a channel. The way to it takes no
	// more room than the name.
	said := []ggui.Widget{widget.Box(head).Height(22)}
	if msg.Content != "" && !justItsPicture(msg) {
		said = append(said, messageText(m, messageBody(m, msg, marks...)))
	}
	parts := []ggui.Widget{widget.Column(said...).Stretch()}
	parts = append(append(parts, messageExtras(m, msg)...), messageFoot(m, msg)...)
	var row ggui.Widget = widget.Row(
		widget.Padding(face(msg.Author, 40), 2, 0, 0, 0),
		widget.Expanded(widget.Column(parts...).Gap(2).Stretch()),
	).Gap(16).Align(widget.AlignStart)
	switch {
	case msg.PollResult.Question != "":
		row = pollResultRow(m, msg, true)
	case msg.System != "":
		row = systemBrief(m, msg)
	}
	box := widget.Box(row).Pad(8, 16)
	if framed {
		box = widget.Box(row).Pad(9, 17).Radius(8).Fill(theme.Bg).Border(1, theme.Border)
	}
	return widget.Within(widget.Pointer(box).Cursor(ggui.CursorShapePointer).OnTap(show)).
		OnHover(func(over bool) { ggui.RunAction(ggui.SetTo(hover, over)) })
}

// systemBrief is Discord's own notice about a channel where it is shown
// away from it: the mark and the sentence alone.
func systemBrief(m *Model, msg backend.Message) ggui.Widget {
	before, after, named := strings.Cut(msg.System, msg.Author.Name)
	spans := []widget.TextSpan{widget.Span(msg.System)}
	if named && msg.Author.Name != "" {
		spans = []widget.TextSpan{widget.Span(before), widget.Span(msg.Author.Name).Weight(ggui.WeightMedium).Color(nameInk(msg.Author)), widget.Span(after)}
	}
	size := m.shape.FontSize
	return widget.Row(
		widget.Box(widget.Center(noticeMark(msg))).Size(avatarSize, size*lineSpace),
		widget.Expanded(widget.RichText(append(spans, widget.Span("  ").Size(12), widget.WidgetSpan(m.stampText(m.stamp(msg.Time), 12)).Alt(m.stamp(msg.Time)))...).
			Size(size).LineHeight(lineSpace).Color(noticeColor)),
	).Gap(16).Align(widget.AlignStart)
}

// jumpLook is the look of the way to a message among others.
var jumpLook = buttonLook("jump", func(t *theme.Theme) ui.ButtonStyle {
	return ui.ButtonStyle{Fill: t.Sidebar, Hover: t.Sidebar, Label: t.Fg}
})

// filterCount is how many filters a search has.
func filterCount(q backend.SearchQuery) int {
	n := 0
	for _, on := range []bool{
		q.Author.Valid(), q.Channel.Valid() && q.Guild != backend.Home, q.Mentions.Valid(), q.Has != "", q.AuthorType != "", q.Pinned != "",
		q.After.Valid(), q.Before.Valid(),
	} {
		if on {
			n++
		}
	}
	for _, more := range []string{q.More.Authors, q.More.Mentions, q.More.Channels, q.More.Has, q.More.AuthorTypes} {
		n += len(q.More.List(more))
	}
	return n
}

// shownPages are the numbers the bar under the results has: the first, the
// last and those about the shown one, with 0 for those left out between.
func shownPages(at, pages int) []int {
	const most = 5 // before any are left out at the other end
	if pages <= most+1 {
		out := make([]int, pages)
		for i := range out {
			out[i] = i + 1
		}
		return out
	}
	from := min(max(at-1, 1), pages-2)
	to := from + 2
	if at < most {
		from, to = 1, most
	} else if at > pages-most+1 {
		from, to = pages-most+1, pages
	}
	var out []int
	if from > 1 {
		out = append(out, 1, 0)
	}
	for i := from; i <= to; i++ {
		out = append(out, i)
	}
	if to < pages {
		out = append(out, 0, pages)
	}
	return out
}

// pageBar goes from one page of the results to another.
func pageBar(page ggui.Binding[int], pages ggui.Source[int]) ggui.Widget {
	type state struct{ at, pages int }
	now := ggui.Derived(func(r ggui.Read) state { return state{r.Get(page), r.Get(pages)} })
	return ggui.View(now, func(s state) ggui.Widget {
		said := func(text string) *widget.TextWidget {
			return widget.Text(text).Size(16).LineHeight(1.125).Weight(ggui.WeightSemibold).NoWrap()
		}
		step := func(name string, to int, parts ...ggui.Widget) ggui.Widget {
			return ui.ButtonWith(widget.Row(parts...).Gap(4).Align(widget.AlignCenter), ggui.SetTo(page, to)).
				Variant(pageQuiet).Pad(11, 8).Radius(4).Name(name).Disabled(to < 1 || to > s.pages)
		}
		row := []ggui.Widget{step("Previous", s.at-1, lucide.ChevronLeft.Icon().Size(16), said("Previous"))}
		for _, n := range shownPages(s.at, s.pages) {
			if n == 0 {
				row = append(row, widget.Box(widget.Center(said("...").Color(subtleColor))).Size(28, 28))
				continue
			}
			look := pageQuiet
			if n == s.at {
				look = pageLit
			}
			row = append(row, widget.Box(ui.ButtonWith(widget.Center(said(strconv.Itoa(n))), ggui.SetTo(page, n)).
				Variant(look).Pad(0).Radius(14).Name("Page "+strconv.Itoa(n)).Selected(n == s.at)).Size(28, 28))
		}
		gap := 8.0
		if s.pages > 5 {
			gap = 2 // those left out and the last take the room
		}
		row = append(row, step("Next", s.at+1, said("Next"), lucide.ChevronRight.Icon().Size(16)))
		return widget.Row(row...).Gap(gap).Align(widget.AlignCenter)
	})
}

// The looks of the buttons of pageBar.
var (
	pageQuiet = buttonLook("page", func(t *theme.Theme) ui.ButtonStyle {
		return ui.ButtonStyle{Hover: rowTint, Label: strongColor.In(t)}
	})
	pageLit = buttonLook("page-lit", func(*theme.Theme) ui.ButtonStyle {
		return ui.ButtonStyle{Fill: blurple, Hover: blurple, Label: color.White}
	})
)

// searchChips are the filters in the search field that are written out,
// each a chip with what it is about set off from its value.
func searchChips(text string) []widget.TextAtom {
	var out []widget.TextAtom
	for _, at := range filterToken.FindAllStringSubmatchIndex(text, -1) {
		if at[3] == len(text) || !strings.ContainsRune(" \t", rune(text[at[3]])) {
			continue // still being typed
		}
		out = append(out, widget.TextAtom{Start: at[2], End: at[3],
			Text: " " + text[at[4]:at[5]] + " " + strings.Trim(text[at[6]:at[7]], `"`) + " ", Color: strongColor, Background: chipFill})
	}
	return out
}

// filterToken is a filter with its value.
var filterToken = regexp.MustCompile(`(?i)(?:^|\s)((from:|in:|has:|mentions:|before:|after:|during:|on:|authortype:|pinned:)("[^"]+"|[^\s"]+))`)

// chipFill is the ground of a filter in the search field.
var chipFill = color.NRGBA{0x97, 0x97, 0x9f, 0x29}

// searchPane is what a search found: how much, the ways to narrow and
// order it, the messages under the channels they are in, and the pages.
func searchPane(m *Model) ggui.Widget {
	order := ggui.Bind(func(r ggui.Read) backend.SearchOrder { return r.Get(m.Search).Query.Order }, m.SearchSort)
	tool := func(icon *icons.Widget, label string) ggui.Widget {
		return widget.Row(icon.Size(16), widget.Text(label).Size(14).Weight(ggui.WeightMedium)).Gap(4).Align(widget.AlignCenter)
	}
	sort := ui.MenuWith(tool(lucide.ArrowUpDown.Icon(), "Sort"),
		ui.MenuRadio("Newest", order, backend.SearchNewest),
		ui.MenuRadio("Oldest", order, backend.SearchOldest),
		ui.MenuRadio("Most Relevant", order, backend.SearchRelevant),
	).Name("Sort")
	sort.Trigger().Secondary().Size(ui.ButtonSmall)
	count := ggui.Map(m.Search, func(s Search) string {
		switch {
		case s.Loading:
			return "Searching..."
		case !s.Asked || s.Err != "":
			return "Search"
		case s.Total == 0:
			return "No Results"
		case s.Total == 1:
			return "1 Result"
		}
		return grouped(s.Total) + " Results"
	})
	head := widget.Box(widget.Row(
		widget.Expanded(widget.TextOf(count).Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).Color(strongColor).NoWrap().Ellipsis()),
		ggui.View(ggui.Map(m.Search, func(s Search) int { return filterCount(s.Query) }), func(n int) ggui.Widget {
			label := "Filters"
			if n > 0 {
				label += " (" + strconv.Itoa(n) + ")"
			}
			return ui.ButtonWith(tool(lucide.SlidersHorizontal.Icon(), label), m.searchFilters).Secondary().Size(ui.ButtonSmall).Name("Filters")
		}),
		sort,
	).Gap(8).Align(widget.AlignCenter)).Height(48).Pad(0, 16)

	results := ggui.View(m.Search, func(s Search) ggui.Widget {
		note := func(title, text string) ggui.Widget {
			return widget.Center(widget.Padding(widget.Column(
				lucide.SearchX.Icon().Size(40).Color(theme.MutedFg),
				widget.Text(title).Size(16).Weight(ggui.WeightSemibold).Align(0.5),
				widget.Text(text).Size(14).Color(theme.MutedFg).Align(0.5),
			).Gap(8).Align(widget.AlignCenter), 24))
		}
		switch {
		case !s.Asked:
			return note("Search", "Type what to look for and press Enter.")
		case s.Loading:
			return widget.Center(widget.Row(ui.Spinner().Size(16).Name("Searching"), ui.Caption("Searching...")).Gap(8).Align(widget.AlignCenter))
		case s.Err != "":
			return note("The search did not work", s.Err)
		case len(s.Msgs) == 0:
			return widget.Center(widget.Column(
				widget.SVGFrom(art("no-results")).Size(142, 142),
				widget.Box(widget.Text("We searched far and wide. Unfortunately, no results were found.").Size(16).LineHeight(1.5).
					Weight(ggui.WeightMedium).Align(0.5)).Width(290),
			).Gap(50).Align(widget.AlignCenter))
		}
		var channels []backend.Channel
		ggui.RunAction(func(u ggui.UI) { channels = u.Peek(m.Channels) })
		var rows []ggui.Widget
		var in backend.ID
		for _, msg := range s.Msgs {
			if s.Query.Guild != backend.Home && msg.ChannelID != in {
				in = msg.ChannelID
				kind, under := backend.KindText, ""
				if i := slices.IndexFunc(channels, func(c backend.Channel) bool { return c.ID == in }); i >= 0 {
					kind = channels[i].Kind
					if j := slices.IndexFunc(channels, func(c backend.Channel) bool { return c.Kind == backend.KindCategory && c.ID == channels[i].ParentID }); j >= 0 {
						under = channels[j].Name
					}
				} else if m.session != nil && m.session.ShowThread(in) {
					kind = backend.KindThread
				}
				top := 12.0
				if len(rows) == 0 {
					top = 0
				}
				parts := []ggui.Widget{
					inked(kind, 16, strongColor),
					widget.Expanded(widget.Text(m.channelName(in)).Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).Color(strongColor).NoWrap().Ellipsis()),
				}
				if under != "" {
					// The category it is under stands at the end.
					parts = append(parts, glyph("folder", 12).Color(theme.Fg),
						widget.Text(under).Size(12).LineHeight(16.0/12).Weight(ggui.WeightMedium).NoWrap())
				}
				rows = append(rows, widget.Padding(widget.Row(parts...).Gap(4).Align(widget.AlignCenter), top, 0, 0, 0))
			}
			rows = append(rows, searchCard(m, msg, func(u ggui.UI) { m.OpenMessage(u, msg) }, markWords(s.Query.Content)...))
		}
		return widget.Scroll(widget.Padding(widget.Column(rows...).Gap(8).Stretch(), 16, 24, 16, 16))
	})
	page := ggui.Bind(func(r ggui.Read) int { return r.Get(m.Search).Page() }, m.SearchPage)
	pages := ggui.Map(m.Search, func(s Search) int { return s.Pages() })
	pager := ggui.If(ggui.Map(m.Search, func(s Search) bool { return s.Asked && s.Err == "" && s.Pages() > 1 }), func() ggui.Widget {
		return widget.Column(ui.Divider(), widget.Box(widget.Center(pageBar(page, pages))).Height(56)).Stretch()
	})
	return widget.Row(
		ui.Divider().Vertical(),
		widget.Box(widget.Column(
			head,
			ui.Divider(),
			widget.Expanded(results),
			pager,
		).Stretch()).Width(searchWidth).Fill(theme.Sidebar),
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

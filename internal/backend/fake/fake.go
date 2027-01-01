// Package fake is a backend.Session held in memory: what the tests drive
// and what the demo mode shows.
package fake

import (
	"cmp"
	"context"
	"errors"
	"maps"
	"path"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// Session is an in-memory backend.Session. The zero value is not usable:
// make one with New or Demo.
type Session struct {
	mu           sync.Mutex
	forgotten    map[backend.ID]bool       // mentions taken out of the inbox
	followed     map[backend.ID]backend.ID // by the channel followed
	me           backend.User
	self         backend.Self
	options      backend.Options
	privacy      backend.Privacy
	notices      map[backend.ID]backend.Notices
	devices      []backend.Device
	grants       []backend.Grant
	connected    []backend.Connection
	favorites    []backend.GIF
	kept         backend.Expressions
	guilds       []backend.Guild
	channels     map[backend.ID][]backend.Channel  // by guild
	messages     map[backend.ID][]backend.Message  // by channel, oldest first
	read         map[backend.ID]backend.ID         // by channel: the last message read
	members      map[backend.ID]backend.MemberList // by guild
	requests     []backend.Channel
	groups       map[backend.ID][]backend.User    // who is in a group beside the account
	emojis       map[backend.ID][]backend.Emoji   // by guild
	stickers     map[backend.ID][]backend.Sticker // by guild
	contacts     []backend.Contact
	saved        []backend.Saved
	scheduled    []backend.Scheduled
	discover     map[backend.DiscoverCategory][]backend.Discovered
	onboarding   map[backend.ID]backend.Onboarding // by guild
	guides       map[backend.ID]backend.Guide      // by guild
	profiles     map[backend.ID]backend.Profile
	profileAsks  int // how many times a profile was asked for
	threads      map[backend.ID]backend.Thread
	tags         map[backend.ID][]backend.Tag // by forum
	looks        map[backend.ID]backend.ForumLook
	shown        map[backend.ID]bool // threads opened without being in them
	invites      []MadeInvite
	roles        map[backend.ID][]backend.Role
	servers      map[backend.ID]*server
	commands     map[backend.ID][]backend.Command // by guild
	forms        map[string]backend.Form          // by the button that opens them
	interactions []Interaction
	subs         map[int]func(backend.Event)
	nextSub      int
	nextID       backend.ID
	premium      bool
	dress        dress
	reads        int // how many times the servers were read
	// contactReads counts Contacts.
	contactReads int
	now          func() time.Time
	closed       bool
	voices       voices

	// TypingCalls counts the calls of Typing.
	TypingCalls int
	// SendErr, when set, is what Send returns.
	SendErr error
	// Delay is how long Messages and Send take.
	Delay time.Duration
	// reading is held while Guilds is made to wait.
	reading sync.RWMutex
}

var _ backend.Session = (*Session)(nil)

// New makes an empty session signed in as me.
func New(me backend.User) *Session {
	return &Session{
		me:       me,
		self:     backend.Self{Status: backend.StatusOnline},
		channels: map[backend.ID][]backend.Channel{},
		messages: map[backend.ID][]backend.Message{},
		read:     map[backend.ID]backend.ID{},
		members:  map[backend.ID]backend.MemberList{},
		groups:   map[backend.ID][]backend.User{},
		subs:     map[int]func(backend.Event){},
		roles:    map[backend.ID][]backend.Role{},
		commands: map[backend.ID][]backend.Command{},
		forms:    map[string]backend.Form{},
		nextID:   1 << 40,
		now:      time.Now,
	}
}

// SetClock replaces the clock new messages are stamped with.
func (s *Session) SetClock(now func() time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.now = now
}

// AddGuild adds a guild with its channels, which take its ID.
func (s *Session) AddGuild(g backend.Guild, channels ...backend.Channel) {
	s.mu.Lock()
	for i := range channels {
		channels[i].GuildID = g.ID
	}
	s.guilds = append(s.guilds, g)
	s.channels[g.ID] = channels
	s.mu.Unlock()
	s.emit(backend.GuildsChanged{})
}

// Seed puts messages into a channel without events, as history that was
// there before the session began. A message with no ID or time gets one.
func (s *Session) Seed(channel backend.ID, msgs ...backend.Message) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, m := range msgs {
		m = s.stamp(channel, m)
		s.messages[channel] = append(s.messages[channel], m)
		// History is read.
		s.read[channel] = max(s.read[channel], m.ID)
	}
}

// Unread makes the last n messages of a channel unread, without events.
func (s *Session) Unread(channel backend.ID, n int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	msgs := s.messages[channel]
	s.read[channel] = 0
	if i := len(msgs) - n - 1; i >= 0 {
		s.read[channel] = msgs[i].ID
	}
}

// ReadUpTo is the last message of a channel the account has read.
func (s *Session) ReadUpTo(channel backend.ID) backend.ID {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.read[channel]
}

// unread counts a channel's unread messages and the mentions among them.
// The lock is held.
func (s *Session) unread(c backend.Channel) (unread bool, mentions int) {
	direct := c.Kind == backend.KindDM || c.Kind == backend.KindGroupDM
	msgs := s.messages[c.ID]
	for i := len(msgs) - 1; i >= 0 && msgs[i].ID > s.read[c.ID]; i-- {
		if msgs[i].Author.ID == s.me.ID {
			continue
		}
		unread = true
		if direct || msgs[i].MentionsMe {
			mentions++
		}
	}
	return unread && (!c.Muted || mentions > 0), mentions
}

func (s *Session) Latest(channel backend.ID) time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	if msgs := s.messages[channel]; len(msgs) > 0 {
		return msgs[len(msgs)-1].Time
	}
	return time.Time{}
}

func (s *Session) LastRead(channel backend.ID) backend.ID {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.read[channel]
}

func (s *Session) MarkRead(channel, message backend.ID) {
	s.mu.Lock()
	changed := s.read[channel] < message
	if changed {
		s.read[channel] = message
	}
	s.mu.Unlock()
	if changed {
		s.emit(backend.ReadChanged{ChannelID: channel})
	}
}

func (s *Session) LeaveGuild(ctx context.Context, guild backend.ID) error {
	if err := s.wait(ctx); err != nil {
		return err
	}
	s.mu.Lock()
	if err := s.SendErr; err != nil {
		s.mu.Unlock()
		return err
	}
	s.guilds = slices.DeleteFunc(s.guilds, func(g backend.Guild) bool { return g.ID == guild })
	s.mu.Unlock()
	s.emit(backend.GuildsChanged{})
	return nil
}

func (s *Session) MarkAllRead(channels []backend.ID) {
	for _, id := range channels {
		s.mu.Lock()
		var last backend.ID
		if msgs := s.messages[id]; len(msgs) > 0 {
			last = msgs[len(msgs)-1].ID
		}
		s.mu.Unlock()
		s.MarkRead(id, last)
	}
}

// Receive adds a message to a channel as one arriving from someone else
// and returns it as stored.
func (s *Session) Receive(channel backend.ID, m backend.Message) backend.Message {
	s.mu.Lock()
	m = s.stamp(channel, m)
	s.messages[channel] = append(s.messages[channel], m)
	s.mu.Unlock()
	s.emit(s.created(m))
	s.emit(backend.ReadChanged{ChannelID: channel})
	return m
}

// created is the event of a new message. One in a muted channel or server
// does not notify, nor does the account's own.
func (s *Session) created(m backend.Message) backend.MessageCreated {
	s.mu.Lock()
	defer s.mu.Unlock()
	ev := backend.MessageCreated{Message: m, Notify: m.Author.ID != s.me.ID}
	for guild, chs := range s.channels {
		for _, c := range chs {
			if c.ID == m.ChannelID {
				ev.GuildID = guild
				ev.Notify = ev.Notify && !c.Muted
			}
		}
	}
	for _, g := range s.guilds {
		if g.ID == ev.GuildID {
			ev.Notify = ev.Notify && !g.Muted
		}
	}
	return ev
}

// Edited replaces the content of a message, as an edit made elsewhere.
func (s *Session) Edited(channel, id backend.ID, content string) {
	s.alter(channel, id, func(m *backend.Message) { m.Content, m.Edited = content, s.now() })
}

// alter changes a message, and reports whether it is there.
func (s *Session) alter(channel, id backend.ID, change func(*backend.Message)) bool {
	s.mu.Lock()
	var out backend.Message
	found := false
	for i, m := range s.messages[channel] {
		if m.ID == id {
			change(&m)
			s.messages[channel][i] = m
			out, found = m, true
		}
	}
	s.mu.Unlock()
	if found {
		s.emit(backend.MessageUpdated{Message: out})
	}
	return found
}

func (s *Session) SetFiles(ctx context.Context, channel, message backend.ID, files []backend.Attachment) error {
	if err := s.wait(ctx); err != nil {
		return err
	}
	if !s.alter(channel, message, func(m *backend.Message) { m.Attachments = slices.Clone(files) }) {
		return errors.New("fake: unknown message")
	}
	return nil
}

func (s *Session) HideEmbeds(ctx context.Context, msg backend.Message) error {
	if err := s.wait(ctx); err != nil {
		return err
	}
	if !s.alter(msg.ChannelID, msg.ID, func(m *backend.Message) { m.Embeds = nil }) {
		return errors.New("fake: unknown message")
	}
	return nil
}

func (s *Session) Greet(ctx context.Context, notice backend.Message) error {
	_, err := s.Send(ctx, notice.ChannelID, backend.Outgoing{Sticker: notice.Greet.ID, ReplyTo: notice.ID})
	return err
}

// Deleted removes a message, as a deletion made elsewhere.
func (s *Session) Deleted(channel, id backend.ID) {
	s.mu.Lock()
	before := len(s.messages[channel])
	s.messages[channel] = slices.DeleteFunc(s.messages[channel], func(m backend.Message) bool { return m.ID == id })
	found := len(s.messages[channel]) != before
	s.mu.Unlock()
	if found {
		s.emit(backend.MessageDeleted{ChannelID: channel, ID: id})
	}
}

func (s *Session) Pins(ctx context.Context, channel backend.ID) ([]backend.Message, error) {
	if err := s.wait(ctx); err != nil {
		return nil, err
	}
	var out []backend.Message
	seen := false
	s.mu.Lock()
	for _, m := range slices.Backward(s.messages[channel]) {
		if m.Pinned {
			out = append(out, m)
		}
	}
	for _, chs := range s.channels {
		for i := range chs {
			if chs[i].ID == channel && chs[i].NewPins {
				chs[i].NewPins, seen = false, true
			}
		}
	}
	s.mu.Unlock()
	if seen {
		s.emit(backend.GuildsChanged{})
	}
	return out, nil
}

func (s *Session) Mentions(ctx context.Context, which backend.MentionFilter) ([]backend.Message, error) {
	if err := s.wait(ctx); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.SendErr != nil {
		return nil, s.SendErr
	}
	var out []backend.Message
	for _, g := range s.guilds {
		if which.Guild.Valid() && g.ID != which.Guild {
			continue
		}
		for _, c := range s.channels[g.ID] {
			for _, m := range s.messages[c.ID] {
				if m.MentionsMe && m.Author.ID != s.me.ID && !s.forgotten[m.ID] {
					m.GuildID = g.ID
					out = append(out, m)
				}
			}
		}
	}
	slices.SortFunc(out, func(a, b backend.Message) int { return cmp.Compare(b.ID, a.ID) })
	return out[:min(len(out), 25)], nil
}

func (s *Session) ForgetMention(ctx context.Context, message backend.ID) error {
	if err := s.wait(ctx); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.forgotten == nil {
		s.forgotten = map[backend.ID]bool{}
	}
	s.forgotten[message] = true
	return nil
}

func (s *Session) Pin(ctx context.Context, channel, id backend.ID, pinned bool) error {
	if err := s.wait(ctx); err != nil {
		return err
	}
	s.mu.Lock()
	if err := s.SendErr; err != nil {
		s.mu.Unlock()
		return err
	}
	var changed *backend.Message
	for i := range s.messages[channel] {
		if m := &s.messages[channel][i]; m.ID == id {
			m.Pinned = pinned
			changed = new(*m)
		}
	}
	s.mu.Unlock()
	if changed != nil {
		s.emit(backend.MessageUpdated{Message: *changed})
	}
	return nil
}

// SetConn announces a connection state.
func (s *Session) SetConn(state backend.ConnState) { s.emit(backend.ConnChanged{State: state}) }

// stamp fills in what a stored message needs. The lock is held.
func (s *Session) stamp(channel backend.ID, m backend.Message) backend.Message {
	m.ChannelID = channel
	if !m.ID.Valid() {
		s.nextID++
		m.ID = s.nextID
	}
	if m.Time.IsZero() {
		m.Time = s.now()
	}
	return m
}

func (s *Session) emit(ev backend.Event) {
	s.mu.Lock()
	keys := make([]int, 0, len(s.subs))
	for k := range s.subs {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	fns := make([]func(backend.Event), 0, len(keys))
	for _, k := range keys {
		fns = append(fns, s.subs[k])
	}
	s.mu.Unlock()
	for _, fn := range fns {
		fn(ev)
	}
}

func (s *Session) wait(ctx context.Context) error {
	s.mu.Lock()
	d, closed := s.Delay, s.closed
	s.mu.Unlock()
	if closed {
		return errors.New("fake: session closed")
	}
	if d <= 0 {
		return ctx.Err()
	}
	select {
	case <-time.After(d):
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *Session) Me() backend.User { return s.me }

// HoldGuilds makes Guilds wait until it is called back, for what is done
// while the servers are still being read.
func (s *Session) HoldGuilds() (release func()) {
	s.reading.Lock()
	return s.reading.Unlock
}

func (s *Session) Guilds() []backend.Guild {
	s.reading.RLock()
	defer s.reading.RUnlock()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reads++
	guilds := slices.Clone(s.guilds)
	for i := range guilds {
		if sv := s.servers[guilds[i].ID]; sv != nil {
			set := sv.admin.settings
			guilds[i].Boosts, guilds[i].BoostLevel, guilds[i].BoostBar = set.Boosts, set.BoostLevel, set.BoostBar
			paused := sv.admin.pauses
			guilds[i].InvitesPaused = !paused.Invites.IsZero()
			guilds[i].Secured = guilds[i].InvitesPaused || !paused.Messages.IsZero()
			guilds[i].Planned, guilds[i].Live = len(sv.events), backend.LiveEvent{}
			for _, e := range sv.events {
				if e.Live && !guilds[i].Live.ID.Valid() {
					guilds[i].Live = backend.LiveEvent{ID: e.ID, Name: e.Name, Channel: e.Channel, Where: e.Where}
				}
			}
		}
		for _, c := range s.channels[guilds[i].ID] {
			unread, mentions := s.unread(c)
			guilds[i].Unread = guilds[i].Unread || unread && (!guilds[i].Muted || mentions > 0)
			guilds[i].Mentions += mentions
		}
	}
	return guilds
}

func (s *Session) Channels(guild backend.ID) []backend.Channel {
	s.mu.Lock()
	defer s.mu.Unlock()
	chs := slices.DeleteFunc(slices.Clone(s.channels[guild]), func(c backend.Channel) bool {
		return c.Kind == backend.KindThread && !s.shown[c.ID] && (!c.Joined || s.threads[c.ID].Archived)
	})
	for i := range chs {
		chs[i].Unread, chs[i].Mentions = s.unread(chs[i])
		chs[i].CanWebhook = chs[i].CanManage && chs[i].Kind == backend.KindText
		if sv := s.servers[guild]; sv != nil {
			for _, e := range sv.events {
				if e.Live && e.Channel == chs[i].ID {
					chs[i].Event = e.Name
				}
			}
			chs[i].Private = slices.ContainsFunc(sv.overwrites[chs[i].ID], func(o backend.Overwrite) bool { return o.ID == guild && o.Deny&backend.MayView != 0 })
		}
	}
	chs = backend.PlaceThreads(chs)
	if guild == backend.Home {
		// The conversation with the latest message first.
		last := func(c backend.Channel) backend.ID {
			if msgs := s.messages[c.ID]; len(msgs) > 0 {
				return msgs[len(msgs)-1].ID
			}
			return c.ID
		}
		slices.SortStableFunc(chs, func(a, b backend.Channel) int { return cmp.Compare(last(b), last(a)) })
	}
	return chs
}

// AddDM adds a direct message channel.
func (s *Session) AddDM(c backend.Channel) {
	s.mu.Lock()
	c.GuildID = backend.Home
	s.channels[backend.Home] = append(s.channels[backend.Home], c)
	s.mu.Unlock()
	s.emit(backend.GuildsChanged{})
}

func (s *Session) Messages(ctx context.Context, channel, before backend.ID, limit int) ([]backend.Message, error) {
	if err := s.wait(ctx); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	all := s.messages[channel]
	end := len(all)
	if before.Valid() {
		end = slices.IndexFunc(all, func(m backend.Message) bool { return m.ID >= before })
		if end < 0 {
			end = len(all)
		}
	}
	return slices.Clone(all[max(0, end-limit):end]), nil
}

func (s *Session) MessagesAfter(ctx context.Context, channel, after backend.ID, limit int) ([]backend.Message, error) {
	if err := s.wait(ctx); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	all := s.messages[channel]
	from := slices.IndexFunc(all, func(m backend.Message) bool { return m.ID > after })
	if from < 0 {
		return nil, nil
	}
	return slices.Clone(all[from:min(len(all), from+limit)]), nil
}

func (s *Session) Send(ctx context.Context, channel backend.ID, out backend.Outgoing) (backend.Message, error) {
	if err := s.wait(ctx); err != nil {
		return backend.Message{}, err
	}
	s.mu.Lock()
	if err := s.SendErr; err != nil {
		s.mu.Unlock()
		return backend.Message{}, err
	}
	m := backend.Message{Author: s.me, Content: out.Content, Nonce: out.Nonce}
	if p := out.Poll; p != nil {
		m.Poll = backend.Poll{Question: p.Question, Multi: p.Multi, Ends: s.now().Add(time.Duration(p.Hours) * time.Hour)}
		for i, a := range p.Answers {
			m.Poll.Answers = append(m.Poll.Answers, backend.PollAnswer{ID: i + 1, Text: a.Text, Emoji: a.Emoji})
		}
	}
	for i, f := range out.Files {
		a := backend.Attachment{ID: m.ID + backend.ID(i) + 1, Name: f.Name, Description: f.Description, URL: "demo:file/" + f.Name, Size: int64(len(f.Data)), Spoiler: f.Spoiler}
		switch strings.ToLower(path.Ext(f.Name)) {
		case ".png", ".jpg", ".jpeg", ".gif", ".webp":
			a.ContentType = "image/" + strings.TrimPrefix(strings.ToLower(path.Ext(f.Name)), ".")
			a.Picture = backend.Picture{URL: "demo:sunset", Width: 640, Height: 360}
		}
		m.Attachments = append(m.Attachments, a)
	}
	s.attach(&m, out.Sticker)
	if out.ReplyTo.Valid() {
		m.Reply = backend.Reply{ID: out.ReplyTo, Gone: true}
		for _, old := range s.messages[channel] {
			if old.ID == out.ReplyTo {
				m.Reply = backend.Reply{ID: old.ID, Author: old.Author, Content: old.Content}
			}
		}
	}
	m = s.stamp(channel, m)
	s.messages[channel] = append(s.messages[channel], m)
	s.read[channel] = m.ID
	s.mu.Unlock()
	s.emit(s.created(m))
	return m, nil
}

func (s *Session) Forward(ctx context.Context, to backend.ID, msg backend.Message) error {
	if err := s.wait(ctx); err != nil {
		return err
	}
	s.mu.Lock()
	if err := s.SendErr; err != nil {
		s.mu.Unlock()
		return err
	}
	m := s.stamp(to, backend.Message{
		Author: s.me, Forwarded: true, Content: msg.Content, Attachments: msg.Attachments, Embeds: msg.Embeds,
	})
	s.messages[to] = append(s.messages[to], m)
	s.read[to] = m.ID
	s.mu.Unlock()
	s.emit(s.created(m))
	return nil
}

func (s *Session) Edit(ctx context.Context, channel, id backend.ID, content string) (backend.Message, error) {
	if err := s.wait(ctx); err != nil {
		return backend.Message{}, err
	}
	s.mu.Lock()
	err := s.SendErr
	var old backend.Message
	for _, m := range s.messages[channel] {
		if m.ID == id {
			old = m
		}
	}
	s.mu.Unlock()
	switch {
	case err != nil:
		return backend.Message{}, err
	case !old.ID.Valid():
		return backend.Message{}, errors.New("fake: unknown message")
	case old.Author.ID != s.me.ID:
		return backend.Message{}, errors.New("fake: cannot edit a message of another author")
	}
	s.Edited(channel, id, content)
	old.Content, old.Edited = content, s.now()
	return old, nil
}

func (s *Session) Delete(ctx context.Context, channel, id backend.ID) error {
	if err := s.wait(ctx); err != nil {
		return err
	}
	s.mu.Lock()
	err := s.SendErr
	s.mu.Unlock()
	if err != nil {
		return err
	}
	s.Deleted(channel, id)
	return nil
}

func (s *Session) React(ctx context.Context, channel, id backend.ID, emoji backend.Emoji) error {
	return s.react(ctx, channel, id, emoji, s.me.ID, true)
}

func (s *Session) ClearReactions(ctx context.Context, channel, id backend.ID, emoji backend.Emoji) error {
	if err := s.wait(ctx); err != nil {
		return err
	}
	all := emoji == (backend.Emoji{})
	s.mu.Lock()
	if err := s.SendErr; err != nil {
		s.mu.Unlock()
		return err
	}
	for i, m := range s.messages[channel] {
		if m.ID == id {
			s.messages[channel][i].Reactions = slices.DeleteFunc(slices.Clone(m.Reactions), func(r backend.Reaction) bool { return all || r.Emoji.Same(emoji) })
		}
	}
	s.mu.Unlock()
	s.emit(backend.ReactionsCleared{ChannelID: channel, MessageID: id, Emoji: emoji, All: all})
	return nil
}

// Reactors makes up who reacted: the account if it did, and then the
// others the demo knows, as many as the count.
func (s *Session) Reactors(ctx context.Context, channel, id backend.ID, emoji backend.Emoji, super bool) ([]backend.User, error) {
	if err := s.wait(ctx); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.SendErr != nil {
		return nil, s.SendErr
	}
	var out []backend.User
	for _, m := range s.messages[channel] {
		if m.ID != id {
			continue
		}
		for _, r := range m.Reactions {
			if r.Emoji != emoji {
				continue
			}
			count, mine := r.Count, r.Me
			if super {
				count, mine = r.Supers, r.MySuper
			}
			if mine {
				out = append(out, s.me)
			}
			for _, u := range []backend.User{DemoFriend, DemoBot} {
				if len(out) < count {
					out = append(out, u)
				}
			}
		}
	}
	return out, nil
}

func (s *Session) Unreact(ctx context.Context, channel, id backend.ID, emoji backend.Emoji) error {
	return s.react(ctx, channel, id, emoji, s.me.ID, false)
}

func (s *Session) UnreactOf(ctx context.Context, channel, id backend.ID, emoji backend.Emoji, user backend.ID) error {
	return s.react(ctx, channel, id, emoji, user, false)
}

// Reacted adds or takes back the reaction of another account.
func (s *Session) Reacted(channel, id backend.ID, emoji backend.Emoji, add bool) {
	s.react(context.Background(), channel, id, emoji, 0, add)
}

func (s *Session) react(ctx context.Context, channel, id backend.ID, emoji backend.Emoji, who backend.ID, add bool) error {
	mine := who == s.me.ID
	if mine {
		if err := s.wait(ctx); err != nil {
			return err
		}
	}
	s.mu.Lock()
	if err := s.SendErr; err != nil && mine {
		s.mu.Unlock()
		return err
	}
	found, changed := false, false
	for i, m := range s.messages[channel] {
		if m.ID != id {
			continue
		}
		told := backend.Reacted{ChannelID: channel, MessageID: id, Emoji: emoji, Mine: mine, Added: add}
		at := slices.IndexFunc(m.Reactions, func(r backend.Reaction) bool { return r.Emoji.Same(emoji) })
		has := at >= 0 && m.Reactions[at].Count > 0
		// The account has one reaction of an emoji at most.
		if changed = has || add; mine {
			changed = (has && m.Reactions[at].Me) != add
		}
		if changed {
			m.Reactions = backend.Tally(m.Reactions, told)
		}
		s.messages[channel][i] = m
		found = true
	}
	s.mu.Unlock()
	if !found {
		return errors.New("fake: unknown message")
	}
	if changed {
		// As Discord tells it: the one reaction, not the message again.
		s.emit(backend.Reacted{ChannelID: channel, MessageID: id, Emoji: emoji, Mine: mine, Added: add})
	}
	return nil
}

// SuperReacted adds or takes back the super reaction of another account,
// whose emoji has the colors.
func (s *Session) SuperReacted(channel, id backend.ID, emoji backend.Emoji, colors [3]string, add bool) {
	ev := backend.Reacted{ChannelID: channel, MessageID: id, Emoji: emoji, Added: add, Super: true, Colors: colors}
	s.mu.Lock()
	for i, m := range s.messages[channel] {
		if m.ID == id {
			s.messages[channel][i].Reactions = backend.Tally(m.Reactions, ev)
		}
	}
	s.mu.Unlock()
	s.emit(ev)
}

// SetMembers replaces a guild's member list.
func (s *Session) SetMembers(guild backend.ID, list backend.MemberList) {
	s.mu.Lock()
	s.members[guild] = list
	s.mu.Unlock()
	s.emit(backend.MembersChanged{GuildID: guild})
}

// SetEmojis gives a guild its custom emoji.
func (s *Session) SetEmojis(guild backend.ID, emojis ...backend.Emoji) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.emojis == nil {
		s.emojis = map[backend.ID][]backend.Emoji{}
	}
	s.emojis[guild] = emojis
}

// GuildReads is how often the servers were read: in an account of many a
// real session takes long to answer.
func (s *Session) GuildReads() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.reads
}

func (s *Session) Emojis(guild backend.ID) []backend.Emoji {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.emojis[guild])
}

func (s *Session) Members(channel backend.ID) backend.MemberList {
	s.mu.Lock()
	defer s.mu.Unlock()
	for guild, chs := range s.channels {
		for _, c := range chs {
			if c.ID == channel {
				if list, ok := s.groupMembers(c); ok {
					return list
				}
				list := s.members[guild]
				list.Rows = slices.Clone(list.Rows)
				if c.Kind == backend.KindThread {
					return threadMembers(list, s.messages[channel])
				}
				return list
			}
		}
	}
	return backend.MemberList{}
}

// threadMembers is of a server's list those who wrote in a thread.
func threadMembers(all backend.MemberList, msgs []backend.Message) backend.MemberList {
	var out backend.MemberList
	head := -1
	for _, row := range all.Rows {
		if row.Section != "" {
			row.Count, head = 0, len(out.Rows)
			out.Rows = append(out.Rows, row)
			continue
		}
		if head < 0 || !slices.ContainsFunc(msgs, func(m backend.Message) bool { return m.Author.ID == row.Member.User.ID }) {
			continue
		}
		out.Rows[head].Count++
		out.Rows = append(out.Rows, row)
		out.Total++
		if row.Member.Status != backend.StatusOffline {
			out.Online++
		}
	}
	out.Rows = slices.DeleteFunc(out.Rows, func(r backend.MemberRow) bool { return r.Section != "" && r.Count == 0 })
	return out
}

// Typed announces that who began typing in a channel.
func (s *Session) Typed(channel backend.ID, who backend.User) {
	s.emit(backend.TypingStarted{ChannelID: channel, User: who})
}

func (s *Session) Typing(ctx context.Context, channel backend.ID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.TypingCalls++
	return nil
}

// TypingCount is how often Typing was called.
func (s *Session) TypingCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.TypingCalls
}

func (s *Session) Subscribe(fn func(backend.Event)) func() {
	s.mu.Lock()
	defer s.mu.Unlock()
	k := s.nextSub
	s.nextSub++
	s.subs[k] = fn
	return func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		delete(s.subs, k)
	}
}

func (s *Session) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
	s.subs = map[int]func(backend.Event){}
	return nil
}

// Connector returns a backend.Connector that hands out s for the token
// want and refuses every other.
func Connector(s *Session, want string) backend.Connector {
	return func(ctx context.Context, token string) (backend.Session, error) {
		// Signing in again takes up the session signed out of.
		s.mu.Lock()
		s.closed = false
		s.mu.Unlock()
		if err := s.wait(ctx); err != nil {
			return nil, err
		}
		if token != want {
			return nil, backend.ErrBadToken
		}
		return s, nil
	}
}

// Saved are the messages kept for later, the reminders first.
func (s *Session) Saved(ctx context.Context) ([]backend.Saved, error) {
	if err := s.wait(ctx); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	// Not SendErr: the client reads these by itself as it signs in, and a
	// test that has a message fail would have this fail too, or not, by who
	// is first. Its notice then lies over the button that sends.
	out := slices.Clone(s.saved)
	slices.SortStableFunc(out, func(a, b backend.Saved) int {
		switch {
		case a.Due.IsZero() != b.Due.IsZero() && b.Due.IsZero():
			return -1
		case a.Due.IsZero() != b.Due.IsZero():
			return 1
		}
		return a.Due.Compare(b.Due)
	})
	return out, nil
}

func (s *Session) Save(ctx context.Context, channel, message backend.ID, due time.Time) (backend.Saved, error) {
	if err := s.wait(ctx); err != nil {
		return backend.Saved{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.SendErr != nil {
		return backend.Saved{}, s.SendErr
	}
	for _, m := range s.messages[channel] {
		if m.ID != message {
			continue
		}
		kept := backend.Saved{Message: m, At: s.now(), Due: due}
		kept.Message.GuildID = s.guildOfChannel(channel)
		s.saved = append(slices.DeleteFunc(s.saved, func(o backend.Saved) bool { return o.Message.ID == message }), kept)
		return kept, nil
	}
	return backend.Saved{}, errors.New("fake: unknown message")
}

func (s *Session) Unsave(ctx context.Context, channel, message backend.ID) error {
	if err := s.wait(ctx); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.SendErr != nil {
		return s.SendErr
	}
	s.saved = slices.DeleteFunc(s.saved, func(o backend.Saved) bool { return o.Message.ID == message })
	return nil
}

// guildOfChannel is the server a channel is in, or zero for a direct
// message; the caller holds the lock.
func (s *Session) guildOfChannel(channel backend.ID) backend.ID {
	for g, chs := range s.channels {
		for _, c := range chs {
			if c.ID == channel && g != backend.Home {
				return g
			}
		}
	}
	return 0
}

func (s *Session) Vote(ctx context.Context, channel, id backend.ID, answers []int) error {
	if err := s.wait(ctx); err != nil {
		return err
	}
	s.mu.Lock()
	if err := s.SendErr; err != nil {
		s.mu.Unlock()
		return err
	}
	var out backend.Message
	for i, m := range s.messages[channel] {
		if m.ID != id {
			continue
		}
		as := slices.Clone(m.Poll.Answers)
		for j := range as {
			if as[j].Me {
				as[j].Votes--
			}
			if as[j].Me = slices.Contains(answers, as[j].ID); as[j].Me {
				as[j].Votes++
			}
		}
		m.Poll.Answers = as
		s.messages[channel][i], out = m, m
	}
	s.mu.Unlock()
	if !out.ID.Valid() {
		return errors.New("fake: unknown message")
	}
	s.emit(backend.MessageUpdated{Message: out})
	return nil
}

func (s *Session) Schedule(ctx context.Context, channel backend.ID, content string, at time.Time) (backend.Scheduled, error) {
	if err := s.wait(ctx); err != nil {
		return backend.Scheduled{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.SendErr != nil {
		return backend.Scheduled{}, s.SendErr
	}
	s.nextID++
	it := backend.Scheduled{ID: s.nextID, ChannelID: channel, Content: content, At: at}
	s.scheduled = append(s.scheduled, it)
	return it, nil
}

func (s *Session) Scheduled(ctx context.Context) ([]backend.Scheduled, error) {
	if err := s.wait(ctx); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.SendErr != nil {
		return nil, s.SendErr
	}
	return slices.Clone(s.scheduled), nil
}

func (s *Session) Unschedule(ctx context.Context, id backend.ID) error {
	if err := s.wait(ctx); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.SendErr != nil {
		return s.SendErr
	}
	s.scheduled = slices.DeleteFunc(s.scheduled, func(o backend.Scheduled) bool { return o.ID == id })
	return nil
}

// SetOnboardingOf gives a guild its questions, and SetGuide its guide.
func (s *Session) SetOnboardingOf(guild backend.ID, o backend.Onboarding) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.onboarding == nil {
		s.onboarding = map[backend.ID]backend.Onboarding{}
	}
	s.onboarding[guild] = o
}

func (s *Session) SetGuide(guild backend.ID, g backend.Guide) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.guides == nil {
		s.guides = map[backend.ID]backend.Guide{}
	}
	s.guides[guild] = g
}

func (s *Session) Onboarding(ctx context.Context, guild backend.ID) (backend.Onboarding, error) {
	if err := s.wait(ctx); err != nil {
		return backend.Onboarding{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.SendErr != nil {
		return backend.Onboarding{}, s.SendErr
	}
	o := s.onboarding[guild]
	o.Chosen = slices.Clone(o.Chosen)
	return o, nil
}

func (s *Session) SetOnboarding(ctx context.Context, guild backend.ID, _ backend.Onboarding, chosen []backend.ID) error {
	if err := s.wait(ctx); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.SendErr != nil {
		return s.SendErr
	}
	o := s.onboarding[guild]
	o.Chosen = slices.Clone(chosen)
	s.onboarding[guild] = o
	return nil
}

func (s *Session) Guide(ctx context.Context, guild backend.ID) (backend.Guide, error) {
	if err := s.wait(ctx); err != nil {
		return backend.Guide{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.SendErr != nil {
		return backend.Guide{}, s.SendErr
	}
	return s.guides[guild], nil
}

func (s *Session) CreateGuild(ctx context.Context, name string, template backend.GuildTemplate) (backend.ID, error) {
	if err := s.wait(ctx); err != nil {
		return 0, err
	}
	s.mu.Lock()
	if err := s.SendErr; err != nil {
		s.mu.Unlock()
		return 0, err
	}
	s.nextID += 3
	guild, text, voice := s.nextID-2, s.nextID-1, s.nextID
	s.mu.Unlock()
	channels := []backend.Channel{{ID: text, Name: "general", Kind: backend.KindText}}
	if template != backend.TemplateBlank {
		channels = append(channels, backend.Channel{ID: voice, Name: "Lounge", Kind: backend.KindVoice})
	}
	s.AddGuild(backend.Guild{ID: guild, Name: name, Owned: true, May: backend.MayAll}, channels...)
	return guild, nil
}

// SetDiscover gives Discover the servers of a category.
func (s *Session) SetDiscover(c backend.DiscoverCategory, list ...backend.Discovered) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.discover == nil {
		s.discover = map[backend.DiscoverCategory][]backend.Discovered{}
	}
	s.discover[c] = list
}

// Invited tells of the first server for each invite but "gone".
func (s *Session) Invited(ctx context.Context, code string) (backend.Discovered, error) {
	if code == "gone" {
		return backend.Discovered{}, s.wait(ctx)
	}
	s.mu.Lock()
	var guild backend.ID
	if len(s.guilds) > 0 {
		guild = s.guilds[0].ID
	}
	s.mu.Unlock()
	d, err := s.GuildCard(ctx, guild)
	d.Discoverable = true
	return d, err
}

// GuildCard tells of a server the account is in, or of one that Discover
// lists.
func (s *Session) GuildCard(ctx context.Context, guild backend.ID) (backend.Discovered, error) {
	if err := s.wait(ctx); err != nil {
		return backend.Discovered{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.SendErr != nil {
		return backend.Discovered{}, s.SendErr
	}
	for _, list := range s.discover {
		for _, d := range list {
			if d.ID == guild {
				return d, nil
			}
		}
	}
	for _, g := range s.guilds {
		if g.ID == guild {
			if p := s.server(guild).admin.profile; p != nil {
				return backend.Discovered{ID: g.ID, Name: g.Name, IconURL: g.IconURL, Description: p.Description, Online: 3, Members: 5,
					Color: p.Color, Private: p.Private, Traits: p.Traits}, nil
			}
			return backend.Discovered{ID: g.ID, Name: g.Name, IconURL: g.IconURL, BannerURL: g.BannerURL,
				Description: "A quiet place by the lake.", Online: 3, Members: 5, Tag: "TEA", TagBadge: "demo:sunset", Discoverable: true,
				Traits: []backend.Trait{{Emoji: "\U0001F375", Label: "Tea"}, {Emoji: "\U0001F91D", Label: "Friendly"}, {Label: "Slow"}}}, nil
		}
	}
	return backend.Discovered{}, errors.New("fake: unknown server")
}

// StickerSource knows stickers as EmojiSource does emoji.
func (s *Session) StickerSource(ctx context.Context, sticker backend.ID) (backend.StickerHome, error) {
	place, _, err := s.EmojiSource(ctx, sticker)
	out := backend.StickerHome{Place: place}
	if place.ID.Valid() {
		out.Others = []backend.Sticker{{ID: 9101, Name: "sunset", URL: "demo:sunset"}, {ID: 9102, Name: "forest", URL: "demo:forest"}}
	}
	return out, err
}

// EmojiSource knows the emoji of the first server Discover has: any of
// more than 9000.
func (s *Session) EmojiSource(ctx context.Context, emoji backend.ID) (backend.Discovered, []backend.Emoji, error) {
	if err := s.wait(ctx); err != nil {
		return backend.Discovered{}, nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if all := s.discover[backend.DiscoverHome]; len(all) > 0 && emoji > 9000 {
		return all[0], nil, nil
	}
	return backend.Discovered{}, nil, nil
}

func (s *Session) Discover(ctx context.Context, q backend.DiscoverQuery) (backend.DiscoverFound, error) {
	if err := s.wait(ctx); err != nil {
		return backend.DiscoverFound{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.SendErr != nil {
		return backend.DiscoverFound{}, s.SendErr
	}
	all, size := s.discover[q.Category], backend.DiscoverFeatured
	var kinds []backend.DiscoverKind
	if q.Search != "" {
		all, size = nil, backend.DiscoverPage
		names := map[backend.DiscoverCategory]string{backend.DiscoverGaming: "Gaming", backend.DiscoverMusic: "Music", backend.DiscoverEntertainment: "Entertainment",
			backend.DiscoverScience: "Science & Tech", backend.DiscoverEducation: "Education"}
		// A search looks through every category, and lists a server once.
		seen := map[backend.ID]bool{}
		for _, c := range slices.Sorted(maps.Keys(s.discover)) {
			count := 0
			for _, d := range s.discover[c] {
				text := strings.ToLower(d.Name + " " + d.Description)
				if !strings.Contains(text, strings.ToLower(q.Search)) {
					continue
				}
				count++
				if !seen[d.ID] && (q.Category == backend.DiscoverHome || q.Category == c) {
					seen[d.ID] = true
					all = append(all, d)
				}
			}
			if count > 0 && names[c] != "" {
				kinds = append(kinds, backend.DiscoverKind{Category: c, Name: names[c], Count: count})
			}
		}
		kinds = append([]backend.DiscoverKind{{Name: "All", Count: len(all)}}, kinds...)
	}
	from := min(q.Offset, len(all))
	return backend.DiscoverFound{Servers: slices.Clone(all[from:min(from+size, len(all))]), Total: len(all), Kinds: kinds}, nil
}

func (s *Session) Arrange(ctx context.Context, entries []backend.RailEntry) error {
	if err := s.wait(ctx); err != nil {
		return err
	}
	s.mu.Lock()
	if err := s.SendErr; err != nil {
		s.mu.Unlock()
		return err
	}
	var placed []backend.Guild
	for _, e := range entries {
		for _, id := range e.Guilds {
			if i := slices.IndexFunc(s.guilds, func(g backend.Guild) bool { return g.ID == id }); i >= 0 {
				g := s.guilds[i]
				g.Folder = e.Folder
				placed = append(placed, g)
			}
		}
	}
	// One the entries leave out stays, after the others.
	for _, g := range s.guilds {
		if !slices.ContainsFunc(placed, func(p backend.Guild) bool { return p.ID == g.ID }) {
			placed = append(placed, g)
		}
	}
	s.guilds = placed
	s.mu.Unlock()
	s.emit(backend.GuildsChanged{})
	return nil
}

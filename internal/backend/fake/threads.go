package fake

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// AddThread adds a thread to a channel. The account is in it if
// t.Channel.Joined.
func (s *Session) AddThread(parent backend.ID, t backend.Thread) backend.ID {
	s.mu.Lock()
	t.Channel.Kind, t.Channel.ParentID = backend.KindThread, parent
	if !t.Channel.ID.Valid() {
		s.nextID++
		t.Channel.ID = s.nextID
	}
	for guild, chs := range s.channels {
		if i := slices.IndexFunc(chs, func(c backend.Channel) bool { return c.ID == parent }); i >= 0 {
			t.Channel.Post = chs[i].Kind == backend.KindForum
			t.Channel.GuildID = guild
			s.channels[guild] = append(chs, t.Channel)
		}
	}
	if s.threads == nil {
		s.threads = map[backend.ID]backend.Thread{}
	}
	s.threads[t.Channel.ID] = t
	s.mu.Unlock()
	s.emit(backend.GuildsChanged{})
	return t.Channel.ID
}

// SetTags gives a forum its tags.
func (s *Session) SetTags(forum backend.ID, tags ...backend.Tag) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.tags == nil {
		s.tags = map[backend.ID][]backend.Tag{}
	}
	s.tags[forum] = tags
}

func (s *Session) Tags(forum backend.ID) []backend.Tag {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.tags[forum])
}

// SetForumLook says how a forum asks for its posts to be shown.
func (s *Session) SetForumLook(forum backend.ID, look backend.ForumLook) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.looks == nil {
		s.looks = map[backend.ID]backend.ForumLook{}
	}
	s.looks[forum] = look
}

func (s *Session) ForumLook(forum backend.ID) backend.ForumLook {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.looks[forum]
}

// asked reports whether a thread is one that is asked for.
func (s *Session) asked(t backend.Thread, channel backend.ID, ask backend.ThreadAsk) bool {
	if t.Channel.ParentID != channel || t.Archived != ask.Archived ||
		!strings.Contains(strings.ToLower(t.Channel.Name), strings.ToLower(ask.Name)) {
		return false
	}
	carried := 0
	for _, tag := range s.tags[channel] {
		if slices.Contains(ask.Tags, tag.ID) && slices.Contains(t.Tags, tag.Name) {
			carried++
		}
	}
	return len(ask.Tags) == 0 || carried == len(ask.Tags) || carried > 0 && !ask.AllTags
}

func (s *Session) Threads(ctx context.Context, channel backend.ID, ask backend.ThreadAsk) (backend.ThreadPage, error) {
	if err := s.wait(ctx); err != nil {
		return backend.ThreadPage{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.SendErr != nil {
		return backend.ThreadPage{}, s.SendErr
	}
	var out []backend.Thread
	for _, t := range s.threads {
		if !s.asked(t, channel, ask) {
			continue
		}
		msgs := s.messages[t.Channel.ID]
		t.Messages = max(t.Messages, len(msgs))
		if len(msgs) > 0 {
			t.First, t.Latest, t.Last = msgs[0], msgs[len(msgs)-1], msgs[len(msgs)-1].Time
			t.Owner = msgs[0].Author
		}
		t.People = nil
		for _, m := range msgs {
			if !slices.ContainsFunc(t.People, func(u backend.User) bool { return u.ID == m.Author.ID }) {
				t.People = append(t.People, m.Author)
			}
		}
		t.Members = len(t.People)
		out = append(out, t)
	}
	slices.SortFunc(out, func(a, b backend.Thread) int {
		if ask.ByDate {
			return cmp.Compare(b.Channel.ID, a.Channel.ID)
		}
		return cmp.Or(b.Last.Compare(a.Last), cmp.Compare(b.Channel.ID, a.Channel.ID))
	})
	from := min(ask.Offset, len(out))
	to := min(from+backend.ThreadPageSize, len(out))
	return backend.ThreadPage{Threads: out[from:to], More: to < len(out)}, nil
}

func (s *Session) Thread(id backend.ID) (backend.Channel, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.threads[id]
	return t.Channel, ok
}

func (s *Session) ShowThread(id backend.ID) bool {
	return s.setThread(id, func(c *backend.Channel) {}) == nil
}

// setThread changes a thread and lists it from now on.
func (s *Session) setThread(id backend.ID, change func(*backend.Channel)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.threads[id]
	if !ok {
		return errors.New("fake: unknown thread")
	}
	change(&t.Channel)
	s.threads[id] = t
	if s.shown == nil {
		s.shown = map[backend.ID]bool{}
	}
	s.shown[id] = true
	chs := s.channels[t.Channel.GuildID]
	for i := range chs {
		if chs[i].ID == id {
			chs[i] = t.Channel
		}
	}
	return nil
}

func (s *Session) StartThread(ctx context.Context, channel backend.ID, n backend.NewThread) (backend.ID, error) {
	if err := s.wait(ctx); err != nil {
		return 0, err
	}
	s.mu.Lock()
	err := s.SendErr
	t := backend.Thread{Channel: backend.Channel{ID: n.From, Name: n.Name, Joined: true}, Last: s.now()}
	for _, tag := range s.tags[channel] {
		if slices.Contains(n.Tags, tag.ID) {
			t.Tags = append(t.Tags, tag.Name)
		}
	}
	s.mu.Unlock()
	if err != nil {
		return 0, err
	}
	id := s.AddThread(channel, t)
	if !n.From.Valid() {
		s.Seed(id, backend.Message{Author: s.me, Content: n.Content})
		return id, nil
	}
	s.mu.Lock()
	var from *backend.Message
	for i, m := range s.messages[channel] {
		if m.ID == n.From {
			m.Thread = backend.ThreadRef{ID: id, Name: n.Name}
			s.messages[channel][i] = m
			from = &m
		}
	}
	s.mu.Unlock()
	if from != nil {
		s.emit(backend.MessageUpdated{Message: *from})
	}
	return id, nil
}

// Follow notes that a channel is followed into another.
func (s *Session) Follow(ctx context.Context, channel, target backend.ID) error {
	if err := s.wait(ctx); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.followed == nil {
		s.followed = map[backend.ID]backend.ID{}
	}
	s.followed[channel] = target
	return nil
}

// Followed is the channel another was followed into, or 0.
func (s *Session) Followed(channel backend.ID) backend.ID {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.followed[channel]
}

func (s *Session) CloseThread(ctx context.Context, id backend.ID) error {
	if err := s.wait(ctx); err != nil {
		return err
	}
	s.mu.Lock()
	s.shown[id] = false
	t := s.threads[id]
	t.Archived = true
	s.threads[id] = t
	s.mu.Unlock()
	s.emit(backend.GuildsChanged{})
	return nil
}

func (s *Session) LockThread(ctx context.Context, id backend.ID, lock bool) error {
	if err := s.wait(ctx); err != nil {
		return err
	}
	if err := s.setThread(id, func(c *backend.Channel) { c.Locked = lock }); err != nil {
		return err
	}
	s.emit(backend.GuildsChanged{})
	return nil
}

func (s *Session) JoinThread(ctx context.Context, id backend.ID, join bool) error {
	if err := s.wait(ctx); err != nil {
		return err
	}
	if err := s.setThread(id, func(c *backend.Channel) { c.Joined = join }); err != nil {
		return err
	}
	s.mu.Lock()
	s.shown[id] = join
	s.mu.Unlock()
	s.emit(backend.GuildsChanged{})
	return nil
}

func (s *Session) ThreadNews(thread backend.ID) (backend.ThreadNews, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.threads[thread]
	if !ok {
		return backend.ThreadNews{}, false
	}
	msgs := s.messages[thread]
	out := backend.ThreadNews{Count: max(t.Messages, len(msgs)), Archived: t.Archived, Time: t.Last}
	if len(msgs) > 0 {
		out.Last, out.Time = msgs[len(msgs)-1], msgs[len(msgs)-1].Time
	}
	return out, true
}

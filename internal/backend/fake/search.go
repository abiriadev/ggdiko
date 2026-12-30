package fake

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"github.com/abiriadev/ggdiko/internal/backend"
)

func (s *Session) Search(ctx context.Context, q backend.SearchQuery) (backend.SearchPage, error) {
	if err := s.wait(ctx); err != nil {
		return backend.SearchPage{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.SendErr != nil {
		return backend.SearchPage{}, s.SendErr
	}
	var found []backend.Message
	for _, c := range s.channels[q.Guild] {
		if q.Channel.Valid() && c.ID != q.Channel {
			continue
		}
		for _, m := range s.messages[c.ID] {
			if matches(m, q) {
				found = append(found, m)
			}
		}
	}
	slices.SortFunc(found, func(a, b backend.Message) int {
		if q.Order == backend.SearchOldest {
			return cmp.Compare(a.ID, b.ID)
		}
		return cmp.Compare(b.ID, a.ID)
	})
	from := min(q.Offset, len(found))
	return backend.SearchPage{
		Messages: found[from:min(from+backend.SearchPageSize, len(found))],
		Total:    len(found),
	}, nil
}

func matches(m backend.Message, q backend.SearchQuery) bool {
	has := true
	switch q.Has {
	case "":
	case "image":
		has = slices.ContainsFunc(m.Attachments, func(a backend.Attachment) bool { return a.Picture.URL != "" && !a.Video })
	case "file":
		has = len(m.Attachments) > 0
	case "embed":
		has = len(m.Embeds) > 0
	case "link":
		has = strings.Contains(m.Content, "https://")
	default:
		has = false
	}
	mentioned := !q.Mentions.Valid() || slices.ContainsFunc(m.Mentions, func(mn backend.Mention) bool {
		return mn.Kind == backend.MentionUser && mn.ID == q.Mentions
	})
	return has && mentioned && (!q.Author.Valid() || m.Author.ID == q.Author) &&
		strings.Contains(strings.ToLower(m.Content), strings.ToLower(q.Content))
}

func (s *Session) ChannelName(id backend.ID) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, chs := range s.channels {
		for _, c := range chs {
			if c.ID == id {
				return c.Name
			}
		}
	}
	return ""
}

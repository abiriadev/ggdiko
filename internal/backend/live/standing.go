package live

import (
	"context"
	"encoding/json"
	"log/slog"
	"sync"

	"github.com/diamondburned/arikawa/v3/api"
	"github.com/diamondburned/arikawa/v3/discord"
	"github.com/diamondburned/arikawa/v3/utils/httputil"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// standBook is what the library leaves out of how the account stands with
// others: whom it ignores, and the nicknames it gave, whose changes the
// library has no event for.
type standBook struct {
	mu      sync.Mutex
	nicks   map[discord.UserID]string
	ignored map[discord.UserID]bool
}

// standMark is what Discord says of one of them.
type standMark struct {
	ID       discord.UserID `json:"id"`
	Nickname string         `json:"nickname"`
	Ignored  bool           `json:"user_ignored"`
}

func (b *standBook) note(marks ...standMark) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.nicks == nil {
		b.nicks, b.ignored = map[discord.UserID]string{}, map[discord.UserID]bool{}
	}
	for _, m := range marks {
		b.nicks[m.ID], b.ignored[m.ID] = m.Nickname, m.Ignored
	}
}

// noteReady takes them from what the session begins with.
func (b *standBook) noteReady(ready []byte) {
	var in struct {
		All []standMark `json:"relationships"`
	}
	if err := json.Unmarshal(ready, &in); err != nil {
		slog.Warn("relationships at sign-in", "err", err)
		return
	}
	b.mu.Lock()
	b.nicks, b.ignored = nil, nil
	b.mu.Unlock()
	b.note(in.All...)
}

func (b *standBook) nick(id discord.UserID) string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.nicks[id]
}

func (b *standBook) ignores(id discord.UserID) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.ignored[id]
}

// unheard is whether the account chose not to hear from another.
func (s *Session) unheard(id discord.UserID) bool {
	return s.state.UserIsBlocked(id) || s.stand.ignores(id)
}

func (s *Session) SetFriendNickname(ctx context.Context, user backend.ID, name string) error {
	var nick *string
	if name != "" {
		nick = &name
	}
	return s.state.Client.WithContext(ctx).FastRequest("PATCH", api.EndpointMe+"/relationships/"+user.String(),
		httputil.WithJSONBody(map[string]any{"nickname": nick}))
}

func (s *Session) SetIgnored(ctx context.Context, user backend.ID, on bool) error {
	method := "PUT"
	if !on {
		method = "DELETE"
	}
	if err := s.state.Client.WithContext(ctx).FastRequest(method, api.EndpointMe+"/relationships/"+user.String()+"/ignore",
		from(`{"location":"User Profile"}`)); err != nil {
		return err
	}
	// The web client takes the answer for it too.
	id := discord.UserID(user)
	s.stand.note(standMark{ID: id, Nickname: s.stand.nick(id), Ignored: on})
	s.emit(backend.RelationsChanged{})
	return nil
}

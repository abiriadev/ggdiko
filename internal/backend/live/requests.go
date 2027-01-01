package live

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/diamondburned/arikawa/v3/api"
	"github.com/diamondburned/arikawa/v3/discord"
	"github.com/diamondburned/arikawa/v3/gateway"
	"github.com/diamondburned/arikawa/v3/utils/ws"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// requestBook is which direct messages are only asked for, which the
// library leaves out of a channel.
type requestBook struct {
	mu sync.Mutex
	in map[discord.ChannelID]requestMark
	// asked is when those asked that were, whether or not they still do.
	asked map[discord.ChannelID]time.Time
}

// requestMark is what a channel says about it.
type requestMark struct {
	ID      discord.ChannelID `json:"id"`
	Request bool              `json:"is_message_request"`
	Spam    bool              `json:"is_spam"`
	Since   discord.Timestamp `json:"is_message_request_timestamp"`
}

func (b *requestBook) note(marks ...requestMark) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, m := range marks {
		if m.Since.IsValid() {
			if b.asked == nil {
				b.asked = map[discord.ChannelID]time.Time{}
			}
			b.asked[m.ID] = m.Since.Time()
		}
		if m.Request || m.Spam {
			if b.in == nil {
				b.in = map[discord.ChannelID]requestMark{}
			}
			b.in[m.ID] = m
		} else {
			delete(b.in, m.ID)
		}
	}
}

// noteReady takes them from what the session begins with.
func (b *requestBook) noteReady(ready []byte) {
	var in struct {
		Channels []requestMark `json:"private_channels"`
	}
	if err := json.Unmarshal(ready, &in); err != nil {
		slog.Warn("message requests at sign-in", "err", err)
		return
	}
	b.mu.Lock()
	b.in = nil
	b.mu.Unlock()
	b.note(in.Channels...)
}

// since is when a channel was asked for, as an ID of that time, or zero.
func (b *requestBook) since(id discord.ChannelID) discord.Snowflake {
	b.mu.Lock()
	defer b.mu.Unlock()
	if at, ok := b.asked[id]; ok {
		return discord.NewSnowflake(at)
	}
	return 0
}

// of tells whether a channel is asked for, and whether it is spam.
func (b *requestBook) of(id discord.ChannelID) (asked, spam bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	m, ok := b.in[id]
	return ok, m.Spam
}

// channelOp is a channel made or changed, as Discord wrote it, or how the
// account stands with another, which the library has no event for.
type channelOp struct {
	kind ws.EventType
	raw  []byte
}

func (*channelOp) Op() ws.OpCode             { return 0 }
func (o *channelOp) EventType() ws.EventType { return o.kind }

func (o *channelOp) UnmarshalJSON(b []byte) error {
	o.raw = append([]byte(nil), b...)
	return nil
}

// requestConn is a connection to the gateway that notes the requests in
// passing, before anything else hears of the channel.
type requestConn struct {
	ws.Connection
	book  *requestBook
	stand *standBook
	// left is closed once nobody reads what the last dialing gave.
	left chan struct{}
}

// withChannelOps are the events a gateway knows, with those of channels
// and relationships as they came.
func withChannelOps(known ws.OpUnmarshalers) ws.OpUnmarshalers {
	out := ws.NewOpUnmarshalers()
	known.Each(func(_ ws.OpCode, _ ws.EventType, fn ws.OpFunc) bool {
		out.Add(fn)
		return false
	})
	for _, kind := range []ws.EventType{"CHANNEL_CREATE", "CHANNEL_UPDATE", "RELATIONSHIP_ADD", "RELATIONSHIP_UPDATE", "RELATIONSHIP_REMOVE"} {
		out.Add(func() ws.Event { return &channelOp{kind: kind} })
	}
	return out
}

func (c *requestConn) Dial(ctx context.Context, addr string) (<-chan ws.Op, error) {
	c.leave()
	in, err := c.Connection.Dial(ctx, addr)
	if err != nil {
		return nil, err
	}
	out, left := make(chan ws.Op), make(chan struct{})
	c.left = left
	go func() {
		defer close(out)
		for op := range in {
			if ch, ok := op.Data.(*channelOp); ok {
				op.Data = c.read(ch)
			}
			select {
			case out <- op:
			case <-left:
				for range in { // so that the reader comes to its end
				}
				return
			}
		}
	}()
	return out, nil
}

func (c *requestConn) Close(gracefully bool) error {
	c.leave()
	return c.Connection.Close(gracefully)
}

func (c *requestConn) leave() {
	if c.left != nil {
		close(c.left)
		c.left = nil
	}
}

// read is the event as the library has it.
func (c *requestConn) read(op *channelOp) ws.Event {
	var ev ws.Event = op
	switch op.kind {
	case "CHANNEL_CREATE":
		ev = new(gateway.ChannelCreateEvent)
	case "CHANNEL_UPDATE":
		ev = new(gateway.ChannelUpdateEvent)
	case "RELATIONSHIP_ADD":
		ev = new(gateway.RelationshipAddEvent)
	case "RELATIONSHIP_REMOVE":
		ev = new(gateway.RelationshipRemoveEvent)
	}
	if err := json.Unmarshal(op.raw, ev); err != nil {
		return &ws.BackgroundErrorEvent{Err: err}
	}
	if strings.HasPrefix(string(op.kind), "RELATIONSHIP") {
		var mark standMark
		if err := json.Unmarshal(op.raw, &mark); err == nil && mark.ID.IsValid() {
			c.stand.note(mark)
		}
		return ev
	}
	var mark requestMark
	if err := json.Unmarshal(op.raw, &mark); err == nil {
		c.book.note(mark)
	}
	return ev
}

func (s *Session) Requests() []backend.Channel {
	_, asked := s.privateChannels()
	return asked
}

func (s *Session) RequestPreviews(ctx context.Context, channels []backend.ID) (map[backend.ID]backend.Message, error) {
	out := map[backend.ID]backend.Message{}
	// As many at once as the web client asks for.
	for len(channels) > 0 {
		n := min(len(channels), 25)
		q := url.Values{}
		for _, id := range channels[:n] {
			q.Add("channel_ids", id.String())
		}
		channels = channels[n:]
		var got []struct {
			ID      discord.ChannelID `json:"channel_id"`
			Preview *discord.Message  `json:"message_preview"`
		}
		if err := s.ask(ctx, &got, "GET", api.EndpointMe+"/message-requests/supplemental-data?"+q.Encode(), nil); err != nil {
			return out, err
		}
		for _, g := range got {
			if g.Preview != nil {
				g.Preview.ChannelID = g.ID
				out[backend.ID(g.ID)] = s.message(*g.Preview)
			}
		}
	}
	return out, nil
}

func (s *Session) AnswerRequest(ctx context.Context, channel backend.ID, accept bool) error {
	path := api.EndpointChannels + channel.String() + "/recipients/@me"
	if !accept {
		return s.ask(ctx, nil, "DELETE", path, nil)
	}
	if err := s.ask(ctx, nil, "PUT", path, map[string]any{"consent_status": 2}); err != nil {
		return err
	}
	// Discord says so itself as well, a little later.
	s.requests.note(requestMark{ID: discord.ChannelID(channel)})
	s.emit(backend.GuildsChanged{})
	return nil
}

func (s *Session) LastActivity(channel backend.ID) time.Time {
	c, err := s.state.Cabinet.Channel(discord.ChannelID(channel))
	if err != nil {
		return time.Time{}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.lastIn(*c).Time()
}

func (s *Session) LeaveGroups(ctx context.Context, groups []backend.ID) error {
	ids := make([]string, len(groups))
	for i, id := range groups {
		ids[i] = id.String()
	}
	return s.ask(ctx, nil, "POST", api.EndpointMe+"/channels/bulk-leave", map[string]any{"channel_ids": ids})
}

package app

import (
	"context"
	"image/color"
	"slices"
	"time"

	"github.com/ironpark/ggui"

	"github.com/abiriadev/ggdiko/internal/backend"
)

const (
	// maxJumpPages is how many pages of history a jump loads on its way
	// to an old message before it gives up.
	maxJumpPages = 20
	// jumpMark is how long the message jumped to stays marked.
	jumpMark = 2 * time.Second
)

// jump is a request to bring a message into view. N tells apart two jumps
// to the same message.
type jump struct {
	ID backend.ID
	N  int
}

// JumpTo brings a message of the shown channel into view and marks it for
// a moment. History is loaded back to it if need be, so that the list has
// no gap between it and the latest message.
func (m *Model) JumpTo(u ggui.UI, id backend.ID) {
	channel := u.Peek(m.Channel)
	if m.session == nil || !channel.Valid() || !id.Valid() {
		return
	}
	log := m.log(channel)
	u.Set(m.SendErr, "")
	log.want, log.wantPages = id, maxJumpPages
	m.seek(u, channel, log)
}

// topOfChannel stands for the first message of a channel, whichever it
// is: no message has so low an ID.
const topOfChannel backend.ID = 1

// JumpToTop brings the first message of the shown channel into view, as
// Discord's "Jump To Top" of a thread does, loading its history back.
func (m *Model) JumpToTop(u ggui.UI) { m.JumpTo(u, topOfChannel) }

// seek goes on with the jump a channel is in the middle of, if any: to
// the message if it is loaded, else to the page before the first.
func (m *Model) seek(u ggui.UI, channel backend.ID, log *channelLog) {
	if !log.want.Valid() {
		return
	}
	if u.Peek(m.Channel) != channel {
		// The reader has gone elsewhere.
		log.want = 0
		return
	}
	if log.want == topOfChannel {
		switch {
		case log.hist.Loading:
			// It goes on when the page arrives.
		case len(log.msgs) > 0 && (log.loaded && log.hist.AtStart || log.wantPages == 0):
			// The first there is, or the first loaded of a long history.
			log.want = 0
			m.reveal(u, log.msgs[0].ID)
		case log.wantPages == 0 || log.loaded && log.hist.AtStart:
			log.want = 0
		default:
			log.wantPages--
			m.load(u, channel)
		}
		return
	}
	found := slices.ContainsFunc(log.msgs, func(msg backend.Message) bool { return msg.ID == log.want })
	switch {
	case found:
		m.reveal(u, log.want)
		log.want = 0
	case log.hist.Loading:
		// It goes on when the page arrives.
	case log.loaded && (log.hist.AtStart || len(log.msgs) > 0 && log.msgs[0].ID < log.want):
		// IDs grow with time: the message would be among those loaded.
		log.want = 0
		u.Set(m.SendErr, "That message is no longer there.")
	case log.wantPages == 0:
		log.want = 0
		u.Set(m.SendErr, "That message is too far back to jump to.")
	default:
		log.wantPages--
		m.load(u, channel)
	}
}

// reveal scrolls to a loaded message and marks it for a moment.
func (m *Model) reveal(u ggui.UI, id backend.ID) {
	next := jump{ID: id, N: u.Peek(m.Jumped).N + 1}
	u.Set(m.Jumped, next)
	u.Set(m.Marked, id)
	if m.flash != nil {
		m.flash.on(u)
	}
	port := m.port
	after := func(d time.Duration, act ggui.Action) {
		u.Async(next, func(ctx context.Context, _ jump) (struct{}, error) {
			select {
			case <-time.After(d):
			case <-ctx.Done():
			}
			return struct{}{}, nil
		}, func(ggui.UI, struct{}, error) {
			port.Post(func(u ggui.UI) {
				if u.Peek(m.Jumped) == next {
					act(u)
				}
			})
		})
	}
	after(jumpMark, func(u ggui.UI) {
		if m.flash != nil {
			m.flash.off(u)
		}
	})
	after(jumpMark+flashOut, ggui.SetTo(m.Marked, backend.ID(0)))
}

// rowFill is what is behind a message's row: a tint while it is
// answered, or for as long as it mentions the account.
func rowFill(m *Model, msg backend.Message, hover ggui.Source[bool]) ggui.Source[color.Color] {
	return ggui.Derived(func(r ggui.Read) color.Color {
		over := r.Get(hover) || r.Get(m.OnMessage) == msg.ID
		switch {
		case r.Get(m.Replying).ID == msg.ID && over:
			return markedHovered
		case r.Get(m.Replying).ID == msg.ID:
			return markedFill
		case msg.MentionsMe && over:
			return mentionedHovered
		case msg.MentionsMe:
			return mentionedFill
		case over, r.Get(m.Editing).ID == msg.ID:
			return rowHover
		}
		return color.RGBA{}
	})
}

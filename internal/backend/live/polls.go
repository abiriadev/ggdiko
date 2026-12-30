package live

import (
	"context"
	"strconv"

	"github.com/diamondburned/arikawa/v3/api"
	"github.com/diamondburned/arikawa/v3/discord"
	"github.com/diamondburned/arikawa/v3/utils/httputil"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// poll converts a message's poll, if it has one.
func poll(p *discord.Poll) backend.Poll {
	if p == nil {
		return backend.Poll{}
	}
	out := backend.Poll{Question: p.Question.Text, Multi: p.AllowMultiselect, Answers: make([]backend.PollAnswer, len(p.Answers))}
	if p.Expiry.IsValid() {
		out.Ends = p.Expiry.Time()
	}
	for i, a := range p.Answers {
		out.Answers[i] = backend.PollAnswer{ID: a.AnswerID, Text: a.PollMedia.Text}
		if e := a.PollMedia.Emoji; e != nil {
			out.Answers[i].Emoji = backend.Emoji{ID: backend.ID(e.ID), Name: e.Name, Animated: e.Animated}
		}
	}
	if r := p.Results; r != nil {
		out.Closed = r.IsFinalized
		for _, c := range r.AnswerCounts {
			for i := range out.Answers {
				if out.Answers[i].ID == c.ID {
					out.Answers[i].Votes, out.Answers[i].Me = c.Count, c.MeVoted
				}
			}
		}
	}
	return out
}

func (s *Session) sendPoll(ctx context.Context, channel backend.ID, out backend.Outgoing) (*discord.Message, error) {
	answers := make([]map[string]any, len(out.Poll.Answers))
	for i, a := range out.Poll.Answers {
		media := map[string]any{"text": a.Text}
		switch {
		case a.Emoji.ID.Valid():
			media["emoji"] = map[string]any{"id": a.Emoji.ID.String(), "name": a.Emoji.Name}
		case a.Emoji.Name != "":
			media["emoji"] = map[string]any{"name": a.Emoji.Name}
		}
		answers[i] = map[string]any{"poll_media": media}
	}
	body := map[string]any{"content": out.Content, "nonce": out.Nonce, "tts": false, "flags": 0, "poll": map[string]any{
		"question": map[string]any{"text": out.Poll.Question}, "answers": answers,
		"allow_multiselect": out.Poll.Multi, "duration": out.Poll.Hours, "layout_type": 1,
	}}
	var msg discord.Message
	err := s.state.Client.WithContext(ctx).RequestJSON(&msg, "POST", api.EndpointChannels+channel.String()+"/messages", httputil.WithJSONBody(body))
	return &msg, err
}

func (s *Session) Vote(ctx context.Context, channel, message backend.ID, answers []int) error {
	ids := make([]string, len(answers))
	for i, a := range answers {
		ids[i] = strconv.Itoa(a)
	}
	client := s.state.Client.WithContext(ctx)
	err := client.FastRequest("PUT", api.EndpointChannels+channel.String()+"/polls/"+message.String()+"/answers/@me",
		httputil.WithJSONBody(map[string]any{"answer_ids": ids}))
	if err != nil {
		return err
	}
	// The votes as Discord counts them now: the message is asked for
	// again, the library not hearing of votes as they are cast.
	var around []discord.Message
	if err := client.RequestJSON(&around, "GET", api.EndpointChannels+channel.String()+"/messages?limit=1&around="+message.String()); err != nil {
		return nil
	}
	for _, msg := range around {
		if backend.ID(msg.ID) == message {
			s.emit(backend.MessageUpdated{Message: s.message(msg)})
		}
	}
	return nil
}

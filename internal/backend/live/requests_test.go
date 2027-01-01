package live

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// A direct message that is only asked for is among the requests until it is
// taken up.
func TestMessageRequests(t *testing.T) {
	who := func(id, name string) map[string]any { return map[string]any{"id": id, "username": name} }
	m, s := connectTweaked(t, func(ready map[string]any) {
		ready["private_channels"] = append(ready["private_channels"].([]any),
			map[string]any{"id": "3100", "type": 1, "last_message_id": "40", "is_message_request": true, "recipients": []any{who("110", "sorrel")}},
			map[string]any{"id": "3101", "type": 1, "last_message_id": "41", "is_message_request": true, "is_spam": true, "recipients": []any{who("111", "basil")}})
	})
	var body map[string]any
	m.handle("PUT /api/v9/channels/3100/recipients/@me", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&body)
		w.WriteHeader(http.StatusNoContent)
	})
	ids := func(cs []backend.Channel) (out []backend.ID) {
		for _, c := range cs {
			out = append(out, c.ID)
		}
		return out
	}
	until := func(what string, want []backend.ID) {
		t.Helper()
		for range 250 {
			if slices.Equal(ids(s.Requests()), want) {
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Errorf("%s: the requests are %v, want %v", what, ids(s.Requests()), want)
	}
	until("at first", []backend.ID{3101, 3100})
	if slices.Contains(ids(s.Channels(backend.Home)), 3100) || !s.Requests()[0].Spam {
		t.Errorf("the conversations are %+v", s.Channels(backend.Home))
	}
	m.dispatch("CHANNEL_CREATE", map[string]any{"id": "3102", "type": 1, "last_message_id": "42", "is_message_request": true, "recipients": []any{who("112", "fennel")}})
	until("one more", []backend.ID{3102, 3101, 3100})
	if err := s.AnswerRequest(context.Background(), 3100, true); err != nil || body["consent_status"] != 2.0 {
		t.Errorf("accepting: %v, sent %v", err, body)
	}
	until("one taken up", []backend.ID{3102, 3101})
	m.dispatch("CHANNEL_UPDATE", map[string]any{"id": "3102", "type": 1, "last_message_id": "42", "recipients": []any{who("112", "fennel")}})
	until("one taken up elsewhere", []backend.ID{3101})
	if got := ids(s.Channels(backend.Home)); !slices.Contains(got, 3100) || !slices.Contains(got, 3102) {
		t.Errorf("the conversations are %v", got)
	}
}

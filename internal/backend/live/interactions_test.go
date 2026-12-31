package live

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/diamondburned/arikawa/v3/discord"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// botMessage is a message as a bot sends it, with components.
func botMessage(components string) map[string]any {
	var list any
	if err := json.Unmarshal([]byte(components), &list); err != nil {
		panic(err)
	}
	return map[string]any{
		"id": "5000", "channel_id": textID, "guild_id": guildID, "type": 20, "content": "", "flags": 1 << 15, "application_id": "900",
		"author": map[string]any{"id": "901", "username": "teabot", "bot": true}, "timestamp": "2026-12-27T00:00:00+00:00",
		"interaction": map[string]any{"id": "1", "type": 2, "name": "tea", "user": map[string]any{"id": "101", "username": "marlow"}},
		"components":  list,
	}
}

func TestComponents(t *testing.T) {
	m, s := connectMock(t)
	msg := heard[backend.MessageCreated](t, s, func() {
		m.dispatch("MESSAGE_CREATE", botMessage(`[
			{"type":17,"accent_color":255,"components":[
				{"type":9,"components":[{"type":10,"content":"hello <@&`+roleID+`>"}],"accessory":{"type":11,"media":{"url":"https://x/a.png","proxy_url":"https://p/a.png","width":10,"height":20,"content_type":"image/png"}}},
				{"type":14,"divider":true,"spacing":2},
				{"type":12,"items":[{"media":{"url":"https://x/b.png","width":1,"height":1,"content_type":"image/png"},"spoiler":true}]}]},
			{"type":1,"components":[
				{"type":2,"style":3,"label":"Go","custom_id":"go","emoji":{"id":null,"name":"x"}},
				{"type":2,"style":5,"label":"Site","url":"https://example.com"}]},
			{"type":1,"components":[{"type":3,"custom_id":"pick","min_values":0,"max_values":2,"options":[{"label":"A","value":"a","default":true},{"label":"B","value":"b"}]}]},
			{"type":1,"components":[{"type":8,"custom_id":"where","channel_types":[0]}]},
			{"type":99}]`))
	}).Message
	if msg.App != 900 || msg.Used.Command != "tea" || msg.Used.User.Username != "marlow" || msg.Text() != "hello <@&"+roleID+">" {
		t.Errorf("message = %+v", msg)
	}
	if name, _ := msg.MentionName(backend.MentionRole, 1<<62); name != "" || len(msg.Mentions) != 1 || msg.Mentions[0].Name != "maintainers" {
		t.Errorf("mentions = %+v", msg.Mentions)
	}
	c := msg.Components
	if len(c) != 5 || c[4].Kind != backend.ComponentUnknown {
		t.Fatalf("components = %+v", c)
	}
	card := c[0]
	if card.Color != 255 || len(card.Items) != 3 || card.Items[0].Side[0].Files[0].Picture != (backend.Picture{URL: "https://p/a.png", Width: 10, Height: 20}) ||
		!card.Items[1].Line || !card.Items[1].Wide || !card.Items[2].Files[0].Spoiler {
		t.Errorf("card = %+v", card)
	}
	if b := c[1].Items; b[0].Style != backend.ButtonSuccess || b[0].Emoji.Name != "x" || b[1].Style != backend.ButtonLink || b[1].URL != "https://example.com" {
		t.Errorf("buttons = %+v", b)
	}
	if f := c[2].Items[0].Field; f.Min != 0 || f.Max != 2 || !slices.Equal(f.Values, []string{"a"}) || len(f.Choices) != 2 {
		t.Errorf("menu = %+v", f)
	}
	if f := c[3].Items[0].Field; f.Kind != backend.FieldChannel || f.Min != 1 || f.Max != 1 || !slices.Equal(f.ChannelKinds, []backend.ChannelKind{backend.KindText}) {
		t.Errorf("channel menu = %+v", f)
	}
}

// interactions has the mock answer interactions with an event, and
// returns the way to the last one sent.
func interactions(m *mockDiscord, event string, extra map[string]any) func() map[string]any {
	last := make(chan map[string]any, 10)
	m.handle("POST /api/v9/interactions", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		last <- body
		w.WriteHeader(http.StatusNoContent)
		if event != "" {
			ev := map[string]any{"id": "77", "nonce": body["nonce"]}
			for k, v := range extra {
				ev[k] = v
			}
			if body["type"] == 4.0 {
				// As Discord does, before the completions.
				m.dispatch("INTERACTION_SUCCESS", map[string]any{"id": "77", "nonce": body["nonce"]})
			}
			m.dispatch(event, ev)
		}
	})
	return func() map[string]any { return <-last }
}

func TestInteract(t *testing.T) {
	ctx := context.Background()
	msg := backend.Message{ID: 5000, ChannelID: 1002, App: 900, Flags: 1 << 15}
	press := backend.Component{Kind: backend.ComponentButton, CustomID: "go"}
	t.Run("button", func(t *testing.T) {
		m, s := connectMock(t)
		last := interactions(m, "INTERACTION_SUCCESS", nil)
		if err := s.Interact(ctx, msg, press, nil); err != nil {
			t.Fatal(err)
		}
		got := last()
		data := got["data"].(map[string]any)
		if got["type"] != 3.0 || got["application_id"] != "900" || got["guild_id"] != guildID || got["channel_id"] != textID || got["message_id"] != "5000" ||
			got["message_flags"] != 32768.0 || got["session_id"] != "session" || data["component_type"] != 2.0 || data["custom_id"] != "go" {
			t.Errorf("sent %v", got)
		}
	})
	t.Run("menu", func(t *testing.T) {
		m, s := connectMock(t)
		last := interactions(m, "INTERACTION_SUCCESS", nil)
		menu := backend.Component{Kind: backend.ComponentSelect, CustomID: "who", Field: backend.Field{Kind: backend.FieldUser}}
		if err := s.Interact(ctx, msg, menu, []string{"101"}); err != nil {
			t.Fatal(err)
		}
		if data := last()["data"].(map[string]any); data["component_type"] != 5.0 || fmt.Sprint(data["values"]) != "[101]" {
			t.Errorf("sent %v", data)
		}
	})
	for reason, want := range map[int]error{1: backend.ErrInteraction, 2: backend.ErrNoAnswer, 14: backend.ErrActivity} {
		t.Run(fmt.Sprint("failure ", reason), func(t *testing.T) {
			m, s := connectMock(t)
			interactions(m, "INTERACTION_FAILURE", map[string]any{"reason_code": reason})
			if err := s.Interact(ctx, msg, press, nil); !errors.Is(err, want) {
				t.Errorf("err = %v, want %v", err, want)
			}
		})
	}
	t.Run("silence", func(t *testing.T) {
		m, s := connectMock(t)
		interactions(m, "", nil)
		answerWait = 50 * time.Millisecond
		defer func() { answerWait = 15 * time.Second }()
		if err := s.Interact(ctx, msg, press, nil); !errors.Is(err, backend.ErrNoAnswer) {
			t.Errorf("err = %v", err)
		}
	})
}

func TestForm(t *testing.T) {
	m, s := connectMock(t)
	last := interactions(m, "INTERACTION_SUCCESS", nil)
	var components any
	json.Unmarshal([]byte(`[
		{"type":1,"components":[{"type":4,"custom_id":"name","label":"Name","style":1,"required":true,"max_length":9}]},
		{"type":10,"content":"read me"},
		{"type":18,"label":"Pick","description":"some","component":{"type":3,"custom_id":"pick","required":true,"options":[{"label":"A","value":"a"}]}},
		{"type":18,"label":"Sure?","component":{"type":23,"custom_id":"sure"}},
		{"type":18,"label":"One","component":{"type":21,"custom_id":"one","options":[{"label":"A","value":"a"},{"label":"B","value":"b"}]}}]`), &components)
	f := heard[backend.FormOpened](t, s, func() {
		m.dispatch("INTERACTION_MODAL_CREATE", map[string]any{
			"id": "88", "nonce": "1", "channel_id": textID, "custom_id": "form", "title": "Hello",
			"application": map[string]any{"id": "900", "name": "teabot"}, "components": components,
		})
	}).Form
	if f.Title != "Hello" || f.App != "teabot" || len(f.Fields) != 5 || f.Fields[0].MaxLength != 9 || !f.Fields[0].Required ||
		f.Fields[1].Kind != backend.FieldNote || f.Fields[2].Label != "Pick" || f.Fields[2].Kind != backend.FieldChoice || f.Fields[3].Kind != backend.FieldBool {
		t.Fatalf("form = %+v", f)
	}
	if err := s.SubmitForm(context.Background(), f, backend.Answers{"name": {"Ann"}, "pick": {"a"}, "sure": {"true"}}); err != nil {
		t.Fatal(err)
	}
	got := last()
	raw, _ := json.Marshal(got["data"])
	want := `{"components":[{"components":[{"custom_id":"name","type":4,"value":"Ann"}],"type":1},` +
		`{"component":{"custom_id":"pick","type":3,"values":["a"]},"type":18},{"component":{"custom_id":"sure","type":23,"value":true},"type":18},` +
		`{"component":{"custom_id":"one","type":21,"value":null},"type":18}],"custom_id":"form","id":"88"}`
	if string(raw) != want || got["type"] != 5.0 || got["application_id"] != "900" {
		t.Errorf("sent %v\n%s", got["type"], raw)
	}
}

const testIndex = `{"applications":[{"id":"900","name":"teabot","icon":"abc"}],"application_commands":[
	{"id":"1","application_id":"900","type":1,"version":"5","name":"tea","description":"Make tea","options":[
		{"type":4,"name":"cups","description":"How many","required":true},{"type":3,"name":"kind","description":"Which","autocomplete":true},{"type":5,"name":"milk","description":"Milk"}]},
	{"id":"2","application_id":"900","type":1,"version":"5","name":"tag","description":"Tags","options":[
		{"type":1,"name":"list","description":"List them"},
		{"type":2,"name":"edit","description":"Edit","options":[{"type":1,"name":"add","description":"Add one","options":[{"type":3,"name":"name","description":"Its name","required":true}]}]}]},
	{"id":"3","application_id":"900","type":1,"version":"5","name":"ban","description":"Ban","default_member_permissions":"4"},
	{"id":"4","application_id":"900","type":1,"version":"5","name":"off","description":"Off","permissions":{"channels":{"1002":false}}},
	{"id":"5","application_id":"900","type":1,"version":"5","name":"dm","description":"Direct","contexts":[1]},
	{"id":"6","application_id":"900","type":3,"version":"5","name":"Report"}]}`

func commandSession(t *testing.T, event string, extra map[string]any) (backend.Session, func() map[string]any, *int) {
	m, s := connectTweaked(t, func(ready map[string]any) {
		ready["guilds"].([]any)[0].(map[string]any)["roles"].([]any)[0].(map[string]any)["permissions"] = fmt.Sprint(1<<10 | 1<<11 | 1<<31)
	})
	asked := 0
	m.handle("GET /api/v9/guilds/{id}/application-command-index", func(w http.ResponseWriter, _ *http.Request) {
		asked++
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(testIndex))
	})
	m.handle("GET /api/v9/users/@me/application-command-index", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, map[string]any{"applications": []any{}, "application_commands": []any{}})
	})
	return s, interactions(m, event, extra), &asked
}

func TestCommands(t *testing.T) {
	s, last, asked := commandSession(t, "INTERACTION_SUCCESS", nil)
	ctx := context.Background()
	list, err := s.Commands(ctx, 1002)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, c := range list {
		names = append(names, c.Name)
	}
	// Without the ones the account may not use here.
	if got := strings.Join(names, ","); got != "tea,tag list,tag edit add,Report" {
		t.Fatalf("commands = %s", got)
	}
	if list[2].OnMessage || !list[3].OnMessage {
		t.Error("which is run on a message is not known")
	}
	if c := list[0]; c.App != "teabot" || c.AppIconURL == "" || len(c.Fields) != 3 || c.Fields[0].Kind != backend.FieldInteger || !c.Fields[0].Required || !c.Fields[1].Complete {
		t.Errorf("tea = %+v", c)
	}
	if s.Commands(ctx, 1002); *asked != 1 {
		t.Errorf("asked %d times", *asked)
	}

	if err := s.RunCommand(ctx, 1002, list[0], backend.Answers{"cups": {"2"}, "milk": {"false"}}); err != nil {
		t.Fatal(err)
	}
	data := last()["data"].(map[string]any)
	options, _ := json.Marshal(data["options"])
	if string(options) != `[{"name":"cups","type":4,"value":2},{"name":"milk","type":5,"value":false}]` || data["id"] != "1" || data["version"] != "5" || data["name"] != "tea" {
		t.Errorf("sent %v, options %s", data, options)
	}
	if err := s.RunCommand(ctx, 1002, list[2], backend.Answers{"name": {"x"}}); err != nil {
		t.Fatal(err)
	}
	options, _ = json.Marshal(last()["data"].(map[string]any)["options"])
	if want := `[{"name":"edit","options":[{"name":"add","options":[{"name":"name","type":3,"value":"x"}],"type":1}],"type":2}]`; string(options) != want {
		t.Errorf("options = %s", options)
	}
	if err := s.RunOnMessage(ctx, backend.Message{ID: 77, ChannelID: 1002}, list[3]); err != nil {
		t.Fatal(err)
	}
	if data := last()["data"].(map[string]any); data["target_id"] != "77" || data["type"] != 3.0 || data["name"] != "Report" {
		t.Errorf("sent %v", data)
	}
	if err := s.RunCommand(ctx, 1002, list[0], backend.Answers{"cups": {"two"}}); err == nil || err.Error() != "cups: not a whole number" {
		t.Errorf("err = %v", err)
	}
}

func TestComplete(t *testing.T) {
	s, last, _ := commandSession(t, "APPLICATION_COMMAND_AUTOCOMPLETE_RESPONSE",
		map[string]any{"choices": []any{map[string]any{"name": "Green", "value": "g"}, map[string]any{"name": "Seven", "value": 7}}})
	ctx := context.Background()
	list, err := s.Commands(ctx, 1002)
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.Complete(ctx, 1002, list[0], backend.Answers{"kind": {"g"}, "cups": {"tw"}}, "kind")
	if err != nil || !slices.Equal(got, []backend.Choice{{Label: "Green", Value: "g"}, {Label: "Seven", Value: "7"}}) {
		t.Errorf("choices = %+v, %v", got, err)
	}
	body := last()
	options, _ := json.Marshal(body["data"].(map[string]any)["options"])
	if body["type"] != 4.0 || !strings.Contains(string(options), `{"focused":true,"name":"kind","type":3,"value":"g"}`) {
		t.Errorf("sent %v, options %s", body["type"], options)
	}
}

func TestListID(t *testing.T) {
	see := discord.PermissionViewChannel
	list := []discord.Overwrite{{ID: 30, Deny: see}, {ID: 20, Allow: see}, {ID: 40}, {ID: 10, Allow: see}}
	sorted := []discord.Overwrite{list[3], list[1], list[0]}
	if a, b := listID(list), listID(sorted); a != b || a == "everyone" {
		t.Errorf("list IDs %s and %s, want the same", a, b)
	}
	if got := listID(list[2:3]); got != "everyone" {
		t.Errorf("a channel all may see is %q", got)
	}
}

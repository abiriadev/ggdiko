package app

import (
	"slices"
	"testing"

	"github.com/ironpark/ggui"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/backend/fake"
)

func (h *harness) did(n int) fake.Interaction {
	h.t.Helper()
	h.wait("the interaction", func() bool { return len(h.s.Interactions()) >= n })
	return h.s.Interactions()[n-1]
}

func TestBotButtons(t *testing.T) {
	h := ready(t, desktop)
	h.open(fake.DemoBots)
	h.named("Join")
	h.see("used")
	h.see("event")
	h.shot("bot", desktop)
	if _, ok := h.p.Find("Full"); ok {
		t.Error("a disabled button can be pressed")
	}
	h.p.Tap("Join")
	if got := h.did(1); got.Name != "join" {
		t.Errorf("told of %+v", got)
	}
	h.see("You pressed Join.")
	h.see("Only you can see this.")
	h.shot("bot-private", desktop)
	h.p.Tap("Dismiss message")
	h.wait("the message to go", func() bool { _, ok := h.p.FindText("You pressed Join."); return !ok })

	h.s.SendErr = backend.ErrNoAnswer
	h.p.Tap("Maybe")
	h.see("The app did not respond.")
	h.s.SendErr = nil
	h.p.Tap("Maybe")
	h.see("You pressed Maybe.")
}

func TestBotMenus(t *testing.T) {
	h := ready(t, desktop)
	h.open(fake.DemoBots)
	h.named("Pick a tea")
	h.p.Tap("Pick a tea")
	h.p.Tap("Sencha - Green")
	if got := h.did(1); got.Name != "tea" || !slices.Equal(got.Values, []string{"sencha"}) {
		t.Errorf("told of %+v", got)
	}
	h.named("Bring someone")
	h.p.Tap("Bring someone")
	h.shot("bot-menu", desktop)
	if _, ok := h.p.Find("Confirm"); ok {
		t.Error("nothing can be confirmed")
	}
}

func TestBotForm(t *testing.T) {
	h := ready(t, desktop)
	h.open(fake.DemoBots)
	h.named("Report")
	h.p.Tap("Report")
	h.named("What did you see?")
	h.shot("bot-form", desktop)
	if _, ok := h.p.Find("Submit"); ok {
		t.Error("a form with a question open can be sent")
	}
	h.p.Tap("What did you see?")
	h.p.Text("A fox")
	h.p.Tap("Submit")
	got := h.did(2)
	if got.Name != "Garden report" || !slices.Equal(got.Answers["what"], []string{"A fox"}) || len(got.Answers) != 1 {
		t.Errorf("sent %+v", got)
	}
	h.wait("the form to close", func() bool { _, ok := h.p.Find("What did you see?"); return !ok })
}

func TestCommands(t *testing.T) {
	h := ready(t, desktop)
	draft := func(text string) {
		t.Helper()
		h.p.Set(h.m.Draft, text)
		h.p.Frame()
	}
	draft("/")
	h.wait("the commands", func() bool { return len(h.p.Read(h.m.Offers.List)) == 3 })
	h.shot("commands", desktop)
	if h.s.TypingCalls != 0 {
		t.Error("a command is told as typing")
	}
	// One with nothing to fill in is put in the draft, and sent runs.
	draft("/te")
	h.p.Tap("Complete /tea")
	if got := h.p.Read(h.m.Draft); got != "/tea" || len(h.p.Read(h.m.Offers.List)) != 0 || len(h.s.Interactions()) != 0 {
		t.Fatalf("draft = %q", got)
	}
	h.p.Tap("Send")
	if got := h.did(1); got.Name != "/tea" {
		t.Errorf("ran %+v", got)
	}
	h.see("Done.")
	h.shot("command-done", desktop)

	// One with fields asks for them.
	draft("/rem")
	h.p.Tap("Complete /remind")
	h.named("what")
	h.shot("command-form", desktop)
	h.p.Tap("what")
	h.p.Text("the kettle")
	h.p.Tap("when")
	h.p.Tap("Tomorrow")
	h.p.Tap("Run")
	got := h.did(2)
	if !slices.Equal(got.Answers["what"], []string{"the kettle"}) || !slices.Equal(got.Answers["when"], []string{"1d"}) || len(got.Answers) != 2 {
		t.Errorf("ran %+v", got)
	}

	// What is no command is a message.
	draft("/shrug")
	h.p.Tap("Send")
	h.wait("the message", func() bool { msgs := h.p.Read(h.m.Messages); return msgs[len(msgs)-1].Content == "/shrug" })
}

func TestCommandCompletion(t *testing.T) {
	h := ready(t, desktop)
	h.p.Do(func(u ggui.UI) {
		h.m.StartCommand(u, backend.Command{ID: 9003, Name: "brew add", Fields: []backend.Field{
			{ID: "name", Label: "name", Kind: backend.FieldText, Required: true, Complete: true}}})
	})
	h.named("name")
	// The form grows as its first offers come, and moves: a tap before
	// that lands beside the field.
	h.named("Use Assam")
	h.p.Tap("name")
	h.p.Text("ge")
	h.wait("the offers", func() bool {
		_, other := h.p.Find("Use Assam")
		_, ok := h.p.Find("Use Genmaicha")
		return ok && !other
	})
	h.shot("completion", desktop)
	h.p.Tap("Use Genmaicha")
	h.p.Tap("Run")
	if got := h.did(1); !slices.Equal(got.Answers["name"], []string{"tea-genmaicha"}) {
		t.Errorf("ran %+v", got)
	}
}

func TestLongForm(t *testing.T) {
	h := ready(t, desktop)
	var fields []backend.Field
	for i := range 15 {
		name := "field " + string(rune('a'+i))
		fields = append(fields, backend.Field{ID: name, Label: name, Description: "Something", Kind: backend.FieldText})
	}
	h.p.Do(func(u ggui.UI) { h.m.openForm(u, backend.Form{ID: 1, Title: "Long", App: "Clyde", Fields: fields}) })
	h.named("Submit")
	h.shot("long-form", desktop)
	got, _ := h.p.Find("Submit")
	if got.Rect.Origin.Y+got.Rect.Size.H > desktop.H || got.Rect.Size.H < 28 {
		t.Errorf("the button is squeezed or out of the window: %v", got.Rect)
	}
	// The fields keep their size and scroll.
	for _, name := range []string{"field a", "field b"} {
		if f, ok := h.p.Find(name); !ok || f.Rect.Size.H < 28 {
			t.Errorf("%s is squeezed: %v", name, f.Rect)
		}
	}
}

// A command typed before the commands are known must not be sent for all to
// read.
func TestCommandIsNotSentAsText(t *testing.T) {
	h := ready(t, desktop)
	n := len(h.p.Read(h.m.Messages))
	h.p.Do(func(u ggui.UI) {
		u.Set(h.m.Commands, commandList{channel: u.Peek(h.m.Channel), loading: true})
		u.Set(h.m.Draft, "/secret")
		h.m.Send(u)
	})
	if got := h.p.Read(h.m.SendErr); got == "" || len(h.p.Read(h.m.Messages)) != n || h.p.Read(h.m.Draft) != "/secret" {
		t.Errorf("err %q, draft %q", got, h.p.Read(h.m.Draft))
	}
}

func TestCommandIn(t *testing.T) {
	field := []backend.Field{{ID: "x"}}
	list := []backend.Command{{ID: 1, Name: "tag"}, {ID: 2, Name: "tag add", Fields: field}, {ID: 3, Name: "ask", Fields: field}}
	for draft, want := range map[string]backend.ID{"/tag": 1, "/tag add": 2, "/tag add x": 2, "/tag me": 0, "/ask what": 3, "/asking": 0, "/": 0} {
		if got, _ := commandIn(draft, list, backend.Command{}); got.ID != want {
			t.Errorf("%q = %v, want %v", draft, got.ID, want)
		}
	}
	// Two bots with a command of the same name: the one picked is meant.
	list = []backend.Command{{ID: 1, Name: "ping"}, {ID: 2, Name: "ping"}}
	if got, _ := commandIn("/ping", list, list[1]); got.ID != 2 {
		t.Errorf("picked the second /ping, got %v", got.ID)
	}
	if got, ok := commandIn("/ping", list[:1], list[1]); !ok || got.ID != 1 {
		t.Errorf("a command that is gone was run: %v", got.ID)
	}
}

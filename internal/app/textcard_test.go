package app

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ironpark/ggui"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/backend/fake"
	"github.com/abiriadev/ggdiko/internal/markup"
)

// The card of a text file folds after six lines and has the whole in a
// dialog, its language chosen and markdown drawn.
func TestTextCardViews(t *testing.T) {
	code := "package tea\n\n"
	for i := range 120 {
		code += fmt.Sprintf("func cup%d(n int) int { return n + %d } // one more cup\n", i, i)
	}
	files := map[string]fileText{
		"x:tea.go":   {text: code},
		"x:notes.md": {text: "# Tea\n\nSome **bold** words.\n\n- one\n- two\n\n> a quote\n\n```go\nfunc tea() {\n\n}\n```\n"},
		"x:line.txt": {text: "a long line of " + strings.Repeat("words about tea ", 40), left: 9000},
	}
	old := readText
	readText = func(_ context.Context, url string, _ int64) (fileText, error) { return files[url], nil }
	defer func() { readText = old }()
	h := ready(t, desktop)
	h.p.Set(h.m.ShowMembers, false)
	var sent []backend.Attachment
	for i, name := range []string{"tea.go", "notes.md", "line.txt"} {
		sent = append(sent, backend.Attachment{ID: backend.ID(i + 1), Name: name, URL: "x:" + name, ContentType: "text/plain", Size: 8000})
	}
	h.s.Receive(fake.DemoGeneral, backend.Message{Author: fake.DemoFriend, Attachments: sent})
	h.named("Expand (123 lines)")
	h.p.Settle(time.Second)
	h.shot("textcard", desktop)

	h.see("Some bold words.")
	h.p.Tap("More of notes.md")
	h.p.Settle(300 * time.Millisecond)
	h.shot("textcard-menu", desktop)
	h.p.Tap("Render Markdown")
	h.p.Key("escape")
	h.gone("Some bold words.")

	h.p.Tap("Expand (123 lines)")
	h.named("Collapse (123 lines)")
	h.p.Settle(time.Second)
	h.shot("textcard-open", desktop)
	h.p.Tap("Collapse (123 lines)")

	h.p.Tap("Change language")
	h.typed("Search languages", "rust")
	h.p.Settle(300 * time.Millisecond)
	h.shot("textcard-languages", desktop)
	h.p.Tap("rust")
	h.p.Tap("View whole file")
	h.wait("the dialog", func() bool { return h.sees(ggui.RoleDialog, "Plaintext file previews") })
	h.p.Settle(time.Second)
	h.shot("textcard-whole", desktop)
}

// Markdown is cut at its empty lines, but not in code.
func TestMarkdownParts(t *testing.T) {
	got := markdownParts("a\nb\n\n\n```\nc\n\nd\n```\n\ne\n```\nf")
	want := []string{"a\nb", "```\nc\n\nd\n```", "e\n```\nf\n```"}
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

// The menu of a message's bar opens beside the bar, all of it in the window.
func TestMoreMenuPlace(t *testing.T) {
	h := ready(t, desktop)
	h.s.Receive(fake.DemoGeneral, backend.Message{Author: fake.DemoFriend, Content: "the last one"})
	h.see("the last one")
	h.p.Settle(300 * time.Millisecond)
	node, ok := h.p.FindText("the last one")
	if !ok {
		t.Fatal("no message")
	}
	h.p.Move(node.Rect.Center())
	h.named("More")
	bar, _ := h.p.Find("More")
	h.p.Tap("More")
	h.named("Copy Message Link")
	h.p.Settle(300 * time.Millisecond)
	h.shot("bar-more", desktop)
	last, ok := h.p.FindSemantics(ggui.RoleMenuItem, "Copy Message Link")
	if !ok || last.Rect.Origin.X+last.Rect.Size.W > bar.Rect.Origin.X || last.Rect.Origin.Y+last.Rect.Size.H > desktop.H {
		t.Errorf("the menu has %v, by the button at %v", last.Rect, bar.Rect)
	}
}

// A channel opens where what is new in it begins, is read once its end is
// in view, and opens again where it was left.
func TestOpensAtWhatIsNew(t *testing.T) {
	h := ready(t, desktop)
	h.p.Tap("Dismiss") // the bar over the messages takes of their room
	h.p.Tap("ggui")
	h.wait("another channel", func() bool { return h.p.Read(h.m.Channel) == fake.DemoDev })
	for i := range 30 {
		h.s.Receive(fake.DemoGeneral, backend.Message{Author: fake.DemoFriend, Content: fmt.Sprintf("news %d", i)})
	}
	unread := func() bool {
		all := h.s.Channels(fake.DemoGuild)
		return all[slices.IndexFunc(all, func(c backend.Channel) bool { return c.ID == fake.DemoGeneral })].Unread
	}
	h.p.Tap("general")
	h.see("news 0")
	h.named("Mark As Read")
	h.p.Settle(300 * time.Millisecond)
	h.shot("opens-at-new", desktop)
	where := func(text string) float64 {
		n, _ := h.p.FindText(text)
		return n.Rect.Origin.Y
	}
	if at := where("news 0"); math.Abs(at-146.5) > 1 || !unread() {
		t.Errorf("the first that is new is at %v, unread: %v", at, unread())
	}
	h.p.ScrollPixels(ggui.Pt(600, 400), ggui.Pt(0, -60), ggui.Mods{})
	h.p.Settle(500 * time.Millisecond)
	left := where("news 10")
	h.p.Tap("Mark As Read")
	h.wait("it to be read", func() bool { return !unread() })
	h.p.Tap("ggui")
	h.wait("another channel", func() bool { return h.p.Read(h.m.Channel) == fake.DemoDev })
	h.p.Tap("general")
	h.see("news 10")
	h.p.Settle(300 * time.Millisecond)
	if got := where("news 10"); left == 0 || math.Abs(got-left) > 1 {
		t.Errorf("it opens at %v, and was left at %v", got, left)
	}
	// What comes while the end is out of view is new, until one goes there.
	h.s.Receive(fake.DemoGeneral, backend.Message{Author: fake.DemoFriend, Content: "the latest"})
	h.named("Mark As Read")
	if !unread() {
		t.Error("what is out of view was read")
	}
	h.p.Scroll(ggui.Pt(600, 400), ggui.Pt(0, -5000))
	h.wait("the end to be read", func() bool { return !unread() })
	h.wait("the bar to go", func() bool { return !h.has("Mark As Read") })
	h.see("NEW")
}

func TestOnOneLine(t *testing.T) {
	for in, want := range map[string]string{
		"one\ntwo":                   "one two",
		"# A head\nand more":         "A head    and more",
		"1. tea\n2. cups":            "1. tea  2. cups ",
		"- tea\n- cups":              "\u2022 tea  \u2022 cups ",
		"> said\nanswer":             "said answer",
		"see:\n```go\na()\nb()\n```": "see: a() b()",
	} {
		if got := markup.Plain(onOneLine(markup.Parse(in)), nil); got != want {
			t.Errorf("%q is %q, want %q", in, got, want)
		}
	}
}

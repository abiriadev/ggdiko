package app

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ironpark/ggui"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/backend/fake"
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

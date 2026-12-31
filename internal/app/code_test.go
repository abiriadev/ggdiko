package app

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/ggstaxx/ggcode/syntax"
	"github.com/ironpark/ggui"
)

// Code is read off the UI thread, and what was read once has its colors in
// the first frame.
func TestCodeIsReadOnce(t *testing.T) {
	text := "x := 12 // " + t.Name()
	key := codeKey{"go", text}
	show := func() *ggui.Probe {
		p := ggui.NewProbe(codeText(text, "go", codeLineSpace, true), ggui.Sz(400, 100))
		t.Cleanup(p.Close)
		p.Frame()
		return p
	}
	p := show()
	if !p.WaitFor(func() bool { _, ok := codesRead.get(key); return ok }, 10*time.Second) {
		t.Fatal("the code was never read")
	}
	n := len(codesRead.order)
	show()
	if len(codesRead.order) != n {
		t.Error("the code was read again")
	}
}

func TestCodeReadsAreForgotten(t *testing.T) {
	c := codeReads{limit: 3}
	for i := range 5 {
		c.put(codeKey{"go", strings.Repeat("x", i)}, syntax.SpansOf(i, nil))
	}
	for i := range 5 {
		if _, ok := c.get(codeKey{"go", strings.Repeat("x", i)}); ok != (i >= 2) {
			t.Error(fmt.Sprint("code ", i, " is kept: ", ok))
		}
	}
}

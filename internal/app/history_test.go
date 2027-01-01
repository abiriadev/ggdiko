package app

import (
	"fmt"
	"testing"

	"github.com/ironpark/ggui"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/backend/fake"
)

func TestMergeMessages(t *testing.T) {
	of := func(ids ...backend.ID) (out []backend.Message) {
		for _, id := range ids {
			out = append(out, backend.Message{ID: id})
		}
		return out
	}
	for _, tc := range []struct{ held, page, want []backend.Message }{
		{nil, of(1, 2), of(1, 2)},
		{of(5, 6), of(1, 2), of(1, 2, 5, 6)},
		{of(5, 8), of(2, 5, 6, 9), of(2, 5, 6, 8, 9)},
		{of(5, 6), nil, of(5, 6)},
	} {
		if got := mergeMessages(tc.held, tc.page); !equalMessages(got, tc.want) {
			t.Errorf("%v with the page %v: %v", tc.held, tc.page, got)
		}
	}
}

// A channel looked at from its end does not hold all that was ever said in
// it, and has what it let go of again for who scrolls up.
func TestLongChannelIsLetGo(t *testing.T) {
	h := ready(t, desktop)
	say := func(n int) {
		for i := range n {
			h.s.Receive(fake.DemoGeneral, backend.Message{Author: fake.DemoFriend, Content: fmt.Sprint("news ", i)})
		}
		h.p.Frame()
	}
	held := func() int { return len(h.p.Read(h.m.Messages)) }
	say(2 * mostAtEnd)
	h.wait("the first to go", func() bool { return held() <= mostAtEnd })
	h.see(fmt.Sprint("news ", 2*mostAtEnd-1))

	up := ggui.Pt(600, 400)
	for range 400 {
		if held() > mostAtEnd {
			break
		}
		h.p.ScrollPixels(up, ggui.Pt(0, 900), ggui.Mods{})
	}
	h.wait("the older ones to come back", func() bool { return held() > mostAtEnd })
	say(1)
	if held() <= mostAtEnd {
		t.Error("messages are let go of while they are read")
	}
	for range 400 {
		if held() <= mostAtEnd {
			break
		}
		h.p.ScrollPixels(up, ggui.Pt(0, -900), ggui.Mods{})
	}
	h.wait("them to go at the end", func() bool { return held() <= mostAtEnd })
}

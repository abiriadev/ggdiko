package app

import (
	"fmt"
	"runtime"
	"sync/atomic"
	"testing"

	"github.com/ironpark/ggui"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/backend/fake"
)

// What a channel showed is let go of some time after it is left, whatever
// its messages hold.
func TestLeftChannelsAreLetGo(t *testing.T) {
	who := backend.Mention{Kind: backend.MentionUser, ID: fake.DemoFriend.ID, Name: "Marlow"}
	for name, text := range map[string]string{
		"plain":   "words",
		"mention": fmt.Sprintf("<@%d> in <#%d>", who.ID, fake.DemoForum),
		"spoiler": fmt.Sprintf("||secret|| of <@%d> in <#%d>", who.ID, fake.DemoForum),
		"blocks":  "# Head\n> said `so`\n- one\n```go\nfunc main() {}\n```",
	} {
		t.Run(name, func(t *testing.T) {
			h := ready(t, desktop)
			h.p.Tap("random")
			other := h.p.Read(h.m.Channel)
			h.s.Receive(fake.DemoGeneral, backend.Message{Author: fake.DemoFriend, Content: text, Mentions: []backend.Mention{who}})
			var held atomic.Int32
			const visits = 30
			for range visits {
				for _, id := range []backend.ID{fake.DemoGeneral, other} {
					h.p.Do(func(u ggui.UI) { h.m.SelectChannel(u, id) })
					h.p.Frame()
					held.Add(1)
					runtime.AddCleanup(h.m.transcript, func(int) { held.Add(-1) }, 0)
				}
			}
			// ggui keeps several of the last ones in its caches.
			h.wait("the lists of channels that were left to go", func() bool {
				runtime.GC()
				return held.Load() < visits
			})
			t.Log(held.Load())
		})
	}
}

// A channel that is open all day holds what is in it now, not all that was.
func TestMessagesLetGoOfAreNotHeld(t *testing.T) {
	h := ready(t, desktop)
	come := func(n int) uint64 {
		for i := range n {
			h.s.Receive(fake.DemoGeneral, backend.Message{Author: fake.DemoFriend, Content: fmt.Sprintf("line %d of **many** with `code`", i)})
			if i%20 == 19 {
				h.p.Frame()
			}
		}
		runtime.GC()
		runtime.GC()
		var s runtime.MemStats
		runtime.ReadMemStats(&s)
		return s.HeapAlloc
	}
	// To as many as a channel keeps at most, and the same again and again.
	before := come(3 * mostAtEnd)
	if after := come(4 * mostAtEnd); after > before+8<<20 {
		t.Errorf("the heap grew from %d to %d MB", before>>20, after>>20)
	}
}

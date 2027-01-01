package app

import (
	"fmt"
	"testing"

	"github.com/ironpark/ggui"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/backend/fake"
)

// A channel that opens where the window has no width left for the chat does
// not end the program.
func TestChatWithNoWidth(t *testing.T) {
	h := ready(t, desktop)
	h.p.Tap("random")
	for i := range pageSize {
		h.s.Receive(fake.DemoGeneral, backend.Message{Author: fake.DemoFriend, Content: fmt.Sprint("news ", i)})
	}
	h.p.Frame()
	h.p.Resize(ggui.Size{W: 600, H: desktop.H})
	h.p.Frame()
	h.p.Tap("general")
	for range 3 {
		h.p.Frame()
	}
	h.p.Resize(desktop)
	h.see(fmt.Sprint("news ", pageSize-1))
}

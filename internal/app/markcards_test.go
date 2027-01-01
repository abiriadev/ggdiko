package app

import (
	"testing"
	"time"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/backend/fake"
)

// TestBadgeCards has the sprout of a newcomer greet them by name, and the
// icon of a role say what it is.
func TestBadgeCards(t *testing.T) {
	h := ready(t, desktop)
	who := fake.DemoFriend
	who.NewHere, who.RoleIconName = true, "kettle club"
	h.s.Receive(fake.DemoGeneral, backend.Message{Author: who, Content: "hello"})
	h.p.Tap("New member")
	h.see("System icon for new server members.")
	h.p.Settle(300 * time.Millisecond)
	h.shot("newcomer-card", desktop)
	h.p.Tap("Mention " + who.Username)
	h.wait("the mention", func() bool { return h.p.Read(h.m.Draft) == "@"+who.Username+" " })
	h.p.Tap("Role icon, " + who.RoleIconName)
	h.see("Custom Role Icon for " + who.RoleIconName + ". This feature is a part of Server Boosting.")
	h.p.Settle(300 * time.Millisecond)
	h.shot("role-icon-card", desktop)
}

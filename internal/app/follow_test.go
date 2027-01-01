package app

import (
	"fmt"
	"testing"

	"github.com/ironpark/ggui"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// The shown conversation comes into view in the list, no more than it has
// to, and the friends page has the list at its top.
func TestListFollowsShown(t *testing.T) {
	h := ready(t, desktop)
	const first = backend.ID(1_400_000_000_000_000_000)
	for i := range 30 {
		h.s.AddDM(backend.Channel{ID: first + backend.ID(i), Kind: backend.KindDM, Name: fmt.Sprint("Kettle ", i), Peer: backend.User{ID: backend.ID(5000 + i), Name: fmt.Sprint("Kettle ", i)}})
	}
	at := func(name string) (ggui.Rect, bool) {
		n, ok := h.p.Find(name)
		return n.Rect, ok
	}
	h.p.Do(func(u ggui.UI) { h.m.OpenFriends(u) })
	h.p.Frame()
	top, _ := at("Friends")
	for _, i := range []int{0, 29, 14} {
		h.p.Do(func(u ggui.UI) { h.m.SelectChannel(u, first+backend.ID(i)) })
		h.p.Frame()
		h.p.Frame()
		r, ok := at(fmt.Sprint("Kettle ", i))
		if !ok || r.Origin.Y < 90 || r.Origin.Y+r.Size.H > desktop.H-60 {
			t.Errorf("row %d is at %v", i, r)
		}
	}
	h.shot("list-follows", desktop)
	h.p.Do(func(u ggui.UI) { h.m.OpenFriends(u) })
	h.p.Frame()
	h.p.Frame()
	if now, _ := at("Friends"); now != top {
		t.Errorf("the top is at %v, was at %v", now, top)
	}
}

package app

import (
	"testing"

	"github.com/ironpark/ggui"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/backend/fake"
)

// A friend is given another name from the menu of its conversation, which
// the lists then show.
func TestFriendNickname(t *testing.T) {
	h := ready(t, desktop)
	h.p.Do(func(u ggui.UI) { h.m.SelectGuild(u, backend.Home); h.m.SelectChannel(u, fake.DemoDMFriend) })
	h.wait("the conversation", func() bool { return h.p.Read(h.m.Current).ID == fake.DemoDMFriend })
	menu := func() {
		t.Helper()
		at, ok := h.p.Find(h.p.Read(h.m.Current).Name)
		if !ok {
			t.Fatal("no row")
		}
		h.p.ClickButton(at.Center(), ggui.MouseButtonRight)
		h.named("Start a Call")
	}
	menu()
	h.shot("dm-menu", desktop)
	for _, name := range []string{"Profile", "Close DM", "Remove Friend", "Block", "Mute @" + fake.DemoFriend.Name} {
		h.named(name)
	}
	h.p.Tap("Add Friend Nickname")
	h.named("Reset Friend Nickname")
	h.shot("friend-nickname", desktop)
	h.p.Text("Kettle pal")
	h.p.Tap("Save")
	h.wait("the name in the list", func() bool { return h.p.Read(h.m.Current).Name == "Kettle pal" })
	menu()
	h.p.Tap("Change Friend Nickname")
	h.p.Tap("Reset Friend Nickname")
	h.p.Tap("Save")
	h.wait("its own name", func() bool { return h.p.Read(h.m.Current).Name == fake.DemoFriend.Name })
}

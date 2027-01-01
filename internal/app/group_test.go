package app

import (
	"testing"

	"github.com/ironpark/ggui"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/backend/fake"
)

func TestGroup(t *testing.T) {
	h := ready(t, desktop)
	h.p.Do(func(u ggui.UI) { h.m.SelectGuild(u, backend.Home); h.m.SelectChannel(u, fake.DemoDMGroup) })
	h.wait("the members", func() bool { return len(h.p.Read(h.m.Members).Rows) == 4 })
	h.p.Frame()
	h.shot("group", desktop)
	h.see("Members\u20143")
	h.named("Start Voice Call")

	// Its name and no other.
	h.p.Tap("Edit Group")
	h.shot("group-edit", desktop)
	h.named("Group name")
	h.p.Text("Kettle club")
	h.p.Tap("Save")
	h.wait("the name", func() bool { return h.p.Read(h.m.Current).Name == "Kettle club" })

	var friend backend.User
	for _, c := range h.p.Read(h.m.Contacts) {
		if isFriend(c) && c.User.ID != fake.DemoFriend.ID {
			friend = c.User
		}
	}
	h.p.Tap("Invite to Group DM")
	h.wait("the link", func() bool { return len(h.s.InvitesMade()) == 1 })
	h.p.Frame()
	h.see("3 / 10 member limit")
	h.see("Your invite link expires in 24 hours.")
	if h.has("Pick " + fake.DemoFriend.Name) {
		t.Error("one who is in it can be picked")
	}
	h.shot("group-invite", desktop)
	h.p.Tap("Pick " + friend.Name)
	h.see("4 / 10 member limit")
	h.p.Tap("Add")
	h.wait("the new one", func() bool { return h.p.Read(h.m.Current).Members == 4 })
	h.wait("its row", func() bool { return len(h.p.Read(h.m.Members).Rows) == 5 })
	h.shot("group-more", desktop)
}

// A group of two has a sign on one of Discord's colors.
func TestGroupOfTwo(t *testing.T) {
	h := ready(t, desktop)
	for i := range 8 {
		id := backend.ID(1_400_000_000_000_000_000 + i<<22)
		h.s.AddDM(backend.Channel{ID: id, Kind: backend.KindGroupDM, Named: true, Name: "Tea " + string(rune('A'+i))})
		h.s.SetGroup(id, fake.DemoFriend)
	}
	h.p.Do(func(u ggui.UI) { h.m.SelectGuild(u, backend.Home) })
	h.p.Frame()
	h.see("Tea C")
	h.shot("group-colors", desktop)
}

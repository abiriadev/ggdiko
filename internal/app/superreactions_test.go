package app

import (
	"image/color"
	"testing"

	"github.com/ironpark/ggui"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/backend/fake"
)

// What Discord's own client shows for these colors.
func TestSuperReactionColors(t *testing.T) {
	for _, c := range []struct {
		colors      [3]string
		ground, ink uint32
	}{
		{[3]string{"#4c704f", "#5f903e", "#417022"}, 0x77c53e, 0xa6db87},
		{[3]string{"#f0f0f0", "#f0b795", "#e08f6f"}, 0xda6b3e, 0xeebfae},
		{[3]string{"#d0334d", "#4c704f"}, 0xd85e6e, 0xf3c6cd},
	} {
		of := func(v uint32) color.RGBA { return color.RGBA{uint8(v >> 16), uint8(v >> 8), uint8(v), 0xff} }
		look, ok := superLookOf(c.colors, false)
		if !ok || look.ground != of(c.ground) || look.ink != of(c.ink) || look.alpha != .2 {
			t.Errorf("%v on dark is %v, want %06x and %06x", c.colors, look, c.ground, c.ink)
		}
		if light, _ := superLookOf(c.colors, true); contrast(light.ink, of(0xffffff)) < 7 {
			t.Errorf("%v on light has a count of %v, which does not stand out", c.colors, light.ink)
		}
	}
	if _, ok := superLookOf([3]string{"", "red", "#12"}, false); ok {
		t.Error("something that is no color was taken for one")
	}
}

func TestSuperReactions(t *testing.T) {
	h := ready(t, desktop)
	h.p.Tap("announcements")
	last := func() backend.Message {
		msgs := h.p.Read(h.m.Messages)
		if len(msgs) == 0 {
			return backend.Message{}
		}
		return msgs[len(msgs)-1]
	}
	h.wait("the channel", func() bool { return len(last().Reactions) == 3 })
	h.p.Frame()
	// The super reactions of an emoji stand before its others.
	super, ok := h.p.Find(":ggui: 2 super reactions")
	plain, there := h.p.Find(":ggui: 12")
	if !ok || !there || super.Center().X >= plain.Center().X {
		t.Fatalf("the super reactions are at %v and the others at %v", super, plain)
	}

	// Others add to them, and take them back.
	tree := backend.Emoji{Name: "\U0001F384"}
	h.s.SuperReacted(fake.DemoNews, last().ID, tree, [3]string{"#4c704f", "#5f903e", "#417022"}, true)
	h.s.Reacted(fake.DemoNews, last().ID, tree, true)
	h.wait("both", func() bool {
		rs := last().Reactions
		return len(rs) == 4 && rs[3].Supers == 1 && rs[3].Count == 1
	})
	h.p.Frame()
	chip, ok := h.p.Find(tree.Name + " 1 super reaction")
	if !ok {
		t.Fatal("no chip for a new super reaction")
	}
	h.shot("super-reactions", desktop)
	h.p.Move(chip.Center())
	h.see(":christmas_tree: Super reacted by Marlow")
	h.see("Unlock with Nitro")
	h.shot("super-reaction-card", desktop)
	h.p.Move(ggui.Pt(5, 5))
	h.gone("Unlock with Nitro")

	// A press never sends a reaction that is not super: it lists who gave it.
	h.p.Tap(tree.Name + " 1 super reaction")
	h.named("Super reactions " + tree.Name)
	h.shot("super-reactions-dialog", desktop)
	if r := last().Reactions[3]; r.Me || r.Count != 1 {
		t.Fatalf("the press reacted: %+v", r)
	}
	h.p.Key("escape")
	h.s.SuperReacted(fake.DemoNews, last().ID, tree, [3]string{}, false)
	h.wait("it to go", func() bool { rs := last().Reactions; return len(rs) == 4 && rs[3].Supers == 0 && rs[3].Count == 1 })
}

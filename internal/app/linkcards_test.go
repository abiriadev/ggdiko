package app

import (
	"slices"
	"testing"
	"time"

	"github.com/ironpark/ggui"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/backend/fake"
)

// TestLinkCards has the previews that are no usual card: one a site lays
// out with components, and one of a song.
func TestLinkCards(t *testing.T) {
	h := ready(t, desktop)
	pic := func(name string, w, hi int) backend.Attachment {
		return backend.Attachment{Name: name, Picture: backend.Picture{URL: "demo:" + name, Width: w, Height: hi}}
	}
	text := func(s string) backend.Component { return backend.Component{Kind: backend.ComponentText, Text: s} }
	h.s.Receive(fake.DemoGeneral, backend.Message{Author: fake.DemoFriend, Content: "https://tiles.example/kites", Embeds: []backend.Embed{{
		URL: "https://tiles.example/kites",
		Components: []backend.Component{{Kind: backend.ComponentContainer, Color: 0x0645ad, Items: []backend.Component{
			text("-# Tiles, a free book of patterns"),
			text("## [Kites and darts](https://tiles.example/kites)"),
			text("-# 421 writers\nTwo shapes that cover the plane, and never in a way that repeats itself however far one goes on with them."),
			{Kind: backend.ComponentMedia, Files: []backend.Attachment{pic("forest", 500, 589), pic("ocean", 500, 375), pic("sunset", 500, 350)}},
			{Kind: backend.ComponentSection, Items: []backend.Component{text("### Tiles\n-# Written by many. You can help.")},
				Side: []backend.Component{{Kind: backend.ComponentMedia, Files: []backend.Attachment{pic("mint", 330, 330)}}}},
		}}},
	}}})
	h.s.Receive(fake.DemoGeneral, backend.Message{Author: fake.DemoFriend, Content: "https://open.spotify.com/track/1", Embeds: []backend.Embed{{
		URL: "https://open.spotify.com/track/1", Provider: "Spotify", Title: "Rain on a Tin Roof",
		Thumbnail: backend.Picture{URL: "demo:ocean", Width: 300, Height: 300},
	}}})
	h.wait("the song", func() bool { return h.sees(ggui.RoleButton, "Play on Spotify") })
	h.see("Kites and darts")
	h.p.Advance(time.Second)
	h.shot("link-cards", desktop)
	h.see("Rain on a Tin Roof")
}

// TestSentFiles changes and removes the files of a message that was sent,
// and takes the previews off one.
func TestSentFiles(t *testing.T) {
	h := ready(t, desktop)
	pic := func(id backend.ID, name string) backend.Attachment {
		return backend.Attachment{ID: id, Name: name, ContentType: "image/png", Picture: backend.Picture{URL: "demo:" + name, Width: 300, Height: 300}}
	}
	sent := h.s.Receive(fake.DemoGeneral, backend.Message{
		Author: fake.DemoMe, Attachments: []backend.Attachment{pic(1, "ocean"), pic(2, "forest")},
		Embeds: []backend.Embed{{URL: "https://kettle.example/", Title: "The kettle", Description: "It is on."}},
	})
	now := func() backend.Message {
		msgs := h.p.Read(h.m.Messages)
		return msgs[len(msgs)-1]
	}
	h.wait("the message", func() bool { return now().ID == sent.ID })
	h.p.Frame()
	over := func(name string) {
		t.Helper()
		picture := func() (ggui.SemNode, bool) { return h.p.FindSemantics(ggui.RoleImage, name) }
		h.wait(name, func() bool {
			_, pic := picture()
			_, other := h.p.Find(name)
			return pic || other
		})
		if node, ok := picture(); ok {
			h.p.Move(node.Rect.Center())
		} else {
			at, _ := h.p.Find(name)
			h.p.Move(at.Center())
		}
		h.p.Advance(100 * time.Millisecond)
	}
	over("ocean")
	h.shot("file-tools", desktop)
	h.p.Tap("Modify Attachment ocean")
	h.see("Filename")
	h.p.Tap("Description (Alt Text)")
	h.p.Text("the sea")
	h.p.Tap("Mark as spoiler")
	h.p.Advance(time.Second)
	h.shot("file-dialog", desktop)
	h.p.Tap("Save")
	h.wait("the change", func() bool { a := now().Attachments; return a[0].Spoiler && a[0].Description == "the sea" })

	over("forest")
	h.p.Tap("Delete forest")
	h.see("This will remove this attachment from this message permanently.")
	h.p.Tap("Remove Attachment")
	h.wait("one to be left", func() bool { return len(now().Attachments) == 1 })
	h.p.Advance(time.Second)

	over("The kettle")
	h.shot("embed-cross", desktop)
	h.p.Tap("Remove all embeds")
	h.see("Hold shift when clearing embeds to skip this modal.")
	h.p.Advance(time.Second)
	h.shot("embed-remove", desktop)
	h.p.Tap("Remove All Embeds")
	h.wait("the preview to go", func() bool { return len(now().Embeds) == 0 })
}

// TestEventLinks has the card of an event a message links to.
func TestEventLinks(t *testing.T) {
	h := ready(t, desktop)
	guild := fake.DemoGuild
	event := backend.GuildEvent{Name: "Kite making", Description: "Bring paper, string and **two sticks**.", Start: demoNow.Add(time.Hour), Where: "The old boathouse", By: fake.DemoFriend}
	if _, err := h.s.CreateEvent(t.Context(), guild, event); err != nil {
		t.Fatal(err)
	}
	planned, err := h.s.Events(t.Context(), guild)
	if err != nil {
		t.Fatal(err)
	}
	id := planned[len(planned)-1].ID
	for _, e := range planned {
		if e.Name == event.Name {
			id = e.ID
		}
	}
	h.s.Receive(fake.DemoGeneral, backend.Message{Author: fake.DemoFriend, Content: "https://discord.com/events/" + guild.String() + "/" + id.String()})
	h.wait("the event", func() bool { return h.sees(ggui.RoleButton, "Interested in Kite making") })
	h.shot("event-link", desktop)
	h.p.Tap("Interested in Kite making")
	h.wait("the count", func() bool {
		st := h.p.Read(h.m.plans[guild])
		return slices.ContainsFunc(st.list, func(e backend.GuildEvent) bool { return e.ID == id && e.Going && e.Interested == 1 })
	})
	h.p.Frame()
	h.shot("event-link-going", desktop)

	// One that is not planned has no card.
	h.s.Receive(fake.DemoGeneral, backend.Message{Author: fake.DemoFriend, Content: "gone: https://discord.com/events/" + guild.String() + "/12"})
	h.p.Advance(time.Second)
	h.gone("Resolving Event")

	// But an invite that names it is an invite still.
	h.s.Receive(fake.DemoGeneral, backend.Message{Author: fake.DemoFriend, Content: "https://discord.gg/kites?event=12"})
	h.named("Go to Server: " + h.m.guildNow(guild).Name)
}

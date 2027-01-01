package app

import (
	"testing"
	"time"

	"github.com/ironpark/ggui"
)

// TestFieldRims has the room around a text lead to the text.
func TestFieldRims(t *testing.T) {
	field := func(h *harness, name string) ggui.SemNode {
		t.Helper()
		h.named(name)
		n, ok := h.p.FindSemantics(ggui.RoleTextField, name)
		if !ok {
			t.Fatal("no field ", name)
		}
		return n
	}
	try := func(h *harness, name string, offs ...float64) {
		t.Helper()
		for _, off := range offs {
			was := field(h, name)
			h.p.Click(ggui.Pt(was.Rect.Center().X, was.Rect.Origin.Y+off))
			h.p.Frame()
			h.p.Text("z")
			h.p.Settle(50 * time.Millisecond)
			if now := field(h, name); now.Value != was.Value+"z" {
				t.Errorf("%s: a press at %v leads to %q after %q", name, off, now.Value, was.Value)
			}
			// Elsewhere, so that the next press has to lead back.
			h.p.Key("tab")
		}
	}
	h := ready(t, ggui.Sz(1280, 1400))
	try(h, "Message", -12, 30)
	openSettingsOf(h)
	h.page("Server Profile")
	try(h, "Trait 3", -8, 26)
	try(h, "Server description", -8, 60)
	h = ready(t, desktop)
	h.p.Do(func(u ggui.UI) {
		h.m.OpenFriends(u)
		u.Set(h.m.FriendsTab, 2)
	})
	h.named("Accept friend request from Hazel")
	h.p.Tap("Add Friend")
	h.p.Settle(time.Second)
	try(h, "Username", -12, 30)
	try(h, "Friend request note", -8)
}

// TestPickerFocus has the keys in the message field again once a picker is
// closed, however that was.
func TestPickerFocus(t *testing.T) {
	h := ready(t, desktop)
	focus := func() string {
		n, _ := h.p.Semantics().Focused()
		return n.Name
	}
	for _, shut := range []struct {
		how string
		act func()
	}{
		{"Escape", func() { h.p.Key("escape") }},
		{"its button", func() { h.p.Tap("Add Emoji") }},
		{"a press elsewhere", func() { h.p.Click(ggui.Pt(3.0, 300.0)) }},
	} {
		h.p.Tap("Add Emoji")
		h.wait("the picker", func() bool { return focus() == "Search emoji" })
		shut.act()
		h.wait("the message field, after "+shut.how, func() bool { return focus() == "Message" })
	}
}

// TestKeysAlone writes, edits and deletes, and leaves the search, without the
// pointer but to open the field.
func TestKeysAlone(t *testing.T) {
	h := ready(t, desktop)
	last := func() string {
		all := h.p.Read(h.m.Messages)
		return all[len(all)-1].Content
	}
	h.p.Text("one line")
	h.p.Key("enter")
	h.wait("the message", func() bool { return last() == "one line" })
	h.p.Key("up")
	h.named("Edit message")
	h.p.Key("cmd+a")
	h.p.Key("backspace")
	h.p.Key("enter")
	h.see("Are you sure you want to delete this message?")
	if h.has("Protip:") {
		t.Error("the protip is there for an edit that was emptied")
	}
	h.p.Settle(300 * time.Millisecond)
	h.p.Key("enter")
	h.wait("the message gone", func() bool { return last() != "one line" })

	h.p.Tap("Search")
	h.see("From a specific user")
	h.p.Key("escape")
	h.gone("From a specific user")

	// With something typed and found, it goes before the rest does.
	h.p.Tap("Search")
	h.p.Text("great")
	h.p.Key("enter")
	h.wait("the results", func() bool { return h.p.Read(h.m.ShowSearch) })
	h.p.Key("escape")
	h.see("From a specific user")
	if !h.p.Read(h.m.ShowSearch) {
		t.Error("one Escape gives up the results with the text")
	}
	h.p.Key("escape")
	h.gone("From a specific user")
	if h.p.Read(h.m.ShowSearch) {
		t.Error("a second Escape leaves the results")
	}

	h.p.Tap("Edit general")
	h.named("Channel Topic")
	h.p.Settle(300 * time.Millisecond)
	if n, _ := h.p.Semantics().Focused(); n.Name != "Channel Topic" {
		t.Errorf("the settings of a channel open with the keys at %q", n.Name)
	}
}

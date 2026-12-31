package app

import (
	"bytes"
	"errors"
	"image"
	"image/gif"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/platform"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/backend/fake"
)

// drag moves the row of one handle to where another is.
func (h *harness) drag(from, to string) {
	h.t.Helper()
	h.named(from)
	a, _ := h.p.Find(from)
	b, ok := h.p.Find(to)
	if !ok {
		h.t.Fatalf("no %q", to)
	}
	center := func(r ggui.Rect) ggui.Point { return ggui.Pt(r.Origin.X+r.Size.W/2, r.Origin.Y+r.Size.H/2) }
	h.p.Press(center(a.Rect))
	h.p.Move(center(b.Rect))
	h.p.Frame()
	h.p.Release(center(b.Rect))
	h.p.Frame()
}

func (h *harness) channelNames() string {
	var out []string
	for _, c := range h.s.Channels(fake.DemoGuild) {
		if c.Kind == backend.KindCategory {
			out = append(out, "["+c.Name+"]")
		} else if c.Kind != backend.KindThread {
			out = append(out, c.Name)
		}
	}
	return strings.Join(out, " ")
}

func TestReorderChannels(t *testing.T) {
	h := ready(t, desktop)
	// No menu leads to it, as Discord has none: there channels are dragged
	// in their list.
	h.p.Do(func(u ggui.UI) { h.m.reorderChannelsDialog(u, fake.DemoGuild) })
	h.named("Move random")
	if _, ok := h.p.Find("Save Order"); ok {
		t.Error("the order can be saved as it is")
	}
	if _, ok := h.p.Find("Move Development"); ok {
		t.Error("a category can be moved among the channels")
	}
	h.shot("manage-reorder-channels", desktop)
	h.drag("Move random", "Move announcements")
	h.p.Tap("Save Order")
	h.gone("Move random")
	const once = "[Text Channels] general tea-room [Development] ggui random announcements releases ideas [Voice Channels] General"
	if got := h.channelNames(); got != once {
		t.Errorf("order = %s", got)
	}

	// No menu leads to it, as Discord has none: there channels are dragged
	// in their list.
	h.p.Do(func(u ggui.UI) { h.m.reorderChannelsDialog(u, fake.DemoGuild) })
	h.p.Tap("Categories")
	h.drag("Move Voice Channels", "Move Text Channels")
	h.shot("manage-reorder-categories", desktop)
	h.p.Tap("Save Order")
	h.gone("Move Voice Channels")
	if got := h.channelNames(); got != "[Voice Channels] General [Text Channels] general tea-room [Development] ggui random announcements releases ideas" {
		t.Errorf("order = %s", got)
	}
}

func TestReorderRoles(t *testing.T) {
	h := ready(t, desktop)
	h.s.PutRoles(fake.DemoGuild, append([]backend.Role{{ID: 6, Name: "founders"}}, h.s.Roles(fake.DemoGuild)...)...)
	openSettingsOf(h)
	h.p.Tap("Roles")
	h.p.Tap("Reorder Roles")
	h.named("Move tea club")
	if _, ok := h.p.Find("Move founders"); ok {
		t.Error("a role above the account's can be moved")
	}
	h.shot("manage-reorder-roles", desktop)
	h.drag("Move tea club", "Move maintainers")
	h.p.Tap("Save Order")
	h.gone("Move tea club")
	var got []backend.ID
	for _, r := range h.s.Roles(fake.DemoGuild) {
		got = append(got, r.ID)
	}
	if !slices.Equal(got, []backend.ID{6, 8, 7}) {
		t.Errorf("order = %v", got)
	}
}

func TestTidy(t *testing.T) {
	text := func(id, parent backend.ID) spot { return spot{id: id, parent: parent} }
	voice := func(id, parent backend.ID) spot { return spot{id: id, parent: parent, kind: backend.KindVoice} }
	cat := func(id backend.ID) spot { return spot{id: id, kind: backend.KindCategory} }
	got := tidy([]spot{voice(3, 1), text(4, 1), cat(1), voice(5, 2), text(6, 0), cat(2)})
	if want := []spot{text(4, 0), voice(3, 0), cat(1), text(6, 1), voice(5, 1), cat(2)}; !slices.Equal(got, want) {
		t.Errorf("tidy = %+v", got)
	}
	got = regroup(got, []spot{cat(2), cat(1)})
	if want := []spot{text(4, 0), voice(3, 0), cat(2), cat(1), text(6, 1), voice(5, 1)}; !slices.Equal(got, want) {
		t.Errorf("regroup = %+v", got)
	}
}

func TestNicknames(t *testing.T) {
	h := ready(t, desktop)
	authors := func() map[string]bool {
		out := map[string]bool{}
		for _, msg := range h.p.Read(h.m.Messages) {
			out[msg.Author.Name] = true
		}
		return out
	}
	h.p.Tap("Server Menu")
	h.named("Edit Per-server Profile")
	h.p.Key("escape")
	h.p.Do(func(u ggui.UI) { h.m.nicknameDialog(u, h.m.guildNow(fake.DemoGuild), u.Peek(h.m.Me), "", nil) })
	h.see("Your Nickname")
	h.p.Tap("Nickname")
	h.p.Text("Junie")
	h.shot("manage-nickname", desktop)
	h.p.Tap("Save")
	// What was read before shows it too.
	h.wait("the new name", func() bool { a := authors(); return a["Junie"] && !a["June"] })

	h.p.Do(func(u ggui.UI) { h.m.ShowProfile(u, fake.DemoFriend) })
	h.named("Moderate Marlow")
	h.p.Tap("Moderate Marlow")
	h.named("Change Nickname")
	h.p.Tap("Change Nickname")
	h.typed("Nickname", "Mar")
	h.p.Tap("Save")
	h.named("Moderate Mar")
	h.p.Key("Escape")
	h.wait("the new name", func() bool { a := authors(); return a["Mar"] && !a["Marlow"] })
}

// pictureFile writes a picture for a dialog to choose.
func pictureFile(t *testing.T, name string, w, h int) string {
	t.Helper()
	var buf bytes.Buffer
	png.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, w, h)))
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestServerIcon(t *testing.T) {
	h := ready(t, desktop)
	icon := func() string { return h.p.Read(h.m.Guilds)[0].IconURL }
	openSettingsOf(h)
	h.p.SetDialogs(&platform.StubFilePicker{Paths: []string{filepath.Join(t.TempDir(), "none.png")}})
	h.p.Tap("Change Icon")
	h.wait("the complaint", func() bool {
		return len(h.m.toasts) == 1 && strings.HasPrefix(h.m.toasts[0].text, "That picture cannot be used")
	})
	h.p.SetDialogs(&platform.StubFilePicker{Paths: []string{pictureFile(t, "lodge.png", 40, 30)}})
	h.p.Tap("Change Icon")
	h.wait("the icon", func() bool { return icon() != "" })
	h.named("Remove Icon")
	h.shot("manage-icon", desktop)
	h.p.Tap("Remove Icon")
	h.p.Tap("Remove")
	h.wait("no icon", func() bool { return icon() == "" })
}

func TestEmojiPage(t *testing.T) {
	h := ready(t, desktop)
	names := func() string {
		var out []string
		for _, e := range h.s.Emojis(fake.DemoGuild) {
			out = append(out, e.Name)
		}
		return strings.Join(out, " ")
	}
	openSettingsOf(h)
	h.page("Emoji") // the composer has a button of that name
	h.see("There are no emoji.")
	h.p.SetDialogs(&platform.StubFilePicker{Paths: []string{pictureFile(t, "tea cup!.png", 300, 200)}})
	h.p.Tap("Upload Emoji")
	h.named("Name")
	h.p.Tap("Upload")
	h.named("Rename tea_cup")
	h.shot("manage-emoji", desktop)
	h.p.Tap("Rename tea_cup")
	h.typed("Name", "a cup")
	h.p.Tap("Save")
	h.see("A name takes 2 to 32 letters, digits or underscores.")
	h.typed("Name", ":cup:")
	h.p.Tap("Save")
	h.named("Rename cup")
	if got := names(); got != "cup" {
		t.Errorf("emoji = %s", got)
	}
	h.p.Tap("Delete cup")
	h.p.Tap("Delete")
	h.see("There are no emoji.")
}

func TestAuditPage(t *testing.T) {
	h := ready(t, desktop)
	openSettingsOf(h)
	h.page("Audit Log")
	h.see("June changed the channel #general")
	h.see("Topic: none -> Anything goes")
	h.see("Reason: Advertising")
	h.shot("manage-audit", desktop)
	h.p.Key("Escape")
	h.gone("Server name")

	var many []backend.AuditEntry
	for i := range backend.AuditPageSize + 1 {
		many = append(many, backend.AuditEntry{ID: backend.IDAt(demoNow.Add(-time.Duration(i) * time.Hour)), Text: "changed the server"})
	}
	many[len(many)-1].Text = "changed it first"
	h.s.SetAuditLog(fake.DemoGuild, many...)
	h.s.SendErr = errors.New("not now")
	openSettingsOf(h)
	h.page("Audit Log")
	h.see("Not now.")
	h.s.SendErr = nil
	h.p.Tap("Retry")
	h.named("Show Earlier")
	bottom := func() {
		for range 20 {
			h.p.Scroll(ggui.Pt(desktop.W/2, desktop.H/2), ggui.Pt(0, -50))
			h.p.Frame()
		}
	}
	bottom()
	h.p.Tap("Show Earlier")
	h.gone("Show Earlier")
	bottom()
	h.see("Discord changed it first")
}

func TestPictures(t *testing.T) {
	size := func(data []byte, err error) image.Point {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		c, _, err := image.DecodeConfig(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		return image.Pt(c.Width, c.Height)
	}
	file := func(w, h int) []byte { data, _ := os.ReadFile(pictureFile(t, "p.png", w, h)); return data }
	for _, tt := range []struct{ w, h, icon, ew, eh int }{{1200, 800, 512, 128, 85}, {40, 30, 30, 40, 30}, {3000, 2, 2, 128, 1}} {
		data := file(tt.w, tt.h)
		if got := size(iconPicture(data)); got != image.Pt(tt.icon, tt.icon) {
			t.Errorf("icon of %dx%d is %v", tt.w, tt.h, got)
		}
		if got := size(emojiPicture(data)); got != image.Pt(tt.ew, tt.eh) {
			t.Errorf("emoji of %dx%d is %v", tt.w, tt.h, got)
		}
	}
	var moving bytes.Buffer
	gif.Encode(&moving, image.NewRGBA(image.Rect(0, 0, 200, 200)), nil)
	if got, err := emojiPicture(moving.Bytes()); err != nil || !bytes.Equal(got, moving.Bytes()) {
		t.Errorf("a GIF was changed: %v", err)
	}
	if _, err := emojiPicture([]byte("tea")); err == nil {
		t.Error("text passes for a picture")
	}
}

// A folded category keeps only what Discord keeps in sight: the channel
// that is shown, and one with something unread.
func TestFoldCategory(t *testing.T) {
	h := ready(t, desktop)
	h.see("tea-room")
	h.p.Tap("Fold Text Channels")
	h.gone("tea-room")
	h.see("general") // the shown one
	h.see("random")  // unread
	h.shot("folded", desktop)
	if !h.p.Read(h.m.Prefs()).equal(h.p.Read(h.m.Prefs())) || len(h.p.Read(h.m.Prefs()).Folded) != 1 {
		t.Errorf("folded in the preferences = %v", h.p.Read(h.m.Prefs()).Folded)
	}
	h.p.Tap("Fold Text Channels")
	h.see("tea-room")
}

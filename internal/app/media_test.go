package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ggstaxx/ggfx"
	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/platform"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/backend/fake"
)

func (h *harness) last() backend.Message {
	msgs := h.p.Read(h.m.Messages)
	if len(msgs) == 0 {
		return backend.Message{}
	}
	return msgs[len(msgs)-1]
}

func TestStickers(t *testing.T) {
	h := ready(t, roomy)
	h.p.Do(func(u ggui.UI) { u.Set(h.m.Draft, "half written") })
	h.p.Tap("Open sticker picker")
	h.named("Sticker sunset")
	h.shot("sticker-picker", roomy)
	h.p.Tap("Sticker sunset")
	h.wait("the sticker", func() bool { st := h.last().Stickers; return len(st) == 1 && st[0].Name == "sunset" })
	if got := h.p.Read(h.m.Draft); got != "half written" {
		t.Errorf("the draft became %q", got)
	}
	h.p.Do(func(u ggui.UI) { h.m.SendSticker(u, backend.Sticker{ID: 704}) })
	h.wait("the other sticker", func() bool { st := h.last().Stickers; return len(st) == 1 && st[0].Lottie })
	h.p.Settle(time.Second) // scrolled into view
	// It has its name once it is there to be drawn.
	h.wait("the teapot", func() bool { _, ok := h.p.FindSemantics(ggui.RoleImage, "dancing teapot"); return ok })
	h.shot("stickers", roomy) // which has its first frame drawn
	time.Sleep(100 * time.Millisecond)
	h.shot("stickers", roomy)
}

// Someone who joined is greeted with a sticker, from the notice of it.
func TestWave(t *testing.T) {
	h := ready(t, desktop)
	h.s.Receive(fake.DemoGeneral, backend.Message{Author: fake.DemoFriend, System: "Marlow just landed.", Notice: backend.NoticeJoin,
		Greet: backend.Sticker{ID: 704, Name: "dancing teapot", URL: "demo:teapot", Lottie: true}})
	h.named("Wave to say hi!")
	notice := h.last()
	h.p.Settle(time.Second)
	h.shot("wave", desktop)
	time.Sleep(100 * time.Millisecond)
	h.shot("wave", desktop)
	h.p.Tap("Wave to say hi!")
	h.wait("the sticker in answer", func() bool {
		got := h.last()
		return got.Reply.ID == notice.ID && len(got.Stickers) == 1 && got.Stickers[0].ID == 704
	})
}

// With Nitro the emoji and stickers of the other servers are offered
// too, and animated emoji; without it they are not.
func TestPremiumPickers(t *testing.T) {
	h := ready(t, roomy)
	h.s.SetEmojis(fake.DemoLongGuild, backend.Emoji{ID: 801, Name: "hangul"})
	h.s.SetEmojis(fake.DemoGuild, backend.Emoji{ID: 802, Name: "still"}, backend.Emoji{ID: 803, Name: "moving", Animated: true})
	h.s.SetStickers(fake.DemoLongGuild, backend.Sticker{ID: 811, Name: "from afar", URL: "demo:ocean"})
	names := func() string {
		var out []string
		for _, g := range h.m.emojiGroups(fake.DemoGuild) {
			for _, e := range g.emojis {
				out = append(out, g.name+"/"+e.Name)
			}
		}
		return strings.Join(out, " ")
	}
	if got := names(); got != "This Server/still" {
		t.Errorf("without Nitro: %q", got)
	}
	h.p.Tap("Open sticker picker")
	h.named("Sticker sunset")
	// Another server's is there, under a lock that tells of Nitro.
	h.named("Sticker from afar")
	h.shot("picker-locked-stickers", roomy)
	h.p.Tap("Sticker from afar")
	h.see("Say it with a sticker")
	h.shot("picker-offer", roomy)
	h.p.Tap("Close")
	h.gone("Say it with a sticker")
	if h.has("Sticker sunset") {
		h.p.Key("Escape")
	}
	h.p.Tap("Add Emoji")
	h.named(":hangul:")
	h.shot("picker-locked", roomy)
	h.p.Tap(":moving:")
	h.named("View All Nitro Perks")
	h.p.Tap("Close")
	h.wait("the offer to go", func() bool { return !h.has("View All Nitro Perks") })
	if strings.Contains(h.p.Read(h.m.Draft), "moving") {
		t.Error("a locked emoji was written")
	}
	if h.has(":hangul:") {
		h.p.Key("Escape")
	}

	h.s.SetPremium(true)
	if got := names(); !strings.HasPrefix(got, "This Server/still This Server/moving ") || !strings.HasSuffix(got, "/hangul") {
		t.Errorf("with Nitro: %q", got)
	}
	h.p.Tap("Open sticker picker")
	h.named("Sticker from afar")
	h.p.Tap("Sticker from afar")
	h.wait("the sticker", func() bool { st := h.last().Stickers; return len(st) == 1 && st[0].Name == "from afar" })
	h.p.Tap("Add Emoji")
	h.named(":hangul:")
	h.shot("picker-premium", roomy)
	h.p.Tap(":hangul:")
	h.wait("the emoji", func() bool { return strings.Contains(h.p.Read(h.m.Draft), "hangul") })
}

// An account in many servers has the stickers and emoji of them all in the
// pickers. They open at once from what is known, cost no reading of the
// servers, make only what is in sight, and load no picture twice.
func TestPickersOfManyServers(t *testing.T) {
	var asked sync.Map // by path
	loads := func() (n int) {
		asked.Range(func(_, v any) bool { n += int(v.(*atomic.Int32).Load()); return true })
		return n
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n, _ := asked.LoadOrStore(r.URL.Path, new(atomic.Int32))
		n.(*atomic.Int32).Add(1)
		png.Encode(w, image.NewNRGBA(image.Rect(0, 0, 8, 8)))
	}))
	defer srv.Close()

	h := ready(t, roomy)
	h.s.SetPremium(true)
	const servers = 120
	for i := range servers {
		id := backend.ID(50000 + i)
		// Some servers have one name.
		h.s.AddGuild(backend.Guild{ID: id, Name: fmt.Sprintf("Burrow %d", i/2)}, backend.Channel{ID: id + 1000, Name: "den"})
		var stickers []backend.Sticker
		var emojis []backend.Emoji
		for j := range 20 {
			n := backend.ID(100000 + i*100 + j)
			stickers = append(stickers, backend.Sticker{ID: n, Name: fmt.Sprintf("s%d-%d", i, j), URL: fmt.Sprintf("%s/%d", srv.URL, n)})
			emojis = append(emojis, backend.Emoji{ID: n, Name: fmt.Sprintf("e%d_%d", i, j)})
		}
		h.s.SetStickers(id, stickers...)
		h.s.SetEmojis(id, emojis...)
	}
	h.wait("the servers", func() bool { return len(h.p.Read(h.m.Guilds)) >= servers })
	h.p.Do(func(u ggui.UI) { h.m.SelectGuild(u, 50000) })
	h.p.Settle(time.Second)
	count := func(prefix string) (n int) {
		for _, f := range h.p.FindAll(ggui.RoleButton) {
			if strings.HasPrefix(f.Label, prefix) {
				n++
			}
		}
		return n
	}

	reads := h.s.GuildReads()
	h.p.Tap("Open sticker picker")
	h.p.Frame()
	if !h.has("Sticker s0-0") {
		t.Error("the stickers are not there as the picker opens")
	}
	if n := count("Go to the stickers of "); n == 0 || n > 25 {
		t.Errorf("the rail has made %d of its %d buttons", n, servers)
	}
	h.wait("the pictures", func() bool { return loads() >= 12 })
	h.p.Settle(time.Second)
	h.p.Key("escape")
	h.gone("Sticker s0-0")
	before := loads()
	h.p.Tap("Open sticker picker")
	h.named("Sticker s0-0")
	time.Sleep(100 * time.Millisecond)
	h.p.Settle(time.Second)
	if n := loads(); n != before {
		t.Errorf("%d pictures were loaded again as the picker opened again", n-before)
	}
	h.typed("Search stickers", "s119-1")
	h.named("Sticker s119-1")
	if count("Go to the stickers of ") == 0 {
		t.Error("the rail is gone while something is searched for")
	}
	h.p.Key("escape")

	h.p.Tap("Add Emoji")
	h.p.Frame()
	if !h.has(":e0_0:") {
		t.Error("the emoji are not there as the picker opens")
	}
	if n := count("Go to "); n == 0 || n > 25 {
		t.Errorf("the emoji's rail has made %d buttons", n)
	}
	h.typed("Search emoji", "e119_1")
	h.named(":e119_1:")
	if n := h.s.GuildReads() - reads; n > 0 {
		t.Errorf("the servers were read %d times for the pickers", n)
	}
}

// What is typed as a picker opens is searched for, without a tap first.
func TestPickersTakeTyping(t *testing.T) {
	h := ready(t, roomy)
	for button, tab := range map[string]struct{ typed, found, gone string }{
		"Open sticker picker": {"ocean", "Sticker ocean", "Sticker sunset"},
		"Open GIF picker":     {"tea", "GIF Tea time", "Trending GIFs"},
	} {
		h.p.Tap(button)
		h.named(tab.gone)
		h.p.Settle(time.Second)
		h.p.TypeText(ggui.Mods{}, 0, tab.typed)
		h.wait("the search of "+button, func() bool { return h.has(tab.found) && !h.has(tab.gone) })
		h.p.Key("escape")
		h.gone(tab.found)
	}
}

// What a hundred events change is read once or twice, not a hundred times.
func TestEventsAreReadTogether(t *testing.T) {
	h := ready(t, desktop)
	h.p.Settle(time.Second)
	before := h.s.GuildReads()
	for i := range 100 {
		h.s.AddGuild(backend.Guild{ID: backend.ID(60000 + i), Name: "Burrow"})
	}
	h.wait("the servers", func() bool { return len(h.p.Read(h.m.Guilds)) >= 100 })
	h.p.Settle(time.Second)
	if n := h.s.GuildReads() - before; n > 10 {
		t.Errorf("the servers were read %d times", n)
	}
}

// The friends of an account of many come and go all the time: that too is
// read once or twice for many events, and the last of them is shown.
func TestContactsAreReadTogether(t *testing.T) {
	h := ready(t, desktop)
	h.p.Settle(time.Second)
	before := h.s.ContactReads()
	for i := range 100 {
		h.s.SetContacts(backend.Contact{User: backend.User{ID: 60000, Name: fmt.Sprint("wren", i)}, Relation: backend.RelationFriend})
	}
	h.wait("the last of them", func() bool {
		cs := h.p.Read(h.m.Contacts)
		return len(cs) == 1 && cs[0].User.Name == "wren99"
	})
	h.p.Settle(time.Second)
	if n := h.s.ContactReads() - before; n > 10 {
		t.Errorf("the contacts were read %d times", n)
	}
}

func TestStickerThatCannotBeDrawnIsNamed(t *testing.T) {
	p := ggui.NewProbe(stickerView(backend.Sticker{Name: "torn page", URL: "demo:torn", Lottie: true}, stickerSize), desktop)
	defer p.Close()
	if !p.WaitFor(func() bool { _, ok := p.FindText("torn page"); return ok }, 5*time.Second) {
		t.Error("nothing says which sticker it is")
	}
}

func TestLottieFilesAreKept(t *testing.T) {
	asked := map[string]int{}
	files := fileCache{limit: 2, load: func(_ context.Context, url string) ([]byte, error) {
		asked[url]++
		if url == "bad" {
			return nil, errors.New("not there")
		}
		return []byte(url), nil
	}}
	for _, url := range []string{"a", "b", "a", "c", "a", "b", "bad", "bad"} {
		got, err := files.get(t.Context(), url)
		if (err != nil) != (url == "bad") || err == nil && string(got) != url {
			t.Errorf("%s: %q, %v", url, got, err)
		}
	}
	// b was the one used longest ago when c came.
	if want := map[string]int{"a": 1, "b": 2, "c": 1, "bad": 2}; !maps.Equal(asked, want) {
		t.Errorf("asked for %v, want %v", asked, want)
	}
}

func TestGIFs(t *testing.T) {
	h := ready(t, roomy)
	h.p.Tap("Open GIF picker")
	h.named("GIFs of tea")
	h.shot("gif-categories", roomy)
	h.p.Tap("Trending GIFs")
	h.named("GIF Waves")
	h.shot("gif-picker", roomy)
	h.p.Tap("Back to the categories")
	h.p.Tap("Search GIFs")
	h.p.TypeText(ggui.Mods{}, 0, "tea")
	h.wait("the search", func() bool {
		_, waves := h.p.Find("GIF Waves")
		_, tea := h.p.Find("GIF Tea time")
		return !waves && tea
	})
	h.p.Tap("GIF Tea time")
	h.wait("the GIF", func() bool { return h.last().Content == "https://example.com/tea" })
	if !justItsPicture(h.last()) {
		t.Error("the address is shown beside its picture")
	}
	h.p.Settle(time.Second)
	h.shot("gif", roomy)
	h.p.Tap("Open GIF picker")
	h.p.Tap("Trending GIFs")
	h.named("GIF Waves")
	h.p.Tap("Back to the categories")
	h.p.Tap("Search GIFs")
	h.p.TypeText(ggui.Mods{}, 0, "nothing like it")
	h.see("No GIFs found.")
}

func TestGIFPlays(t *testing.T) {
	size := ggui.Sz(320, 240)
	draw := func(p *ggui.Probe) []byte {
		img := ggfx.NewImage(int(size.W), int(size.H))
		defer img.Deallocate()
		p.Draw(img)
		out := image.NewRGBA(img.Bounds())
		img.ReadPixels(out.Pix)
		return out.Pix
	}
	view := func(moving string) *ggui.Probe {
		p := ggui.NewProbe(pictureView(backend.Picture{URL: "demo:ocean", Moving: moving, Width: 320, Height: 240}, "waves", "", size.W, size.H, true), size)
		t.Cleanup(p.Close)
		return p
	}
	p := view("demo:moving-ocean")
	var seen [][]byte
	if !p.WaitFor(func() bool {
		p.Advance(80 * time.Millisecond)
		if now := draw(p); !slices.ContainsFunc(seen, func(b []byte) bool { return slices.Equal(b, now) }) {
			seen = append(seen, now)
		}
		return len(seen) >= 8 // no more than three are of its loading
	}, 10*time.Second) {
		t.Errorf("the GIF showed %d pictures", len(seen))
	}

	p = view("")
	if !p.WaitFor(func() bool { _, ok := p.FindSemantics(ggui.RoleImage, "waves"); return ok }, 5*time.Second) {
		t.Fatal("the still picture does not come")
	}
	still := draw(p)
	p = view("https://127.0.0.1:1/lost.gif")
	// Under the sign in the corner that says it is a GIF.
	under := 4 * int(size.W) * 40
	if !p.WaitFor(func() bool { return slices.Equal(draw(p)[under:], still[under:]) }, 5*time.Second) {
		t.Error("the still picture is not there in place of a GIF that is not")
	}
}

func TestEmojiURL(t *testing.T) {
	for animated, want := range map[bool]string{false: ".png", true: ".gif"} {
		if got := emojiURL(77, animated); got != "https://cdn.discordapp.com/emojis/77"+want+"?size=96" {
			t.Errorf("animated %t is at %q", animated, got)
		}
	}
}

// captioned is a clipboard whose picture has words beside it.
type captioned struct{ *platform.MemoryClipboard }

func (captioned) Read() string { return "https://example.com/sunset.png" }

func TestPaste(t *testing.T) {
	h := ready(t, desktop)
	var copied []string
	held := clipboardFiles
	clipboardFiles = func() []string { return copied }
	t.Cleanup(func() { clipboardFiles = held })
	clip := &platform.MemoryClipboard{}
	h.p.SetClipboard(clip)
	names := func() (out []string) {
		for _, f := range h.p.Read(h.m.Pending) {
			out = append(out, f.Name)
		}
		return out
	}
	paste := func(want ...string) {
		t.Helper()
		h.p.Key("Ctrl+V")
		if !h.p.WaitFor(func() bool { return slices.Equal(names(), want) }, 5*time.Second) {
			t.Fatalf("the message carries %v, want %v", names(), want)
		}
	}

	// The composer has the keys of a channel just opened: nothing is
	// tapped here. Text goes into the draft.
	clip.Write("some words")
	paste()
	if got := h.p.Read(h.m.Draft); got != "some words" {
		t.Fatalf("the draft is %q", got)
	}
	// A picture, as a screenshot leaves it, is attached, and shown small.
	var shot bytes.Buffer
	if err := png.Encode(&shot, demoPicture("sunset")); err != nil {
		t.Fatal(err)
	}
	clip.WriteImage(shot.Bytes())
	paste("image.png")
	// So is one that words came with, as the address a browser copies
	// beside a picture: the words are left out.
	h.p.SetClipboard(captioned{clip})
	paste("image.png", "image.png")
	if got := h.p.Read(h.m.Draft); got != "some words" {
		t.Fatalf("the draft became %q", got)
	}
	h.p.Do(func(u ggui.UI) { h.m.Detach(u, 1) })
	h.p.SetClipboard(clip)
	// So are the files a file manager copied, whose names the clipboard
	// may hold as text too.
	dir := t.TempDir()
	for name, data := range map[string]string{"notes.txt": "hello", "more notes.txt": "again"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	list := "file://" + dir + "/notes.txt\r\nfile://" + dir + "/more%20notes.txt\r\n"
	clip.Write(list)
	copied = filePaths(list)
	paste("image.png", "notes.txt", "more notes.txt")
	if got := h.p.Read(h.m.Draft); got != "some words" {
		t.Errorf("the draft became %q", got)
	}
	h.wait("its small picture", func() bool { _, ok := h.p.FindSemantics(ggui.RoleImage, "image.png"); return ok })
	h.p.Settle(time.Second)
	h.shot("pasted", desktop)

	// One that cannot be read says so.
	copied = []string{filepath.Join(dir, "gone.txt")}
	h.p.Key("Ctrl+V")
	h.wait("the note", func() bool { return strings.Contains(h.p.Read(h.m.SendErr), "gone.txt") })

	// An edit takes no files, and no picture.
	copied = filePaths(list)
	h.p.Do(func(u ggui.UI) { h.m.EditLast(u) })
	clip.WriteImage(shot.Bytes())
	h.p.Key("Ctrl+V")
	h.p.Frame()
	if got := names(); len(got) != 3 {
		t.Errorf("an edit carries %v", got)
	}
}

func TestFilePaths(t *testing.T) {
	got := filePaths("# a comment\r\nfile:///home/june/a%20b.png\r\nhttps://example.com/c.png\r\nfile://localhost/tmp/d.txt\ncopy\nfile://elsewhere/e.txt\n\n")
	if want := []string{"/home/june/a b.png", "/tmp/d.txt"}; !slices.Equal(got, want) {
		t.Errorf("files are %q, want %q", got, want)
	}
}

// The three buttons of the composer open one panel, and its tabs go from
// one kind to another.
func TestPickerTabs(t *testing.T) {
	h := ready(t, roomy)
	h.p.Tap("Open GIF picker")
	h.named("GIFs of tea")
	h.shot("gif-categories", roomy)
	h.p.Tap("Trending GIFs")
	h.named("GIF Waves")
	h.shot("gif-picker", roomy)
	h.p.Tap("Back to the categories")
	h.p.Tap("Stickers tab")
	h.named("Sticker sunset")
	h.p.Tap("Search stickers")
	h.p.Text("no such sticker")
	h.see("No stickers found.")
	h.p.Tap("Emoji tab")
	h.named("Search emoji")
	h.named("Go to Flags")
}

func TestMediaViewer(t *testing.T) {
	h := ready(t, desktop)
	h.open(fake.DemoNews)
	h.see("What a site says about itself when it is linked.")
	// The picture is under what the card says.
	said, _ := h.p.FindText("What a site says about itself when it is linked.")
	at := ggui.Pt(said.Rect.Origin.X+100, said.Rect.Origin.Y+100)

	// Its menu is the message's, and what can be done with the picture.
	h.p.ClickButton(at, ggui.MouseButtonRight)
	// It is taller than the window: what is at its foot is scrolled to.
	h.see("Reply")
	h.shot("picture-menu", desktop)
	h.p.Key("end")
	h.see("Save Image")
	h.see("Open Link")
	h.shot("picture-menu-end", desktop)
	h.p.Tap("Copy Link")
	h.wait("the link to be copied", func() bool { return ggui.CurrentClipboard().Read() == "demo:ocean" })

	// A tap on a picture opens it in the viewer, with who sent it and
	// what can be done with it.
	h.p.Click(at)
	h.named("Zoom In")
	h.named("Open in Browser")
	h.named("More")
	h.shot("viewer", desktop)
	h.p.Tap("Zoom In")
	h.named("Zoom Out")
	h.shot("viewer-zoom", desktop)
	h.p.Tap("Zoom Out")
	h.named("Zoom In")
	h.p.Tap("More")
	h.see("Copy Media Link")
	h.shot("viewer-more", desktop)
	// The picture itself is copied as a PNG.
	copied := make(chan []byte, 1)
	old := copyImage
	copyImage = func(_ context.Context, data []byte) error { copied <- data; return nil }
	defer func() { copyImage = old }()
	h.p.Tap("Copy Image")
	h.wait("the picture to be copied", func() bool { return len(copied) == 1 })
	if data := <-copied; !bytes.HasPrefix(data, []byte("\x89PNG")) {
		t.Errorf("copied %d bytes that are not a PNG", len(data))
	}
	h.p.Tap("Close")
	h.wait("the viewer to close", func() bool { return !h.has("Zoom In") })
	// A tap beside the picture closes it too.
	h.p.Click(at)
	h.named("Zoom In")
	h.p.Click(ggui.Pt(40, 400))
	h.wait("the viewer to close", func() bool { return !h.has("Zoom In") })
}

// A file to be sent can be covered, called something else and described,
// and whoever is answered left untold.
func TestModifyAttachment(t *testing.T) {
	h := ready(t, desktop)
	h.p.Set(h.m.ShowMembers, false)
	var pic bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 300, 200))
	for i := range img.Pix {
		img.Pix[i] = uint8(i / 900)
	}
	if err := png.Encode(&pic, img); err != nil {
		t.Fatal(err)
	}
	h.p.Do(func(u ggui.UI) { h.m.PasteImage(u, pic.Bytes()) })
	h.p.Tap("Spoiler Attachment image.png")

	h.see("SPOILER")
	h.shot("upload-spoiler", desktop)
	h.p.Tap("Modify Attachment image.png")
	h.see("Modify Attachment")
	h.shot("upload-modify", desktop)
	h.typed("Filename", "tea.png")
	h.typed("Description (Alt Text)", "a cup")
	h.p.Tap("Mark as spoiler")
	h.p.Tap("Save")
	f := h.p.Read(h.m.Pending)[0]
	if f.Name != "tea.png" || f.Description != "a cup" || f.Spoiler {
		t.Fatalf("the file is %q, %q, covered %v", f.Name, f.Description, f.Spoiler)
	}
	msgs := h.p.Read(h.m.Messages)
	h.p.Do(func(u ggui.UI) { h.m.StartReply(u, msgs[len(msgs)-1]) })
	h.p.Frame()
	h.p.Tap("Mention ON")
	h.named("Mention OFF")
}

// The count of letters shows once few are left, and a message with too
// many is not sent.
func TestLetterCount(t *testing.T) {
	h := ready(t, desktop)
	h.p.Set(h.m.Draft, strings.Repeat("tea time ", 210)+"ok")
	h.see("108")
	h.shot("letters-left", desktop)
	h.p.Set(h.m.Draft, strings.Repeat("a", 2005))
	h.see("-5")
	h.p.Do(h.m.Send)
	if got := h.p.Read(h.m.Draft); len(got) != 2005 {
		t.Errorf("the draft has %d letters left", len(got))
	}
}

func TestSoon(t *testing.T) {
	at := func(day, hour int) time.Time { return time.Date(2026, 12, day, hour, 0, 0, 0, time.UTC) }
	// The 31st is a Thursday.
	for now, want := range map[time.Time][]time.Time{
		at(31, 11): {at(32, 9), at(31, 13), at(35, 9)},
		at(31, 15): {at(32, 9), at(32, 13), at(35, 9)},
		at(27, 8):  {at(28, 9), at(27, 9)}, // tomorrow is the Monday
	} {
		if got := soon(now); !slices.Equal(got, want) {
			t.Errorf("at %v: %v, want %v", now, got, want)
		}
	}
}

func TestGIFTiles(t *testing.T) {
	pic := func(w, h int) backend.GIF { return backend.GIF{Preview: backend.Picture{Width: w, Height: h}} }
	tiles, height := gifTiles([]backend.GIF{pic(230, 200), pic(230, 100), pic(460, 200), pic(0, 0)})
	for i, want := range []struct {
		column int
		top    float64
	}{{0, 0}, {1, 0}, {1, 112}, {0, 212}} {
		if tiles[i].column != want.column || tiles[i].top != want.top {
			t.Errorf("tile %d is at %d, %v", i, tiles[i].column, tiles[i].top)
		}
	}
	if height != 334 {
		t.Errorf("%v high", height)
	}
}

// An emoji is put in the tone of skin that was chosen, and what is used
// is offered first.
func TestSkinTone(t *testing.T) {
	h := ready(t, desktop)
	h.p.Tap("Add Emoji")
	h.p.Tap("Select emoji skin tone, None")
	h.shot("skin-tones", desktop)
	h.p.Tap("Skin tone Medium")
	h.p.Tap("Search emoji")
	h.p.Text("thumbs down")
	h.p.Tap("thumbs down")
	h.wait("the emoji", func() bool { return h.p.Read(h.m.Draft) == "\U0001F44E\U0001F3FD " })
	if uses := h.p.Read(h.m.EmojiUses); uses["thumbsdown"] != 1 {
		t.Errorf("used: %v", uses)
	}
	rows := frequentRows(h.p.Read(h.m.EmojiUses), nil, false)
	if rows[0].Heading != frequent || rows[1].Emojis[0].Code != ":thumbsdown:" || rows[1].Emojis[1].Code != ":thumbsup:" {
		t.Errorf("offered first: %+v", rows[1])
	}
	if got := h.p.Read(h.m.Prefs()); got.SkinTone != 3 || got.EmojiUses["thumbsdown"] != 1 {
		t.Errorf("kept: %+v", got)
	}
	// A name between colons is sent as its emoji.
	if got := h.m.written("so :rocket:"); got != "so \U0001F680" {
		t.Errorf("sent %q", got)
	}
}

// A tap on a sticker tells where it is from, and what else is there.
func TestStickerCard(t *testing.T) {
	h := ready(t, desktop)
	h.s.Receive(fake.DemoGeneral, backend.Message{Author: fake.DemoFriend, Stickers: []backend.Sticker{{ID: 9100, Name: "ocean", URL: "demo:ocean"}}})
	h.wait("the sticker", func() bool { return h.sees(ggui.RoleImage, "ocean") })
	h.p.Settle(time.Second)
	node, _ := h.p.FindSemantics(ggui.RoleImage, "ocean")
	h.p.Move(node.Rect.Center())
	h.p.Settle(time.Second)
	h.see("Click to learn more")
	h.shot("sticker-tip", desktop)
	h.p.Click(node.Rect.Center())
	h.see("Get this sticker from")
	h.p.Tap("Show More Stickers")
	h.wait("another", func() bool { return h.sees(ggui.RoleImage, "forest") })
	h.p.Settle(time.Second)
	h.shot("sticker-card", desktop)
}

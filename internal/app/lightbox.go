package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"math"
	"net/url"
	"os"
	"os/exec"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/platform"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/icons"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// media is a picture of a message that the viewer shows large.
type media struct {
	pic backend.Picture
	// name is the file's name, if it has one, and link the file itself.
	name, link string
	size       int64 // of the file, if known
	// video is whether it is one, of which pic is the first picture, and
	// from where in it the viewer begins.
	video bool
	from  time.Duration
}

// mediaOf lists the pictures of a message the viewer can show, in the
// order the message shows them, and the videos that were sent with it.
func mediaOf(msg backend.Message) []media {
	var out []media
	for _, a := range msg.Attachments {
		if a.Picture.URL != "" {
			out = append(out, media{pic: a.Picture, name: a.Name, link: a.URL, size: a.Size, video: a.Video})
		}
	}
	for _, e := range msg.Embeds {
		switch {
		case e.Video:
		case e.Image.URL != "":
			out = append(out, media{pic: e.Image, link: e.Image.URL})
			for _, p := range e.More {
				out = append(out, media{pic: p, link: p.URL})
			}
		case e.Thumbnail.URL != "":
			out = append(out, media{pic: e.Thumbnail, link: e.Thumbnail.URL})
		}
	}
	return out
}

// fileName is the name a picture is saved under.
func (it media) fileName() string {
	if it.name != "" {
		return it.name
	}
	if u, err := url.Parse(it.link); err == nil {
		if base := path.Base(u.Path); base != "" && base != "." && base != "/" {
			return base
		}
	}
	return "image.png"
}

// mediaWith is a picture of a message as the message shows it, w by h
// whatever its shape and its corners rounded by radius: a tap opens it in
// the viewer, and its menu is the message's with what can be done with the
// picture, as Discord's is.
func mediaWith(m *Model, msg backend.Message, p backend.Picture, name, link string, w, h, radius float64) ggui.Widget {
	items := mediaOf(msg)
	at := 0
	for i, it := range items {
		if it.pic.URL == p.URL {
			at = i
		}
	}
	if len(items) == 0 {
		items = []media{{pic: p, name: name, link: link}}
	}
	view := pictureWith(p, name, w, h, false, radius, func(u ggui.UI) { m.showMedia(u, msg, items, at) })
	return ui.ContextMenuFunc(view, func() []ui.MenuEntry {
		entries := messageEntries(m, msg)
		if m.rightsTo(msg).react {
			// Without the emoji at its head: a menu taller than the window
			// is cut off in ggui v0.47.0, and this one is the longest.
			entries = entries[1:]
		}
		entries = append(entries, ui.MenuSeparator())
		return append(entries, mediaEntries(m, items[at])...)
	})
}

// mediaEntries are what a menu offers for a picture.
func mediaEntries(m *Model, it media) []ui.MenuEntry {
	return []ui.MenuEntry{
		ui.MenuItem("Copy Image", func(u ggui.UI) { m.copyMedia(u, it) }).Leading(lucide.Copy.Icon().Size(menuIcon)),
		ui.MenuItem("Save Image", func(u ggui.UI) { m.saveMedia(u, it) }).Leading(lucide.Download.Icon().Size(menuIcon)),
		ui.MenuItem("Copy Link", func(ggui.UI) { ggui.CurrentClipboard().Write(it.link) }).Leading(lucide.Link.Icon().Size(menuIcon)),
		ui.MenuItem("Open Link", func(ggui.UI) { _ = platform.OpenURL(it.link) }).Leading(lucide.ExternalLink.Icon().Size(menuIcon)),
	}
}

// imageCopiers are the programs that put a picture on the clipboard, each
// with the picture's PNG on its input: ggui's clipboard holds text only.
var imageCopiers = [][]string{
	{"wl-copy", "--type", "image/png"},
	{"xclip", "-selection", "clipboard", "-t", "image/png"},
}

// copyImage puts a PNG on the clipboard. It is a variable for the tests.
var copyImage = func(ctx context.Context, data []byte) error {
	for _, c := range imageCopiers {
		path, err := exec.LookPath(c[0])
		if err != nil {
			continue
		}
		cmd := exec.CommandContext(ctx, path, c[1:]...)
		cmd.Stdin = bytes.NewReader(data)
		return cmd.Run()
	}
	return errors.New("no program to copy pictures with was found (wl-copy or xclip)")
}

// copyMedia puts a picture on the clipboard, as a PNG.
func (m *Model) copyMedia(u ggui.UI, it media) {
	m.port.Post(func(u ggui.UI) {
		u.Async(it, func(ctx context.Context, it media) (struct{}, error) {
			ctx, cancel := context.WithTimeout(ctx, time.Minute)
			defer cancel()
			data, err := mediaBytes(ctx, it.link)
			if err != nil {
				return struct{}{}, err
			}
			// Whatever it was sent as, it is copied as a PNG, which every
			// program that takes a picture takes.
			if img, _, err := image.Decode(bytes.NewReader(data)); err == nil {
				var buf bytes.Buffer
				if err := png.Encode(&buf, img); err == nil {
					data = buf.Bytes()
				}
			}
			return struct{}{}, copyImage(ctx, data)
		}, func(u ggui.UI, _ struct{}, err error) {
			if err != nil {
				u.Set(m.SendErr, "The image was not copied: "+err.Error())
			}
		})
	})
}

// saveMedia asks where to keep a picture and writes it there.
func (m *Model) saveMedia(u ggui.UI, it media) {
	dialogs, title, what := ggui.CurrentHost().Dialogs(), "Save Image", "image"
	if it.video {
		title, what = "Save Video", "video"
	}
	u.Async(it, func(ctx context.Context, it media) (struct{}, error) {
		to, err := dialogs.SaveFile(platform.FileDialog{Title: title, FileName: it.fileName()})
		if errors.Is(err, platform.ErrCanceled) || (err == nil && to == "") {
			return struct{}{}, nil
		}
		if err != nil {
			return struct{}{}, err
		}
		ctx, cancel := context.WithTimeout(ctx, time.Minute)
		defer cancel()
		data, err := mediaBytes(ctx, it.link)
		if err != nil {
			return struct{}{}, err
		}
		return struct{}{}, os.WriteFile(to, data, 0o644)
	}, func(u ggui.UI, _ struct{}, err error) {
		if err != nil {
			u.Set(m.SendErr, "The "+what+" was not saved: "+err.Error())
		}
	})
}

// mediaBytes is a picture's file as it was sent.
func mediaBytes(ctx context.Context, link string) ([]byte, error) {
	if name, ok := strings.CutPrefix(link, "demo:"); ok {
		var buf bytes.Buffer
		err := png.Encode(&buf, demoPicture(name))
		return buf.Bytes(), err
	}
	body, err := fetch(ctx, link)
	if err != nil {
		return nil, err
	}
	defer body.Close()
	return io.ReadAll(body)
}

// The viewer is laid out as Discord's: who sent the picture and what can
// be done with it across the top, and the picture in the room between
// that and as much again at the foot.
const (
	viewerPadX   = 24
	viewerPadY   = 36
	viewerBar    = 40
	viewerGap    = 12
	viewerZoom   = 2.5
	viewerButton = 32
)

var (
	viewerScrim = color.RGBA{A: 0xd9}
	viewerFill  = color.RGBA{0x17, 0x17, 0x1c, 0xff}
	viewerEdge  = color.NRGBA{0xff, 0xff, 0xff, 0x29}
	viewerInk   = color.RGBA{0xdf, 0xe0, 0xe6, 0xff}
	viewerQuiet = color.RGBA{0x94, 0x95, 0xa0, 0xff}
	// viewerMark is of the icons of its buttons.
	viewerMark = color.RGBA{0x96, 0x97, 0x9e, 0xff}
	// viewerTool is a button of the viewer's bar, dark whatever the theme.
	viewerTool = buttonLook("viewer-tool", func(*theme.Theme) ui.ButtonStyle {
		return ui.ButtonStyle{Hover: color.NRGBA{0xff, 0xff, 0xff, 0x1f}, Label: viewerInk}
	})
	viewerClose = buttonLook("viewer-close", func(*theme.Theme) ui.ButtonStyle {
		return ui.ButtonStyle{Fill: viewerFill, Hover: color.RGBA{0x2c, 0x2c, 0x33, 0xff}, Label: viewerInk}
	})
)

// showMedia opens the viewer on one of a message's pictures.
func (m *Model) showMedia(u ggui.UI, msg backend.Message, items []media, at int) {
	if len(items) == 0 {
		return
	}
	type view struct {
		at   int
		zoom bool
		room ggui.Size
	}
	index, zoom, room := ggui.State(min(max(at, 0), len(items)-1)), ggui.State(false), ggui.State(ggui.Size{})
	// panX and panY are how far the zoomed picture is moved in the window.
	panX, panY := ggui.State(0.0), ggui.State(0.0)
	shown := ggui.Derived(func(r ggui.Read) view { return view{r.Get(index), r.Get(zoom), r.Get(room)} })
	var overlay ggui.OverlayHandle
	shut := func(ggui.UI) { overlay.Dismiss() }
	step := func(by int) ggui.Action {
		return func(u ggui.UI) { u.Set(index, (u.Peek(index)+by+len(items))%len(items)) }
	}
	tool := func(name string, icon *icons.Widget, do ggui.Action) *ui.ButtonWidget {
		return ui.ButtonWith(icon.Size(16).Color(viewerMark), do).Variant(viewerTool).Pad(0).Radius(8).Name(name)
	}
	sized := func(w ggui.Widget) ggui.Widget { return widget.Box(w).Size(viewerButton, viewerButton) }
	// fitted is how large a picture is shown in the room the window has:
	// never larger than it is.
	fitted := func(it media, v view) (w, h float64) {
		return fitWithin(it.pic.Width, it.pic.Height,
			max(v.room.W-2*viewerPadX, 1), max(v.room.H-2*(viewerPadY+viewerBar+viewerGap), 1))
	}
	// The videos have players of their own here.
	films := map[int]*film{}
	filmAt := func(i int) *film {
		f, ok := films[i]
		if !ok {
			it := items[i]
			f = newFilm(m, it.name, it.link, it.pic, 0)
			f.at = ggui.State(it.from)
			films[i] = f
		}
		return f
	}
	image := func(it media, w, h float64) ggui.Widget {
		load := func(url string, pw, ph float64) *widget.AsyncImageWidget {
			if it.pic.Width > 0 && it.pic.Height > 0 {
				url = backend.Resized(url, min(int(pw*2), it.pic.Width), min(int(ph*2), it.pic.Height))
			}
			return widget.AsyncImage(url).Loader(loadImage).Size(w, h).Fit(ggui.FitContain).Alt(it.name)
		}
		// The small one the message shows is there at once.
		sw, sh := fitWithin(it.pic.Width, it.pic.Height, mediaMaxWidth, mediaMaxHeight)
		small := load(it.pic.URL, sw, sh).Placeholder(widget.EmptyBox().Size(w, h).Fill(color.RGBA{0x20, 0x20, 0x26, 0xff}))
		return load(cmp(it.pic.Moving, it.pic.URL), w, h).Placeholder(small).Fallback(small)
	}
	// zoomIn zooms the shown picture about its middle.
	zoomIn := func(u ggui.UI) {
		v := u.Peek(shown)
		w, h := fitted(items[v.at], v)
		u.Set(panX, max(w*viewerZoom-v.room.W, 0)/2)
		u.Set(panY, max(h*viewerZoom-v.room.H, 0)/2)
		u.Set(zoom, true)
	}
	menu := func(it media) func() []ui.MenuEntry { return func() []ui.MenuEntry { return mediaEntries(m, it) } }

	// Who sent it gives way to the picture once that is zoomed.
	author := ggui.If(ggui.Map(zoom, func(on bool) bool { return !on }), func() ggui.Widget {
		return widget.Row(
			picture(msg.Author.AvatarURL, msg.Author.Name, viewerBar, viewerBar/2),
			widget.Column(
				widget.Text(msg.Author.Name).Size(16).Weight(ggui.WeightMedium).Color(nameInk(msg.Author)).NoWrap().Ellipsis(),
				widget.Text(m.stamp(msg.Time)).Size(12).Weight(ggui.WeightMedium).Color(viewerQuiet).NoWrap(),
			).Gap(0),
		).Gap(viewerGap).Align(widget.AlignCenter)
	})
	tools := ggui.View(shown, func(v view) ggui.Widget {
		it := items[v.at]
		zoomName, zoomIcon := "Zoom In", lucide.ZoomIn.Icon()
		if v.zoom {
			zoomName, zoomIcon = "Zoom Out", lucide.ZoomOut.Icon()
		}
		offers := []ui.MenuEntry{ui.MenuItem("Copy Media Link", func(ggui.UI) { ggui.CurrentClipboard().Write(it.link) }).Leading(lucide.Link.Icon().Size(16))}
		if !it.video {
			offers = append([]ui.MenuEntry{ui.MenuItem("Copy Image", func(u ggui.UI) { m.copyMedia(u, it) }).Leading(lucide.Copy.Icon().Size(16))},
				append(offers, ui.MenuItem("Save Image", func(u ggui.UI) { m.saveMedia(u, it) }).Leading(lucide.Download.Icon().Size(16)))...)
		}
		more := ui.MenuWith(lucide.Ellipsis.Icon().Size(16).Color(viewerMark), append(offers, ui.Submenu("View Details", details(it)...))...).Name("More")
		more.Trigger().Variant(viewerTool).Pad(0).Radius(8)
		var first, save ggui.Widget = ggui.Empty(), ggui.Empty()
		if it.video {
			save = ui.Tooltip(sized(tool("Save Video", lucide.Download.Icon(), func(u ggui.UI) { m.saveMedia(u, it) })), "Save Video")
		} else {
			first = ui.Tooltip(sized(tool(zoomName, zoomIcon, func(u ggui.UI) {
				if u.Peek(zoom) {
					u.Set(zoom, false)
				} else {
					zoomIn(u)
				}
			}).Selected(v.zoom)), zoomName)
		}
		buttons := []ggui.Widget{
			ui.Tooltip(sized(tool("Forward", lucide.Forward.Icon(), func(ggui.UI) {
				overlay.Dismiss()
				m.port.Post(func(u ggui.UI) { m.forwardDialog(u, msg) })
			})), "Forward"),
			ui.Tooltip(sized(tool("Open in Browser", lucide.ExternalLink.Icon(), func(ggui.UI) { _ = platform.OpenURL(it.link) })), "Open in Browser"),
			ui.Tooltip(sized(more), "More"),
		}
		if it.video {
			buttons = slices.Insert(buttons, 1, save)
		} else {
			buttons = slices.Insert(buttons, 0, first)
		}
		return widget.Box(widget.Row(buttons...).Gap(4)).Pad(3).Radius(12).Fill(viewerFill).Border(1, viewerEdge)
	})
	closer := widget.Box(ui.ButtonWith(lucide.X.Icon().Size(20).Color(viewerMark), shut).Variant(viewerClose).Pad(0).Radius(12).Name("Close")).
		Size(viewerBar, viewerBar)
	bar := widget.Row(widget.Expanded(widget.Align(author).Left()), tools, closer).Gap(viewerGap).Align(widget.AlignCenter)

	// The picture as it fits, between the bar and as much again below.
	stage := ggui.View(shown, func(v view) ggui.Widget {
		if v.zoom || v.room.W <= 0 || v.room.H <= 0 {
			return widget.EmptyBox()
		}
		it := items[v.at]
		w, h := fitted(it, v)
		var img ggui.Widget
		if it.video {
			img = filmLarger(filmAt(v.at), w, h)
		} else {
			img = ui.ContextMenuFunc(widget.Pointer(image(it, w, h)).Cursor(ggui.CursorShapePointer).OnTap(zoomIn), menu(it))
		}
		if len(items) == 1 {
			return widget.Center(img)
		}
		arrow := func(name string, icon *icons.Widget, by int) ggui.Widget {
			return widget.Box(ui.ButtonWith(icon.Size(20).Color(viewerMark), step(by)).Variant(viewerClose).Pad(0).Radius(12).Name(name)).Size(40, 40)
		}
		// The picture is in the middle of the window whatever its width,
		// and the arrows are over it where they must be.
		return widget.Stack(widget.Center(img)).Expand().
			Over(widget.Align(arrow("Previous", lucide.ArrowLeft.Icon(), -1)).At(0, .5)).
			Over(widget.Align(arrow("Next", lucide.ArrowRight.Icon(), 1)).At(1, .5))
	})
	// Zoomed, the picture has the whole window and is larger than it: it
	// is moved under the pointer, which is over the part it looks at.
	zoomed := ggui.View(shown, func(v view) ggui.Widget {
		if !v.zoom || v.room.W <= 0 || v.room.H <= 0 {
			return ggui.Empty()
		}
		it := items[v.at]
		w, h := fitted(it, v)
		w, h = w*viewerZoom, h*viewerZoom
		follow := func(ev ggui.PointerEvent) {
			x, y := max(w-v.room.W, 0)*ev.Pos.X/v.room.W, max(h-v.room.H, 0)*ev.Pos.Y/v.room.H
			ggui.RunAction(func(u ggui.UI) {
				u.Set(panX, x)
				u.Set(panY, y)
			})
		}
		img := ui.ContextMenuFunc(widget.Pointer(image(it, w, h)).Cursor(ggui.CursorShapeMove).OnMove(follow).
			OnTap(ggui.SetTo(zoom, false)), menu(it))
		clear := color.RGBA{}
		return widget.Scroll(widget.Scroll(widget.Center(img)).Horizontal().Bar(clear).BindOffset(panX)).Bar(clear).BindOffset(panY)
	})

	// All the pictures of the message are at the foot, the others dimmed.
	strip := ggui.View(shown, func(v view) ggui.Widget {
		if len(items) == 1 || v.zoom {
			return ggui.Empty()
		}
		small := make([]ggui.Widget, len(items))
		for i, it := range items {
			round := ggui.AllCorners(2)
			if i == 0 {
				round.TopLeft, round.BottomLeft = 8, 8
			}
			if i == len(items)-1 {
				round.TopRight, round.BottomRight = 8, 8
			}
			name := fmt.Sprintf("Item %d of %d", i+1, len(items))
			small[i] = viewerThumb(it, round, name, i == v.at, ggui.SetTo(index, i))
		}
		return widget.Center(widget.Row(small...).Gap(2))
	})

	overlay = u.Present(ggui.NewOverlay(ggui.OverlaySpec{
		Layer: ggui.LayerModal, Modal: true, TrapFocus: true, DismissOnEsc: true, DismissOnScrim: true,
		Scrim: viewerScrim,
		Build: func(func()) ggui.Widget {
			// A tap beside the picture closes the viewer.
			back := widget.Pointer(widget.EmptyBox()).OnTap(shut)
			// The arrow keys step through the pictures, as in Discord.
			return widget.Shortcut(widget.Measured(widget.Stack(back).Expand().Over(zoomed).Over(widget.Column(
				widget.Padding(bar, viewerPadY, viewerPadX, viewerGap, viewerPadX),
				widget.Expanded(widget.Padding(stage, 0, viewerPadX)),
				widget.Padding(widget.Box(strip).Height(viewerBar), viewerGap, viewerPadX, viewerPadY, viewerPadX),
			).Stretch()), room), ggui.MustChord("left"), func() { ggui.RunAction(step(-1)) }).
				Add(ggui.MustChord("right"), func() { ggui.RunAction(step(1)) })
		},
	}))
}

// viewerThumb is one of the pictures at the foot of the viewer: dim unless
// it is the one shown, and less so under the pointer.
func viewerThumb(it media, round ggui.Corners, name string, on bool, act ggui.Action) ggui.Widget {
	const side = 40
	hover := ggui.State(false)
	pic := widget.AsyncImage(backend.Resized(it.pic.URL, 2*side, 2*side)).Loader(loadImage).Size(side, side).Fit(ggui.FitCover).Alt(name)
	var face ggui.Widget = pic
	if !on {
		dim := ggui.TweenOf(ggui.Map(hover, func(over bool) float64 {
			if over {
				return .15
			}
			return .5
		}), 200*time.Millisecond).Easing(ggui.EaseInOut)
		face = widget.Stack(pic).Expand().Over(widget.Opacity(widget.EmptyBox().Fill(color.Black), .5).BindOpacity(dim))
	}
	return widget.Semantics(widget.Within(widget.Pointer(widget.Box(face).Size(side, side).Corners(round).Clip().Fill(color.RGBA{0x17, 0x17, 0x1c, 0xff})).
		Cursor(ggui.CursorShapePointer).OnTap(act)).OnHover(func(over bool) { ggui.RunAction(ggui.SetTo(hover, over)) }), ggui.RoleButton, name)
}

// details are what the viewer tells of a picture's file.
func details(it media) []ui.MenuEntry {
	size := fmt.Sprintf("%dx%d", it.pic.Width, it.pic.Height)
	if it.size > 0 {
		size += " (" + roughSize(it.size) + ")"
	}
	return []ui.MenuEntry{
		ui.MenuItem("Filename", nil).Description(it.fileName()),
		ui.MenuItem("Size", nil).Description(size),
	}
}

// roughSize is the size of a file in whole megabytes, as Discord tells it
// there.
func roughSize(n int64) string {
	mb := (max(n, 1) + 1024*1000 - 1) / (1024 * 1000)
	if mb < 1000 {
		return fmt.Sprintf("%d MB", mb)
	}
	return fmt.Sprintf("%.4g GB", math.Round(float64(mb)/100)/10)
}

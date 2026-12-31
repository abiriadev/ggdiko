package app

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/color/palette"
	"image/draw"
	"image/gif"
	_ "image/jpeg" // the formats Discord's CDN serves on request
	_ "image/png"
	"io"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/widget"
	_ "golang.org/x/image/webp"
)

// maxImageBytes bounds what one picture may take to download.
const maxImageBytes = 8 << 20

var imageClient = &http.Client{Timeout: 30 * time.Second}

// loadImage fetches and decodes the picture at url. It is the loader of
// every remote image the client shows, and has one that moves played:
// a GIF, a PNG or a WebP.
func loadImage(ctx context.Context, url string) (image.Image, error) {
	if name, ok := strings.CutPrefix(url, "demo:"); ok {
		if name, ok := strings.CutPrefix(name, "moving-"); ok {
			return demoMoving(name)
		}
		return demoPicture(name), nil
	}
	body, err := fetch(ctx, url)
	if err != nil {
		return nil, err
	}
	defer body.Close()
	// One that is cut short plays as far as it goes.
	data, err := io.ReadAll(io.LimitReader(body, maxImageBytes))
	if err != nil {
		return nil, err
	}
	return widget.DecodeFrames(data)
}

// loadStill is loadImage for a picture that is not to move: of one that
// does, its first frame.
func loadStill(ctx context.Context, url string) (image.Image, error) {
	if name, ok := strings.CutPrefix(url, "demo:"); ok {
		return demoPicture(strings.TrimPrefix(name, "moving-")), nil
	}
	body, err := fetch(ctx, url)
	if err != nil {
		return nil, err
	}
	defer body.Close()
	data, err := io.ReadAll(io.LimitReader(body, maxImageBytes))
	if err != nil {
		return nil, err
	}
	if still, _, err := image.Decode(bytes.NewReader(data)); err == nil {
		return still, nil
	}
	return widget.DecodeFrames(data)
}

// touched draws what build makes of whether the pointer is over it: a
// picture that moves only then.
func touched(build func(over bool) ggui.Widget) ggui.Widget {
	return ggui.Component(func(ggui.Build) ggui.Widget {
		over := ggui.State(false)
		return widget.Within(ggui.View(over, build)).OnHover(func(on bool) { ggui.RunAction(ggui.SetTo(over, on)) })
	})
}

// fetch opens the file at url, for the caller to close.
func fetch(ctx context.Context, url string) (io.ReadCloser, error) {
	if strings.HasPrefix(url, "data:") {
		data, err := dataOf(url)
		return io.NopCloser(bytes.NewReader(data)), err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := imageClient.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("load image: %s", resp.Status)
	}
	return resp.Body, nil
}

// demoPicture draws the picture a demo: address names: a gradient in the
// colors of its name. The demo's pictures need no network.
func demoPicture(name string) image.Image {
	if name == "ring" {
		return demoRing()
	}
	if name == "petals" {
		return demoPetals()
	}
	palettes := map[string][2]color.RGBA{
		"sunset": {{0xff, 0x8a, 0x3d, 0xff}, {0x5b, 0x2a, 0x86, 0xff}},
		"forest": {{0x9b, 0xd7, 0x70, 0xff}, {0x1d, 0x4d, 0x3a, 0xff}},
		"ocean":  {{0x7f, 0xd8, 0xf5, 0xff}, {0x1b, 0x3a, 0x8f, 0xff}},
	}
	p, ok := palettes[name]
	if !ok {
		p = [2]color.RGBA{{0x88, 0x88, 0x88, 0xff}, {0x33, 0x33, 0x33, 0xff}}
	}
	const w, h = 320, 240
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	mix := func(a, b uint8, t float64) uint8 { return uint8(float64(a)*(1-t) + float64(b)*t) }
	for y := range h {
		for x := range w {
			t := (float64(x)/w + float64(y)/h) / 2
			img.SetRGBA(x, y, color.RGBA{mix(p[0].R, p[1].R, t), mix(p[0].G, p[1].G, t), mix(p[0].B, p[1].B, t), 0xff})
		}
	}
	return img
}

// demoMoving is the picture name with a light passing over it, as an
// animated GIF.
func demoMoving(name string) (image.Image, error) {
	const frames = 12
	still := demoPicture(name)
	size := image.Rect(0, 0, still.Bounds().Dx()/2, still.Bounds().Dy()/2)
	var out gif.GIF
	for i := range frames {
		img := image.NewRGBA(size)
		for y := range size.Max.Y {
			for x := range size.Max.X {
				r, g, b, _ := still.At(x*2, y*2).RGBA()
				// How far the light is, around the edge.
				d := (x + y/2 - i*size.Max.X/frames + 2*size.Max.X) % size.Max.X
				light := uint32(max(0, 24-min(d, size.Max.X-d))) * 5
				up := func(v uint32) uint8 { return uint8(min(v>>8+light, 0xff)) }
				img.SetRGBA(x, y, color.RGBA{up(r), up(g), up(b), 0xff})
			}
		}
		frame := image.NewPaletted(size, palette.Plan9)
		draw.FloydSteinberg.Draw(frame, size, img, image.Point{})
		out.Image, out.Delay = append(out.Image, frame), append(out.Delay, 8)
	}
	var file bytes.Buffer
	if err := gif.EncodeAll(&file, &out); err != nil {
		return nil, err
	}
	return widget.DecodeFrames(file.Bytes())
}

// demoPetals draws the demo's profile effect: petals along its edges and
// nothing in its middle, at the shape Discord's effects have.
func demoPetals() image.Image {
	const w, h = 225, 440
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := range 44 {
		// Where a petal is comes of its number, the same each time.
		x, y := float64(i*37%28), float64(i*61%h)
		if i%2 == 0 {
			x = w - x
		}
		for dy := -5; dy <= 5; dy++ {
			for dx := -7; dx <= 7; dx++ {
				if px, py := float64(dx)/7, float64(dy)/5; px*px+py*py <= 1 {
					img.SetRGBA(int(x)+dx, int(y)+dy, color.RGBA{0xe6, uint8(0x80 + i%5*12), 0xb0, 0xe6})
				}
			}
		}
	}
	return img
}

// demoRing draws the demo's avatar decoration: a ring with nothing in
// its middle, as Discord's frames are.
func demoRing() image.Image {
	const size = 192
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	mid := float64(size-1) / 2
	for y := range size {
		for x := range size {
			dx, dy := float64(x)-mid, float64(y)-mid
			d := math.Sqrt(dx*dx + dy*dy)
			if d < mid*0.82 || d > mid*0.97 {
				continue
			}
			// Gold, turning to pink around the ring.
			t := (math.Atan2(dy, dx) + math.Pi) / (2 * math.Pi)
			img.SetRGBA(x, y, color.RGBA{0xff, uint8(0xd0 - 0x70*t), uint8(0x40 + 0x90*t), 0xff})
		}
	}
	return img
}

package app

import (
	"context"
	"fmt"
	"image"
	"image/color"
	_ "image/gif" // the formats Discord's CDN serves on request
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"strings"
	"time"

	_ "golang.org/x/image/webp"
)

// maxImageBytes bounds what one picture may take to download.
const maxImageBytes = 8 << 20

var imageClient = &http.Client{Timeout: 30 * time.Second}

// loadImage fetches and decodes the picture at url. It is the loader of
// every remote image the client shows.
func loadImage(ctx context.Context, url string) (image.Image, error) {
	if name, ok := strings.CutPrefix(url, "demo:"); ok {
		return demoPicture(name), nil
	}
	body, err := fetch(ctx, url)
	if err != nil {
		return nil, err
	}
	defer body.Close()
	// Decoded as it arrives: a GIF is read no further than its first
	// picture.
	img, _, err := image.Decode(io.LimitReader(body, maxImageBytes))
	return img, err
}

// fetch opens the file at url, for the caller to close.
func fetch(ctx context.Context, url string) (io.ReadCloser, error) {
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

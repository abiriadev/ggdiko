package live

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"image/jpeg"
	"log/slog"
	"net/url"
	"time"

	"github.com/diamondburned/arikawa/v3/api"
	"github.com/ggstaxx/ggvd"
	"golang.org/x/image/draw"
)

// While the account shares its screen, those who do not watch it see a
// still picture of it: the one who shares sends it now and then, as
// Discord's own client does.
const (
	stillFirst  = 3 * time.Second
	stillEvery  = 5 * time.Minute
	stillWidth  = 512
	stillHeight = 288
)

// stillClock says which of the pictures of a screen is to be sent.
type stillClock struct{ next time.Time }

// due is a small copy of the frame when another picture is due, and else
// nil.
func (c *stillClock) due(frame *ggvd.Frame) image.Image {
	now := time.Now()
	if c.next.IsZero() {
		c.next = now.Add(stillFirst)
	}
	if now.Before(c.next) || !frame.InMemory() || !frame.Format.IsRGB() {
		return nil
	}
	c.next = now.Add(stillEvery)
	return stillOf(frame)
}

// stillOf is a frame no larger than a still picture is.
func stillOf(frame *ggvd.Frame) image.Image {
	from := image.NewRGBA(image.Rect(0, 0, frame.Width, frame.Height))
	blueFirst := frame.Format == ggvd.FormatBGRA || frame.Format == ggvd.FormatBGRX
	plane := frame.Planes[0]
	for y := range frame.Height {
		line := from.Pix[y*from.Stride:][:4*frame.Width]
		copy(line, plane.Data[y*plane.Stride:])
		for x := 0; x < len(line); x += 4 {
			if blueFirst {
				line[x], line[x+2] = line[x+2], line[x]
			}
			line[x+3] = 0xff
		}
	}
	scale := min(1, float64(stillWidth)/float64(frame.Width), float64(stillHeight)/float64(frame.Height))
	small := image.NewRGBA(image.Rect(0, 0, max(1, int(float64(frame.Width)*scale)), max(1, int(float64(frame.Height)*scale))))
	draw.ApproxBiLinear.Scale(small, small.Bounds(), from, from.Bounds(), draw.Src, nil)
	return small
}

// sendStill has the others see a picture of the screen of a key.
func (s *Session) sendStill(key string, still image.Image) {
	var file bytes.Buffer
	if err := jpeg.Encode(&file, still, &jpeg.Options{Quality: 80}); err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	body := map[string]any{"thumbnail": "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(file.Bytes())}
	if err := s.ask(ctx, nil, "POST", api.Endpoint+"streams/"+url.PathEscape(key)+"/preview", body); err != nil {
		slog.Warn("the still picture of the screen", "err", err)
	}
}

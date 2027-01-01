package app

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/ironpark/ggui"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/backend/fake"
)

// pngNet answers everything with a small picture.
type pngNet struct{}

func (pngNet) RoundTrip(r *http.Request) (*http.Response, error) {
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 8, 8))); err != nil {
		return nil, err
	}
	return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"image/png"}}, Body: io.NopCloser(&b), Request: r}, nil
}

// Rows with pictures that move pass under the pointer, which starts and
// stops them, while the list scrolls by more than a window at a time.
func TestScrollMovingFacesUnderThePointer(t *testing.T) {
	was := imageClient.Transport
	imageClient.Transport = pngNet{}
	defer func() { imageClient.Transport = was }()
	h := ready(t, desktop)
	at := time.Now().Add(-48 * time.Hour)
	for i := range 120 {
		who := fake.DemoFriend
		who.ID, who.Name = backend.ID(7100+i%7), fmt.Sprint("Guest ", i%7)
		who.AvatarURL = fmt.Sprintf("https://cdn.discordapp.com/avatars/%d/a_%d.png?size=128", who.ID, i%7)
		who.Decoration = fmt.Sprintf("https://cdn.discordapp.com/avatar-decoration-presets/a_%d.png?size=96&passthrough=false", i%7)
		msg := backend.Message{Author: who, Content: fmt.Sprint("line ", i), Time: at.Add(time.Duration(i) * 10 * time.Minute)}
		if i%3 == 0 {
			msg.Components = []backend.Component{{Kind: backend.ComponentCheckpoint, Checkpoint: &backend.Checkpoint{Stats: &backend.CheckpointStats{Messages: i}}}}
		}
		h.s.Seed(fake.DemoRandom, msg)
	}
	h.p.Do(func(u ggui.UI) { h.m.SelectChannel(u, fake.DemoRandom) })
	h.see("line 119")
	for i := range 30 {
		by := 2500.0
		if i%20 >= 14 {
			by = -1700
		}
		h.p.ScrollPixels(ggui.Pt(700, 400), ggui.Pt(0, by), ggui.Mods{})
		h.p.WaitFor(func() bool { return false }, time.Duration(i%4)*60*time.Millisecond)
	}
}

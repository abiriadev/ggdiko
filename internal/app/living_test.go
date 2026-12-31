package app

import (
	"bytes"
	"image"
	"image/png"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/backend/fake"
)

// asked answers every request for a picture, and keeps what was asked for.
type asked struct {
	sync.Mutex
	urls []string
}

func (a *asked) RoundTrip(r *http.Request) (*http.Response, error) {
	a.Lock()
	a.urls = append(a.urls, r.URL.String())
	a.Unlock()
	var out bytes.Buffer
	png.Encode(&out, image.NewNRGBA(image.Rect(0, 0, 4, 4)))
	return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(&out), Request: r}, nil
}

func (a *asked) has(part string) bool {
	a.Lock()
	defer a.Unlock()
	return slices.ContainsFunc(a.urls, func(u string) bool { return strings.Contains(u, part) })
}

// A picture and a frame that move are still until the pointer is over the
// row they are in.
func TestLivingFace(t *testing.T) {
	net := &asked{}
	was := imageClient.Transport
	imageClient.Transport = net
	defer func() { imageClient.Transport = was }()

	h := ready(t, desktop)
	// Pictures are kept for as long as the program runs: each run of the
	// test has its own.
	face := "a_" + strconv.FormatInt(time.Now().UnixNano(), 16)
	who := fake.DemoFriend
	who.ID, who.Name = 7001, "Wren"
	who.AvatarURL = "https://cdn.discordapp.com/avatars/7001/" + face + ".png?size=128"
	who.Decoration = "https://cdn.discordapp.com/avatar-decoration-presets/" + face + ".png?size=96&passthrough=false"
	h.s.Receive(fake.DemoGeneral, backend.Message{Author: who, Content: "good morning"})
	h.see("good morning")
	h.wait("the still picture", func() bool { return net.has(face+".png?size=128") && net.has("passthrough=false") })
	if net.has(".gif") || net.has("passthrough=true") {
		t.Fatal("the moving picture was asked for with no pointer over it")
	}
	at, ok := h.p.FindText("good morning")
	if !ok {
		t.Fatal("no message")
	}
	h.p.Move(at.Rect.Center())
	h.p.Advance(100 * time.Millisecond)
	h.wait("the moving picture", func() bool { return net.has(face+".gif?size=128") && net.has("passthrough=true") })
}

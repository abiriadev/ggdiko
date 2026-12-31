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

	"github.com/ironpark/ggui"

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

// A conversation wears the nameplate of the other while the pointer is
// over it or it is the shown one, and else goes without.
func TestConversationNameplate(t *testing.T) {
	h := ready(t, desktop)
	h.p.Do(h.m.OpenFriends)
	h.named("Marlow")
	// The account's own bar at the bottom has one too, which shows that
	// they are found.
	own := 0
	plates := func() int {
		n := 0
		own = 0
		for _, node := range h.p.Semantics().Nodes(ggui.RoleImage) {
			switch {
			case node.Name != "Nameplate":
			case node.Rect.Origin.Y < 600:
				n++
			default:
				own++
			}
		}
		return n
	}
	h.wait("the account's own nameplate", func() bool { plates(); return own == 1 })
	if n := plates(); n != 0 {
		t.Errorf("%d nameplates on conversations left alone", n)
	}
	row, _ := h.p.Find("Marlow")
	h.p.Move(row.Center())
	h.wait("the nameplate", func() bool { return plates() == 1 })
	h.shot("dm-plate", desktop)
	h.p.Move(ggui.Pt(700, 700))
	h.wait("no nameplate", func() bool { return plates() == 0 })
}

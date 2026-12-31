package voice

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestSealAndOpen(t *testing.T) {
	key := bytes.Repeat([]byte{7}, 32)
	for _, mode := range []string{modeAES, modeXChaCha} {
		s, err := newSealer(mode, key)
		if err != nil {
			t.Fatal(err)
		}
		packet := s.seal(9, 960, 42, []byte("opus"))
		if packet[0] != 0x80 || packet[1] != opusPayload || !bytes.Equal(packet[len(packet)-4:], []byte{0, 0, 0, 1}) {
			t.Errorf("%s: the packet is % x", mode, packet)
		}
		got, err := s.open(packet)
		if err != nil || got.sequence != 9 || got.timestamp != 960 || got.ssrc != 42 || string(got.payload) != "opus" {
			t.Errorf("%s: opened %+v, %v", mode, got, err)
		}
		packet[13] ^= 1
		if _, err := s.open(packet); err == nil {
			t.Errorf("%s: a changed packet opens", mode)
		}
		if _, err := s.open(packet[:20]); err == nil {
			t.Errorf("%s: a short packet opens", mode)
		}
	}
	if _, err := newSealer("xsalsa20_poly1305", key); err == nil {
		t.Error("an old mode is taken")
	}
	if m, err := pickMode([]string{"x", modeXChaCha, modeAES}); m != modeAES || err != nil {
		t.Errorf("picked %q, %v", m, err)
	}
	if _, err := pickMode([]string{"x"}); err == nil {
		t.Error("an unknown mode is picked")
	}
}

// extended is a packet as Discord's clients send it: with a header
// extension, whose content is encrypted before the sound, and padding.
func extended(s *sealer, sequence uint16, ssrc uint32, payload []byte) []byte {
	header := []byte{0x80 | 0x10 | 0x20, opusPayload, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0xbe, 0xde, 0, 2}
	binary.BigEndian.PutUint16(header[2:], sequence)
	binary.BigEndian.PutUint32(header[4:], uint32(sequence)*SamplesPerFrame)
	binary.BigEndian.PutUint32(header[8:], ssrc)
	plain := append([]byte{0x10, 0x55, 0x90, 0x02, 0, 0, 0, 0}, payload...)
	plain = append(plain, 0, 0, 3)
	counter := []byte{0, 0, 1, byte(sequence)}
	return append(s.aead.Seal(header, s.nonce(counter), plain, header), counter...)
}

func TestOpenWithExtension(t *testing.T) {
	s, _ := newSealer(modeXChaCha, bytes.Repeat([]byte{1}, 32))
	got, err := s.open(extended(s, 3, 77, []byte("sound")))
	if err != nil || string(got.payload) != "sound" || got.sequence != 3 || got.ssrc != 77 {
		t.Errorf("opened %+v (%q), %v", got, got.payload, err)
	}
}

func TestDiscovery(t *testing.T) {
	ask := discoveryPacket(5)
	if len(ask) != 74 || !bytes.Equal(ask[:8], []byte{0, 1, 0, 70, 0, 0, 0, 5}) {
		t.Errorf("asked % x", ask)
	}
	answer := make([]byte, 74)
	answer[1] = 2
	copy(answer[8:], "203.0.113.9")
	binary.BigEndian.PutUint16(answer[72:], 50123)
	if a, p, err := readDiscovery(answer); a != "203.0.113.9" || p != 50123 || err != nil {
		t.Errorf("read %q %d %v", a, p, err)
	}
	if _, _, err := readDiscovery(ask); err == nil {
		t.Error("a question reads as an answer")
	}
}

// server is a voice server for tests, with no DAVE: it agrees a call as
// Discord does and sends back the sound it gets as another account's.
type server struct {
	t    *testing.T
	http *httptest.Server
	udp  *net.UDPConn
	key  []byte

	mu     sync.Mutex
	ws     *websocket.Conn
	got    []map[string]any // what the client said, in order
	closes []int            // close codes to end the next connections with
	heard  [][]byte
	seen   int      // packets of video that came
	lose   int      // which of them not to pass on, counted from one
	again  [][]byte // what came on the stream of packets sent again
	asked  int      // key pictures the client asked for
}

const (
	otherUser  = 222
	otherSSRC  = 9000
	otherVideo = 9100
	ownVideo   = 1300
)

func newServer(t *testing.T) *server {
	s := &server{t: t, key: bytes.Repeat([]byte{3}, 32)}
	udp, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	s.udp = udp
	go s.sound()
	s.http = httptest.NewServer(http.HandlerFunc(s.gateway))
	t.Cleanup(func() { s.http.Close(); udp.Close() })
	return s
}

func (s *server) config() Config {
	return Config{
		Endpoint: strings.TrimPrefix(s.http.URL, "http://"), Token: "voice-token", SessionID: "session",
		UserID: 111, ServerID: 5, ChannelID: 6,
		Dial: func(ctx context.Context, url string) (*websocket.Conn, error) {
			ws, _, err := websocket.DefaultDialer.DialContext(ctx, "ws://"+strings.TrimPrefix(url, "wss://"), nil)
			return ws, err
		},
	}
}

func (s *server) said(op int) map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, m := range s.got {
		if int(m["op"].(float64)) == op {
			d, _ := m["d"].(map[string]any)
			return d
		}
	}
	return nil
}

func (s *server) gateway(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("v") != "8" {
		http.Error(w, "version", http.StatusBadRequest)
		return
	}
	ws, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer ws.Close()
	s.mu.Lock()
	s.ws = ws
	s.mu.Unlock()
	send := func(op int, d any, seq int) {
		m := map[string]any{"op": op, "d": d}
		if seq > 0 {
			m["seq"] = seq
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		ws.WriteJSON(m)
	}
	send(opHello, map[string]any{"v": 8, "heartbeat_interval": 50}, 0)
	for {
		var m map[string]any
		if err := ws.ReadJSON(&m); err != nil {
			return
		}
		s.mu.Lock()
		s.got = append(s.got, m)
		s.mu.Unlock()
		d, _ := m["d"].(map[string]any)
		switch int(m["op"].(float64)) {
		case opIdentify:
			if d["token"] != "voice-token" {
				ws.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(4004, "auth"), time.Now().Add(time.Second))
				return
			}
			send(opClientsConnect, map[string]any{"user_ids": []string{"222"}}, 1)
			send(opReady, map[string]any{
				"ssrc": 1234, "ip": "127.0.0.1", "port": s.udp.LocalAddr().(*net.UDPAddr).Port,
				"modes":   []string{"xsalsa20_poly1305", modeXChaCha, modeAES},
				"streams": []map[string]any{{"type": "video", "ssrc": ownVideo, "rtx_ssrc": ownVideo + 1, "rid": "100", "quality": 100, "active": false}},
			}, 2)
		case opVideo:
			// The other account shows what the client does.
			if v, _ := d["video_ssrc"].(float64); v != 0 {
				own := d["streams"].([]any)[0].(map[string]any)
				send(opVideo, map[string]any{
					"user_id": "222", "audio_ssrc": otherSSRC, "video_ssrc": otherVideo,
					"streams": []map[string]any{{"ssrc": otherVideo, "rtx_ssrc": otherVideo + 1, "rid": "100", "quality": 100, "active": true,
						"max_framerate": own["max_framerate"], "max_resolution": own["max_resolution"]}},
				}, 5)
			}
		case opSelectProtocol:
			key := make([]int, len(s.key))
			for i, b := range s.key {
				key[i] = int(b)
			}
			send(opSpeaking, map[string]any{"user_id": "222", "ssrc": otherSSRC, "speaking": 1}, 3)
			send(opSessionDescription, map[string]any{"mode": modeAES, "secret_key": key, "dave_protocol_version": 0, "audio_codec": "opus"}, 4)
		case opHeartbeat:
			send(opHeartbeatAck, map[string]any{"t": d["t"]}, 0)
		case opResume:
			send(opResumed, nil, 0)
		}
		s.mu.Lock()
		var code int
		if len(s.closes) > 0 && int(m["op"].(float64)) == opSpeaking {
			code, s.closes = s.closes[0], s.closes[1:]
		}
		s.mu.Unlock()
		if code != 0 {
			ws.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(code, "bye"), time.Now().Add(time.Second))
			return
		}
	}
}

// sound answers the address question, and sends each packet of sound back
// as the other account's, the way a real client packs it.
func (s *server) sound() {
	sealer, _ := newSealer(modeAES, s.key)
	buf := make([]byte, 2048)
	for {
		n, from, err := s.udp.ReadFromUDP(buf)
		if err != nil {
			return
		}
		packet := buf[:n]
		switch {
		case n == discoveryLen && packet[1] == discoveryRequest:
			answer := make([]byte, discoveryLen)
			answer[1] = discoveryResponse
			copy(answer[4:8], packet[4:8])
			copy(answer[8:], "198.51.100.7")
			binary.BigEndian.PutUint16(answer[72:], 4321)
			s.udp.WriteToUDP(answer, from)
		case n == 8:
			s.udp.WriteToUDP(packet, from)
		case isRTCP(packet):
			if plain, err := sealer.openRTCP(packet); err == nil && readRTCP(plain).key {
				s.mu.Lock()
				s.asked++
				s.mu.Unlock()
			}
		case n > 12 && binary.BigEndian.Uint32(packet[8:]) == ownVideo+1:
			if got, err := sealer.open(packet); err == nil {
				s.mu.Lock()
				s.again = append(s.again, got.payload)
				s.mu.Unlock()
			}
		case n > 12 && binary.BigEndian.Uint32(packet[8:]) == ownVideo:
			got, err := sealer.open(packet)
			if err != nil || got.kind != h264Payload {
				s.t.Errorf("the server got a packet of video it cannot read: %v", err)
				continue
			}
			s.mu.Lock()
			s.seen++
			lost := s.seen == s.lose
			s.mu.Unlock()
			if lost {
				// It did not come: the server says so, and wants a key
				// picture as one who watches would.
				nack := []byte{0x81, rtcpFeedback, 0, 3, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0, 0}
				binary.BigEndian.PutUint32(nack[8:], ownVideo)
				binary.BigEndian.PutUint16(nack[12:], got.sequence)
				s.udp.WriteToUDP(sealer.sealRTCP(append(nack, keyRequest(1, ownVideo)...)), from)
				continue
			}
			s.udp.WriteToUDP(sealer.sealVideo(h264Payload, got.marker, got.sequence, got.timestamp, otherVideo, got.payload), from)
		default:
			got, err := sealer.open(packet)
			if err != nil || got.ssrc != 1234 {
				s.t.Errorf("the server got a packet it cannot read: %v", err)
				continue
			}
			s.mu.Lock()
			s.heard = append(s.heard, got.payload)
			s.mu.Unlock()
			s.udp.WriteToUDP(extended(sealer, got.sequence, otherSSRC, got.payload), from)
			// One from nobody the client was told of is not played.
			s.udp.WriteToUDP(extended(sealer, got.sequence, 31337, []byte("stranger")), from)
		}
	}
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); !ok(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("it did not come: %s", what)
		}
	}
}

func TestCall(t *testing.T) {
	s := newServer(t)
	cfg := s.config()
	var mu sync.Mutex
	var heard []Frame
	cfg.Audio = func(user uint64, f Frame, _ time.Time) {
		if user != otherUser {
			t.Errorf("sound of %d", user)
		}
		mu.Lock()
		heard = append(heard, f)
		mu.Unlock()
	}
	c, err := Connect(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	if d := s.said(opIdentify); d["server_id"] != "5" || d["user_id"] != "111" || d["session_id"] != "session" || d["max_dave_protocol_version"] != float64(1) {
		t.Errorf("identified as %v", d)
	}
	d := s.said(opSelectProtocol)
	if data, _ := d["data"].(map[string]any); d["protocol"] != "udp" || data["address"] != "198.51.100.7" || data["port"] != float64(4321) || data["mode"] != modeAES {
		t.Errorf("selected %v", d)
	}
	if c.Encrypted() {
		t.Error("a call without DAVE says it is encrypted from end to end")
	}

	for i := range 3 {
		if err := c.Send(uint32(i)*SamplesPerFrame, []byte{byte(i), 1, 2}); err != nil {
			t.Fatal(err)
		}
	}
	waitFor(t, "the sound, back", func() bool { mu.Lock(); defer mu.Unlock(); return len(heard) == 3 })
	for i, f := range heard {
		if !bytes.Equal(f.Payload, []byte{byte(i), 1, 2}) || f.Sequence != uint16(i+1) {
			t.Errorf("frame %d is %+v", i, f)
		}
	}
	if d := s.said(opSpeaking); d["speaking"] != float64(1) || d["ssrc"] != float64(1234) {
		t.Errorf("said of speaking: %v", d)
	}

	// At rest: five frames of silence, and the word that it stopped.
	if err := c.Rest(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the silence", func() bool { s.mu.Lock(); defer s.mu.Unlock(); return len(s.heard) == 8 })
	s.mu.Lock()
	for _, p := range s.heard[3:] {
		if !bytes.Equal(p, silence) {
			t.Errorf("at rest it sent % x", p)
		}
	}
	s.mu.Unlock()
	waitFor(t, "the word that it stopped", func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		for _, m := range s.got {
			if d, _ := m["d"].(map[string]any); int(m["op"].(float64)) == opSpeaking && d["speaking"] == float64(0) {
				return true
			}
		}
		return false
	})
	// What keeps the path open comes back, and tells how long it takes.
	waitFor(t, "a ping", func() bool { p := c.Pings(); return len(p) > 0 && p[0].Took > 0 && p[0].Took < 5*time.Second })
	if c.Code() != "" {
		t.Error("a call without DAVE has a code to compare")
	}
	// Heartbeats go on, and say what was last seen.
	waitFor(t, "a heartbeat", func() bool { d := s.said(opHeartbeat); return d != nil && d["seq_ack"] == float64(4) })
}

func TestResumeAndClose(t *testing.T) {
	s := newServer(t)
	s.closes = []int{4015, 4014}
	c, err := Connect(context.Background(), s.config())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	// The server falls over: the client takes the call up again.
	c.Send(0, []byte{1})
	waitFor(t, "a resume", func() bool { return s.said(opResume) != nil })
	if d := s.said(opResume); d["session_id"] != "session" || d["token"] != "voice-token" || d["seq_ack"] != float64(4) {
		t.Errorf("resumed with %v", d)
	}
	select {
	case <-c.Done():
		t.Fatalf("the call ended: %v", c.Err())
	default:
	}
	// Taken out of the channel: that is the end.
	c.Rest()
	c.Send(960, []byte{1})
	select {
	case <-c.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("the call goes on")
	}
	var closed *CloseError
	if !errors.As(c.Err(), &closed) || closed.Code != 4014 || !closed.Moved() {
		t.Errorf("ended with %v", c.Err())
	}
}

func TestRefused(t *testing.T) {
	s := newServer(t)
	cfg := s.config()
	cfg.Token = "wrong"
	_, err := Connect(context.Background(), cfg)
	var closed *CloseError
	if !errors.As(err, &closed) || closed.Code != 4004 {
		t.Errorf("a wrong token: %v", err)
	}
}

// vectors are pictures from the tests of libdave, with how many bytes
// from the start it leaves in the clear.
var vectors = []struct {
	name, hex string
	clear     []int // offset and length, in pairs
}{
	{"slice", "0000000161e0fafafa", []int{0, 6}},
	{"short IDR", "000000016742c00d8c8d40d0fbc900f08846a00000000168ce3c800000000165b8fafafa", []int{0, 33}},
	{"short IDR, two bytes", "000000016742c00d8c8d40d0fbc900f08846a00000000168ce3c8000000001654760fafafa", []int{0, 34}},
	{"long IDR", "00000001274d0033ab402802dd00da08846a000000000128ee3c800000000106051a47564adc5c4c433f94efc5113cd143a801ffccccff020004ca90800000000125b8fafafa", []int{0, 67}},
	{"emulation prevention", "00000001610000038000e0fafafa", []int{0, 11}},
	{"short start codes", "000000012764001fac2b602802dd8088000003000800000301b46d0e197000000128ee3cb0000001258880ababab", []int{0, 45}},
	{"two slices", "0000000161e0fafafa0000000161e0fafafa", []int{0, 6, 9, 6}},
}

func unhex(t *testing.T, s string) []byte {
	b, err := hex.DecodeString(s)
	if err != nil {
		panic(err)
	}
	return b
}

func TestLayH264(t *testing.T) {
	for _, v := range vectors {
		out, clear, units, ok := layH264(unhex(t, v.hex))
		if !ok {
			t.Errorf("%s: not read", v.name)
			continue
		}
		var got []int
		for _, r := range clear {
			got = append(got, r.Offset, r.Length)
		}
		if !slices.Equal(got, v.clear) {
			t.Errorf("%s: in the clear %v, want %v", v.name, got, v.clear)
		}
		for _, u := range units {
			if !bytes.Equal(out[u-4:u], startCode) {
				t.Errorf("%s: no start code before the unit at %d", v.name, u)
			}
		}
	}
	// Short start codes are made long.
	out, _, units, _ := layH264(unhex(t, vectors[5].hex))
	want := unhex(t, "000000012764001fac2b602802dd8088000003000800000301b46d0e19700000000128ee3cb000000001258880ababab")
	if !bytes.Equal(out, want) || len(units) != 3 {
		t.Errorf("laid out as % x", out)
	}
	for _, bad := range []string{"", "0000", "61e0fafafa", "ff0000000161e0fafafa", "0000000165"} {
		if _, _, _, ok := layH264(unhex(t, bad)); ok {
			t.Errorf("%q reads as a picture", bad)
		}
	}
}

func TestValidH264(t *testing.T) {
	_, clear, _, _ := layH264(unhex(t, vectors[6].hex))
	for hex, want := range map[string]bool{
		"0000000161e0aabbcc0000000161e0ddeeff1122":  true,
		"0000000161e0000001000000 0161e0ddeeff1122": false, // in what was encrypted
		"0000000161e0aabb000000000161e0ddeeff1122":  true,  // a zero before a start code is not one more
		"0000000161e0aabbcc0000000161e0dd00000122":  false, // in what DAVE added
		"0000000161e0aa00010000000161e0ddeeff1122":  true,
	} {
		if got := validH264(unhex(t, strings.ReplaceAll(hex, " ", "")), clear); got != want {
			t.Errorf("%s: valid %v", hex, got)
		}
	}
}

// bigPicture is a key picture of several units, one of them more than a
// packet holds.
func bigPicture(n int) []byte {
	p := unhex(nil, "000000016742c00d8c8d40d0fbc900f08846a00000000168ce3c800000000165b8")
	for i := range 3000 {
		p = append(p, byte(i%251+2)^byte(n))
	}
	p = append(p, unhex(nil, "0000000161e0")...)
	for i := range 40 {
		p = append(p, byte(i+7))
	}
	return p
}

func TestPacketsAndBack(t *testing.T) {
	picture := bigPicture(0)
	laid, _, units, ok := layH264(picture)
	if !ok || len(units) != 4 {
		t.Fatalf("laid out in %d units", len(units))
	}
	parts := payloads(laid, units)
	if len(parts) != 6 {
		t.Fatalf("%d packets", len(parts))
	}
	for _, p := range parts {
		if len(p) > packetLimit {
			t.Errorf("a packet of %d bytes", len(p))
		}
	}
	feed := func(a *assembler, order []int, stamp uint32, first uint16) (got []byte, lost bool) {
		for _, i := range order {
			p, l := a.add(first+uint16(i), stamp, i == len(parts)-1, parts[i])
			lost = lost || l
			if p != nil {
				got = p
			}
		}
		return got, lost
	}
	// In order, out of order, and across the end of the numbers.
	a := &assembler{}
	if got, lost := feed(a, []int{0, 1, 2, 3, 4, 5}, 100, 65533); !bytes.Equal(got, laid) || lost {
		t.Errorf("in order: %d bytes, lost %v", len(got), lost)
	}
	if got, lost := feed(a, []int{5, 3, 4, 0, 2, 1}, 200, 3); !bytes.Equal(got, laid) || lost {
		t.Errorf("out of order: %d bytes, lost %v", len(got), lost)
	}
	// One that lacks a packet is given up when the next begins, which is
	// then given only if it is a key picture.
	if got, _ := feed(a, []int{0, 1, 3, 4, 5}, 300, 9); got != nil {
		t.Error("a picture with a packet missing was given")
	}
	if got, lost := feed(a, []int{0, 1, 2, 3, 4, 5}, 400, 15); !bytes.Equal(got, laid) || !lost {
		t.Errorf("after a loss: %d bytes, lost %v", len(got), lost)
	}
	slice := unhex(t, "0000000161e0aabbcc")
	if got, _ := a.add(40, 500, true, slice[4:]); got != nil {
		t.Error("a picture after a gap was given though it is no key picture")
	}
	if got, _ := a.add(41, 600, true, slice[4:]); got != nil {
		t.Error("a picture that needs a lost one was given")
	}
	if got, lost := feed(a, []int{0, 1, 2, 3, 4, 5}, 700, 42); !bytes.Equal(got, laid) || lost {
		t.Errorf("the key picture after: %d bytes, lost %v", len(got), lost)
	}
	if got, _ := a.add(48, 800, true, slice[4:]); !bytes.Equal(got, slice) {
		t.Errorf("the picture after the key picture: % x", got)
	}
	// Several units in one packet.
	if got, _ := (&assembler{}).add(1, 1, true, unhex(t, "18000261e000036842c0")); !bytes.Equal(got, unhex(t, "0000000161e0000000016842c0")) {
		t.Errorf("units of one packet: % x", got)
	}
}

func TestVideo(t *testing.T) {
	s := newServer(t)
	s.lose = 8 // the second packet of the second picture
	cfg := s.config()
	cfg.Video = true
	var mu sync.Mutex
	var got []Picture
	var shows []bool
	keys := 0
	cfg.Picture = func(user uint64, p Picture) {
		if user != otherUser {
			t.Errorf("a picture of %d", user)
		}
		mu.Lock()
		got = append(got, p)
		mu.Unlock()
	}
	cfg.Shows = func(user uint64, on bool) { mu.Lock(); shows = append(shows, on); mu.Unlock() }
	cfg.KeyWanted = func() { mu.Lock(); keys++; mu.Unlock() }
	var sizes [][3]int
	cfg.Sized = func(_ uint64, w, h, rate int) { mu.Lock(); sizes = append(sizes, [3]int{w, h, rate}); mu.Unlock() }
	c, err := Connect(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	if d := s.said(opIdentify); d["video"] != true || d["streams"] == nil {
		t.Errorf("identified as %v", d)
	}
	codecs, _ := s.said(opSelectProtocol)["codecs"].([]any)
	if len(codecs) != 2 || codecs[1].(map[string]any)["name"] != "H264" {
		t.Errorf("codecs %v", codecs)
	}
	waitFor(t, "what one who watches says", func() bool { return s.said(opSinkWants) != nil })
	if sent, err := c.SendPicture(0, bigPicture(0)); sent || err != nil {
		t.Errorf("a picture went out before the others were told: %v %v", sent, err)
	}
	if err := c.SetVideo(true, 1280, 720, 30); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the other's video", func() bool { mu.Lock(); defer mu.Unlock(); return len(shows) == 1 && shows[0] })
	waitFor(t, "how large it is", func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(sizes) == 1 && sizes[0] == [3]int{1280, 720, 30}
	})
	waitFor(t, "a key picture asked for", func() bool { s.mu.Lock(); defer s.mu.Unlock(); return s.asked > 0 })
	for i := range 3 {
		if sent, err := c.SendPicture(uint32(i)*3000, bigPicture(i)); !sent || err != nil {
			t.Fatalf("picture %d: %v %v", i, sent, err)
		}
	}
	// The second lost a packet on its way: the first and the third come,
	// the lost packet is sent again, and a key picture is asked for.
	waitFor(t, "the pictures, back", func() bool { mu.Lock(); defer mu.Unlock(); return len(got) == 2 })
	mu.Lock()
	for i, n := range []int{0, 2} {
		want, _, _, _ := layH264(bigPicture(n))
		if p := got[i]; !bytes.Equal(p.Data, want) || !p.Key || p.Timestamp != uint32(n)*3000 {
			t.Errorf("picture %d came as %d bytes at %d, key %v", n, len(p.Data), p.Timestamp, p.Key)
		}
	}
	mu.Unlock()
	waitFor(t, "the key picture wanted", func() bool { mu.Lock(); defer mu.Unlock(); return keys > 0 })
	waitFor(t, "the packet again", func() bool { s.mu.Lock(); defer s.mu.Unlock(); return len(s.again) == 1 })
	laid, _, units, _ := layH264(bigPicture(1))
	s.mu.Lock()
	if again := s.again[0]; binary.BigEndian.Uint16(again) != 8 || !bytes.Equal(again[2:], payloads(laid, units)[1]) {
		t.Errorf("sent again: % x...", again[:8])
	}
	s.mu.Unlock()

	if err := c.SetVideo(false, 0, 0, 0); err != nil {
		t.Fatal(err)
	}
	if sent, _ := c.SendPicture(9000, bigPicture(3)); sent {
		t.Error("a picture went out after the video ended")
	}
}

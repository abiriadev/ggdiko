package voice

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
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
}

const (
	otherUser = 222
	otherSSRC = 9000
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
				"modes": []string{"xsalsa20_poly1305", modeXChaCha, modeAES},
			}, 2)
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

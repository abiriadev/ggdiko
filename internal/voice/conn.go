// Package voice speaks to a Discord voice server: the websocket on which a
// call is agreed, the UDP packets that carry its sound, and DAVE, the
// encryption from one end to the other. It knows nothing of microphones
// and speakers: it takes and gives Opus frames.
package voice

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"strconv"
	"sync"
	"time"

	"github.com/disgoorg/godave"
	"github.com/gorilla/websocket"
	dave "github.com/thomas-vilte/dave-go/session"
)

// Config is what a connection is made with. Endpoint, Token and SessionID
// come from the main gateway, once it was told which channel to join.
type Config struct {
	Endpoint  string // host and port, as VOICE_SERVER_UPDATE has it
	Token     string
	SessionID string
	UserID    uint64
	// ServerID is the guild, or for a call outside any the channel.
	ServerID  uint64
	ChannelID uint64
	// Dial opens the websocket at a URL. Nil dials plainly.
	Dial func(ctx context.Context, url string) (*websocket.Conn, error)
	// Audio is called with each frame of sound from another account, in
	// the order they came, on one goroutine. The payload is its to keep.
	Audio func(user uint64, f Frame, arrived time.Time)
	// Left is called when another account's client has gone.
	Left func(user uint64)
	Log  *slog.Logger
}

// Frame is one Opus frame as it travelled.
type Frame struct {
	Sequence  uint16
	Timestamp uint32 // of its first sample, at 48 kHz
	Payload   []byte
}

// CloseError is the voice server ending a connection for good.
type CloseError struct {
	Code int
	Text string
}

func (e *CloseError) Error() string {
	return fmt.Sprintf("voice: closed by the server (%d %s)", e.Code, e.Text)
}

// Moved reports whether the connection ended because the account was
// taken out of the channel, or the call is over: there is nothing to come
// back to.
func (e *CloseError) Moved() bool { return e.Code == 4014 || e.Code == 4022 }

// The messages of the voice gateway.
const (
	opIdentify           = 0
	opSelectProtocol     = 1
	opReady              = 2
	opHeartbeat          = 3
	opSessionDescription = 4
	opSpeaking           = 5
	opHeartbeatAck       = 6
	opResume             = 7
	opHello              = 8
	opResumed            = 9
	opClientsConnect     = 11
	opVideo              = 12
	opClientDisconnect   = 13

	opDavePrepareTransition = 21
	opDaveExecuteTransition = 22
	opDaveTransitionReady   = 23
	opDavePrepareEpoch      = 24
	opDaveExternalSender    = 25
	opDaveKeyPackage        = 26
	opDaveProposals         = 27
	opDaveCommitWelcome     = 28
	opDaveAnnounceCommit    = 29
	opDaveWelcome           = 30
	opDaveInvalidCommit     = 31
)

const (
	gatewayVersion = 8
	handshakeWait  = 15 * time.Second
	keepAliveEvery = 5 * time.Second
	resumeTries    = 3
)

// Conn is a connection to a voice server. Its methods may be called from
// any goroutine.
type Conn struct {
	cfg  Config
	log  *slog.Logger
	dave godave.Session

	ctx  context.Context
	stop context.CancelFunc
	done chan struct{}
	// ready is closed when sound may be sent for the first time.
	ready     chan struct{}
	readyOnce sync.Once

	// wmu orders what is written to the websocket.
	wmu sync.Mutex

	mu       sync.Mutex
	ws       *websocket.Conn
	err      error
	seq      int // of the last message that has one, -1 for none
	acked    time.Time
	beat     context.CancelFunc
	ssrc     uint32
	udp      *net.UDPConn
	sealer   *sealer
	users    map[uint32]uint64 // who sends with an SSRC
	version  int               // of DAVE: -1 unknown, 0 none
	speaking bool
	sequence uint16
	last     uint32 // the timestamp of the last frame sent
}

// Connect joins the voice server and returns when sound can be sent, or
// with why it cannot.
func Connect(ctx context.Context, cfg Config) (*Conn, error) {
	c := &Conn{
		cfg: cfg, log: cfg.Log, done: make(chan struct{}), ready: make(chan struct{}),
		seq: -1, version: -1, users: map[uint32]uint64{},
	}
	if c.log == nil {
		c.log = slog.New(slog.DiscardHandler)
	}
	c.ctx, c.stop = context.WithCancel(context.Background())
	c.dave = dave.New(godave.UserID(strconv.FormatUint(cfg.UserID, 10)), daveSender{c}, dave.WithLogger(c.log))
	c.dave.SetChannelID(godave.ChannelID(cfg.ChannelID))

	ws, err := c.dial(ctx)
	if err != nil {
		c.stop()
		c.dave.Close()
		return nil, err
	}
	c.ws = ws
	go c.run(ws)

	wait := time.NewTimer(handshakeWait)
	defer wait.Stop()
	select {
	case <-c.ready:
		return c, nil
	case <-c.done:
		return nil, c.Err()
	case <-ctx.Done():
		err = ctx.Err()
	case <-wait.C:
		err = errors.New("voice: the server did not answer in time")
	}
	c.finish(err)
	return nil, err
}

func (c *Conn) dial(ctx context.Context) (*websocket.Conn, error) {
	url := "wss://" + c.cfg.Endpoint + "/?v=" + strconv.Itoa(gatewayVersion)
	if c.cfg.Dial != nil {
		return c.cfg.Dial(ctx, url)
	}
	ws, _, err := websocket.DefaultDialer.DialContext(ctx, url, nil)
	return ws, err
}

// Done is closed when the connection has ended, and Err says why.
func (c *Conn) Done() <-chan struct{} { return c.done }

func (c *Conn) Err() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.err
}

// Close ends the connection.
func (c *Conn) Close() error {
	c.finish(nil)
	return nil
}

func (c *Conn) finish(err error) {
	c.mu.Lock()
	select {
	case <-c.done:
		c.mu.Unlock()
		return
	default:
	}
	c.err = err
	close(c.done)
	ws, udp := c.ws, c.udp
	c.mu.Unlock()
	c.stop()
	if ws != nil {
		c.wmu.Lock()
		ws.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""), time.Now().Add(time.Second))
		c.wmu.Unlock()
		ws.Close()
	}
	if udp != nil {
		udp.Close()
	}
	c.dave.Close()
}

// run reads the websocket until the connection ends, opening it again
// where the server allows.
func (c *Conn) run(ws *websocket.Conn) {
	for {
		err := c.read(ws)
		if c.ctx.Err() != nil {
			return
		}
		var closed *websocket.CloseError
		if errors.As(err, &closed) && !resumable(closed.Code) {
			c.finish(&CloseError{Code: closed.Code, Text: closed.Text})
			return
		}
		c.log.Warn("voice gateway lost", "err", err)
		if ws = c.again(); ws == nil {
			c.finish(fmt.Errorf("voice: connection lost: %w", err))
			return
		}
	}
}

// resumable reports whether a connection closed with code can be taken
// up again.
func resumable(code int) bool {
	switch code {
	case 4015, websocket.CloseAbnormalClosure, websocket.CloseGoingAway, websocket.CloseServiceRestart:
		return true
	}
	return false
}

// again opens the websocket once more, to resume. Nil means it could not.
func (c *Conn) again() *websocket.Conn {
	c.mu.Lock()
	// Before the first description there is nothing to resume.
	known := c.sealer != nil
	if c.beat != nil {
		c.beat()
	}
	c.mu.Unlock()
	if !known {
		return nil
	}
	for try := range resumeTries {
		select {
		case <-c.ctx.Done():
			return nil
		case <-time.After(time.Duration(try) * time.Second):
		}
		ctx, cancel := context.WithTimeout(c.ctx, handshakeWait)
		ws, err := c.dial(ctx)
		cancel()
		if err != nil {
			c.log.Warn("voice gateway: dial again", "err", err)
			continue
		}
		c.mu.Lock()
		c.ws = ws
		c.mu.Unlock()
		return ws
	}
	return nil
}

func (c *Conn) read(ws *websocket.Conn) error {
	for {
		kind, data, err := ws.ReadMessage()
		if err != nil {
			return err
		}
		if kind == websocket.BinaryMessage {
			if len(data) < 3 {
				continue
			}
			c.noteSeq(int(binary.BigEndian.Uint16(data)))
			c.binary(int(data[2]), data[3:])
			continue
		}
		var msg struct {
			Op   int             `json:"op"`
			Data json.RawMessage `json:"d"`
			Seq  *int            `json:"seq"`
		}
		if err := json.Unmarshal(data, &msg); err != nil {
			c.log.Warn("voice gateway: bad message", "err", err)
			continue
		}
		if msg.Seq != nil {
			c.noteSeq(*msg.Seq)
		}
		if err := c.message(ws, msg.Op, msg.Data); err != nil {
			return err
		}
	}
}

func (c *Conn) noteSeq(seq int) {
	c.mu.Lock()
	c.seq = seq
	c.mu.Unlock()
}

func (c *Conn) send(op int, data any) error {
	payload, err := json.Marshal(map[string]any{"op": op, "d": data})
	if err != nil {
		return err
	}
	return c.write(websocket.TextMessage, payload)
}

func (c *Conn) write(kind int, payload []byte) error {
	c.mu.Lock()
	ws := c.ws
	c.mu.Unlock()
	c.wmu.Lock()
	defer c.wmu.Unlock()
	ws.SetWriteDeadline(time.Now().Add(10 * time.Second))
	return ws.WriteMessage(kind, payload)
}

func id(v uint64) string { return strconv.FormatUint(v, 10) }

// snowflake reads an ID, which Discord writes as a string.
func snowflake(s string) uint64 {
	v, _ := strconv.ParseUint(s, 10, 64)
	return v
}

func (c *Conn) message(ws *websocket.Conn, op int, data json.RawMessage) error {
	switch op {
	case opHello:
		var d struct {
			Interval float64 `json:"heartbeat_interval"`
		}
		if err := json.Unmarshal(data, &d); err != nil || d.Interval <= 0 {
			return fmt.Errorf("voice: bad hello: %s", data)
		}
		c.mu.Lock()
		resume, seq := c.sealer != nil, c.seq
		ctx, cancel := context.WithCancel(c.ctx)
		c.beat, c.acked = cancel, time.Now()
		c.mu.Unlock()
		go c.heartbeat(ctx, ws, time.Duration(d.Interval)*time.Millisecond)
		if resume {
			return c.send(opResume, map[string]any{
				"server_id": id(c.cfg.ServerID), "session_id": c.cfg.SessionID, "token": c.cfg.Token, "seq_ack": seq,
			})
		}
		return c.send(opIdentify, map[string]any{
			"server_id": id(c.cfg.ServerID), "user_id": id(c.cfg.UserID), "session_id": c.cfg.SessionID, "token": c.cfg.Token,
			"video": false, "max_dave_protocol_version": c.dave.MaxSupportedProtocolVersion(),
		})
	case opReady:
		var d struct {
			SSRC  uint32   `json:"ssrc"`
			IP    string   `json:"ip"`
			Port  int      `json:"port"`
			Modes []string `json:"modes"`
		}
		if err := json.Unmarshal(data, &d); err != nil {
			return err
		}
		// The address is asked off this goroutine, which has heartbeats
		// to see answered.
		go func() {
			if err := c.openUDP(d.SSRC, d.IP, d.Port, d.Modes); err != nil {
				c.finish(err)
			}
		}()
	case opSessionDescription:
		var d struct {
			Mode   string `json:"mode"`
			Secret []byte `json:"-"`
			Key    []int  `json:"secret_key"`
			Dave   int    `json:"dave_protocol_version"`
		}
		if err := json.Unmarshal(data, &d); err != nil {
			return err
		}
		for _, b := range d.Key {
			d.Secret = append(d.Secret, byte(b))
		}
		sealer, err := newSealer(d.Mode, d.Secret)
		if err != nil {
			return err
		}
		c.mu.Lock()
		c.sealer, c.version = sealer, d.Dave
		c.mu.Unlock()
		c.dave.OnSelectProtocolAck(uint16(d.Dave))
		c.readyOnce.Do(func() { close(c.ready) })
	case opSpeaking, opVideo:
		var d struct {
			User  string `json:"user_id"`
			SSRC  uint32 `json:"ssrc"`
			Audio uint32 `json:"audio_ssrc"`
		}
		if err := json.Unmarshal(data, &d); err == nil && d.User != "" {
			if ssrc := max(d.SSRC, d.Audio); ssrc != 0 {
				c.mu.Lock()
				c.users[ssrc] = snowflake(d.User)
				c.mu.Unlock()
			}
		}
	case opClientsConnect:
		var d struct {
			Users []string `json:"user_ids"`
		}
		if err := json.Unmarshal(data, &d); err == nil {
			for _, u := range d.Users {
				c.dave.AddUser(godave.UserID(u))
			}
		}
	case opClientDisconnect:
		var d struct {
			User string `json:"user_id"`
		}
		if err := json.Unmarshal(data, &d); err == nil && d.User != "" {
			c.dave.RemoveUser(godave.UserID(d.User))
			user := snowflake(d.User)
			c.mu.Lock()
			for ssrc, u := range c.users {
				if u == user {
					delete(c.users, ssrc)
				}
			}
			c.mu.Unlock()
			if c.cfg.Left != nil {
				c.cfg.Left(user)
			}
		}
	case opHeartbeatAck:
		c.mu.Lock()
		c.acked = time.Now()
		c.mu.Unlock()
	case opHeartbeat:
		return c.sendHeartbeat()
	case opDavePrepareTransition:
		var d struct {
			Transition uint16 `json:"transition_id"`
			Version    uint16 `json:"protocol_version"`
		}
		if err := json.Unmarshal(data, &d); err == nil {
			if d.Version == 0 {
				c.setVersion(0)
			}
			c.dave.OnDavePrepareTransition(d.Transition, d.Version)
		}
	case opDaveExecuteTransition:
		var d struct {
			Transition uint16 `json:"transition_id"`
		}
		if err := json.Unmarshal(data, &d); err == nil {
			c.dave.OnDaveExecuteTransition(d.Transition)
		}
	case opDavePrepareEpoch:
		var d struct {
			Epoch   int    `json:"epoch"`
			Version uint16 `json:"protocol_version"`
		}
		if err := json.Unmarshal(data, &d); err == nil {
			c.setVersion(int(d.Version))
			c.dave.OnDavePrepareEpoch(d.Epoch, d.Version)
		}
	}
	return nil
}

func (c *Conn) setVersion(v int) {
	c.mu.Lock()
	c.version = v
	c.mu.Unlock()
}

// binary takes a message that came as bytes: all of them are DAVE's.
func (c *Conn) binary(op int, payload []byte) {
	switch op {
	case opDaveExternalSender:
		c.dave.OnDaveMLSExternalSenderPackage(payload)
	case opDaveProposals:
		c.dave.OnDaveMLSProposals(payload)
	case opDaveAnnounceCommit, opDaveWelcome:
		if len(payload) < 2 {
			return
		}
		transition, rest := binary.BigEndian.Uint16(payload), payload[2:]
		if op == opDaveWelcome {
			c.dave.OnDaveMLSWelcome(transition, rest)
		} else {
			c.dave.OnDaveMLSPrepareCommitTransition(transition, rest)
		}
	}
}

// daveSender sends what the DAVE session has to say.
type daveSender struct{ c *Conn }

func (s daveSender) SendMLSKeyPackage(p []byte) error {
	return s.c.write(websocket.BinaryMessage, append([]byte{opDaveKeyPackage}, p...))
}

func (s daveSender) SendMLSCommitWelcome(p []byte) error {
	return s.c.write(websocket.BinaryMessage, append([]byte{opDaveCommitWelcome}, p...))
}

func (s daveSender) SendReadyForTransition(transition uint16) error {
	return s.c.send(opDaveTransitionReady, map[string]any{"transition_id": transition})
}

func (s daveSender) SendInvalidCommitWelcome(transition uint16) error {
	return s.c.send(opDaveInvalidCommit, map[string]any{"transition_id": transition})
}

func (c *Conn) sendHeartbeat() error {
	c.mu.Lock()
	seq := c.seq
	c.mu.Unlock()
	return c.send(opHeartbeat, map[string]any{"t": time.Now().UnixMilli(), "seq_ack": seq})
}

// heartbeat tells the server every so often that the client is there, and
// drops a websocket on which the server no longer answers.
func (c *Conn) heartbeat(ctx context.Context, ws *websocket.Conn, every time.Duration) {
	tick := time.NewTicker(every)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		c.mu.Lock()
		silent := time.Since(c.acked) > 2*every+time.Second
		c.mu.Unlock()
		if silent || c.sendHeartbeat() != nil {
			ws.Close() // read fails, and run opens it again
			return
		}
	}
}

// openUDP opens the path for sound: it asks the voice server how it sees
// this client, and tells the gateway that, with the encryption to use.
func (c *Conn) openUDP(ssrc uint32, ip string, port int, modes []string) error {
	mode, err := pickMode(modes)
	if err != nil {
		return err
	}
	udp, err := net.DialUDP("udp", nil, &net.UDPAddr{IP: net.ParseIP(ip), Port: port})
	if err != nil {
		return fmt.Errorf("voice: %w", err)
	}
	c.mu.Lock()
	select {
	case <-c.done:
		c.mu.Unlock()
		udp.Close()
		return nil
	default:
	}
	c.udp, c.ssrc = udp, ssrc
	c.mu.Unlock()
	c.dave.AssignSsrcToCodec(ssrc, godave.CodecOpus)

	var address string
	var seen uint16
	answer := make([]byte, 128)
	for try := 0; ; try++ {
		if try == 5 {
			return errors.New("voice: the voice server did not answer over UDP")
		}
		if _, err := udp.Write(discoveryPacket(ssrc)); err != nil {
			return fmt.Errorf("voice: %w", err)
		}
		udp.SetReadDeadline(time.Now().Add(time.Second))
		n, err := udp.Read(answer)
		if err != nil {
			if c.ctx.Err() != nil {
				return nil
			}
			continue
		}
		if address, seen, err = readDiscovery(answer[:n]); err == nil {
			break
		}
	}
	udp.SetReadDeadline(time.Time{})
	go c.receive(udp)
	go c.keepAlive(udp)
	found := map[string]any{"address": address, "port": seen, "mode": mode}
	return c.send(opSelectProtocol, map[string]any{
		"protocol": "udp", "data": found, "address": address, "port": seen, "mode": mode,
		"codecs": []map[string]any{{"name": "opus", "type": "audio", "priority": 1000, "payload_type": opusPayload}},
	})
}

// keepAlive keeps the path through routers open while nobody speaks.
func (c *Conn) keepAlive(udp *net.UDPConn) {
	tick := time.NewTicker(keepAliveEvery)
	defer tick.Stop()
	var packet [8]byte
	for n := uint32(0); ; n++ {
		binary.LittleEndian.PutUint32(packet[:], n)
		if _, err := udp.Write(packet[:]); err != nil {
			return
		}
		select {
		case <-c.ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// receive reads the packets of sound.
func (c *Conn) receive(udp *net.UDPConn) {
	buf := make([]byte, 2048)
	for {
		n, err := udp.Read(buf)
		if err != nil {
			if c.ctx.Err() == nil {
				c.finish(fmt.Errorf("voice: %w", err))
			}
			return
		}
		arrived := time.Now()
		packet := buf[:n]
		if isRTCP(packet) {
			continue
		}
		c.mu.Lock()
		sealer, version := c.sealer, c.version
		c.mu.Unlock()
		if sealer == nil {
			continue
		}
		got, err := sealer.open(packet)
		if err != nil || len(got.payload) == 0 {
			continue // the answers to keepAlive come this way too
		}
		c.mu.Lock()
		user, known := c.users[got.ssrc]
		c.mu.Unlock()
		if !known {
			continue
		}
		payload := got.payload
		if version != 0 {
			who := godave.UserID(id(user))
			plain := make([]byte, c.dave.MaxDecryptedFrameSize(who, len(payload)))
			n, err := c.dave.Decrypt(who, payload, plain)
			if err != nil {
				continue
			}
			payload = plain[:n]
		}
		if c.cfg.Audio != nil {
			c.cfg.Audio(user, Frame{Sequence: got.sequence, Timestamp: got.timestamp, Payload: payload}, arrived)
		}
	}
}

// Send sends one Opus frame of the account's own sound, whose first
// sample has the timestamp. A frame that cannot be encrypted yet for all
// who listen is dropped.
func (c *Conn) Send(timestamp uint32, opus []byte) error {
	c.mu.Lock()
	began := !c.speaking
	c.speaking = true
	ssrc := c.ssrc
	c.mu.Unlock()
	if began {
		if err := c.send(opSpeaking, map[string]any{"speaking": 1, "delay": 0, "ssrc": ssrc}); err != nil {
			return err
		}
	}
	return c.frame(timestamp, opus)
}

func (c *Conn) frame(timestamp uint32, opus []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.sealer == nil || c.udp == nil {
		return nil
	}
	payload := opus
	if c.version != 0 {
		if c.version < 0 || !c.dave.Ready() {
			return nil
		}
		sealed := make([]byte, c.dave.MaxEncryptedFrameSize(len(opus)))
		n, err := c.dave.Encrypt(c.ssrc, opus, sealed)
		if err != nil {
			return nil
		}
		payload = sealed[:n]
	}
	c.sequence++
	c.last = timestamp
	_, err := c.udp.Write(c.sealer.seal(c.sequence, timestamp, c.ssrc, payload))
	return err
}

// Rest tells the others that the account has stopped speaking for now.
func (c *Conn) Rest() error {
	c.mu.Lock()
	was, ssrc, last := c.speaking, c.ssrc, c.last
	c.speaking = false
	c.mu.Unlock()
	if !was {
		return nil
	}
	for i := range 5 {
		if err := c.frame(last+uint32(i+1)*SamplesPerFrame, silence); err != nil {
			return err
		}
	}
	return c.send(opSpeaking, map[string]any{"speaking": 0, "delay": 0, "ssrc": ssrc})
}

// Encrypted reports whether the call is encrypted from end to end now.
func (c *Conn) Encrypted() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.version > 0 && c.dave.Ready()
}

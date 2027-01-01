// Package voice speaks to a Discord voice server: the websocket on which a
// call is agreed, the UDP packets that carry its sound, and DAVE, the
// encryption from one end to the other. It knows nothing of microphones,
// speakers and screens: it takes and gives Opus frames, and pictures of
// H.264.
package voice

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"slices"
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
	// Video has the connection carry video as well: the pictures of
	// others come to Picture, and SendPicture sends the account's own.
	// It is what the connection to a shared screen is made with.
	Video bool
	// Picture is called with each whole picture of another account's
	// video, in order, on the goroutine of Audio.
	Picture func(user uint64, p Picture)
	// Shows is called when another account begins or ends to send video.
	Shows func(user uint64, on bool)
	// Sized is called when another account says how large its video is at
	// the most, and how many pictures it has a second.
	Sized func(user uint64, width, height, rate int)
	// KeyWanted is called when those who watch need a key picture: one
	// came new, or lost a packet.
	KeyWanted func()
	Log       *slog.Logger
}

// Picture is one picture of video as it travelled: H.264, each unit after
// a start code.
type Picture struct {
	Timestamp uint32 // when it is to be shown, in 1/90000 of a second
	Data      []byte
	Key       bool // it can be decoded without the ones before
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
	opSinkWants          = 15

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
	dave *dave.Session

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
	// beaten is when the last heartbeat went that has no answer yet, and
	// pings how long the answers took.
	beaten time.Time
	pings  []Ping

	// Of video. The streams are those the server gave the account to
	// send with: one for pictures, one for packets sent again.
	video    stream
	resent   stream
	showing  bool                  // the account sends video
	unwanted bool                  // nobody takes it
	kept     [keep]sentPacket      // the last packets of video, to send again
	watched  map[uint32]uint64     // who sends video with an SSRC
	pictures map[uint32]*assembler // of each such SSRC
	asked    time.Time             // when a key picture was last asked for
}

// Ping is how long the voice server took to answer at a time.
type Ping struct {
	At   time.Time
	Took time.Duration
}

const (
	// pingsKept is how many are kept.
	pingsKept = 120
	// firstBeat is how soon the first heartbeat goes, for a ping to show
	// long before the server wants to hear from the client.
	firstBeat = 2 * time.Second
)

// stream is one stream of packets the account sends.
type stream struct {
	ssrc     uint32
	sequence uint16
	packets  uint32
	octets   uint32
	stamp    uint32 // the timestamp of the last packet
}

// sentPacket is a packet of video that was sent.
type sentPacket struct {
	sequence uint16
	stamp    uint32
	marker   bool
	payload  []byte
}

const (
	// keep is how many packets of video are kept to be sent again.
	keep = 1024
	// reportEvery is how often the server is told how much was sent.
	reportEvery = time.Second
	// askEvery is how often at most a key picture is asked for.
	askEvery = 500 * time.Millisecond
)

// Connect joins the voice server and returns when sound can be sent, or
// with why it cannot.
func Connect(ctx context.Context, cfg Config) (*Conn, error) {
	c := &Conn{
		cfg: cfg, log: cfg.Log, done: make(chan struct{}), ready: make(chan struct{}),
		seq: -1, version: -1, users: map[uint32]uint64{},
		watched: map[uint32]uint64{}, pictures: map[uint32]*assembler{},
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
		identify := map[string]any{
			"server_id": id(c.cfg.ServerID), "user_id": id(c.cfg.UserID), "session_id": c.cfg.SessionID, "token": c.cfg.Token,
			"video": c.cfg.Video, "max_dave_protocol_version": c.dave.MaxSupportedProtocolVersion(),
		}
		if c.cfg.Video {
			identify["streams"] = []map[string]any{{"type": "screen", "rid": "100", "quality": 100}}
		}
		return c.send(opIdentify, identify)
	case opReady:
		var d struct {
			SSRC    uint32   `json:"ssrc"`
			IP      string   `json:"ip"`
			Port    int      `json:"port"`
			Modes   []string `json:"modes"`
			Streams []struct {
				SSRC uint32 `json:"ssrc"`
				RTX  uint32 `json:"rtx_ssrc"`
			} `json:"streams"`
		}
		if err := json.Unmarshal(data, &d); err != nil {
			return err
		}
		if len(d.Streams) > 0 && d.Streams[0].SSRC != 0 {
			st := d.Streams[0]
			if st.RTX == 0 {
				st.RTX = st.SSRC + 1
			}
			c.mu.Lock()
			c.video.ssrc, c.resent.ssrc = st.SSRC, st.RTX
			c.mu.Unlock()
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
		if c.cfg.Video {
			// What a client that takes video says before any comes: that
			// it sends none, that it is there, and that it wants all.
			c.mu.Lock()
			ssrc := c.ssrc
			c.mu.Unlock()
			c.send(opVideo, map[string]any{"audio_ssrc": ssrc, "video_ssrc": 0, "rtx_ssrc": 0, "streams": []any{}})
			c.send(opSpeaking, map[string]any{"speaking": 0, "delay": 0, "ssrc": ssrc})
			c.send(opSinkWants, map[string]any{"any": 100})
		}
		c.readyOnce.Do(func() { close(c.ready) })
	case opSpeaking, opVideo:
		var d struct {
			User    string `json:"user_id"`
			SSRC    uint32 `json:"ssrc"`
			Audio   uint32 `json:"audio_ssrc"`
			Video   uint32 `json:"video_ssrc"`
			Streams []struct {
				SSRC   uint32 `json:"ssrc"`
				Active *bool  `json:"active"`
				Rate   int    `json:"max_framerate"`
				Size   struct {
					Width  int `json:"width"`
					Height int `json:"height"`
				} `json:"max_resolution"`
			} `json:"streams"`
		}
		if err := json.Unmarshal(data, &d); err != nil || d.User == "" {
			break
		}
		user := snowflake(d.User)
		c.mu.Lock()
		if ssrc := max(d.SSRC, d.Audio); ssrc != 0 {
			c.users[ssrc] = user
		}
		c.mu.Unlock()
		if op == opVideo {
			c.shows(user, d.Video, func(yield func(uint32, bool) bool) {
				for _, st := range d.Streams {
					if !yield(st.SSRC, st.Active == nil || *st.Active) {
						return
					}
				}
			})
			if c.cfg.Sized != nil && d.Video != 0 && len(d.Streams) > 0 {
				st := d.Streams[0]
				c.cfg.Sized(user, st.Size.Width, st.Size.Height, st.Rate)
			}
		}
	case opSinkWants:
		// Which of the account's own streams anybody takes.
		var d map[string]any
		if err := json.Unmarshal(data, &d); err != nil {
			break
		}
		c.mu.Lock()
		want, named := d[strconv.FormatUint(uint64(c.video.ssrc), 10)].(float64)
		if !named {
			want, named = d["any"].(float64)
		}
		was := c.unwanted
		c.unwanted = named && want == 0
		wanted := was && !c.unwanted && c.showing
		c.mu.Unlock()
		if wanted && c.cfg.KeyWanted != nil {
			c.cfg.KeyWanted()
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
			c.shows(user, 0, func(func(uint32, bool) bool) {})
			if c.cfg.Left != nil {
				c.cfg.Left(user)
			}
		}
	case opHeartbeatAck:
		now := time.Now()
		var d struct {
			T int64 `json:"t"`
		}
		json.Unmarshal(data, &d) // an answer without a time is one still
		c.answered(d.T, now)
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
	seq, now := c.seq, time.Now()
	c.beaten = now
	c.mu.Unlock()
	return c.send(opHeartbeat, map[string]any{"t": now.UnixMilli(), "seq_ack": seq})
}

// heartbeat tells the server every so often that the client is there, and
// drops a websocket on which the server no longer answers.
func (c *Conn) heartbeat(ctx context.Context, ws *websocket.Conn, every time.Duration) {
	next := time.NewTimer(min(every, firstBeat))
	defer next.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-next.C:
		}
		next.Reset(every)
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
	codecs := []map[string]any{{"name": "opus", "type": "audio", "priority": 1000, "payload_type": opusPayload}}
	if c.cfg.Video {
		codecs = append(codecs, map[string]any{
			"name": "H264", "type": "video", "priority": 1000, "payload_type": h264Payload, "rtx_payload_type": rtxPayload,
			"encode": true, "decode": true,
		})
	}
	return c.send(opSelectProtocol, map[string]any{
		"protocol": "udp", "data": found, "address": address, "port": seen, "mode": mode, "codecs": codecs,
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

// answered takes the server's answer to a heartbeat, which gives back the
// time it was sent with.
func (c *Conn) answered(t int64, at time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.acked = at
	if c.beaten.IsZero() || c.beaten.UnixMilli() != t {
		return
	}
	c.pings = append(c.pings, Ping{At: at, Took: at.Sub(c.beaten)})
	c.pings = c.pings[max(0, len(c.pings)-pingsKept):]
	c.beaten = time.Time{}
}

// Pings are the last answers of the voice server, the oldest first.
func (c *Conn) Pings() []Ping {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.pings)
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
		c.mu.Lock()
		sealer, version := c.sealer, c.version
		c.mu.Unlock()
		if sealer == nil {
			continue
		}
		if isRTCP(packet) {
			if plain, err := sealer.openRTCP(packet); err == nil {
				c.told(readRTCP(plain))
			}
			continue
		}
		got, err := sealer.open(packet)
		if err != nil || len(got.payload) == 0 {
			continue // the answers to keepAlive, if any, come this way too
		}
		c.mu.Lock()
		user, known := c.users[got.ssrc]
		watched, video := c.watched[got.ssrc]
		pictures := c.pictures[got.ssrc]
		c.mu.Unlock()
		if video && pictures != nil {
			c.picture(watched, got, pictures, version)
			continue
		}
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

// Code is what two in the call can compare to know that nobody else is
// between them: 30 digits, or "" while the call is not encrypted from end
// to end. It is another whenever somebody comes or goes.
func (c *Conn) Code() string {
	if !c.Encrypted() {
		return ""
	}
	ctx, cancel := context.WithTimeout(c.ctx, time.Second)
	defer cancel()
	code, err := c.dave.EpochAuthenticatorCode(ctx)
	if err != nil {
		return ""
	}
	return code
}

// shows notes which streams of video an account sends now. video is the
// SSRC it names for its pictures, zero for none.
func (c *Conn) shows(user uint64, video uint32, streams func(func(ssrc uint32, active bool) bool)) {
	if !c.cfg.Video {
		return
	}
	on := false
	c.mu.Lock()
	was := false
	for ssrc, u := range c.watched {
		if u == user {
			was = true
			delete(c.watched, ssrc)
			delete(c.pictures, ssrc)
		}
	}
	var ask []uint32
	for ssrc, active := range streams {
		if ssrc == 0 || !active || video == 0 {
			continue
		}
		on = true
		c.watched[ssrc], c.pictures[ssrc] = user, &assembler{}
		ask = append(ask, ssrc)
	}
	c.mu.Unlock()
	if on {
		wants := map[string]any{"any": 100}
		for _, ssrc := range ask {
			wants[strconv.FormatUint(uint64(ssrc), 10)] = 100
		}
		c.send(opSinkWants, wants)
		for _, ssrc := range ask {
			c.askKey(ssrc, true)
		}
	}
	if on != was && c.cfg.Shows != nil {
		c.cfg.Shows(user, on)
	}
}

// picture takes a packet of another account's video, and gives the
// picture it completes.
func (c *Conn) picture(user uint64, got received, pictures *assembler, version int) {
	data, lost := pictures.add(got.sequence, got.timestamp, got.marker, got.payload)
	if data != nil && version != 0 {
		who := godave.UserID(id(user))
		plain := make([]byte, c.dave.MaxDecryptedFrameSize(who, len(data)))
		n, err := c.dave.Decrypt(who, data, plain)
		if err != nil {
			// Its key is not here yet, or a part of it was another's.
			data, lost = nil, true
		} else {
			data = plain[:n]
		}
	}
	if lost {
		c.askKey(got.ssrc, false)
	}
	if data != nil && c.cfg.Picture != nil {
		c.cfg.Picture(user, Picture{Timestamp: got.timestamp, Data: data, Key: isKey(data)})
	}
}

// AskKey asks the account that sends video for a key picture, as when one
// of its pictures could not be decoded.
func (c *Conn) AskKey(user uint64) {
	c.mu.Lock()
	var ask []uint32
	for ssrc, u := range c.watched {
		if u == user {
			ask = append(ask, ssrc)
		}
	}
	c.mu.Unlock()
	for _, ssrc := range ask {
		c.askKey(ssrc, false)
	}
}

func (c *Conn) askKey(of uint32, now bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.sealer == nil || c.udp == nil || !now && time.Since(c.asked) < askEvery {
		return
	}
	c.asked = time.Now()
	c.udp.Write(c.sealer.sealRTCP(keyRequest(c.ssrc, of)))
}

// told takes what the server says of the video the account sends.
func (c *Conn) told(f feedback) {
	if len(f.resend) > 0 {
		c.mu.Lock()
		if c.sealer != nil && c.udp != nil && c.showing {
			for _, sequence := range f.resend {
				p := c.kept[int(sequence)%keep]
				if p.payload == nil || p.sequence != sequence {
					continue
				}
				// Sent again on a stream of its own, after the number
				// it had the first time.
				body := make([]byte, 2, 2+len(p.payload))
				binary.BigEndian.PutUint16(body, sequence)
				c.resent.sequence++
				c.udp.Write(c.sealer.sealVideo(rtxPayload, p.marker, c.resent.sequence, p.stamp, c.resent.ssrc, append(body, p.payload...)))
			}
		}
		c.mu.Unlock()
	}
	if f.key && c.cfg.KeyWanted != nil {
		c.cfg.KeyWanted()
	}
}

// SetVideo tells the others that the account sends video of the size
// from now on, or with on false that it has stopped.
func (c *Conn) SetVideo(on bool, width, height, frameRate int) error {
	c.mu.Lock()
	audio, video, again := c.ssrc, c.video.ssrc, c.resent.ssrc
	if video == 0 {
		c.mu.Unlock()
		return errors.New("voice: the server gave no stream for video")
	}
	began := on && !c.showing
	c.showing = on
	c.mu.Unlock()
	if !on {
		return c.send(opVideo, map[string]any{"audio_ssrc": audio, "video_ssrc": 0, "rtx_ssrc": 0, "streams": []any{}})
	}
	err := c.send(opVideo, map[string]any{
		"audio_ssrc": audio, "video_ssrc": video, "rtx_ssrc": again,
		"streams": []map[string]any{{
			"type": "video", "rid": "100", "ssrc": video, "active": true, "quality": 100, "rtx_ssrc": again,
			"max_bitrate": 8_000_000, "max_framerate": frameRate,
			"max_resolution": map[string]any{"type": "fixed", "width": width, "height": height},
		}},
	})
	if err != nil || !began {
		return err
	}
	go c.report()
	// A screen is shared with its sound, and the server waits to hear of
	// that before it passes anything on.
	return c.send(opSpeaking, map[string]any{"speaking": 2, "delay": 0, "ssrc": audio})
}

// report tells the server now and then how much video was sent.
func (c *Conn) report() {
	tick := time.NewTicker(reportEvery)
	defer tick.Stop()
	for {
		select {
		case <-c.ctx.Done():
			return
		case <-tick.C:
		}
		c.mu.Lock()
		if !c.showing {
			c.mu.Unlock()
			return
		}
		if v := c.video; c.sealer != nil && c.udp != nil && v.packets > 0 {
			c.udp.Write(c.sealer.sealRTCP(senderReport(v.ssrc, time.Now(), v.stamp, v.packets, v.octets)))
		}
		c.mu.Unlock()
	}
}

// SendPicture sends one picture of the account's own video: H.264, each
// unit after a start code. It reports whether the picture went out: one
// that cannot be encrypted yet for all who watch, or that nobody takes, is
// dropped, and the next to go out is then to be a key picture.
func (c *Conn) SendPicture(timestamp uint32, picture []byte) (sent bool, err error) {
	laid, clear, units, ok := layH264(picture)
	if !ok {
		return false, errors.New("voice: not a picture of H.264")
	}
	c.mu.Lock()
	if c.sealer == nil || c.udp == nil || !c.showing || c.unwanted {
		c.mu.Unlock()
		return false, nil
	}
	if c.version != 0 {
		if c.version < 0 || !c.dave.Ready() {
			c.mu.Unlock()
			return false, nil
		}
		sealed := make([]byte, len(laid)+64+20*len(clear))
		n, err := c.dave.EncryptRanges(laid, clear, sealed, func(e []byte) bool { return validH264(e, clear) })
		if err != nil {
			c.mu.Unlock()
			c.log.Warn("voice: a picture could not be encrypted", "err", err)
			return false, nil
		}
		laid = sealed[:n]
	}
	parts := payloads(laid, units)
	c.mu.Unlock()
	// A large picture is many packets: they go out a few at a time, for a
	// burst of them is what routers drop.
	for i, payload := range parts {
		if i > 0 && i%24 == 0 {
			time.Sleep(time.Millisecond)
		}
		c.mu.Lock()
		if c.sealer == nil || c.udp == nil {
			c.mu.Unlock()
			return false, nil
		}
		v, marker := &c.video, i == len(parts)-1
		v.sequence++
		v.packets++
		v.octets += uint32(len(payload))
		v.stamp = timestamp
		c.kept[int(v.sequence)%keep] = sentPacket{sequence: v.sequence, stamp: timestamp, marker: marker, payload: payload}
		_, err := c.udp.Write(c.sealer.sealVideo(h264Payload, marker, v.sequence, timestamp, v.ssrc, payload))
		c.mu.Unlock()
		if err != nil {
			return false, err
		}
	}
	return true, nil
}

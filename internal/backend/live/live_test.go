package live

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/diamondburned/arikawa/v3/gateway"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// mockDiscord stands in for Discord: the REST endpoints and the gateway
// the session uses, with one guild in it. It records what the client sent
// so tests can see how the session presents itself.
type mockDiscord struct {
	t      *testing.T
	server *httptest.Server
	mux    *http.ServeMux
	// ready changes the first event, for the test that needs it.
	tweak func(ready map[string]any)

	mu        sync.Mutex
	identify  map[string]any
	headers   map[string]http.Header // of the last request, by path
	acks      chan string            // channel/message of each ack
	reactions chan string            // method and emoji of each reaction request
	messages  []map[string]any       // of the text channel, oldest first
	nextID    int
	members   map[string]any // told of when asked for, by ID
	wanted    [][]string     // the members asked for, by request
	conn      *websocket.Conn
	seq       int
	// voiceStates are what the client said of its voice channel, and
	// noVoiceServer has no voice server named for it.
	voiceStates   []map[string]any
	noVoiceServer bool
	// streams are what the client said of shared screens, each as its op
	// and the key it names; fullStreams are those nobody more may watch.
	streams     []string
	fullStreams []string
}

const (
	mockToken = "mock-token"
	meID      = "100"
	guildID   = "1000"
	textID    = "1002"
	roleID    = "7000"
	voiceID   = "1004"
	hiddenID  = "1005"
)

func newMockDiscord(t *testing.T) *mockDiscord {
	m := &mockDiscord{t: t, headers: map[string]http.Header{}, acks: make(chan string, 16), reactions: make(chan string, 16), nextID: 5000}
	mux := http.NewServeMux()
	m.mux = mux
	mux.HandleFunc("GET /gw", m.gateway)
	mux.HandleFunc("GET /api/v9/channels/{id}/messages", func(w http.ResponseWriter, r *http.Request) {
		m.note(r)
		if r.Header.Get("Authorization") != mockToken {
			http.Error(w, `{"message":"401: Unauthorized","code":0}`, http.StatusUnauthorized)
			return
		}
		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		before := r.URL.Query().Get("before")
		m.mu.Lock()
		all := slices.Clone(m.messages)
		m.mu.Unlock()
		if before != "" {
			i := slices.IndexFunc(all, func(msg map[string]any) bool { return msg["id"] == before })
			if i >= 0 {
				all = all[:i]
			}
		}
		if len(all) > limit {
			all = all[len(all)-limit:]
		}
		slices.Reverse(all) // Discord answers newest first
		writeJSON(w, all)
	})
	mux.HandleFunc("POST /api/v9/channels/{id}/messages", func(w http.ResponseWriter, r *http.Request) {
		m.note(r)
		var body struct {
			Content   string   `json:"content"`
			Nonce     string   `json:"nonce"`
			Stickers  []string `json:"sticker_ids"`
			Reference *struct {
				MessageID string `json:"message_id"`
			} `json:"message_reference"`
		}
		// A message with files is a form: its JSON in one part, a file in
		// each of the others.
		var files []any
		payload := io.Reader(r.Body)
		if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
			if err := r.ParseMultipartForm(1 << 20); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			payload = strings.NewReader(r.FormValue("payload_json"))
			for field, parts := range r.MultipartForm.File {
				for _, part := range parts {
					files = append(files, map[string]any{
						"id": fmt.Sprint(9000 + len(files)), "filename": part.Filename, "size": part.Size,
						"url": "https://cdn.discordapp.com/attachments/1/2/" + part.Filename, "proxy_url": "https://media.discordapp.net/attachments/1/2/" + part.Filename,
						"description": field,
					})
				}
			}
		}
		if err := json.NewDecoder(payload).Decode(&body); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		var original map[string]any
		if body.Reference != nil {
			original = m.find(body.Reference.MessageID)
		}
		msg := m.add(meID, "juniper", body.Content)
		msg["nonce"] = body.Nonce
		var items []any
		for _, id := range body.Stickers {
			items = append(items, map[string]any{"id": id, "name": "still", "format_type": 1})
		}
		msg["sticker_items"] = items
		if files != nil {
			msg["attachments"] = files
		}
		if body.Reference != nil {
			msg["type"] = 19
			msg["message_reference"] = map[string]any{"message_id": body.Reference.MessageID, "channel_id": textID, "guild_id": guildID}
			if original != nil {
				msg["referenced_message"] = original
			}
		}
		writeJSON(w, msg)
		m.dispatch("MESSAGE_CREATE", msg)
	})
	mux.HandleFunc("POST /api/v9/channels/{id}/typing", func(w http.ResponseWriter, r *http.Request) {
		m.note(r)
		m.reactions <- "typing " + r.PathValue("id")
		w.WriteHeader(http.StatusNoContent)
	})
	// A reaction of the account's: PUT adds it, DELETE takes it back.
	reaction := func(w http.ResponseWriter, r *http.Request) {
		m.note(r)
		kind := "MESSAGE_REACTION_ADD"
		if r.Method == http.MethodDelete {
			kind = "MESSAGE_REACTION_REMOVE"
		}
		m.reactions <- r.Method + " " + r.PathValue("emoji")
		name, id, _ := strings.Cut(r.PathValue("emoji"), ":")
		emoji := map[string]any{"name": name, "id": nil}
		if id != "" {
			emoji["id"] = id
		}
		w.WriteHeader(http.StatusNoContent)
		m.dispatch(kind, map[string]any{
			"user_id": meID, "channel_id": textID, "guild_id": guildID, "message_id": r.PathValue("message"), "emoji": emoji,
		})
	}
	mux.HandleFunc("GET /api/v9/channels/{id}/messages/{message}/reactions/{emoji}", func(w http.ResponseWriter, r *http.Request) {
		m.note(r)
		m.reactions <- "GET " + r.PathValue("emoji") + " type=" + r.URL.Query().Get("type")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte("[]"))
	})
	mux.HandleFunc("PUT /api/v9/channels/{id}/messages/{message}/reactions/{emoji}/{who}", reaction)
	mux.HandleFunc("DELETE /api/v9/channels/{id}/messages/{message}/reactions/{emoji}/{who}", reaction)
	mux.HandleFunc("PATCH /api/v9/channels/{id}/messages/{message}", func(w http.ResponseWriter, r *http.Request) {
		m.note(r)
		var body struct {
			Content string `json:"content"`
		}
		json.NewDecoder(r.Body).Decode(&body)
		msg := m.find(r.PathValue("message"))
		if msg == nil {
			http.Error(w, `{"message":"Unknown Message","code":10008}`, http.StatusNotFound)
			return
		}
		m.mu.Lock()
		msg["content"] = body.Content
		msg["edited_timestamp"] = "2026-12-27T12:30:00Z"
		out := maps.Clone(msg)
		m.mu.Unlock()
		writeJSON(w, out)
		m.dispatch("MESSAGE_UPDATE", out)
	})
	mux.HandleFunc("DELETE /api/v9/channels/{id}/messages/{message}", func(w http.ResponseWriter, r *http.Request) {
		m.note(r)
		id := r.PathValue("message")
		m.mu.Lock()
		m.messages = slices.DeleteFunc(m.messages, func(msg map[string]any) bool { return msg["id"] == id })
		m.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
		m.dispatch("MESSAGE_DELETE", map[string]any{"id": id, "channel_id": textID, "guild_id": guildID})
	})
	mux.HandleFunc("POST /api/v9/channels/{id}/messages/{message}/ack", func(w http.ResponseWriter, r *http.Request) {
		m.note(r)
		m.acks <- r.PathValue("id") + "/" + r.PathValue("message")
		json.NewEncoder(w).Encode(map[string]any{"token": nil})
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		m.note(r)
		t.Errorf("mock Discord: unexpected request %s %s", r.Method, r.URL.Path)
		http.NotFound(w, r)
	})
	m.server = httptest.NewServer(mux)
	t.Cleanup(m.server.Close)

	// arikawa's endpoints are fixed at discord.com: send them here.
	target, _ := url.Parse(m.server.URL)
	oldBase, oldGateway := apiBase, gatewayURL
	apiBase, gatewayURL = target, "ws://"+target.Host+"/gw"
	t.Cleanup(func() { apiBase, gatewayURL = oldBase, oldGateway })
	return m
}

// handle answers one more endpoint, for the test that needs it.
func (m *mockDiscord) handle(pattern string, fn http.HandlerFunc) {
	m.mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
		m.note(r)
		fn(w, r)
	})
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

func (m *mockDiscord) note(r *http.Request) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.headers[r.URL.Path] = r.Header.Clone()
}

// find is the stored message with an ID, or nil.
func (m *mockDiscord) find(id string) map[string]any {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, msg := range m.messages {
		if msg["id"] == id {
			return msg
		}
	}
	return nil
}

// add stores a message of the text channel and returns it.
func (m *mockDiscord) add(authorID, author, content string) map[string]any {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.nextID++
	msg := map[string]any{
		"id":         strconv.Itoa(m.nextID),
		"channel_id": textID,
		"guild_id":   guildID,
		"content":    content,
		"timestamp":  time.Date(2026, 12, 27, 12, 0, m.nextID%60, 0, time.UTC).Format(time.RFC3339),
		"author":     map[string]any{"id": authorID, "username": author, "global_name": strings.ToUpper(author[:1]) + author[1:]},
	}
	m.messages = append(m.messages, msg)
	return msg
}

// dispatch sends a gateway event to the connected client.
func (m *mockDiscord) dispatch(kind string, data any) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.conn == nil {
		m.t.Errorf("mock Discord: %s with no gateway connection", kind)
		return
	}
	m.seq++
	if err := m.conn.WriteJSON(map[string]any{"op": 0, "t": kind, "s": m.seq, "d": data}); err != nil {
		m.t.Logf("mock Discord: writing %s: %v", kind, err)
	}
}

func (m *mockDiscord) gateway(w http.ResponseWriter, r *http.Request) {
	m.note(r)
	conn, err := (&websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}).Upgrade(w, r, nil)
	if err != nil {
		m.t.Errorf("mock Discord: upgrade: %v", err)
		return
	}
	defer conn.Close()
	conn.WriteJSON(map[string]any{"op": 10, "d": map[string]any{"heartbeat_interval": 41250}})
	for {
		var frame struct {
			Op int             `json:"op"`
			D  json.RawMessage `json:"d"`
		}
		if err := conn.ReadJSON(&frame); err != nil {
			return
		}
		switch frame.Op {
		case 1: // heartbeat
			m.mu.Lock()
			conn.WriteJSON(map[string]any{"op": 11})
			m.mu.Unlock()
		case 2: // identify
			var id map[string]any
			json.Unmarshal(frame.D, &id)
			m.mu.Lock()
			m.identify = id
			m.mu.Unlock()
			if id["token"] != mockToken {
				conn.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(4004, "Authentication failed."))
				return
			}
			m.mu.Lock()
			m.conn = conn
			m.mu.Unlock()
			ready := m.ready()
			if m.tweak != nil {
				m.tweak(ready)
			}
			// A client that asks for versioned lists gets them in an object.
			caps, _ := id["capabilities"].(float64)
			for bit, key := range map[gateway.Capabilities]string{
				gateway.VersionedReadStates:         "read_state",
				gateway.VersionedUserGuildSetttings: "user_guild_settings",
			} {
				if gateway.Capabilities(caps)&bit != 0 {
					ready[key] = map[string]any{"entries": ready[key], "partial": false, "version": 1}
				}
			}
			m.dispatch("READY", ready)
		case 4: // which voice channel the account is in
			var state map[string]any
			json.Unmarshal(frame.D, &state)
			m.mu.Lock()
			m.voiceStates = append(m.voiceStates, state)
			m.mu.Unlock()
			m.dispatch("VOICE_STATE_UPDATE", map[string]any{
				"guild_id": state["guild_id"], "channel_id": state["channel_id"], "user_id": meID, "session_id": "session",
				"self_mute": state["self_mute"], "self_deaf": state["self_deaf"],
			})
			if state["channel_id"] != nil && !m.noVoiceServer {
				m.dispatch("VOICE_SERVER_UPDATE", map[string]any{
					"guild_id": state["guild_id"], "channel_id": state["channel_id"], "token": "voice-token", "endpoint": "voice.test:443",
				})
			}
		case 18, 19, 20, 22: // a shared screen: begin, end, watch, pause
			var d struct {
				Key     string `json:"stream_key"`
				Guild   string `json:"guild_id"`
				Channel string `json:"channel_id"`
			}
			json.Unmarshal(frame.D, &d)
			if frame.Op == 18 {
				d.Key = "guild:" + d.Guild + ":" + d.Channel + ":" + meID
			}
			m.mu.Lock()
			m.streams = append(m.streams, fmt.Sprint(frame.Op, " ", d.Key))
			full := slices.Contains(m.fullStreams, d.Key)
			m.mu.Unlock()
			switch {
			case frame.Op == 22:
			case frame.Op == 19:
				m.dispatch("STREAM_DELETE", map[string]any{"stream_key": d.Key, "reason": "user_requested"})
			case full:
				m.dispatch("STREAM_DELETE", map[string]any{"stream_key": d.Key, "reason": "stream_full"})
			default:
				m.dispatch("STREAM_CREATE", map[string]any{
					"stream_key": d.Key, "rtc_server_id": "7001", "rtc_channel_id": "7002", "region": "test", "viewer_ids": []string{}, "paused": false,
				})
				m.dispatch("STREAM_SERVER_UPDATE", map[string]any{"stream_key": d.Key, "token": "stream-token", "endpoint": "stream.test:443"})
			}
		case 8: // ask for members
			var ask struct {
				Users []string `json:"user_ids"`
			}
			json.Unmarshal(frame.D, &ask)
			found := []any{}
			m.mu.Lock()
			m.wanted = append(m.wanted, ask.Users)
			for _, id := range ask.Users {
				if member, ok := m.members[id]; ok {
					found = append(found, member)
				}
			}
			m.mu.Unlock()
			m.dispatch("GUILD_MEMBERS_CHUNK", map[string]any{"guild_id": guildID, "members": found, "chunk_index": 0, "chunk_count": 1})
		case 14: // subscribe to a guild's member list
			var sub struct {
				Channels map[string][][2]int `json:"channels"`
			}
			json.Unmarshal(frame.D, &sub)
			if _, ok := sub.Channels[textID]; ok {
				m.dispatch("GUILD_MEMBER_LIST_UPDATE", m.memberList())
			}
		}
	}
}

// memberList is the whole member list of the text channel, which no
// overwrite narrows: a role with one member, one more online, one offline.
func (m *mockDiscord) memberList() map[string]any {
	member := func(id, name, nick, status string, roles []string, activities ...map[string]any) map[string]any {
		return map[string]any{"member": map[string]any{
			"user": map[string]any{"id": id, "username": name}, "nick": nick, "roles": roles,
			"presence": map[string]any{"user": map[string]any{"id": id}, "status": status, "activities": activities},
		}}
	}
	group := func(id string, count int) map[string]any {
		return map[string]any{"group": map[string]any{"id": id, "count": count}}
	}
	return map[string]any{
		"id": "everyone", "guild_id": guildID, "member_count": 3, "online_count": 2,
		"groups": []any{group(roleID, 1)["group"], group("online", 1)["group"], group("offline", 1)["group"]},
		"ops": []any{map[string]any{"op": "SYNC", "range": []int{0, 99}, "items": []any{
			group(roleID, 1),
			member("101", "marlow", "Mar", "idle", []string{roleID}, map[string]any{"name": "Go", "type": 0}),
			group("online", 1),
			member(meID, "juniper", "mik", "online", []string{}),
			group("offline", 1),
			member("102", "clyde", "", "offline", []string{}),
		}}},
	}
}

// ready is the first event: the account and its one guild, with a
// channel in a category, a voice channel, and a channel the account may
// not view.
func (m *mockDiscord) ready() map[string]any {
	const viewChannel = 1 << 10
	channel := func(id, name string, kind, position int, parent string, overwrites ...map[string]any) map[string]any {
		c := map[string]any{"id": id, "guild_id": guildID, "name": name, "type": kind, "position": position, "permission_overwrites": overwrites}
		if parent != "" {
			c["parent_id"] = parent
		}
		return c
	}
	deny := map[string]any{"id": guildID, "type": 0, "allow": "0", "deny": strconv.Itoa(viewChannel)}
	return map[string]any{
		"v":                  9,
		"session_id":         "session",
		"resume_gateway_url": "ws://" + strings.TrimPrefix(m.server.URL, "http://") + "/gw",
		"user":               map[string]any{"id": meID, "username": "juniper", "global_name": "June"},
		// The account has read the text channel up to its first message.
		"read_state": []any{map[string]any{"id": textID, "last_message_id": "1", "mention_count": 0}, map[string]any{"id": "3002", "last_message_id": 0, "mention_count": 2}},
		"private_channels": []any{
			map[string]any{"id": "3001", "type": 1, "last_message_id": "10", "recipients": []any{map[string]any{"id": "101", "username": "marlow", "global_name": "Marlow"}}},
			map[string]any{"id": "3002", "type": 3, "last_message_id": "20", "recipients": []any{
				map[string]any{"id": "101", "username": "marlow", "global_name": "Marlow"},
				map[string]any{"id": "102", "username": "clyde"},
			}},
		},
		"relationships": []any{map[string]any{"id": "101", "type": 1, "nickname": nil, "user": map[string]any{"id": "101", "username": "marlow", "global_name": "Marlow"}}},
		"user_settings": map[string]any{"guild_positions": []string{guildID}},
		"guilds": []any{map[string]any{
			"id": guildID, "name": "Maple Lodge", "owner_id": "999",
			"roles": []any{
				map[string]any{"id": guildID, "name": "@everyone", "permissions": strconv.Itoa(viewChannel | 1<<11 | 1<<16)},
				map[string]any{"id": roleID, "name": "maintainers", "permissions": "0", "color": 0x3498db, "hoist": true, "position": 1},
			},
			"members": []any{map[string]any{"user": map[string]any{"id": meID, "username": "juniper"}, "roles": []string{}, "nick": "mik"}},
			"channels": []any{
				channel(voiceID, "General", 2, 0, "1003"),
				channel("1003", "Voice Channels", 4, 1, ""),
				channel(textID, "general", 0, 0, "1001"),
				channel("1001", "Text Channels", 4, 0, ""),
				channel(hiddenID, "secret", 0, 1, "1001", deny),
			},
		}},
	}
}

func connectMock(t *testing.T) (*mockDiscord, backend.Session) {
	t.Helper()
	return connectTweaked(t, nil)
}

func connectTweaked(t *testing.T, tweak func(ready map[string]any)) (*mockDiscord, backend.Session) {
	t.Helper()
	m := newMockDiscord(t)
	m.tweak = tweak
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	s, err := Connect(ctx, mockToken)
	if err != nil {
		t.Fatalf("Connect: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	return m, s
}

func TestConnectShowsGuildsAndChannels(t *testing.T) {
	_, s := connectMock(t)
	if me := s.Me(); me.Username != "juniper" || me.Name != "June" {
		t.Fatalf("Me = %+v", me)
	}
	guilds := s.Guilds()
	if len(guilds) != 1 || guilds[0].Name != "Maple Lodge" {
		t.Fatalf("Guilds = %+v", guilds)
	}
	var names []string
	for _, c := range s.Channels(guilds[0].ID) {
		names = append(names, c.Name)
	}
	// Sorted as Discord lists them, without the channel the account may
	// not view.
	want := []string{"Text Channels", "general", "Voice Channels", "General"}
	if !slices.Equal(names, want) {
		t.Fatalf("channels = %v, want %v", names, want)
	}
}

func TestIdentifiesAsTheWebClient(t *testing.T) {
	m, s := connectMock(t)
	if _, err := s.Messages(context.Background(), backend.ID(1002), 0, 10); err != nil {
		t.Fatal(err)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	props, _ := m.identify["properties"].(map[string]any)
	if props["browser"] != browserName() || props["browser_user_agent"] != browserUserAgent() {
		t.Errorf("identify properties = %v", props)
	}
	if props["client_build_number"] != float64(clientBuildNumber) || props["client_launch_id"] == "" {
		t.Errorf("identify properties = %v", props)
	}
	if _, bot := m.identify["intents"]; bot {
		t.Error("identify carries intents, as a bot's does")
	}
	if len(m.headers) < 2 {
		t.Fatalf("saw requests for %d paths, want the gateway and the API", len(m.headers))
	}
	for path, h := range m.headers {
		if agent := h.Get("User-Agent"); agent != browserUserAgent() {
			t.Errorf("%s was asked for as %q, want the browser's user agent", path, agent)
		}
		if origin := h.Get("Origin"); origin != "https://discord.com" {
			t.Errorf("%s: Origin = %q", path, origin)
		}
		if path == "/gw" {
			continue
		}
		// The API: what the browser adds, and what the web client adds.
		for _, name := range []string{"Sec-Ch-Ua", "Sec-Fetch-Site", "Accept-Language", "X-Discord-Locale", "X-Super-Properties"} {
			if h.Get(name) == "" {
				t.Errorf("%s: no %s header", path, name)
			}
		}
		raw, err := base64.StdEncoding.DecodeString(h.Get("X-Super-Properties"))
		if err != nil {
			t.Fatalf("%s: X-Super-Properties: %v", path, err)
		}
		var super map[string]any
		if err := json.Unmarshal(raw, &super); err != nil {
			t.Fatalf("%s: X-Super-Properties: %v", path, err)
		}
		// One launch: the API and the gateway have to agree.
		for _, key := range []string{"browser", "browser_version", "browser_user_agent", "client_build_number", "client_launch_id", "os"} {
			if super[key] != props[key] {
				t.Errorf("%s: super property %s = %v, identified with %v", path, key, super[key], props[key])
			}
		}
	}
}

func TestBadTokenIsRefused(t *testing.T) {
	newMockDiscord(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	_, err := Connect(ctx, "wrong")
	if !errors.Is(err, backend.ErrBadToken) {
		t.Fatalf("Connect with a bad token: %v, want ErrBadToken", err)
	}
}

func TestMessages(t *testing.T) {
	m, s := connectMock(t)
	for i := range 7 {
		m.add("101", "marlow", fmt.Sprintf("message %d", i))
	}
	ctx := context.Background()
	channel, _ := strconv.ParseUint(textID, 10, 64)

	page, err := s.Messages(ctx, backend.ID(channel), 0, 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(page) != 3 || page[0].Content != "message 4" || page[2].Content != "message 6" {
		t.Fatalf("latest page = %+v", page)
	}
	if page[0].Author.Name != "Marlow" || page[0].Time.IsZero() {
		t.Fatalf("message = %+v", page[0])
	}
	older, err := s.Messages(ctx, backend.ID(channel), page[0].ID, 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(older) != 3 || older[0].Content != "message 1" || older[2].Content != "message 3" {
		t.Fatalf("older page = %+v", older)
	}
}

func TestSendAndEvents(t *testing.T) {
	m, s := connectMock(t)
	events := make(chan backend.Event, 16)
	s.Subscribe(func(ev backend.Event) { events <- ev })
	channel, _ := strconv.ParseUint(textID, 10, 64)

	sent, err := s.Send(context.Background(), backend.ID(channel), backend.Outgoing{Content: "hello", Nonce: "nonce-1"})
	if err != nil {
		t.Fatal(err)
	}
	if sent.Content != "hello" || sent.Nonce != "nonce-1" {
		t.Fatalf("sent = %+v", sent)
	}
	next := func(what string) backend.Event {
		t.Helper()
		for {
			select {
			case ev := <-events:
				if _, ok := ev.(backend.GuildsChanged); ok {
					continue
				}
				if _, ok := ev.(backend.ConnChanged); ok {
					continue
				}
				if _, ok := ev.(backend.ReadChanged); ok {
					continue
				}
				return ev
			case <-time.After(5 * time.Second):
				t.Fatalf("no %s event", what)
			}
		}
	}
	if ev, ok := next("create").(backend.MessageCreated); !ok || ev.Message.ID != sent.ID || ev.Message.Nonce != "nonce-1" {
		t.Fatalf("echo = %+v", ev)
	}
	// The account's nickname in the guild names its messages there.
	if sent.Author.Name != "mik" {
		t.Errorf("author of a guild message = %q, want the nickname", sent.Author.Name)
	}

	other := m.add("101", "marlow", "hi")
	m.dispatch("MESSAGE_CREATE", other)
	if ev, ok := next("create").(backend.MessageCreated); !ok || ev.Message.Content != "hi" {
		t.Fatalf("incoming = %+v", ev)
	}
	m.dispatch("MESSAGE_UPDATE", map[string]any{"id": other["id"], "channel_id": textID, "guild_id": guildID, "content": "hi!", "edited_timestamp": "2026-12-27T12:30:00Z", "author": other["author"]})
	if ev, ok := next("update").(backend.MessageUpdated); !ok || ev.Message.Content != "hi!" || ev.Message.Edited.IsZero() {
		t.Fatalf("update = %+v", ev)
	}
	m.dispatch("MESSAGE_DELETE", map[string]any{"id": other["id"], "channel_id": textID, "guild_id": guildID})
	if ev, ok := next("delete").(backend.MessageDeleted); !ok || ev.ID.String() != other["id"] {
		t.Fatalf("delete = %+v", ev)
	}
}

func TestDirectMessages(t *testing.T) {
	m, s := connectMock(t)
	names := func() []string {
		var out []string
		for _, c := range s.Channels(backend.Home) {
			out = append(out, c.Name)
		}
		return out
	}
	waiting := func(at int) int { return s.Channels(backend.Home)[at].Mentions }
	if waiting(0) != 2 || waiting(1) != 0 {
		t.Errorf("at first %d and %d wait, want 2 and none", waiting(0), waiting(1))
	}
	// The group has the later message.
	if got, want := names(), []string{"Marlow, clyde", "Marlow"}; !slices.Equal(got, want) {
		t.Fatalf("direct messages = %v, want %v", got, want)
	}
	// One nobody wrote in yet is as late as it was made.
	m.dispatch("CHANNEL_CREATE", map[string]any{"id": "5", "type": 1, "last_message_id": nil, "recipients": []any{map[string]any{"id": "104", "username": "fennel"}}})
	for deadline := time.Now().Add(5 * time.Second); len(names()) < 3 && time.Now().Before(deadline); {
		time.Sleep(10 * time.Millisecond)
	}
	if got, want := names(), []string{"Marlow, clyde", "Marlow", "fennel"}; !slices.Equal(got, want) {
		t.Fatalf("direct messages = %v, want %v", got, want)
	}
	if kind := s.Channels(backend.Home)[1].Kind; kind != backend.KindDM {
		t.Fatalf("kind of a direct message = %v", kind)
	}

	events := make(chan backend.Event, 16)
	s.Subscribe(func(ev backend.Event) { events <- ev })
	m.dispatch("MESSAGE_CREATE", map[string]any{
		"id": "9000", "channel_id": "3001", "content": "psst", "timestamp": "2026-12-27T12:00:00Z",
		"author": map[string]any{"id": "101", "username": "marlow", "global_name": "Marlow"},
	})
	for {
		select {
		case ev := <-events:
			if _, ok := ev.(backend.MessageCreated); !ok {
				continue
			}
		case <-time.After(5 * time.Second):
			t.Fatal("no message event")
		}
		break
	}
	// Each message of one never read counts, until it is read.
	m.dispatch("MESSAGE_CREATE", map[string]any{
		"id": "9001", "channel_id": "3001", "content": "hello?", "timestamp": "2026-12-27T12:00:01Z",
		"author": map[string]any{"id": "101", "username": "marlow", "global_name": "Marlow"},
	})
	until := func(want int) {
		t.Helper()
		for range 250 {
			if waiting(0) == want {
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Errorf("%d wait, want %d", waiting(0), want)
	}
	until(2)
	s.MarkRead(3001, 9001)
	until(0)
	// A friend goes by the name this account gave it.
	m.dispatch("RELATIONSHIP_UPDATE", map[string]any{"id": "101", "type": 1, "nickname": "Kettle pal"})
	named := func(want string) {
		t.Helper()
		for range 250 {
			if s.Channels(backend.Home)[0].Name == want && s.Contacts()[0].User.Name == want {
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Errorf("it is called %q and %q, want %q", s.Channels(backend.Home)[0].Name, s.Contacts()[0].User.Name, want)
	}
	named("Kettle pal")
	m.dispatch("RELATIONSHIP_UPDATE", map[string]any{"id": "101", "type": 1, "nickname": nil})
	named("Marlow")
	// One the account ignores is told of, friend or not.
	m.dispatch("RELATIONSHIP_UPDATE", map[string]any{"id": "101", "type": 1, "user_ignored": true})
	for range 250 {
		if s.Contacts()[0].Ignored {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !s.Contacts()[0].Ignored {
		t.Error("a friend that is ignored is not told of as one")
	}
	m.dispatch("RELATIONSHIP_UPDATE", map[string]any{"id": "101", "type": 1})
	// A new message moves its conversation to the top.
	if got, want := names(), []string{"Marlow", "Marlow, clyde", "fennel"}; !slices.Equal(got, want) {
		t.Fatalf("direct messages after a message = %v, want %v", got, want)
	}
}

func TestMentionsAreNamed(t *testing.T) {
	m, s := connectMock(t)
	events := make(chan backend.Event, 16)
	s.Subscribe(func(ev backend.Event) { events <- ev })
	m.dispatch("MESSAGE_CREATE", map[string]any{
		"id": "9100", "channel_id": textID, "guild_id": guildID, "timestamp": "2026-12-27T12:00:00Z",
		"content":  "<@" + meID + "> and <@101> in <#" + textID + ">, not <@&555> or <@777>",
		"author":   map[string]any{"id": "101", "username": "marlow", "global_name": "Marlow"},
		"mentions": []any{map[string]any{"id": "101", "username": "marlow", "global_name": "Marlow"}, map[string]any{"id": meID, "username": "juniper", "global_name": "June"}},
	})
	var msg backend.Message
	for msg.ID == 0 {
		select {
		case ev := <-events:
			if created, ok := ev.(backend.MessageCreated); ok {
				msg = created.Message
			}
		case <-time.After(5 * time.Second):
			t.Fatal("no message event")
		}
	}
	if !msg.MentionsMe {
		t.Error("the message does not count as mentioning the account")
	}
	// A role and a user nothing names are left out.
	if len(msg.Mentions) != 3 {
		t.Fatalf("mentions = %+v, want three", msg.Mentions)
	}
	for _, mn := range msg.Mentions {
		if mn.Name == "" {
			t.Errorf("mention %+v has no name", mn)
		}
	}
	if name, _ := msg.MentionName(backend.MentionUser, 101); name != "Marlow" {
		t.Errorf("name of the mentioned user = %q, want Marlow", name)
	}
}

func TestUnreadAndMarkRead(t *testing.T) {
	m, s := connectMock(t)
	text := func() backend.Channel {
		for _, c := range s.Channels(1000) {
			if c.ID.String() == textID {
				return c
			}
		}
		t.Fatal("the text channel is not listed")
		return backend.Channel{}
	}
	if c := text(); c.Unread {
		t.Fatal("the channel starts unread")
	}

	events := make(chan backend.Event, 16)
	s.Subscribe(func(ev backend.Event) { events <- ev })
	waitRead := func() {
		t.Helper()
		for {
			select {
			case ev := <-events:
				if _, ok := ev.(backend.ReadChanged); ok {
					return
				}
			case <-time.After(5 * time.Second):
				t.Fatal("no read event")
			}
		}
	}
	msg := m.add("101", "marlow", "look")
	msg["mentions"] = []any{map[string]any{"id": meID, "username": "juniper"}}
	m.dispatch("MESSAGE_CREATE", msg)
	waitRead()
	if c := text(); !c.Unread || c.Mentions != 1 {
		t.Fatalf("after a mention: unread %v, %d mentions; want unread with one", c.Unread, c.Mentions)
	}
	if g := s.Guilds()[0]; !g.Unread || g.Mentions != 1 {
		t.Fatalf("the guild after a mention: unread %v, %d mentions", g.Unread, g.Mentions)
	}

	id, _ := strconv.ParseUint(msg["id"].(string), 10, 64)
	s.MarkRead(text().ID, backend.ID(id))
	select {
	case ack := <-m.acks:
		if want := textID + "/" + msg["id"].(string); ack != want {
			t.Fatalf("acked %s, want %s", ack, want)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Discord was not told")
	}
	if c := text(); c.Unread || c.Mentions != 0 {
		t.Fatalf("after reading: unread %v, %d mentions", c.Unread, c.Mentions)
	}
	if g := s.Guilds()[0]; g.Unread {
		t.Fatal("the guild is still unread")
	}
}

func TestReplyEditDelete(t *testing.T) {
	m, s := connectMock(t)
	ctx := context.Background()
	original := m.add("101", "marlow", "the question")
	originalID, _ := strconv.ParseUint(original["id"].(string), 10, 64)

	reply, err := s.Send(ctx, 1002, backend.Outgoing{Content: "the answer", ReplyTo: backend.ID(originalID)})
	if err != nil {
		t.Fatal(err)
	}
	if reply.Reply.ID != backend.ID(originalID) || reply.Reply.Content != "the question" || reply.Reply.Author.Name != "Marlow" || reply.Reply.Gone {
		t.Fatalf("reply = %+v", reply.Reply)
	}
	// History carries the reply too.
	page, err := s.Messages(ctx, 1002, 0, 50)
	if err != nil {
		t.Fatal(err)
	}
	if last := page[len(page)-1]; last.ID != reply.ID || last.Reply.Content != "the question" {
		t.Fatalf("the reply in history = %+v", last)
	}

	events := make(chan backend.Event, 16)
	s.Subscribe(func(ev backend.Event) { events <- ev })
	edited, err := s.Edit(ctx, 1002, reply.ID, "a better answer")
	if err != nil {
		t.Fatal(err)
	}
	if edited.Content != "a better answer" || edited.Edited.IsZero() {
		t.Fatalf("edited = %+v", edited)
	}
	if err := s.Delete(ctx, 1002, reply.ID); err != nil {
		t.Fatal(err)
	}
	var updated, deleted bool
	for !updated || !deleted {
		select {
		case ev := <-events:
			switch ev := ev.(type) {
			case backend.MessageUpdated:
				updated = ev.Message.ID == reply.ID && ev.Message.Content == "a better answer"
			case backend.MessageDeleted:
				deleted = ev.ID == reply.ID
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("events: updated %v, deleted %v", updated, deleted)
		}
	}

	// A reply to a message Discord no longer has.
	m.dispatch("MESSAGE_CREATE", map[string]any{
		"id": "9200", "channel_id": textID, "guild_id": guildID, "type": 19, "content": "to nothing",
		"timestamp": "2026-12-27T12:40:00Z", "author": original["author"],
		"message_reference": map[string]any{"message_id": "77", "channel_id": textID},
	})
	for {
		select {
		case ev := <-events:
			created, ok := ev.(backend.MessageCreated)
			if !ok {
				continue
			}
			if created.Message.Reply.ID != 77 || !created.Message.Reply.Gone {
				t.Fatalf("a reply to a deleted message = %+v", created.Message.Reply)
			}
			return
		case <-time.After(5 * time.Second):
			t.Fatal("no message event")
		}
	}
}

func TestReactions(t *testing.T) {
	m, s := connectMock(t)
	ctx := context.Background()
	events := make(chan backend.Event, 16)
	s.Subscribe(func(ev backend.Event) { events <- ev })
	msg := m.add("101", "marlow", "react to this")
	msg["reactions"] = []any{
		map[string]any{"count": 2, "me": false, "emoji": map[string]any{"id": "55", "name": "blob"}},
		map[string]any{
			"count": 5, "count_details": map[string]any{"burst": 2, "normal": 3}, "me": false, "me_burst": true,
			"burst_colors": []any{"#417022"}, "emoji": map[string]any{"id": nil, "name": "\U0001F384"},
		},
	}
	m.dispatch("MESSAGE_CREATE", msg)
	id, _ := strconv.ParseUint(msg["id"].(string), 10, 64)

	next := func(what string) backend.Message {
		t.Helper()
		for {
			select {
			case ev := <-events:
				switch ev := ev.(type) {
				case backend.MessageCreated:
					return ev.Message
				case backend.MessageUpdated:
					return ev.Message
				}
			case <-time.After(5 * time.Second):
				t.Fatalf("no event for %s", what)
			}
		}
	}
	reacted := func(what string) backend.Reacted {
		t.Helper()
		for {
			select {
			case ev := <-events:
				if r, ok := ev.(backend.Reacted); ok {
					return r
				}
			case <-time.After(5 * time.Second):
				t.Fatalf("no event for %s", what)
			}
		}
	}
	blob := backend.Emoji{ID: 55, Name: "blob"}
	if got := next("the message").Reactions; len(got) != 2 || got[0] != (backend.Reaction{Emoji: blob, Count: 2}) ||
		got[1] != (backend.Reaction{Emoji: backend.Emoji{Name: "\U0001F384"}, Count: 3, Supers: 2, MySuper: true, Colors: [3]string{"#417022"}}) {
		t.Fatalf("reactions of the new message = %+v", got)
	}

	thumb := backend.Emoji{Name: "\U0001F44D"}
	if err := s.React(ctx, 1002, backend.ID(id), thumb); err != nil {
		t.Fatal(err)
	}
	if got := <-m.reactions; got != "PUT \U0001F44D" {
		t.Fatalf("request = %q", got)
	}
	if got := reacted("the reaction"); got != (backend.Reacted{ChannelID: 1002, MessageID: backend.ID(id), Emoji: thumb, Mine: true, Added: true}) {
		t.Fatalf("after reacting = %+v", got)
	}

	// A server's own emoji is named name:id.
	if err := s.React(ctx, 1002, backend.ID(id), blob); err != nil {
		t.Fatal(err)
	}
	if got := <-m.reactions; got != "PUT blob:55" {
		t.Fatalf("request = %q", got)
	}
	if got := reacted("the custom reaction"); !got.Emoji.Same(blob) || !got.Mine || !got.Added {
		t.Fatalf("after reacting with a custom emoji = %+v", got)
	}

	if err := s.Unreact(ctx, 1002, backend.ID(id), thumb); err != nil {
		t.Fatal(err)
	}
	if got := <-m.reactions; got != "DELETE \U0001F44D" {
		t.Fatalf("request = %q", got)
	}
	if got := reacted("the removal"); got.Emoji != thumb || !got.Mine || got.Added {
		t.Fatalf("after taking it back = %+v", got)
	}

	// Super reactions are counted apart, and colored.
	super := map[string]any{
		"user_id": "77", "channel_id": textID, "guild_id": guildID, "message_id": fmt.Sprint(id),
		"emoji": map[string]any{"id": "55", "name": "blob"}, "type": 1, "burst": true,
		"burst_colors": []any{"#4c704f", "#5f903e", "#417022", "#601e17"},
	}
	m.dispatch("MESSAGE_REACTION_ADD", super)
	colors := [3]string{"#4c704f", "#5f903e", "#417022"}
	if got := reacted("a super reaction"); !got.Super || !got.Added || got.Mine || got.Colors != colors {
		t.Fatalf("a super reaction = %+v", got)
	}
	m.dispatch("MESSAGE_REACTION_REMOVE", super)
	if got := reacted("a super reaction taken back"); !got.Super || got.Added {
		t.Fatalf("a super reaction taken back = %+v", got)
	}
	if _, err := s.Reactors(ctx, 1002, backend.ID(id), blob, true); err != nil {
		t.Fatal(err)
	}
	if got := <-m.reactions; got != "GET blob:55 type=1" {
		t.Fatalf("request = %q", got)
	}
}

func TestTyping(t *testing.T) {
	m, s := connectMock(t)
	events := make(chan backend.Event, 16)
	s.Subscribe(func(ev backend.Event) { events <- ev })
	typist := func() backend.TypingStarted {
		t.Helper()
		for {
			select {
			case ev := <-events:
				if typing, ok := ev.(backend.TypingStarted); ok {
					return typing
				}
			case <-time.After(5 * time.Second):
				t.Fatal("no typing event")
			}
		}
	}
	// In a guild the event names the member, by nickname.
	m.dispatch("TYPING_START", map[string]any{
		"channel_id": textID, "guild_id": guildID, "user_id": "101", "timestamp": 1798372800,
		"member": map[string]any{"nick": "Mar", "roles": []string{}, "user": map[string]any{"id": "101", "username": "marlow"}},
	})
	if got := typist(); got.ChannelID != 1002 || got.User.ID != 101 || got.User.Name != "Mar" {
		t.Fatalf("typing in a guild = %+v", got)
	}
	// In a direct message the channel's recipients name the typist; the
	// account's own typing is not announced.
	m.dispatch("TYPING_START", map[string]any{"channel_id": "3001", "user_id": meID, "timestamp": 1798372800})
	m.dispatch("TYPING_START", map[string]any{"channel_id": "3001", "user_id": "101", "timestamp": 1798372800})
	if got := typist(); got.ChannelID != 3001 || got.User.Name != "Marlow" {
		t.Fatalf("typing in a direct message = %+v", got)
	}

	if err := s.Typing(context.Background(), 1002); err != nil {
		t.Fatal(err)
	}
	if got := <-m.reactions; got != "typing "+textID {
		t.Fatalf("request = %q", got)
	}
}

func TestMemberList(t *testing.T) {
	_, s := connectMock(t)
	events := make(chan backend.Event, 16)
	s.Subscribe(func(ev backend.Event) { events <- ev })

	// The first call has nothing yet: it asks, and the list arrives.
	if list := s.Members(1002); len(list.Rows) != 0 {
		t.Fatalf("members before Discord sent any = %+v", list)
	}
	for {
		select {
		case ev := <-events:
			if changed, ok := ev.(backend.MembersChanged); !ok || changed.GuildID != 1000 {
				continue
			}
		case <-time.After(5 * time.Second):
			t.Fatal("no member list")
		}
		break
	}
	list := s.Members(1002)
	if list.Total != 3 || list.Online != 2 {
		t.Fatalf("counts = %d of %d online, want 2 of 3", list.Online, list.Total)
	}
	type row struct {
		section, name, activity string
		count                   int
		status                  backend.Status
		colored                 bool
	}
	var got []row
	for _, r := range list.Rows {
		got = append(got, row{r.Section, r.Member.User.Name, r.Member.Activity, r.Count, r.Member.Status, r.Member.Color != 0})
	}
	want := []row{
		{section: "maintainers", count: 1},
		{name: "Mar", activity: "Playing Go", status: backend.StatusIdle, colored: true},
		{section: "Online", count: 1},
		{name: "mik", status: backend.StatusOnline},
		{section: "Offline", count: 1},
		{name: "clyde", status: backend.StatusOffline},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("rows:\n got  %+v\n want %+v", got, want)
	}

	// A direct message lists the two accounts in it.
	dm := s.Members(3001)
	if dm.Total != 2 || len(dm.Rows) != 3 || dm.Rows[1].Member.User.Name != "June" || dm.Rows[2].Member.User.Name != "Marlow" {
		t.Fatalf("members of a direct message = %+v", dm)
	}
}

func TestSendWithFiles(t *testing.T) {
	_, s := connectMock(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	msg, err := s.Send(ctx, backend.ID(1002), backend.Outgoing{
		Content: "two files",
		Files: []backend.Upload{
			{Name: "notes.txt", Data: []byte("hello")},
			{Name: "pixel.png", Data: []byte("not really a picture")},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if msg.Content != "two files" || len(msg.Attachments) != 2 {
		t.Fatalf("sent = %+v", msg)
	}
	names := []string{msg.Attachments[0].Name, msg.Attachments[1].Name}
	slices.Sort(names)
	if names[0] != "notes.txt" || names[1] != "pixel.png" {
		t.Errorf("attachments = %v", names)
	}
	for _, a := range msg.Attachments {
		if a.Name == "notes.txt" && a.Size != 5 {
			t.Errorf("notes.txt arrived as %d bytes, want 5", a.Size)
		}
	}
}

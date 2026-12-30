package live

import (
	"context"
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	tlsclient "github.com/bogdanfinn/tls-client"
	"github.com/gorilla/websocket"
)

// helloServer is a TLS server that keeps the hello of every client.
type helloServer struct {
	*httptest.Server
	mu     sync.Mutex
	hellos []*tls.ClientHelloInfo
}

func newHelloServer(t *testing.T) *helloServer {
	s := &helloServer{}
	s.Server = httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if websocket.IsWebSocketUpgrade(r) {
			conn, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
			if err == nil {
				conn.Close()
			}
			return
		}
		w.Write([]byte(r.Proto))
	}))
	s.EnableHTTP2 = true
	s.TLS = &tls.Config{GetConfigForClient: func(hello *tls.ClientHelloInfo) (*tls.Config, error) {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.hellos = append(s.hellos, hello)
		return nil, nil
	}}
	s.StartTLS()
	t.Cleanup(s.Close)
	return s
}

func (s *helloServer) last(t *testing.T) *tls.ClientHelloInfo {
	t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.hellos) == 0 {
		t.Fatal("no client said hello")
	}
	return s.hellos[len(s.hellos)-1]
}

// grease reports whether v is one of the reserved values Chrome scatters
// through its hello (RFC 8701), which Go's own TLS never sends.
func grease(v uint16) bool { return v&0x0f0f == 0x0a0a && v>>8 == v&0xff }

// chromeHello fails the test unless hello reads as Chrome's.
func chromeHello(t *testing.T, hello *tls.ClientHelloInfo, protos []string) {
	t.Helper()
	if len(hello.CipherSuites) == 0 || !grease(hello.CipherSuites[0]) {
		t.Errorf("cipher suites %x do not open with a GREASE value", hello.CipherSuites)
	}
	if !slices.ContainsFunc(hello.SupportedVersions, grease) {
		t.Errorf("supported versions %x carry no GREASE value", hello.SupportedVersions)
	}
	// Chrome's order of the TLS 1.3 suites, after the GREASE value.
	want := []uint16{tls.TLS_AES_128_GCM_SHA256, tls.TLS_AES_256_GCM_SHA384, tls.TLS_CHACHA20_POLY1305_SHA256}
	if len(hello.CipherSuites) < 4 || !slices.Equal(hello.CipherSuites[1:4], want) {
		t.Errorf("cipher suites %x, want %x after the first", hello.CipherSuites, want)
	}
	if !slices.Equal(hello.SupportedProtos, protos) {
		t.Errorf("ALPN = %v, want %v", hello.SupportedProtos, protos)
	}
}

func TestAPIHandshakeIsTheBrowsers(t *testing.T) {
	server := newHelloServer(t)

	// The test's own premise: Go's client is told apart by its hello.
	if _, err := server.Client().Get(server.URL); err != nil {
		t.Fatal(err)
	}
	if plain := server.last(t); grease(plain.CipherSuites[0]) {
		t.Fatal("Go's own hello has GREASE: the test tells nothing apart")
	}

	driver := tlsDriver{client: newTLSClient(tlsclient.WithInsecureSkipVerify())}
	req, err := driver.NewRequest(context.Background(), http.MethodGet, server.URL)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := driver.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.GetBody().Close()
	if resp.GetStatus() != http.StatusOK {
		t.Fatalf("status = %d", resp.GetStatus())
	}
	chromeHello(t, server.last(t), []string{"h2", "http/1.1"})
}

func TestGatewayHandshakeIsTheBrowsers(t *testing.T) {
	server := newHelloServer(t)
	dialer := newDialer(tlsclient.WithInsecureSkipVerify())
	conn, _, err := dialer.Dial("wss://"+strings.TrimPrefix(server.URL, "https://"), nil)
	if err != nil {
		t.Fatal(err)
	}
	conn.Close()
	// A websocket is HTTP/1.1, from a browser too.
	chromeHello(t, server.last(t), []string{"http/1.1"})
}

func TestBrands(t *testing.T) {
	// What Chrome 131 sends, checked against a real browser's header.
	got := brands("Chrome", "131")
	want := `"Google Chrome";v="131", "Chromium";v="131", "Not_A Brand";v="24"`
	if got != want {
		t.Errorf("brands = %s, want %s", got, want)
	}
}

func TestLaunchSignatureIsAUUID(t *testing.T) {
	sig := launchSignature()
	if len(sig) != 36 || sig[14] != '4' {
		t.Errorf("launch signature %q is not a version 4 UUID", sig)
	}
}

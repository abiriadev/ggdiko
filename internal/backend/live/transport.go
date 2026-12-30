package live

import (
	"context"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"time"

	fhttp "github.com/bogdanfinn/fhttp"
	tlsclient "github.com/bogdanfinn/tls-client"
	"github.com/diamondburned/arikawa/v3/api"
	"github.com/diamondburned/arikawa/v3/utils/httputil"
	"github.com/diamondburned/arikawa/v3/utils/httputil/httpdriver"
	"github.com/gorilla/websocket"
)

// Go's TLS handshake is not a browser's: the ciphers, extensions and
// their order (what JA3 and JA4 hash) name the program whatever its user
// agent says, and so do its HTTP/2 settings. Discord sits behind
// Cloudflare, which sees both. tls-client replays the handshake and the
// HTTP/2 preface of the browser in profile, for the API and for the
// gateway alike.

// apiBase, when set, is where requests to the API go in place of
// discord.com. Tests set it.
var apiBase *url.URL

// newTLSClient returns an HTTP client that connects as the browser in
// profile does.
func newTLSClient(options ...tlsclient.HttpClientOption) tlsclient.HttpClient {
	options = append([]tlsclient.HttpClientOption{
		tlsclient.WithClientProfile(profile),
		// Chrome shuffles its extensions on every connection.
		tlsclient.WithRandomTLSExtensionOrder(),
	}, options...)
	client, err := tlsclient.NewHttpClient(tlsclient.NewNoopLogger(), options...)
	if err != nil {
		// Only a bad option fails, and these are fixed.
		panic(fmt.Errorf("live: tls client: %w", err))
	}
	return client
}

// newAPIClient returns arikawa's API client for token, sending as the
// browser does: its handshake, its headers, and its cookies kept.
func newAPIClient(token string, p persona, tags *tagBook) *api.Client {
	driver := tlsDriver{client: newTLSClient(tlsclient.WithCookieJar(tlsclient.NewCookieJar())), tags: tags}
	client := api.NewCustomClient(token, httputil.NewClientWithDriver(driver))
	client.UserAgent = browserUserAgent()
	client.OnRequest = append(client.OnRequest, httputil.WithHeaders(p.headers()))
	return client
}

// newDialer returns the gateway's dialer, whose TLS connections are the
// browser's too. A websocket is HTTP/1.1, as it is from a browser.
func newDialer(options ...tlsclient.HttpClientOption) websocket.Dialer {
	client := newTLSClient(append(options, tlsclient.WithForceHttp1())...)
	return websocket.Dialer{
		HandshakeTimeout:  10 * time.Second,
		EnableCompression: true,
		NetDialTLSContext: client.GetTLSDialer(),
	}
}

// tlsDriver lets arikawa send its requests through a tls-client, whose
// request type is its own copy of net/http's.
type tlsDriver struct {
	client tlsclient.HttpClient
	// tags, if not nil, is told of the server tags in the answers.
	tags *tagBook
}

var _ httpdriver.Client = tlsDriver{}

func (d tlsDriver) NewRequest(ctx context.Context, method, target string) (httpdriver.Request, error) {
	req, err := fhttp.NewRequestWithContext(ctx, method, target, nil)
	if err != nil {
		return nil, err
	}
	if apiBase != nil {
		req.URL.Scheme, req.URL.Host = apiBase.Scheme, apiBase.Host
		req.Host = apiBase.Host
	}
	return (*tlsRequest)(req), nil
}

func (d tlsDriver) Do(req httpdriver.Request) (httpdriver.Response, error) {
	resp, err := d.client.Do((*fhttp.Request)(req.(*tlsRequest)))
	if err != nil {
		return nil, err
	}
	if d.tags != nil && resp.StatusCode == http.StatusOK && resp.Body != nil && tagged(req.GetPath()) {
		resp.Body = d.tags.read(resp.Body)
	}
	return (*tlsResponse)(resp), nil
}

type tlsRequest fhttp.Request

func (r *tlsRequest) GetPath() string             { return r.URL.Path }
func (r *tlsRequest) GetContext() context.Context { return (*fhttp.Request)(r).Context() }
func (r *tlsRequest) WithBody(body io.ReadCloser) { r.Body = body }

func (r *tlsRequest) AddHeader(header http.Header) {
	maps.Copy(r.Header, fhttp.Header(header))
}

func (r *tlsRequest) AddQuery(values url.Values) {
	query := r.URL.Query()
	for key, value := range values {
		query[key] = append(query[key], value...)
	}
	r.URL.RawQuery = query.Encode()
}

type tlsResponse fhttp.Response

func (r *tlsResponse) GetStatus() int         { return r.StatusCode }
func (r *tlsResponse) GetHeader() http.Header { return http.Header(r.Header) }
func (r *tlsResponse) GetBody() io.ReadCloser { return r.Body }

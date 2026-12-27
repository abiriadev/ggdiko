package live

import (
	"sync"

	"github.com/diamondburned/arikawa/v3/api"
	"github.com/diamondburned/arikawa/v3/gateway"
	"github.com/diamondburned/arikawa/v3/session"
	"github.com/diamondburned/arikawa/v3/state"
	"github.com/diamondburned/arikawa/v3/state/store/defaultstore"
	"github.com/diamondburned/arikawa/v3/utils/handler"
	"github.com/diamondburned/arikawa/v3/utils/ws"
	"github.com/diamondburned/ningen/v3"
)

// Discord resets the token of a user account whose session does not look
// like one of its own clients: arikawa's defaults (a "DiscordBot" user
// agent, an "Arikawa" browser) did that to both test accounts. So the
// session describes itself as the web client does, as the other clients
// built on arikawa do (Dissent, discordo).
//
// These are a web client's values at the time of writing. The build number
// goes stale as Discord ships; it is the first thing to refresh if sign-ins
// start failing.
const (
	browserName      = "Chrome"
	browserVersion   = "131.0.0.0"
	browserUserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) " +
		browserName + "/" + browserVersion + " Safari/537.36"
	clientBuildNumber = 677695
)

// gatewayURL is where the gateway is. The web client does not ask Discord
// for it, and neither does this one: arikawa's lookup goes out with Go's
// own user agent.
var gatewayURL = "wss://gateway.discord.gg"

var identityOnce sync.Once

// newState builds the ningen state for a token, presenting the session as
// the web client: in what it identifies as, and in the user agent of
// every request, the gateway's handshake included.
func newState(token string) *ningen.State {
	// arikawa's REST client takes its user agent from a package variable,
	// so that much is set once for the process.
	identityOnce.Do(func() { api.UserAgent = browserUserAgent })

	id := gateway.DefaultIdentifier(token)
	id.Properties = gateway.IdentifyProperties{
		gateway.IdentifyOS:      "Windows",
		gateway.IdentifyBrowser: browserName,
		gateway.IdentifyDevice:  "",
		"system_locale":         "en-US",
		"browser_user_agent":    browserUserAgent,
		"browser_version":       browserVersion,
		"os_version":            "10",
		"referrer":              "",
		"referring_domain":      "",
		"release_channel":       "stable",
		"client_build_number":   clientBuildNumber,
		"client_event_source":   nil,
	}
	// What ningen.New asks of the gateway.
	id.Capabilities = gateway.LazyUserNotes | gateway.VersionedReadStates |
		gateway.VersionedUserGuildSetttings | gateway.DedupeUserObjects |
		gateway.PrioritizedReadyPayload | gateway.MultipleGuildExperimentPopulations |
		gateway.NonChannelReadStates

	codec := ws.NewCodec(gateway.OpUnmarshalers)
	codec.Headers.Set("User-Agent", browserUserAgent)
	codec.Headers.Set("Origin", "https://discord.com")
	socket := ws.NewCustomWebsocket(ws.NewConn(codec), gateway.AddGatewayParams(gatewayURL))
	gw := gateway.FromWebsocketGateway(ws.NewGateway(socket, &gateway.DefaultGatewayOpts), gateway.State{Identifier: id})
	sess := session.NewWithGateway(gw, handler.New())
	return ningen.FromState(state.NewFromSession(sess, defaultstore.New()))
}

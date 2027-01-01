package live

import (
	"github.com/diamondburned/arikawa/v3/discord"
	"github.com/diamondburned/arikawa/v3/gateway"
	"github.com/diamondburned/arikawa/v3/session"
	"github.com/diamondburned/arikawa/v3/state"
	"github.com/diamondburned/arikawa/v3/state/store/defaultstore"
	"github.com/diamondburned/arikawa/v3/utils/handler"
	"github.com/diamondburned/arikawa/v3/utils/ws"
	"github.com/diamondburned/ningen/v3"
	"log/slog"
)

// gatewayURL is where the gateway is. The web client does not ask Discord
// for it, and neither does this one: arikawa's lookup goes out with Go's
// own user agent.
var gatewayURL = "wss://gateway.discord.gg"

// newState builds the ningen state for a token, presenting the session as
// the web client in a browser: see browser.go and transport.go.
func newState(token string, tags *tagBook, asked *requestBook, stand *standBook) *ningen.State {
	p := newPersona()

	id := gateway.DefaultIdentifier(token)
	id.Properties = p.identify()
	// As the web client does, name no status: Discord then shows the one
	// in the account's settings. Without this the session shows offline.
	id.Presence = &gateway.UpdatePresenceCommand{Status: "unknown", Activities: []discord.Activity{}}
	// What ningen.New asks of the gateway, less what arikawa cannot read:
	//   - DedupeUserObjects and PrioritizedReadyPayload send the accounts
	//     of a direct message apart from it, by ID, and a group loses its
	//     members and so its name.
	//   - VersionedUserGuildSetttings wraps that list in an object. It is
	//     then dropped, and nothing is muted until that changes. (The same
	//     for VersionedReadStates is fine: ningen looks for the object.)
	id.Capabilities = gateway.LazyUserNotes | gateway.VersionedReadStates |
		gateway.MultipleGuildExperimentPopulations | gateway.NonChannelReadStates |
		// Calls that began before the session are told of without asking.
		gateway.AutoCallConnect

	codec := ws.NewCodec(withChannelOps(gateway.OpUnmarshalers))
	codec.Headers.Set("User-Agent", browserUserAgent())
	codec.Headers.Set("Origin", "https://discord.com")
	conn := &requestConn{Connection: ws.NewConnWithDialer(codec, newDialer()), book: asked, stand: stand}
	socket := ws.NewCustomWebsocket(conn, gateway.AddGatewayParams(gatewayURL))
	gw := gateway.FromWebsocketGateway(ws.NewGateway(socket, &gateway.DefaultGatewayOpts), gateway.State{Identifier: id})
	sess := session.NewWithGateway(gw, handler.New())
	sess.Client = newAPIClient(token, p, tags)
	st := ningen.FromState(state.NewFromSession(sess, defaultstore.New()))
	// A list of members that could not be asked for is asked for again
	// once the connection is back.
	st.MemberState.OnError = func(err error) { slog.Debug("the member list", "err", err) }
	return st
}

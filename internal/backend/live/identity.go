package live

import (
	"sync"

	"github.com/diamondburned/arikawa/v3/api"
	"github.com/diamondburned/arikawa/v3/gateway"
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

var identityOnce sync.Once

// setIdentity makes arikawa present the session as the web client. Its
// settings are package variables there, so this is set once for the
// process.
func setIdentity() {
	identityOnce.Do(func() {
		api.UserAgent = browserUserAgent
		gateway.DefaultIdentity = gateway.IdentifyProperties{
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
	})
}

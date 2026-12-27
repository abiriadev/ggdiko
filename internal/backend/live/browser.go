package live

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
	"uuid"

	"github.com/bogdanfinn/tls-client/profiles"
	"github.com/diamondburned/arikawa/v3/gateway"
)

// Discord resets the token of a user account whose session does not look
// like one of its own clients: arikawa's defaults (a "DiscordBot" user
// agent, an "Arikawa" browser) did that to both test accounts. So the
// session presents itself as the web client in a Chrome browser, on every
// layer Discord can see, as the other clients built on arikawa do (Dissent,
// discordo):
//
//   - the TLS handshake (transport.go), which names the program however
//     the headers read;
//   - the headers a browser and the web client add to every request;
//   - what the session says of itself, when it identifies on the gateway
//     and in X-Super-Properties over HTTP.
//
// All of it has to tell one story, so it all derives from the one profile.

// profile is the browser the session presents itself as. It sets the TLS
// handshake, and the name and version everywhere else follow it.
var profile = profiles.Chrome_154

// clientBuildNumber is the web client's build at the time of writing:
// "BUILD_NUMBER" in the page at https://discord.com/login. It goes stale as
// Discord ships, and is the first thing to refresh if sign-ins start
// failing.
const clientBuildNumber = 700817

const (
	osName       = "Windows"
	osVersion    = "10"
	systemLocale = "en-US"
)

func browserName() string    { return profile.GetClientHelloId().Client }
func browserMajor() string   { return profile.GetClientHelloId().Version }
func browserVersion() string { return browserMajor() + ".0.0.0" }

func browserUserAgent() string {
	return "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) " +
		browserName() + "/" + browserVersion() + " Safari/537.36"
}

// brands is the Sec-Ch-Ua header of a Chromium browser. Chromium derives
// the made-up brand and the order of the three from the major version
// (components/embedder_support/user_agent_utils.cc), so a server can tell
// a made-up header from a real one.
func brands(name, major string) string {
	seed, _ := strconv.Atoi(major)
	chars := []string{" ", "(", ":", "-", ".", "/", ")", ";", "=", "?", "_"}
	list := []string{
		fmt.Sprintf(`"Not%sA%sBrand";v="%s"`, chars[seed%11], chars[(seed+1)%11], []string{"8", "99", "24"}[seed%3]),
		fmt.Sprintf(`"Chromium";v="%s"`, major),
		fmt.Sprintf(`"Google %s";v="%s"`, name, major),
	}
	order := [][3]int{{0, 1, 2}, {0, 2, 1}, {1, 0, 2}, {1, 2, 0}, {2, 0, 1}, {2, 1, 0}}[seed%6]
	out := make([]string, len(list))
	for i, at := range order {
		out[at] = list[i]
	}
	return strings.Join(out, ", ")
}

// persona is what one session says of itself. The ids are made once, as
// the web client makes them once a launch, so that the gateway and the
// HTTP requests of a session agree.
type persona struct {
	launchID    string
	heartbeatID string
	signature   string
}

func newPersona() persona {
	return persona{
		launchID:    uuid.NewV4().String(),
		heartbeatID: uuid.NewV4().String(),
		signature:   launchSignature(),
	}
}

// launchSignature is a random UUID with the bits cleared that the client
// sets when it finds itself modified
// (https://docs.discord.food/reference#launch-signature).
func launchSignature() string {
	mask := [16]byte{
		0b11111111, 0b01111111, 0b11101111, 0b11101111,
		0b11110111, 0b11101111, 0b11110111, 0b11111111,
		0b11011111, 0b01111110, 0b11111111, 0b10111111,
		0b11111110, 0b11111111, 0b11110111, 0b11111111,
	}
	id := uuid.NewV4()
	for i := range mask {
		id[i] &= mask[i]
	}
	return id.String()
}

func (p persona) properties() gateway.IdentifyProperties {
	return gateway.IdentifyProperties{
		gateway.IdentifyOS:         osName,
		gateway.IdentifyBrowser:    browserName(),
		gateway.IdentifyDevice:     "",
		"system_locale":            systemLocale,
		"has_client_mods":          false,
		"browser_user_agent":       browserUserAgent(),
		"browser_version":          browserVersion(),
		"os_version":               osVersion,
		"referrer":                 "",
		"referring_domain":         "",
		"referrer_current":         "",
		"referring_domain_current": "",
		"release_channel":          "stable",
		"client_build_number":      clientBuildNumber,
		"client_event_source":      nil,
		"client_launch_id":         p.launchID,
	}
}

// identify is what the session sends when it identifies on the gateway.
func (p persona) identify() gateway.IdentifyProperties {
	props := p.properties()
	props["is_fast_connect"] = false
	return props
}

// superProperties is the same account of the client, as the web client
// sends it with every HTTP request.
func (p persona) superProperties() string {
	props := p.properties()
	props["client_app_state"] = "focused"
	props["client_heartbeat_session_id"] = p.heartbeatID
	props["launch_signature"] = p.signature
	raw, err := json.Marshal(props)
	if err != nil {
		panic(err) // a map of strings, numbers and nil
	}
	return base64.StdEncoding.EncodeToString(raw)
}

// headers are what the browser and the web client add to every request to
// the API. arikawa adds the user agent and the token.
func (p persona) headers() http.Header {
	h := http.Header{}
	h.Set("Accept", "*/*")
	h.Set("Accept-Language", "en-US,en;q=0.9")
	h.Set("Origin", "https://discord.com")
	h.Set("Priority", "u=1, i")
	h.Set("Referer", "https://discord.com/channels/@me")
	h.Set("Sec-Ch-Ua", brands(browserName(), browserMajor()))
	h.Set("Sec-Ch-Ua-Mobile", "?0")
	h.Set("Sec-Ch-Ua-Platform", `"`+osName+`"`)
	h.Set("Sec-Fetch-Dest", "empty")
	h.Set("Sec-Fetch-Mode", "cors")
	h.Set("Sec-Fetch-Site", "same-origin")
	h.Set("X-Debug-Options", "bugReporterEnabled")
	h.Set("X-Discord-Locale", systemLocale)
	if zone := timezone(); zone != "" {
		h.Set("X-Discord-Timezone", zone)
	}
	h.Set("X-Super-Properties", p.superProperties())
	return maps.Clone(h)
}

// timezone is the name of the local time zone, as a browser reports it
// ("Asia/Seoul"), or "" where the system does not say.
func timezone() string {
	if name := time.Local.String(); name != "Local" {
		return name
	}
	if name := os.Getenv("TZ"); strings.Contains(name, "/") {
		return strings.TrimPrefix(name, ":")
	}
	if target, err := os.Readlink("/etc/localtime"); err == nil {
		if _, name, ok := strings.Cut(target, "zoneinfo/"); ok {
			return name
		}
	}
	return ""
}

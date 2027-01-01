package live

import (
	"context"
	"encoding/binary"
	"net/url"
	"slices"
	"time"

	"github.com/diamondburned/arikawa/v3/api"
	"github.com/diamondburned/arikawa/v3/discord"
	"github.com/diamondburned/arikawa/v3/utils/httputil"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// The parts of the settings, and the fields in them that are read and
// changed here: as Discord's web client sent them on 2027-01-01.
const (
	partText     = 6
	partNotify   = 7
	partPrivacy  = 8
	partClips    = 19
	textSpam     = 27
	pushProfile  = 24
	pushOnline   = 25
	pushStream   = 26
	pushStatus   = 27
	joinFriends  = 1
	joinVoice    = 2
	hiddenGuilds = 13
	noAds        = 18
	shownIn      = 29
	noPartnerAds = 30
	profileFor   = 32
	noAskNotes   = 33
	clipVoice    = 1
)

// privacyOf reads what the account lets others see out of its settings.
func privacyOf(settings []byte) backend.Privacy {
	text, notify := protoPart(settings, partText), protoPart(settings, partNotify)
	privacy, clips := protoPart(settings, partPrivacy), protoPart(settings, partClips)
	one := func(msg []byte, num int, unsaid uint64) uint64 {
		if v, ok := protoNumber(msg, num); ok && v != 0 {
			return v
		}
		return unsaid
	}
	p := backend.Privacy{
		Known: true,
		// Discord counts from nothing to everything, 2 what is from those
		// who are no friends, and up from friends alone to all servers.
		Spam:        backend.SpamFilter(min(one(text, textSpam, 2), 3)),
		PushProfile: protoBool(notify, pushProfile, true), PushOnline: protoBool(notify, pushOnline, true),
		PushStream: protoBool(notify, pushStream, true), PushStatus: protoBool(notify, pushStatus, true),
		JoinFriends: protoBool(privacy, joinFriends, true), JoinVoice: protoBool(privacy, joinVoice, true),
		Ads: !protoBool(privacy, noAds, false), PartnerAds: !protoBool(privacy, noPartnerAds, false),
		AskNotes: !protoBool(privacy, noAskNotes, false),
		Profile:  backend.Audience(4 - min(one(privacy, profileFor, 3), 3)),
		Activity: backend.Audience(min(one(privacy, shownIn, 1), 3)),
		Clips:    protoBool(clips, clipVoice, true),
	}
	for ids := protoPart(privacy, hiddenGuilds); len(ids) >= 8; ids = ids[8:] {
		p.Hidden = append(p.Hidden, backend.ID(binary.LittleEndian.Uint64(ids)))
	}
	return p
}

// privacyChange is what to change in each part for old to become now.
func privacyChange(old, now backend.Privacy) map[int]func([]byte) ([]byte, error) {
	fields := map[int]map[int][]byte{}
	set := func(part, num int, differs bool, wire []byte) {
		if !differs {
			return
		}
		if fields[part] == nil {
			fields[part] = map[int][]byte{}
		}
		fields[part][num] = wire
	}
	flag := func(part, num int, a, b bool) { set(part, num, a != b, boolField(num, b)) }
	set(partText, textSpam, old.Spam != now.Spam, numberField(textSpam, uint64(now.Spam)))
	flag(partNotify, pushProfile, old.PushProfile, now.PushProfile)
	flag(partNotify, pushOnline, old.PushOnline, now.PushOnline)
	flag(partNotify, pushStream, old.PushStream, now.PushStream)
	flag(partNotify, pushStatus, old.PushStatus, now.PushStatus)
	flag(partPrivacy, joinFriends, old.JoinFriends, now.JoinFriends)
	flag(partPrivacy, joinVoice, old.JoinVoice, now.JoinVoice)
	flag(partPrivacy, noAds, !old.Ads, !now.Ads)
	flag(partPrivacy, noPartnerAds, !old.PartnerAds, !now.PartnerAds)
	flag(partPrivacy, noAskNotes, !old.AskNotes, !now.AskNotes)
	set(partPrivacy, profileFor, old.Profile != now.Profile, numberField(profileFor, uint64(4-now.Profile)))
	set(partPrivacy, shownIn, old.Activity != now.Activity, numberField(shownIn, uint64(now.Activity)))
	if !slices.Equal(old.Hidden, now.Hidden) {
		var ids, wire []byte
		for _, id := range now.Hidden {
			ids = binary.LittleEndian.AppendUint64(ids, uint64(id))
		}
		if len(ids) > 0 {
			wire = dataField(hiddenGuilds, ids)
		}
		set(partPrivacy, hiddenGuilds, true, wire)
	}
	flag(partClips, clipVoice, old.Clips, now.Clips)

	out := map[int]func([]byte) ([]byte, error){}
	for part, fields := range fields {
		out[part] = func(msg []byte) ([]byte, error) {
			var err error
			for num, wire := range fields {
				if msg, err = withField(msg, num, wire); err != nil {
					return nil, err
				}
			}
			return msg, nil
		}
	}
	return out
}

// consents are what the account lets Discord use its data for.
type consents struct {
	Usage struct {
		Consented bool `json:"consented"`
	} `json:"usage_statistics"`
	Personal struct {
		Consented bool `json:"consented"`
	} `json:"personalization"`
}

func (s *Session) Privacy(ctx context.Context) (backend.Privacy, error) {
	settings, err := s.protoSettings(ctx, protoPreloaded)
	if err != nil {
		return backend.Privacy{}, err
	}
	p := privacyOf(settings)
	var said consents
	if err := s.state.Client.WithContext(ctx).RequestJSON(&said, "GET", api.EndpointMe+"/consent"); err != nil {
		return backend.Privacy{}, err
	}
	p.Improve, p.Personal = said.Usage.Consented, said.Personal.Consented
	return p, nil
}

func (s *Session) SetPrivacy(ctx context.Context, old, now backend.Privacy) error {
	if err := s.changeProto(ctx, protoPreloaded, privacyChange(old, now)); err != nil {
		return err
	}
	grant, revoke := []string{}, []string{}
	tell := func(name string, a, b bool) {
		switch {
		case b && !a:
			grant = append(grant, name)
		case a && !b:
			revoke = append(revoke, name)
		}
	}
	tell("usage_statistics", old.Improve, now.Improve)
	tell("personalization", old.Personal, now.Personal)
	if len(grant)+len(revoke) == 0 {
		return nil
	}
	return s.state.Client.WithContext(ctx).FastRequest("POST", api.EndpointMe+"/consent",
		httputil.WithJSONBody(map[string][]string{"grant": grant, "revoke": revoke}))
}

func (s *Session) Devices(ctx context.Context) ([]backend.Device, error) {
	var got struct {
		Sessions []struct {
			ID     string    `json:"id_hash"`
			Used   time.Time `json:"approx_last_used_time"`
			Client struct {
				OS       string `json:"os"`
				Platform string `json:"platform"`
				Location string `json:"location"`
			} `json:"client_info"`
		} `json:"user_sessions"`
	}
	if err := s.state.Client.WithContext(ctx).RequestJSON(&got, "GET", api.Endpoint+"auth/sessions"); err != nil {
		return nil, err
	}
	out := make([]backend.Device, len(got.Sessions))
	for i, d := range got.Sessions {
		out[i] = backend.Device{ID: d.ID, OS: d.Client.OS, Client: d.Client.Platform, Place: d.Client.Location, Used: d.Used}
	}
	if len(out) > 1 {
		// After this client comes the one used last.
		slices.SortStableFunc(out[1:], func(a, b backend.Device) int { return b.Used.Compare(a.Used) })
	}
	return out, nil
}

func (s *Session) Grants(ctx context.Context) ([]backend.Grant, error) {
	var got []struct {
		ID     discord.Snowflake `json:"id"`
		Scopes []string          `json:"scopes"`
		App    struct {
			ID      discord.AppID `json:"id"`
			Name    string        `json:"name"`
			Icon    string        `json:"icon"`
			About   string        `json:"description"`
			Terms   string        `json:"terms_of_service_url"`
			Privacy string        `json:"privacy_policy_url"`
			Bot     struct {
				ID discord.UserID `json:"id"`
			} `json:"bot"`
		} `json:"application"`
	}
	if err := s.state.Client.WithContext(ctx).RequestJSON(&got, "GET", api.Endpoint+"oauth2/tokens"); err != nil {
		return nil, err
	}
	out := make([]backend.Grant, len(got))
	for i, g := range got {
		out[i] = backend.Grant{
			ID: backend.ID(g.ID), App: backend.ID(g.App.ID), Bot: backend.ID(g.App.Bot.ID), Name: g.App.Name, About: g.App.About, Terms: g.App.Terms, Policy: g.App.Privacy,
			Scopes: g.Scopes, At: g.ID.Time(),
		}
		if g.App.Icon != "" {
			out[i].Icon = "https://cdn.discordapp.com/app-icons/" + g.App.ID.String() + "/" + url.PathEscape(g.App.Icon) + ".png?size=64"
		}
	}
	// The last one let in comes first.
	slices.SortStableFunc(out, func(a, b backend.Grant) int { return b.At.Compare(a.At) })
	return out, nil
}

func (s *Session) Revoke(ctx context.Context, grant backend.ID) error {
	return s.state.Client.WithContext(ctx).FastRequest("DELETE", api.Endpoint+"oauth2/tokens/"+grant.String())
}

func (s *Session) Connected(ctx context.Context) ([]backend.Connection, error) {
	var got []struct {
		ID       string `json:"id"`
		Type     string `json:"type"`
		Name     string `json:"name"`
		Verified bool   `json:"verified"`
		Shown    int    `json:"visibility"`
	}
	if err := s.state.Client.WithContext(ctx).RequestJSON(&got, "GET", api.EndpointMe+"/connections"); err != nil {
		return nil, err
	}
	out := make([]backend.Connection, len(got))
	for i, c := range got {
		out[i] = backend.Connection{Kind: c.Type, Name: c.Name, ID: c.ID, Verified: c.Verified, Shown: c.Shown != 0}
	}
	return out, nil
}

func connectionPath(c backend.Connection) string {
	return api.EndpointMe + "/connections/" + url.PathEscape(c.Kind) + "/" + url.PathEscape(c.ID)
}

func (s *Session) ShowConnected(ctx context.Context, c backend.Connection, shown bool) error {
	seen := 0
	if shown {
		seen = 1
	}
	return s.state.Client.WithContext(ctx).FastRequest("PATCH", connectionPath(c), httputil.WithJSONBody(map[string]int{"visibility": seen}))
}

func (s *Session) Disconnect(ctx context.Context, c backend.Connection) error {
	return s.state.Client.WithContext(ctx).FastRequest("DELETE", connectionPath(c))
}

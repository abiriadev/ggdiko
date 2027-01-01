package live

import (
	"context"
	"encoding/binary"
	"maps"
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
	partGuilds   = 3
	partText     = 6
	partNotify   = 7
	partPrivacy  = 8
	partClips    = 19
	partSafety   = 21
	textSpam     = 27
	pushProfile  = 24
	pushOnline   = 25
	pushStream   = 26
	pushStatus   = 27
	joinFriends  = 1
	joinVoice    = 2
	closedGuilds = 3
	hiddenGuilds = 13
	aloneGuilds  = 15
	plainGuilds  = 16
	noAds        = 18
	shownIn      = 29
	noPartnerAds = 30
	profileFor   = 32
	noAskNotes   = 33
	clipVoice    = 1
	showIgnored  = 2

	// In partGuilds, a list of servers by id, and what is kept of each.
	guildEntry  = 1
	noAlertPush = 8
	noAlertBar  = 9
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
		AskNotes: !protoBool(privacy, noAskNotes, false), ShowIgnored: one(protoPart(settings, partSafety), showIgnored, 0) != 0,
		Profile:  backend.Audience(4 - min(one(privacy, profileFor, 3), 3)),
		Activity: backend.Audience(min(one(privacy, shownIn, 1), 3)),
		Clips:    protoBool(clips, clipVoice, true),
	}
	for num, list := range guildLists(&p) {
		*list = guildsOf(protoPart(privacy, num))
	}
	entries, _ := protoFields(protoPart(settings, partGuilds))
	for _, f := range entries {
		id, _ := entryGuild(f)
		if v, _ := protoNumber(protoPart(f.data, entryValue), noAlertBar); v != 0 {
			p.NoAlertBar = append(p.NoAlertBar, id)
		}
		if v, _ := protoNumber(protoPart(f.data, entryValue), noAlertPush); v != 0 {
			p.NoAlertPush = append(p.NoAlertPush, id)
		}
	}
	return p
}

// guildLists are the lists of servers in the part on privacy, by their
// fields.
func guildLists(p *backend.Privacy) map[int]*[]backend.ID {
	return map[int]*[]backend.ID{closedGuilds: &p.NoDMs, hiddenGuilds: &p.Hidden, aloneGuilds: &p.NoJoining, plainGuilds: &p.Unfiltered}
}

// guildsOf reads a list of ids.
func guildsOf(data []byte) (out []backend.ID) {
	for ; len(data) >= 8; data = data[8:] {
		out = append(out, backend.ID(binary.LittleEndian.Uint64(data)))
	}
	return out
}

// entryGuild is the server an entry of partGuilds is about, whose key is a
// number of eight bytes.
func entryGuild(f protoField) (backend.ID, bool) {
	if ids := guildsOf(protoPart(f.data, entryKey)); f.num == guildEntry && len(ids) == 1 {
		return ids[0], true
	}
	return 0, false
}

// alertsChange changes of which servers' raids the account is told.
func alertsChange(old, now backend.Privacy) func([]byte) ([]byte, error) {
	differ := map[backend.ID]map[int]bool{}
	for num, lists := range map[int][2][]backend.ID{noAlertBar: {old.NoAlertBar, now.NoAlertBar}, noAlertPush: {old.NoAlertPush, now.NoAlertPush}} {
		for _, id := range slices.Concat(lists[0], lists[1]) {
			if on := slices.Contains(lists[1], id); on != slices.Contains(lists[0], id) {
				if differ[id] == nil {
					differ[id] = map[int]bool{}
				}
				differ[id][num] = on
			}
		}
	}
	if len(differ) == 0 {
		return nil
	}
	return func(part []byte) ([]byte, error) {
		fields, err := protoFields(part)
		if err != nil {
			return nil, err
		}
		var out []byte
		write := func(id backend.ID, was []byte) error {
			for num, on := range differ[id] {
				var wire []byte
				if on {
					wire = numberField(num, 1)
				}
				if was, err = withField(was, num, wire); err != nil {
					return err
				}
			}
			entry := append(binary.LittleEndian.AppendUint64([]byte{entryKey<<3 | 1}, uint64(id)), dataField(entryValue, was)...)
			out = append(out, dataField(guildEntry, entry)...)
			delete(differ, id)
			return nil
		}
		for _, f := range fields {
			id, ok := entryGuild(f)
			if !ok || differ[id] == nil {
				out = append(out, f.wire...)
				continue
			}
			if err := write(id, protoPart(f.data, entryValue)); err != nil {
				return nil, err
			}
		}
		for _, id := range slices.Sorted(maps.Keys(differ)) {
			if err := write(id, nil); err != nil {
				return nil, err
			}
		}
		return out, nil
	}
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
	// This one is a bare yes or no, not in a message of its own.
	var bare []byte
	if now.ShowIgnored {
		bare = numberField(showIgnored, 1)
	}
	set(partSafety, showIgnored, old.ShowIgnored != now.ShowIgnored, bare)
	set(partPrivacy, profileFor, old.Profile != now.Profile, numberField(profileFor, uint64(4-now.Profile)))
	set(partPrivacy, shownIn, old.Activity != now.Activity, numberField(shownIn, uint64(now.Activity)))
	was := guildLists(&old)
	for num, list := range guildLists(&now) {
		var ids, wire []byte
		for _, id := range *list {
			ids = binary.LittleEndian.AppendUint64(ids, uint64(id))
		}
		if len(ids) > 0 {
			wire = dataField(num, ids)
		}
		set(partPrivacy, num, !slices.Equal(*was[num], *list), wire)
	}
	flag(partClips, clipVoice, old.Clips, now.Clips)

	out := map[int]func([]byte) ([]byte, error){}
	if change := alertsChange(old, now); change != nil {
		out[partGuilds] = change
	}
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

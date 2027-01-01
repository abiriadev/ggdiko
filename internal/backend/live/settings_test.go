package live

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/diamondburned/arikawa/v3/gateway"

	"github.com/abiriadev/ggdiko/internal/backend"
)

func textChannel(s backend.Session) backend.Channel {
	for _, c := range s.Channels(1000) {
		if c.ID == 1002 {
			return c
		}
	}
	return backend.Channel{}
}

func TestStartsWithUnreadMarks(t *testing.T) {
	_, s := connectTweaked(t, func(ready map[string]any) {
		ready["read_state"] = []any{map[string]any{"id": textID, "last_message_id": "1", "mention_count": 2}}
	})
	if c := textChannel(s); !c.Unread || c.Mentions != 2 {
		t.Errorf("unread %v, %d mentions; want unread with 2", c.Unread, c.Mentions)
	}
}

func TestStartsWithMutes(t *testing.T) {
	_, s := connectTweaked(t, func(ready map[string]any) {
		ready["user_guild_settings"] = []any{map[string]any{"guild_id": guildID, "muted": true, "channel_overrides": []any{
			map[string]any{"channel_id": textID, "muted": true, "mute_config": nil},
		}}}
	})
	if !textChannel(s).Muted || !s.Guilds()[0].Muted {
		t.Errorf("channel muted %v, server muted %v; want both", textChannel(s).Muted, s.Guilds()[0].Muted)
	}
}

func TestSetMuted(t *testing.T) {
	m, s := connectMock(t)
	var body map[string]any
	m.handle("PATCH /api/v9/users/@me/guilds/{guild}/settings", func(w http.ResponseWriter, r *http.Request) {
		body = nil
		json.NewDecoder(r.Body).Decode(&body)
		body["guild"] = r.PathValue("guild")
		writeJSON(w, map[string]any{})
	})
	ctx := context.Background()
	if err := s.SetMuted(ctx, 1000, 1002, backend.Mute{On: true, For: time.Hour}); err != nil {
		t.Fatal(err)
	}
	over := body["channel_overrides"].(map[string]any)[textID].(map[string]any)
	config := over["mute_config"].(map[string]any)
	if over["muted"] != true || config["selected_time_window"] != 3600.0 || config["end_time"] == nil || body["guild"] != guildID {
		t.Errorf("body = %v", body)
	}
	if err := s.SetMuted(ctx, backend.Home, 3001, backend.Mute{}); err != nil {
		t.Fatal(err)
	}
	if body["guild"] != "@me" {
		t.Errorf("a direct message is muted in %v", body["guild"])
	}

	// Discord's word for it changes the marks.
	heard[backend.GuildsChanged](t, s, func() {
		m.dispatch("USER_GUILD_SETTINGS_UPDATE", map[string]any{"guild_id": guildID, "channel_overrides": []any{map[string]any{"channel_id": textID, "muted": true}}})
	})
	if !textChannel(s).Muted {
		t.Error("the channel is not muted")
	}
	// A channel no longer muted is left out of the list.
	heard[backend.GuildsChanged](t, s, func() {
		m.dispatch("USER_GUILD_SETTINGS_UPDATE", map[string]any{"guild_id": guildID, "channel_overrides": []any{}})
	})
	if textChannel(s).Muted {
		t.Error("the channel is muted still")
	}
}

func TestFolders(t *testing.T) {
	m, s := connectTweaked(t, func(ready map[string]any) {
		ready["user_settings"] = map[string]any{"guild_folders": []any{map[string]any{"id": nil, "guild_ids": []string{guildID}}}}
	})
	if f := s.Guilds()[0].Folder; f.ID != 0 {
		t.Errorf("folder = %+v, want none", f)
	}
	heard[backend.GuildsChanged](t, s, func() {
		m.dispatch("USER_SETTINGS_UPDATE", map[string]any{"guild_folders": []any{
			map[string]any{"id": 77, "name": "Work", "color": 0x112233, "guild_ids": []string{guildID}}}})
	})
	if f := s.Guilds()[0].Folder; f != (backend.Folder{ID: 77, Name: "Work", Color: 0x112233}) {
		t.Errorf("folder = %+v", f)
	}
}

func TestOwnStatus(t *testing.T) {
	m, s := connectTweaked(t, func(ready map[string]any) {
		ready["user_settings"] = map[string]any{"status": "idle", "custom_status": map[string]any{"text": "tea"}}
	})
	if got := s.Self(); got != (backend.Self{Status: backend.StatusIdle, Custom: "tea"}) {
		t.Errorf("starts as %+v", got)
	}
	var body string
	m.handle("PATCH /api/v9/users/@me/settings", func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		body = strings.TrimSpace(string(data))
		writeJSON(w, map[string]any{})
	})
	var kept []byte
	m.handle("GET /api/v9/users/@me/settings-proto/1", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, map[string]any{"settings": ""})
	})
	m.handle("PATCH /api/v9/users/@me/settings-proto/1", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Settings []byte }
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			t.Error(err)
		}
		kept = in.Settings
		writeJSON(w, map[string]any{})
	})
	ctx := context.Background()
	heard[backend.SelfChanged](t, s, func() {
		if err := s.SetStatus(ctx, backend.StatusInvisible, 0); err != nil {
			t.Error(err)
		}
	})
	if got := string(protoPart(protoPart(protoPart(kept, protoStatusPart), protoStatus), 1)); got != "invisible" {
		t.Errorf("asked for %q", got)
	}
	if err := s.SetCustomStatus(ctx, ""); err != nil || body != `{"custom_status":null}` {
		t.Errorf("asked for %s, %v", body, err)
	}
	if got := s.Self(); got != (backend.Self{Status: backend.StatusInvisible}) {
		t.Errorf("ends as %+v", got)
	}
	// Another client of the account's changes it.
	heard[backend.SelfChanged](t, s, func() { m.dispatch("USER_SETTINGS_UPDATE", map[string]any{"status": "dnd"}) })
	if got := s.Self().Status; got != backend.StatusDND {
		t.Errorf("status = %v", got)
	}
}

func TestOptionsChange(t *testing.T) {
	old := backend.DefaultOptions()
	now := old
	now.Developer, now.ServerDMs, now.Stickers = true, false, backend.AnimateNever
	got := optionsChange(old, now)
	want := map[string]any{"developer_mode": true, "default_guilds_restricted": true, "animate_stickers": 2}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("change = %v, want %v", got, want)
	}
	now = old
	now.AskAnyone, now.AskMembers = false, false
	want = map[string]any{"friend_source_flags": map[string]bool{"all": false, "mutual_friends": true, "mutual_guilds": false}}
	if got := optionsChange(old, now); !reflect.DeepEqual(got, want) {
		t.Errorf("change = %v, want %v", got, want)
	}
	for ready, want := range map[string][3]bool{
		`{"user_settings":{"friend_source_flags":null}}`:                   {true, true, true},
		`{"user_settings":{}}`:                                             {true, true, true},
		`{"user_settings":{"friend_source_flags":{"all":true}}}`:           {true, true, true},
		`{"user_settings":{"friend_source_flags":{"mutual_guilds":true}}}`: {false, false, true},
		`{"user_settings":{"friend_source_flags":{"all":false}}}`:          {},
	} {
		o := optionsOf(gateway.UserSettings{}, []byte(ready))
		if got := [3]bool{o.AskAnyone, o.AskFriendsOf, o.AskMembers}; got != want {
			t.Errorf("%s gives %v, want %v", ready, got, want)
		}
	}
	if len(optionsChange(old, old)) != 0 {
		t.Error("no change is told as one")
	}
}

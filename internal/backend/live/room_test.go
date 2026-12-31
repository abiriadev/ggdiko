package live

import (
	"context"
	"testing"
	"time"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/sound"
)

func TestRoom(t *testing.T) {
	m, s := connectTweaked(t, asOwner)
	const channel = backend.ID(1004)
	if r := s.Room(channel); r.Status != "" || !r.Since.IsZero() || !r.May.Has(backend.MayMuteOthers|backend.MaySetVoiceStatus) {
		t.Errorf("at first the channel is %+v", r)
	}
	// What was asked for, then the changes.
	m.dispatch("CHANNEL_INFO", map[string]any{"guild_id": guildID, "channels": []any{
		map[string]any{"id": voiceID, "status": "tea", "voice_start_time": 1798700000},
	}})
	eventually(t, "the status", func() bool { return s.Room(channel).Status == "tea" })
	if got := s.Room(channel).Since; !got.Equal(time.Unix(1798700000, 0)) {
		t.Errorf("the talk began at %v", got)
	}
	m.dispatch("VOICE_CHANNEL_STATUS_UPDATE", map[string]any{"guild_id": guildID, "id": voiceID, "status": nil})
	eventually(t, "no status", func() bool { r := s.Room(channel); return r.Status == "" && !r.Since.IsZero() })
	m.dispatch("VOICE_CHANNEL_START_TIME_UPDATE", map[string]any{"guild_id": guildID, "id": voiceID, "voice_start_time": nil})
	eventually(t, "nobody left", func() bool { return s.Room(channel).Since.IsZero() })
}

func TestRoomRequests(t *testing.T) {
	m, s := connectTweaked(t, asOwner)
	asked := recorded(t, m, map[string]any{}, "PATCH /guilds/1000/members/{who}", "PUT /channels/{channel}/voice-status")
	ctx := context.Background()
	for _, tt := range []struct {
		do   func() error
		want string
	}{
		{func() error { return s.SetRoomStatus(ctx, 1004, "tea") }, `PUT /channels/1004/voice-status {"status":"tea"}`},
		{func() error { return s.SetRoomStatus(ctx, 1004, "") }, `PUT /channels/1004/voice-status {"status":""}`},
		{func() error { return s.SetServerMuted(ctx, 1000, 101, true) }, `PATCH /guilds/1000/members/101 {"mute":true}`},
		{func() error { return s.SetServerDeafened(ctx, 1000, 101, false) }, `PATCH /guilds/1000/members/101 {"deaf":false}`},
		{func() error { return s.MoveTalker(ctx, 1000, 101, 1004) }, `PATCH /guilds/1000/members/101 {"channel_id":"1004"}`},
		{func() error { return s.MoveTalker(ctx, 1000, 101, 0) }, `PATCH /guilds/1000/members/101 {"channel_id":null}`},
	} {
		if err := tt.do(); err != nil {
			t.Error(err)
		}
		if got := asked(); got != tt.want {
			t.Errorf("asked\n%s\nwant\n%s", got, tt.want)
		}
	}
}

// One who was set apart is heard so in the call that goes on, and in the
// next.
func TestTalkerSound(t *testing.T) {
	f := withFakeVoice(t)
	_, s := connectTweaked(t, asOwner)
	s.SetTalkerSound(101, false, backend.TalkerSound{Volume: 0.5})
	if err := s.JoinCall(context.Background(), 1004); err != nil {
		t.Fatal(err)
	}
	s.SetTalkerSound(101, true, backend.TalkerSound{Volume: 1, Muted: true})
	f.get(func() {
		if f.each[101] != (sound.Heard{Volume: 0.5}) || f.each[101|streamSound] != (sound.Heard{Volume: 1, Muted: true}) {
			t.Errorf("heard: %v", f.each)
		}
	})
}

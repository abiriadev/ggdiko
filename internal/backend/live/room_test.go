package live

import (
	"context"
	"testing"
	"time"

	"github.com/ggstaxx/ggvd"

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

// The mark of a server says what goes on in its voice channels, but for
// those that are muted.
func TestVoiced(t *testing.T) {
	m, s := connectTweaked(t, asOwner)
	if got := s.Voiced(1000); got != backend.VoicedNot {
		t.Errorf("with nobody there: %v", got)
	}
	state := func(user string, channel any, sharing bool) {
		m.dispatch("VOICE_STATE_UPDATE", map[string]any{
			"guild_id": guildID, "user_id": user, "channel_id": channel, "session_id": "s" + user, "self_stream": sharing,
		})
	}
	state("101", voiceID, false)
	eventually(t, "one who talks", func() bool { return s.Voiced(1000) == backend.VoicedTalk })
	state("104", voiceID, true)
	eventually(t, "one who shares", func() bool { return s.Voiced(1000) == backend.VoicedScreen })
	if key := s.(*Session).streamOf(104); key != "guild:"+guildID+":"+voiceID+":104" {
		t.Errorf("the screen is %q", key)
	}
	if got, ok := s.SeatOf(104); !ok || !got.Sharing || !got.Connects || got.Guild != 1000 || got.Name == "" {
		t.Errorf("one who shares sits at %+v, %v", got, ok)
	}
	if got, ok := s.SeatOf(105); ok {
		t.Errorf("one who does not talk sits at %+v", got)
	}
	state("104", nil, false)
	state("101", nil, false)
	eventually(t, "nobody left", func() bool { return s.Voiced(1000) == backend.VoicedNot })
}

// The still picture of a screen is small, and in its true colors.
func TestStill(t *testing.T) {
	frame := ggvd.NewFrame(ggvd.FormatBGRX, 1920, 1080)
	for i := 0; i < len(frame.Planes[0].Data); i += 4 {
		copy(frame.Planes[0].Data[i:], []byte{10, 20, 200, 0})
	}
	var clock stillClock
	if clock.due(frame) != nil {
		t.Error("a picture is sent before anything settled")
	}
	clock.next = time.Now()
	got := clock.due(frame)
	if got == nil || got.Bounds().Dx() != 512 || got.Bounds().Dy() != 288 {
		t.Fatalf("the picture is %v", got)
	}
	if r, g, b, a := got.At(200, 100).RGBA(); r>>8 != 200 || g>>8 != 20 || b>>8 != 10 || a>>8 != 255 {
		t.Errorf("its color is %d %d %d %d", r>>8, g>>8, b>>8, a>>8)
	}
	if clock.due(frame) != nil {
		t.Error("another is sent at once")
	}
}

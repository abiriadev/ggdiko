package live

import (
	"bytes"
	"testing"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// A change keeps what this client does not know of as it was.
func TestPrivacyChange(t *testing.T) {
	unknown := append(numberField(3, 300), dataField(40, []byte("kept"))...)
	privacy := append(append(boolField(joinFriends, false), dataField(hiddenGuilds, bytes.Repeat([]byte{1, 0, 0, 0, 0, 0, 0, 0}, 1))...), unknown...)
	whole := append(dataField(partText, numberField(textSpam, 3)), dataField(partPrivacy, privacy)...)

	old := privacyOf(whole)
	want := backend.Privacy{Known: true, Spam: backend.SpamAll, Ads: true, PartnerAds: true, Clips: true, AskNotes: true, Profile: backend.AudienceServers,
		PushProfile: true, PushOnline: true, PushStream: true, PushStatus: true, Activity: backend.AudienceServers, Hidden: []backend.ID{1}, JoinVoice: true}
	if !old.Equal(want) {
		t.Fatalf("read %+v", old)
	}

	now := old
	now.JoinFriends, now.Ads, now.Profile, now.Activity, now.Hidden = true, false, backend.AudienceFriends, backend.AudienceSmall, []backend.ID{1, 1 << 40}
	change := privacyChange(old, now)
	if len(change) != 1 || change[partPrivacy] == nil {
		t.Fatalf("changes parts %v", change)
	}
	part, err := change[partPrivacy](privacy)
	if err != nil {
		t.Fatal(err)
	}
	got := privacyOf(append(dataField(partText, numberField(textSpam, 3)), dataField(partPrivacy, part)...))
	if !got.Equal(now) {
		t.Errorf("became %+v, not %+v", got, now)
	}
	if n, _ := protoNumber(part, 3); n != 300 || string(protoPart(part, 40)) != "kept" {
		t.Error("lost what it did not know")
	}

	// No server at all takes the list out.
	now.Hidden = nil
	if part, _ = privacyChange(got, now)[partPrivacy](part); protoPart(part, hiddenGuilds) != nil {
		t.Error("left a list of servers")
	}
	if privacyChange(now, now) == nil || len(privacyChange(now, now)) != 0 {
		t.Error("changes what is the same")
	}
}

// What is no message is not taken apart, nor written back.
func TestProtoCutShort(t *testing.T) {
	for _, bad := range [][]byte{{0x08}, {0x0a, 5, 1}, {0x09, 1, 2}, {0x00}, {0x0b}} {
		if _, err := withField(bad, 1, nil); err == nil {
			t.Errorf("% x was taken", bad)
		}
	}
}

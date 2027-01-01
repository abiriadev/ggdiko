package live

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/abiriadev/ggdiko/internal/backend"
)

func TestSettingsPatch(t *testing.T) {
	was := backend.GuildSettings{Welcome: true, WelcomeReplies: true, BoostNotes: true, Tips: true, IdleAfter: 5 * time.Minute}
	if got := settingsPatch(was, was); got != nil {
		t.Fatalf("nothing changed, yet %v is sent", got)
	}
	now := was
	now.Tips, now.MentionsOnly, now.SystemChannel, now.IdleAfter = false, true, 7, time.Minute
	now.Widget = true // not the guild's own to patch
	got, _ := json.Marshal(settingsPatch(was, now))
	want := `{"afk_timeout":60,"default_message_notifications":1,"system_channel_flags":4,"system_channel_id":"7"}`
	if string(got) != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	// A channel that is taken away is sent as null.
	got, _ = json.Marshal(settingsPatch(now, was))
	want = `{"afk_timeout":300,"default_message_notifications":0,"system_channel_flags":0,"system_channel_id":null}`
	if string(got) != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestAutoRule(t *testing.T) {
	rules := []backend.AutoRule{
		{Name: "words", Kind: backend.AutoWords, Enabled: true, Words: []string{"a*"}, Allow: []string{"ab"}, Block: true, Alert: 9, Timeout: time.Minute},
		{Name: "flagged", Kind: backend.AutoFlagged, Profanity: true, Slurs: true, Block: true},
		{Name: "mentions", Kind: backend.AutoMentions, Enabled: true, Mentions: 20, Raids: true, Block: true, Message: "no", Timeout: time.Hour, PassRoles: []backend.ID{7}},
		{Name: "names", Kind: backend.AutoNames, Enabled: true, Patterns: []string{"^a"}, Block: true, PassChannels: []backend.ID{8}},
	}
	for _, r := range rules {
		// What is sent reads back as the rule it was made from.
		raw, err := json.Marshal(autoRuleOf(r))
		if err != nil {
			t.Fatal(err)
		}
		var back autoRule
		if err := json.Unmarshal(raw, &back); err != nil {
			t.Fatal(err)
		}
		got, _ := json.Marshal(back.rule())
		want, _ := json.Marshal(r)
		if string(got) != string(want) {
			t.Errorf("%s:\ngot  %s\nwant %s\nsent %s", r.Name, got, want, raw)
		}
	}
	// A rule of flagged words cannot silence: Discord refuses it.
	sent := autoRuleOf(backend.AutoRule{Kind: backend.AutoFlagged, Block: true, Timeout: time.Minute})
	if len(sent.Actions) != 1 {
		t.Errorf("a rule of flagged words is sent with %d actions", len(sent.Actions))
	}
}

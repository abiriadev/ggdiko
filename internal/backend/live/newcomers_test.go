package live

import (
	"encoding/json"
	"testing"

	"github.com/abiriadev/ggdiko/internal/backend"
)

func TestOnboardingBody(t *testing.T) {
	n := backend.Newcomers{Enabled: true, Channels: []backend.ID{5}, Prompts: []backend.Prompt{{
		ID: 1, Title: "Tea?", Joining: true,
		Options: []backend.PromptOption{{ID: 2, Title: "Yes", Roles: []backend.ID{9}}},
	}}}
	got, _ := json.Marshal(onboardingBody(n))
	want := `{"default_channel_ids":["5"],"enabled":true,"mode":0,"prompts":[{"id":"1","in_onboarding":true,"options":[` +
		`{"channel_ids":[],"description":"","emoji_animated":false,"emoji_id":null,"emoji_name":null,"id":"2","role_ids":["9"],"title":"Yes"}],` +
		`"required":false,"single_select":false,"title":"Tea?","type":0}]}`
	if string(got) != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	n.Guided = true
	n.Guide = backend.Guide{Welcome: "Hi", WelcomeBy: backend.User{ID: 3}, Actions: []backend.GuideAction{{ChannelID: 5, Title: "Write", Talk: true}}}
	got, _ = json.Marshal(welcomeBody(n))
	want = `{"enabled":true,"new_member_actions":[{"action_type":1,"channel_id":"5","description":"","emoji":{"animated":false,"id":null,"name":null},"icon":null,"title":"Write"}],` +
		`"resource_channels":[],"welcome_message":{"author_ids":["3"],"message":"Hi"}}`
	if string(got) != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

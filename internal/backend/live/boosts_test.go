package live

import "testing"

func TestBoostBars(t *testing.T) {
	s := &Session{}
	s.noteBoostBars([]byte(`{"guilds":[{"id":"1","properties":{"premium_progress_bar_enabled":true}},{"id":"2","premium_progress_bar_enabled":true},{"id":"3","properties":{}}]}`))
	if !s.boostBars[1] || !s.boostBars[2] || s.boostBars[3] {
		t.Errorf("bars %v", s.boostBars)
	}
}

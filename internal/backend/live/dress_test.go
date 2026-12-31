package live

import (
	"encoding/json"
	"testing"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// What the account wears is sent as the web client sends it: about the
// account everywhere, about the member in a server.
func TestProfilePatchesOfWhatIsWorn(t *testing.T) {
	id, none := backend.ID(71), backend.ID(0)
	style := backend.NameStyle{Font: 3, Effect: 2, Colors: []uint32{0x112233, 0x445566}}
	for _, c := range []struct {
		name  string
		guild backend.ID
		edit  backend.ProfileEdit
		want  string
	}{
		{"on", 0, backend.ProfileEdit{Decoration: &id, Nameplate: &id}, `{"avatar_decoration_sku_id":"71","nameplate_sku_id":"71"}`},
		{"off", 0, backend.ProfileEdit{Decoration: &none, Nameplate: &none}, `{"avatar_decoration_sku_id":null,"nameplate_sku_id":null}`},
		{"in a server", 5, backend.ProfileEdit{Nameplate: &id}, `{"collectibles":{"nameplate":{"sku_id":"71"}}}`},
		{"off in a server", 5, backend.ProfileEdit{Nameplate: &none}, `{"collectibles":{"nameplate":null}}`},
		{"a style", 0, backend.ProfileEdit{Style: &style}, `{"display_name_colors":[1122867,4478310],"display_name_effect_id":2,"display_name_font_id":3}`},
		{"no style", 0, backend.ProfileEdit{Style: &backend.NameStyle{}}, `{"display_name_colors":null,"display_name_effect_id":null,"display_name_font_id":null}`},
	} {
		who, profile := profilePatches(c.guild, c.edit)
		got, err := json.Marshal(who)
		if err != nil || string(got) != c.want || profile != nil {
			t.Errorf("%s: sent %s and %v, want %s", c.name, got, profile, c.want)
		}
	}
	// A style of the client's own font in no color of its own has a list of
	// no colors, not none.
	who, _ := profilePatches(0, backend.ProfileEdit{Style: &backend.NameStyle{Font: 3, Effect: 1}})
	if got, _ := json.Marshal(who["display_name_colors"]); string(got) != "[]" {
		t.Errorf("a style without colors sends %s", got)
	}
}

package live

import (
	"strings"
	"testing"

	"github.com/diamondburned/arikawa/v3/discord"

	"github.com/abiriadev/ggdiko/internal/backend"
)

func TestCheckpoint(t *testing.T) {
	d := discord.CheckpointData{Version: discord.CheckpointVersion2026, Palette: 2, Character: &discord.CheckpointCharacter{Base: 2, Outfit: 4, Wearable: 1}, Stats: &discord.CheckpointStats{
		VoiceMinutes: 90.5, TopGuild: &discord.CheckpointGuild{ID: 5, Name: "Tea", Icon: "abc"}, TopEmoji: &discord.CheckpointEmoji{ID: 960837203364302878, Name: "pot"},
		TopGame: &discord.CheckpointGame{ID: 6, Name: "Kites", Icon: "def"},
	}}
	c := checkpoint(d)
	if c.Kind != backend.ComponentCheckpoint || c.Checkpoint.Palette != 2 {
		t.Fatalf("it is %+v", c)
	}
	// What is held behind the figure comes first. Nothing stands for what
	// is not worn.
	if f := c.Checkpoint.Figure; len(f) != 3 || !strings.Contains(f[0], checkpointLayers[figurePart{"wearable", 1}]) || !strings.Contains(f[1], checkpointLayers[figurePart{"base", 2}]) {
		t.Errorf("the figure is %v", f)
	}
	st := c.Checkpoint.Stats
	if st.VoiceMinutes != 91 || st.Server != "Tea" || !strings.Contains(st.ServerIcon, "icons/5/abc") || st.Emoji.ID != 960837203364302878 || !strings.Contains(st.GameIcon, "app-icons/6/def") {
		t.Errorf("the numbers are %+v", st)
	}
	d.Stats.TopEmoji = &discord.CheckpointEmoji{ID: 77, Name: "\U0001F480"}
	if e := checkpoint(d).Checkpoint.Stats.Emoji; e != (backend.Emoji{Name: "\U0001F480"}) {
		t.Errorf("an emoji of Unicode is %+v", e)
	}
	old := checkpoint(discord.CheckpointData{Version: discord.CheckpointVersion2025, CardID: 3, Stats: &discord.CheckpointStats{PowerLevel: 74120.5, PowerLevelPct: 98.3}})
	if old.Kind != backend.ComponentCheckpoint || old.Checkpoint.Palette != 3 || old.Checkpoint.Old.Level != 74120 || old.Checkpoint.Old.Tenths != 9 || !strings.Contains(old.Checkpoint.Old.Picture, "assets/content/d6ed") {
		t.Errorf("that of 2025 is %+v", old.Checkpoint)
	}
	// One that could not be read, and one of a year to come.
	for _, d := range []discord.CheckpointData{{}, {Version: 2, Stats: d.Stats}} {
		if got := checkpoint(d); got.Kind != backend.ComponentUnknown {
			t.Errorf("%+v is %+v", d, got)
		}
	}
}

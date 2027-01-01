package live

import (
	_ "embed"
	"fmt"
	"slices"
	"strings"

	"github.com/diamondburned/arikawa/v3/discord"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// checkpointParts has a line for each thing the figure of a Checkpoint may
// wear, and for the pictures of the cards of 2025: what it is, its number, and
// the name of its picture at Discord.
//
//go:embed checkpoint.txt
var checkpointParts string

// figurePart is how the name of a picture is told from that of the next.
type figurePart struct {
	part string
	id   int
}

var checkpointLayers = func() map[figurePart]string {
	out := map[figurePart]string{}
	for line := range strings.Lines(checkpointParts) {
		var w figurePart
		var name string
		if _, err := fmt.Sscan(line, &w.part, &w.id, &name); err == nil {
			out[w] = name
		}
	}
	return out
}()

// wornBehind are the things to hold that go behind the figure.
var wornBehind = []int{1, 6, 9, 11, 13}

// figure is the pictures a figure is made of, the lowest first.
func figure(c discord.CheckpointCharacter) []string {
	parts := []figurePart{{"base", c.Base}, {"outfit", c.Outfit}, {"shoes", c.Shoes}, {"wearable", c.Wearable}, {"face", c.Face}, {"hat", c.Hat}, {"aura", c.Aura}}
	if slices.Contains(wornBehind, c.Wearable) {
		parts[0], parts[1], parts[2], parts[3] = parts[3], parts[0], parts[1], parts[2]
	}
	var out []string
	for _, p := range parts {
		if name := checkpointLayers[p]; name != "" {
			out = append(out, cdn+"assets/content/"+name+".png?height=512&width=512&format=webp")
		}
	}
	return out
}

// checkpoint is the card of someone's Checkpoint. That of a year to come is
// told of as what cannot be shown.
func checkpoint(d discord.CheckpointData) backend.Component {
	if d.Version > discord.CheckpointVersion2026 || d.Character == nil && d.Stats == nil {
		return backend.Component{}
	}
	out := backend.Checkpoint{Palette: d.Palette}
	if d.Version == discord.CheckpointVersion2025 {
		picture := checkpointLayers[figurePart{"card", d.CardID}]
		if picture == "" || d.Stats == nil {
			return backend.Component{}
		}
		out.Palette = d.CardID
		out.Old = &backend.CheckpointOld{
			Picture: cdn + "assets/content/" + picture + ".png",
			Texture: cdn + "assets/content/" + checkpointLayers[figurePart{"texture", 0}] + ".png",
			Level:   int(d.Stats.PowerLevel),
			Tenths:  min(max(int(d.Stats.PowerLevelPct/10+.5), 1), 9),
		}
	}
	if d.Character != nil {
		out.Figure = figure(*d.Character)
	}
	if st := d.Stats; st != nil {
		stats := &backend.CheckpointStats{
			VoiceMinutes: int(st.VoiceMinutes + .5), Messages: int(st.MessagesSent), Emojis: int(st.EmojisSent),
			DaysPlayed: int(st.DaysPlayed), ServerDays: int(st.TopGuildDays),
		}
		if g := st.TopGuild; g != nil {
			stats.ServerID, stats.Server = backend.ID(g.ID), g.Name
			stats.ServerIcon = sized(discord.Guild{ID: g.ID, Icon: g.Icon}.IconURLWithType(discord.PNGImage), 32)
		}
		if e := st.TopEmoji; e != nil {
			stats.Emoji = backend.Emoji{Name: e.Name}
			// One of Unicode has a small number there, as no custom one has.
			if e.ID.IsValid() && e.ID>>22 != 0 {
				stats.Emoji.ID = backend.ID(e.ID)
			}
		}
		if g := st.TopGame; g != nil {
			stats.Game = g.Name
			if g.Icon != "" {
				stats.GameIcon = cdn + "app-icons/" + g.ID.String() + "/" + g.Icon + ".png?size=32"
			}
		}
		out.Stats = stats
	}
	return backend.Component{Kind: backend.ComponentCheckpoint, Checkpoint: &out}
}

package app

import (
	"math/rand/v2"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

const (
	// skeletonGroups are more groups of messages than a window has room for.
	skeletonGroups = 40
	// olderHeight is how much of them stands before the first message that
	// is loaded, while there are older ones, and olderAhead how near to it
	// one gets before those are asked for.
	olderHeight = 1340
	olderAhead  = 500
	// olderID is its place among the messages.
	olderID = "older"
	// endID is the place of the air after the last.
	endID = "end"
)

// olderSkeleton stands in for the messages before those loaded.
func olderSkeleton(m *Model, channel backend.ID) ggui.Widget {
	return widget.Box(messageSkeleton(m, channel, "Older messages")).Height(olderHeight)
}

// messageSkeleton stands in for the messages of a channel while the first
// of them are on their way: as Discord has it, groups of one to four with
// a face, a name and a line each, and now and then a picture, all of them
// in the faintest of the text's color. Of a channel it is always the same.
func messageSkeleton(m *Model, channel backend.ID, name string) ggui.Widget {
	dice := rand.New(rand.NewPCG(uint64(channel), 1))
	between := func(from, to float64) float64 { return from + dice.Float64()*(to-from) }
	blob := func(w, h, radius, shade float64) ggui.Widget {
		return widget.Opacity(widget.EmptyBox().Size(w, h).Radius(radius).Fill(theme.Fg), shade)
	}
	line := func(w, shade float64) ggui.Widget {
		return widget.Padding(blob(w, 16, 8, shade), 3, 0)
	}
	groups := make([]ggui.Widget, skeletonGroups)
	for i := range groups {
		name, shade := between(80, 120), between(.1, .2)
		rows := []ggui.Widget{line(name, shade)}
		for range 1 + dice.IntN(4) {
			rows = append(rows, line(between(120, 320), .06))
			if dice.IntN(10) == 0 {
				rows = append(rows, widget.Padding(blob(between(140, 400), between(100, 320), 6, .03), 4, 0, 2, 0))
			}
		}
		groups[i] = widget.Padding(widget.Row(
			widget.Padding(blob(40, 40, 20, .08), 4, 0, 0, 0),
			widget.Expanded(widget.Column(rows...)),
		).Gap(16).Align(widget.AlignStart), float64(m.shape.GroupGap), 16, 0, 16)
	}
	return widget.Semantics(widget.Box(widget.Column(groups...).Stretch()).Clip(), ggui.RoleProgress, name)
}

// firstLoading is the channel shown while none of its messages are there
// yet, or 0.
func firstLoading(m *Model) ggui.Source[backend.ID] {
	return ggui.Derived(func(r ggui.Read) backend.ID {
		if h := r.Get(m.History); !h.Loading || h.Err != "" || len(r.Get(m.Messages)) > 0 {
			return 0
		}
		return r.Get(m.Channel)
	})
}

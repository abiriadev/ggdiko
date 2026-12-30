package backend

import "slices"

// ChannelPlace is where a channel goes: its category, and its position
// among the channels of its kind there.
type ChannelPlace struct {
	ID, Parent ID
	Position   int
}

// PlaceChannel works out the places that change when a channel of a
// server moves into a category (or with a zero parent out of any), after
// another channel there, or first with a zero after. The channels are a
// server's, in the order they are listed. Channels to talk in stay under
// those to write in, as Discord keeps them: one put after a channel of
// the other kind goes to the nearest end of its own.
func PlaceChannel(channels []Channel, moved, parent, after ID) []ChannelPlace {
	at := slices.IndexFunc(channels, func(c Channel) bool { return c.ID == moved })
	if at < 0 || channels[at].Kind == KindCategory || channels[at].Kind == KindThread {
		return nil
	}
	c := channels[at]
	var group []Channel
	spot, found := 0, after == 0
	for _, o := range channels {
		if o.Kind == KindCategory || o.Kind == KindThread || o.ParentID != parent || o.ID == moved {
			continue
		}
		same := o.Kind.Speaks() == c.Kind.Speaks()
		if same {
			group = append(group, o)
		}
		if o.ID == after {
			found = true
			// After one of the other kind: the end of the written ones,
			// or the start of the spoken ones.
			spot = len(group)
			if !same && c.Kind.Speaks() {
				spot = 0
			}
		}
	}
	if !found {
		return nil
	}
	group = slices.Insert(group, spot, c)
	var out []ChannelPlace
	for i, o := range group {
		if o.Position != i || o.ID == moved && o.ParentID != parent {
			out = append(out, ChannelPlace{ID: o.ID, Parent: parent, Position: i})
		}
	}
	return out
}

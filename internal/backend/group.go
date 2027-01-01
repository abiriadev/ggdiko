package backend

import (
	"cmp"
	"slices"
	"strings"
)

// GroupLimit is how many a group direct message may have.
const GroupLimit = 10

// GroupEdit is a change to a group direct message. What is nil stays. A
// name or a picture of nothing takes away the one there is.
type GroupEdit struct {
	Name *string
	Icon *[]byte
}

// GroupMembers is the member list of a direct message: who is in it, by
// name.
func GroupMembers(in []Member) MemberList {
	in = slices.Clone(in)
	slices.SortStableFunc(in, func(a, b Member) int {
		return cmp.Compare(strings.ToLower(a.User.Name), strings.ToLower(b.User.Name))
	})
	out := MemberList{Total: len(in), Rows: []MemberRow{{Section: "Members", Count: len(in)}}}
	for _, m := range in {
		if m.Status != StatusOffline {
			out.Online++
		}
		out.Rows = append(out.Rows, MemberRow{Member: m})
	}
	return out
}

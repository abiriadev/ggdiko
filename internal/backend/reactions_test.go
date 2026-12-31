package backend

import (
	"slices"
	"testing"
)

func TestTally(t *testing.T) {
	x := Emoji{Name: "x"}
	was := []Reaction{{Emoji: x, Count: 1}}
	got := Tally(was, Reacted{Emoji: x, Super: true, Mine: true, Added: true, Colors: [3]string{"#ffffff"}})
	if want := (Reaction{Emoji: x, Count: 1, Supers: 1, MySuper: true, Colors: [3]string{"#ffffff"}}); got[0] != want {
		t.Fatalf("with a super reaction %+v, want %+v", got[0], want)
	}
	if was[0].Supers != 0 {
		t.Fatal("the reactions given were changed")
	}
	got = Tally(got, Reacted{Emoji: x})
	if len(got) != 1 || got[0].Count != 0 || got[0].Supers != 1 {
		t.Fatalf("a super reaction went with the last other: %+v", got)
	}
	if got = Tally(got, Reacted{Emoji: x, Super: true, Mine: true}); len(got) != 0 {
		t.Fatalf("nothing is left of it but %+v", got)
	}
	if got := Tally(was, Reacted{Emoji: Emoji{Name: "y"}}); !slices.Equal(got, was) {
		t.Fatalf("taking back what is not there left %+v", got)
	}
}

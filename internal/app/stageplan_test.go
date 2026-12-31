package app

import (
	"math"
	"slices"
	"testing"
	"time"

	"github.com/ironpark/ggui"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// Of what Discord's web client was measured to do.
func TestGridRects(t *testing.T) {
	for _, tt := range []struct {
		page    ggui.Size
		n       int
		width   float64
		columns int
	}{
		{ggui.Sz(524, 667), 2, 472, 1},
		{ggui.Sz(524, 667), 3, 309, 1},
		{ggui.Sz(524, 667), 4, 250, 2},
		{ggui.Sz(524, 667), 5, 250, 2},
		{ggui.Sz(524, 667), 6, 250, 2},
		{ggui.Sz(524, 667), 7, 228, 2},
		{ggui.Sz(524, 667), 9, 180, 2},
		{ggui.Sz(524, 667), 10, 180, 2},
		{ggui.Sz(524, 667), 12, 164, 3},
		{ggui.Sz(524, 667), 13, 164, 3},
		{ggui.Sz(524, 667), 16, 147, 3},
		{ggui.Sz(524, 667), 18, 147, 3},
		{ggui.Sz(724, 687), 2, 489, 1},
		{ggui.Sz(724, 687), 3, 350, 2},
		{ggui.Sz(724, 687), 4, 350, 2},
		{ggui.Sz(724, 687), 5, 321, 2},
		{ggui.Sz(724, 687), 6, 321, 2},
		{ggui.Sz(724, 687), 7, 237, 2},
		{ggui.Sz(724, 687), 9, 230, 3},
		{ggui.Sz(724, 687), 10, 230, 3},
		{ggui.Sz(724, 687), 12, 230, 3},
		{ggui.Sz(724, 687), 13, 187, 3},
		{ggui.Sz(724, 687), 16, 171, 4},
		{ggui.Sz(724, 687), 18, 171, 4},
		{ggui.Sz(724, 687), 20, 171, 4},
		{ggui.Sz(724, 687), 21, 153, 4},
		{ggui.Sz(904, 687), 2, 489, 1},
		{ggui.Sz(904, 687), 3, 440, 2},
		{ggui.Sz(904, 687), 4, 440, 2},
		{ggui.Sz(904, 687), 5, 321, 2},
		{ggui.Sz(904, 687), 6, 321, 2},
		{ggui.Sz(904, 687), 7, 290, 3},
		{ggui.Sz(904, 687), 9, 290, 3},
		{ggui.Sz(904, 687), 10, 237, 3},
		{ggui.Sz(904, 687), 12, 237, 3},
		{ggui.Sz(904, 687), 13, 216, 4},
		{ggui.Sz(904, 687), 16, 216, 4},
		{ggui.Sz(904, 687), 18, 187, 4},
		{ggui.Sz(904, 687), 20, 187, 4},
		{ggui.Sz(904, 687), 21, 171, 5},
		{ggui.Sz(1224, 867), 2, 649, 1},
		{ggui.Sz(1224, 867), 3, 600, 2},
		{ggui.Sz(1224, 867), 4, 600, 2},
		{ggui.Sz(1224, 867), 5, 428, 2},
		{ggui.Sz(1224, 867), 6, 428, 2},
		{ggui.Sz(1224, 867), 7, 397, 3},
		{ggui.Sz(1224, 867), 9, 397, 3},
		{ggui.Sz(1224, 867), 10, 317, 3},
		{ggui.Sz(1224, 867), 12, 317, 3},
		{ggui.Sz(1224, 867), 13, 296, 4},
		{ggui.Sz(1224, 867), 16, 296, 4},
		{ggui.Sz(1224, 867), 18, 251, 4},
		{ggui.Sz(1224, 867), 20, 251, 4},
		{ggui.Sz(1224, 867), 21, 235, 5},
		{ggui.Sz(1544, 1047), 2, 809, 1},
		{ggui.Sz(1544, 1047), 3, 760, 2},
		{ggui.Sz(1544, 1047), 4, 760, 2},
		{ggui.Sz(1544, 1047), 5, 535, 2},
	} {
		rects := gridRects(tt.page, tt.n)
		columns := 0
		for _, r := range rects {
			if r.Origin.Y == rects[0].Origin.Y {
				columns++
			}
		}
		if rects[0].Size.W != tt.width || columns != tt.columns {
			t.Errorf("%d on %v: %v wide, %d in a row; want %v and %d", tt.n, tt.page, rects[0].Size.W, columns, tt.width, tt.columns)
		}
	}
}

// However many there are and however small the page, no tile is past its
// sides, and none lies on another.
func TestStageStaysInside(t *testing.T) {
	for _, page := range []ggui.Size{{W: 400, H: 500}, {W: 616, H: 420}, {W: 904, H: 687}, {W: 1544, H: 1047}} {
		for n := 1; n <= 60; n++ {
			rects := gridRects(page, n)
			if n > stageCrowd {
				rects, _ = crowdRects(page.W, n)
			}
			for name, rs := range map[string][]ggui.Rect{"grid": rects, "row": rowRects(page, n)} {
				for i, r := range rs {
					if r.Origin.X < 0 || r.Origin.X+r.Size.W > page.W+0.01 {
						t.Errorf("%s of %d on %v: tile %d is at %v", name, n, page, i, r)
					}
					if i > 0 && rs[i-1].Origin.Y == r.Origin.Y && r.Origin.X-rs[i-1].Origin.X-r.Size.W < stageGap-0.01 {
						t.Errorf("%s of %d on %v: tiles %d and %d lie on each other", name, n, page, i-1, i)
					}
				}
			}
			for _, row := range []bool{true, false} {
				if r := focusRect(page, 16.0/9, row); r.Size.W > page.W || math.Abs(r.Size.W/r.Size.H-16.0/9) > 0.01 {
					t.Errorf("focused on %v: %v", page, r)
				}
			}
		}
	}
}

func TestSeated(t *testing.T) {
	of := func(ids ...backend.ID) (out []tileOf) {
		for _, id := range ids {
			out = append(out, tileOf{user: id})
		}
		return out
	}
	// 4 speaks and takes the place of 2, who is the last now; the others
	// stay where they are.
	if got := seated(of(1, 2, 3), of(4, 3, 1, 2), 3); !slices.Equal(got, of(1, 4, 3)) {
		t.Errorf("seated %v", got)
	}
	if got := seated(of(1, 2), of(4, 3, 1, 2), 3); !slices.Equal(got, of(4, 3, 1)) {
		t.Errorf("in a wider row %v", got)
	}
}

func TestPlanStage(t *testing.T) {
	at := time.Unix(1000, 0)
	who := func(id backend.ID, name string, sharing, speaking bool) backend.Talker {
		return backend.Talker{User: backend.User{ID: id, Name: name}, Sharing: sharing, Speaking: speaking}
	}
	now := stageNow{
		talkers: []backend.Talker{who(1, "ash", false, false), who(2, "Birch", false, false), who(3, "Cedar", true, false), who(4, "Elm", false, true), who(5, "Fir", false, false)},
		me:      1, watched: func(id backend.ID) bool { return id == 3 }, everyone: true, rowShown: true, alone: true, at: at,
		spoke: map[backend.ID]time.Time{5: at.Add(-5 * time.Second), 2: at.Add(-time.Minute)},
		ratio: func(backend.ID) float64 { return 2 },
	}
	users := func(tiles []stageTile) (out []backend.ID) {
		for _, x := range tiles {
			id := x.user
			if x.screen {
				id += 100
			}
			out = append(out, id)
		}
		return out
	}
	// All share the page: screens first, then who shares, then by name.
	p := planStage(now)
	if p.focused || !slices.Equal(users(p.tiles), []backend.ID{103, 3, 1, 2, 4, 5}) {
		t.Errorf("the grid is %v", users(p.tiles))
	}
	// One is large, over a row of all.
	now.focus = tileOf{user: 3, screen: true}
	p = planStage(now)
	if !p.focused || p.ratio != 2 || !slices.Equal(users(p.tiles), []backend.ID{103}) || !slices.Equal(users(p.row), []backend.ID{103, 4, 5, 2, 1, 3}) {
		t.Errorf("focused: %v over %v, ratio %v", users(p.tiles), users(p.row), p.ratio)
	}
	// One who has left is not.
	now.focus = tileOf{user: 9}
	if p = planStage(now); p.focused {
		t.Error("one who is not there is focused")
	}
	// Those who show nothing can be left out.
	now.everyone = false
	if p = planStage(now); !slices.Equal(users(p.tiles), []backend.ID{103}) {
		t.Errorf("without those who show nothing: %v", users(p.tiles))
	}
	now.talkers = now.talkers[:1]
	if p = planStage(now); len(p.tiles) != 2 || !p.tiles[1].invite {
		t.Errorf("alone: %+v", p.tiles)
	}
}

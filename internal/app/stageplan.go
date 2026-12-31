package app

import (
	order "cmp"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/ironpark/ggui"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// Where the tiles of a call lie, by the rules Discord's web client goes by
// as they were measured in it.
const (
	stageGap = 8.0
	// stageBar is what is left over and under the tiles for the controls.
	stageBar = 64.0
	// stageLeast is the least width of a tile among others.
	stageLeast = 128.0
	// stageCrowd is how many tiles share the page: more are listed four in
	// a row, which scrolls down.
	stageCrowd = 25
	crowdRow   = 4
	crowdGap   = 12.0

	// The row of those in the call under a tile that is large.
	stripHeight = 112.0
	stripWidest = 195.0
	stripLeast  = 124.0
	stripMost   = 12
	// stripFoot is what is left under the row, and focusTop over the tile.
	stripFoot = 80.0
	focusTop  = 80.0
	// stripRoom is the least height of a page with room for the row.
	stripRoom = 384.0
)

// tileOf names a tile: an account, or the screen it shares. The row under
// a large tile has tiles of its own.
type tileOf struct {
	user          backend.ID
	screen, strip bool
}

// inviteSeat is the tile that offers company, which is nobody's.
var inviteSeat = tileOf{user: ^backend.ID(0)}

// stageTile is one tile of a call.
type stageTile struct {
	tileOf
	talker backend.Talker
	// own is whether it is the account's own, and watched whether the
	// screen shows; asked is one on its way.
	own, watched, asked bool
	// large is whether it is the one that is focused, or in the row the
	// one that is large over it.
	large bool
	// invite is the tile beside one who is alone.
	invite bool
}

// stagePlan is what a call shows.
type stagePlan struct {
	// tiles are those of the page in their order: all of them, or the
	// large one alone.
	tiles []stageTile
	// row are those of the row, the ones to be seen first at the front.
	row []stageTile
	// focused is whether one tile is large, and ratio its shape.
	focused bool
	ratio   float64
	// rowShown is whether the row is not hidden.
	rowShown bool
}

func (p stagePlan) equal(o stagePlan) bool {
	return p.focused == o.focused && p.ratio == o.ratio && p.rowShown == o.rowShown &&
		slices.Equal(p.tiles, o.tiles) && slices.Equal(p.row, o.row)
}

// all are the tiles that are made.
func (p stagePlan) all() []stageTile {
	return append(slices.Clone(p.tiles), p.row...)
}

func (p stagePlan) crowded() bool { return !p.focused && len(p.tiles) > stageCrowd }

// gridTile is how wide each of n tiles of 16 to 9 is, and how many there
// are to a row, for them to be the largest that fit in the room.
func gridTile(room ggui.Size, n int) (width float64, columns int) {
	width, columns = 0, 1
	for c := 1; c <= n; c++ {
		rows := float64((n + c - 1) / c)
		w := math.Floor(min((room.W-stageGap*float64(c-1))/float64(c), (room.H-stageGap*(rows-1))/rows*16/9))
		if w > width {
			width, columns = w, c
		}
	}
	return max(width, stageLeast), columns
}

// gridRects are the places of n tiles on a page of a size.
func gridRects(page ggui.Size, n int) []ggui.Rect {
	room := ggui.Sz(page.W-2*stageGap, page.H-2*stageBar)
	w, columns := gridTile(room, n)
	// Where even the least tile is too wide, fewer go to a row.
	columns = max(1, min(columns, int((room.W+stageGap)/(w+stageGap))))
	h := w * 9 / 16
	rows := (n + columns - 1) / columns
	top := (page.H - float64(rows)*h - float64(rows-1)*stageGap) / 2
	out := make([]ggui.Rect, 0, n)
	for i := range n {
		row, in := i/columns, columns
		if row == rows-1 {
			in = n - row*columns
		}
		left := (page.W - float64(in)*w - float64(in-1)*stageGap) / 2
		out = append(out, ggui.Rct(ggui.Pt(left+float64(i%columns)*(w+stageGap), top+float64(row)*(h+stageGap)), ggui.Sz(w, h)))
	}
	return out
}

// crowdRects are the places of so many tiles that they are scrolled, and
// how tall they are together.
func crowdRects(width float64, n int) ([]ggui.Rect, float64) {
	w := (width - crowdGap*(crowdRow-1)) / (crowdRow + 1)
	h := w * 9 / 16
	rows := (n + crowdRow - 1) / crowdRow
	out := make([]ggui.Rect, 0, n)
	for i := range n {
		row, in := i/crowdRow, crowdRow
		if row == rows-1 {
			in = n - row*crowdRow
		}
		left := (width - float64(in)*w - float64(in-1)*crowdGap) / 2
		out = append(out, ggui.Rct(ggui.Pt(left+float64(i%crowdRow)*(w+crowdGap), stageBar+float64(row)*(h+stageGap)), ggui.Sz(w, h)))
	}
	return out, 2*stageBar + float64(rows)*h + float64(rows-1)*stageGap
}

// focusRect is the place of a tile that is large.
func focusRect(page ggui.Size, ratio float64, row bool) ggui.Rect {
	h, top := page.H, 0.0
	if row {
		h, top = page.H-focusTop-stripHeight-stripFoot-stageGap, focusTop
	}
	w := min(page.W, h*ratio)
	tall := w / ratio
	return ggui.Rct(ggui.Pt((page.W-w)/2, top+(h-tall)/2), ggui.Sz(w, tall))
}

// rowRects are the places in the row for as many of n tiles as fit.
func rowRects(page ggui.Size, n int) []ggui.Rect {
	fit := int((page.W - stageGap) / (stripLeast + stageGap))
	n = min(max(fit, 1), stripMost, n)
	if n <= 0 {
		return nil
	}
	w := min((page.W-stageGap)/float64(n)-stageGap, stripWidest)
	left := (page.W - float64(n)*w - float64(n-1)*stageGap) / 2
	out := make([]ggui.Rect, n)
	for i := range out {
		out[i] = ggui.Rct(ggui.Pt(left+float64(i)*(w+stageGap), page.H-stripFoot-stripHeight), ggui.Sz(w, stripHeight))
	}
	return out
}

// seated picks who of the row is in its n places. One who was there keeps
// the place, so that the row does not jump about as people speak: those
// who come in take the places of those who go.
func seated(before, wanted []tileOf, n int) []tileOf {
	wanted = wanted[:min(n, len(wanted))]
	out := slices.Clone(wanted)
	if len(before) != len(wanted) {
		return out
	}
	var coming []tileOf
	for _, w := range wanted {
		if !slices.Contains(before, w) {
			coming = append(coming, w)
		}
	}
	for i, b := range before {
		if slices.Contains(wanted, b) {
			out[i] = b
			continue
		}
		out[i], coming = coming[0], coming[1:]
	}
	return out
}

// spokeLately is how long one who spoke stays before those who did not.
const spokeLately = 10 * time.Second

// stageNow is what a plan is made of.
type stageNow struct {
	talkers []backend.Talker
	me      backend.ID
	watched func(backend.ID) bool
	asked   backend.ID
	// focus is the tile that is to be large, if it is there.
	focus tileOf
	// alone offers company to one who is alone.
	alone bool
	// everyone is whether those who show nothing have a tile.
	everyone bool
	rowShown bool
	spoke    map[backend.ID]time.Time
	at       time.Time
	ratio    func(backend.ID) float64
}

// planStage lays out who is in a call.
func planStage(s stageNow) stagePlan {
	byName := func(a, b backend.Talker) int {
		return order.Or(strings.Compare(strings.ToLower(a.User.Name), strings.ToLower(b.User.Name)), order.Compare(a.User.ID, b.User.ID))
	}
	talkers := slices.SortedFunc(slices.Values(s.talkers), func(a, b backend.Talker) int {
		if a.Sharing != b.Sharing {
			if a.Sharing {
				return -1
			}
			return 1
		}
		return byName(a, b)
	})
	var screens, people []stageTile
	for _, t := range talkers {
		own := t.User.ID == s.me
		if t.Sharing {
			screens = append(screens, stageTile{tileOf: tileOf{user: t.User.ID, screen: true}, talker: t, own: own, watched: s.watched(t.User.ID), asked: s.asked == t.User.ID})
		}
		people = append(people, stageTile{tileOf: tileOf{user: t.User.ID}, talker: t, own: own})
	}
	plan := stagePlan{ratio: 16.0 / 9, rowShown: s.rowShown}
	every := append(slices.Clone(screens), people...)
	for _, t := range every {
		if t.tileOf == s.focus {
			t.large = true
			plan.focused, plan.tiles = true, []stageTile{t}
			if t.screen && t.watched {
				if r := s.ratio(t.user); r > 0 {
					plan.ratio = r
				}
			}
		}
	}
	if !plan.focused {
		plan.tiles = every
		if !s.everyone && len(screens) > 0 {
			plan.tiles = screens
		}
		if s.alone && len(s.talkers) == 1 && len(screens) == 0 {
			plan.tiles = append(plan.tiles, stageTile{tileOf: inviteSeat, invite: true})
		}
		return plan
	}
	// In the row those who speak come first, then who spoke lately, then
	// who spoke last.
	rank := func(t stageTile) int {
		switch {
		case t.talker.Speaking:
			return 0
		case !s.spoke[t.user].IsZero() && s.at.Sub(s.spoke[t.user]) < spokeLately:
			return 1
		}
		return 2
	}
	slices.SortStableFunc(people, func(a, b stageTile) int {
		if ra, rb := rank(a), rank(b); ra != rb || ra < 2 {
			return order.Or(order.Compare(ra, rb), byName(a.talker, b.talker))
		}
		return order.Or(s.spoke[b.user].Compare(s.spoke[a.user]), byName(a.talker, b.talker))
	})
	plan.row = screens
	if s.everyone {
		plan.row = append(plan.row, people...)
	}
	for i := range plan.row {
		plan.row[i].large = plan.row[i].tileOf == s.focus
		plan.row[i].strip = true
	}
	return plan
}

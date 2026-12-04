package display

import "sort"

// Point is a position in virtual-desktop physical pixels.
type Point struct {
	X int `json:"x"`
	Y int `json:"y"`
}

func (r Rect) right() int  { return r.X + r.Width }
func (r Rect) bottom() int { return r.Y + r.Height }

// overlaps reports whether two rectangles share interior area.
func overlaps(a, b Rect) bool {
	return a.X < b.right() && b.X < a.right() && a.Y < b.bottom() && b.Y < a.bottom()
}

// touches reports whether two non-overlapping rectangles share an edge
// segment of positive length (corner-only contact does not count: Windows
// cannot move the cursor across a corner).
func touches(a, b Rect) bool {
	vertical := (a.right() == b.X || b.right() == a.X) && a.Y < b.bottom() && b.Y < a.bottom()
	horizontal := (a.bottom() == b.Y || b.bottom() == a.Y) && a.X < b.right() && b.X < a.right()
	return vertical || horizontal
}

// connected reports whether the rectangles form one edge-connected group.
func connected(rs []Rect) bool {
	if len(rs) <= 1 {
		return true
	}
	seen := make([]bool, len(rs))
	stack := []int{0}
	seen[0] = true
	n := 1
	for len(stack) > 0 {
		i := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for j := range rs {
			if !seen[j] && touches(rs[i], rs[j]) {
				seen[j] = true
				n++
				stack = append(stack, j)
			}
		}
	}
	return n == len(rs)
}

// placeAdjacent returns a position for a w×h rectangle that touches one of
// the placed rectangles without overlapping any. Candidates are the four
// sides of every placed rectangle (top/left aligned); the one closest to the
// origin (the primary monitor) wins, preferring right, then left, below, above.
func placeAdjacent(placed []Rect, w, h int) (Point, bool) {
	if len(placed) == 0 {
		return Point{}, true
	}
	type cand struct {
		p    Point
		dist int
		side int
	}
	var cands []cand
	for _, r := range placed {
		for side, p := range []Point{
			{r.right(), r.Y},  // right
			{r.X - w, r.Y},    // left
			{r.X, r.bottom()}, // below
			{r.X, r.Y - h},    // above
		} {
			cands = append(cands, cand{p, abs(p.X) + abs(p.Y), side})
		}
	}
	sort.SliceStable(cands, func(i, j int) bool {
		if cands[i].dist != cands[j].dist {
			return cands[i].dist < cands[j].dist
		}
		return cands[i].side < cands[j].side
	})
	for _, c := range cands {
		r := Rect{X: c.p.X, Y: c.p.Y, Width: w, Height: h}
		ok := true
		for _, o := range placed {
			if overlaps(r, o) {
				ok = false
				break
			}
		}
		if ok {
			return c.p, true
		}
	}
	return Point{}, false
}

// resizeAnchored returns the new top-left for a rectangle whose size changes
// from old to (w, h), keeping the edge it shares with its neighbours fixed:
// a monitor left of its neighbours keeps its right edge, one above keeps its
// bottom edge; otherwise the top-left stays.
//
// If the new size no longer overlaps the neighbour along the shared edge (a
// portrait monitor turned landscape gets much shorter), it is aligned with the
// neighbour's top (or left) edge so the desktop stays connected.
func resizeAnchored(old Rect, others []Rect, w, h int) Point {
	p := Point{old.X, old.Y}
	for _, o := range others {
		sideBySide := old.Y < o.bottom() && o.Y < old.bottom()
		stacked := old.X < o.right() && o.X < old.right()
		switch {
		case old.right() == o.X && sideBySide: // neighbour on the right
			p.X = old.right() - w
			if !(p.Y < o.bottom() && o.Y < p.Y+h) {
				p.Y = o.Y
			}
		case o.right() == old.X && sideBySide: // neighbour on the left
			if !(p.Y < o.bottom() && o.Y < p.Y+h) {
				p.Y = o.Y
			}
		case old.bottom() == o.Y && stacked: // neighbour below
			p.Y = old.bottom() - h
			if !(p.X < o.right() && o.X < p.X+w) {
				p.X = o.X
			}
		case o.bottom() == old.Y && stacked: // neighbour above
			if !(p.X < o.right() && o.X < p.X+w) {
				p.X = o.X
			}
		}
	}
	return p
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

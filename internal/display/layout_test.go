package display

import "testing"

func TestTouchesAndConnected(t *testing.T) {
	a := Rect{0, 0, 100, 100}
	right := Rect{100, 50, 100, 100}
	corner := Rect{100, 100, 50, 50}
	far := Rect{300, 0, 10, 10}
	if !touches(a, right) || touches(a, corner) || touches(a, far) {
		t.Fatal("touches")
	}
	if !connected([]Rect{a, right}) || connected([]Rect{a, corner}) || connected([]Rect{a, right, far}) {
		t.Fatal("connected")
	}
	if overlaps(a, right) || !overlaps(a, Rect{50, 50, 10, 10}) {
		t.Fatal("overlaps")
	}
}

func TestPlaceAdjacentAvoidsOverlap(t *testing.T) {
	placed := []Rect{{0, 0, 100, 100}, {0, 100, 100, 100}} // below is taken
	p, ok := placeAdjacent(placed, 100, 100)
	if !ok {
		t.Fatal("no position")
	}
	r := Rect{p.X, p.Y, 100, 100}
	for _, o := range placed {
		if overlaps(r, o) {
			t.Fatalf("overlaps %v", o)
		}
	}
	if !connected(append(placed, r)) {
		t.Fatal("not adjacent")
	}
}

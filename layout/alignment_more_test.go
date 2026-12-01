package layout

import (
	"testing"

	"github.com/thebanri/limoni/core/cell"
)

// Across a row, children sit at the top, middle, bottom or on a shared
// baseline; down a column, at the left, middle or right. Stretch keeps
// Arrange's full cross size.
func TestArrangeAlignedCrossAxis(t *testing.T) {
	row := cell.NewRect(0, 0, 20, 6)
	ms := []Measure{{IdealWidth: 4, IdealHeight: 2, Baseline: 1}, {IdealWidth: 4, IdealHeight: 4, Baseline: 3}}
	ys := func(a Alignment) [2][2]uint16 {
		r := ArrangeAligned(row, ms, Horizontal, 0, a)
		return [2][2]uint16{{r[0].Y, r[0].Height}, {r[1].Y, r[1].Height}}
	}
	for _, c := range []struct {
		a    Alignment
		want [2][2]uint16
	}{
		{AlignStart, [2][2]uint16{{0, 2}, {0, 4}}},
		{AlignCenter, [2][2]uint16{{2, 2}, {1, 4}}},
		{AlignEnd, [2][2]uint16{{4, 2}, {2, 4}}},
		{AlignBaseline, [2][2]uint16{{2, 2}, {0, 4}}}, // baselines 1 and 3 meet at row 3
		{AlignStretch, [2][2]uint16{{0, 6}, {0, 6}}},
	} {
		if got := ys(c.a); got != c.want {
			t.Errorf("row alignment %d: %v, want %v", c.a, got, c.want)
		}
	}
	// A baseline of 0 falls back to the height, and a child pushed past the
	// bottom is cut to the area.
	tall := []Measure{{IdealWidth: 2, IdealHeight: 1}, {IdealWidth: 2, IdealHeight: 6, Baseline: 6}}
	r := ArrangeAligned(row, tall, Horizontal, 0, AlignBaseline)
	if r[0].Y != 5 || r[0].Height != 1 || r[1].Y != 0 {
		t.Errorf("baseline fallback: %+v", r)
	}

	col := cell.NewRect(0, 0, 10, 20)
	cm := []Measure{{IdealWidth: 4, IdealHeight: 2}}
	for _, c := range []struct {
		a    Alignment
		x, w uint16
	}{{AlignStart, 0, 4}, {AlignCenter, 3, 4}, {AlignEnd, 6, 4}} {
		r := ArrangeAligned(col, cm, Vertical, 0, c.a)
		if r[0].X != c.x || r[0].Width != c.w {
			t.Errorf("column alignment %d: x=%d w=%d, want %d %d", c.a, r[0].X, r[0].Width, c.x, c.w)
		}
	}
	if len(ArrangeAligned(col, nil, Vertical, 0, AlignCenter)) != 0 {
		t.Error("no children")
	}
}

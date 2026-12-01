package layout

import (
	"testing"

	"github.com/thebanri/limoni/core/cell"
)

type hinter struct{ w, h uint16 }

func (h hinter) SizeHint(cell.Rect) (uint16, uint16) { return h.w, h.h }

type measurer struct{ m Measure }

func (m measurer) Measure(cell.Rect) Measure { return m.m }

// MeasureAny takes either contract and normalises the answer to the area;
// anything else measures as nothing.
func TestMeasureAnyContracts(t *testing.T) {
	area := cell.NewRect(0, 0, 10, 5)
	if m := MeasureAny(hinter{30, 2}, area); m.IdealWidth != 10 || m.IdealHeight != 2 || m.MaxWidth != 10 {
		t.Fatalf("size hinter: %+v", m)
	}
	if m := MeasureAny(measurer{Measure{MinWidth: 20, IdealWidth: 1, MinHeight: 2, IdealHeight: 9}}, area); m.MinWidth != 10 || m.IdealWidth != 10 || m.IdealHeight != 5 {
		t.Fatalf("measurable: %+v", m)
	}
	if m := MeasureAny(42, area); m != (Measure{}) {
		t.Fatalf("other: %+v", m)
	}
	if MeasureWidget(nil, area) != (Measure{}) || MeasureMeasurable(nil, area) != (Measure{}) {
		t.Fatal("nil widget measured")
	}
	// Ideal below the minimum rises to it.
	if m := (Measure{MinWidth: 4, IdealWidth: 1, MinHeight: 3, IdealHeight: 1}).Normalize(area); m.IdealWidth != 4 || m.IdealHeight != 3 {
		t.Fatalf("ideal under min: %+v", m)
	}
}

// Spare room goes to children by GrowPriority up to their maximum; with no
// priorities everyone grows. A shortage is taken from each child down to its
// minimum, then from every child when even the minimums do not fit.
func TestArrangeGrowsAndShrinks(t *testing.T) {
	widths := func(rs []cell.Rect) []uint16 {
		out := make([]uint16, len(rs))
		for i, r := range rs {
			out[i] = r.Width
		}
		return out
	}
	eq := func(a, b []uint16) bool {
		if len(a) != len(b) {
			return false
		}
		for i := range a {
			if a[i] != b[i] {
				return false
			}
		}
		return true
	}
	area := cell.NewRect(0, 0, 20, 1)
	cases := []struct {
		name string
		ms   []Measure
		gap  uint16
		want []uint16
	}{
		{"grow by priority", []Measure{{IdealWidth: 2, GrowPriority: 1}, {IdealWidth: 2, GrowPriority: 3}}, 0, []uint16{6, 14}},
		{"grow up to max", []Measure{{IdealWidth: 2, MaxWidth: 4, GrowPriority: 1}, {IdealWidth: 2, GrowPriority: 1}}, 0, []uint16{4, 16}},
		{"no priorities: all grow", []Measure{{IdealWidth: 2}, {IdealWidth: 2}}, 2, []uint16{9, 9}},
		{"shrink to the minimums", []Measure{{MinWidth: 8, IdealWidth: 12}, {MinWidth: 6, IdealWidth: 12}}, 0, []uint16{10, 10}},
		{"minimums too big: all give way", []Measure{{MinWidth: 15, IdealWidth: 15}, {MinWidth: 15, IdealWidth: 15}}, 0, []uint16{10, 10}},
		{"gaps bigger than the area", []Measure{{IdealWidth: 3}, {IdealWidth: 3}}, 30, []uint16{0, 0}},
	}
	for _, c := range cases {
		if got := widths(Arrange(area, c.ms, Horizontal, c.gap)); !eq(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
	rs := Arrange(cell.NewRect(0, 2, 5, 10), []Measure{{IdealHeight: 3}, {IdealHeight: 3, GrowPriority: 1}}, Vertical, 1)
	if rs[0] != cell.NewRect(0, 2, 5, 3) || rs[1] != cell.NewRect(0, 6, 5, 6) {
		t.Fatalf("vertical: %+v", rs)
	}
	if len(Arrange(area, nil, Horizontal, 0)) != 0 {
		t.Fatal("no children arranged into rectangles")
	}
}

// A parent's measure sums its children along the axis, with the gaps, and
// takes the largest across it; sums saturate instead of wrapping.
func TestAggregateMeasures(t *testing.T) {
	kids := []Measure{
		{MinWidth: 1, IdealWidth: 2, MaxWidth: 3, MinHeight: 4, IdealHeight: 5, MaxHeight: 6, Baseline: 1},
		{MinWidth: 2, IdealWidth: 3, MaxWidth: 4, MinHeight: 1, IdealHeight: 7, MaxHeight: 2, Baseline: 3, Overflow: OverflowScroll},
	}
	h := AggregateMeasures(kids, Horizontal, 1)
	if h.MinWidth != 4 || h.IdealWidth != 6 || h.MaxWidth != 8 || h.MinHeight != 4 || h.IdealHeight != 7 || h.MaxHeight != 6 || h.Baseline != 3 || h.Overflow != OverflowScroll {
		t.Fatalf("horizontal: %+v", h)
	}
	v := AggregateMeasures(kids, Vertical, 0)
	if v.MinHeight != 5 || v.IdealHeight != 12 || v.MaxHeight != 8 || v.MinWidth != 2 || v.IdealWidth != 3 || v.MaxWidth != 4 {
		t.Fatalf("vertical: %+v", v)
	}
	big := AggregateMeasures([]Measure{{MaxWidth: 60000}, {MaxWidth: 60000}}, Horizontal, 0)
	if big.MaxWidth != 65535 {
		t.Fatalf("saturating sum = %d", big.MaxWidth)
	}
	if AggregateMeasures(nil, Horizontal, 0) != (Measure{}) {
		t.Fatal("no children measured")
	}
}

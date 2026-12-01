package layout

import (
	"slices"
	"testing"
)

// Fixed and percentage tracks take their share first (never more than is
// left); fractions split the rest by weight, or auto tracks split it evenly,
// the rounding remainder going to the first tracks so the space is filled.
func TestSolveGridConstraints(t *testing.T) {
	cases := []struct {
		name  string
		cs    []GridConstraint
		total uint16
		gap   uint16
		want  []uint16
	}{
		{"fixed and fractions", []GridConstraint{GridFixed(4), GridFraction(1), GridFraction(2)}, 20, 1, []uint16{4, 5, 9}},
		{"percent and auto", []GridConstraint{GridPercentage(50), GridAuto(), GridAuto()}, 21, 0, []uint16{10, 6, 5}},
		{"fixed past the end", []GridConstraint{GridFixed(30), GridFixed(5)}, 10, 0, []uint16{10, 0}},
		{"percent past the end", []GridConstraint{GridFixed(8), GridPercentage(50)}, 10, 0, []uint16{8, 2}},
		{"gaps take everything", []GridConstraint{GridAuto(), GridAuto()}, 3, 5, []uint16{0, 0}},
		{"fractions leave auto nothing", []GridConstraint{GridFraction(1), GridAuto()}, 10, 0, []uint16{10, 0}},
	}
	for _, c := range cases {
		if got := solveGridConstraints(c.cs, c.total, c.gap); !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
	if solveGridConstraints(nil, 10, 0) != nil {
		t.Error("no tracks solved to something")
	}
}

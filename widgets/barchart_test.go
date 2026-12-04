package widgets

import (
	"testing"

	"github.com/thebanri/limoni/core/buffer"
	"github.com/thebanri/limoni/core/cell"
)

func TestBarChart_DrawVertical(t *testing.T) {
	data := []BarData{
		{Label: "Q1", Value: 25, Color: cell.NewColorRGB(0, 255, 128)},
		{Label: "Q2", Value: 50, Color: cell.NewColorRGB(0, 200, 255)},
		{Label: "Q3", Value: 75, Color: cell.NewColorRGB(255, 128, 0)},
		{Label: "Q4", Value: 100, Color: cell.NewColorRGB(255, 50, 50)},
	}

	chart := BarChart{
		ID:         "sales_chart",
		Data:       data,
		Direction:  BarVertical,
		BarWidth:   4,
		BarGap:     2,
		ShowValues: true,
	}

	area := cell.NewRect(0, 0, 40, 12)
	buf := buffer.NewBuffer(area)
	ctx := cell.NewContext(area, cell.Style{})

	chart.Draw(ctx, buf)

	// Verify cells are drawn
	c := buf.Get(1, area.Height-2)
	if c == nil {
		t.Fatal("expected non-nil cell in bar chart area")
	}
}

func TestBarChart_DrawHorizontal(t *testing.T) {
	data := []BarData{
		{Label: "CPU", Value: 42.5},
		{Label: "Memory", Value: 85.0},
		{Label: "Disk", Value: 15.2},
	}

	chart := BarChart{
		ID:         "system_chart",
		Data:       data,
		Direction:  BarHorizontal,
		ShowValues: true,
	}

	area := cell.NewRect(0, 0, 50, 8)
	buf := buffer.NewBuffer(area)
	ctx := cell.NewContext(area, cell.Style{})

	chart.Draw(ctx, buf)

	c := buf.Get(0, 0)
	if c == nil {
		t.Fatal("expected non-nil cell at (0, 0)")
	}
}

// An eighth of a cell is ▁. The symbol table had a space there, so the
// lowest step drew nothing — the same slip Sparkline's table had.
func TestBarChartDrawsTheLowestEighth(t *testing.T) {
	// Three rows: two of chart, one of labels. 1 of 16 is an eighth of them.
	buf := buffer.NewBuffer(cell.NewRect(0, 0, 6, 3))
	chart := BarChart{Data: []BarData{{Label: "a", Value: 1}}, Max: 16, Min: 0, BarWidth: 1}
	chart.Draw(cell.NewContext(buf.Area, cell.Style{}), buf)
	if got := buf.Get(1, 1).Content; got != '▁' {
		t.Errorf("a bar an eighth of a cell high drew %q, want ▁", got)
	}
}

// With ShowValues, a bar's value sits on the row above its top cell. When
// the top is a partial block, that is the row above the block: the value
// used to go on the block's own row, and the block was drawn over it, so
// most bars showed no value at all.
func TestBarChartValuesSitAboveTheirBars(t *testing.T) {
	// Six rows: one for values, four of bars, one of labels. A 3-wide bar
	// starts at column 1, so a one-character value is centred on column 2.
	for _, tc := range []struct {
		name     string
		value    float64
		valueRow uint16
		valueX   uint16
		text     string
		top      rune // the bar's top cell, on the row under the value
	}{
		{"partial top", 3, 2, 2, "3", '▁'},
		{"partial top in the highest row", 9.5, 0, 1, "9.5", '▆'},
		{"full rows only", 5, 2, 2, "5", '█'},
		{"full bar", 10, 0, 1, "10", '█'},
	} {
		t.Run(tc.name, func(t *testing.T) {
			buf := buffer.NewBuffer(cell.NewRect(0, 0, 8, 6))
			chart := BarChart{Data: []BarData{{Label: "a", Value: tc.value}}, Max: 10, BarWidth: 3, ShowValues: true}
			chart.Draw(cell.NewContext(buf.Area, cell.Style{}), buf)
			for i, want := range tc.text {
				if got := buf.Get(tc.valueX+uint16(i), tc.valueRow).Content; got != want {
					t.Fatalf("value cell %d on row %d = %q, want %q\n%s", i, tc.valueRow, got, want, buf.Snapshot())
				}
			}
			for x := uint16(1); x <= 3; x++ {
				if got := buf.Get(x, tc.valueRow+1).Content; got != tc.top {
					t.Fatalf("bar top at column %d = %q, want %q\n%s", x, got, tc.top, buf.Snapshot())
				}
			}
		})
	}
}

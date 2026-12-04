package widgets

import (
	"strconv"
	"strings"
	"testing"

	"github.com/thebanri/limoni/core/accessibility"
	"github.com/thebanri/limoni/core/buffer"
	"github.com/thebanri/limoni/core/cell"
)

// A chart is a picture made of block and Braille characters, which a screen
// reader or an agent cannot read. With an ID, its node carries the data as
// text instead.
func TestChartsInTheSemanticTree(t *testing.T) {
	bounds := cell.NewRect(2, 1, 30, 8)
	ms := func(v float64) string { return strconv.Itoa(int(v)) + " ms" }
	for _, tc := range []struct {
		name      string
		widget    accessibility.Provider
		wantLabel string
		wantValue string
	}{
		{"bar chart", BarChart{ID: "chart", Data: []BarData{{Label: "cpu", Value: 42}, {Label: "mem", Value: 63.5}, {Value: 7}}},
			"Bar chart", "cpu 42, mem 63.5, 7"},
		{"bar chart with a formatter", BarChart{ID: "chart", Data: []BarData{{Label: "api", Value: 120}}, ValueFormatter: ms},
			"Bar chart", "api 120 ms"},
		{"pie chart", PieChart{ID: "chart", Data: []PieSlice{{Label: "a", Value: 3}, {Label: "none", Value: 0}, {Label: "b", Value: 1}}},
			"Pie chart", "a 75.0%, b 25.0%"},
		{"line chart", LineChart{ID: "chart", Datasets: []LineDataset{{Name: "in", Data: []float64{1, 2, 90}}, {Name: "idle"}, {Name: "out", Data: []float64{30.5}}}},
			"Line chart", "in 90, out 30.5"},
		{"sparkline", Sparkline{ID: "chart", Data: []float64{3, 9, 4}}, "Sparkline", "4"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			node := tc.widget.AccessibilityNode(bounds, false)
			if node.Role != accessibility.RoleImage {
				t.Errorf("Role = %v, want image", node.Role)
			}
			if node.Label != tc.wantLabel {
				t.Errorf("Label = %q, want %q", node.Label, tc.wantLabel)
			}
			if node.Value != tc.wantValue {
				t.Errorf("Value = %q, want %q", node.Value, tc.wantValue)
			}
			if node.ID != "chart" || node.Bounds != bounds {
				t.Errorf("ID %q, Bounds %v; want \"chart\", %v", node.ID, node.Bounds, bounds)
			}
			if node.State != 0 {
				t.Errorf("State = %v, want none", node.State)
			}
			if focused := tc.widget.AccessibilityNode(bounds, true); focused.State&accessibility.StateFocused == 0 {
				t.Error("focused chart did not report StateFocused")
			}
		})
	}
}

// Without an ID a chart is in the tree by kind alone, and describing it
// allocates nothing, as drawing it does not. With one, its value is a
// single allocation.
func TestChartNodesCost(t *testing.T) {
	bounds := cell.NewRect(0, 0, 30, 8)
	bar := BarChart{Data: []BarData{{Label: "a", Value: 1.5}, {Label: "b", Value: 20}}}
	pie := PieChart{Data: []PieSlice{{Label: "a", Value: 1}, {Label: "b", Value: 2}}}
	line := LineChart{Datasets: []LineDataset{{Name: "in", Data: []float64{1, 2}}, {Name: "out", Data: []float64{3, 4.25}}}}
	spark := Sparkline{Data: []float64{1, 2, 3.5}}
	charts := []accessibility.Provider{bar, pie, line, spark}

	for _, c := range charts {
		if node := c.AccessibilityNode(bounds, false); node.Value != "" || node.Label == "" {
			t.Errorf("%T without an ID: label %q, value %q; want a label and no value", c, node.Label, node.Value)
		}
		if a := testing.AllocsPerRun(50, func() { _ = c.AccessibilityNode(bounds, false) }); a != 0 {
			t.Errorf("%T without an ID: %.0f allocs per node, want 0", c, a)
		}
	}

	bar.ID, pie.ID, line.ID, spark.ID = "b", "p", "l", "s"
	for _, c := range []accessibility.Provider{bar, pie, line, spark} {
		if a := testing.AllocsPerRun(50, func() { _ = c.AccessibilityNode(bounds, false) }); a != 1 {
			t.Errorf("%T with an ID: %.0f allocs per node, want 1", c, a)
		}
	}
}

// The node reads a bar's value as it is drawn next to the bar. A value a
// hair under a whole number is that number on both; the bar used to
// truncate 2.99999 to 2.
func TestBarChartNodeMatchesTheDrawnValues(t *testing.T) {
	area := cell.NewRect(0, 0, 24, 3)
	chart := BarChart{ID: "b", Data: []BarData{{Label: "a", Value: 2.99999}, {Label: "b", Value: 12.5}},
		Direction: BarHorizontal, BarGap: 0, ShowValues: true}
	buf := buffer.NewBuffer(area)
	chart.Draw(cell.NewContext(area, cell.Style{}), buf)
	rows := strings.Split(buf.Snapshot(), "\n")
	for i, want := range []string{" 3", " 12.5"} {
		if got := strings.TrimRight(rows[i], " "); !strings.HasSuffix(got, want) {
			t.Errorf("row %d = %q; want it to end in %q", i, got, want)
		}
	}
	if got := chart.AccessibilityNode(area, false).Value; got != "a 3, b 12.5" {
		t.Errorf("Value = %q, want %q", got, "a 3, b 12.5")
	}
}

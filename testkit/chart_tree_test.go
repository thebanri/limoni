package testkit

import (
	"testing"

	"github.com/thebanri/limoni/core/accessibility"
	"github.com/thebanri/limoni/core/cell"
	"github.com/thebanri/limoni/core/terminal"
	"github.com/thebanri/limoni/widgets"
)

// Charts drawn with an ID are in the tree an agent reads, with their data
// as the value. A sparkline with an ID takes focus, and its node used to be
// missing, so Tab moved to a widget the tree did not have.
func TestChartsReachTheTree(t *testing.T) {
	term := NewTerminal(40, 12)
	draw := func() {
		term.Draw(func(f *terminal.Frame) {
			f.RenderWidget(widgets.BarChart{ID: "load", Data: []widgets.BarData{{Label: "api", Value: 12}, {Label: "db", Value: 30}}}, cell.NewRect(0, 0, 40, 6))
			f.RenderWidget(widgets.Sparkline{ID: "rps", Data: []float64{4, 8, 15}}, cell.NewRect(0, 6, 40, 3))
		})
	}
	draw()
	if err := term.AssertFocused("rps"); err != nil {
		t.Fatal(err)
	}
	draw()

	want := map[string]string{"load": "api 12, db 30", "rps": "15"}
	for _, n := range term.AccessibilityTree() {
		value, ok := want[n.ID]
		if !ok {
			continue
		}
		delete(want, n.ID)
		if n.Role != accessibility.RoleImage || n.Value != value {
			t.Errorf("node %q: role %v, value %q; want image, %q", n.ID, n.Role, n.Value, value)
		}
		if focused := n.State&accessibility.StateFocused != 0; focused != (n.ID == "rps") {
			t.Errorf("node %q: focused %v", n.ID, focused)
		}
	}
	if len(want) > 0 {
		t.Fatalf("no node for %v in %+v", want, term.AccessibilityTree())
	}
	if err := term.ValidateAccessibility(); err != nil {
		t.Error(err)
	}
}

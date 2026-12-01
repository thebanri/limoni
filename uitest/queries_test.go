package uitest

import (
	"testing"

	"github.com/thebanri/limoni/core/accessibility"
	"github.com/thebanri/limoni/core/cell"
	"github.com/thebanri/limoni/core/driver"
	"github.com/thebanri/limoni/core/terminal"
	"github.com/thebanri/limoni/widgets"
)

// The queries that do not wait (Count, Tree) and the ones that do (Node,
// ExpectExit), the label and value locators, page-level typing, and the
// disabled state.
func TestQueriesLabelsValuesAndExit(t *testing.T) {
	app := newTodoApp()
	draw := func(f *terminal.Frame, ev *driver.Event) bool {
		if !app.draw(f, ev) {
			return false
		}
		f.RenderWidget(label{widgets.Accessible{ID: "save", Role: accessibility.RoleButton, Label: "Save", State: accessibility.StateDisabled}}, cell.NewRect(0, 21, 10, 1))
		return true
	}
	page := Run(t, 60, 24, draw)

	page.GetByID("name").Click()
	page.Type("milk")
	page.Press("enter")
	page.Type("eggs")
	page.Press("enter")

	rows := page.GetByRole("list-item", "")
	page.Expect(rows).ToHaveCount(2)
	if n := rows.Count(); n != 2 {
		t.Fatalf("Count = %d, want 2", n)
	}
	if n := page.GetByRole("list-item", "bread").Count(); n != 0 {
		t.Fatalf("Count of nothing = %d", n)
	}
	if node := page.GetByLabel("eggs").Node(); node.Role != accessibility.RoleListItem {
		t.Fatalf("GetByLabel found a %v", node.Role)
	}
	page.GetByRole("list-item", "milk").Click()
	page.Expect(page.GetByRole("list", "").WithValue("milk")).ToBeVisible()
	page.Expect(page.GetByRole("list", "").WithValue("eggs")).Not().ToBeVisible()
	page.Expect(page.GetByLabel("Save")).ToBeDisabled()
	page.Expect(page.GetByLabel("Add")).Not().ToBeDisabled()

	found := false
	for _, n := range page.Tree() {
		if n.ID == "status" && n.Label == "2 task(s)" {
			found = true
		}
	}
	if !found {
		t.Fatal("the tree has no status line")
	}

	page.Press("esc")
	page.ExpectExit()
}

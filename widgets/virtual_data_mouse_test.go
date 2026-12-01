package widgets

import (
	"context"
	"strings"
	"testing"

	"github.com/thebanri/limoni/core/buffer"
	"github.com/thebanri/limoni/core/cell"
	"github.com/thebanri/limoni/core/driver"
)

type emptySource struct{}

func (emptySource) RowCount(context.Context) (int, error)   { return 0, nil }
func (emptySource) RowAt(context.Context, int) (Row, error) { return Row{}, nil }
func (emptySource) RowID(int) RowID                         { return "" }

// With a mouse hook, one handler scrolls the view within its rows and
// selects the row under a click from the frame's layout.
func TestVirtualDataViewMouse(t *testing.T) {
	area := cell.NewRect(0, 2, 20, 3)
	state := NewVirtualDataState()
	offset := 0
	selected := -1
	view := VirtualDataView{State: state, Source: virtualSource{}, Offset: &offset,
		OnSelect: func(i int, _ Row) { selected = i }}
	var mouse func(driver.MouseEvent)
	ctx := cell.NewContext(area, cell.Style{})
	ctx.RegisterMouse = func(_ cell.Rect, h func(driver.MouseEvent)) { mouse = h }
	view.Draw(ctx, buffer.NewBuffer(cell.NewRect(0, 0, 20, 6)))
	if mouse == nil {
		t.Fatal("no mouse handler")
	}
	mouse(driver.MouseEvent{Button: driver.MouseScrollUp})
	if offset != 0 {
		t.Fatalf("scrolled above the top: %d", offset)
	}
	mouse(driver.MouseEvent{Button: driver.MouseScrollDown})
	mouse(driver.MouseEvent{Button: driver.MouseScrollDown})
	mouse(driver.MouseEvent{Button: driver.MouseScrollUp})
	if offset != 1 {
		t.Fatalf("offset %d, want 1", offset)
	}
	mouse(driver.MouseEvent{Button: driver.MouseLeft, Y: 3}) // the view's second row
	if selected != 1 || state.Selected() != RowID("row"+string(rune(1))) {
		t.Fatalf("click selected %d (%q), want 1: the layout of the frame drawn", selected, state.Selected())
	}
	selected = -1
	mouse(driver.MouseEvent{Button: driver.MouseLeft, Y: 0}) // above the view
	if selected != -1 {
		t.Fatal("a click above the view selected a row")
	}
	offset = 97
	mouse(driver.MouseEvent{Button: driver.MouseScrollDown})
	if offset != 97 {
		t.Fatalf("scrolled past the last page: %d", offset)
	}
}

// An empty source and a failing one say so in the view.
func TestVirtualDataViewEmptyAndError(t *testing.T) {
	area := cell.NewRect(0, 0, 30, 2)
	buf := buffer.NewBuffer(area)
	VirtualDataView{State: NewVirtualDataState(), Source: emptySource{}, EmptyText: "nothing"}.Draw(cell.NewContext(area, cell.Style{}), buf)
	if got := screenRows(buf)[0]; !strings.HasPrefix(got, "nothing") {
		t.Fatalf("empty: %q", got)
	}
	buf = buffer.NewBuffer(area)
	VirtualDataView{State: NewVirtualDataState(), Source: virtualSource{fail: true}}.Draw(cell.NewContext(area, cell.Style{}), buf)
	if got := screenRows(buf)[0]; !strings.HasPrefix(got, "Error: count") {
		t.Fatalf("error: %q", got)
	}
}

// The state's getters report what was set.
func TestVirtualDataStateGetters(t *testing.T) {
	s := NewVirtualDataState()
	s.SetFilter("ab")
	s.SetQueuePolicy(VirtualSequential)
	if s.FilterQuery() != "ab" || s.QueuePolicy() != VirtualSequential {
		t.Fatalf("filter %q policy %v", s.FilterQuery(), s.QueuePolicy())
	}
	if err := s.Refresh(context.Background(), virtualSource{}, 3, 5, 0); err != nil {
		t.Fatal(err)
	}
	if r := s.QueryResult(); r != (VirtualQueryResult{Count: 100, Filtered: 5, Offset: 3}) {
		t.Fatalf("query result %+v", r)
	}
}

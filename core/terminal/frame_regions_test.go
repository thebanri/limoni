package terminal

import (
	"testing"

	"github.com/thebanri/limoni/core/buffer"
	"github.com/thebanri/limoni/core/cell"
	"github.com/thebanri/limoni/core/driver"
)

// mouseWidget registers a click and a mouse handler through the context,
// as widgets without the data-only hooks do.
type mouseWidget struct{}

func (mouseWidget) Draw(ctx cell.Context, _ *buffer.Buffer) {
	ctx.RegisterClick(ctx.Area, func() {})
	ctx.RegisterMouse(ctx.Area, func(driver.MouseEvent) {})
	ctx.RegisterScroll(ctx.Area, new(int), 3)
}
func (mouseWidget) SizeHint(cell.Rect) (uint16, uint16) { return 1, 1 }

// With a modal open, what a widget inside it registers belongs to the
// modal's layer, and what a widget outside it registers is dropped.
func TestRegistrationsUnderAModal(t *testing.T) {
	f := NewFrame(buffer.NewBuffer(cell.NewRect(0, 0, 40, 20)), NewFocusManager())
	f.RegisterModal("m", cell.NewRect(10, 5, 20, 10), nil)
	f.RenderWidget(mouseWidget{}, cell.NewRect(12, 6, 5, 1))
	f.RenderWidget(mouseWidget{}, cell.NewRect(0, 0, 5, 1))
	if len(f.ClickRegions) != 3 {
		t.Fatalf("%d click regions, want 3: click, mouse and scroll from the widget inside", len(f.ClickRegions))
	}
	for _, r := range f.ClickRegions {
		if r.LayerID != "m" || r.Area.Y != 6 {
			t.Fatalf("region %+v, want it in the modal's layer", r)
		}
	}
	if !f.IsInsideAnyLayer(15, 10) || f.IsInsideAnyLayer(0, 0) {
		t.Fatal("IsInsideAnyLayer")
	}
	f.RegisterClickHandlerInLayer(cell.NewRect(0, 0, 1, 1), func(driver.MouseEvent) {}, "x")
	f.RegisterClickHandlerInLayer(cell.NewRect(0, 0, 1, 1), nil, "x")
	if last := f.ClickRegions[len(f.ClickRegions)-1]; last.LayerID != "x" || len(f.ClickRegions) != 4 {
		t.Fatalf("RegisterClickHandlerInLayer: %d regions, last %+v", len(f.ClickRegions), last)
	}
}

// A scroll region moves its offset one step per wheel notch, within 0 and
// its maximum.
func TestScrollRegionFires(t *testing.T) {
	off := 0
	r := ClickRegion{scroll: &off, scrollMax: 2}
	for range 4 {
		r.Fire(driver.MouseEvent{Button: driver.MouseScrollDown}, nil)
	}
	if off != 2 {
		t.Fatalf("offset %d, want the maximum 2", off)
	}
	for range 4 {
		r.Fire(driver.MouseEvent{Button: driver.MouseScrollUp}, nil)
	}
	if off != 0 {
		t.Fatalf("offset %d, want 0", off)
	}
	called := false
	ClickRegion{onClick: func() { called = true }}.Fire(driver.MouseEvent{}, nil)
	if !called {
		t.Fatal("onClick not run")
	}
}

// Hovering in and out of a region is traced, and the trace handed out is a
// copy.
func TestHoverTrace(t *testing.T) {
	f := NewFrame(buffer.NewBuffer(cell.NewRect(0, 0, 20, 5)), NewFocusManager())
	noop := func(*EventContext) {}
	f.RegisterEventRegion(EventRegion{ID: "a", Area: cell.NewRect(0, 0, 5, 1), Phase: TargetPhase, Handler: noop, OnEnter: noop, OnLeave: noop})
	f.DispatchPointerMove(driver.MouseEvent{X: 1, Y: 0})
	f.DispatchPointerMove(driver.MouseEvent{X: 10, Y: 3})
	trace := f.EventTrace()
	if len(trace) != 2 || trace[0] != "a:enter" || trace[1] != "a:leave" {
		t.Fatalf("trace %v", trace)
	}
	trace[0] = "changed"
	if f.EventTrace()[0] != "a:enter" {
		t.Fatal("the trace handed out is the frame's own")
	}
	if e := f.EventTraceEntries(); len(e) != 2 || e[1].Action != "leave" || e[1].RegionID != "a" {
		t.Fatalf("entries %+v", e)
	}
	var nilFrame *Frame
	if nilFrame.EventTrace() != nil || nilFrame.EventTraceEntries() != nil || nilFrame.HoveredRegionID() != "" {
		t.Fatal("a nil frame has a trace")
	}
	f.FocusManager.Register("w")
	f.FocusManager.SetFocused("w")
	if !f.IsFocused("w") || f.IsFocused("v") {
		t.Fatal("IsFocused")
	}
}

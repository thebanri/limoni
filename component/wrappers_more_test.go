package component

import (
	"testing"

	"github.com/thebanri/limoni/core/buffer"
	"github.com/thebanri/limoni/core/cell"
	"github.com/thebanri/limoni/core/driver"
)

// Align draws its child at its own size in each of the nine positions,
// and a child larger than the area is given the area.
func TestAlignDrawsInEveryPosition(t *testing.T) {
	area := cell.NewRect(1, 1, 10, 6)
	hs := []struct {
		h HAlign
		x uint16
	}{{AlignLeft, 1}, {AlignCenter, 4}, {AlignRight, 7}}
	vs := []struct {
		v VAlign
		y uint16
	}{{AlignTop, 1}, {AlignMiddle, 3}, {AlignBottom, 5}}
	for _, h := range hs {
		for _, v := range vs {
			p := &probe{w: 4, h: 2}
			drawInto(Align(p, h.h, v.v), area)
			if want := cell.NewRect(h.x, v.y, 4, 2); p.drawnIn != want {
				t.Errorf("align %d/%d: drawn in %+v, want %+v", h.h, v.v, p.drawnIn, want)
			}
		}
	}
	big := &probe{w: 40, h: 20}
	drawInto(Align(big, AlignRight, AlignBottom), area)
	if big.drawnIn != area {
		t.Fatalf("an oversized child got %+v, want the area", big.drawnIn)
	}
	al := Center(&probe{w: 3, h: 1})
	if w, h := al.SizeHint(area); w != 3 || h != 1 {
		t.Fatalf("align size hint %dx%d", w, h)
	}
	if al.LayoutInfo(area).Flex != 1 {
		t.Fatal("align does not fill its space")
	}
}

// Flex and Fixed only change how a child is laid out: they draw it, size
// it and pass events through as it is.
func TestFlexAndFixedPassThrough(t *testing.T) {
	area := cell.NewRect(0, 0, 10, 4)
	p := &probe{w: 3, h: 2}
	f := Flex(0, p)
	if f.LayoutInfo(area).Flex != 1 {
		t.Fatal("a zero weight is not 1")
	}
	if w, h := f.SizeHint(area); w != 3 || h != 2 {
		t.Fatalf("flex size %dx%d", w, h)
	}
	if !f.(InteractiveComponent).HandleEvent(cell.NewContext(area, cell.Style{}), click(0, 0)) || !p.gotEvent {
		t.Fatal("flex swallowed the event")
	}
	p2 := &probe{w: 3, h: 2}
	fx := Fixed(7, 0, p2)
	if w, h := fx.SizeHint(area); w != 7 || h != 0 {
		t.Fatalf("fixed size %dx%d", w, h)
	}
	li := fx.LayoutInfo(area)
	if li.MinWidth != 7 || li.MaxWidth != 7 || li.MinHeight != 2 || li.Flex != 0 {
		t.Fatalf("fixed layout %+v", li)
	}
	if !fx.(InteractiveComponent).HandleEvent(cell.NewContext(area, cell.Style{}), click(0, 0)) || !p2.gotEvent {
		t.Fatal("fixed swallowed the event")
	}
}

type eventWidget struct {
	got bool
}

func (w *eventWidget) Draw(ctx cell.Context, buf *buffer.Buffer)    {}
func (w *eventWidget) SizeHint(cell.Rect) (uint16, uint16)          { return 5, 1 }
func (w *eventWidget) HandleEvent(cell.Context, *driver.Event) bool { w.got = true; return true }

type plainWidget struct{}

func (plainWidget) Draw(cell.Context, *buffer.Buffer)   {}
func (plainWidget) SizeHint(cell.Rect) (uint16, uint16) { return 2, 2 }

// A widget in a component tree describes itself for the semantic tree,
// fills its space, and gets the clicks that land on it.
func TestWidgetAdapter(t *testing.T) {
	area := cell.NewRect(2, 2, 6, 3)
	w := &eventWidget{}
	c := AsComponent(w)
	if c.LayoutInfo(area) != (LayoutProps{MinWidth: 5, MinHeight: 1, Flex: 1}) {
		t.Fatalf("layout %+v", c.LayoutInfo(area))
	}
	if sw, sh := c.SizeHint(area); sw != 5 || sh != 1 {
		t.Fatalf("size %dx%d", sw, sh)
	}
	var described cell.Rect
	ctx := cell.NewContext(area, cell.Style{})
	ctx.Describe = func(_ any, r cell.Rect) { described = r }
	c.Draw(ctx, buffer.NewBuffer(area))
	if described != area {
		t.Fatalf("described %+v", described)
	}
	ic := c.(InteractiveComponent)
	if ic.HandleEvent(ctx, click(0, 0)) || w.got {
		t.Fatal("a click outside reached the widget")
	}
	if !ic.HandleEvent(ctx, click(3, 3)) || !w.got {
		t.Fatal("a click inside missed the widget")
	}
	if AsComponent(plainWidget{}).(InteractiveComponent).HandleEvent(ctx, click(3, 3)) {
		t.Fatal("a widget without HandleEvent handled a click")
	}
	p := &probe{}
	if AsComponent(p) != Component(p) {
		t.Fatal("a component was wrapped again")
	}
}

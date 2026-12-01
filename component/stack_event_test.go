package component

import (
	"fmt"
	"testing"

	"github.com/thebanri/limoni/core/cell"
	"github.com/thebanri/limoni/core/driver"
)

func click(x, y uint16) *driver.Event {
	return &driver.Event{Type: driver.EventMouse, Mouse: driver.MouseEvent{X: x, Y: y, Button: driver.MouseLeft}}
}

// A click goes to the child drawn under it, for every arrangement a stack
// can make: HandleEvent repeats the layout Draw did, and the two must agree.
func TestStackClickReachesTheChildDrawnThere(t *testing.T) {
	area := cell.NewRect(2, 1, 30, 12)
	justifies := []JustifyContent{JustifyStart, JustifyCenter, JustifyEnd, JustifySpaceBetween, JustifySpaceAround, JustifySpaceEvenly}
	aligns := []AlignItems{AlignItemsStretch, AlignItemsStart, AlignItemsCenter, AlignItemsEnd}
	for _, vertical := range []bool{true, false} {
		for _, j := range justifies {
			for _, a := range aligns {
				name := fmt.Sprintf("vertical=%v/justify=%d/align=%d", vertical, j, a)
				kids := []*probe{{w: 3, h: 2}, {w: 5, h: 3}, {w: 2, h: 1}}
				comps := []Component{kids[0], kids[1], kids[2]}
				var s *StackLayout
				if vertical {
					s = VStack(comps...)
				} else {
					s = HStack(comps...)
				}
				s.WithGap(1).WithJustify(j).WithAlignItems(a)
				drawInto(s, area)
				for i, k := range kids {
					r := k.drawnIn
					if r.Width == 0 || r.Height == 0 {
						t.Fatalf("%s: child %d was not drawn", name, i)
					}
					for _, other := range kids {
						other.gotEvent = false
					}
					ctx := cell.NewContext(area, cell.Style{})
					if !s.HandleEvent(ctx, click(r.X+r.Width-1, r.Y+r.Height-1)) {
						t.Fatalf("%s: click on child %d at %+v not handled", name, i, r)
					}
					for o, other := range kids {
						if other.gotEvent != (o == i) {
							t.Fatalf("%s: click on child %d reached child %d", name, i, o)
						}
					}
				}
			}
		}
	}
}

// A click on the stack's empty space reaches nobody, and a key goes to the
// first child that takes it.
func TestStackEmptySpaceAndKeys(t *testing.T) {
	area := cell.NewRect(0, 0, 20, 10)
	a, b := &probe{w: 4, h: 2}, &probe{w: 4, h: 2}
	s := VStack(a, b).WithAlignItems(AlignItemsStart)
	ctx := cell.NewContext(area, cell.Style{})
	drawInto(s, area)
	if s.HandleEvent(ctx, click(15, 9)) || a.gotEvent || b.gotEvent {
		t.Fatal("a click on empty space was handled")
	}
	if !s.HandleEvent(ctx, &driver.Event{Type: driver.EventKey, Key: driver.KeyEvent{Type: driver.KeyEnter}}) || !a.gotEvent || b.gotEvent {
		t.Fatalf("key: a=%v b=%v, want the first child only", a.gotEvent, b.gotEvent)
	}
	if VStack().HandleEvent(ctx, click(0, 0)) {
		t.Fatal("an empty stack handled a click")
	}
	ctx.Area.Width = 0
	if s.HandleEvent(ctx, click(0, 0)) {
		t.Fatal("a stack with no area handled a click")
	}
}

// Align places its child and only passes on clicks that land on it.
func TestAlignPassesClicksOnTheChildOnly(t *testing.T) {
	area := cell.NewRect(0, 0, 20, 10)
	cases := []struct {
		h    HAlign
		v    VAlign
		want cell.Rect
	}{
		{AlignLeft, AlignTop, cell.NewRect(0, 0, 4, 2)},
		{AlignCenter, AlignMiddle, cell.NewRect(8, 4, 4, 2)},
		{AlignRight, AlignBottom, cell.NewRect(16, 8, 4, 2)},
	}
	for _, c := range cases {
		p := &probe{w: 4, h: 2}
		al := Align(p, c.h, c.v)
		ctx := cell.NewContext(area, cell.Style{})
		if !al.(InteractiveComponent).HandleEvent(ctx, click(c.want.X+3, c.want.Y+1)) || !p.gotEvent {
			t.Errorf("align %d/%d: click on the child at %+v missed", c.h, c.v, c.want)
		}
		p.gotEvent = false
		miss := click(c.want.X+4, c.want.Y)
		if c.want.X+4 >= 20 {
			miss = click(0, 0)
		}
		if al.(InteractiveComponent).HandleEvent(ctx, miss) || p.gotEvent {
			t.Errorf("align %d/%d: click beside the child reached it", c.h, c.v)
		}
	}
}

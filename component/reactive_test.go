package component

import (
	"testing"

	"github.com/thebanri/limoni/core/buffer"
	"github.com/thebanri/limoni/core/cell"
	"github.com/thebanri/limoni/core/driver"
)

func rowAt(buf *buffer.Buffer, y uint16) string {
	s := []rune{}
	for x := buf.Area.X; x < buf.Area.X+buf.Area.Width; x++ {
		c := buf.Get(x, y).Content
		if c == 0 || c == cell.RuneContinuation {
			if c == 0 {
				s = append(s, ' ')
			}
			continue
		}
		s = append(s, c)
	}
	return string(s)
}

// TextRef reads its string on every frame, measures every line, and clips
// what does not fit, wide characters whole.
func TestTextRefFollowsItsString(t *testing.T) {
	status := "ab\n日本x"
	c := TextRef(&status)
	if w, h := c.SizeHint(cell.NewRect(0, 0, 10, 10)); w != 5 || h != 2 {
		t.Fatalf("size %dx%d, want 5x2", w, h)
	}
	buf := drawInto(c, cell.NewRect(0, 0, 3, 1))
	if got := rowAt(buf, 0); got != "ab " {
		t.Fatalf("one row of three: %q", got)
	}
	buf = drawInto(c, cell.NewRect(0, 0, 3, 2))
	if got := rowAt(buf, 1); got != "日 " {
		t.Fatalf("a wide character that does not fit was cut: %q", got)
	}
	status = "new"
	if got := rowAt(drawInto(c, cell.NewRect(0, 0, 4, 1)), 0); got != "new " {
		t.Fatalf("after the change: %q", got)
	}
	status = ""
	if w, h := c.SizeHint(cell.NewRect(0, 0, 10, 10)); w != 0 || h != 0 {
		t.Fatalf("empty: %dx%d", w, h)
	}
	if TextRef(nil).LayoutInfo(cell.NewRect(0, 0, 5, 5)) != (LayoutProps{}) {
		t.Fatal("a nil pointer has a size")
	}
	if TextFn(nil).(InteractiveComponent).HandleEvent(cell.Context{}, click(0, 0)) {
		t.Fatal("text handled a click")
	}
}

// Text is drawn in its own style over the parent's, and draws nothing
// above the frame when it has no allocation.
func TestTextFnStyleAndAllocation(t *testing.T) {
	st := cell.Style{Fg: cell.NewColorANSI(4)}
	c := TextFn(func() string { return "hi\nthere" }, st)
	buf := drawInto(c, cell.NewRect(0, 0, 5, 2))
	if buf.Get(0, 0).Style.Fg != st.Fg || rowAt(buf, 1) != "there" {
		t.Fatalf("style %+v row %q", buf.Get(0, 0).Style.Fg, rowAt(buf, 1))
	}
	area := cell.NewRect(0, 0, 5, 2)
	buf = buffer.NewBuffer(area)
	ctx := cell.NewContext(area, cell.Style{})
	if n := testing.AllocsPerRun(100, func() { c.Draw(ctx, buf); c.LayoutInfo(area) }); n != 0 {
		t.Fatalf("TextFn allocates %.0f times a frame", n)
	}
}

// Dynamic resolves its child on every call and stands in for it entirely;
// a missing supplier or child is empty.
func TestDynamicStandsInForItsChild(t *testing.T) {
	p := &probe{w: 3, h: 2}
	var current Component = p
	d := Dynamic(func() Component { return current })
	area := cell.NewRect(0, 0, 10, 5)
	if w, h := d.SizeHint(area); w != 3 || h != 2 {
		t.Fatalf("size %dx%d", w, h)
	}
	if d.LayoutInfo(area).MinWidth != 3 {
		t.Fatal("layout not the child's")
	}
	drawInto(d, area)
	if p.drawnIn != area {
		t.Fatalf("child drawn in %+v", p.drawnIn)
	}
	if !d.(InteractiveComponent).HandleEvent(cell.NewContext(area, cell.Style{}), &driver.Event{Type: driver.EventKey}) || !p.gotEvent {
		t.Fatal("the event did not reach the child")
	}
	current = nil
	if w, h := d.SizeHint(area); w != 0 || h != 0 {
		t.Fatalf("nil child: %dx%d", w, h)
	}
	if w, h := Dynamic(nil).SizeHint(area); w != 0 || h != 0 {
		t.Fatalf("nil supplier: %dx%d", w, h)
	}
}

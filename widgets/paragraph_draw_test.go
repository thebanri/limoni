package widgets

import (
	"testing"

	"github.com/thebanri/limoni/core/buffer"
	"github.com/thebanri/limoni/core/cell"
)

// A Paragraph with an ID takes part in focus: it registers itself, a click
// focuses it (as data when the frame can take it, by closure otherwise), and
// its focused style is applied when it has focus.
func TestParagraphFocusAndClick(t *testing.T) {
	area := cell.NewRect(0, 0, 10, 2)
	p := NewParagraph("hi").WithID("p").WithFocusedStyle(cell.Style{Fg: cell.NewColorANSI(5)})

	var registered string
	var action cell.ClickAction
	ctx := cell.NewContext(area, cell.Style{})
	ctx.RegisterFocus = func(id string) { registered = id }
	ctx.RegisterClickAction = func(_ cell.Rect, a cell.ClickAction) { action = a }
	ctx.FocusedID = "p"
	buf := buffer.NewBuffer(area)
	p.Draw(ctx, buf)
	if registered != "p" || action.Focus != "p" {
		t.Fatalf("registered %q, click action %+v", registered, action)
	}
	if buf.Get(0, 0).Style.Fg != cell.NewColorANSI(5) {
		t.Fatal("the focused style was not applied")
	}

	var handler func()
	var focused string
	ctx = cell.NewContext(area, cell.Style{})
	ctx.RegisterClick = func(_ cell.Rect, h func()) { handler = h }
	ctx.SetFocus = func(id string) { focused = id }
	p.Draw(ctx, buffer.NewBuffer(area))
	if handler == nil {
		t.Fatal("no click handler registered")
	}
	handler()
	if focused != "p" {
		t.Fatalf("click focused %q", focused)
	}
}

// A background colour fills the rest of each line and the rows below the
// text, so a Paragraph paints its whole area.
func TestParagraphFillsItsBackground(t *testing.T) {
	area := cell.NewRect(0, 0, 6, 3)
	bg := cell.NewColorRGB(10, 20, 30)
	buf := buffer.NewBuffer(area)
	buf.SetString(0, 2, "zzzzzz", cell.Style{})
	NewParagraph("ab").WithStyle(cell.Style{Bg: bg}).Draw(cell.NewContext(area, cell.Style{}), buf)
	for y := uint16(0); y < 3; y++ {
		for x := uint16(0); x < 6; x++ {
			c := buf.Get(x, y)
			if c.Style.Bg != bg {
				t.Fatalf("(%d,%d) background %+v, want the paragraph's", x, y, c.Style.Bg)
			}
			if y > 0 && c.Content != ' ' {
				t.Fatalf("(%d,%d) = %q, want blank", x, y, c.Content)
			}
		}
	}
	// The parent's background counts when the paragraph has none.
	buf = buffer.NewBuffer(area)
	NewParagraph("ab").Draw(cell.NewContext(area, cell.Style{Bg: bg}), buf)
	if buf.Get(5, 2).Style.Bg != bg {
		t.Fatal("the parent's background did not fill the area")
	}
	// Lines past the area's height are not drawn.
	buf = buffer.NewBuffer(cell.NewRect(0, 0, 6, 3))
	NewParagraph("1\n2\n3\n4").Draw(cell.NewContext(cell.NewRect(0, 0, 6, 2), cell.Style{}), buf)
	if buf.Get(0, 2).Content == '3' {
		t.Fatal("a line was drawn below the area")
	}
}

// SizeHint measures the wrapped text at the width it is offered, capped at
// the area; the cache of two widths gives the same answer when they alternate.
func TestParagraphSizeHint(t *testing.T) {
	p := NewParagraph("one two three")
	for range 2 {
		if w, h := p.SizeHint(cell.NewRect(0, 0, 8, 10)); w != 7 || h != 2 {
			t.Fatalf("at 8 columns: %dx%d, want 7x2", w, h)
		}
		if w, h := p.SizeHint(cell.NewRect(0, 0, 40, 10)); w != 13 || h != 1 {
			t.Fatalf("at 40 columns: %dx%d, want 13x1", w, h)
		}
	}
	if w, h := p.SizeHint(cell.NewRect(0, 0, 4, 1)); w > 4 || h != 1 {
		t.Fatalf("capped: %dx%d", w, h)
	}
	if w, h := NewParagraph("").SizeHint(cell.NewRect(0, 0, 4, 4)); w != 0 || h != 0 {
		t.Fatalf("empty: %dx%d", w, h)
	}
	m := NewParagraph("a\nbcd").WithWrap(false).Measure(cell.NewRect(0, 0, 10, 5))
	if m.IdealWidth != 3 || m.IdealHeight != 2 || m.MaxWidth != 10 {
		t.Fatalf("measure = %+v", m)
	}
}

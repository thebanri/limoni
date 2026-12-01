package widgets

import (
	"fmt"
	"testing"

	"github.com/thebanri/limoni/core/buffer"
	"github.com/thebanri/limoni/core/cell"
	"github.com/thebanri/limoni/core/driver"
)

type numbered struct{ n int }

func (p numbered) Len() int            { return p.n }
func (p numbered) ItemAt(i int) string { return fmt.Sprintf("item %d", i) }
func (p numbered) StyleAt(i int) cell.Style {
	if i%2 == 1 {
		return cell.Style{Fg: cell.NewColorANSI(8)}
	}
	return cell.Style{}
}

// A provider supplies the rows and, as a ListStyler, their styles; the
// selection is marked and kept in view, the scrollbar takes the last column
// with its thumb where the offset is, and the theme colours the list.
func TestListProviderScrollbarAndTheme(t *testing.T) {
	area := cell.NewRect(0, 0, 12, 4)
	st := &ListState{Selected: 9}
	l := (&List{}).WithProvider(numbered{20}).WithState(st).WithScrollbar(true).
		WithHighlightSymbol("> ").WithSelectedStyle(cell.Style{Fg: cell.NewColorANSI(3)})
	ctx := cell.NewContext(area, cell.Style{})
	ctx.ThemeStyle = func(role string) cell.Style {
		switch role {
		case "surface":
			return cell.Style{Bg: cell.NewColorANSI(4)}
		case "focus":
			return cell.Style{Fg: cell.NewColorANSI(5)}
		}
		return cell.Style{}
	}
	buf := buffer.NewBuffer(area)
	l.Draw(ctx, buf)
	if st.Offset != 6 {
		t.Fatalf("offset %d, want 6: the selection on the last row", st.Offset)
	}
	if got := screenRows(buf)[3]; got != "> item 9   ░" {
		t.Fatalf("selected row %q", got)
	}
	if buf.Get(0, 3).Style.Fg != cell.NewColorANSI(3) {
		t.Fatal("the selected style is missing")
	}
	if buf.Get(0, 1).Style.Fg != cell.NewColorANSI(8) {
		t.Fatalf("row 7 (odd) not styled by the provider: %+v", buf.Get(0, 1).Style)
	}
	if buf.Get(5, 0).Style.Bg != cell.NewColorANSI(4) {
		t.Fatal("the theme's surface is not the background")
	}
	// 4 rows of 20: a one-row thumb at 6*(4-1)/16 = 1.
	for y := uint16(0); y < 4; y++ {
		want := '░'
		if y == 1 {
			want = '█'
		}
		if got := buf.Get(11, y).Content; got != want {
			t.Fatalf("scrollbar row %d = %q, want %q", y, got, want)
		}
	}
	if buf.Get(11, 1).Style.Fg != cell.NewColorANSI(5) {
		t.Fatal("the thumb is not in the theme's focus colour")
	}
	if w, h := l.SizeHint(cell.NewRect(0, 0, 40, 4)); w != 10 || h != 4 {
		t.Fatalf("size hint %dx%d", w, h)
	}
}

// Without the frame's data-only hooks, the list registers closures: the
// wheel scrolls within bounds and a click selects the row and focuses the
// list. Rows below the items take the parent's background.
func TestListClosureFallbacks(t *testing.T) {
	area := cell.NewRect(0, 0, 10, 3)
	st := &ListState{Selected: 0}
	l := (&List{ID: "l"}).WithItems("a", "b", "c", "d", "e").WithState(st)
	ctx := cell.NewContext(area, cell.Style{})
	var wheel func(driver.MouseEvent)
	var clicks []func()
	var focused string
	ctx.RegisterMouse = func(_ cell.Rect, h func(driver.MouseEvent)) { wheel = h }
	ctx.RegisterClick = func(_ cell.Rect, h func()) { clicks = append(clicks, h) }
	ctx.SetFocus = func(id string) { focused = id }
	l.Draw(ctx, buffer.NewBuffer(area))
	for range 5 {
		wheel(driver.MouseEvent{Button: driver.MouseScrollDown})
	}
	if st.Offset != 2 {
		t.Fatalf("offset after scrolling down = %d, want 2 (the most)", st.Offset)
	}
	for range 5 {
		wheel(driver.MouseEvent{Button: driver.MouseScrollUp})
	}
	if st.Offset != 0 {
		t.Fatalf("offset after scrolling up = %d", st.Offset)
	}
	clicks[2]()
	if st.Selected != 2 || focused != "l" {
		t.Fatalf("click: selected %d focused %q", st.Selected, focused)
	}

	short := (&List{}).WithItems("x")
	bg := cell.NewColorRGB(1, 2, 3)
	buf := buffer.NewBuffer(area)
	short.Draw(cell.NewContext(area, cell.Style{Bg: bg}), buf)
	if buf.Get(4, 2).Style.Bg != bg {
		t.Fatal("an empty row did not take the parent's background")
	}
	if w, h := (&List{}).SizeHint(area); w != 0 || h != 0 {
		t.Fatalf("empty list size %dx%d", w, h)
	}
}

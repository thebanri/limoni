package widgets

import (
	"strings"
	"testing"

	"github.com/thebanri/limoni/core/buffer"
	"github.com/thebanri/limoni/core/cell"
)

func screenRows(buf *buffer.Buffer) []string {
	rows := make([]string, buf.Area.Height)
	for y := range rows {
		var b strings.Builder
		for x := uint16(0); x < buf.Area.Width; x++ {
			c := buf.Get(x, uint16(y)).Content
			if c == 0 {
				c = ' '
			}
			b.WriteRune(c)
		}
		rows[y] = b.String()
	}
	return rows
}

func fourColumnTable(st *TableState) *Table {
	fixed := TableConstraint{Type: ConstraintFixed, Value: 4}
	return NewTable().WithHeaders("H0", "H1", "H2", "H3").
		WithRow("a0", "b0", "c0", "d0").WithRow("a1", "b1", "c1", "d1").
		WithConstraints(fixed, fixed, fixed, fixed).
		WithStickyColumns(1).WithState(st)
}

// A sticky column stays put while the others scroll under it, and keeps
// the grid line on its right: that separator is part of the sticky width,
// and was clipped away with the scrolling columns (every row, the header
// rule's junction and the resize handle).
func TestTableStickyColumnKeepsItsSeparator(t *testing.T) {
	area := cell.NewRect(0, 0, 14, 4)
	for _, c := range []struct {
		offset int
		want   []string
	}{
		{0, []string{"H0  │H1  │H2  ", "────┼────┼────", "a0  │b0  │c0  ", "a1  │b1  │c1  "}},
		{5, []string{"H0  │H2  │H3  ", "────┼────┼────", "a0  │c0  │d0  ", "a1  │c1  │d1  "}},
	} {
		st := NewTableState()
		st.HorizontalOffset = c.offset
		buf := buffer.NewBuffer(area)
		fourColumnTable(st).Draw(cell.NewContext(area, cell.Style{}), buf)
		got := screenRows(buf)
		for i := range c.want {
			if got[i] != c.want[i] {
				t.Fatalf("offset %d:\n%s\nwant\n%s", c.offset, strings.Join(got, "\n"), strings.Join(c.want, "\n"))
			}
		}
	}
	var nilState *TableState
	nilState.ScrollHorizontal(3) // must not panic
	st := NewTableState()
	st.ScrollHorizontal(-4)
	if st.HorizontalOffset != 0 {
		t.Fatalf("scrolled left of zero: %d", st.HorizontalOffset)
	}
}

// The scrollbar takes the last column, and its thumb sits where the offset
// puts it in the rows.
func TestTableScrollbarThumbFollowsTheOffset(t *testing.T) {
	area := cell.NewRect(0, 0, 20, 6)
	tb := NewTable().WithHeaders("n").WithScrollbar(true)
	for i := 0; i < 20; i++ {
		tb.WithRow(strings.Repeat("x", i%5+1))
	}
	st := NewTableState()
	tb.WithState(st)
	st.Offset = 10
	buf := buffer.NewBuffer(area)
	tb.Draw(cell.NewContext(area, cell.Style{}), buf)
	// 4 visible rows of 20, a 6-row bar: a one-cell thumb at 10*(6-1)/16 = 3.
	for y := uint16(0); y < 6; y++ {
		want := '░'
		if y == 3 {
			want = '█'
		}
		if got := buf.Get(19, y).Content; got != want {
			t.Fatalf("scrollbar row %d = %q, want %q", y, got, want)
		}
	}
	if st.Offset != 10 {
		t.Fatalf("drawing moved the offset to %d", st.Offset)
	}
}

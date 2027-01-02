package buffer

import (
	"github.com/thebanri/limoni/core/cell"
)

// An application draws every row of every frame, and most rows say what they
// said the frame before. Splitting their text into grapheme clusters again
// was most of the cost of a frame in which one letter changed. textMemo keeps
// the cells a string came out as, so that the same string at the same place,
// on cells nothing else was drawn on, is one copy.
//
// It holds one screen of cells and as much text: a string drawn at column x
// of row y keeps both at that place. Text written over by another string's no
// longer compares equal; cells written over are dropped (fill).
type textMemo struct {
	width int // columns of a row
	slots []memoSlot
	cells []cell.Cell
	text  []byte // memoBytes per cell
}

// memoSlot is a string kept: what was asked for, and what came out.
type memoSlot struct {
	style  cell.Style
	x      uint16
	limit  uint16 // the column it was cut at
	n      uint16 // bytes of text; 0 for an empty slot
	cols   uint16 // columns it took
	filled bool   // its cells are kept too: done when it is seen a second time
}

const (
	memoSlots = 4  // strings kept per row, by the quarter they start in
	memoBytes = 4  // bytes of text kept per column
	memoMin   = 16 // shorter strings are as fast to draw again
)

// slot finds where s, drawn from x on row y, is kept, and whether it is what
// is there already. It returns nil for a string that is not worth keeping or
// does not fit, and allocates only after the buffer has grown.
func (b *Buffer) slot(x, y uint16, s string, style cell.Style, limit uint16) (*memoSlot, bool) {
	m, width := &b.memo, int(b.Area.Width)
	if len(s) < memoMin || len(s) > (width-int(x))*memoBytes {
		return nil, false
	}
	if rows := int(b.Area.Height); m.width != width || len(m.slots) != rows*memoSlots {
		m.width = width
		m.slots = grown(m.slots, rows*memoSlots)
		m.cells = grown(m.cells, rows*width)
		m.text = grown(m.text, rows*width*memoBytes)
		clear(m.slots)
	}
	row := m.slots[int(y)*memoSlots:][:memoSlots]
	sl := &row[int(x)*memoSlots/width]
	at := (int(y)*width + int(x)) * memoBytes
	if sl.x == x && sl.limit == limit && sl.style == style && int(sl.n) == len(s) && string(m.text[at:at+len(s)]) == s {
		return sl, true
	}
	copy(m.text[at:], s)
	*sl = memoSlot{style: style, x: x, limit: limit, n: uint16(len(s))}
	return sl, false
}

// fill keeps the cells the string of sl has just been drawn as.
func (b *Buffer) fill(sl *memoSlot, y, cols uint16) {
	m := &b.memo
	row := m.slots[int(y)*memoSlots:][:memoSlots]
	for i := range row {
		if o := &row[i]; int(o.x) < int(sl.x)+int(cols) && int(sl.x) < int(o.x)+int(o.cols) {
			*o = memoSlot{}
		}
	}
	at := int(y)*m.width + int(sl.x)
	copy(m.cells[at:at+int(cols)], b.Content[at:])
	sl.cols, sl.filled = cols, true
}

// blankTo is the column up to which row y is blank from x on, looking no
// further than end: end or x, as the cells are compared in one go.
func (b *Buffer) blankTo(x, y, end uint16) uint16 {
	if end <= x || int(end-x) > len(b.blank) {
		return x
	}
	at := int(y)*int(b.Area.Width) + int(x)
	if !rowsEqual(b.Content[at:at+int(end-x)], b.blank[:end-x]) {
		return x
	}
	return end
}

// setBlank keeps a row of cleared cells to compare with and copy from.
func (b *Buffer) setBlank() {
	w := int(b.Area.Width)
	for len(b.blank) < w {
		b.blank = append(b.blank, cell.Cell{Content: ' '})
	}
}

func grown[T any](s []T, n int) []T {
	if cap(s) < n {
		return make([]T, n)
	}
	return s[:n]
}

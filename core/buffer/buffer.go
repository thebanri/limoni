package buffer

import (
	"unicode/utf8"

	"github.com/thebanri/limoni/core/cell"
)

// Buffer represents the cellular grid of the terminal screen.
// Using a 1D flat slice (`[]cell.Cell`) instead of a 2D slice minimizes memory fragmentation and cache misses.
type Buffer struct {
	Area       cell.Rect             // Bounding box dimensions of the buffer
	Content    []cell.Cell           // Contiguous slice of cells in memory
	IsDirty    bool                  // Indicates whether the buffer has modified content
	StyleCache map[cell.Style][]byte // Cache for ANSI style transition escape sequences

	// scroll is the scratch space of the scroll search, used on the front
	// buffer only.
	scroll scrollScratch

	// clean indicates whether all cells are in the default (space + zero style) state.
	// This flag lets Clear() avoid scanning the entire cell array during empty frame passes.
	clean bool

	// clip limits writes to a rectangle while clipOn is set (SetClip, Frame.BeginArea).
	clip   cell.Rect
	clipOn bool

	blank []cell.Cell // a cleared row (setBlank)
	memo  textMemo    // what SetStringWithin drew
}

// NewBuffer creates a new Buffer with the specified dimensions.
func NewBuffer(area cell.Rect) *Buffer {
	needed := int(area.Width) * int(area.Height)
	content := make([]cell.Cell, needed)
	b := &Buffer{
		Area:       area,
		Content:    content,
		IsDirty:    true,
		StyleCache: make(map[cell.Style][]byte),
	}
	b.setBlank()
	b.Clear()
	return b
}

// NewEmptyBuffer creates an empty (0x0) Buffer.
func NewEmptyBuffer() *Buffer {
	return NewBuffer(cell.Rect{})
}

// Clear resets all cells in the buffer to the default state (space character, default style).
func (b *Buffer) Clear() {
	if b.clean {
		return
	}
	blank := cell.Cell{Content: ' '}
	for i := range b.Content {
		if b.Content[i] == blank {
			continue
		}
		// Everything before i is already blank. Double that prefix with
		// each copy instead of testing and resetting every remaining cell.
		b.Content[i] = blank
		for n := i + 1; n < len(b.Content); {
			n += copy(b.Content[n:], b.Content[:n])
		}
		b.IsDirty = true
		break
	}
	b.clean = true
}

// Invalidate marks the buffer content as modified externally.
// Callers directly manipulating the Content slice should call Invalidate to ensure proper buffer diffing.
func (b *Buffer) Invalidate() {
	b.clean = false
	b.IsDirty = true
}

// Resize resizes the buffer area.
// Zero-Allocation Optimization: If the existing slice capacity is sufficient,
// re-slices without allocating new heap memory.
func (b *Buffer) Resize(area cell.Rect) {
	b.Area = area
	b.clipOn = false
	needed := int(area.Width) * int(area.Height)
	if cap(b.Content) >= needed {
		b.Content = b.Content[:needed]
	} else {
		b.Content = make([]cell.Cell, needed)
	}
	b.IsDirty = true
	b.clean = false
	b.Clear()
}

// SetClip limits every write (SetCell, SetString, Get…) to r, cut to the
// buffer, until ClearClip. Reads through CellAt are not limited. A wide
// character that would cross the clip's right edge is not drawn, as at the
// buffer's own edge.
func (b *Buffer) SetClip(r cell.Rect) {
	b.clip = r.Intersection(cell.Rect{Width: b.Area.Width, Height: b.Area.Height})
	b.clipOn = true
}

// ClearClip lets writes reach the whole buffer again.
func (b *Buffer) ClearClip() { b.clipOn = false }

// Clip returns the rectangle writes are limited to: the whole buffer when no
// clip is set.
func (b *Buffer) Clip() cell.Rect {
	if b.clipOn {
		return b.clip
	}
	return cell.Rect{Width: b.Area.Width, Height: b.Area.Height}
}

// writable reports whether a write may touch (x, y).
func (b *Buffer) writable(x, y uint16) bool {
	if x >= b.Area.Width || y >= b.Area.Height {
		return false
	}
	return !b.clipOn || b.clip.Contains(x, y)
}

// right returns the column writes stop at.
func (b *Buffer) right() uint16 {
	if b.clipOn {
		return b.clip.X + b.clip.Width
	}
	return b.Area.Width
}

// Get returns a direct mutable pointer to the cell at the specified coordinates.
// Calling Get marks the buffer as dirty and non-clean, ensuring subsequent diff passes
// do not skip mutations performed through the returned pointer.
// Returns nil if coordinates are out of bounds or outside the clip.
func (b *Buffer) Get(x, y uint16) *cell.Cell {
	if !b.writable(x, y) {
		return nil
	}
	b.clean = false
	b.IsDirty = true
	return &b.Content[b.index(x, y)]
}

// CellAt returns a copy of the cell at the specified coordinates without modifying the buffer's dirty state.
// If coordinates are out of bounds, it returns a zero Cell.
func (b *Buffer) CellAt(x, y uint16) cell.Cell {
	i := b.index(x, y)
	if i < 0 {
		return cell.Cell{}
	}
	return b.Content[i]
}

// clearOrphanWideAround cleans up broken/dangling wide characters or continuation cells
// around (x, y) when overwriting a cell.
func (b *Buffer) clearOrphanWideAround(x, y uint16, newWidth int) {
	idx := int(y)*int(b.Area.Width) + int(x)

	// 1. If cell at (x, y) is currently a continuation cell, the character to its left
	// was a 2-width character whose right half is being replaced. Clear that left character.
	if b.Content[idx].Content == cell.RuneContinuation && x > 0 {
		leftIdx := idx - 1
		b.Content[leftIdx].Content = ' '
		b.Content[leftIdx].Style = cell.Style{}
		b.IsDirty = true
		b.clean = false
	}

	// 2. If cell at (x, y) is currently a 2-width character, and we're writing a 1-width character,
	// the continuation cell to its right is now an orphan. Clear that right cell.
	if newWidth == 1 && cell.RuneWidth(b.Content[idx].Content) == 2 && x+1 < b.Area.Width {
		rightIdx := idx + 1
		b.Content[rightIdx].Content = ' '
		b.Content[rightIdx].Style = cell.Style{}
		b.IsDirty = true
		b.clean = false
	}

	// 3. If we are writing a 2-width character, it will occupy (x, y) and (x+1, y).
	// If (x+1, y) was previously a 2-width character, its right half at (x+2, y) is now an orphan. Clear it.
	if newWidth == 2 && x+2 < b.Area.Width {
		rightIdx := idx + 1
		if cell.RuneWidth(b.Content[rightIdx].Content) == 2 {
			b.Content[idx+2].Content = ' '
			b.Content[idx+2].Style = cell.Style{}
			b.IsDirty = true
			b.clean = false
		}
	}
}

// setContinuation writes the right half of a wide character at (x, y). A
// widget copying rows of cells writes it right after the wide character,
// which SetCell already paired with one; treating it as an ordinary narrow
// cell made the buffer think the wide character's right half was being
// overwritten, and it blanked the character. With no wide character to its
// left it has nothing to continue, and a space is written instead.
func (b *Buffer) setContinuation(x, y uint16, style cell.Style) {
	idx := int(y)*int(b.Area.Width) + int(x)
	if x == 0 || cell.RuneWidth(b.Content[idx-1].Content) != 2 {
		b.clearOrphanWideAround(x, y, 1)
		if next := (cell.Cell{Content: ' ', Style: style}); b.Content[idx] != next {
			b.Content[idx] = next
			b.IsDirty, b.clean = true, false
		}
		return
	}
	if next := (cell.Cell{Content: cell.RuneContinuation, Style: style}); b.Content[idx] != next {
		b.Content[idx] = next
		b.IsDirty, b.clean = true, false
	}
}

// SetCell writes a cell at the specified coordinate.
// If the style's background is ColorDefault (unstyled), it preserves the cell's existing background color.
func (b *Buffer) SetCell(x, y uint16, c cell.Cell) {
	if !b.writable(x, y) {
		return
	}
	if c.Content == cell.RuneContinuation {
		c.Style = b.Content[int(y)*int(b.Area.Width)+int(x)].Style.Merge(c.Style)
		b.setContinuation(x, y, c.Style)
		return
	}
	w := cell.RuneWidth(c.Content)
	if w == 0 {
		return
	}
	if w == 2 && x+1 >= b.right() {
		return
	}

	b.clearOrphanWideAround(x, y, w)

	idx := int(y)*int(b.Area.Width) + int(x)
	mergedStyle := b.Content[idx].Style.Merge(c.Style)
	mergedCell := cell.Cell{
		Content: c.Content,
		Style:   mergedStyle,
	}
	if b.Content[idx] != mergedCell {
		b.Content[idx] = mergedCell
		b.IsDirty = true
		b.clean = false
	}

	if w == 2 && x+1 < b.Area.Width {
		contIdx := idx + 1
		if b.Content[contIdx].Content != cell.RuneContinuation || b.Content[contIdx].Style != mergedStyle {
			b.Content[contIdx].Content = cell.RuneContinuation
			b.Content[contIdx].Style = mergedStyle
			b.IsDirty = true
			b.clean = false
		}
	}
}

// SetCellDirect writes a cell at the specified coordinate without style merging (exact overwrite).
func (b *Buffer) SetCellDirect(x, y uint16, c cell.Cell) {
	if !b.writable(x, y) {
		return
	}
	if c.Content == cell.RuneContinuation {
		b.setContinuation(x, y, c.Style)
		return
	}
	w := cell.RuneWidth(c.Content)
	if w == 0 {
		return
	}
	if w == 2 && x+1 >= b.right() {
		return
	}

	b.clearOrphanWideAround(x, y, w)

	idx := int(y)*int(b.Area.Width) + int(x)
	if b.Content[idx] != c {
		b.Content[idx] = c
		b.IsDirty = true
		b.clean = false
	}

	if w == 2 && x+1 < b.Area.Width {
		contIdx := idx + 1
		if b.Content[contIdx].Content != cell.RuneContinuation || b.Content[contIdx].Style != c.Style {
			b.Content[contIdx].Content = cell.RuneContinuation
			b.Content[contIdx].Style = c.Style
			b.IsDirty = true
			b.clean = false
		}
	}
}

// A printable ASCII byte followed by a non-ASCII byte can start a
// cluster, such as an e with a combining accent. Leave it to NextCluster.
func singleASCII(s string, i int) bool {
	return s[i] >= ' ' && s[i] < 0x7f && (i+1 == len(s) || s[i+1] < utf8.RuneSelf)
}

// writeASCII handles the prefix we can draw without merging styles or
// repairing wide characters. Check the actual cells: another widget may
// have drawn here since the last frame.
func writeASCII(row []cell.Cell, s string, style cell.Style) (int, bool) {
	style = (cell.Style{}).Merge(style)
	changed := false
	n := min(len(row), len(s))
	for i, old := range row[:n] {
		if !singleASCII(s, i) {
			return i, changed
		}
		next := cell.Cell{Content: rune(s[i]), Style: style}
		if old == next {
			continue
		}
		if old != (cell.Cell{Content: ' '}) {
			return i, changed
		}
		row[i] = next
		changed = true
	}
	return n, changed
}

// SetStringWithin writes a string starting at the specified coordinate with the given style,
// strictly clipping text within maxWidth columns and buffer boundaries.
// It returns the number of columns actually written.
func (b *Buffer) SetStringWithin(x, y uint16, s string, style cell.Style, maxWidth uint16) uint16 {
	if y >= b.Area.Height || x >= b.Area.Width || maxWidth == 0 {
		return 0
	}
	clip := b.Clip()
	if y < clip.Y || y >= clip.Y+clip.Height {
		return 0
	}

	// Clamp before adding so a generous maxWidth cannot wrap past zero.
	limitX := clip.X + clip.Width
	if x < limitX && maxWidth < limitX-x {
		limitX = x + maxWidth
	}

	start := int(y) * int(b.Area.Width)
	row := b.Content[start : start+int(b.Area.Width)]
	currX := x
	input := s
	// On blank cells — after Clear, all there is under most text — there is
	// nothing to merge with and no wide character to cut in half, and a
	// string drawn here before is copied. No string is wider than its bytes.
	blankTo := x
	var kept *memoSlot
	if x >= clip.X && x < limitX {
		if len(s) >= memoMin && row[x] == (cell.Cell{Content: ' '}) {
			blankTo = b.blankTo(x, y, uint16(min(int(limitX), int(x)+len(s))))
		}
		if blankTo > x {
			if sl, same := b.slot(x, y, s, style, limitX); same && sl.filled {
				copy(row[x:x+sl.cols], b.memo.cells[start+int(x):])
				b.IsDirty, b.clean = true, false
				return sl.cols
			} else if same {
				kept = sl
			}
		}
		n, changed := writeASCII(row[x:limitX], s, style)
		if changed {
			b.IsDirty, b.clean = true, false
		}
		currX += uint16(n)
		input = input[n:]
	}
	onBlank := cell.Style{}.Merge(style)
	for len(input) > 0 && currX < limitX {
		var (
			content rune
			w       int
		)
		if singleASCII(input, 0) {
			content, w = rune(input[0]), 1
			input = input[1:]
		} else {
			// One grapheme cluster per cell, so "é" written as e plus a
			// combining accent keeps its accent and a flag is one glyph, not
			// two letters. Walking runes dropped the accent and split the flag.
			cluster, cw, rest := cell.NextCluster(input)
			input = rest
			if cw == 0 {
				continue // Controls and stray zero-width code points take no cell.
			}
			content, w = cell.ClusterContent(cluster, cw), cw
		}
		if uint16(w) > limitX-currX {
			break // Prevent clipping overflow beyond maxWidth
		}
		if currX < clip.X {
			currX += uint16(w) // left of the clip: counted, not drawn
			continue
		}

		if currX+uint16(w) <= blankTo {
			row[currX] = cell.Cell{Content: content, Style: onBlank}
			if w == 2 {
				row[currX+1] = cell.Cell{Content: cell.RuneContinuation, Style: onBlank}
			}
			b.IsDirty, b.clean = true, false
			currX += uint16(w)
			continue
		}

		// A one-column write over ASCII cannot leave half a wide cell.
		if w != 1 || uint32(row[currX].Content) >= utf8.RuneSelf {
			b.clearOrphanWideAround(currX, y, w)
		}

		merged := row[currX].Style.Merge(style)
		if row[currX].Content != content || row[currX].Style != merged {
			row[currX].Content = content
			row[currX].Style = merged
			b.IsDirty = true
			b.clean = false
		}

		if w == 2 {
			if row[currX+1].Content != cell.RuneContinuation || row[currX+1].Style != merged {
				row[currX+1].Content = cell.RuneContinuation
				row[currX+1].Style = merged
				b.IsDirty = true
				b.clean = false
			}
		}

		currX += uint16(w)
	}
	if kept != nil && currX <= blankTo {
		b.fill(kept, y, currX-x)
	}
	return currX - x
}

// SetString writes a string starting at the specified coordinate with the given style.
// It returns the number of columns actually written.
func (b *Buffer) SetString(x, y uint16, s string, style cell.Style) uint16 {
	if x >= b.Area.Width {
		return 0
	}
	return b.SetStringWithin(x, y, s, style, b.Area.Width-x)
}

// index maps 2D coordinates to the 1D flat slice index. Returns -1 if out of bounds.
func (b *Buffer) index(x, y uint16) int {
	if x >= b.Area.Width || y >= b.Area.Height {
		return -1
	}
	return int(y)*int(b.Area.Width) + int(x)
}

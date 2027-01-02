package buffer

import (
	"bytes"
	"strconv"

	"github.com/thebanri/limoni/core/cell"
)

// AdaptiveDiffThreshold defines the dirty ratio threshold (45%) at which Diff transitions
// from sparse differential rendering with cursor jumps (Case A) to continuous full stream redraw (Case B).
const AdaptiveDiffThreshold = 0.45

// Diff compares the front (currently drawn) and back (currently displayed) buffers.
// It implements an adaptive rendering strategy:
// - Case A (dirtyRatio < 0.45): Sparse differential rendering with minimal cursor jumps (CUP).
// - Case B (dirtyRatio >= 0.45): Continuous full stream redraw with synchronized update mode (?2026).
// Performance: Operates with zero heap allocations (0 B/op) when out has sufficient capacity.
// DiffOptions selects the encodings the diff is allowed to emit.
//
// Emitted bytes, not CPU time, govern responsiveness over a network link, so
// the encoder can compress runs — but only with sequences the terminal
// actually implements. A terminal without REP prints the escape instead of
// obeying it, which corrupts the frame, so these are opt-in per capability
// rather than assumed.
type DiffOptions struct {
	TrueColor bool
	Colors256 bool
	// EraseChar allows ECH (CSI n X) for runs of blanks.
	EraseChar bool
	// RepeatChar allows REP (CSI n b) for runs of one glyph.
	RepeatChar bool
	// SyncOutput wraps the frame in synchronized update mode (?2026) so the
	// terminal presents it atomically instead of tearing.
	SyncOutput bool
	// Hyperlinks allows OSC 8, which makes a styled span clickable. A
	// terminal that does not implement OSC 8 should ignore it, but not all of
	// them do, so it is off unless the terminal is recognised.
	Hyperlinks bool
	// ClusterWidths says the terminal confirmed mode 2027: it advances the
	// cursor by a grapheme cluster's width, as the buffer does. The encoder
	// then trusts the cursor after a cluster instead of re-anchoring it.
	// Leave it false unless the terminal answered DECRQM for 2027 as set.
	ClusterWidths bool
	// ScrollRegions lets the diff move rows that scrolled with DECSTBM and
	// SU/SD, so a list or log that moved by a line costs a few bytes instead
	// of a redraw of every row. Not for inline mode, whose rows are relative
	// to a cursor that the scroll region would move.
	ScrollRegions bool
	// InsertDelete lets the diff shift the rest of a row with ICH or DCH
	// (VT220) when text was inserted or deleted in it, as typing in the
	// middle of a line does, instead of rewriting the tail.
	InsertDelete bool
	// InlineRows draws only the first rows of an inline frame (DiffInline);
	// zero draws them all.
	InlineRows uint16
	// InlineChanged skips the rows of an inline frame that back already has.
	// The caller sets it when the band is on the screen as back says.
	InlineChanged bool
}

// minEraseRun and minRepeatRun are the lengths at which a control sequence
// becomes shorter than the literal cells it replaces. "CSI n X" is four bytes
// at a single digit, so a run of four blanks breaks even and five wins.
const (
	minEraseRun  = 5
	minEraseLine = 4 // with EL, which takes no count
	minRepeatRun = 5
)

// Diff compares the buffers with the default encodings. See DiffWithOptions
// for control over run compression.
func Diff(front, back *Buffer, out []byte, trueColor, colors256 bool) ([]byte, error) {
	return DiffWithOptions(front, back, out, DiffOptions{
		TrueColor: trueColor,
		Colors256: colors256,
		EraseChar: true,
	})
}

// DiffWithOptions compares the buffers and appends the escape sequence stream.
func DiffWithOptions(front, back *Buffer, out []byte, opts DiffOptions) ([]byte, error) {
	return diff(front, back, out, opts)
}

func diff(front, back *Buffer, out []byte, opts DiffOptions) ([]byte, error) {
	// Zero-Loop Fast-Path: Return immediately if buffer was not dirtied and dimensions match
	if !front.IsDirty && front.Area.Width == back.Area.Width && front.Area.Height == back.Area.Height {
		return out, nil
	}

	// If dimensions mismatch, resize back buffer and execute full stream redraw
	if front.Area.Width != back.Area.Width || front.Area.Height != back.Area.Height {
		back.Resize(front.Area)
		return diffFullStream(front, back, out, opts)
	}

	width := front.Area.Width
	height := front.Area.Height
	totalCells := int(width) * int(height)
	if totalCells == 0 {
		return out, nil
	}

	if opts.ScrollRegions {
		if m, ok := findScroll(front, back); ok {
			out = applyScroll(out, back, m)
		}
	}

	// Count modified cells, skipping unchanged rows with one memory compare
	// each. Keep the range of changed rows so a sparse update needn't
	// compare every row a second time.
	dirtyCount := 0
	firstRow, endRow := height, uint16(0)
	w := int(width)
	for y := range height {
		start := int(y) * w
		fr, br := front.Content[start:start+w], back.Content[start:start+w]
		if rowsEqual(fr, br) {
			continue
		}
		firstRow = min(firstRow, y)
		endRow = y + 1
		for i := range fr {
			if fr[i] != br[i] {
				dirtyCount++
			}
		}
	}

	// Fast-Path: completely identical
	if dirtyCount == 0 {
		front.IsDirty = false
		return out, nil
	}

	dirtyRatio := float64(dirtyCount) / float64(totalCells)
	if dirtyRatio >= AdaptiveDiffThreshold {
		return diffFullStream(front, back, out, opts)
	}

	return diffSparseRows(front, back, out, opts, firstRow, endRow)
}

// DiffSparse executes Case A: sparse differential rendering using cursor jumps (CUP)
// for only modified spans within lines. Used when dirtyRatio < 0.45.
func DiffSparse(front, back *Buffer, out []byte, trueColor, colors256 bool) ([]byte, error) {
	return diffSparse(front, back, out, DiffOptions{TrueColor: trueColor, Colors256: colors256, EraseChar: true})
}

// Width and height fit in uint16, so a zero-based coordinate is always
// smaller than this, even on the largest screen.
const unknownCoord = ^uint16(0)

func diffSparse(front, back *Buffer, out []byte, opts DiffOptions) ([]byte, error) {
	return diffSparseRows(front, back, out, opts, 0, front.Area.Height)
}

func diffSparseRows(front, back *Buffer, out []byte, opts DiffOptions, firstRow, endRow uint16) ([]byte, error) {
	trueColor, colors256, links := opts.TrueColor, opts.Colors256, opts.Hyperlinks
	width := front.Area.Width

	var currentStyle cell.Style
	currentStyle.Reset()

	cursorX, cursorY := unknownCoord, unknownCoord
	// Something other than ASCII was written since the cursor was last
	// placed. Terminals disagree on the width of some of it (emoji, ambiguous
	// characters), so the next move names the column rather than counting
	// from where the cursor should be.
	unsure := false

	for y := firstRow; y < endRow; y++ {
		first := int(-1)
		last := int(-1)
		rowOffset := int(y) * int(width)
		if rowsEqual(front.Content[rowOffset:rowOffset+int(width)], back.Content[rowOffset:rowOffset+int(width)]) {
			continue // an unchanged row, found with one memory compare
		}
		for x := 0; x < int(width); x++ {
			idx := rowOffset + x
			if front.Content[idx] != back.Content[idx] {
				start := x
				end := x
				if x > 0 && (front.Content[idx].Content == cell.RuneContinuation || back.Content[idx].Content == cell.RuneContinuation) {
					start = x - 1
					back.Content[rowOffset+x-1] = cell.Cell{}
				}
				wFront := cell.RuneWidth(front.Content[idx].Content)
				wBack := cell.RuneWidth(back.Content[idx].Content)
				if (wFront == 2 || wBack == 2) && x+1 < int(width) {
					end = x + 1
				}
				if first == -1 || start < first {
					first = start
				}
				if end > last {
					last = end
				}
			}
		}
		if first == -1 {
			continue // No changes on this line
		}

		if opts.InsertDelete {
			if k, _ := findLineShift(front, back, int(y), first, last); k != 0 {
				var def cell.Style
				def.Reset()
				if currentStyle != def {
					// ICH and DCH open cells in the current background.
					out, currentStyle = appendStyle(out, currentStyle, def, trueColor, colors256, links, front.StyleCache)
				}
				out = applyLineShift(out, back, int(y), first, k)
				cursorX, cursorY = uint16(first), y // neither moves the cursor
			}
		}

		for x := uint16(first); x <= uint16(last); x++ {
			idx := int(y)*int(width) + int(x)
			frontCell := &front.Content[idx]
			backCell := &back.Content[idx]

			if frontCell.Content == backCell.Content && frontCell.Style == backCell.Style {
				continue
			}

			if frontCell.Content == cell.RuneContinuation {
				*backCell = *frontCell
				cursorX, cursorY = unknownCoord, unknownCoord
				continue
			}

			if frontCell.Content == cell.RuneImage {
				spanEnd := x
				needsErase := false
				for checkX := x; checkX <= uint16(last); checkX++ {
					cIdx := int(y)*int(width) + int(checkX)
					if front.Content[cIdx].Content != cell.RuneImage {
						break
					}
					spanEnd = checkX
					prevContent := back.Content[cIdx].Content
					if prevContent != cell.RuneImage {
						needsErase = true
					}
				}

				count := int(spanEnd - x + 1)
				if needsErase {
					out = appendCursor(out, x, y)
					if currentStyle != (cell.Style{}) {
						out = append(out, "\x1b[0m"...)
						currentStyle.Reset()
					}
					out = append(out, "\x1b["...)
					out = strconv.AppendInt(out, int64(count), 10)
					out = append(out, 'X')
				}
				cursorX, cursorY = unknownCoord, unknownCoord

				for setX := x; setX <= spanEnd; setX++ {
					cIdx := int(y)*int(width) + int(setX)
					back.Content[cIdx] = front.Content[cIdx]
				}

				x = spanEnd
				continue
			}

			// Run compression. A row of identical cells is common — padding,
			// cleared regions, rules, fills — and writing it literally is the
			// single largest avoidable cost in the emitted stream.
			isBlank := erasable(frontCell)
			if (isBlank && opts.EraseChar) || (!isBlank && opts.RepeatChar && frontCell.Content >= ' ') {
				run := uint16(1)
				for nx := x + 1; nx <= uint16(last); nx++ {
					nIdx := int(y)*int(width) + int(nx)
					if front.Content[nIdx] != *frontCell {
						break
					}
					// Only cells that actually need writing may be folded into
					// a run; stopping at a clean cell keeps the diff minimal.
					if front.Content[nIdx] == back.Content[nIdx] {
						break
					}
					run++
				}

				glyphWidth := cell.RuneWidth(frontCell.Content)

				toEnd := opts.EraseChar && isBlank && run >= minEraseLine && blankToEnd(front.Content[idx:int(y)*int(width)+int(width)])
				switch {
				case toEnd || opts.EraseChar && isBlank && run >= minEraseRun:
					if cursorX != x || cursorY != y {
						out = appendMove(out, front, cursorX, cursorY, x, y, currentStyle, unsure)
						unsure = false
					}
					if frontCell.Style != currentStyle {
						out, currentStyle = appendStyle(out, currentStyle, frontCell.Style, trueColor, colors256, links, front.StyleCache)
					}
					out = append(out, "\x1b["...)
					if toEnd {
						out = append(out, 'K')
						run = width - x
					} else {
						out = strconv.AppendInt(out, int64(run), 10)
						out = append(out, 'X')
					}
					// ECH erases in place and leaves the cursor where it was.
					cursorX, cursorY = x, y
					copy(back.Content[idx:idx+int(run)], front.Content[idx:idx+int(run)])
					x += run - 1
					continue

				case opts.RepeatChar && !isBlank && !cell.IsCluster(frontCell.Content) && glyphWidth == 1 && run >= minRepeatRun:
					if cursorX != x || cursorY != y {
						out = appendMove(out, front, cursorX, cursorY, x, y, currentStyle, unsure)
						unsure = false
					}
					if frontCell.Style != currentStyle {
						out, currentStyle = appendStyle(out, currentStyle, frontCell.Style, trueColor, colors256, links, front.StyleCache)
					}
					out = cell.AppendContent(out, frontCell.Content)
					out = append(out, "\x1b["...)
					out = strconv.AppendInt(out, int64(run-1), 10)
					out = append(out, 'b')
					unsure = unsure || frontCell.Content > '~'
					cursorX, cursorY = x+run, y
					if cursorX >= width {
						cursorX = unknownCoord // waiting to wrap: only the row is known
					}
					for i := uint16(0); i < run; i++ {
						back.Content[int(y)*int(width)+int(x+i)] = *frontCell
					}
					x += run - 1
					continue
				}
			}

			if cursorX != x || cursorY != y {
				out = appendMove(out, front, cursorX, cursorY, x, y, currentStyle, unsure)
				unsure = false
				cursorX = x
				cursorY = y
			}

			if frontCell.Style != currentStyle {
				out, currentStyle = appendStyle(out, currentStyle, frontCell.Style, trueColor, colors256, links, front.StyleCache)
			}

			w := 1
			if frontCell.Content == ' ' || frontCell.Content == 0 || frontCell.Content < 32 || frontCell.Content == 0x7F {
				out = append(out, ' ')
			} else {
				out = cell.AppendContent(out, frontCell.Content)
				if cell.IsCluster(frontCell.Content) && !opts.ClusterWidths {
					out = redoLegacyCluster(out, frontCell.Content)
				}
				w = cell.RuneWidth(frontCell.Content)
				if w <= 0 {
					w = 1
				}
			}

			cursorX += uint16(w)
			if cursorX >= width {
				cursorX = unknownCoord // waiting to wrap: only the row is known
			}
			if cell.IsCluster(frontCell.Content) && !opts.ClusterWidths {
				// A terminal without mode 2027 may advance by a different
				// amount for a cluster, so its cursor position is unknown
				// and the next write addresses its cell explicitly.
				cursorX, cursorY = unknownCoord, unknownCoord
			}

			*backCell = *frontCell

			if frontCell.Content > '~' {
				unsure = true
			}
			if w == 2 && x+1 < width {
				back.Content[idx+1] = front.Content[idx+1]
			}
		}
	}

	var defaultStyle cell.Style
	defaultStyle.Reset()
	if currentStyle != defaultStyle {
		out, _ = appendStyle(out, currentStyle, defaultStyle, trueColor, colors256, links, front.StyleCache)
	}

	front.IsDirty = false
	return out, nil
}

// blankToEnd reports whether the rest of a row is blank in one style, which EL
// erases in three bytes however long it is.
func blankToEnd(rest []cell.Cell) bool {
	for i := range rest {
		if !erasable(&rest[i]) || rest[i].Style != rest[0].Style {
			return false
		}
	}
	return true
}

// shortGap is the longest run of unchanged cells written again rather than
// jumped over: a move along the row (CUF) is four bytes or more.
const shortGap = 4

// appendMove brings the cursor from (cx, cy) to (x, y). Along a row it writes
// the cells in between again when they are few and in the style already set —
// the space between two changed words — and moves by CUF when they are not;
// both are shorter than CUP, which names the row and the column.
// An unknown row needs an address. With only the column unknown, a move
// to the next row can still start with a carriage return.
func appendMove(out []byte, front *Buffer, cx, cy, x, y uint16, style cell.Style, unsure bool) []byte {
	if !unsure && cy < y && y-cy <= maxLineFeeds {
		return appendMoveDown(out, front, cx, cy, x, y, style)
	}
	if unsure || cy != y || cx >= x {
		return appendCursor(out, x, y)
	}
	return appendForward(out, front, cx, x, y, style)
}

// maxLineFeeds is how many rows appendMoveDown goes down: past it an address
// is as short.
const maxLineFeeds = 3

// appendMoveDown brings the cursor to a row a little below it in whichever way
// is shortest: straight down and back a few columns, as from one number of a
// column to the next; to the start of the row and along it; or an address.
// A line feed comes only after a carriage return, because a terminal that
// still translates newlines would return the cursor anyway.
func appendMoveDown(out []byte, front *Buffer, cx, cy, x, y uint16, style cell.Style) []byte {
	start := len(out)
	out = appendCursor(out, x, y)
	best := len(out) - start
	if back := int(cx) - int(x); cx != unknownCoord && back >= 0 && back <= 3 && 3+back+int(min(y-cy-1, 1)) < best {
		out = append(out[:start], "\x1b["...)
		if y-cy > 1 {
			out = appendUint16(out, y-cy)
		}
		out = append(out, 'B')
		for range back {
			out = append(out, '\b')
		}
		best = len(out) - start
	}
	mid := len(out)
	out = append(out, '\r')
	for range y - cy {
		out = append(out, '\n')
	}
	if x > 0 {
		out = appendForward(out, front, 0, x, y, style)
	}
	if len(out)-mid < best {
		return append(out[:start], out[mid:]...)
	}
	return out[:mid]
}

// appendForward moves along row y from column cx to x.
func appendForward(out []byte, front *Buffer, cx, x, y uint16, style cell.Style) []byte {
	if x-cx <= shortGap {
		row := int(y) * int(front.Area.Width)
		gap := front.Content[row+int(cx) : row+int(x)]
		plain := true
		for i := range gap {
			if c := gap[i].Content; gap[i].Style != style || c < ' ' || c > '~' {
				plain = false
				break
			}
		}
		if plain {
			for i := range gap {
				out = append(out, byte(gap[i].Content))
			}
			return out
		}
	}
	out = append(out, "\x1b["...)
	if x-cx > 1 {
		out = appendUint16(out, x-cx)
	}
	return append(out, 'C')
}

// isBlankCell reports whether a cell renders as a space, which is what makes
// it a candidate for erasure rather than a literal write.
func isBlankCell(c *cell.Cell) bool {
	return c.Content == ' ' || c.Content == 0 || c.Content < 32 || c.Content == 0x7F
}

// erasable reports whether ECH or EL draws a cell: they paint the background
// alone, so a blank in reverse video or with a line through or under it has to
// be written. kitty and tmux showed a selected row without its padding.
func erasable(c *cell.Cell) bool {
	const drawn = cell.ModifierReverse | cell.ModifierUnderline | cell.ModifierDoubleUnderline |
		cell.ModifierUndercurl | cell.ModifierStrikethrough
	return isBlankCell(c) && c.Style.Modifier&drawn == 0
}

// DiffFullStream executes Case B: continuous stream redraw for high-churn frames (dirtyRatio >= 0.45).
// It bypasses cursor jump calculations entirely, wraps the output in synchronized update mode (?2026),
// moves cursor to home (\x1b[H), sequentially overwrites line-by-line using \r\n,
// maintains lazy SGR color emission, and synchronizes buffers via copy(back.Content, front.Content).
func DiffFullStream(front, back *Buffer, out []byte, trueColor, colors256 bool) ([]byte, error) {
	return diffFullStream(front, back, out, DiffOptions{TrueColor: trueColor, Colors256: colors256, EraseChar: true})
}

func diffFullStream(front, back *Buffer, out []byte, opts DiffOptions) ([]byte, error) {
	trueColor, colors256, links := opts.TrueColor, opts.Colors256, opts.Hyperlinks
	if front.Area.Width != back.Area.Width || front.Area.Height != back.Area.Height {
		back.Resize(front.Area)
	}

	width := front.Area.Width
	height := front.Area.Height

	// Check if synchronized update was already opened by caller in batch buffer
	syncWrapped := false
	if !bytes.HasPrefix(out, []byte("\x1b[?2026h")) {
		out = append(out, "\x1b[?2026h"...)
		syncWrapped = true
	}

	// Move cursor to home (1, 1) without clearing screen to prevent flicker
	out = append(out, "\x1b[H"...)

	var currentStyle cell.Style
	currentStyle.Reset()

	for y := uint16(0); y < height; y++ {
		if y > 0 {
			out = append(out, "\r\n"...)
		}
		rowOffset := int(y) * int(width)
		for x := uint16(0); x < width; x++ {
			idx := rowOffset + int(x)
			frontCell := &front.Content[idx]

			// Skip continuation cells (second column of wide character)
			if frontCell.Content == cell.RuneContinuation {
				continue
			}

			// Handle native image cells
			if frontCell.Content == cell.RuneImage {
				spanEnd := x
				needsErase := false
				for checkX := x; checkX < width; checkX++ {
					cIdx := rowOffset + int(checkX)
					if front.Content[cIdx].Content != cell.RuneImage {
						break
					}
					spanEnd = checkX
					if back.Content[cIdx].Content != cell.RuneImage {
						needsErase = true
					}
				}

				count := int(spanEnd - x + 1)
				if needsErase {
					if currentStyle != (cell.Style{}) {
						out = append(out, "\x1b[0m"...)
						currentStyle.Reset()
					}
					out = append(out, "\x1b["...)
					out = strconv.AppendInt(out, int64(count), 10)
					out = append(out, 'X')
				}

				out = append(out, "\x1b["...)
				out = strconv.AppendInt(out, int64(count), 10)
				out = append(out, 'C')
				x = spanEnd
				continue
			}

			// Erase to end of line. Most of a typical frame is padding, and
			// three bytes replace the whole tail of the row. EL erases with
			// the current background, so it is only safe when every remaining
			// cell shares one style.
			if opts.EraseChar && erasable(frontCell) {
				tailStyle := frontCell.Style
				tailBlank := true
				for checkX := x + 1; checkX < width; checkX++ {
					c := &front.Content[rowOffset+int(checkX)]
					if !isBlankCell(c) || c.Style != tailStyle {
						tailBlank = false
						break
					}
				}
				if tailBlank && width-x >= minEraseRun {
					if tailStyle != currentStyle {
						out, currentStyle = appendStyle(out, currentStyle, tailStyle, trueColor, colors256, links, front.StyleCache)
					}
					out = append(out, "\x1b[K"...)
					break
				}
			}

			// Repeat a run of one glyph. REP advances the cursor exactly as
			// writing the glyph that many times would, so the sequential
			// stream stays aligned.
			if opts.RepeatChar && frontCell.Content >= ' ' && !erasable(frontCell) && !cell.IsCluster(frontCell.Content) && cell.RuneWidth(frontCell.Content) == 1 {
				run := uint16(1)
				for nx := x + 1; nx < width; nx++ {
					if front.Content[rowOffset+int(nx)] != *frontCell {
						break
					}
					run++
				}
				if run >= minRepeatRun {
					if frontCell.Style != currentStyle {
						out, currentStyle = appendStyle(out, currentStyle, frontCell.Style, trueColor, colors256, links, front.StyleCache)
					}
					out = cell.AppendContent(out, frontCell.Content)
					out = append(out, "\x1b["...)
					out = strconv.AppendInt(out, int64(run-1), 10)
					out = append(out, 'b')
					x += run - 1
					continue
				}
			}

			// Lazy SGR style emission: only emit escape sequences when style changes
			if frontCell.Style != currentStyle {
				out, currentStyle = appendStyle(out, currentStyle, frontCell.Style, trueColor, colors256, links, front.StyleCache)
			}

			// Emit character rune
			if isBlankCell(frontCell) {
				out = append(out, ' ')
			} else {
				out = cell.AppendContent(out, frontCell.Content)
				if cell.IsCluster(frontCell.Content) && !opts.ClusterWidths {
					out = appendLegacyCluster(out, frontCell.Content, x, width)
				}
			}
		}
	}

	// Reset style at frame end to prevent terminal style bleeding
	var defaultStyle cell.Style
	defaultStyle.Reset()
	if currentStyle != defaultStyle {
		out, _ = appendStyle(out, currentStyle, defaultStyle, trueColor, colors256, links, front.StyleCache)
	}

	// Close synchronized update if this function opened it
	if syncWrapped {
		out = append(out, "\x1b[?2026l"...)
	}

	// Synchronize buffers
	copy(back.Content, front.Content)
	front.IsDirty = false

	return out, nil
}

// AppendCursor appends the cursor position sequence (\x1b[row;colH) to out,
// without a column or row of one at its end, which is what it defaults to.
func AppendCursor(out []byte, x, y uint16) []byte {
	out = append(out, "\x1b["...)
	if x > 0 || y > 0 {
		out = appendUint16(out, y+1)
	}
	if x > 0 {
		out = append(out, ';')
		out = appendUint16(out, x+1)
	}
	return append(out, 'H')
}

// appendCursor is an internal alias for AppendCursor.
// appendClusterResync moves the cursor to the column after a cluster just
// written at x.
//
// Terminals that implement mode 2027 advance by the cluster's width, as the
// buffer does. Many do not: they advance per code point, so a family emoji
// moves the cursor six columns and a flag four, and in a sequential stream
// every later cell on the row would land shifted. CHA names the column
// outright, which confines the disagreement to the cluster itself. It costs a
// few bytes per cluster and nothing for text without them.
// redoLegacyCluster replaces cluster r, just appended to out whole, with
// what a terminal that draws code points one by one should be sent
// (cell.AppendDegraded). Out of line, so the per-cell path is unchanged
// for every cell that is not a cluster.
func redoLegacyCluster(out []byte, r rune) []byte {
	if cell.ClusterFallback(r) == 0 {
		return out
	}
	return cell.AppendDegraded(out[:len(out)-len(cell.ClusterText(r))], r)
}

// appendLegacyCluster is redoLegacyCluster, then the cursor re-anchored
// after the cluster.
func appendLegacyCluster(out []byte, r rune, x, width uint16) []byte {
	return appendClusterResync(redoLegacyCluster(out, r), r, x, width)
}

func appendClusterResync(out []byte, content rune, x, width uint16) []byte {
	next := x + uint16(cell.RuneWidth(content))
	if next >= width {
		return out // The row ends here; the next row starts with \r.
	}
	out = append(out, "\x1b["...)
	out = strconv.AppendInt(out, int64(next)+1, 10)
	return append(out, 'G')
}

func appendCursor(out []byte, x, y uint16) []byte {
	return AppendCursor(out, x, y)
}

func getStyleBytes(target cell.Style, trueColor, colors256 bool, cache map[cell.Style][]byte) []byte {
	// Links are emitted by appendStyle, not cached: one entry per style is
	// worth keeping, one per style-and-URL is not.
	target.Link = 0
	if cache == nil {
		var out []byte
		var cur cell.Style
		cur.Reset()
		out, _ = appendStyleRaw(out, cur, target, trueColor, colors256)
		return out
	}
	if bytes, ok := cache[target]; ok {
		return bytes
	}

	// Format style starting from default
	var out []byte
	var cur cell.Style
	cur.Reset()
	out, _ = appendStyleRaw(out, cur, target, trueColor, colors256)

	if len(cache) > 2048 {
		clear(cache)
	}
	cache[target] = out
	return out
}

func appendStyle(out []byte, cur, target cell.Style, trueColor, colors256, links bool, cache map[cell.Style][]byte) ([]byte, cell.Style) {
	if !trueColor {
		target = target.Downsample(trueColor, colors256)
	}
	if cur == target {
		return out, cur
	}

	// A hyperlink is not SGR: `ESC[0m` does not close it, and the cached
	// style bytes below are built without it. So it is emitted here, once per
	// change, and then the two styles agree on the link for the SGR work.
	if cur.Link != target.Link {
		if links {
			out = appendLink(out, target.Link)
		}
		cur.Link = target.Link
		if cur == target {
			return out, cur
		}
	}

	// If we are resetting anyway, we can use the cached target bytes directly!
	if (cur.Modifier & ^target.Modifier) != 0 {
		return appendStyleLess(out, cur, target, trueColor, colors256, cache), target
	}

	// Otherwise, do standard incremental diff
	return appendStyleRaw(out, cur, target, trueColor, colors256)
}

// appendStyleLess goes to a style with fewer modifiers: by a reset and the whole
// style again, or by the codes that turn single modifiers off, whichever is
// shorter. With RGB colours set, turning bold off is 5 bytes against 40.
func appendStyleLess(out []byte, cur, target cell.Style, trueColor, colors256 bool, cache map[cell.Style][]byte) []byte {
	start := len(out)
	cached := getStyleBytes(target, trueColor, colors256, cache)
	switch {
	case len(cached) == 0:
		return append(out, "\x1b[m"...)
	case target.Modifier&cell.ModifierUndercurl != 0:
		out = append(append(out, "\x1b[m"...), cached...) // see appendStyleRaw
	default:
		out = append(append(out, "\x1b[0;"...), cached[2:]...)
	}
	mid := len(out)
	out = append(out, "\x1b["...)
	gone := cur.Modifier &^ target.Modifier
	for _, off := range modifiersOff {
		if gone&off.group != 0 {
			out = append(append(out, off.code...), ';')
			cur.Modifier &^= off.group
		}
	}
	out[len(out)-1] = 'm'
	if cur != target {
		// The codes that set the rest go into the same sequence.
		open := len(out) - 1
		out, _ = appendStyleRaw(out, cur, target, trueColor, colors256)
		if target.Modifier&^cur.Modifier&cell.ModifierUndercurl == 0 {
			out[open] = ';'
			out = append(out[:open+1], out[open+3:]...)
		}
	}
	if len(out)-mid < mid-start {
		return append(out[:start], out[mid:]...)
	}
	return out[:mid]
}

// modifiersOff is the SGR code that turns each group of modifiers off.
var modifiersOff = [...]struct {
	group cell.Modifier
	code  string
}{
	{cell.ModifierBold | cell.ModifierDim, "22"},
	{cell.ModifierItalic, "23"},
	{cell.ModifierUnderline | cell.ModifierDoubleUnderline | cell.ModifierUndercurl, "24"},
	{cell.ModifierBlink, "25"},
	{cell.ModifierReverse, "27"},
	{cell.ModifierHidden, "28"},
	{cell.ModifierStrikethrough, "29"},
}

// modifiersOn is the SGR code of each modifier but undercurl.
var modifiersOn = [...]struct {
	mod  cell.Modifier
	code string
}{
	{cell.ModifierBold, "1;"}, {cell.ModifierDim, "2;"}, {cell.ModifierItalic, "3;"}, {cell.ModifierUnderline, "4;"},
	{cell.ModifierBlink, "5;"}, {cell.ModifierReverse, "7;"}, {cell.ModifierHidden, "8;"}, {cell.ModifierStrikethrough, "9;"},
	{cell.ModifierDoubleUnderline, "21;"},
}

// appendStyleRaw sets what target has and cur does not, in one SGR sequence.
// Undercurl goes in one of its own: a terminal that does not know "4:3" may
// drop the whole sequence, and the colours with it. Modifiers that cur has and
// target has not are appendStyleLess's.
func appendStyleRaw(out []byte, cur, target cell.Style, trueColor, colors256 bool) ([]byte, cell.Style) {
	start := len(out)
	out = append(out, "\x1b["...)
	if cur.Fg != target.Fg {
		out = appendColor(out, target.Fg, '3')
	}
	if cur.Bg != target.Bg {
		out = appendColor(out, target.Bg, '4')
	}
	added := target.Modifier &^ cur.Modifier
	if added&^cell.ModifierUndercurl != 0 {
		for _, on := range modifiersOn {
			if added&on.mod != 0 {
				out = append(out, on.code...)
			}
		}
	}
	if len(out) == start+2 {
		out = out[:start]
	} else {
		out[len(out)-1] = 'm'
	}
	if added&cell.ModifierUndercurl != 0 {
		out = append(out, "\x1b[4:3m"...)
	}
	return out, target
}

// appendColor appends the parameters of a colour and a semicolon; layer is '3'
// for the foreground, '4' for the background.
func appendColor(out []byte, c cell.Color, layer byte) []byte {
	switch c.Type() {
	case cell.ColorANSI:
		out = append(out, layer, '8', ';', '5', ';')
		out = appendUint8(out, c.ANSI())
	case cell.ColorRGB:
		r, g, b := c.RGB()
		out = append(out, layer, '8', ';', '2', ';')
		out = appendUint8(out, r)
		out = append(out, ';')
		out = appendUint8(out, g)
		out = append(out, ';')
		out = appendUint8(out, b)
	default:
		out = append(out, layer, '9')
	}
	return append(out, ';')
}

// appendLink switches the hyperlink the following cells belong to, with
// OSC 8. The id parameter matters: the diff emits cells in the order it finds
// them, so one link's text can arrive in several pieces and on several rows,
// and terminals use the id to treat those pieces as one link when the pointer
// hovers over them. The handle serves as that id, which is exactly its job.
//
// The zero handle closes the link, as OSC 8 requires, with both fields empty.
func appendLink(out []byte, id cell.LinkID) []byte {
	out = append(out, "\x1b]8;"...)
	if id != 0 {
		out = append(out, "id="...)
		out = appendUint16(out, uint16(id))
	}
	out = append(out, ';')
	if id != 0 {
		out = append(out, cell.LinkURL(id)...)
	}
	// ST rather than BEL: BEL inside OSC 8 is accepted but deprecated, and a
	// terminal that does not know the sequence skips more reliably to ST.
	return append(out, "\x1b\\"...)
}

func appendUint8(out []byte, v uint8) []byte {
	if v >= 100 {
		return append(out, '0'+v/100, '0'+(v/10)%10, '0'+v%10)
	}
	if v >= 10 {
		return append(out, '0'+v/10, '0'+v%10)
	}
	return append(out, '0'+v)
}

func appendUint16(out []byte, v uint16) []byte {
	if v >= 10000 {
		return append(out, '0'+byte(v/10000), '0'+byte((v/1000)%10), '0'+byte((v/100)%10), '0'+byte((v/10)%10), '0'+byte(v%10))
	}
	if v >= 1000 {
		return append(out, '0'+byte(v/1000), '0'+byte((v/100)%10), '0'+byte((v/10)%10), '0'+byte(v%10))
	}
	if v >= 100 {
		return append(out, '0'+byte(v/100), '0'+byte((v/10)%10), '0'+byte(v%10))
	}
	if v >= 10 {
		return append(out, '0'+byte(v/10), '0'+byte(v%10))
	}
	return append(out, '0'+byte(v))
}

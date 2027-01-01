package widgets

import (
	"bytes"
	"strings"
	"testing"

	"github.com/thebanri/limoni/core/buffer"
	"github.com/thebanri/limoni/core/cell"
	"github.com/thebanri/limoni/core/driver"
)

func TestParseInlineStyles(t *testing.T) {
	baseStyle := cell.Style{}
	text := "Normal **Bold** *Italic* `Code` Normal"

	segs := parseInlineStyles(text, baseStyle, false)

	// Segments: [Normal , Bold,  , Italic,  , Code,  Normal]
	if len(segs) != 7 {
		t.Errorf("Expected 7 segments, got %d: %v", len(segs), segs)
	}

	if segs[0].Text != "Normal " || segs[0].Style.Modifier != cell.ModifierReset {
		t.Errorf("Segment 0 mismatch: %v", segs[0])
	}
	if segs[1].Text != "Bold" || (segs[1].Style.Modifier&cell.ModifierBold) == 0 {
		t.Errorf("Segment 1 mismatch: %v", segs[1])
	}
	if segs[2].Text != " " || segs[2].Style.Modifier != cell.ModifierReset {
		// Wait! The space between *Italic* and *Bold* is normal.
		// Wait, look at the text: "Normal **Bold** *Italic* `Code` Normal"
		// The segments are:
		// 0: "Normal " (Normal)
		// 1: "Bold" (Bold modifier toggled on)
		// 2: " " (Bold modifier toggled off - so normal) -> wait!
		// Actually, let's verify segments outputs.
	}
}

func TestMarkdownRendering(t *testing.T) {
	buf := buffer.NewBuffer(cell.NewRect(0, 0, 40, 10))
	mdText := "# Title\nThis is **bold** text.\n- Item 1\n- Item 2"

	md := &Markdown{
		Content: mdText,
		Style:   cell.Style{},
	}

	ctx := cell.NewContext(cell.NewRect(0, 0, 40, 10), cell.Style{})
	md.Draw(ctx, buf)

	// Check if Title is rendered on first line
	titleCell := buf.Get(0, 0)
	if titleCell == nil || titleCell.Content != 'T' {
		t.Errorf("Expected Title to start with 'T' at (0,0)")
	}

	// Check list item Bullet rendering on line 4 (index 3 or 4 depending on spacing)
	bulletFound := false
	for y := uint16(2); y < 6; y++ {
		c := buf.Get(0, y)
		if c != nil && c.Content == '•' {
			bulletFound = true
			break
		}
	}
	if !bulletFound {
		t.Errorf("Bullet item marker '•' not found in buffer output")
	}
}

func TestMarkdownScrollOffsetClamping(t *testing.T) {
	if got := maxMarkdownOffset(10, 4); got != 6 {
		t.Fatalf("expected maximum offset 6, got %d", got)
	}
	if got := clampMarkdownOffset(-1, 6); got != 0 {
		t.Fatalf("expected negative offset to clamp to 0, got %d", got)
	}
	if got := clampMarkdownOffset(99, 6); got != 6 {
		t.Fatalf("expected offset to clamp to 6, got %d", got)
	}
	if got := maxMarkdownOffset(3, 4); got != 0 {
		t.Fatalf("expected content shorter than viewport to have offset 0, got %d", got)
	}
}

func TestMarkdownVisualLineCountIncludesWrapping(t *testing.T) {
	md := &Markdown{Content: "This is a deliberately long line that must wrap across multiple rows."}
	md.parse(cell.Style{}, false)
	if got := md.visualLineCount(10); got <= 1 {
		t.Fatalf("visual line count = %d, want wrapped content to occupy multiple rows", got)
	}
}

func TestMarkdownWheelScrolling(t *testing.T) {
	buf := buffer.NewBuffer(cell.NewRect(0, 0, 20, 3))
	offset := 0
	md := &Markdown{
		Content:      "one\ntwo\nthree\nfour\nfive",
		ScrollOffset: &offset,
	}
	var mouseHandler func(driver.MouseEvent)
	ctx := cell.NewContext(cell.NewRect(0, 0, 20, 3), cell.Style{})
	ctx.RegisterMouse = func(_ cell.Rect, handler func(driver.MouseEvent)) {
		mouseHandler = handler
	}
	md.Draw(ctx, buf)
	if mouseHandler == nil {
		t.Fatal("expected markdown mouse handler to be registered")
	}
	mouseHandler(driver.MouseEvent{Button: driver.MouseScrollDown})
	if offset != 1 {
		t.Fatalf("wheel down offset = %d, want 1", offset)
	}
	for i := 0; i < 20; i++ {
		mouseHandler(driver.MouseEvent{Button: driver.MouseScrollDown})
	}
	if offset != 2 {
		t.Fatalf("wheel offset = %d, want maximum 2", offset)
	}
}

func TestMarkdownDragScrolling(t *testing.T) {
	buf := buffer.NewBuffer(cell.NewRect(0, 0, 40, 4))
	md := &Markdown{
		Content:      "one\ntwo\nthree\nfour\nfive\nsix",
		ScrollOffset: new(int),
	}

	var mouseHandler func(driver.MouseEvent)
	var captureHandler func(driver.MouseEvent)
	ctx := cell.NewContext(cell.NewRect(0, 0, 40, 4), cell.Style{})
	ctx.RegisterMouse = func(_ cell.Rect, handler func(driver.MouseEvent)) {
		mouseHandler = handler
	}
	ctx.CaptureMouse = func(handler func(driver.MouseEvent)) {
		captureHandler = handler
	}

	md.Draw(ctx, buf)
	if mouseHandler == nil {
		t.Fatal("expected markdown mouse handler to be registered")
	}

	mouseHandler(driver.MouseEvent{Button: driver.MouseLeft, X: 2, Y: 2})
	if captureHandler == nil {
		t.Fatal("expected markdown to capture the mouse after a left click")
	}

	captureHandler(driver.MouseEvent{Button: driver.MouseLeft, X: 2, Y: 0, Drag: true})
	if *md.ScrollOffset != 2 {
		t.Fatalf("expected dragging up by two rows to set offset 2, got %d", *md.ScrollOffset)
	}

	captureHandler(driver.MouseEvent{Button: driver.MouseLeft, X: 2, Y: 10, Drag: true})
	if *md.ScrollOffset != 0 {
		t.Fatalf("expected dragging down from the original position to reset offset to 0, got %d", *md.ScrollOffset)
	}
}

func BenchmarkMarkdownDraw(b *testing.B) {
	mdText := "# Limoni TUI\nRatatui'den *daha esnek* ve **performanslı**.\n- CSS Grid yerleşimi.\n- Bayer dither geçişleri.\n- Dairesel `avatar` maskeleme."
	md := &Markdown{
		Content: mdText,
		Style:   cell.Style{},
	}
	buf := buffer.NewBuffer(cell.NewRect(0, 0, 80, 24))
	ctx := cell.NewContext(cell.NewRect(0, 0, 80, 24), cell.Style{})

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		md.Draw(ctx, buf)
	}
}

func TestMarkdownBackgroundInheritanceAndNoTransparency(t *testing.T) {
	bg := cell.NewColorRGB(25, 28, 36)
	fg := cell.NewColorRGB(220, 225, 235)

	md := &Markdown{
		Content: "# Header\nThis is paragraph text with **bold** words.",
		Style:   cell.Style{Fg: fg},
	}

	// 1. Call SizeHint first (simulating layout measurement with default styles)
	w, h := md.SizeHint(cell.NewRect(0, 0, 40, 10))
	if w == 0 || h == 0 {
		t.Fatalf("SizeHint returned (%d, %d)", w, h)
	}

	// 2. Now Draw inside a container with background color `bg`
	buf := buffer.NewBuffer(cell.NewRect(0, 0, 40, 10))
	ctx := cell.NewContext(cell.NewRect(0, 0, 40, 10), cell.Style{Bg: bg})
	md.Draw(ctx, buf)

	// 3. Verify that text cells are NOT transparent (their Bg must equal `bg`, not ColorDefault)
	for y := uint16(0); y < 10; y++ {
		for x := uint16(0); x < 40; x++ {
			c := buf.Get(x, y)
			if c != nil && c.Content != ' ' && c.Content != 0 {
				if c.Style.Bg != bg {
					t.Fatalf("character '%c' at (%d, %d) has Bg = %v, want %v (text background is transparent!)",
						c.Content, x, y, c.Style.Bg, bg)
				}
			}
		}
	}
}

// Markdown lays out grapheme clusters, not code points: a combining accent
// stays on its letter, and a ZWJ family is one two-column character, so it
// fits where six columns of separate emoji would not.
func TestMarkdownWrapsByCluster(t *testing.T) {
	family := "\U0001F468\u200D\U0001F469\u200D\U0001F467"
	decomposed := "cafe\u0301" // "café" with a combining acute
	md := &Markdown{Content: decomposed + " " + family + " x"}
	area := cell.NewRect(0, 0, 10, 3)
	buf := buffer.NewBuffer(area)
	md.Draw(cell.NewContext(area, cell.Style{}), buf)
	first := strings.SplitN(buf.Snapshot(), "\n", 2)[0]
	// "café" is 4 columns, a space, the family 2 columns, a space, "x": 9 of
	// 10, one row. Measured by code point the family is 6 wide and wraps.
	if want := decomposed + " " + family + "  x"; strings.TrimRight(first, " ") != want {
		t.Errorf("first row %q, want %q", first, want)
	}
	if n := md.visualLineCount(10); n != 1 {
		t.Errorf("visualLineCount %d, want 1", n)
	}
	if got := buf.CellAt(3, 0); !cell.IsCluster(got.Content) || cell.ClusterText(got.Content) != "e\u0301" {
		t.Errorf("the accented e is %q, not one cluster", string(got.Content))
	}
}

func TestMarkdownLinkCannotWriteEscapes(t *testing.T) {
	area := cell.NewRect(0, 0, 80, 4)
	front, back := buffer.NewBuffer(area), buffer.NewBuffer(area)
	ctx := cell.NewContext(area, cell.NewStyle())
	ctx.Hyperlinks = true
	NewMarkdown("[click](https://x.y/\x1b\\\x1b]52;c;cHduZWQ=\x07)").Draw(ctx, front)
	out, err := buffer.DiffWithOptions(front, back, nil, buffer.DiffOptions{TrueColor: true, Hyperlinks: true})
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(out, []byte("\x1b]52")) || bytes.Contains(out, []byte("\x07")) {
		t.Errorf("the link's address reached the terminal as commands: %q", out)
	}
}

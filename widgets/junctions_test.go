package widgets

import (
	"image/color"
	"testing"

	"github.com/thebanri/limoni/core/accessibility"
	"github.com/thebanri/limoni/core/cell"
)

// Every combination of lines meeting at a grid junction has its own
// box-drawing character.
func TestGridJunctionCharacters(t *testing.T) {
	want := map[[4]bool]rune{ // up, down, left, right
		{true, true, true, true}:     '┼',
		{false, true, true, true}:    '┬',
		{true, false, true, true}:    '┴',
		{true, true, false, true}:    '├',
		{true, true, true, false}:    '┤',
		{true, true, false, false}:   '│',
		{false, false, true, true}:   '─',
		{false, true, false, true}:   '┌',
		{false, true, true, false}:   '┐',
		{true, false, false, true}:   '└',
		{true, false, true, false}:   '┘',
		{false, false, true, false}:  '─',
		{false, false, false, true}:  '─',
		{true, false, false, false}:  '│',
		{false, true, false, false}:  '│',
		{false, false, false, false}: ' ',
	}
	for k, w := range want {
		if got := getIntersectionChar(k[0], k[1], k[2], k[3]); got != w {
			t.Errorf("up=%v down=%v left=%v right=%v: %q, want %q", k[0], k[1], k[2], k[3], got, w)
		}
	}
}

// The pixel target's lines are Bresenham lines that include both ends, in
// any direction, and leave pixels off the picture alone.
func TestPixelTargetDrawLine(t *testing.T) {
	var p pixelTarget
	p.reset(4, 2, color.RGBA{})
	w, h := p.dotSize()
	red := cell.Style{Fg: cell.NewColorRGB(255, 0, 0)}
	lit := func(x, y int) bool { return p.img.Pix[(y*w+x)*4] == 255 }
	p.DrawLine(w-1, h-1, 0, 0, red) // right to left, bottom to top
	if !lit(0, 0) || !lit(w-1, h-1) {
		t.Fatal("a line does not reach both ends")
	}
	n := 0
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if lit(x, y) {
				n++
			}
		}
	}
	if want := max(w, h); n != want {
		t.Fatalf("%d pixels lit, want %d: one per step of the longer axis", n, want)
	}
	p.DrawLine(-5, -5, -1, -1, red) // off the picture: nothing, no panic
}

// A code view describes itself as code in its language, its value the
// cursor line, or the first line shown when there is no cursor.
func TestCodeViewAccessibilityNode(t *testing.T) {
	s := NewCodeViewState("package main\n\nfunc main() {}\n", LanguageGo)
	cv := CodeView{ID: "src", State: s}
	n := cv.AccessibilityNode(cell.NewRect(0, 0, 20, 5), true)
	if n.Label != "go code" || n.Value != "package main" || n.Position != 1 || n.SetSize != 3 || n.State&accessibility.StateFocused == 0 {
		t.Fatalf("node %+v", n)
	}
	s.Cursor = 2
	if n := cv.AccessibilityNode(cell.Rect{}, false); n.Value != "func main() {}" || n.Position != 3 {
		t.Fatalf("with a cursor: %+v", n)
	}
	s.Cursor, s.Offset = -1, 99
	if n := cv.AccessibilityNode(cell.Rect{}, false); n.Position != 3 {
		t.Fatalf("an offset past the end is clamped: %+v", n)
	}
	if n := (CodeView{}).AccessibilityNode(cell.Rect{}, false); n.Label != "Code" || n.Value != "" {
		t.Fatalf("no state: %+v", n)
	}
}

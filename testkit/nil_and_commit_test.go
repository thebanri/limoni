package testkit

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/thebanri/limoni/core/accessibility"
	"github.com/thebanri/limoni/core/cell"
	"github.com/thebanri/limoni/core/driver"
	"github.com/thebanri/limoni/core/terminal"
	"github.com/thebanri/limoni/widgets"
)

// A nil *Terminal is safe to call: queries answer with nothing, and the
// assertions fail with an error rather than a panic.
func TestNilTerminal(t *testing.T) {
	var tk *Terminal
	tk.Draw(nil)
	tk.Resize(3, 3)
	if tk.Committed() != "" || tk.Area() != (cell.Rect{}) || tk.Frame() != nil || tk.FocusableIDs() != nil ||
		tk.PropagateMouse(driver.MouseEvent{}) || tk.MovePointer(0, 0) || tk.AccessibilityTree() != nil ||
		tk.ValidateAccessibility() != nil || tk.AccessibilityLineMode(accessibility.Mode{}) != "" ||
		tk.SendKey(driver.KeyEvent{}, func(driver.KeyEvent) bool { return true }) ||
		tk.EventTraceEntries() != nil || tk.Drag(0, 0) {
		t.Fatal("a nil terminal answered")
	}
	for name, err := range map[string]error{
		"image":       tk.AssertImageRegistration(cell.Rect{}, 0),
		"layer":       tk.AssertLayerZIndex("x", 0),
		"trace":       tk.AssertEventTrace(),
		"hover enter": tk.AssertHoverEnter("x"),
		"hover leave": tk.AssertHoverLeave("x"),
		"contains":    tk.AssertAccessibilityContains(accessibility.Mode{}, "x"),
	} {
		if err == nil {
			t.Errorf("%s: a nil terminal passed", name)
		}
	}
}

// What Frame.Commit prints is kept, row by row, trimmed, at the terminal's
// width; a widget with no rows prints nothing.
func TestCommittedKeepsWhatWasPrinted(t *testing.T) {
	tk := NewTerminal(10, 3)
	tk.Draw(func(f *terminal.Frame) {
		if err := f.Commit(0, widgets.NewParagraph("one\ntwo")); err != nil {
			t.Fatal(err)
		}
		if err := f.Commit(1, widgets.NewParagraph("three\nhidden")); err != nil {
			t.Fatal(err)
		}
		_ = f.Commit(0, widgets.NewParagraph(""))
		_ = f.Commit(0, nil)
	})
	if got := tk.Committed(); got != "one\ntwo\nthree" {
		t.Fatalf("committed %q", got)
	}
}

// The assertions say what is wrong when they fail.
func TestAssertionsFail(t *testing.T) {
	tk := NewTerminal(10, 2)
	tk.Render(widgets.NewParagraph("x"), tk.Area())
	if err := tk.AssertLayerZIndex("none", 1); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("missing layer: %v", err)
	}
	if err := tk.AssertEventTrace("enter:a"); err == nil {
		t.Fatal("a trace that did not happen passed")
	}
	if tk.AssertHoverEnter("a") == nil || tk.AssertHoverLeave("a") == nil {
		t.Fatal("a hover that did not happen passed")
	}
	if err := tk.AssertStyleSnapshot("nope"); err == nil || !strings.Contains(err.Error(), "style snapshot mismatch") {
		t.Fatalf("style snapshot: %v", err)
	}
	if tk.AssertRedrawChanged("a", "a") == nil || tk.AssertRedrawChanged("a", "b") != nil {
		t.Fatal("AssertRedrawChanged")
	}
	if err := tk.AssertImageRegistration(cell.NewRect(0, 0, 1, 1), 0); err == nil {
		t.Fatal("an image that was not drawn passed")
	}
	if got := tk.ResizeAndRender(widgets.NewParagraph("ab"), 3, 1); got != "ab " {
		t.Fatalf("resize and render: %q", got)
	}
	if tk.Area() != cell.NewRect(0, 0, 3, 1) {
		t.Fatalf("area after resize %+v", tk.Area())
	}
	var lines bytes.Buffer
	if err := tk.WriteAccessibilityLineMode(&lines, accessibility.Mode{}); err != nil {
		t.Fatal(err)
	}
	_ = tk.ClickAt(0, 0, time.Now())

	// SendKeys stops at the first key nobody handled.
	keys := []driver.KeyEvent{{Type: driver.KeyEnter}, {Type: driver.KeyTab}, {Type: driver.KeyEnter}}
	if n := tk.SendKeys(keys, func(k driver.KeyEvent) bool { return k.Type == driver.KeyEnter }); n != 1 {
		t.Fatalf("SendKeys = %d, want 1", n)
	}
	if tk.SendKeys(keys, nil) != 0 {
		t.Fatal("SendKeys without a handler")
	}
}

// With UPDATE_GOLDEN=1 the snapshot is written, directories and all; a
// missing golden file is an error, and a mismatch says where.
func TestCompareGoldenUpdateAndErrors(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "g.txt")
	if CompareGolden(path, "x") == nil {
		t.Fatal("a missing golden file passed")
	}
	t.Setenv("UPDATE_GOLDEN", "1")
	if err := CompareGolden(path, "snap"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(path); string(b) != "snap" {
		t.Fatalf("written %q", b)
	}
	t.Setenv("UPDATE_GOLDEN", "")
	err := CompareGolden(path, "other")
	if err == nil || !strings.Contains(err.Error(), path) || !strings.Contains(err.Error(), `want "snap"`) {
		t.Fatalf("mismatch error %v", err)
	}
}

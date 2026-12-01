package widgets

import (
	"testing"

	"github.com/thebanri/limoni/core/buffer"
	"github.com/thebanri/limoni/core/cell"
	"github.com/thebanri/limoni/core/driver"
)

// The tree's keys, once with arrows and once with h/j/k/l: down and up walk
// the visible rows, right opens a closed node and then steps into it, left
// closes an open node and otherwise climbs to the parent.
func TestTreeViewKeys(t *testing.T) {
	roots := []TreeNode{
		{ID: "a", Children: []TreeNode{{ID: "a1"}, {ID: "a2", Children: []TreeNode{{ID: "a2x"}}}}},
		{ID: "b"},
	}
	rune_ := func(r rune) driver.KeyEvent { return driver.KeyEvent{Type: driver.KeyRune, Ch: r} }
	key := func(k driver.KeyType) driver.KeyEvent { return driver.KeyEvent{Type: k} }
	sets := map[string][4]driver.KeyEvent{ // down, up, right, left
		"arrows": {key(driver.KeyArrowDown), key(driver.KeyArrowUp), key(driver.KeyArrowRight), key(driver.KeyArrowLeft)},
		"vim":    {rune_('j'), rune_('k'), rune_('l'), rune_('h')},
	}
	for name, k := range sets {
		down, up, right, left := k[0], k[1], k[2], k[3]
		s := NewTreeViewState()
		s.Select("a")
		steps := []struct {
			ev      driver.KeyEvent
			handled bool
			want    string
		}{
			{up, false, "a"},    // nothing above the first row
			{down, true, "b"},   // a is closed: its children are hidden
			{up, true, "a"},     //
			{right, true, "a"},  // opens a
			{right, true, "a1"}, // a is open: steps in
			{down, true, "a2"},  //
			{right, true, "a2"}, // opens a2
			{down, true, "a2x"}, //
			{left, true, "a2"},  // a leaf climbs to its parent
			{left, true, "a2"},  // closes a2
			{left, true, "a"},   // a closed node climbs too
			{left, true, "a"},   // closes a
			{left, false, "a"},  // a closed root has nowhere to go
			{down, true, "b"},   //
			{down, false, "b"},  // nothing below the last row
			{right, false, "b"}, // a leaf does not open
		}
		for i, st := range steps {
			got := s.HandleKey(st.ev, roots)
			if got != st.handled || s.SelectedID != st.want {
				t.Fatalf("%s step %d: handled %v selected %q, want %v %q", name, i, got, s.SelectedID, st.handled, st.want)
			}
		}
	}

	s := NewTreeViewState()
	s.Select("a")
	if !s.HandleKey(key(driver.KeyEnter), roots) || !s.IsExpanded("a", false) {
		t.Fatal("enter did not open a")
	}
	if !s.HandleKey(key(driver.KeySpace), roots) || s.IsExpanded("a", false) {
		t.Fatal("space did not close a")
	}
	s.HandleKey(key(driver.KeyEnd), roots)
	if s.SelectedID != "b" {
		t.Fatalf("end = %q", s.SelectedID)
	}
	s.HandleKey(key(driver.KeyHome), roots)
	if s.SelectedID != "a" {
		t.Fatalf("home = %q", s.SelectedID)
	}
	s.HandleKey(key(driver.KeyPageDown), roots)
	if s.SelectedID != "b" {
		t.Fatalf("page down = %q, want the last row", s.SelectedID)
	}
	s.HandleKey(key(driver.KeyPageUp), roots)
	if s.SelectedID != "a" {
		t.Fatalf("page up = %q, want the first row", s.SelectedID)
	}
	s.Select("gone")
	if !s.HandleKey(key(driver.KeyArrowUp), roots) || s.SelectedID != "a" {
		t.Fatalf("up with no selection = %q, want the first row", s.SelectedID)
	}
	if s.HandleKey(key(driver.KeyArrowDown), nil) {
		t.Fatal("a key on an empty tree was handled")
	}
}

// The focus ring is a thick dashed frame with thick corners, drawn on the
// area's edge; an area too small for a frame is left alone.
func TestDrawFocusRing(t *testing.T) {
	buf := buffer.NewBuffer(cell.NewRect(0, 0, 6, 4))
	st := cell.Style{Fg: cell.NewColorANSI(3)}
	DrawFocusRing(buf, cell.NewRect(0, 0, 6, 4), st)
	want := []string{"┏╍╍╍╍┓", "╏    ╏", "╏    ╏", "┗╍╍╍╍┛"}
	for y, row := range want {
		x := uint16(0)
		for _, r := range row {
			if c := buf.Get(x, uint16(y)); c.Content != r && !(r == ' ' && c.Content == 0) {
				t.Fatalf("(%d,%d) = %q, want %q", x, y, c.Content, r)
			}
			x++
		}
	}
	if buf.Get(0, 0).Style.Fg != st.Fg {
		t.Fatal("the ring is not in the given style")
	}
	small := buffer.NewBuffer(cell.NewRect(0, 0, 3, 3))
	DrawFocusRing(small, cell.NewRect(0, 0, 1, 3), st)
	if c := small.Get(0, 0).Content; c == '┏' {
		t.Fatal("a one-column area got a ring")
	}
}

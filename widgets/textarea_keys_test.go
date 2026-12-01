package widgets

import (
	"testing"

	"github.com/thebanri/limoni/core/driver"
)

// Editing and moving in a TextArea: text goes in at the cursor, lines are
// walked by column, and keys with nothing to do are left unhandled.
func TestTextAreaEditingKeys(t *testing.T) {
	k := func(kt driver.KeyType) driver.KeyEvent { return driver.KeyEvent{Type: kt} }
	s := NewTextAreaState()
	for _, r := range "ab" {
		s.HandleKey(driver.KeyEvent{Type: driver.KeyRune, Ch: r})
	}
	s.HandleKey(k(driver.KeySpace))
	s.HandleKey(k(driver.KeyEnter))
	for _, r := range "cdef" {
		s.HandleKey(driver.KeyEvent{Type: driver.KeyRune, Ch: r})
	}
	if s.Value() != "ab \ncdef" || s.Cursor != 8 {
		t.Fatalf("typed %q cursor %d", s.Value(), s.Cursor)
	}
	if s.HandleKey(driver.KeyEvent{Type: driver.KeyRune, Ch: 'x', Ctrl: true}) ||
		s.HandleKey(driver.KeyEvent{Type: driver.KeySpace, Alt: true}) {
		t.Fatal("Ctrl+x or Alt+Space was typed as text")
	}

	// Up from column 4 lands at the end of the shorter first line.
	s.HandleKey(k(driver.KeyArrowUp))
	if s.Cursor != 3 {
		t.Fatalf("up from (1,4) = %d, want 3", s.Cursor)
	}
	if s.HandleKey(k(driver.KeyArrowUp)) {
		t.Fatal("up on the first line was handled")
	}
	s.HandleKey(k(driver.KeyHome))
	s.HandleKey(k(driver.KeyArrowRight))
	s.HandleKey(k(driver.KeyArrowDown))
	if s.Cursor != 5 {
		t.Fatalf("down from (0,1) = %d, want 5", s.Cursor)
	}
	if s.HandleKey(k(driver.KeyArrowDown)) {
		t.Fatal("down on the last line was handled")
	}
	s.HandleKey(k(driver.KeyEnd))
	if s.Cursor != 8 || s.HandleKey(k(driver.KeyArrowRight)) || s.HandleKey(k(driver.KeyDelete)) {
		t.Fatalf("end = %d, and right/delete past the end must do nothing", s.Cursor)
	}
	s.HandleKey(k(driver.KeyArrowLeft))
	s.HandleKey(k(driver.KeyDelete))    // removes 'f'
	s.HandleKey(k(driver.KeyBackspace)) // removes 'e'
	if s.Value() != "ab \ncd" || s.Cursor != 6 {
		t.Fatalf("after delete and backspace: %q cursor %d", s.Value(), s.Cursor)
	}
	s.Cursor = 0
	if s.HandleKey(k(driver.KeyBackspace)) || s.HandleKey(k(driver.KeyArrowLeft)) {
		t.Fatal("backspace or left at the start was handled")
	}
	s.SetValue("xyz")
	if s.Cursor != 3 || s.HandleKey(k(driver.KeyF1)) {
		t.Fatalf("SetValue cursor %d; F1 must be unhandled", s.Cursor)
	}
	var nilState *TextAreaState
	if nilState.HandleKey(k(driver.KeyEnter)) || nilState.Value() != "" {
		t.Fatal("a nil TextArea handled a key")
	}
}

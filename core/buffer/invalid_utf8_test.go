package buffer

import (
	"testing"
	"unicode/utf8"

	"github.com/thebanri/limoni/core/cell"
)

// An invalid UTF-8 byte must be drawn as U+FFFD and the text after it kept,
// as terminals do; it used to end the line at that byte.
func TestSetStringDrawsInvalidByteAndContinues(t *testing.T) {
	b := NewBuffer(cell.Rect{Width: 8, Height: 1})
	b.SetString(0, 0, "ab\xffcd", cell.Style{})

	want := []rune{'a', 'b', utf8.RuneError, 'c', 'd'}
	for i, r := range want {
		if got := b.Content[i].Content; got != r {
			t.Fatalf("cell %d: got %q, want %q (row %q)", i, got, r, rowText(b, 0))
		}
	}
}

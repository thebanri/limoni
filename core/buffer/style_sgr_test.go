package buffer

import (
	"testing"

	"github.com/thebanri/limoni/core/cell"
)

// Each attribute has its own SGR number, and a style change emits only what
// differs: colours by type, added modifiers in one sequence, and a full reset
// when a modifier has to go.
func TestAppendStyleRawEmitsOnlyTheChange(t *testing.T) {
	def := cell.Style{}
	def.Reset()
	with := func(f func(*cell.Style)) cell.Style { s := def; f(&s); return s }
	cases := []struct {
		name     string
		cur, tgt cell.Style
		want     string
	}{
		{"same", def, def, ""},
		{"fg ansi", def, with(func(s *cell.Style) { s.Fg = cell.NewColorANSI(9) }), "\x1b[38;5;9m"},
		{"fg rgb", def, with(func(s *cell.Style) { s.Fg = cell.NewColorRGB(1, 2, 3) }), "\x1b[38;2;1;2;3m"},
		{"bg ansi", def, with(func(s *cell.Style) { s.Bg = cell.NewColorANSI(200) }), "\x1b[48;5;200m"},
		{"bg rgb", def, with(func(s *cell.Style) { s.Bg = cell.NewColorRGB(255, 0, 10) }), "\x1b[48;2;255;0;10m"},
		{"fg back to default", with(func(s *cell.Style) { s.Fg = cell.NewColorANSI(1) }), def, "\x1b[39m"},
		{"bg back to default", with(func(s *cell.Style) { s.Bg = cell.NewColorANSI(1) }), def, "\x1b[49m"},
		{"every modifier", def, with(func(s *cell.Style) {
			s.Modifier |= cell.ModifierBold | cell.ModifierDim | cell.ModifierItalic | cell.ModifierUnderline |
				cell.ModifierBlink | cell.ModifierReverse | cell.ModifierHidden | cell.ModifierStrikethrough |
				cell.ModifierDoubleUnderline | cell.ModifierUndercurl
		}), "\x1b[1;2;3;4;5;7;8;9;21m\x1b[4:3m"},
		{"one added to one kept", with(func(s *cell.Style) { s.Modifier |= cell.ModifierBold }),
			with(func(s *cell.Style) { s.Modifier |= cell.ModifierBold | cell.ModifierItalic }), "\x1b[3m"},
		{"removed modifier is turned off alone when that is shorter",
			with(func(s *cell.Style) {
				s.Modifier |= cell.ModifierBold | cell.ModifierItalic
				s.Fg = cell.NewColorANSI(2)
			}),
			with(func(s *cell.Style) {
				s.Modifier |= cell.ModifierItalic
				s.Fg = cell.NewColorANSI(2)
			}), "\x1b[22m"},
	}
	for _, c := range cases {
		out, got := appendStyle(nil, c.cur, c.tgt, true, true, false, nil)
		if string(out) != c.want {
			t.Errorf("%s: %q, want %q", c.name, out, c.want)
		}
		if got != c.tgt {
			t.Errorf("%s: returned style %+v, want %+v", c.name, got, c.tgt)
		}
	}
}

// A reset to drop a modifier does not close a hyperlink: SGR 0 leaves OSC 8
// alone, so the returned style keeps the link it had.
func TestAppendStyleRawResetKeepsTheLink(t *testing.T) {
	var cur, tgt cell.Style
	cur.Reset()
	tgt.Reset()
	cur.Link, tgt.Link = 7, 7
	cur.Modifier |= cell.ModifierBold
	out, got := appendStyle(nil, cur, tgt, true, true, true, nil)
	if string(out) != "\x1b[m" || got.Link != 7 {
		t.Fatalf("out %q link %d, want a bare reset and link 7", out, got.Link)
	}
}

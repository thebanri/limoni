package widgets

import (
	"testing"

	"github.com/thebanri/limoni/core/cell"
)

// Each SGR attribute turns on, and its "off" code returns to the line's
// base rather than to nothing; underline styles replace one another.
func TestApplySGROnAndOff(t *testing.T) {
	var base cell.Style
	base.Reset()
	base.Modifier |= cell.ModifierItalic
	base.Fg = cell.NewColorANSI(6)
	base.Bg = cell.NewColorANSI(4)

	on := []struct {
		params string
		mod    cell.Modifier
	}{
		{"1", cell.ModifierBold}, {"2", cell.ModifierDim}, {"4", cell.ModifierUnderline},
		{"4:2", cell.ModifierDoubleUnderline}, {"4:3", cell.ModifierUndercurl}, {"21", cell.ModifierDoubleUnderline},
		{"5", cell.ModifierBlink}, {"6", cell.ModifierBlink}, {"7", cell.ModifierReverse},
		{"8", cell.ModifierHidden}, {"9", cell.ModifierStrikethrough},
	}
	for _, c := range on {
		if got := applySGR(c.params, base, base); got.Modifier&c.mod == 0 {
			t.Errorf("SGR %s did not set %v", c.params, c.mod)
		}
	}
	if got := applySGR("4:2;4", base, base); got.Modifier&cell.ModifierDoubleUnderline != 0 || got.Modifier&cell.ModifierUnderline == 0 {
		t.Error("a plain underline did not replace the double one")
	}

	all := applySGR("1;3;4;5;7;8;9;31;42", base, base)
	off := applySGR("22;23;24;25;27;28;29;39;49", all, base)
	if off != base {
		t.Errorf("off codes: %+v, want the base %+v (italic kept: it is the base's)", off, base)
	}
	if got := applySGR("93;104", base, base); got.Fg != cell.NewColorANSI(11) || got.Bg != cell.NewColorANSI(12) {
		t.Errorf("bright colours: %+v", got)
	}
	colours := []struct {
		params string
		fg, bg cell.Color
	}{
		{"38;5;300", cell.NewColorANSI(255), base.Bg},
		{"38:5:42", cell.NewColorANSI(42), base.Bg},
		{"48:2::1:2:3", base.Fg, cell.NewColorRGB(1, 2, 3)},
		{"48:2:4:5:6", base.Fg, cell.NewColorRGB(4, 5, 6)},
		{"38;2;999;0;0;1", cell.NewColorRGB(255, 0, 0), base.Bg},
		{"38:9", base.Fg, base.Bg},
		{"38;7;1", base.Fg, base.Bg},
	}
	for _, c := range colours {
		got := applySGR(c.params, base, base)
		if got.Fg != c.fg || got.Bg != c.bg {
			t.Errorf("SGR %s: fg %v bg %v, want %v %v", c.params, got.Fg, got.Bg, c.fg, c.bg)
		}
	}
	// After the colour's own numbers, the next parameter is an attribute.
	if got := applySGR("38;2;999;0;0;1", base, base); got.Modifier&cell.ModifierBold == 0 {
		t.Error("the parameter after an RGB colour was lost")
	}
}

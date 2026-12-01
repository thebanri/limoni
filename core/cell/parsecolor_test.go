package cell

import "testing"

// Colours in rich-text tags: #rrggbb, #rgb, a palette number, or one of the
// sixteen names; anything else is the default colour.
func TestParseColor(t *testing.T) {
	cases := map[string]Color{
		"#0a141e": NewColorRGB(10, 20, 30),
		"#f80":    NewColorRGB(255, 136, 0),
		"208":     NewColorANSI(208),
		"Black":   NewColorANSI(0), "red": NewColorANSI(1), "green": NewColorANSI(2), "yellow": NewColorANSI(3),
		"blue": NewColorANSI(4), "magenta": NewColorANSI(5), "cyan": NewColorANSI(6), "white": NewColorANSI(7),
		"brightblack": NewColorANSI(8), "brightred": NewColorANSI(9), "brightgreen": NewColorANSI(10),
		"brightyellow": NewColorANSI(11), "brightblue": NewColorANSI(12), "brightmagenta": NewColorANSI(13),
		"brightcyan": NewColorANSI(14), "BrightWhite": NewColorANSI(15),
		"256": NewColorDefault(), "#12345": NewColorDefault(), "teal": NewColorDefault(),
	}
	for in, want := range cases {
		if got := parseColor(in); got != want {
			t.Errorf("parseColor(%q) = %v, want %v", in, got, want)
		}
	}
}

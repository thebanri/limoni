package backdrop

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/thebanri/limoni/core/cell"
)

// escape measures CSI sequences (with their parameters and final byte), OSC
// strings ended by BEL or ST, two-byte escapes, and a sequence cut short.
func TestEscapeLengths(t *testing.T) {
	cases := []struct {
		s      string
		n      int
		params string
		final  byte
	}{
		{"\x1b[1;31mX", 7, "1;31", 'm'},
		{"\x1b[12", 4, "", 0},
		{"\x1b]0;title\x07X", 10, "", 0},
		{"\x1b]8;;u\x1b\\X", 8, "", 0},
		{"\x1b]8;;u", 6, "", 0},
		{"\x1b(BX", 2, "", 0},
		{"\x1b", 1, "", 0},
	}
	for _, c := range cases {
		n, params, final := escape(c.s)
		if n != c.n || params != c.params || final != c.final {
			t.Errorf("escape(%q) = %d %q %q, want %d %q %q", c.s, n, params, final, c.n, c.params, c.final)
		}
	}
}

// SGR sets and clears bold and colours: the sixteen by number, 256-colour
// and RGB forms, and the defaults; palette colours become xterm's RGB.
func TestApplySGR(t *testing.T) {
	rgb := cell.NewColorRGB
	cases := []struct {
		params string
		from   artCell
		want   artCell
	}{
		{"1;31", artCell{}, artCell{bold: true, fg: rgb(205, 0, 0)}},
		{"22;39;49", artCell{bold: true, fg: rgb(1, 1, 1), bg: rgb(1, 1, 1)}, artCell{}},
		{"", artCell{bold: true, fg: rgb(1, 1, 1)}, artCell{}},
		{"94;102", artCell{}, artCell{fg: rgb(92, 92, 255), bg: rgb(0, 255, 0)}},
		{"44", artCell{}, artCell{bg: rgb(0, 0, 238)}},
		{"38;5;196", artCell{}, artCell{fg: rgb(255, 0, 0)}},
		{"48;5;16", artCell{}, artCell{bg: rgb(0, 0, 0)}},
		{"38;5;67", artCell{}, artCell{fg: rgb(95, 135, 175)}},
		{"38;5;244", artCell{}, artCell{fg: rgb(128, 128, 128)}},
		{"38:2:10:20:30", artCell{}, artCell{fg: rgb(10, 20, 30)}},
		{"48;2;1;2;3", artCell{}, artCell{bg: rgb(1, 2, 3)}},
		{"38;9", artCell{}, artCell{}},
	}
	for _, c := range cases {
		if got := applySGR(c.from, c.params); got != c.want {
			t.Errorf("SGR %q = %+v, want %+v", c.params, got, c.want)
		}
	}
	if xterm(-1) != 0 || xterm(256) != 0 {
		t.Error("an out-of-range palette index has a colour")
	}
}

// LoadArt reads a file and names it in its errors.
func TestLoadArt(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "a.art")
	if err := os.WriteFile(good, []byte("\x1b[31mhi\x1b[0m\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if a, err := LoadArt(good); err != nil || a == nil {
		t.Fatalf("load: %v", err)
	}
	if _, err := LoadArt(filepath.Join(dir, "none.art")); err == nil {
		t.Fatal("a missing file loaded")
	}
	bad := filepath.Join(dir, "bad.art")
	if err := os.WriteFile(bad, []byte("@fps nope\nx\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadArt(bad); err == nil || !strings.Contains(err.Error(), bad) {
		t.Fatalf("a bad file: %v, want an error naming it", err)
	}
}

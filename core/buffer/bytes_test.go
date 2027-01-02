package buffer

import (
	"fmt"
	"math/rand"
	"testing"

	"github.com/thebanri/limoni/core/cell"
)

// Frame after frame of styled words, blank runs, bars and wide characters,
// with a little or a lot changed each time: the bytes must rebuild every cell
// and every style that shows, whichever moves and encodings the diff chose.
func TestDiffRebuildsStyledFrames(t *testing.T) {
	rng := rand.New(rand.NewSource(3))
	mods := []cell.Modifier{0, 0, 0, cell.ModifierBold, cell.ModifierDim, cell.ModifierBold | cell.ModifierItalic, cell.ModifierUnderline,
		cell.ModifierReverse, cell.ModifierUndercurl, cell.ModifierStrikethrough | cell.ModifierBlink, cell.ModifierDoubleUnderline | cell.ModifierBold}
	colors := []cell.Color{0, 0, cell.NewColorANSI(3), cell.NewColorRGB(1, 20, 200), cell.NewColorRGB(137, 180, 250)}
	words := []string{"a", "word", "世界", "──────────", "      ", "                    ", "| |", "xxxxxxxxx", "42%"}
	for trial := range 600 {
		w, h := 5+rng.Intn(60), 1+rng.Intn(14)
		area := cell.NewRect(0, 0, uint16(w), uint16(h))
		front, back, screen := NewBuffer(area), NewBuffer(area), newVT(t, w, h)
		opts := DiffOptions{TrueColor: true, Colors256: true, EraseChar: rng.Intn(4) > 0, RepeatChar: rng.Intn(2) > 0,
			ScrollRegions: rng.Intn(2) > 0, InsertDelete: rng.Intn(2) > 0}
		for frame := range 12 {
			for range rng.Intn([]int{3, 12, 60}[rng.Intn(3)]) {
				s := cell.Style{Fg: colors[rng.Intn(len(colors))], Bg: colors[rng.Intn(len(colors))], Modifier: mods[rng.Intn(len(mods))]}
				front.SetString(uint16(rng.Intn(w)), uint16(rng.Intn(h)), words[rng.Intn(len(words))], s)
			}
			was := fmt.Sprint(back.Snapshot())
			out, err := DiffWithOptions(front, back, nil, opts)
			if err != nil {
				t.Fatal(err)
			}
			screen.feed(out)
			if x, y, ok := screen.matches(front); !ok {
				t.Fatalf("trial %d frame %d (%dx%d, %+v): the screen differs at %d,%d: %q %+v, want %+v\noutput %q\nwas\n%s\nwant\n%s", trial, frame, w, h, opts,
					x, y, screen.cells[y*w+x], screen.styles[y*w+x], front.Content[y*w+x], out, was, front.Snapshot())
			}
			if x, y, ok := screen.matches(back); !ok {
				t.Fatalf("trial %d frame %d: back does not describe the screen at %d,%d", trial, frame, x, y)
			}
		}
	}
}

// Terminals disagree on how wide an emoji is, so after one the cursor is not
// counted from: the next row is reached by its address.
func TestMoveAfterAnEmojiIsAnAddress(t *testing.T) {
	area := cell.NewRect(0, 0, 40, 4)
	front, back := NewBuffer(area), NewBuffer(area)
	front.SetString(10, 1, "🎉", cell.Style{})
	front.SetString(12, 2, "x", cell.Style{})
	out, _ := DiffWithOptions(front, back, nil, DiffOptions{TrueColor: true, EraseChar: true})
	if want := "\x1b[2;11H🎉\x1b[3;13Hx"; string(out) != want {
		t.Errorf("got %q, want %q", out, want)
	}
}

// The first change can be near row 9999 even though the cursor has
// no known position in this frame.
func TestSparseFirstChangeOnATallScreen(t *testing.T) {
	const w, h = 2, 10001
	area := cell.NewRect(0, 0, w, h)
	front, back := NewBuffer(area), NewBuffer(area)
	front.SetString(0, h-1, "x", cell.Style{})
	out, err := Diff(front, back, nil, true, true)
	if err != nil {
		t.Fatal(err)
	}
	screen := newVT(t, w, h)
	screen.feed(out)
	if x, y, ok := screen.matches(front); !ok {
		t.Fatalf("screen differs at %d,%d after %q", x, y, out)
	}
}

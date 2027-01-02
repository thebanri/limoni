package buffer

import (
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/thebanri/limoni/core/cell"
)

// plainString writes s the way SetStringWithin is documented to, a cell at a
// time through SetCell, which knows nothing of what was drawn before.
func plainString(b *Buffer, x, y uint16, s string, style cell.Style, maxWidth uint16) uint16 {
	if x >= b.Area.Width || y >= b.Area.Height {
		return 0
	}
	clip := b.Clip()
	if y < clip.Y || y >= clip.Y+clip.Height {
		return 0
	}
	limit, at := uint16(min(int(x)+int(maxWidth), int(clip.X)+int(clip.Width))), x
	for s != "" && at < limit {
		cluster, w, rest := cell.NextCluster(s)
		s = rest
		if w == 0 {
			continue
		}
		if at+uint16(w) > limit {
			break
		}
		if at >= clip.X {
			b.SetCell(at, y, cell.Cell{Content: cell.ClusterContent(cluster, w), Style: style})
		}
		at += uint16(w)
	}
	return at - x
}

// Strings kept from earlier frames come out as if drawn afresh, whatever
// else is drawn over, under and beside them, through clips and resizes.
func TestKeptTextIsWhatWouldBeDrawn(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	texts := []string{"short", "", "a line of plain text that goes on for a while", "a line of plain text that goes on for a whilE",
		"çok dilli: merhaba, 世界 и мир 👩‍👩‍👧 done", "👩‍👩‍👧👩‍👩‍👧👩‍👩‍👧 family", "日本語のテキストはセルを二つずつ使う", "tab\tand\x1bcontrol\x00 in a string",
		"bad \xff byte and \ufffd in the middle", "e\u0301e\u0301e\u0301 combining accents here", strings.Repeat("long ", 80), "                         ", "🇹🇷🇹🇷🇹🇷🇹🇷🇹🇷 flags and 1️⃣ keys"}
	styles := []cell.Style{{}, {Fg: cell.NewColorRGB(1, 2, 3)}, {Bg: cell.NewColorRGB(9, 9, 9)}, {Modifier: cell.ModifierBold}}
	sizes := []cell.Rect{{Width: 40, Height: 6}, {Width: 40, Height: 9}, {Width: 23, Height: 6}, {Width: 3, Height: 2}}
	got, want := NewBuffer(sizes[0]), NewBuffer(sizes[0])
	copies := 0
	for frame := range 200000 {
		if frame%97 == 0 {
			size := sizes[rng.IntN(len(sizes))]
			got.Resize(size)
			want.Resize(size)
		}
		if rng.IntN(20) > 0 {
			got.Clear()
			want.Clear()
		}
		got.ClearClip()
		want.ClearClip()
		if rng.IntN(4) == 0 {
			r := cell.NewRect(uint16(rng.IntN(20)), uint16(rng.IntN(3)), uint16(rng.IntN(30)), uint16(rng.IntN(6)))
			got.SetClip(r)
			want.SetClip(r)
		}
		for range rng.IntN(8) {
			x, y := []uint16{0, 0, 1, 13, 25, 39}[rng.IntN(6)], uint16(rng.IntN(7))
			style := styles[max(rng.IntN(12)-8, 0)] // mostly the same, as in an application
			if rng.IntN(5) == 0 {
				c := cell.Cell{Content: []rune{'x', '世', ' '}[rng.IntN(3)], Style: style}
				got.SetCell(x, y, c)
				want.SetCell(x, y, c)
				continue
			}
			s, w := texts[(frame/40+rng.IntN(3))%len(texts)], []uint16{80, 80, 80, 10, 20, 21, 65535}[rng.IntN(7)]
			if g, p := got.SetStringWithin(x, y, s, style, w), plainString(want, x, y, s, style, w); g != p {
				t.Fatalf("frame %d: %q at %d,%d in %d took %d columns, want %d", frame, s, x, y, w, g, p)
			}
		}
		if !slices.Equal(got.Content, want.Content) {
			t.Fatalf("frame %d:\n%s\nwant\n%s", frame, got.Snapshot(), want.Snapshot())
		}
		for i := range got.memo.slots {
			if got.memo.slots[i].filled {
				copies++
			}
		}
	}
	if copies == 0 {
		t.Error("nothing was ever kept: the test tests nothing")
	}
}

// The same text again is a copy, and neither it nor new text allocates.
func TestKeptTextDoesNotAllocate(t *testing.T) {
	b := NewBuffer(cell.NewRect(0, 0, 80, 24))
	lines := []string{strings.Repeat("new text ", 8), strings.Repeat("metin 世界 ", 6)}
	n := 0
	draw := func() {
		b.Clear()
		for y := range uint16(24) {
			b.SetString(0, y, lines[(n/3+int(y))%2], cell.Style{})
		}
		n++
	}
	draw()
	if a := testing.AllocsPerRun(100, draw); a != 0 {
		t.Errorf("%v allocations a frame", a)
	}
}

// BenchmarkTypeALetter is a full screen of text drawn again, as every frame
// is, with one letter more on its last row.
func BenchmarkTypeALetter(b *testing.B) {
	front, back := NewBuffer(cell.NewRect(0, 0, 80, 24)), NewBuffer(cell.NewRect(0, 0, 80, 24))
	rows := make([]string, 23)
	for i := range rows {
		rows[i] = strings.Repeat([]string{"plain text ", "metin 世界 👩‍👩‍👧 "}[i%2], 7)
	}
	typed := strings.Repeat("the quick brown fox ", 4)[:78]
	var out []byte
	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		front.Clear()
		for y, row := range rows {
			front.SetString(0, uint16(y), row, cell.Style{})
		}
		front.SetString(0, 23, typed[:i%len(typed)+1], cell.Style{})
		out, _ = Diff(front, back, out[:0], true, true)
	}
}

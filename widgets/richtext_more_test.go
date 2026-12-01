package widgets

import (
	"testing"

	"github.com/thebanri/limoni/core/buffer"
	"github.com/thebanri/limoni/core/cell"
)

// Wrapping goes by grapheme cluster: an accent written as a combining mark
// stays on its letter (it used to be dropped as a zero-width rune), and a
// CRLF breaks the line like a LF.
func TestTextWrapKeepsClusters(t *testing.T) {
	accent := "e" + string(rune(0x301))
	txt := NewText(NewLine(NewSpan("ab"+accent+"cd\r\nx", cell.Style{}))).WithWrap(true)
	lines := wrapTextLines(txt.Lines, 3)
	var got []string
	for _, l := range lines {
		s := ""
		for _, sp := range l.Spans {
			s += sp.Text
		}
		got = append(got, s)
	}
	want := []string{"ab" + accent, "cd", "x"}
	if len(got) != len(want) {
		t.Fatalf("lines %q, want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("lines %q, want %q", got, want)
		}
	}
	if w, h := txt.SizeHint(cell.NewRect(0, 0, 3, 10)); w != 3 || h != 3 {
		t.Fatalf("size at 3 columns: %dx%d", w, h)
	}
	if m := txt.Measure(cell.NewRect(0, 0, 3, 2)); m.IdealHeight != 2 || m.MaxWidth != 3 {
		t.Fatalf("measure: %+v", m)
	}
	if wrapTextLines(txt.Lines, 0) != nil {
		t.Fatal("wrapped into no width")
	}
}

// Lines align inside the area; a span with a role takes the theme's style
// under its own; a clickable span registers its cells; an ID makes the
// text focusable, its focused style applied when it has focus.
func TestTextAlignRolesAndClicks(t *testing.T) {
	area := cell.NewRect(0, 0, 8, 2)
	for _, c := range []struct {
		align TextAlignment
		x     uint16
	}{{AlignTextLeft, 0}, {AlignTextCenter, 3}, {AlignTextRight, 6}} {
		buf := buffer.NewBuffer(area)
		NewText(NewLine(NewSpan("hi", cell.Style{}))).WithAlignment(c.align).Draw(cell.NewContext(area, cell.Style{}), buf)
		if buf.Get(c.x, 0).Content != 'h' {
			t.Errorf("alignment %d: 'h' not at %d", c.align, c.x)
		}
	}

	clicked := false
	link := Span{Text: "go", Role: "accent", OnClick: func() { clicked = true }}
	txt := NewText(NewLine(NewSpan("> ", cell.Style{}), link)).WithID("t").
		WithStyle(cell.Style{Bg: cell.NewColorANSI(1)}).WithFocusedStyle(cell.Style{Fg: cell.NewColorANSI(2)})
	ctx := cell.NewContext(area, cell.Style{})
	ctx.FocusedID = "t"
	ctx.ThemeStyle = func(role string) cell.Style {
		if role == "accent" {
			return cell.Style{Fg: cell.NewColorANSI(9)}
		}
		return cell.Style{}
	}
	var focusReg string
	var regions []cell.Rect
	var handlers []func()
	ctx.RegisterFocus = func(id string) { focusReg = id }
	ctx.RegisterClick = func(r cell.Rect, h func()) { regions = append(regions, r); handlers = append(handlers, h) }
	ctx.SetFocus = func(string) {}
	buf := buffer.NewBuffer(area)
	txt.Draw(ctx, buf)
	if focusReg != "t" {
		t.Fatalf("focus registered %q", focusReg)
	}
	if buf.Get(0, 0).Style.Fg != cell.NewColorANSI(2) || buf.Get(0, 0).Style.Bg != cell.NewColorANSI(1) {
		t.Fatalf("plain span style %+v", buf.Get(0, 0).Style)
	}
	if buf.Get(2, 0).Style.Fg != cell.NewColorANSI(9) {
		t.Fatalf("role style not applied: %+v", buf.Get(2, 0).Style)
	}
	// One click for focus (the whole area), one for the span.
	found := false
	for i, r := range regions {
		if r == cell.NewRect(2, 0, 2, 1) {
			handlers[i]()
			found = true
		}
	}
	if !found || !clicked {
		t.Fatalf("span click regions %+v", regions)
	}
}

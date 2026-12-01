package terminal

import (
	"strings"
	"testing"

	"github.com/thebanri/limoni/core/cell"
	"github.com/thebanri/limoni/core/driver"
	"github.com/thebanri/limoni/widgets"
)

func frontRow(term *Terminal, y uint16) string {
	var b strings.Builder
	for x := uint16(0); x < term.FrontBuffer().Area.Width; x++ {
		b.WriteRune(term.FrontBuffer().Get(x, y).Content)
	}
	return b.String()
}

// Debug mode outlines every widget, labels it with its type, size and
// layer, and lets a widget drawn later cover the outline of one below.
func TestDebugOverlayOutlinesAndLabelsWidgets(t *testing.T) {
	t.Setenv("LIMONI_PROBE", "0")
	b := driver.NewPortableBackend(driver.NewMemoryTerminalIO(nil, 80, 10))
	if err := b.Setup(); err != nil {
		t.Fatal(err)
	}
	term, err := New(b)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = term.Close() }()
	term.SetDebugMode(true)
	if !term.DebugMode() {
		t.Fatal("DebugMode() = false after SetDebugMode(true)")
	}

	err = term.Draw(func(f *Frame) {
		f.RenderWidget(&widgets.Paragraph{Text: "a"}, cell.NewRect(0, 0, 12, 4))
		f.RenderWidget(&widgets.Paragraph{Text: "b"}, cell.NewRect(6, 2, 10, 4))
		f.RenderWidget(&widgets.Paragraph{Text: "1\n2\n3\n4\n5"}, cell.NewRect(0, 7, 80, 3))
	})
	if err != nil {
		t.Fatal(err)
	}
	at := func(x, y uint16) rune { return term.FrontBuffer().Get(x, y).Content }

	if at(0, 0) != '┌' || at(11, 0) != '┐' || at(0, 3) != '└' {
		t.Fatalf("first box corners = %q %q %q", at(0, 0), at(11, 0), at(0, 3))
	}
	if at(0, 1) != '╎' || at(5, 3) != '╌' {
		t.Fatalf("first box edges = %q %q", at(0, 1), at(5, 3))
	}
	// The second box was drawn later at the same layer: its area hides the
	// first box's bottom-right corner, its own corners show.
	if at(11, 3) == '┘' {
		t.Fatal("the first box's corner shows through the box drawn over it")
	}
	if at(6, 2) != '┌' || at(15, 5) != '┘' || at(6, 3) != '╎' {
		t.Fatalf("second box corners = %q %q %q", at(6, 2), at(15, 5), at(6, 3))
	}
	if row := frontRow(term, 0); !strings.Contains(row, "Paragraph") {
		t.Fatalf("label row = %q, want the widget type", row)
	}
	if row := frontRow(term, 7); !strings.Contains(row, "[80x3 m:1x3 z:0 ") {
		t.Fatalf("label row = %q, want size, measure and layer", row)
	}
	if st := term.FrontBuffer().Get(0, 0).Style; st.Fg != cell.NewColorRGB(255, 0, 255) {
		t.Fatalf("outline colour = %+v", st.Fg)
	}
}

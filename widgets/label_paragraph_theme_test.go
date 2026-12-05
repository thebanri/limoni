package widgets_test

import (
	"testing"

	"github.com/thebanri/limoni/core/buffer"
	"github.com/thebanri/limoni/core/cell"
	"github.com/thebanri/limoni/core/terminal"
	"github.com/thebanri/limoni/testkit"
	"github.com/thebanri/limoni/widgets"
)

func TestLabelParagraphFrameTheme(t *testing.T) {
	custom := cell.Style{Fg: cell.NewColorRGB(240, 80, 120), Modifier: cell.ModifierItalic}
	var colours []cell.Color
	for _, preset := range []struct {
		name  string
		theme widgets.Theme
	}{{"dark", widgets.DarkTheme()}, {"light", widgets.LightTheme()}} {
		t.Run(preset.name, func(t *testing.T) {
			surface := preset.theme.RoleStyle("surface")
			for _, tc := range []struct {
				name    string
				widget  widgets.Widget
				focused bool
				want    cell.Style
			}{
				{name: "label", widget: widgets.NewLabel("Hi"), want: surface},
				{name: "label explicit", widget: widgets.NewLabel("Hi").WithStyle(custom), want: surface.Merge(custom)},
				{name: "paragraph", widget: widgets.NewParagraph("Hi").WithID("p"), want: surface},
				{name: "paragraph focused", widget: widgets.NewParagraph("Hi").WithID("p"), focused: true, want: surface.Merge(preset.theme.Focus)},
				{name: "paragraph explicit", widget: widgets.NewParagraph("Hi").WithID("p").WithStyle(custom), focused: true, want: surface.Merge(custom)},
				{name: "paragraph explicit focus", widget: widgets.NewParagraph("Hi").WithID("p").WithFocusedStyle(custom), focused: true, want: surface.Merge(custom)},
			} {
				t.Run(tc.name, func(t *testing.T) {
					term := testkit.NewTerminal(10, 2)
					term.Draw(func(f *terminal.Frame) {
						f.SetTheme(preset.theme)
						if tc.focused {
							f.FocusManager.SetFocused("p")
						}
						f.RenderWidget(tc.widget, term.Area())
					})
					if got := term.Frame().Buffer.CellAt(0, 0); got.Content != 'H' || got.Style != tc.want {
						t.Errorf("cell = %+v; want 'H' with %+v", got, tc.want)
					}
					if tc.name == "label" {
						colours = append(colours, term.Frame().Buffer.CellAt(0, 0).Style.Fg)
					}
				})
			}
		})
	}
	if len(colours) != 2 || colours[0] == colours[1] {
		t.Fatalf("label colours under the two themes = %v; want two different colours", colours)
	}
}

// The theme's text role is the bottom layer: it colours text that nothing
// above it colours, and a parent's colour or the widget's own style wins
// over it.
func TestLabelParagraphTextUnderTheParentColour(t *testing.T) {
	theme := widgets.DarkTheme()
	red := cell.NewColorRGB(255, 0, 0)
	green := cell.NewColorRGB(0, 255, 0)
	for _, tc := range []struct {
		name   string
		parent cell.Style
		style  cell.Style
		want   cell.Color
	}{
		{"no parent colour", cell.Style{}, cell.Style{}, theme.Colors.Text},
		{"parent colour", cell.Style{Fg: red}, cell.Style{}, red},
		{"own colour", cell.Style{Fg: red}, cell.Style{Fg: green}, green},
		{"own background only", cell.Style{}, cell.Style{Bg: green}, theme.Colors.Text},
	} {
		t.Run(tc.name, func(t *testing.T) {
			area := cell.NewRect(0, 0, 10, 1)
			for _, w := range []widgets.Widget{
				widgets.NewLabel("Hi").WithStyle(tc.style),
				widgets.NewParagraph("Hi").WithStyle(tc.style),
			} {
				buf := buffer.NewBuffer(area)
				ctx := cell.NewContext(area, tc.parent)
				ctx.ThemeStyle = theme.RoleStyle
				w.Draw(ctx, buf)
				if got := buf.CellAt(0, 0).Style.Fg; got != tc.want {
					t.Errorf("%T: foreground %v; want %v", w, got, tc.want)
				}
			}
		})
	}
}

// Without a theme, both draw as before: in the parent's style, and a
// focused paragraph without a FocusedStyle looks like an unfocused one.
func TestLabelParagraphWithoutTheme(t *testing.T) {
	for _, w := range []widgets.Widget{widgets.NewLabel("Hi"), widgets.NewParagraph("Hi").WithID("p")} {
		term := testkit.NewTerminal(10, 1)
		term.Draw(func(f *terminal.Frame) {
			f.FocusManager.SetFocused("p")
			f.RenderWidget(w, term.Area())
		})
		if got := term.Frame().Buffer.CellAt(0, 0).Style; got.Fg.Type() != cell.ColorDefault || got.Modifier != 0 {
			t.Errorf("%T without a theme drew with %+v; want the default style", w, got)
		}
	}
}

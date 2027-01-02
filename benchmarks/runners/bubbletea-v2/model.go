// Package bubbleteav2 exercises a Bubble Tea program, including its renderer.
// Run it with go test so that the program's ticker can use testing/synctest.
package bubbleteav2

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/thebanri/limoni/benchmarks"
)

type frame int
type draw func(step, height int) string

type model struct {
	draw         draw
	step, height int
}

func (model) Init() tea.Cmd { return nil }

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case frame:
		m.step = int(msg)
	case tea.WindowSizeMsg:
		m.height = msg.Height
	}
	return m, nil
}

func (m model) View() tea.View {
	var content string
	if m.step >= 0 { // The program starts on a blank alternate screen.
		content = m.draw(m.step, m.height)
	}
	v := tea.NewView(content)
	v.AltScreen = true
	return v
}

// As in the other runners, prepare the source rows before measurement.
// Joining or composing them into a view is part of each timed frame.
func sceneFor(s benchmarks.WorkloadSpec, text benchmarks.Scene, warmup int) (draw, bool) {
	steps := warmup + s.Iterations
	w, h := int(s.Width), int(s.Height)
	switch s.Name {
	case "text-heavy-120x40", "unicode-emoji":
		lines := text.Text
		if s.Name == "unicode-emoji" {
			lines = text.Unicode
		}
		pages := make([][]string, benchmarks.ScenePages)
		for i := range pages {
			pages[i] = benchmarks.ScenePage(lines, i, h)
		}
		return pageView(pages), true
	case "typing", "log-append":
		rows := text.TypingRows
		if s.Name == "log-append" {
			rows = text.LogRows
		}
		pages := make([][]string, steps)
		for i := range pages {
			pages[i] = rows(i, h)
		}
		return pageView(pages), true
	case "virtual-1000000":
		rows := make([]string, steps*5+h)
		for i := range rows {
			rows[i] = benchmarks.VirtualRow(i)
		}
		return func(step, height int) string {
			start := step % steps * 5
			return strings.Join(rows[start:start+height], "\n")
		}, true
	case "resize":
		rows := benchmarks.ScenePage(text.Unicode, 0, h+10)
		return func(_, height int) string { return strings.Join(rows[:height], "\n") }, true
	case "single-cell-update":
		return func(step, _ int) string {
			if step%2 == 0 {
				return "Ynitial frame state"
			}
			return "Xnitial frame state"
		}, true
	case "full-redraw-120x40":
		return func(step, height int) string {
			var b strings.Builder
			line := strings.Repeat(string(rune('A'+step%26)), w)
			fmt.Fprintf(&b, "\x1b[38;2;%d;200;120m", step*3%256)
			for y := range height {
				if y > 0 {
					b.WriteByte('\n')
				}
				fmt.Fprintf(&b, "\x1b[48;2;20;20;%dm%s", y, line)
			}
			b.WriteString("\x1b[0m")
			return b.String()
		}, true
	case "hundred-layers":
		return layers(w, h), true
	case "empty-frame":
		return func(int, int) string { return "" }, false
	case "table-10000":
		// Plain rows have no grid or selection bar.
		rows := make([]string, s.Rows)
		for i := range rows {
			rows[i] = fmt.Sprintf("%-9d %-15s %s", i, "process", "running")
		}
		return func(step, height int) string {
			start := step%9900 + 1
			return "\x1b[1mID        Name            Status\x1b[0m\n" + strings.Join(rows[start:start+height-1], "\n")
		}, false
	case "mouse-hit-test", "async-update-burst", "native-image-capability":
		// Match Ultraviolet's fallback. A repaint cannot measure these operations.
		return func(step, _ int) string { return []string{"Value: 0", "Value: 1"}[step%2] }, false
	default:
		panic("unknown workload: " + s.Name)
	}
}

func pageView(pages [][]string) draw {
	return func(step, _ int) string { return strings.Join(pages[step%len(pages)], "\n") }
}

// Compose the same 100 overlapping, opaque boxes, in the same order.
func layers(w, h int) draw {
	var tops [100][]rune
	for i := range tops {
		title := fmt.Sprintf(" L%d ", i)
		tops[i] = []rune("┌─" + title + strings.Repeat("─", 7-len(title)) + "┐")
	}
	blank := []rune(strings.Repeat(strings.Repeat(" ", w)+"\n", h))
	cells := make([]rune, len(blank))
	return func(step, _ int) string {
		copy(cells, blank)
		for i, top := range tops {
			x, y := (i+step+1)%70, (i+step+1)%20
			pos := y*(w+1) + x
			copy(cells[pos:], top)
			copy(cells[pos+w+1:], []rune("│        │"))
			copy(cells[pos+2*(w+1):], []rune("└────────┘"))
		}
		return string(cells[:len(cells)-1])
	}
}

package benchmarks

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// Scene is the text every cross-framework runner draws, read from scene.json
// so that no runner can quietly draw less than another. The Ultraviolet and
// Ratatui runners are modules of their own and repeat the few lines below;
// benchmarks/runners/screens checks that the screens come out the same.
type Scene struct {
	Text    []string `json:"text"`    // up to 116 columns each
	Unicode []string `json:"unicode"` // up to 76 columns each, with emoji and CJK
}

// ScenePages is how many different pages text-heavy and unicode-emoji turn through.
const ScenePages = 16

// LoadScene reads scene.json.
func LoadScene(path string) (Scene, error) {
	var s Scene
	data, err := os.ReadFile(path)
	if err != nil {
		return s, err
	}
	err = json.Unmarshal(data, &s)
	return s, err
}

// ScenePage is page p of lines, height rows. Each page steps through the
// lines at its own stride, so turning a page rewrites it: no band of rows has
// only moved, which a diff with scroll regions would answer with a scroll.
func ScenePage(lines []string, p, height int) []string {
	page := make([]string, height)
	for y := range page {
		page[y] = lines[(y*(2+p%8)+p)%len(lines)]
	}
	return page
}

// VirtualRow is row i of the virtual-1000000 workload.
func VirtualRow(i int) string {
	return fmt.Sprintf("%-10s %-30s %s", fmt.Sprintf("#%06d", i), fmt.Sprintf("record %d", i), "viewport cache")
}

// LogRows is a log that has gained a line since step-1.
func (Scene) LogRows(step, height int) []string {
	rows := make([]string, height)
	for y := range rows {
		k := step + y
		rows[y] = fmt.Sprintf("12:%02d:%02d INFO  request %06d served in %3d ms", k/60%60, k%60, k, k*37%250)
	}
	return rows
}

const typed = "the quick brown fox jumps over the lazy dog and types one letter a frame"

// TypingRows is a screen of text over an input line that gains a letter a step.
func (s Scene) TypingRows(step, height int) []string {
	rows := make([]string, height)
	copy(rows, s.Unicode[:height-3])
	rows[height-2] = "> " + typed[:step%len(typed)+1]
	return rows
}

// DumpFrames writes the bytes of a workload's first 30 frames to
// dir/<implementation>-<workload>.ansi, for benchmarks/runners/screens.
func DumpFrames(dir, implementation string, spec WorkloadSpec, run func() []byte) error {
	var out []byte
	for range 30 {
		out = append(out, run()...)
	}
	return os.WriteFile(filepath.Join(dir, implementation+"-"+spec.Name+".ansi"), out, 0o644)
}

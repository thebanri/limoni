// Benchmark runner for Bubble Tea v2 / Ultraviolet.
//
// # Why this runner exists, and why it differs from the v1 runner
//
// The v1 runner (benchmarks/runners/bubbletea) measures Model.Update plus
// Model.View — that is, building the output string. It never invokes Bubble
// Tea's renderer, so the diffing and ANSI encoding are excluded. The Limoni
// runner, by contrast, measures widgets drawing into a cell buffer *and* the
// full buffer.Diff that produces the escape sequence stream.
//
// Those are different amounts of work, which makes v1-vs-Limoni numbers
// structurally unfair. This runner closes that gap by measuring the cell-based
// diffing layer directly: cells in, diffed ANSI bytes out, exactly like
// Limoni's runner. The screen writes into an in-memory buffer, not a PTY, so
// no terminal is required and no I/O latency is included on either side.
//
//	go run . -output ../../../benchmark-results/ultraviolet.json
//
// # Why this is labelled Ultraviolet and not Bubble Tea v2
//
// It measures what it links, and it does not link Bubble Tea. Nothing here
// imports charm.land/bubbletea/v2 — the earlier requirement in go.mod was
// unreferenced and `go mod tidy` removed it. What is exercised is
// uv.TerminalRenderer from github.com/charmbracelet/ultraviolet, set up and
// fed as Bubble Tea v2's own renderer does it: scroll optimization on, and
// only the rows whose text changed drawn again.
//
// That makes it a fair proxy for v2's rendering cost, and an unfair label for
// v2 itself: a Bubble Tea program also pays for its own runtime, message
// dispatch and view construction, none of which is measured here. Quoting
// these numbers as "Bubble Tea v2" would overclaim in one direction and
// underclaim in the other. The report's `target` field carries the exact
// Ultraviolet version, read from the binary's build info.
//
// # What earlier versions got wrong
//
// The first drove TerminalRenderer without clearing its touched marks and
// re-scanned every line every frame. The next drove TerminalScreen, believing
// Bubble Tea does; it does not, and the screen copies every cell on every
// frame and cannot scroll, which put a floor of ~90 µs under every workload.
// Its text scenes also filled the screen where Limoni's drew one line.
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"image/color"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"sort"
	"strings"
	"time"

	"github.com/charmbracelet/colorprofile"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

type spec struct {
	Name       string `json:"name"`
	Width      uint16 `json:"width"`
	Height     uint16 `json:"height"`
	Rows       int    `json:"rows"`
	Unicode    bool   `json:"unicode"`
	FullDraw   bool   `json:"full_draw"`
	Mouse      bool   `json:"mouse"`
	AsyncBurst int    `json:"async_burst"`
	OutputMode string `json:"output_mode"`
	ColorMode  string `json:"color_mode"`
	Iterations int    `json:"iterations"`
}

type summary struct {
	Frames        int     `json:"Frames"`
	P50NS         int64   `json:"P50NS"`
	P95NS         int64   `json:"P95NS"`
	P99NS         int64   `json:"P99NS"`
	MinNS         int64   `json:"MinNS"`
	MaxNS         int64   `json:"MaxNS"`
	MeanNS        int64   `json:"MeanNS"`
	StdDevNS      int64   `json:"StdDevNS"`
	BytesPerFrame float64 `json:"BytesPerFrame"`
	AllocBytes    uint64  `json:"AllocBytes"`
	Allocs        uint64  `json:"Allocs"`
}

type workload struct {
	Spec    spec    `json:"spec"`
	Summary summary `json:"summary"`
	// Comparable is false when a ratio against another implementation would
	// mislead. It travels with the data so a consumer cannot quote a ratio the
	// methodology disowns.
	Comparable bool `json:"comparable"`
}

// nonComparable lists workloads Ultraviolet has no equivalent for. Each is
// still measured and reported; none may be quoted as a ratio. Left unmarked,
// empty-frame alone yields a 4,380x "advantage" that is entirely an artifact
// of comparing a clean-frame fast path against an unconditional full-screen
// copy.
var nonComparable = map[string]bool{
	"empty-frame":             true,
	"mouse-hit-test":          true,
	"async-update-burst":      true,
	"native-image-capability": true,
	// Limoni's Table draws a grid and moves a selection bar; this scrolls
	// plain rows. Different screens, so no ratio.
	"table-10000": true,
}

type envMetadata struct {
	OS            string `json:"os"`
	Arch          string `json:"arch"`
	Go            string `json:"go,omitempty"`
	CPU           string `json:"cpu,omitempty"`
	Output        string `json:"output,omitempty"`
	ManifestHash  string `json:"manifest_hash,omitempty"`
	GitCommit     string `json:"git_commit,omitempty"`
	RunnerVersion string `json:"runner_version,omitempty"`
	WarmupCount   int    `json:"warmup_count,omitempty"`
	BuildMode     string `json:"build_mode,omitempty"`
	Measures      string `json:"measures,omitempty"`
	Target        string `json:"target,omitempty"`
}

// ultravioletVersion reports the Ultraviolet module version actually linked
// into this binary, read from the embedded build info. Hand-written version
// labels drift; this one cannot.
func ultravioletVersion() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return "unknown"
	}
	for _, dep := range info.Deps {
		if dep.Path == "github.com/charmbracelet/ultraviolet" {
			return dep.Path + " " + dep.Version
		}
	}
	return "unknown"
}

type report struct {
	Implementation string      `json:"implementation"`
	Environment    envMetadata `json:"environment"`
	Valid          bool        `json:"valid"`
	Workloads      []workload  `json:"workloads"`
}

const warmupIterations = 10

// truecolor keeps the color path identical to Limoni's runner, which diffs with
// trueColor and colors256 both enabled.
func truecolor(r, g, b uint8) color.Color { return color.RGBA{R: r, G: g, B: b, A: 0xff} }

// screen drives Ultraviolet the way Bubble Tea v2's renderer does
// (cursed_renderer.go in v2.4.2): a RenderBuffer diffed by TerminalRenderer,
// full screen, scroll optimization on, and a row whose text has not changed
// since the last frame is neither drawn nor marked as touched.
type screen struct {
	out  bytes.Buffer
	rend *uv.TerminalRenderer
	buf  uv.ScreenBuffer
	rows []string
}

func newScreen(w, h int) *screen {
	s := &screen{rows: make([]string, h)}
	s.rend = uv.NewTerminalRenderer(&s.out, uv.Environ{"TERM=xterm-256color", "COLORTERM=truecolor"})
	// Limoni's runner diffs in truecolor: pin the same profile rather than
	// letting environment sniffing decide, or byte counts do not compare.
	s.rend.SetColorProfile(colorprofile.TrueColor)
	s.rend.SetRelativeCursor(false)
	s.rend.SetFullscreen(true)
	s.rend.SetTabStops(-1)
	s.rend.SetScrollOptim(true)
	s.buf = uv.NewScreenBuffer(w, h)
	s.buf.Method = ansi.GraphemeWidth
	s.rend.Resize(w, h)
	s.rend.Erase()
	return s
}

func (s *screen) resize(w, h int) {
	s.rend.Resize(w, h)
	s.rend.Erase()
	s.buf.Touched = nil
	s.buf.Resize(w, h)
	s.rows = make([]string, h)
}

// setRow draws text as the whole of row y, unless it is there already.
func (s *screen) setRow(y int, text string, style uv.Style) {
	if s.rows[y] == text {
		return
	}
	s.rows[y] = text
	w := s.buf.Width()
	s.buf.Buffer.FillArea(nil, uv.Rect(0, y, w, 1))
	s.write(0, y, text, style)
	s.buf.TouchLine(0, y, w)
}

// write draws text over what is there, one grapheme cluster a cell.
func (s *screen) write(x, y int, text string, style uv.Style) {
	for text != "" {
		cluster, width := ansi.FirstGraphemeCluster(text, ansi.GraphemeWidth)
		text = text[len(cluster):]
		s.buf.Buffer.SetCell(x, y, &uv.Cell{Content: cluster, Style: style, Width: width})
		x += width
	}
}

// clear blanks the whole screen, for the scenes that do not draw in rows.
func (s *screen) clear() {
	s.buf.Clear()
	for y := 0; y < s.buf.Height(); y++ {
		s.buf.TouchLine(0, y, s.buf.Width())
	}
}

// frame diffs what was drawn and returns the bytes for the terminal.
func (s *screen) frame() []byte {
	s.out.Reset()
	s.rend.Render(s.buf.RenderBuffer)
	_ = s.rend.Flush()
	// The renderer reads these marks and leaves them: kept, every row ever
	// touched would be scanned again each frame.
	clear(s.buf.Touched)
	return s.out.Bytes()
}

func fill(s *screen, w, h int, content string, style func(y int) uv.Style) {
	for y := 0; y < h; y++ {
		cell := uv.Cell{Content: content, Style: style(y), Width: 1}
		for x := 0; x < w; x++ {
			s.buf.Buffer.SetCell(x, y, &cell)
		}
		s.buf.TouchLine(0, y, w)
	}
}

// sceneText is benchmarks.Scene, which this module cannot import; the screens
// that come out are compared by benchmarks/runners/screens.
type sceneText struct {
	Text    []string `json:"text"`
	Unicode []string `json:"unicode"`
}

const scenePages = 16

func scenePage(lines []string, p, height int) []string {
	page := make([]string, height)
	for y := range page {
		page[y] = lines[(y*(2+p%8)+p)%len(lines)]
	}
	return page
}

func virtualRow(i int) string {
	return fmt.Sprintf("%-10s %-30s %s", fmt.Sprintf("#%06d", i), fmt.Sprintf("record %d", i), "viewport cache")
}

func logRows(step, height int) []string {
	rows := make([]string, height)
	for y := range rows {
		k := step + y
		rows[y] = fmt.Sprintf("12:%02d:%02d INFO  request %06d served in %3d ms", k/60%60, k%60, k, k*37%250)
	}
	return rows
}

const typed = "the quick brown fox jumps over the lazy dog and types one letter a frame"

func typingRows(lines []string, step, height int) []string {
	rows := make([]string, height)
	copy(rows, lines[:height-3])
	rows[height-2] = "> " + typed[:step%len(typed)+1]
	return rows
}

// sceneFor returns what draws frame step. Text is formatted here, before the
// clock starts, as in the other runners.
func sceneFor(spec spec, text sceneText) func(s *screen, step int) {
	w, h := int(spec.Width), int(spec.Height)
	var frames [][]string
	switch spec.Name {
	case "text-heavy-120x40", "unicode-emoji":
		lines := text.Text
		if spec.Name == "unicode-emoji" {
			lines = text.Unicode
		}
		for p := 0; p < scenePages; p++ {
			frames = append(frames, scenePage(lines, p, h))
		}
	case "virtual-1000000":
		for i := 0; i < spec.Iterations; i++ {
			rows := make([]string, h)
			for y := range rows {
				rows[y] = virtualRow(i*5 + y)
			}
			frames = append(frames, rows)
		}
	case "log-append":
		for i := 0; i < spec.Iterations; i++ {
			frames = append(frames, logRows(i, h))
		}
	case "typing":
		for i := 0; i < spec.Iterations; i++ {
			frames = append(frames, typingRows(text.Unicode, i, h))
		}
	}
	if frames != nil {
		return func(s *screen, step int) {
			for y, row := range frames[step%len(frames)] {
				s.setRow(y, row, uv.Style{})
			}
		}
	}

	switch spec.Name {
	case "empty-frame":
		return func(*screen, int) {}

	case "full-redraw-120x40":
		return func(s *screen, step int) {
			fg := truecolor(uint8((step*3)%256), 200, 120)
			fill(s, w, h, string(rune('A'+(step%26))), func(y int) uv.Style {
				return uv.Style{Fg: fg, Bg: truecolor(20, 20, uint8(y))}
			})
		}

	case "single-cell-update":
		return func(s *screen, step int) {
			glyph := "Y"
			if step%2 == 1 {
				glyph = "X"
			}
			s.setRow(0, glyph+"nitial frame state", uv.Style{})
		}

	case "table-10000":
		rows := make([]string, 10000)
		for i := range rows {
			rows[i] = fmt.Sprintf("%-9d %-15s %s", i, "process", "running")
		}
		return func(s *screen, step int) {
			s.setRow(0, "ID        Name            Status", uv.Style{Attrs: 1})
			for y := 1; y < h; y++ {
				s.setRow(y, rows[step%9900+y], uv.Style{})
			}
		}

	case "hundred-layers":
		// Ultraviolet has no layers: 100 titled boxes drawn in order, moving
		// with the step, as in the Limoni and Ratatui runners.
		var tops [100]string
		for i := range tops {
			title := fmt.Sprintf(" L%d ", i)
			tops[i] = "┌─" + title + strings.Repeat("─", 7-len(title)) + "┐"
		}
		return func(s *screen, step int) {
			s.clear()
			for i := range tops {
				x, y := (i+step+1)%70, (i+step+1)%20
				s.write(x, y, tops[i], uv.Style{})
				s.write(x, y+1, "│        │", uv.Style{})
				s.write(x, y+2, "└────────┘", uv.Style{})
			}
		}

	case "resize":
		rows := scenePage(text.Unicode, 0, h+10)
		return func(s *screen, step int) {
			if step%2 == 1 {
				s.resize(w+20, h+10)
			} else {
				s.resize(w, h)
			}
			for y := range s.rows {
				s.setRow(y, rows[y], uv.Style{})
			}
		}

	default: // the workloads Ultraviolet has no equivalent for: a one-line repaint
		rows := [2]string{"Value: 0", "Value: 1"}
		return func(s *screen, step int) { s.setRow(0, rows[step%2], uv.Style{}) }
	}
}

func locateManifest() (string, []byte, error) {
	candidates := []string{
		"benchmarks/workloads.json",
		"../../workloads.json",
		"../../../workloads.json",
		"../../../benchmarks/workloads.json",
	}
	for _, path := range candidates {
		if data, err := os.ReadFile(path); err == nil {
			return path, data, nil
		}
	}
	return "", nil, fmt.Errorf("workloads.json not found in %v", candidates)
}

func main() {
	output := flag.String("output", "ultraviolet.json", "dashboard report path")
	flag.Parse()

	manifest, data, err := locateManifest()
	if err != nil {
		panic(err)
	}
	var text sceneText
	if raw, err := os.ReadFile(filepath.Join(filepath.Dir(manifest), "scene.json")); err != nil {
		panic(err)
	} else if err := json.Unmarshal(raw, &text); err != nil {
		panic(err)
	}
	var specs []spec
	if err := json.Unmarshal(data, &specs); err != nil {
		panic(err)
	}

	hash := sha256.Sum256(data)
	gitCommit := "unknown"
	if out, err := exec.Command("git", "rev-parse", "HEAD").Output(); err == nil {
		gitCommit = strings.TrimSpace(string(out))
	}

	result := report{
		Implementation: "ultraviolet",
		Environment: envMetadata{
			OS:            runtime.GOOS,
			Arch:          runtime.GOARCH,
			Go:            runtime.Version(),
			Output:        "memory",
			ManifestHash:  hex.EncodeToString(hash[:]),
			GitCommit:     gitCommit,
			RunnerVersion: "v4.0.0",
			WarmupCount:   warmupIterations,
			BuildMode:     "release",
			Measures:      "cells -> ultraviolet TerminalRenderer diff -> ANSI bytes",
			Target:        ultravioletVersion(),
		},
		Valid: true,
	}

	for _, item := range specs {
		w, h := int(item.Width), int(item.Height)
		if w == 0 {
			w = 120
		}
		if h == 0 {
			h = 40
		}

		scr := newScreen(w, h)
		draw := sceneFor(item, text)
		render := func(step int) int {
			draw(scr, step)
			return len(scr.frame())
		}

		if dir := os.Getenv("BENCH_DUMP"); dir != "" { // see benchmarks/runners/screens
			var out []byte
			for i := 0; i < 30; i++ {
				draw(scr, i)
				out = append(out, scr.frame()...)
			}
			if err := os.WriteFile(filepath.Join(dir, "ultraviolet-"+item.Name+".ansi"), out, 0o644); err != nil {
				panic(err)
			}
			continue
		}

		for i := 0; i < warmupIterations; i++ {
			render(i)
		}

		iterations := item.Iterations
		if iterations <= 0 {
			iterations = 1000
		}
		durations := make([]int64, iterations)
		var totalBytes int64

		var before, after runtime.MemStats
		runtime.GC()
		runtime.ReadMemStats(&before)

		for i := 0; i < iterations; i++ {
			start := time.Now()
			n := render(i)
			durations[i] = time.Since(start).Nanoseconds()
			totalBytes += int64(n)
		}

		runtime.ReadMemStats(&after)

		sort.Slice(durations, func(i, j int) bool { return durations[i] < durations[j] })
		var sum int64
		for _, d := range durations {
			sum += d
		}
		mean := sum / int64(len(durations))

		var variance float64
		for _, d := range durations {
			diff := float64(d - mean)
			variance += diff * diff
		}

		result.Workloads = append(result.Workloads, workload{
			Spec:       item,
			Comparable: !nonComparable[item.Name],
			Summary: summary{
				Frames:        iterations,
				P50NS:         durations[len(durations)*50/100],
				P95NS:         durations[len(durations)*95/100],
				P99NS:         durations[min(len(durations)*99/100, len(durations)-1)],
				MinNS:         durations[0],
				MaxNS:         durations[len(durations)-1],
				MeanNS:        mean,
				StdDevNS:      int64(math.Sqrt(variance / float64(len(durations)))),
				BytesPerFrame: float64(totalBytes) / float64(iterations),
				AllocBytes:    after.TotalAlloc - before.TotalAlloc,
				Allocs:        after.Mallocs - before.Mallocs,
			},
		})
	}

	if os.Getenv("BENCH_DUMP") != "" {
		return
	}

	f, err := os.Create(*output)
	if err != nil {
		panic(err)
	}
	defer f.Close()
	if err := json.NewEncoder(f).Encode(result); err != nil {
		panic(err)
	}
	fmt.Fprintf(os.Stderr, "wrote %s (%d workloads)\n", *output, len(result.Workloads))
}

// Command screens checks that the cross-framework runners draw the same thing.
//
// Twice a published ratio compared a full screen on one side with a line or
// two on the other. Each runner, started with BENCH_DUMP=<dir>, writes the
// bytes of every workload's first 30 frames there instead of measuring; this
// plays them into a terminal emulator and compares the text on screen.
// For the full redraw we also check the foreground and background colors.
//
//	BENCH_DUMP=/tmp/d <runner>   # limoni, ultraviolet, ratatui
//	go run . /tmp/d
//	go run . /tmp/d bubbletea-v2   # compare just this runner with Limoni
package main

import (
	"bytes"
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"

	"github.com/charmbracelet/x/vt"
)

type workload struct {
	name string
	w, h int
}

// The workloads whose ratios are compared, and their size.
var same = []workload{
	{"full-redraw-120x40", 120, 40},
	{"single-cell-update", 80, 24},
	{"text-heavy-120x40", 120, 40},
	{"unicode-emoji", 80, 24},
	{"virtual-1000000", 120, 40},
	{"hundred-layers", 80, 24},
	{"log-append", 120, 40},
	{"typing", 80, 24},
	{"resize", 100, 34}, // the 30th frame is the larger size
}

var rep = regexp.MustCompile(`([^\x00-\x7f])\x1b\[(\d+)b`)

func matches(c color.Color, want color.RGBA) bool {
	return c != nil && color.RGBAModel.Convert(c) == want
}

func screen(path string, s workload, mapNL bool) ([]string, error) {
	w, h := s.w, s.h
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	// The emulator's REP repeats the last ASCII character rather than the
	// last one printed: spell the repeats out.
	data = rep.ReplaceAllFunc(data, func(m []byte) []byte {
		sub := rep.FindSubmatch(m)
		n, _ := strconv.Atoi(string(sub[2]))
		return bytes.Repeat(sub[1], n+1)
	})
	term := vt.NewEmulator(w, h)
	// Grapheme clusters, as the runners assume (mode 2027).
	modes := "\x1b[?2027h"
	if mapNL {
		modes += "\x1b[20h" // Line Feed/New Line Mode
	}
	if _, err := term.Write(append([]byte(modes), data...)); err != nil {
		return nil, err
	}
	rows := make([]string, h)
	for y := range rows {
		var b strings.Builder
		for x := 0; x < w; {
			c := term.CellAt(x, y)
			if s.name == "full-redraw-120x40" {
				// The 30th frame has step 29. A missing color falls back to
				// the terminal default and can hide work from the comparison.
				fg := color.RGBA{R: 29 * 3, G: 200, B: 120, A: 255}
				bg := color.RGBA{R: 20, G: 20, B: uint8(y), A: 255}
				if c == nil || !matches(c.Style.Fg, fg) || !matches(c.Style.Bg, bg) {
					return nil, fmt.Errorf("%s at (%d, %d): expected foreground %v and background %v", filepath.Base(path), x, y, fg, bg)
				}
			}
			if c == nil || c.Content == "" {
				b.WriteByte(' ')
				x++
				continue
			}
			b.WriteString(c.Content)
			x += max(c.Width, 1)
		}
		rows[y] = strings.TrimRight(b.String(), " ")
	}
	return rows, nil
}

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: screens <dump dir> [runner ...]")
		os.Exit(2)
	}
	impls := os.Args[2:]
	if len(impls) == 0 {
		impls = []string{"ultraviolet", "ratatui"}
	}
	for _, name := range impls {
		switch name {
		case "ultraviolet", "ratatui", "bubbletea-v2":
		default:
			fmt.Fprintf(os.Stderr, "unknown comparison runner %q\n", name)
			os.Exit(2)
		}
	}
	impls = append([]string{"limoni"}, impls...)
	failed := false
	for _, s := range same {
		var want []string
		for _, impl := range impls {
			// With no input TTY Bubble Tea v2.0.9 assumes the terminal
			// maps LF to CRLF on Unix. Leave its emitted bytes intact.
			mapNL := impl == "bubbletea-v2" && runtime.GOOS != "windows"
			got, err := screen(filepath.Join(os.Args[1], impl+"-"+s.name+".ansi"), s, mapNL)
			if err != nil {
				fmt.Println(err)
				os.Exit(1)
			}
			if impl == "limoni" {
				want = got
				if strings.Join(got, "") == "" {
					fmt.Printf("FAIL %s: the screen is empty\n", s.name)
					failed = true
				}
				continue
			}
			for y := range want {
				if got[y] != want[y] {
					fmt.Printf("FAIL %s row %d\n  limoni      %q\n  %-11s %q\n", s.name, y, want[y], impl, got[y])
					failed = true
					break
				}
			}
		}
	}
	if failed {
		os.Exit(1)
	}
	fmt.Printf("ok: %d workloads draw the same screens\n", len(same))
}

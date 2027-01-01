// Command screens checks that the cross-framework runners draw the same thing.
//
// Twice a published ratio compared a full screen on one side with a line or
// two on the other. Each runner, started with BENCH_DUMP=<dir>, writes the
// bytes of every workload's first 30 frames there instead of measuring; this
// plays them into a terminal emulator and compares the text on screen.
//
//	BENCH_DUMP=/tmp/d <runner>   # limoni, ultraviolet, ratatui
//	go run . /tmp/d
package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/charmbracelet/x/vt"
)

// same lists the workloads whose ratios are published, and their size.
var same = []struct {
	name string
	w, h int
}{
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

func screen(path string, w, h int) ([]string, error) {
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
	if _, err := term.Write(append([]byte("\x1b[?2027h"), data...)); err != nil {
		return nil, err
	}
	rows := make([]string, h)
	for y := range rows {
		var b strings.Builder
		for x := 0; x < w; {
			c := term.CellAt(x, y)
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
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: screens <dump dir>")
		os.Exit(2)
	}
	failed := false
	for _, s := range same {
		var want []string
		for _, impl := range []string{"limoni", "ultraviolet", "ratatui"} {
			got, err := screen(filepath.Join(os.Args[1], impl+"-"+s.name+".ansi"), s.w, s.h)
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

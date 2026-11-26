//go:build unix

package main

import (
	"bytes"
	"encoding/base64"
	"image/png"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/vt"
)

// A sixel picture goes to a kitty terminal as a placement where the sixel
// would be, is cut as text covers its last row, and goes when written over;
// the program's own kitty commands pass through untouched.
func TestKittyOut(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { r.Close(); w.Close() })
	emu := vt.NewEmulator(80, 24)
	go io.Copy(io.Discard, emu)
	s := &session{out: w, emu: emu, cols: 80, rows: 24, cellW: 10, cellH: 20, pixels: true,
		kout: &kittyOut{placed: map[*picture]*kittyPlaced{}}}
	s.pics = pictures{emu: emu, byID: map[int]*picture{}}
	out := func(in string) string {
		t.Helper()
		if err := s.output([]byte(in)); err != nil {
			t.Fatal(err)
		}
		r.SetReadDeadline(time.Now().Add(time.Second))
		b := make([]byte, 1<<16)
		n, _ := r.Read(b)
		return string(b[:n])
	}

	got := out("\x1b[3;5H\x1bP0;1;0q\"1;1;20;45#1;2;100;0;0#1!20~-!20~-!20~-!20~-!20~-!20~-!20~-!20~\x1b\\")
	id := "i=2113929217" // kittyOutBase+1
	if !strings.Contains(got, "\x1b[3;5H\x1b_Ga=T,f=100,t=d,q=2,C=1,"+id+",c=2,r=3,m=0;") || !strings.HasSuffix(got, "\x1b[5;5H") {
		t.Fatalf("sixel sent as %q", got)
	}
	if strings.Contains(got, "\x1bP") || strings.ContainsRune(got, '▀') {
		t.Fatal("the sixel itself, or half blocks, went to the terminal too")
	}
	if got := out("\r\n"); strings.Contains(got, "\x1b_G") {
		t.Fatalf("an unchanged picture was sent again: %q", got)
	}
	got = out("\x1b[5;1H$ ls -la")
	del := "\x1b_Ga=d,d=I,q=2," + id + "\x1b\\"
	cut := strings.Index(got, "\x1b[3;5H\x1b_Ga=T,f=100,t=d,q=2,C=1,"+id+",c=2,r=2,m=0;")
	if cut < 0 || !strings.Contains(got[:cut], del) {
		t.Fatalf("a prompt over its last row did not cut it: %q", got)
	}
	if h := pngHeight(t, got[cut+len("\x1b[3;5H"):]); h != 32 {
		t.Fatalf("cut to %d pixel rows, want 32 of 48", h)
	}
	if got := out("\x1b[3;5Hx"); !strings.Contains(got, del) {
		t.Fatalf("written over in its first row, it stayed: %q", got)
	}
	own := "\x1b_Ga=T,f=100,i=5;AAAA\x1b\\"
	if got := out(own); got != own {
		t.Fatalf("the program's kitty command came out as %q", got)
	}
}

// pngHeight decodes the picture of the first kitty command in s.
func pngHeight(t *testing.T, s string) int {
	t.Helper()
	_, rest, _ := strings.Cut(s, ";")
	data, _, _ := strings.Cut(rest, "\x1b\\")
	b, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	return cfg.Height
}

func TestKittyAnswer(t *testing.T) {
	if ok, rest := kittyAnswer([]byte("a\x1b_Gi=31;OK\x1b\\b")); !ok || string(rest) != "ab" {
		t.Fatalf("OK: %v %q", ok, rest)
	}
	if ok, rest := kittyAnswer([]byte("a\x1b_Gi=31;EINVAL:bad\x1b\\")); ok || string(rest) != "a" {
		t.Fatalf("an error: %v %q", ok, rest)
	}
	if ok, rest := kittyAnswer([]byte("x")); ok || string(rest) != "x" {
		t.Fatalf("no answer: %v %q", ok, rest)
	}
}

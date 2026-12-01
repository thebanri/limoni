package graphics

import (
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The protocol comes from LIMONI_GRAPHICS first, then the terminal's own
// variables, then TERM; an unknown terminal gets half blocks, never escapes
// it might print.
func TestDetectProtocolFromTheEnvironment(t *testing.T) {
	vars := []string{"LIMONI_GRAPHICS", "TERM_PROGRAM", "KITTY_WINDOW_ID", "KITTY_PID", "KITTY_INSTALLATION_DIR",
		"WEZTERM_PANE", "GHOSTTY_BIN_DIR", "GHOSTTY_RESOURCES_DIR", "TERM", "ALACRITTY_WINDOW_ID"}
	cases := []struct {
		env  map[string]string
		want Protocol
	}{
		{map[string]string{"LIMONI_GRAPHICS": "Kitty", "TERM_PROGRAM": "iTerm.app"}, ProtocolKitty},
		{map[string]string{"LIMONI_GRAPHICS": "sixel"}, ProtocolSixel},
		{map[string]string{"LIMONI_GRAPHICS": "iterm2"}, ProtocolIterm2},
		{map[string]string{"LIMONI_GRAPHICS": "halfblock", "TERM": "xterm-kitty"}, ProtocolHalfBlock},
		{map[string]string{"LIMONI_GRAPHICS": "overlay"}, ProtocolOverlay},
		{map[string]string{"TERM_PROGRAM": "WezTerm"}, ProtocolKitty},
		{map[string]string{"TERM_PROGRAM": "iTerm.app"}, ProtocolIterm2},
		{map[string]string{"TERM_PROGRAM": "foot"}, ProtocolSixel},
		{map[string]string{"TERM_PROGRAM": "alacritty", "TERM": "xterm-kitty"}, ProtocolHalfBlock},
		{map[string]string{"KITTY_WINDOW_ID": "1"}, ProtocolKitty},
		{map[string]string{"WEZTERM_PANE": "0"}, ProtocolKitty},
		{map[string]string{"GHOSTTY_RESOURCES_DIR": "/x"}, ProtocolKitty},
		{map[string]string{"TERM": "xterm-ghostty"}, ProtocolKitty},
		{map[string]string{"TERM": "foot-extra"}, ProtocolSixel},
		{map[string]string{"TERM": "xterm-sixel"}, ProtocolSixel},
		{map[string]string{"ALACRITTY_WINDOW_ID": "5"}, ProtocolHalfBlock},
		{map[string]string{"TERM": "xterm-256color"}, ProtocolHalfBlock},
	}
	for _, c := range cases {
		for _, v := range vars {
			t.Setenv(v, c.env[v])
		}
		if got := DetectProtocol(); got != c.want {
			t.Errorf("%v: %d, want %d", c.env, got, c.want)
		}
	}
}

// A payload over 4096 bytes is sent in chunks of 4096, each but the last
// marked m=1, the control keys on the first only; joined, they are the
// payload.
func TestChunkKittyPayload(t *testing.T) {
	if got := chunkKittyPayload("a=T", "abc"); got != "\x1b_Ga=T;abc\x1b\\" {
		t.Fatalf("small payload %q", got)
	}
	data := strings.Repeat("x", 4096*2+10)
	parts := strings.Split(strings.TrimSuffix(chunkKittyPayload("a=T", data), "\x1b\\"), "\x1b\\")
	if len(parts) != 3 {
		t.Fatalf("%d chunks, want 3", len(parts))
	}
	heads := []string{"\x1b_Ga=T,m=1;", "\x1b_Gm=1;", "\x1b_Gm=0;"}
	var joined string
	for i, p := range parts {
		if !strings.HasPrefix(p, heads[i]) {
			t.Fatalf("chunk %d starts %q", i, p[:12])
		}
		body := strings.TrimPrefix(p, heads[i])
		if i < 2 && len(body) != 4096 {
			t.Fatalf("chunk %d is %d bytes", i, len(body))
		}
		joined += body
	}
	if joined != data {
		t.Fatal("the chunks do not join back into the payload")
	}
}

// RotateX turns a point about the X axis: +Y goes to +Z at 90 degrees.
func TestRotateX(t *testing.T) {
	v := Vertex3D{X: 1, Y: 1, Z: 0}.RotateX(90)
	if v.X != 1 || math.Abs(v.Y) > 1e-9 || math.Abs(v.Z-1) > 1e-9 {
		t.Fatalf("rotated %+v", v)
	}
}

// LoadTexture decodes a picture from disk and remembers where it came from;
// a missing file or one that is not a picture is an error.
func TestLoadTexture(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "t.png")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, image.NewRGBA(image.Rect(0, 0, 3, 2))); err != nil {
		t.Fatal(err)
	}
	f.Close()
	var m Model3D
	if err := m.LoadTexture(path); err != nil {
		t.Fatal(err)
	}
	if m.Texture.Bounds().Dx() != 3 || m.TexturePath != path {
		t.Fatalf("texture %v from %q", m.Texture.Bounds(), m.TexturePath)
	}
	if m.LoadTexture(filepath.Join(dir, "none.png")) == nil {
		t.Fatal("a missing file loaded")
	}
	bad := filepath.Join(dir, "bad.png")
	_ = os.WriteFile(bad, []byte("not a picture"), 0o644)
	if m.LoadTexture(bad) == nil {
		t.Fatal("a non-picture loaded")
	}
}

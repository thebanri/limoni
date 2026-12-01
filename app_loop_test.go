package limoni

import (
	"context"
	"testing"
	"time"

	"github.com/thebanri/limoni/core/driver"
	"github.com/thebanri/limoni/core/terminal"
)

func memoryApp(t *testing.T, input string) (*Terminal, *driver.MemoryTerminalIO) {
	t.Helper()
	t.Setenv("LIMONI_PROBE", "0")
	t.Setenv("LIMONI_NOTIFY", "")
	io := driver.NewMemoryTerminalIO([]byte(input), 30, 6)
	b := driver.NewPortableBackend(io)
	if err := b.Setup(); err != nil {
		t.Fatal(err)
	}
	term, err := terminal.New(b)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = term.Close() })
	return term, io
}

// Keys reach the application function in order, and Ctrl+C ends the loop
// unless the application asked to catch it; then it is a key like the rest.
func TestRunLoopKeysAndCtrlC(t *testing.T) {
	term, _ := memoryApp(t, "ab\x03z")
	var keys []rune
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	err := NewApp(term, WithKeyReleases(), WithOverlayPictures()).Run(ctx, func(f *Frame, ev *Event) bool {
		if ev != nil && ev.Type == EventKey {
			keys = append(keys, ev.Key.Ch)
		}
		return true
	})
	if err != nil || string(keys) != "ab" {
		t.Fatalf("Run = %v, keys %q; want nil and \"ab\" (Ctrl+C quits)", err, string(keys))
	}

	term, _ = memoryApp(t, "a\x03")
	sawCtrlC := false
	err = NewApp(term, WithCatchCtrlC(true)).Run(ctx, func(f *Frame, ev *Event) bool {
		if ev != nil && ev.Type == EventKey && ev.Key.Ctrl && ev.Key.Ch == 'c' {
			sawCtrlC = true
			return false
		}
		return true
	})
	if err != nil || !sawCtrlC {
		t.Fatalf("caught Ctrl+C: Run = %v, saw %v", err, sawCtrlC)
	}
}

// WithFPS draws without input at the frame rate; Notify answers false where
// the terminal has no notifications.
func TestRunLoopTicksAtTheFrameRate(t *testing.T) {
	term, _ := memoryApp(t, "")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	frames := 0
	var app *App
	app = NewApp(term, WithFPS(200))
	err := app.Run(ctx, func(f *Frame, ev *Event) bool {
		frames++
		if frames == 1 && app.Notify("t", "b") {
			t.Error("a memory terminal took a notification")
		}
		return frames < 5
	})
	if err != nil || frames != 5 {
		t.Fatalf("Run = %v after %d frames, want 5 drawn by the ticker", err, frames)
	}
}

// The mouse options are read when RunWithContext opens the terminal.
func TestMouseOptions(t *testing.T) {
	var c appConfig
	WithoutMouse()(&c)
	WithMouseMode(MouseClicks)(&c)
	if !c.noMouse || c.mouseMode != MouseClicks {
		t.Fatalf("config %+v", c)
	}
}

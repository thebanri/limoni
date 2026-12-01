package widgets

import (
	"testing"

	"github.com/thebanri/limoni/core/buffer"
	"github.com/thebanri/limoni/core/cell"
	"github.com/thebanri/limoni/core/driver"
)

func TestColorPicker_HSVAndRGB(t *testing.T) {
	state := NewColorPickerState(255, 0, 0)
	if state.HexInput != "FF0000" {
		t.Errorf("expected hex FF0000, got %s", state.HexInput)
	}
	if state.Hue != 0 || state.Sat != 1.0 || state.Val != 1.0 {
		t.Errorf("expected HSV (0, 1, 1), got (%.1f, %.1f, %.1f)", state.Hue, state.Sat, state.Val)
	}

	state.SetHSV(120, 1.0, 1.0) // Pure Green
	if state.Red != 0 || state.Green != 255 || state.Blue != 0 {
		t.Errorf("expected pure green (0, 255, 0), got (%d, %d, %d)", state.Red, state.Green, state.Blue)
	}

	ok := state.SetHex("#0000FF") // Pure Blue
	if !ok || state.Blue != 255 || state.Hue != 240 {
		t.Errorf("expected pure blue (0, 0, 255), Hue 240, got (%d, %d, %d), Hue %.1f", state.Red, state.Green, state.Blue, state.Hue)
	}
}

func TestColorPicker_Draw2D(t *testing.T) {
	state := NewColorPickerState(255, 128, 0)
	cp := ColorPicker{
		ID:          "kde_color_picker",
		State:       state,
		ShowPreview: true,
	}

	area := cell.NewRect(0, 0, 52, 14)
	buf := buffer.NewBuffer(area)
	ctx := cell.NewContext(area, cell.Style{})

	cp.Draw(ctx, buf)

	// Verify buffer cells in 2D gradient field area
	c := buf.Get(5, 5)
	if c == nil {
		t.Fatal("expected non-nil cell in 2D color picker field")
	}
}

func TestColorPicker_HandleKey(t *testing.T) {
	state := NewColorPickerState(255, 255, 255)
	state.ActiveMode = 0 // 2D Field

	state.HandleKey(driver.KeyEvent{Type: driver.KeyArrowRight}, nil)
	state.HandleKey(driver.KeyEvent{Type: driver.KeyTab}, nil)
	if state.ActiveMode != 1 { // Switched to Hue bar
		t.Errorf("expected active mode 1, got %d", state.ActiveMode)
	}
}

// Every mode answers its own keys: the plane moves saturation and value, the
// hue bar the hue, the sliders one channel at a time, and the hex field takes
// digits until it has six.
func TestColorPickerKeysPerMode(t *testing.T) {
	key := func(k driver.KeyType) driver.KeyEvent { return driver.KeyEvent{Type: k} }
	s := NewColorPickerState(0, 0, 0)
	s.SetHSV(100, 0.5, 0.5)

	// Mode 0: the plane.
	s.HandleKey(key(driver.KeyArrowRight), nil)
	s.HandleKey(key(driver.KeyArrowUp), nil)
	if s.Sat < 0.54 || s.Sat > 0.56 || s.Val < 0.54 || s.Val > 0.56 {
		t.Fatalf("plane right+up: sat %.2f val %.2f, want 0.55 0.55", s.Sat, s.Val)
	}
	s.HandleKey(key(driver.KeyArrowLeft), nil)
	s.HandleKey(key(driver.KeyArrowDown), nil)
	if s.Sat < 0.49 || s.Sat > 0.51 || s.Val < 0.49 || s.Val > 0.51 {
		t.Fatalf("plane left+down: sat %.2f val %.2f, want 0.5 0.5", s.Sat, s.Val)
	}

	// Mode 1: the hue bar, clamped at 0.
	s.HandleKey(key(driver.KeyTab), nil)
	s.HandleKey(key(driver.KeyArrowDown), nil)
	if s.Hue != 110 {
		t.Fatalf("hue down = %v, want 110", s.Hue)
	}
	for i := 0; i < 20; i++ {
		s.HandleKey(key(driver.KeyArrowLeft), nil)
	}
	if s.Hue != 0 {
		t.Fatalf("hue after 20 steps back = %v, want clamped to 0", s.Hue)
	}

	// Mode 2: the sliders, the selection wrapping both ways.
	s.HandleKey(key(driver.KeyTab), nil)
	s.SetRGB(100, 100, 100)
	s.HandleKey(key(driver.KeyArrowUp), nil) // red -> blue
	if s.ActiveSlider != 2 {
		t.Fatalf("slider up from red = %d, want 2 (blue)", s.ActiveSlider)
	}
	s.HandleKey(key(driver.KeyArrowRight), nil)
	s.HandleKey(key(driver.KeyArrowDown), nil) // blue -> red
	s.HandleKey(key(driver.KeyArrowLeft), nil)
	if s.Red != 95 || s.Green != 100 || s.Blue != 105 {
		t.Fatalf("sliders = %d,%d,%d, want 95,100,105", s.Red, s.Green, s.Blue)
	}
	s.SetRGB(253, 0, 0)
	s.HandleKey(key(driver.KeyArrowDown), nil) // green
	s.HandleKey(key(driver.KeyArrowDown), nil) // blue
	s.HandleKey(key(driver.KeyArrowDown), nil) // red
	s.HandleKey(key(driver.KeyArrowRight), nil)
	if s.Red != 255 {
		t.Fatalf("red past the top = %d, want 255", s.Red)
	}

	// Mode 3: hex input.
	s.HandleKey(key(driver.KeyTab), nil)
	for range 6 {
		s.HandleKey(key(driver.KeyBackspace), nil)
	}
	if s.HandleKey(key(driver.KeyBackspace), nil) {
		t.Fatal("backspace on an empty hex field was handled")
	}
	if s.HandleKey(driver.KeyEvent{Type: driver.KeyRune, Ch: 'g'}, nil) {
		t.Fatal("'g' was taken as a hex digit")
	}
	for _, r := range "12aB3c" {
		s.HandleKey(driver.KeyEvent{Type: driver.KeyRune, Ch: r}, nil)
	}
	if s.Red != 0x12 || s.Green != 0xAB || s.Blue != 0x3C {
		t.Fatalf("hex 12aB3c = %d,%d,%d", s.Red, s.Green, s.Blue)
	}
	if s.HandleKey(driver.KeyEvent{Type: driver.KeyRune, Ch: '0'}, nil) {
		t.Fatal("a seventh hex digit was taken")
	}
	s.HexInput = "00FF00"
	s.HandleKey(key(driver.KeyEnter), nil)
	if s.Red != 0 || s.Green != 255 || s.Blue != 0 {
		t.Fatalf("enter on 00FF00 = %d,%d,%d", s.Red, s.Green, s.Blue)
	}
	if s.SetHex("#zzzzzz") || s.SetHex("123") {
		t.Fatal("SetHex accepted a bad colour")
	}

	s.HandleKey(key(driver.KeyTab), nil)
	if s.ActiveMode != 0 {
		t.Fatalf("tab from the hex field = mode %d, want back to 0", s.ActiveMode)
	}
	var nilState *ColorPickerState
	if nilState.HandleKey(key(driver.KeyTab), nil) || nilState.SetHex("000000") {
		t.Fatal("a nil state handled a key")
	}
}

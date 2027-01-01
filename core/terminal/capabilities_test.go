package terminal

import (
	"runtime"
	"testing"

	"github.com/thebanri/limoni/core/driver"
)

func TestSetCapabilitiesOverridesDetection(t *testing.T) {
	term := &Terminal{caps: DetectCapabilities()}

	want := CapabilityProfile{
		TrueColor:      true,
		Colors256:      true,
		MouseSupport:   false,
		BracketedPaste: false,
		SyncOutput:     false,
	}
	term.SetCapabilities(want)

	if got := term.Capabilities(); got != want {
		t.Fatalf("Capabilities() = %+v, want %+v", got, want)
	}
}

// SetCapabilities must tolerate a nil receiver, so callers can configure a
// terminal that failed to construct without a nil check at every call site.
func TestSetCapabilitiesNilReceiver(t *testing.T) {
	var term *Terminal
	term.SetCapabilities(CapabilityProfile{TrueColor: true})
}

func TestDetectCapabilitiesTrueColorFromColorterm(t *testing.T) {
	if runtime.GOOS == "js" {
		t.Skip("js/wasm always reports truecolor")
	}
	t.Setenv("COLORTERM", "truecolor")

	profile := DetectCapabilities()
	if !profile.TrueColor || !profile.Colors256 {
		t.Fatalf("COLORTERM=truecolor gave %+v, want 24-bit color", profile)
	}
}

// Windows Terminal names itself only by WT_SESSION: no COLORTERM, no TERM
// on Windows itself. It draws 24-bit colour, and was given 16.
func TestWindowsTerminalHasTrueColor(t *testing.T) {
	if runtime.GOOS == "js" {
		t.Skip("js/wasm always reports truecolor")
	}
	t.Setenv("COLORTERM", "")
	t.Setenv("TERM", "")
	t.Setenv("TERM_PROGRAM", "")
	t.Setenv("WT_SESSION", "")
	if runtime.GOOS != "windows" && DetectCapabilities().TrueColor {
		t.Fatal("truecolor with nothing in the environment to say so")
	}
	t.Setenv("WT_SESSION", "0f1e2d3c-4b5a-6978-8796-a5b4c3d2e1f0")
	if p := DetectCapabilities(); !p.TrueColor || !p.Colors256 {
		t.Fatalf("WT_SESSION gave %+v, want 24-bit color", p)
	}
}

func TestDetectCapabilitiesDumbTerminalDisablesSync(t *testing.T) {
	if runtime.GOOS == "js" {
		t.Skip("js/wasm does not read the environment")
	}
	t.Setenv("TERM", "dumb")
	t.Setenv("LIMONI_NO_SYNC", "")

	if DetectCapabilities().SyncOutput {
		t.Fatal("TERM=dumb should disable synchronized output")
	}
}

// Synchronized output is safe to send blindly — unsupported terminals ignore
// the sequence — so it must stay on for an ordinary terminal.
func TestDetectCapabilitiesSyncDefaultsOn(t *testing.T) {
	if runtime.GOOS == "js" {
		t.Skip("js/wasm takes the browser path")
	}
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("LIMONI_NO_SYNC", "")

	if !DetectCapabilities().SyncOutput {
		t.Fatal("synchronized output should default to enabled")
	}
}

func TestDetectCapabilitiesRespectsNoSyncEscapeHatch(t *testing.T) {
	if runtime.GOOS == "js" {
		t.Skip("js/wasm does not read the environment")
	}
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("LIMONI_NO_SYNC", "1")

	if DetectCapabilities().SyncOutput {
		t.Fatal("LIMONI_NO_SYNC=1 should disable synchronized output")
	}
}

// TERM is not a prefix table: kitty calls itself "xterm-kitty" and Ghostty
// "xterm-ghostty", which a prefix match reads as plain xterm — and xterm has
// no OSC 8. This was found by running the example in a real terminal and
// seeing no hyperlink on the wire.
func TestHyperlinkDetectionFromTERM(t *testing.T) {
	cases := map[string]bool{
		"xterm-kitty":      true,
		"xterm-ghostty":    true,
		"foot-extra":       true,
		"alacritty":        true,
		"konsole-256color": true,
		"xterm-256color":   false,
		"screen":           false,
		"dumb":             false,
	}
	for term, want := range cases {
		t.Setenv("TERM", term)
		t.Setenv("TERM_PROGRAM", "")
		t.Setenv("VTE_VERSION", "")
		t.Setenv("WT_SESSION", "")
		t.Setenv("KONSOLE_VERSION", "")
		t.Setenv("LIMONI_HYPERLINKS", "")
		if got := DetectCapabilities().Hyperlinks; got != want {
			t.Errorf("TERM=%q: hyperlinks = %v, want %v", term, got, want)
		}
	}
}

func TestHyperlinksCanBeForcedEitherWay(t *testing.T) {
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("LIMONI_HYPERLINKS", "1")
	if !DetectCapabilities().Hyperlinks {
		t.Error("LIMONI_HYPERLINKS=1 did not turn hyperlinks on")
	}
	t.Setenv("TERM", "xterm-kitty")
	t.Setenv("LIMONI_HYPERLINKS", "0")
	if DetectCapabilities().Hyperlinks {
		t.Error("LIMONI_HYPERLINKS=0 did not turn hyperlinks off")
	}
}

// Apple's Terminal has 24-bit colour from build 470; before it, 256.
func TestAppleTerminalTrueColorByVersion(t *testing.T) {
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("COLORTERM", "")
	t.Setenv("TERM_PROGRAM", "Apple_Terminal")
	for v, want := range map[string]bool{"470": true, "471.2": true, "466": false, "455.1": false, "": false, "x": false} {
		t.Setenv("TERM_PROGRAM_VERSION", v)
		p := DetectCapabilities()
		if p.TrueColor != want || !p.Colors256 {
			t.Errorf("version %q: truecolor %v, 256 %v; want %v, true", v, p.TrueColor, p.Colors256, want)
		}
	}
}

func TestAppleTerminalHasNoREPOrScrolling(t *testing.T) {
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("TERM_PROGRAM", "Apple_Terminal")
	t.Setenv("LIMONI_REP", "")
	p := DetectCapabilities()
	if p.RepeatChar {
		t.Error("REP on from TERM=xterm-256color in Apple's Terminal")
	}
	if p.ScrollRegions {
		t.Error("scroll regions on in Apple's Terminal")
	}
	if p.WithReport(driver.TerminalReport{Repeat: driver.Yes, Answered: true}).RepeatChar {
		t.Error("a measured REP turned it back on in Apple's Terminal")
	}
}

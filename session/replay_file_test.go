package session

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Replay reads the recording from disk, and says so when it cannot.
func TestReplayFromAFile(t *testing.T) {
	s := startRecording(t, newLogin(), Policy{})
	s.key(down)
	data := s.finish()
	path := filepath.Join(t.TempDir(), "run.limoni")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	report, err := Replay(path, constructor(nil), ReplayOptions{})
	if err != nil || !report.Verified() || report.Steps != 1 {
		t.Fatalf("Replay = %+v, %v", report, err)
	}
	if _, err := Replay(filepath.Join(t.TempDir(), "none"), constructor(nil), ReplayOptions{}); err == nil || !strings.Contains(err.Error(), "read recording") {
		t.Fatalf("a missing recording: %v", err)
	}
}

// A divergence reads as the step and both trees, and warns when typed text
// was redacted before it.
func TestDivergenceString(t *testing.T) {
	d := &Divergence{Step: 4, Want: "a", Got: "b"}
	if got := d.String(); got != "replay diverged at step 4\n--- recorded\na\n--- replayed\nb" {
		t.Fatalf("%q", got)
	}
	d.AfterRedactedInput = true
	if !strings.Contains(d.String(), "after redacted input") {
		t.Fatalf("%q", d.String())
	}
}

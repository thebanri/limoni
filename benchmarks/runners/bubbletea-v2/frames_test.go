package bubbleteav2

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/thebanri/limoni/benchmarks"
)

func capture(t *testing.T, s benchmarks.WorkloadSpec, draw draw, fps, n int) []string {
	t.Helper()
	var frames []string
	drive(t, s, draw, fps, func(next func() []byte) error {
		for range n {
			frames = append(frames, string(next()))
		}
		return nil
	})
	return frames
}

// A repeated view should finish without a write. The next change must
// appear in its own frame, even when the render rate changes.
func TestFrames(t *testing.T) {
	s := benchmarks.WorkloadSpec{Width: 80, Height: 24}
	labels := []string{"alpha", "bravo", "bravo", "charlie"}
	draw := func(step, _ int) string { return labels[step] }
	got := capture(t, s, draw, 10, len(labels))
	if fast := capture(t, s, draw, 120, len(labels)); !slices.Equal(got, fast) {
		t.Fatalf("10 FPS: %q, 120 FPS: %q", got, fast)
	}
	if !strings.Contains(got[0], "alpha") || !strings.Contains(got[1], "bravo") || got[2] != "" || !strings.Contains(got[3], "charlie") {
		t.Fatalf("emitted frames: %q", got)
	}
}

func TestWarmupDoesNotRestartScenes(t *testing.T) {
	for _, name := range []string{"virtual-1000000", "log-append", "typing"} {
		s := benchmarks.WorkloadSpec{Name: name, Width: 80, Height: 24, Iterations: 2}
		draw, _ := sceneFor(s, benchmarks.Scene{Unicode: make([]string, 24)}, 1)
		if draw(2, 24) == draw(0, 24) {
			t.Errorf("%s: last measured frame repeated the warmup", name)
		}
	}
}

func TestResize(t *testing.T) {
	s := benchmarks.WorkloadSpec{Name: "resize", Width: 80, Height: 24}
	draw := func(_, height int) string { return strconv.Itoa(height) }
	got := capture(t, s, draw, 60, 4)
	for i, want := range []string{"24", "34", "24", "34"} {
		if !strings.Contains(got[i], want) {
			t.Errorf("frame %d: got %q, want height %s", i, got[i], want)
		}
	}
}

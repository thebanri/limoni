package bubbleteav2

import (
	"bytes"
	"io"
	"testing"
	"testing/synctest"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/thebanri/limoni/benchmarks"
)

func program(s benchmarks.WorkloadSpec, draw draw, fps int, out io.Writer) *tea.Program {
	return tea.NewProgram(model{draw: draw, step: -1, height: int(s.Height)},
		tea.WithWindowSize(int(s.Width), int(s.Height)), tea.WithInput(nil), tea.WithOutput(out),
		tea.WithEnvironment([]string{"TERM=xterm-256color"}), tea.WithColorProfile(colorprofile.TrueColor),
		tea.WithFPS(fps), tea.WithoutSignalHandler(), tea.WithoutCatchPanics())
}

func message(s benchmarks.WorkloadSpec, step int) tea.Msg {
	if s.Name == "resize" && step > 0 {
		return tea.WindowSizeMsg{Width: int(s.Width) + 20*(step%2), Height: int(s.Height) + 10*(step%2)}
	}
	return frame(step)
}

// drive keeps one real Program alive for the whole workload. Bubble Tea
// flushes on a ticker. Waiting for it in real time measures the frame limit;
// sending messages back to back lets the renderer coalesce several views.
//
// Only the program uses virtual time. The goroutine measuring next runs
// outside the bubble on the wall clock. Its timings include the channel
// handoff, Update, View, synchronization and the renderer writing ANSI.
// next's bytes are valid until the next call, just like the Limoni runner.
func drive(t *testing.T, s benchmarks.WorkloadSpec, draw draw, fps int, measure func(next func() []byte) error) {
	t.Helper()
	requests := make(chan int)
	frames := make(chan []byte)
	result := make(chan error, 1)
	go func() {
		defer close(requests)
		<-frames // discard startup before the first warmup or dump frame
		step := 0
		result <- measure(func() []byte {
			requests <- step
			step++
			return <-frames
		})
	}()
	synctest.Test(t, func(t *testing.T) {
		var out bytes.Buffer
		p := program(s, draw, fps, &out)
		quit := make(chan error, 1)
		go func() { _, err := p.Run(); quit <- err }()
		flush := func() {
			synctest.Wait() // the event loop has delivered the view
			time.Sleep(time.Second / time.Duration(fps))
			synctest.Wait() // the renderer has finished, even if nothing changed
		}
		flush()
		frames <- nil
		for step := range requests {
			out.Reset()
			p.Send(message(s, step))
			flush()
			frames <- out.Bytes()
		}
		p.Quit()
		if err := <-quit; err != nil {
			t.Fatal(err)
		}
	})
	if err := <-result; err != nil {
		t.Fatal(err)
	}
}

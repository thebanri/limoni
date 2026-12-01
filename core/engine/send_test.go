package engine

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/thebanri/limoni/core/driver"
	"github.com/thebanri/limoni/core/terminal"
)

// cmdModel runs the commands it is given at Init and does nothing else.
type cmdModel struct{ init []Cmd }

func (m *cmdModel) Init() []Cmd             { return m.init }
func (m *cmdModel) Update(Msg) UpdateResult { return UpdateResult{} }
func (m *cmdModel) View(*terminal.Frame)    {}

// Send respects the caller's context and the program's stop; a nil program
// refuses everything; redraw requests collapse into one.
func TestSendStopAndRedraw(t *testing.T) {
	var nilProgram *Program
	if nilProgram.Send(context.Background(), 1) == nil || nilProgram.Run(context.Background()) == nil {
		t.Fatal("a nil program accepted work")
	}
	nilProgram.RequestRedraw()

	p := New(WithModel(&cmdModel{}))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := p.Send(ctx, 1); !errors.Is(err, context.Canceled) {
		t.Fatalf("send with a cancelled context: %v", err)
	}
	p.RequestRedraw()
	p.RequestRedraw()
	select {
	case <-p.Redraws():
	default:
		t.Fatal("no redraw after RequestRedraw")
	}
	select {
	case <-p.Redraws():
		t.Fatal("two requests made two redraws")
	default:
	}
	if err := p.SendDriver(context.Background(), driver.Event{}); err != nil {
		t.Fatalf("an event with no message: %v", err)
	}
	p.Stop()
	// Fill the queue so only the stop can answer.
	for i := 0; i < cap(p.messages); i++ {
		p.messages <- i
	}
	if err := p.Send(context.Background(), 1); !errors.Is(err, context.Canceled) {
		t.Fatalf("send after Stop: %v", err)
	}
}

// NotifyCmd and SuspendCmd reach whoever owns the terminal, through
// Notifications and Handovers.
func TestNotifyAndSuspendReachTheTerminalSide(t *testing.T) {
	p := New(WithModel(&cmdModel{init: []Cmd{NotifyCmd("t", "b"), SuspendCmd()}}), WithOverlayPictures())
	if !p.overlayPictures {
		t.Fatal("WithOverlayPictures not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	go func() { _ = p.Run(ctx) }()
	var gotNote, gotSuspend bool
	for !gotNote || !gotSuspend {
		select {
		case n := <-p.Notifications():
			gotNote = n == Notification{Title: "t", Body: "b"}
		case h := <-p.Handovers():
			gotSuspend = h.Suspend && h.Run == nil
			h.Done(nil)
		case <-ctx.Done():
			t.Fatalf("notification %v, suspend %v", gotNote, gotSuspend)
		}
	}
	p.Stop()
}

package main

import (
	"io"
	"os"
	"os/exec"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/charmbracelet/x/vt"
	"github.com/creack/pty"
	"github.com/thebanri/limoni"
)

// quiet is the fallback for agents that never signal (see signal.go): this
// long without a byte of output counts as waiting. The agents animate a
// spinner while they work, so a screen that is still for this long is almost
// always a prompt, but a model can think silently for tens of seconds, so it
// is long; the signals are what make waiting prompt. A var so tests can
// shorten it.
var quiet = 30 * time.Second

// stuckAfter is how long opencode may show nothing before it is started
// again. Before it draws, it installs a package for its plugins (1.19.6), and
// that download sometimes never ends; the next start finds it done. Killed
// then, it has done nothing yet. Every other opencode waits for the first's
// install, so they stay blank with it. A var so tests can shorten it.
var stuckAfter = 45 * time.Second

// racer is one agent at work in its own worktree, on a pseudo-terminal whose
// output an emulator keeps as a screen.
type racer struct {
	name    string
	agent   string // its agentDef's Name
	color   string // its agent's
	free    bool   // its agent's Free
	dir     string // the worktree
	branch  string
	emu     *vt.SafeEmulator
	ptmx    *os.File
	proc    atomic.Pointer[os.Process]
	started time.Time
	busy    time.Duration // time spent working before the current stretch; the UI's
	since   time.Time     // when the current working stretch began

	lastOut atomic.Int64 // unix nanoseconds of the last output that printed something
	ended   atomic.Int64 // unix nanoseconds the process exited, 0 while it runs
	idle    bool         // it was not working at the last frame; the UI's

	asked       atomic.Bool            // it signalled that it needs the user; cleared by userInput or working
	typed       atomic.Int64           // when the user last typed to it (not submitting)
	askText     atomic.Pointer[string] // its own notification text
	sc          scanState              // signal scanner, read loop only
	osc         []byte
	clean       []byte      // scan's output buffer
	last        []byte      // the last character printed, for REP
	drew        bool        // scan saw a printed character; only that counts as activity
	shown       atomic.Bool // it has printed something since it started
	stopping    atomic.Bool // stop was called
	setup       atomic.Bool // the project's setup command still runs in its pane
	hooked      atomic.Bool // its agent's Hooked; for codex and gemini, once they have said how they are
	geminiSince time.Time   // when gemini's title first said it works, this turn; read loop only
	csi         []byte
	mouse       atomic.Uint32 // the mouse modes it turned on (signal.go's mouseModes)
	scroll      int           // lines of scrollback shown above the screen; the UI's

	mu     sync.Mutex
	files  []fileChange // what it changed, refreshed by refresh
	turn   int          // how many turns it has ended (flow.go)
	answer string       // the last one's answer
	wants  []want       // commands it wants run (inbox.go)
	used   usage        // tokens (usage.go)
	sess   string       // its conversation's id, once its hooks gave it
	title  string       // the conversation's, if the agent told it

	// Working with the others (flow.go); the UI's but for the atomics.
	finished  atomic.Bool // its hooks said its turn ended, and no new one began
	pastes    atomic.Bool // it turned bracketed paste on
	took      atomic.Bool // it began to work since submit
	passed    int         // the last turn whose answer was handed over
	stoppedAt int         // the last turn stopped has seen the end of
	fixes     int         // failed checks sent back to it since the user's own words
	fixRun    int         // the check's run sent back last
	crew      *crew       // what it has given out, if it leads
	overSaid  bool        // the user knows that it is past the limit
	port      int         // its PORT, or 0
	stale     atomic.Bool // its files were changed by squeeze: watch looks again
	seenOut   int64       // lastOut when watch last asked git; its own
	seenAt    time.Time
	hops      int       // hand-overs between the user's words and its current turn
	goal      string    // the job it was given on the board or handed
	inbox     []message // typed into it as soon as it is ready
	sent      time.Time // when submit last typed, until it began to work
	draft     int       // characters the user typed into it and has not sent
	base      string    // the commit its changes are counted from; "" for the UI's
	reopened  bool      // it was opened again on an earlier conversation
	copied    int       // the one of its wants to copy next; under mu, as they are
	x, y      int       // where it stands on the board, in cells
	placed    bool      // x and y are set

	chk check // the -check command's runs in its worktree

	task    string // the job it works on; for a chat, its title
	job     int    // which of the UI's jobs; -1 for a chat
	chatID  string // an earlier conversation opened again in its own folder: no worktree, no check, nothing to merge
	subsDir string // where its hooks leave their input (subCmd)
	subMu   sync.Mutex
	subs    []*subagent
}

// startRacer runs def on the task in dir, on a terminal w×h cells. wake is
// called whenever the screen changes.
func startRacer(def agentDef, name, prompt, dir, branch, subsDir string, w, h int, wake func()) (*racer, error) {
	r := &racer{name: name, dir: dir, branch: branch, emu: vt.NewSafeEmulator(w, h), started: time.Now()}
	r.since = r.started
	r.agent, r.color, r.free, r.reopened = def.Name, def.Color, def.Free, def.Reopened
	r.hooked.Store(def.Hooked)
	r.setup.Store(def.Setup)
	r.emu.SetForegroundColor(toRGB(chosenTheme.text, limoni.Hex("#E6E6E6"))) // for agents that ask, to fit their own colours
	r.emu.SetBackgroundColor(toRGB(chosenTheme.ground, limoni.Hex("#101014")))
	// pty.StartWithSize, by hand: the agent is told its terminal's path, so
	// its hooks, which run without one, can signal on it (see claudeHooks).
	ptmx, tty, err := pty.Open()
	if err != nil {
		return nil, err
	}
	if err := pty.Setsize(ptmx, &pty.Winsize{Cols: uint16(w), Rows: uint16(h)}); err != nil {
		_, _ = ptmx.Close(), tty.Close()
		return nil, err
	}
	env := append(os.Environ(), "TERM=xterm-256color", "COLORTERM=truecolor", "SQUEEZE_TTY="+tty.Name())
	r.subsDir = subsDir
	if err := os.MkdirAll(r.subsDir, 0o755); err == nil {
		env = append(env, "SQUEEZE_SUBS="+r.subsDir)
	}
	if def.Env != nil {
		env = append(env, def.Env(dir)...)
	}
	start := func() (*exec.Cmd, error) {
		cmd := exec.Command(def.Bin, def.Args(prompt, dir)...)
		cmd.Dir, cmd.Env = dir, env
		cmd.Stdin, cmd.Stdout, cmd.Stderr = tty, tty, tty
		cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true}
		err := cmd.Start()
		if err == nil {
			r.proc.Store(cmd.Process)
		}
		return cmd, err
	}
	cmd, err := start()
	if err != nil {
		_, _ = ptmx.Close(), tty.Close()
		return nil, err
	}
	r.ptmx = ptmx
	r.lastOut.Store(time.Now().UnixNano())

	go func() {
		buf := make([]byte, 32<<10)
		for {
			n, err := ptmx.Read(buf)
			if n > 0 {
				r.drew = false
				_, _ = r.emu.Write(r.scan(buf[:n]))
				// agy re-sends its modes every few seconds while it waits:
				// output that prints nothing is not the agent working.
				if r.drew {
					r.shown.Store(true)
					r.printed()
				}
				wake()
			}
			if err != nil {
				return
			}
		}
	}()
	// What the emulator sends the program: encoded keys and paste, and its
	// answers to the program's queries (cursor position, device attributes).
	go func() { _, _ = io.Copy(ptmx, r.emu) }()
	go func() {
		defer tty.Close() // open until now for a second start, which the read loop must live to see
		for try := 0; ; try++ {
			var killed atomic.Bool
			watch := time.AfterFunc(stuckAfter, func() {
				if def.Name == "opencode" && try < 2 && !r.shown.Load() && !r.stopping.Load() {
					killed.Store(true)
					_ = cmd.Process.Kill()
				}
			})
			_ = cmd.Wait()
			watch.Stop()
			if !killed.Load() || r.stopping.Load() {
				break
			}
			again, err := start()
			if err != nil {
				break
			}
			cmd = again
		}
		r.ended.Store(time.Now().UnixNano())
		wake()
	}()
	return r, nil
}

type state int

const (
	working state = iota
	waiting       // alive, and signalled (or fell silent for quiet): it wants you
	done          // the process exited
)

func (r *racer) state(now time.Time) state {
	switch {
	case r.ended.Load() != 0:
		return done
	case r.setup.Load():
		return working
	case (r.asked.Load() || now.Sub(time.Unix(0, r.lastOut.Load())) >= quiet) && !r.background():
		return waiting
	}
	return working
}

// elapsed is how long it has worked: the clock stops while it waits for
// the user or has exited.
func (r *racer) elapsed(now time.Time) time.Duration {
	if r.idle {
		return r.busy
	}
	return r.busy + now.Sub(r.since)
}

// pause and resume track working stretches, as the UI sees them change.
// A stretch ends at the last thing the agent printed: waiting is noticed
// later (a signal after its last frame, or quiet seconds of silence).
func (r *racer) pause() {
	end := time.Unix(0, r.lastOut.Load())
	if e := r.ended.Load(); e != 0 {
		end = time.Unix(0, e)
	}
	if end.After(r.since) {
		r.busy += end.Sub(r.since)
	}
}

func (r *racer) resume(now time.Time) { r.since = now }

func (r *racer) resize(w, h int) {
	if w == r.emu.Width() && h == r.emu.Height() {
		return
	}
	r.emu.Resize(w, h)
	_ = pty.Setsize(r.ptmx, &pty.Winsize{Cols: uint16(w), Rows: uint16(h)})
}

// refresh reads what the racer has changed so far.
func (r *racer) refresh(base string) {
	files, err := changes(r.dir, base)
	if err != nil {
		return
	}
	r.mu.Lock()
	r.files = files
	r.mu.Unlock()
}

func (r *racer) changes() (files []fileChange, added, removed int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, f := range r.files {
		added += max(f.Added, 0)
		removed += max(f.Removed, 0)
	}
	return append([]fileChange(nil), r.files...), added, removed
}

// stop hangs up on the agent, as closing its terminal window would.
func (r *racer) stop() {
	r.chk.stop()
	r.stopping.Store(true)
	if r.ended.Load() == 0 {
		_ = r.proc.Load().Signal(syscall.SIGHUP)
	}
	// The emulator is left open: x/vt's Close races its own Read, which the
	// goroutine copying input to the agent is blocked in. That goroutine
	// stays until the process exits, and stop is only called on the way out.
	_ = r.ptmx.Close()
	if r.job < 0 { // a chat's is a temporary folder of its own
		_ = os.RemoveAll(r.subsDir)
	}
}

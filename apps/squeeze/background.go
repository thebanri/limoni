package main

import (
	"bufio"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/charmbracelet/x/term"
	"github.com/thebanri/limoni"
	"github.com/thebanri/limoni/core/driver"
	"github.com/thebanri/limoni/core/terminal"
)

// The agents can go on without a window. They belong to a process of their
// own, the holder, which has no terminal; the squeeze the user started is a
// window onto it, and passes keys one way and the screen the other, over a
// socket only the user can open. Closing the window leaves the holder, and
// the next squeeze in the folder is a window onto it again. Where no holder
// can be started, squeeze runs in the one process it is.

const (
	holderEnv = "SQUEEZE_HOLDER" // its value is the holder's log
	wireV     = 1
)

// hello is the window's first line to a holder.
type hello struct {
	V          int
	Dir        string            // the folder squeeze was started in
	Ask        bool              // only asks whether the holder has it
	Here       bool              // takes it from another window
	Task       string            // given on the command line
	Cols, Rows uint16            //
	Env        map[string]string // what tells a terminal and a desktop
}

// answerLine is the holder's line back.
type answerLine struct {
	Has, Busy bool
	Err       string
}

// After those, each side sends frames: a kind, a length, and the bytes.
const (
	inFrame   = 'i' // to the holder: keys
	sizeFrame = 'r' // to the holder: columns and rows
	outFrame  = 'o' // to the window: what it shows
	byeFrame  = 'b' // to the window: the last thing to say
)

func writeFrame(w io.Writer, kind byte, data []byte) error {
	b := make([]byte, 5, 5+len(data))
	b[0] = kind
	binary.BigEndian.PutUint32(b[1:], uint32(len(data)))
	_, err := w.Write(append(b, data...))
	return err
}

func readFrame(r io.Reader) (byte, []byte, error) {
	var head [5]byte
	if _, err := io.ReadFull(r, head[:]); err != nil {
		return 0, nil, err
	}
	n := binary.BigEndian.Uint32(head[1:])
	if n > 64<<20 {
		return 0, nil, errors.New("a frame of an impossible size")
	}
	data := make([]byte, n)
	_, err := io.ReadFull(r, data)
	return head[0], data, err
}

func runDir(home string) string { return filepath.Join(stateDir(home), "run") }

// privateDir makes the folder of the sockets, for the user alone.
func privateDir(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	fi, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !fi.IsDir() || !ok || int(st.Uid) != os.Getuid() {
		return errors.New(dir + " is not yours")
	}
	return os.Chmod(dir, 0o700)
}

// ── the window ────────────────────────────────────────────────────────

// errNoHolder says that squeeze has to run in this process.
var errNoHolder = errors.New("no holder")

// window shows the workspace of dir: a holder's that has it, or that of a
// new one, started with args.
func window(home, dir, task string, here bool, args []string) error {
	if !term.IsTerminal(os.Stdin.Fd()) || !term.IsTerminal(os.Stdout.Fd()) || privateDir(runDir(home)) != nil {
		return errNoHolder
	}
	cols, rows, err := term.GetSize(os.Stdout.Fd())
	if err != nil {
		return errNoHolder
	}
	h := hello{V: wireV, Dir: dir, Here: here, Task: task, Cols: uint16(cols), Rows: uint16(rows), Env: deskEnv()}
	socks, _ := filepath.Glob(filepath.Join(runDir(home), "*.sock"))
	for _, path := range socks {
		ask := h
		ask.Ask = true
		conn, _, a, err := dial(path, ask)
		if err != nil {
			if errors.Is(err, syscall.ECONNREFUSED) { // its holder is gone
				_ = os.Remove(path)
			}
			continue
		}
		conn.Close()
		switch {
		case !a.Has:
			continue
		case a.Busy && !here:
			return errors.New("squeeze shows this folder in another window already; squeeze -here brings it to this one")
		}
		return watchHolder(path, h, "")
	}
	path, log, err := startHolder(home, args)
	if err != nil {
		return err
	}
	h.Task = "" // it has the arguments itself
	return watchHolder(path, h, log)
}

func dial(path string, h hello) (net.Conn, *bufio.Reader, answerLine, error) {
	var a answerLine
	conn, err := net.DialTimeout("unix", path, 2*time.Second)
	if err != nil {
		return nil, nil, a, err
	}
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	line, _ := json.Marshal(h)
	r := bufio.NewReaderSize(conn, 64<<10)
	_, err = conn.Write(append(line, '\n'))
	if err == nil {
		line, err = r.ReadBytes('\n')
	}
	if err == nil {
		err = json.Unmarshal(line, &a)
	}
	if err != nil {
		conn.Close()
		return nil, nil, a, err
	}
	_ = conn.SetDeadline(time.Time{})
	return conn, r, a, nil
}

// startHolder starts one with the same arguments and waits until it listens.
func startHolder(home string, args []string) (path, log string, err error) {
	self, err := os.Executable()
	if err != nil {
		return "", "", errNoHolder
	}
	f, err := os.CreateTemp(runDir(home), "*.log")
	if err != nil {
		return "", "", errNoHolder
	}
	defer f.Close()
	r, w, err := os.Pipe()
	if err != nil {
		return "", "", errNoHolder
	}
	defer r.Close()
	cmd := exec.Command(self, args...)
	cmd.Env = append(os.Environ(), holderEnv+"="+f.Name())
	cmd.Stderr, cmd.ExtraFiles = f, []*os.File{w}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	err = cmd.Start()
	w.Close()
	if err != nil {
		_ = os.Remove(f.Name())
		return "", "", errNoHolder
	}
	go func() { _ = cmd.Wait() }()
	said, _ := io.ReadAll(r)
	word, rest, _ := strings.Cut(strings.TrimSpace(string(said)), " ")
	switch word {
	case "ok":
		return rest, f.Name(), nil
	case "err":
		return "", "", errors.New(rest)
	}
	return "", "", errNoHolder
}

// watchHolder is the window: it lasts until the holder says goodbye, or the
// terminal goes.
func watchHolder(path string, h hello, log string) error {
	conn, in, a, err := dial(path, h)
	if err != nil {
		return err
	}
	defer conn.Close()
	if a.Err != "" {
		return errors.New(a.Err)
	}
	fd := os.Stdin.Fd()
	old, err := term.MakeRaw(fd)
	if err != nil {
		return err
	}
	var mu sync.Mutex // frames come from two goroutines
	send := func(kind byte, data []byte) error {
		mu.Lock()
		defer mu.Unlock()
		return writeFrame(conn, kind, data)
	}
	sizes := make(chan os.Signal, 1)
	signal.Notify(sizes, syscall.SIGWINCH)
	ends := make(chan os.Signal, 1)
	signal.Notify(ends, syscall.SIGHUP, syscall.SIGTERM)
	go func() {
		for {
			select {
			case <-sizes:
				if w, h, err := term.GetSize(os.Stdout.Fd()); err == nil {
					_ = send(sizeFrame, binary.BigEndian.AppendUint16(binary.BigEndian.AppendUint16(nil, uint16(w)), uint16(h)))
				}
			case <-ends:
				conn.Close()
				return
			}
		}
	}()
	go func() {
		buf := make([]byte, 32<<10)
		for {
			n, err := os.Stdin.Read(buf)
			if n > 0 && send(inFrame, buf[:n]) != nil {
				return
			}
			if err != nil {
				conn.Close()
				return
			}
		}
	}()
	for {
		kind, data, err := readFrame(in)
		switch {
		case err != nil:
			// It went without a word: the terminal is put right from here.
			_, _ = os.Stdout.WriteString("\x1b[<u\x1b[?1000l\x1b[?1002l\x1b[?1003l\x1b[?1006l\x1b[?1004l\x1b[?2004l\x1b[?2026l\x1b[?2027l\x1b[?7h\x1b[0m\x1b[?1049l\x1b[?25h")
			_ = term.Restore(fd, old)
			msg := "the agents' side of squeeze ended unexpectedly. Start squeeze again and press Ctrl+R to open them where they were"
			if log != "" {
				if data, _ := os.ReadFile(log); len(data) > 0 {
					msg += "; what it said is in " + log
				}
			}
			return errors.New(msg)
		case kind == outFrame:
			_, _ = os.Stdout.Write(data)
		case kind == byeFrame:
			_ = term.Restore(fd, old)
			fmt.Print(string(data))
			return nil
		}
	}
}

// deskNames are the variables that say which terminal and desktop the window
// is on. A holder outlives both.
var deskNames = []string{"TERM", "COLORTERM", "TERM_PROGRAM", "TERM_PROGRAM_VERSION", "VTE_VERSION", "KONSOLE_VERSION", "KITTY_WINDOW_ID", "KITTY_PID",
	"KITTY_INSTALLATION_DIR", "WEZTERM_PANE", "GHOSTTY_BIN_DIR", "GHOSTTY_RESOURCES_DIR", "ALACRITTY_WINDOW_ID", "WT_SESSION", "TMUX", "DISPLAY", "WAYLAND_DISPLAY",
	"XAUTHORITY", "XDG_RUNTIME_DIR", "XDG_CURRENT_DESKTOP", "DBUS_SESSION_BUS_ADDRESS", "SSH_AUTH_SOCK", "SSH_CONNECTION", "SSH_TTY", "BROWSER",
	"LIMONI_NOTIFY", "LIMONI_REP", "LIMONI_SCROLL", "LIMONI_NO_SYNC", "LIMONI_HYPERLINKS", "LIMONI_POINTER", "LIMONI_KITTY_KEYBOARD", "LIMONI_PROBE"}

func deskEnv() map[string]string {
	out := map[string]string{}
	for _, name := range deskNames {
		if v, ok := os.LookupEnv(name); ok {
			out[name] = v
		}
	}
	return out
}

// ── the holder ────────────────────────────────────────────────────────

// seat is a window that has come.
type seat struct {
	conn net.Conn
	in   *bufio.Reader
	hello
}

type holder struct {
	sp    *spaces
	l     net.Listener
	seats chan *seat
	mu    sync.Mutex
	now   net.Conn // the window shown in, nil without one
}

// hold keeps sp's agents until they are done with, and shows them to the
// windows that come, one at a time. said is where startHolder reads.
func hold(sp *spaces, said io.WriteCloser) error {
	path := filepath.Join(runDir(sp.home), strconv.Itoa(os.Getpid())+".sock")
	if len(path) > 100 { // more than some systems take
		_ = said.Close()
		return errors.New("the path of the socket is too long")
	}
	_ = os.Remove(path) // one of a process long gone
	l, err := net.Listen("unix", path)
	if err != nil {
		_ = said.Close()
		return err
	}
	defer os.Remove(path)
	defer l.Close()
	_ = os.Chmod(path, 0o600)
	h := &holder{sp: sp, l: l, seats: make(chan *seat)}
	sp.held = true
	go h.accept()
	fmt.Fprintln(said, "ok", path)
	_ = said.Close()

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer cancel()
	first := time.NewTimer(15 * time.Second)
	defer first.Stop()
	var s *seat
	select {
	case s = <-h.seats:
	case <-first.C:
		return errors.New("no window came")
	case <-ctx.Done():
		return nil
	}
	for s != nil {
		gone, err := h.show(ctx, s)
		if err != nil {
			fmt.Fprintln(os.Stderr, "window:", err)
		}
		if ctx.Err() != nil || len(sp.agents()) == 0 || !(sp.keep || gone && sp.cfg.OnClose == "keep" || sp.moved.Load()) {
			break
		}
		s = h.away(ctx)
	}
	text := sp.finish()
	h.bye(text)
	return nil
}

// accept answers the windows that knock.
func (h *holder) accept() {
	for {
		conn, err := h.l.Accept()
		if err != nil {
			return
		}
		go func() {
			r := bufio.NewReaderSize(conn, 64<<10)
			_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
			line, err := r.ReadBytes('\n')
			_ = conn.SetReadDeadline(time.Time{})
			s := &seat{conn: conn, in: r}
			if err != nil || json.Unmarshal(line, &s.hello) != nil {
				conn.Close()
				return
			}
			h.mu.Lock()
			busy := h.now
			h.mu.Unlock()
			a := answerLine{Has: h.sp.hasDir(s.Dir), Busy: busy != nil}
			switch {
			case s.V != wireV:
				a.Err = "another version of squeeze holds the agents of this folder (pid " + strconv.Itoa(os.Getpid()) + "); quit it with that version first"
			case s.Ask:
			case busy != nil && !s.Here:
				a.Err = "squeeze shows this folder in another window already; squeeze -here brings it to this one"
			}
			back, _ := json.Marshal(a)
			if _, err := conn.Write(append(back, '\n')); err != nil || s.Ask || a.Err != "" {
				conn.Close()
				return
			}
			if busy != nil {
				h.sp.giveWay(busy)
			}
			h.seats <- s
		}()
	}
}

// giveWay ends the window on conn, as another takes its place.
func (s *spaces) giveWay(conn net.Conn) {
	s.moved.Store(true)
	conn.Close()
}

// wire is a window as Limoni's driver sees a terminal.
type wire struct {
	conn net.Conn
	in   *bufio.Reader
	left []byte
	back *driver.Backend

	mu         sync.Mutex
	cols, rows uint16
	gone       func()
}

func (w *wire) Read(p []byte) (int, error) {
	for len(w.left) == 0 {
		kind, data, err := readFrame(w.in)
		if err != nil {
			w.gone()
			return 0, io.EOF
		}
		switch {
		case kind == inFrame:
			w.left = data
		case kind == sizeFrame && len(data) == 4:
			w.mu.Lock()
			w.cols, w.rows = binary.BigEndian.Uint16(data), binary.BigEndian.Uint16(data[2:])
			w.mu.Unlock()
			w.back.SetSize(w.size())
		}
	}
	n := copy(p, w.left)
	w.left = w.left[n:]
	return n, nil
}

func (w *wire) Write(p []byte) (int, error) {
	if err := writeFrame(w.conn, outFrame, p); err != nil {
		return 0, err
	}
	return len(p), nil
}

func (w *wire) size() (uint16, uint16) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.cols, w.rows
}

func (w *wire) Size() (uint16, uint16, error) {
	c, r := w.size()
	return c, r, nil
}

// show runs squeeze in the window s until the user quits it, or it goes:
// then gone is true.
func (h *holder) show(ctx context.Context, s *seat) (gone bool, err error) {
	sp := h.sp
	defer s.conn.Close()
	h.mu.Lock()
	h.now = s.conn
	h.mu.Unlock()
	defer func() {
		h.mu.Lock()
		h.now = nil
		h.mu.Unlock()
	}()
	for _, name := range deskNames {
		if v, ok := s.Env[name]; ok {
			_ = os.Setenv(name, v)
		} else {
			_ = os.Unsetenv(name)
		}
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	w := &wire{conn: s.conn, in: s.in, cols: s.Cols, rows: s.Rows, gone: cancel}
	w.back = driver.NewPortableBackend(w)
	_ = w.back.SetMouse(true)
	_ = w.back.SetMouseMode(limoni.MouseMotion)
	if err := w.back.Setup(); err != nil {
		return true, err
	}
	t, err := terminal.New(w.back)
	if err != nil {
		return true, err
	}
	sp.welcome(s.hello)
	err = sp.run(ctx, t)
	gone = ctx.Err() != nil
	if !gone {
		text := ""
		if sp.keep && len(sp.agents()) > 0 {
			text = fmt.Sprintf("%d agents go on in the background. squeeze in %s shows them again.\n", len(sp.agents()), sp.list[sp.cur].dir)
			if len(sp.agents()) == 1 {
				text = strings.Replace(text, "1 agents go", "The agent goes", 1)
				text = strings.Replace(text, "shows them", "shows it", 1)
			}
		} else {
			text = sp.parting()
		}
		_ = t.Close()
		_ = writeFrame(s.conn, byeFrame, []byte(text))
	} else {
		_ = s.conn.SetWriteDeadline(time.Now()) // nobody is there to read it
		_ = t.Close()
	}
	return gone, nil
}

// away keeps the agents going with no window: nothing is drawn, and what they
// hand each other is looked at once a second. It returns the next window, or
// nil when they are to stop.
func (h *holder) away(ctx context.Context) *seat {
	sp := h.sp
	sp.wakeup.Store(nil)
	sp.away.Store(true)
	defer sp.away.Store(false)
	for _, u := range sp.list {
		u.quit, u.attached, u.find, u.entry, u.confirm = false, false, nil, nil, ""
		u.copy, u.open = nil, nil
		u.notify = func(title, body string) { sp.desktop(title+" · "+u.label(), body) }
	}
	sp.keep = false
	sp.moved.Store(false)
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	rest := time.Now()
	for {
		select {
		case s := <-h.seats:
			return s
		case <-ctx.Done():
			return nil
		case now := <-tick.C:
			busy := false
			for _, u := range sp.list {
				u.tick(now)
				for _, r := range u.racers {
					busy = busy || r.state(now) == working || len(r.inbox) > 0 || r.crew != nil && r.crew.busy
				}
			}
			idle := sp.cfg.IdleStop
			if idle == 0 {
				idle = defaultIdleStop
			}
			if busy {
				rest = now
			} else if len(sp.agents()) == 0 || idle > 0 && now.Sub(rest) > time.Duration(idle)*time.Minute {
				sp.desktop("squeeze", "The agents have been idle and were stopped. Ctrl+R opens them again.")
				return nil
			}
		}
	}
}

// bye tells a window that came while the agents were being stopped.
func (h *holder) bye(text string) {
	select {
	case s := <-h.seats:
		_ = writeFrame(s.conn, byeFrame, []byte(text))
		s.conn.Close()
	default:
	}
}

// ── what both ways of running share ───────────────────────────────────

func (s *spaces) agents() (out []*racer) {
	for _, u := range s.list {
		out = append(out, u.racers...)
	}
	return out
}

// wake asks for a frame, where there is a window to draw one in.
func (s *spaces) wake() {
	if f := s.wakeup.Load(); f != nil {
		(*f)()
	}
}

// run draws the workspaces on t until the user quits or ctx ends.
func (s *spaces) run(ctx context.Context, t *limoni.Terminal) error {
	app := limoni.NewApp(t, limoni.WithCatchCtrlC(true), limoni.WithFPS(2), limoni.WithTitle("squeeze"))
	wake := app.Wakeup
	s.wakeup.Store(&wake)
	s.adopt = func(u *ui) {
		u.notify = func(title, body string) {
			if s.cfg.Silent {
				return
			}
			if len(s.list) > 1 {
				title += " · " + u.label()
			}
			app.Notify(title, body)
		}
		u.copy = func(text string) { _ = driver.WriteClipboard(t.Driver(), text) }
		u.open = func(url string) {
			if err := openURL(url); err != nil {
				u.say("Could not open " + url + ": " + err.Error())
			} else {
				u.say("Opened " + url)
			}
		}
	}
	for _, u := range s.list {
		s.adopt(u)
	}
	return app.Run(ctx, s.frame)
}

// finish writes the workspaces down and stops their agents.
func (s *spaces) finish() string {
	for _, u := range s.list {
		u.save(time.Now())
		for _, r := range u.racers {
			r.stop()
		}
	}
	return s.parting()
}

// parting is what squeeze says once it is gone.
func (s *spaces) parting() string {
	var b strings.Builder
	told := map[string]bool{}
	for _, u := range s.list {
		if u.started && !told[u.root] {
			told[u.root] = true
			fmt.Fprintf(&b, "The agents' worktrees are in %s; `squeeze clean` removes them.\n", worktreesDir(u.root))
		}
	}
	return b.String()
}

// hasDir reports whether a workspace of dir is open here. Any goroutine may ask.
func (s *spaces) hasDir(dir string) bool {
	dirs := s.dirs.Load()
	return dirs != nil && slices.Contains(*dirs, dir)
}

func (s *spaces) noteDirs() {
	var out []string
	for _, u := range s.list {
		out = append(out, u.dir)
	}
	s.dirs.Store(&out)
}

// welcome shows the workspace of the folder a window was opened in, and the
// task it came with.
func (s *spaces) welcome(h hello) {
	for _, u := range s.list {
		u.quit = false
	}
	s.keep = false
	s.moved.Store(false)
	at := slices.IndexFunc(s.list, func(u *ui) bool { return u.dir == h.Dir })
	if s.list[s.cur].dir != h.Dir && at >= 0 {
		s.show(at)
	}
	u := s.list[s.cur]
	if h.Task == "" {
		return
	}
	if len(u.racers) > 0 {
		u.newJob()
	}
	if u.mode == setupMode {
		u.input.SetValue(h.Task)
		u.say("Agents are open here already: Enter starts yours beside them.")
	}
}

// canKeep reports whether the agents can go on without the window.
func (u *ui) canKeep() bool { return u.sp != nil && u.sp.held }

func (u *ui) toBackground() {
	u.sp.keep, u.quit = true, true
	u.wake()
}

// desktop shows a notification without a terminal.
func (s *spaces) desktop(title, body string) {
	if s.cfg.Silent {
		return
	}
	cmd := exec.Command("notify-send", "--app-name=squeeze", "--", title, body)
	if runtime.GOOS == "darwin" {
		cmd = exec.Command("osascript", "-e", "on run a", "-e", "display notification (item 2 of a) with title (item 1 of a)", "-e", "end run", "--", title, body)
	}
	if cmd.Start() == nil {
		go func() { _ = cmd.Wait() }()
	}
}

// ── a port for each agent ─────────────────────────────────────────────

// freePort is a port no other agent was given and nothing listens on, or 0
// where the project wants none.
func (u *ui) freePort() int {
	if u.proj().NoPort {
		return 0
	}
	used := map[int]bool{}
	for _, o := range u.peers() {
		for _, r := range o.racers {
			used[r.port] = true
		}
	}
	for p := 3100; p < 3400; p++ {
		if used[p] {
			continue
		}
		if l, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(p)); err == nil {
			l.Close()
			return p
		}
	}
	return 0
}

func withPort(def agentDef, port int) agentDef {
	if port == 0 {
		return def
	}
	env := def.Env
	def.Env = func(dir string) []string {
		out := []string{"PORT=" + strconv.Itoa(port), "SQUEEZE_PORT=" + strconv.Itoa(port)}
		if env != nil {
			out = append(out, env(dir)...)
		}
		return out
	}
	return def
}

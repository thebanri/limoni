package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/thebanri/limoni"
	"github.com/thebanri/limoni/core/driver"
	"github.com/thebanri/limoni/testkit"
)

// TestMain lets the test binary stand in for Claude Code: linked as claude
// on PATH, it takes prompts from its terminal and runs the hooks squeeze
// gave it with --settings, as Claude Code does.
func TestMain(m *testing.M) {
	if filepath.Base(os.Args[0]) == "claude" {
		fakeClaude(os.Args[1:])
		return
	}
	os.Exit(m.Run())
}

func fakeClaude(args []string) {
	var settings struct {
		Hooks map[string][]struct {
			Hooks []struct{ Command string }
		}
	}
	id := fmt.Sprintf("new-%d", os.Getpid())
	for i, a := range args {
		if a == "--settings" {
			_ = json.Unmarshal([]byte(args[i+1]), &settings)
		}
		if a == "--resume" {
			id = args[i+1]
		}
	}
	hook := func(event, last string) {
		in, _ := json.Marshal(map[string]any{"hook_event_name": event, "session_id": id, "last_assistant_message": last})
		for _, group := range settings.Hooks[event] {
			for _, h := range group.Hooks {
				c := exec.Command("sh", "-c", h.Command)
				c.Stdin = bytes.NewReader(in)
				_ = c.Run()
			}
		}
	}
	stty := exec.Command("stty", "raw", "-echo")
	stty.Stdin = os.Stdin
	_ = stty.Run()
	fmt.Print("\x1b[?2004h> ")
	hook("SessionStart", "")
	in := bufio.NewReader(os.Stdin)
	for turn := 1; ; turn++ {
		prompt, err := in.ReadString('\r')
		if err != nil {
			return
		}
		hook("UserPromptSubmit", "")
		prompt = strings.TrimSuffix(strings.TrimPrefix(strings.TrimSuffix(prompt, "\r"), "\x1b[200~"), "\x1b[201~")
		log, _ := os.OpenFile(filepath.Join(os.Getenv("FAKE_LOG"), id), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		fmt.Fprintf(log, "%s\n=====\n", prompt)
		log.Close()
		answer := fmt.Sprintf("%s's answer %d", id, turn)
		if strings.HasPrefix(prompt, "The check fails") { // it tries something
			_ = os.WriteFile("a.txt", []byte(answer), 0o644)
		}
		if strings.HasPrefix(prompt, "plan:") {
			answer = "```squeeze\nclaude-2: part for claude-2\nclaude-3: part for claude-3\n```"
		}
		if strings.Contains(prompt, "say done") {
			answer += "\n\n**DONE**"
		}
		hook("Stop", answer)
	}
}

// stage is a ui in a folder outside any repository, with the fake claude on
// PATH, and what the fakes were told.
type stage struct {
	t    *testing.T
	u    *ui
	term *testkit.Terminal
	logs string
}

func newStage(t *testing.T) *stage {
	t.Helper()
	bin, logs := t.TempDir(), t.TempDir()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(self, filepath.Join(bin, "claude")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	t.Setenv("FAKE_LOG", logs)
	s := &stage{t: t, logs: logs, term: testkit.NewTerminal(120, 30)}
	s.u = s.newUI(t.TempDir(), t.TempDir())
	return s
}

func (s *stage) newUI(home, dir string) *ui {
	u := newUI("", "", "", nil)
	u.home, u.dir, u.mode, u.kept = home, dir, raceMode, loadSaved(home, dir)
	u.notify, u.wake = func(string, string) {}, func() {}
	s.t.Cleanup(func() {
		for _, r := range u.racers {
			r.stop()
		}
	})
	return u
}

func (s *stage) draw(ev *limoni.Event) string {
	s.term.Draw(func(f *limoni.Frame) { s.u.frame(f, ev) })
	return s.term.Snapshot()
}

func (s *stage) press(keys ...string) string {
	s.t.Helper()
	out := ""
	for _, k := range keys {
		ev, n := driver.ParseEvent([]byte(k))
		if n != len(k) {
			s.t.Fatalf("%q is not one key", k)
		}
		out = s.draw(&ev)
	}
	return out
}

func (s *stage) typed(text string) {
	for _, c := range text {
		s.draw(&limoni.Event{Type: limoni.EventKey, Key: driver.KeyForRune(c)})
	}
}

// until draws frames until ok, as the app would.
func (s *stage) until(what string, ok func() bool) {
	s.t.Helper()
	for end := time.Now().Add(15 * time.Second); !ok(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			s.t.Fatalf("never: %s\n%s", what, s.draw(nil))
		}
		s.draw(nil)
	}
}

func (s *stage) chat(id, title string) *racer {
	s.t.Helper()
	r := s.u.startChat(chat{agent: "claude", id: id, title: title, dir: s.u.dir}, s.u.freeName(id), false)
	if r == nil {
		s.t.Fatal(s.u.status)
	}
	s.until(id+" is ready", func() bool { return r.ready(time.Now()) })
	return r
}

// told is the prompts the agent with this id was given.
func (s *stage) told(id string) []string {
	data, _ := os.ReadFile(filepath.Join(s.logs, id))
	parts := strings.Split(string(data), "\n=====\n")
	return parts[:len(parts)-1]
}

// Two chats linked on the board with the keyboard: the one given a job
// works, and its answer is typed into the other with the job, the part the
// link gives, and nothing that could press keys there.
func TestALinkHandsTheAnswerOver(t *testing.T) {
	s := newStage(t)
	a, b := s.chat("aaa", "Parser"), s.chat("bbb", "Reviews")
	s.u.sel = 0
	s.press("b")
	shot := s.press("l", "\r")
	if len(s.u.links) != 1 || s.u.links[0].from != a || s.u.links[0].to != b || !strings.Contains(shot, "▶") {
		t.Fatalf("links %v\n%s", s.u.links, shot)
	}
	s.press("e")
	s.typed("Find what is wrong")
	s.press("\r", "g")
	s.typed("Fix the parser")
	s.press("\r")
	s.until("the second agent is told", func() bool { return len(s.told("bbb")) == 1 })
	if got := s.told("aaa"); len(got) != 1 || !strings.HasPrefix(got[0], "Fix the parser\n") || !strings.Contains(got[0], "with bbb") {
		t.Errorf("the first was told %q", got)
	}
	for _, want := range []string{"aaa, another agent", "The job you share: Fix the parser", "Your part: Find what is wrong", "aaa's answer 1"} {
		if got := s.told("bbb")[0]; !strings.Contains(got, want) {
			t.Errorf("%q is missing in:\n%s", want, got)
		}
	}
	s.until("the second has answered", func() bool { n, _ := b.lastTurn(); return n == 1 })
	s.draw(nil)
	if got := s.told("aaa"); len(got) != 1 {
		t.Errorf("one link, but the answer came back: %q", got)
	}
	if got := plainText("a\x1b[201~\rb\u009bc\r\n\td"); got != "a[201~bc\n\td" {
		t.Errorf("plainText: %q", got)
	}
}

// Linked both ways they answer each other, but not for ever: after maxHops
// it waits for the user, who lets it go on. DONE ends it, and so does
// pausing; neither types into an agent with a prompt half written.
func TestAPairStops(t *testing.T) {
	s := newStage(t)
	a, b := s.chat("aaa", "A"), s.chat("bbb", "B")
	s.u.sel = 0
	s.press("b", "l", "b")
	if len(s.u.links) != 2 {
		t.Fatalf("%d links (%s)", len(s.u.links), s.u.status)
	}
	s.u.give(a, "Count")
	s.until("the pair is held", func() bool { return len(s.u.held) == 1 })
	if n := len(s.told("aaa")) + len(s.told("bbb")); n != maxHops+1 {
		t.Errorf("%d prompts before it was held, want the job and %d hand-overs", n, maxHops)
	}
	s.press("c")
	s.until("it is held again", func() bool { return len(s.u.held) == 1 && len(s.told("aaa"))+len(s.told("bbb")) >= 2*maxHops })

	s.u.held = nil
	before := len(s.told("bbb"))
	s.u.give(a, "say done")
	s.until("the first says so", func() bool { return strings.Contains(s.u.status, "nothing left to do") })
	s.draw(nil)
	if got := len(s.told("bbb")); got != before || len(b.inbox) != 0 {
		t.Errorf("DONE was handed over: %d prompts, %d waiting", got-before, len(b.inbox))
	}

	b.typing(driver.KeyForRune('x'), false)
	s.u.sendLast(s.u.links[0])
	for range 20 {
		s.draw(nil)
	}
	if len(b.inbox) != 1 {
		t.Error("typed into an agent the user was writing to")
	}
	s.press("d") // the link goes, and what it still had to bring
	if len(s.u.links) != 1 || len(b.inbox) != 0 {
		t.Errorf("after unlinking: %d links, %d waiting", len(s.u.links), len(b.inbox))
	}
}

// What was open is written down, and a later squeeze opens it again: each
// agent on its own conversation, where it stood, linked as it was. Looking
// in without opening anything does not wipe it; closing everything does.
func TestAWorkspaceIsRemembered(t *testing.T) {
	s := newStage(t)
	a := s.chat("aaa", "Parser")
	fresh := s.u.startChat(chat{agent: "claude", dir: s.u.dir}, "fresh", false) // never spoken to
	b := s.chat("bbb", "Reviews")
	s.press("b")
	a.x, a.y = 40, 6
	s.u.addLink(b, a).say = "Review"
	s.u.save(time.Now())
	for _, r := range s.u.racers {
		r.stop()
	}
	home, dir := s.u.home, s.u.dir

	s.u = s.newUI(home, dir)
	s.u.mode = setupMode
	if !s.u.resumable() || !strings.Contains(s.draw(nil), "Last time: 3 agents, 1 link") {
		t.Fatalf("nothing to open again\n%s", s.draw(nil))
	}
	s.u.save(time.Now())
	if got := loadSaved(home, dir); len(got.Nodes) != 3 {
		t.Fatalf("looking in left %d agents", len(got.Nodes))
	}
	s.press("\x12") // Ctrl+R
	if len(s.u.racers) != 3 || len(s.u.links) != 1 || s.u.mode != boardMode {
		t.Fatalf("%d agents, %d links, mode %v (%s)", len(s.u.racers), len(s.u.links), s.u.mode, s.u.status)
	}
	a2, l := s.u.racers[0], s.u.links[0]
	if a2.session() != "aaa" || a2.x != 40 || a2.y != 6 || a2.task != "Parser" || l.to != a2 || l.from.session() != "bbb" || l.say != "Review" {
		t.Errorf("opened as %q at %d,%d, %q; link %+v", a2.session(), a2.x, a2.y, a2.task, l)
	}
	if id := s.u.racers[1].chatID; id != "" {
		t.Errorf("a chat nobody spoke in (%s) was opened again as %q", fresh.session(), id)
	}
	for len(s.u.racers) > 0 {
		s.u.closeRacer(s.u.racers[0])
	}
	s.u.save(time.Now())
	if got := loadSaved(home, dir); len(got.Nodes) != 0 || len(s.u.links) != 0 {
		t.Errorf("closed, but remembered: %+v", got)
	}
}

// A wire ends beside its node, every cell next to the one before, whichever
// side the other node is on; nodes that touch have none.
func TestRoute(t *testing.T) {
	a := point{50, 20}
	for _, b := range []point{{90, 20}, {90, 2}, {81, 40}, {10, 20}, {10, 3}, {50, 30}, {60, 29}, {45, 2}} {
		for _, ends := range [][2]point{{a, b}, {b, a}} {
			r, ok := route(ends[0], ends[1])
			if !ok {
				t.Fatalf("%v: no rope", ends)
			}
			step := map[rune]point{'▶': {1, 0}, '◀': {-1, 0}, '▼': {0, 1}, '▲': {0, -1}}[r.head]
			in := func(p, n point) bool { return p.x >= n.x && p.x < n.x+nodeW && p.y >= n.y && p.y < n.y+nodeH }
			start := point{int(math.Floor(r.sx / 2)), int(math.Floor(r.sy / 4))}
			if !in(point{r.tip.x + step.x, r.tip.y + step.y}, ends[1]) || !in(point{start.x - step.x, start.y - step.y}, ends[0]) {
				t.Errorf("%v: runs %v … %v %c", ends, start, r.tip, r.head)
			}
			x, y := r.at(0.5)
			middle := point{int(x) / 2, int(y) / 4}
			if back, _ := route(ends[1], ends[0]); r.far(middle) > 3 || back.far(middle) < 5 {
				t.Errorf("%v: %v is %.1f dots from there, %.1f from back", ends, middle, r.far(middle), back.far(middle))
			}
		}
	}
	if _, ok := route(a, point{55, 21}); ok {
		t.Error("nodes on top of each other have a rope")
	}
}

// The mouse moves a node, and draws a link from its ◉ to another node.
func TestBoardMouse(t *testing.T) {
	s := newStage(t)
	a, b := s.chat("aaa", "A"), s.chat("bbb", "B")
	s.press("b")
	mouse := func(button driver.MouseButton, x, y int, drag bool) {
		s.draw(&limoni.Event{Type: limoni.EventMouse, Mouse: driver.MouseEvent{Button: button, X: uint16(x), Y: uint16(y), Drag: drag}})
	}
	x, y := a.x, a.y
	mouse(driver.MouseLeft, x+4, y+1, false) // the board starts on the screen's second row
	mouse(driver.MouseLeft, x+9, y+8, true)
	mouse(driver.MouseRelease, x+9, y+8, false)
	if a.x != x+5 || a.y != y+7 {
		t.Errorf("moved from %d,%d to %d,%d", x, y, a.x, a.y)
	}
	mouse(driver.MouseLeft, a.x+nodeW-1, a.y+1+nodeMid, false)
	mouse(driver.MouseLeft, b.x+5, b.y+3, true)
	mouse(driver.MouseRelease, b.x+5, b.y+3, false)
	if len(s.u.links) != 1 || s.u.links[0].from != a || s.u.links[0].to != b {
		t.Fatalf("links: %v (%s)", s.u.links, s.u.status)
	}
	s.u.boardL = nil
	r, _ := route(point{a.x, a.y}, point{b.x, b.y})
	rx, ry := r.at(0.5)
	mouse(driver.MouseLeft, int(rx)/2, int(ry)/4+1, false)
	if s.u.boardL != s.u.links[0] {
		t.Error("a click on the rope did not pick it")
	}
}

// Several folders open at once: each with its tab, its agents at work when
// another is shown, and its answers still handed over.
func TestWorkspaces(t *testing.T) {
	s := newStage(t)
	sp := &spaces{home: s.u.home}
	sp.adopt = func(u *ui) { u.notify, u.wake = func(string, string) {}, func() {} }
	sp.add(s.u)
	a, b := s.chat("aaa", "A"), s.chat("bbb", "B")
	s.u.addLink(a, b)
	root, _ := newRepo(t)
	first := s.u

	s.press("o")
	for _, c := range root { // its path, typed
		s.draw(&limoni.Event{Type: limoni.EventKey, Key: driver.KeyForRune(c)})
	}
	s.press("\r")
	if len(sp.list) != 2 || sp.cur != 1 || sp.list[1].root != root {
		t.Fatalf("%d workspaces, %d shown (%s)", len(sp.list), sp.cur, s.u.status)
	}
	unlocked := false
	release := sp.locks[root]
	sp.locks[root] = func() { release(); unlocked = true }
	draw := func(ev *limoni.Event) string {
		s.term.Draw(func(f *limoni.Frame) { sp.frame(f, ev) })
		return s.term.Snapshot()
	}
	first.give(a, "Go")
	for end := time.Now().Add(15 * time.Second); len(s.told("bbb")) == 0 && time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		draw(nil)
	}
	if len(s.told("bbb")) != 1 {
		t.Fatal("nothing is handed over in a workspace that is not shown")
	}
	top := strings.Split(draw(nil), "\n")[0]
	if !strings.Contains(top, filepath.Base(first.dir)) || !strings.Contains(top, filepath.Base(root)) {
		t.Errorf("tabs: %q", top)
	}
	if err := sp.open(first.dir); err != nil || sp.cur != 0 || len(sp.list) != 2 {
		t.Errorf("opened twice: %d workspaces, %d shown, %v", len(sp.list), sp.cur, err)
	}
	tab, _ := driver.ParseEvent([]byte("\t"))
	draw(&tab)
	draw(&limoni.Event{Type: limoni.EventKey, Key: driver.KeyEvent{Type: driver.KeyEsc}})
	if len(sp.list) != 1 || !unlocked || sp.list[0] != first {
		t.Errorf("Esc left %d workspaces, unlocked %v", len(sp.list), unlocked)
	}
}

// A racer is opened again in its worktree, on its branch, with what it had
// changed still counted from where it started, though the repository has
// moved on. One closed can be raced again under its name.
func TestARaceIsRemembered(t *testing.T) {
	s := newStage(t)
	root, base := newRepo(t)
	open := func(base string) *ui {
		u := s.newUI(s.u.home, root)
		u.root, u.base, u.mode, u.raceID = root, base, setupMode, "r-"+base[:6]
		u.offer(builtins[:1])
		s.u = u
		s.draw(nil)
		return u
	}
	u := open(base)
	u.input.SetValue("Make it fast")
	u.begin()
	s.draw(nil)
	s.until("the fake is up", func() bool { return u.racers[0].pastes.Load() })
	s.press("\r") // the fake is given its task by hand: it reads no arguments
	s.typed("go")
	s.press("\r")
	s.until("its first turn", func() bool { n, _ := u.racers[0].lastTurn(); return n == 1 })
	r := u.racers[0]
	if err := os.WriteFile(filepath.Join(r.dir, "new.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	u.attached = false
	u.save(time.Now())
	r.stop()
	s.until("it has stopped", func() bool { return r.ended.Load() != 0 })
	if _, err := git(root, "commit", "-q", "--allow-empty", "-m", "moved on"); err != nil {
		t.Fatal(err)
	}
	head, _ := git(root, "rev-parse", "HEAD")

	u = open(strings.TrimSpace(head))
	s.press("\x12")
	if len(u.racers) != 1 {
		t.Fatalf("%d racers (%s)", len(u.racers), u.status)
	}
	o := u.racers[0]
	if o.dir != r.dir || o.branch != r.branch || o.job != 0 || o.session() != r.session() || u.baseOf(o) != base || u.jobs[0] != "Make it fast" {
		t.Errorf("opened %+v", o)
	}
	s.until("its changes are seen", func() bool { files, _, _ := o.changes(); return len(files) == 1 })

	for range 2 { // the second finds the name's branch taken
		u.sel = 0
		s.press("x", "y")
		if len(u.racers) != 0 || u.mode != setupMode {
			t.Fatalf("closed: %d racers, mode %v", len(u.racers), u.mode)
		}
		u.input.SetValue("Again")
		u.chosen[0] = 1
		u.begin()
		s.draw(nil)
		if len(u.racers) != 1 {
			t.Fatalf("a race after closing: %d racers (%s)", len(u.racers), u.status)
		}
	}
}

// Every screen draws in the smallest window, and the board still shows the
// node picked there.
func TestSmallestWindow(t *testing.T) {
	s := newStage(t)
	s.chat("aaa", "A")
	s.chat("bbb", "B")
	s.press("b", "l", "b", "g")
	s.u.sel = 1
	s.term = testkit.NewTerminal(minWidth, minHeight)
	s.draw(nil)
	s.u.entry = nil
	if shot := s.draw(nil); !strings.Contains(shot, " bbb ") || !strings.Contains(shot, "◐ waiting") {
		t.Errorf("the board:\n%s", shot)
	}
	for _, m := range []mode{setupMode, raceMode, chatsMode} {
		s.u.mode = m
		s.draw(nil)
	}
}

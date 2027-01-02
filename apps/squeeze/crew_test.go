package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// A plan is the lead's last ```squeeze block, a part for each agent named at
// the start of a line, with what follows it, code fences of its own too.
func TestPlanIn(t *testing.T) {
	a, b := &racer{name: "agy"}, &racer{name: "claude-2"}
	crew := []*racer{a, b}
	plan, asked := planIn("I split it.\n\n```squeeze\n- **agy**: write parse.go\nwith this:\n```go\nfunc x() {}\n```\nClaude-2: the tests\nagy: and the docs\n```\nWaiting.", crew)
	if !asked || len(plan) != 2 || plan[0].to != a || plan[0].text != "write parse.go\nwith this:\n```go\nfunc x() {}\n```\n\nand the docs" || plan[1].to != b || plan[1].text != "the tests" {
		t.Errorf("plan = %+v, %v", plan, asked)
	}
	if plan, asked := planIn("```squeeze\nsomebody: this\n```", crew); !asked || len(plan) != 0 {
		t.Errorf("nobody of the crew: %v %v", plan, asked)
	}
	if _, asked := planIn("```go\nagy: 1\n```", crew); asked {
		t.Error("a code block is no plan")
	}
}

func TestWhoStarts(t *testing.T) {
	for i, want := range [][]bool{{true, true, true}, {true, false, false}, {true, false, false}, {true, false, false}} {
		for j := range 3 {
			if tm := builtinTeams(3)[i]; tm.starts(j, 3) != want[j] {
				t.Errorf("%s: agent %d starts: %v", tm.Name, j, !want[j])
			}
		}
	}
}

// repoStage is a stage in a repository, with a setup screen that offers the
// fake claude.
func repoStage(t *testing.T) (*stage, string) {
	s := newStage(t)
	root, base := newRepo(t)
	s.u = s.newUI(t.TempDir(), root)
	u := s.u
	u.root, u.base, u.mode, u.kept = root, base, setupMode, saved{}
	u.offer(builtins[:1])
	u.cfg.Projects = map[string]projectConfig{}
	t.Cleanup(func() { u.gone.Store(true) })
	return s, root
}

// A lead gives out parts once the user agrees, each agent works in its own
// folder on the lead's work, and the lead gets the answers and the work back.
func TestALeadGivesOutParts(t *testing.T) {
	s, _ := repoStage(t)
	u := s.u
	var told []string
	u.notify = func(_, body string) { told = append(told, body) }
	u.chosen[0] = 3
	u.nextTeam(1)
	s.typed("Write the book")
	if shot := s.draw(nil); !strings.Contains(shot, "claude leads claude, claude") {
		t.Errorf("the setup does not say who leads:\n%s", shot)
	}
	s.press("\r")
	s.until("three agents", func() bool { return len(u.racers) == 3 })
	lead, w1, w2 := u.racers[0], u.racers[1], u.racers[2]
	if lead.crew == nil || len(u.workers(lead)) != 2 {
		t.Fatalf("no crew: %+v", u.links)
	}
	// The fake takes its prompt from its terminal only: give it one that
	// makes it answer with a plan.
	if err := os.WriteFile(filepath.Join(lead.dir, "start.txt"), []byte("one\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s.until("the lead is up", func() bool { return lead.pastes.Load() })
	lead.finished.Store(true)
	lead.asked.Store(true)
	u.tell(lead, "plan: claude-2 writes, claude-3 tests")
	s.until("the plan", func() bool { return len(lead.crew.plan) == 2 })
	if len(w1.inbox)+len(w2.inbox) != 0 || !slices.ContainsFunc(told, func(x string) bool { return strings.Contains(x, "plan waits for your OK") }) {
		t.Fatalf("parts went out unasked, or the user was not told: %q", told)
	}
	u.openInbox()
	if shot := s.draw(nil); u.racers[u.sel] != lead || !strings.Contains(shot, "wants to give these parts out") || !strings.Contains(shot, "part for claude-3") {
		t.Errorf("the inbox:\n%s", shot)
	}
	// Work of the first, which must reach the lead.
	if err := os.WriteFile(filepath.Join(w1.dir, "chapter.txt"), []byte("words\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s.press("y")
	s.until("the lead has the answers", func() bool { n, _ := lead.lastTurn(); return n == 2 })
	for _, w := range []*racer{w1, w2} {
		if _, err := os.Stat(filepath.Join(w.dir, "start.txt")); err != nil {
			t.Errorf("%s did not start from the lead's work", w.name)
		}
	}
	if _, err := os.Stat(filepath.Join(lead.dir, "chapter.txt")); err != nil {
		t.Error("the agent's work did not reach the lead")
	}
	back := s.told(lead.session())
	if last := back[len(back)-1]; !strings.Contains(last, "── claude-2") || !strings.Contains(last, "── claude-3") ||
		!strings.Contains(last, "merged into your copy") || !strings.Contains(last, "changed no files") {
		t.Errorf("the lead was told:\n%s", last)
	}
	// From then on without asking; and a part dropped with its agent does not
	// leave the lead waiting.
	u.tell(lead, "plan: claude-2 writes, claude-3 tests")
	s.until("the second round is over", func() bool { n, _ := lead.lastTurn(); return n == 4 })
	// A check fails until all the work is there: that does not keep the lead
	// from giving parts out.
	u.check = "exit 1"
	u.tell(lead, "plan: claude-2 writes, claude-3 tests")
	s.until("the third round", func() bool { return lead.crew.rounds == 3 })
	if lead.fixes != 0 {
		t.Error("the plan was answered with the check's output")
	}
	u.check = ""
	u.closeRacer(w2)
	if len(u.workers(lead)) != 1 || len(u.links) != 2 {
		t.Errorf("%d workers, %d links after closing one", len(u.workers(lead)), len(u.links))
	}
}

// What an agent that runs commands unasked is told, the user has seen, in
// every round and both ways, until they say there is no need.
func TestACrewIsHandedNothingUnseen(t *testing.T) {
	s, _ := repoStage(t)
	u := s.u
	u.chosen[0] = 3
	u.nextTeam(1)
	s.typed("Write the book")
	s.press("\r")
	s.until("three agents", func() bool { return len(u.racers) == 3 })
	lead, w1, w2 := u.racers[0], u.racers[1], u.racers[2]
	s.until("the lead is up", func() bool { return lead.pastes.Load() })
	lead.finished.Store(true)
	lead.asked.Store(true)
	w1.free = true
	plan := func() {
		u.tell(lead, "plan: claude-2 writes, claude-3 tests")
		s.until("a plan", func() bool { return len(lead.crew.plan) == 2 })
	}
	turns := func(n int) {
		s.until("the lead has the answers", func() bool { got, _ := lead.lastTurn(); return got == n })
	}
	plan()
	u.openInbox()
	s.press("y")
	turns(2)
	plan() // the second waits too
	if len(lead.crew.out) != 0 || !strings.Contains(s.draw(nil), "No need to ask") {
		t.Fatalf("the second plan does not wait:\n%s", s.draw(nil))
	}
	u.sel = 0
	s.press("t")
	turns(4)

	lead.free = true
	u.tell(lead, "plan: claude-2 writes, claude-3 tests") // trusted now
	s.until("the answers wait", func() bool { return len(u.held) == 1 })
	if got, _ := lead.lastTurn(); got != 5 || len(lead.inbox) != 0 {
		t.Fatalf("turn %d, %d for the lead", got, len(lead.inbox))
	}
	u.held = append(u.held, message{said: "x", via: &link{from: lead, to: w2}}) // not this one's
	u.sel = 0
	if shot := s.draw(nil); !strings.Contains(shot, "── claude-2") || !strings.Contains(shot, "Hand it over") {
		t.Errorf("the inbox does not show it:\n%s", shot)
	}
	u.closeRacer(w1) // the one it was held for: the other's answer is in it too
	if u.heldFor(lead) == nil {
		t.Fatal("the answers went with one of the agents")
	}
	s.press("t")
	turns(6)
	if len(u.held) != 1 || u.held[0].said != "x" {
		t.Errorf("held: %+v", u.held)
	}
}

// A check that fails goes back to the agent as often as the settings say,
// and not at all when nothing was changed.
func TestAFailedCheckGoesBack(t *testing.T) {
	s, _ := repoStage(t)
	u := s.u
	u.check = "echo it is broken; exit 1"
	two := 2
	u.cfg.Projects[u.root] = projectConfig{Fixes: &two}
	u.chosen[0] = 1
	s.typed("Mend it")
	s.press("\r")
	s.until("the agent is up", func() bool { return len(u.racers) == 1 && u.racers[0].pastes.Load() })
	r := u.racers[0]
	r.finished.Store(true)
	r.asked.Store(true)
	u.tell(r, "first")
	s.until("the check ran", func() bool { st, _, _ := r.chk.result(); return st == failed && r.passed == 1 })
	for range 20 {
		s.draw(nil)
		time.Sleep(5 * time.Millisecond)
	}
	if n, _ := r.lastTurn(); n != 1 {
		t.Fatalf("sent back with nothing changed: %d turns", n)
	}
	t.Setenv("FAKE_LOG", s.logs)
	if err := os.WriteFile(filepath.Join(r.dir, "a.txt"), []byte("1"), 0o644); err != nil {
		t.Fatal(err)
	}
	u.tell(r, "touch a file")
	s.until("it was sent back twice", func() bool { n, _ := r.lastTurn(); return n == 4 && r.passed == 4 })
	got := s.told(r.session())
	if last := got[len(got)-1]; !strings.Contains(last, "try 2 of 2") || !strings.Contains(last, "it is broken") {
		t.Errorf("told: %q", last)
	}
}

// What a team is made of is kept, offered at the next job, and put together
// again.
func TestKeepATeam(t *testing.T) {
	s, _ := repoStage(t)
	u := s.u
	u.chosen[0] = 2
	u.nextTeam(2) // Review
	s.typed("Write")
	s.press("\r")
	s.until("two agents", func() bool { return len(u.racers) == 2 })
	if len(u.links) != 2 || !u.links[0].files || u.links[1].files {
		t.Fatalf("links: %+v", u.links)
	}
	u.openBoard()
	u.keepTeam()
	s.typed("Pair of mine")
	s.press("\r")
	if c, err := loadConfig(u.home); err != nil || len(c.Teams) != 1 || c.Teams[0].Name != "Pair of mine" || len(c.Teams[0].Agents) != 2 || len(c.Teams[0].Links) != 2 {
		t.Fatalf("kept: %+v, %v", c, err)
	}
	u.newJob()
	u.input.SetValue("Another")
	u.nextTeam(-1)
	if shot := s.draw(nil); !strings.Contains(shot, "Pair of mine") || u.chosen[0] != 2 {
		t.Errorf("it is not offered:\n%s", shot)
	}
	s.press("\r")
	s.until("four agents", func() bool { return len(u.racers) == 4 && len(u.links) == 4 })
}

// Held messages and the list of hand-overs last past quitting.
func TestHeldIsKept(t *testing.T) {
	s := newStage(t)
	a, b := s.chat("aaa", "A"), s.chat("bbb", "B")
	l := s.u.addLink(a, b)
	b.free = true
	a.endTurn("an answer")
	s.u.pass(l, "an answer", time.Now(), false)
	s.u.note(message{said: "older", via: l}, time.Now())
	k := s.u.snapshot()
	k.ID = "x"
	u := s.newUI(s.u.home, s.u.dir)
	for _, r := range s.u.racers {
		r.stop()
	}
	s.u.racers, u.kept = nil, k
	u.resume()
	if len(u.held) != 1 || u.held[0].said != "an answer" || u.held[0].via.to != u.racers[1] || len(u.handed) != 1 {
		t.Errorf("held %+v, handed %+v (%s)", u.held, u.handed, u.status)
	}
}

// Answers from the inbox: a line to the agent, and yes or no to what claude
// asks, only while its dialog is there.
func TestAnswerFromTheInbox(t *testing.T) {
	s := newStage(t)
	a := s.chat("aaa", "A")
	s.u.openInbox()
	s.press("r")
	s.typed("go on")
	s.press("\r")
	s.until("it is told and has answered", func() bool { n, _ := a.lastTurn(); return n == 1 && a.passed == 1 })
	if got := s.told("aaa")[0]; got != "go on" {
		t.Errorf("told %q", got)
	}
	a.setWants([]want{{cmd: "rm x", asks: true}})
	if s.u.canAllow(a) {
		t.Error("yes to a dialog that is not there")
	}
	_, _ = a.emu.Write([]byte("\x1b[H 1. Yes"))
	if shot := s.draw(nil); !s.u.canAllow(a) || !strings.Contains(shot, "y Allow") {
		t.Errorf("no way to allow:\n%s", shot)
	}
	s.press("n")
	if len(a.wanted()) != 0 {
		t.Error("the question is still there")
	}
}

// The settings are written where no repository can reach them, and hold.
func TestSettings(t *testing.T) {
	s, root := repoStage(t)
	u := s.u
	for _, size := range [][2]uint16{{50, 10}, {80, 24}, {160, 45}} {
		s.term.Resize(size[0], size[1])
		for tab := range settingTabs {
			u.settingsAt(tab)
			for range 3 {
				s.draw(nil)
				s.press("\x1b[B")
			}
		}
	}
	u.settingsAt(1)
	s.press("\r")
	s.typed("go test ./...")
	s.press("\r", "\x1b[B", "\x1b[D")
	c, err := loadConfig(u.home)
	if p := c.Projects[root]; err != nil || p.Check != "go test ./..." || p.fixes() != 2 || u.check != p.Check {
		t.Errorf("kept %+v, %v; check %q", p, err, u.check)
	}
	if fi, _ := os.Stat(configPath(u.home)); fi.Mode().Perm() != 0o600 {
		t.Errorf("mode %v", fi.Mode())
	}
	if err := os.WriteFile(configPath(u.home), []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadConfig(u.home); err == nil {
		t.Error("a broken file was taken for none")
	}
	u.cfgBroken = true
	s.press("\x1b[C")
	if data, _ := os.ReadFile(configPath(u.home)); string(data) != "{broken" {
		t.Errorf("a broken file was written over: %s", data)
	}
}

// A worktree gets the user's ignored files, its setup runs before the agent,
// and each agent has a port.
func TestAWorktreeIsMadeReady(t *testing.T) {
	s, root := repoStage(t)
	u := s.u
	for name, text := range map[string]string{".env": "KEY=1\n", ".env.local": "not ignored\n"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := excludeSqueeze(root); err != nil {
		t.Fatal(err)
	}
	f, _ := os.OpenFile(filepath.Join(root, ".git", "info", "exclude"), os.O_APPEND|os.O_WRONLY, 0o644)
	_, _ = f.WriteString("/.env\n/node_modules\n")
	f.Close()
	u.cfg.Projects[root] = projectConfig{Setup: "echo $PORT > port.txt; rm -rf node_modules/*"}
	if err := os.MkdirAll(filepath.Join(root, "node_modules", "x"), 0o755); err != nil {
		t.Fatal(err)
	}
	u.chosen[0] = 2
	s.typed("x")
	s.press("\r")
	s.until("both are up", func() bool {
		return len(u.racers) == 2 && u.racers[0].pastes.Load() && u.racers[1].pastes.Load() && !u.racers[0].setup.Load()
	})
	if data, _ := os.ReadFile(filepath.Join(u.racers[0].dir, ".env")); string(data) != "KEY=1\n" {
		t.Errorf(".env = %q", data)
	}
	if _, err := os.Stat(filepath.Join(u.racers[0].dir, ".env.local")); err == nil {
		t.Error("a file git does not ignore was copied: it would be taken for the agent's change")
	}
	if _, err := os.Stat(filepath.Join(root, "node_modules", "x")); err != nil {
		t.Error("the setup of a worktree emptied the main tree's node_modules")
	}
	p0, _ := os.ReadFile(filepath.Join(u.racers[0].dir, "port.txt"))
	p1, _ := os.ReadFile(filepath.Join(u.racers[1].dir, "port.txt"))
	if len(p0) < 4 || string(p0) == string(p1) {
		t.Errorf("ports %q and %q", p0, p1)
	}
}

func TestUsage(t *testing.T) {
	path := filepath.Join(t.TempDir(), "t.jsonl")
	line := func(id, out string) string {
		return `{"type":"assistant","message":{"id":"` + id + `","usage":{"input_tokens":2,"cache_creation_input_tokens":100,"cache_read_input_tokens":1000,"output_tokens":` + out + `}}}` + "\n"
	}
	if err := os.WriteFile(path, []byte(line("a", "10")+line("a", "50")+line("b", "500")[:40]), 0o644); err != nil {
		t.Fatal(err)
	}
	s := usage{path: path}
	s.read()
	if s.written != 50 || s.context != 1152 {
		t.Errorf("%+v", s)
	}
	if err := os.WriteFile(path, []byte(line("a", "10")+line("a", "50")+line("b", "500")), 0o644); err != nil {
		t.Fatal(err)
	}
	if s.read(); s.written != 550 {
		t.Errorf("after the rest of the line: %+v", s)
	}
}

func TestCommitText(t *testing.T) {
	long := "Add two scripts: greet.sh (prints Hello and its first argument) and count.sh, and a test"
	if got, want := commitText(long), "Add two scripts: greet.sh (prints Hello and its first argument) and\n\n"+long; got != want {
		t.Errorf("%q", got)
	}
	if got := commitText("Fix it"); got != "Fix it" {
		t.Errorf("%q", got)
	}
}

// The search reads what was said in old chats, not what tools put out.
func TestSaidInOldChats(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c.jsonl")
	if err := os.WriteFile(path, []byte(`{"type":"user","message":{"content":[{"type":"tool_result","content":"the parser broke"}]}}
{"type":"assistant","message":{"content":[{"type":"text","text":"I mended the Parser by hand, şimdi çalışıyor"}]}}
`), 0o644); err != nil {
		t.Fatal(err)
	}
	u := &ui{wake: func() {}, find: &finder{}}
	u.find.chats = []chat{{agent: "agy"}, {agent: "claude", id: "x", file: path}}
	for what, n := range map[string]int{"parser hand": 1, "parser broke": 0, "çalışıyor": 1} {
		u.look4(what)
		for range 100 {
			if time.Sleep(10 * time.Millisecond); len(u.deepHits(what)) > 0 {
				break
			}
		}
		if got := u.deepHits(what); len(got) != n || n == 1 && !strings.Contains(got[0].text, "Parser by hand") {
			t.Errorf("%q: %+v", what, got)
		}
	}
}

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/thebanri/limoni"
	"github.com/thebanri/limoni/core/driver"
	"github.com/thebanri/limoni/testkit"
)

// hall is a squeeze with its workspaces, as runUI has it.
type hall struct {
	t    *testing.T
	sp   *spaces
	term *testkit.Terminal
}

func (s *stage) newHall(dir string) *hall {
	s.t.Helper()
	h := &hall{t: s.t, term: s.term, sp: &spaces{home: s.u.home, adopt: func(u *ui) { u.notify, u.wake = func(string, string) {}, func() {} }}}
	s.t.Cleanup(h.quit)
	if _, err := h.sp.openSpace(dir); err != nil {
		s.t.Fatal(err)
	}
	return h
}

// quit is the way out of squeeze: everything written down, every agent
// stopped, the repositories released.
func (h *hall) quit() {
	for _, u := range h.sp.list {
		u.save(time.Now())
		for _, r := range u.racers {
			r.stop()
		}
	}
	for _, unlock := range h.sp.locks {
		unlock()
	}
	h.sp.locks = nil
}

func (h *hall) u() *ui { return h.sp.list[h.sp.cur] }

func (h *hall) draw(ev *limoni.Event) string {
	h.term.Draw(func(f *limoni.Frame) { h.sp.frame(f, ev) })
	return h.term.Snapshot()
}

func (h *hall) press(keys ...string) string {
	out := ""
	for _, k := range keys {
		ev, _ := driver.ParseEvent([]byte(k))
		out = h.draw(&ev)
	}
	return out
}

func (h *hall) typed(text string) {
	for _, c := range text {
		h.draw(&limoni.Event{Type: limoni.EventKey, Key: driver.KeyForRune(c)})
	}
}

func (h *hall) until(what string, ok func() bool) {
	h.t.Helper()
	for end := time.Now().Add(15 * time.Second); !ok(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			h.t.Fatalf("never: %s\n%s", what, h.draw(nil))
		}
		h.draw(nil)
	}
}

// race starts claude on task, gets it to take a turn, and leaves text in a
// file of its worktree.
func (h *hall) race(task, text string) *racer {
	h.t.Helper()
	u := h.u()
	u.mode, u.chosen = setupMode, make([]int, len(u.choices()))
	u.chosen[0] = 1
	u.input.SetValue(task)
	u.begin()
	h.draw(nil)
	if len(u.racers) == 0 {
		h.t.Fatal(u.status)
	}
	r := u.racers[u.sel]
	h.until("the fake is up", func() bool { return r.pastes.Load() })
	h.press("\r")
	h.typed("go")
	h.press("\r")
	h.until("its first turn", func() bool { n, _ := r.lastTurn(); return n == 1 })
	u.attached = false
	if err := os.WriteFile(filepath.Join(r.dir, "new.txt"), []byte(text), 0o644); err != nil {
		h.t.Fatal(err)
	}
	return r
}

func (h *hall) holds(r *racer, want string) {
	h.t.Helper()
	if got, _ := os.ReadFile(filepath.Join(r.dir, "new.txt")); string(got) != want {
		h.t.Errorf("%s in %s holds %q, want %q (%s)", r.name, r.dir, got, want, h.u().status)
	}
}

// Several workspaces of one repository, each with its name: open at once in
// worktrees of their own, listed with what they hold once closed, renamed,
// opened again, forgotten.
func TestNamedWorkspacesOfOneRepository(t *testing.T) {
	s := newStage(t)
	root, _ := newRepo(t)
	h := s.newHall(root)
	first := h.race("Make it fast", "one")

	h.press("w", "n", "\r") // in the same folder
	h.typed("API rewrite")
	h.press("\r")
	if len(h.sp.list) != 2 || h.sp.cur != 1 || h.u().label() != "API rewrite" || h.u().resumable() {
		t.Fatalf("%d workspaces, %q shown (%s)", len(h.sp.list), h.u().label(), h.u().status)
	}
	second := h.race("Rewrite it", "two")
	if first.dir == second.dir {
		t.Fatal("both race in one worktree")
	}
	h.holds(first, "one")

	shot := h.press("w")
	if !strings.Contains(shot, "API rewrite") || strings.Count(shot, "● open") != 2 || !strings.Contains(shot, "1 claude") {
		t.Fatalf("the list:\n%s", shot)
	}
	h.press("x", "y") // the one shown
	if len(h.sp.list) != 1 || h.sp.locks[root] == nil || h.u().mode != spacesMode {
		t.Fatalf("closed: %d open, locked %v, mode %v", len(h.sp.list), h.sp.locks[root] != nil, h.u().mode)
	}
	h.until("its agent has stopped", func() bool { return second.ended.Load() != 0 })
	if shot = h.press("\x1b[B"); strings.Count(shot, "● open") != 1 || !strings.Contains(shot, "Rewrite it") {
		t.Fatalf("closed, it is not in the history:\n%s", shot)
	}
	h.press("r")
	h.typed(" 2")
	h.press("\r", "\r")
	if u := h.u(); len(h.sp.list) != 2 || u.label() != "API rewrite 2" || len(u.racers) != 1 || u.racers[0].session() != second.session() {
		t.Fatalf("opened again: %d open, %q shown (%s)", len(h.sp.list), h.u().label(), h.u().status)
	}
	h.holds(h.u().racers[0], "two")

	h.press("w", "x", "y")
	h.press("\x1b[B", "x", "y")
	if left := allSaved(s.u.home); len(left) != 1 || left[0].Name != "" {
		t.Errorf("forgotten, but %d remembered: %+v", len(left), left)
	}
}

// A workspace without a name gives its worktree to the next race, and gets it
// back, with what was in it, when it is opened again.
func TestAnEarlierRaceGetsItsWorktreeBack(t *testing.T) {
	s := newStage(t)
	root, _ := newRepo(t)
	h := s.newHall(root)
	first := h.race("Make it fast", "one")
	h.quit()
	h.until("it has stopped", func() bool { return first.ended.Load() != 0 })

	h = s.newHall(root)
	if !h.u().resumable() {
		t.Error("the last time is not offered")
	}
	second := h.race("Make it small", "two")
	if second.dir != first.dir {
		t.Errorf("raced in %s, not where agents are trusted already", second.dir)
	}
	h.press("w", "\x1b[B", "\r")
	if len(h.sp.list) != 1 || !strings.Contains(h.u().status, "close that workspace first") {
		t.Fatalf("opened under the agent at work there (%s)", h.u().status)
	}
	h.press("\x1b[A", "x", "y")
	h.until("it has stopped", func() bool { return second.ended.Load() != 0 })
	if shot := h.draw(nil); strings.Count(shot, "m ago") != 2 {
		t.Fatalf("the list:\n%s", shot)
	}
	if shot := h.press("\x1b[B", "\x1b[B"); !strings.Contains(shot, "Make it fast") {
		t.Fatalf("the earlier one is not the last:\n%s", shot)
	}
	h.press("\r")
	if u := h.u(); len(u.racers) != 1 || u.jobs[0] != "Make it fast" || u.racers[0].branch != first.branch {
		t.Fatalf("opened %d agents on %v (%s)", len(u.racers), u.jobs, u.status)
	}
	h.holds(h.u().racers[0], "one")
}

// Opening a workspace loses nothing of it: an agent whose conversation is not
// known starts anew with its links, and one that cannot be opened stays in
// the workspace as it was remembered.
func TestOpeningLosesNothing(t *testing.T) {
	s := newStage(t)
	root, _ := newRepo(t)
	h := s.newHall(root)
	first := h.race("Make it fast", "one")
	h.quit()
	h.until("it has stopped", func() bool { return first.ended.Load() != 0 })
	k := loadSaved(s.u.home, root)
	k.Nodes[0].ID = ""
	gone := k.Nodes[0]
	gone.Name, gone.Dir = "claude-2", filepath.Join(worktreesDir(root), "claude-2")
	chat := savedNode{Name: "notes", Agent: "claude", ID: "ccc", Dir: root, Job: -1}
	k.Nodes, k.Links = append(k.Nodes, gone, chat), []savedLink{{From: 0, To: 2}}
	if err := k.write(s.u.home); err != nil {
		t.Fatal(err)
	}

	h = s.newHall(root)
	h.press("\x12") // Ctrl+R
	u := h.u()
	if len(u.racers) != 2 || u.racers[0].dir != first.dir || len(u.links) != 1 {
		t.Fatalf("%d agents, %d links (%s)", len(u.racers), len(u.links), u.status)
	}
	h.press("w")
	for _, o := range allSaved(s.u.home) {
		if o.ID == k.ID && len(o.Nodes) == 3 {
			return
		}
	}
	t.Errorf("the one it could not open is forgotten: %+v", allSaved(s.u.home))
}

func TestMakeup(t *testing.T) {
	k := saved{Nodes: []savedNode{{Name: "claude", Agent: "claude"}, {Name: "claude-2", Agent: "claude"}, {Name: "agy", Agent: "agy"}, {Name: "agy-2", Agent: "agy"}, {Name: "agy-3", Agent: "agy"}}}
	line := func() string {
		out := ""
		for _, s := range k.makeup() {
			out += s.text
		}
		return out
	}
	for _, c := range []struct {
		links []savedLink
		want  string
	}{
		{nil, "2 claude · 3 agy"},
		{[]savedLink{{From: 0, To: 2}, {From: 1, To: 3}}, "2 claude · 3 agy    claude → agy"},
		{[]savedLink{{From: 0, To: 2}, {From: 2, To: 0}}, "2 claude · 3 agy    claude ⇄ agy"},
		{[]savedLink{{From: 0, To: 2}, {From: 3, To: 1}}, "2 claude · 3 agy    claude → agy, agy → claude"},
		{[]savedLink{{From: 0, To: 1}, {From: 9, To: 0}}, "2 claude · 3 agy    claude → claude"},
	} {
		if k.Links = c.links; line() != c.want {
			t.Errorf("%v: %q, want %q", c.links, line(), c.want)
		}
	}
	if k = (saved{}); line() != "no agents yet" {
		t.Errorf("empty: %q", line())
	}
}

// While the letters go to an agent, F5 to F9 open squeeze's own screens, and
// Esc goes back to typing into the same agent. None of it reaches the agent.
func TestScreensOpenWhileTyping(t *testing.T) {
	s := newStage(t)
	root, _ := newRepo(t)
	h := s.newHall(root)
	r := h.race("Make it fast", "one")
	u := h.u()
	shot := h.press("\r")
	if !u.attached || !strings.Contains(shot, "F5") || strings.Contains(shot, " w Workspaces") {
		t.Fatalf("typing: attached %v\n%s", u.attached, shot)
	}
	esc := func() { h.draw(&limoni.Event{Type: limoni.EventKey, Key: driver.KeyEvent{Type: driver.KeyEsc}}) }
	for _, c := range []struct {
		key  string
		want mode
	}{{"\x1b[15~", spacesMode}, {"\x1b[17~", chatsMode}, {"\x1b[18~", boardMode}, {"\x1b[19~", setupMode}, {"\x1b[20~", compareMode}} {
		if h.press(c.key); u.mode != c.want || u.attached {
			t.Errorf("%q: mode %v, attached %v", c.key, u.mode, u.attached)
		}
		if esc(); u.mode != raceMode || !u.attached || r.draft != 0 {
			t.Errorf("Esc after %q: mode %v, attached %v, draft %d", c.key, u.mode, u.attached, r.draft)
		}
	}
	if h.press("w"); u.mode != raceMode || r.draft != 1 {
		t.Errorf("w went to squeeze: mode %v, draft %d", u.mode, r.draft)
	}
	if shot = h.press("\x1b[24~"); u.attached || !strings.Contains(shot, "F5") {
		t.Errorf("not typing: attached %v\n%s", u.attached, shot)
	}
	if h.press("\x1b[18~"); u.mode != boardMode {
		t.Errorf("F7 without typing: mode %v", u.mode)
	}
	if h.press("\x1b[15~"); u.mode != spacesMode {
		t.Errorf("F5 on the board: mode %v", u.mode)
	}
	esc()
	esc()
	h.press("w") // F12, then the letters are squeeze's
	esc()
	if u.mode != raceMode || u.attached {
		t.Errorf("back from the list without typing before: mode %v, attached %v", u.mode, u.attached)
	}
}

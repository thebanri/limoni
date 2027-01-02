package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func write(t *testing.T, path string, lines ...string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// codexHome gives home a codex chat, one with a name, a subagent's, and one
// in which nothing was said.
func codexHome(t *testing.T, home, proj string) {
	t.Setenv("CODEX_HOME", "")
	meta := func(id, source string) string {
		return `{"type":"session_meta","payload":{"id":"` + id + `","cwd":"` + proj + `","source":` + source + `,"base_instructions":"` + strings.Repeat("x", 80<<10) + `"}}`
	}
	said := func(text string) string {
		return `{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"` + text + `"}]}}`
	}
	day := filepath.Join(home, ".codex", "sessions", "2027", "01", "02")
	write(t, filepath.Join(day, "rollout-2027-x1.jsonl"), meta("x1", `"cli"`), said("<environment_context>"), said("fix the lexer"))
	write(t, filepath.Join(day, "rollout-2027-x2.jsonl"), meta("x2", `"cli"`), said("long first words"))
	write(t, filepath.Join(day, "rollout-2027-x3.jsonl"), meta("x3", `{"subagent":"review"}`), said("a subagent's"))
	write(t, filepath.Join(day, "rollout-2027-x4.jsonl"), meta("x4", `"cli"`), said("<environment_context>"))
	write(t, filepath.Join(home, ".codex", "session_index.jsonl"), `{"id":"x2","thread_name":"Old"}`, `{"id":"x2","thread_name":"Named"}`)
}

func geminiHome(t *testing.T, home, proj string) (chats string) {
	t.Setenv("GEMINI_CLI_HOME", "")
	dir := filepath.Join(home, ".gemini", "tmp", "proj")
	write(t, filepath.Join(dir, ".project_root"), proj)
	chats = filepath.Join(dir, "chats")
	old := time.Now().Add(-time.Hour).UTC().Format(time.RFC3339Nano)
	write(t, filepath.Join(chats, "session-1-g1.jsonl"), `{"sessionId":"g1","kind":"main"}`,
		`{"type":"user","content":[{"text":"<session_context>\nhere"}]}`, `{"type":"user","content":[{"text":"tidy up"}]}`,
		`{"type":"gemini","timestamp":"`+old+`","content":"an old answer"}`)
	write(t, filepath.Join(chats, "session-2-g2.jsonl"), `{"sessionId":"g2","kind":"main"}`, `{"type":"user","content":"hm"}`, `{"$set":{"summary":"Summed up"}}`)
	write(t, filepath.Join(chats, "session-3-g3.jsonl"), `{"sessionId":"g3","kind":"main"}`, `{"type":"user","content":[{"text":"<session_context>"}]}`)
	return chats
}

func TestCodexAndGeminiChats(t *testing.T) {
	home, proj := t.TempDir(), t.TempDir()
	codexHome(t, home, proj)
	geminiHome(t, home, proj)
	var got []string
	for _, c := range loadChats(home) {
		got = append(got, c.agent+" "+c.id+" "+c.title)
		if c.dir != proj {
			t.Errorf("%s is in %s", c.id, c.dir)
		}
	}
	slices.Sort(got)
	if want := []string{"codex x1 fix the lexer", "codex x2 Named", "gemini g1 tidy up", "gemini g2 Summed up"}; !slices.Equal(got, want) {
		t.Errorf("chats: %q\nwant %q", got, want)
	}
}

// Codex says its state in OSC 7501 and its answer to its notify program; the
// turns it runs for itself, which leave no session, are not its answers.
func TestCodexTellsItsAnswer(t *testing.T) {
	home := t.TempDir()
	codexHome(t, home, t.TempDir())
	t.Setenv("HOME", home)
	r := &racer{agent: "codex", subsDir: t.TempDir()}
	r.lastOut.Store(time.Now().UnixNano())
	say := func(s string) { r.scan([]byte("\x1b]" + s + "\x07")) }
	notify := func(id, answer string) {
		write(t, filepath.Join(r.subsDir, "h.1"), fmt.Sprintf(`{"type":"agent-turn-complete","thread-id":%q,"last-assistant-message":%q}`, id, answer))
		say("9;" + subMark + "h.1")
	}
	say("7501;state=working:app=codex")
	notify("title", "Naming the chat")
	notify("x3", "A subagent's")
	if turn, _ := r.lastTurn(); turn != 0 || r.state(time.Now()) != working {
		t.Errorf("a turn of its own counts: turn %d, state %d", turn, r.state(time.Now()))
	}
	say("7501;state=blocked:app=codex:kind=permission")
	if r.state(time.Now()) != waiting || r.finished.Load() {
		t.Error("asking for leave is not waiting, or counts as finished")
	}
	say("7501;state=working:app=codex")
	notify("x1", "Done it.")
	say("7501;state=done:app=codex")
	if turn, answer := r.lastTurn(); turn != 1 || answer != "Done it." || r.session() != "x1" || r.state(time.Now()) != waiting {
		t.Errorf("turn %d, %q, session %q", turn, answer, r.session())
	}
}

// Gemini says its state in its title and its answer in its session's file,
// which another gemini may not be the last to have written to.
func TestGeminiTellsItsAnswer(t *testing.T) {
	home, proj := t.TempDir(), t.TempDir()
	chats := geminiHome(t, home, proj)
	t.Setenv("HOME", home)
	r := &racer{agent: "gemini", dir: proj}
	turn := func(say func()) (int, string) {
		r.scan([]byte("\x1b]0;✦  Working… (proj)\x07"))
		say()
		r.scan([]byte("\x1b]0;◇  Ready (proj)\x07\x1b]0;◇  Ready (proj)\x07"))
		return r.lastTurn()
	}
	now := func() string { return time.Now().UTC().Format(time.RFC3339Nano) }
	n, answer := turn(func() {
		write(t, filepath.Join(chats, "session-4-g4.jsonl"), `{"sessionId":"g4","kind":"main"}`, `{"type":"user","timestamp":"`+now()+`","content":"go"}`,
			`{"type":"gemini","timestamp":"`+now()+`","content":""}`, `{"type":"gemini","timestamp":"`+now()+`","content":"Went."}`)
		f := filepath.Join(chats, "session-1-g1.jsonl")
		data, _ := os.ReadFile(f)
		write(t, f, string(data)+`{"$set":{"memoryScratchpad":{"version":1}}}`)
	})
	if n != 1 || answer != "Went." || r.session() != "g4" {
		t.Errorf("turn %d, %q, session %q", n, answer, r.session())
	}
	time.Sleep(1100 * time.Millisecond) // timestamps are trusted to a second
	if n, answer = turn(func() {}); n != 2 || answer != "" {
		t.Errorf("a turn without an answer (cancelled): turn %d, %q", n, answer)
	}
}

// An opencode that shows nothing is started again; one that drew is not.
func TestAStuckOpencodeStartsAgain(t *testing.T) {
	defer func(d time.Duration) { stuckAfter = d }(stuckAfter)
	stuckAfter = 300 * time.Millisecond
	mark := filepath.Join(t.TempDir(), "started")
	def := agentDef{Name: "opencode", Bin: "sh", Args: func(_, _ string) []string {
		return []string{"-c", `if [ -e "$1" ]; then echo up; sleep 1; echo still; read x; fi; touch "$1"; sleep 60`, "sh", mark}
	}}
	r, err := startRacer(def, "opencode", "", t.TempDir(), "", t.TempDir(), 40, 6, func() {})
	if err != nil {
		t.Fatal(err)
	}
	defer r.stop()
	for end := time.Now().Add(10 * time.Second); !r.onScreen("still") && time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
	}
	if !r.onScreen("still") || r.ended.Load() != 0 {
		t.Errorf("not up after a second start (ended %d)", r.ended.Load())
	}
}

// What is to go to an agent that runs commands unasked waits for the user's
// word, once or for good.
func TestAnUnaskedAgentIsHandedNothingUnseen(t *testing.T) {
	s := newStage(t)
	a, b := s.chat("aaa", "A"), s.chat("bbb", "B")
	b.free = true
	l := s.u.addLink(a, b)
	s.u.give(a, "Go")
	s.until("the answer is held", func() bool { return len(s.u.held) == 1 })
	s.u.sel = 1
	if screen := s.press("b"); len(s.told("bbb")) != 0 || !strings.Contains(screen, "aaa's answer 1") || !strings.Contains(screen, "waits for your OK") {
		t.Errorf("handed over unseen, or not shown:\n%s", screen)
	}
	s.press("c")
	s.until("it goes on", func() bool { return len(s.told("bbb")) == 1 })
	s.u.sel, s.u.boardL = 0, l
	s.press("t")
	s.u.give(a, "Again")
	s.until("the next goes by itself", func() bool { return len(s.told("bbb")) == 2 })
	if kept := s.u.snapshot(); !kept.Links[0].Trusted {
		t.Error("the trust is not remembered")
	}
}

// Opencode is asked for its chats, which are in a database, only where it
// has run.
func TestOpencodeChats(t *testing.T) {
	home, bin := t.TempDir(), t.TempDir()
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	write(t, filepath.Join(bin, "opencode"), "#!/bin/sh", `echo '[{"id":"ses_1","title":"Hi","directory":"/p","time_updated":1798842359000}]'`)
	if err := os.Chmod(filepath.Join(bin, "opencode"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := opencodeChats(home); got != nil {
		t.Errorf("asked where it never ran: %v", got)
	}
	write(t, filepath.Join(home, ".local", "share", "opencode", "opencode.db"))
	if got := opencodeChats(home); len(got) != 1 || got[0].id != "ses_1" || got[0].dir != "/p" || got[0].at.Unix() != 1798842359 {
		t.Errorf("chats: %v", got)
	}
}

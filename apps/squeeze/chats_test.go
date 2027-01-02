package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	limoni "github.com/thebanri/limoni"
	"github.com/thebanri/limoni/core/driver"
	"github.com/thebanri/limoni/testkit"
)

// writeChats gives home a claude session in proj (titled twice, the
// latest title past the first 256 KB), one with no message of the user's,
// one whose folder is gone, and agy's list: a chat in proj, a racer's (its
// first workspace squeeze's hooks), an internal one and one with no
// workspace.
func writeChats(t *testing.T, home, proj string) {
	t.Helper()
	pdir := filepath.Join(home, ".claude", "projects", "-proj")
	if err := os.MkdirAll(pdir, 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(path, data string, at time.Time) {
		t.Helper()
		if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, at, at); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now()
	long := `{"type":"user","cwd":"` + proj + `","message":{"role":"user","content":"fix the parser"}}` + "\n" +
		`{"type":"ai-title","aiTitle":"Parser fix"}` + "\n" +
		strings.Repeat(`{"type":"assistant","message":{"content":[{"type":"text","text":"`+strings.Repeat("x", 1000)+`"}]}}`+"\n", 400) +
		`{"type":"ai-title","aiTitle":"Parser fix and tests"}` + "\n"
	write(filepath.Join(pdir, "aaa.jsonl"), long, now.Add(-time.Hour))
	write(filepath.Join(pdir, "empty.jsonl"), `{"type":"mode","mode":"normal"}`+"\n"+`{"type":"system","cwd":"`+proj+`"}`+"\n", now)
	write(filepath.Join(pdir, "gone.jsonl"), `{"type":"user","cwd":"/no/such/dir","message":{"content":"hi"}}`+"\n", now)

	meta := `{"conversations": {
	  "c1": {"summary": {"ID": "c1", "Title": "Agy in proj", "UpdatedAt": "` + now.Add(-2*time.Hour).UTC().Format(time.RFC3339) + `", "WorkspaceURIs": ["file://` + proj + `"]}},
	  "c2": {"summary": {"ID": "c2", "Title": "A racer", "UpdatedAt": "` + now.Add(-3*time.Hour).UTC().Format(time.RFC3339) + `", "WorkspaceURIs": ["file://` + proj + `/.squeeze/agy-hooks", "file://` + proj + `"]}},
	  "c3": {"summary": {"ID": "c3", "Title": "Internal", "Internal": true, "WorkspaceURIs": ["file://` + proj + `"]}},
	  "c4": {"summary": {"ID": "c4", "Preview": "say hi", "UpdatedAt": "` + now.Add(-4*time.Hour).UTC().Format(time.RFC3339) + `"}}
	}}`
	adir := filepath.Join(home, ".gemini", "antigravity-cli", "cache")
	if err := os.MkdirAll(adir, 0o755); err != nil {
		t.Fatal(err)
	}
	write(filepath.Join(adir, "conversation_metadata.json"), meta, now)
}

func TestLoadChats(t *testing.T) {
	home, proj := t.TempDir(), t.TempDir()
	writeChats(t, home, proj)
	var got []string
	for _, c := range loadChats(home) {
		got = append(got, c.agent+" "+c.id+" "+c.title+" "+strings.Replace(strings.Replace(c.dir, proj, "PROJ", 1), home, "HOME", 1))
	}
	want := []string{
		"claude aaa Parser fix and tests PROJ",
		"agy c1 Agy in proj PROJ",
		"agy c2 A racer PROJ",
		"agy c4 say hi HOME",
	}
	if !slices.Equal(got, want) {
		t.Errorf("chats:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// A chat opens again with its agent's own resume flag, in its folder; agy
// is not let run commands unasked there, as it is in a worktree.
func TestChatDef(t *testing.T) {
	d, _ := chatDef(chat{agent: "claude", id: "aaa", dir: "/p"}, "", false)
	if args := strings.Join(d.Args("", "/p"), " "); !strings.HasSuffix(args, "--resume aaa") || !d.Hooked {
		t.Errorf("claude: %s (hooked %v)", args, d.Hooked)
	}
	d, _ = chatDef(chat{agent: "agy", id: "c1", dir: "/p"}, "", false)
	if args := strings.Join(d.Args("", "/p"), " "); args != "--add-dir /p --conversation c1" || d.Hooked {
		t.Errorf("agy: %s (hooked %v)", args, d.Hooked)
	}
}

// Outside a race: Ctrl+O on the setup screen lists the chats, typing
// filters them, Enter opens one where it was held — the agent runs in
// that folder with its resume flag, and takes the keys — and the card
// shows the folder. A chat has nothing to merge and no job; opened again
// it is the same card; Esc goes back.
func TestOpeningAnOldChat(t *testing.T) {
	home, proj := t.TempDir(), t.TempDir()
	writeChats(t, home, proj)
	bin, out := t.TempDir(), filepath.Join(t.TempDir(), "ran")
	script := "#!/bin/sh\necho \"$(pwd) $*\" > " + out + "\necho resumed\nexec cat >/dev/null\n"
	if err := os.WriteFile(filepath.Join(bin, "claude"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))

	root, base := newRepo(t)
	u := newUI(root, base, "", nil)
	u.home, u.notify, u.wake = home, func(string, string) {}, func() {}
	term := testkit.NewTerminal(120, 30)
	draw := func(ev *limoni.Event) string {
		term.Draw(func(f *limoni.Frame) { u.frame(f, ev) })
		return term.Snapshot()
	}
	press := func(k driver.KeyEvent) string { return draw(&limoni.Event{Type: limoni.EventKey, Key: k}) }
	draw(nil)

	ctrlO, _ := driver.ParseEvent([]byte{0x0f}) // as the terminal sends it
	s := press(ctrlO.Key)
	if u.mode != chatsMode || !strings.Contains(s, "Parser fix and tests") || !strings.Contains(s, "Agy in proj") {
		t.Fatalf("Ctrl+O: mode %v\n%s", u.mode, s)
	}
	for _, c := range "parser" {
		s = press(driver.KeyForRune(c))
	}
	if strings.Contains(s, "Agy in proj") || !strings.Contains(s, "1 chats") {
		t.Fatalf("the filter kept\n%s", s)
	}
	press(driver.KeyEvent{Type: driver.KeyEnter})
	t.Cleanup(func() {
		for _, r := range u.racers {
			r.stop()
		}
	})
	if len(u.racers) != 1 || u.mode != raceMode || !u.attached || u.started {
		t.Fatalf("racers %d, mode %v, attached %v, started %v (%s)", len(u.racers), u.mode, u.attached, u.started, u.status)
	}
	deadline := time.Now().Add(5 * time.Second)
	var ran []byte
	for len(ran) == 0 && time.Now().Before(deadline) {
		ran, _ = os.ReadFile(out)
		time.Sleep(10 * time.Millisecond)
	}
	if got := strings.TrimSpace(string(ran)); !strings.HasPrefix(got, proj+" ") || !strings.HasSuffix(got, "--resume aaa") {
		t.Errorf("claude ran as %q", got)
	}
	press(driver.KeyEvent{Type: driver.KeyF12}) // the keys back
	if st := u.racers[0].state(time.Now()); st != waiting {
		t.Errorf("a chat opened again is %v, not waiting for the user", st)
	}
	s = draw(nil)
	if !strings.Contains(s, filepath.Base(proj)) || !strings.Contains(s, "Parser fix and t") {
		t.Errorf("the chat's card and header:\n%s", s)
	}

	u.askMerge()
	if u.confirm != "" || !strings.Contains(u.status, "nothing to merge") {
		t.Errorf("merging a chat: confirm %q, status %q", u.confirm, u.status)
	}
	press(driver.KeyForRune('o'))
	press(driver.KeyEvent{Type: driver.KeyEnter})
	if len(u.racers) != 1 || u.sel != 0 {
		t.Errorf("opened twice: %d racers", len(u.racers))
	}
	press(driver.KeyEvent{Type: driver.KeyF12})
	press(driver.KeyForRune('o'))
	press(driver.KeyEvent{Type: driver.KeyEsc})
	if u.mode != raceMode {
		t.Errorf("Esc from the chats went to %v", u.mode)
	}

	// A race begun after a chat opened still starts: its worktree, beside the chat.
	log := filepath.Join(t.TempDir(), "log")
	u.mode, u.others, u.chosen = setupMode, []agentDef{fakeAgent("fake", log)}, []int{1}
	u.input.SetValue("the task")
	u.begin()
	draw(nil)
	if !u.started || len(u.racers) != 2 || u.racers[1].dir != filepath.Join(worktreesDir(root), "fake") {
		t.Fatalf("started %v, %d racers (%s)", u.started, len(u.racers), u.status)
	}
	u.sel = 0
	if s := draw(nil); strings.Contains(strings.Split(s, "\n")[0], "#") {
		t.Errorf("the chat is numbered as a job: %q", strings.Split(s, "\n")[0])
	}
}

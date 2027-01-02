package main

import (
	"bufio"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// looker is a window onto a holder, as watchHolder is, without a terminal.
type looker struct {
	conn net.Conn
	got  chan string // all that was shown, a frame at a time
	bye  chan string
}

func look(t *testing.T, path, dir string) *looker {
	t.Helper()
	conn, in, a, err := dial(path, hello{V: wireV, Dir: dir, Cols: 100, Rows: 30, Env: map[string]string{"TERM": "xterm-256color"}})
	if err != nil || a.Err != "" {
		t.Fatalf("no window: %v %s", err, a.Err)
	}
	l := &looker{conn: conn, got: make(chan string, 10000), bye: make(chan string, 1)}
	go func(r *bufio.Reader) {
		defer close(l.got)
		for {
			kind, data, err := readFrame(r)
			if err != nil {
				return
			}
			if kind == byeFrame {
				l.bye <- string(data)
				return
			}
			l.got <- string(data)
		}
	}(in)
	return l
}

func (l *looker) sees(t *testing.T, text string) {
	t.Helper()
	var all strings.Builder
	end := time.After(15 * time.Second)
	for !strings.Contains(all.String(), text) {
		select {
		case s, ok := <-l.got:
			if !ok {
				t.Fatalf("the window closed before %q: %q", text, tail(all.String(), 500))
			}
			all.WriteString(s)
		case <-end:
			t.Fatalf("never saw %q: %q", text, tail(all.String(), 500))
		}
	}
}

func (l *looker) press(t *testing.T, keys string) {
	t.Helper()
	if err := writeFrame(l.conn, inFrame, []byte(keys)); err != nil {
		t.Fatal(err)
	}
}

// The agents go on while no window is there, hand each other their answers,
// and are found as they are by the next window; a window that is closed stops
// them unless the settings say otherwise.
func TestAgentsGoOnWithoutAWindow(t *testing.T) {
	s := newStage(t)
	home, err := os.MkdirTemp("", "sq") // a socket's path has to be short
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(home) })
	dir := t.TempDir()
	if err := privateDir(runDir(home)); err != nil {
		t.Fatal(err)
	}
	for _, name := range deskNames { // show sets them
		if v, ok := os.LookupEnv(name); ok {
			t.Setenv(name, v)
		}
	}
	sp := &spaces{home: home, cfg: &config{Silent: true}}
	u, err := sp.openSpace(dir)
	if err != nil {
		t.Fatal(err)
	}
	a := u.startChat(chat{agent: "claude", id: "aaa", title: "A", dir: dir}, "aaa", false)
	b := u.startChat(chat{agent: "claude", id: "bbb", title: "B", dir: dir}, "bbb", false)
	u.links = []*link{{from: a, to: b}}
	u.mode = raceMode
	r, w := io.Pipe()
	ended := make(chan error, 1)
	go func() { ended <- hold(sp, w) }()
	said, _ := io.ReadAll(r)
	path, ok := strings.CutPrefix(strings.TrimSpace(string(said)), "ok ")
	if !ok {
		t.Fatalf("the holder said %q", said)
	}
	if fi, _ := os.Stat(path); fi.Mode().Perm() != 0o600 {
		t.Errorf("others can open the socket: %v", fi.Mode())
	}

	one := look(t, path, dir)
	one.sees(t, "Needs you")
	if _, _, a, err := dial(path, hello{V: wireV, Dir: dir, Ask: true}); err != nil || !a.Has || !a.Busy {
		t.Errorf("asked, it says %+v, %v", a, err)
	}
	if _, _, a, _ := dial(path, hello{V: wireV, Dir: dir}); a.Err == "" {
		t.Error("a second window was let in unasked")
	}
	one.press(t, "q")
	one.sees(t, "background")
	one.press(t, "b")
	if text := <-one.bye; !strings.Contains(text, "2 agents go on in the background") {
		t.Errorf("goodbye was %q", text)
	}

	// With nobody looking, a's answer reaches b.
	a.emu.Paste("work\n")
	a.emu.SendText("\r")
	for end := time.Now().Add(15 * time.Second); len(s.told("bbb")) == 0; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("the answer was not handed over in the background")
		}
	}

	two := look(t, path, dir)
	two.sees(t, "aaa")
	// Another takes its place, and then is closed like a terminal's window.
	conn, in, ans, err := dial(path, hello{V: wireV, Dir: dir, Here: true, Cols: 80, Rows: 24})
	if err != nil || ans.Err != "" {
		t.Fatalf("-here: %v %s", err, ans.Err)
	}
	if kind, _, err := readFrame(in); err != nil || kind != outFrame {
		t.Errorf("the new window shows nothing: %c %v", kind, err)
	}
	conn.Close()
	select {
	case err := <-ended:
		if err != nil {
			t.Error(err)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("the holder outlived its closed window")
	}
	for _, r := range []*racer{a, b} {
		for end := time.Now().Add(5 * time.Second); r.ended.Load() == 0; time.Sleep(10 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatalf("%s goes on", r.name)
			}
		}
	}
	if _, err := os.Stat(path); err == nil {
		t.Error("the socket was left")
	}
	if all := allSaved(home); len(all) != 1 || len(all[0].Nodes) != 2 {
		t.Errorf("remembered: %+v", all)
	}
}

// Merging never leaves the user's files half merged: conflicts and changes
// in the way are found first, and what was merged can be taken back.
func TestMergeIsSafe(t *testing.T) {
	root, base := newRepo(t)
	dir := filepath.Join(worktreesDir(root), "a")
	if err := excludeSqueeze(root); err != nil {
		t.Fatal(err)
	}
	if err := addWorktree(root, dir, "squeeze/t/a", base); err != nil {
		t.Fatal(err)
	}
	put := func(dir, name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	get := func(name string) string { data, _ := os.ReadFile(filepath.Join(root, name)); return string(data) }
	status := func() string { out, _ := git(root, "status", "--porcelain"); return out }
	put(dir, "main.go", "package main\n\nfunc theirs() {}\n")
	put(dir, "bin", "\x00\x01\x02")
	put(dir, "other.txt", "x\n")

	patch, err := merge(root, dir, "squeeze/t/a", "a", []string{"bin"})
	if err != nil || status() != "A  bin\n" || get("bin") != "\x00\x01\x02" {
		t.Fatalf("only one file: %v, %q", err, status())
	}
	if err := unmerge(root, patch); err != nil || status() != "" {
		t.Fatalf("taken back: %v, %q", err, status())
	}
	put(root, "main.go", "package main\n\nfunc mine() {}\n")
	if _, err := merge(root, dir, "squeeze/t/a", "a", nil); err == nil || status() != " M main.go\n" || !strings.Contains(get("main.go"), "mine") {
		t.Fatalf("over changes of the user's: %v, %q", err, status())
	}
	if _, err := git(root, "commit", "-qam", "mine"); err != nil {
		t.Fatal(err)
	}
	_, err = merge(root, dir, "squeeze/t/a", "a", nil)
	clash, ok := err.(conflictError)
	if !ok || len(clash.files) != 1 || clash.files[0] != "main.go" || status() != "" {
		t.Fatalf("a conflict: %v, %q", err, status())
	}
	if _, err := merge(root, dir, "squeeze/t/a", "a", []string{"other.txt"}); err != nil || status() != "A  other.txt\n" {
		t.Errorf("a file beside the conflict: %v, %q", err, status())
	}
	err = bring(dir, "main", "a")
	if _, ok := err.(conflictError); !ok {
		t.Errorf("bring: %v", err)
	}
	if out, _ := git(dir, "status", "--porcelain"); out != "" {
		t.Errorf("the worktree was left half merged: %q", out)
	}
}

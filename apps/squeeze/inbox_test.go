package main

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/thebanri/limoni"
	"github.com/thebanri/limoni/core/driver"
	"github.com/thebanri/limoni/widgets"
)

// Only what the user is meant to run is a command of an answer: shell blocks
// without their output, and lines that are nothing but one.
func TestCommandsInAnAnswer(t *testing.T) {
	for answer, want := range map[string][]string{
		"Run this:\n```bash\nsudo pacman -S go\n```\nthen\n```go\nfmt.Println()\n```": {"sudo pacman -S go"},
		"```console\n$ ls -l\ntotal 0\n$ pwd\n/home\n```":                             {"ls -l\npwd"},
		"```\n$ git status\n```\n```\njust text\n```":                                 {"git status"},
		"I ran `go test ./...` and it passes.":                                        nil,
		"Next:\n\n- `git push origin main`\n- `README.md`\n- `not-a-program x`\n":     {"git push origin main"},
		"```sh\necho a\x1b]52;c;eA==\x07\n```\n```sh\necho a]52;c;eA==\n```":          {"echo a]52;c;eA=="},
		"```sh\nnever closed": nil,
	} {
		var got []string
		for _, w := range commandsIn(answer) {
			got = append(got, w.cmd)
		}
		if !slices.Equal(got, want) {
			t.Errorf("%q gives %q, want %q", answer, got, want)
		}
	}
}

// A command an agent asks leave for is shown whole and copied with F10, typing
// into an agent or not, and goes once it is answered.
func TestAnAskedCommandIsShownAndCopied(t *testing.T) {
	s := newStage(t)
	a, b := s.chat("aaa", "A"), s.chat("bbb", "B")
	copied := ""
	s.u.copy = func(text string) { copied = text }
	s.u.sel, s.u.attached = 1, true
	cmd := "npm run db:migrate -- --env staging"
	hookFile(t, a, fmt.Sprintf(`{"hook_event_name":"PermissionRequest","tool_name":"Bash","tool_input":{"command":%q,"description":"Adds the table"}}`, cmd))
	if shot := s.draw(nil); !strings.Contains(shot, "asks to run $ "+cmd) || !strings.Contains(shot, "Needs you  1") {
		t.Fatalf("no command bar\n%s", shot)
	}
	if s.press("\x1b[21~"); copied != cmd || !s.u.attached { // F10
		t.Errorf("copied %q, typing %v", copied, s.u.attached)
	}
	shot := s.press("\x1b[13~") // F3
	if s.u.mode != inboxMode || s.u.racers[s.u.sel] != a || !strings.Contains(shot, "$ "+cmd) || !strings.Contains(shot, "Adds the table") {
		t.Fatalf("mode %v, on %s\n%s", s.u.mode, s.u.racers[s.u.sel].name, shot)
	}
	if s.press("d"); copied != "cd '"+a.dir+"'\n"+cmd {
		t.Errorf("with its folder: %q", copied)
	}
	a.answered()
	if shot = s.draw(nil); strings.Contains(shot, cmd) || s.u.needy() != 0 {
		t.Errorf("answered, and still asked\n%s", shot)
	}
	b.endTurn("Done. Now run:\n```sh\nmake install\n```\n```sh\nmake check\n```")
	s.u.toRace()
	s.u.sel, s.u.status = 1, ""
	s.press("\x1b[21~")
	first := copied
	if s.press("\x1b[21~"); first != "make install" || copied != "make check" {
		t.Errorf("one after the other: %q, %q", first, copied)
	}
	if u := s.u; u.barFor() != nil || u.needy() != 0 {
		t.Error("everything is copied, and it still asks")
	}
	if b.promptSent(); len(b.wanted()) != 0 {
		t.Error("the next prompt left the last answer's commands")
	}
}

// F4 finds agents, actions, and old chats, and opens the one picked; letters
// typed into an agent before it go on after Esc.
func TestSearch(t *testing.T) {
	s := newStage(t)
	s.chat("aaa", "Parser")
	s.chat("bbb", "Reviews")
	s.u.sel, s.u.attached = 0, true
	shot := s.press("\x1b[14~") // F4
	if s.u.find == nil || !strings.Contains(shot, "Parser") || !strings.Contains(shot, "Board") {
		t.Fatalf("no search\n%s", shot)
	}
	s.draw(&limoni.Event{Type: limoni.EventKey, Key: driver.KeyEvent{Type: driver.KeyEsc}})
	if s.u.find != nil || !s.u.attached {
		t.Error("Esc took the keys from the agent")
	}
	s.press("\x1b[14~", "r", "e", "v", "i", "e", "w", "s", "\r")
	if s.u.find != nil || s.u.sel != 1 || !s.u.attached || s.u.mode != raceMode {
		t.Errorf("picked %d, typing %v, mode %v", s.u.sel, s.u.attached, s.u.mode)
	}
	s.press("\x1b[14~", "l", "i", "n", "k", " ", "a", "g", "e", "n", "t", "s", "\r")
	if s.u.mode != boardMode {
		t.Errorf("mode %v, want the board", s.u.mode)
	}
}

func TestEditingByWords(t *testing.T) {
	for _, c := range []struct {
		k          driver.KeyEvent
		at         int
		want       string
		wantCursor int
	}{
		{driver.KeyEvent{Type: driver.KeyBackspace, Ctrl: true}, 16, "bir iki  dört ", 14},
		{driver.KeyEvent{Type: driver.KeyBackspace, Ctrl: true}, 8, "bir  dört üç", 4},
		{driver.KeyEvent{Type: driver.KeyRune, Ch: 'w', Ctrl: true}, 3, " iki  dört üç", 0},
		{driver.KeyEvent{Type: driver.KeyDelete, Ctrl: true}, 3, "bir  dört üç", 3},
		{driver.KeyEvent{Type: driver.KeyArrowLeft, Ctrl: true}, 8, "bir iki  dört üç", 4},
		{driver.KeyEvent{Type: driver.KeyArrowRight, Ctrl: true}, 3, "bir iki  dört üç", 7},
		{driver.KeyEvent{Type: driver.KeyBackspace}, 3, "bi iki  dört üç", 2},
	} {
		in := widgets.NewTextAreaState()
		in.SetValue("bir iki  dört üç")
		in.Cursor = c.at
		editKey(in, c.k)
		if in.Value() != c.want || in.Cursor != c.wantCursor {
			t.Errorf("%+v at %d: %q, %d; want %q, %d", c.k, c.at, in.Value(), in.Cursor, c.want, c.wantCursor)
		}
	}
}

// Every screen that is new draws at every size, with a link, a held message
// and a hand-over on it.
func TestNewScreensAtEverySize(t *testing.T) {
	s := newStage(t)
	a, b := s.chat("aaa", "A"), s.chat("bbb", "B")
	b.free = true
	l := s.u.addLink(a, b)
	a.setWants([]want{{cmd: strings.Repeat("make install && ", 20), asks: true}})
	s.u.pass(l, "An answer", time.Now(), true)
	s.u.pass(l, "Another", time.Now(), false)
	for _, m := range []mode{raceMode, boardMode, inboxMode} {
		for w := 1; w < 140; w += 6 {
			for h := 1; h < 44; h += 3 {
				s.term.Resize(uint16(w), uint16(h))
				s.u.mode = m
				s.draw(nil)
				s.u.openFind()
				s.draw(nil)
				s.u.find = nil
			}
		}
	}
}

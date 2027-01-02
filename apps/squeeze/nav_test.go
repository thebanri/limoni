package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// A new workspace can be in any folder: one that is known, found by a word of
// its name, or one typed as a path.
func TestANewWorkspaceInAnotherFolder(t *testing.T) {
	s := newStage(t)
	root, _ := newRepo(t)
	other, _ := newRepo(t)
	h := s.newHall(root)
	h.race("Make it fast", "one")
	if err := os.MkdirAll(filepath.Join(h.sp.home, "Projects", "harbour"), 0o755); err != nil {
		t.Fatal(err)
	}
	h.press("w", "n")
	h.typed(other)
	h.press("\r")
	h.press("\r") // no name: the folder's
	if len(h.sp.list) != 2 || h.u().dir != other || h.u().root != other || h.u().mode != setupMode {
		t.Fatalf("%d workspaces, in %s (%s)", len(h.sp.list), h.u().dir, h.u().status)
	}
	h.u().openSpaces()
	h.press("n")
	h.typed("~/pro")
	if shot := h.draw(nil); !strings.Contains(shot, "~/Projects") {
		t.Errorf("a path is not completed:\n%s", shot)
	}
	h.press("\t")
	h.typed("harb")
	if shot := h.draw(nil); !strings.Contains(shot, "harbour") || !strings.Contains(shot, "chats only") {
		t.Errorf("inside it:\n%s", shot)
	}
	h.press("\r")
	h.typed("Boats")
	h.press("\r")
	if u := h.u(); len(h.sp.list) != 3 || u.label() != "Boats" || u.dir != filepath.Join(h.sp.home, "Projects", "harbour") {
		t.Errorf("%d workspaces, %q in %s", len(h.sp.list), u.label(), u.dir)
	}
	h.u().openSpaces()
	h.press("n")
	h.typed("/nowhere/at/all")
	if h.press("\r"); h.u().entry == nil || len(h.sp.list) != 3 {
		t.Error("a folder that is not there was taken")
	}
}

func TestFoldersByAWord(t *testing.T) {
	known := []string{"/h/Projects/Limoni", "/h/Projects/salon", "/h/notes"}
	if got := folders("proj sal", known, "/h"); !slices.Equal(got, known[1:2]) {
		t.Errorf("%v", got)
	}
	if got := folders("", known, "/h"); len(got) != 3 {
		t.Errorf("%v", got)
	}
}

// The tabs over an agent lead to what there is of it, and back.
func TestTabs(t *testing.T) {
	s, _ := repoStage(t)
	u := s.u
	u.chosen[0] = 1
	s.typed("Write")
	s.press("\r")
	s.until("it is up", func() bool { return len(u.racers) == 1 && u.racers[0].pastes.Load() })
	r := u.racers[0]
	if err := os.WriteFile(filepath.Join(r.dir, "a.txt"), []byte("1"), 0o644); err != nil {
		t.Fatal(err)
	}
	r.refresh(u.base)
	if shot := s.draw(nil); !strings.Contains(shot, "Changes 1") || !strings.Contains(shot, "Check off") || !strings.Contains(shot, "Needs you") {
		t.Fatalf("no tabs:\n%s", shot)
	}
	click := func(label string) {
		t.Helper()
		rows := strings.Split(s.draw(nil), "\n")
		for _, b := range u.buttons {
			if row := []rune(rows[b.y]); b.x+b.w <= len(row) && strings.Contains(string(row[b.x:b.x+b.w]), label) {
				b.act()
				return
			}
		}
		t.Fatalf("no %q to click", label)
	}
	click("Changes")
	if u.mode != compareMode || !strings.Contains(s.draw(nil), "a.txt") {
		t.Error("Changes does not show them")
	}
	click("Chat")
	if u.mode != raceMode {
		t.Error("Chat does not go back")
	}
	if s.press("2"); u.mode != compareMode {
		t.Error("2 is not the second tab")
	}
	s.press("1")
	click("Check")
	if u.mode != settingsMode || u.setTab != 1 {
		t.Error("without a check, its tab does not ask for one")
	}
	// Typing, a click on the strip still does what its letter would.
	u.mode, u.attached = raceMode, true
	click("See the file")
	if u.mode != compareMode {
		t.Error("the strip does nothing while typing")
	}
	for _, size := range [][2]uint16{{50, 10}, {70, 23}, {80, 24}, {200, 60}} {
		s.term.Resize(size[0], size[1])
		for _, m := range []mode{raceMode, compareMode} {
			u.mode = m
			s.draw(nil)
		}
	}
}

// The place under the mouse lights up over a few frames, and goes out after.
func TestPlacesLightUp(t *testing.T) {
	u := &ui{lit: -1}
	at := time.Now()
	u.at = point{5, 12}
	u.light(10, at)
	if u.glow[2] != 0 {
		t.Error("it lights at once")
	}
	u.light(10, at.Add(hoverFor/2))
	if g := u.glow[2]; g < 0.4 || g > 0.6 {
		t.Errorf("half way: %v", g)
	}
	u.light(10, at.Add(2*hoverFor))
	u.at = point{5, 13}
	u.light(10, at.Add(time.Hour)) // idle since: still no jump
	if u.glow[2] != 1 || u.glow[3] != 0 {
		t.Errorf("after an idle hour: %v", u.glow)
	}
	u.at = point{sidebar, 13}
	u.light(10, at.Add(time.Hour))
	u.light(10, at.Add(time.Hour+hoverFor))
	if u.glow != [menuH]float64{} {
		t.Errorf("the mouse is gone: %v", u.glow)
	}
}

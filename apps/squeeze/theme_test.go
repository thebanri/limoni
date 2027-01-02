package main

import (
	"strings"
	"testing"

	"github.com/thebanri/limoni"
	"github.com/thebanri/limoni/core/driver"
)

// The search box shows a theme on everything while it is picked, Esc gives
// the old one back, Enter keeps it for the next start; Clear leaves the
// terminal's own background.
func TestThemes(t *testing.T) {
	was := chosenTheme
	defer func() { chosenTheme = was; use(was) }()
	s := newStage(t)
	s.chat("aaa", "A")
	s.u.openThemes()
	s.draw(nil)
	if groundBg != was.ground {
		t.Fatal("it does not open on the theme in use")
	}
	s.press("\x1b[B")
	if s.draw(nil); groundBg != themes[1].ground || chosenTheme.name != was.name {
		t.Errorf("no preview: %v, chosen %s", groundBg, chosenTheme.name)
	}
	s.draw(&limoni.Event{Type: limoni.EventKey, Key: driver.KeyEvent{Type: driver.KeyEsc}})
	if s.draw(nil); groundBg != was.ground {
		t.Error("Esc kept the preview")
	}
	s.u.openFind()
	s.press("n", "o", "r", "d", "\r")
	chosenTheme = was
	if loadTheme(s.u.home); chosenTheme.name != "Nord" {
		t.Errorf("the next start has %s", chosenTheme.name)
	}
	if shot := s.draw(nil); !strings.Contains(shot, "Theme  Nord") {
		t.Errorf("the list does not name it\n%s", shot)
	}
	for _, th := range themes {
		chosenTheme = th
		s.draw(nil)
		if groundBg != th.ground || (th.ground == limoni.Color(0)) != th.clear {
			t.Errorf("%s: ground %v", th.name, groundBg)
		}
	}
}

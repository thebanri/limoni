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
	s.u.openSettings()
	if shot := s.draw(nil); !strings.Contains(shot, "Nord") {
		t.Errorf("the settings do not name it\n%s", shot)
	}
	for _, th := range themes {
		chosenTheme = th
		s.draw(nil)
		if groundBg != th.ground || (th.ground == limoni.Color(0)) != th.clear {
			t.Errorf("%s: ground %v", th.name, groundBg)
		}
	}
}

// What an agent wrote for a dark terminal can be read on a light ground, and
// what it put on a ground of its own is left alone.
func TestReadableOnLight(t *testing.T) {
	for _, hex := range []string{"#FFFFFF", "#D0D0D0", "#B1B9F9", "#61AFEF"} {
		st := limoni.Style{Fg: limoni.Hex(hex)}
		if readable(&st); brightness(limoni.Hex("#F7F4EC"))-brightness(st.Fg) < 100 {
			t.Errorf("%s stays at %d", hex, brightness(st.Fg))
		}
		own := limoni.Style{Fg: limoni.Hex(hex), Bg: limoni.Hex("#333333")}
		was := own
		if readable(&own); own != was {
			t.Errorf("%s on its own ground was changed", hex)
		}
	}
}

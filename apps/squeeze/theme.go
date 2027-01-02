package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/thebanri/limoni"
)

// theme is the colours squeeze draws itself in. What an agent prints keeps
// its own, on the theme's ground.
// shortcut: all of them are dark, as the agents' own colours are made for the
// terminal they find; a light one needs the agents told to change theirs too.
type theme struct {
	name, about string
	ground      limoni.Color // behind the agents and most screens
	panel       limoni.Color // what stands on it
	list        limoni.Color // the agents down the side; darker
	text, soft  limoni.Color
	accent      limoni.Color // keys, and what waits for the user
	box, pick   limoni.Color // questions and the search; the row picked
	clear       bool
}

func hue(name, about, ground, panel, list, text, soft, accent string) theme {
	t := theme{name: name, about: about, ground: limoni.Hex(ground), panel: limoni.Hex(panel), list: limoni.Hex(list),
		text: limoni.Hex(text), soft: limoni.Hex(soft), accent: limoni.Hex(accent)}
	t.box, t.pick = mix(t.panel, t.text, 0.05), mix(t.panel, t.text, 0.15)
	return t
}

var themes = []theme{
	hue("Grape", "deep purple", "#1A1530", "#241D42", "#120E22", "#E6E1F5", "#9A92B8", "#FFCC00"),
	hue("Coal", "plain dark grey", "#17171A", "#222226", "#0F0F11", "#E2E2E6", "#9898A2", "#FFCC00"),
	hue("Midnight", "dark blue", "#131A2A", "#1C2539", "#0C111D", "#DCE4F5", "#8C9ABB", "#FFD166"),
	hue("Forest", "dark green", "#121D18", "#1A2A23", "#0B1410", "#DDE9E1", "#8DA698", "#F2C14E"),
	hue("Cocoa", "warm brown", "#211A17", "#2D2420", "#16110F", "#EFE4DA", "#AD9C8E", "#F5B950"),
	hue("Rose", "muted plum", "#241822", "#31212E", "#190F17", "#F3E3EC", "#B394A6", "#F7C873"),
	hue("Nord", "cool slate", "#2E3440", "#3B4252", "#272C36", "#ECEFF4", "#A3ADBF", "#EBCB8B"),
	hue("Gruvbox", "retro, warm", "#282828", "#3C3836", "#1D2021", "#EBDBB2", "#A89984", "#FABD2F"),
	{name: "Clear", about: "your terminal's own background, see-through if it is", clear: true,
		soft: limoni.Hex("#9898A2"), accent: limoni.Hex("#FFCC00"), box: limoni.Hex("#26262C"), pick: limoni.Hex("#3A3A46")},
}

var (
	chosenTheme = themes[0] // the one kept; the search box shows others while they are picked
	textFg      limoni.Color
	wellBg      limoni.Color // behind a command
)

func init() { use(chosenTheme) }

// use draws in t from now on.
func use(t theme) {
	yellow = limoni.Style{Fg: t.accent}
	soft = limoni.Style{Fg: t.soft}
	picked = limoni.Style{Bg: t.pick}
	groundBg, panelBg, logBg, modalBg, findBg, textFg = t.ground, t.panel, t.list, t.box, t.box, t.text
	startStyle = limoni.Style{Fg: ink, Bg: t.accent, Modifier: limoni.ModifierBold}
	barStyle = limoni.Style{Bg: mix(t.pick, limoni.RGB(255, 255, 255), 0.04)}
	dotStyle = limoni.Style{Fg: mix(t.box, t.soft, 0.3)}
	wellBg = mix(t.box, limoni.RGB(0, 0, 0), 0.45)
}

func themePath(home string) string { return filepath.Join(stateDir(home), "theme") }

// loadTheme takes up the theme chosen the last time.
func loadTheme(home string) {
	name, _ := os.ReadFile(themePath(home))
	if i := slices.IndexFunc(themes, func(t theme) bool { return t.name == strings.TrimSpace(string(name)) }); i >= 0 {
		chosenTheme = themes[i]
	}
	use(chosenTheme)
}

func (u *ui) setTheme(t theme) {
	chosenTheme = t
	err := os.MkdirAll(stateDir(u.home), 0o700)
	if err == nil {
		err = os.WriteFile(themePath(u.home), []byte(t.name+"\n"), 0o600)
	}
	if err != nil {
		u.say("The theme is not kept: " + err.Error())
	}
}

// openThemes lists the themes in the search box, on the one in use.
func (u *ui) openThemes() {
	u.openFind()
	u.find.in.SetValue("theme ")
	u.find.sel = max(slices.IndexFunc(u.finds(time.Now()), func(x found) bool { return x.theme != nil && x.theme.name == chosenTheme.name }), 0)
}

// look is the theme to draw in: one picked in the search box is shown on
// everything at once, before it is chosen.
func (u *ui) look() theme {
	if u.find != nil {
		if all := u.finds(time.Now()); len(all) > 0 {
			if t := all[min(u.find.sel, len(all)-1)].theme; t != nil {
				return *t
			}
		}
	}
	return chosenTheme
}

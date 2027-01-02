package main

import (
	"image/color"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/thebanri/limoni"
	"github.com/thebanri/limoni/widgets"
)

// theme is the colours squeeze draws itself in. What an agent prints keeps
// its own, on the theme's ground.
// An agent that asks its terminal for the colours is told the theme's, as it
// was when it started.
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

// ownTheme is one of the user's, in the settings file: each colour as #RRGGBB.
type ownTheme struct {
	Name   string `json:"name"`
	Ground string `json:"ground"` // behind the agents
	Panel  string `json:"panel"`  // what stands on it
	List   string `json:"list"`   // the agents down the side
	Text   string `json:"text"`
	Soft   string `json:"soft"` // what matters less
	Accent string `json:"accent"`
}

var hex6 = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

var mine []theme // the user's

func allThemes() []theme { return slices.Concat(themes, mine) }

// ownThemes takes up the user's themes, and names those it cannot read.
func ownThemes(all []ownTheme) (bad []string) {
	mine = nil
	for _, o := range all {
		ok := o.Name != ""
		for _, c := range []string{o.Ground, o.Panel, o.List, o.Text, o.Soft, o.Accent} {
			ok = ok && hex6.MatchString(c)
		}
		if !ok {
			bad = append(bad, o.Name)
			continue
		}
		mine = append(mine, hue(o.Name, "yours", o.Ground, o.Panel, o.List, o.Text, o.Soft, o.Accent))
	}
	return bad
}

// light reports whether the theme in use is dark on light.
var light bool

func brightness(c limoni.Color) int {
	r, g, b := c.RGB()
	return (299*int(r) + 587*int(g) + 114*int(b)) / 1000
}

// tone is an agent's colour, darker on a light ground.
func tone(hex string) limoni.Color {
	c := limoni.Hex(hex)
	if light {
		c = mix(c, limoni.RGB(0, 0, 0), 0.25+0.4*float64(brightness(c))/255)
	}
	return c
}

// readable darkens what an agent wrote for a dark terminal, where it stands on
// the light ground itself.
func readable(st *limoni.Style) {
	none := (limoni.Style{}).Fg
	if st.Bg == none && st.Fg != none && brightness(st.Fg) > 110 && st.Modifier&limoni.ModifierReverse == 0 {
		st.Fg = mix(st.Fg, limoni.RGB(0, 0, 0), 0.25+0.4*float64(brightness(st.Fg))/255)
	}
}

// toRGB is c for the agents' emulator, or other if c is the terminal's own.
func toRGB(c, other limoni.Color) color.Color {
	if c == (limoni.Style{}).Fg {
		c = other
	}
	r, g, b := c.RGB()
	return color.RGBA{r, g, b, 255}
}

// lightCode colours source on a light ground.
var lightCode = widgets.CodeTheme{
	widgets.TokenPlain: {Fg: limoni.Hex("#2A2A2E")}, widgets.TokenKeyword: {Fg: limoni.Hex("#8A2F8F")}, widgets.TokenType: {Fg: limoni.Hex("#0B7261")},
	widgets.TokenString: {Fg: limoni.Hex("#96401C")}, widgets.TokenNumber: {Fg: limoni.Hex("#2F6B1E")}, widgets.TokenComment: {Fg: limoni.Hex("#5C7A52")},
	widgets.TokenFunction: {Fg: limoni.Hex("#7A5B00")}, widgets.TokenPunctuation: {Fg: limoni.Hex("#66666E")},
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
	hue("Paper", "light; agents that ask the terminal follow it", "#F7F4EC", "#FFFFFF", "#ECE7DB", "#2B2A33", "#6F6A7D", "#8A5A00"),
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
	light = !t.clear && brightness(t.ground) > brightness(t.text)
	green, red, cyan, ink = limoni.Style{Fg: limoni.Hex("#98C379")}, limoni.Style{Fg: limoni.Hex("#E06C75")}, limoni.Style{Fg: limoni.Hex("#7FD4E8")}, limoni.Hex("#1E1E1E")
	if light {
		green, red, cyan, ink = limoni.Style{Fg: limoni.Hex("#3B7A1E")}, limoni.Style{Fg: limoni.Hex("#B3333D")}, limoni.Style{Fg: limoni.Hex("#0B6E85")}, limoni.Hex("#FFFFFF")
	}
	yellow = limoni.Style{Fg: t.accent}
	soft = limoni.Style{Fg: t.soft}
	picked = limoni.Style{Bg: t.pick}
	groundBg, panelBg, logBg, modalBg, findBg, textFg = t.ground, t.panel, t.list, t.box, t.box, t.text
	startStyle = limoni.Style{Fg: ink, Bg: t.accent, Modifier: limoni.ModifierBold}
	barStyle = limoni.Style{Bg: mix(t.pick, limoni.RGB(255, 255, 255), 0.04)}
	dotStyle = limoni.Style{Fg: mix(t.box, t.soft, 0.3)}
	wellBg = mix(t.box, limoni.RGB(0, 0, 0), 0.45)
	if light {
		wellBg = mix(t.box, limoni.RGB(0, 0, 0), 0.07)
	}
}

func themePath(home string) string { return filepath.Join(stateDir(home), "theme") }

// loadTheme takes up the theme chosen the last time.
func loadTheme(home string) {
	name, _ := os.ReadFile(themePath(home))
	all := allThemes()
	if i := slices.IndexFunc(all, func(t theme) bool { return t.name == strings.TrimSpace(string(name)) }); i >= 0 {
		chosenTheme = all[i]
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

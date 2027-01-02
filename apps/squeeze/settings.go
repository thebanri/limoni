package main

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/thebanri/limoni"
	"github.com/thebanri/limoni/core/driver"
	"github.com/thebanri/limoni/widgets"
)

// The settings screen (F1): a tab for every workspace, one for this project,
// the teams kept, and the keys.

// setting is a row of it: step goes to the next value or the one before,
// edit asks for one.
type setting struct {
	name, value, help string
	step              func(d int)
	edit              func()
}

var settingTabs = []string{"General", "This project", "Teams", "Keys"}

func (u *ui) openSettings() { u.settingsAt(0) }
func (u *ui) openKeys()     { u.settingsAt(3) }

func (u *ui) settingsAt(tab int) {
	if u.mode != settingsMode {
		u.setBack = u.mode
	}
	u.over(settingsMode)
	u.setTab, u.setSel, u.entry = tab, 0, nil
}

func (u *ui) settingsBack() {
	if u.setBack == raceMode {
		u.toRace()
		return
	}
	u.mode = u.setBack
}

func onOff(on bool) string {
	if on {
		return "on"
	}
	return "off"
}

// cycle is the value d steps after now in all.
func cycle[T comparable](all []T, now T, d int) T {
	i := max(slices.Index(all, now), 0)
	return all[(i+d+len(all))%len(all)]
}

func (u *ui) ask1(title, hint, now string, done func(string)) {
	u.entry = &entry{title: title, hint: hint, blank: true, input: widgets.NewTextAreaState(), done: done}
	u.entry.input.SetValue(now)
}

func (u *ui) settings() []setting {
	c := u.cfg
	switch u.setTab {
	case 0:
		quit := map[string]string{"": "ask me", "keep": "they go on in the background", "stop": "they stop"}
		closed := map[string]string{"": "they stop", "keep": "they go on in the background"}
		idle := c.IdleStop
		if idle == 0 {
			idle = defaultIdleStop
		}
		after := fmt.Sprintf("after %d minutes", idle)
		if idle < 0 {
			after = "never"
		}
		checks := "low, the agents come first"
		if c.FastChecks {
			checks = "full"
		}
		return []setting{
			{"Theme", chosenTheme.name, "Squeeze's colours. F4 and \"theme\" shows each while you pick.", func(d int) {
				all := allThemes()
				at := slices.IndexFunc(all, func(t theme) bool { return t.name == chosenTheme.name })
				u.setTheme(all[(at+d+len(all))%len(all)])
			}, nil},
			{"Agents when you quit", quit[c.OnQuit], "In the background they go on without a window; squeeze in the same folder brings them back.",
				func(d int) { c.OnQuit = cycle([]string{"", "keep", "stop"}, c.OnQuit, d); u.keepConfig() }, nil},
			{"Agents when the window is closed", closed[c.OnClose], "Closing the terminal leaves no time to ask.",
				func(d int) { c.OnClose = cycle([]string{"", "keep"}, c.OnClose, d); u.keepConfig() }, nil},
			{"Background stops by itself", after, "Once none of them has worked for that long, so that they do not hold memory for nothing. Ctrl+R opens them again.",
				func(d int) { c.IdleStop = cycle([]int{10, 30, 60, 240, -1}, idle, d); u.keepConfig() }, nil},
			{"Notifications", onOff(!c.Silent), "On the desktop, when an agent finishes or needs you.",
				func(int) { c.Silent = !c.Silent; u.keepConfig() }, nil},
			{"Priority of checks", checks, "How much of the processor the check command gets while others want it.",
				func(int) { c.FastChecks = !c.FastChecks; u.keepConfig() }, nil},
		}
	case 1:
		if u.root == "" {
			return nil
		}
		p := u.proj()
		plan := map[string]string{"": "waits for my OK, the first", "every": "waits for my OK, every round", "never": "goes out by itself"}
		limit := "none"
		if p.Tokens > 0 {
			limit = fmt.Sprintf("%dk written", p.Tokens)
		}
		or := func(text, none string) string {
			if text == "" {
				return none
			}
			return text
		}
		text := func(title, hint, now string, set func(*projectConfig, string)) func() {
			return func() {
				u.ask1(title, hint, now, func(v string) { u.setProj(func(p *projectConfig) { set(p, v) }) })
			}
		}
		return []setting{
			{"Check", or(u.check, "none"), "Run in an agent's worktree when it stops; it passes if it exits 0.", nil,
				text("The check", "go test ./...   Empty: none", u.check, func(p *projectConfig, v string) { p.Check = v; u.check = v })},
			{"A failed check goes back", fmt.Sprintf("%d times", p.fixes()), "The agent gets the output and tries again. It spends tokens; 0 leaves it to you.",
				func(d int) {
					n := cycle([]int{0, 1, 2, 3, 5, 8}, p.fixes(), d)
					u.setProj(func(p *projectConfig) { p.Fixes = &n })
				}, nil},
			{"A lead's plan", plan[p.Plan], "Parts for agents that run commands unasked (agy, opencode) wait each time, unless it goes out by itself.",
				func(d int) {
					u.setProj(func(p *projectConfig) { p.Plan = cycle([]string{"", "every", "never"}, p.Plan, d) })
				}, nil},
			{"Before an agent starts", or(p.Setup, "nothing"), "A command run in each new worktree, such as npm ci.", nil,
				text("Before an agent starts", "npm ci   Empty: nothing", p.Setup, func(p *projectConfig, v string) { p.Setup = v })},
			{"Copied into each worktree", or(strings.Join(p.copies(), ", "), "nothing"), "Files git ignores, which a worktree would not have.", nil,
				text("Files to copy, with commas between", ".env, .env.local   Empty: nothing", strings.Join(p.copies(), ", "), func(p *projectConfig, v string) {
					p.Copy = nil
					for _, name := range strings.Split(v, ",") {
						if name = strings.TrimSpace(name); name != "" {
							p.Copy = append(p.Copy, name)
						}
					}
					p.NoCopy = p.Copy == nil
				})},
			{"A port for each agent", onOff(!p.NoPort), "PORT is set to another number for each, so that their servers do not collide.",
				func(int) { u.setProj(func(p *projectConfig) { p.NoPort = !p.NoPort }) }, nil},
			{"Shared notes", onOff(u.notes.Load()), "Agents on one job write down what they learn and read the others'.",
				func(int) {
					on := !u.notes.Load()
					u.setProj(func(p *projectConfig) { p.Notes = on })
					for _, o := range u.peers() {
						if o.root == u.root {
							o.notes.Store(on)
						}
					}
				}, nil},
			{"Token limit of an agent", limit, "Past it, nothing more is handed to the agent or sent back by a check. Known for claude only.", nil,
				text("Thousands of tokens it may write", "200   Empty: no limit", strings.TrimPrefix(strconv.Itoa(p.Tokens), "0"), func(p *projectConfig, v string) {
					n, err := strconv.Atoi(strings.TrimSuffix(v, "k"))
					if v != "" && (err != nil || n < 0) {
						u.say(v + " is not a number of thousands, such as 200.")
						return
					}
					p.Tokens = n
				})},
		}
	case 2:
		var out []setting
		for i, t := range c.Teams {
			out = append(out, setting{t.Name, t.about(), "Enter takes it off the list.", nil, func() {
				c.Teams = slices.Delete(c.Teams, i, i+1)
				u.keepConfig()
			}})
		}
		return out
	}
	return nil
}

// keyList is what the Keys tab says; an entry with no key is a heading.
var keyList = [][2]string{
	{"", "Everywhere, also while you type into an agent"},
	{"F1", "settings and these keys"}, {"F3", "inbox: who wants something of you"}, {"F4", "search: agents, actions, workspaces, chats, themes"},
	{"F5", "workspaces"}, {"F6", "old chats"}, {"F7", "board: agents and their links"}, {"F8", "new job"}, {"F9", "compare and merge"},
	{"F10", "copy the command an agent gives you"}, {"F12  Ctrl+]", "stop typing into the agent"},
	{"", "On the agents' screen, when you do not type"},
	{"↑ ↓", "pick an agent"}, {"Enter", "type into it"}, {"1-5", "its tabs: chat, changes, check…"}, {"m", "merge its changes"}, {"l", "link it to another"}, {"s", "two agents side by side"}, {"t", "run the check"}, {"x", "close the agent"},
	{"Tab", "next workspace"}, {"q", "quit"},
	{"", "In the inbox"},
	{"y  n", "allow or refuse what the agent asks, or what is to go to it"}, {"t", "no need to ask before that again"}, {"r", "answer it in a line"}, {"c  d", "copy the command; with cd before it"},
	{"", "On the board"},
	{"l", "link to another"}, {"e", "what the other does with the answer"}, {"v", "only answers that pass the check"}, {"g", "give a job"},
	{"s", "send the last answer now"}, {"c", "hand over what waits for you"}, {"t", "no need to ask"}, {"p", "pause"}, {"d", "unlink"}, {"S", "keep as a team"},
	{"", "When comparing"},
	{"← →", "agent"}, {"↑ ↓", "file"}, {"Space", "merge only the files marked"}, {"v", "beside another agent's"}, {"n", "a note on the file, or the line clicked, to the agent"},
	{"m", "merge"}, {"u", "take the merge back"}, {"g", "commit"}, {"p", "pull request"}, {"r", "bring the agent up to date"}, {"o", "the check's output"},
}

func (u *ui) settingsKey(k limoni.KeyEvent, plain bool) {
	if u.entry != nil {
		u.entryKey(k, plain)
		return
	}
	rows := u.settings()
	last := max(len(rows)-1, 0)
	if u.setTab == 3 {
		last = len(keyList) - 1
	}
	act := func(d int) {
		if u.setSel >= len(rows) {
			return
		}
		switch s := rows[u.setSel]; {
		case s.step != nil:
			s.step(d)
		case s.edit != nil && d > 0:
			s.edit()
		}
	}
	switch {
	case k.Type == limoni.KeyEsc:
		u.settingsBack()
	case k.Type == limoni.KeyTab:
		d := 1
		if k.Shift {
			d = len(settingTabs) - 1
		}
		u.setTab, u.setSel = (u.setTab+d)%len(settingTabs), 0
	case k.Type == limoni.KeyUp:
		u.setSel = max(u.setSel-1, 0)
	case k.Type == limoni.KeyDown:
		u.setSel = min(u.setSel+1, last)
	case k.Type == limoni.KeyPageUp:
		u.setSel = max(u.setSel-10, 0)
	case k.Type == limoni.KeyPageDown:
		u.setSel = min(u.setSel+10, last)
	case k.Type == limoni.KeyRight, k.Type == limoni.KeyEnter && plain, k.Type == limoni.KeySpace:
		act(1)
	case k.Type == limoni.KeyLeft:
		act(-1)
	case plain && k.Ch >= '1' && int(k.Ch-'1') < len(settingTabs):
		u.setTab, u.setSel = int(k.Ch-'1'), 0
	case plain && k.Ch == '?':
		u.openKeys()
	case plain && k.Ch == 'q':
		u.askQuit()
	}
}

func (u *ui) settingsMouse(m driver.MouseEvent) {
	switch m.Button {
	case driver.MouseScrollUp:
		u.settingsKey(limoni.KeyEvent{Type: limoni.KeyUp}, true)
	case driver.MouseScrollDown:
		u.settingsKey(limoni.KeyEvent{Type: limoni.KeyDown}, true)
	}
}

func (u *ui) drawSettings(f *limoni.Frame) {
	a := f.Area()
	u.header(f)
	listW := min(max(a.Width/5, 18), 28)
	list := limoni.NewRect(a.X, a.Y+1, listW, a.Height-2)
	for i, tab := range settingTabs {
		y, st := list.Y+1+2*uint16(i), limoni.Style{}
		if i == u.setTab {
			st = picked
			f.RenderWidget(&limoni.Paragraph{Text: strings.Repeat(" ", int(listW)), Style: st}, limoni.NewRect(list.X, y, listW, 1))
		}
		drawSpans(f, list.X+2, y, listW-3, st, []span{{tab, bold}})
		u.buttons = append(u.buttons, button{x: int(list.X), y: int(y), w: int(listW), h: 2, act: func() { u.setTab, u.setSel, u.entry = i, 0, nil }})
	}
	f.RenderWidget(ground{logBg}, list)

	x, w := a.X+listW+3, a.Width-listW-6
	y, bottom := a.Y+2, a.Y+a.Height-1
	if u.setTab == 3 {
		u.drawKeys(f, limoni.NewRect(x, y, w, bottom-y))
		u.footer(f, "↑↓ scroll · Tab the next tab · Esc back")
		return
	}
	rows := u.settings()
	u.setSel = max(min(u.setSel, len(rows)-1), 0)
	if len(rows) == 0 {
		text := "Nothing here outside a git repository."
		if u.setTab == 2 {
			text = "A team is agents and how they work together. Three are always there when you start a job: a lead with workers, a writer with a reviewer, and a line. " +
				"To keep one of your own, link agents on the board (F7) and press S."
		}
		for i, line := range wrap(text, int(w)) {
			f.RenderWidget(&limoni.Paragraph{Text: line, Style: soft}, limoni.NewRect(x, y+uint16(i), w, 1))
		}
	}
	const rowH = 3
	fit := max(int(bottom-y)/rowH, 1)
	first := max(u.setSel-fit+1, 0)
	for i := first; i < len(rows) && i < first+fit; i++ {
		s, st := rows[i], limoni.Style{}
		if i == u.setSel {
			st = picked
			for j := range uint16(2) {
				f.RenderWidget(&limoni.Paragraph{Text: strings.Repeat(" ", int(w)+2), Style: st}, limoni.NewRect(x-1, y+j, w+2, 1))
			}
		}
		value := cutTo(s.value, int(w)/2)
		if i == u.setSel && s.step != nil {
			value = "‹ " + value + " ›"
		}
		vw := uint16(min(len([]rune(value)), int(w)))
		drawSpans(f, x, y, w-min(vw+1, w), st, []span{{s.name, bold}})
		drawSpans(f, x+w-vw, y, vw, st, []span{{value, yellow}})
		drawSpans(f, x, y+1, w, st, []span{{s.help, soft}})
		u.buttons = append(u.buttons, button{x: int(x), y: int(y), w: int(w), h: 2, act: func() {
			again := u.setSel == i
			if u.setSel = i; again || s.step != nil {
				u.settingsKey(limoni.KeyEvent{Type: limoni.KeyRight}, true)
			}
		}})
		y += rowH
	}
	u.footer(f, "↑↓ pick · ←→ or Enter changes it · Tab the next tab · Esc back")
	if u.entry != nil {
		u.drawEntry(f, limoni.NewRect(a.X+listW, a.Y+1, a.Width-listW, a.Height-2))
	}
}

func (u *ui) drawKeys(f *limoni.Frame, area limoni.Rect) {
	first := min(u.setSel, max(len(keyList)-int(area.Height), 0))
	u.setSel = first
	for i, k := range keyList[first:min(first+int(area.Height), len(keyList))] {
		y := area.Y + uint16(i)
		if k[0] == "" {
			drawSpans(f, area.X, y, area.Width, limoni.Style{}, []span{{k[1], bold}})
			continue
		}
		drawSpans(f, area.X+2, y, 13, limoni.Style{}, []span{{k[0], yellow}})
		drawSpans(f, area.X+16, y, area.Width-min(area.Width, 16), limoni.Style{}, []span{{k[1], limoni.Style{}}})
	}
}

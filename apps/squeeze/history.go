package main

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/thebanri/limoni"
	"github.com/thebanri/limoni/core/cell"
	"github.com/thebanri/limoni/core/driver"
	"github.com/thebanri/limoni/widgets"
)

// The list of workspaces: those open, then every one remembered, the latest
// first, each with its agents and who answers to whom.

// spaceH is the rows a workspace takes in the list, a blank one included.
const spaceH = 3

// openSpaces shows the list, from the screen shown.
func (u *ui) openSpaces() {
	if u.sp == nil {
		return
	}
	if u.mode != spacesMode {
		u.spaceBack = u.mode
	}
	u.over(spacesMode)
	u.entry = nil
	for _, o := range u.sp.list { // what has just changed is in it too
		o.save(time.Now())
	}
	u.past = allSaved(u.home)
	slices.SortFunc(u.past, func(a, b saved) int { return b.At.Compare(a.At) })
	u.spaceSel = u.sp.cur
}

// spacesBack leaves the list for the screen it was opened from.
func (u *ui) spacesBack() {
	u.entry = nil
	u.mode = u.spaceBack
	if u.mode == raceMode {
		u.toRace()
	}
	if len(u.racers) == 0 && u.mode != chatsMode { // the agents it showed are gone
		u.mode = setupMode
	}
}

// spaceRows is the workspaces listed; the first open of them have a tab each.
func (u *ui) spaceRows() (rows []saved, open int) {
	for _, o := range u.sp.list {
		rows = append(rows, o.snapshot())
	}
	open = len(rows)
	for _, k := range u.past {
		if u.sp.byID(k.ID) < 0 {
			rows = append(rows, k)
		}
	}
	return rows, open
}

// openRow shows the workspace picked, with its agents.
func (u *ui) openRow() {
	rows, _ := u.spaceRows()
	if err := u.sp.reopen(rows[u.spaceSel]); err != nil {
		u.say(err.Error())
		return
	}
	if o := u.sp.list[u.sp.cur]; o != u || o.mode == spacesMode {
		u.spacesBack()
	}
}

// spaceName makes a name of what was typed: one line, and no longer than a
// tab can show.
func spaceName(text string) string {
	name, _ := cell.Truncate(strings.Join(strings.Fields(plainText(text)), " "), 40)
	return name
}

// askSpace asks for the name of a new workspace in the folder of the one
// shown.
func (u *ui) askSpace() {
	u.entry = &entry{title: "New workspace in " + tilde(u.dir, u.home), hint: "Its name", input: widgets.NewTextAreaState(),
		done: func(name string) {
			if err := u.sp.fresh(u.dir, spaceName(name)); err != nil {
				u.say(err.Error())
				return
			}
			u.spacesBack()
		}}
}

// askName asks for another name for the workspace picked.
func (u *ui) askName() {
	rows, _ := u.spaceRows()
	k := rows[u.spaceSel]
	u.entry = &entry{title: "Rename " + k.label(u.home), hint: "Its name; empty: its folder's", blank: true, input: widgets.NewTextAreaState(),
		done: func(name string) {
			k.Name = spaceName(name)
			if i := u.sp.byID(k.ID); i >= 0 { // it writes itself down
				u.sp.list[i].name = k.Name
				return
			}
			if err := k.write(u.home); err != nil {
				u.say("Could not rename it: " + err.Error())
				return
			}
			for i := range u.past {
				if u.past[i].ID == k.ID {
					u.past[i].Name = k.Name
				}
			}
		}}
	u.entry.input.SetValue(k.Name)
}

// askRemove asks to close the workspace picked, or to forget one that is not
// open. One open with nothing in it just closes.
func (u *ui) askRemove() {
	rows, open := u.spaceRows()
	u.about = rows[u.spaceSel]
	switch {
	case u.spaceSel >= open:
		u.ask("forget")
	case len(u.about.Nodes) > 0:
		u.ask("leave")
	default:
		u.closeSpace(u.about)
	}
}

// closeSpace closes an open workspace and shows the list again. Squeeze has
// one at least: the last makes way for an empty one of its folder.
func (u *ui) closeSpace(k saved) {
	i := u.sp.byID(k.ID)
	if i < 0 {
		return
	}
	if len(u.sp.list) == 1 {
		if len(k.Nodes) == 0 && k.Name == "" {
			u.say("It is the only one open, and there is nothing in it.")
			return
		}
		if _, err := u.sp.openSpace(k.Dir); err != nil {
			u.say(err.Error())
			return
		}
	}
	u.sp.close(i)
	shown := u.sp.list[u.sp.cur]
	shown.openSpaces()
	shown.say(k.label(u.home) + " is closed. Enter opens it again.")
}

// forget takes a workspace out of the history.
func (u *ui) forget(k saved) {
	if err := os.Remove(statePath(u.home, k.ID)); err != nil {
		u.say(err.Error())
	}
	u.past = slices.DeleteFunc(u.past, func(o saved) bool { return o.ID == k.ID })
}

func (u *ui) spacesKey(k limoni.KeyEvent, plain bool) {
	if u.entry != nil {
		u.entryKey(k, plain)
		return
	}
	rows, _ := u.spaceRows()
	u.spaceSel = min(u.spaceSel, len(rows)-1)
	switch {
	case k.Type == limoni.KeyEsc:
		u.spacesBack()
	case k.Type == limoni.KeyUp || (plain && k.Ch == 'k'):
		u.spaceSel = max(u.spaceSel-1, 0)
	case k.Type == limoni.KeyDown || (plain && k.Ch == 'j'):
		u.spaceSel = min(u.spaceSel+1, len(rows)-1)
	case k.Type == limoni.KeyPageUp:
		u.spaceSel = max(u.spaceSel-5, 0)
	case k.Type == limoni.KeyPageDown:
		u.spaceSel = min(u.spaceSel+5, len(rows)-1)
	case k.Type == limoni.KeyEnter && plain:
		u.openRow()
	case plain && k.Ch == 'n':
		u.askSpace()
	case plain && k.Ch == 'r':
		u.askName()
	case plain && k.Ch == 'x':
		u.askRemove()
	case plain && k.Ch == 'q':
		u.askQuit()
	}
}

func (u *ui) spacesMouse(m driver.MouseEvent) {
	rows, _ := u.spaceRows()
	switch m.Button {
	case driver.MouseScrollUp:
		u.spaceSel = max(u.spaceSel-1, 0)
	case driver.MouseScrollDown:
		u.spaceSel = min(u.spaceSel+1, len(rows)-1)
	}
}

// agentColor is the colour an agent's name is written in.
func agentColor(name string) limoni.Style {
	if i := slices.IndexFunc(builtins, func(d agentDef) bool { return d.Name == name }); i >= 0 {
		return limoni.Style{Fg: limoni.Hex(builtins[i].Color)}
	}
	return limoni.Style{}
}

// span is a piece of a line in one style.
type span struct {
	text  string
	style limoni.Style
}

// makeup says in a line what a workspace holds: how many of each agent, then
// which kinds are linked, both ways or one.
func (s saved) makeup() []span {
	var out []span
	var names []string
	count := map[string]int{}
	for _, n := range s.Nodes {
		if count[n.Agent]++; count[n.Agent] == 1 {
			names = append(names, n.Agent)
		}
	}
	for i, name := range names {
		if i > 0 {
			out = append(out, span{" · ", dim})
		}
		out = append(out, span{fmt.Sprintf("%d %s", count[name], name), agentColor(name)})
	}
	if len(out) == 0 {
		return []span{{"no agents yet", dim}}
	}
	sep := "    "
	for _, p := range s.pairs(func(n savedNode) string { return n.Agent }) {
		out = append(out, span{sep, dim}, span{p.from, agentColor(p.from)}, span{p.arrow, yellow}, span{p.to, agentColor(p.to)})
		sep = ", "
	}
	return out
}

// pair is two agents linked, and the part the link gives.
type pair struct{ from, arrow, to, say string }

// pairs is who is linked to whom, each called what name says, once; two that
// answer each other are one pair.
func (s saved) pairs(name func(savedNode) string) []pair {
	linked := map[[2]string]string{}
	var order [][2]string
	for _, l := range s.Links {
		if l.From < 0 || l.To < 0 || l.From >= len(s.Nodes) || l.To >= len(s.Nodes) {
			continue
		}
		k := [2]string{name(s.Nodes[l.From]), name(s.Nodes[l.To])}
		if _, seen := linked[k]; !seen {
			order = append(order, k)
			linked[k] = l.Say
		}
	}
	var out []pair
	done := map[[2]string]bool{}
	for _, k := range order {
		back := [2]string{k[1], k[0]}
		if done[k] {
			continue
		}
		p := pair{k[0], " → ", k[1], linked[k]}
		if say, both := linked[back]; both && k != back && s.mutual(name, k) {
			p.arrow, done[back] = " ⇄ ", true
			if p.say != "" && say != "" {
				p.say += " / "
			}
			p.say += say
		}
		out = append(out, p)
	}
	return out
}

// mutual reports whether one and the same pair of nodes called k is linked
// both ways: claude→agy beside another agy→claude is not.
func (s saved) mutual(name func(savedNode) string, k [2]string) bool {
	return slices.ContainsFunc(s.Links, func(l savedLink) bool {
		return l.From >= 0 && l.To >= 0 && l.From < len(s.Nodes) && l.To < len(s.Nodes) &&
			name(s.Nodes[l.From]) == k[0] && name(s.Nodes[l.To]) == k[1] &&
			slices.ContainsFunc(s.Links, func(o savedLink) bool { return o.From == l.To && o.To == l.From })
	})
}

// drawSpans writes spans in w columns, over bg.
func drawSpans(f *limoni.Frame, x, y, w uint16, bg limoni.Style, spans []span) {
	for _, s := range spans {
		text, n := cell.Truncate(strings.ReplaceAll(s.text, "\n", " "), int(w))
		if n == 0 {
			return
		}
		f.RenderWidget(&limoni.Paragraph{Text: text, Style: s.style.Merge(limoni.Style{Bg: bg.Bg})}, limoni.NewRect(x, y, uint16(n), 1))
		x, w = x+uint16(n), w-uint16(n)
	}
}

func (u *ui) drawSpaces(f *limoni.Frame) {
	a := f.Area()
	now := time.Now()
	u.header(f)
	rows, open := u.spaceRows()
	u.spaceSel = max(min(u.spaceSel, len(rows)-1), 0)
	box := limoni.NewRect(a.X, a.Y+1, a.Width, a.Height-2)
	if a.Width >= 100 { // what is in the one picked, beside them
		box.Width = a.Width * 3 / 5
		u.drawSpace(f, limoni.NewRect(a.X+box.Width, box.Y, a.Width-box.Width, box.Height), rows[u.spaceSel])
	}
	f.RenderWidget(&limoni.Block{Title: " Workspaces ", TitleStyle: startStyle, Borders: limoni.BorderAll,
		BorderSymbols: limoni.SymbolsRounded, BorderStyle: yellow}, box)
	x, w, bottom := box.X+2, box.Width-4, box.Y+box.Height-2
	if u.entry != nil {
		f.RenderWidget(&limoni.Paragraph{Text: u.entry.title, Style: bold}, limoni.NewRect(x, box.Y+1, w, 1))
		f.RenderWidget(&widgets.TextArea{ID: "entry", State: u.entry.input, Focused: u.confirm == "", Placeholder: u.entry.hint},
			limoni.NewRect(x, box.Y+3, w, 1))
		u.footer(f, "Enter takes it · Esc cancels")
		return
	}
	n := max(int(bottom-box.Y-1)/spaceH, 1)
	first := max(0, u.spaceSel-n+1)
	for i := 0; i < n && first+i < len(rows); i++ {
		at := first + i
		k, y := rows[at], box.Y+1+uint16(i*spaceH)
		st := limoni.Style{}
		if at == u.spaceSel {
			st = picked
			for r := range uint16(2) {
				f.RenderWidget(&limoni.Paragraph{Text: strings.Repeat(" ", int(w)), Style: st}, limoni.NewRect(x, y+r, w, 1))
			}
		}
		name, right, rs := k.label(u.home), ago(k.At, now)+" ago", dim
		if at < open {
			name, right, rs = u.sp.list[at].label(), "● open", green
		}
		rw := uint16(cell.StringWidth(right))
		f.RenderWidget(&limoni.Paragraph{Text: right, Style: rs.Merge(limoni.Style{Bg: st.Bg})}, limoni.NewRect(x+w-rw-1, y, rw, 1))
		drawSpans(f, x+1, y, w-rw-3, st, []span{{name, bold}, {"  " + tilde(k.Dir, u.home), dim}})
		drawSpans(f, x+1, y+1, w-2, st, k.makeup())
		u.buttons = append(u.buttons, button{x: int(x), y: int(y), w: int(w), h: 2, act: func() {
			if u.entry != nil {
				return
			}
			if at == u.spaceSel { // a second click opens it
				u.openRow()
				return
			}
			u.spaceSel = at
		}})
	}
	remove := "Forget"
	if u.spaceSel < open {
		remove = "Close"
	}
	bx := int(x)
	for _, b := range []btn{{"Enter", "Open", u.openRow}, {"n", "New", u.askSpace}, {"r", "Rename", u.askName}, {"x", remove, u.askRemove}} {
		if bx+keyButtonWidth(b) > int(x+w) {
			break
		}
		u.keyButton(f, bx, bottom, b, nil)
		bx += keyButtonWidth(b) + 3
	}
	u.footer(f, fmt.Sprintf("%d workspaces · ↑↓ pick · Enter opens one with its agents · n a new one, with a name · Esc back", len(rows)))
}

// drawSpace says what is in a workspace: each agent with what it was on, and
// the links with the part each gives.
func (u *ui) drawSpace(f *limoni.Frame, box limoni.Rect, k saved) {
	f.RenderWidget(&limoni.Block{Title: " " + k.label(u.home) + " ", TitleStyle: bold, Borders: limoni.BorderAll,
		BorderSymbols: limoni.SymbolsRounded, BorderStyle: dim}, box)
	lines := [][]span{{{tilde(k.Dir, u.home), dim}}, nil}
	if len(k.Nodes) == 0 {
		lines = append(lines, []span{{"Nothing in it yet.", dim}})
	}
	for _, n := range k.Nodes {
		what := n.Task
		if what == "" {
			what = "new chat"
		}
		lines = append(lines, []span{{n.Name, agentColor(n.Agent).Merge(bold)}, {"  " + what, limoni.Style{}}})
	}
	if pairs := k.pairs(func(n savedNode) string { return n.Name }); len(pairs) > 0 {
		lines = append(lines, nil, []span{{"Links", yellow}})
		for _, p := range pairs {
			line := []span{{p.from, bold}, {p.arrow, yellow}, {p.to, bold}}
			if p.say != "" {
				line = append(line, span{"  " + p.say, dim})
			}
			lines = append(lines, line)
		}
	}
	for i, line := range lines {
		if y := box.Y + 1 + uint16(i); y < box.Y+box.Height-1 {
			drawSpans(f, box.X+2, y, box.Width-4, limoni.Style{}, line)
		}
	}
}

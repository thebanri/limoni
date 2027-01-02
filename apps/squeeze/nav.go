package main

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/thebanri/limoni"
	"github.com/thebanri/limoni/core/cell"
)

// What can be done is where it belongs: the places of squeeze in the sidebar,
// what there is of an agent in tabs over it, and what to do next in a strip
// under it.

// menuH is the rows of the places under the cards, a rule included.
const menuH = 9

// menued reports whether the sidebar has the places. A low window has no room
// for them: its buttons are in the header.
func (u *ui) menued(f *limoni.Frame) bool {
	return f.Area().Height >= 24 && len(u.racers) > 0 && (u.mode == raceMode || u.mode == compareMode)
}

// hoverFor is how long a place takes to light up under the mouse, and to go
// out.
const hoverFor = 140 * time.Millisecond

// light moves the glow of the places on: up for the one under the mouse, down
// for the rest. The first of them is in row top.
func (u *ui) light(top int, now time.Time) {
	lit := u.at.y - top
	if u.at.x >= sidebar || lit < 0 || u.confirm != "" || u.find != nil {
		lit = -1
	}
	if lit != u.lit {
		u.lit, u.glowAt = lit, now
		u.animate(hoverFor)
	}
	d := float64(now.Sub(u.glowAt)) / float64(hoverFor)
	u.glowAt = now
	for i := range u.glow {
		if i == lit {
			u.glow[i] = min(u.glow[i]+d, 1)
		} else {
			u.glow[i] = max(u.glow[i]-d, 0)
		}
	}
}

func (u *ui) drawMenu(f *limoni.Frame) {
	a := f.Area()
	y := a.Y + a.Height - menuH
	drawSpans(f, a.X+1, y, sidebar-2, limoni.Style{}, []span{{strings.Repeat("─", sidebar-2), limoni.Style{Fg: dotStyle.Fg}}})
	y++
	top := y
	u.light(int(top), time.Now())
	row := func(b btn, n int) {
		st, key, x := limoni.Style{}, soft, a.X+2
		if g := u.glow[y-top]; g > 0 {
			bg := picked.Bg
			if logBg != (limoni.Style{}).Bg { // Clear has nothing to fade from
				bg = mix(logBg, bg, g)
			}
			f.RenderWidget(sheet{bg}, limoni.NewRect(a.X, y, sidebar, 1))
			key = limoni.Style{Fg: mix(soft.Fg, yellow.Fg, g)}
			if g > 0.5 { // a cell is the smallest step there is
				x++
				drawSpans(f, a.X, y, 1, limoni.Style{Bg: bg}, []span{{"▌", yellow}})
			}
		}
		if n > 0 {
			st = bold
		}
		drawSpans(f, x, y, sidebar-6, limoni.Style{}, []span{{b.label, st}})
		if n > 0 {
			drawSpans(f, x+1+uint16(cell.StringWidth(b.label)), y, 5, limoni.Style{}, []span{{fmt.Sprintf(" %d ", n), startStyle}})
		}
		w := uint16(cell.StringWidth(b.key))
		drawSpans(f, a.X+sidebar-2-w, y, w, limoni.Style{}, []span{{b.key, key}})
		u.buttons = append(u.buttons, button{x: int(a.X), y: int(y), w: sidebar, act: b.act})
		y++
	}
	row(btn{"F3", "Needs you", u.openInbox}, u.needy())
	row(btn{"F7", "Board", u.openBoard}, 0)
	if u.root != "" {
		row(btn{"F9", "Compare", u.compare}, 0)
	}
	row(btn{"F6", "Old chats", u.openChats}, 0)
	row(btn{"F5", "Workspaces", u.openSpaces}, 0)
	row(btn{"F1", "Settings", u.openSettings}, 0)
	row(btn{"?", "Keys", u.openKeys}, 0)
	if u.attached {
		row(btn{"F12", "Stop typing", func() { u.attached = false }}, 0)
	} else {
		row(btn{"q", "Quit", u.askQuit}, 0)
	}
}

// tab is one view of the agent picked.
type tab struct {
	name, n string
	ns      limoni.Style
	on      bool
	act     func()
}

// tabs is what there is to see of r.
func (u *ui) tabs(r *racer) []tab {
	changes := u.mode == compareMode
	ts := []tab{{name: "Chat", on: !changes && !u.viewing(), act: func() {
		u.viewR = nil
		if u.mode == compareMode {
			u.toRace()
		}
	}}}
	look := func(output bool) func() {
		return func() {
			if u.mode != compareMode {
				u.compare()
			}
			u.output, u.outOff = output, 0
		}
	}
	if r.job >= 0 {
		files, _, _ := r.changes()
		n := ""
		if len(files) > 0 {
			n = fmt.Sprint(len(files))
		}
		ts = append(ts, tab{"Changes", n, bold, changes && !(u.output && u.check != ""), look(false)})
		if mark, ms := checkMark(&r.chk); u.check != "" {
			ts = append(ts, tab{"Check", mark, ms, changes && u.output, look(true)})
		} else {
			ts = append(ts, tab{"Check", "off", soft, false, func() { u.settingsAt(1) }})
		}
	}
	if subs := r.subagents(); len(subs) > 0 {
		busy, ns := 0, bold
		for _, s := range subs {
			if s.running() {
				busy, ns = busy+1, green
			}
		}
		n := fmt.Sprint(len(subs))
		if busy > 0 {
			n = fmt.Sprintf("●%d/%d", busy, len(subs))
		}
		ts = append(ts, tab{"Subagents", n, ns, u.viewing(), func() {
			at, _ := shownSubs(subs)
			if u.mode == compareMode {
				u.toRace()
			}
			u.attached, u.viewR, u.viewI, u.subOff = false, r, at[0], 0
		}})
	}
	links := 0
	for _, l := range u.links {
		if l.from == r || l.to == r {
			links++
		}
	}
	n := ""
	if links > 0 {
		n = fmt.Sprint(links)
	}
	return append(ts, tab{"Links", n, bold, false, u.openBoard})
}

// drawTabs writes r's name and its tabs in w columns of row y, with note at
// the right and what is shown between them.
func (u *ui) drawTabs(f *limoni.Frame, r *racer, x, y, w uint16, about, note string, typing bool) {
	f.RenderWidget(sheet{panelBg}, limoni.NewRect(x, y, w, 1))
	bg, c, end := limoni.Style{Bg: panelBg}, limoni.Style{Fg: tone(r.color)}, x+w
	nw := uint16(cell.StringWidth(note))
	if nw < w/2 {
		st := c
		if typing {
			st = limoni.Style{Fg: ink, Bg: c.Fg, Modifier: limoni.ModifierBold}
		}
		end -= nw + 1
		f.RenderWidget(&limoni.Paragraph{Text: note, Style: bg.Merge(st)}, limoni.NewRect(end, y, nw, 1))
	}
	x++
	for _, t := range u.tabs(r) {
		tw := uint16(cell.StringWidth(t.name)) + 4
		if t.n != "" {
			tw += uint16(cell.StringWidth(t.n)) + 1
		}
		if x+tw > end {
			return
		}
		st, on := soft, bg
		if t.on {
			st, on = bold, limoni.Style{Bg: groundBg}
			if groundBg == (limoni.Style{}).Bg { // Clear has none to stand on
				st = bold.Merge(limoni.Style{Modifier: limoni.ModifierUnderline})
			}
			f.RenderWidget(sheet{groundBg}, limoni.NewRect(x, y, tw, 1))
		}
		spans := []span{{"  ", on}, {t.name, st}}
		if t.n != "" {
			spans = append(spans, span{" ", on}, span{t.n, t.ns})
		}
		drawSpans(f, x, y, tw, on, spans)
		u.buttons = append(u.buttons, button{x: int(x), y: int(y), w: int(tw), act: func() {
			if u.entry == nil && u.confirm == "" {
				t.act()
			}
		}})
		x += tw
	}
	if x+12 < end {
		drawSpans(f, x+2, y, end-x-3, bg, []span{{cutTo(oneLine(about), int(end-x)-4), soft}})
	}
}

// pickTab is the key n of the tabs, from 1.
func (u *ui) pickTab(n int) {
	if ts := u.tabs(u.racers[u.sel]); n >= 1 && n <= len(ts) {
		ts[n-1].act()
	}
}

// drawStrip writes how the agent stands and what can be done about it in the
// last row, from the sidebar on; the first of bs is the thing to do. What
// squeeze has just said goes first.
func (u *ui) drawStrip(f *limoni.Frame, how []span, bs []btn) {
	a := f.Area()
	x, y := a.X, a.Y+a.Height-1
	if u.menued(f) {
		x += sidebar
	}
	f.RenderWidget(sheet{panelBg}, limoni.NewRect(x, y, a.X+a.Width-x, 1))
	bg := limoni.Style{Bg: panelBg}
	if u.status != "" && time.Since(u.statusAt) < 8*time.Second {
		f.RenderWidget(&limoni.Paragraph{ID: "status", Text: " " + u.status, Style: yellow.Merge(bg)}, limoni.NewRect(x, y, a.X+a.Width-x, 1))
		return
	}
	n := 0
	for _, s := range how {
		n += cell.StringWidth(s.text)
	}
	drawSpans(f, x+1, y, a.X+a.Width-x-1, bg, how)
	at, end := int(x)+n+4, int(a.X+a.Width)
	for i, b := range bs {
		w := keyButtonWidth(b)
		if b.key == "" { // its key goes to the agent now: a click does it
			w = cell.StringWidth(b.label)
		}
		if i == 0 {
			w += 2
		}
		if at+w > end {
			break
		}
		switch {
		case i == 0:
			text := " " + strings.TrimSpace(b.key+" "+b.label) + " "
			f.RenderWidget(&limoni.Paragraph{Text: text, Style: startStyle}, limoni.NewRect(uint16(at), y, uint16(w), 1))
			u.buttons = append(u.buttons, button{x: at, y: int(y), w: w, act: b.act})
		case b.key == "":
			drawSpans(f, uint16(at), y, uint16(w), bg, []span{{b.label, limoni.Style{}}})
			u.buttons = append(u.buttons, button{x: at, y: int(y), w: w, act: b.act})
		default:
			u.keyButton(f, at, y, b, func(st limoni.Style) limoni.Style { return st.Merge(bg) })
		}
		at += w + 3
	}
}

// nextSteps is how r stands, and what there is to do about it, the likeliest first.
func (u *ui) nextSteps(r *racer, now time.Time) (how []span, bs []btn) {
	files, _, _ := r.changes()
	see := btn{"c", fmt.Sprintf("See the %d files", len(files)), u.compare}
	if len(files) == 1 {
		see.label = "See the file"
	}
	typein := btn{"Enter", "Type into it", func() { u.attached, u.viewR = true, nil }}
	merge := btn{"m", "Merge", func() { u.compare(); u.askMerge() }}
	shut := btn{"x", "Close", func() { u.ask("close") }}
	changed := len(files) > 0 && r.job >= 0
	turn, _ := r.lastTurn()
	st := u.bin(r, now)
	switch {
	case st == 0:
		how = []span{{"◐ " + r.name + " needs you", yellow.Merge(bold)}}
		bs = []btn{{"F3", "See what it wants", u.openInbox}, typein}
	case st == 3:
		how = []span{{"■ Exited", soft}}
		if changed {
			bs = []btn{see, merge}
		}
		bs = append(bs, shut)
	case u.benched(r, now):
		how = []span{{"◌ Waits for its part", soft}}
		bs = []btn{{"F7", "Board", u.openBoard}, typein}
	case st == 1 && turn > 0:
		how = []span{{"✓ Finished", green.Merge(bold)}}
		if mark, ms := checkMark(&r.chk); mark != "" {
			how = append(how, span{"  check ", soft}, span{mark, ms})
		}
		if changed {
			bs = []btn{see, merge, typein}
		} else {
			bs = []btn{typein}
		}
	case st == 1:
		how = []span{{"◐ Waiting for you", yellow}}
		bs = []btn{typein}
	default:
		how = []span{{"● Working", green.Merge(bold)}, {"  " + clock(r.elapsed(now).Round(time.Second)), soft}}
		bs = []btn{typein}
		if changed {
			bs = append(bs, see)
		}
	}
	if len(u.racers) > 1 && st != 3 {
		label := "Two side by side"
		if u.splits() {
			label = "One at a time"
		}
		bs = append(bs, btn{"s", label, u.toggleSplit}, btn{"l", "Link to another", u.linkFrom})
	}
	if u.root != "" {
		bs = append(bs, btn{"n", "New job", u.newJob})
	} else {
		bs = append(bs, btn{"o", "Open a chat", u.openChats})
	}
	if st != 3 {
		bs = append(bs, shut)
	}
	if u.attached { // letters go to the agent
		out := []btn{{"F12", "Stop typing", func() { u.attached = false }}}
		for _, b := range bs {
			if b.key == "Enter" {
				continue
			}
			if !strings.HasPrefix(b.key, "F") {
				b.key = ""
			}
			out = append(out, b)
		}
		bs = out
	}
	return how, bs
}

func (u *ui) toggleSplit() {
	if u.split = !u.split; u.split && !u.splits() {
		u.split = false
		u.say("Two side by side need a wider window.")
	}
}

// linkFrom opens the board on the agent picked, about to link it.
func (u *ui) linkFrom() {
	r := u.racers[u.sel]
	u.openBoard()
	u.sel = slices.Index(u.racers, r)
	u.beginLink()
}

// compareSteps is what can be done with r's changes.
func (u *ui) compareSteps(r *racer) []btn {
	if u.output && u.check != "" {
		return []btn{{"t", "Run it again", func() { u.runCheck(r, true) }}, {"m", "Merge", u.askMerge}, {"Esc", "Chat", u.toRace}}
	}
	if len(u.files) == 0 {
		return []btn{{"Esc", "Chat", u.toRace}}
	}
	label := "Merge all"
	if n := len(u.marks[r]); n > 0 {
		label = fmt.Sprintf("Merge the %d marked", n)
	}
	path := u.files[min(u.fileSel, len(u.files)-1)].Path
	bs := []btn{{"m", label, u.askMerge}}
	if len(u.merges) > 0 {
		bs = append(bs, btn{"g", "Commit", u.askCommit}, btn{"u", "Undo the merge", u.undoMerge})
	}
	bs = append(bs, btn{"Space", "Mark", func() { u.mark(r, path) }})
	if len(u.racers) > 1 {
		bs = append(bs, btn{"v", "Beside another", u.nextBeside})
	}
	return append(bs, btn{"n", "Note to it", func() { u.askNote("") }}, btn{"r", "Bring in my commits", func() { u.update(r) }},
		btn{"p", "Pull request", u.askPull})
}

package main

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/thebanri/limoni"
	"github.com/thebanri/limoni/core/buffer"
	"github.com/thebanri/limoni/core/cell"
	"github.com/thebanri/limoni/core/driver"
	"github.com/thebanri/limoni/widgets"
)

// The board: every agent and chat of the workspace as a node, and the links
// between them as ropes with an arrow where the answers go (rope.go).

const (
	nodeW, nodeH  = 30, 7
	nodeMid       = nodeH / 2               // the row of a node its ropes leave from
	boardSide     = 34                      // columns beside the board, for what is picked
	boardPanel    = 8                       // rows under it instead, in a narrow window
	boardLog      = 5                       // rows under both, for the last hand-overs
	handOverShown = 1500 * time.Millisecond // a hand-over travels along its rope
)

// The theme's ground, what stands on it, and what is darker (theme.go).
var (
	groundBg, panelBg, logBg limoni.Color
	soft                     limoni.Style // what matters less, on them
)

// point is a cell of the board, before it is scrolled.
type point struct{ x, y int }

// grab is what the mouse holds on the board: a node, or the loose end of a
// new link drawn from one.
type grab struct {
	r      *racer
	wire   bool
	dx, dy int   // where in the node it was taken
	at     point // the loose end
}

// entry is a line being typed: on the board a job or a link's part, in the
// list of workspaces a name.
type entry struct {
	title, hint string
	blank       bool // Enter takes it empty too
	input       *widgets.TextAreaState
	done        func(string)
	list        func(text string) []string // what to pick from, if not what is typed
	at          int                        // the one picked
}

func (u *ui) openBoard() {
	if len(u.racers) == 0 {
		return
	}
	u.over(boardMode)
	u.entry, u.linking, u.grab, u.boardL = nil, nil, grab{}, nil
}

// boardLayout is the part of the screen the nodes stand on, the panel beside
// it (under it in a narrow window), and the list of hand-overs, once there
// is one and room for it.
func (u *ui) boardLayout(a limoni.Rect) (area, panel, log limoni.Rect) {
	area = limoni.NewRect(a.X, a.Y+1, a.Width, a.Height-2)
	if a.Width < 76 {
		h := min(boardPanel, area.Height-nodeH) // a node always fits
		area.Height -= h
		return area, limoni.NewRect(a.X, area.Y+area.Height, a.Width, h), log
	}
	if len(u.handed) > 0 && area.Height >= 2*nodeH+boardLog {
		area.Height -= boardLog
		log = limoni.NewRect(a.X, area.Y+area.Height, a.Width, boardLog)
	}
	area.Width -= boardSide
	return area, limoni.NewRect(a.X+area.Width, area.Y, boardSide, area.Height), log
}

// place finds room for the nodes that have none yet, in rows of as many as
// the board is wide.
func (u *ui) place(w int) {
	const gapX, gapY = 20, 3 // room for a rope to hang in, and for its part
	cols := max((w-2+gapX)/(nodeW+gapX), 1)
	for _, r := range u.racers {
		for i := 0; !r.placed; i++ {
			r.x, r.y = 2+i%cols*(nodeW+gapX), 1+i/cols*(nodeH+gapY)
			r.placed = true
			for _, o := range u.racers {
				if o != r && o.placed && abs(o.x-r.x) < nodeW && abs(o.y-r.y) < nodeH {
					r.placed = false
				}
			}
		}
	}
}

func abs(n int) int { return max(n, -n) }

func (u *ui) drawBoard(f *limoni.Frame) {
	now := time.Now()
	u.header(f)
	area, panel, log := u.boardLayout(f.Area())
	u.place(int(area.Width))
	u.follow(area)
	f.RenderWidget(dots{u.boardOff}, area)
	u.drawRopes(f, area, now)
	for i, r := range u.racers {
		u.drawNode(f, area, r, i == u.sel, now)
	}
	u.drawPanel(f, panel)
	u.drawHanded(f, log)
	if u.entry != nil {
		u.drawEntry(f, area)
	}
	switch {
	case u.entry != nil:
		u.footer(f, "Enter takes it · Shift+Enter a new line · Esc cancels")
	case u.linking != nil:
		u.footer(f, "Arrows pick who gets "+u.linking.name+"'s answers · Enter links · b links both ways · Esc cancels")
	default:
		u.footer(f, "Arrows pick · Shift+arrows move · drag ◉ onto another to link · Enter opens it · Esc back"+u.spaceHelp())
	}
}

// dots is the board's ground: a dot here and there, which scroll with it.
type dots struct{ off point }

func (d dots) Draw(ctx cell.Context, buf *buffer.Buffer) {
	a := ctx.Area
	for y := (2 - d.off.y%3) % 3; y < int(a.Height); y += 3 {
		for x := (6 - d.off.x%6) % 6; x < int(a.Width); x += 6 {
			if c := buf.Get(a.X+uint16(x), a.Y+uint16(y)); c != nil {
				*c = cell.Cell{Content: '·', Style: dotStyle}
			}
		}
	}
}

func (dots) SizeHint(m cell.Rect) (uint16, uint16) { return m.Width, m.Height }

var dotStyle limoni.Style

// follow scrolls the board so that the node picked is on it.
func (u *ui) follow(area limoni.Rect) {
	if u.grab.r != nil { // not under the mouse
		return
	}
	r := u.racers[u.sel]
	keep := func(off, at, size, room int) int { return max(min(off, at), at+size-room, 0) }
	u.boardOff.x = keep(u.boardOff.x, r.x, nodeW, int(area.Width))
	u.boardOff.y = keep(u.boardOff.y, r.y, nodeH, int(area.Height))
}

// drawNode draws r as a box in its agent's colour: its state, its job, and
// what waits for it. ◉ on its edge is where a link is drawn from.
func (u *ui) drawNode(f *limoni.Frame, area limoni.Rect, r *racer, on bool, now time.Time) {
	x, y := r.x-u.boardOff.x, r.y-u.boardOff.y
	if x < 0 || y < 0 || x+nodeW > int(area.Width) || y+nodeH > int(area.Height) {
		// shortcut: a node partly off the board is not drawn; cut it when boards outgrow the window.
		return
	}
	nx, ny := area.X+uint16(x), area.Y+uint16(y)
	c := tone(r.color)
	border, title, symbols := limoni.Style{Fg: mix(groundBg, c, 0.6)}, limoni.Style{Fg: c, Modifier: limoni.ModifierBold}, limoni.SymbolsRounded
	if on {
		border, title, symbols = limoni.Style{Fg: c}, limoni.Style{Fg: ink, Bg: c, Modifier: limoni.ModifierBold}, limoni.SymbolsThick
	}
	f.RenderWidget(sheet{panelBg}, limoni.NewRect(nx, ny, nodeW, nodeH)) // ropes pass behind it
	f.RenderWidget(&limoni.Block{Title: " " + cutTo(r.name, nodeW-6) + " ", TitleStyle: title, Borders: limoni.BorderAll,
		BorderSymbols: symbols, BorderStyle: border}, limoni.NewRect(nx, ny, nodeW, nodeH))
	if kind := " " + r.agent + " "; !strings.Contains(r.name, r.agent) && cell.StringWidth(r.name)+len(kind)+6 < nodeW {
		f.RenderWidget(&limoni.Paragraph{Text: kind, Style: soft}, limoni.NewRect(nx+nodeW-2-uint16(len(kind)), ny, uint16(len(kind)), 1))
	}
	line := func(i uint16, text string, st limoni.Style) {
		f.RenderWidget(&limoni.Paragraph{Text: cutTo(text, nodeW-4), Style: st}, limoni.NewRect(nx+2, ny+i, nodeW-4, 1))
	}
	what, st := "● working "+clock(r.elapsed(now).Round(time.Second)), green
	switch r.state(now) {
	case waiting:
		what, st = "◐ waiting", yellow
		if u.benched(r, now) {
			what, st = "◌ waits for its part", soft
		}
		if !r.finished.Load() && r.ask() != "" {
			what = "✋ " + r.ask()
		}
	case done:
		what, st = "■ exited", soft
	}
	line(1, what, st)
	label := wrap(strings.ReplaceAll(r.label(), "\n", " "), nodeW-4)
	line(2, label[0], limoni.Style{})
	if len(label) > 1 {
		line(3, strings.Join(label[1:], " "), limoni.Style{})
	}
	_, answer := r.lastTurn()
	switch ws := r.wanted(); {
	case u.heldFor(r) != nil:
		line(4, "✋ waits for your OK: c", yellow)
	case len(ws) > 0:
		line(4, "$ "+ws[0].cmd, yellow)
	case len(r.inbox) > 0:
		line(4, fmt.Sprintf("✉ %d waiting for it", len(r.inbox)), yellow)
	case answer != "":
		line(4, "“"+answer, soft)
	}
	if files, added, removed := r.changes(); len(files) > 0 {
		drawSpans(f, nx+2, ny+5, nodeW-4, limoni.Style{}, []span{{fmt.Sprintf("+%d ", added), green}, {fmt.Sprintf("−%d", removed), red}, {fmt.Sprintf(" · %d files", len(files)), soft}})
	} else {
		line(5, keepEnd(tilde(projectOf(r.dir), u.home), nodeW-4), soft)
	}
	if canLink(r) == "" {
		f.RenderWidget(&limoni.Paragraph{Text: "◉", Style: yellow}, limoni.NewRect(nx+nodeW-1, ny+nodeMid, 1, 1))
	}
}

// heldFor is the first message that waits for the user's word to go to r.
func (u *ui) heldFor(r *racer) *message {
	for i := range u.held {
		if u.held[i].via.to == r {
			return &u.held[i]
		}
	}
	return nil
}

// label is what r is about: its job, or the chat's title.
func (r *racer) label() string {
	if t := r.aim(); t != "" {
		return t
	}
	return "new chat"
}

// drawPanel says what is known of the link picked, or of the node with its
// links, and what can be done.
func (u *ui) drawPanel(f *limoni.Frame, box limoni.Rect) {
	r, l := u.racers[u.sel], u.pickedLink()
	x, w, bs := box.X+2, box.Width-min(box.Width, 4), u.boardButtons(u.racers[u.sel])
	rows := uint16(min(buttonRows(int(w), bs), int(box.Height)-2))
	u.flowButtons(f, limoni.NewRect(x, box.Y+box.Height-rows-1, w, rows), bs)
	y, bottom := box.Y+1, box.Y+box.Height-rows-2
	if box.Height <= boardPanel { // no room to waste on blank rows
		y, bottom = box.Y, bottom+1
	}
	line := func(st limoni.Style, spans ...span) {
		if y < bottom {
			drawSpans(f, x, y, w, st, spans)
		}
		y++
	}
	part := func(head, text string, st limoni.Style) {
		if box.Height > boardPanel {
			y++
			line(limoni.Style{}, span{head, soft})
		} else {
			text = head + ": " + text
		}
		for _, t := range wrap(strings.ReplaceAll(text, "\n\n", "\n"), int(w)) {
			line(limoni.Style{}, span{t, st})
		}
	}
	name := func(r *racer) span {
		return span{cutTo(r.name, int(w)/2-2), limoni.Style{Fg: tone(r.color), Modifier: limoni.ModifierBold}}
	}
	held := u.heldFor(r) // what it is about to be told comes first
	if l != nil && held == nil {
		held = u.heldFor(l.to)
	}
	switch out := u.outOf(r); {
	case l != nil:
		line(limoni.Style{}, name(l.from), span{" → ", soft}, name(l.to))
		if held != nil {
			part(held.via.from.name+" wrote this; it waits for you", held.said, yellow)
		}
		say := l.say
		switch {
		case l.kind == partLink:
			say = "what " + l.from.name + " gives it to do"
		case l.kind == reportLink:
			say = "puts the answers and the work together"
		case say == "":
			say = "checks it and does what is left"
		}
		part("Its part", say, limoni.Style{})
		part("Hand-overs", fmt.Sprintf("%d, and at most %d in a row", l.n, maxHops), limoni.Style{})
		if l.files && l.kind == "" {
			part("With it", "its work, merged into "+l.to.name+"'s folder", limoni.Style{})
		}
		if l.passing {
			part("Only if", "its work passes the check", limoni.Style{})
		}
		if before := "asks you first"; l.to.free {
			if !u.asks(l) {
				before = "goes without asking you"
			}
			part("Before it goes", before, limoni.Style{})
		}
	default:
		line(limoni.Style{}, name(r))
		if held != nil {
			part(held.via.from.name+" wrote this; it waits for you", held.said, yellow)
		}
		if len(out) == 0 {
			part("Linked to", "Nobody. l links it: what one answers, the other gets.", limoni.Style{})
			break
		}
		part("Its answers go to", "", limoni.Style{})
		y--
		for i, o := range out {
			if y < bottom {
				u.buttons = append(u.buttons, button{x: int(x), y: int(y), w: int(w), act: func() { u.boardL = o }})
			}
			line(limoni.Style{}, span{fmt.Sprint(i+1, "  "), yellow}, name(o.to), span{"  " + o.say, soft})
		}
	}
	if c := r.crew; c != nil && len(c.plan) > 0 {
		part("Its plan waits for you", "", yellow)
		y--
		u.drawPlan(r, line, int(w))
	} else if c != nil && len(c.out) > 0 {
		var names []string
		for o := range c.out {
			names = append(names, o.name)
		}
		slices.Sort(names)
		part("Waits for", strings.Join(names, ", "), limoni.Style{})
	}
	if _, answer := r.lastTurn(); answer != "" { // in what room is left
		part("Last answer", "“"+answer+"”", limoni.Style{})
	}
	f.RenderWidget(ground{panelBg}, box)
}

// drawEntry draws the line being typed, over the foot of the board.
func (u *ui) drawEntry(f *limoni.Frame, area limoni.Rect) {
	h := min(uint16(7), area.Height)
	box := limoni.NewRect(area.X+1, area.Y+area.Height-h, area.Width-2, h)
	f.RenderWidget(sheet{modalBg}, box)
	f.RenderWidget(&limoni.Block{Title: " " + cutTo(u.entry.title, int(box.Width)-6) + " ", TitleStyle: startStyle,
		Borders: limoni.BorderAll, BorderSymbols: limoni.SymbolsRounded, BorderStyle: yellow}, box)
	f.RenderWidget(&widgets.TextArea{ID: "entry", State: u.entry.input, Focused: u.confirm == "", Placeholder: u.entry.hint},
		limoni.NewRect(box.X+2, box.Y+1, box.Width-4, h-2))
	f.RenderWidget(ground{modalBg}, box)
}

// handed is one hand-over, for the list under the board.
type handed struct {
	at       time.Time
	from, to *racer
	text     string
}

// note lists m's hand-over.
func (u *ui) note(m message, now time.Time) {
	first, _, _ := strings.Cut(strings.TrimSpace(m.said), "\n")
	if u.handed = append(u.handed, handed{now, m.via.from, m.via.to, first}); len(u.handed) > 50 {
		u.handed = slices.Delete(u.handed, 0, 1)
	}
}

func (u *ui) drawHanded(f *limoni.Frame, box limoni.Rect) {
	if box.Height == 0 {
		return
	}
	drawSpans(f, box.X+2, box.Y, box.Width-4, limoni.Style{}, []span{{"Hand-overs", bold}})
	for i, h := range u.handed[max(len(u.handed)-boardLog+2, 0):] {
		y := box.Y + 1 + uint16(i)
		who := func(x uint16, r *racer) {
			drawSpans(f, x, y, 14, limoni.Style{}, []span{{cutTo(r.name, 14), limoni.Style{Fg: tone(r.color)}}})
		}
		drawSpans(f, box.X+2, y, 5, limoni.Style{}, []span{{h.at.Format("15:04"), soft}})
		who(box.X+9, h.from)
		drawSpans(f, box.X+24, y, 1, limoni.Style{}, []span{{"→", soft}})
		who(box.X+26, h.to)
		drawSpans(f, box.X+42, y, box.Width-44, limoni.Style{}, []span{{cutTo(h.text, int(box.Width)-44), limoni.Style{}}})
	}
	f.RenderWidget(ground{logBg}, box)
}

// boardButtons is what can be done on the board now, with its keys.
func (u *ui) boardButtons(r *racer) []btn {
	if u.linking != nil {
		return []btn{{"Enter", "Link", func() { u.endLink(false) }}, {"b", "Both ways", func() { u.endLink(true) }},
			{"Esc", "Cancel", func() { u.linking = nil }}}
	}
	out := []btn{{"Enter", "Open", u.openNode}, {"g", "Give a job", u.askJob}, {"l", "Link", u.beginLink}}
	if l := u.pickedLink(); l != nil && l.kind != "" {
		out = append(out, btn{"d", "Take it off the job", func() { u.dropLink(l) }})
	} else if l != nil {
		out = append(out, btn{"e", "Edit part", u.askPart}, btn{"s", "Send last answer", func() { u.sendLast(l) }},
			btn{"d", "Unlink", func() { u.dropLink(l) }})
		if l.from.job >= 0 && l.to.job >= 0 {
			label := "Bring its work"
			if l.files {
				label = "Answer alone"
			}
			out = append(out, btn{"f", label, func() { l.files = !l.files }})
		}
		if u.check != "" && l.from.job >= 0 {
			label := "Only if it passes"
			if l.passing {
				label = "Pass or not"
			}
			out = append(out, btn{"v", label, func() { l.passing = !l.passing }})
		}
		if l.to.free && (l.kind == "" || u.proj().Plan != "never") {
			label := "No need to ask"
			if l.trusted {
				label = "Ask me first"
			}
			out = append(out, btn{"t", label, func() { u.trust(l) }})
		}
	}
	if n := len(u.held); n > 0 {
		label := "Hand over"
		if n > 1 {
			label = fmt.Sprintf("Hand over all %d", n)
		}
		out = append([]btn{{"c", label, u.goOn}}, out...)
	}
	if len(u.links) > 0 {
		label := "Pause"
		if u.paused {
			label = "Resume"
		}
		out = append(out, btn{"p", label, u.pauseLinks}, btn{"S", "Keep as a team", u.keepTeam})
	}
	if r.crew != nil && len(r.crew.plan) > 0 {
		out = append([]btn{{"y", "Give the parts out", func() { u.agree(r) }}, {"r", "Another plan", func() { u.refuse(r) }}}, out...)
	}
	return append(out, btn{"x", "Close", func() { u.ask("close") }})
}

// pickedLink is the link the keys act on: the one picked, or the only one
// of the node picked.
func (u *ui) pickedLink() *link {
	if u.boardL != nil {
		return u.boardL
	}
	if out := u.outOf(u.racers[u.sel]); len(out) == 1 {
		return out[0]
	}
	return nil
}

func (u *ui) openNode() { u.mode, u.attached, u.viewR = raceMode, true, nil }

func (u *ui) pauseLinks() {
	u.paused = !u.paused
	if u.paused {
		u.say("Paused: answers stay where they are. p hands over again from the next one.")
	} else {
		u.say("Answers are handed over again.")
	}
}

func (u *ui) askJob() {
	r := u.racers[u.sel]
	u.entry = &entry{title: "A job for " + r.name, hint: "What should it do? Whoever it is linked to gets its answer", input: widgets.NewTextAreaState(),
		done: func(job string) { u.give(r, job) }}
}

func (u *ui) askPart() {
	l := u.pickedLink()
	if l == nil {
		u.say("Pick a link first: its number, or a click on it.")
		return
	}
	u.entry = &entry{title: l.to.name + "'s part, when " + l.from.name + " has answered", hint: "Review it and list what is wrong. Empty: check it and do what is left",
		blank: true, input: widgets.NewTextAreaState(), done: func(say string) { l.say = say }}
	u.entry.input.SetValue(l.say)
}

func (u *ui) beginLink() {
	r := u.racers[u.sel]
	if why := canLink(r); why != "" {
		u.say(why)
		return
	}
	if len(u.racers) < 2 {
		u.say("There is nobody to link it to yet. o opens a chat beside it.")
		return
	}
	u.linking, u.boardL = r, nil
	u.sel = (u.sel + 1) % len(u.racers)
}

func (u *ui) endLink(both bool) {
	from, to := u.linking, u.racers[u.sel]
	if from == to {
		u.say("Pick another agent for the other end.")
		return
	}
	u.linking = nil
	l := u.addLink(from, to)
	if l != nil && both && u.addLink(to, from) != nil {
		u.say(from.name + " and " + to.name + " hand their answers to each other.")
	}
	for i, r := range u.racers { // the link just made is the one shown
		if r == from {
			u.sel, u.boardL = i, l
		}
	}
}

// entryKey types k into the line being typed.
func (u *ui) entryKey(k limoni.KeyEvent, plain bool) {
	if u.entry.list != nil && u.listKey(k, plain) {
		return
	}
	switch {
	case k.Type == limoni.KeyEsc:
		u.entry = nil
	case k.Type == limoni.KeyEnter && plain:
		e, text := u.entry, strings.TrimSpace(u.entry.input.Value())
		u.entry = nil
		if text != "" || e.blank {
			e.done(text)
		}
	default:
		if editKey(u.entry.input, k) {
			u.entry.at = 0
		}
	}
}

func (u *ui) boardKey(k limoni.KeyEvent, plain bool) {
	if u.entry != nil {
		u.entryKey(k, plain)
		return
	}
	r := u.racers[u.sel]
	var d point
	switch k.Type {
	case limoni.KeyLeft:
		d.x = -1
	case limoni.KeyRight:
		d.x = 1
	case limoni.KeyUp:
		d.y = -1
	case limoni.KeyDown:
		d.y = 1
	case limoni.KeyTab:
		if u.sp != nil {
			u.sp.step(k.Shift)
		}
		return
	case limoni.KeyEsc:
		if u.linking != nil {
			u.linking = nil
		} else if u.boardL != nil {
			u.boardL = nil
		} else {
			u.toRace()
		}
		return
	}
	if d != (point{}) {
		if k.Shift && u.linking == nil {
			r.x, r.y = max(r.x+2*d.x, 0), max(r.y+d.y, 0)
			return
		}
		u.sel, u.boardL = u.towards(d), nil
		return
	}
	if i := int(k.Ch - '1'); plain && k.Type == limoni.KeyRune && i >= 0 && i < len(u.outOf(r)) && u.linking == nil {
		u.boardL = u.outOf(r)[i]
		return
	}
	if plain && u.linking == nil {
		switch k.Ch {
		case 'o':
			u.openChats()
			return
		case 'w':
			u.openSpaces()
			return
		case 'n':
			u.newJob()
			return
		case 'q':
			u.askQuit()
			return
		}
	}
	for _, b := range u.boardButtons(r) { // the rest are on the panel
		if (b.key == "Enter" && k.Type == limoni.KeyEnter) || (plain && k.Type == limoni.KeyRune && b.key == string(k.Ch)) {
			b.act()
			return
		}
	}
}

// towards is the nearest node from the one picked in direction d, or the
// one picked.
func (u *ui) towards(d point) int {
	from, best, dist := u.racers[u.sel], u.sel, 0
	for i, r := range u.racers {
		dx, dy := r.x-from.x, 3*(r.y-from.y) // a row is about as tall as two or three columns
		along, off := dx*d.x+dy*d.y, abs(dx*d.y)+abs(dy*d.x)
		if i == u.sel || along <= 0 {
			continue
		}
		if n := along + 2*off; best == u.sel || n < dist {
			best, dist = i, n
		}
	}
	return best
}

// boardMouse picks and moves nodes, picks links, and draws new ones from a
// node's ◉ onto another node.
func (u *ui) boardMouse(m driver.MouseEvent) {
	area, _, _ := u.boardLayout(limoni.NewRect(0, 0, uint16(u.fullW+sidebar+2), uint16(u.paneH+4)))
	at := point{int(m.X) - int(area.X) + u.boardOff.x, int(m.Y) - int(area.Y) + u.boardOff.y}
	on := -1
	for i, r := range u.racers { // the last drawn is on top
		if at.x >= r.x && at.x < r.x+nodeW && at.y >= r.y && at.y < r.y+nodeH {
			on = i
		}
	}
	switch {
	case m.Button == driver.MouseRelease:
		g := u.grab
		u.grab = grab{}
		if g.wire && on >= 0 {
			if l := u.addLink(g.r, u.racers[on]); l != nil {
				u.boardL = l
			}
		}
	case m.Button != driver.MouseLeft || u.entry != nil:
	case m.Drag && u.grab.wire:
		u.grab.at = at
	case m.Drag && u.grab.r != nil:
		maxX, maxY := u.boardOff.x+int(area.Width)-nodeW, u.boardOff.y+int(area.Height)-nodeH
		u.grab.r.x, u.grab.r.y = max(min(at.x-u.grab.dx, maxX), 0), max(min(at.y-u.grab.dy, maxY), 0)
	case m.Drag || int(m.Y) >= int(area.Y+area.Height) || int(m.Y) < int(area.Y) || int(m.X) >= int(area.X+area.Width):
	case on >= 0 && u.linking != nil:
		u.sel = on
		u.endLink(false)
	case on >= 0:
		r := u.racers[on]
		u.sel, u.boardL = on, nil
		u.grab = grab{r: r, dx: at.x - r.x, dy: at.y - r.y, at: at}
		u.grab.wire = at.x == r.x+nodeW-1 && at.y == r.y+nodeMid && canLink(r) == ""
	default:
		u.boardL = nil
		best := 6.0 // dots: a rope is thin to click on
		for _, l := range u.links {
			if rp, ok := route(point{l.from.x, l.from.y}, point{l.to.x, l.to.y}); ok && rp.far(at) < best {
				best, u.boardL, u.sel = rp.far(at), l, slices.Index(u.racers, l.from)
			}
		}
	}
}

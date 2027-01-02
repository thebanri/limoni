package main

import (
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/thebanri/limoni"
	"github.com/thebanri/limoni/core/cell"
	"github.com/thebanri/limoni/core/driver"
)

// What the agents want of the user: a command one asks leave to run, or
// gives the user to run, shown whole and copied with a key; and the inbox,
// every agent with those that wait for the user first.

// want is a command an agent wants run.
type want struct {
	cmd, why string
	asks     bool // it waits for leave to run it itself; else it is the user's to run
}

// maxWants is how many commands of one answer are kept.
const maxWants = 9

var (
	fenced = regexp.MustCompile("(?ms)^[ \t]*```[ \t]*([\\w-]*)[^\n]*\n(.*?)^[ \t]*```[ \t]*$")
	alone  = regexp.MustCompile("(?m)^[ \t]*(?:[-*] +)?`([^`\n]+)`[ \t]*$")
	shells = []string{"sh", "bash", "zsh", "fish", "shell", "console", "terminal", "shell-session"}
)

// commandsIn is the shell commands an answer gives the user: its shell code
// blocks, and lines that are nothing but one in backquotes.
// shortcut: one inside a sentence is left out, as most of those are what the
// agent ran itself; tell them apart if agents give commands that way.
func commandsIn(answer string) []want {
	var out []want
	add := func(cmd string) {
		cmd = strings.TrimSpace(plainText(cmd))
		if cmd != "" && len(out) < maxWants && !slices.ContainsFunc(out, func(w want) bool { return w.cmd == cmd }) {
			out = append(out, want{cmd: cmd})
		}
	}
	rest := fenced.ReplaceAllStringFunc(answer, func(block string) string {
		m := fenced.FindStringSubmatch(block)
		body := strings.TrimRight(m[2], " \t\n")
		var typed []string // what stands after a prompt; the rest is its output
		for _, line := range strings.Split(body, "\n") {
			if cmd, ok := strings.CutPrefix(strings.TrimSpace(line), "$ "); ok {
				typed = append(typed, cmd)
			}
		}
		switch {
		case len(typed) > 0:
			add(strings.Join(typed, "\n"))
		case slices.Contains(shells, strings.ToLower(m[1])):
			add(body)
		}
		return ""
	})
	for _, m := range alone.FindAllStringSubmatch(rest, -1) {
		if words := strings.Fields(m[1]); len(words) > 1 && onPath(words[0]) {
			add(m[1])
		}
	}
	return out
}

// wanted is a copy of the commands r wants run.
func (r *racer) wanted() []want {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.wants)
}

func (r *racer) setWants(w []want) {
	r.mu.Lock()
	r.wants, r.copied = w, 0
	r.mu.Unlock()
}

// answered drops what r asked leave for: the user has pressed a key that
// answers it, and a refusal is told by no hook.
func (r *racer) answered() {
	r.mu.Lock()
	r.wants = slices.DeleteFunc(r.wants, func(w want) bool { return w.asks })
	r.mu.Unlock()
}

// nextWant is the command of r's to copy next, -1 once the user has copied them
// all. One it asks leave for stays until it is answered.
func (r *racer) nextWant() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	switch {
	case len(r.wants) == 0:
		return -1
	case r.wants[0].asks:
		return 0
	case r.copied >= len(r.wants):
		return -1
	}
	return r.copied
}

// barFor is whose command the bar under the race shows: the picked agent's,
// else the first that has one; nil for none.
func (u *ui) barFor() *racer {
	if len(u.racers) == 0 {
		return nil
	}
	if r := u.racers[u.sel]; r.nextWant() >= 0 {
		return r
	}
	for _, r := range u.racers {
		if r.nextWant() >= 0 {
			return r
		}
	}
	return nil
}

// copyWant puts r's command i on the clipboard; with cd, with the way into
// its folder: a racer's is not the user's.
func (u *ui) copyWant(r *racer, i int, cd bool) {
	ws := r.wanted()
	if i < 0 || i >= len(ws) || u.copy == nil {
		return
	}
	text, what := ws[i].cmd, "Copied."
	if n := strings.Count(text, "\n") + 1; n > 1 {
		what = fmt.Sprintf("Copied %d lines.", n)
	}
	if cd {
		text = "cd '" + strings.ReplaceAll(r.dir, "'", `'\''`) + "'\n" + text
		what = "Copied, with the way into its folder."
	}
	u.copy(text)
	r.mu.Lock()
	r.copied = i + 1
	r.mu.Unlock()
	u.say(what + " Read it, then paste it in a terminal.")
}

var barStyle limoni.Style

// drawBar puts the command an agent wants run in the last row, in place of
// the help: a click or F10 copies it.
func (u *ui) drawBar(f *limoni.Frame) {
	r := u.barFor()
	if r == nil || (u.status != "" && time.Since(u.statusAt) < 8*time.Second) {
		return
	}
	a := f.Area()
	if u.menued(f) {
		a.X, a.Width = a.X+sidebar, a.Width-sidebar
	}
	y := a.Y + a.Height - 1
	ws := r.wanted()
	at := min(max(r.nextWant(), 0), len(ws)-1)
	if at < 0 { // answered since barFor looked
		return
	}
	w := ws[at]
	label := " gives you "
	if w.asks {
		label = " asks to run "
	}
	key := "F10 Copy "
	if len(ws) > 1 {
		key = fmt.Sprintf("%d/%d  F10 Copy ", at+1, len(ws))
	}
	f.RenderWidget(sheet{barStyle.Bg}, limoni.NewRect(a.X, y, a.Width, 1))
	room := int(a.Width) - len(key) - 2
	drawSpans(f, a.X, y, uint16(max(room, 0)), barStyle, []span{{" " + r.name, limoni.Style{Fg: tone(r.color), Modifier: limoni.ModifierBold}},
		{label, dim}, {"$ ", yellow}, {oneLine(w.cmd), bold}})
	f.RenderWidget(&limoni.Paragraph{Text: key, Style: yellow.Merge(barStyle)}, limoni.NewRect(a.X+a.Width-uint16(len(key)), y, uint16(len(key)), 1))
	u.buttons = append(u.buttons, button{x: int(a.X), y: int(y), w: int(a.Width), act: func() { u.copyWant(r, r.nextWant(), false) }})
}

func oneLine(s string) string { return strings.ReplaceAll(s, "\n", " ⏎ ") }

// ── the inbox ───────────────────────────────────────────────────────────

// bins is how the inbox sorts the agents.
var bins = []string{"Needs you", "Done", "Working", "Stopped"}

func (u *ui) bin(r *racer, now time.Time) int {
	switch st := r.state(now); {
	case st == done:
		return 3
	case r.crew != nil && len(r.crew.plan) > 0:
		return 0
	case r.nextWant() >= 0 || u.heldFor(r) != nil || (st == waiting && !r.finished.Load() && r.ask() != ""):
		return 0
	case st == waiting && r.unstarted() && !u.benched(r, now):
		return 0
	case st == waiting:
		return 1
	}
	return 2
}

// unstarted reports whether r was given a task and has not ended a turn on it
// yet: when it waits, it is on a question of its own, as whether to trust the
// folder, which no hook tells of.
func (r *racer) unstarted() bool {
	turn, _ := r.lastTurn()
	return r.hooked.Load() && !r.reopened && !r.finished.Load() && turn == 0
}

// needy is how many agents wait for the user's word.
func (u *ui) needy() (n int) {
	now := time.Now()
	for _, r := range u.racers {
		if u.bin(r, now) == 0 {
			n++
		}
	}
	return n
}

// openInbox shows the inbox, on the first agent that needs the user.
func (u *ui) openInbox() {
	if len(u.racers) == 0 {
		return
	}
	u.over(inboxMode)
	u.sel, u.inCmd = u.inboxOrder(time.Now())[0], 0
}

// inboxOrder is the racers as the inbox lists them, by index.
func (u *ui) inboxOrder(now time.Time) []int {
	out := make([]int, len(u.racers))
	for i := range out {
		out[i] = i
	}
	slices.SortStableFunc(out, func(a, b int) int { return u.bin(u.racers[a], now) - u.bin(u.racers[b], now) })
	return out
}

func (u *ui) inboxKey(k limoni.KeyEvent, plain bool) {
	r := u.racers[u.sel]
	order := u.inboxOrder(time.Now())
	at, n := slices.Index(order, u.sel), len(r.wanted())
	move := func(d int) { u.sel, u.inCmd = order[max(min(at+d, len(order)-1), 0)], 0 }
	switch {
	case k.Type == limoni.KeyEsc:
		u.toRace()
	case k.Type == limoni.KeyUp || (plain && k.Ch == 'k'):
		move(-1)
	case k.Type == limoni.KeyDown || (plain && k.Ch == 'j'):
		move(1)
	case n > 0 && (k.Type == limoni.KeyLeft || k.Type == limoni.KeyRight):
		d := 1
		if k.Type == limoni.KeyLeft {
			d = n - 1
		}
		u.inCmd = (u.inCmd + d) % n
	case k.Type == limoni.KeyEnter && plain:
		u.openNode()
	case plain && k.Ch == 'c':
		u.copyWant(r, u.inCmd, false)
	case plain && k.Ch == 'd':
		u.copyWant(r, u.inCmd, true)
	case plain && k.Ch == 'y':
		u.allow(r)
	case plain && k.Ch == 'n':
		u.deny(r)
	case plain && k.Ch == 't' && u.canTrust(r):
		u.allowAll(r)
	case plain && k.Ch == 'r':
		u.reply(r)
	case plain && k.Ch == 'b' && u.heldFor(r) != nil:
		u.openBoard()
	case plain && k.Ch == 'q':
		u.askQuit()
	}
}

// canAllow reports whether the question r asks can be answered from here:
// claude's, while its dialog is on its screen, where 1 is yes and Esc no.
func (u *ui) canAllow(r *racer) bool {
	ws := r.wanted()
	return r.agent == "claude" && len(ws) > 0 && ws[0].asks && r.onScreen("1. Yes")
}

// allow says yes to r: to its plan, or to the command it asks to run.
func (u *ui) allow(r *racer) {
	switch {
	case r.crew != nil && len(r.crew.plan) > 0:
		u.agree(r)
	case u.canAllow(r):
		u.press(r, "1", " runs it.")
	case u.heldFor(r) != nil:
		u.letGo(func(m message) bool { return m.via.to == r })
	default:
		u.say("Nothing here to say yes to. Enter opens its chat.")
	}
}

// canTrust reports whether what waits for the user's OK to go out could go by
// itself from now on.
func (u *ui) canTrust(r *racer) bool {
	if r.crew != nil && len(r.crew.plan) > 0 {
		return len(u.unasked(r)) > 0
	}
	m := u.heldFor(r)
	return m != nil && u.asks(m.via)
}

// allowAll says yes to r, and to all that goes the same way after it.
func (u *ui) allowAll(r *racer) {
	if r.crew != nil && len(r.crew.plan) > 0 {
		for _, l := range u.unasked(r) {
			l.trusted = true
		}
		u.agree(r)
		return
	}
	for _, m := range u.held {
		if m.via.to != r {
			continue
		}
		m.via.trusted = true
		for _, l := range u.links { // the answers of a crew come as one
			if m.via.kind == reportLink && l.kind == reportLink && l.to == r {
				l.trusted = true
			}
		}
	}
	u.letGo(func(m message) bool { return m.via.to == r })
}

func (u *ui) deny(r *racer) {
	switch {
	case r.crew != nil && len(r.crew.plan) > 0:
		u.refuse(r)
	case u.canAllow(r):
		u.press(r, "\x1b", " does not run it. r tells it what to do instead.")
		none := ""
		r.askText.Store(&none)
		go func() { // Claude's prompt is back, but no hook says so after a refusal
			time.Sleep(time.Second)
			if !r.onScreen("1. Yes") {
				r.finished.Store(true)
				u.wake()
			}
		}()
	default:
		u.say("Nothing here to refuse. Enter opens its chat.")
	}
}

func (u *ui) press(r *racer, key, what string) {
	r.answered()
	go r.emu.SendText(key) // it may wait for the agent to read
	u.say(r.name + what)
}

// reply asks for a line to r, without opening its chat.
func (u *ui) reply(r *racer) {
	if why := canLink(r); why != "" {
		u.say("Enter opens its chat: " + why)
		return
	}
	u.ask1("To "+r.name, "It gets this as soon as it has stopped", "", func(text string) {
		if text != "" {
			u.say(r.name + " gets it.")
			u.tell(r, text)
		}
	})
}

func (u *ui) inboxMouse(m driver.MouseEvent) {
	switch m.Button {
	case driver.MouseScrollUp:
		u.inboxKey(limoni.KeyEvent{Type: limoni.KeyUp}, true)
	case driver.MouseScrollDown:
		u.inboxKey(limoni.KeyEvent{Type: limoni.KeyDown}, true)
	}
}

// tells is what an agent is at, in a few words, for the inbox's list.
func (u *ui) tells(r *racer, now time.Time) string {
	if r.crew != nil && len(r.crew.plan) > 0 {
		return "its plan waits for your OK"
	}
	if ws := r.wanted(); len(ws) > 0 {
		return "$ " + oneLine(ws[0].cmd)
	}
	if u.heldFor(r) != nil {
		return "a message for it waits for your OK"
	}
	if r.state(now) == waiting && !r.finished.Load() && r.ask() != "" {
		return r.ask()
	}
	if _, answer := r.lastTurn(); answer != "" && r.finished.Load() {
		return answer
	}
	return r.label()
}

func (u *ui) drawInbox(f *limoni.Frame) {
	a, now := f.Area(), time.Now()
	u.header(f)
	listW := min(max(a.Width*2/5, 24), 46)
	list := limoni.NewRect(a.X, a.Y+1, listW, a.Height-2)
	y, bottom, last := list.Y+1, list.Y+list.Height, -1
	for _, i := range u.inboxOrder(now) {
		r := u.racers[i]
		b := u.bin(r, now)
		if b != last {
			if y+3 > bottom {
				break
			}
			n := 0
			for _, o := range u.racers {
				if u.bin(o, now) == b {
					n++
				}
			}
			count := dim
			if b == 0 {
				count = yellow
			}
			drawSpans(f, list.X+2, y, listW-3, limoni.Style{}, []span{{bins[b], bold}, {fmt.Sprintf("  %d", n), count}})
			y, last = y+2, b
		}
		if y+2 > bottom {
			break // shortcut: what does not fit is not listed; scroll it when a workspace holds that many
		}
		st := limoni.Style{}
		if i == u.sel {
			st = picked
			for j := range uint16(2) {
				f.RenderWidget(&limoni.Paragraph{Text: strings.Repeat(" ", int(listW)), Style: st}, limoni.NewRect(list.X, y+j, listW, 1))
			}
		}
		t := clock(r.elapsed(now).Round(time.Second))
		f.RenderWidget(&limoni.Paragraph{Text: t, Style: dim.Merge(st)}, limoni.NewRect(list.X+listW-uint16(len(t))-1, y, uint16(len(t)), 1))
		drawSpans(f, list.X+2, y, listW-uint16(len(t))-5, st, []span{{"● ", limoni.Style{Fg: tone(r.color)}}, {r.name, bold}})
		what := dim
		if b == 0 {
			what = yellow
		}
		drawSpans(f, list.X+4, y+1, listW-5, st, []span{{u.tells(r, now), what}})
		u.buttons = append(u.buttons, button{x: int(list.X), y: int(y), w: int(listW), h: 2, act: func() {
			if u.sel == i { // a second click opens its chat
				u.openNode()
				return
			}
			u.sel, u.inCmd = i, 0
		}})
		y += 3
	}
	u.drawWanted(f, limoni.NewRect(a.X+listW, a.Y+1, a.Width-listW, a.Height-2), now)
	f.RenderWidget(ground{logBg}, list)
	u.footer(f, "↑↓ agent · ←→ command · c copies it · r answers it · Enter opens the chat · Esc back")
}

// drawWanted says what the agent picked wants: its commands, each whole, and
// what it said.
func (u *ui) drawWanted(f *limoni.Frame, box limoni.Rect, now time.Time) {
	r := u.racers[u.sel]
	ws := r.wanted()
	u.inCmd = max(min(u.inCmd, len(ws)-1), 0)
	x, w, y, bottom := box.X+3, box.Width-min(box.Width, 6), box.Y+1, box.Y+box.Height-2
	line := func(st limoni.Style, spans ...span) {
		if y < bottom {
			drawSpans(f, x, y, w, st, spans)
		}
		y++
	}
	does := map[int]string{0: " waits for you", 1: " has finished", 2: " is working", 3: " has stopped"}[u.bin(r, now)]
	plans := r.crew != nil && len(r.crew.plan) > 0
	switch {
	case plans:
		does = " wants to give these parts out"
	case len(ws) > 0 && ws[0].asks:
		does = " asks to run a command"
	case len(ws) == 1:
		does = " gives you a command to run"
	case len(ws) > 1:
		does = fmt.Sprintf(" gives you %d commands to run", len(ws))
	case u.bin(r, now) == 0 && r.unstarted() && r.ask() == "":
		does = " waits for you on its own screen"
	case u.bin(r, now) == 0 && r.ask() != "":
		does = ": " + r.ask()
	}
	line(limoni.Style{}, span{r.name, limoni.Style{Fg: tone(r.color), Modifier: limoni.ModifierBold}}, span{does, bold})
	about := r.label()
	if files, plus, minus := r.changes(); len(files) > 0 {
		about = fmt.Sprintf("+%d −%d · %d files · %s", plus, minus, len(files), about)
	}
	line(limoni.Style{}, span{about, dim})
	line(limoni.Style{}, span{"in " + tilde(r.dir, u.home), dim})
	if text := r.usage().String(); text != "" {
		line(limoni.Style{}, span{text, dim})
	}
	y++
	if plans {
		u.drawPlan(r, line, int(w))
		then := fmt.Sprintf("From then on they work by themselves, for up to %d rounds. F1 has you asked every time.", maxRounds)
		if ls := u.unasked(r); len(ls) > 0 {
			then = ls[0].to.name + " runs commands without asking, so you see each plan with a part for it. t: no need to ask from now on."
		}
		line(limoni.Style{}, span{then, dim})
		y++
	}
	for i, c := range ws {
		if c.why != "" {
			line(limoni.Style{}, span{c.why, limoni.Style{}})
		}
		st, top := limoni.Style{Bg: wellBg}, y
		if i == u.inCmd {
			st = barStyle
		}
		rows := wrap(c.cmd, int(w)-4)
		for j, text := range append(append([]string{""}, rows...), "") { // a blank row above and below
			if y < bottom {
				f.RenderWidget(&limoni.Paragraph{Text: strings.Repeat(" ", int(w)), Style: st}, limoni.NewRect(x, y, w, 1))
			}
			mark := "  "
			if j == 1 {
				mark = "$ "
			}
			line(st, span{" " + mark, yellow}, span{text, bold})
		}
		u.buttons = append(u.buttons, button{x: int(x), y: int(top), w: int(w), h: len(rows) + 2, act: func() {
			u.inCmd = i
			u.copyWant(r, i, false)
		}})
		y++
	}
	if m := u.heldFor(r); m != nil {
		line(limoni.Style{}, span{m.via.from.name + " wrote this for it. y hands it over.", yellow})
		for _, text := range wrap(m.said, int(w)) {
			line(limoni.Style{}, span{text, limoni.Style{}})
		}
		y++
	}
	if _, answer := r.lastTurn(); answer != "" && !plans && (len(ws) == 0 || !ws[0].asks) {
		line(limoni.Style{}, span{"What it said", bold})
		for _, text := range wrap(answer, int(w)) {
			line(limoni.Style{}, span{text, limoni.Style{}})
		}
	}
	bs := []btn{{"Enter", "Open chat", u.openNode}}
	if len(ws) > 0 {
		bs = append([]btn{{"c", "Copy", func() { u.copyWant(r, u.inCmd, false) }}, {"d", "Copy with cd " + filepath.Base(r.dir), func() { u.copyWant(r, u.inCmd, true) }}}, bs...)
	}
	if u.heldFor(r) != nil {
		bs = append(bs, btn{"b", "Board", u.openBoard})
	}
	bs = append(bs, btn{"r", "Answer", func() { u.reply(r) }})
	switch {
	case plans:
		bs = append([]btn{{"y", "Give them out", func() { u.allow(r) }}, {"n", "Another plan", func() { u.deny(r) }}}, bs...)
	case u.canAllow(r):
		bs = append([]btn{{"y", "Allow", func() { u.allow(r) }}, {"n", "Refuse", func() { u.deny(r) }}}, bs...)
	case u.heldFor(r) != nil:
		bs = append([]btn{{"y", "Hand it over", func() { u.allow(r) }}}, bs...)
	}
	if u.canTrust(r) {
		bs = slices.Insert(bs, 1, btn{"t", "No need to ask", func() { u.allowAll(r) }})
	}
	u.flowButtons(f, limoni.NewRect(x, bottom+1, w, 1), bs)
}

// flowButtons draws buttons from the left of box, going to its next row when
// one is full; the first is the one to press.
func (u *ui) flowButtons(f *limoni.Frame, box limoni.Rect, bs []btn) {
	x, y := int(box.X), box.Y
	for i, b := range bs {
		n := keyButtonWidth(b)
		if x+n+2 > int(box.X+box.Width) && x > int(box.X) {
			x, y = int(box.X), y+1
		}
		if y >= box.Y+box.Height || n > int(box.Width) {
			return
		}
		if i == 0 && n+2 <= int(box.Width) {
			on := limoni.Style{Fg: ink, Bg: yellow.Fg}
			f.RenderWidget(&limoni.Paragraph{Text: strings.Repeat(" ", n+2), Style: on}, limoni.NewRect(uint16(x), y, uint16(n+2), 1))
			u.keyButton(f, x+1, y, b, func(st limoni.Style) limoni.Style { return limoni.Style{Fg: ink, Bg: yellow.Fg, Modifier: st.Modifier} })
			x += n + 4
			continue
		}
		u.keyButton(f, x, y, b, nil)
		x += n + 3
	}
}

// buttonRows is how many rows flowButtons needs in w columns.
func buttonRows(w int, bs []btn) int {
	x, rows := 0, 1
	for i, b := range bs {
		n := keyButtonWidth(b)
		if x+n+2 > w && x > 0 {
			x, rows = 0, rows+1
		}
		x += n + 3
		if i == 0 {
			x++
		}
	}
	return rows
}

// fitButtons drops buttons until the rest fit in w columns, the third first
// and the last two never: F4, the second, finds what has none.
func fitButtons(bs []btn, w int) []btn {
	for len(bs) > 2 {
		n := 0
		for _, b := range bs {
			n += keyButtonWidth(b) + 3
		}
		if n <= w {
			break
		}
		at := 2
		if len(bs) <= 4 {
			at = 0
		}
		bs = slices.Delete(bs, at, at+1)
	}
	return bs
}

// cutTo cuts text to w columns, with … for what is gone.
func cutTo(text string, w int) string {
	text = strings.ReplaceAll(text, "\n", " ")
	if cell.StringWidth(text) <= w {
		return text
	}
	text, _ = cell.Truncate(text, max(w-1, 0))
	return text + "…"
}

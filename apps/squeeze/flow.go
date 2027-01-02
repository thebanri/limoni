package main

import (
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/thebanri/limoni"
)

// link hands an agent's answers to another: each time from ends a turn, its
// last message is typed into to, with what to do with it. Two of them, one
// each way, are two agents talking to each other.
type link struct {
	from, to *racer
	say      string    // what to do with it; "" for handOver's own words
	trusted  bool      // it goes by itself to an agent that runs commands unasked
	files    bool      // from's work is merged into to's folder first
	passing  bool      // only answers whose work passes the check go
	kind     string    // "", or what it is between a lead and its agent (crew.go)
	n        int       // hand-overs so far
	at       time.Time // the last one, for its animation
}

// maxHops is how many hand-overs one message of the user's may set off. A
// pair linked both ways would otherwise talk until the accounts run dry.
const maxHops = 8

// maxAnswer is how much of an answer is handed over, in bytes.
const maxAnswer = 24 << 10

// message is a prompt on its way to an agent.
type message struct {
	text string
	said string // the answer in it, to show while it is held
	goal string // the job it belongs to
	hops int    // hand-overs since the user's own words
	via  *link  // nil for the user's
}

// canLink says why r cannot be linked, or "".
func canLink(r *racer) string {
	if !r.hooked.Load() && r.agent != "codex" && r.agent != "gemini" {
		return r.name + " does not say when it has finished, so it cannot be linked."
	}
	return ""
}

// addLink links a to b.
func (u *ui) addLink(a, b *racer) *link {
	if a == b {
		return nil
	}
	for _, r := range []*racer{a, b} {
		if why := canLink(r); why != "" {
			u.say(why)
			return nil
		}
	}
	if l := u.linkOf(a, b, ""); l != nil {
		return l
	}
	l := &link{from: a, to: b}
	u.links = append(u.links, l)
	u.say(a.name + "'s answers go to " + b.name + " from now on. s sends the last one now.")
	return l
}

// dropLink removes l, and what it still had to deliver.
func (u *ui) dropLink(l *link) {
	u.links = slices.DeleteFunc(u.links, func(o *link) bool { return o == l })
	via := func(m message) bool { return m.via == l }
	l.to.inbox = slices.DeleteFunc(l.to.inbox, via)
	if l.kind == reportLink { // it holds the answers of the others too
		if i := slices.IndexFunc(u.links, func(o *link) bool { return o.kind == reportLink && o.to == l.to }); i >= 0 {
			for j := range u.held {
				if u.held[j].via == l {
					u.held[j].via = u.links[i]
				}
			}
		}
	}
	u.held = slices.DeleteFunc(u.held, via)
	if u.boardL == l {
		u.boardL = nil
	}
	switch l.kind { // either of a lead's two takes the other with it
	case partLink:
		if back := u.linkOf(l.to, l.from, reportLink); back != nil {
			u.dropLink(back)
		}
		c := l.from.crew
		delete(c.out, l.to)
		c.plan = slices.DeleteFunc(c.plan, func(p part) bool { return p.to == l.to })
		u.gather(l.from)
	case reportLink:
		if out := u.linkOf(l.to, l.from, partLink); out != nil {
			u.dropLink(out)
		}
	}
}

// outOf is the links that start at r.
func (u *ui) outOf(r *racer) []*link {
	var out []*link
	for _, l := range u.links {
		if l.from == r {
			out = append(out, l)
		}
	}
	return out
}

// flow passes on the answers of agents that have just finished, and types
// what waits for an agent into it once it is ready for it.
func (u *ui) flow(now time.Time) {
	for _, r := range u.racers {
		turn, answer := r.lastTurn()
		if turn == r.passed || turn != r.stoppedAt || r.state(now) == working {
			continue
		}
		if u.check != "" && r.job >= 0 && !(r.crew != nil && strings.Contains(answer, "```squeeze")) { // a lead that gives parts out is not done
			st, _, _ := r.chk.result()
			if st == checking { // what it has done is not known yet
				continue
			}
			if st == failed && !u.paused && u.sendBack(r) {
				r.passed = turn
				continue
			}
			if st == passed {
				r.fixes = 0
			}
		}
		r.passed = turn
		if r.task == "" { // a new chat: its agent has given it a title by now
			if r.task = r.ownTitle(); r.task == "" {
				r.task = u.titleOf(r)
			}
		}
		if lead := u.leadOf(r); lead != nil {
			u.reported(lead, r, answer, now)
			continue
		}
		if u.paused {
			continue
		}
		if r.crew != nil && u.led(r, answer, now) {
			continue
		}
		if !slices.ContainsFunc(u.outOf(r), func(l *link) bool { return l.kind == "" }) {
			u.tellWaiting(r)
			continue
		}
		switch {
		case answer == "":
			u.say(r.name + " finished without an answer to hand over.")
		case saysDone(answer):
			u.say(r.name + " says there is nothing left to do.")
			u.notify("squeeze", r.name+" says the job is done")
		default:
			for _, l := range u.outOf(r) {
				if l.kind == "" {
					u.pass(l, answer, now, false)
				}
			}
		}
	}
	for _, r := range u.racers {
		if len(r.inbox) > 0 && r.ready(now) && !u.spent(r) {
			u.deliver(r, now)
		}
		if !r.sent.IsZero() {
			if r.took.Load() {
				r.sent = time.Time{}
			} else if now.Sub(r.sent) > 20*time.Second {
				r.sent = time.Time{}
				u.say(r.name + " did not take what was typed into it. Look at its screen.")
			}
		}
	}
}

// pass puts from's answer in to's inbox, or holds it: after maxHops, and
// unless the user asked for it, when to would do what it says unasked. An
// answer can carry what a hostile file or page told the one who wrote it.
func (u *ui) pass(l *link, answer string, now time.Time, asked bool) {
	if st, _, _ := l.from.chk.result(); l.passing && !asked && u.check != "" && l.from.job >= 0 && st != passed {
		u.say(l.from.name + " does not pass the check: its answer does not go to " + l.to.name + ".")
		u.notify("squeeze", l.from.name+" does not pass the check, so its answer stays")
		return
	}
	m := message{text: u.handOver(l, answer), said: answer, goal: l.from.aim(), hops: l.from.hops + 1, via: l}
	if m.hops > maxHops {
		u.held = append(u.held, m)
		u.say(fmt.Sprintf("Stopped after %d hand-overs. c on the board goes on.", maxHops))
		u.notify("squeeze", "The agents have handed the job over "+fmt.Sprint(maxHops)+" times. Look in, or let them go on.")
		return
	}
	if u.asks(l) && !asked {
		u.held = append(u.held, m)
		u.say(l.to.name + " runs commands without asking. On the board, c hands it what " + l.from.name + " wrote, t does so from now on.")
		u.notify("squeeze", l.from.name+"'s answer waits for your OK before it goes to "+l.to.name)
		return
	}
	u.send(m, now)
}

// asks reports whether the user is to see what goes along l first: its
// receiver would do what it says unasked.
func (u *ui) asks(l *link) bool {
	return l.to.free && !l.trusted && (l.kind == "" || u.proj().Plan != "never")
}

// send puts m in the inbox it is for, with the work if its link brings it.
func (u *ui) send(m message, now time.Time) {
	l := m.via
	if l.kind == reportLink { // all the crew's, and shown as they came
		m.via = nil
		l.to.inbox = append(l.to.inbox, m)
		return
	}
	if !l.files || l.from.job < 0 || l.to.job < 0 {
		l.to.inbox = append(l.to.inbox, m)
		u.moved(l, m, now)
		return
	}
	from, to, branch, me, other := l.from.dir, l.to.dir, l.from.branch, l.from.name, l.to.name
	go func() {
		err := commitAll(from, "squeeze: "+me)
		if err == nil {
			err = bring(to, branch, "squeeze: "+other)
		}
		u.later(func() {
			if !slices.Contains(u.links, l) {
				return
			}
			l.to.stale.Store(true)
			if err != nil {
				m.text += "\n\nIts work could not be merged into your folder: " + err.Error() + ". It is on the branch " + branch + "."
			} else {
				m.text += "\n\nIts work is merged into your folder."
			}
			l.to.inbox = append(l.to.inbox, m)
			u.moved(l, m, time.Now())
		})
	}()
}

// moved shows that something went along l.
func (u *ui) moved(l *link, m message, now time.Time) {
	l.n++
	l.at = now
	u.note(m, now)
	u.animate(handOverShown)
}

// trust lets l's answers go by themselves, or asks the user again.
func (u *ui) trust(l *link) {
	if l.trusted = !l.trusted; !l.trusted {
		u.say("You are asked before " + l.to.name + " gets what " + l.from.name + " wrote.")
		return
	}
	u.say(l.to.name + " gets what " + l.from.name + " writes, without your OK.")
	u.letGo(func(m message) bool { return m.via == l })
}

// goOn lets what was held go on, for another maxHops.
func (u *ui) goOn() { u.letGo(func(message) bool { return true }) }

func (u *ui) letGo(which func(message) bool) {
	var stay []message
	for _, m := range u.held {
		if !which(m) {
			stay = append(stay, m)
			continue
		}
		if m.hops > maxHops {
			m.hops = 1
		}
		u.send(m, time.Now())
	}
	u.held = stay
}

// sendLast hands over from's last answer now, as when the link is newer
// than the answer.
func (u *ui) sendLast(l *link) {
	_, answer := l.from.lastTurn()
	if answer == "" {
		u.say(l.from.name + " has not answered anything since it was opened.")
		return
	}
	l.from.hops = 0
	u.pass(l, answer, time.Now(), true)
	u.say(l.from.name + "'s last answer goes to " + l.to.name + ".")
}

// give gives r a job in the user's words, and says who it works with.
func (u *ui) give(r *racer, job string) {
	if why := canLink(r); why != "" {
		u.say(why + " Type into it instead.")
		return
	}
	text := job
	if next := u.next(r); next != "" {
		text += "\n\n(You work on this with " + next + ": when you stop, your answer is passed on to it.)"
	}
	r.inbox = append(r.inbox, message{text: text, goal: job})
}

// next names the agents r's answers go to.
func (u *ui) next(r *racer) string {
	var names []string
	for _, l := range u.outOf(r) {
		names = append(names, l.to.name)
	}
	return strings.Join(names, " and ")
}

// handOver is what l.to is told: who it is from, the job, its part in it,
// the answer, and where the changes are.
func (u *ui) handOver(l *link, answer string) string {
	if len(answer) > maxAnswer {
		answer = strings.ToValidUTF8(answer[:maxAnswer], "") + "\n[cut here: it was longer]"
	}
	say := l.say
	if say == "" {
		say = "Read it, check it, and do what is left."
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s, another agent, hands this over to you.\n\nThe job you share: %s\n\nYour part: %s\n\nWhat %s said:\n%s\n",
		l.from.name, l.from.aim(), say, l.from.name, answer)
	if l.from.dir != l.to.dir && !l.files {
		fmt.Fprintf(&b, "\nIt works in %s, which is not your folder.", l.from.dir)
		if l.from.job >= 0 {
			fmt.Fprintf(&b, " Its changes: git -C '%s' diff %s", strings.ReplaceAll(l.from.dir, "'", `'\''`), u.baseOf(l.from))
		}
		b.WriteString("\n")
	}
	if next := u.next(l.to); next != "" {
		fmt.Fprintf(&b, "\nWhen you stop, your answer is passed on to %s. If nothing is left to do, end it with a line that says only DONE.", next)
	}
	return b.String()
}

// saysDone reports whether an answer ends with the line that ends the job.
func saysDone(answer string) bool {
	lines := strings.Split(strings.TrimSpace(answer), "\n")
	return strings.EqualFold(strings.Trim(lines[len(lines)-1], " *_`.!"), "done")
}

// plainText drops control characters but newlines and tabs: text that one
// agent wrote must not end the paste it is typed in and press keys.
func plainText(s string) string {
	return strings.Map(func(r rune) rune {
		if r != '\n' && r != '\t' && unicode.IsControl(r) {
			return -1
		}
		return r
	}, strings.ReplaceAll(s, "\r\n", "\n"))
}

// deliver types everything waiting for r into it, as one prompt.
func (u *ui) deliver(r *racer, now time.Time) {
	var texts []string
	r.hops = 0
	for _, m := range r.inbox {
		texts = append(texts, m.text)
		r.goal, r.hops = m.goal, max(r.hops, m.hops)
	}
	r.inbox = nil
	r.submit(plainText(strings.Join(texts, "\n\n———\n\n")), now)
}

// submit pastes text into the agent and presses Enter. Both may block until
// the agent reads, so they run on their own.
func (r *racer) submit(text string, now time.Time) {
	r.finished.Store(false) // until it says so again
	r.asked.Store(false)
	r.lastOut.Store(now.UnixNano())
	r.took.Store(false)
	r.sent = now
	go func() {
		r.emu.Paste(text)
		time.Sleep(pasteSettles)
		r.emu.SendText("\r")
	}()
}

// pasteSettles is how long an agent gets to take a paste in before Enter: in
// the same read, some take it for a line break in the paste.
const pasteSettles = 400 * time.Millisecond

// ready reports whether r can be given a prompt: it has said that its turn
// ended (not that it asks for something, where Enter would be an answer), it
// takes pastes whole, and the user has not left a prompt half written in it.
func (r *racer) ready(now time.Time) bool {
	if r.agent == "gemini" && !r.onScreen("Type your message") { // its dialogs, as the one to trust a folder, keep the title of a prompt
		return false
	}
	return (r.finished.Load() || r.atPrompt()) && r.pastes.Load() && r.draft == 0 && r.state(now) == waiting
}

// atPrompt reports whether an agy just opened on a chat shows its empty
// prompt: no hook of its own says so before its first turn. Its prompt is a
// row with > between two rules, which none of its questions is.
func (r *racer) atPrompt() bool {
	turn, _ := r.lastTurn()
	if r.agent != "agy" || !r.reopened || turn > 0 || r.took.Load() {
		return false
	}
	first := func(y int) string {
		if c := r.emu.CellAt(0, y); c != nil {
			return c.Content
		}
		return ""
	}
	for y := 1; y < r.emu.Height()-1; y++ {
		if first(y) == ">" && first(y-1) == "─" && first(y+1) == "─" {
			return true
		}
	}
	return false
}

// onScreen reports whether text is on r's screen, on one row.
func (r *racer) onScreen(text string) bool {
	for y := range r.emu.Height() {
		var b strings.Builder
		for x := range r.emu.Width() {
			if c := r.emu.CellAt(x, y); c != nil {
				b.WriteString(c.Content)
			}
		}
		if strings.Contains(b.String(), text) {
			return true
		}
	}
	return false
}

// aim is the job r works on, as far as the others are concerned.
func (r *racer) aim() string {
	if r.goal != "" {
		return r.goal
	}
	return r.task
}

// typing follows what the user has written into r and not sent yet, from
// the keys: the agent's own screen cannot be asked.
func (r *racer) typing(k limoni.KeyEvent, newline bool) {
	switch {
	case newline || k.Type == limoni.KeySpace || (k.Type == limoni.KeyRune && !k.Ctrl && !k.Alt):
		r.draft++
	case k.Type == limoni.KeyEnter:
		r.draft, r.hops, r.fixes = 0, 0, 0 // the user's own words start the counts again
	case k.Type == limoni.KeyEsc || (k.Ctrl && strings.ContainsRune("cCuU", k.Ch)):
		r.draft = 0
	case k.Type == limoni.KeyBackspace:
		r.draft = max(r.draft-1, 0)
	}
}

// endTurn takes in the agent's word that its turn is over, with its answer.
func (r *racer) endTurn(answer string) {
	wants := commandsIn(answer)
	r.mu.Lock()
	r.turn++
	r.answer = strings.TrimSpace(answer)
	r.wants, r.copied = wants, 0
	r.mu.Unlock()
	r.finished.Store(true)
}

// lastTurn is how many turns have ended, and the last one's answer.
func (r *racer) lastTurn() (int, string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.turn, r.answer
}

// session is the id of the agent's conversation, once known.
func (r *racer) session() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.sess
}

// setTitle keeps the title an agent gave its own conversation; opencode's
// is this one until it has thought of another.
func (r *racer) setTitle(title string) {
	if strings.HasPrefix(title, "New session") {
		return
	}
	r.mu.Lock()
	r.title = title
	r.mu.Unlock()
}

func (r *racer) ownTitle() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.title
}

func (r *racer) setSession(id string) {
	if id == "" {
		return
	}
	r.mu.Lock()
	r.sess = id
	r.mu.Unlock()
}

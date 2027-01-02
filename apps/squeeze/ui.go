package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/thebanri/limoni"
	"github.com/thebanri/limoni/core/cell"
	"github.com/thebanri/limoni/core/driver"
	"github.com/thebanri/limoni/widgets"
)

type mode int

const (
	setupMode mode = iota
	raceMode
	compareMode
	chatsMode
	boardMode
	spacesMode
	inboxMode
	settingsMode
)

const (
	sidebar = 30 // the racers' cards
	cardH   = 4  // rows per card
)

var (
	yellow limoni.Style // the theme's accent
	dim    = limoni.Style{Modifier: limoni.ModifierDim}
	cyan   limoni.Style
	bold   = limoni.Style{Modifier: limoni.ModifierBold}
	green  limoni.Style
	red    limoni.Style
	picked limoni.Style // the row picked
)

// ui is the whole application: the task, the racers, and which screen is
// up. It is only touched by the draw loop; racers report through wake.
type ui struct {
	root, base, raceID string
	check              string      // -check: run in each worktree when its agent stops
	notes              atomic.Bool // -notes: racers on a job share notes (notes.go)
	cfg                *config     // what the user set (settings.go)
	cfgBroken          bool        // it could not be read: it is not written either
	wake               func()
	notify             func(title, body string)
	copy               func(text string) // to the user's clipboard (OSC 52)
	marked             selection         // text selected in an agent's screen

	mode   mode
	prompt string
	input  *widgets.TextAreaState
	agents []agentDef
	chosen []int // how many of each agent race

	racers   []*racer
	racersMu sync.Mutex   // racers grows in a race; watch reads it from its own goroutine
	others   []agentDef   // every agent squeeze knows, offered on the setup screen
	inst     installs     // those being installed from it
	pending  agentDef     // the one the install question is about
	jobs     []string     // the tasks under way; a racer works on one
	cardTop  int          // the first racer whose card is shown
	hits     []hit        // where the last frame drew cards and subagents, for clicks
	viewR    *racer       // whose subagent is shown instead of its screen
	viewI    int          // which of its subagents
	subOff   int          // lines scrolled up from the end of what it shows
	open     func(string) // opens a web address
	sel      int
	attached bool
	inCmd    int     // the command picked in the inbox
	find     *finder // the search box, while it is open
	typedIn  *racer  // who had the keys when another screen was opened over it
	paneW    int     // an agent's screen
	fullW    int     // the room for one, or for two side by side
	paneH    int

	// compare
	files   []fileChange
	fileSel int
	marks   map[*racer]map[string]bool // the files marked to be merged alone
	beside  *racer                     // whose diff is shown next to it
	other   *widgets.DiffViewState
	diffBox limoni.Rect // where the diff was drawn, for clicks
	noteAt  int         // the row clicked for a note, until its text is read; -1 for none
	merges  []merged    // those that can be taken back
	clash   []string    // the files of the conflict asked about
	diff    *widgets.DiffViewState
	diffFor string
	output  bool // the check's output is shown instead of the diff
	outOff  int  // lines scrolled up from its end
	listY   int  // where the drawn file list starts on screen, for clicks
	listTop int  // the index of its first row
	listN   int  // and how many rows it has

	confirm    string    // a question waiting for y or n, in the modal: "quit", "merge", "install"
	modalAt    time.Time // when the modal opened, for its animation
	stoppingAt time.Time // when quitting stopped the agents
	closingAt  time.Time // when the modal began to shut, once they had
	status     string
	statusAt   time.Time // status is shown for a while, then the help again
	buttons    []button  // where the last frame drew its buttons, for clicks
	quit       bool

	watching bool   // watch runs
	started  bool   // the race has begun: worktrees, hooks, the watch
	home     string // where the agents keep their chats
	dir      string // the workspace's folder: root, or any other outside a repository
	sp       *spaces

	// working together (flow.go, board.go)
	links    []*link
	paused   bool      // answers are not handed over
	held     []message // those that wait for the user's word (pass)
	entry    *entry    // a line being typed on the board
	boardL   *link     // the link picked there
	handed   []handed  // the last hand-overs
	linking  *racer    // where the link being drawn starts
	grab     grab      // what the mouse holds there
	boardOff point     // how far it is scrolled

	// memory (store.go)
	id      string // names its file there
	name    string // the one the user gave it, or ""
	kept    saved  // what was open the last time
	written []byte // what save wrote last
	emptied bool   // the user closed the last card: nothing open is what to remember
	savedAt time.Time
	gone    atomic.Bool // its tab was closed: watch ends

	dueMu sync.Mutex
	due   []func() // what goroutines have left for the draw loop (later)

	// starting a job
	teamAt int            // which of teams
	first  int            // which of the agents picked comes first
	crewUp *team          // the one to start with the first frame
	split  bool           // two agents side by side
	at     point          // the cell the mouse is on
	lit    int            // the row of the places it is on, or -1
	glow   [menuH]float64 // how far each of them is lit
	glowAt time.Time
	second *racer
	panes  [2]limoni.Rect // where they were drawn
	paneR  [2]*racer

	setTab, setSel int // the settings
	setBack        mode
	deep           deepFind // what is said in old chats (find.go)

	// every workspace (history.go)
	past      []saved // those remembered
	spaceSel  int
	spaceBack mode  // the screen the list was opened from
	about     saved // the one the question is about

	// old chats
	chats     []chat
	lateChats atomic.Pointer[[]chat] // opencode's, which come after the others
	projs     []project              // the folders they were held in
	chatSel   int
	chatFind  string // typed to filter them
	projSel   int    // the folder picked beside them; 0 is every folder
	inProj    bool   // the arrows move in the folders
	chatBack  mode   // the screen they were opened from
}

func newUI(root, base, prompt string, agents []agentDef) *ui {
	u := &ui{root: root, base: base, prompt: prompt, agents: agents, input: widgets.NewTextAreaState(),
		raceID: time.Now().Format("20060102-150405"), id: newID(), cfg: &config{}, noteAt: -1}
	u.chosen = make([]int, len(agents))
	for i := range u.chosen {
		u.chosen[i] = 1
	}
	if prompt == "" {
		u.mode = setupMode
	} else {
		u.mode = raceMode
		u.jobs = []string{prompt}
	}
	return u
}

// minWidth and minHeight are the smallest window squeeze draws in: the
// sidebar and a pane, the header, the frame and the footer.
const minWidth, minHeight = sidebar + 20, 10

// frame draws one frame for ev and reports whether to keep running.
func (u *ui) frame(f *limoni.Frame, ev *limoni.Event) bool {
	if ev != nil {
		switch ev.Type {
		case limoni.EventKey:
			u.key(ev.Key)
		case limoni.EventMouse:
			u.mouse(ev.Mouse)
		case driver.EventPaste:
			if u.find != nil {
				u.find.in.SetValue(u.find.in.Value() + oneLine(ev.Paste.Text))
			} else if u.entry != nil {
				u.entry.input.SetValue(u.entry.input.Value() + ev.Paste.Text)
			} else if u.attached {
				u.racers[u.sel].emu.Paste(ev.Paste.Text)
				u.racers[u.sel].draft += len(ev.Paste.Text)
				u.racers[u.sel].userInput(false)
				u.racers[u.sel].scroll = 0
			} else if u.mode == setupMode {
				u.input.SetValue(u.input.Value() + ev.Paste.Text)
			} else if u.mode == chatsMode {
				u.chatFind, u.chatSel = u.chatFind+strings.TrimSpace(ev.Paste.Text), 0
			}
		}
	}
	if u.quit {
		return false
	}
	u.doDue()
	u.buttons = u.buttons[:0]
	use(u.look())
	if a := f.Area(); a.Width < minWidth || a.Height < minHeight {
		// Smaller, and the agents' panes would have no room, or less than none.
		f.RenderWidget(&limoni.Paragraph{Text: fmt.Sprintf("squeeze needs %d×%d; make the window bigger", minWidth, minHeight),
			Style: yellow, Wrap: true}, a)
		return true
	}
	// The agents' screens are the pane's size whichever screen is up.
	u.fullW, u.paneH = int(f.Area().Width)-sidebar-2, int(f.Area().Height)-4
	u.paneW = u.fullW
	if u.splits() {
		u.paneW = (u.paneW+2)/2 - 2
	}
	for _, r := range u.racers {
		r.resize(u.paneW, u.paneH)
	}
	switch u.mode {
	case setupMode:
		u.drawSetup(f)
	case raceMode:
		u.drawRace(f)
	case compareMode:
		u.drawCompare(f)
	case chatsMode:
		u.drawChats(f)
	case boardMode:
		u.drawBoard(f)
	case spacesMode:
		u.drawSpaces(f)
	case inboxMode:
		u.drawInbox(f)
	case settingsMode:
		u.drawSettings(f)
	}
	if u.entry != nil && (u.mode == inboxMode || u.mode == compareMode) {
		a := f.Area()
		u.drawEntry(f, limoni.NewRect(a.X, a.Y+1, a.Width, a.Height-2))
		u.footer(f, "Enter takes it · Shift+Enter a new line · Esc cancels")
	}
	if u.find != nil {
		u.drawFind(f)
	}
	u.tick(time.Now())
	u.closing()
	if u.confirm != "" || !u.stoppingAt.IsZero() {
		u.drawModal(f)
	}
	f.RenderWidget(ground{groundBg}, f.Area())
	return true
}

func (u *ui) key(k limoni.KeyEvent) {
	plain := !k.Ctrl && !k.Alt && !k.Shift
	if !u.stoppingAt.IsZero() { // on the way out
		return
	}
	if u.find != nil {
		u.findKey(k, plain)
		return
	}
	if k.Type == limoni.KeyF4 && plain && u.confirm == "" && u.entry == nil && u.mode != setupMode {
		u.openFind()
		return
	}
	if u.entry != nil && u.confirm == "" {
		if k.Ctrl && (k.Ch == 'c' || k.Ch == 'C') {
			u.entry = nil
			return
		}
		u.entryKey(k, plain)
		return
	}
	if k.Type == limoni.KeyF10 && plain && u.confirm == "" && u.mode == raceMode && u.barFor() != nil {
		r := u.barFor()
		u.copyWant(r, r.nextWant(), false)
		return
	}
	if u.confirm == "" && len(u.racers) > 0 && (u.mode == raceMode || u.mode == compareMode || u.mode == inboxMode || u.mode == boardMode && u.entry == nil) {
		for _, b := range u.screenKeys() {
			if k.Type == b.fkey && plain {
				b.act()
				return
			}
		}
	}
	if u.attached {
		if isDetach(k) {
			u.attached = false
			return
		}
		r := u.racers[u.sel]
		k = asTerminal(k)
		seq := xtermKey(k)
		if seq != "" {
			r.emu.SendText(seq)
		} else if ev, ok := toEmulator(k); ok {
			r.emu.SendKey(ev)
		} else {
			return
		}
		r.typing(k, k.Type == limoni.KeyEnter && seq != "")
		r.userInput(k.Type == limoni.KeyEnter && seq == "") // a new line is not sending the prompt
		r.scroll = 0
		if k.Type == limoni.KeyEnter || k.Type == limoni.KeyEsc || (plain && k.Ch >= '1' && k.Ch <= '9') {
			r.answered()
		}
		return
	}
	if k.Ctrl && (k.Ch == 'c' || k.Ch == 'C') {
		u.askQuit()
		return
	}
	if u.confirm == "quit" && plain && k.Ch == 'b' && u.canKeep() {
		u.confirm = ""
		u.toBackground()
		return
	}
	if u.confirm != "" {
		u.answer(plain && (k.Ch == 'y' || k.Type == limoni.KeyEnter))
		return
	}
	if !k.Ctrl && !k.Alt && u.mode != setupMode && u.mode != chatsMode && u.mode != settingsMode {
		switch k.Ch {
		case '?':
			u.openKeys()
			return
		case ',':
			u.openSettings()
			return
		}
	}
	switch u.mode {
	case setupMode:
		u.setupKey(k, plain)
	case raceMode:
		u.raceKey(k, plain)
	case compareMode:
		u.compareKey(k, plain)
	case chatsMode:
		u.chatsKey(k, plain)
	case boardMode:
		u.boardKey(k, plain)
	case spacesMode:
		u.spacesKey(k, plain)
	case inboxMode:
		u.inboxKey(k, plain)
	case settingsMode:
		u.settingsKey(k, plain)
	}
}

// tick is what goes on whichever screen is up, and in the workspaces not
// shown: agents that stop, answers handed over, the workspace written down.
func (u *ui) tick(now time.Time) {
	u.doDue()
	u.stopped(now)
	if u.stoppingAt.IsZero() {
		u.flow(now)
	}
	if now.Sub(u.savedAt) >= 2*time.Second {
		u.savedAt = now
		u.save(now)
	}
}

// ── setup ─────────────────────────────────────────────────────────────

func (u *ui) setupKey(k limoni.KeyEvent, plain bool) {
	switch {
	case k.Type == limoni.KeyEsc && len(u.racers) > 0:
		u.toRace()
	case k.Ctrl && (k.Ch == 'o' || k.Ch == 'O'):
		u.openChats()
	case k.Ctrl && (k.Ch == 'r' || k.Ch == 'R') && u.resumable():
		u.resume()
	case k.Ctrl && (k.Ch == 'w' || k.Ch == 'W'):
		u.openSpaces()
	case k.Ctrl && (k.Ch == 's' || k.Ch == 'S'):
		u.openSettings()
	case k.Ctrl && (k.Ch == 'l' || k.Ch == 'L'):
		u.first++
	case k.Type == limoni.KeyTab && k.Shift:
		u.nextTeam(-1)
	case k.Type == limoni.KeyTab:
		u.nextTeam(1)
	case k.Type == limoni.KeyEsc:
		u.leave()
	case k.Type == limoni.KeyEnter && plain:
		u.begin()
	case k.Type >= limoni.KeyF1 && k.Type <= limoni.KeyF9:
		if i := int(k.Type - limoni.KeyF1); i < len(u.chosen) {
			u.pick(i)
		}
	default:
		editKey(u.input, k)
	}
}

// pick races one more of agent i.
// One not installed is offered to be installed instead.
func (u *ui) pick(i int) {
	if def := u.choices()[i]; !onPath(def.Bin) {
		u.askInstall(def)
		return
	}
	if u.teamAt >= 4 { // one the user kept has agents of its own
		u.teamAt = 0
	}
	u.chosen[i]++
}

// choices is the agents the setup screen offers: those found or named
// before the race, every one installed during it.
func (u *ui) choices() []agentDef {
	if len(u.others) > 0 {
		return u.others
	}
	return u.agents
}

// offer puts every agent squeeze knows on the setup screen, installed or
// not; before the race, those installed start picked.
func (u *ui) offer(defs []agentDef) {
	u.others = defs
	u.chosen = make([]int, len(defs))
	if !u.started {
		for i, d := range defs {
			if onPath(d.Bin) {
				u.chosen[i] = 1
			}
		}
	}
}

// begin starts what the setup screen says: the race, or during it a new
// job, or more agents on a job under way when its task is given again.
func (u *ui) begin() {
	task := strings.TrimSpace(u.input.Value())
	picked, t := u.pickedAgents(), u.team()
	switch {
	case task == "":
		u.say("Write the task first.")
		return
	case len(picked) == 0:
		u.say("Pick at least one agent (F1…F9 or a click).")
		return
	case len(picked) < 2 && len(t.Links) > 0:
		u.say(t.Name + " needs two agents or more: F1… adds them, one name twice too.")
		return
	}
	for _, d := range picked {
		if len(t.Links) > 0 && !onPath(d.Bin) {
			u.say(d.Name + " is not installed.")
			return
		}
	}
	u.mode = raceMode
	if !u.started { // the race starts with the first frame
		u.prompt, u.jobs, u.agents, u.crewUp = task, []string{task}, picked, &t
		return
	}
	job := slices.Index(u.jobs, task)
	if job < 0 {
		job = len(u.jobs)
		u.jobs = append(u.jobs, task)
	}
	if len(t.Links) > 0 {
		u.agents = append(u.agents, picked...)
		u.attached = false
		u.startTeam(t, picked, job)
		return
	}
	for _, def := range picked {
		u.add(def, job)
	}
}

// newJob opens the setup screen during the race, on the task of the racer
// shown: keep it to add agents to its job, or write another for a new one.
func (u *ui) newJob() {
	if u.root == "" {
		u.say("Run squeeze in a git repository to race agents on a task.")
		return
	}
	u.over(setupMode)
	if r := u.racers[u.sel]; r.job >= 0 {
		u.input.SetValue(r.task)
	}
	u.chosen, u.teamAt, u.first = make([]int, len(u.choices())), 0, 0
}

// startStyle is the button that starts what the setup screen says.
var startStyle limoni.Style

// drawSetup draws the task and the agents to race on it: the whole screen
// before the race, a panel beside the cards during it, for a new job.
func (u *ui) drawSetup(f *limoni.Frame) {
	a := f.Area()
	inRace := len(u.racers) > 0
	title, about := " New race ", "One task, several agents, each in its own worktree. Compare what they did; keep the best."
	cancel := btn{"Esc", "Quit", u.leave}
	if u.sp != nil && len(u.sp.list) > 1 {
		cancel.label = "Close"
	}
	u.brand(f)
	var box limoni.Rect
	if inRace {
		u.drawCards(f, time.Now())
		box = limoni.NewRect(a.X+sidebar, a.Y+1, min(a.Width-sidebar, 100), a.Height-2)
		cancel = btn{"Esc", "Cancel", u.toRace}
		if u.started {
			title = " New job "
			about = "A new task starts a new job; the task of a job under way adds agents to it."
		}
	} else {
		w := min(a.Width-2, 100)
		box = limoni.NewRect(a.X+(a.Width-w)/2, a.Y+1, w, a.Height-2)
	}
	// As tall as what it holds: the line about it, the task, the agents,
	// the jobs under way, the buttons; no taller than the window.
	need := 1 + 1 + 6 + 1 + 1 + u.agentCardsHeight(box.Width-4) + 3 + 1 + 1 + 2
	if u.started {
		need += 2 + len(u.jobs)
	}
	box.Height = min(box.Height, uint16(need))
	f.RenderWidget(&limoni.Block{Title: title, TitleStyle: startStyle, Borders: limoni.BorderAll,
		BorderSymbols: limoni.SymbolsRounded, BorderStyle: yellow}, box)
	x, w := box.X+2, box.Width-4
	y, bottom := box.Y+1, box.Y+box.Height-2 // the last row inside holds the buttons
	line := func(text string, st limoni.Style, ix, iw uint16) {
		if y < bottom {
			text, _ = cell.Truncate(text, int(iw))
			f.RenderWidget(&limoni.Paragraph{Text: text, Style: st}, limoni.NewRect(ix, y, iw, 1))
		}
	}
	if int(bottom)-int(y) >= 2+3+1+1+u.agentCardsHeight(w) { // in a short window the cards come first
		line(about, dim, x, w)
		y += 2
	}
	// The task box gives way to the agents' rows in a short window.
	taskH := uint16(max(min(int(bottom)-int(y)-2-u.agentCardsHeight(w), 6), 3))
	if y+taskH < bottom {
		f.RenderWidget(&limoni.Block{
			Title: " Task ", TitleStyle: bold, Borders: limoni.BorderAll, BorderSymbols: limoni.SymbolsRounded, BorderStyle: dim,
			Child: &widgets.TextArea{ID: "task", State: u.input, Focused: u.confirm == "",
				Placeholder: "What should they do? Shift+Enter for a new line"},
		}, limoni.NewRect(x, y, w, taskH))
	}
	y += taskH + 1

	line("Agents", bold, x, 7)
	line("a click on a card or F1… adds one; − takes one away", dim, x+8, w-8)
	y++
	if y+uint16(u.agentCardsHeight(w)) <= bottom {
		u.drawAgentCards(f, x, y, w)
	}
	y += uint16(u.agentCardsHeight(w))
	if y+3 < bottom {
		y++
	}
	if y < bottom { // how they work together, last of what has to be there
		u.drawTeams(f, x, y, w, y+1 < bottom)
		y += 2
	}
	if u.started && y+2 < bottom {
		y++
		line("Jobs under way", bold, x, 15)
		line("a click puts its task above", dim, x+16, w-16)
		y++
		for j, task := range u.jobs {
			if y >= bottom {
				break
			}
			line(fmt.Sprintf("#%d", j+1), yellow, x+1, 3)
			line(strings.ReplaceAll(task, "\n", " "), limoni.Style{}, x+5, w-5)
			u.buttons = append(u.buttons, button{x: int(x), y: int(y), w: int(w), act: func() { u.input.SetValue(task) }})
			y++
		}
	}
	// Start and the way out, at the panel's bottom right.
	start := " Start ▸ "
	sw := cell.StringWidth(start)
	bx := int(box.X+box.Width) - 2 - sw
	f.RenderWidget(&limoni.Paragraph{Text: start, Style: startStyle}, limoni.NewRect(uint16(bx), bottom, uint16(sw), 1))
	u.buttons = append(u.buttons, button{x: bx, y: int(bottom), w: sw, act: u.begin})
	bx -= keyButtonWidth(cancel) + 3
	u.keyButton(f, bx, bottom, cancel, nil)
	chats := btn{"^O", "Old chats", u.openChats}
	bx -= keyButtonWidth(chats) + 3
	u.keyButton(f, bx, bottom, chats, nil)
	room := int(box.X) + 2
	if u.resumable() {
		last := btn{"^R", "Last time: " + u.kept.describe(time.Now()), u.resume}
		if room+keyButtonWidth(last) < bx {
			u.keyButton(f, room, bottom, last, nil)
			room += keyButtonWidth(last) + 3
		}
	}
	if all := (btn{"^W", "Workspaces", u.openSpaces}); room+keyButtonWidth(all)+3 <= bx {
		bx -= keyButtonWidth(all) + 3
		u.keyButton(f, bx, bottom, all, nil)
	}
	if set := (btn{"^S", "Settings", u.openSettings}); room+keyButtonWidth(set)+3 <= bx {
		u.keyButton(f, bx-keyButtonWidth(set)-3, bottom, set, nil)
	}
	if inRace {
		u.footer(f, "Enter starts · F1… picks agents · Esc cancels")
	} else {
		u.footer(f, "Enter starts the race · F1… picks agents · Esc quits")
	}
}

// agentCardH is the height of an agent's card on the setup screen.
const agentCardH = 6

// agentCardCols is how many agent cards go in a row w columns wide: all of
// them when they fit at 15 columns or more each.
func agentCardCols(w uint16, n int) int { return max(1, min(n, (int(w)+1)/16)) }

// agentCardsHeight is the rows the agent cards take in a panel w wide.
func (u *ui) agentCardsHeight(w uint16) int {
	n := len(u.choices())
	if n == 0 {
		return 0
	}
	cols := agentCardCols(w, n)
	rows := (n + cols - 1) / cols
	return rows*agentCardH + rows - 1
}

// symbolsDashed is the border of an agent not installed yet.
var symbolsDashed = widgets.BorderSymbols{Horizontal: '╌', Vertical: '╎', TopLeft: '╭', TopRight: '╮', BottomLeft: '╰', BottomRight: '╯'}

// tint is c faded towards the background, for the inside of a picked card.
func tint(hex string) limoni.Color {
	bg := limoni.Hex("#1E1E1E")
	if light {
		bg = groundBg
	}
	return mix(bg, limoni.Hex(hex), 0.18)
}

// drawAgentCards draws a card per agent on the setup screen: its name and
// what it is, and at the bottom, centred, how many of it race, or a way to
// install it. A click on a card adds one; picked cards are drawn heavy, in
// the agent's colour, those not installed dashed.
func (u *ui) drawAgentCards(f *limoni.Frame, x, y, w uint16) {
	agents := u.choices()
	cols := agentCardCols(w, len(agents))
	cw := (int(w) - (cols - 1)) / cols
	for i, ag := range agents {
		cx := x + uint16(i%cols*(cw+1))
		cy := y + uint16(i/cols*(agentCardH+1))
		inner := uint16(cw - 2)
		c := tone(ag.Color)
		ready := onPath(ag.Bin)
		n := u.chosen[i]
		state := u.inst.get(ag.Name)

		syms, border, fill := limoni.SymbolsRounded, limoni.Style{Fg: c, Modifier: limoni.ModifierDim}, limoni.Style{}
		switch {
		case n > 0:
			syms, border, fill = limoni.SymbolsThick, limoni.Style{Fg: c}, limoni.Style{Bg: tint(ag.Color)}
			border.Bg = fill.Bg
		case !ready:
			syms, border = symbolsDashed, dim
		}
		on := func(st limoni.Style) limoni.Style { st.Bg = fill.Bg; return st }
		f.RenderWidget(&limoni.Block{Borders: limoni.BorderAll, BorderSymbols: syms, BorderStyle: border},
			limoni.NewRect(cx, cy, uint16(cw), agentCardH))
		if n > 0 { // after the block, which clears its inside
			for r := uint16(1); r < agentCardH-1; r++ {
				f.RenderWidget(&limoni.Paragraph{Text: " ", Style: fill}, limoni.NewRect(cx+1, cy+r, inner, 1))
			}
		}
		key := fmt.Sprintf(" F%d ", i+1)
		f.RenderWidget(&limoni.Paragraph{Text: key, Style: on(dim)}, limoni.NewRect(cx+uint16(cw)-1-uint16(len(key)), cy, uint16(len(key)), 1))

		name := limoni.Style{Fg: c, Modifier: limoni.ModifierBold}
		lines := [2]string{ag.Blurb[0], ag.Blurb[1]}
		lineStyle := [2]limoni.Style{dim, dim}
		if !ready {
			name = limoni.Style{Fg: c}
			lines = [2]string{"not installed", ag.Blurb[0]}
		}
		if strings.HasPrefix(state, "failed") {
			lines[1], lineStyle[1] = strings.TrimPrefix(state, "failed: "), red
		}
		f.RenderWidget(&limoni.Paragraph{Text: ag.Name, Style: on(name)}, limoni.NewRect(cx+2, cy+1, inner-1, 1))
		if n > 0 {
			count := fmt.Sprintf("×%d", n)
			f.RenderWidget(&limoni.Paragraph{Text: count, Style: on(bold)}, limoni.NewRect(cx+uint16(cw)-2-uint16(cell.StringWidth(count)), cy+1, uint16(cell.StringWidth(count)), 1))
		}
		for l, text := range lines {
			text, _ = cell.Truncate(text, int(inner)-1)
			f.RenderWidget(&limoni.Paragraph{Text: text, Style: on(lineStyle[l])}, limoni.NewRect(cx+2, cy+2+uint16(l), inner-1, 1))
		}

		// The control, centred on the card's last row inside.
		ctl := func(text string, st limoni.Style) uint16 {
			tw := uint16(cell.StringWidth(text))
			at := cx + 1 + (inner-tw)/2
			f.RenderWidget(&limoni.Paragraph{Text: text, Style: on(st)}, limoni.NewRect(at, cy+4, tw, 1))
			return at
		}
		switch {
		case ready && n > 0:
			text := "−   " + fmt.Sprint(n) + "   +"
			at := ctl(text, bold)
			plus := at + uint16(cell.StringWidth(text)) - 1
			f.RenderWidget(&limoni.Paragraph{Text: "−", Style: on(yellow.Merge(bold))}, limoni.NewRect(at, cy+4, 1, 1))
			f.RenderWidget(&limoni.Paragraph{Text: "+", Style: on(yellow.Merge(bold))}, limoni.NewRect(plus, cy+4, 1, 1))
			u.buttons = append(u.buttons,
				button{x: int(at) - 1, y: int(cy) + 4, w: 3, act: func() { u.chosen[i] = max(u.chosen[i]-1, 0) }},
				button{x: int(plus) - 1, y: int(cy) + 4, w: 3, act: func() { u.chosen[i]++ }})
		case ready:
			at := ctl("+ add", dim)
			u.buttons = append(u.buttons, button{x: int(at), y: int(cy) + 4, w: 5, act: func() { u.pick(i) }})
		case state == "installing":
			ctl("installing…", yellow)
		case strings.HasPrefix(state, "failed"):
			at := ctl("✗ retry", red.Merge(limoni.Style{Modifier: limoni.ModifierUnderline}))
			u.buttons = append(u.buttons, button{x: int(at), y: int(cy) + 4, w: 7, act: func() { u.askInstall(ag) }})
		case ag.Install != "":
			at := ctl("↓ install", yellow.Merge(limoni.Style{Modifier: limoni.ModifierUnderline}))
			u.buttons = append(u.buttons, button{x: int(at), y: int(cy) + 4, w: 9, act: func() { u.askInstall(ag) }})
		default:
			ctl("see its site", dim)
		}
		// The rest of the card adds one, or offers the install.
		u.buttons = append(u.buttons, button{x: int(cx), y: int(cy), w: cw, h: agentCardH, act: func() { u.pick(i) }})
	}
}

// ── race ──────────────────────────────────────────────────────────────

// start opens a worktree for each agent and starts it, on a terminal the
// size of the pane.
func (u *ui) start() {
	u.prepare()
	t := team{}
	if u.crewUp != nil {
		t = *u.crewUp
	}
	u.startTeam(t, u.agents, 0)
	u.watchOnce()
}

// watchOnce starts watch, which then runs as long as squeeze does.
func (u *ui) watchOnce() {
	if !u.watching {
		u.watching = true
		go u.watch()
	}
}

// prepare readies the repository for agents: what git must not see, and
// the hooks of those that read them from a file.
func (u *ui) prepare() {
	if err := excludeSqueeze(u.root); err != nil {
		u.say(err.Error())
	}
	if err := writeAgyHooks(filepath.Dir(worktreesDir(u.root))); err != nil {
		u.say("agy's hooks: " + err.Error())
	}
	if err := writeOpencodePlugin(filepath.Dir(worktreesDir(u.root))); err != nil {
		u.say("opencode's plugin: " + err.Error())
	}
}

// launch starts def on job as the racer called name, in a worktree of its
// own, after the job's other racers. It is told task, or with "" waits for
// what it is handed. It returns the racer's index, or -1.
func (u *ui) launch(def agentDef, name string, job int, task string) int {
	dir := filepath.Join(worktreesDir(u.root), name) // the same path every race: agents remember trust per path
	branch := "squeeze/" + u.raceID + "/" + name
	for n := 2; ; n++ { // one closed before had the same name
		if _, err := git(u.root, "rev-parse", "--verify", "--quiet", "refs/heads/"+branch); err != nil {
			break
		}
		branch = fmt.Sprintf("squeeze/%s/%s-%d", u.raceID, name, n)
	}
	if err := reuseWorktree(u.root, dir, branch, u.base); err != nil {
		u.say(err.Error())
		return -1
	}
	p := u.proj()
	if p.Setup != "" {
		unlinkIgnored(dir) // npm ci would empty the main tree's node_modules through the link
	} else if err := linkIgnored(u.root, dir); err != nil {
		u.say(name + ": " + err.Error())
	}
	if err := copyIgnored(u.root, dir, p.copies()); err != nil {
		u.say(name + ": " + err.Error())
	}
	if task == "" {
		if d, ok := chatDef(chat{agent: def.Name, dir: dir}, filepath.Dir(worktreesDir(u.root)), true); ok {
			def = d
		}
	}
	if u.notes.Load() && task != "" {
		if err := os.MkdirAll(filepath.Join(dir, notesDir), 0o755); err != nil {
			u.say(name + ": " + err.Error())
		}
		task += notesPrompt(name)
	}
	// Its hooks' input goes beside the worktrees, out of its diff.
	subs := filepath.Join(filepath.Dir(worktreesDir(u.root)), "subs", name)
	port := u.freePort()
	r, err := startRacer(afterSetup(withPort(def, port), p.Setup), name, task, dir, branch, subs, u.paneW, u.paneH, u.wake)
	if err != nil {
		u.say(name + ": " + err.Error())
		return -1
	}
	r.task, r.job, r.base, r.port = u.jobs[job], job, u.base, port
	if task == "" {
		r.asked.Store(true) // it waits from the start
	}
	at := len(u.racers)
	for i, o := range u.racers {
		if o.job <= job {
			at = i + 1
		}
	}
	u.racersMu.Lock()
	u.racers = slices.Insert(u.racers, at, r)
	u.racersMu.Unlock()
	if at <= u.sel && len(u.racers) > 1 {
		u.sel++ // the racer shown stays shown
	}
	return at
}

// add joins def to job, during the race, and shows it.
func (u *ui) add(def agentDef, job int) {
	u.agents = append(u.agents, def)
	if i := u.launch(def, u.freeName(def.Name, u.worktreesInUse()...), job, u.jobs[job]); i >= 0 {
		u.sel, u.attached, u.viewR = i, false, nil
	}
}

// freeName is name, numbered if a card has it, or it is among taken: claude,
// claude-2. Two racers of one name would share a worktree.
func (u *ui) freeName(name string, taken ...string) string {
	for n, try := 2, name; ; n++ {
		if !slices.Contains(taken, try) && !slices.ContainsFunc(u.racers, func(r *racer) bool { return r.name == try }) {
			return try
		}
		try = fmt.Sprintf("%s-%d", name, n)
	}
}

// baseOf is the commit r's changes are counted from: an agent opened again
// keeps the one it started from.
func (u *ui) baseOf(r *racer) string {
	if r.base != "" {
		return r.base
	}
	return u.base
}

// closeRacer stops r and takes its card and links away. Its worktree, its
// branch and its conversation stay.
func (u *ui) closeRacer(r *racer) {
	r.stop()
	for _, l := range slices.Clone(u.links) {
		if l.from == r || l.to == r {
			u.dropLink(l)
		}
	}
	u.racersMu.Lock()
	u.racers = slices.DeleteFunc(u.racers, func(o *racer) bool { return o == r })
	u.racersMu.Unlock()
	u.sel = max(min(u.sel, len(u.racers)-1), 0)
	u.boardL, u.linking, u.grab, u.viewR, u.emptied = nil, nil, grab{}, nil, len(u.racers) == 0
	if u.emptied { // nothing left to show
		u.started, u.jobs, u.agents = false, nil, nil
		u.chosen = make([]int, len(u.choices()))
		u.mode = setupMode
		if u.root == "" {
			u.openChats()
		}
	}
}

// watch keeps each racer's list of changes current.
func (u *ui) watch() {
	for !u.gone.Load() {
		u.racersMu.Lock()
		racers := slices.Clone(u.racers)
		u.racersMu.Unlock()
		if u.notes.Load() {
			shareNotes(racers)
		}
		for _, r := range racers {
			r.count()
			// One that has printed nothing has changed nothing: git is not
			// asked again but now and then, for changes made by others.
			if out := r.lastOut.Load(); r.job >= 0 && (r.stale.Swap(false) || out != r.seenOut || time.Since(r.seenAt) > 30*time.Second) {
				r.seenOut, r.seenAt = out, time.Now()
				r.refresh(u.baseOf(r))
			}
		}
		u.wake()
		every := 2 * time.Second
		if u.sp != nil && u.sp.away.Load() { // nobody looks
			every = 20 * time.Second
		}
		time.Sleep(every)
	}
}

func (u *ui) raceKey(k limoni.KeyEvent, plain bool) {
	switch {
	case plain && (k.Ch == 'a' || k.Ch == 'n') && len(u.racers) > 0:
		u.newJob()
	case k.Type == limoni.KeyEsc && u.viewing():
		u.viewR = nil
	case k.Type == limoni.KeyPageUp && u.viewing():
		u.subOff += 10
	case k.Type == limoni.KeyPageDown && u.viewing():
		u.subOff = max(u.subOff-10, 0)
	case k.Type == limoni.KeyUp || (plain && k.Ch == 'k'):
		u.sel, u.viewR = max(u.sel-1, 0), nil
	case k.Type == limoni.KeyDown || (plain && k.Ch == 'j'):
		u.sel, u.viewR = min(u.sel+1, max(len(u.racers)-1, 0)), nil // no racers yet: stay at 0, never -1
	case k.Type == limoni.KeyEnter && len(u.racers) > 0:
		u.attached, u.viewR = true, nil
	case plain && k.Ch == 'c' && len(u.racers) > 0:
		u.compare()
	case plain && k.Ch == 'o':
		u.openChats()
	case plain && k.Ch == 'w':
		u.openSpaces()
	case plain && k.Ch == 'i':
		u.openInbox()
	case plain && k.Ch == '/':
		u.openFind()
	case plain && k.Ch == 'b' && len(u.racers) > 0:
		u.openBoard()
	case plain && k.Ch == 'x' && len(u.racers) > 0:
		u.ask("close")
	case k.Type == limoni.KeyTab && u.sp != nil:
		u.sp.step(k.Shift)
	case plain && k.Ch == 't' && len(u.racers) > 0 && u.check != "":
		u.runCheck(u.racers[u.sel], true)
	case plain && k.Ch == 's' && len(u.racers) > 1:
		u.toggleSplit()
	case plain && k.Ch == 'm' && len(u.racers) > 0 && u.racers[u.sel].job >= 0:
		u.compare()
		u.askMerge()
	case plain && k.Ch == 'l' && len(u.racers) > 1:
		u.linkFrom()
	case plain && k.Ch >= '1' && k.Ch <= '5' && len(u.racers) > 0:
		u.pickTab(int(k.Ch - '0'))
	case plain && k.Ch == 'q':
		u.askQuit()
	}
}

func (u *ui) drawRace(f *limoni.Frame) {
	if !u.started && len(u.jobs) > 0 {
		u.started = true
		u.start()
	}
	now := time.Now()
	u.stopped(now)
	u.header(f)
	u.drawCards(f, now)
	if u.viewing() {
		u.drawSubagent(f)
	} else if len(u.racers) > 0 {
		r := u.racers[u.sel]
		note := ""
		if u.attached {
			note = " typing · F12 leaves "
		}
		if !u.attached {
			note = " " + r.usage().String() + " "
		}
		a := f.Area()
		box := limoni.NewRect(a.X+sidebar, a.Y+1, a.Width-sidebar, a.Height-2)
		u.paneR = [2]*racer{r, nil}
		if u.splits() {
			half := limoni.NewRect(box.X+box.Width-box.Width/2, box.Y, box.Width/2, box.Height)
			o := u.beside2()
			in := u.frameIn(f, half, o, "", " a click types into it ", false)
			f.RenderWidget(pane{r: o, sel: &u.marked}, in)
			u.panes[1], u.paneR[1] = half, o
			box.Width -= half.Width
		}
		u.panes[0] = box
		var inner limoni.Rect
		if u.splits() { // each needs its name
			inner = u.frameIn(f, box, r, "", note, u.attached)
		} else {
			inner = u.frameFor(f, r, "", note, u.attached)
		}
		f.RenderWidget(pane{r: r, cursor: u.attached, sel: &u.marked}, inner)
		if !r.shown.Load() && r.ended.Load() == 0 && now.Sub(r.started) > time.Second {
			text := r.name + " is starting…"
			if r.agent == "opencode" { // measured: 6 s on a fast line, and a second one waits for the first
				text += " Its first start ever installs a part of its own, one agent at a time."
			}
			f.RenderWidget(&limoni.Paragraph{Text: text, Style: dim}, inner)
		}
	}
	switch {
	case u.viewing():
		u.footer(f, "A subagent of "+u.viewR.name+" · the wheel or PgUp/PgDn scrolls · Esc goes back")
	case len(u.racers) > 0 && u.racers[u.sel].scroll > 0:
		u.footer(f, fmt.Sprintf("%d lines up · the wheel scrolls back down, a key goes back to the bottom", u.racers[u.sel].scroll))
	case len(u.racers) > 0:
		how, bs := u.nextSteps(u.racers[u.sel], now)
		u.drawStrip(f, how, bs)
	default:
		u.footer(f, "n new job · o old chats · q quit"+u.spaceHelp())
	}
	if !u.viewing() {
		u.drawBar(f)
	}
}

// hit is a card or a subagent's row in the sidebar, for clicks: racer i's,
// and its subagent sub, or -1 for the card.
type hit struct{ y0, y1, i, sub int }

// subRows is how many of its subagents a card lists at most.
const subRows = 3

// shownSubs is which of a racer's subagents its card lists: those at work,
// then those done, the latest first; and how many more there are.
func shownSubs(subs []subagent) (idx []int, more int) {
	for _, running := range []bool{true, false} {
		for i := len(subs) - 1; i >= 0; i-- {
			if subs[i].running() == running {
				idx = append(idx, i)
			}
		}
	}
	if len(idx) > subRows {
		return idx[:subRows], len(idx) - subRows
	}
	return idx, 0
}

// drawCards draws a card per racer down the left side, each with the
// subagents its agent started under it.
func (u *ui) drawCards(f *limoni.Frame, now time.Time) {
	a := f.Area()
	bottom, end := int(a.Y+a.Height-1), a.Height-2
	if u.menued(f) {
		bottom, end = int(a.Y+a.Height-menuH), a.Height-1
		u.drawMenu(f)
	}
	subs := make([][]subagent, len(u.racers))
	heights := make([]int, len(u.racers))
	for i, r := range u.racers {
		subs[i] = r.subagents()
		idx, more := shownSubs(subs[i])
		heights[i] = r.cardRows(u) + len(idx) + min(more, 1) + 1
	}
	// From cardTop, which follows the selection.
	u.cardTop = min(u.cardTop, u.sel)
	for u.cardTop < u.sel {
		used := 0
		for _, h := range heights[u.cardTop : u.sel+1] {
			used += h
		}
		if int(a.Y)+1+used <= bottom {
			break
		}
		u.cardTop++
	}
	u.hits = u.hits[:0]
	y, shown := int(a.Y)+1, 0
	for i := u.cardTop; i < len(u.racers) && y+cardH <= bottom; i++ {
		r := u.racers[i]
		u.drawRacer(f, r, i, a.X, uint16(y), now)
		u.hits = append(u.hits, hit{y, y + r.cardRows(u), i, -1})
		y += r.cardRows(u)
		idx, more := shownSubs(subs[i])
		for _, j := range idx {
			if y >= bottom {
				break
			}
			u.drawSubRow(f, &subs[i][j], u.viewR == r && u.viewI == j, a.X, uint16(y), now)
			u.hits = append(u.hits, hit{y, y + 1, i, j})
			y++
		}
		if more > 0 && y < bottom {
			f.RenderWidget(&limoni.Paragraph{Text: fmt.Sprintf("    %d more", more), Style: dim}, limoni.NewRect(a.X, uint16(y), sidebar-1, 1))
			y++
		}
		y++ // the gap to the next
		shown++
	}
	if u.cardTop > 0 || u.cardTop+shown < len(u.racers) {
		more := fmt.Sprintf(" %d–%d of %d ", u.cardTop+1, u.cardTop+shown, len(u.racers))
		w := uint16(cell.StringWidth(more))
		f.RenderWidget(&limoni.Paragraph{Text: more, Style: dim}, limoni.NewRect(a.X+sidebar-1-w, uint16(bottom-1), w, 1))
	}
	if u.mode == raceMode && y+2 <= bottom { // to add one
		label, act := "+  New job", u.newJob
		if u.root == "" { // outside a repository there is no race to add to
			label, act = "+  Old chat", u.openChats
		}
		f.RenderWidget(&limoni.Paragraph{Text: label, Style: yellow}, limoni.NewRect(a.X+2, uint16(y), uint16(len(label)), 1))
		u.buttons = append(u.buttons, button{x: int(a.X), y: y, w: sidebar, h: 2, act: act})
		y += 2
	}
	if u.mode == raceMode && !u.menued(f) && y < bottom && u.cardTop == 0 && shown == len(u.racers) {
		drawSpans(f, a.X+2, uint16(bottom-1), sidebar-3, limoni.Style{}, []span{{"F1", yellow.Merge(bold)}, {" Settings", limoni.Style{}}, {"  ? Keys", soft}})
		u.buttons = append(u.buttons, button{x: int(a.X) + 12, y: bottom - 1, w: sidebar - 12, act: u.openKeys},
			button{x: int(a.X), y: bottom - 1, w: 12, act: u.openSettings})
	}
	f.RenderWidget(ground{logBg}, limoni.NewRect(a.X, a.Y+1, sidebar, end))
}

// drawSubRow draws a subagent's row under its racer's card: what it is,
// what it is for, and how long it has run.
func (u *ui) drawSubRow(f *limoni.Frame, s *subagent, on bool, x, y uint16, now time.Time) {
	mark, ms, end := "●", green, now
	if !s.running() {
		mark, ms, end = "✓", dim, s.end
	}
	text := s.desc
	if text == "" {
		text = s.kind
	}
	t := clock(end.Sub(s.start).Round(time.Second))
	style := limoni.Style{}
	if on {
		style = picked
	}
	f.RenderWidget(&limoni.Paragraph{Text: strings.Repeat(" ", sidebar), Style: style}, limoni.NewRect(x, y, sidebar, 1))
	f.RenderWidget(&limoni.Paragraph{Text: "  └", Style: dim.Merge(style)}, limoni.NewRect(x, y, 3, 1))
	f.RenderWidget(&limoni.Paragraph{Text: mark, Style: ms.Merge(style)}, limoni.NewRect(x+4, y, 1, 1))
	tw := uint16(len(t))
	label := cutTo(text, int(sidebar-9-tw))
	f.RenderWidget(&limoni.Paragraph{Text: label, Style: style}, limoni.NewRect(x+6, y, sidebar-9-tw, 1))
	f.RenderWidget(&limoni.Paragraph{Text: t, Style: dim.Merge(style)}, limoni.NewRect(x+sidebar-2-tw, y, tw, 1))
}

// viewing reports whether a subagent is shown in place of the selected
// racer's screen.
func (u *ui) viewing() bool {
	return u.viewR != nil && len(u.racers) > 0 && u.racers[u.sel] == u.viewR
}

// drawSubagent shows a subagent: what it was asked, what it is doing, from
// its transcript, and what it answered; following the end while it runs.
func (u *ui) drawSubagent(f *limoni.Frame) {
	subs := u.viewR.subagents()
	if u.viewI >= len(subs) {
		u.viewR = nil
		return
	}
	s := subs[u.viewI]
	kind := s.kind
	if kind == "" {
		kind = "subagent"
	}
	note := " ● at work for " + clock(time.Since(s.start).Round(time.Second)) + " "
	if !s.running() {
		note = " ✓ finished in " + clock(s.end.Sub(s.start).Round(time.Second)) + " "
	}
	inner := u.frameFor(f, u.viewR, strings.TrimSuffix(kind+": "+s.desc, ": "), note, false)
	w := int(inner.Width)
	var rows []row
	add := func(text string, st limoni.Style) {
		for _, line := range wrap(text, w) {
			rows = append(rows, row{line, st})
		}
	}
	if s.desc != "" {
		add(s.desc, bold)
	}
	if s.prompt != "" {
		add("", limoni.Style{})
		add("Asked", yellow)
		add(s.prompt, limoni.Style{})
	}
	act, answer := activity(s.transcript)
	if answer != "" {
		s.result = answer
	}
	if len(act) > 0 {
		add("", limoni.Style{})
		add("What it does", yellow)
		for _, r := range act {
			add(r.text, r.style)
		}
	}
	if s.result != "" {
		add("", limoni.Style{})
		add("Answer", yellow)
		add(s.result, limoni.Style{})
	}
	drawRows(f, rows, inner, &u.subOff)
}

// drawRows draws the rows that fit in area, the last of them unless off
// lines are scrolled up from the end.
func drawRows(f *limoni.Frame, rows []row, area limoni.Rect, off *int) {
	n := int(area.Height)
	*off = min(*off, max(len(rows)-n, 0))
	end := len(rows) - *off
	for i, r := range rows[max(end-n, 0):end] {
		f.RenderWidget(&limoni.Paragraph{Text: r.text, Style: r.style}, limoni.NewRect(area.X, area.Y+uint16(i), area.Width, 1))
	}
}

// drawRacer draws a racer's card: its name in its agent's colour and its
// clock, what it is doing or wants, what it has changed, and the check.
// cardRows is the rows of r's card: a fourth names its job, if there are
// several.
func (r *racer) cardRows(u *ui) int {
	if len(u.jobs) > 1 && r.job >= 0 {
		return cardH
	}
	return cardH - 1
}

func (u *ui) drawRacer(f *limoni.Frame, r *racer, i int, x, y uint16, now time.Time) {
	st, mark := limoni.Style{}, " "
	if i == u.sel {
		st, mark = picked, "▌"
	}
	job := ""
	if len(u.jobs) > 1 && r.job >= 0 {
		job = fmt.Sprintf("#%d %s", r.job+1, r.task)
	}
	c := limoni.Style{Fg: tone(r.color)}
	t := clock(r.elapsed(now).Round(time.Second))
	tw := uint16(len(t))
	for row := range uint16(r.cardRows(u)) {
		f.RenderWidget(&limoni.Paragraph{Text: strings.Repeat(" ", sidebar), Style: st}, limoni.NewRect(x, y+row, sidebar, 1))
		drawSpans(f, x, y+row, 1, st, []span{{mark, c}})
	}
	drawSpans(f, x+2, y, sidebar-5-tw, st, []span{{cutTo(r.name, sidebar-5-int(tw)), c.Merge(bold)}})
	drawSpans(f, x+sidebar-2-tw, y, tw, st, []span{{t, soft}})
	line := func(row uint16, w int, text string, ls limoni.Style) {
		drawSpans(f, x+2, y+row, uint16(w), st, []span{{cutTo(text, w), ls}})
	}

	state, ss := "● working", green
	at, ws := r.nextWant(), r.wanted()
	switch {
	case r.state(now) == done:
		state, ss = "■ exited", soft
	case r.crew != nil && len(r.crew.plan) > 0:
		state, ss = "✋ its plan waits for your OK", yellow
	case at >= 0 && at < len(ws):
		state, ss = "$ "+ws[at].cmd, yellow
	case r.crew != nil && len(r.crew.out) > 0 && r.state(now) == waiting:
		state, ss = fmt.Sprintf("◌ waits for %d agents", len(r.crew.out)), soft
	case r.setup.Load():
		state = "● getting its folder ready"
	case u.benched(r, now):
		state, ss = "◌ waits for its part", soft
	case u.bin(r, now) == 1 && r.turned():
		state, ss = "✓ finished", green
	case r.state(now) == waiting:
		state, ss = "◐ waiting for you", yellow
	}
	line(1, sidebar-4, state, ss)
	line(3, sidebar-4, job, soft)
	if r.job < 0 {
		line(2, sidebar-4, tilde(r.dir, u.home), soft)
		return
	}
	files, added, removed := r.changes()
	drawSpans(f, x+2, y+2, sidebar-6, st, []span{{fmt.Sprintf("+%d ", added), green}, {fmt.Sprintf("−%d", removed), red}, {fmt.Sprintf(" · %d file%s", len(files), map[bool]string{false: "s"}[len(files) == 1]), soft}})
	if mark, ms := checkMark(&r.chk); mark != "" {
		drawSpans(f, x+sidebar-3, y+2, 1, st, []span{{mark, ms}})
	}
}

// ink is the text colour on a coloured title (theme.go).
var ink limoni.Color

// frameFor draws what goes round the right-hand side: a row with r's tabs,
// what is shown, and note at its right; while the user types into the
// agent, a line in its colour down the side. It returns the area inside.
func (u *ui) frameFor(f *limoni.Frame, r *racer, what, note string, typing bool) limoni.Rect {
	a := f.Area()
	box := limoni.NewRect(a.X+sidebar, a.Y+1, a.Width-sidebar, a.Height-2)
	if what == "" {
		what = r.label()
	}
	u.drawTabs(f, r, box.X, box.Y, box.Width, what, note, typing)
	return u.inFrame(f, box, r, typing)
}

func (u *ui) frameIn(f *limoni.Frame, box limoni.Rect, r *racer, what, note string, typing bool) limoni.Rect {
	c := tone(r.color)
	nw := uint16(cell.StringWidth(note))
	spans := []span{{r.name, limoni.Style{Fg: c, Modifier: limoni.ModifierBold}}}
	if what != "" {
		spans = append(spans, span{what, bold})
	} else {
		spans = append(spans, span{"  " + cutTo(r.label(), max(int(box.Width)-cell.StringWidth(r.name+note)-8, 0)), soft})
	}
	if room := box.Width - 3; nw < room {
		drawSpans(f, box.X+1, box.Y, room-nw, limoni.Style{}, spans)
		st := limoni.Style{Fg: c}
		if typing {
			st = limoni.Style{Fg: ink, Bg: c, Modifier: limoni.ModifierBold}
		}
		f.RenderWidget(&limoni.Paragraph{Text: note, Style: st}, limoni.NewRect(box.X+box.Width-1-nw, box.Y, nw, 1))
	}
	return u.inFrame(f, box, r, typing)
}

// inFrame is the room in box under its title, with a line down the side while
// the user types.
func (u *ui) inFrame(f *limoni.Frame, box limoni.Rect, r *racer, typing bool) limoni.Rect {
	c := tone(r.color)
	if typing {
		for y := uint16(1); y < box.Height; y++ {
			f.RenderWidget(&limoni.Paragraph{Text: "▎", Style: limoni.Style{Fg: c}}, limoni.NewRect(box.X, box.Y+y, 1, 1))
		}
	}
	return limoni.NewRect(box.X+1, box.Y+1, box.Width-2, box.Height-2)
}

// checkMark is the sidebar's sign for a racer's check.
func checkMark(c *check) (string, limoni.Style) {
	st, _, _ := c.result()
	switch st {
	case checking:
		return "…", yellow
	case passed:
		return "✓", green
	case failed:
		return "✗", red
	}
	return "", limoni.Style{}
}

// turned reports whether r has answered anything since it was opened.
func (r *racer) turned() bool {
	n, _ := r.lastTurn()
	return n > 0
}

// stopped acts when an agent stops working: it tells the user, once, if
// they are not looking at it, and runs the check on what it has done.
func (u *ui) stopped(now time.Time) {
	if !u.stoppingAt.IsZero() { // quitting stops them; that is no news
		return
	}
	for _, r := range u.racers {
		idle := r.state(now) != working
		turn, _ := r.lastTurn()
		if !idle && r.idle {
			r.resume(now)
		}
		if idle && (!r.idle || turn != r.stoppedAt) { // a short turn can begin and end between two frames
			if !r.idle {
				r.pause()
			}
			more := turn != r.stoppedAt && u.goesOn(r)
			r.stoppedAt = turn
			if turn > 0 || !r.hooked.Load() { // else it has done nothing yet: it starts, or waits for its part
				u.runCheck(r, false)
			}
			if !more { // else flow says so, if nothing comes of it
				u.tellWaiting(r)
			}
		}
		r.idle = idle
	}
}

// goesOn reports whether flow may have something to do with what r answered,
// so that it is not waiting for the user yet.
func (u *ui) goesOn(r *racer) bool {
	return u.check != "" && r.job >= 0 || r.crew != nil || u.leadOf(r) != nil || !u.paused && len(u.outOf(r)) > 0
}

// tellWaiting tells the user that r waits, unless they are typing into it.
func (u *ui) tellWaiting(r *racer) {
	if u.attached && u.racers[u.sel] == r {
		return
	}
	msg := r.name + " is waiting for you"
	if a := r.ask(); a != "" {
		msg = r.name + ": " + a
	}
	u.notify("squeeze", msg)
}

// later has the draw loop run fn: what goroutines found out is not theirs to
// write down.
func (u *ui) later(fn func()) {
	u.dueMu.Lock()
	u.due = append(u.due, fn)
	u.dueMu.Unlock()
	u.wake()
}

func (u *ui) doDue() {
	u.dueMu.Lock()
	due := u.due
	u.due = nil
	u.dueMu.Unlock()
	for _, fn := range due {
		fn()
	}
}

func (u *ui) runCheck(r *racer, force bool) {
	if u.check != "" && r.job >= 0 {
		r.chk.mu.Lock()
		r.chk.low = !u.cfg.FastChecks
		r.chk.mu.Unlock()
		r.chk.run(u.check, r.dir, u.baseOf(r), force, u.wake)
	}
}

func clock(d time.Duration) string {
	return fmt.Sprintf("%d:%02d", int(d.Minutes()), int(d.Seconds())%60)
}

// ── compare ───────────────────────────────────────────────────────────

func (u *ui) compareKey(k limoni.KeyEvent, plain bool) {
	switch {
	case k.Type == limoni.KeyEsc || (plain && k.Ch == 'c'):
		u.toRace()
	case k.Type == limoni.KeySpace && len(u.files) > 0 && !u.output:
		u.mark(u.racers[u.sel], u.files[min(u.fileSel, len(u.files)-1)].Path)
	case plain && k.Ch >= '1' && k.Ch <= '5':
		u.pickTab(int(k.Ch - '0'))
	case plain && k.Ch == 'v':
		u.nextBeside()
	case plain && k.Ch == 'n' && len(u.files) > 0:
		u.askNote("")
	case plain && k.Ch == 'u':
		u.undoMerge()
	case plain && k.Ch == 'g':
		u.askCommit()
	case plain && k.Ch == 'p':
		u.askPull()
	case plain && k.Ch == 'r':
		u.update(u.racers[u.sel])
	case k.Type == limoni.KeyLeft || k.Type == limoni.KeyTab && k.Shift:
		u.sel = max(u.sel-1, 0)
		u.fileSel, u.outOff = 0, 0
	case k.Type == limoni.KeyRight || k.Type == limoni.KeyTab:
		u.sel = min(u.sel+1, len(u.racers)-1)
		u.fileSel, u.outOff = 0, 0
	case plain && k.Ch == 'o' && u.check != "":
		u.output, u.outOff = !u.output, 0
	case plain && k.Ch == 't' && u.check != "":
		u.runCheck(u.racers[u.sel], true)
	case k.Type == limoni.KeyPageUp && u.output:
		u.outOff += 10
	case k.Type == limoni.KeyPageDown && u.output:
		u.outOff = max(u.outOff-10, 0)
	case k.Type == limoni.KeyUp:
		u.fileSel = max(u.fileSel-1, 0)
	case k.Type == limoni.KeyDown:
		u.fileSel = min(u.fileSel+1, max(len(u.files)-1, 0))
	case k.Type == limoni.KeyPageDown && u.diff != nil:
		u.diff.Offset += 10
	case k.Type == limoni.KeyPageUp && u.diff != nil:
		u.diff.Offset = max(u.diff.Offset-10, 0)
	case plain && k.Ch == 'm':
		u.askMerge()
	case plain && k.Ch == 'q':
		u.askQuit()
	}
}

func (u *ui) drawCompare(f *limoni.Frame) {
	now := time.Now()
	u.stopped(now)
	u.header(f)
	u.drawCards(f, now)
	r := u.racers[u.sel]
	u.files, _, _ = r.changes()
	inner := u.frameFor(f, r, "", "", false)
	x, w := inner.X+1, inner.Width-1
	y := inner.Y
	bottom := inner.Y + inner.Height
	if u.check != "" {
		u.drawCheckLine(f, r, x, y, w)
		y += 2
		if u.output {
			u.drawOutput(f, r, limoni.NewRect(x, y, w, bottom-y))
			u.drawStrip(f, []span{{"PgUp/PgDn scroll", soft}}, u.compareSteps(r))
			return
		}
	}
	u.listN = 0
	if len(u.files) == 0 {
		f.RenderWidget(&limoni.Paragraph{Text: r.name + " has not changed anything yet.", Style: dim}, limoni.NewRect(x, y, w, 1))
		u.drawStrip(f, []span{{"←→ agent", soft}}, u.compareSteps(r))
		return
	}
	u.fileSel = min(u.fileSel, len(u.files)-1)
	listRows := min(len(u.files), 8)
	first := max(0, u.fileSel-listRows+1)
	u.listY, u.listTop, u.listN = int(y), first, listRows
	for i := 0; i < listRows; i++ {
		fc := u.files[first+i]
		style := limoni.Style{}
		if first+i == u.fileSel {
			style = picked
		}
		stat := "binary"
		if fc.Added >= 0 {
			stat = fmt.Sprintf("+%d −%d", fc.Added, fc.Removed)
		}
		tick := " "
		if u.marks[r][fc.Path] {
			tick = "✓"
		}
		f.RenderWidget(&limoni.Paragraph{Text: fmt.Sprintf(" %-12s %s", stat, fc.Path), Style: style},
			limoni.NewRect(x, y+uint16(i), w, 1))
		drawSpans(f, x, y+uint16(i), 1, style, []span{{tick, green}})
	}
	y += uint16(listRows) + 1

	fc := u.files[u.fileSel]
	if fc.Added < 0 {
		f.RenderWidget(&limoni.Paragraph{Text: fc.Path + " is a binary file: its contents are not shown.", Style: dim}, limoni.NewRect(x, y, w, 1))
		u.drawStrip(f, []span{{"←→ agent  ↑↓ file", soft}}, u.compareSteps(r))
		return
	}
	u.drawDiffs(f, r, fc, limoni.NewRect(x, y, w, bottom-y))
	u.drawStrip(f, []span{{"←→ agent  ↑↓ file", soft}}, u.compareSteps(r))
}

// drawCheckLine says how the selected racer did on the check.
func (u *ui) drawCheckLine(f *limoni.Frame, r *racer, x, y, w uint16) {
	st, _, took := r.chk.result()
	text, style := "not checked yet: it runs when "+r.name+" stops, or press t", dim
	switch st {
	case checking:
		text, style = "checking…", yellow
	case passed:
		text, style = fmt.Sprintf("✓ passes  %s", took.Round(100*time.Millisecond)), green
	case failed:
		text, style = fmt.Sprintf("✗ fails  %s", took.Round(100*time.Millisecond)), red
	}
	f.RenderWidget(&limoni.Paragraph{Text: " " + u.check + "  ", Style: bold}, limoni.NewRect(x, y, w, 1))
	cw := min(uint16(cell.StringWidth(u.check)+3), w)
	f.RenderWidget(&limoni.Paragraph{Text: text, Style: style}, limoni.NewRect(x+cw, y, w-cw, 1))
}

// drawOutput shows the end of the check's output, scrolled up by outOff.
func (u *ui) drawOutput(f *limoni.Frame, r *racer, area limoni.Rect) {
	_, out, _ := r.chk.result()
	var rows []row
	for _, line := range strings.Split(strings.TrimRight(strings.ReplaceAll(string(out), "\t", "    "), "\n"), "\n") {
		rows = append(rows, row{text: line})
	}
	drawRows(f, rows, area, &u.outOff)
}

// ── mouse ─────────────────────────────────────────────────────────────

// mouse handles a mouse event: the sidebar picks a racer and takes the keys
// back; on the race screen the pane is the agent's (a click types into it,
// and the agent gets the mouse if it asked for it, or the wheel scrolls back
// through what it printed); on the compare screen a click picks a file and
// the wheel scrolls the diff or the check's output.
func (u *ui) mouse(m driver.MouseEvent) {
	x, y := int(m.X), int(m.Y)
	u.at = point{x, y}
	click := m.Button == driver.MouseLeft && !m.Drag
	for _, b := range u.buttons {
		if click && y >= b.y && y < b.y+max(b.h, 1) && x >= b.x && x < b.x+b.w {
			b.act()
			return
		}
	}
	if u.find != nil {
		u.findMouse(m)
		return
	}
	if u.mode == inboxMode {
		if u.confirm == "" {
			u.inboxMouse(m)
		}
		return
	}
	if u.mode == chatsMode && u.confirm == "" {
		u.chatsMouse(m)
		return
	}
	if u.mode == spacesMode {
		if u.confirm == "" && u.entry == nil {
			u.spacesMouse(m)
		}
		return
	}
	if u.mode == settingsMode {
		if u.confirm == "" && u.entry == nil {
			u.settingsMouse(m)
		}
		return
	}
	if len(u.racers) == 0 || u.confirm != "" {
		return
	}
	if u.mode == boardMode {
		u.boardMouse(m)
		return
	}
	if x < sidebar {
		for _, h := range u.hits {
			if click && y >= h.y0 && y < h.y1 {
				if h.i != u.sel {
					u.fileSel, u.outOff = 0, 0
				}
				u.sel, u.attached, u.viewR = h.i, false, nil
				if u.mode == setupMode || u.mode == chatsMode { // a card leaves the new job, or the chats, for it
					u.mode = raceMode
				}
				if h.sub >= 0 && u.mode == raceMode {
					u.viewR, u.viewI, u.subOff = u.racers[h.i], h.sub, 0
				}
			}
		}
		return
	}
	if u.mode == setupMode {
		return
	}
	if u.mode == compareMode {
		u.compareMouse(m, y, click)
		return
	}
	px, py := x-sidebar-1, y-2 // inside the frame
	if o := u.paneR[1]; o != nil && u.splits() && inside(u.panes[1], x, y) {
		if click { // the two change places
			u.second = u.racers[u.sel]
			u.sel, u.attached = max(slices.Index(u.racers, o), 0), true
		}
		return
	}
	if px < 0 || py < 0 || px >= u.paneW || py >= u.paneH {
		return
	}
	if u.viewing() {
		switch m.Button {
		case driver.MouseScrollUp:
			u.subOff += 3
		case driver.MouseScrollDown:
			u.subOff = max(u.subOff-3, 0)
		}
		return
	}
	r := u.racers[u.sel]
	if click && m.Ctrl && u.openLink(r, r.spotAt(px, py)) { // for agents that take the mouse
		return
	}
	if r.mouse.Load() == 0 || r.scroll > 0 {
		if u.selectMouse(m, r, px, py) {
			return
		}
	}
	switch {
	case r.mouse.Load() != 0 && r.scroll == 0:
		r.emu.SendMouse(toEmulatorMouse(m, px, py))
		r.userInput(false) // a click to start typing is not an answer; one that is, the hooks report
	case isWheel(m.Button) && !r.emu.IsAltScreen():
		if m.Button == driver.MouseScrollUp {
			r.scroll = min(r.scroll+3, r.emu.ScrollbackLen())
		} else {
			r.scroll = max(r.scroll-3, 0)
		}
	}
	if click {
		u.attached = true
	}
}

// selectMouse selects text in an agent's screen with the left button, and
// copies it when the button is let go. It reports whether it took the event.
func (u *ui) selectMouse(m driver.MouseEvent, r *racer, px, py int) bool {
	switch {
	case m.Button == driver.MouseLeft && !m.Drag:
		at := r.spotAt(px, py)
		u.marked = selection{r: r, from: at, to: at, dragging: true}
		u.attached = true // a click still types into it
		return true
	case m.Button == driver.MouseLeft && m.Drag && u.marked.dragging && u.marked.r == r:
		u.marked.to = r.spotAt(px, py)
		return true
	case m.Button == driver.MouseRelease && u.marked.dragging:
		u.marked.dragging = false
		if u.marked.empty() {
			u.openLink(r, u.marked.from)
			return true
		}
		if text := u.marked.text(); text != "" && u.copy != nil {
			u.copy(text)
			u.say(fmt.Sprintf("Copied %d characters.", len([]rune(text))))
		}
		return true
	}
	return false
}

func (u *ui) compareMouse(m driver.MouseEvent, y int, click bool) {
	step := 0
	switch m.Button {
	case driver.MouseScrollUp:
		step = -3
	case driver.MouseScrollDown:
		step = 3
	}
	switch {
	case click && y >= u.listY && y < u.listY+u.listN:
		u.fileSel = u.listTop + y - u.listY
	case click && !u.output && u.entry == nil && inside(u.diffBox, int(m.X), y):
		u.noteAt = y // its text is on the screen: the next frame reads it
	case step != 0 && u.output:
		u.outOff = max(u.outOff-step, 0)
	case step != 0 && u.diff != nil:
		u.diff.Offset = max(u.diff.Offset+step, 0)
	}
}

// ── shared ────────────────────────────────────────────────────────────

// brand writes squeeze's name at the top left, as plain yellow text: a
// filled badge there sat on the selected card's filled title just below
// it. It returns the column after it.
func (u *ui) brand(f *limoni.Frame) uint16 {
	a := f.Area()
	f.RenderWidget(&limoni.Paragraph{Text: "squeeze", Style: yellow.Merge(bold)}, limoni.NewRect(a.X+1, a.Y, 7, 1))
	if u.sp == nil {
		return a.X + 9
	}
	return u.sp.drawTabs(f, a.X+9)
}

func (u *ui) header(f *limoni.Frame) {
	a := f.Area()
	task := u.prompt
	if len(u.racers) > 0 && u.mode != chatsMode && u.mode != spacesMode {
		task = u.racers[u.sel].task
		if len(u.jobs) > 1 && u.racers[u.sel].job >= 0 {
			task = fmt.Sprintf("#%d %s", u.racers[u.sel].job+1, task)
		}
	}
	task = strings.ReplaceAll(task, "\n", " ")
	x := u.brand(f)
	quit := btn{"q", "Quit", u.askQuit}
	if u.attached {
		quit = btn{"F12", "Stop typing", func() { u.attached = false }}
	}
	keys := u.screenKeys()
	var left int
	switch {
	case u.menued(f): // the rest is in the sidebar, and what it is about over its screen
		u.buttonRow(f, a.Y, btn{"F4", "Search or do anything", u.openFind})
		return
	case u.mode == spacesMode:
		left = u.buttonRow(f, a.Y, btn{"Esc", "Back", u.spacesBack}, quit)
	case u.mode == compareMode:
		left = u.buttonRow(f, a.Y, btn{"m", "Merge", u.askMerge}, btn{"Esc", "Back", u.toRace}, quit)
	case u.mode == chatsMode:
		left = u.buttonRow(f, a.Y, btn{"Esc", "Back", u.chatsBack}, quit)
	case u.mode == boardMode:
		left = u.buttonRow(f, a.Y, fitButtons([]btn{keys[0].btn, keys[1].btn, keys[2].btn, keys[3].btn, {"Esc", "Back", u.toRace}, quit}, int(a.X+a.Width)-int(x))...)
	case u.mode == inboxMode:
		left = u.buttonRow(f, a.Y, btn{"Esc", "Back", u.toRace}, quit)
	case u.mode == settingsMode:
		left = u.buttonRow(f, a.Y, btn{"Esc", "Back", u.settingsBack}, quit)
	case len(u.racers) > 0:
		var bs []btn
		last := len(keys) - 1 // the settings are the first to go where there is no room: the sidebar has them
		for _, b := range keys[:last] {
			bs = append(bs, b.btn)
		}
		bs = slices.Insert(bs, 2, keys[last].btn)
		left = u.buttonRow(f, a.Y, fitButtons(append(bs, quit), int(a.X+a.Width)-int(x))...)
	case u.root == "":
		left = u.buttonRow(f, a.Y, btn{"o", "Chats", u.openChats}, quit)
	default:
		left = u.buttonRow(f, a.Y, quit)
	}
	tw := left - 2 - int(x+2) // a long task stops short of the buttons
	if tw < 1 || task == "" {
		return
	}
	if cell.StringWidth(task) > tw {
		task, _ = cell.Truncate(task, tw-1)
		task += "…"
	}
	f.RenderWidget(&limoni.Paragraph{Text: "›", Style: dim}, limoni.NewRect(x, a.Y, 1, 1))
	f.RenderWidget(&limoni.Paragraph{Text: task}, limoni.NewRect(x+2, a.Y, uint16(tw), 1))
}

// screenKey is a button whose key also works while the letters go to an agent.
type screenKey struct {
	btn
	fkey driver.KeyType
}

// screenKeys is what opens over the agents, typing into one or not, so that
// the buttons are always the same. F3 to F10 because no agent uses them as far
// as is known: opencode has F2, gemini F12.
func (u *ui) screenKeys() []screenKey {
	inbox := "Inbox"
	if n := u.needy(); n > 0 {
		inbox = fmt.Sprintf("Inbox %d", n)
	}
	ks := []screenKey{
		{btn{"F3", inbox, u.openInbox}, driver.KeyF3},
		{btn{"F4", "Search", u.openFind}, driver.KeyF4},
		{btn{"F5", "Spaces", u.openSpaces}, driver.KeyF5},
		{btn{"F6", "Chats", u.openChats}, driver.KeyF6},
		{btn{"F7", "Board", u.openBoard}, driver.KeyF7},
	}
	if u.root != "" {
		ks = append(ks, screenKey{btn{"F8", "New job", u.newJob}, driver.KeyF8},
			screenKey{btn{"F9", "Compare", u.compare}, driver.KeyF9})
	}
	return append(ks, screenKey{btn{"F1", "Settings", u.openSettings}, driver.KeyF1})
}

// over opens the screen m, and toRace goes back from it to the agents: into
// the one that was typed into, if it is still the one picked.
func (u *ui) over(m mode) {
	if u.mode == raceMode {
		u.typedIn = nil
		if u.attached {
			u.typedIn = u.racers[u.sel]
		}
	}
	u.mode, u.attached, u.viewR, u.entry = m, false, nil, nil
}

func (u *ui) toRace() {
	u.mode = raceMode
	u.attached = u.typedIn != nil && u.sel < len(u.racers) && u.racers[u.sel] == u.typedIn
}

// btn is a button: the key that does the same, and what it does.
type btn struct {
	key, label string
	act        func()
}

type button struct {
	x, y, w int
	h       int // rows, if more than one
	act     func()
}

var buttonStyle = limoni.Style{Fg: limoni.Hex("#1E1E1E"), Bg: limoni.Hex("#B8B8C8")}

// buttonRow draws buttons at the right end of row y, each its key and
// label, and makes them clickable. It returns the column of the leftmost.
func (u *ui) buttonRow(f *limoni.Frame, y uint16, bs ...btn) int {
	a := f.Area()
	x := int(a.X+a.Width) - 1
	left := x
	for i := len(bs) - 1; i >= 0; i-- {
		x -= keyButtonWidth(bs[i])
		if x < int(a.X) {
			return left
		}
		u.keyButton(f, x, y, bs[i], nil)
		left = x
		x -= 3
	}
	return left
}

// openLink opens the web address at the spot in r's output, if one is
// there, and reports whether it did.
func (u *ui) openLink(r *racer, at spot) bool {
	url := r.linkAt(at)
	if url == "" || u.open == nil {
		return false
	}
	u.open(url)
	return true
}

// say shows msg in the footer for a while.
func (u *ui) say(msg string) {
	u.status, u.statusAt = msg, time.Now()
}

// answer answers the question in the footer.
func (u *ui) answer(yes bool) {
	question := u.confirm
	u.confirm, u.status = "", ""
	switch {
	case yes && question == "quit":
		u.quitNow()
	case yes && question == "merge":
		u.mergeSelected()
	case yes && question == "close" && len(u.racers) > 0:
		u.closeRacer(u.racers[u.sel])
	case yes && question == "leave":
		u.closeSpace(u.about)
	case yes && question == "forget":
		u.forget(u.about)
	case yes && question == "install":
		u.installAgent(u.pending)
	case yes && question == "conflict":
		u.settle(u.racers[u.sel])
	}
}

func (u *ui) footer(f *limoni.Frame, help string) {
	a := f.Area()
	text, style := help, dim
	if u.status != "" && time.Since(u.statusAt) < 8*time.Second {
		text, style = u.status, yellow
	}
	y := a.Y + a.Height - 1
	f.RenderWidget(sheet{groundBg}, limoni.NewRect(a.X, y, a.Width, 1))
	f.RenderWidget(&limoni.Paragraph{ID: "status", Text: " " + text, Style: style}, limoni.NewRect(a.X, y, a.Width, 1))
}

func (u *ui) compare() {
	if u.root == "" {
		u.say("Run squeeze in a git repository to race agents and compare them.")
		return
	}
	if len(u.racers) > 0 {
		u.over(compareMode)
		u.diffFor = ""
	}
}

func (u *ui) askMerge() {
	if r := u.racers[u.sel]; r.job < 0 {
		u.say(r.name + " is a chat in its own folder: its changes are already there, with nothing to merge.")
		return
	}
	u.ask("merge")
}

func (u *ui) askQuit() {
	switch {
	case len(u.all()) == 0:
		u.quit = true
	case u.cfg.OnQuit == "keep" && u.canKeep():
		u.toBackground()
	case u.cfg.OnQuit == "stop":
		u.confirm, u.modalAt, u.attached = "", time.Now(), false
		u.quitNow()
	default:
		u.ask("quit")
	}
}

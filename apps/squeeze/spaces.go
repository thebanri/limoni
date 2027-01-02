package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/thebanri/limoni"
	"github.com/thebanri/limoni/core/cell"
)

// spaces is the workspaces open in this squeeze, one ui each. The one shown
// gets the events; the agents of the others work on.
type spaces struct {
	list  []*ui
	cur   int
	home  string
	adopt func(*ui)         // ties a ui to the terminal
	locks map[string]func() // releases each repository open, by its root

	cfg       *config
	cfgBroken bool

	// a holder's (background.go)
	held   bool                     // the agents can go on without the window
	keep   bool                     // the user asked for it
	moved  atomic.Bool              // another window took this one's place
	away   atomic.Bool              // there is no window
	wakeup atomic.Pointer[func()]   // draws a frame, where there is one
	dirs   atomic.Pointer[[]string] // the folders open, for windows that ask
}

// openSpace readies a workspace in the folder that holds dir: its
// repository, locked against a second squeeze, or outside one the folder
// itself, for chats. It is in the list, and not shown yet.
func (s *spaces) openSpace(dir string) (*ui, error) {
	root, err := git(dir, "rev-parse", "--show-toplevel")
	root = strings.TrimSpace(root)
	base, noCommit := git(dir, "rev-parse", "HEAD")
	var u *ui
	if err != nil || noCommit != nil { // no race here, as worktrees start from HEAD: the old chats
		u = newUI("", "", "", nil)
		u.dir = dir
		if err == nil {
			u.dir = root
		}
	} else {
		if s.locks[root] == nil {
			unlock, err := lock(root)
			if err != nil {
				return nil, err
			}
			if s.locks == nil {
				s.locks = map[string]func(){}
			}
			s.locks[root] = unlock
		}
		u = newUI(root, strings.TrimSpace(base), "", installed())
		u.dir = root
		u.offer(builtins)
		if dirty, _ := git(root, "status", "--porcelain", "--untracked-files=no"); strings.TrimSpace(dirty) != "" {
			u.say("Your uncommitted changes are not in the agents' worktrees: they start from HEAD.")
		}
	}
	if s.cfg != nil {
		u.cfg, u.cfgBroken = s.cfg, s.cfgBroken
	}
	p := u.proj()
	u.check = p.Check
	u.notes.Store(p.Notes)
	u.home, u.kept = s.home, loadSaved(s.home, u.dir)
	if i := s.byID(u.kept.ID); i >= 0 { // it is open: nothing to open again
		u.kept = saved{}
	}
	if u.root == "" {
		u.openChats()
	}
	s.add(u)
	return u, nil
}

func (s *spaces) add(u *ui) {
	u.sp, u.wake = s, s.wake
	for _, o := range s.list { // what was asked of squeeze for a repository holds for all of it
		if u.root != "" && o.root == u.root {
			u.check = o.check
			u.notes.Store(o.notes.Load())
			break
		}
	}
	if s.adopt != nil {
		s.adopt(u)
	}
	s.list = append(s.list, u)
	s.noteDirs()
}

// byID is the place of the open workspace with this id, or -1.
func (s *spaces) byID(id string) int {
	return slices.IndexFunc(s.list, func(u *ui) bool { return u.id == id })
}

// open shows a workspace of the folder that holds dir, opening one if none is.
func (s *spaces) open(dir string) error {
	dir = projectOf(dir)
	if root, err := git(dir, "rev-parse", "--show-toplevel"); err == nil {
		dir = strings.TrimSpace(root)
	}
	if i := slices.IndexFunc(s.list, func(u *ui) bool { return u.dir == dir }); i >= 0 {
		s.show(i)
		return nil
	}
	if _, err := s.openSpace(dir); err != nil {
		return err
	}
	s.show(len(s.list) - 1)
	return nil
}

// reopen shows a remembered workspace with its agents, in the tab shown if
// nothing was done in that yet.
func (s *spaces) reopen(k saved) error {
	if i := s.byID(k.ID); i >= 0 {
		s.show(i)
		return nil
	}
	if why := s.taken(k); why != "" {
		return errors.New(why)
	}
	u := s.list[s.cur]
	if u.dir != k.Dir || u.name != "" || len(u.racers) > 0 || len(u.jobs) > 0 || u.input.Value() != "" {
		var err error
		if u, err = s.openSpace(k.Dir); err != nil {
			return err
		}
		s.show(len(s.list) - 1)
	}
	u.mode = setupMode
	if u.root == "" {
		u.openChats()
	}
	u.kept = k
	u.resume()
	return nil
}

// fresh opens a new workspace called name in dir, beside those open there.
func (s *spaces) fresh(dir, name string) error {
	u, err := s.openSpace(dir)
	if err != nil {
		return err
	}
	u.name, u.kept = name, saved{} // it is not the last time's
	s.show(len(s.list) - 1)
	return nil
}

// taken says why k cannot be opened now: an agent of an open workspace is in
// a worktree or a conversation of it. It is "" if it can.
func (s *spaces) taken(k saved) string {
	if s == nil {
		return ""
	}
	for _, u := range s.list {
		for _, r := range u.racers {
			for _, n := range k.Nodes {
				if (n.Job >= 0 && r.job >= 0 && n.Dir == r.dir) || (n.ID != "" && n.ID == r.session()) {
					return fmt.Sprintf("%s is at work for %s, where %s left off: close that workspace first.", r.name, u.label(), n.Name)
				}
			}
		}
	}
	return ""
}

// worktreesInUse is the names of the worktrees a new racer of u must leave
// alone: those of the repository's other open workspaces, and of the
// workspaces with a name, which the user means to come back to. Others
// remembered can lose theirs to a later race; their work stays on its branch,
// and reopen brings it back.
func (u *ui) worktreesInUse() []string {
	if u.sp == nil {
		return nil
	}
	var out []string
	for _, o := range u.sp.list {
		for _, r := range o.racers {
			if o != u && o.root == u.root && r.job >= 0 {
				out = append(out, filepath.Base(r.dir))
			}
		}
	}
	for _, k := range allSaved(u.home) {
		for _, n := range k.Nodes {
			if k.ID != u.id && k.Name != "" && k.Dir == u.dir && n.Job >= 0 {
				out = append(out, filepath.Base(n.Dir))
			}
		}
	}
	return out
}

// close stops the agents of workspace i and takes its tab away. What was in
// it stays remembered.
func (s *spaces) close(i int) {
	u := s.list[i]
	u.save(time.Now())
	u.gone.Store(true)
	for _, r := range u.racers {
		r.stop()
	}
	s.list = slices.Delete(s.list, i, i+1)
	s.noteDirs()
	if unlock := s.locks[u.root]; unlock != nil && !slices.ContainsFunc(s.list, func(o *ui) bool { return o.root == u.root }) {
		unlock()
		delete(s.locks, u.root)
	}
	if i < s.cur || s.cur == len(s.list) {
		s.cur = max(s.cur-1, 0)
	}
}

func (s *spaces) show(i int) {
	s.list[s.cur].attached = false
	s.cur = i
}

// step shows the next workspace, or the one before.
func (s *spaces) step(back bool) {
	d := 1
	if back {
		d = len(s.list) - 1
	}
	s.show((s.cur + d) % len(s.list))
}

// frame draws the workspace shown, and keeps the others going.
func (s *spaces) frame(f *limoni.Frame, ev *limoni.Event) bool {
	u := s.list[s.cur]
	keep := u.frame(f, ev)
	if u.stoppingAt.IsZero() {
		now := time.Now()
		for _, o := range s.list {
			if o != u {
				o.tick(now)
			}
		}
	}
	return keep
}

// all is the agents of every open workspace: quitting stops them all.
func (u *ui) all() []*racer {
	if u.sp == nil {
		return u.racers
	}
	var out []*racer
	for _, o := range u.sp.list {
		out = append(out, o.racers...)
	}
	return out
}

// leave closes a workspace with nothing running in it, and squeeze when it
// is the only one.
func (u *ui) leave() {
	if s := u.sp; s != nil && len(s.list) > 1 && len(u.racers) == 0 {
		s.close(slices.Index(s.list, u))
		u.wake()
		return
	}
	u.askQuit()
}

func (u *ui) spaceHelp() string {
	if u.sp == nil || len(u.sp.list) < 2 {
		return ""
	}
	return " · Tab next workspace"
}

// label names the workspace on its tab: the name it was given, or its
// folder's, numbered when another before it has the same.
func (u *ui) label() string {
	name, n := saved{Name: u.name, Dir: u.dir}.label(u.home), 1
	if u.sp != nil {
		for _, o := range u.sp.list {
			if o == u {
				break
			}
			if (saved{Name: o.name, Dir: o.dir}).label(u.home) == name {
				n++
			}
		}
	}
	if n > 1 {
		name = fmt.Sprintf("%s %d", name, n)
	}
	return name
}

func (s saved) label(home string) string {
	switch {
	case s.Name != "":
		return s.Name
	case s.Dir == home:
		return "~"
	}
	return filepath.Base(s.Dir)
}

// drawTabs writes the workspaces after squeeze's name: the one shown in
// bold, each with how many of its agents work (●) and wait (◐). A click
// shows one. It returns the column after them.
func (s *spaces) drawTabs(f *limoni.Frame, x uint16) uint16 {
	a := f.Area()
	u := s.list[s.cur]
	limit := a.X + a.Width*2/5
	now := time.Now()
	put := func(text string, st limoni.Style) {
		w := uint16(cell.StringWidth(text))
		f.RenderWidget(&limoni.Paragraph{Text: text, Style: st}, limoni.NewRect(x, a.Y, w, 1))
		x += w
	}
	order := []int{s.cur} // in their order, but the one shown is always there
	for i := range s.list {
		if i != s.cur {
			order = append(order, i)
		}
	}
	if len(s.list) <= 4 {
		slices.Sort(order)
	}
	for n, i := range order {
		o := s.list[i]
		busy, idle := 0, 0
		for _, r := range o.racers {
			switch r.state(now) {
			case working:
				busy++
			case waiting:
				idle++
			}
		}
		name := o.label()
		if x+uint16(cell.StringWidth(name))+6 > limit && n > 0 {
			put(fmt.Sprintf("+%d ", len(order)-n), dim)
			break
		}
		from, st := x, dim
		if i == s.cur {
			st = bold.Merge(limoni.Style{Modifier: limoni.ModifierUnderline})
		}
		put(name, st)
		if busy > 0 {
			put(fmt.Sprintf(" ●%d", busy), green)
		}
		if idle > 0 {
			put(fmt.Sprintf(" ◐%d", idle), yellow)
		}
		u.buttons = append(u.buttons, button{x: int(from), y: int(a.Y), w: int(x - from), act: func() { s.show(i) }})
		put("  ", dim)
	}
	u.buttons = append(u.buttons, button{x: int(x), y: int(a.Y), w: 1, act: u.openSpaces})
	put("+ ", yellow.Merge(bold))
	return x
}

// ── memory on screen ──────────────────────────────────────────────────

// resumable reports whether the last time can be opened again.
func (u *ui) resumable() bool {
	return len(u.racers) == 0 && len(u.kept.Nodes) > 0 && (u.name == "" || u.kept.ID == u.id)
}

// describe says what a saved workspace holds: 3 agents, 2 links, 4h ago.
func (s saved) describe(now time.Time) string {
	count := func(n int, what string) string {
		if n != 1 {
			what += "s"
		}
		return fmt.Sprintf("%d %s", n, what)
	}
	out := count(len(s.Nodes), "agent")
	if len(s.Links) > 0 {
		out += ", " + count(len(s.Links), "link")
	}
	return out + ", " + ago(s.At, now) + " ago"
}

// projectOf is the folder a chat's folder belongs to: a racer's worktree
// belongs to the repository it was made in.
func projectOf(dir string) string {
	if at := strings.Index(dir, "/.squeeze/worktrees/"); at > 0 {
		return dir[:at]
	}
	return dir
}

// project is a folder the user has worked in with an agent.
type project struct {
	dir   string
	at    time.Time
	chats int
	kept  saved // what squeeze remembers of it
}

// projects is every folder the chats were held in and every workspace
// squeeze remembers, the latest first.
func projects(home string, chats []chat) []project {
	by := map[string]*project{}
	at := func(dir string, t time.Time) *project {
		p := by[dir]
		if p == nil {
			p = &project{dir: dir}
			by[dir] = p
		}
		if t.After(p.at) {
			p.at = t
		}
		return p
	}
	for _, c := range chats {
		at(projectOf(c.dir), c.at).chats++
	}
	for _, s := range allSaved(home) {
		if p := at(s.Dir, s.At); len(s.Nodes) > 0 && s.At.After(p.kept.At) {
			p.kept = s
		}
	}
	out := make([]project, 0, len(by))
	for _, p := range by {
		out = append(out, *p)
	}
	slices.SortFunc(out, func(a, b project) int {
		if c := b.at.Compare(a.at); c != 0 {
			return c
		}
		return strings.Compare(a.dir, b.dir)
	})
	return out
}

// openProject shows dir's workspace from the chats screen.
func (u *ui) openProject(dir string) {
	if u.sp == nil {
		return
	}
	if err := u.sp.open(dir); err != nil {
		u.say(err.Error())
		return
	}
	u.rest()
}

// rest puts a workspace on the screen it is left on when another is shown:
// its agents, or the setup.
func (u *ui) rest() {
	if len(u.racers) > 0 {
		u.mode = raceMode
	} else if u.root != "" {
		u.mode = setupMode
	}
}

// typedFolder is the folder typed into the find box, as a path, or "".
func (u *ui) typedFolder() string {
	path := strings.TrimSpace(u.chatFind)
	if rest, ok := strings.CutPrefix(path, "~"); ok {
		path = u.home + rest
	}
	if !filepath.IsAbs(path) {
		return ""
	}
	if fi, err := os.Stat(path); err != nil || !fi.IsDir() {
		return ""
	}
	return filepath.Clean(path)
}

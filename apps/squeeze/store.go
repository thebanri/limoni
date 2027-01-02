package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// saved is what squeeze remembers of a workspace between runs: its name,
// its jobs, the agents and chats that were open, where they stood on the
// board, and how they were linked. One JSON file per workspace, in stateDir;
// a folder can have several.
type saved struct {
	ID    string      `json:"-"` // its file's name there
	Name  string      `json:"name,omitempty"`
	Dir   string      `json:"dir"`
	At    time.Time   `json:"at"`
	Jobs  []string    `json:"jobs,omitempty"`
	Nodes []savedNode `json:"nodes,omitempty"`
	Links []savedLink `json:"links,omitempty"`

	Held   []savedMessage `json:"held,omitempty"`
	Handed []savedHanded  `json:"handed,omitempty"`
}

type savedNode struct {
	Name   string `json:"name"`
	Agent  string `json:"agent"`
	ID     string `json:"id,omitempty"` // the conversation, to open it again
	Dir    string `json:"dir"`
	Branch string `json:"branch,omitempty"`
	Base   string `json:"base,omitempty"`
	Task   string `json:"task"`
	Job    int    `json:"job"` // -1 for a chat
	X      int    `json:"x"`
	Y      int    `json:"y"`
}

// savedLink joins two nodes by their place in Nodes.
type savedLink struct {
	From    int    `json:"from"`
	To      int    `json:"to"`
	Say     string `json:"say,omitempty"`
	Trusted bool   `json:"trusted,omitempty"`
	Files   bool   `json:"files,omitempty"`
	Passing bool   `json:"passing,omitempty"`
	Kind    string `json:"kind,omitempty"`
}

// savedMessage is a message that waits for the user's word; its link by its
// place in Links.
type savedMessage struct {
	Link int    `json:"link"`
	Text string `json:"text"`
	Said string `json:"said"`
	Goal string `json:"goal,omitempty"`
	Hops int    `json:"hops"`
}

// savedHanded is a line of the list of hand-overs.
type savedHanded struct {
	At   time.Time `json:"at"`
	From int       `json:"from"`
	To   int       `json:"to"`
	Text string    `json:"text"`
}

// stateDir is where squeeze remembers the workspaces.
func stateDir(home string) string { return filepath.Join(home, ".local", "state", "squeeze") }

func statePath(home, id string) string { return filepath.Join(stateDir(home), id+".json") }

// newID names a workspace's file: when it was opened.
func newID() string { return time.Now().Format("20060102-150405.000000000") }

// loadSaved is the latest workspace remembered of dir that had an agent, or
// a saved with no nodes.
func loadSaved(home, dir string) saved {
	last := saved{Dir: dir}
	for _, s := range allSaved(home) {
		if s.Dir == dir && len(s.Nodes) > 0 && s.At.After(last.At) {
			last = s
		}
	}
	return last
}

// allSaved is every workspace remembered whose folder is still there.
// shortcut: every file is read each time; prune or index them past a few thousand.
func allSaved(home string) []saved {
	files, _ := filepath.Glob(filepath.Join(stateDir(home), "*.json"))
	var out []saved
	for _, path := range files {
		var s saved
		data, err := os.ReadFile(path)
		if err != nil || json.Unmarshal(data, &s) != nil {
			continue
		}
		s.ID = strings.TrimSuffix(filepath.Base(path), ".json")
		if fi, err := os.Stat(s.Dir); err == nil && fi.IsDir() {
			out = append(out, s)
		}
	}
	return out
}

// write puts s in its file, whole or not at all: a crash half-way must not
// lose the old one.
func (s saved) write(home string) error {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(stateDir(home), 0o700); err != nil {
		return err
	}
	path := statePath(home, s.ID)
	if err := os.WriteFile(path+".tmp", data, 0o600); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}

// snapshot is the workspace as it is now.
func (u *ui) snapshot() saved {
	s := saved{ID: u.id, Name: u.name, Dir: u.dir, Jobs: u.jobs}
	for _, r := range u.racers {
		id := r.session()
		if turn, _ := r.lastTurn(); r.job < 0 && r.chatID == "" && turn == 0 {
			id = "" // nothing was said in it: there is no conversation to open
		}
		s.Nodes = append(s.Nodes, savedNode{Name: r.name, Agent: r.agent, ID: id, Dir: r.dir, Branch: r.branch,
			Base: u.baseOf(r), Task: r.task, Job: r.job, X: r.x, Y: r.y})
	}
	for _, l := range u.links {
		s.Links = append(s.Links, savedLink{From: slices.Index(u.racers, l.from), To: slices.Index(u.racers, l.to), Say: l.say, Trusted: l.trusted, Files: l.files, Passing: l.passing, Kind: l.kind})
	}
	for _, m := range u.held {
		if i := slices.Index(u.links, m.via); i >= 0 {
			s.Held = append(s.Held, savedMessage{i, m.text, m.said, m.goal, m.hops})
		}
	}
	for _, h := range u.handed {
		if from, to := slices.Index(u.racers, h.from), slices.Index(u.racers, h.to); from >= 0 && to >= 0 {
			s.Handed = append(s.Handed, savedHanded{h.at, from, to, h.text})
		}
	}
	return s
}

// save writes the workspace down when it has changed. One with nothing open
// and no name is not worth remembering: looking in leaves no trace, and
// closing the last card takes it out of the history.
func (u *ui) save(now time.Time) {
	if u.home == "" || u.dir == "" {
		return
	}
	if len(u.racers) == 0 && u.name == "" {
		if u.emptied || u.written != nil {
			_ = os.Remove(statePath(u.home, u.id))
			u.emptied, u.written = false, nil
		}
		return
	}
	s := u.snapshot()
	key, err := json.Marshal(s)
	if err != nil || bytes.Equal(key, u.written) {
		return
	}
	s.At = now
	if err := s.write(u.home); err != nil {
		u.say("Could not save the workspace: " + err.Error())
	}
	u.written = key
}

// resume opens what was open in the workspace the last time: each agent on
// its own conversation, in the worktree or folder it had, and the links
// between them.
func (u *ui) resume() {
	kept := u.kept
	if len(u.racers) > 0 {
		return
	}
	if why := u.sp.taken(kept); why != "" {
		u.say(why)
		return
	}
	u.id, u.name, u.written = kept.ID, kept.Name, nil
	if len(kept.Nodes) == 0 {
		return
	}
	u.jobs = kept.Jobs
	if len(u.jobs) > 0 && u.root != "" {
		u.started = true
		u.prepare()
		u.watchOnce()
	}
	byNode := make([]*racer, len(kept.Nodes))
	var chats []chat // read only if an agent never gave its conversation's id
	var lost, anew []string
	for i, n := range kept.Nodes {
		if n.ID == "" && n.Job >= 0 {
			if chats == nil {
				chats = append(loadChats(u.home), opencodeChats(u.home)...)
			}
			if j := slices.IndexFunc(chats, func(c chat) bool { return c.agent == n.Agent && c.dir == n.Dir }); j >= 0 {
				n.ID = chats[j].id
			} else {
				anew = append(anew, n.Name)
			}
		}
		if r := u.reopen(n); r != nil {
			byNode[i] = r
		} else {
			lost = append(lost, n.Name)
		}
	}
	u.linkUp(kept.Links, byNode)
	node := func(i int) *racer {
		if i < 0 || i >= len(byNode) {
			return nil
		}
		return byNode[i]
	}
	for _, m := range kept.Held {
		if m.Link < 0 || m.Link >= len(kept.Links) {
			continue
		}
		k := kept.Links[m.Link]
		if from, to := node(k.From), node(k.To); from != nil && to != nil {
			if l := u.linkOf(from, to, k.Kind); l != nil {
				u.held = append(u.held, message{text: m.Text, said: m.Said, goal: m.Goal, hops: m.Hops, via: l})
			}
		}
	}
	for _, h := range kept.Handed {
		if from, to := node(h.From), node(h.To); from != nil && to != nil {
			u.handed = append(u.handed, handed{h.At, from, to, h.Text})
		}
	}
	u.sel, u.mode = 0, raceMode
	if len(u.links) > 0 {
		u.mode = boardMode
	}
	if len(anew) > 0 {
		u.say("Started anew in its worktree, as its conversation was not found: " + strings.Join(anew, ", "))
	}
	if len(lost) > 0 { // go on as another, so that the one remembered keeps them
		u.id = newID()
		u.say("Could not open again: " + strings.Join(lost, ", ") + ". The workspace as it was stays in the list (w).")
	}
	if len(u.racers) == 0 {
		u.mode, u.started, u.jobs, u.name = setupMode, false, nil, ""
		if u.root == "" {
			u.openChats()
		}
	}
}

// reopen starts a remembered agent on its conversation, or returns nil.
func (u *ui) reopen(n savedNode) *racer {
	c := chat{agent: n.Agent, id: n.ID, title: n.Task, dir: n.Dir}
	if fi, err := os.Stat(n.Dir); err != nil || !fi.IsDir() {
		return nil
	}
	if n.Job >= 0 {
		if u.root == "" || n.Job >= len(u.jobs) || !strings.HasPrefix(n.Dir, worktreesDir(u.root)+string(os.PathSeparator)) {
			return nil
		}
		b, err := git(n.Dir, "rev-parse", "--abbrev-ref", "HEAD")
		if b = strings.TrimSpace(b); err != nil {
			return nil
		}
		if b != n.Branch {
			// A later race has taken the worktree over: its turn to keep its
			// work on its branch. A branch of the agent's own is left alone.
			if !strings.HasPrefix(b, "squeeze/") {
				return nil
			}
			if err := returnWorktree(u.root, n.Dir, n.Branch); err != nil {
				u.say(n.Name + ": " + err.Error())
				return nil
			}
		}
	}
	r := u.startChat(c, n.Name, n.Job >= 0)
	if r == nil {
		return nil
	}
	if r.task == "" {
		r.task = u.titleOf(r)
	}
	r.x, r.y, r.placed = n.X, n.Y, n.X+n.Y > 0 // at 0,0 it was never on the board
	if n.Job >= 0 {
		r.job, r.branch, r.base, r.chatID = n.Job, n.Branch, n.Base, ""
		def, _ := chatDef(c, "", false)
		u.agents = append(u.agents, def)
	}
	return r
}

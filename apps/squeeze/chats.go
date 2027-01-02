package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/thebanri/limoni"
	"github.com/thebanri/limoni/core/cell"
	"github.com/thebanri/limoni/core/driver"
)

// chat is an earlier conversation with an agent, in any project, that can
// be opened again where it was held.
type chat struct {
	agent string // its agentDef's Name
	id    string
	title string
	dir   string // the folder it ran in, and runs in again
	at    time.Time
	file  string // its transcript, if it is one file of JSON lines
}

// loadChats lists the user's earlier conversations, the latest first, but
// for opencode's, which take a while (opencodeChats).
func loadChats(home string) []chat {
	return openable(slices.Concat(claudeChats(filepath.Join(home, ".claude", "projects")),
		agyChats(filepath.Join(home, ".gemini", "antigravity-cli", "cache", "conversation_metadata.json"), home),
		codexChats(codexDir(home)), geminiChats(home)))
}

// openable sorts chats, the latest first. One whose folder is gone (a
// temporary directory, a removed worktree) cannot be opened where it was,
// and is left out.
func openable(chats []chat) []chat {
	chats = slices.DeleteFunc(chats, func(c chat) bool {
		fi, err := os.Stat(c.dir)
		return err != nil || !fi.IsDir()
	})
	slices.SortFunc(chats, func(a, b chat) int { return b.at.Compare(a.at) })
	return chats
}

// claudeChats reads Claude Code's transcripts, one file per session in a
// folder per project. Transcripts run to tens of megabytes, so only the
// start (the folder and the first message) and the end (the latest
// title) are read. A session with no message of the user's is skipped.
func claudeChats(dir string) []chat {
	files, _ := filepath.Glob(filepath.Join(dir, "*", "*.jsonl"))
	var out []chat
	for _, path := range files {
		f, err := os.Open(path)
		if err != nil {
			continue
		}
		fi, err := f.Stat()
		if err != nil {
			f.Close()
			continue
		}
		c := chat{agent: "claude", file: path, id: strings.TrimSuffix(filepath.Base(path), ".jsonl"), at: fi.ModTime()}
		head := make([]byte, 64<<10)
		n, _ := io.ReadFull(f, head)
		first := ""
		for line := range bytes.Lines(head[:n]) {
			var e struct {
				Type    string `json:"type"`
				Cwd     string `json:"cwd"`
				Message struct {
					Content json.RawMessage `json:"content"`
				} `json:"message"`
			}
			if json.Unmarshal(line, &e) != nil {
				continue
			}
			if c.dir == "" {
				c.dir = e.Cwd
			}
			if e.Type == "user" && first == "" {
				var text string
				if json.Unmarshal(e.Message.Content, &text) == nil && !strings.HasPrefix(text, "<") {
					first = text
				}
			}
		}
		tail := head[:n]
		if fi.Size() > int64(n) {
			tail = make([]byte, min(fi.Size(), 256<<10))
			m, _ := f.ReadAt(tail, fi.Size()-int64(len(tail)))
			tail = tail[:m]
		}
		f.Close()
		for line := range bytes.Lines(tail) {
			if !bytes.Contains(line, []byte(`"ai-title"`)) {
				continue
			}
			var e struct {
				AITitle string `json:"aiTitle"`
			}
			if json.Unmarshal(line, &e) == nil && e.AITitle != "" {
				c.title = e.AITitle
			}
		}
		if c.title == "" {
			c.title = first
		}
		if c.title != "" && c.dir != "" {
			out = append(out, c)
		}
	}
	return out
}

// agyChats reads the list of conversations the Antigravity CLI keeps for
// its own picker. One with no workspace ran in the home directory.
func agyChats(path, home string) []chat {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var meta struct {
		Conversations map[string]struct {
			Summary struct {
				ID, Title, Preview string
				UpdatedAt          time.Time
				WorkspaceURIs      []string
				Internal           bool
			} `json:"summary"`
		} `json:"conversations"`
	}
	if json.Unmarshal(data, &meta) != nil {
		return nil
	}
	var out []chat
	for _, v := range meta.Conversations {
		s := v.Summary
		if s.Internal || s.ID == "" {
			continue
		}
		c := chat{agent: "agy", id: s.ID, title: s.Title, dir: home, at: s.UpdatedAt}
		if c.title == "" {
			c.title = s.Preview
		}
		for _, w := range s.WorkspaceURIs {
			// A racer's agy is given squeeze's hooks as a second workspace.
			if u, err := url.Parse(w); err == nil && u.Scheme == "file" && filepath.Base(u.Path) != "agy-hooks" {
				c.dir = u.Path
				break
			}
		}
		out = append(out, c)
	}
	return out
}

// opencodeChats asks opencode for its conversations: they are in a SQLite
// database, which squeeze does not read itself. It takes half a second, and
// is not asked where it has never run: asking would set it up.
func opencodeChats(home string) []chat {
	data := os.Getenv("XDG_DATA_HOME")
	if data == "" {
		data = filepath.Join(home, ".local", "share")
	}
	if _, err := os.Stat(filepath.Join(data, "opencode", "opencode.db")); err != nil || !onPath("opencode") {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "opencode", "db", "--format", "json",
		"select id, title, directory, time_updated from session where parent_id is null and time_archived is null order by time_updated desc limit 500").Output()
	var rows []struct {
		ID, Title, Directory string
		Updated              int64 `json:"time_updated"`
	}
	if err != nil || json.Unmarshal(out, &rows) != nil {
		return nil
	}
	var chats []chat
	for _, r := range rows {
		chats = append(chats, chat{agent: "opencode", id: r.ID, title: r.Title, dir: r.Directory, at: time.UnixMilli(r.Updated)})
	}
	return chats
}

// chatDef is the agent that opens c again, or with no id a new chat in its
// folder. Unlike a racer, a chat works in the user's own folder, not a
// worktree of its own, so unless free it asks before it runs commands.
// hooks is the folder holding the hooks of agents that read them from a
// file, or "".
func chatDef(c chat, hooks string, free bool) (agentDef, bool) {
	for _, d := range builtins {
		if d.Name != c.agent {
			continue
		}
		d.Reopened, d.Free = true, d.Free && free
		var args []string
		dir := c.dir
		resume := func(flag string) {
			if c.id != "" {
				args = append(args, flag, c.id)
			}
		}
		switch c.agent {
		case "claude":
			args = []string{"--settings", claudeHooks}
			resume("--resume")
		case "agy":
			d.Hooked = hooks != ""
			args = []string{"--add-dir", dir}
			if hooks != "" {
				args = append(args, "--add-dir", agyHooksDir(hooks))
			}
			if free {
				args = append(args, "--dangerously-skip-permissions")
			}
			resume("--conversation")
		case "opencode":
			d.Hooked = hooks != ""
			args = []string{dir}
			if free {
				args = append(args, "--auto")
			}
			resume("--session")
			d.Env = nil
			if hooks != "" {
				d.Env = func(string) []string {
					return []string{"OPENCODE_CONFIG=" + filepath.Join(opencodeDir(hooks), "config.json")}
				}
			}
		case "codex":
			if c.id != "" {
				args = []string{"resume", c.id}
			}
			args = append(args, "-c", codexNotify, "--cd", dir)
		case "gemini":
			resume("--resume")
		}
		d.Args = func(string, string) []string { return args }
		return d, true
	}
	return agentDef{}, false
}

// ago says how long ago t was, shortly: 5m, 3h, 2d.
func ago(t, now time.Time) string {
	switch d := now.Sub(t); {
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	default:
		return fmt.Sprintf("%dd", int(d.Hours()/24))
	}
}

// ── the old chats screen ───────────────────────────────────────────────

// openChats lists the old chats, from the screen shown.
func (u *ui) openChats() {
	if u.mode != chatsMode {
		u.chatBack = u.mode
	}
	u.over(chatsMode)
	u.chats, u.chatSel, u.chatFind = loadChats(u.home), 0, ""
	u.projs, u.projSel, u.inProj = nil, 0, false
	go func() {
		if late := opencodeChats(u.home); len(late) > 0 {
			u.lateChats.Store(&late)
			u.wake()
		}
	}()
}

// chatsBack leaves the old chats for the screen they were opened from;
// outside a repository, with no chat open, there is none.
func (u *ui) chatsBack() {
	switch {
	case u.root == "" && len(u.racers) == 0:
		u.leave()
	case u.chatBack == boardMode && len(u.racers) > 0:
		u.mode = boardMode
	case u.root == "" || (u.chatBack == raceMode && len(u.racers) > 0):
		u.toRace()
	case u.chatBack == compareMode:
		u.mode = compareMode
	default:
		u.mode = setupMode
	}
}

// shownChats is the chats the filter keeps: every word typed is in the
// title, the folder or the agent's name.
func (u *ui) shownChats() []chat {
	words := strings.Fields(strings.ToLower(u.chatFind))
	var out []chat
	in := ""
	if p := u.projects(); u.projSel > 0 && u.projSel <= len(p) {
		in = p[u.projSel-1].dir
	}
	if u.typedFolder() != "" { // a path, not words
		words = nil
	}
	for _, c := range u.chats {
		if in != "" && projectOf(c.dir) != in {
			continue
		}
		hay := strings.ToLower(c.title + " " + c.dir + " " + c.agent)
		if !slices.ContainsFunc(words, func(w string) bool { return !strings.Contains(hay, w) }) {
			out = append(out, c)
		}
	}
	return out
}

func (u *ui) chatsKey(k limoni.KeyEvent, plain bool) {
	shown := u.shownChats()
	switch {
	case k.Type == limoni.KeyEsc:
		u.chatsBack()
	case k.Ctrl && (k.Ch == 'r' || k.Ch == 'R') && u.resumable():
		u.resume()
	case k.Ctrl && (k.Ch == 'w' || k.Ch == 'W'):
		u.openSpaces()
	case k.Alt && k.Ch >= '1' && k.Ch <= '9':
		if i := int(k.Ch - '1'); i < len(startable()) {
			u.newChat(startable()[i].Name)
		}
	case k.Type == limoni.KeyEnter && u.typedFolder() != "" && u.sp != nil:
		u.openProject(u.typedFolder())
	case k.Type == limoni.KeyTab:
		u.inProj = !u.inProj
	case k.Type == limoni.KeyLeft:
		u.inProj = true
	case k.Type == limoni.KeyRight:
		u.inProj = false
	case u.inProj && k.Type == limoni.KeyUp:
		u.projSel, u.chatSel = max(u.projSel-1, 0), 0
	case u.inProj && k.Type == limoni.KeyDown:
		u.projSel, u.chatSel = min(u.projSel+1, len(u.projects())), 0
	case u.inProj && k.Type == limoni.KeyEnter:
		if u.projSel > 0 {
			u.openProject(u.projects()[u.projSel-1].dir)
		} else {
			u.inProj = false
		}
	case k.Type == limoni.KeyUp:
		u.chatSel = max(u.chatSel-1, 0)
	case k.Type == limoni.KeyDown:
		u.chatSel = min(u.chatSel+1, max(len(shown)-1, 0))
	case k.Type == limoni.KeyPageUp:
		u.chatSel = max(u.chatSel-10, 0)
	case k.Type == limoni.KeyPageDown:
		u.chatSel = min(u.chatSel+10, max(len(shown)-1, 0))
	case k.Type == limoni.KeyEnter && u.chatSel < len(shown):
		u.openChat(shown[u.chatSel])
	case k.Type == limoni.KeyBackspace && (k.Ctrl || k.Alt): // a word
		s := strings.TrimRight(u.chatFind, " ")
		u.chatFind, u.chatSel = s[:strings.LastIndexByte(s, ' ')+1], 0
	case k.Type == limoni.KeyBackspace:
		if r := []rune(u.chatFind); len(r) > 0 {
			u.chatFind, u.chatSel = string(r[:len(r)-1]), 0
		}
	case k.Type == limoni.KeySpace:
		u.chatFind, u.chatSel = u.chatFind+" ", 0
	case k.Type == limoni.KeyRune && !k.Ctrl && !k.Alt:
		u.chatFind, u.chatSel = u.chatFind+string(k.Ch), 0
	}
}

// openChat runs c's agent again on it, in its folder, and shows it among
// the cards, ready to type into. One already open is shown.
func (u *ui) openChat(c chat) {
	open := []*ui{u}
	if u.sp != nil {
		open = u.sp.list
	}
	for n, o := range open { // in another workspace too: two agents on one conversation would both write it
		for i, r := range o.racers {
			if c.id != "" && r.session() == c.id {
				if o != u {
					u.rest()
					u.sp.show(n)
				}
				o.sel, o.mode, o.attached = i, raceMode, true
				return
			}
		}
	}
	name := filepath.Base(c.dir)
	switch c.dir {
	case u.dir: // the workspace's own: the folder would say nothing
		name = c.agent
	case u.home:
		name = "~"
	}
	r := u.startChat(c, u.freeName(name), false)
	if r == nil {
		return
	}
	u.sel, u.mode, u.attached = slices.Index(u.racers, r), raceMode, true
}

// startChat runs c's agent again on it and adds it to the cards, or says why
// not and returns nil. With worktree set, c is a racer's and its folder is
// the worktree it had, where it may do what a racer may.
func (u *ui) startChat(c chat, name string, worktree bool) *racer {
	hooks := stateDir(u.home) // a chat has no .squeeze of its own to keep them in
	if worktree {
		hooks = filepath.Dir(worktreesDir(u.root))
	}
	if err := errors.Join(writeAgyHooks(hooks), writeOpencodePlugin(hooks)); err != nil {
		u.say("The agents' hooks: " + err.Error())
		hooks = ""
	}
	def, ok := chatDef(c, hooks, worktree)
	port := 0
	if worktree {
		port = u.freePort()
		def = withPort(def, port)
	}
	if !ok {
		u.say(c.agent + " cannot open an earlier conversation from here.")
		return nil
	}
	if !onPath(def.Bin) {
		u.say(c.agent + " is not installed")
		return nil
	}
	subs, err := os.MkdirTemp("", "squeeze-chat-")
	if err != nil {
		u.say(err.Error())
		return nil
	}
	r, err := startRacer(def, name, "", c.dir, "", subs, max(u.paneW, 20), max(u.paneH, 6), u.wake)
	if err != nil {
		u.say(c.agent + ": " + err.Error())
		return nil
	}
	r.task, r.job, r.chatID, r.port = c.title, -1, c.id, port
	r.setSession(c.id)
	r.asked.Store(true) // it waits for the user from the start: nothing was asked of it yet
	u.racersMu.Lock()
	u.racers = append(u.racers, r)
	u.racersMu.Unlock()
	return r
}

// newChat starts a fresh conversation with agent in the folder picked, or
// the workspace's own.
func (u *ui) newChat(agent string) {
	dir := u.dir
	if p := u.projects(); u.projSel > 0 && u.projSel <= len(p) {
		dir = p[u.projSel-1].dir
	}
	if dir == "" {
		dir = u.root
	}
	u.openChat(chat{agent: agent, dir: dir})
}

// titleOf looks r's conversation up among the chats.
func (u *ui) titleOf(r *racer) string {
	id := r.session()
	chats := loadChats(u.home)
	if i := slices.IndexFunc(chats, func(c chat) bool { return c.id == id }); id != "" && i >= 0 {
		return chats[i].title
	}
	return ""
}

// projects is the folders beside the chats.
func (u *ui) projects() []project {
	if u.projs == nil {
		u.projs = projects(u.home, u.chats)
	}
	return u.projs
}

// projW is the width of the folders' column.
const projW = 34

func (u *ui) drawChats(f *limoni.Frame) {
	a := f.Area()
	u.header(f)
	now := time.Now()
	if late := u.lateChats.Swap(nil); late != nil {
		u.chats, u.projs = openable(append(u.chats, *late...)), nil
	}
	u.drawProjects(f, limoni.NewRect(a.X, a.Y+1, projW, a.Height-2), now)
	x := a.X + projW
	border := yellow
	if u.inProj {
		border = dim
	}
	box := limoni.NewRect(x, a.Y+1, a.Width-x, a.Height-2)
	f.RenderWidget(&limoni.Block{Title: " Chats ", TitleStyle: startStyle, Borders: limoni.BorderAll,
		BorderSymbols: limoni.SymbolsRounded, BorderStyle: border}, box)
	ix, iw := box.X+2, box.Width-4
	shown := u.shownChats()
	find := "Find: " + u.chatFind + "▏"
	if u.chatFind == "" {
		find = "Find: type a word of the title, the folder or the agent"
	}
	f.RenderWidget(&limoni.Paragraph{Text: find, Style: dim}, limoni.NewRect(ix, box.Y+1, iw, 1))
	// The new chats, on the last row inside.
	bottom, bx := box.Y+box.Height-2, int(ix)
	for i, d := range startable() {
		b := btn{fmt.Sprintf("Alt+%d", i+1), "New " + d.Name, func() { u.newChat(d.Name) }}
		if bx+keyButtonWidth(b) > int(ix+iw) {
			break
		}
		u.keyButton(f, bx, bottom, b, nil)
		bx += keyButtonWidth(b) + 3
	}
	if u.resumable() {
		b := btn{"^R", "Last time: " + u.kept.describe(now), u.resume}
		if x := int(ix+iw) - keyButtonWidth(b); x > bx {
			u.keyButton(f, x, bottom, b, nil)
		}
	}
	top, rows := box.Y+3, int(box.Height)-6
	if len(shown) == 0 {
		f.RenderWidget(&limoni.Paragraph{Text: "No chat matches.", Style: dim}, limoni.NewRect(ix, top, iw, 1))
	}
	u.chatSel = min(u.chatSel, max(len(shown)-1, 0))
	first := max(0, u.chatSel-rows+1)
	for i := 0; i < rows && first+i < len(shown); i++ {
		c := shown[first+i]
		y := top + uint16(i)
		style := limoni.Style{}
		if first+i == u.chatSel && !u.inProj {
			style = picked
			f.RenderWidget(&limoni.Paragraph{Text: " ", Style: picked}, limoni.NewRect(ix, y, iw, 1))
		}
		color := limoni.Style{Fg: limoni.Hex("#888888")}
		if def, ok := chatDef(c, "", false); ok {
			color = limoni.Style{Fg: tone(def.Color), Bg: style.Bg}
		}
		folder := tilde(c.dir, u.home)
		if u.projSel > 0 { // said at the left already
			folder = ""
		}
		if slices.ContainsFunc(u.racers, func(r *racer) bool { return r.session() == c.id }) {
			folder = "● open"
		}
		fw := min(cell.StringWidth(folder), int(iw)/3)
		folder, _ = cell.Truncate(folder, fw)
		title, _ := cell.Truncate(strings.ReplaceAll(c.title, "\n", " "), max(int(iw)-18-fw, 1))
		f.RenderWidget(&limoni.Paragraph{Text: fmt.Sprintf("%-8s", c.agent), Style: color}, limoni.NewRect(ix, y, 8, 1))
		f.RenderWidget(&limoni.Paragraph{Text: fmt.Sprintf("%4s", ago(c.at, now)), Style: dim.Merge(limoni.Style{Bg: style.Bg})}, limoni.NewRect(ix+9, y, 4, 1))
		f.RenderWidget(&limoni.Paragraph{Text: title, Style: style}, limoni.NewRect(ix+15, y, uint16(max(int(iw)-16-fw, 1)), 1))
		f.RenderWidget(&limoni.Paragraph{Text: folder, Style: dim.Merge(limoni.Style{Bg: style.Bg})}, limoni.NewRect(ix+iw-uint16(fw), y, uint16(fw), 1))
		u.buttons = append(u.buttons, button{x: int(ix), y: int(y), w: int(iw), act: func() { u.openChat(c) }})
	}
	switch {
	case u.typedFolder() != "" && u.sp != nil:
		u.footer(f, "Enter opens "+u.chatFind+" as a workspace")
	case u.inProj:
		u.footer(f, "↑↓ pick a folder · Enter opens it as a workspace · → its chats · Esc back")
	default:
		u.footer(f, fmt.Sprintf("%d chats · type to find, or a folder's path · Enter opens one here · ← folders · Esc back", len(shown)))
	}
}

// startable is the agents a new chat can be had with: those installed.
// shortcut: PATH is searched on every frame of this screen; keep the list when that shows.
func startable() []agentDef { return installed() }

// drawProjects lists the folders: every one first, then the latest used,
// with how many chats each has and ● on those open as a workspace.
func (u *ui) drawProjects(f *limoni.Frame, box limoni.Rect, now time.Time) {
	border := dim
	if u.inProj {
		border = yellow
	}
	f.RenderWidget(&limoni.Block{Title: " Folders ", TitleStyle: yellow.Merge(bold), Borders: limoni.BorderAll,
		BorderSymbols: limoni.SymbolsRounded, BorderStyle: border}, box)
	list := u.projects()
	u.projSel = min(u.projSel, len(list))
	rows := int(box.Height) - 2
	first := max(0, u.projSel-rows+1)
	w := int(box.Width) - 4
	for i := 0; i < rows && first+i <= len(list); i++ {
		n := first + i
		y := box.Y + 1 + uint16(i)
		st := limoni.Style{}
		if n == u.projSel {
			st = picked
		}
		name, right := "Every folder", fmt.Sprint(len(u.chats))
		if n > 0 {
			p := list[n-1]
			name, right = tilde(p.dir, u.home), fmt.Sprintf("%d %4s", p.chats, ago(p.at, now))
			if len(p.kept.Nodes) > 0 {
				right = "↻ " + right // Ctrl+R there opens the last time
			}
			if u.sp != nil && slices.ContainsFunc(u.sp.list, func(o *ui) bool { return o.dir == p.dir }) {
				right = "● " + right
			}
		}
		rw := cell.StringWidth(right)
		name = keepEnd(name, w-rw-1)
		f.RenderWidget(&limoni.Paragraph{Text: name + strings.Repeat(" ", w-rw-cell.StringWidth(name)), Style: st}, limoni.NewRect(box.X+2, y, uint16(w-rw), 1))
		f.RenderWidget(&limoni.Paragraph{Text: right, Style: dim.Merge(st)}, limoni.NewRect(box.X+2+uint16(w-rw), y, uint16(rw), 1))
		u.buttons = append(u.buttons, button{x: int(box.X), y: int(y), w: int(box.Width), act: func() {
			if n > 0 && n == u.projSel && u.inProj { // a second click opens it
				u.openProject(list[n-1].dir)
				return
			}
			u.projSel, u.inProj, u.chatSel = n, true, 0
		}})
	}
}

func (u *ui) chatsMouse(m driver.MouseEvent) {
	switch m.Button {
	case driver.MouseScrollUp:
		u.chatSel = max(u.chatSel-3, 0)
	case driver.MouseScrollDown:
		u.chatSel = min(u.chatSel+3, max(len(u.shownChats())-1, 0))
	}
}

// keepEnd cuts a path to w columns from its start: its end says more.
func keepEnd(path string, w int) string {
	if cell.StringWidth(path) <= w {
		return path
	}
	r := []rune(path)
	for len(r) > 0 && cell.StringWidth(string(r)) > w-1 {
		r = r[1:]
	}
	return "…" + string(r)
}

// tilde writes dir with the home directory as ~.
func tilde(dir, home string) string {
	if home != "" && (dir == home || strings.HasPrefix(dir, home+"/")) {
		return "~" + dir[len(home):]
	}
	return dir
}

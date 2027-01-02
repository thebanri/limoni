package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

// codex and gemini tell squeeze their state and answers by means of their
// own, with no hooks of squeeze's: codex asks the user to review each hook
// before it runs, and gemini reads hooks from no file that squeeze may name
// (a system settings file must belong to root). Checked with codex 0.180.0
// and gemini 0.74.1.

// codexNotify is codex's notify setting for one run: a program it starts at
// the end of each turn, with the answer in a JSON argument, which is kept
// for squeeze as subCmd keeps a hook's input. It stands in for a notify of
// the user's own.
var codexNotify = func() string {
	script := `[ -n "$SQUEEZE_SUBS" ] && f=$(mktemp "$SQUEEZE_SUBS/h.XXXXXX") && printf '%s' "$1" > "$f" && printf '\033]9;` + subMark + `%s\007' "${f##*/}" > "$SQUEEZE_TTY"`
	b, _ := json.Marshal([]string{"sh", "-c", script, "sh"}) // a JSON array of strings is a TOML one
	return "notify=" + string(b)
}()

// codexState takes in codex's own word on its state, OSC 7501.
func (r *racer) codexState(text string) {
	switch state, _, _ := strings.Cut(strings.TrimPrefix(text, "state="), ":"); state {
	case "working":
		r.hooked.Store(true)
		r.working()
	case "blocked": // it asks for leave to do something
		r.hooked.Store(true)
		r.signal("codex needs you")
	case "done":
		r.hooked.Store(true)
		r.signal("codex has finished") // its answer comes by codexNotify
	case "idle":
		r.hooked.Store(true)
		if r.reopened && !r.took.Load() { // up, with no prompt of its own to follow
			r.finished.Store(true)
		}
	}
}

// codexTurn takes in the end of a codex turn. Codex also runs turns the
// user never sees, one to name the chat; only the user's leave a file.
func (r *racer) codexTurn(id, answer string) {
	home, _ := os.UserHomeDir()
	files, _ := filepath.Glob(filepath.Join(codexDir(home), "sessions", "*", "*", "*", "rollout-*-"+id+".jsonl"))
	if id == "" || strings.ContainsAny(id, `*?[\/`) || len(files) == 0 {
		return
	}
	if m, _ := codexMeta(files[0]); !m.user() {
		return
	}
	r.setSession(id)
	r.endTurn(answer)
	r.signal("codex has finished")
}

// codexDir is where codex keeps its sessions.
func codexDir(home string) string {
	if d := os.Getenv("CODEX_HOME"); d != "" {
		return d
	}
	return filepath.Join(home, ".codex")
}

// codexSession is the first line of a codex session's file.
type codexSession struct {
	ID     string          `json:"id"`
	Cwd    string          `json:"cwd"`
	Source json.RawMessage `json:"source"` // a name, or an object for a subagent's
}

// user reports whether the session is one the user held: not a subagent's,
// nor one of `codex exec`.
func (m codexSession) user() bool {
	return m.ID != "" && !bytes.HasPrefix(m.Source, []byte("{")) && string(m.Source) != `"exec"`
}

// codexMeta reads a session's first line, and gives the lines after it, as
// far as its start reaches.
func codexMeta(path string) (codexSession, []byte) {
	head := readHead(path, 256<<10) // the first line holds the whole system prompt
	first, rest, _ := bytes.Cut(head, []byte("\n"))
	var e struct{ Payload codexSession }
	_ = json.Unmarshal(first, &e)
	return e.Payload, rest
}

func readHead(path string, n int64) []byte {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	data, _ := io.ReadAll(io.LimitReader(f, n))
	return data
}

// codexChats lists codex's sessions, by the names it gave them, or else by
// the user's first message. A session with neither is left out.
func codexChats(dir string) []chat {
	names := map[string]string{}
	if f, err := os.Open(filepath.Join(dir, "session_index.jsonl")); err == nil {
		for sc := bufio.NewScanner(f); sc.Scan(); {
			var e struct {
				ID   string `json:"id"`
				Name string `json:"thread_name"`
			}
			if json.Unmarshal(sc.Bytes(), &e) == nil { // the latest name is the last
				names[e.ID] = e.Name
			}
		}
		f.Close()
	}
	files, _ := filepath.Glob(filepath.Join(dir, "sessions", "*", "*", "*", "rollout-*.jsonl"))
	var out []chat
	for _, path := range files {
		fi, err := os.Stat(path)
		if err != nil {
			continue
		}
		m, rest := codexMeta(path)
		c := chat{agent: "codex", file: path, id: m.ID, title: names[m.ID], dir: m.Cwd, at: fi.ModTime()}
		for line := range bytes.Lines(rest) {
			if c.title != "" {
				break
			}
			var e struct {
				Payload struct {
					Role    string
					Content []struct{ Text string }
				}
			}
			if json.Unmarshal(line, &e) == nil && e.Payload.Role == "user" && len(e.Payload.Content) > 0 {
				// What codex itself puts first is in tags, or AGENTS.md.
				if t := e.Payload.Content[0].Text; !strings.HasPrefix(t, "<") && !strings.HasPrefix(t, "# AGENTS.md") {
					c.title = t
				}
			}
		}
		if m.user() && c.title != "" && c.dir != "" {
			out = append(out, c)
		}
	}
	return out
}

// geminiTitle takes in gemini's window title, which starts with its state.
func (r *racer) geminiTitle(title string) {
	switch c, _ := utf8.DecodeRuneInString(title); c {
	case '✦', '⏲': // at work, and at work for long without a word
		r.hooked.Store(true)
		if r.geminiSince.IsZero() {
			r.geminiSince = time.Now()
		}
		r.working()
	case '◇':
		r.hooked.Store(true)
		switch {
		case !r.geminiSince.IsZero():
			home, _ := os.UserHomeDir()
			id, answer := geminiAnswer(home, r.dir, r.geminiSince.Add(-time.Second))
			r.geminiSince = time.Time{}
			r.setSession(id)
			r.endTurn(answer)
			r.signal("gemini has finished")
		case r.reopened && !r.took.Load():
			r.finished.Store(true)
		}
	}
}

// geminiDir is where gemini keeps its projects.
func geminiDir(home string) string {
	if d := os.Getenv("GEMINI_CLI_HOME"); d != "" {
		home = d
	}
	return filepath.Join(home, ".gemini", "tmp")
}

// geminiLine is a line of a gemini session's file: the session, a message,
// or a change to the session ($set).
type geminiLine struct {
	SessionID string          `json:"sessionId"`
	Kind      string          `json:"kind"`
	Type      string          `json:"type"`
	Time      time.Time       `json:"timestamp"`
	Content   json.RawMessage `json:"content"`
	Set       struct {
		Summary string `json:"summary"`
	} `json:"$set"`
}

// text is a message's text: a string, or parts with one each.
func (l geminiLine) text() string {
	var s string
	if json.Unmarshal(l.Content, &s) == nil {
		return s
	}
	var parts []struct{ Text string }
	_ = json.Unmarshal(l.Content, &parts)
	var b strings.Builder
	for _, p := range parts {
		b.WriteString(p.Text)
	}
	return b.String()
}

// geminiAnswer is what gemini said last in folder dir since then, and the
// session it said it in. The file's own time will not do: a gemini that
// starts writes to older sessions.
// shortcut: two geminis at work at once in one folder can take each other's
// answer; tell them apart when gemini puts its session's id where squeeze
// can see it. Racers have a folder each.
func geminiAnswer(home, dir string, since time.Time) (id, answer string) {
	latest := since
	for _, root := range geminiRoots(home) {
		if root.dir != dir {
			continue
		}
		for _, path := range root.sessions {
			if fi, err := os.Stat(path); err != nil || fi.ModTime().Before(since) {
				continue
			}
			for line := range bytes.Lines(tailLines(path)) {
				var l geminiLine
				if json.Unmarshal(line, &l) != nil || l.Time.Before(latest) {
					continue
				}
				if t := l.text(); l.Type == "gemini" && t != "" {
					var head geminiLine
					first, _, _ := bytes.Cut(readHead(path, 4<<10), []byte("\n"))
					_ = json.Unmarshal(first, &head)
					latest, id, answer = l.Time, head.SessionID, t
				}
			}
		}
	}
	return id, answer
}

// geminiRoot is a folder gemini has worked in, with its sessions' files.
type geminiRoot struct {
	dir      string
	sessions []string
}

// shortcut: gemini's older sessions, one .json object each, are not read;
// it has written .jsonl since 2026.
func geminiRoots(home string) []geminiRoot {
	roots, _ := filepath.Glob(filepath.Join(geminiDir(home), "*", ".project_root"))
	var out []geminiRoot
	for _, path := range roots {
		dir, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		files, _ := filepath.Glob(filepath.Join(filepath.Dir(path), "chats", "session-*.jsonl"))
		out = append(out, geminiRoot{strings.TrimSpace(string(dir)), files})
	}
	return out
}

// geminiChats lists gemini's sessions, by its summary or the user's first
// message. One in which the user said nothing is left out.
func geminiChats(home string) []chat {
	var out []chat
	for _, root := range geminiRoots(home) {
		for _, path := range root.sessions {
			fi, err := os.Stat(path)
			if err != nil {
				continue
			}
			c := chat{agent: "gemini", file: path, dir: root.dir, at: fi.ModTime()}
			first, main := "", false
			read := func(data []byte) {
				for line := range bytes.Lines(data) {
					var l geminiLine
					if json.Unmarshal(line, &l) != nil {
						continue
					}
					if l.SessionID != "" {
						c.id, main = l.SessionID, l.Kind == "main"
					}
					if t := l.text(); l.Type == "user" && first == "" && !strings.HasPrefix(t, "<session_context>") {
						first = t
					}
					if l.Set.Summary != "" {
						c.title = l.Set.Summary
					}
				}
			}
			read(readHead(path, 64<<10))
			if fi.Size() > 64<<10 {
				read(tailLines(path))
			}
			if c.title == "" {
				c.title = first
			}
			if main && first != "" && c.id != "" {
				out = append(out, c)
			}
		}
	}
	return out
}

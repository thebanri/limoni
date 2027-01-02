package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
)

// usage is what an agent has used, as far as its transcript tells: claude's
// does. Its subagents have transcripts of their own and are not in it.
type usage struct {
	path    string
	at      int64  // read up to here
	id      string // of the message counted last: it has a line for each of its parts
	last    int
	written int // tokens it wrote, in all
	context int // tokens it has read for its last answer
	window  int // how many it can, if it said
}

// read takes in what the transcript has gained.
func (s *usage) read() {
	f, err := os.Open(s.path)
	if err != nil {
		return
	}
	defer f.Close()
	if _, err := f.Seek(s.at, io.SeekStart); err != nil {
		return
	}
	in := bufio.NewReaderSize(f, 256<<10)
	for {
		line, err := in.ReadBytes('\n')
		if err != nil { // a line half written is read the next time
			return
		}
		s.at += int64(len(line))
		if !bytes.Contains(line, []byte(`"usage"`)) {
			continue
		}
		var e struct {
			Side    bool `json:"isSidechain"`
			Message struct {
				ID    string
				Usage struct {
					In     int `json:"input_tokens"`
					Made   int `json:"cache_creation_input_tokens"`
					Cached int `json:"cache_read_input_tokens"`
					Out    int `json:"output_tokens"`
				}
			}
		}
		if json.Unmarshal(line, &e) != nil || e.Side || e.Message.ID == "" {
			continue
		}
		if e.Message.ID == s.id {
			s.written -= s.last
		}
		n := e.Message.Usage
		s.id, s.last = e.Message.ID, n.Out
		s.written += n.Out
		s.context = n.In + n.Made + n.Cached + n.Out
	}
}

// transcript tells where r's agent writes down what it uses.
func (r *racer) transcript(path string, window int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if path != "" && strings.HasSuffix(path, ".jsonl") && path != r.used.path {
		r.used = usage{path: path, window: r.used.window}
	}
	if window > 0 {
		r.used.window = window
	}
}

// count brings r's usage up to date. Only watch calls it.
func (r *racer) count() {
	r.mu.Lock()
	s := r.used
	r.mu.Unlock()
	if s.path == "" || r.agent != "claude" {
		return
	}
	s.read()
	r.mu.Lock()
	if r.used.path == s.path {
		s.window = r.used.window
		r.used = s
	}
	r.mu.Unlock()
}

func (r *racer) usage() usage {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.used
}

// full is how much of its context is used, in percent, or 0 if not known.
func (s usage) full() int {
	if s.window == 0 {
		return 0
	}
	return s.context * 100 / s.window
}

func (s usage) String() string {
	if s.context == 0 {
		return ""
	}
	text := "context " + thousands(s.context)
	if s.window > 0 {
		text = fmt.Sprintf("context %d%%", s.full())
	}
	return text + " · " + thousands(s.written) + " written"
}

func thousands(n int) string {
	if n < 1000 {
		return fmt.Sprint(n)
	}
	return fmt.Sprintf("%dk", (n+500)/1000)
}

// spent reports whether r is past the project's limit, and tells the user
// once.
func (u *ui) spent(r *racer) bool {
	limit := u.proj().Tokens
	if limit == 0 || r.usage().written < limit*1000 {
		r.overSaid = false
		return false
	}
	if !r.overSaid {
		r.overSaid = true
		u.say(fmt.Sprintf("%s has written %s tokens, past the limit: nothing more is handed to it. F1 changes the limit.", r.name, thousands(r.usage().written)))
		u.notify("squeeze", r.name+" is past its token limit")
	}
	return true
}

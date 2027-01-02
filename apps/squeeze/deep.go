package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// The search box also looks through what was said in old chats. They run to
// hundreds of megabytes, so one goroutine reads them, the latest first, once
// the typing has paused, and stops at the next letter.

type deepFind struct {
	mu   sync.Mutex
	what string
	run  *atomic.Bool // false ends the search under way
	hits []deepHit
}

type deepHit struct {
	chat chat
	text string // what it says there
}

const maxDeep = 12

// look4 begins to look for what, unless it is what was looked for last.
func (u *ui) look4(what string) {
	d := &u.deep
	d.mu.Lock()
	defer d.mu.Unlock()
	if what == d.what {
		return
	}
	if d.run != nil {
		d.run.Store(false)
	}
	d.what, d.hits = what, nil
	if len([]rune(what)) < 3 || strings.HasPrefix(what, "theme") {
		return
	}
	on := &atomic.Bool{}
	on.Store(true)
	d.run = on
	chats := u.find.chats
	go func() {
		time.Sleep(300 * time.Millisecond)
		words := strings.Fields(strings.ToLower(what))
		n := 0
		for _, c := range chats {
			if !on.Load() || n == maxDeep {
				return
			}
			if text := saidIn(c.file, words, on); text != "" {
				n++
				d.mu.Lock()
				if on.Load() {
					d.hits = append(d.hits, deepHit{c, text})
				}
				d.mu.Unlock()
				u.wake()
			}
		}
	}()
}

func (u *ui) deepHits(what string) []deepHit {
	u.deep.mu.Lock()
	defer u.deep.mu.Unlock()
	if u.deep.what != what {
		return nil
	}
	return u.deep.hits[:len(u.deep.hits):len(u.deep.hits)]
}

// saidIn is the first thing said in a transcript that has all the words, cut
// to what stands around the first, or "".
func saidIn(path string, words []string, on *atomic.Bool) string {
	if path == "" {
		return ""
	}
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	in := bufio.NewReaderSize(f, 256<<10)
	for on.Load() {
		line, err := in.ReadBytes('\n')
		low := bytes.ToLower(line)
		has := len(line) > 0
		for _, w := range words { // most lines are passed over without being parsed
			has = has && bytes.Contains(low, []byte(w))
		}
		if has {
			var v any
			if json.Unmarshal(line, &v) == nil {
				if text := saidText(v, words); text != "" {
					return text
				}
			}
		}
		if err != nil {
			break
		}
	}
	return ""
}

// saidText finds a text with all the words in what was decoded: the values
// of "text", and of "content" where it is no list, are what was said.
func saidText(v any, words []string) string {
	switch v := v.(type) {
	case []any:
		for _, x := range v {
			if t := saidText(x, words); t != "" {
				return t
			}
		}
	case map[string]any:
		if v["type"] == "tool_result" {
			return ""
		}
		for _, key := range []string{"text", "content"} {
			if t, ok := v[key].(string); ok {
				if t = around(t, words); t != "" {
					return t
				}
			}
		}
		for _, key := range []string{"message", "payload", "content"} {
			if t := saidText(v[key], words); t != "" {
				return t
			}
		}
	}
	return ""
}

func around(text string, words []string) string {
	low := strings.ToLower(text)
	for _, w := range words {
		if !strings.Contains(low, w) {
			return ""
		}
	}
	at := strings.Index(low, words[0])
	if len(low) != len(text) { // the places differ where lower case is longer
		at = 0
	}
	from := max(at-30, 0)
	cut := strings.ToValidUTF8(text[from:min(at+160, len(text))], "")
	if from > 0 {
		cut = "…" + cut
	}
	return strings.Join(strings.Fields(plainText(cut)), " ")
}

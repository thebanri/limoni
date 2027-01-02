package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/thebanri/limoni"
	"github.com/thebanri/limoni/widgets"
)

// The folder of a new workspace: one that squeeze or an agent knows, one
// beside those, or any other, by its path.

// askSpace asks for the folder of a new workspace, and then for its name.
func (u *ui) askSpace() {
	known := u.knownFolders()
	u.entry = &entry{title: "New workspace: in which folder?", hint: "A word of its name, or a path: ~/Projects/…", blank: true, input: widgets.NewTextAreaState(),
		list: func(text string) []string { return folders(text, known, u.home) },
		done: func(dir string) {
			if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
				u.say("There is no folder " + tilde(dir, u.home) + ".")
				u.askSpace()
				return
			}
			u.entry = &entry{title: "New workspace in " + tilde(dir, u.home), hint: "Its name; empty: its folder's", blank: true, input: widgets.NewTextAreaState(),
				done: func(name string) {
					if err := u.sp.fresh(dir, spaceName(name)); err != nil {
						u.say(err.Error())
						return
					}
					u.spacesBack()
				}}
		}}
}

// knownFolders is this workspace's folder, those of the others, those with
// old chats, and then what is beside them.
func (u *ui) knownFolders() []string {
	dirs := []string{u.dir}
	for _, o := range u.sp.list {
		dirs = append(dirs, o.dir)
	}
	for _, k := range u.past {
		dirs = append(dirs, k.Dir)
	}
	for _, p := range projects(u.home, openable(loadChats(u.home))) {
		dirs = append(dirs, p.dir)
	}
	for _, d := range slices.Clone(dirs) {
		if up := filepath.Dir(d); up != u.home && up != "/" && up != os.TempDir() {
			dirs = append(dirs, within(up, "")...)
		}
	}
	dirs = append(dirs, within(u.home, "")...)
	seen := map[string]bool{}
	return slices.DeleteFunc(dirs, func(d string) bool {
		fi, err := os.Stat(d)
		gone := seen[d] || err != nil || !fi.IsDir()
		seen[d] = true
		return gone
	})
}

// within is the folders in dir whose names begin with start; the hidden ones
// only if it says so.
func within(dir, start string) (out []string) {
	all, _ := os.ReadDir(dir)
	for _, e := range all {
		if strings.HasPrefix(e.Name(), ".") && !strings.HasPrefix(start, ".") || !strings.HasPrefix(strings.ToLower(e.Name()), strings.ToLower(start)) {
			continue
		}
		path := filepath.Join(dir, e.Name())
		if fi, err := os.Stat(path); err == nil && fi.IsDir() { // a link to one too
			out = append(out, path)
		}
	}
	return out
}

// folders is what the text typed can mean: a path and what begins with it, or
// the known folders with every word of it.
func folders(text string, known []string, home string) []string {
	if path, ok := typedPath(text, home); ok {
		var out []string
		if fi, err := os.Stat(path); err == nil && fi.IsDir() {
			out = append(out, filepath.Clean(path))
		}
		if strings.HasSuffix(path, "/") {
			return append(out, within(path, "")...)
		}
		for _, d := range within(filepath.Dir(path), filepath.Base(path)) {
			if !slices.Contains(out, d) {
				out = append(out, d)
			}
		}
		return out
	}
	words := strings.Fields(strings.ToLower(text))
	return slices.DeleteFunc(slices.Clone(known), func(d string) bool {
		low := strings.ToLower(tilde(d, home))
		return slices.ContainsFunc(words, func(w string) bool { return !strings.Contains(low, w) })
	})
}

// typedPath reads text as a path from the root or from home.
func typedPath(text, home string) (string, bool) {
	switch {
	case text == "~":
		return home + "/", true
	case strings.HasPrefix(text, "~/"):
		return home + text[1:], true
	}
	return text, strings.HasPrefix(text, "/")
}

// inGit reports whether dir is in a git repository: agents can only race in
// one.
func inGit(dir string) bool {
	for {
		if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
			return true
		}
		up := filepath.Dir(dir)
		if up == dir {
			return false
		}
		dir = up
	}
}

// listKey is a key in an entry with a list to pick from. It reports whether
// it took it.
func (u *ui) listKey(k limoni.KeyEvent, plain bool) bool {
	e := u.entry
	text := strings.TrimSpace(e.input.Value())
	all := e.list(text)
	e.at = max(min(e.at, len(all)-1), 0)
	switch {
	case k.Type == limoni.KeyUp:
		e.at = max(e.at-1, 0)
	case k.Type == limoni.KeyDown:
		e.at = max(min(e.at+1, len(all)-1), 0)
	case k.Type == limoni.KeyPageUp:
		e.at = max(e.at-8, 0)
	case k.Type == limoni.KeyPageDown:
		e.at = max(min(e.at+8, len(all)-1), 0)
	case k.Type == limoni.KeyTab && len(all) > 0: // into it
		e.input.SetValue(tilde(all[e.at], u.home) + "/")
		e.at = 0
	case k.Type == limoni.KeyEnter && plain:
		if len(all) > 0 {
			u.takeRow(all[e.at])
		} else {
			u.say("No folder like that. A path begins with / or ~/")
		}
	default:
		return false
	}
	return true
}

func (u *ui) takeRow(row string) {
	e := u.entry
	u.entry = nil
	e.done(row)
}

// drawList shows what an entry has to pick from, in box.
func (u *ui) drawList(f *limoni.Frame, box limoni.Rect) {
	e := u.entry
	all := e.list(strings.TrimSpace(e.input.Value()))
	e.at = max(min(e.at, len(all)-1), 0)
	if len(all) == 0 {
		drawSpans(f, box.X, box.Y, box.Width, limoni.Style{}, []span{{"No folder like that. A path begins with / or ~/", soft}})
	}
	first := max(0, e.at-int(box.Height)+1)
	for i := 0; i < int(box.Height) && first+i < len(all); i++ {
		dir, y, st := all[first+i], box.Y+uint16(i), limoni.Style{}
		if first+i == e.at {
			st = picked
			f.RenderWidget(&limoni.Paragraph{Text: strings.Repeat(" ", int(box.Width)), Style: st}, limoni.NewRect(box.X, y, box.Width, 1))
		}
		spans := []span{{" " + filepath.Base(dir), bold}, {"  " + tilde(dir, u.home), soft}}
		if !inGit(dir) {
			spans = append(spans, span{"  not a git repository: chats only", dim})
		}
		drawSpans(f, box.X, y, box.Width, st, spans)
		u.buttons = append(u.buttons, button{x: int(box.X), y: int(y), w: int(box.Width), act: func() {
			if u.confirm == "" && u.entry == e {
				u.takeRow(dir)
			}
		}})
	}
}

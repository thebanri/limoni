package main

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/thebanri/limoni"
	"github.com/thebanri/limoni/core/cell"
	"github.com/thebanri/limoni/core/driver"
	"github.com/thebanri/limoni/widgets"
)

// The search box (F4): agents, what can be done, workspaces and old chats in
// one list, over whichever screen is up. What was typed into an agent before
// it opened goes on once it is shut.

// finder is the search box while it is open.
type finder struct {
	in    *widgets.TextAreaState
	sel   int
	chats []chat
	past  []saved
}

// found is a line of its list.
type found struct {
	kind, icon string
	ic         limoni.Style
	name, note string
	key        string // the key that does the same without it
	act        func()
	id         string // a chat's
	theme      *theme // shown while it is picked
}

func (u *ui) openFind() {
	u.find = &finder{in: widgets.NewTextAreaState(), chats: loadChats(u.home), past: allSaved(u.home)}
	slices.SortFunc(u.find.past, func(a, b saved) int { return b.At.Compare(a.At) })
}

// finds is what matches every word typed, by kind.
func (u *ui) finds(now time.Time) []found {
	typed := strings.Join(strings.Fields(u.find.in.Value()), " ")
	words := strings.Fields(strings.ToLower(typed))
	var out []found
	add := func(limit int, all []found) {
		for _, x := range all {
			hay := strings.ToLower(x.kind + " " + x.name + " " + x.note)
			if limit > 0 && !slices.ContainsFunc(words, func(w string) bool { return !strings.Contains(hay, w) }) {
				out, limit = append(out, x), limit-1
			}
		}
	}
	var agents []found
	for i, r := range u.racers {
		mark, st := "●", limoni.Style{Fg: tone(r.color)}
		if u.bin(r, now) == 0 {
			mark, st = "◐", yellow
		}
		agents = append(agents, found{kind: "Agents", icon: mark, ic: st, name: r.name, note: u.tells(r, now), act: func() { u.sel = i; u.openNode() }})
	}
	add(len(agents), agents)
	act := func(name, note, key string, do func()) found {
		return found{kind: "Do", icon: "▸", ic: dim, name: name, note: note, key: key, act: do}
	}
	var can []found
	if len(u.racers) > 0 {
		can = append(can, act("Inbox", "who waits for you, and the commands they want run", "F3", u.openInbox),
			act("Board", "link agents, so that one gets the other's answers", "F7", u.openBoard))
		if u.root != "" {
			can = append(can, act("New job", "another task, or more agents on this one", "F8", u.newJob),
				act("Compare", "what each agent changed", "F9", u.compare),
				act("Merge "+u.racers[u.sel].name, "its changes into your files", "", func() { u.compare(); u.askMerge() }))
		}
		can = append(can, act("Close "+u.racers[u.sel].name, "it stops; its conversation stays", "", func() { u.ask("close") }))
	}
	if u.sp != nil {
		can = append(can, act("Workspaces", "all of them, and new ones", "F5", u.openSpaces),
			act("New workspace", "in any folder", "", func() { u.openSpaces(); u.askSpace() }))
	}
	can = append(can, act("Chats", "every old conversation", "F6", u.openChats),
		act("Settings", "checks, plans, worktrees, notifications, the background", "F1", u.openSettings), act("Keys", "every one of them", "?", u.openKeys),
		act("Theme", "squeeze's colours; now "+chosenTheme.name, "", u.openThemes), act("Quit", "stops every agent", "", u.askQuit))
	add(len(can), can)
	if len(typed) > 2 { // not before they are asked for
		var looks []found
		for _, t := range allThemes() {
			ic := limoni.Style{Fg: mix(t.panel, t.soft, 0.5)}
			looks = append(looks, found{kind: "Themes", icon: "●", ic: ic, name: t.name, note: t.about, act: func() { u.setTheme(t) }, theme: &t})
		}
		add(len(looks), looks)
	}
	few := 3
	if len(words) > 0 {
		few = 8
	}
	if u.sp != nil {
		var spaces []found
		for _, k := range u.find.past {
			made := ""
			for _, s := range k.makeup() {
				made += s.text
			}
			note := made + " · " + ago(k.At, now) + " ago"
			if u.sp.byID(k.ID) >= 0 {
				note = made + " · open"
			}
			spaces = append(spaces, found{kind: "Workspaces", icon: "▣", ic: dim, name: k.label(u.home), note: note, act: func() { u.openSaved(k) }})
		}
		add(few, spaces)
	}
	var chats []found
	for _, c := range u.find.chats {
		chats = append(chats, found{kind: "Old chats", icon: "○", ic: agentColor(c.agent), name: oneLine(c.title),
			note: c.agent + " · " + tilde(c.dir, u.home) + " · " + ago(c.at, now), act: func() { u.openChat(c) }, id: c.id})
	}
	add(few, chats)
	u.look4(typed)
	for _, h := range u.deepHits(typed) {
		if !slices.ContainsFunc(out, func(x found) bool { return x.kind == "Old chats" && x.id == h.chat.id }) {
			out = append(out, found{kind: "Said in old chats", icon: "○", ic: agentColor(h.chat.agent), name: h.text,
				note: oneLine(h.chat.title) + " · " + ago(h.chat.at, now), act: func() { u.openChat(h.chat) }})
		}
	}
	if typed != "" && u.root != "" && len(u.racers) > 0 {
		out = append(out, found{kind: "Start", icon: "+", ic: yellow, name: "New job: " + typed, act: func() { u.newJob(); u.input.SetValue(typed) }})
	}
	return out
}

// openSaved shows workspace k, opening it if need be.
func (u *ui) openSaved(k saved) {
	if err := u.sp.reopen(k); err != nil {
		u.say(err.Error())
		return
	}
	if o := u.sp.list[u.sp.cur]; o.mode == spacesMode {
		o.spacesBack()
	}
}

func (u *ui) findKey(k limoni.KeyEvent, plain bool) {
	all := u.finds(time.Now())
	last := max(len(all)-1, 0)
	switch {
	case k.Type == limoni.KeyEsc || k.Type == limoni.KeyF4:
		u.find = nil
	case k.Type == limoni.KeyUp:
		u.find.sel = max(u.find.sel-1, 0)
	case k.Type == limoni.KeyDown:
		u.find.sel = min(u.find.sel+1, last)
	case k.Type == limoni.KeyPageUp:
		u.find.sel = max(u.find.sel-8, 0)
	case k.Type == limoni.KeyPageDown:
		u.find.sel = min(u.find.sel+8, last)
	case k.Type == limoni.KeyEnter:
		if plain && len(all) > 0 {
			u.choose(all[min(u.find.sel, last)])
		}
	default:
		if editKey(u.find.in, k) {
			u.find.sel = 0
		}
	}
}

func (u *ui) choose(x found) {
	u.find = nil
	x.act()
}

func (u *ui) findMouse(m driver.MouseEvent) {
	switch {
	case m.Button == driver.MouseScrollUp:
		u.findKey(limoni.KeyEvent{Type: limoni.KeyUp}, true)
	case m.Button == driver.MouseScrollDown:
		u.findKey(limoni.KeyEvent{Type: limoni.KeyDown}, true)
	case m.Button == driver.MouseLeft && !m.Drag: // beside it: on it, a button took the click
		u.find = nil
	}
}

var findBg limoni.Color

func (u *ui) drawFind(f *limoni.Frame) {
	a, now := f.Area(), time.Now()
	u.buttons = u.buttons[:0] // only what is in it can be clicked
	f.RenderWidget(dimmer{}, a)
	w, h := min(a.Width-4, 92), min(a.Height-2, 28)
	box := limoni.NewRect(a.X+(a.Width-w)/2, a.Y+(a.Height-h)/3+1, w, h)
	f.RenderWidget(sheet{findBg}, box)
	u.buttons = append(u.buttons, button{x: int(box.X), y: int(box.Y), w: int(w), h: int(h), act: func() {}})
	x, tw := box.X+2, w-4
	f.RenderWidget(&limoni.Paragraph{Text: "❯", Style: yellow.Merge(bold)}, limoni.NewRect(x, box.Y+1, 1, 1))
	f.RenderWidget(&widgets.TextArea{ID: "find", State: u.find.in, Focused: true, Placeholder: "An agent, a command, a workspace, an old chat…"},
		limoni.NewRect(x+2, box.Y+1, tw-2, 1))
	f.RenderWidget(&limoni.Paragraph{Text: strings.Repeat("─", int(w)), Style: dim}, limoni.NewRect(box.X, box.Y+2, w, 1))

	all := u.finds(now)
	u.find.sel = max(min(u.find.sel, len(all)-1), 0)
	type rowOf struct{ at int } // -1 a blank, -2-i the heading above item i
	var rows []rowOf
	at := 0
	for i, it := range all {
		if i == 0 || it.kind != all[i-1].kind {
			if i > 0 {
				rows = append(rows, rowOf{-1})
			}
			rows = append(rows, rowOf{-2 - i})
		}
		if i == u.find.sel {
			at = len(rows)
		}
		rows = append(rows, rowOf{i})
	}
	top, room := box.Y+3, int(h)-5
	first := max(0, min(at-room+2, len(rows)-room))
	if len(all) == 0 {
		f.RenderWidget(&limoni.Paragraph{Text: "Nothing has all of that in it.", Style: dim}, limoni.NewRect(x, top+1, tw, 1))
	}
	words := strings.Fields(strings.ToLower(u.find.in.Value()))
	for j := 0; j < room && first+j < len(rows); j++ {
		y, at := top+uint16(j), rows[first+j].at
		if at == -1 {
			continue
		}
		if at < 0 {
			f.RenderWidget(&limoni.Paragraph{Text: all[-2-at].kind, Style: dim}, limoni.NewRect(x, y, tw, 1))
			continue
		}
		it, st := all[at], limoni.Style{Bg: findBg}
		if at == u.find.sel {
			st.Bg = picked.Bg
			f.RenderWidget(&limoni.Paragraph{Text: strings.Repeat(" ", int(w)-2), Style: st}, limoni.NewRect(box.X+1, y, w-2, 1))
		}
		kw := uint16(cell.StringWidth(it.key))
		name := cutTo(it.name, int(tw)*3/5)
		drawSpans(f, x, y, tw-kw-1, st, slices.Concat([]span{{it.icon + "  ", it.ic}}, lit(name, words, bold), []span{{"  ", dim}}, lit(it.note, words, dim)))
		f.RenderWidget(&limoni.Paragraph{Text: it.key, Style: dim.Merge(st)}, limoni.NewRect(x+tw-kw, y, kw, 1))
		u.buttons = append([]button{{x: int(box.X), y: int(y), w: int(w), act: func() { u.choose(it) }}}, u.buttons...)
	}
	drawSpans(f, x, box.Y+h-1, tw, limoni.Style{}, []span{{fmt.Sprintf("↑↓ pick · Enter opens · Esc closes · %d found", len(all)), dim}})
	f.RenderWidget(ground{findBg}, box)
}

// lit is text in st, with the words found in it lit up.
func lit(text string, words []string, st limoni.Style) []span {
	low := strings.ToLower(text)
	if len(low) != len(text) { // İ is longer in lower case: the places would not fit
		return []span{{text, st}}
	}
	var out []span
	for text != "" {
		at, n := len(text), 0
		for _, w := range words {
			if i := strings.Index(low, w); i >= 0 && i < at {
				at, n = i, len(w)
			}
		}
		if at > 0 {
			out = append(out, span{text[:at], st})
		}
		if n > 0 {
			out = append(out, span{text[at : at+n], yellow.Merge(bold)})
		}
		text, low = text[at+n:], low[at+n:]
	}
	return out
}

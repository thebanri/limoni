package main

import (
	"slices"
	"strings"

	"github.com/thebanri/limoni"
	"github.com/thebanri/limoni/core/buffer"
	"github.com/thebanri/limoni/core/cell"
	"github.com/thebanri/limoni/widgets"
)

// More of the compare screen: files marked to be merged alone, another
// agent's version beside this one's, notes on a line.

func (u *ui) mark(r *racer, path string) {
	if u.marks == nil {
		u.marks = map[*racer]map[string]bool{}
	}
	if u.marks[r] == nil {
		u.marks[r] = map[string]bool{}
	}
	if u.marks[r][path] {
		delete(u.marks[r], path)
	} else {
		u.marks[r][path] = true
	}
}

// markedFiles is the files of r's marked and still changed; none is all.
func (u *ui) markedFiles(r *racer) []string {
	files, _, _ := r.changes()
	var out []string
	for _, f := range files {
		if u.marks[r][f.Path] {
			out = append(out, f.Path)
		}
	}
	return out
}

// nextBeside shows the next other agent's diff beside this one's, or none.
func (u *ui) nextBeside() {
	at := slices.Index(u.racers, u.beside)
	for at++; at < len(u.racers); at++ {
		if r := u.racers[at]; r != u.racers[u.sel] && r.job >= 0 {
			u.beside, u.diffFor = r, ""
			return
		}
	}
	if u.beside == nil {
		u.say("There is no other agent with a worktree to compare it with.")
	}
	u.beside, u.diffFor = nil, ""
}

const splitMin = 44 // columns of a diff, or of an agent, beside another

// drawDiffs draws r's diff of fc, and the other agent's of the same file.
func (u *ui) drawDiffs(f *limoni.Frame, r *racer, fc fileChange, box limoni.Rect) {
	o := u.beside
	if o == r || !slices.Contains(u.racers, o) || box.Width < 2*splitMin {
		o = nil
	}
	key := r.name + "\x00" + fc.Path
	if o != nil {
		key += "\x00" + o.name
	}
	if key != u.diffFor {
		of := func(r *racer) *widgets.DiffViewState {
			before, after := versions(r.dir, u.baseOf(r), fc.Path)
			return widgets.NewDiffViewState(before, after, widgets.LanguageForFile(fc.Path), 3)
		}
		u.diff, u.other, u.diffFor = of(r), nil, key
		if o != nil {
			u.other = of(o)
		}
	}
	if o != nil {
		half := limoni.NewRect(box.X+box.Width-box.Width/2+1, box.Y, box.Width/2-1, box.Height)
		box.Width -= half.Width + 1
		for i, who := range []*racer{r, o} {
			at := []limoni.Rect{box, half}[i]
			drawSpans(f, at.X, at.Y, at.Width, limoni.Style{}, []span{{who.name, limoni.Style{Fg: tone(who.color), Modifier: limoni.ModifierBold}}})
		}
		u.other.Offset = u.diff.Offset
		f.RenderWidget(diffView("diff2", u.other), limoni.NewRect(half.X, half.Y+1, half.Width, half.Height-1))
		box = limoni.NewRect(box.X, box.Y+1, box.Width, box.Height-1)
	}
	u.diffBox = box
	f.RenderWidget(diffView("diff", u.diff), box)
	if u.noteAt >= int(box.Y) && u.noteAt < int(box.Y+box.Height) {
		var line string
		f.RenderWidget(rowText{&line}, limoni.NewRect(box.X, uint16(u.noteAt), box.Width, 1))
		u.askNote(strings.TrimSpace(line))
	}
	u.noteAt = -1
}

func diffView(id string, s *widgets.DiffViewState) widgets.DiffView {
	d := widgets.DiffView{ID: id, State: s}
	if light {
		d.Theme = &lightCode
		d.AddedStyle, d.RemovedStyle = limoni.Style{Bg: limoni.Hex("#D5EBD3")}, limoni.Style{Bg: limoni.Hex("#F3D6D4")}
	}
	return d
}

// rowText reads what has been drawn in its area.
type rowText struct{ to *string }

func (t rowText) Draw(ctx cell.Context, buf *buffer.Buffer) {
	var b strings.Builder
	for x := ctx.Area.X; x < ctx.Area.X+ctx.Area.Width; x++ {
		if c := buf.Get(x, ctx.Area.Y); c != nil {
			b.WriteRune(c.Content)
		}
	}
	*t.to = b.String()
}

func (rowText) SizeHint(m cell.Rect) (uint16, uint16) { return m.Width, 1 }

// askNote asks for a note on the file shown, or a line of its diff, for the
// agent who wrote it.
func (u *ui) askNote(line string) {
	r, path := u.racers[u.sel], u.files[min(u.fileSel, len(u.files)-1)].Path
	title := "A note to " + r.name + " on " + path
	about := "About " + path
	if line != "" {
		title += " · " + line
		about += ", where the diff says:\n    " + line
	}
	u.ask1(title, "What should change here?", "", func(text string) {
		if text != "" {
			u.tell(r, about+"\n\n"+text)
			u.say(r.name + " gets the note.")
		}
	})
}

func inside(box limoni.Rect, x, y int) bool {
	return x >= int(box.X) && x < int(box.X+box.Width) && y >= int(box.Y) && y < int(box.Y+box.Height)
}

// ── two agents at once ─────────────────────────────────────────────────

// splits reports whether two agents are shown, each half as wide.
func (u *ui) splits() bool {
	return u.split && len(u.racers) > 1 && (u.fullW+2)/2-2 >= splitMin
}

// beside2 is the one shown beside the one picked.
func (u *ui) beside2() *racer {
	if u.second == nil || u.second == u.racers[u.sel] || !slices.Contains(u.racers, u.second) {
		u.second = u.racers[(u.sel+1)%len(u.racers)]
	}
	return u.second
}

// drawTeams is the setup screen's line on how the agents work together.
func (u *ui) drawTeams(f *limoni.Frame, x, y, w uint16, about bool) {
	all, at := u.teams(), min(u.teamAt, len(u.teams())-1)
	drawSpans(f, x, y, 11, limoni.Style{}, []span{{"Together", bold}})
	cx, end := x+11, x+w
	for i, t := range all {
		n := uint16(cell.StringWidth(t.Name)) + 2
		if cx+n > end {
			break
		}
		st := limoni.Style{}
		if i == at {
			st = startStyle
		}
		f.RenderWidget(&limoni.Paragraph{Text: " " + t.Name + " ", Style: st}, limoni.NewRect(cx, y, n, 1))
		u.buttons = append(u.buttons, button{x: int(cx), y: int(y), w: int(n), act: func() { u.nextTeam(i - u.teamAt) }})
		cx += n + 1
	}
	if cx+12 < end {
		keys := []span{{"Tab", yellow}, {" the next", soft}}
		if t := all[at]; len(t.Links) > 0 && len(t.Agents) == 0 {
			keys = append(keys, span{"   ^L", yellow}, span{" who is first", soft})
			u.buttons = append(u.buttons, button{x: int(cx) + 1 + 15, y: int(y), w: 15, act: func() { u.first++ }})
		}
		drawSpans(f, cx+1, y, end-cx-1, limoni.Style{}, keys)
	}
	if !about {
		return
	}
	t := all[at]
	picked := u.pickedAgents()
	what := t.what
	if who := t.roles(picked); who != "" {
		what = who
		if t.what != "" {
			what += " · " + t.what
		}
	}
	if len(t.Links) > 0 && len(picked) < 2 {
		what = "needs two agents or more · " + t.what
	}
	drawSpans(f, x, y+1, w, limoni.Style{}, []span{{what, soft}})
}

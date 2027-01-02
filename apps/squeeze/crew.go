package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/thebanri/limoni"
)

// Agents that work on one job together. A team is who and how: each alone (a
// race), a writer with reviewers, a line, or a lead that splits the job,
// gives the parts out, and gets the answers and the work back.

// team is how the agents picked work together.
type team struct {
	Name   string      `json:"name"`
	Agents []string    `json:"agents,omitempty"` // of one the user kept; else those picked
	Links  []savedLink `json:"links,omitempty"`
	lead   bool
	what   string
}

// The kinds of link a lead has: its parts go one way, the answers the other.
const (
	partLink   = "part"
	reportLink = "report"
)

// maxRounds is how often a lead may give out parts before the user is asked.
const maxRounds = 8

// builtinTeams is what n agents can be without a team of the user's.
func builtinTeams(n int) []team {
	lead := team{Name: "Lead", lead: true, what: "the first splits the job, gives the parts out, and puts the work together"}
	pair := team{Name: "Review", what: "the first writes, the others review, until nothing is wrong"}
	line := team{Name: "Line", what: "the first writes, the next reviews, the last tests; each goes on from the work before"}
	for i := 1; i < n; i++ {
		lead.Links = append(lead.Links, savedLink{From: 0, To: i, Kind: partLink}, savedLink{From: i, To: 0, Kind: reportLink})
		pair.Links = append(pair.Links,
			savedLink{From: 0, To: i, Files: true, Say: "Review the work, which is in your folder now: read it, run it, and list what is wrong or missing. Do not change the files."},
			savedLink{From: i, To: 0, Say: "Settle what this review found, or say why not."})
		say := "Review the work, which is in your folder now, and fix what is wrong."
		if i == n-1 && i > 1 {
			say = "Test the work, which is in your folder now: write the tests it lacks, run all of them, and fix what fails."
		}
		line.Links = append(line.Links, savedLink{From: i - 1, To: i, Files: true, Say: say})
	}
	return []team{{Name: "Race", what: "each does the whole job alone; you keep the best"}, lead, pair, line}
}

// teams is what the setup screen offers.
func (u *ui) teams() []team {
	return append(builtinTeams(max(len(u.pickedAgents()), 2)), u.cfg.Teams...)
}

func (u *ui) team() team {
	all := u.teams()
	return all[min(u.teamAt, len(all)-1)]
}

// nextTeam picks another, and the agents of one the user kept.
func (u *ui) nextTeam(d int) {
	n := len(u.teams())
	u.teamAt = (u.teamAt + d + n) % n
	if t := u.team(); len(t.Agents) > 0 {
		for i, a := range u.choices() {
			u.chosen[i] = 0
			for _, name := range t.Agents {
				if name == a.Name {
					u.chosen[i]++
				}
			}
		}
	}
}

// pickedAgents is the agents picked on the setup screen, the one who starts
// first.
func (u *ui) pickedAgents() []agentDef {
	var out []agentDef
	for i, a := range u.choices() {
		for range u.chosen[i] {
			out = append(out, a)
		}
	}
	if all := u.cfg.Teams; u.teamAt >= 4 && u.teamAt-4 < len(all) && len(all[u.teamAt-4].Agents) == len(out) { // in the order it was kept
		for i, name := range all[u.teamAt-4].Agents {
			at := slices.IndexFunc(out[i:], func(d agentDef) bool { return d.Name == name })
			if at < 0 {
				return out
			}
			out[i], out[i+at] = out[i+at], out[i]
		}
		return out
	}
	if len(out) > 1 {
		k := u.first % len(out)
		out = slices.Concat(out[k:], out[:k])
	}
	return out
}

// about is who a team is, for the settings.
func (t team) about() string {
	return fmt.Sprintf("%s · %d links", strings.Join(t.Agents, ", "), len(t.Links))
}

// roles says who does what, for the setup screen.
func (t team) roles(picked []agentDef) string {
	names := make([]string, len(picked))
	for i, d := range picked {
		names[i] = d.Name
	}
	switch {
	case len(names) < 2 || t.Name == "Race" && len(t.Agents) == 0:
		return ""
	case t.lead:
		return names[0] + " leads " + strings.Join(names[1:], ", ")
	case len(t.Agents) == 0 && t.Name == "Review":
		return names[0] + " ⇄ " + strings.Join(names[1:], ", ")
	}
	return strings.Join(names, " → ")
}

// starts reports whether agent i of the team's n gets the job at the start; the
// rest wait for what the others hand them.
func (t team) starts(i, n int) bool {
	into := map[int]bool{}
	for _, l := range t.Links {
		if l.Kind != reportLink {
			into[l.To] = true
		}
	}
	return !into[i] || i == 0 && len(into) == n // in a ring the first begins
}

// startTeam starts the agents on job, linked as t says.
func (u *ui) startTeam(t team, defs []agentDef, job int) {
	names, taken := make([]string, len(defs)), u.worktreesInUse()
	for i, d := range defs {
		names[i] = u.freeName(d.Name, taken...)
		taken = append(taken, names[i])
	}
	rs := make([]*racer, len(defs))
	var workers []string
	for _, l := range t.Links {
		if l.Kind == partLink && l.To < len(names) {
			workers = append(workers, names[l.To])
		}
	}
	for i, d := range defs {
		task := ""
		if t.starts(i, len(defs)) {
			task = u.jobs[job]
		}
		if leads := slices.ContainsFunc(t.Links, func(l savedLink) bool { return l.Kind == partLink && l.From == i }); leads {
			task = leadPrompt(u.jobs[job], workers)
		}
		if at := u.launch(d, names[i], job, task); at >= 0 {
			rs[i] = u.racers[at]
		}
	}
	u.linkUp(t.Links, rs)
	if at := slices.Index(u.racers, rs[0]); at >= 0 {
		u.sel, u.viewR = at, nil
	}
}

// linkUp makes links between rs, by their places in it.
func (u *ui) linkUp(links []savedLink, rs []*racer) {
	for _, l := range links {
		if l.From < 0 || l.To < 0 || l.From >= len(rs) || l.To >= len(rs) || rs[l.From] == nil || rs[l.To] == nil {
			continue
		}
		u.links = append(u.links, &link{from: rs[l.From], to: rs[l.To], say: l.Say, trusted: l.Trusted, files: l.Files, passing: l.Passing, kind: l.Kind})
		if l.Kind == partLink && rs[l.From].crew == nil {
			rs[l.From].crew = &crew{out: map[*racer]string{}}
		}
	}
}

// keepTeam keeps the agents on the board, and how they are linked, as a team.
func (u *ui) keepTeam() {
	if len(u.links) == 0 {
		u.say("Link agents first: a team is who works with whom.")
		return
	}
	s := u.snapshot()
	u.ask1("Keep these agents and their links as a team", "Its name", "", func(name string) {
		if name == "" {
			return
		}
		t := team{Name: cutTo(name, 24), Links: s.Links}
		for _, n := range s.Nodes {
			t.Agents = append(t.Agents, n.Agent)
		}
		u.cfg.Teams = append(slices.DeleteFunc(u.cfg.Teams, func(o team) bool { return o.Name == t.Name }), t)
		u.keepConfig()
		u.say(t.Name + " is with the teams now, when you start a job.")
	})
}

// ── a lead and its agents ─────────────────────────────────────────────

// crew is what a lead has under way.
// shortcut: a round cut short by quitting is not taken up again; store it if the background is not enough.
type crew struct {
	rounds int
	agreed bool              // the user has let a plan through
	plan   []part            // waits for the user
	out    map[*racer]string // who has not answered yet, and its part
	said   []report
	busy   bool // its work is being merged
}

type part struct {
	to   *racer
	text string
}

type report struct {
	part
	answer, check, work string
}

// leadPrompt is the job for a lead: what it has, and how it gives work out.
func leadPrompt(job string, workers []string) string {
	return job + "\n\n(You lead this job. These agents work for you, each in its own copy of the repository: " + strings.Join(workers, ", ") + ".\n" +
		"Look into the job first, then split it. To give parts out, end your answer with one block like this, a part for each agent you want to use:\n\n" +
		"```squeeze\n" + workers[0] + ": what it should do, in full, on as many lines as it takes\n```\n\n" +
		"An agent knows nothing but what its part says: name the files, and what done means. They work at the same time, so give them parts that do not touch the same files. " +
		"They start from your copy as it is when you stop. When all have answered, their changes are merged into your copy and you are told what each said. " +
		"Check it, then give out the next parts the same way, or do what is small yourself. Once the whole job is done and checked, end with a line that says only DONE.)"
}

// planIn is the parts a lead's answer gives out, and whether it gave any.
func planIn(answer string, workers []*racer) (plan []part, asked bool) {
	lines := strings.Split(answer, "\n")
	from, to := -1, len(lines)
	for i, l := range lines {
		if strings.HasPrefix(strings.TrimSpace(l), "```squeeze") {
			from = i + 1
		}
	}
	if from < 0 {
		return nil, false
	}
	for i := len(lines) - 1; i >= from; i-- { // the last fence: a part can hold code of its own
		if strings.TrimSpace(lines[i]) == "```" {
			to = i
			break
		}
	}
	for _, l := range lines[from:to] {
		name, rest, ok := strings.Cut(l, ":")
		name = strings.Trim(strings.TrimLeft(name, "-* \t"), "*`@ \t")
		at := -1
		if ok {
			at = slices.IndexFunc(workers, func(r *racer) bool { return strings.EqualFold(r.name, name) })
		}
		if at >= 0 {
			plan = append(plan, part{workers[at], strings.TrimLeft(rest, "* ")})
		} else if len(plan) > 0 {
			plan[len(plan)-1].text += "\n" + l
		}
	}
	var out []part
	for _, p := range plan { // two parts for one agent are one
		p.text = strings.TrimSpace(plainText(p.text))
		if at := slices.IndexFunc(out, func(o part) bool { return o.to == p.to }); at >= 0 {
			out[at].text += "\n\n" + p.text
		} else if p.text != "" {
			out = append(out, p)
		}
	}
	return out, true
}

func (u *ui) workers(lead *racer) (out []*racer) {
	for _, l := range u.links {
		if l.kind == partLink && l.from == lead {
			out = append(out, l.to)
		}
	}
	return out
}

func (u *ui) linkOf(from, to *racer, kind string) *link {
	if i := slices.IndexFunc(u.links, func(l *link) bool { return l.from == from && l.to == to && l.kind == kind }); i >= 0 {
		return u.links[i]
	}
	return nil
}

// leadOf is who waits for r's answer to a part, or nil.
func (u *ui) leadOf(r *racer) *racer {
	for _, l := range u.links {
		if l.kind == partLink && l.to == r && l.from.crew != nil {
			if _, out := l.from.crew.out[r]; out {
				return l.from
			}
		}
	}
	return nil
}

// benched reports whether r has had nothing to do yet but wait for what
// another hands it.
func (u *ui) benched(r *racer, now time.Time) bool {
	turn, _ := r.lastTurn()
	return turn == 0 && r.reopened && r.finished.Load() && r.job >= 0 && r.state(now) == waiting &&
		slices.ContainsFunc(u.links, func(l *link) bool { return l.to == r && l.kind != reportLink })
}

// led takes in a lead's answer, and reports whether squeeze goes on with it
// by itself.
func (u *ui) led(r *racer, answer string, now time.Time) bool {
	c, workers := r.crew, u.workers(r)
	if len(c.out) > 0 || c.busy || len(workers) == 0 {
		return false
	}
	plan, asked := planIn(answer, workers)
	switch {
	case asked && len(plan) == 0:
		var names []string
		for _, w := range workers {
			names = append(names, w.name)
		}
		if c.rounds++; c.rounds > maxRounds {
			return false
		}
		u.tell(r, "Nobody got a part: each has to start on a line of its own with the agent's name and a colon. You have: "+strings.Join(names, ", ")+".")
		return true
	case !asked:
		if saysDone(answer) {
			c.rounds = 0
			u.say(r.name + " says the whole job is done. F9 shows what came of it.")
			u.notify("squeeze", r.name+" says the whole job is done")
			return true
		}
		return false
	}
	c.plan = plan
	c.rounds++
	switch ask := u.proj().Plan; {
	case c.rounds > maxRounds:
		u.say(fmt.Sprintf("%s has given parts out %d times. F3 shows the next ones.", r.name, maxRounds))
		u.notify("squeeze", fmt.Sprintf("%s has given parts out %d times. Let it go on?", r.name, maxRounds))
	case ask == "every", ask == "" && !c.agreed, len(u.unasked(r)) > 0:
		u.say(r.name + " has a plan. F3 shows it; nobody gets a part before you say so.")
		u.notify("squeeze", r.name+"'s plan waits for your OK")
	default:
		u.agree(r)
	}
	return true
}

// unasked is the links of r's plan to agents that would do their part
// without asking: the user sees each.
func (u *ui) unasked(r *racer) (out []*link) {
	for _, p := range r.crew.plan {
		if l := u.linkOf(r, p.to, partLink); l != nil && u.asks(l) {
			out = append(out, l)
		}
	}
	return out
}

// agree gives the parts of r's plan out.
func (u *ui) agree(r *racer) {
	c := r.crew
	if c == nil || len(c.plan) == 0 || c.busy {
		return
	}
	if c.rounds > maxRounds {
		c.rounds = 1
	}
	plan := c.plan
	c.agreed, c.plan, c.busy, c.said = true, nil, true, nil
	for _, p := range plan {
		c.out[p.to] = p.text
	}
	lead, branch, name := r.dir, r.branch, r.name
	dirs := make([]string, len(plan))
	for i, p := range plan {
		dirs[i] = p.to.dir
	}
	go func() { // git can take a while in a large repository
		err := commitAll(lead, "squeeze: "+name)
		for i := range plan {
			if err == nil {
				err = bring(dirs[i], branch, "squeeze: "+plan[i].to.name)
			}
		}
		u.later(func() {
			c.busy = false
			for _, p := range plan {
				p.to.stale.Store(true)
			}
			if err != nil {
				u.say("An agent does not start from " + name + "'s work: " + err.Error())
			}
			now := time.Now()
			for _, p := range plan {
				l := u.linkOf(r, p.to, partLink)
				if l == nil { // taken off the crew since
					delete(c.out, p.to)
					continue
				}
				text := fmt.Sprintf("%s leads this job and gives you this part of it. Others have the other parts; your folder is your own copy, with the work so far. "+
					"Do only your part. When you stop, your last answer goes to %s and your changes are merged with the others': say what you did, and what you could not do.\n\n%s", r.name, r.name, p.text)
				p.to.inbox = append(p.to.inbox, message{text: text, goal: firstLine(p.text), via: l})
				u.moved(l, message{said: p.text, via: l}, now)
			}
		})
	}()
}

// refuse drops r's plan and tells it why.
func (u *ui) refuse(r *racer) {
	u.ask1("What should "+r.name+" do differently?", "Give the tests to agy, and leave the docs out", "", func(why string) {
		if r.crew == nil {
			return
		}
		r.crew.plan = nil
		if why != "" {
			u.tell(r, "The user did not take that plan, and nobody got a part: "+why+"\n\nGive a new one, as before.")
		}
	})
}

// reported takes in the answer of r, who had a part of lead's plan. With the
// last of them, their work is merged and the lead gets all the answers.
func (u *ui) reported(lead, r *racer, answer string, now time.Time) {
	c := lead.crew
	rep := report{part: part{r, c.out[r]}, answer: answer}
	if st, out, _ := r.chk.result(); u.check != "" && st == failed {
		rep.check = "It fails the check (" + u.check + "):\n" + tail(string(out), 2000)
	} else if u.check != "" && st == passed {
		rep.check = "It passes the check (" + u.check + ")."
	}
	delete(c.out, r)
	c.said = append(c.said, rep)
	if l := u.linkOf(r, lead, reportLink); l != nil {
		u.moved(l, message{said: answer, via: l}, now)
	}
	u.gather(lead)
}

// gather merges the work and tells the lead, once nobody is out.
func (u *ui) gather(lead *racer) {
	c := lead.crew
	if c == nil || len(c.out) > 0 || len(c.said) == 0 || c.busy {
		return
	}
	c.busy = true
	said, dir, name := slices.Clone(c.said), lead.dir, lead.name
	c.said = nil
	type work struct{ dir, branch, name string }
	all := make([]work, len(said))
	for i, s := range said {
		all[i] = work{s.to.dir, s.to.branch, s.to.name}
	}
	go func() {
		for i, w := range all {
			said[i].work = gathered(dir, name, w.dir, w.branch, w.name)
		}
		u.later(func() {
			c.busy = false
			lead.stale.Store(true)
			var b strings.Builder
			fmt.Fprintf(&b, "Round %d of at most %d: every agent has answered.\n", max(c.rounds, 1), maxRounds)
			for _, s := range said {
				answer := s.answer
				if len(answer) > maxAnswer/len(said) {
					answer = strings.ToValidUTF8(answer[:maxAnswer/len(said)], "") + "\n[cut here: it was longer]"
				}
				fmt.Fprintf(&b, "\n── %s, whose part was: %s\n%s\n%s\n", s.to.name, cutTo(s.text, 200), answer, s.work)
				if s.check != "" {
					b.WriteString(s.check + "\n")
				}
			}
			b.WriteString("\nLook the work over. Give the next parts out in a ```squeeze block as before, or finish it yourself. Once the whole job is done and checked, end with a line that says only DONE.")
			m := message{text: b.String(), said: b.String(), goal: lead.aim()}
			for _, s := range said { // what they say can come from a hostile file or page
				if l := u.linkOf(s.to, lead, reportLink); l != nil && u.asks(l) {
					m.via = l
					u.held = append(u.held, m)
					u.say(lead.name + " runs commands without asking. F3 shows what it is about to be told.")
					u.notify("squeeze", "The answers for "+lead.name+" wait for your OK")
					return
				}
			}
			lead.inbox = append(lead.inbox, m)
		})
	}()
}

// gathered merges a worker's branch into the lead's copy, and says how it went.
func gathered(lead, name, dir, branch, worker string) string {
	if err := commitAll(dir, "squeeze: "+worker); err != nil {
		return "Its work could not be committed: " + err.Error()
	}
	if n, err := git(lead, "rev-list", "--count", "HEAD.."+branch); err == nil && strings.TrimSpace(n) == "0" {
		return "It changed no files."
	}
	err := bring(lead, branch, "squeeze: "+name)
	var clash conflictError
	switch {
	case errors.As(err, &clash):
		return "Its changes are not in your copy yet, as they conflict with yours in " + strings.Join(clash.files, ", ") + ". Merge them with: git merge " + branch
	case err != nil:
		return "Its changes are not in your copy (" + err.Error() + "). They are on the branch " + branch
	}
	return "Its changes are merged into your copy."
}

// ── a check that fails ────────────────────────────────────────────────

// sendBack gives r the output of the check its work fails, as often as the
// settings allow, and reports whether it did.
func (u *ui) sendBack(r *racer) bool {
	n := u.proj().fixes()
	c := &r.chk
	c.mu.Lock()
	out, again := string(c.output), c.runs != r.fixRun && !c.clean // with nothing changed it was broken before
	runs := c.runs
	c.mu.Unlock()
	if !again || r.fixes >= n || u.spent(r) {
		return false
	}
	r.fixes, r.fixRun = r.fixes+1, runs
	r.inbox = append(r.inbox, message{goal: r.aim(), hops: r.hops, text: fmt.Sprintf("The check fails on your work (try %d of %d). It runs: %s\n\nThe end of its output:\n%s\n\n"+
		"Fix the cause, not the check. If it fails for a reason outside your work, say so and stop.", r.fixes, n, u.check, tail(out, 6000))})
	u.say(fmt.Sprintf("%s fails the check, and has its output to fix it (%d of %d).", r.name, r.fixes, n))
	return true
}

// tail is the last n bytes of s, from the start of a line.
func tail(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) <= n {
		return s
	}
	s = s[len(s)-n:]
	if _, rest, ok := strings.Cut(s, "\n"); ok {
		s = rest
	}
	return "[…]\n" + strings.ToValidUTF8(s, "")
}

// tell gives r a message of the user's, typed in once it is ready for it.
func (u *ui) tell(r *racer, text string) {
	r.fixes = 0
	r.inbox = append(r.inbox, message{text: text, goal: r.aim()})
	if r.state(time.Now()) == working {
		u.say(r.name + " gets it as soon as it stops.")
	}
}

// drawPlan draws the plan that waits, for the inbox, and returns the row
// after it.
func (u *ui) drawPlan(r *racer, line func(limoni.Style, ...span), w int) {
	for _, p := range r.crew.plan {
		line(limoni.Style{}, span{"→ ", soft}, span{p.to.name, limoni.Style{Fg: tone(p.to.color), Modifier: limoni.ModifierBold}})
		for _, t := range wrap(p.text, w-2) {
			line(limoni.Style{}, span{"  " + t, limoni.Style{}})
		}
		line(limoni.Style{})
	}
}

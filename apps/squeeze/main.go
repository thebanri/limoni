// squeeze gives one coding task to several agents at once — Claude Code,
// Codex, Antigravity, Gemini CLI — each in its own git worktree, shows them
// working side by side, and lets you compare what each changed and merge
// the one you like.
//
//	squeeze                          # write the task, pick the agents
//	squeeze "add a --json flag"      # race every installed agent on it
//	squeeze -agents claude,claude,agy "fix the flaky test"
//	squeeze -check "go test ./..." "fix the flaky test"
//	squeeze -notes "find the leak"   # the agents share what they learn
//	squeeze clean                    # remove the worktrees and branches races left
//
// Outside a repository, and on Ctrl+O or o, it lists the earlier chats with
// every agent in every project, and opens one again where it was held.
// Several workspaces can be open at once, each with a tab and, if you like, a
// name; w lists them with every earlier one, its agents and its links, and
// opens one again. On the board (b) agents and chats are linked: what one
// answers is handed to the next.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/thebanri/limoni"
	"github.com/thebanri/limoni/core/driver"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "squeeze:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	fs := flag.NewFlagSet("squeeze", flag.ContinueOnError)
	agentList := fs.String("agents", "", "agents to race, comma separated (claude, codex, agy, opencode, gemini; a name twice races two); default: every one installed")
	notes := fs.Bool("notes", false, "let the agents on a job share notes: each writes "+notesDir+"/<its name>.md in its worktree, and squeeze copies it to the others")
	checkCmd := fs.String("check", "", "a shell command run in each worktree whenever its agent stops, e.g. \"go test ./...\"; it passes if it exits 0")
	if err := fs.Parse(args); err != nil {
		return err
	}
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	home, _ := os.UserHomeDir()
	loadTheme(home)
	if fs.Arg(0) == "clean" {
		root, err := git(cwd, "rev-parse", "--show-toplevel")
		if err != nil {
			return errors.New("run squeeze clean inside the repository to clean")
		}
		unlock, err := lock(strings.TrimSpace(root))
		if err != nil {
			return err
		}
		defer unlock()
		return clean(strings.TrimSpace(root))
	}
	racing := fs.NArg() > 0 || *agentList != "" || *checkCmd != "" || *notes
	sp := &spaces{home: home}
	defer func() {
		for _, unlock := range sp.locks {
			unlock()
		}
	}()
	u, err := sp.openSpace(cwd)
	if err != nil {
		return err
	}
	if u.root == "" && racing {
		return errors.New("run squeeze inside a git repository that has a commit: each agent works in a worktree of it")
	}
	if u.root != "" {
		if *agentList != "" {
			agents, err := parseAgents(*agentList)
			if err != nil {
				return err
			}
			u.agents = agents
			if fs.NArg() == 0 { // picked on the setup screen
				for i, d := range u.others {
					u.chosen[i] = 0
					for _, a := range agents {
						if a.Name == d.Name {
							u.chosen[i]++
						}
					}
				}
			}
		}
		u.check, u.notes = *checkCmd, *notes
		if task := strings.Join(fs.Args(), " "); task != "" {
			u.prompt, u.jobs, u.mode = task, []string{task}, raceMode
		}
	}
	return runUI(sp)
}

// runUI runs the workspaces on the terminal until the user quits, and stops
// their agents.
func runUI(sp *spaces) error {
	term, err := limoni.New()
	if err != nil {
		return err
	}
	defer term.Close()
	app := limoni.NewApp(term, limoni.WithCatchCtrlC(true), limoni.WithFPS(2), limoni.WithTitle("squeeze"))
	sp.adopt = func(u *ui) {
		u.wake = app.Wakeup
		u.notify = func(title, body string) {
			if len(sp.list) > 1 {
				title += " · " + u.label()
			}
			app.Notify(title, body)
		}
		u.copy = func(text string) { _ = driver.WriteClipboard(term.Driver(), text) }
		u.open = func(url string) {
			if err := openURL(url); err != nil {
				u.say("Could not open " + url + ": " + err.Error())
			} else {
				u.say("Opened " + url)
			}
		}
	}
	for _, u := range sp.list {
		sp.adopt(u)
	}
	// A closed terminal stops the agents too: some outlive it, and would
	// still hold the conversation squeeze opens again the next time.
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGHUP, syscall.SIGTERM)
	defer cancel()
	err = app.Run(ctx, sp.frame)
	told := map[string]bool{}
	for _, u := range sp.list {
		u.save(time.Now())
		for _, r := range u.racers {
			r.stop()
		}
		if u.started && !told[u.root] {
			told[u.root] = true
			fmt.Printf("The agents' worktrees are in %s; `squeeze clean` removes them.\n", worktreesDir(u.root))
		}
	}
	return err
}

// clean removes every worktree and branch squeeze made in this repository.
func clean(root string) error {
	out, err := git(root, "worktree", "list", "--porcelain")
	if err != nil {
		return err
	}
	prefix := worktreesDir(root) + string(os.PathSeparator)
	n := 0
	for _, line := range strings.Split(out, "\n") {
		path, ok := strings.CutPrefix(line, "worktree ")
		if !ok || !strings.HasPrefix(path, prefix) {
			continue
		}
		branch, _ := git(path, "rev-parse", "--abbrev-ref", "HEAD")
		if err := removeWorktree(root, path, strings.TrimSpace(branch)); err != nil {
			fmt.Fprintln(os.Stderr, err)
			continue
		}
		n++
	}
	_ = os.RemoveAll(worktreesDir(root))
	_, _ = git(root, "worktree", "prune")
	removeBranches(root)
	fmt.Printf("Removed %d worktrees.\n", n)
	return nil
}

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
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/thebanri/limoni"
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
	here := fs.Bool("here", false, "show the workspace of this folder here, if another window has it")
	if err := fs.Parse(args); err != nil {
		return err
	}
	var said io.WriteCloser // in a holder, where the window waits for its word (background.go)
	log := os.Getenv(holderEnv)
	if log != "" {
		_ = os.Unsetenv(holderEnv) // the agents are not to think that they are one
		said = os.NewFile(3, "window")
		syscall.CloseOnExec(3)
	}
	err := squeeze(fs, args, *agentList, *checkCmd, *notes, *here, said)
	if said != nil {
		if err != nil {
			fmt.Fprintln(said, "err", strings.ReplaceAll(err.Error(), "\n", " "))
		}
		_ = said.Close()
		_ = os.Remove(log)
	}
	return err
}

func squeeze(fs *flag.FlagSet, args []string, agentList, checkCmd string, notes, here bool, said io.WriteCloser) error {
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	home, _ := os.UserHomeDir()
	cfg, cfgErr := loadConfig(home)
	bad := ownThemes(cfg.Themes)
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
	racing := fs.NArg() > 0 || agentList != "" || checkCmd != "" || notes
	task := strings.Join(fs.Args(), " ")
	if said == nil {
		dir := cwd
		if root, err := git(cwd, "rev-parse", "--show-toplevel"); err == nil {
			dir = strings.TrimSpace(root)
		}
		if err := window(home, dir, task, here, args); !errors.Is(err, errNoHolder) {
			return err
		}
	}
	sp := &spaces{home: home, cfg: cfg, cfgBroken: cfgErr != nil}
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
		if agentList != "" {
			agents, err := parseAgents(agentList)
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
		if checkCmd != "" {
			u.check = checkCmd
		}
		if notes {
			u.notes.Store(true)
		}
		if task != "" {
			u.prompt, u.jobs, u.mode = task, []string{task}, raceMode
		}
	}
	switch {
	case cfgErr != nil:
		u.say("The settings cannot be read, so none of them hold: " + cfgErr.Error())
	case len(bad) > 0:
		u.say("These themes of yours need a name and six colours as #RRGGBB: " + strings.Join(bad, ", "))
	}
	if said != nil {
		return hold(sp, said)
	}
	return runUI(sp)
}

// runUI runs the workspaces on this process's terminal until the user quits,
// and stops their agents.
func runUI(sp *spaces) error {
	term, err := limoni.New()
	if err != nil {
		return err
	}
	// A closed terminal stops the agents too: some outlive it, and would
	// still hold the conversation squeeze opens again the next time.
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGHUP, syscall.SIGTERM)
	defer cancel()
	err = sp.run(ctx, term)
	text := sp.finish()
	_ = term.Close()
	fmt.Print(text)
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

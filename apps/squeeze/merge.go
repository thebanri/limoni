package main

import (
	"bytes"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"time"
)

// What becomes of an agent's work: into the user's files and out again, a
// commit, a pull request; and the user's newer commits into the agent's.

// gitIn is git with stdin, and with its exit code told apart: 1 is an answer
// to some commands, not a failure.
func gitIn(dir, stdin string, args ...string) (out string, code int, err error) {
	var o, e bytes.Buffer
	err = runGit(dir, stdin, &o, &e, args)
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		code = exit.ExitCode()
		err = errors.New(strings.TrimSpace(e.String()))
	}
	return o.String(), code, err
}

// runGit waits a little for another git to let go of the index: the agents
// run it too, and so does watch.
func runGit(dir, stdin string, out, errOut *bytes.Buffer, args []string) error {
	for try := 0; ; try++ {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if stdin != "" {
			cmd.Stdin = strings.NewReader(stdin)
		}
		out.Reset()
		errOut.Reset()
		cmd.Stdout, cmd.Stderr = out, errOut
		err := cmd.Run()
		if err == nil || try == 10 || !strings.Contains(errOut.String(), "index.lock': File exists") {
			return err
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// conflictError is a merge that was not made, as both sides changed files.
type conflictError struct{ files []string }

func (e conflictError) Error() string { return "both changed " + strings.Join(e.files, ", ") }

// commitAll commits what is left uncommitted in the worktree at dir.
func commitAll(dir, message string) error {
	if _, err := git(dir, "add", "--all"); err != nil {
		return err
	}
	if out, _ := git(dir, "status", "--porcelain"); strings.TrimSpace(out) != "" {
		if _, err := git(dir, "commit", "--no-verify", "-m", message); err != nil {
			return err
		}
	}
	return nil
}

// merge brings a racer's changes, or those to files only, into the main
// worktree as staged changes, for the user to look over and commit. It is
// worked out away from the files first: with a conflict, or where the user
// has changes of their own in the way, nothing is touched. The patch it
// returns takes it back (unmerge).
func merge(root, dir, branch, name string, files []string) (patch string, err error) {
	if err := commitAll(dir, "squeeze: "+name); err != nil {
		return "", err
	}
	out, code, err := gitIn(root, "", "merge-tree", "--write-tree", "--name-only", "--no-messages", "HEAD", branch)
	lines := strings.Fields(strings.SplitN(out, "\n", 2)[0])
	if code == 1 && len(lines) == 1 {
		clash := conflictError{}
		for _, f := range strings.Split(strings.TrimSpace(out), "\n")[1:] {
			if len(files) == 0 || slices.Contains(files, f) {
				clash.files = append(clash.files, f)
			}
		}
		if len(clash.files) > 0 {
			return "", clash
		}
	} else if err != nil || len(lines) != 1 {
		return "", fmt.Errorf("git merge-tree: %v (squeeze needs git 2.38 or newer)", err)
	}
	args := append([]string{"diff", "--binary", "--full-index", "--no-renames", "--no-ext-diff", "--no-color", "HEAD", lines[0], "--"}, files...)
	if patch, err = git(root, args...); err != nil {
		return "", err
	}
	if patch == "" {
		return "", errors.New("your files have all of it already")
	}
	if _, _, err := gitIn(root, patch, "apply", "--index", "--whitespace=nowarn"); err != nil {
		return "", fmt.Errorf("changes of your own are in the way, and nothing was touched: %w", err)
	}
	return patch, nil
}

// unmerge takes a merge back out, if its lines are still as it left them.
func unmerge(root, patch string) error {
	_, _, err := gitIn(root, patch, "apply", "--index", "-R", "--whitespace=nowarn")
	return err
}

// bring merges commit, or a branch, into the worktree at dir, or leaves it
// as it was when they conflict.
func bring(dir, commit, message string) error {
	if err := commitAll(dir, message); err != nil {
		return err
	}
	if _, _, err := gitIn(dir, "", "merge", "--no-verify", "--no-edit", commit); err != nil {
		out, _ := git(dir, "diff", "--name-only", "--diff-filter=U")
		_, _ = git(dir, "merge", "--abort")
		if files := strings.Fields(out); len(files) > 0 {
			return conflictError{files}
		}
		return err
	}
	return nil
}

func (u *ui) mergeSelected() {
	r := u.racers[u.sel]
	files := u.markedFiles(r)
	patch, err := merge(u.root, r.dir, r.branch, r.name, files)
	var clash conflictError
	switch {
	case errors.As(err, &clash):
		u.clash = clash.files
		u.ask("conflict")
		return
	case err != nil:
		u.say("Merge failed: " + err.Error())
		return
	}
	u.merges = append(u.merges, merged{r.name, patch, strings.TrimSpace(r.task)})
	what := "changes are"
	if len(files) > 0 {
		what = fmt.Sprintf("%d marked files are", len(files))
	}
	u.say(r.name + "'s " + what + " staged in " + tilde(u.root, u.home) + ". g commits them, u takes them back.")
}

// merged is a merge that can be taken back.
type merged struct{ name, patch, task string }

func (u *ui) undoMerge() {
	if len(u.merges) == 0 {
		u.say("Nothing merged to take back.")
		return
	}
	m := u.merges[len(u.merges)-1]
	if err := unmerge(u.root, m.patch); err != nil {
		u.say("It stays: the files have changed since. " + err.Error())
		return
	}
	u.merges = u.merges[:len(u.merges)-1]
	u.say(m.name + "'s changes are out of your files again.")
}

func firstLine(s string) string {
	s, _, _ = strings.Cut(strings.TrimSpace(s), "\n")
	return s
}

// commitText makes a commit message of a task: a subject that ends at a word,
// and the whole task under it where that leaves some out.
func commitText(task string) string {
	subject := firstLine(task)
	if r := []rune(subject); len(r) > 72 {
		subject = string(r[:72])
		if at := strings.LastIndex(subject, " "); at > 0 {
			subject = subject[:at]
		}
		subject = strings.TrimRight(subject, " ,.;:(")
	}
	if subject == task {
		return subject
	}
	return subject + "\n\n" + task
}

// askCommit asks for the message of a commit of what is staged.
func (u *ui) askCommit() {
	out, _ := git(u.root, "diff", "--cached", "--name-only")
	n := len(strings.Split(strings.TrimSpace(out), "\n"))
	if strings.TrimSpace(out) == "" {
		u.say("Nothing is staged in your files. m merges an agent's changes first.")
		return
	}
	now := ""
	if len(u.merges) > 0 {
		now = commitText(u.merges[len(u.merges)-1].task)
	}
	u.ask1(fmt.Sprintf("Commit the %d files staged", n), "What changed, and why", now, func(text string) {
		if text == "" {
			return
		}
		u.say("Committing…")
		root := u.root
		go func() { // its hooks can take a while
			_, _, err := gitIn(root, text, "commit", "-F", "-")
			u.later(func() {
				if err != nil {
					u.say("Not committed: " + err.Error())
					return
				}
				u.merges = nil
				u.say("Committed: " + firstLine(text))
			})
		}()
	})
}

// askPull asks for the title of a pull request with the agent's branch. Only
// the title and the commits leave the machine, and only on Enter.
func (u *ui) askPull() {
	r := u.racers[u.sel]
	switch {
	case r.job < 0:
		u.say(r.name + " is a chat in its own folder, with no branch of its own.")
		return
	case !onPath("gh"):
		u.say("Pull requests need GitHub's gh: cli.github.com")
		return
	}
	remote, _ := git(u.root, "remote", "get-url", "origin")
	if remote = strings.TrimSpace(remote); remote == "" {
		u.say("This repository has no origin to push to.")
		return
	}
	u.ask1("Title of the pull request. Enter pushes "+r.branch+" to "+remote, "What changed", firstLine(commitText(r.task)), func(title string) {
		if title == "" {
			return
		}
		u.say("Pushing…")
		dir, branch, name := r.dir, r.branch, r.name
		go func() {
			link, err := openPull(dir, branch, name, title)
			u.later(func() {
				if err != nil {
					u.say("No pull request: " + err.Error())
					return
				}
				u.say("Opened " + link)
				if u.copy != nil {
					u.copy(link)
				}
			})
		}()
	})
}

func openPull(dir, branch, name, title string) (string, error) {
	if err := commitAll(dir, title); err != nil {
		return "", err
	}
	if _, err := git(dir, "push", "--set-upstream", "origin", branch); err != nil {
		return "", err
	}
	cmd := exec.Command("gh", "pr", "create", "--head", branch, "--title", title, "--body", "")
	cmd.Dir = dir
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	if err := cmd.Run(); err != nil {
		return "", errors.New(firstLine(errOut.String()))
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	return lines[len(lines)-1], nil
}

// update brings the user's newest commit into r's worktree, so that it does
// not go on from old files.
func (u *ui) update(r *racer) {
	if r.job < 0 {
		u.say(r.name + " works in your own files: it has them already.")
		return
	}
	head, err := git(u.root, "rev-parse", "HEAD")
	if head = strings.TrimSpace(head); err != nil {
		u.say(err.Error())
		return
	}
	if r.state(time.Now()) == working {
		u.say(r.name + " is working: bring it up to date when it has stopped.")
		return
	}
	if _, code, _ := gitIn(r.dir, "", "merge-base", "--is-ancestor", head, "HEAD"); code == 0 {
		u.say(r.name + " has your newest commit already.")
		return
	}
	err = bring(r.dir, head, "squeeze: "+r.name)
	var clash conflictError
	switch {
	case errors.As(err, &clash):
		u.clash = clash.files
		u.ask("conflict")
	case err != nil:
		u.say("Not brought up to date: " + err.Error())
	default:
		r.base = head
		u.diffFor = ""
		r.refresh(head)
		u.say(r.name + " goes on from your newest commit.")
	}
}

// settle has r merge the user's newest commit itself, as the two conflict.
func (u *ui) settle(r *racer) {
	head, err := git(u.root, "rev-parse", "HEAD")
	if head = strings.TrimSpace(head); err != nil {
		u.say(err.Error())
		return
	}
	u.tell(r, fmt.Sprintf("The user's newest commit, %s, conflicts with your work in: %s.\n\nMerge it into your branch here (git merge %s), "+
		"settle each conflict so that both changes keep their meaning, run the tests, and commit.", head[:12], strings.Join(u.clash, ", "), head))
}

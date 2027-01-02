package main

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// config is what the user set (settings.go), for every workspace. The
// commands in it are the user's own: nothing is read from a repository, which
// could otherwise run what it likes on whoever opens it.
type config struct {
	OnQuit     string                   `json:"on_quit,omitempty"`                 // "keep" or "stop" the agents; else squeeze asks
	OnClose    string                   `json:"on_window_closed,omitempty"`        // "keep"; else they stop
	IdleStop   int                      `json:"background_idle_minutes,omitempty"` // 0 is 30, below it never
	Silent     bool                     `json:"no_notifications,omitempty"`
	FastChecks bool                     `json:"checks_at_full_priority,omitempty"`
	Projects   map[string]projectConfig `json:"projects,omitempty"`
	Teams      []team                   `json:"teams,omitempty"`
	Themes     []ownTheme               `json:"themes,omitempty"`
}

// projectConfig is what holds for one repository.
type projectConfig struct {
	Check  string   `json:"check,omitempty"`
	Fixes  *int     `json:"check_retries,omitempty"` // how often a failed check goes back to the agent
	Setup  string   `json:"setup,omitempty"`         // run in a new worktree before its agent starts
	Copy   []string `json:"copy,omitempty"`          // files git ignores that each worktree gets
	NoCopy bool     `json:"copy_nothing,omitempty"`  // Copy is empty on purpose
	NoPort bool     `json:"no_port,omitempty"`
	Notes  bool     `json:"shared_notes,omitempty"`
	Plan   string   `json:"plan,omitempty"` // a lead's plan waits for the user: "" the first, "every" or "never"
	Tokens int      `json:"token_limit_thousands,omitempty"`
}

const defaultFixes, defaultIdleStop = 3, 30

func (p projectConfig) fixes() int {
	if p.Fixes == nil {
		return defaultFixes
	}
	return *p.Fixes
}

func (p projectConfig) copies() []string {
	if p.Copy == nil && !p.NoCopy {
		return []string{".env", ".env.local"}
	}
	return p.Copy
}

func configPath(home string) string {
	return filepath.Join(home, ".config", "squeeze", "settings.json")
}

// loadConfig reads the settings. One that cannot be read is left as it is,
// and said, rather than replaced at the next change.
func loadConfig(home string) (*config, error) {
	c := &config{}
	data, err := os.ReadFile(configPath(home))
	if os.IsNotExist(err) {
		return c, nil
	}
	if err == nil {
		err = json.Unmarshal(data, c)
	}
	return c, err
}

func (c *config) save(home string) error {
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	path := configPath(home)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(path+".tmp", append(data, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}

// proj is the settings of u's repository.
func (u *ui) proj() projectConfig { return u.cfg.Projects[u.root] }

// setProj changes them, for every workspace open there.
func (u *ui) setProj(change func(*projectConfig)) {
	old := u.proj()
	p := old
	change(&p)
	if u.cfg.Projects == nil {
		u.cfg.Projects = map[string]projectConfig{}
	}
	u.cfg.Projects[u.root] = p
	u.keepConfig()
	for _, o := range u.peers() {
		if o.root == u.root {
			if p.Check != old.Check { // else one given with -check stays
				o.check = p.Check
			}
		}
	}
}

func (u *ui) keepConfig() {
	if u.cfgBroken {
		u.say("Not kept: " + configPath(u.home) + " cannot be read. Mend it or take it away.")
		return
	}
	if err := u.cfg.save(u.home); err != nil {
		u.say("The settings are not kept: " + err.Error())
	}
}

// peers is every workspace open, u among them.
func (u *ui) peers() []*ui {
	if u.sp == nil {
		return []*ui{u}
	}
	return u.sp.list
}

// ── a worktree made ready ─────────────────────────────────────────────

// copyIgnored gives the worktree at dir its own copy of the files named that
// git ignores in root, such as .env: a worktree has only what is committed.
func copyIgnored(root, dir string, names []string) error {
	for _, name := range names {
		if !filepath.IsLocal(name) {
			continue
		}
		from, to := filepath.Join(root, name), filepath.Join(dir, name)
		fi, err := os.Lstat(from)
		if err != nil || !fi.Mode().IsRegular() {
			continue
		}
		if _, err := git(dir, "check-ignore", "-q", name); err != nil {
			continue // not ignored there: it would show up as the agent's change
		}
		if err := copyFile(from, to, fi.Mode().Perm()); err != nil {
			return err
		}
	}
	return nil
}

func copyFile(from, to string, perm os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	src, err := os.Open(from)
	if err != nil {
		return err
	}
	defer src.Close()
	dst, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
	if os.IsExist(err) {
		return nil // what the agent has made of it stays
	}
	if err != nil {
		return err
	}
	_, err = io.Copy(dst, src)
	if cerr := dst.Close(); err == nil {
		err = cerr
	}
	return err
}

// afterSetup is def started once the setup command has run, in the agent's
// own pane, where the user can see it. One that fails waits for Enter.
func afterSetup(def agentDef, setup string) agentDef {
	if strings.TrimSpace(setup) == "" {
		return def
	}
	bin, args := def.Bin, def.Args
	def.Bin, def.Setup = "sh", true
	script := "echo 'squeeze: getting the worktree ready'\n(\n" + setup +
		"\n) </dev/null || { printf '\\033]9;" + setupMark + "\\007\\033]9;The setup command failed\\007\\nsqueeze: that failed. Enter starts the agent all the same. '; read -r _; }\n" +
		"printf '\\033]9;" + setupMark + "\\007'\nexec \"$@\""
	def.Args = func(prompt, dir string) []string {
		return append([]string{"-c", script, "sh", bin}, args(prompt, dir)...)
	}
	return def
}

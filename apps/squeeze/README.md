# squeeze

Give one coding task to several agents — Claude Code, Codex, Antigravity
(`agy`), opencode, Gemini CLI. Race them and keep the best answer, or let one
lead: it splits the job, gives the parts to the others and puts the work together.
opencode needs no account: it has free models of its own.

`agy` is started with `--dangerously-skip-permissions` and opencode with
`--auto`: agy has no mode that runs commands without asking, and in its own
worktree that is what a race needs. The others run with the permissions you gave them.

Each agent works in its own git worktree, on its own branch, in its own
terminal: squeeze runs the agents you already have, as you run them, with
your own logins. No API key, no account.

```
squeeze "add a --json flag to the export command"
squeeze -agents claude,claude,agy "fix the flaky test in store_test.go"
squeeze -check "go test ./..." "make the export streaming"
squeeze -check "npm test" "…"  # whatever tells your project's good code from bad
squeeze                       # write the task and pick the agents on screen
                              # (a click on an agent's card adds one, − takes one away)
squeeze                       # again in a folder whose agents went to the background: there they are
squeeze -here                 # … and if another window shows them, take them from it
squeeze clean                 # remove the worktrees and branches races left
squeeze                       # outside a git repository: your old chats, from every project
```

- **Race:** every agent's screen, live, and how long each has worked (the
  clock stops while it waits for you). A dot says whether it is working, or
  has gone quiet and waits for you — you get a desktop notification when one
  does. `Enter` or a click on its screen types into the agent (answer its
  questions, approve a command). Every key goes to it then, letters too, but
  those of the places under the list: `F3` inbox, `F4` search, `F5` workspaces, `F6` chats, `F7`
  board, `F8` new job, `F9` compare, and `Esc` there goes back to typing. `F12`, `Ctrl+]` or a click
  on the list gives the keys back; then `w`, `o`, `b`, `n` and `c` open the
  same screens. An agent that asked for the mouse gets it — Claude Code
  scrolls its own history with the wheel; for one that did not, the wheel
  scrolls back through what it printed. Dragging over an agent that did not take
  the mouse (agy) selects its text, and letting go copies it (OSC 52); in
  one that did, Shift+drag is the terminal's own selection. A click on a web
  address opens it in your browser (Ctrl+click in an agent that took the
  mouse), wrapped over rows or not. Shift+Enter is a new line in the prompt;
  Ctrl and Shift with arrows, Home and the F keys reach the agent as xterm
  sends them; Ctrl+Backspace and Ctrl+Delete as the keys that delete a word in
  claude and agy. They do in squeeze's own inputs too.
  `s` shows two agents side by side; a click on either types into it.
- **Where things are:** under the list of agents, the places (what needs you,
  the board, old chats, workspaces, settings), each with its key. Over an
  agent, tabs (`1`–`5`): its chat, its changes, its check, its subagents, its
  links. In the last row, how it stands and what can be done about it, the
  likeliest first: see the files, merge, type, link. All of it is clickable,
  while you type too. A window of fewer than 24 rows has the places' keys at the top.
- **Together (`Tab` on the setup screen):** how the agents of a job work.
  *Race*: each does the whole job alone. *Lead*: the first is told who the
  others are and answers with a part for each. You see the plan in the inbox:
  `y` gives the parts out, `n` has it plan again. The next plans go out by
  themselves, but not to an agent that runs commands unasked (agy, opencode):
  you see each, and, if the lead is one, the answers before it gets them, until
  `t` says there is no need to ask. Each agent starts from the
  lead's work, in its own worktree; once all have stopped, their work is merged
  into the lead's worktree and the lead gets their answers, what the check said
  and what did not merge. It gives out the next parts, or finishes the job
  itself and says DONE, after 8 rounds at most. *Review*: the first writes, the
  second reviews, until it says DONE. *Line*: each goes on from the work of the
  one before. `Ctrl+L` has another agent go first. Nothing reaches your own
  files before you merge. An arrangement of your own, linked on the board, is
  kept as a team with `S` there and offered here from then on.
- **Settings (`F1`, `,`; `Ctrl+S` on the setup screen)** and all keys (`?`):
  see [below](#settings).
- **Inbox (`F3`, `i`) and the command bar:** the agents that want something of
  you first. A command one asks leave for (claude, opencode), or gives you to
  run in its answer (a shell code block, or a line that is only a command in
  backquotes), is shown whole. The bar under the race shows it too: `F10`
  or a click copies it, the next time the next one. In the inbox `c` copies it
  and `d` copies it with the `cd` into the agent's folder. Squeeze runs
  none of them: read it, and paste it in a terminal of your own. What claude
  asks leave for, `y` allows, once, and `n` refuses, without opening its
  chat; `r` writes the agent a line.
- **Themes:** `F4` and `theme` lists
  them: Grape, Coal, Midnight, Forest, Cocoa, Rose, Nord, Gruvbox, Paper (dark on light), and Clear,
  which leaves the terminal's own background, see-through if it is. The arrows
  show each on the whole screen, Enter keeps it, for every workspace and the
  next start. What an agent prints keeps its own colours, only darker on
  Paper. Your own go in the [settings file](#settings).
- **Search (`F4`, `/`):** agents, actions, workspaces and old chats in one
  box: type words, Enter opens. What was typed becomes a new job with the last line.
- **Jobs:** `+ New job` (or `n`, or the `+ New job` card under the
  others) opens the setup screen beside the cards, on the task shown. Keep the task
  and the agents you pick join its race; write another and it is a new
  job, raced beside the others in the background. Cards name their job
  (`#2 …`) once there is more than one, and the header shows the task of the
  one selected.
- **Quitting, and the background:** `q` (or `Quit` at the top) asks: `y`
  stops the agents, `b` leaves them at work without a window. `squeeze` in the
  same folder shows them again, as they are. Without a window nothing is drawn:
  squeeze itself took 0.3% of a core while two agents worked (80 ms in 25 s)
  and 35 MB; the agents take what they take. Hand-overs, checks and desktop
  notifications go on, and once no agent has worked for 30 minutes they stop, to
  open again with `Ctrl+R`. Closing the terminal stops them, unless the
  settings say otherwise.
- **Agents not installed** are on the setup screen too, with an
  `install` button: it shows the command and asks first, then installs for
  you alone, under `~/.local` (npm for codex, opencode and gemini, Claude's
  own installer for claude; agy comes from antigravity.google). codex and
  gemini ask you to sign in, inside their screen, the first time.
- **Subagents:** when Claude Code (its Agent tool) or opencode (a child
  session) starts a subagent, it is listed under the agent's card, ● at work
  or ✓ done, with how long it ran. A click on it shows what it was asked,
  what it does — the tools it runs, live, from its transcript — and its
  answer. A subagent sent to the background keeps its agent working after
  the agent's own turn ends.
- **Check (`-check`):** a shell command run in an agent's worktree each
  time it stops working (and on `t`); ✓ in the sidebar if it exits 0, ✗ if
  not. It is not run again on a worktree it has already checked unchanged.
  When it fails on changes of the agent's, its output goes back to the agent,
  up to 3 times a job; the settings change that, 0 turns it off. Give the
  command there, and it holds for the project from then on.
- **Tokens:** over a claude's screen, how many tokens are in its context and how many
  it has written, from its transcript. The settings take a limit: past
  it, nothing more is handed to that agent. The others do not say.
- **Shared notes (`-notes`):** off by default, since agents that read each
  other drift towards one answer. With it, each agent is told that others
  work on the same task and to write what it learns — tried, worked, dead
  ends — to `.squeeze-notes/<its name>.md` in its worktree. Every two seconds
  squeeze copies that file into the `.squeeze-notes/` of the other agents on
  the same job, so each reads the rest. Each writes only its own file: a
  copy it edits is overwritten. The directory is excluded from git, so notes
  are never part of a diff or a merge.
- **Compare (`c`):** what each agent changed — files, lines added and
  removed, and the diff of each file, highlighted; with `-check`, whether it
  passes, and `o` shows the check's output. `v` puts the same file of another
  agent beside it. `n`, or a click on a line, sends the agent a note on that place.
- **Merge (`m`):** the agent you pick has its changes squash-merged into
  your working tree as staged changes, or only the files marked with `Space`. An
  agent that fails the check asks once more. It is tried apart first: if it
  conflicts, or a file it changes has changes of yours, nothing of yours is
  touched, and the agent can be told to settle the conflict in its own
  worktree. `u` takes the last merge back. `g` commits what is staged, with a
  message made of the task for you to change; `p` pushes the agent's branch to
  origin and opens a pull request with `gh`, after you have seen the title and where it
  goes; `r` brings your newest commits into the agent's worktree. (git 2.38 or newer.)
- **Workspaces (`w`, Ctrl+W on the setup and chats screens, or the `+` beside
  the tabs):** every workspace, those open first and then every earlier one,
  each with what was in it — `2 claude · 3 agy    claude → agy` — and beside
  the list, what each agent was on and the part each link gives. Enter, or a
  second click, opens one again: every agent on its own conversation, in its
  worktree, linked as it was. `n` makes a new one: pick
  its folder (type a word of its name, or a path; `Tab` goes into one), then
  give it a name or none, as many per folder as you like; `r` renames; `x` closes one
  that is open (its agents stop, it stays in the list) or forgets one that is
  not (the conversations and worktrees stay).
  Each open one has a tab that says how many of its agents work (●) and wait
  (◐). `Tab` or a click on a tab switches; the agents of the others work on.
  The chats (`o`) open a folder too: Enter on it, or a path typed into the
  find box.
- **Memory:** a workspace is written to `~/.local/state/squeeze/` as it
  changes, so a closed terminal loses nothing. `Ctrl+R` ("Last time: 3
  agents, 1 link") opens the folder's latest without going through the list.
  `x` on a card takes one agent out for good; its conversation, and a racer's
  worktree, stay. The agents of a workspace with a name keep their worktrees
  to themselves. Those of one without give theirs to the next race, which
  keeps what was in them on its branch, and get them back when the workspace is opened
  again. An agent whose conversation is not found starts anew in its place.
- **Board (`F7`, `b`):** the agents and chats as nodes, what is known of the
  link or node picked beside them, and the last hand-overs under them. Link two — drag a rope from
  one's `◉` onto the other, or `l`, pick with the arrows, Enter (`b` links both
  ways) — and each time the first ends a turn, its answer is typed into the
  second as a prompt: who it is from, the job, the part you gave that link
  (`e`: "review it, list what is wrong"), the answer, and where the changes
  are. `f` merges the first one's work into the second's worktree each time; `v`
  hands over only what passes the check. `g` gives a node a job; `s` sends the last answer again, or for the
  first time if the link is new; `p` pauses; `d` unlinks. Every agent can be
  linked, racers and old chats alike, from different folders too. A light runs
  along the rope when an answer is handed over. An agent that runs commands
  unasked (a racer's agy or opencode) gets nothing you have not seen: the
  answer waits on the board, `c` hands it over, and `t` on a link says there is
  no need to ask from then on. Only with "A lead's plan: goes out by itself" in
  the settings does a team go on without you from the start. A pair linked both ways works in turns until one ends its answer with
  a line that says only DONE, or after 8 hand-overs, when it waits for you
  (`c` goes on). Nothing is typed into an agent that is working, that asks you
  something, or in which you have a prompt half written.
- **Chats (`o`, Ctrl+O on the setup screen):** your earlier
  conversations with claude, codex, agy, gemini and opencode, folder by folder, the latest first;
  type to find one by its title, folder or agent, and in a moment by what
  was said in it (claude, codex and gemini). Alt+1… starts a new one
  in the folder picked. Enter opens one again where
  it was held — with the agent's own resume command, in its own
  folder, not a worktree — as a card beside the racers, ready to type into.
  So the chats a closed terminal took with it come back. A chat has no
  check and nothing to merge: its changes are already in its folder, and
  agy runs there with its own settings, without the
  `--dangerously-skip-permissions` a racer gets. Run outside a git repository,
  squeeze opens on this list. Chats whose folder is gone are left out.
  opencode's come half a second after the others: squeeze asks opencode for
  them.

Worktrees live in `.squeeze/worktrees/<agent>` inside the repository, the
same path in every race, so an agent that remembers trust per folder asks
once. A new race commits what an earlier one left uncommitted there to that
race's branch (`squeeze/<race>/<agent>`) before it reuses the path; `.squeeze/` is listed in
`.git/info/exclude`, not in your `.gitignore`. They start from `HEAD`:
uncommitted changes are not in them.

## Settings

`F1` has them all; they are kept in `~/.config/squeeze/settings.json`, and those
of a project under its path there. Nothing is read from the repository itself:
a clone cannot bring squeeze a command to run.

- **General:** the theme; what quitting and closing the window do with the agents;
  after how long the background stops by itself; notifications; the priority of checks.
- **This project:** the check, and how often a failure goes back; whether a
  lead's plan waits for you the first time, every time or never; a command to run
  in each new worktree before its agent starts (`npm ci`), in which case
  `node_modules` and the like are not linked; the ignored files each worktree
  gets a copy of (`.env` and `.env.local`); a `PORT` of its own for each agent;
  shared notes; the token limit.
- **Teams:** those you kept.

A theme of your own, in the same file:

```json
{"themes": [{"name": "Sea", "ground": "#0E1A24", "panel": "#152634", "list": "#09131B",
             "text": "#DCE9F2", "soft": "#8AA3B5", "accent": "#FFD166"}]}
```

## Install

```
go install github.com/thebanri/limoni/apps/squeeze@latest
```

Linux and macOS (it needs a pseudo-terminal per agent).

## Known limits

- A linked agent does what another agent wrote, with its own permissions, and
  what one reads from a hostile file can so reach the next. Read what waits for
  your OK before you press `c`; after `t`, nobody does.
- What codex and gemini say was checked with codex 0.180.0 and gemini 0.74.1,
  against a stand-in for their models, not with an account. An older codex may
  not say when it works (OSC 7501); its answers are still handed over. Gemini's
  come from its session's file, found by folder and time: two geminis at work
  at the same moment in one folder can take each other's answer (racers have a
  folder each). With `ui.dynamicWindowTitle` off, gemini says nothing.
- opencode installs a package before it first draws, and now and then that
  never ends (1.19.6). Squeeze says that it is starting, and starts it again
  after 45 seconds without a sign.
- One race per repository at a time, and one window on it: a second squeeze
  there says so, and `-here` takes the first one's place.
- A lead and its agents spend tokens for as many rounds as it takes, up to 8.
  `p` on the board pauses a link.
- The background lasts until you log out or the machine restarts; `Ctrl+R`
  opens the agents again after that. It lives in `~/.local/state/squeeze/run`,
  which only you can read. Updating squeeze does not change one that is running.
- Agents that ask whether to trust a new folder ask the first time a
  worktree path is used; answer them from the race screen.
- Git-ignored `node_modules`, `.venv`, `venv` and `vendor` at the repository
  root are symlinked into each worktree, so agents can build and test without
  reinstalling. They are shared with the main tree and between racers: an
  install or upgrade in one changes them for all. Nested ones (monorepo
  packages) and build output (`target`, `dist`) are not linked.
- "Waiting" is what the agent says: a bell, an OSC 9, 777 or 99
  notification, or Gemini's "Action Required" title, until you next type to
  it. Claude Code is started with two hooks of its own (`--settings`, for
  that session only, beside yours): Stop and Notification signal squeeze the
  moment it finishes or needs you, in any terminal. `agy` gets a Stop hook
  too, from `.squeeze/agy-hooks/.agents/hooks.json`, a second workspace it
  is given beside its worktree, and opencode a plugin,
  `.squeeze/opencode/squeeze.js`, added to your config by `OPENCODE_CONFIG`
  (busy is working, idle is finished; a subagent's idle is not). codex gets a
  `notify` program for the run, in place of yours, that gives squeeze its
  answer, and says its state itself (OSC 7501); gemini says it in its title.
  The first three also report working again through
  their hooks. Only what the agents say decides: typing, clicking into
  the screen or Enter on an empty prompt is not the agent working. An
  agent that never signals counts as waiting after 30 seconds of silence,
  which a long silent think can trigger.
- The check runs in the worktree as it is when the agent stops, on your
  machine, with your environment: the same command in every worktree at
  once, so checks that bind a fixed port (rather than `$PORT`) or share a
  database collide.
  Answering a question the agent asked starts it working again, and the
  next stop checks again.

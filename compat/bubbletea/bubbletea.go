package bubbletea

import (
	"context"
	"os"
	"strings"

	"github.com/thebanri/limoni/core/cell"
	"github.com/thebanri/limoni/core/driver"
	"github.com/thebanri/limoni/core/engine"
	"github.com/thebanri/limoni/core/terminal"
)

// Msg represents any Bubble Tea message.
type Msg = engine.Msg

// Cmd is an asynchronous operation that returns a message.
type Cmd func() Msg

// Batch combines multiple commands into a single command.
func Batch(cmds ...Cmd) Cmd {
	return func() Msg {
		return BatchMsg(cmds)
	}
}

// BatchMsg holds multiple commands to run.
type BatchMsg []Cmd

// Quit is a command that requests the application to terminate.
func Quit() Msg {
	return QuitMsg{}
}

// QuitMsg is sent when Quit is requested.
type QuitMsg struct{}

// Model defines the Bubble Tea interface: Init, Update, View.
// View returns a string (rendered lines) rather than writing to a Frame directly.
type Model interface {
	Init() Cmd
	Update(Msg) (Model, Cmd)
	View() string
}

// KeyMsg represents a keyboard event formatted similarly to Bubble Tea.
type KeyMsg struct {
	Type  KeyType
	Runes []rune
	Alt   bool
	Ctrl  bool
	Shift bool
	Paste bool
}

// KeyType describes key category.
type KeyType int

const (
	KeyNull KeyType = iota
	KeyRunes
	KeyEnter
	KeyBackspace
	KeyTab
	KeyEsc
	KeySpace
	KeyUp
	KeyDown
	KeyRight
	KeyLeft
	KeyPgUp
	KeyPgDown
	KeyHome
	KeyEnd
	KeyDelete
	KeyCtrlA
	KeyCtrlB
	KeyCtrlC
	KeyCtrlD
	KeyCtrlE
	KeyCtrlF
	KeyCtrlG
	KeyCtrlH
	KeyCtrlI
	KeyCtrlJ
	KeyCtrlK
	KeyCtrlL
	KeyCtrlM
	KeyCtrlN
	KeyCtrlO
	KeyCtrlP
	KeyCtrlQ
	KeyCtrlR
	KeyCtrlS
	KeyCtrlT
	KeyCtrlU
	KeyCtrlV
	KeyCtrlW
	KeyCtrlX
	KeyCtrlY
	KeyCtrlZ
)

func (k KeyMsg) String() string {
	if k.Ctrl && len(k.Runes) > 0 {
		return "ctrl+" + string(k.Runes)
	}
	if len(k.Runes) > 0 {
		return string(k.Runes)
	}
	switch k.Type {
	case KeyEnter:
		return "enter"
	case KeyBackspace:
		return "backspace"
	case KeyTab:
		return "tab"
	case KeyEsc:
		return "esc"
	case KeySpace:
		return " "
	case KeyUp:
		return "up"
	case KeyDown:
		return "down"
	case KeyRight:
		return "right"
	case KeyLeft:
		return "left"
	case KeyPgUp:
		return "pgup"
	case KeyPgDown:
		return "pgdown"
	case KeyHome:
		return "home"
	case KeyEnd:
		return "end"
	case KeyDelete:
		return "delete"
	case KeyCtrlC:
		return "ctrl+c"
	default:
		return ""
	}
}

// WindowSizeMsg conveys terminal dimensions.
type WindowSizeMsg struct {
	Width  int
	Height int
}

// adapterModel wraps a Bubble Tea Model to work with Limoni's native engine.Model.
type adapterModel struct {
	inner Model
}

func (a *adapterModel) Init() []engine.Cmd {
	if a.inner == nil {
		return nil
	}
	cmd := a.inner.Init()
	if cmd == nil {
		return nil
	}
	return []engine.Cmd{wrapCmd(cmd)}
}

func (a *adapterModel) Update(msg engine.Msg) engine.UpdateResult {
	if a.inner == nil {
		return engine.UpdateResult{}
	}

	// A batch's commands run on their own, and each message reaches Update.
	if batch, ok := msg.(BatchMsg); ok {
		var cmds []engine.Cmd
		for _, c := range batch {
			if c != nil {
				cmds = append(cmds, wrapCmd(c))
			}
		}
		return engine.UpdateResult{Commands: cmds}
	}

	// Map Limoni runtime input messages to Bubble Tea messages
	teaMsg := mapMsg(msg)

	nextModel, nextCmd := a.inner.Update(teaMsg)
	a.inner = nextModel

	var cmds []engine.Cmd
	if nextCmd != nil {
		cmds = append(cmds, wrapCmd(nextCmd))
	}

	isQuit := false
	if _, ok := teaMsg.(QuitMsg); ok {
		isQuit = true
	}

	return engine.UpdateResult{
		Commands: cmds,
		Redraw:   true,
		Quit:     isQuit,
	}
}

func (a *adapterModel) View(frame *terminal.Frame) {
	if a.inner == nil || frame == nil {
		return
	}
	content := a.inner.View()
	lines := strings.Split(content, "\n")
	h := frame.Buffer.Area.Height

	for y := 0; y < int(h) && y < len(lines); y++ {
		frame.Buffer.SetString(0, uint16(y), lines[y], cell.Style{})
	}
}

func wrapCmd(cmd Cmd) engine.Cmd {
	return func(ctx context.Context) engine.Msg {
		if cmd == nil {
			return nil
		}
		return cmd()
	}
}

func mapMsg(msg engine.Msg) Msg {
	switch m := msg.(type) {
	case engine.KeyPressMsg:
		if m.Key.Ctrl && m.Key.Ch == 'c' {
			return KeyMsg{Type: KeyCtrlC, Ctrl: true, Runes: []rune{'c'}}
		}
		switch m.Key.Type {
		case driver.KeyRune:
			return KeyMsg{Type: KeyRunes, Runes: []rune{m.Key.Ch}, Alt: m.Key.Alt, Ctrl: m.Key.Ctrl, Shift: m.Key.Shift}
		case driver.KeySpace:
			return KeyMsg{Type: KeySpace, Runes: []rune{' '}}
		case driver.KeyPageUp:
			return KeyMsg{Type: KeyPgUp}
		case driver.KeyPageDown:
			return KeyMsg{Type: KeyPgDown}
		case driver.KeyHome:
			return KeyMsg{Type: KeyHome}
		case driver.KeyEnd:
			return KeyMsg{Type: KeyEnd}
		case driver.KeyDelete:
			return KeyMsg{Type: KeyDelete}
		case driver.KeyEnter:
			return KeyMsg{Type: KeyEnter}
		case driver.KeyBackspace:
			return KeyMsg{Type: KeyBackspace}
		case driver.KeyTab:
			return KeyMsg{Type: KeyTab}
		case driver.KeyEsc:
			return KeyMsg{Type: KeyEsc}
		case driver.KeyArrowUp:
			return KeyMsg{Type: KeyUp}
		case driver.KeyArrowDown:
			return KeyMsg{Type: KeyDown}
		case driver.KeyArrowLeft:
			return KeyMsg{Type: KeyLeft}
		case driver.KeyArrowRight:
			return KeyMsg{Type: KeyRight}
		}
	case engine.ResizeMsg:
		return WindowSizeMsg{Width: int(m.Width), Height: int(m.Height)}
	}
	return msg
}

// Program wraps Limoni's engine.Program to run Bubble Tea Models seamlessly.
type Program struct {
	prog    *engine.Program
	backend *driver.Backend
	term    *terminal.Terminal
}

// NewProgram creates a new Bubble Tea compatible Program running on Limoni.
func NewProgram(m Model) *Program {
	adapted := &adapterModel{inner: m}
	p := engine.New(engine.WithModel(adapted))
	return &Program{
		prog: p,
	}
}

// Run executes the Program loop without attaching a terminal.
// It is useful for headless tests; use RunTerminal to render to a real TTY.
func (p *Program) Run(ctx context.Context) error {
	if p.prog == nil {
		return nil
	}
	return p.prog.Run(ctx)
}

// RunTerminal runs the model attached to the real terminal (stdin/stdout).
// Backend setup, the event loop and frame drawing are handled by the Limoni runtime.
func (p *Program) RunTerminal(ctx context.Context) error {
	if p.prog == nil {
		return nil
	}
	if p.backend == nil {
		p.backend = driver.NewBackend(os.Stdin, os.Stdout)
	}
	if p.term == nil {
		term, err := terminal.New(p.backend)
		if err != nil {
			return err
		}
		p.term = term
	}
	return p.prog.RunTerminal(ctx, p.term, p.backend)
}

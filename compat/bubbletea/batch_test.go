package bubbletea

import (
	"context"
	"testing"
	"time"

	"github.com/thebanri/limoni/core/driver"
	"github.com/thebanri/limoni/core/engine"
)

type textMsg string

// batchModel starts two commands at once and quits when both have answered.
type batchModel struct{ got map[textMsg]bool }

func (m *batchModel) Init() Cmd {
	say := func(s textMsg) Cmd { return func() Msg { return s } }
	return Batch(say("a"), nil, say("b"))
}

func (m *batchModel) Update(msg Msg) (Model, Cmd) {
	if s, ok := msg.(textMsg); ok {
		m.got[s] = true
		if len(m.got) == 2 {
			return m, Quit
		}
	}
	return m, nil
}

func (m *batchModel) View() string { return "" }

// Every command in a Batch delivers its message to Update, as in Bubble
// Tea. The adapter used to run them and drop what they returned.
func TestBatchDeliversEveryMessage(t *testing.T) {
	m := &batchModel{got: map[textMsg]bool{}}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := NewProgram(m).Run(ctx); err != nil {
		t.Fatalf("run: %v (got %v)", err, m.got)
	}
	if !m.got["a"] || !m.got["b"] {
		t.Fatalf("messages delivered: %v, want a and b", m.got)
	}
}

// Keys arrive as Bubble Tea names them; the space bar, which the parser
// reports as KeySpace, among them.
func TestKeysMapToBubbleTeaNames(t *testing.T) {
	cases := []struct {
		key  driver.KeyEvent
		want string
	}{
		{driver.KeyEvent{Type: driver.KeySpace}, " "},
		{driver.KeyEvent{Type: driver.KeyRune, Ch: 'x'}, "x"},
		{driver.KeyEvent{Type: driver.KeyRune, Ch: 'c', Ctrl: true}, "ctrl+c"},
		{driver.KeyEvent{Type: driver.KeyEnter}, "enter"},
		{driver.KeyEvent{Type: driver.KeyBackspace}, "backspace"},
		{driver.KeyEvent{Type: driver.KeyTab}, "tab"},
		{driver.KeyEvent{Type: driver.KeyEsc}, "esc"},
		{driver.KeyEvent{Type: driver.KeyArrowUp}, "up"},
		{driver.KeyEvent{Type: driver.KeyArrowDown}, "down"},
		{driver.KeyEvent{Type: driver.KeyArrowLeft}, "left"},
		{driver.KeyEvent{Type: driver.KeyArrowRight}, "right"},
		{driver.KeyEvent{Type: driver.KeyPageUp}, "pgup"},
		{driver.KeyEvent{Type: driver.KeyPageDown}, "pgdown"},
		{driver.KeyEvent{Type: driver.KeyHome}, "home"},
		{driver.KeyEvent{Type: driver.KeyEnd}, "end"},
		{driver.KeyEvent{Type: driver.KeyDelete}, "delete"},
	}
	for _, c := range cases {
		km, ok := mapMsg(engine.KeyPressMsg{Key: c.key}).(KeyMsg)
		if !ok || km.String() != c.want {
			t.Errorf("%+v -> %q, want %q", c.key, km.String(), c.want)
		}
	}
	if (KeyMsg{Type: KeyRunes, Runes: []rune{'a'}, Ctrl: true}).String() != "ctrl+a" {
		t.Error("ctrl with a rune")
	}
	if ws, ok := mapMsg(engine.ResizeMsg{Width: 80, Height: 24}).(WindowSizeMsg); !ok || ws.Width != 80 || ws.Height != 24 {
		t.Errorf("resize -> %+v", ws)
	}
	if (KeyMsg{Type: KeyCtrlZ}).String() != "" {
		t.Error("an unnamed key has a name")
	}
}

// A nil model does nothing and asks for nothing.
func TestNilModel(t *testing.T) {
	a := &adapterModel{}
	if a.Init() != nil || len(a.Update(textMsg("x")).Commands) != 0 {
		t.Fatal("a nil model produced work")
	}
	a.View(nil)
	if (&Program{}).Run(context.Background()) != nil || (&Program{}).RunTerminal(context.Background()) != nil {
		t.Fatal("an empty Program returned an error")
	}
}

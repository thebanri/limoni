package main

import (
	"strings"
	"testing"
)

func TestRenderCoversEveryWorkload(t *testing.T) {
	names := []string{
		"empty-frame", "full-redraw-120x40", "single-cell-update",
		"text-heavy-120x40", "unicode-emoji", "table-10000",
		"virtual-1000000", "mouse-hit-test", "hundred-layers", "resize",
		"async-update-burst", "native-image-capability", "log-append", "typing",
	}
	text := sceneText{
		Text:    []string{"alpha line", "beta line", "gamma line"},
		Unicode: []string{"日本語 テキスト", "emoji 🚀 row", "wide 猫 line"},
	}
	for _, name := range names {
		m := model{specName: name, text: text, w: 80, h: 24, width: 100, height: 30}
		next, _ := m.Update(stepMsg{3})
		m = next.(model)
		got := m.render()
		if name != "empty-frame" && strings.TrimSpace(got) == "" {
			t.Errorf("%s: render produced an empty screen", name)
		}
	}
}

func TestUpdateAdvancesState(t *testing.T) {
	m := model{specName: "single-cell-update", w: 80, h: 24}
	next, _ := m.Update(stepMsg{7})
	m2 := next.(model)
	if m2.idx != 7 {
		t.Errorf("idx = %d, want 7", m2.idx)
	}
	if !m2.toggle {
		t.Error("single-cell-update should toggle on each step")
	}
	next, _ = m2.Update(tea.WindowSizeMsg{Width: 42, Height: 12})
	if m3 := next.(model); m3.width != 42 || m3.height != 12 {
		t.Errorf("window size = %dx%d, want 42x12", m3.width, m3.height)
	}
}

func TestNonComparableWorkloads(t *testing.T) {
	for _, name := range []string{
		"empty-frame", "mouse-hit-test", "async-update-burst",
		"native-image-capability", "table-10000",
	} {
		if !nonComparable[name] {
			t.Errorf("%s should be marked non-comparable", name)
		}
	}
	for _, name := range []string{"typing", "log-append", "text-heavy-120x40"} {
		if nonComparable[name] {
			t.Errorf("%s should be comparable", name)
		}
	}
}
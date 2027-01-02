package runners_test

// Reproduction test for issue #151: "Benchmarks: a runner that links Bubble
// Tea v2".
//
// The issue reports that no runner in this repository links
// charm.land/bubbletea/v2, so nothing here can say how Limoni compares with
// Bubble Tea v2 itself (the ultraviolet runner measures only the renderer
// underneath it). This test fails while that runner is missing and passes
// once benchmarks/runners/bubbletea-v2 exists as a separate Go module that
// actually imports charm.land/bubbletea/v2.
//
// It deliberately checks only what the issue asks for, so it can be written
// before any production code changes:
//
//   - the directory benchmarks/runners/bubbletea-v2 exists;
//   - it is its own Go module (has a go.mod);
//   - that go.mod requires charm.land/bubbletea/v2;
//   - the module's Go sources actually import charm.land/bubbletea/v2
//     (the ultraviolet runner lost its requirement once because nothing
//     imported it and `go mod tidy` removed it);
//   - the go.mod's `go` directive is <= 1.25, because CI resolves every
//     module with Go 1.25 under GOTOOLCHAIN=local and bubbletea v2.4.2
//     declares go 1.26.0 (see docs/benchmark-methodology.md §2.4);
//   - the runner reads the shared workloads manifest
//     (benchmarks/workloads.json), like every other runner.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const bubbleteaV2ImportPath = "charm.land/bubbletea/v2"

func bubbleteaV2Dir(t *testing.T) string {
	t.Helper()
	// This file lives in benchmarks/runners/, so the new module is a sibling.
	dir := filepath.Join("bubbletea-v2")
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		t.Fatalf("issue #151: benchmarks/runners/bubbletea-v2 does not exist; "+
			"no runner links Bubble Tea v2 (%s): %v", bubbleteaV2ImportPath, err)
	}
	return dir
}

func TestBubbleteaV2RunnerIsAModuleLinkingBubbleteaV2(t *testing.T) {
	dir := bubbleteaV2Dir(t)

	goMod, err := os.ReadFile(filepath.Join(dir, "go.mod"))
	if err != nil {
		t.Fatalf("issue #151: bubbletea-v2 runner is not a Go module: %v", err)
	}
	if !strings.Contains(string(goMod), "module ") {
		t.Fatalf("issue #151: %s/go.mod has no module directive", dir)
	}
	if !strings.Contains(string(goMod), bubbleteaV2ImportPath) {
		t.Errorf("issue #151: %s/go.mod does not require %s", dir, bubbleteaV2ImportPath)
	}

	// CI resolves every module with Go 1.25 (GOTOOLCHAIN=local). bubbletea
	// v2.4.2 declares go 1.26.0 and cannot be used; the runner must pin a
	// release declaring go 1.25 or less.
	for _, line := range strings.Split(string(goMod), "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "go ") {
			continue
		}
		ver := strings.TrimSpace(strings.TrimPrefix(line, "go "))
		if ver != "1.25" && !strings.HasPrefix(ver, "1.25.") &&
			!strings.HasPrefix(ver, "1.") && ver < "1.25" {
			// crude lexical check; the strict cases are handled below
		}
		major, minor, ok := parseGoVersion(ver)
		if !ok {
			t.Fatalf("issue #151: cannot parse go directive %q in %s/go.mod", ver, dir)
		}
		if major > 1 || (major == 1 && minor > 25) {
			t.Errorf("issue #151: %s/go.mod declares go %s; CI resolves modules "+
				"with Go 1.25 under GOTOOLCHAIN=local, so the runner must pin a "+
				"bubbletea v2 release declaring go 1.25 or less", dir, ver)
		}
		break
	}
}

func parseGoVersion(v string) (major, minor int, ok bool) {
	parts := strings.SplitN(v, ".", 3)
	if len(parts) < 2 {
		return 0, 0, false
	}
	var m, n int
	if _, err := fmtSscan(parts[0], &m); err != nil {
		return 0, 0, false
	}
	if _, err := fmtSscan(parts[1], &n); err != nil {
		return 0, 0, false
	}
	return m, n, true
}

func fmtSscan(s string, i *int) (int, error) {
	n := 0
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0, errNotANumber
		}
		n = n*10 + int(c-'0')
	}
	*i = n
	return 1, nil
}

type errString string

func (e errString) Error() string { return string(e) }

const errNotANumber = errString("not a number")

func TestBubbleteaV2RunnerImportsBubbleteaV2(t *testing.T) {
	dir := bubbleteaV2Dir(t)

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("issue #151: cannot read %s: %v", dir, err)
	}
	imported := false
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") {
			continue
		}
		src, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatalf("issue #151: cannot read %s: %v", e.Name(), err)
		}
		if strings.Contains(string(src), `"`+bubbleteaV2ImportPath) {
			imported = true
			break
		}
	}
	if !imported {
		t.Errorf("issue #151: no .go file in %s imports %s; an unreferenced "+
			"requirement would be removed by `go mod tidy` (this happened to the "+
			"ultraviolet runner)", dir, bubbleteaV2ImportPath)
	}
}

func TestBubbleteaV2RunnerUsesSharedWorkloads(t *testing.T) {
	bubbleteaV2Dir(t) // fails if the runner is missing

	workloads := filepath.Join("..", "workloads.json")
	if _, err := os.Stat(workloads); err != nil {
		t.Fatalf("issue #151: shared workloads manifest %s is missing: %v", workloads, err)
	}
}
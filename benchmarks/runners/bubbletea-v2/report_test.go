package bubbleteav2

import (
	"encoding/json"
	"flag"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/thebanri/limoni/benchmarks"
)

const implementation = "bubbletea-v2"

var output = flag.String("output", "", "dashboard report path")

type environment struct {
	benchmarks.Environment
	Target   string `json:"target"`
	Measures string `json:"measures"`
}

type workload struct {
	benchmarks.WorkloadReport
	Comparable bool `json:"comparable"`
}

type report struct {
	Implementation string      `json:"implementation"`
	Environment    environment `json:"environment"`
	Valid          bool        `json:"valid"`
	Workloads      []workload  `json:"workloads"`
}

func TestReport(t *testing.T) {
	dump := os.Getenv("BENCH_DUMP")
	if *output != "" && dump != "" {
		t.Fatal("use either -output or BENCH_DUMP")
	}
	if *output == "" && dump == "" {
		t.Skip("set -output or BENCH_DUMP to run the benchmark")
	}
	raw, err := os.ReadFile("../../workloads.json")
	if err != nil {
		t.Fatal(err)
	}
	var specs []benchmarks.WorkloadSpec
	if err := json.Unmarshal(raw, &specs); err != nil {
		t.Fatal(err)
	}
	text, err := benchmarks.LoadScene("../../scene.json")
	if err != nil {
		t.Fatal(err)
	}
	env := benchmarks.CurrentEnvironment(raw)
	env.BuildMode = "go test"
	r := report{
		Implementation: implementation,
		Environment: environment{
			Environment: env,
			Measures:    "Program.Send -> Update -> View -> renderer -> ANSI bytes, including synchronization",
		},
		Valid: true,
	}
	if dump == "" {
		// Go 1.25 test binaries omit dependencies from debug.ReadBuildInfo.
		cmd := exec.Command("go", "list", "-m", "charm.land/bubbletea/v2")
		cmd.Stderr = os.Stderr
		target, err := cmd.Output()
		if err != nil {
			t.Fatalf("reading Bubble Tea version: %v", err)
		}
		r.Environment.Target = strings.TrimSpace(string(target))
	}
	for _, s := range specs {
		draw, comparable := sceneFor(s, text, env.WarmupCount)
		drive(t, s, draw, 60, func(next func() []byte) error {
			if dump != "" {
				return benchmarks.DumpFrames(dump, implementation, s, next)
			}
			metrics := benchmarks.MeasureWorkloadWithWarmup(env.WarmupCount, s.Iterations, next)
			r.Workloads = append(r.Workloads, workload{s.Report(metrics), comparable})
			return nil
		})
	}
	if dump != "" {
		return
	}
	data, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(*output, append(data, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
}

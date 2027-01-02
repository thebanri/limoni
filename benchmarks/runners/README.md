# Cross-implementation benchmark runners

Each runner writes a `benchmarks.DashboardReport` compatible JSON document,
including implementation, environment, validity, warnings, workload specs and
summary metrics:

```json
{ "implementation": "...", "environment": {...}, "valid": true,
  "workloads": [{ "spec": {...}, "summary": {...} }] }
```

Every runner reads the 14 workloads in [the manifest](../workloads.json),
with `output_mode=memory` and `color_mode=truecolor`. Keep the Go modules
separate so importing Limoni does not pull in other frameworks. The Ratatui
runner requires Rust.

Run these commands from the repository root. Compare reports from the same
host, commit and build configuration. The [methodology](../../docs/benchmark-methodology.md)
explains which workloads can be compared.

```sh
mkdir -p benchmark-results
go run ./benchmarks/runners/limoni -output benchmark-results/limoni.json
go -C benchmarks/runners/bubbletea run . -output "$PWD/benchmark-results/bubbletea.json"
cargo run --release --manifest-path benchmarks/runners/ratatui/Cargo.toml -- benchmark-results/ratatui.json
go run ./benchmarks/runners/dashboard -output benchmark-results/dashboard.html \
  benchmark-results/limoni.json benchmark-results/bubbletea.json benchmark-results/ratatui.json
```

## Bubble Tea v2

The v2 runner uses Go 1.25's `testing/synctest` to advance the renderer's
ticker. It runs under `go test` so each workload gets its own virtual clock.
The [timing method](../../docs/benchmark-methodology.md#27-bubble-tea-v2)
explains what the wall clock measures. The v1 runner above remains separate.
Run the report from the same checkout and Go module cache used to build it.
The runner uses `go list -m` to include the selected Bubble Tea version.

```sh
mkdir -p benchmark-results
go -C benchmarks/runners/bubbletea-v2 test -count=1 -run '^TestReport$' . \
  -args -output "$PWD/benchmark-results/bubbletea-v2.json"
```

Use an absolute path because Go runs tests in the package directory. To
check the screen after the first 30 frames, run the following in a subshell
so `BENCH_DUMP` only applies to the screen check. This compares text and,
for `full-redraw-120x40`, the foreground and background of every cell.

```sh
(
  export BENCH_DUMP="$PWD/benchmark-results/screens"
  mkdir -p "$BENCH_DUMP"
  go run ./benchmarks/runners/limoni
  go -C benchmarks/runners/bubbletea-v2 test -count=1 -run '^TestReport$' .
  go -C benchmarks/runners/screens run . "$BENCH_DUMP" bubbletea-v2
)
```

Generate and replay the dumps on the same OS. On Unix, Bubble Tea v2.0.9
expects the terminal to return to the first column on a line feed when
input is disabled. The emulator uses that mode for Bubble Tea v2 only.
The files and byte counts retain exactly what the renderer wrote.

`./benchmarks/compare.sh` checks all four runners before timing them.
It leaves the ANSI dumps in the output directory under `screens/`.

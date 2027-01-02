#!/usr/bin/env bash
#
# Runs each implementation in the comparison three times and reports the median p50 per
# workload with its run-to-run spread.
#
# The runners take no -count flag: each executes the workload manifest once. A
# single run is not a result, so this invokes each three times, sequentially —
# running them concurrently would have them compete for the same cores and
# report contention as engine cost.
#
#   ./benchmarks/compare.sh [output-dir]
#
# Requires Go 1.25+, Rust and Python 3.

set -euo pipefail

repo_root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
cd "$repo_root"

out=${1:-benchmark-results/compare}
rounds=3

mkdir -p "$out/bin" "$out/runs"
# Absolute, because `go -C` resolves -o against the directory it changed into.
out=$(cd "$out" && pwd)

echo "building runners"
go build -o "$out/bin/limoni" ./benchmarks/runners/limoni
go -C benchmarks/runners/ultraviolet build -o "$out/bin/ultraviolet" .
go -C benchmarks/runners/bubbletea-v2 test -c -o "$out/bin/bubbletea-v2" .
cargo build --release --manifest-path benchmarks/runners/ratatui/Cargo.toml

ratatui_bin=${CARGO_TARGET_DIR:-benchmarks/runners/ratatui/target}/release/limoni-ratatui-runner

bubbletea_v2() {
  (cd benchmarks/runners/bubbletea-v2 &&
    "$out/bin/bubbletea-v2" -test.run '^TestReport$' "$@")
}

echo "checking screens"
unset BENCH_DUMP
(
  export BENCH_DUMP="$out/screens"
  mkdir -p "$BENCH_DUMP"
  "$out/bin/limoni"
  "$ratatui_bin"
  "$out/bin/ultraviolet"
  bubbletea_v2
  go -C benchmarks/runners/screens run . "$BENCH_DUMP" ultraviolet ratatui bubbletea-v2
)

for round in $(seq 1 "$rounds"); do
  echo "round $round/$rounds"
  "$out/bin/limoni" -output "$out/runs/limoni-$round.json" >/dev/null
  "$ratatui_bin" "$out/runs/ratatui-$round.json"
  "$out/bin/ultraviolet" -output "$out/runs/ultraviolet-$round.json" >/dev/null
  bubbletea_v2 -output "$out/runs/bubbletea-v2-$round.json"
done

echo
python3 - "$out/runs" "$rounds" <<'PY'
import json, pathlib, statistics, sys

runs = pathlib.Path(sys.argv[1])
rounds = int(sys.argv[2])
impls = ["limoni", "ratatui", "ultraviolet", "bubbletea-v2"]


def load(name):
    per_workload = {}
    for round_ in range(1, rounds + 1):
        report = json.loads((runs / f"{name}-{round_}.json").read_text())
        for workload in report["workloads"]:
            entry = per_workload.setdefault(
                workload["spec"]["name"],
                {"p50": [], "bytes": [], "comparable": workload.get("comparable", True)},
            )
            entry["p50"].append(workload["summary"]["P50NS"] / 1000.0)
            entry["bytes"].append(workload["summary"]["BytesPerFrame"])
    return per_workload


data = {name: load(name) for name in impls}
names = [w["spec"]["name"] for w in json.loads((runs / "limoni-1.json").read_text())["workloads"]]


def spread(values):
    median = statistics.median(values)
    return (max(values) - min(values)) / median * 100 if median else 0.0


header = ["workload", *impls, "R/L", "UV/L", "BT2/L"]
rows = []
for name in names:
    row, medians = [name], {}
    for impl in impls:
        values = data[impl][name]["p50"]
        medians[impl] = statistics.median(values)
        row.append(f"{medians[impl]:.1f}us+-{spread(values):.0f}%")
    # A runner marks a workload non-comparable when a ratio against it would
    # mislead. That verdict is per-runner: Ratatui withholding `resize` says
    # nothing about whether Limoni and Ultraviolet can be compared on it.
    for impl in impls[1:]:
        usable = data[impl][name]["comparable"] and medians["limoni"]
        row.append(f"{medians[impl] / medians['limoni']:.1f}x" if usable else "-")
    rows.append(row)

widths = [max(len(str(r[i])) for r in [header] + rows) for i in range(len(header))]
for r in [header] + rows:
    print("  ".join(str(c).ljust(widths[i]) for i, c in enumerate(r)))

varying = [
    f"{impl}/{name}: {data[impl][name]['bytes']}"
    for name in names
    for impl in impls
    if len(set(data[impl][name]["bytes"])) != 1
]
print()
print("bytes/frame varied across runs:", "; ".join(varying) if varying else "nowhere")
PY

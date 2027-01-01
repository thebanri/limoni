# Benchmarks

> 📐 **Read [`docs/benchmark-methodology.md`](benchmark-methodology.md) first.** It states which framework versions are measured, what the harness does and does not capture, and which comparison claims are currently unproven. The cross-framework runners target **Ratatui 0.30.2**, **Ultraviolet** (the cell renderer under Bubble Tea v2 and Lip Gloss v2) and **Bubble Tea v1.3.10**. There is **no Bubble Tea v2 runner**: nothing here links it, so no claim in this repository is a claim about v2 itself.

Limoni includes a standardized cross-implementation benchmark suite measuring real dirty diffing, partial invalidations, virtual scrolling, and memory allocations under standard virtual terminal conditions (120×40 cells = 4,800 cells).

Run benchmarks locally:
```bash
# Run Buffer Diff benchmarks (measured dirty and clean passes)
go test ./core/buffer -run '^$' -bench . -benchmem

# Run Widget & Layout benchmarks
go test ./benchmarks -run '^$' -bench . -benchmem

# Cross-framework comparison: builds each runner, runs all three three times,
# reports median latency with run-to-run spread, and suppresses every ratio the
# runners mark non-comparable. Needs a Rust toolchain for the Ratatui runner.
./benchmarks/compare.sh

# Generate HTML Comparison Dashboard
go run ./benchmarks/runners/dashboard -output benchmark-results/dashboard.html benchmark-results/limoni.json benchmark-results/bubbletea.json benchmark-results/ratatui.json
```

## Measured results

**AMD Ryzen 5 5600 (6C/12T), Linux 7.4.0, Go 1.27.5, `-count=3`, median.** Absolute
figures are hardware-dependent; what is meaningful is the ratio between commits on
one machine. Reproduce with the command above.

| Benchmark Operation | Measured Latency | Throughput | Allocations | Description |
| :--- | :--- | :--- | :--- | :--- |
| **`BenchmarkDiff_FullChanges`** | **`~62.0 µs`** | **~16,100 FPS** | **`0 B/op (0 allocs)`** | 100% full-screen cell mutation (4,800 cells) diffed against persistent double-buffer emitting ANSI escape stream |
| **`BenchmarkDiff_PartialChanges`** | **`~10.8 µs`** | **~92,400 FPS** | **`0 B/op (0 allocs)`** | 10% viewport mutation (480 cells across shifting rows) diffed against persistent double-buffer |
| **`BenchmarkDiff_NoChanges`** | **`~2.99 ns`** | **~334,000,000 FPS** | **`0 B/op (0 allocs)`** | Clean frame fast-path bypass when no buffer cells mutated |
| **`BenchmarkTextHeavyFrame`** | **`~34.1 µs`** | **~29,300 FPS** | **`0 B/op (0 allocs)`** | 40-line text dashboard rendering with unicode symbols and word wrapping across 120 columns |
| **`BenchmarkHundredLayers`** | **`~76.2 µs`** | **~13,100 FPS** | **`2 B/op (0 allocs)`** | 100 layered Block widgets evaluation and frame rendering (Ratatui hundred-layers parity) |
| **`BenchmarkTenThousandRowTable`** | **`~78.5 µs`** | **~12,700 FPS** | **`11 B/op (0 allocs)`** | Active selection scrolling through a 10,000-row table rendering visible rows |
| **`BenchmarkOneMillionRowVirtualScroll`**| **`~18.2 µs`** | **~54,900 FPS** | **`560 B/op (5 allocs)`** | Active virtual scrolling across 1,000,000 rows with viewport boundary pruning |
| **`BenchmarkMouseHitTest`** | **`~121 ns`** | **~8,260,000 ops/s** | **`0 B/op (0 allocs)`** | Hierarchical widget tree spatial hit testing across 100 click regions |
| **`BenchmarkAsyncUpdateBurst`** | **`~240 ns`** | **~4,160,000 msg/s** | **`7 B/op (0 allocs)`** | High-throughput Elm runtime async message dispatch |

> [!NOTE]
> **Re-measured 2027-01-01, all rows on one day.** `BenchmarkOneMillionRowVirtualScroll`
> was published at 2.7 ms: the benchmark asked the data source for as many rows
> as it had already scrolled past, so its cost grew with every iteration. Fixed,
> it takes 18 µs. Most other rows are a little slower than the table they
> replace, which was older than grapheme clusters, interned links and the
> scroll search; `BenchmarkDiff_PartialChanges` is faster because the diff skips
> unchanged rows (#55). What `cell.RuneWidth` and the scroll search used to cost
> is in [the methodology](benchmark-methodology.md#26-scroll-regions-and-ichdch-55).

> [!NOTE]
> **Transparency & Engineering Integrity Guarantee**:
> We do not use synthetic shortcuts, artificial buffer clears, or zero-offset static loops.
> - **Diff Benchmarks**: Run against a persistent double-buffer where cells genuinely mutate every single frame, forcing the full diff algorithm and ANSI encoder to run end-to-end.
> - **Scroll Benchmarks**: Actively cycle through rows (`Select((i * 7) % N)`), proving zero-overhead virtual window rendering under continuous scrolling.
> - **Hundred Layers**: Genuinely renders 100 overlapping `Block` widgets rather than a synthetic hit-test shortcut.

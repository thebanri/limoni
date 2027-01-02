# Benchmark Methodology

This document states exactly what Limoni's benchmark suite measures, what it does
not measure, and which comparison claims are currently supported by evidence.

Benchmarks published by a project about its own competitors are only as credible
as the methodology behind them. The purpose of this file is to make every number
in the README reproducible and every comparison auditable — including the places
where the comparison is currently out of date.

---

## 1. Current status at a glance

| Target | Version measured | Status |
| :--- | :--- | :--- |
| Limoni | this commit | ✅ Current |
| Bubble Tea | **v1.3.10** | ⚠️ **Stale.** Bubble Tea v2 rebuilt its renderer on [Ultraviolet](https://github.com/charmbracelet/ultraviolet). v1 numbers do not describe v2. |
| Bubble Tea v2 | **v2.0.9** | ✅ **Measured**, the whole program and its renderer. [§2.7](#27-bubble-tea-v2); three runs, one machine. v2.4.2 needs Go 1.26 and is not measured. |
| Ultraviolet | **v0.0.0-20260910203606** | ✅ **Measured** via `uv.TerminalRenderer`, fed as Bubble Tea v2.4.2 feeds it. [§2.4](#24-ultraviolet); three runs, one machine. |
| Ratatui | **0.30.2** | ✅ **Measured** on a rebuilt runner. [§2.5](#25-ratatui); three runs, one machine. |

**Consequence:** any README statement comparing Limoni's rendering architecture to
"Bubble Tea" or "Lip Gloss" without a version qualifier should be read as
**"Bubble Tea v1 / Lip Gloss v1"**. What is measured of v2 is v2.0.9, in
[§2.7](#27-bubble-tea-v2).

Until #164 the `full-redraw-120x40` scene had different colours on each side:
Limoni drew the default ones, Ratatui indexed ones and Ultraviolet RGB. Limoni's
377 bytes a frame, and the 8.8× and 3.1× published with v0.18.0, came from that
scene. The runners now draw the same RGB colours and check them in the emulator;
Limoni sends 1,032 bytes.

---

## 2. What the suite consists of

There are three independent layers. They answer different questions and should
not be conflated.

### 2.1 Go micro-benchmarks (`go test -bench`)

Standard Go benchmarks run by `testing`. These produce the `ns/op`, `B/op` and
`allocs/op` figures in the README table.

```bash
# Buffer diff engine (dirty and clean passes)
go test ./core/buffer -run '^$' -bench . -benchmem

# Widget, layout and frame-level workloads
go test ./benchmarks -run '^$' -bench . -benchmem

# Individual widget draw paths
go test ./widgets -run '^$' -bench . -benchmem
```

These are **intra-project** measurements. They compare Limoni against itself
across commits. They involve no other framework and make no cross-framework
claim.

### 2.2 Cross-framework runners (`benchmarks/runners/`)

Each runner reads the workload manifest and emits JSON.

| Runner | Path | Toolchain |
| :--- | :--- | :--- |
| Limoni | `benchmarks/runners/limoni` | this module |
| Bubble Tea v1 | `benchmarks/runners/bubbletea` | separate Go module |
| Bubble Tea v2 | `benchmarks/runners/bubbletea-v2` | separate Go module (Go ≥ 1.25 for `testing/synctest`) |
| Ratatui | `benchmarks/runners/ratatui` | Cargo crate |
| Ultraviolet | `benchmarks/runners/ultraviolet` | separate Go module (needs Go ≥ 1.25) |

> ⚠️ **These runners do not all measure the same pipeline.** The v1 Bubble Tea
> runner measures view-string construction only; the Limoni runner measures
> drawing *plus* the full ANSI diff. Any Limoni-vs-Bubble-Tea-v1 ratio therefore
> compares different amounts of work and should not be quoted as a like-for-like
> speedup. §2.4 explains what was done about it.

The comparison script builds Limoni, Ratatui, Ultraviolet and Bubble Tea v2
and checks that their screens match. It then runs each three times in
sequence and prints the median p50 per workload
with its run-to-run spread. It omits ratios for non-comparable workloads.

```bash
./benchmarks/compare.sh
```

To run individual commands from the repository root, create the output
directory first.

```sh
mkdir -p benchmark-results
go run ./benchmarks/runners/limoni -output benchmark-results/limoni.json

go -C benchmarks/runners/bubbletea-v2 test -count=1 -run '^TestReport$' . \
  -args -output "$PWD/benchmark-results/bubbletea-v2.json"

go -C benchmarks/runners/bubbletea run . -output "$PWD/benchmark-results/bubbletea.json"
cargo run --release --manifest-path benchmarks/runners/ratatui/Cargo.toml -- benchmark-results/ratatui.json
go -C benchmarks/runners/ultraviolet run . -output "$PWD/benchmark-results/ultraviolet.json"
```

The comparison script checks the `comparable` flag in each competitor's
report. Sections 2.4, 2.5 and 2.7 explain the exclusions.

### 2.3 Comparison dashboard

```bash
go run ./benchmarks/runners/dashboard \
  -output benchmark-results/dashboard.html \
  benchmark-results/limoni.json \
  benchmark-results/bubbletea.json \
  benchmark-results/ratatui.json
```

### 2.4 Ultraviolet

`benchmarks/runners/ultraviolet` measures `uv.TerminalRenderer` from
`github.com/charmbracelet/ultraviolet`, the cell-based diffing layer under
Bubble Tea v2 and Lip Gloss v2. It is set up as Bubble Tea v2.4.2 sets it up
in `cursed_renderer.go`: full screen, scroll optimization on, and a row whose
text did not change since the last frame is neither drawn nor diffed.

It exists because of a fairness problem in the v1 runner:

> **The v1 Bubble Tea runner and the Limoni runner do not measure the same
> pipeline.** The v1 runner measures `Model.Update` + `Model.View` — building the
> output string — and never invokes Bubble Tea's renderer, so diffing and ANSI
> encoding are excluded. The Limoni runner measures widgets drawing into a cell
> buffer **and** the full `buffer.Diff` that emits the escape sequences.
> Any Limoni-vs-v1 ratio therefore compares different amounts of work.

#### Why this is not labelled "Bubble Tea v2"

It measures what it links, and **it does not link Bubble Tea**. A Bubble Tea
program also pays for its runtime, message dispatch and view construction, none
of which is exercised here. The report's `target` field carries the exact
module version, read from the binary's build info rather than typed by hand.

Measured here: `github.com/charmbracelet/ultraviolet
v0.0.0-20260910203606-6c9e17dc7a16`, the newest commit that builds with Go
1.25, which every module in this repository has to. Later ones, and Bubble Tea
v2.4.2 itself, declare `go 1.26.0`.

#### Comparable workloads

Three runs per implementation, 1,000 frames each, run sequentially on one
machine: AMD Ryzen 5 5600, Linux 7.4.0, Go 1.27.5, 2027-01-02. The figure is
the median p50 across the three runs; ± is the full spread,
`(max − min) / median`. Both sides use every encoding they have.

| Workload | Limoni | Ultraviolet | ratio | Limoni bytes/frame | UV bytes/frame |
| :--- | ---: | ---: | ---: | ---: | ---: |
| `typing` | **3.2 µs ±2%** | 7.8 µs ±1% | 2.4× | 7 | **1** |
| `hundred-layers` | **91.2 µs ±0%** | 328.6 µs ±0% | 3.6× | **688** | 2214 |
| `unicode-emoji` | **41.4 µs ±0%** | 205.3 µs ±0% | 5.0× | **2089** | 2505 |
| `text-heavy-120x40` | **90.0 µs ±1%** | 483.5 µs ±1% | 5.4× | **4969** | 5696 |
| `virtual-1000000` | **41.6 µs ±1%** | 225.1 µs ±0% | 5.4× | **224** | 262 |
| `log-append` | **32.7 µs ±0%** | 194.0 µs ±2% | 5.9× | 57 | **48** |
| `resize` | **35.2 µs ±0%** | 257.8 µs ±0% | 7.3× | **2513** | 3014 |
| `full-redraw-120x40` | **55.6 µs ±2%** | 482.1 µs ±0% | 8.7× | **1032** | 6303 |
| `single-cell-update` | **2.1 µs ±1%** | 52.2 µs ±5% | 25.1× | 4 | **3** |

Byte counts were identical across all three runs for every workload and every
implementation.

**Where Limoni loses.** In bytes, on the three smallest changes: Ultraviolet
trusts where the last frame left the cursor, and Limoni addresses it again in
every frame, so that stray output cannot misplace the next one. Since #165 a
typed letter is 7 bytes, a changed cell 4 and a line added to a log 57; they were
9, 7 and 71. These are the diff's bytes: a real terminal adds synchronized output
to frames longer than 128.

**Text that did not change.** `typing` is a screen of text in which one line
gains a letter. On 2027-01-01 Limoni lost it, 18.8 µs to 7.9 µs: it split all
24 rows into grapheme clusters again in every frame, where Bubble Tea compares
rows of text first and leaves one to draw. Since then the buffer keeps the
cells a string came out as, and copies them when the same string comes to the
same place on cleared cells (`core/buffer/memo.go`). Both sides now skip that
work, so `typing` times what is left. New text gained too, because on cleared
cells there is no style to merge with and no wide character to cut:
`text-heavy-120x40`, whose rows are new in every frame, took 118.6 µs before.
Ratatui keeps nothing of the kind and splits every row, which is most of its
ratio on `typing`.

#### Workloads that are *not* comparable

Reported by the runner for completeness, never quoted as ratios.

| Workload | Limoni | Ultraviolet | Why |
| :--- | ---: | ---: | :--- |
| `table-10000` | 108.9 µs ±0% | 189.6 µs ±1% | Ultraviolet has no table. Limoni draws a grid and moves a selection bar; the other side scrolls plain rows. |
| `empty-frame` | 0.0 µs ±0% | 0.0 µs ±25% | Both return before doing anything. |
| `mouse-hit-test` | 0.9 µs ±23% | 52.6 µs ±0% | Limoni has spatial hit-testing; Ultraviolet has none. The figure is a one-line repaint. |
| `async-update-burst` | 0.1 µs ±14% | 52.9 µs ±3% | Measures Limoni's Elm-runtime dispatch. Ultraviolet has no runtime. |
| `native-image-capability` | 8.8 µs ±1% | 52.5 µs ±1% | A capability comparison, per [§3](#workload-fairness-caveats). |

#### Withdrawn: 3.3×–37×

Until 2027-01-01 this section said Limoni was 3.3× to 36.7× faster. Those
ratios are withdrawn. Reading the bytes each runner wrote, rather than its
timings, showed four faults:

1. **The screens were different.** In `text-heavy-120x40` and `unicode-emoji`,
   the source of the 36.7×, Limoni drew a single paragraph of 76 characters
   and Ultraviolet filled 40 and 24 lines. `hundred-layers` had borders on one
   side only, `resize` did not resize on the other.
2. **Seven of the twelve workloads wrote 0 bytes on Limoni's side.** The text
   never changed, so they timed an unchanged frame.
3. **The wrong layer.** The runner drove `uv.TerminalScreen`, described here as
   the layer a Bubble Tea v2 program drives. It is not: Bubble Tea drives
   `TerminalRenderer`. `TerminalScreen` copies every cell on every frame and
   never turns scroll optimization on, which put a floor of ~88 µs under every
   figure.
4. **Nothing checked any of this.** Now each runner draws the text in
   `benchmarks/scene.json`, and `benchmarks/runners/screens` plays the bytes of
   all three into a terminal emulator and fails, in CI, when the screens
   differ. CI also fails when a comparable workload writes nothing.

Two scenes were added, `log-append` and `typing`, because they are what a
terminal program does most.

Measuring text that changes also found work to do in Limoni: `Paragraph`
allocated 929 times a frame to wrap it (now none), and the diff wrote cursor
addresses between words and did not scroll a list whose row numbers changed.
The table above is after those fixes and the text copy. Before any of them
`text-heavy-120x40` took 225 µs, `unicode-emoji` 94 µs, and `virtual-1000000` wrote 706 bytes a frame.

#### What these numbers do and do not show

- **They are one machine and one day.**
- **Per-frame cost matters less for a Bubble Tea app than the ratios suggest.**
  Several model changes can share one render tick.
- **Byte counts are the more interesting column.** Emitted bytes, not CPU
  time, decide how a program feels over SSH. The counts are close on most
  comparable screens, with `full-redraw` and `hundred-layers` the exceptions.
- **Allocation counts are not directly comparable** and are omitted above:
  Limoni's runner reuses buffers it owns, and the other allocates a `Cell` per
  glyph because that is Ultraviolet's API shape.

#### The 4,700× that was a harness bug

The first version of this runner drove `TerminalRenderer` directly and reported
that Limoni was **4,700× faster** on `empty-frame`. That figure was an artifact
of the harness and says nothing about either library.

`TerminalRenderer` returns early when no line is marked as touched. The harness
never cleared those marks, so every frame re-scanned the whole buffer: an
unchanged frame took ~195 µs, and ~42 ns once they were cleared. The fix at the
time was to go through `TerminalScreen`, which clears them (commit `82d52c2`),
and brought the faults above; the runner now drives the renderer and clears the
marks itself.

This is where the rule this document follows comes from: *a number that looks
too good is a bug in the harness until proven otherwise.* 36.7× should have met
it.

#### Reproducing

```bash
./benchmarks/compare.sh

# what each runner draws, compared
export BENCH_DUMP=$(mktemp -d)
go run ./benchmarks/runners/limoni
go -C benchmarks/runners/ultraviolet run .
(cd benchmarks/runners/ratatui && cargo run --release)
go -C benchmarks/runners/screens run . "$BENCH_DUMP"
```

### 2.5 Ratatui

`benchmarks/runners/ratatui` measures Ratatui 0.30.2 through
`CrosstermBackend` writing into an in-memory sink, behind a `Viewport::Fixed`
so no tty is required. The measured pipeline is cells in, diffed ANSI bytes
out — the same pipeline the Limoni runner measures.

#### Comparable workloads

Three runs per implementation, 1,000 frames each, run sequentially on one
machine (as above), rustc 1.99.0. Median p50 across the three runs; ± is the
full spread.

| Workload | Limoni | Ratatui 0.30.2 | ratio | Limoni bytes/frame | Ratatui bytes/frame |
| :--- | ---: | ---: | ---: | ---: | ---: |
| `hundred-layers` | **91.2 µs ±0%** | 108.6 µs ±1% | 1.2× | **688** | 1010 |
| `log-append` | **32.7 µs ±0%** | 96.5 µs ±2% | 3.0× | **57** | 1109 |
| `unicode-emoji` | **41.4 µs ±0%** | 128.8 µs ±1% | 3.1× | **2089** | 3778 |
| `full-redraw-120x40` | **55.6 µs ±2%** | 175.7 µs ±1% | 3.2× | **1032** | 6388 |
| `virtual-1000000` | **41.6 µs ±1%** | 138.6 µs ±1% | 3.3× | **224** | 731 |
| `text-heavy-120x40` | **90.0 µs ±1%** | 326.6 µs ±0% | 3.6× | **4969** | 7635 |
| `resize` | **35.2 µs ±0%** | 203.8 µs ±0% | 5.8× | **2513** | 7153 |
| `single-cell-update` | **2.1 µs ±1%** | 16.4 µs ±0% | 7.9× | **4** | 32 |
| `typing` | **3.2 µs ±2%** | 57.1 µs ±3% | 17.7× | **7** | 34 |

Ratatui carries a ~15 µs floor on every workload and never emits fewer than 25
bytes a frame: `Terminal::draw` resets the back buffer and the backend writes
cursor-visibility and positioning sequences unconditionally. That floor is
inherent to the engine, not to this harness. `virtual-1000000` goes through
Ratatui's `Table`, which also solves column widths every frame; Limoni's side
draws prepared rows.

#### Not comparable

| Workload | Limoni | Ratatui 0.30.2 | Why |
| :--- | ---: | ---: | :--- |
| `table-10000` | 108.9 µs ±0% | 2723.3 µs ±2% | Structural, not like-for-like. Limoni's `Table` holds its rows and redraws the visible window; Ratatui's `Table` takes ownership of a row iterator, so an application rebuilds all 10,000 rows every frame. That is idiomatic Ratatui, not a harness artifact — but it is a different amount of work. |
| `empty-frame` | 0.0 µs ±0% | 15.0 µs ±0% | Limoni has a clean-frame fast path keyed off a dirty flag; Ratatui rescans the buffer unconditionally. |
| `mouse-hit-test` | 0.9 µs ±23% | 19.5 µs ±0% | Limoni has spatial hit-testing; Ratatui has none. The Ratatui figure is a one-block repaint. |
| `async-update-burst` | 0.1 µs ±14% | 15.5 µs ±0% | Measures Limoni's Elm-runtime dispatch. Ratatui has no runtime to exercise. |
| `native-image-capability` | 8.8 µs ±1% | 19.9 µs ±2% | Limoni ships graphics protocols in-tree; Ratatui requires a third-party crate. |

#### What earlier runners got wrong

Numbers from before 2027-01-01 should not be compared with the table above.
The text scenes drew one line that never changed, on both sides, so they timed
an unchanged frame ([§2.4](#withdrawn-3337)).

The 0.29 runner had four more defects: it made up its byte counts
(`cell.symbol().len() + 10` summed over every cell), drew one unchanging glyph
in `full-redraw-120x40` and nothing at all in `hundred-layers`, built fixtures
inside the timed region, and did not scroll `table-10000`.

Fixing `hundred-layers` in its successor showed Ratatui ahead, 106 µs against
164. That sent a profiler at Limoni's draw path, where `cell.RuneWidth` was 39%
of a layered frame; it answers from a table now and the result reversed.

#### A worked example of the harness-bug rule

An intermediate revision of this runner reported `resize` at 1106 µs on 0.30
against 57 µs on 0.29 — a 1807% regression, reproducible to ±3% across three
runs. It was withheld rather than published, on the rule that a number that
extreme is a harness bug until proven otherwise. It was a harness bug.

0.30 added `clear_fixed_viewport`, which calls `backend.size()` on every
viewport clear, and therefore on every resize. Through `CrosstermBackend` that
is an `ioctl` against the controlling terminal — roughly a millisecond when
something answers, and `EAGAIN` on CI, where no `TERM` is set. The runner had
been paying a terminal round-trip per frame and calling it Ratatui's cost. It
was caught by CI failing outright, not by the number looking wrong; the run had
been green locally: compiling is not verifying.

With the size query answered from a fixed value — which is what an in-memory
benchmark must do — `resize` on 0.30 was 97.5 µs against 0.29's 57 µs, a 1.7×
increase from the extra clearing work 0.30 genuinely does. Reproducibility was no defence here: the
wrong number was stable to ±3% precisely because the terminal answered
consistently.

#### Reproducing

```bash
cd benchmarks/runners/ratatui
cargo run --release -- ../../../benchmark-results/ratatui.json
```

The report's `ratatui_version` field is stamped from `Cargo.lock` at build time
by `build.rs`, so the version label cannot drift from what was linked.

---

### 2.6 Scroll regions and ICH/DCH (#55)

The diff can move rows that scrolled (DECSTBM + SU/SD) and shift text within
a row (ICH/DCH). Applications get both by default; the Limoni runner had
neither, so no published byte count included them. Turning them on in the
runner is what this section measures: Limoni only, three runs each, same
machine, 2026-10-04. The workloads have changed since
([§2.4](#withdrawn-3337)): these rows compare with each other only.

| Workload | off, before | on, before the fix | on, now | bytes/frame |
| :--- | ---: | ---: | ---: | ---: |
| `single-cell-update` | 9.8 µs ±11% | 26.9 µs ±0% | 4.0 µs ±8% | 7 |
| `text-heavy-120x40` | 13.9 µs ±1% | 56.0 µs ±3% | 9.5 µs ±12% | 0 |
| `unicode-emoji` | 6.5 µs ±25% | 23.2 µs ±3% | 4.7 µs ±11% | 0 |
| `native-image-capability` | 10.7 µs ±6% | 26.8 µs ±3% | 8.2 µs ±24% | 0 |
| `virtual-1000000` | 88.4 µs ±3% | 130.1 µs ±6% | 84.3 µs ±8% | 0 |
| `hundred-layers` | 79.5 µs ±0% | 99.0 µs ±0% | 79.5 µs ±2% | 110 |
| `resize` | 11.7 µs ±5% | 12.2 µs ±5% | 11.9 µs ±12% | 162 |
| `full-redraw-120x40` | 56.3 µs ±0% | 98.3 µs ±0% | **58.8 µs ±0%** | 377 |
| `table-10000` | 93.2 µs ±0% | 154.9 µs ±1% | **111.3 µs ±0%** | 298 (339 before the fix) |

**Turning them on found a bug.** The scroll search hashed every row of both
buffers on every frame, whether anything had scrolled or not, with FNV over
each field of each cell: a one-cell update cost 26.9 µs instead of 9.8, and
every application paid it, because applications have the option on. It now
counts changed rows with a memory compare first and stops when fewer than two
changed, rules out the remaining frames by a key of each row's first eight
cells, hashes with `maphash` only when a scroll is still possible, and tries
only the shifts the keys allow. The diff also skips unchanged rows with one
memory compare each, which is what made most workloads faster than with the
option off. `table-10000` sent *more* bytes with scroll regions (339 against
298): the selection bar moving down the table matched many rows shifted, but
in place each of them differed in a few digits only. A scroll is now taken
only when it writes fewer cells than the plain diff would.

**Where it is still slower.** `table-10000` costs 111.3 µs against 93.2 µs
with the option off, and `full-redraw-120x40` 58.8 against 56.3. In both the
content really moves, so the search runs, finds a shift, and the cost check
then turns it down. That is the price of looking. Where scrolling pays is a log
gaining a line: 1,189 bytes become
125 for an 80×24 frame (`core/buffer/vt_test.go`), and the diff with the
option on handles that case in 29 µs (`BenchmarkDiff_ScrollRegions_LogScroll`).

### 2.7 Bubble Tea v2

The runner links `charm.land/bubbletea/v2` v2.0.9, the newest stable release
that builds with the repository's Go 1.25 toolchain. It reports the selected
module version in `environment.target`. The numbers in §2.4 still describe
Ultraviolet alone.

Bubble Tea renders on a ticker. Sending a burst of updates can collapse
several views into one frame. Waiting for each tick in real time would put a
floor of about 16.7 ms on a frame at 60 Hz.

The runner starts one `tea.Program` per workload in a Go
[`testing/synctest`](https://pkg.go.dev/testing/synctest) bubble and discards
its initial blank screen. For each frame it sends one message, waits for
`Update` and `View` to finish, advances virtual time by one tick, then waits
for the renderer to finish. This also works when a frame emits zero bytes,
as can happen when typing a trailing space.

The benchmark clock runs **outside** the bubble. It measures elapsed time
from sending the frame request to receiving the ANSI bytes in memory,
including channel transfers and synchronization. The same program handles
the ten warmup frames and the 1,000 measured frames. This measures the cost
of driving and rendering a frame. It excludes the timer delay and terminal I/O.
Advancing ticks can change CPU scheduling and cache reuse. These timings
cannot predict CPU usage at a real frame rate.

The nine text screens checked by `benchmarks/runners/screens` are comparable.
The other five workloads report `comparable: false`. A blank view emits a
clear sequence, the table lacks Limoni's grid and selection, and a one-line
repaint stands in for mouse hit testing, asynchronous dispatch and native
images. The comparison script omits ratios for these five cases.

Three runs per implementation in the same sitting as §2.4 and §2.5:

| Workload | Limoni | Bubble Tea v2.0.9 | ratio | Limoni bytes/frame | v2.0.9 bytes/frame |
| :--- | ---: | ---: | ---: | ---: | ---: |
| `hundred-layers` | **91.2 µs ±0%** | 254.4 µs ±2% | 2.8× | **688** | 2212 |
| `unicode-emoji` | **41.4 µs ±0%** | 264.1 µs ±1% | 6.4× | **2089** | 2092 |
| `virtual-1000000` | **41.6 µs ±1%** | 272.6 µs ±1% | 6.6× | **224** | 257 |
| `text-heavy-120x40` | **90.0 µs ±1%** | 596.3 µs ±3% | 6.6× | **4969** | 5009 |
| `log-append` | **32.7 µs ±0%** | 234.6 µs ±3% | 7.2× | 57 | **48** |
| `resize` | **35.2 µs ±0%** | 294.9 µs ±1% | 8.4× | **2513** | 2582 |
| `full-redraw-120x40` | **55.6 µs ±2%** | 605.5 µs ±1% | 10.9× | **1032** | 6304 |
| `typing` | **3.2 µs ±2%** | 127.1 µs ±1% | 39.4× | 7 | **1** |
| `single-cell-update` | **2.1 µs ±1%** | 146.9 µs ±2% | 70.6× | 4 | **3** |

A whole program against a draw and a diff is not the same amount of work: v2
also delivers a message, calls `Update` and joins the view into a string. The
harness itself is a small part of it, since a frame that changes nothing takes
3.1 µs ±4%. v2.0.9 is not the newest release, and nothing here speaks for v2.4.2.

Bubble Tea sends fewer bytes on the three smallest changes, for the reason given
in [§2.4](#24-ultraviolet).

See the [runner instructions](../benchmarks/runners/README.md#bubble-tea-v2)
to generate the report or compare the actual terminal output.

## 3. Workloads

The cross-framework runners implement these scenarios. A scenario is only
comparable across frameworks when both runners in a pair implement it in the
idiomatic style of their own framework — not when one is hand-optimised.

| Workload | What it exercises |
| :--- | :--- |
| `empty-frame` | Clean-frame fast path: no cells mutated |
| `full-redraw-120x40` | Every cell in a 120×40 viewport mutated |
| `single-cell-update` | Minimal dirty region, worst case for diff overhead |
| `text-heavy-120x40` | 40 lines of wrapped text, a different page every frame |
| `unicode-emoji` | 24 lines with wide characters and emoji, a different page every frame |
| `table-10000` | Scrolling selection through a 10,000-row table |
| `virtual-1000000` | A list of 1,000,000 rows, scrolled five rows a frame |
| `mouse-hit-test` | Spatial hit-testing across 100 click regions |
| `hundred-layers` | 100 overlapping widgets (Ratatui parity scenario) |
| `resize` | A screen of text drawn at alternating sizes |
| `async-update-burst` | Elm-runtime message dispatch throughput |
| `native-image-capability` | Graphics-protocol encode path |
| `log-append` | A log gaining one line a frame |
| `typing` | One letter a frame typed under a screen of text |

### Workload fairness caveats

Not every scenario has an equivalent in every framework, and where it does not,
the comparison is structural rather than like-for-like:

- **`mouse-hit-test`** — Limoni has built-in spatial hit-testing; Bubble Tea and
  Ratatui do not. The runners implement the closest equivalent the framework
  offers. This measures *"what does this cost in each framework"*, not
  *"whose implementation of the same algorithm is faster"*.
- **`virtual-1000000`** — depends on whether the framework provides virtual
  paging at all. Where it does not, the runner implements the naive approach a
  user would realistically write.
- **`native-image-capability`** — Limoni ships graphics protocols in-tree;
  the comparison targets require third-party crates/modules.

When reading the dashboard, treat these three as *capability* comparisons and the
rest as *performance* comparisons.

---

## 4. Measurement rules

The harness (`benchmarks/metrics.go`) follows these rules:

- **Warm-up.** `MeasureWorkloadWithWarmup` runs untimed iterations before
  recording, so JIT-free but cache-cold effects are excluded.
- **Encoding capabilities are pinned, not sniffed.** The runners enable
  truecolor, `ECH` and `REP` explicitly. In a real application `REP` is gated
  on terminal support, because a terminal without it prints the escape instead
  of obeying it; pinning it here keeps the comparison from depending on which
  terminal happened to launch the benchmark.
- **Persistent double buffer.** Diff benchmarks mutate a buffer that persists
  across iterations. The diff algorithm and the ANSI encoder both run end-to-end
  every iteration; there is no artificial `Clear()` that would let the diff
  short-circuit.
- **Real scrolling.** Table and virtual-scroll benchmarks advance the selection
  (`Select((i * 7) % N)`) rather than re-rendering a static window.
- **Real layering.** `hundred-layers` renders 100 overlapping `Block` widgets.
- **Allocation accounting.** `MeasureWorkloadWithStats` captures heap deltas via
  `runtime.MemStats`; Go benchmarks report `-benchmem` figures directly.
- **Repetitions.** The Go micro-benchmarks run under `-count=3` in CI. The
  cross-framework runners have no such flag — each executes the manifest once —
  so they are invoked three times in sequence and the published figure is the
  median p50 across runs, carrying the full spread. Single-run numbers are not
  published.

### What is *not* measured

These are real costs that the current suite does not capture. They are listed
here so the numbers are not over-read:

- **Terminal write bandwidth over a network.** Every runner writes to an
  in-memory sink, not to a PTY or an SSH channel. Byte counts are recorded, but
  no scenario measures end-to-end latency over a real link. This matters:
  emitted-byte volume, not CPU time, dominates TUI responsiveness over SSH.
- **Startup and teardown cost.** Raw-mode entry, capability detection and
  alternate-screen setup are excluded.
- **Steady-state memory footprint.** Only per-iteration allocation deltas are
  recorded, not resident set size.
- **Perceived smoothness.** No frame-pacing or jitter distribution is reported;
  the suite publishes means, not percentiles. A framework with a lower mean and
  a worse p99 would look better here than it feels.

---

## 5. Reproducing the published numbers

The README table was recorded on an AMD Ryzen / EPYC class CPU at a 120×40
viewport. To reproduce:

```bash
go test ./core/buffer ./benchmarks ./widgets -run '^$' -bench . -benchmem -count=3
```

Absolute figures are hardware- and terminal-dependent. **Ratios between
consecutive commits on the same machine are the meaningful signal; absolute
`ns/op` values copied from this table onto different hardware are not.**

CI enforces allocation budgets on the hot paths rather than latency thresholds,
because latency on shared CI runners is too noisy to gate on. See the
`Verify Zero-Allocation Hot Paths` step in `.github/workflows/ci.yml`.

---

## 6. Open work

To make the cross-framework comparison current again:

1. ~~**Add a Bubble Tea v2 runner.**~~ The [v2 runner](#27-bubble-tea-v2)
   drives a full program. The v1 runner remains available for historical
   comparisons. Same-host results are in [§2.7](#27-bubble-tea-v2); v2.4.2 waits
   on a Go 1.26 floor.
2. ~~**Bump the Ratatui runner to 0.30.**~~ Done — see [§2.5](#25-ratatui). Most
   of the work was in the harness, which was measuring fabricated byte counts
   and two scenes that did not match their Limoni counterparts. The 0.30 backend
   changes did reach the runner in the end: driving `CrosstermBackend` directly
   compiled and ran locally but failed on CI with `EAGAIN`, because with no
   `TERM` set crossterm queries the terminal for the cursor position and waits
   for a reply that never arrives. It now wraps that in a `FixedBackend`
   implementing `Backend` with 0.30's associated `Error` type and
   `clear_region()`, answering size and cursor queries from fixed values.
   **Still open:** root-cause the `resize` regression flagged in §2.5 before any
   0.30 number for that workload is published.
3. **Add an emitted-bytes-per-frame column.** This is the metric that predicts
   SSH responsiveness and is currently the largest gap between what the suite
   measures and what users feel.
4. **Publish the hardware profile** (CPU model, Go version, OS, terminal) beside
   each result set in `benchmark-results/`, so runs from different machines are
   never silently compared.

Until items 1 and 2 land, every cross-framework claim in the README must carry an
explicit version label.

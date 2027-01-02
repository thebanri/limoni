# What each benchmark runner does

One line per workload in `benchmarks/workloads.json`. The text comes from
`benchmarks/scene.json`, is formatted before the clock starts, and is the same
in the Limoni, Ultraviolet, Ratatui and Bubble Tea v2 runners. The comparison
script checks the nine comparable screens with `benchmarks/runners/screens`,
including both colours on the full redraw. How to read the results is in
[benchmark-methodology.md](benchmark-methodology.md).

| Workload | What is drawn each frame |
| :--- | :--- |
| `empty-frame` | A blank screen. Bubble Tea v2 emits a clear sequence. |
| `full-redraw-120x40` | 4,800 cells of one letter; the letter and the colours change. |
| `single-cell-update` | One line whose first letter alternates. |
| `text-heavy-120x40` | The next of 16 pages of 40 lines. Limoni and Ratatui wrap it in a `Paragraph`; Ultraviolet has no widgets and writes the lines. |
| `unicode-emoji` | The same with 24 lines of CJK, emoji and symbols. |
| `table-10000` | Limoni and Ratatui: a 10,000-row table whose selection moves seven rows. Ultraviolet: plain rows scrolling. Not comparable. |
| `virtual-1000000` | 40 rows of a long list, five rows further on. Limoni: `VirtualDataView`. Ratatui: a `Table` of the visible rows. |
| `mouse-hit-test` | Limoni: a click resolved among 100 regions. The others repaint one line. Not comparable. |
| `hundred-layers` | 100 overlapping 10×3 boxes with borders and titles, all moved by one cell. |
| `resize` | A screen of text at 80×24 and 100×34 in turn. |
| `async-update-burst` | Limoni: a message sent to a running program. The others repaint one line. Not comparable. |
| `native-image-capability` | Limoni: a picture placed through a graphics protocol. Not comparable. |
| `log-append` | 40 log lines, moved up by one, with a new one at the bottom. |
| `typing` | A screen of text over a prompt that gains a letter. |

Bubble Tea v2 sends a message for each frame and renders the resulting
view into memory. It reports the blank view, plain table rows and three
one-line fallback scenes as non-comparable.

The Bubble Tea v1.3.10 runner builds `View()` strings of its own for the same
names. It never reaches a renderer, so none of its numbers are compared.

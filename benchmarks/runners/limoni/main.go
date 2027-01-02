package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/thebanri/limoni/benchmarks"
	"github.com/thebanri/limoni/core/buffer"
	"github.com/thebanri/limoni/core/cell"
	"github.com/thebanri/limoni/core/driver"
	"github.com/thebanri/limoni/core/engine"
	"github.com/thebanri/limoni/core/terminal"
	"github.com/thebanri/limoni/widgets"
)

// benchmarkVirtualDataSource stands for 1,000,000 rows; the ones a run reaches
// are formatted up front, as in the other runners.
type benchmarkVirtualDataSource struct{ rows []widgets.Row }

func (benchmarkVirtualDataSource) RowCount(context.Context) (int, error) { return 1000000, nil }
func (s benchmarkVirtualDataSource) RowAt(_ context.Context, index int) (widgets.Row, error) {
	return s.rows[index], nil
}
func (s benchmarkVirtualDataSource) RowID(index int) widgets.RowID { return s.rows[index].ID }

type benchmarkModel struct{ ready chan struct{} }

func (m *benchmarkModel) Init() []engine.Cmd                  { close(m.ready); return nil }
func (*benchmarkModel) Update(engine.Msg) engine.UpdateResult { return engine.UpdateResult{} }
func (*benchmarkModel) View(*terminal.Frame)                  {}

func main() {
	output := flag.String("output", "limoni.json", "dashboard report path")
	flag.Parse()

	// Load specs from workload manifest
	manifestPath := "benchmarks/workloads.json"
	if _, err := os.Stat(manifestPath); os.IsNotExist(err) {
		manifestPath = "../../workloads.json"
	}
	if _, err := os.Stat(manifestPath); os.IsNotExist(err) {
		manifestPath = "../../../workloads.json"
	}
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		panic(err)
	}
	var specs []benchmarks.WorkloadSpec
	if err := json.Unmarshal(data, &specs); err != nil {
		panic(err)
	}

	scene, err := benchmarks.LoadScene(filepath.Join(filepath.Dir(manifestPath), "scene.json"))
	if err != nil {
		panic(err)
	}
	dumpDir := os.Getenv("BENCH_DUMP") // see benchmarks/runners/screens

	// Ultraviolet emits ECH/REP too, so enabling them here compares the same
	// class of encoding rather than handicapping one side. Truecolor is pinned
	// for the same reason.
	// Every encoding the diff has, as Ultraviolet uses all of its own:
	// ECH/EL and REP for runs, scroll regions (DECSTBM + SU/SD) for rows that
	// moved, and ICH/DCH for rows whose text shifted.
	diffOpts := buffer.DiffOptions{TrueColor: true, Colors256: true, EraseChar: true, RepeatChar: true,
		ScrollRegions: true, InsertDelete: true}

	workloads := make([]benchmarks.WorkloadReport, 0, len(specs))
	for _, spec := range specs {
		var runFn func() []byte
		var teardownFn func()

		// Setup phase (outside measurement) using production buffers
		switch spec.Name {
		case "empty-frame":
			area := cell.NewRect(0, 0, spec.Width, spec.Height)
			front := buffer.NewBuffer(area)
			back := buffer.NewBuffer(area)
			var writeBuf []byte
			runFn = func() []byte {
				front.Clear()
				writeBuf, _ = buffer.DiffWithOptions(front, back, writeBuf[:0], diffOpts)
				return writeBuf
			}

		case "full-redraw-120x40":
			area := cell.NewRect(0, 0, spec.Width, spec.Height)
			front := buffer.NewBuffer(area)
			back := buffer.NewBuffer(area)
			var writeBuf []byte
			step := 0
			runFn = func() []byte {
				front.Clear()
				ch := rune('A' + (step % 26))
				fg := cell.NewColorRGB(uint8(step*3%256), 200, 120)
				step++
				for y := uint16(0); y < spec.Height; y++ {
					for x := uint16(0); x < spec.Width; x++ {
						front.SetCell(x, y, cell.Cell{
							Content: ch,
							Style:   cell.Style{Fg: fg, Bg: cell.NewColorRGB(20, 20, uint8(y))},
						})
					}
				}
				writeBuf, _ = buffer.DiffWithOptions(front, back, writeBuf[:0], diffOpts)
				return writeBuf
			}

		case "single-cell-update":
			area := cell.NewRect(0, 0, spec.Width, spec.Height)
			front := buffer.NewBuffer(area)
			back := buffer.NewBuffer(area)
			var toggle bool
			var writeBuf []byte
			runFn = func() []byte {
				front.Clear()
				front.SetString(0, 0, "Initial frame state", cell.Style{})
				if toggle {
					front.SetCell(0, 0, cell.Cell{Content: 'X'})
				} else {
					front.SetCell(0, 0, cell.Cell{Content: 'Y'})
				}
				toggle = !toggle
				writeBuf, _ = buffer.DiffWithOptions(front, back, writeBuf[:0], diffOpts)
				return writeBuf
			}

		case "text-heavy-120x40", "unicode-emoji":
			area := cell.NewRect(0, 0, spec.Width, spec.Height)
			front := buffer.NewBuffer(area)
			back := buffer.NewBuffer(area)
			lines := scene.Text
			if spec.Name == "unicode-emoji" {
				lines = scene.Unicode
			}
			var pages [benchmarks.ScenePages]string
			for p := range pages {
				pages[p] = strings.Join(benchmarks.ScenePage(lines, p, int(spec.Height)), "\n")
			}
			p := &widgets.Paragraph{Wrap: true}
			focusMgr := terminal.NewFocusManager()
			frame := terminal.NewFrame(front, focusMgr)
			var writeBuf []byte
			step := 0
			runFn = func() []byte {
				p.Text = pages[step%len(pages)]
				step++
				front.Clear()
				frame.Reset()
				frame.RenderWidget(p, area)
				writeBuf, _ = buffer.DiffWithOptions(front, back, writeBuf[:0], diffOpts)
				return writeBuf
			}

		case "log-append", "typing":
			area := cell.NewRect(0, 0, spec.Width, spec.Height)
			front := buffer.NewBuffer(area)
			back := buffer.NewBuffer(area)
			rows := scene.LogRows
			if spec.Name == "typing" {
				rows = scene.TypingRows
			}
			frames := make([][]string, spec.Iterations+10)
			for i := range frames {
				frames[i] = rows(i, int(spec.Height))
			}
			var writeBuf []byte
			step := 0
			runFn = func() []byte {
				front.Clear()
				for y, line := range frames[step%len(frames)] {
					front.SetString(0, uint16(y), line, cell.Style{})
				}
				step++
				writeBuf, _ = buffer.DiffWithOptions(front, back, writeBuf[:0], diffOpts)
				return writeBuf
			}

		case "table-10000":
			area := cell.NewRect(0, 0, spec.Width, spec.Height)
			front := buffer.NewBuffer(area)
			back := buffer.NewBuffer(area)
			rows := make([]widgets.TableRow, 10000)
			for i := range rows {
				rows[i] = widgets.NewRow(fmt.Sprintf("%d", i), "process", "running")
			}
			tableState := widgets.NewTableState()
			table := &widgets.Table{
				Rows: rows,
				Constraints: []widgets.TableConstraint{
					{Type: widgets.ConstraintFixed, Value: 8},
					{Type: widgets.ConstraintPercentage, Value: 40},
					{Type: widgets.ConstraintFill},
				},
				DrawGrid: true,
				State:    tableState,
			}
			focusMgr := terminal.NewFocusManager()
			frame := terminal.NewFrame(front, focusMgr)
			var writeBuf []byte
			step := 0
			runFn = func() []byte {
				tableState.Select((step * 7) % len(rows))
				step++
				front.Clear()
				frame.Reset()
				frame.RenderWidget(table, area)
				writeBuf, _ = buffer.DiffWithOptions(front, back, writeBuf[:0], diffOpts)
				return writeBuf
			}

		case "virtual-1000000":
			area := cell.NewRect(0, 0, spec.Width, spec.Height)
			front := buffer.NewBuffer(area)
			back := buffer.NewBuffer(area)
			state := widgets.NewVirtualDataState()
			provider := benchmarkVirtualDataSource{rows: make([]widgets.Row, (spec.Iterations+10)*5+2*int(spec.Height))}
			for i := range provider.rows {
				provider.rows[i] = widgets.Row{ID: widgets.RowID(strconv.Itoa(i)), Text: benchmarks.VirtualRow(i)}
			}
			viewportHeight := int(spec.Height)
			_ = state.Refresh(context.Background(), provider, 0, viewportHeight, 2)
			var offset int
			focusMgr := terminal.NewFocusManager()
			frame := terminal.NewFrame(front, focusMgr)
			var writeBuf []byte
			step := 0
			runFn = func() []byte {
				first := (step * 5) % (1000000 - viewportHeight)
				step++
				_ = state.Refresh(context.Background(), provider, first, viewportHeight, 1)
				front.Clear()
				frame.Reset()
				frame.RenderWidget(widgets.VirtualDataView{
					State:  state,
					Source: provider,
					First:  first,
					Offset: &offset,
					Style:  cell.Style{},
				}, area)
				writeBuf, _ = buffer.DiffWithOptions(front, back, writeBuf[:0], diffOpts)
				return writeBuf
			}

		case "mouse-hit-test":
			area := cell.NewRect(0, 0, spec.Width, spec.Height)
			front := buffer.NewBuffer(area)
			back := buffer.NewBuffer(area)
			focusMgr := terminal.NewFocusManager()
			frame := terminal.NewFrame(front, focusMgr)
			var writeBuf []byte
			runFn = func() []byte {
				front.Clear()
				frame.Reset()
				for i := 0; i < 100; i++ {
					frame.RegisterClickHandler(cell.NewRect(uint16(i), 0, 1, 1), func(driver.MouseEvent) {})
				}
				frame.DispatchEventRegions(driver.MouseEvent{X: 50, Y: 0, Button: driver.MouseLeft})
				writeBuf, _ = buffer.DiffWithOptions(front, back, writeBuf[:0], diffOpts)
				return writeBuf
			}

		case "hundred-layers":
			area := cell.NewRect(0, 0, spec.Width, spec.Height)
			front := buffer.NewBuffer(area)
			back := buffer.NewBuffer(area)
			focusMgr := terminal.NewFocusManager()
			frame := terminal.NewFrame(front, focusMgr)
			blocks := make([]widgets.Block, 100)
			for i := range blocks {
				blocks[i] = widgets.Block{
					Title:   fmt.Sprintf("L%d", i),
					Borders: widgets.BorderAll,
				}
			}
			var writeBuf []byte
			step := 0
			runFn = func() []byte {
				step++
				front.Clear()
				frame.Reset()
				for i := 0; i < 100; i++ {
					layerArea := cell.NewRect(uint16((i+step)%70), uint16((i+step)%20), 10, 3)
					frame.RenderWidget(&blocks[i], layerArea)
				}
				writeBuf, _ = buffer.DiffWithOptions(front, back, writeBuf[:0], diffOpts)
				return writeBuf
			}

		case "resize":
			area := cell.NewRect(0, 0, spec.Width, spec.Height)
			front := buffer.NewBuffer(area)
			back := buffer.NewBuffer(area)
			focusMgr := terminal.NewFocusManager()
			frame := terminal.NewFrame(front, focusMgr)
			rows := benchmarks.ScenePage(scene.Unicode, 0, int(spec.Height)+10)
			var toggle bool
			var writeBuf []byte
			runFn = func() []byte {
				front.Clear()
				frame.Reset()
				if toggle {
					front.Resize(cell.NewRect(0, 0, spec.Width+20, spec.Height+10))
				} else {
					front.Resize(cell.NewRect(0, 0, spec.Width, spec.Height))
				}
				toggle = !toggle
				for y := uint16(0); y < front.Area.Height; y++ {
					front.SetString(0, y, rows[y], cell.Style{})
				}
				writeBuf, _ = buffer.DiffWithOptions(front, back, writeBuf[:0], diffOpts)
				return writeBuf
			}

		case "async-update-burst":
			model := &benchmarkModel{}
			program := engine.New(engine.WithModel(model), engine.WithMessageQueue(1024))
			ctx, cancel := context.WithCancel(context.Background())
			ready := make(chan struct{})
			model.ready = ready
			go func() { _ = program.Run(ctx) }()
			<-ready
			var idx int
			runFn = func() []byte {
				_ = program.Send(ctx, idx)
				idx++
				return nil
			}
			teardownFn = func() {
				cancel()
			}

		case "native-image-capability":
			area := cell.NewRect(0, 0, spec.Width, spec.Height)
			front := buffer.NewBuffer(area)
			back := buffer.NewBuffer(area)
			img := image.NewRGBA(image.Rect(0, 0, 2, 2))
			imgWidget := &widgets.Image{Img: img, Transparent: true}
			focusMgr := terminal.NewFocusManager()
			frame := terminal.NewFrame(front, focusMgr)
			var writeBuf []byte
			runFn = func() []byte {
				front.Clear()
				frame.Reset()
				frame.RenderWidget(imgWidget, area)
				writeBuf, _ = buffer.DiffWithOptions(front, back, writeBuf[:0], diffOpts)
				return writeBuf
			}
		}

		if dumpDir != "" {
			if err := benchmarks.DumpFrames(dumpDir, "limoni", spec, runFn); err != nil {
				panic(err)
			}
			if teardownFn != nil {
				teardownFn()
			}
			continue
		}

		// Warmup (10 runs) & Timed (spec.Iterations runs) measurements
		metrics := benchmarks.MeasureWorkloadWithWarmup(10, spec.Iterations, runFn)
		if teardownFn != nil {
			teardownFn()
		}

		workloads = append(workloads, spec.ReportFor("limoni", metrics))
	}

	if dumpDir != "" {
		return
	}

	report := benchmarks.DashboardReport{
		Implementation: "limoni",
		Environment:    benchmarks.CurrentEnvironment(data),
		Valid:          true,
		Workloads:      workloads,
	}

	writeReport(*output, report)
}

func writeReport(path string, report benchmarks.DashboardReport) {
	if err := os.MkdirAll(dir(path), 0o755); err != nil {
		panic(err)
	}
	f, err := os.Create(path)
	if err != nil {
		panic(err)
	}
	defer f.Close()
	if err := benchmarks.WriteJSON(f, report); err != nil {
		panic(err)
	}
}

func dir(path string) string {
	for i := len(path) - 1; i >= 0; i-- {
		if path[i] == '/' {
			return path[:i]
		}
	}
	return "."
}

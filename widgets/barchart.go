package widgets

import (
	"math"
	"strconv"
	"strings"

	"github.com/thebanri/limoni/core/accessibility"
	"github.com/thebanri/limoni/core/buffer"
	"github.com/thebanri/limoni/core/cell"
)

// BarChartDirection specifies whether bars grow vertically or horizontally.
type BarChartDirection uint8

const (
	BarVertical BarChartDirection = iota
	BarHorizontal
)

// BarData represents a single bar or category in the chart.
type BarData struct {
	Label string
	Value float64
	Color cell.Color
}

// BarChart renders vertical and horizontal bar charts with customizable symbols and labels.
type BarChart struct {
	// ID names the chart in the semantic tree. With one, the node's value
	// is the chart's data as text, so a screen reader or an agent can read
	// what the bars show; building it costs one allocation per frame.
	// Without one, the node has no value and drawing allocates nothing.
	ID             string
	Data           []BarData
	Direction      BarChartDirection
	BarWidth       int
	BarGap         int
	Max            float64
	Min            float64
	ShowValues     bool
	ValueFormatter func(val float64) string
	Style          cell.Style
	// LabelStyle is the category labels and values. When it is unset, they
	// use the frame theme's muted role.
	LabelStyle cell.Style
	// DefaultColor is the colour of a bar that sets none. When it is unset,
	// bars use the frame theme's primary role.
	DefaultColor cell.Color
}

var verticalBlockSymbols = []rune{' ', '▁', '▂', '▃', '▄', '▅', '▆', '▇', '█'}

// Draw renders the bar chart to the buffer.
func (bc BarChart) Draw(ctx cell.Context, buf *buffer.Buffer) {
	area := ctx.Area
	if area.Width < 4 || area.Height < 3 || len(bc.Data) == 0 {
		return
	}

	baseStyle := ctx.Style.Merge(bc.Style)
	labelStyle := baseStyle.Merge(bc.LabelStyle)
	if bc.LabelStyle == (cell.Style{}) {
		if ctx.ThemeStyle != nil {
			labelStyle = baseStyle.Merge(ctx.ThemeStyle("muted"))
		} else {
			labelStyle = baseStyle.Merge(cell.Style{Fg: cell.NewColorRGB(180, 190, 205)})
		}
	}
	defaultColor := bc.DefaultColor
	if defaultColor == 0 && ctx.ThemeStyle != nil {
		defaultColor = ctx.ThemeStyle("primary").Fg
	}
	if defaultColor == 0 {
		defaultColor = cell.NewColorRGB(0, 200, 255)
	}

	// Calculate Min & Max
	maxVal := bc.Max
	minVal := bc.Min
	if maxVal <= minVal {
		maxVal = bc.Data[0].Value
		minVal = bc.Data[0].Value
		for _, d := range bc.Data {
			if d.Value > maxVal {
				maxVal = d.Value
			}
			if d.Value < minVal {
				minVal = d.Value
			}
		}
		if minVal > 0 {
			minVal = 0
		}
		if maxVal == minVal {
			maxVal = minVal + 10
		}
	}
	rangeVal := maxVal - minVal

	formatter := bc.ValueFormatter
	if formatter == nil {
		formatter = func(v float64) string {
			var tmp [32]byte
			return string(appendChartValue(tmp[:0], v))
		}
	}

	barWidth := bc.BarWidth
	if barWidth <= 0 {
		barWidth = 3
	}
	barGap := bc.BarGap
	if barGap < 0 {
		barGap = 1
	}

	if bc.Direction == BarVertical {
		// Vertical Bars: Labels at bottom, bars growing upwards
		labelHeight := uint16(1)
		chartHeight := int(area.Height) - int(labelHeight)
		if bc.ShowValues {
			chartHeight--
		}
		if chartHeight < 1 {
			return
		}

		cursorX := area.X + 1
		for _, bar := range bc.Data {
			if cursorX+uint16(barWidth) > area.X+area.Width {
				break
			}

			norm := (bar.Value - minVal) / rangeVal
			if norm < 0 {
				norm = 0
			}
			if norm > 1 {
				norm = 1
			}

			fullRows := int(norm * float64(chartHeight))
			fraction := (norm*float64(chartHeight) - float64(fullRows)) * 8.0
			subIndex := int(fraction)
			if subIndex < 0 {
				subIndex = 0
			}
			if subIndex > 8 {
				subIndex = 8
			}

			barColor := bar.Color
			if barColor == 0 {
				barColor = defaultColor
			}
			barStyle := cell.Style{Fg: barColor, Bg: baseStyle.Bg}
			partial := subIndex > 0 && fullRows < chartHeight

			// Value label above bar, and above its partial top when it has
			// one: on the partial's own row, the block was drawn over it.
			if bc.ShowValues && fullRows <= chartHeight {
				valText := formatter(bar.Value)
				valX := cursorX + uint16((barWidth-cell.StringWidth(valText))/2)
				valRow := chartHeight - fullRows
				if partial {
					valRow--
				}
				valY := area.Y + uint16(valRow)
				if valY >= area.Y {
					buf.SetString(valX, valY, valText, labelStyle)
				}
			}

			// Draw full filled rows from bottom upwards
			for r := 0; r < fullRows; r++ {
				py := area.Y + uint16(chartHeight-1-r)
				if bc.ShowValues {
					py++
				}
				for w := 0; w < barWidth; w++ {
					buf.SetCell(cursorX+uint16(w), py, cell.Cell{Content: '█', Style: barStyle})
				}
			}

			// Partial top character
			if partial {
				py := area.Y + uint16(chartHeight-1-fullRows)
				if bc.ShowValues {
					py++
				}
				for w := 0; w < barWidth; w++ {
					buf.SetCell(cursorX+uint16(w), py, cell.Cell{Content: verticalBlockSymbols[subIndex], Style: barStyle})
				}
			}

			// Category Label at bottom
			lblY := area.Y + area.Height - 1
			lblText := bar.Label
			lblText, _ = cell.Truncate(lblText, barWidth)
			lblX := cursorX + uint16((barWidth-cell.StringWidth(lblText))/2)
			buf.SetString(lblX, lblY, lblText, labelStyle)

			cursorX += uint16(barWidth + barGap)
		}

	} else {
		// Horizontal Bars: Categories on left, bars growing rightwards
		maxLabelWidth := 0
		for _, bar := range bc.Data {
			l := cell.StringWidth(bar.Label)
			if l > maxLabelWidth {
				maxLabelWidth = l
			}
		}
		if maxLabelWidth > 12 {
			maxLabelWidth = 12
		}

		labelColWidth := uint16(maxLabelWidth + 2)
		maxBarWidth := int(area.Width) - int(labelColWidth) - 8
		if maxBarWidth < 4 {
			maxBarWidth = 4
		}

		cursorY := area.Y
		for _, bar := range bc.Data {
			if cursorY >= area.Y+area.Height {
				break
			}

			// Category label on left
			buf.SetString(area.X, cursorY, bar.Label, labelStyle)

			norm := (bar.Value - minVal) / rangeVal
			if norm < 0 {
				norm = 0
			}
			if norm > 1 {
				norm = 1
			}

			fullCols := int(norm * float64(maxBarWidth))
			barColor := bar.Color
			if barColor == 0 {
				barColor = defaultColor
			}
			barStyle := cell.Style{Fg: barColor, Bg: baseStyle.Bg}

			barStartX := area.X + labelColWidth
			for c := 0; c < fullCols; c++ {
				buf.SetCell(barStartX+uint16(c), cursorY, cell.Cell{Content: '█', Style: barStyle})
			}

			// Value text at end of bar
			if bc.ShowValues {
				valStr := " " + formatter(bar.Value)
				buf.SetString(barStartX+uint16(fullCols), cursorY, valStr, labelStyle)
			}

			cursorY += uint16(1 + barGap)
		}
	}
}

// SizeHint returns preferred dimensions for BarChart.
func (bc BarChart) SizeHint(maxArea cell.Rect) (uint16, uint16) {
	if bc.Direction == BarVertical {
		w := uint16(len(bc.Data) * (bc.BarWidth + bc.BarGap))
		if w > maxArea.Width {
			w = maxArea.Width
		}
		return w, maxArea.Height
	}
	h := uint16(len(bc.Data) * (1 + bc.BarGap))
	if h > maxArea.Height {
		h = maxArea.Height
	}
	return maxArea.Width, h
}

// AccessibilityNode describes the chart as an image: with an ID, its bars as
// text, "label value" each, separated by commas. A value reads as the chart
// draws it with ShowValues, through ValueFormatter when one is set.
func (bc BarChart) AccessibilityNode(bounds cell.Rect, focused bool) accessibility.Node {
	node := chartNode(bc.ID, "Bar chart", bounds, focused)
	if bc.ID == "" || len(bc.Data) == 0 {
		return node
	}
	var t chartText
	size := 0
	for _, bar := range bc.Data {
		size += len(bar.Label) + chartItemRoom
	}
	t.Grow(size)
	var num [32]byte
	for _, bar := range bc.Data {
		t.next(bar.Label)
		if bc.ValueFormatter != nil {
			t.WriteString(bc.ValueFormatter(bar.Value))
		} else {
			t.Write(appendChartValue(num[:0], bar.Value))
		}
	}
	node.Value = t.String()
	return node
}

// appendChartValue appends v as the charts write a value: a whole number
// without decimals, anything else to one decimal place.
func appendChartValue(dst []byte, v float64) []byte {
	if r := math.Round(v); math.Abs(v-r) < 1e-4 && math.Abs(r) < 1<<63 {
		return strconv.AppendInt(dst, int64(r), 10)
	}
	return strconv.AppendFloat(dst, v, 'f', 1, 64)
}

// chartNode is where every chart's node starts: an image named after the
// kind of chart, the way Viewer3D describes its model.
func chartNode(id, label string, bounds cell.Rect, focused bool) accessibility.Node {
	node := accessibility.Node{ID: id, Role: accessibility.RoleImage, Label: label, Bounds: bounds}
	if focused {
		node.State |= accessibility.StateFocused
	}
	return node
}

// chartItemRoom is what a chart reserves for an item's value in its node,
// on top of the label: the separator, a space, and the longest number
// appendChartValue writes for a value below 10^15.
const chartItemRoom = len(", ") + len(" ") + 20

// chartText builds a chart node's value, one item after another.
type chartText struct{ strings.Builder }

// next starts an item: a comma after the item before, then the label and a
// space, for the value the caller writes after it.
func (t *chartText) next(label string) {
	if t.Len() > 0 {
		t.WriteString(", ")
	}
	if label != "" {
		t.WriteString(label)
		t.WriteByte(' ')
	}
}

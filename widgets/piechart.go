package widgets

import (
	"fmt"
	"math"
	"strconv"

	"github.com/thebanri/limoni/core/accessibility"
	"github.com/thebanri/limoni/core/buffer"
	"github.com/thebanri/limoni/core/cell"
)

// PieSlice defines a single slice in a pie or donut chart.
type PieSlice struct {
	Label string
	Value float64
	Color cell.Color
}

// PieChart renders pie and donut charts using Braille subpixels and color legends.
type PieChart struct {
	// ID names the chart in the semantic tree. With one, the node's value
	// is each slice's share as text; building it costs one allocation per
	// frame. Without one, the node has no value and drawing allocates
	// nothing.
	ID              string
	Data            []PieSlice
	DonutHoleRatio  float64 // 0.0 for solid pie, 0.3 - 0.6 for donut
	ShowLegend      bool
	ShowPercentages bool
	Style           cell.Style
	// Marker picks the characters the slices are drawn with (Braille by
	// default); MarkerSextant or MarkerQuadrant fill them solid.
	Marker Marker
}

var defaultPieColors = []cell.Color{
	cell.NewColorRGB(52, 152, 219),  // Sky Blue
	cell.NewColorRGB(46, 204, 113),  // Emerald
	cell.NewColorRGB(241, 196, 15),  // Sunflower Yellow
	cell.NewColorRGB(231, 76, 60),   // Coral Red
	cell.NewColorRGB(155, 89, 182),  // Amethyst
	cell.NewColorRGB(26, 188, 156),  // Turquoise
	cell.NewColorRGB(230, 126, 34),  // Orange
	cell.NewColorRGB(149, 165, 166), // Silver
}

// Draw renders the pie/donut chart and legends.
func (pc PieChart) Draw(ctx cell.Context, buf *buffer.Buffer) {
	area := ctx.Area
	if area.Width < 10 || area.Height < 6 || len(pc.Data) == 0 {
		return
	}

	baseStyle := ctx.Style.Merge(pc.Style)

	// Calculate total sum
	total := 0.0
	for _, slice := range pc.Data {
		if slice.Value > 0 {
			total += slice.Value
		}
	}
	if total <= 0 {
		return
	}

	// Layout: Chart on left, Legend on right (if space permits)
	chartW := area.Height * 2
	if chartW > area.Width {
		chartW = area.Width
	}
	chartH := area.Height
	if pc.ShowLegend && area.Width > chartW+14 {
		chartW = area.Height * 2
		if chartW > area.Width-16 {
			chartW = area.Width - 16
		}
	}

	// Subpixel dimensions
	virtW := int(chartW) * 2
	virtH := int(chartH) * 4
	canvas := borrowCanvas(chartW, chartH)
	defer releaseCanvas(canvas)
	canvas.Marker = pc.Marker

	centerX := float64(virtW) / 2.0
	centerY := float64(virtH) / 2.0
	radius := math.Min(centerX, centerY) - 2.0
	innerRadius := radius * pc.DonutHoleRatio
	if innerRadius < 0 {
		innerRadius = 0
	}

	// Compute start and end angles for each slice
	type sliceAngle struct {
		startAngle float64
		endAngle   float64
		color      cell.Color
		percent    float64
		label      string
	}
	// Room for the usual number of slices on the stack; more spill to the heap.
	var angleBuf [16]sliceAngle
	angles := angleBuf[:0]
	curAngle := -math.Pi / 2.0 // Start at top 12 o'clock

	for i, slice := range pc.Data {
		if slice.Value <= 0 {
			continue
		}
		pct := slice.Value / total
		sweep := pct * 2.0 * math.Pi

		col := slice.Color
		if col == 0 {
			col = defaultPieColors[i%len(defaultPieColors)]
		}

		angles = append(angles, sliceAngle{
			startAngle: curAngle,
			endAngle:   curAngle + sweep,
			color:      col,
			percent:    pct * 100.0,
			label:      slice.Label,
		})
		curAngle += sweep
	}

	// Rasterize Braille subpixels
	for y := 0; y < virtH; y++ {
		for x := 0; x < virtW; x++ {
			dx := float64(x) - centerX
			dy := float64(y) - centerY
			dist := math.Sqrt(dx*dx + dy*dy)

			if dist >= innerRadius && dist <= radius {
				angle := math.Atan2(dy, dx)
				if angle < -math.Pi/2.0 {
					angle += 2.0 * math.Pi
				}

				for _, sa := range angles {
					if angle >= sa.startAngle && angle <= sa.endAngle {
						canvas.Set(x, y, cell.Style{Fg: sa.color})
						break
					}
				}
			}
		}
	}

	// Render Canvas
	canvas.Draw(cell.NewContext(cell.NewRect(area.X, area.Y, chartW, chartH), baseStyle), buf)

	// Draw Legend on right
	if pc.ShowLegend && area.Width > chartW+4 {
		legendX := area.X + chartW + 2
		legendMaxW := area.Width - (chartW + 2)

		for i, sa := range angles {
			ly := area.Y + uint16(i)
			if ly >= area.Y+area.Height {
				break
			}

			dotStyle := baseStyle.Merge(cell.Style{Fg: sa.color, Modifier: cell.ModifierBold})
			buf.SetString(legendX, ly, "● ", dotStyle)

			text := sa.label
			if pc.ShowPercentages {
				text += fmt.Sprintf(" (%.1f%%)", sa.percent)
			}
			text, _ = cell.Truncate(text, int(legendMaxW)-2)
			buf.SetString(legendX+2, ly, text, baseStyle)
		}
	}
}

// SizeHint returns the preferred dimensions for PieChart.
func (pc PieChart) SizeHint(maxArea cell.Rect) (uint16, uint16) {
	return maxArea.Width, maxArea.Height
}

// AccessibilityNode describes the chart as an image: with an ID, the slices
// it draws as text, "label share%" each, separated by commas, the share to
// one decimal place as the legend shows it. Slices without a positive value
// are left out, as they are from the picture.
func (pc PieChart) AccessibilityNode(bounds cell.Rect, focused bool) accessibility.Node {
	node := chartNode(pc.ID, "Pie chart", bounds, focused)
	if pc.ID == "" {
		return node
	}
	total, size := 0.0, 0
	for _, slice := range pc.Data {
		if slice.Value > 0 {
			total += slice.Value
			size += len(slice.Label) + chartItemRoom
		}
	}
	if total <= 0 {
		return node
	}
	var t chartText
	t.Grow(size)
	var num [32]byte
	for _, slice := range pc.Data {
		if slice.Value <= 0 {
			continue
		}
		t.next(slice.Label)
		t.Write(append(strconv.AppendFloat(num[:0], slice.Value/total*100, 'f', 1, 64), '%'))
	}
	node.Value = t.String()
	return node
}

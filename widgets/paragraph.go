package widgets

import (
	"strings"

	"github.com/thebanri/limoni/core/accessibility"
	"github.com/thebanri/limoni/core/buffer"
	"github.com/thebanri/limoni/core/cell"
	"github.com/thebanri/limoni/layout"
)

// Paragraph shows multi-line text.
// It supports wrapping the text word by word to the area's bounds (word wrap).
// When Style sets no foreground, the text takes the colour a parent passes
// down, and the frame theme's text role where there is none. Focused with
// neither Style nor FocusedStyle set, it takes the theme's focus role.
type Paragraph struct {
	// ID is the widget's focus ID.
	ID string
	// Text is the text to show. It supports newlines (\n).
	Text string
	// Style sets the text's colour, background and modifiers.
	Style cell.Style
	// FocusedStyle is the style applied when the paragraph is focused.
	FocusedStyle cell.Style
	// Wrap sets whether the text wraps to the next line at the bounds' width.
	Wrap bool

	// Caching fields to avoid heap allocation on draw loops
	lastText    string
	lastWidth   uint16
	lastWrap    bool
	cachedLines []string
	altWidth    uint16
	altLines    []string
	spare       []string
	altSpare    []string
}

// NewParagraph creates a new Paragraph widget with wrapping enabled by default.
func NewParagraph(text string) *Paragraph {
	return &Paragraph{
		Text: text,
		Wrap: true,
	}
}

// WithWrap enables or disables word-wrapping.
func (p *Paragraph) WithWrap(wrap bool) *Paragraph {
	p.Wrap = wrap
	return p
}

// WithStyle sets the paragraph text style.
func (p *Paragraph) WithStyle(style cell.Style) *Paragraph {
	p.Style = style
	return p
}

// WithFocusedStyle sets the style applied when focused.
func (p *Paragraph) WithFocusedStyle(style cell.Style) *Paragraph {
	p.FocusedStyle = style
	return p
}

// WithID sets the widget focus and event ID.
func (p *Paragraph) WithID(id string) *Paragraph {
	p.ID = id
	return p
}

// Draw lays out the text, splits it to the line width if needed, and draws it into the terminal buffer.
func (p *Paragraph) Draw(ctx cell.Context, buf *buffer.Buffer) {
	area := ctx.Area
	if area.Width == 0 || area.Height == 0 {
		return
	}

	if p.ID != "" && ctx.RegisterFocus != nil {
		ctx.RegisterFocus(p.ID)
	}
	// A click focuses the widget; registered as data, so it does not allocate.
	if ctx.RegisterClickAction != nil && p.ID != "" {
		ctx.RegisterClickAction(ctx.Area, cell.ClickAction{Focus: p.ID})
	} else if p.ID != "" && ctx.RegisterClick != nil {
		ctx.RegisterClick(ctx.Area, func() {
			if ctx.SetFocus != nil {
				ctx.SetFocus(p.ID)
			}
		})
	}

	mergedStyle := textStyle(ctx, p.Style)
	if ctx.IsFocused(p.ID) {
		focusedStyle := p.FocusedStyle
		if focusedStyle == (cell.Style{}) && p.Style == (cell.Style{}) && ctx.ThemeStyle != nil {
			focusedStyle = ctx.ThemeStyle("focus")
		}
		mergedStyle = mergedStyle.Merge(focusedStyle)
	}

	lines := p.lines(area.Width)

	bg := mergedStyle.Bg
	if bg.Type() == cell.ColorDefault && ctx.Style.Bg.Type() != cell.ColorDefault {
		bg = ctx.Style.Bg
	}

	// Draw line by line without going past the bounds' height
	for i, line := range lines {
		if uint16(i) >= area.Height {
			break
		}
		currY := area.Y + uint16(i)
		written := buf.SetStringWithin(area.X, currY, line, mergedStyle, area.Width)
		if bg.Type() != cell.ColorDefault {
			for x := area.X + written; x < area.X+area.Width; x++ {
				if c := buf.Get(x, currY); c != nil {
					c.Content = ' '
					c.Style.Bg = bg
				}
			}
		}
	}
	if bg.Type() != cell.ColorDefault {
		for i := len(lines); uint16(i) < area.Height; i++ {
			currY := area.Y + uint16(i)
			for x := area.X; x < area.X+area.Width; x++ {
				if c := buf.Get(x, currY); c != nil {
					c.Content = ' '
					c.Style.Bg = bg
				}
			}
		}
	}
}

// lines is the text split into lines at width, from a cache of the last two
// widths. A Viewport measures its child at one width and draws it at another;
// with a single slot, every frame wrapped the text twice.
func (p *Paragraph) lines(width uint16) []string {
	if !p.Wrap {
		width = 0 // unwrapped lines do not depend on the width
	}
	if p.Text != p.lastText || p.Wrap != p.lastWrap {
		p.lastText, p.lastWrap = p.Text, p.Wrap
		// The old lines' slices are written over: text that changes every
		// frame would otherwise need a new one each time.
		p.spare, p.altSpare = p.cachedLines, p.altLines
		p.cachedLines, p.altLines = nil, nil
	}
	if p.cachedLines != nil && p.lastWidth == width {
		return p.cachedLines
	}
	if p.altLines != nil && p.altWidth == width {
		p.cachedLines, p.altLines = p.altLines, p.cachedLines
		p.lastWidth, p.altWidth = p.altWidth, p.lastWidth
		return p.cachedLines
	}
	p.altLines, p.altWidth = p.cachedLines, p.lastWidth
	dst := p.spare[:0]
	p.spare, p.altSpare = p.altSpare, nil
	if width > 0 {
		p.cachedLines = wrapText(dst, p.Text, width)
	} else {
		p.cachedLines = splitLines(dst, p.Text)
	}
	p.lastWidth = width
	return p.cachedLines
}

// SizeHint reports the width and height the text would like.
// Layout negotiation: if Wrap is on, it works out how many lines the text takes at the given width (maxArea.Width).
func (p *Paragraph) SizeHint(maxArea cell.Rect) (width, height uint16) {
	if len(p.Text) == 0 {
		return 0, 0
	}

	lines := p.lines(maxArea.Width)

	// Find the width of the longest line
	maxW := 0
	for _, line := range lines {
		if width := cell.StringWidth(line); width > maxW {
			maxW = width
		}
	}

	w := uint16(maxW)
	h := uint16(len(lines))

	// Do not exceed the bounds
	if w > maxArea.Width {
		w = maxArea.Width
	}
	if h > maxArea.Height {
		h = maxArea.Height
	}

	return w, h
}

// Measure provides explicit size negotiation for Paragraph.
func (p *Paragraph) Measure(maxArea cell.Rect) layout.Measure {
	w, h := p.SizeHint(maxArea)
	return layout.Measure{
		IdealWidth:  w,
		IdealHeight: h,
		MaxWidth:    maxArea.Width,
		MaxHeight:   maxArea.Height,
		Overflow:    layout.OverflowClip,
	}
}

// wrapText appends text to dst as lines no wider than width, split at spaces.
// A run of spaces counts as one. Lines are slices of text, so wrapping text
// that changes every frame does not allocate; only a line that held a longer
// run of spaces is built anew.
func wrapText(dst []string, text string, width uint16) []string {
	if width == 0 {
		return nil
	}
	for more := true; more; {
		var raw string
		raw, text, more = strings.Cut(text, "\n")
		raw = strings.TrimSuffix(raw, "\r")
		if raw == "" {
			dst = append(dst, "")
			continue
		}

		line, lineW := "", 0
		start := -1 // where line begins in raw, or -1 if it is not a slice of it
		end := 0    // where line ends in raw
		add := func(from, to, w int) {
			piece := raw[from:to]
			switch {
			case line == "":
				line, lineW, start = piece, w, from
			case lineW+1+w > int(width):
				dst = append(dst, line)
				line, lineW, start = piece, w, from
			case start >= 0 && from == end+1:
				line = raw[start:to]
				lineW += 1 + w
			default:
				line += " " + piece
				lineW += 1 + w
				start = -1
			}
			end = to
		}

		for from := 0; from < len(raw); {
			if raw[from] == ' ' {
				from++
				continue
			}
			to := from + strings.IndexByte(raw[from:], ' ')
			if to < from {
				to = len(raw)
			}
			if w := cell.StringWidth(raw[from:to]); w <= int(width) {
				add(from, to, w)
			} else {
				for _, chunk := range breakWord(raw[from:to], int(width)) {
					add(from, from+len(chunk), cell.StringWidth(chunk))
					from += len(chunk)
				}
			}
			from = to
		}
		if line != "" {
			dst = append(dst, line)
		}
	}
	return dst
}

// breakWord splits a word wider than the line into pieces no wider than
// width; a single cluster wider than that is a piece of its own. It cuts
// between grapheme clusters and measures each as a unit: going rune by rune
// split a flag or an emoji sequence across lines and counted 👨‍👩‍👧 as six
// columns.
func breakWord(word string, width int) []string {
	if width <= 0 {
		return nil
	}
	var chunks []string
	start, end, currentW := 0, 0, 0
	for rest := word; rest != ""; {
		cluster, w, next := cell.NextCluster(rest)
		if currentW+w > width && end > start {
			chunks = append(chunks, word[start:end])
			start, currentW = end, 0
		}
		end += len(cluster)
		currentW += w
		rest = next
	}
	if end > start {
		chunks = append(chunks, word[start:end])
	}
	return chunks
}

// splitLines appends text's lines to dst, without their line endings.
func splitLines(dst []string, text string) []string {
	for more := true; more; {
		var line string
		line, text, more = strings.Cut(text, "\n")
		dst = append(dst, strings.TrimSuffix(line, "\r"))
	}
	return dst
}

// AccessibilityNode returns the semantic node description for Paragraph.
//
// Static text is invisible to a screen reader unless something announces it,
// which is why a plain paragraph carries a node at all.
func (p *Paragraph) AccessibilityNode(bounds cell.Rect, focused bool) accessibility.Node {
	state := accessibility.NodeState(0)
	if focused {
		state |= accessibility.StateFocused
	}
	return accessibility.Node{
		ID:     p.ID,
		Role:   accessibility.RoleGeneric,
		Label:  "Text",
		Value:  p.Text,
		State:  state,
		Bounds: bounds,
	}
}

package main

import (
	"math"
	"slices"
	"time"

	"github.com/thebanri/limoni"
	"github.com/thebanri/limoni/core/buffer"
	"github.com/thebanri/limoni/core/cell"
)

// rope is a link as it hangs between two nodes. It is measured in braille
// dots, two to a cell across and four down, which makes them about square.
type rope struct {
	sx, sy, ex, ey float64 // its ends; the arrowhead is in the cell after the second
	bx, by         float64 // how far its middle hangs off the straight line
	tip            point   // the arrowhead's cell
	head           rune
}

// tie hangs a rope from cell s to the arrowhead in cell e. side is which way
// it comes into e: along x or along y. slack is how many dots it hangs by.
func tie(s, e point, side point, head rune, slack float64) rope {
	r := rope{tip: e, head: head,
		sx: float64(2*s.x) + 0.5, sy: float64(4*s.y) + 1.5, ex: float64(2*e.x) + 0.5, ey: float64(4*e.y) + 1.5}
	if side.x != 0 {
		r.sx, r.ex = r.sx-float64(side.x), r.ex-1.5*float64(side.x)
		// Square to the line, the lower side of it: a steep rope that only
		// hung down would lie on the line, and on the one going back.
		dx, dy := r.ex-r.sx, r.ey-r.sy
		d := math.Hypot(dx, dy)
		r.bx, r.by = -slack*dy/d*float64(side.x), slack*math.Abs(dx)/d
	} else {
		r.sy, r.ey = r.sy-2*float64(side.y), r.ey-2.5*float64(side.y)
		r.bx = slack * float64(side.y) // down and up bow apart
	}
	return r
}

// route is the rope from the node at a to the one at b. There and back leave
// different rows and hang differently, so that two agents linked both ways
// show two ropes. Nodes that touch show none.
func route(a, b point) (rope, bool) {
	slack := func(s, e point) float64 {
		return min(max(math.Hypot(float64(2*(e.x-s.x)), float64(4*(e.y-s.y)))/6, 4), 14)
	}
	switch {
	case b.x >= a.x+nodeW+3:
		s, e := point{a.x + nodeW, a.y + nodeMid}, point{b.x - 1, b.y + nodeMid}
		return tie(s, e, point{1, 0}, '▶', slack(s, e)), true
	case a.x >= b.x+nodeW+3:
		s, e := point{a.x - 1, a.y + nodeMid + 1}, point{b.x + nodeW, b.y + nodeMid + 1}
		return tie(s, e, point{-1, 0}, '◀', slack(s, e)+10), true
	case b.y >= a.y+nodeH+2:
		s, e := point{a.x + nodeW/2 + 2, a.y + nodeH}, point{b.x + nodeW/2 + 2, b.y - 1}
		return tie(s, e, point{0, 1}, '▼', slack(s, e)), true
	case a.y >= b.y+nodeH+2:
		s, e := point{a.x + nodeW/2 - 3, a.y - 1}, point{b.x + nodeW/2 - 3, b.y + nodeH}
		return tie(s, e, point{0, -1}, '▲', slack(s, e)), true
	}
	return rope{}, false
}

// at is the point t of the way along, 0 to 1.
func (r rope) at(t float64) (x, y float64) {
	k := 4 * t * (1 - t)
	return r.sx + (r.ex-r.sx)*t + r.bx*k, r.sy + (r.ey-r.sy)*t + r.by*k
}

// length is about how long it is, in dots.
func (r rope) length() float64 {
	x, y := r.at(0.5)
	return math.Hypot(x-r.sx, y-r.sy) + math.Hypot(r.ex-x, r.ey-y)
}

// far is how many dots the middle of cell p is from the rope.
func (r rope) far(p point) float64 {
	best := math.Inf(1)
	for i, n := 0, int(r.length())+1; i <= n; i++ {
		x, y := r.at(float64(i) / float64(n))
		best = min(best, math.Hypot(x-float64(2*p.x)-0.5, y-float64(4*p.y)-1.5))
	}
	return best
}

// strand draws a rope, cut to its area: two strands twisted round each
// other, from one node's colour into the other's, and a light on it at lit.
type strand struct {
	rope
	off      point
	from, to limoni.Color
	lit      float64 // how far along a hand-over is, or -1
}

// twist is how many dots one turn of the strands takes.
const twist = 11

func (s strand) Draw(ctx cell.Context, buf *buffer.Buffer) {
	a := ctx.Area
	at := func(x, y int) *cell.Cell {
		if x -= s.off.x; x < 0 || x >= int(a.Width) {
			return nil
		}
		if y -= s.off.y; y < 0 || y >= int(a.Height) {
			return nil
		}
		return buf.Get(a.X+uint16(x), a.Y+uint16(y))
	}
	size := s.length()
	n := int(2 * size) // twice a dot, so that no step leaves a gap
	for i := 0; i <= n; i++ {
		t := float64(i) / float64(n)
		x, y := s.at(t)
		x2, y2 := s.at(t + 0.01)
		d := math.Hypot(x2-x, y2-y)
		nx, ny := -(y2-y)/d, (x2-x)/d // across the rope
		turn, light := math.Sincos(2 * math.Pi * t * size / twist)
		color := mix(limoni.RGB(0, 0, 0), mix(s.from, s.to, t), 0.78+0.22*light) // the strand in front catches the light
		if glow := 1 - math.Abs(t-s.lit)*size/14; s.lit >= 0 && glow > 0 {
			color = mix(color, limoni.Hex("#FFF6C8"), glow)
		}
		for k, side := range [2]float64{-1, 1} {
			dx, dy := int(math.Round(x+nx*turn*side)), int(math.Round(y+ny*turn*side))
			c := at(dx>>1, dy>>2)
			if c == nil {
				continue
			}
			if c.Content < 0x2800 || c.Content > 0x28FF {
				*c = cell.Cell{Content: 0x2800}
			}
			c.Content |= brailleDot[dy&3][dx&1]
			if k == 0 || c.Style.Fg == (limoni.Style{}).Fg {
				c.Style = limoni.Style{Fg: color}
			}
		}
	}
	if c := at(s.tip.x, s.tip.y); c != nil {
		*c = cell.Cell{Content: s.head, Style: limoni.Style{Fg: s.to, Modifier: limoni.ModifierBold}}
	}
	if s.lit >= 0 && s.lit <= 1 {
		x, y := s.at(s.lit)
		if c := at(int(math.Round(x))>>1, int(math.Round(y))>>2); c != nil {
			*c = cell.Cell{Content: '●', Style: yellow.Merge(bold)}
		}
	}
}

func (s strand) SizeHint(m cell.Rect) (uint16, uint16) { return m.Width, m.Height }

// brailleDot is the bit of each dot of a braille character, by row and column.
var brailleDot = [4][2]rune{{0x01, 0x08}, {0x02, 0x10}, {0x04, 0x20}, {0x40, 0x80}}

// mix is the colour t of the way from a to b.
func mix(a, b limoni.Color, t float64) limoni.Color {
	r1, g1, b1 := a.RGB()
	r2, g2, b2 := b.RGB()
	m := func(x, y uint8) uint8 { return uint8(float64(x) + (float64(y)-float64(x))*t) }
	return limoni.RGB(m(r1, r2), m(g1, g2), m(b1, b2))
}

// drawRopes draws the links, and the one being drawn with the mouse, which
// hangs from its node to the pointer.
func (u *ui) drawRopes(f *limoni.Frame, area limoni.Rect, now time.Time) {
	for _, l := range u.links {
		r, ok := route(point{l.from.x, l.from.y}, point{l.to.x, l.to.y})
		if !ok {
			continue
		}
		s := strand{rope: r, off: u.boardOff, from: tone(l.from.color), to: tone(l.to.color), lit: -1}
		switch {
		case u.paused:
			s.from, s.to = ropeGrey, ropeGrey
		case l == u.boardL:
			s.from, s.to = yellow.Fg, yellow.Fg
		}
		if since := now.Sub(l.at); since < handOverShown {
			s.lit = float64(since) / float64(handOverShown)
		}
		f.RenderWidget(s, area)
	}
	for _, l := range u.links {
		if r, ok := route(point{l.from.x, l.from.y}, point{l.to.x, l.to.y}); ok {
			u.drawPart(f, area, l, r)
		}
	}
	if !u.grab.wire {
		return
	}
	from, at := point{u.grab.r.x + nodeW, u.grab.r.y + nodeMid}, u.grab.at
	side, head := point{1, 0}, '▶'
	if at.x < from.x {
		side, head = point{-1, 0}, '◀'
	}
	c := tone(u.grab.r.color)
	f.RenderWidget(strand{rope: tie(from, at, side, head, 6+float64(abs(at.x-from.x))/5), off: u.boardOff, from: c, to: yellow.Fg, lit: -1}, area)
}

var ropeGrey = limoni.Hex("#5A5A5A")

// drawPart writes what l's rope is for beside its middle: under one that
// runs across, in the room between the nodes, and right of one that hangs.
func (u *ui) drawPart(f *limoni.Frame, area limoni.Rect, l *link, r rope) {
	text, st := l.say, soft
	if text == "" {
		switch text = "every answer"; l.kind {
		case partLink:
			text = "its part"
		case reportLink:
			text = "its answer"
		}
	}
	if slices.ContainsFunc(u.held, func(m message) bool { return m.via == l }) {
		text, st = "✋ your OK?", yellow
	}
	mx, my := r.at(0.5)
	x, y, room := int(mx)/2-u.boardOff.x+2, int(my)/4-u.boardOff.y, 20
	if r.head == '▶' || r.head == '◀' {
		room = abs(r.tip.x-int(r.sx)/2) - 1
		y++
	}
	text = cutTo(text, room)
	w := cell.StringWidth(text)
	if r.head == '▶' || r.head == '◀' {
		x = int(mx)/2 - u.boardOff.x - w/2
	}
	if room < 5 || x < 0 || y < 0 || y >= int(area.Height) || x+w > int(area.Width) {
		return
	}
	f.RenderWidget(&limoni.Paragraph{Text: text, Style: st}, limoni.NewRect(area.X+uint16(x), area.Y+uint16(y), uint16(w), 1))
}

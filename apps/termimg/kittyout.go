//go:build unix

package main

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/png"
	"strconv"
)

// kittyOut shows the sixel and iTerm2 pictures termimg tracks with the real
// terminal's own kitty graphics protocol, for terminals that have it but
// neither of the others (kwi, Ghostty): no overlay window, so it works on
// Wayland too. The program's own kitty commands then pass through untouched.
//
// The terminal moves a picture with its text as it scrolls, keeps it in
// its scrollback and drops it with the screen it is on, so a picture is only
// sent again when the shadow screen says something the terminal cannot know:
// text written over its last rows (sixel's rule: the text wins), the
// picture written over in full, or a new animation frame.
type kittyOut struct {
	next   uint32
	placed map[*picture]*kittyPlaced
}

type kittyPlaced struct {
	id   uint32
	img  image.Image // the frame shown
	full int         // its rows when first shown
	rows int         // the rows shown
}

// kittyOutBase starts termimg's image ids, far above the small ones
// programs choose for themselves.
const kittyOutBase = 0x7e000000

// kittyQuery asks whether the terminal has kitty's graphics protocol: a 1×1
// picture it checks but never shows. The answer is kittyAnswer's.
const kittyQuery = "\x1b_Gi=31,s=1,v=1,a=q,t=d,f=24;AAAA\x1b\\"

// kittyAnswer takes the answer to kittyQuery out of b, and reports whether
// it was OK.
func kittyAnswer(b []byte) (bool, []byte) {
	const head = "\x1b_Gi=31;"
	i := bytes.Index(b, []byte(head))
	if i < 0 {
		return false, b
	}
	j := bytes.Index(b[i:], []byte("\x1b\\"))
	if j < 0 {
		return false, b
	}
	ok := string(b[i+len(head):i+j]) == "OK"
	return ok, append(b[:i:i], b[i+j+2:]...)
}

// showKitty brings the terminal's pictures in line with the ones on the
// shadow screen, and puts the cursor back where the shadow screen has it.
func (s *session) showKitty() {
	k := s.kout
	alt := s.emu.IsAltScreen()
	at := s.emu.CursorPosition()
	moved := false
	for _, pic := range s.pics.byID {
		if pic.alt != alt {
			continue // the terminal keeps it with the other screen
		}
		p := k.placed[pic]
		if p != nil && p.img == pic.img && p.rows == pic.rows {
			continue // where the terminal has it already
		}
		if pic.top < 0 {
			// shortcut: cut or changed while partly scrolled away, it stays as
			// it was; a picture cannot start above the screen.
			continue
		}
		if p == nil {
			k.next++
			p = &kittyPlaced{id: kittyOutBase + k.next, full: pic.rows}
			k.placed[pic] = p
		} else {
			s.buf = kittyDelete(s.buf, p.id)
		}
		img := pic.img
		if pic.rows < p.full { // cut by text: only the rows left, sent anew
			img = pic.cropped(max(1, img.Bounds().Dy()*pic.rows/p.full))
		}
		p.img, p.rows = pic.img, pic.rows
		s.buf = cup(s.buf, pic.col, pic.top)
		s.buf = kittyShow(s.buf, p.id, img, pic.cols, pic.rows)
		moved = true
	}
	for pic, p := range k.placed {
		if s.pics.idOf(pic) != 0 {
			continue
		}
		delete(k.placed, pic)
		if !pic.inScrollback(s.pics.gone) {
			// Written over or cleared away: in a sixel terminal the text took
			// its cells.
			s.buf = kittyDelete(s.buf, p.id)
		}
	}
	if moved {
		s.buf = cup(s.buf, at.X, at.Y)
	}
}

// inScrollback says whether pic scrolled off the top of the screen, where
// the terminal keeps it by itself.
func (pic *picture) inScrollback(gone []*picture) bool {
	for _, q := range gone {
		if q == pic {
			return true
		}
	}
	return false
}

// kittyShow sends img as PNG under id and shows it at the cursor over
// cols×rows cells, the cursor left where it was. It uses only the keys
// Limoni's own kitty pictures use (a=T, f=100, C=1, c, r), shown in Konsole
// and kwi; placements (a=p), source rectangles (WezTerm scales to w and h
// rather than cutting, wezterm#1663) and o=z are left alone.
func kittyShow(b []byte, id uint32, img image.Image, cols, rows int) []byte {
	var p bytes.Buffer
	_ = (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&p, img)
	data := base64.StdEncoding.EncodeToString(p.Bytes())

	b = append(b, "\x1b_Ga=T,f=100,t=d,q=2,C=1,i="...)
	b = strconv.AppendUint(b, uint64(id), 10)
	b = append(b, ",c="...)
	b = strconv.AppendInt(b, int64(cols), 10)
	b = append(b, ",r="...)
	b = strconv.AppendInt(b, int64(rows), 10)
	const chunk = 4096
	for first := true; first || len(data) > 0; first = false {
		part := data[:min(chunk, len(data))]
		data = data[len(part):]
		if !first {
			b = append(b, "\x1b_Gq=2"...)
		}
		if len(data) > 0 {
			b = append(b, ",m=1;"...)
		} else {
			b = append(b, ",m=0;"...)
		}
		b = append(b, part...)
		b = append(b, "\x1b\\"...)
	}
	return b
}

// kittyDelete takes picture id off the screen and out of the terminal.
func kittyDelete(b []byte, id uint32) []byte {
	b = append(b, "\x1b_Ga=d,d=I,q=2,i="...)
	b = strconv.AppendUint(b, uint64(id), 10)
	return append(b, "\x1b\\"...)
}

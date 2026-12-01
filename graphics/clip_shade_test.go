package graphics

import (
	"image"
	"image/color"
	"testing"

	"github.com/thebanri/limoni/core/cell"
)

// A placement names the picture, its placement id when it has one, its
// cells and layer, and a source rectangle only when it shows part of it.
func TestAppendKittyPlacement(t *testing.T) {
	cases := []struct {
		got, want string
	}{
		{string(AppendKittyPlace(nil, 7, 10, 4, 0, 0, 0, 0, -1)), "\x1b_Ga=p,q=2,C=1,i=7,c=10,r=4,z=-1\x1b\\"},
		{string(AppendKittyPlaceID(nil, 7, 3, 10, 4, 5, 6, 80, 40, 2)), "\x1b_Ga=p,q=2,C=1,i=7,p=3,c=10,r=4,z=2,x=5,y=6,w=80,h=40\x1b\\"},
		{string(AppendKittyDeletePlacement(nil, 7, 3)), "\x1b_Ga=d,d=i,q=2,i=7,p=3\x1b\\"},
		{string(AppendKittyFree(nil, 7)), "\x1b_Ga=d,d=I,q=2,i=7\x1b\\"},
	}
	for _, c := range cases {
		if c.got != c.want {
			t.Errorf("%q, want %q", c.got, c.want)
		}
	}
}

// Flattening a Clip flattens both its pictures and keeps it a Clip with the
// same layout; the same Clip flattened twice is the same value, and an
// opaque one is returned as it is.
func TestFlattenClip(t *testing.T) {
	translucent := func() *image.NRGBA {
		img := image.NewNRGBA(image.Rect(0, 0, 2, 2))
		for i := range img.Pix {
			img.Pix[i] = 0
		}
		img.SetNRGBA(0, 0, color.NRGBA{255, 255, 255, 0})
		return img
	}
	c := &Clip{Image: translucent(), Full: translucent(), Cols: 4, Rows: 6, Top: 1, Bottom: 3}
	got, ok := FlattenImageRGB(c, 10, 20, 30).(*Clip)
	if !ok {
		t.Fatal("a flattened Clip is no longer a Clip")
	}
	if got == c || got.Cols != 4 || got.Rows != 6 || got.Top != 1 || got.Bottom != 3 {
		t.Fatalf("flattened clip %+v", got)
	}
	if r, g, b, a := got.Full.At(0, 0).RGBA(); r>>8 != 10 || g>>8 != 20 || b>>8 != 30 || a != 0xffff {
		t.Fatalf("a transparent pixel flattened to %d,%d,%d,%d, want the background", r>>8, g>>8, b>>8, a)
	}
	if again := FlattenImageRGB(c, 10, 20, 30); again != image.Image(got) {
		t.Fatal("the same clip flattened twice gave two values")
	}
	opaque := image.NewYCbCr(image.Rect(0, 0, 2, 2), image.YCbCrSubsampleRatio420)
	oc := &Clip{Image: opaque, Full: opaque}
	if FlattenImageRGB(oc, 0, 0, 0) != image.Image(oc) {
		t.Fatal("an opaque clip was copied")
	}
}

// ANSI colours shade from their xterm RGB values: the 16 system colours,
// the 6×6×6 cube and the grey ramp.
func TestShadeOfANSIColours(t *testing.T) {
	cases := []struct {
		code    uint8
		r, g, b uint8
	}{
		{0, 0, 0, 0}, {1, 128, 0, 0}, {2, 0, 128, 0}, {3, 128, 128, 0}, {4, 0, 0, 128},
		{5, 128, 0, 128}, {6, 0, 128, 128}, {7, 192, 192, 192}, {8, 128, 128, 128},
		{9, 255, 0, 0}, {10, 0, 255, 0}, {11, 255, 255, 0}, {12, 0, 0, 255},
		{13, 255, 0, 255}, {14, 0, 255, 255}, {15, 255, 255, 255},
		{16, 0, 0, 0}, {21, 0, 0, 255}, {196, 255, 0, 0}, {231, 255, 255, 255},
		{232, 8, 8, 8}, {255, 238, 238, 238},
	}
	for _, c := range cases {
		if got := ApplyShade(cell.NewColorANSI(c.code), 1); got != cell.NewColorRGB(c.r, c.g, c.b) {
			r, g, b := got.RGB()
			t.Errorf("ANSI %d = %d,%d,%d, want %d,%d,%d", c.code, r, g, b, c.r, c.g, c.b)
		}
	}
	if got := ApplyShade(cell.NewColorANSI(15), 0.5); got != cell.NewColorRGB(128, 128, 128) {
		t.Errorf("white at half = %+v", got)
	}
	if InterpolateColor(cell.NewColorANSI(0), cell.NewColorANSI(15), 0.5) != cell.NewColorRGB(127, 127, 127) {
		t.Error("black to white halfway is not mid grey")
	}
}

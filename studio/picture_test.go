package studio

import (
	"image"
	"image/color"
	"testing"
)

// The outline of a picture is where it is not transparent, leaving out the
// faintest pixels; a picture of nothing has none.
func TestOutline(t *testing.T) {
	picture := image.NewRGBA(image.Rect(0, 0, 20, 10))

	if _, ok := Outline(picture); ok {
		t.Error("an empty picture has an outline")
	}

	picture.SetRGBA(3, 2, color.RGBA{A: 255})
	picture.SetRGBA(12, 7, color.RGBA{A: opaqueThreshold})
	picture.SetRGBA(18, 9, color.RGBA{A: opaqueThreshold - 1})

	bounds, ok := Outline(picture)
	if want := image.Rect(3, 2, 13, 8); !ok || bounds != want {
		t.Errorf("outline %v, %v, want %v", bounds, ok, want)
	}
}

// An outline at an edge of the picture may be cut off there.
func TestTouchesEdge(t *testing.T) {
	size := [2]int32{100, 50}

	for _, test := range []struct {
		bounds image.Rectangle
		want   bool
	}{
		{image.Rect(10, 10, 90, 40), false},
		{image.Rect(0, 10, 90, 40), true},
		{image.Rect(10, 0, 90, 40), true},
		{image.Rect(10, 10, 100, 40), true},
		{image.Rect(10, 10, 90, 50), true},
	} {
		if got := touchesEdge(test.bounds, size); got != test.want {
			t.Errorf("touchesEdge(%v) = %v, want %v", test.bounds, got, test.want)
		}
	}
}

// The correction moves the middle of the outline to the middle of the
// picture, and scales it to fill FrontFill of the side it reaches furthest
// on.
func TestFrontCorrection(t *testing.T) {
	size := [2]int32{200, 100}

	// Tall: 44 of 100 down, centred at (60, 40).
	right, down, zoom := frontCorrection(image.Rect(50, 18, 70, 62), size)
	if right != -40 || down != -10 || !near(zoom, FrontFill/0.44) {
		t.Errorf("correction %v, %v, %v, want -40, -10, %v", right, down, zoom, FrontFill/0.44)
	}

	// Wide and centred: 160 of 200 across.
	right, down, zoom = frontCorrection(image.Rect(20, 40, 180, 60), size)
	if right != 0 || down != 0 || !near(zoom, FrontFill/0.8) {
		t.Errorf("correction %v, %v, %v, want 0, 0, %v", right, down, zoom, FrontFill/0.8)
	}
}

func near(a, b float64) bool {
	return a-b < 1e-9 && b-a < 1e-9
}

// The outline is drawn in the shape of the picture, no larger than it needs
// to be.
func TestProbeSize(t *testing.T) {
	for _, test := range []struct {
		width, height int32
		want          [2]int32
	}{
		{1920, 1080, [2]int32{640, 360}},
		{1080, 1920, [2]int32{360, 640}},
		{320, 200, [2]int32{320, 200}},
	} {
		if got := probeSize(test.width, test.height); got != test.want {
			t.Errorf("probeSize(%d, %d) = %v, want %v", test.width, test.height, got, test.want)
		}
	}
}

// An export proposes a file named after the character and the view, which
// no file in the folder has, of a name Windows takes.

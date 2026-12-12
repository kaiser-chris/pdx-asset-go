package texture

import "testing"

// A DXT1 block of red and blue, whose pixels all take the third colour, two
// thirds of the way from the first of them to the second: red comes first, so
// the block is in its four colour form.
var dxt1Block = []byte{
	0x00, 0xf8, // red
	0x1f, 0x00, // blue
	0xaa, 0xaa, 0xaa, 0xaa, // every pixel the third colour, which is 0b10 four times
}

// A DXT5 block of the same two colours, with the alpha of its pixels counting
// up from nothing.
var dxt5Block = []byte{
	255, 0, // alpha from nothing to all of it
	0x88, 0x88, 0x88, 0x88, 0x88, 0x88,
	0x00, 0xf8, 0x1f, 0x00,
	0xaa, 0xaa, 0xaa, 0xaa,
}

// A pixel of a block compressed image is worked out from the block it is in,
// the way the graphics card would work it out as it draws it.
func TestColourOfBlocks(t *testing.T) {
	red := [4]byte{255, 0, 0, 255}
	blue := [4]byte{0, 0, 255, 255}
	mixed := [4]byte{170, 0, 85, 255}

	image := &Image{Width: 4, Height: 4, Format: DXT1, Levels: 1, Data: dxt1Block}

	for _, at := range []struct {
		x, y int
		want [4]byte
	}{
		{0, 0, mixed}, {3, 3, mixed},
	} {
		if got, ok := image.Colour(at.x, at.y); !ok || got != at.want {
			t.Errorf("the pixel at %d,%d is %v, %v; want %v", at.x, at.y, got, ok, at.want)
		}
	}

	// The colours of the first two pixels are the two the block holds, the
	// indices 0b00 and 0b01 of its first byte, and a pixel outside the image
	// is not there at all.
	corner := []byte{0x00, 0xf8, 0x1f, 0x00, 0x04, 0x00, 0x00, 0x00}
	image = &Image{Width: 4, Height: 4, Format: DXT1, Levels: 1, Data: corner}

	if got, _ := image.Colour(0, 0); got != red {
		t.Errorf("the first pixel is %v, want %v", got, red)
	}

	if got, _ := image.Colour(1, 0); got != blue {
		t.Errorf("the second pixel is %v, want %v", got, blue)
	}

	if _, ok := image.Colour(4, 0); ok {
		t.Error("a pixel outside the image was read")
	}

	// A block that holds its alpha: the eight values run from one end of the
	// two it holds to the other.
	image = &Image{Width: 4, Height: 4, Format: DXT5, Levels: 1, Data: dxt5Block}

	if got, _ := image.Colour(0, 0); got[3] != 255 {
		t.Errorf("the first pixel's alpha is %d, want all of it", got[3])
	}

	if got, _ := image.Colour(1, 0); got[3] != 0 {
		t.Errorf("the second pixel's alpha is %d, want none of it", got[3])
	}

	if got, _ := image.Colour(2, 0); got[3] == 0 || got[3] == 255 {
		t.Errorf("the third pixel's alpha is %d, want something between the two", got[3])
	}

	// A DXT3 block holds four bits of alpha per pixel, which is a sixteenth
	// of the way from nothing to all of it.
	dxt3 := []byte{
		0x0f, 0xf0, // the first pixel opaque, the second clear
		0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
		0x00, 0xf8, 0x1f, 0x00,
		0x00, 0x00, 0x00, 0x00,
	}

	image = &Image{Width: 4, Height: 4, Format: DXT3, Levels: 1, Data: dxt3}

	if got, _ := image.Colour(0, 0); got[3] != 255 {
		t.Errorf("the opaque pixel's alpha is %d, want all of it", got[3])
	}

	if got, _ := image.Colour(1, 0); got[3] != 0 {
		t.Errorf("the clear pixel's alpha is %d, want none of it", got[3])
	}
}

// An image the package has no reader for is not read, which is what a palette
// of a format only the graphics card knows would be.
func TestColourRefusesWhatItCannotRead(t *testing.T) {
	for _, format := range []Format{RGBA16F, Format(0)} {
		image := &Image{Width: 4, Height: 4, Format: format, Levels: 1, Data: make([]byte, 64)}

		if _, ok := image.Colour(0, 0); ok {
			t.Errorf("a %v image was read", format)
		}
	}

	var nothing *Image

	if _, ok := nothing.Colour(0, 0); ok {
		t.Error("a missing image was read")
	}
}

// A palette is sampled at the nearest pixel, from the top left at 0 and 0.
func TestSample(t *testing.T) {
	image := &Image{Width: 3, Height: 2, Format: RGBA8, Levels: 1, Data: []byte{
		1, 0, 0, 255, 2, 0, 0, 255, 3, 0, 0, 255,
		4, 0, 0, 255, 5, 0, 0, 255, 6, 0, 0, 255,
	}}

	for _, test := range []struct {
		u, v float64
		want byte
	}{{0, 0, 1}, {1, 0, 3}, {0, 1, 4}, {1, 1, 6}, {0.5, 0, 2}, {0.4, 0.4, 2}, {-1, 2, 4}} {
		if colour, ok := image.Sample(test.u, test.v); !ok || colour[0] != test.want {
			t.Errorf("sample at %g, %g = %v, want red %d", test.u, test.v, colour, test.want)
		}
	}

	if _, ok := (&Image{}).Sample(0, 0); ok {
		t.Error("sampled an empty image")
	}
}

// A filtered sample lies between the four nearest pixels, wraps round across
// the image, so that its very edge is half the first column and half the
// last, and is held to the top and the bottom row.
func TestSampleFiltered(t *testing.T) {
	image := &Image{Width: 4, Height: 2, Format: RGBA8, Levels: 1, Data: []byte{
		0, 0, 0, 255, 40, 0, 0, 255, 80, 0, 0, 255, 120, 0, 0, 255,
		0, 100, 0, 255, 40, 100, 0, 255, 80, 100, 0, 255, 120, 100, 0, 255,
	}}

	for _, test := range []struct {
		u, v       float64
		red, green byte
	}{
		{0.125, 0.25, 0, 0},  // the centre of the first pixel
		{0.25, 0.25, 20, 0},  // between the first two columns
		{0.375, 0.5, 40, 50}, // between the two rows
		{0, 0.25, 60, 0},     // the left edge, half the last column
		{1, 0.25, 60, 0},     // the right edge, the same
		{0.125, 0, 0, 0},     // held to the top row
		{0.125, 1, 0, 100},   // held to the bottom row
	} {
		colour, ok := image.SampleFiltered(test.u, test.v)
		if !ok || colour[0] != test.red || colour[1] != test.green || colour[3] != 255 {
			t.Errorf("filtered at %g, %g = %v, want red %d and green %d", test.u, test.v, colour, test.red, test.green)
		}
	}

	if _, ok := (&Image{}).SampleFiltered(0, 0); ok {
		t.Error("sampled an empty image")
	}
}

// solidDXT1 is a DXT1 block every pixel of which is one colour, given as
// five, six and five bits of red, green and blue.
func solidDXT1(colour uint16) []byte {
	return []byte{byte(colour), byte(colour >> 8), 0, 0, 0, 0, 0, 0}
}

// A mipmap level is read as an image of its own, whatever its pixels are:
// here each level is a colour of its own, as a mod that keeps data in its
// smaller levels has them, rather than the largest made smaller.
func TestLevel(t *testing.T) {
	var data []byte

	// Eight by eight pixels are four blocks, four by four and two by two
	// one each.
	for range 4 {
		data = append(data, solidDXT1(0xf800)...)
	}

	data = append(data, solidDXT1(0x07e0)...)
	data = append(data, solidDXT1(0x001f)...)

	image := &Image{Width: 8, Height: 8, Format: DXT1, Levels: 3, Data: data}

	for level, want := range []struct {
		size   int
		colour [4]byte
	}{
		{8, [4]byte{255, 0, 0, 255}},
		{4, [4]byte{0, 255, 0, 255}},
		{2, [4]byte{0, 0, 255, 255}},
	} {
		got, ok := image.Level(level)
		if !ok || got.Width != want.size || got.Height != want.size || got.Levels != 1 {
			t.Fatalf("level %d = %+v, %v; want %d pixels square", level, got, ok, want.size)
		}

		if colour, _ := got.Colour(got.Width-1, got.Height-1); colour != want.colour {
			t.Errorf("level %d is %v, want %v", level, colour, want.colour)
		}
	}

	// A level the image does not hold, or does not have the bytes of, is
	// not there.
	if _, ok := image.Level(3); ok {
		t.Error("a fourth level of three was read")
	}

	if _, ok := image.Level(-1); ok {
		t.Error("a level before the first was read")
	}

	cut := &Image{Width: 8, Height: 8, Format: DXT1, Levels: 3, Data: data[:len(data)-1]}
	if _, ok := cut.Level(2); ok {
		t.Error("a level whose bytes are cut short was read")
	}
}

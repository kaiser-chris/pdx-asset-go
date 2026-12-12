// Package texture decodes the image files the Paradox games ship.
//
// It reads every format the games' models use, and more:
//
//   - DDS of every format, read by dds-go. DXT1, DXT3 and DXT5 blocks, or
//     their BC1 to BC3 spellings behind a DX10 header, stay compressed, since
//     the GPU takes them as they are, with every mipmap level the file holds.
//     Four half floats a pixel stay half floats. Everything else, BC4 to BC7
//     and uncompressed pixels of any layout among them, is decoded to pixels.
//   - Targa and PNG.
//
// The package is plain Go: it knows nothing about raylib or OpenGL, so it can
// be tested on its own, and handing an Image to the GPU is the render
// package's job. Decoding never trusts a header further than the file backs
// it up: a size that claims more pixels than the file holds is refused before
// anything is allocated for it.
package texture

import (
	"bytes"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"path/filepath"
	"strings"
)

// Format is how the pixels of an Image are stored.
type Format int

const (
	// RGBA8 is four bytes per pixel in red, green, blue, alpha order, with
	// the first row at the top.
	RGBA8 Format = iota + 1

	// The block compressions, each storing a block of four by four pixels.
	DXT1
	DXT1Alpha
	DXT3
	DXT5

	// RGBA16F is four half floats per pixel, in red, green, blue, alpha
	// order: light brighter than white, as the cube maps of Europa
	// Universalis 5 hold it.
	RGBA16F
)

func (f Format) String() string {
	switch f {
	case RGBA8:
		return "RGBA8"
	case DXT1:
		return "DXT1"
	case DXT1Alpha:
		return "DXT1 with alpha"
	case DXT3:
		return "DXT3"
	case DXT5:
		return "DXT5"
	case RGBA16F:
		return "RGBA16F"
	}

	return "unknown"
}

// Compressed reports whether the format is a block compression.
func (f Format) Compressed() bool {
	return f >= DXT1 && f <= DXT5
}

// BlockSize is how many bytes one block of four by four pixels takes, for a
// block compression.
func (f Format) BlockSize() int {
	switch f {
	case DXT1, DXT1Alpha:
		return 8
	case DXT3, DXT5:
		return 16
	}

	return 0
}

// Image is a decoded image, the way a graphics card takes it.
//
// Data holds Levels mipmap levels one after another, largest first, which is
// the order a DDS file and the graphics card both keep them in. Decoded pixels
// only ever hold the largest level; the smaller ones can be made on the GPU.
type Image struct {
	Width, Height int
	Format        Format
	Levels        int
	Data          []byte
}

// Decode reads an image file.
//
// name is only used for its extension, so the bytes can come from anywhere.
func Decode(name string, data []byte) (*Image, error) {
	if len(data) == 0 {
		return nil, fmt.Errorf("%s is empty", name)
	}

	extension := strings.ToLower(filepath.Ext(name))

	var (
		decoded *Image
		err     error
	)

	switch extension {
	case ".dds":
		decoded, err = DecodeDDS(data)

	case ".tga":
		var pixels *Pixels

		pixels, err = DecodeTGA(data)
		if err == nil {
			decoded = pixels.Image()
		}

	case ".png":
		decoded, err = decodePNG(data)

	default:
		err = fmt.Errorf("%q files are not ones this reads", extension)
	}

	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}

	return decoded, nil
}

// decodePNG reads a PNG file into RGBA8 pixels.
func decodePNG(data []byte) (*Image, error) {
	config, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}

	if config.Width > MaxSize || config.Height > MaxSize {
		return nil, fmt.Errorf("PNG image claims to be %dx%d, more than the %d this reads", config.Width, config.Height, MaxSize)
	}

	picture, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}

	bounds := picture.Bounds()

	// Drawing into a non-premultiplied image keeps the colour of a pixel that
	// is partly transparent, which is what a texture holds.
	rgba := image.NewNRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
	draw.Draw(rgba, rgba.Bounds(), picture, bounds.Min, draw.Src)

	return &Image{Width: bounds.Dx(), Height: bounds.Dy(), Format: RGBA8, Levels: 1, Data: rgba.Pix}, nil
}

// Pixels is a decoded image, four bytes per pixel in red, green, blue, alpha
// order, with the first row at the top.
type Pixels struct {
	Width  int
	Height int
	Data   []byte
}

// NewPixels allocates an image of the given size.
func NewPixels(width, height int) *Pixels {
	return &Pixels{Width: width, Height: height, Data: make([]byte, width*height*4)}
}

// At returns the offset of a pixel in Data.
func (p *Pixels) At(x, y int) int {
	return (y*p.Width + x) * 4
}

// Set writes one pixel.
func (p *Pixels) Set(x, y int, r, g, b, a byte) {
	offset := p.At(x, y)
	p.Data[offset] = r
	p.Data[offset+1] = g
	p.Data[offset+2] = b
	p.Data[offset+3] = a
}

// Image turns the pixels into an Image of one level.
func (p *Pixels) Image() *Image {
	return &Image{Width: p.Width, Height: p.Height, Format: RGBA8, Levels: 1, Data: p.Data}
}

// Level returns one mipmap level of the image as an image of its own, 0
// being the largest, which holds the bytes of the image rather than a copy of
// them. A level the image does not hold, or whose bytes it does not have
// whole, is not there, which the second result says.
//
// The smaller levels are not always made from the largest: a tool can write
// what it likes into them, and some mods keep data there that their shaders
// read back at one level.
func (i *Image) Level(level int) (*Image, bool) {
	if i == nil || level < 0 || level >= i.Levels {
		return nil, false
	}

	width, height, at := i.Width, i.Height, 0

	for range level {
		at += i.Format.levelSize(width, height)
		width, height = max(width/2, 1), max(height/2, 1)
	}

	size := i.Format.levelSize(width, height)
	if size == 0 || at+size > len(i.Data) {
		return nil, false
	}

	return &Image{Width: width, Height: height, Format: i.Format, Levels: 1, Data: i.Data[at : at+size : at+size]}, true
}

// levelSize is how many bytes a level of a width and a height takes, or 0 for
// a format whose size the package does not know.
func (f Format) levelSize(width, height int) int {
	switch {
	case f.Compressed():
		return (width + 3) / 4 * ((height + 3) / 4) * f.BlockSize()
	case f == RGBA8:
		return width * height * 4
	case f == RGBA16F:
		return width * height * 8
	}

	return 0
}

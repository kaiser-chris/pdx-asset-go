package studio

import (
	"image"
	"image/color"

	"github.com/kaiser-chris/pdx-asset-go/render"
)

// Picture draws the portrait as the viewer shows it, into a picture of a
// size of its own over a background, transparent or not. The camera sees as
// much from top to bottom as the viewer does, and as far to the sides as the
// picture's shape lets it. The viewer is left at that size; it needs raylib
// drawing to be active.
func (s *Studio) Picture(width, height int32, background color.RGBA) *image.RGBA {
	viewer := s.Viewer
	kept := viewer.Background

	defer func() { viewer.Background = kept }()

	viewer.Resize(width, height)
	viewer.Background = background
	viewer.Look.Lighting = s.Lighting()
	viewer.Draw(s.Models()...)

	return viewer.Image()
}

// Front draws the whole character from straight in front, in a viewer of its
// own so that the studio's view is left as it is.
//
// No box says where the character reaches once it is posed and holding its
// props, so the camera is fitted to what it actually draws: the character's
// outline is drawn small, and the camera moved and zoomed until the outline
// fills the picture, with a margin, and touches none of its edges.
func (s *Studio) Front(width, height int32, background color.RGBA) *image.RGBA {
	models := s.Models()

	box := s.FigureBox()
	viewer := s.Renderer.NewViewer(1, 1)

	defer viewer.Unload()

	viewer.Look = s.Viewer.Look
	viewer.Look.Lighting = s.Lighting()
	viewer.FieldOfView = 0
	viewer.Frame(box[0], box[1])
	viewer.Reset()

	fitFront(viewer, models, probeSize(width, height))

	viewer.Resize(width, height)
	viewer.Background = background
	viewer.Draw(models...)

	return viewer.Image()
}

// FrontFill is how much of the picture Front fills with the character, along
// whichever side it reaches furthest on.
const FrontFill = 0.9

// The fitting of the front view: the longest side of the outline drawn to
// fit it by, and how many times at most it is drawn.
const (
	probeLongest   = 640
	maxFrontProbes = 8
)

// probeSize is the size the outline is drawn at: the shape of the picture,
// no larger than probeLongest.
func probeSize(width, height int32) [2]int32 {
	scale := min(float64(probeLongest)/float64(max(width, height, 1)), 1)

	return [2]int32{max(int32(float64(width)*scale+0.5), 1), max(int32(float64(height)*scale+0.5), 1)}
}

// fitFront moves and zooms the camera of a viewer until the outline of the
// models fills FrontFill of the picture and touches none of its edges.
//
// The outline is drawn without the lighting, whose shadows and ambient
// occlusion change nothing of where the character is and take time, over a
// transparent background, so that whatever is not transparent is the
// character.
func fitFront(viewer *render.Viewer, models []*render.Model, size [2]int32) {
	look := viewer.Look
	defer func() { viewer.Look, viewer.Background = look, color.RGBA{} }()

	viewer.Look.Lighting = nil
	viewer.Background = color.RGBA{}
	viewer.Resize(size[0], size[1])

	for range maxFrontProbes {
		viewer.Draw(models...)

		bounds, ok := Outline(viewer.Image())
		if !ok {
			return
		}

		// Cut off at an edge: how far it reaches beyond is unknown, so the
		// camera backs away and looks again.
		if touchesEdge(bounds, size) {
			viewer.Zoom(0.5)

			continue
		}

		right, down, zoom := frontCorrection(bounds, size)
		if right == 0 && down == 0 && zoom > 0.99 && zoom < 1.01 {
			return
		}

		perPixel := viewer.UnitsPerPixel()
		viewer.Pan(right*perPixel, -down*perPixel)
		viewer.Zoom(zoom)
	}
}

// frontCorrection is how far the middle of an outline lies from the middle
// of a picture, in pixels right and down, and how much larger it has to be
// drawn to fill FrontFill of the picture.
func frontCorrection(bounds image.Rectangle, size [2]int32) (right, down, zoom float64) {
	right = float64(bounds.Min.X+bounds.Max.X)/2 - float64(size[0])/2
	down = float64(bounds.Min.Y+bounds.Max.Y)/2 - float64(size[1])/2

	filled := max(float64(bounds.Dx())/float64(size[0]), float64(bounds.Dy())/float64(size[1]))

	// Within half a pixel the outline is as near the middle as it can be.
	if right > -0.5 && right < 0.5 {
		right = 0
	}

	if down > -0.5 && down < 0.5 {
		down = 0
	}

	return right, down, FrontFill / filled
}

// touchesEdge reports whether an outline reaches an edge of a picture.
func touchesEdge(bounds image.Rectangle, size [2]int32) bool {
	return bounds.Min.X <= 0 || bounds.Min.Y <= 0 || bounds.Max.X >= int(size[0]) || bounds.Max.Y >= int(size[1])
}

// opaqueThreshold is the least alpha a pixel counts as drawn with, which
// leaves out the faintest edges of what is translucent.
const opaqueThreshold = 8

// Outline is the smallest rectangle holding every pixel of a picture that is
// not transparent, and whether there is any: the outline of the character
// drawn over a transparent background.
func Outline(picture *image.RGBA) (image.Rectangle, bool) {
	bounds := picture.Bounds()
	found := image.Rectangle{Min: bounds.Max, Max: bounds.Min}

	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			if picture.RGBAAt(x, y).A < opaqueThreshold {
				continue
			}

			found.Min.X, found.Min.Y = min(found.Min.X, x), min(found.Min.Y, y)
			found.Max.X, found.Max.Y = max(found.Max.X, x+1), max(found.Max.Y, y+1)
		}
	}

	return found, !found.Empty()
}

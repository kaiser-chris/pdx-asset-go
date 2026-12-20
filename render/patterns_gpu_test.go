//go:build uitest

package render

import (
	"image"
	"runtime"
	"testing"

	rl "github.com/gen2brain/raylib-go/raylib"

	"github.com/kaiser-chris/pdx-asset-go/pattern"
)

// A graphics card with too few texture units draws the patterns of a part in a
// pass of their own, as a Mac does, and the picture is the one drawn in one go:
// the colours, the surface and the material of every channel of the mask, seen
// from the side as well, and through each effect that draws a pattern.
func TestDrawsPatternsInAPassOfTheirOwnAlike(t *testing.T) {
	draw := func(separate bool) []*image.RGBA {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()

		rl.SetTraceLogLevel(rl.LogWarning)
		rl.SetConfigFlags(rl.FlagWindowHidden)
		rl.InitWindow(64, 64, "pattern tests")
		defer rl.CloseWindow()

		renderer, err := newRenderer(separate)
		if err != nil {
			t.Fatal(err)
		}
		defer renderer.Unload()

		if separate && renderer.patterns.shader.ID == 0 {
			t.Fatal("told to draw the patterns in a pass of their own, the renderer draws them in one go")
		}

		var pictures []*image.RGBA

		for _, effect := range []string{"portrait_attachment_pattern", "portrait_attachment_pattern_alpha_to_coverage"} {
			for _, mask := range [][4]byte{{255, 0, 0, 0}, {0, 200, 0, 0}, {60, 0, 120, 0}, {0, 0, 0, 255}, {90, 120, 60, 200}, {}} {
				source := accessoryQuad(t, mask)
				source.Parts[0].Shader = effect

				// An alpha in between is drawn in the second stage of alpha
				// to coverage, laid over what is there.
				source.Parts[0].Textures.Diffuse = filled(1, 1, [4]byte{220, 200, 180, 160})

				for channel := range pattern.Channels {
					layer := &source.Parts[0].Accessory.Patterns[0].Layers[channel]
					layer.Normal = filled(1, 1, [4]byte{0, byte(90 + 30*channel), 0, 150})
					layer.Properties = filled(1, 1, [4]byte{byte(250 - 40*channel), 90, byte(60 * channel), 140})
				}

				uploaded, err := renderer.Upload(source)
				if err != nil {
					t.Fatal(err)
				}

				// Two sizes, so that the pictures of the pass are made again.
				for _, size := range []int32{64, 96} {
					viewer := renderer.NewViewer(size, size)
					viewer.Frame(uploaded.Min, uploaded.Max)
					viewer.Rotate(0.6, 0.2)

					rl.BeginDrawing()
					viewer.Draw(uploaded)
					rl.EndDrawing()

					pictures = append(pictures, viewer.Image())
					viewer.Unload()
				}

				uploaded.Unload()
			}
		}

		return pictures
	}

	whole, separate := draw(false), draw(true)

	for index := range whole {
		drawn := 0

		for at, value := range whole[index].Pix {
			if value != 0 {
				drawn++
			}

			if difference := int(value) - int(separate[index].Pix[at]); difference < -1 || difference > 1 {
				t.Fatalf("picture %d differs at byte %d: %d in one go, %d in passes", index, at, value, separate[index].Pix[at])
			}
		}

		if drawn == 0 {
			t.Errorf("picture %d shows nothing", index)
		}
	}
}

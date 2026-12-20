//go:build uitest

package render

import (
	"fmt"
	"image"
	"math"
	"os"
	"slices"
	"testing"

	rl "github.com/gen2brain/raylib-go/raylib"

	"github.com/kaiser-chris/pdx-parser-go/asset"
	"github.com/kaiser-chris/pdx-parser-go/folders"

	"github.com/kaiser-chris/pdx-asset-go/entity"
)

// The clothes and hats of a real game that patterns colour are drawn alike in
// one go and with their patterns in a pass of their own, as a Mac draws them.
//
// An effect drawn with alpha to coverage lays its soft edges over what is there.
// Where such an edge covers another of the same part, the one behind is drawn in
// the pattern of the nearest, which is all the pass holds, so those are held to
// how far the picture is off on average, and every other to each of its pixels.
func TestRenderInstalledPatternsAlike(t *testing.T) {
	game := os.Getenv("PDX_GAME_DIR")
	if game == "" {
		t.Skip("set PDX_GAME_DIR to the game folder to run this test")
	}

	set := folders.Open([]folders.Source{{Name: "game", Path: game}})
	assets := asset.Load(set)
	loader := entity.NewLoader(set, assets)

	whole := withRenderer(t)

	separate, err := newRenderer(true)
	if err != nil {
		t.Fatal(err)
	}
	defer separate.Unload()

	var names []string
	for name := range assets.Entities.All() {
		names = append(names, name)
	}

	slices.Sort(names)

	// Enough of them to see every kind, spread over all of their names.
	const wanted, size = 40, 256

	solid, soft, worst, worstOf := 0, 0, 0.0, ""

	for step := 0; step < len(names) && solid+soft < wanted; step++ {
		name := names[step*7919%len(names)]
		if _, ok := assets.MeshOf(name); !ok {
			continue
		}

		built, _, err := loader.Load(name)
		if err != nil {
			continue
		}

		patterned, coverage := false, false
		for index := range built.Parts {
			look := lookOf(&built.Parts[index])
			patterned = patterned || built.Parts[index].Accessory != nil && look.patterned
			coverage = coverage || look.coverage
		}

		if !patterned {
			loader.Forget()

			continue
		}

		draw := func(renderer *Renderer) *image.RGBA {
			uploaded, err := renderer.Upload(built)
			if err != nil {
				t.Fatal(err)
			}
			defer uploaded.Unload()

			viewer := renderer.NewViewer(size, size)
			defer viewer.Unload()

			viewer.Frame(uploaded.Min, uploaded.Max)
			viewer.Rotate(0.5, 0.15)

			rl.BeginDrawing()
			viewer.Draw(uploaded)
			rl.EndDrawing()

			return viewer.Image()
		}

		one, other := draw(whole), draw(separate)
		loader.Forget()

		drawn := covered(one)
		if drawn == 0 {
			continue
		}

		// What is see-through shows as little of its colour as of itself.
		differing, off := 0, 0.0

		for at := 0; at < len(one.Pix); at += 4 {
			most := 0.0

			for channel := range 3 {
				shown := float64(one.Pix[at+channel]) * float64(one.Pix[at+3]) / 255
				shownOther := float64(other.Pix[at+channel]) * float64(other.Pix[at+3]) / 255
				most = max(most, math.Abs(shown-shownOther))
			}

			off += most

			if most > 2 {
				differing++
			}
		}

		off /= float64(drawn)

		if coverage {
			soft++
		} else {
			solid++
		}

		if off > worst {
			worst, worstOf = off, name
		}

		if !coverage && differing > 0 || off > 2 {
			t.Errorf("%s: %d of %d pixels differ, by %.2f of 255 on average", name, differing, drawn, off)
			dump(t, one, fmt.Sprintf("%s_whole.png", name))
			dump(t, other, fmt.Sprintf("%s_separate.png", name))
		}
	}

	if solid+soft == 0 {
		t.Fatal("the game has nothing patterns colour")
	}

	t.Logf("compared %d of solid effects and %d of soft edges; %q is off the most, by %.2f of 255 on average", solid, soft, worstOf, worst)
}

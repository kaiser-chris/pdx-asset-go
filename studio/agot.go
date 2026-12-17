package studio

import (
	"github.com/kaiser-chris/pdx-asset-go/render"
	"github.com/kaiser-chris/pdx-asset-go/texture"
	"github.com/kaiser-chris/pdx-parser-go/folders"
)

// A Game of Thrones, a mod of Crusader Kings 3, keeps data in its decal
// textures that its own portrait shaders read back: a small mipmap level of
// each decal is painted in blocks of four by four pixels, each block a colour
// that tells the shader what the decal is for. Some of its genes lay decals
// that are no picture at all, but carry a value for the shader, such as the
// colours of a dragon, laid over the body of every character with a palette
// in place of a picture; the shader hides them, and the studio, which does
// not run the mod's shaders, has to as well. Drawn, they painted every human
// body in rainbow colours.
//
// What is read here are the rules of the mod's gfx/FX/jomini/portrait_decals.fxh
// for the heads and bodies of characters, its DecodeDiffuseMIPs and
// DecodePropertiesMIPs. The rest of what its markers say, such as decals
// recoloured to the hair or drawn on the eyes alone, is not drawn.

// agotShaders is a file of the mod's shaders, which says the folders draw
// portraits with them.
const agotShaders = "gfx/FX/agot_portrait_decals_shared.fxh"

// usesAgotShaders says the folders hold the mod's portrait shaders.
func usesAgotShaders(set *folders.Set) bool {
	_, found := set.Find(agotShaders)

	return found
}

// agotMarkerSize is how wide the level the markers are painted into is: the
// mod paints the seventh level of its decals of 1024 pixels, which is 16, and
// reads the level of that size of a texture of any other size.
const agotMarkerSize = 16

// agotTolerance is how far a marker may be from its colour, out of one, as the
// mod's AGOT_MARKER_CHECK_TOLERANCE has it: the block compression moves the
// colours a little.
const agotTolerance = 0.02

// The colours of the mod's markers, AGOT_MASK_* of its agot_markers.fxh.
var (
	agotRed      = [3]float64{1, 0, 0}
	agotGreen    = [3]float64{0, 1, 0}
	agotBlue     = [3]float64{0, 0, 1}
	agotYellow   = [3]float64{1, 1, 0}
	agotCyan     = [3]float64{0, 1, 1}
	agotHalfRed  = [3]float64{0.5, 0, 0}
	agotHalfBlue = [3]float64{0, 0, 0.5}
)

// The pixels of the marker level the mod reads: which kind of decal it is,
// and which body part it is drawn on alone.
var (
	agotControlTexel  = [2]int{1, 1}
	agotBodyPartTexel = [2]int{5, 1}
)

// agotControls are the kinds of decal that only carry a value for the
// shader, which never draws them: the decay of clothes, salt and pepper hair,
// the choice of a face paint and of a body hair colour, and the palette of a
// dragon's colours.
var agotControls = [][3]float64{agotRed, agotGreen, agotBlue, agotHalfRed, agotHalfBlue}

// agotOwnBodyParts are the body parts a decal can be drawn on alone, which
// are not those of a character's head and body: the eyes, and a dragon's
// body, wings, horns and eyes.
var agotOwnBodyParts = [][3]float64{agotGreen, agotRed, agotBlue, agotYellow, agotCyan}

// agotOwnPropertiesParts are those of the properties maps of decals: a decal
// that is not drawn, and one drawn on the eyes alone.
var agotOwnPropertiesParts = [][3]float64{agotRed, agotGreen}

// withoutAgotMarked leaves out of decals what the mod's shaders do not draw
// on a character's head and body: a decal whose diffuse map is marked as a
// control or as one of another body part, and a properties map marked as one
// not drawn there.
func withoutAgotMarked(decals []render.Decal) []render.Decal {
	kept := make([]render.Decal, 0, len(decals))

	for _, decal := range decals {
		if decal.Diffuse != nil &&
			(agotMarked(decal.Diffuse, agotControlTexel, agotControls) || agotMarked(decal.Diffuse, agotBodyPartTexel, agotOwnBodyParts)) {
			continue
		}

		if agotMarked(decal.Properties, agotBodyPartTexel, agotOwnPropertiesParts) {
			decal.Properties = nil
		}

		// A decal with no map left lays nothing.
		if decal.Diffuse == nil && decal.Normal == nil && decal.Properties == nil {
			continue
		}

		kept = append(kept, decal)
	}

	return kept
}

// agotMarked says a pixel of the marker level of a texture is one of the
// colours. A texture with no level of that size has no markers.
func agotMarked(image *texture.Image, texel [2]int, colours [][3]float64) bool {
	marker, ok := agotMarkerLevel(image)
	if !ok {
		return false
	}

	pixel, ok := marker.Colour(texel[0], texel[1])
	if !ok {
		return false
	}

	for _, colour := range colours {
		near := true

		for channel := range 3 {
			if d := float64(pixel[channel])/255 - colour[channel]; d < -agotTolerance || d > agotTolerance {
				near = false
			}
		}

		if near {
			return true
		}
	}

	return false
}

// agotMarkerLevel is the level of a texture the markers are painted into.
func agotMarkerLevel(image *texture.Image) (*texture.Image, bool) {
	if image == nil {
		return nil, false
	}

	for level := range image.Levels {
		found, ok := image.Level(level)
		if !ok {
			return nil, false
		}

		if found.Width == agotMarkerSize && found.Height == agotMarkerSize {
			return found, true
		}
	}

	return nil, false
}

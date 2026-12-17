package studio

import (
	"github.com/kaiser-chris/pdx-asset-go/render"
	"github.com/kaiser-chris/pdx-asset-go/texture"
	"github.com/kaiser-chris/pdx-parser-go/game"
	staged "github.com/kaiser-chris/pdx-parser-go/portrait"
)

// The games light their portraits with the same shaders but grade them each
// their own way: how the light is exposed and tonemapped into colours, which
// environment a portrait starts in. Victoria 3 sets its grading in the engine,
// where no file shows it, so it is fitted to its portrait editor; Europa
// Universalis 5 and Crusader Kings 3 write theirs into
// gfx/portraits/jomini_environment.txt. Each game is kept apart, so that
// fitting one never moves the others.
//
// Which game the folders are is told by pdx-parser-go's game.OfSet, from how
// they are laid out.

// Grading is how a game grades its portraits.
type Grading struct {
	// Game is the game graded so.
	Game game.Game

	// DefaultEnvironment is the environment a portrait is lit by unless
	// another is picked: the one the game's portrait editor starts in.
	DefaultEnvironment string

	// Grade sets how the light of a lighting is turned into colours, by the
	// settings every environment shares.
	Grade func(lighting *render.Lighting, settings staged.Settings)

	// Occludes says whether the portrait is darkened by the ambient
	// occlusion the settings ask for.
	Occludes bool

	// MirroredHair says the hair colour is looked up in its palette from
	// the other side, filtered as a graphics card does; see HairColour.
	MirroredHair bool
}

// GradingOf is the grading of a game. A game not told apart is graded as
// Victoria 3, as every folder was before the games were told apart.
func GradingOf(of game.Game) Grading {
	switch of {
	case game.EuropaUniversalis5:
		return europaUniversalis5Grading

	case game.CrusaderKings3:
		return crusaderKings3Grading
	}

	return victoria3Grading
}

// victoria3Grading grades as Victoria 3's portrait editor does.
var victoria3Grading = Grading{
	Game:               game.Victoria3,
	DefaultEnvironment: "environment_standard",
	Occludes:           true,
	MirroredHair:       true,
	Grade: func(lighting *render.Lighting, settings staged.Settings) {
		// The game tonemaps its portraits by the ACES filmic curve, which it
		// sets in the engine: its pictures match it and not the curve of John
		// Hable that the settings give, which the rest of the game is drawn
		// with. The exposure is fitted to them too.
		lighting.ACES = true
		lighting.Exposure = victoria3Exposure

		restore(lighting, settings)
	},
}

// victoria3Exposure is the fixed exposure Victoria 3 turns the light of an
// environment into colours with. The game sets it in the engine, which ships
// no file it can be read from; this is fitted to its portrait editor, whose
// pictures of environment_standard it matches in brightness and colour.
const victoria3Exposure = 0.6

// europaUniversalis5Grading grades as Europa Universalis 5 does, by its
// settings; see gradeBySettings.
//
// Its settings ask for ambient occlusion as well, but its portraits show
// next to none: the creases of the throat are pink in the game's pictures,
// where the occlusion of its ssao.shader, darkening the head towards black,
// draws them grey. How strongly it Occludes rests on the points around a
// pixel the engine compares, which it does not ship, so the portrait is
// drawn without it rather than with a guess.
var europaUniversalis5Grading = Grading{
	Game:               game.EuropaUniversalis5,
	DefaultEnvironment: "portrait_editor",
	Occludes:           false,
	Grade: func(lighting *render.Lighting, settings staged.Settings) {
		gradeBySettings(lighting, settings, europaUniversalis5Brightness)
	},
}

// europaUniversalis5Brightness is how much less light Europa Universalis 5's
// engine turns into colours than the renderer does from the same lights and
// the same exposure: the game's pictures of gui_portrait at the exposure its
// settings give are as bright as the renderer's at that times this. It is the
// exposure Victoria 3 is fitted with too, which suggests the renderer's lights
// are that much brighter than the engine's, but each game keeps its own.
const europaUniversalis5Brightness = 0.6

// crusaderKings3Grading grades as Crusader Kings 3 does, by its settings, the
// way Europa Universalis 5 is graded: its jomini_environment.txt asks for a
// FixedExposure of 1.5 and the Uncharted curve too. It starts in
// environment_head, which its ruler designer and most of its interface draw a
// portrait in.
//
// Its skin is lit as its own portrait.shader lights it: the lights shine
// through skin and teeth, and nothing glows of its own hue, as the fake
// subsurface scattering of the other games has their skin do, which in its
// dark environments, such as the blue of environment_event_alley, drew the
// skin red where the game draws it grey and blue.
//
// The ambient occlusion it is drawn without and the hair colour, read from its
// palette as the palette reads rather than mirrored as Victoria 3 draws it,
// are borrowed from Europa Universalis 5 and not yet compared with the game.
var crusaderKings3Grading = Grading{
	Game:               game.CrusaderKings3,
	DefaultEnvironment: "environment_head",
	Occludes:           false,
	MirroredHair:       false,
	Grade: func(lighting *render.Lighting, settings staged.Settings) {
		gradeBySettings(lighting, settings, crusaderKings3Brightness)
		lighting.Translucency = true
	},
}

// crusaderKings3Brightness is how much more light Crusader Kings 3's engine
// turns into colours than the renderer does from the same lights and the same
// exposure: none, as far as the game's portrait editor shows. Its pictures of
// a woman from scratch, of skin_color 0 0 and 63 82, in environment_body and
// environment_dog_kennels match the renderer's at the exposure its settings
// give. At twice it, which pictures of Queen Ingebjorg seemed to ask for,
// the skin was drawn pale and the eyebrows dark against it.
const crusaderKings3Brightness = 1.0

// gradeBySettings grades as the games that write their grading into their
// settings do: a FixedExposure of exposure, made brightness times as bright
// for the renderer, and the Uncharted curve of John Hable that tonemap_curve
// shapes, as their restorescene.shader applies them. Settings that ask for
// another curve are tonemapped by the ACES filmic curve.
func gradeBySettings(lighting *render.Lighting, settings staged.Settings, brightness float32) {
	exposure := 1.0
	if settings.ExposureFunction == "FixedExposure" {
		exposure = settings.Exposure.Or(1)
	}

	lighting.Exposure = float32(exposure) * brightness

	if curve, ok := settings.Tonemap.Get(); ok && settings.TonemapFunction == "Uncharted" {
		lighting.Tonemap = &render.Tonemap{
			ShoulderStrength: float32(curve.ShoulderStrength),
			LinearStrength:   float32(curve.LinearStrength),
			LinearAngle:      float32(curve.LinearAngle),
			ToeStrength:      float32(curve.ToeStrength),
			ToeNumerator:     float32(curve.ToeNumerator),
			ToeDenominator:   float32(curve.ToeDenominator),
			LinearWhite:      float32(curve.LinearWhite),
		}
	} else {
		lighting.ACES = true
	}

	restore(lighting, settings)
}

// restore sets what the games do to the colours once tonemapped, as their
// RestoreScene does: scale their value and saturation and balance them.
func restore(lighting *render.Lighting, settings staged.Settings) {
	lighting.ValueScale = float32(settings.ValueScale.Or(1))
	lighting.SaturationScale = float32(settings.SaturationScale.Or(1))

	if balance, ok := settings.ColorBalance.Get(); ok {
		lighting.ColorBalance = [3]float32{float32(balance[0]), float32(balance[1]), float32(balance[2])}
	}
}

// HairColour looks the hair colour up in its palette where a DNA's two
// numbers from 0 to 1 point, as the game does.
//
// Victoria 3 draws its hair as though it read the palette from the other
// side, across: in its portrait editor, hair_color at 99 and 97 percent
// across is a near grey, the colour of the palette's first columns, where
// its last columns are a deep red, and at 100 percent a warm brown, half the
// first column and half the last, as a graphics card filtering the palette
// and wrapping round across it would give. Its eyes are drawn as the palette
// reads, for the ethnicities write blue eyes at the blue side of the eye
// palette, and nothing shows its skin to be drawn otherwise. Europa
// Universalis 5 is not known to do the same, and is read as it is, and so,
// until it is compared, is Crusader Kings 3.
func (g Grading) HairColour(palette *texture.Image, across, down float64) ([4]byte, bool) {
	if g.MirroredHair {
		return palette.SampleFiltered(1-across, down)
	}

	return palette.Sample(across, down)
}

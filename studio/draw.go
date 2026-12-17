package studio

import (
	"github.com/kaiser-chris/pdx-asset-go/render"
	"github.com/kaiser-chris/pdx-parser-go/character"
	"github.com/kaiser-chris/pdx-parser-go/genes"
	"github.com/kaiser-chris/pdx-parser-go/report"
)

// Colour sets the colours of the skin, the hair and the eyes from the
// palettes, where the colour genes of a character pick them, as the DNA's two
// numbers for each from 0 to 255. A palette that could not be read leaves its
// colour as the renderer has it. A game whose portrait settings say its
// palettes are sRGB, as Europa Universalis 5's do, multiplies by the colour
// in linear light; the others by the colour as it is stored. The morph genes
// shift the colour picked first, by its hue, saturation and value, as they
// grey the hair of the old. The skin colour is blended into the decals as
// they are laid, so Morph lays them again after.
func (s *Studio) Colour(c *character.Character) {
	look := &s.Viewer.Look
	look.PaletteColor, look.HairColor, look.EyeColor = render.DefaultLook.PaletteColor, render.DefaultLook.HairColor, render.DefaultLook.EyeColor

	// The looks may move a colour, as a portrait modifier's colour change
	// does.
	var dressed *genes.DNA
	if c.Looks.Dressed {
		dressed = c.Dressed().DNA
	}

	for what, target := range map[string]*[3]float32{"skin": &look.PaletteColor, "hair": &look.HairColor, "eye": &look.EyeColor} {
		gene, ok := c.Colour(what)
		if !ok {
			continue
		}

		place := gene.Value
		if allele, ok := dressed.Dominant(gene.Gene.Key); ok {
			place = [2]int{allele.Value, allele.Second}
		}

		across, down := float64(place[0])/character.MaxValue, float64(place[1])/character.MaxValue
		palette := s.Data.Palettes[what]

		lookUp := palette.Sample
		if what == "hair" {
			lookUp = func(across, down float64) ([4]byte, bool) {
				return s.Staging.Grading.HairColour(palette, across, down)
			}
		}

		if colour, ok := lookUp(across, down); ok {
			colour = render.ShiftHSV(colour, c.ColourShift(what))

			*target = render.PaletteColour(colour)
			if s.Data.Assembly.SRGBColorPalettes {
				*target = render.SRGBPaletteColour(colour)
			}
		}
	}
}

// Morph morphs the models by the attributes of a character, draws the skin
// of the head with the texture override its genes pick, and lays the decals
// its genes lay at its age over the skin of the body and the head, in the
// skin colour Colour set. A decal that cannot be laid is reported once, and
// the portrait drawn without it. The games' overrides are all of faces, so
// they are laid over the head.
func (s *Studio) Morph(c *character.Character) {
	if !s.Loaded() {
		return
	}

	attributes := c.Attributes()
	s.Body.Morph(attributes)
	s.Head.Morph(attributes)

	decals := s.Decals(c)

	if err := s.Head.OverrideSkin(headBodyPart, skinOverride(c, s.Data.Textures)); err != nil && err.Error() != s.decalProblem {
		s.decalProblem = err.Error()
		s.problem(err)
	}

	for _, uploaded := range []*render.Model{s.Body, s.Head} {
		err := uploaded.LayDecals(decals, s.Viewer.Look)
		if err == nil || err.Error() == s.decalProblem {
			continue
		}

		s.decalProblem = err.Error()
		s.problem(err)
	}
}

// Update draws a character as it is now, reading what it needs there and
// then: the parts it picks and the props of what it plays, its colours, its
// morphs and its decals, and reports what it found wrong in them. It is for
// a tool that draws a character once and stops; an editor that draws every
// frame dresses a character off the thread that draws, with Dress and Take,
// and colours and morphs it only when that changed.
func (s *Studio) Update(c *character.Character) (report.Diagnostics, error) {
	var diagnostics report.Diagnostics

	if !s.Loaded() {
		return diagnostics, nil
	}

	for {
		reading, _, problems := s.Dress(c)
		diagnostics = append(diagnostics, problems...)

		if reading == nil {
			break
		}

		took, problems, err := s.Take(reading.Read())
		diagnostics = append(diagnostics, problems...)

		if err != nil {
			return diagnostics, err
		}

		if took.Body {
			c.SetDrawable(s.Attributes())
		}
	}

	s.Colour(c)
	s.Morph(c)

	return diagnostics, nil
}

// Draw frames the portrait if it is yet to be framed, lights it by the
// environment picked, and draws it, posed as it is, into the viewer's
// picture: nothing but the background for no portrait. It needs raylib
// drawing to be active.
func (s *Studio) Draw() {
	if !s.Loaded() {
		s.Viewer.Draw()

		return
	}

	width, height := s.Viewer.Size()
	if s.Framing && width > 1 && height > 1 {
		s.Frame()
		s.Framing = false
	}

	s.Viewer.Look.Lighting = s.Lighting()
	s.Viewer.Draw(s.Models()...)
}

// Face is the box the head fits in where it is now. The box of a model is
// that of its meshes as they rest, and the face goes where the body it
// follows and its own animations take it, which is as far as the bone of the
// head has moved.
func (s *Studio) Face() [2][3]float32 {
	box := [2][3]float32{s.Head.Min, s.Head.Max}

	for _, joint := range faceJoints {
		rest, posed, ok := s.Head.JointPosition(joint)
		if !ok {
			continue
		}

		for axis := range 3 {
			box[0][axis] += posed[axis] - rest[axis]
			box[1][axis] += posed[axis] - rest[axis]
		}

		return box
	}

	return box
}

// FigureBox is the box the whole figure fits in: the body and the head where
// it is now.
func (s *Studio) FigureBox() [2][3]float32 {
	box := s.Face()

	for axis := range 3 {
		box[0][axis] = min(box[0][axis], s.Body.Min[axis])
		box[1][axis] = max(box[1][axis], s.Body.Max[axis])
	}

	return box
}

// Frame stands the camera where the camera picked stands, or else points it
// at the face or the whole figure from the front, whichever Figure says.
func (s *Studio) Frame() {
	if !s.Loaded() || s.look() {
		return
	}

	if s.Figure {
		s.FrameFigure()
	} else {
		s.FrameFace()
	}
}

// FrameFace points the camera at the head from the front, which is where
// the morph genes show.
func (s *Studio) FrameFace() {
	s.frameBox(s.Face())
}

// FrameFigure points the camera at the whole figure from the front.
func (s *Studio) FrameFigure() {
	s.frameBox(s.FigureBox())
}

func (s *Studio) frameBox(box [2][3]float32) {
	s.Viewer.FieldOfView = 0
	s.Viewer.Frame(box[0], box[1])
	s.Viewer.Reset()
}

// Movement is how far some genes move the vertices of the body and of the
// head, from their weakest to their strongest, everything else as a
// character has it, and the furthest they move any; see render.Movement.
type Movement struct {
	Body, Head [][]float32
	Furthest   float32
}

// Measure morphs the portrait with genes, by their keys, at their weakest
// and their strongest, and measures how far each vertex moved between the
// two, for highlighting what they change. The body is morphed before the
// head, which follows the joints of the body as it is posed. The portrait is
// morphed back as the character has it.
func (s *Studio) Measure(c *character.Character, keys []string) Movement {
	weakest := c.AttributesWith(keys, 0)
	strongest := c.AttributesWith(keys, character.MaxValue)

	s.Body.Morph(weakest)
	s.Head.Morph(weakest)
	bodyBefore, headBefore := s.Body.Snapshot(), s.Head.Snapshot()

	s.Body.Morph(strongest)
	s.Head.Morph(strongest)
	bodyAfter, headAfter := s.Body.Snapshot(), s.Head.Snapshot()

	current := c.Attributes()
	s.Body.Morph(current)
	s.Head.Morph(current)

	body, bodyFurthest := render.Movement(bodyBefore, bodyAfter)
	head, headFurthest := render.Movement(headBefore, headAfter)

	return Movement{Body: body, Head: head, Furthest: max(bodyFurthest, headFurthest)}
}

// Highlight highlights what a movement moves, or nothing for nil.
func (s *Studio) Highlight(movement *Movement) {
	if !s.Loaded() {
		return
	}

	if movement == nil {
		s.Body.Highlight(nil, 0)
		s.Head.Highlight(nil, 0)

		return
	}

	s.Body.Highlight(movement.Body, movement.Furthest)
	s.Head.Highlight(movement.Head, movement.Furthest)
}

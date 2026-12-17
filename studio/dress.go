package studio

import (
	"fmt"
	"slices"

	"github.com/kaiser-chris/pdx-asset-go/model"
	"github.com/kaiser-chris/pdx-asset-go/portrait"
	"github.com/kaiser-chris/pdx-asset-go/render"
	"github.com/kaiser-chris/pdx-parser-go/character"
	"github.com/kaiser-chris/pdx-parser-go/genes"
	"github.com/kaiser-chris/pdx-parser-go/report"
)

// A character is drawn with the parts its accessory genes and the portrait
// modifiers it is dressed in pick, and holds the props of the animation it
// plays, which pdx-parser-go's character.DrawnParts and PropParts work out.
// Where they are not the parts the portrait is drawn with, the head is read
// again with them, the body dressed in other clothes, and the props hung
// from joints read, which is slow enough to be done off the thread that
// draws: Dress works out what to read, Reading.Read reads it on any
// goroutine, and Take draws it. A prop that hangs from a joint is a model of
// its own, which moves with the joint; one posed with the head is a part of
// it, as the hair is.

// Prop is a prop hung from a joint, uploaded.
type Prop struct {
	character.Prop
	Model *render.Model
}

// LoadedProp is a prop read, to upload.
type LoadedProp struct {
	character.Prop
	Model *model.Model
}

// Reading is what a character needs read to be drawn: the head with other
// parts, the body in other clothes, and props. It is plain Go, and its Read
// runs on any goroutine, one at a time for one Data.
type Reading struct {
	data *portrait.Data
	sex  genes.Sex
	body *model.Model

	// HeadParts and BodyParts are the parts to read the head and the body
	// with, nil for one that needs no reading, and Props the props.
	HeadParts, BodyParts []string
	Props                []character.Prop
}

// Dressed is what a Reading read, for Take to draw.
type Dressed struct {
	// Head and Body are the models read again, nil for one that was not,
	// with the parts they were read with.
	Head, Body           *model.Model
	HeadParts, BodyParts []string

	// Props are the props read.
	Props []LoadedProp

	Diagnostics report.Diagnostics
	Err         error
}

// PlayChanged reports whether what is played has changed since the parts
// were last worked out, which holds other props.
func (s *Studio) PlayChanged() bool {
	return s.Loaded() && s.Animation.key(s.Sex) != s.playedFor
}

// Dress works out the parts a character is drawn with now, and what has to
// be read for it to be drawn so: nil for nothing, which lets go at once of
// the props no longer wanted. It sets the tags of the character's parts on
// it, and reports whether they changed, which other settings of the genes
// follow from, such as the shrinking of the legs under trousers.
func (s *Studio) Dress(c *character.Character) (*Reading, bool, report.Diagnostics) {
	if !s.Loaded() {
		return nil, false, nil
	}

	var diagnostics report.Diagnostics

	// The props of what is played are worked out again when that changes.
	if key := s.Animation.key(s.Sex); key != s.playedFor {
		s.playedFor = key

		played, problems := character.PropParts(s.Data.Modifiers, s.Data.Genes, s.Data.Accessories, s.Animation.Modifiers(s.Sex), s.Sex)
		diagnostics = append(diagnostics, problems...)
		s.played = played
	}

	// The props of the animation are held beside those of the DNA, as the
	// game holds them: the DNA's are mostly glasses and the like.
	drawn, problems := character.DrawnParts(s.Data.Genes, s.Data.Accessories, c.Dressed(), s.Sex)
	diagnostics = append(diagnostics, problems...)

	heads := append(slices.Clone(drawn.Head), s.played.Head...)
	s.wanted = nil

	// A prop both give is held once.
	for _, prop := range append(drawn.Hung, s.played.Hung...) {
		if !slices.Contains(s.wanted, prop) {
			s.wanted = append(s.wanted, prop)
		}
	}

	retagged := !slices.Equal(drawn.Tags, c.Tags)
	c.Tags = drawn.Tags

	reading := &Reading{data: s.Data, sex: s.Sex, body: s.bodySource, Props: s.missingProps()}

	if !slices.Equal(heads, s.HeadParts) {
		reading.HeadParts = heads
	}

	if !slices.Equal(drawn.Body, s.BodyParts) {
		reading.BodyParts = drawn.Body
		if reading.BodyParts == nil {
			reading.BodyParts = []string{}
		}
	}

	if reading.HeadParts == nil && reading.BodyParts == nil && len(reading.Props) == 0 {
		diagnostics = append(diagnostics, s.takeProps(nil)...)

		return nil, retagged, diagnostics
	}

	return reading, retagged, diagnostics
}

// Read reads what a character needs, on any goroutine.
func (r *Reading) Read() *Dressed {
	dressed := &Dressed{}

	if r.BodyParts != nil {
		dressed.Body, dressed.Diagnostics, dressed.Err = r.data.Body(r.sex, r.BodyParts)
		if dressed.Err != nil {
			return dressed
		}

		dressed.BodyParts = r.BodyParts
	}

	// The head is seated on the body it was seated on before, which other
	// clothes do not move.
	if r.HeadParts != nil {
		var diagnostics report.Diagnostics

		dressed.Head, diagnostics, dressed.Err = r.data.Head(r.sex, r.body, r.HeadParts)
		dressed.Diagnostics = append(dressed.Diagnostics, diagnostics...)
		dressed.HeadParts = r.HeadParts

		if dressed.Err != nil {
			return dressed
		}
	}

	for _, prop := range r.Props {
		read, diagnostics, err := r.data.Entity(prop.Entity)
		dressed.Diagnostics = append(dressed.Diagnostics, diagnostics...)

		if err != nil {
			dressed.Diagnostics = append(dressed.Diagnostics, report.Diagnostic{Severity: report.SeverityWarning, Subject: "entity " + prop.Entity, Message: err.Error() + "; drawn without it"})

			continue
		}

		dressed.Props = append(dressed.Props, LoadedProp{Prop: prop, Model: read})
	}

	return dressed
}

// Took says what Take drew anew: the body, which other attributes may morph,
// and the head, whose morphs and decals have to be done again.
type Took struct {
	Body, Head bool
}

// Take draws what a Reading read in the place of what the portrait is drawn
// with, and hangs the props. A body dressed in other clothes takes the place
// of the one drawn, and the head drawn follows it and meets it at the neck
// as it did the old one; a new head does the same.
func (s *Studio) Take(dressed *Dressed) (Took, report.Diagnostics, error) {
	var took Took

	if !s.Loaded() {
		return took, nil, nil
	}

	diagnostics := dressed.Diagnostics
	if dressed.Err != nil {
		return took, diagnostics, dressed.Err
	}

	if dressed.Body != nil {
		body, err := s.Renderer.Upload(dressed.Body)
		if err != nil {
			return took, diagnostics, err
		}

		s.Body.Unload()
		s.Body, s.bodySource, s.BodyParts = body, dressed.Body, dressed.BodyParts
		s.Animation.bodyChanged(dressed.Body)
		took.Body = true
	}

	if dressed.Head != nil {
		head, err := s.Renderer.Upload(dressed.Head)
		if err != nil {
			return took, diagnostics, err
		}

		s.Head.Unload()
		s.Head, s.HeadParts = head, dressed.HeadParts
		s.Animation.headChanged(dressed.Head)
		took.Head = true
	}

	if took.Body || took.Head {
		s.join()
		s.Animation.Restart(s.Sex)
	}

	diagnostics = append(diagnostics, s.takeProps(dressed.Props)...)

	return took, diagnostics, nil
}

// missingProps are the props hung from joints that are wanted and not hung
// yet.
func (s *Studio) missingProps() []character.Prop {
	var missing []character.Prop

	for _, wanted := range s.wanted {
		if !slices.ContainsFunc(s.Props, func(hung Prop) bool { return hung.Prop == wanted }) {
			missing = append(missing, wanted)
		}
	}

	return missing
}

// takeProps uploads the props read, lets go of those no longer wanted, and
// hangs every prop from its joint, on the body or on the head, whichever has
// it.
func (s *Studio) takeProps(loaded []LoadedProp) report.Diagnostics {
	for _, prop := range loaded {
		if !slices.Contains(s.wanted, prop.Prop) {
			continue
		}

		uploaded, err := s.Renderer.Upload(prop.Model)
		if err != nil {
			s.problem(err)

			continue
		}

		s.Props = append(s.Props, Prop{Prop: prop.Prop, Model: uploaded})
	}

	s.Props = slices.DeleteFunc(s.Props, func(hung Prop) bool {
		if slices.Contains(s.wanted, hung.Prop) {
			return false
		}

		hung.Model.Unload()

		return true
	})

	return s.hangProps()
}

// hangProps hangs the props from their joints, which the head has to be
// done again for when it is read again.
func (s *Studio) hangProps() report.Diagnostics {
	var diagnostics report.Diagnostics

	for _, prop := range s.Props {
		parent := s.Body
		if _, _, ok := s.Body.JointPosition(prop.Joint); !ok {
			parent = s.Head
		}

		prop.Model.Hang(parent, prop.Joint)

		if !prop.Model.Hanging() {
			diagnostics = append(diagnostics, report.Diagnostic{
				Severity: report.SeverityWarning,
				Subject:  "entity " + prop.Entity,
				Message:  fmt.Sprintf("neither the body nor the head has the joint %s it hangs from; drawn where its mesh puts it", prop.Joint),
			})
		}
	}

	return diagnostics
}

// unloadProps lets go of every prop.
func (s *Studio) unloadProps() {
	for _, prop := range s.Props {
		prop.Model.Unload()
	}

	s.Props, s.wanted, s.played, s.playedFor = nil, nil, character.Parts{}, ""
}

// PropsHung reports whether every prop the character was last dressed with
// is hung.
func (s *Studio) PropsHung() bool {
	return len(s.missingProps()) == 0 && len(s.Props) == len(s.wanted)
}

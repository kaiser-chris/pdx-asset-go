// Package studio draws the portrait of a character as the game draws it: its
// body and head on the GPU, morphed by the genes, coloured from the palettes
// and with the decals of the genes laid over the skin, dressed in the parts
// and holding the props the genes and portrait modifiers give it, posed by
// the animation it plays, lit by the game's environments and graded as the
// game grades them, seen through its cameras or framed on the face or the
// whole figure, and drawn into a picture of any size.
//
// What a portrait is made from is read by package portrait, in plain Go; a
// Studio needs the OpenGL context, and everything touching it runs on the
// thread that has it. What a portrait lacks as it is drawn, an animation or a
// cubemap it has not read yet or other parts of the head, is read off that
// thread and drawn once it has been, as an editor that draws every frame
// wants; or, for a tool that draws one picture and stops, read before the
// picture is drawn, as Blocking says.
package studio

import (
	"errors"

	"github.com/kaiser-chris/pdx-asset-go/model"
	"github.com/kaiser-chris/pdx-asset-go/portrait"
	"github.com/kaiser-chris/pdx-asset-go/render"
	"github.com/kaiser-chris/pdx-parser-go/character"
	"github.com/kaiser-chris/pdx-parser-go/genes"
)

// faceJoints are the bones of the head the face moves with, which the
// camera follows: Victoria 3's and Europa Universalis 5's, whose cameras look
// at them. No file says which a head has, so the first it has is taken.
var faceJoints = []string{"bn_h_head", "Head_B"}

// WeldTolerance is how far the ring of the head may lie from the body's for
// its vertices to be welded to the body's nearest, in centimetres: Europa
// Universalis 5's rings lie up to half of one apart, a woman's head from her
// body and a man's head from the body of a boy, whose vertices are a little
// more than one apart, which this stays short of half of.
const WeldTolerance = 0.5

// headBodyPart is the body part of the head, as the decals of the genes and
// the game data of the entities name it, whose skin the texture overrides
// of the genes are drawn over.
const headBodyPart = "head"

// Studio is the portrait of a character on the GPU, and the viewer it is
// drawn by. It holds no portrait until one is loaded; what is picked to play,
// to light it and to look at it with stays picked from one portrait to the
// next.
type Studio struct {
	Renderer *render.Renderer

	// Viewer draws the portrait, from the camera picked or as it is turned,
	// panned and zoomed, into a picture of its size.
	Viewer *render.Viewer

	// Data is what the portrait is made from, and Sex whose body and head
	// are loaded. Data is empty until a portrait is loaded.
	Data *portrait.Data
	Sex  genes.Sex

	// Body and Head are the models drawn, nil until a portrait is loaded.
	// HeadParts are the entities the head is drawn with now, and BodyParts
	// those the body is dressed in, nil for its own.
	Body, Head           *render.Model
	HeadParts, BodyParts []string

	// Props are the props hung from joints and uploaded.
	Props []Prop

	// Animation is what the portrait plays, and Staging the environment it
	// is lit by and the camera it is seen through.
	Animation Animation
	Staging   Staging

	// Figure frames the whole figure rather than the face, which the camera
	// keeps doing for every portrait drawn after. Framing is set when the
	// camera has yet to frame the portrait, once it has been morphed and
	// posed, which the next Draw does.
	Figure, Framing bool

	// Blocking reads what a portrait lacks as it is drawn before drawing it,
	// rather than off the thread that draws, drawing without it meanwhile.
	Blocking bool

	// bodySource is the body as read, which the head is seated on.
	bodySource *model.Model

	// wanted are the props hung from joints the DNA and the animation give,
	// played the parts and props of what is played, and playedFor what is
	// played they were worked out for.
	wanted    []character.Prop
	played    character.Parts
	playedFor string

	// agot says the folders draw portraits with the shaders of A Game of
	// Thrones, which hide the decals it marks; see agot.go.
	agot bool

	// decalProblem is why the decals could last not be laid, so that it is
	// reported once, and problems what went wrong since Problems was last
	// asked.
	decalProblem string
	problems     []error
}

// New prepares the renderer and a viewer, which draws nothing until a
// portrait is loaded. It needs the OpenGL context.
func New() (*Studio, error) {
	renderer, err := render.NewRenderer()
	if err != nil {
		return nil, err
	}

	return &Studio{Renderer: renderer, Viewer: renderer.NewViewer(1, 1), Data: &portrait.Data{}}, nil
}

// Load uploads a figure of a sex in the place of the portrait drawn, and has
// it play and be staged as picked before, where the folders it is read from
// have what was picked. A figure that cannot be uploaded leaves the portrait
// drawn as it was.
func (s *Studio) Load(data *portrait.Data, sex genes.Sex, figure portrait.Figure) error {
	if figure.Body == nil || figure.Head == nil {
		return errors.New("a portrait needs a body and a head")
	}

	body, err := s.Renderer.Upload(figure.Body)
	if err != nil {
		return err
	}

	head, err := s.Renderer.Upload(figure.Head)
	if err != nil {
		body.Unload()

		return err
	}

	s.Clear()
	s.Body, s.Head = body, head
	s.Data, s.Sex, s.bodySource = data, sex, figure.Body
	s.HeadParts, s.BodyParts = figure.Parts.Head, figure.Parts.Body
	s.decalProblem = ""
	s.agot = usesAgotShaders(data.Set)

	s.join()

	s.Animation.prepare(data, figure.Body, figure.Head)
	s.Staging.prepare(data)
	s.Animation.Restart(sex)
	s.Framing = true

	return nil
}

// join has the head follow the joints of the body it is attached by, which
// the body's additive animations move, and draws the ring where its neck
// meets the body where the body's is, which its own blend shapes and bones
// would part from it.
func (s *Studio) join() {
	attachments := s.Data.Assembly.Links()
	links := make([]render.JointLink, 0, len(attachments))

	for _, joint := range attachments {
		links = append(links, render.JointLink{Parent: joint.Parent, Child: joint.Child})
	}

	s.Head.Follow(s.Body, links...)
	s.Head.Weld(s.Body, WeldTolerance)
}

// Loaded reports whether there is a portrait to draw.
func (s *Studio) Loaded() bool {
	return s.Body != nil && s.Head != nil
}

// Attributes are the attributes that morph the models of the portrait.
func (s *Studio) Attributes() []string {
	if !s.Loaded() {
		return nil
	}

	return append(s.Body.Attributes(), s.Head.Attributes()...)
}

// Models are the models the portrait is drawn with: the body, the head and
// the props.
func (s *Studio) Models() []*render.Model {
	if !s.Loaded() {
		return nil
	}

	drawn := []*render.Model{s.Body, s.Head}

	for _, prop := range s.Props {
		drawn = append(drawn, prop.Model)
	}

	return drawn
}

// Problems are what went wrong since they were last asked, such as an
// animation or a cubemap that could not be read, and decals that could not
// be laid; the portrait is drawn without them.
func (s *Studio) Problems() []error {
	problems := s.problems
	s.problems = nil

	return problems
}

func (s *Studio) problem(err error) {
	s.problems = append(s.problems, err)
}

// Clear lets go of the portrait drawn, keeping what is picked.
func (s *Studio) Clear() {
	s.unloadProps()

	for _, uploaded := range []*render.Model{s.Body, s.Head} {
		if uploaded != nil {
			uploaded.Unload()
		}
	}

	s.Body, s.Head, s.bodySource = nil, nil, nil
	s.HeadParts, s.BodyParts = nil, nil
}

// Unload releases everything on the GPU. It needs the OpenGL context.
func (s *Studio) Unload() {
	s.Clear()
	s.Staging.unload()
	s.Viewer.Unload()
	s.Renderer.Unload()
}

// Reading reports whether animations or cubemaps the portrait was drawn
// without are being read, which it is drawn with once they are.
func (s *Studio) Reading() bool {
	return len(s.Animation.reading) > 0 || len(s.Staging.reading) > 0
}

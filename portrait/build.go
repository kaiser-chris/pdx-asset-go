package portrait

import (
	"errors"
	"fmt"

	"github.com/kaiser-chris/pdx-parser-go/character"
	"github.com/kaiser-chris/pdx-parser-go/genes"
	staged "github.com/kaiser-chris/pdx-parser-go/portrait"
	"github.com/kaiser-chris/pdx-parser-go/report"

	"github.com/kaiser-chris/pdx-asset-go/anim"
	"github.com/kaiser-chris/pdx-asset-go/model"
)

// SeamTolerance is how near a vertex of the head has to lie to one of the
// body to be taken for the same, in the units of the meshes, centimetres;
// the rings where they meet lie at the same places to a hundredth of that.
const SeamTolerance = 0.01

// Figure is a character's portrait as models: the body and the head, seated
// on it, and the parts each is drawn with, which the genes and the portrait
// modifiers it is dressed in pick.
type Figure struct {
	Body, Head *model.Model

	// Parts are the entities the head and the body are drawn with, the props
	// hung from joints, which are for the caller to read with Entity, and the
	// tags they set; see character.DrawnParts.
	Parts character.Parts
}

// Build builds the portrait of a character of a sex, dressed as its genes
// and portrait modifiers have it: the body with the parts posed with it, and
// the head, seated on it, with the parts posed with the head. A part that
// cannot be read is reported, and the portrait drawn without it. It fails
// where the body or the head cannot be read.
func (d *Data) Build(sex genes.Sex, dressed genes.Dressed) (Figure, report.Diagnostics, error) {
	parts, diagnostics := character.DrawnParts(d.Genes, d.Accessories, dressed, sex)
	figure := Figure{Parts: parts}

	body, read, err := d.Body(sex, parts.Body)
	diagnostics = append(diagnostics, read...)

	if err != nil {
		return Figure{}, diagnostics, err
	}

	head, read, err := d.Head(sex, body, parts.Head)
	diagnostics = append(diagnostics, read...)

	if err != nil {
		return Figure{}, diagnostics, err
	}

	figure.Body, figure.Head = body, head

	return figure, diagnostics, nil
}

// Body reads the body of a sex, dressed in parts posed with it, as the game
// draws an accessory whose shared_pose_entity is the torso. A part that
// cannot be read is reported, and the body dressed without it. It fails
// where the body itself cannot be read.
func (d *Data) Body(sex genes.Sex, parts []string) (*model.Model, report.Diagnostics, error) {
	bodyEntity, _ := d.Assembly.Entities(sex)

	body, diagnostics, err := d.loader.Load(bodyEntity)
	if err != nil {
		return nil, diagnostics, err
	}

	diagnostics = append(diagnostics, d.pose(body, "the body", parts)...)

	return body, diagnostics, nil
}

// Head reads the head of a sex, seats it on a body where the game attaches
// it, and adds parts posed with it. A part that cannot be read is reported,
// and the head drawn without it, as is a head that cannot be seated, where
// its mesh puts it. It fails where the head itself cannot be read.
func (d *Data) Head(sex genes.Sex, body *model.Model, parts []string) (*model.Model, report.Diagnostics, error) {
	_, headEntity := d.Assembly.Entities(sex)

	head, diagnostics, err := d.loader.Load(headEntity)
	if err != nil {
		return nil, diagnostics, err
	}

	if err := Seat(body, head, d.Assembly.Links()[0]); err != nil {
		diagnostics = append(diagnostics, report.Diagnostic{Severity: report.SeverityWarning, Subject: "entity " + headEntity, Message: err.Error()})
	} else {
		// Where the neck meets the body the two meshes share a ring of
		// vertices whose normals the game's files have disagree, which the
		// light would draw as a seam; the head takes the body's there.
		head.MatchNormals(body, SeamTolerance)
	}

	diagnostics = append(diagnostics, d.pose(head, "the head", parts)...)

	return head, diagnostics, nil
}

// Entity reads an entity of the folders by name, such as a prop to hang from
// a joint of the body.
func (d *Data) Entity(name string) (*model.Model, report.Diagnostics, error) {
	return d.loader.Load(name)
}

// pose adds parts to a model, each posed with its skeleton, and reports
// those that cannot be read or posed, which it is drawn without.
func (d *Data) pose(to *model.Model, what string, parts []string) report.Diagnostics {
	var diagnostics report.Diagnostics

	for _, name := range parts {
		part, read, err := d.loader.Load(name)
		diagnostics = append(diagnostics, read...)

		if err == nil && !to.SharePose(part) {
			err = fmt.Errorf("%s has no skeleton to pose it with", what)
		}

		if err != nil {
			diagnostics = append(diagnostics, report.Diagnostic{Severity: report.SeverityWarning, Subject: "entity " + name, Message: err.Error() + "; drawn without it"})
		}
	}

	return diagnostics
}

// Seat places a head where the game attaches it to the body: with the joint
// of the link on the body's, in the pose their meshes are stored in.
func Seat(body, head *model.Model, link staged.JointAttachment) error {
	parent, ok := body.Joint(link.Parent)
	if !ok {
		return fmt.Errorf("%s has no joint %s to attach the head to; the head is drawn where its mesh puts it", body.Name, link.Parent)
	}

	root, ok := head.Joint(link.Child)
	if !ok {
		return fmt.Errorf("%s has no joint %s to attach it by; it is drawn where its mesh puts it", head.Name, link.Child)
	}

	undo, ok := root.Inverse()
	if !ok {
		return errors.New("the joint the head is attached by cannot be undone; it is drawn where its mesh puts it")
	}

	head.Place(undo.Then(parent))

	return nil
}

// ReadAnimation reads a whole animation file, samples and all, by its path
// below the folders' root, such as model.Animation.File gives. It keeps
// nothing of what it reads, so unlike the models it can be read on any
// goroutine, beside them.
func (d *Data) ReadAnimation(relative string) (*anim.Animation, error) {
	return d.loader.ReadAnimation(relative)
}

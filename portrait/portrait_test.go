package portrait

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kaiser-chris/pdx-parser-go/database"
	"github.com/kaiser-chris/pdx-parser-go/folders"
	"github.com/kaiser-chris/pdx-parser-go/game"
	"github.com/kaiser-chris/pdx-parser-go/genes"

	"github.com/kaiser-chris/pdx-asset-go/mesh/meshtest"
	"github.com/kaiser-chris/pdx-asset-go/model"
)

// figureAsset defines a portrait as the games do: a body and a head, each
// with a skeleton, a hair posed with the head and a coat posed with the body.
const figureAsset = `
pdxmesh = { name = "body_mesh" file = "body.mesh" meshsettings = { name = "quadShape" index = 0 shader = "portrait_skin" } }
entity = { name = "male_body_entity" pdxmesh = "body_mesh" }
pdxmesh = { name = "head_mesh" file = "head.mesh" meshsettings = { name = "quadShape" index = 0 shader = "portrait_skin" } }
entity = { name = "male_head_entity" pdxmesh = "head_mesh" }
pdxmesh = { name = "hair_mesh" file = "head.mesh" meshsettings = { name = "quadShape" index = 0 shader = "portrait_hair" } }
entity = { name = "hair_entity" pdxmesh = "hair_mesh" }
pdxmesh = { name = "coat_mesh" file = "body.mesh" meshsettings = { name = "quadShape" index = 0 shader = "portrait_attachment" } }
entity = { name = "coat_entity" pdxmesh = "coat_mesh" }
`

// The rest of the portrait: how it is put together, the genes that pick the
// hair and the eyes and lay wrinkles, the template ethnicity, the accessories
// they pick, and the modifier that
// puts on the coat.
const (
	figureSettings = `
male = { head = "male_head_entity" torso = "male_body_entity" }
attach = { what = head where = torso joint_attachment = { parent_joint = "bn_sp_thoracic" child_joint = "head_root" } }
root = torso
`
	figureGenes = `
morph_genes = {
	gene_wrinkles = {
		old = {
			index = 0
			male = {
				decal = {
					body_part = head
					textures = { diffuse = "gfx/portraits/decals/wrinkles.png" normal = "gfx/portraits/decals/missing.dds" }
					alpha_curve = { { 0.0 0.0 } { 1.0 1.0 } }
				}
			}
		}
	}
}
accessory_genes = {
	hairstyles = {
		short = { index = 0 male = { 1 = male_hair } }
		long = { index = 1 male = { 1 = male_hair } }
	}
	eye_accessory = {
		no_eyes = { index = 0 male = { } }
		normal_eyes = { index = 1 male = { 1 = male_eyes } }
	}
}
special_genes = {
	accessory_genes = {
		clothes = {
			coats = { index = 0 male = { 1 = male_coat } }
		}
	}
}
`
	figureAccessories = `
male_hair = { entity = { required_tags = "" shared_pose_entity = head entity = "hair_entity" } }
male_coat = { entity = { required_tags = "" shared_pose_entity = torso entity = "coat_entity" } }
`
	figureEthnicities = `
ethnicity_template = {
	eye_accessory = { 10 = { name = normal_eyes range = { 0.0 1.0 } } }
	hairstyles = { 10 = { name = long range = { 0.0 1.0 } } }
}
`
	figureModifiers = `
clothes = {
	usage = game
	coat = { dna_modifiers = { accessory = { mode = add gene = clothes template = coats value = 0.5 } } }
}
`
)

// skeletal is a quad with a skeleton of one joint, as high as given.
func skeletal(joint string, height float32) []byte {
	return meshtest.New().
		Object(1, "object").Object(2, "quadShape").Mesh(meshtest.Quad(2, 2), "skin.dds").
		Object(3, "skeleton").Object(4, joint).Ints("ix", 0).Floats("tx", 1, 0, 0, 0, 1, 0, 0, 0, 1, 0, -height, 0).
		Bytes()
}

// figureGame writes the game the tests read a portrait from.
func figureGame(t *testing.T) *folders.Set {
	t.Helper()

	var red bytes.Buffer

	img := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	img.SetNRGBA(0, 0, color.NRGBA{R: 255, A: 255})

	if err := png.Encode(&red, img); err != nil {
		t.Fatal(err)
	}

	root := filepath.Join(t.TempDir(), "game")

	for name, content := range map[string][]byte{
		"gfx/models/portraits/figure.asset":         []byte(figureAsset),
		"gfx/models/portraits/body.mesh":            skeletal("bn_sp_thoracic", 10),
		"gfx/models/portraits/head.mesh":            skeletal("head_root", 0),
		"gfx/portraits/portraitsettings.txt":        []byte(figureSettings),
		"common/genes/test.txt":                     []byte(figureGenes),
		"gfx/portraits/accessories/test.txt":        []byte(figureAccessories),
		"gfx/portraits/portrait_modifiers/test.txt": []byte(figureModifiers),
		"common/ethnicities/test.txt":               []byte(figureEthnicities),
		"gfx/portraits/decals/wrinkles.png":         red.Bytes(),
	} {
		path := filepath.Join(root, filepath.FromSlash(name))

		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}

		if err := os.WriteFile(path, content, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	return folders.Open([]folders.Source{{Name: "game", Path: root}})
}

// centreHeight is how high the middle of a model is.
func centreHeight(built *model.Model) float32 {
	built.Bounds()

	return (built.Min[1] + built.Max[1]) / 2
}

// Everything a portrait is made from is read, the textures the genes name
// among it, and what cannot be is said: the palettes the folders lack, and a
// texture of a decal, placed at the gene that names it.
func TestRead(t *testing.T) {
	d := Read(figureGame(t))

	if d.Game != game.Victoria3 || d.Genes.MorphGenes.Len() != 1 || d.Accessories.Len() != 2 || d.Modifiers.Len() != 1 {
		t.Fatalf("read %v with %d morph genes, %d accessories and %d modifier groups", d.Game, d.Genes.MorphGenes.Len(), d.Accessories.Len(), d.Modifiers.Len())
	}

	if d.Textures["gfx/portraits/decals/wrinkles.png"] == nil {
		t.Error("the wrinkles' texture was not read")
	}

	if image, ok := d.Textures["gfx/portraits/decals/missing.dds"]; !ok || image != nil {
		t.Error("the missing texture is not kept as nil")
	}

	var palettes, decal int

	for _, diagnostic := range d.Diagnostics {
		switch {
		case strings.Contains(diagnostic.Message, "drawn in a stand in colour"):
			palettes++
		case strings.Contains(diagnostic.Message, "missing.dds") && diagnostic.Subject == "gene gene_wrinkles":
			decal++

			if diagnostic.Line != 3 || !strings.HasSuffix(filepath.ToSlash(diagnostic.Path), "common/genes/test.txt") {
				t.Errorf("%s is not placed at the gene", diagnostic)
			}
		}
	}

	if palettes != 3 || decal != 1 {
		t.Errorf("diagnostics %v; want three palettes and the missing decal said once", d.Diagnostics)
	}

	if len(d.Palettes) != 0 {
		t.Errorf("palettes %v, want none", d.Palettes)
	}
}

// A portrait is built as its genes and modifiers dress it: the head seated
// at the body's joint, with the hair, and the body with the coat.
func TestBuild(t *testing.T) {
	d := Read(figureGame(t))

	dna := &genes.DNA{Enabled: true, Genes: []genes.GeneValue{{
		Gene:      "hairstyles",
		Dominant:  genes.Allele{Template: "short", Value: 128},
		Recessive: genes.Allele{Template: "short", Value: 128},
	}}}

	clothes, _ := d.Modifiers.Get("clothes")
	dressed := d.Genes.ApplyModifiers(dna, genes.Male, &clothes.Modifiers[0])

	figure, diagnostics, err := d.Build(genes.Male, dressed)
	if err != nil {
		t.Fatal(err)
	}

	for _, diagnostic := range diagnostics {
		t.Errorf("unexpected: %s", diagnostic)
	}

	if len(figure.Head.Parts) != 2 || len(figure.Body.Parts) != 2 {
		t.Errorf("the head has %d parts and the body %d, want each its own and the hair or the coat", len(figure.Head.Parts), len(figure.Body.Parts))
	}

	if height := centreHeight(figure.Head); height < 9.9 || height > 10.1 {
		t.Errorf("the head is %v high, want it seated at the body's joint, 10", height)
	}

	if len(figure.Parts.Head) != 1 || figure.Parts.Head[0] != "hair_entity" || len(figure.Parts.Body) != 1 || figure.Parts.Body[0] != "coat_entity" {
		t.Errorf("parts %+v", figure.Parts)
	}
}

// A part that cannot be read is said and drawn without, and a portrait whose
// body cannot be read is not built.
func TestBuildProblems(t *testing.T) {
	d := Read(figureGame(t))

	body, _, err := d.Body(genes.Male, nil)
	if err != nil {
		t.Fatal(err)
	}

	head, diagnostics, err := d.Head(genes.Male, body, []string{"lost_entity"})
	if err != nil || len(head.Parts) != 1 || len(diagnostics) == 0 || !strings.Contains(diagnostics[len(diagnostics)-1].Message, "drawn without it") {
		t.Errorf("a head with a lost part: %v, %v", diagnostics, err)
	}

	empty := Read(folders.Open([]folders.Source{{Name: "game", Path: t.TempDir()}}))

	if _, _, err := empty.Build(genes.Male, genes.Dressed{}); err == nil {
		t.Error("a portrait of folders without a body was built")
	}
}

// A character made from scratch is neutral, but for the parts of the head
// every character has alike, which are as the template ethnicity likeliest
// gives them: the eyes it lists are drawn, the hair it lists is not.
func TestScratch(t *testing.T) {
	d := Read(figureGame(t))

	dna, ethnicity, diagnostics := d.Scratch()
	if ethnicity == nil || len(diagnostics) != 0 {
		t.Fatalf("the template ethnicity: %v, %v", ethnicity, diagnostics)
	}

	if eyes, _ := dna.Dominant("eye_accessory"); eyes.Template != "normal_eyes" {
		t.Errorf("the eyes are %+v, want the template's normal_eyes", eyes)
	}

	if hair, _ := dna.Dominant("hairstyles"); hair.Template != "short" {
		t.Errorf("the hair is %+v, want it neutral, short", hair)
	}

	d.Ethnicities = database.Table[genes.Ethnicity]{}

	dna, ethnicity, diagnostics = d.Scratch()
	if eyes, _ := dna.Dominant("eye_accessory"); ethnicity != nil || len(diagnostics) != 1 || eyes.Template != "no_eyes" {
		t.Errorf("without the template: %v, %v, eyes %+v; want it said, and every gene neutral", ethnicity, diagnostics, eyes)
	}
}

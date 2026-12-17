// Package portraittest writes a game for tests to read a portrait from.
//
// The games' files belong to them, so a test that needs a portrait cannot use
// theirs. Game writes a small one of its own, as the games lay theirs out: a
// body and a head, each a quad with a skeleton, the head attached to the body
// ten units up; a hair posed with the head and a coat posed with the body; a
// gene that picks the hair, one that picks the eyes, a skin colour gene and a
// morph gene that lays wrinkles; the template ethnicity; and a portrait
// modifier that puts on the coat.
package portraittest

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/kaiser-chris/pdx-parser-go/folders"

	"github.com/kaiser-chris/pdx-asset-go/mesh/meshtest"
)

// BodyHeight is how high up the body the head is attached.
const BodyHeight = 10

// The palette of the skin is red on its left half and blue on its right, so
// that the skin colour gene at its lowest draws the skin red and at its
// highest blue.
var (
	SkinLow  = color.NRGBA{R: 255, A: 255}
	SkinHigh = color.NRGBA{B: 255, A: 255}
)

// asset defines a portrait as the games do: a body and a head, each with a
// skeleton, a hair posed with the head and a coat posed with the body.
const asset = `
pdxmesh = { name = "body_mesh" file = "body.mesh" meshsettings = { name = "quadShape" index = 0 shader = "portrait_skin" } }
entity = { name = "male_body_entity" pdxmesh = "body_mesh" }
pdxmesh = { name = "head_mesh" file = "head.mesh" meshsettings = { name = "quadShape" index = 0 shader = "portrait_skin" } }
entity = { name = "male_head_entity" pdxmesh = "head_mesh" }
pdxmesh = { name = "hair_mesh" file = "head.mesh" meshsettings = { name = "quadShape" index = 0 shader = "portrait_hair" } }
entity = { name = "hair_entity" pdxmesh = "hair_mesh" }
pdxmesh = { name = "coat_mesh" file = "body.mesh" meshsettings = { name = "quadShape" index = 0 shader = "portrait_attachment" } }
entity = { name = "coat_entity" pdxmesh = "coat_mesh" }
`

// The rest of the portrait: how it is put together and where its skin
// palette is, the genes, the template ethnicity, the accessories the genes
// pick, and the modifier that puts on the coat.
const (
	settings = `
male = { head = "male_head_entity" torso = "male_body_entity" }
attach = { what = head where = torso joint_attachment = { parent_joint = "bn_sp_thoracic" child_joint = "head_root" } }
root = torso
colors = { skin = "gfx/portraits/skin.png" }
`
	genes = `
color_genes = {
	skin_color = { color = skin }
}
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
	accessories = `
male_hair = { entity = { required_tags = "" shared_pose_entity = head entity = "hair_entity" } }
male_coat = { entity = { required_tags = "" shared_pose_entity = torso entity = "coat_entity" } }
`
	ethnicities = `
ethnicity_template = {
	eye_accessory = { 10 = { name = normal_eyes range = { 0.0 1.0 } } }
	hairstyles = { 10 = { name = long range = { 0.0 1.0 } } }
}
`
	modifiers = `
clothes = {
	usage = game
	coat = { dna_modifiers = { accessory = { mode = add gene = clothes template = coats value = 0.5 } } }
}
`
)

// Skeletal is a quad two units wide and high, with a skeleton of one joint,
// as high as given.
func Skeletal(joint string, height float32) []byte {
	return meshtest.New().
		Object(1, "object").Object(2, "quadShape").Mesh(meshtest.Quad(2, 2), "skin.dds").
		Object(3, "skeleton").Object(4, joint).Ints("ix", 0).Floats("tx", 1, 0, 0, 0, 1, 0, 0, 0, 1, 0, -height, 0).
		Bytes()
}

// Game writes the game into a folder of the test's own, and opens it.
func Game(t testing.TB) *folders.Set {
	t.Helper()

	red := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	red.SetNRGBA(0, 0, color.NRGBA{R: 255, A: 255})

	skin := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	skin.SetNRGBA(0, 0, SkinLow)
	skin.SetNRGBA(1, 0, SkinHigh)

	root := filepath.Join(t.TempDir(), "game")

	for name, content := range map[string][]byte{
		"gfx/models/portraits/figure.asset":         []byte(asset),
		"gfx/models/portraits/body.mesh":            Skeletal("bn_sp_thoracic", BodyHeight),
		"gfx/models/portraits/head.mesh":            Skeletal("head_root", 0),
		"gfx/portraits/portraitsettings.txt":        []byte(settings),
		"common/genes/test.txt":                     []byte(genes),
		"gfx/portraits/accessories/test.txt":        []byte(accessories),
		"gfx/portraits/portrait_modifiers/test.txt": []byte(modifiers),
		"common/ethnicities/test.txt":               []byte(ethnicities),
		"gfx/portraits/decals/wrinkles.png":         encode(t, red),
		"gfx/portraits/skin.png":                    encode(t, skin),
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

func encode(t testing.TB, picture image.Image) []byte {
	t.Helper()

	var written bytes.Buffer
	if err := png.Encode(&written, picture); err != nil {
		t.Fatal(err)
	}

	return written.Bytes()
}

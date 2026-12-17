package portrait

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/kaiser-chris/pdx-parser-go/database"
	"github.com/kaiser-chris/pdx-parser-go/folders"
	"github.com/kaiser-chris/pdx-parser-go/game"
	"github.com/kaiser-chris/pdx-parser-go/genes"

	"github.com/kaiser-chris/pdx-asset-go/model"
	"github.com/kaiser-chris/pdx-asset-go/portrait/portraittest"
)

// centreHeight is how high the middle of a model is.
func centreHeight(built *model.Model) float32 {
	built.Bounds()

	return (built.Min[1] + built.Max[1]) / 2
}

// Everything a portrait is made from is read, the palette and the textures
// the genes name among it, and what cannot be is said: the palettes the
// folders lack, and a texture of a decal, placed at the gene that names it.
func TestRead(t *testing.T) {
	d := Read(portraittest.Game(t))

	if d.Game != game.Victoria3 || d.Genes.MorphGenes.Len() != 1 || d.Genes.ColorGenes.Len() != 1 || d.Accessories.Len() != 2 || d.Modifiers.Len() != 1 {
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

			if diagnostic.Line != 6 || !strings.HasSuffix(filepath.ToSlash(diagnostic.Path), "common/genes/test.txt") {
				t.Errorf("%s is not placed at the gene", diagnostic)
			}
		}
	}

	if palettes != 2 || decal != 1 {
		t.Errorf("diagnostics %v; want the eyes' and the hair's palettes and the missing decal said once", d.Diagnostics)
	}

	if len(d.Palettes) != 1 || d.Palettes["skin"] == nil {
		t.Errorf("palettes %v, want the skin's", d.Palettes)
	}
}

// A portrait is built as its genes and modifiers dress it: the head seated
// at the body's joint, with the hair, and the body with the coat.
func TestBuild(t *testing.T) {
	d := Read(portraittest.Game(t))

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

	if height := centreHeight(figure.Head); height < portraittest.BodyHeight-0.1 || height > portraittest.BodyHeight+0.1 {
		t.Errorf("the head is %v high, want it seated at the body's joint, 10", height)
	}

	if len(figure.Parts.Head) != 1 || figure.Parts.Head[0] != "hair_entity" || len(figure.Parts.Body) != 1 || figure.Parts.Body[0] != "coat_entity" {
		t.Errorf("parts %+v", figure.Parts)
	}
}

// A part that cannot be read is said and drawn without, and a portrait whose
// body cannot be read is not built.
func TestBuildProblems(t *testing.T) {
	d := Read(portraittest.Game(t))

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
// every character has, which are as the template ethnicity likeliest
// gives them: the eyes it lists are drawn, the hair it lists is not.
func TestScratch(t *testing.T) {
	d := Read(portraittest.Game(t))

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

package portrait

import (
	"os"
	"strings"
	"testing"

	"github.com/kaiser-chris/pdx-parser-go/folders"
	"github.com/kaiser-chris/pdx-parser-go/genes"
)

// TestBuildInstalled reads the portrait of a real game, named by
// PDX_GAME_DIR, and builds a character of every sex, made from scratch and
// as the template ethnicity likeliest makes one: a body, and a head seated
// on it with the parts its genes pick, every palette read, and the textures
// the genes name.
func TestBuildInstalled(t *testing.T) {
	dir := os.Getenv("PDX_GAME_DIR")
	if dir == "" {
		t.Skip("set PDX_GAME_DIR to the game folder to run this test")
	}

	d := Read(folders.Open([]folders.Source{{Name: "game", Path: dir}}))

	if len(d.Palettes) != 3 {
		t.Errorf("palettes %v, want the skin's, the hair's and the eyes'", d.Palettes)
	}

	read := 0

	for _, image := range d.Textures {
		if image != nil {
			read++
		}
	}

	if read == 0 {
		t.Error("no texture of the genes was read")
	}

	// Made from scratch, every accessory gene is at its first template,
	// which in Crusader Kings 3 draws no eyes and no teeth; the likeliest
	// choices of the template ethnicity draw them.
	scratch, template, diagnostics := d.Scratch()
	for _, diagnostic := range diagnostics {
		t.Errorf("made from scratch: %s", diagnostic)
	}

	likeliest := d.Genes.Preview(template, genes.PreviewLikeliest)

	for _, sex := range genes.Sexes {
		for _, dna := range []*genes.DNA{scratch, likeliest} {
			figure, diagnostics, err := d.Build(sex, d.Genes.ApplyModifiers(dna, sex))
			if err != nil {
				t.Fatalf("%v: %v", sex, err)
			}

			for _, diagnostic := range diagnostics {
				if strings.Contains(diagnostic.Message, "to attach") {
					t.Errorf("%v: %s", sex, diagnostic)
				}
			}

			if len(figure.Body.Parts) == 0 || len(figure.Head.Parts) == 0 || (dna == likeliest && len(figure.Head.Parts) < 2) {
				t.Errorf("%v: a head of %d parts and a body of %d", sex, len(figure.Head.Parts), len(figure.Body.Parts))
			}
		}
	}
}

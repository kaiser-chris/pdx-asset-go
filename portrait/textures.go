package portrait

import (
	"fmt"
	"os"

	"github.com/kaiser-chris/pdx-parser-go/character"
	"github.com/kaiser-chris/pdx-parser-go/database"
	"github.com/kaiser-chris/pdx-parser-go/folders"
	"github.com/kaiser-chris/pdx-parser-go/genes"
	"github.com/kaiser-chris/pdx-parser-go/report"

	"github.com/kaiser-chris/pdx-asset-go/texture"
)

// ReadTexture reads a texture of a set of folders by its path below their
// root, from the last folder that has it.
func ReadTexture(set *folders.Set, relative string) (*texture.Image, error) {
	found, ok := set.Find(relative)
	if !ok {
		return nil, fmt.Errorf("%s is in none of the folders", relative)
	}

	data, err := os.ReadFile(found.Path)
	if err != nil {
		return nil, err
	}

	return texture.Decode(found.Path, data)
}

// readPalettes reads the palettes the colours of the skin, the hair and the
// eyes are picked from, by what each colours. One that cannot be read is
// reported and left out, so that its colour is drawn in a stand in.
func readPalettes(set *folders.Set, built character.Assembly) (map[string]*texture.Image, report.Diagnostics) {
	palettes := map[string]*texture.Image{}

	var diagnostics report.Diagnostics

	for what, path := range built.Palettes() {
		palette, err := ReadTexture(set, path)
		if err != nil {
			diagnostics = append(diagnostics, report.Diagnostic{Severity: report.SeverityWarning, Subject: path, Message: err.Error() + "; drawn in a stand in colour"})

			continue
		}

		palettes[what] = palette
	}

	return palettes, diagnostics
}

// ReadGeneTextures reads every texture the decals and the texture overrides
// of the morph genes name, the special genes' among them, for every sex
// alike, by their paths below the folders' root, once each however many name
// it. A texture that cannot be read is reported, and kept as nil, so that the
// decals that name it are laid without it, as the overrides that name it keep
// the skin's own map in its place.
//
// They are read with the rest of the portrait, so that changing a gene or
// the sex never waits for a file; a man's genes alone name some eighty of
// them.
func ReadGeneTextures(set *folders.Set, all *genes.Genes) (map[string]*texture.Image, report.Diagnostics) {
	textures := map[string]*texture.Image{}

	var diagnostics report.Diagnostics

	reported := map[string]bool{}

	read := func(gene *genes.MorphGene, path, without string) {
		if _, done := textures[path]; done || path == "" {
			return
		}

		image, err := ReadTexture(set, path)
		if err != nil {
			subject, message := "gene "+gene.Key, err.Error()+"; "+without

			if !reported[subject+message] {
				reported[subject+message] = true
				origin := gene.Origin()
				diagnostics = append(diagnostics, report.Diagnostic{
					Severity: report.SeverityWarning,
					Source:   origin.Source,
					Path:     origin.Path,
					Line:     origin.Line,
					Subject:  subject,
					Message:  message,
				})
			}
		}

		textures[path] = image
	}

	// The special genes lay decals too, where a portrait modifier adds one,
	// such as the decals of a wound.
	for _, table := range []database.Table[genes.MorphGene]{all.MorphGenes, all.SpecialMorphGenes} {
		for _, gene := range table.All() {
			for index := range gene.Templates {
				for _, sex := range genes.Sexes {
					morph := gene.Templates[index].For(sex)

					for _, decal := range morph.Decals {
						for _, path := range []string{decal.Textures.Diffuse, decal.Textures.Normal, decal.Textures.Properties} {
							read(gene, path, "its decal is laid without it")
						}
					}

					for _, override := range morph.TextureOverrides {
						for _, path := range []string{override.Diffuse, override.Normal, OverrideProperties(override)} {
							read(gene, path, "the skin keeps its own map in its place")
						}
					}
				}
			}
		}
	}

	return textures, diagnostics
}

// OverrideProperties is the properties map of a texture override, which the
// games' files write as its specular map.
func OverrideProperties(override genes.TextureOverride) string {
	if override.Properties != "" {
		return override.Properties
	}

	return override.Specular
}
